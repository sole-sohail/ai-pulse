package main

import (
	"encoding/gob"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// History knows every saved session, also the closed ones: what was asked and finished, which files changed, tokens used.
// It reads each transcript once and keeps a short summary of it in this user's own cache folder.
type History struct {
	sync.Mutex
	past        map[string]*Past // by transcript
	readers     map[string]any   // those still being written
	read, total int
	ready       bool
}

type Past struct {
	Size        int64
	Changed     float64
	ID, Tool    string
	Helper      bool // part of session ID, not one of its own
	Cwd, Title  string
	First, Last float64
	Asked       []Request
	Finished    []Step
	Files       []string
	Uses        map[uint64]Use
}

const cacheVersion = "2"

func cachePath() string {
	folder, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(folder, "AI Pulse", "history-"+cacheVersion+".gob")
}

func newHistory() *History {
	h := &History{past: map[string]*Past{}, readers: map[string]any{}}
	if file, err := os.Open(cachePath()); err == nil {
		defer file.Close()
		if err := gob.NewDecoder(file).Decode(&h.past); err != nil {
			h.past = map[string]*Past{} // it is only a cache: read everything again
		}
	}
	return h
}

func (h *History) save() error {
	path := cachePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), "new-*") // readable by this user only
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	h.Lock()
	err = gob.NewEncoder(file).Encode(h.past)
	h.Unlock()
	if closed := file.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Rename(file.Name(), path)
	}
	return err
}

type source struct {
	path, id, tool, title, cwd string
	helper                     bool
}

func sources() (found []source) {
	for _, path := range glob(transcripts, "*", "*.jsonl") {
		if id := strings.TrimSuffix(base(path), ".jsonl"); sessionID.MatchString(id) && !strings.Contains(path, "claude-mem-observer") {
			found = append(found, source{path: path, id: id, tool: "claude"})
		}
	}
	for _, path := range glob(transcripts, "*", "*", "subagents", "agent-*.jsonl") {
		if id := base(filepath.Dir(filepath.Dir(path))); !strings.Contains(path, "claude-mem-observer") {
			found = append(found, source{path: path, id: id, tool: "claude", helper: true})
		}
	}
	all, err := threads(0)
	if err != nil {
		log.Print("codex history: ", err)
	}
	for _, t := range all {
		s := source{path: t.path, id: t.id, tool: "codex", title: requestText(t.title), cwd: t.cwd}
		if parent := parentID.FindStringSubmatch(t.source); parent != nil {
			s.id, s.helper = parent[1], true
		}
		if inCodex(t.path) {
			found = append(found, s)
		}
	}
	return found
}

// follow keeps the history up to date for as long as the program runs.
func (h *History) follow() {
	unsaved, savedAt := false, 0.0
	for ; ; time.Sleep(30 * time.Second) {
		unsaved = h.refresh() || unsaved
		if !unsaved || savedAt > now()-600 { // what isn't saved is simply read again next time
			continue
		}
		if err := h.save(); err != nil {
			log.Print("history: ", err)
		}
		unsaved, savedAt = false, now()
		debug.FreeOSMemory()
	}
}

func (h *History) refresh() (changed bool) {
	all := sources()
	var due []source
	there := map[string]bool{}
	h.Lock()
	for _, s := range all {
		there[s.path] = true
		info, err := os.Stat(s.path)
		if p := h.past[s.path]; err == nil && (p == nil || p.Size != info.Size() || p.Changed != seconds(info.ModTime())) {
			due = append(due, s)
		} else if p != nil && s.title != "" {
			p.Title = s.title
		}
	}
	for path := range h.past {
		if !there[path] {
			delete(h.past, path)
			changed = true
		}
	}
	h.read, h.total = len(all)-len(due), len(all)
	h.Unlock()

	// Two at a time: quick enough, and the computer stays free for the sessions themselves.
	work, done := make(chan source), sync.WaitGroup{}
	for range 2 {
		done.Go(func() {
			for s := range work {
				h.readOne(s)
			}
		})
	}
	for _, s := range due {
		work <- s
	}
	close(work)
	done.Wait()
	h.Lock()
	h.ready = true
	h.Unlock()
	return changed || len(due) > 0
}

func (h *History) readOne(s source) {
	defer func() {
		if failure := recover(); failure != nil {
			log.Print("history: could not read a session: ", failure)
		}
	}()
	info, err := os.Stat(s.path)
	if err != nil {
		return
	}
	p := &Past{Size: info.Size(), Changed: seconds(info.ModTime()), ID: s.id, Tool: s.tool, Helper: s.helper, Title: s.title}
	h.Lock()
	reader := h.readers[s.path]
	h.Unlock()
	var c *common
	if s.tool == "claude" {
		r, _ := reader.(*Reader[*Transcript])
		if r == nil {
			r = follow(s.path, func() *Transcript { return &Transcript{helper: s.helper} })
		}
		t, err := r.read()
		if err != nil {
			return
		}
		reader, c = r, &t.common
		p.Title = first(t.title, t.firstPrompt)
		if !s.helper {
			p.Asked, p.Finished = slices.Clone(t.requests), t.finishedSteps(nil)
		}
	} else {
		r, _ := reader.(*Reader[*CodexTranscript])
		if r == nil {
			r = follow(s.path, func() *CodexTranscript { return &CodexTranscript{} })
		}
		t, err := r.read()
		if err != nil {
			return
		}
		reader, c = r, &t.common
		if !s.helper {
			p.Asked = slices.Clone(t.finished)
		}
	}
	p.Cwd, p.First, p.Last, p.Files = first(s.cwd, c.cwd), c.firstAt, c.lastAt, slices.Clone(c.files.keys)
	p.Uses = make(map[uint64]Use, len(c.uses))
	for id, u := range c.uses {
		p.Uses[id] = u
	}
	h.Lock()
	defer h.Unlock()
	h.past[s.path] = p
	h.read++
	if p.Changed > now()-1800 {
		h.readers[s.path] = reader
	} else {
		delete(h.readers, s.path)
	}
}

// ---- Questions the page asks ----

type Progress struct {
	Ready bool `json:"ready"`
	Read  int  `json:"read"`
	Total int  `json:"total"`
}

type names struct {
	desk     map[string]object
	projects map[string][2]string
}

func newNames() *names { return &names{deskNotes(), map[string][2]string{}} }

func (n *names) project(p *Past) (string, string) {
	key := p.Tool + p.Cwd
	found, ok := n.projects[key]
	if !ok {
		if p.Tool == "codex" {
			found[0], found[1] = codexProject(p.Cwd)
		} else {
			found[0], found[1] = projectOf(p.Cwd)
		}
		n.projects[key] = found
	}
	return found[0], found[1]
}

func (n *names) title(p *Past) string {
	return clean(first(str(n.desk[p.ID]["title"]), p.Title, P("Untitled session")), 120)
}

func (n *names) link(p *Past) string {
	if p.Tool == "codex" {
		return codexLink(p.ID)
	}
	return claudeLink(str(n.desk[p.ID]["sessionId"]))
}

// inOrder lists the transcripts oldest first, so a copied conversation counts for the session it came from.
func (h *History) inOrder() []*Past {
	all := make([]*Past, 0, len(h.past))
	for _, p := range h.past {
		if installed()[p.Tool] {
			all = append(all, p)
		}
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].First < all[j].First || all[i].First == all[j].First && all[i].Changed < all[j].Changed
	})
	return all
}

func dayOf(at float64) string { return time.UnixMicro(int64(at * 1e6)).Format(time.DateOnly) }

type Tokens struct {
	New     int64 `json:"new"`     // read for the first time
	Written int64 `json:"written"` // stored for reuse
	Cached  int64 `json:"cached"`  // reused
	Made    int64 `json:"made"`    // written by the model
}
type UsageRow struct {
	Day     string `json:"day"`
	Tool    string `json:"tool"`
	Project string `json:"project"`
	Folder  string `json:"folder"`
	ID      string `json:"id"`
	Title   string `json:"title"`
	Tokens
}
type Usage struct {
	Progress
	Rows []UsageRow `json:"rows"` // one for each session and day, newest day first
}

func (h *History) usage(days int) Usage {
	n := newNames()
	h.Lock()
	defer h.Unlock()
	y, m, d := time.Now().Date()
	since := seconds(time.Date(y, m, d-days+1, 0, 0, 0, 0, time.Local))
	owners, rows, counted := map[string]*Past{}, map[[2]string]*UsageRow{}, map[uint64]bool{}
	all := h.inOrder()
	for _, p := range all {
		if !p.Helper {
			owners[p.ID] = p
		}
	}
	for _, p := range all {
		owner := owners[p.ID]
		if owner == nil {
			owner = p
		}
		for id, u := range p.Uses {
			if counted[id] {
				continue
			}
			counted[id] = true
			if u.At < since {
				continue
			}
			key := [2]string{dayOf(u.At), p.ID}
			row := rows[key]
			if row == nil {
				row = &UsageRow{Day: key[0], Tool: p.Tool, ID: p.ID, Title: n.title(owner)}
				row.Project, row.Folder = n.project(owner)
				rows[key] = row
			}
			row.New += u.New
			row.Written += u.Written
			row.Cached += u.Cached
			row.Made += u.Made
		}
	}
	found := Usage{Progress{h.ready, h.read, h.total}, []UsageRow{}}
	for _, row := range rows {
		found.Rows = append(found.Rows, *row)
	}
	sort.Slice(found.Rows, func(i, j int) bool {
		a, b := found.Rows[i], found.Rows[j]
		return a.Day > b.Day || a.Day == b.Day && (a.Made > b.Made || a.Made == b.Made && a.ID < b.ID)
	})
	return found
}

type DayItem struct {
	Text  string  `json:"text"`
	At    float64 `json:"at"`
	Note  string  `json:"note"`
	State string  `json:"state"` // of an open one: waiting, working or queued
	Tool  string  `json:"tool"`
	ID    string  `json:"id"`
	Title string  `json:"title"`
}
type DayProject struct {
	Project string    `json:"project"`
	Folder  string    `json:"folder"`
	Done    []DayItem `json:"done"` // oldest first
	Open    []DayItem `json:"open"` // today only: running, queued and waiting
}
type Day struct {
	Progress
	Day      string        `json:"day"`
	Projects []*DayProject `json:"projects"`
}

// day sums up one day: what got finished, and for today also what is still open.
func (h *History) day(day string, live map[string][]*Session) Day {
	n := newNames()
	found, by := Day{Day: day, Projects: []*DayProject{}}, map[string]*DayProject{}
	project := func(name, folder string) *DayProject {
		key := first(folder, name)
		if by[key] == nil {
			by[key] = &DayProject{name, folder, []DayItem{}, []DayItem{}}
			found.Projects = append(found.Projects, by[key])
		}
		return by[key]
	}
	h.Lock()
	seen := map[Request]bool{} // a copied conversation repeats its requests to the microsecond
	for _, p := range h.inOrder() {
		if p.Helper {
			continue
		}
		steps := p.Finished
		if len(steps) == 0 { // no step list: what the person asked for
			for _, r := range p.Asked {
				if r.End > 0 && r.Text != unnamedRun {
					steps = append(steps, Step{Text: r.Text, At: r.End})
				}
			}
		}
		for _, s := range steps {
			if key := (Request{Text: s.Text, At: s.At}); dayOf(s.At) == day && !seen[key] {
				seen[key] = true
				one := project(n.project(p))
				one.Done = append(one.Done, DayItem{s.Text, s.At, "", "", p.Tool, p.ID, n.title(p)})
			}
		}
	}
	found.Progress = Progress{h.ready, h.read, h.total}
	h.Unlock()
	if day == dayOf(now()) {
		for _, tool := range []string{"claude", "codex"} {
			for _, s := range live[tool] {
				if s.LastAt < now()-86400 && s.Waiting == nil {
					continue
				}
				add := func(text string, at float64, note, state string) {
					one := project(s.Project, s.Folder)
					one.Open = append(one.Open, DayItem{text, at, note, state, tool, s.ID, s.Title})
				}
				if s.Waiting != nil {
					add(s.Waiting.Text, s.Waiting.At, "", "waiting")
				}
				for _, i := range s.Now {
					add(i.Text, 0, i.Note, "working")
				}
				for _, i := range s.Queued {
					add(i.Text, 0, i.Note, "queued")
				}
			}
		}
	}
	for _, p := range found.Projects {
		sort.SliceStable(p.Done, func(i, j int) bool { return p.Done[i].At < p.Done[j].At })
	}
	sort.SliceStable(found.Projects, func(i, j int) bool { return len(found.Projects[i].Done) > len(found.Projects[j].Done) })
	return found
}

type Match struct {
	Kind string `json:"kind"` // request, step or file
	Text string `json:"text"`
}
type Found struct {
	ID      string  `json:"id"`
	Tool    string  `json:"tool"`
	Title   string  `json:"title"`
	Project string  `json:"project"`
	Folder  string  `json:"folder"`
	FirstAt float64 `json:"firstAt"`
	LastAt  float64 `json:"lastAt"`
	Link    string  `json:"link"`
	Matches []Match `json:"matches"` // why it was found, at most three
}
type Search struct {
	Progress
	More     bool    `json:"more"`
	Sessions []Found `json:"sessions"` // newest first
}

// search finds sessions holding every word asked for, in the title, project, requests, steps or changed files.
// Asked for nothing, it lists the newest sessions, each with the file it changed last. only names one tool; anything else means both.
func (h *History) search(asked, only string) Search {
	n, words, here := newNames(), strings.Fields(strings.ToLower(asked)), installed()
	h.Lock()
	defer h.Unlock()
	found := Search{Progress: Progress{h.ready, h.read, h.total}, Sessions: []Found{}}
	helpers := map[string][]string{}
	for _, p := range h.past {
		if p.Helper {
			helpers[p.ID] = append(helpers[p.ID], p.Files...)
		}
	}
	for _, p := range h.past {
		if p.Helper || p.Last == 0 || !here[p.Tool] || here[only] && p.Tool != only {
			continue
		}
		name, folder := n.project(p)
		one := Found{p.ID, p.Tool, n.title(p), name, folder, p.First, p.Last, n.link(p), []Match{}}
		missing := map[string]bool{}
		for _, w := range words {
			missing[w] = true
		}
		check := func(kind, text string) {
			hit, low := false, strings.ToLower(text)
			for _, w := range words {
				if strings.Contains(low, w) {
					hit = true
					delete(missing, w)
				}
			}
			if hit && kind != "" && len(one.Matches) < 3 && !slices.Contains(one.Matches, Match{kind, text}) {
				one.Matches = append(one.Matches, Match{kind, text})
			}
		}
		check("", one.Title+" "+name)
		for _, r := range p.Asked {
			check("request", r.Text)
		}
		for _, s := range p.Finished {
			check("step", s.Text)
		}
		for _, f := range append(slices.Clone(p.Files), helpers[p.ID]...) {
			if folder != "" {
				f = strings.TrimPrefix(f, strings.Replace(folder, "~", home, 1)+string(filepath.Separator))
			}
			check("file", f)
		}
		if len(words) == 0 && len(p.Files) > 0 {
			one.Matches = []Match{{"file", p.Files[len(p.Files)-1]}}
		}
		if len(missing) == 0 {
			found.Sessions = append(found.Sessions, one)
		}
	}
	sort.Slice(found.Sessions, func(i, j int) bool { return found.Sessions[i].LastAt > found.Sessions[j].LastAt })
	if len(found.Sessions) > 50 {
		found.Sessions, found.More = found.Sessions[:50], true
	}
	return found
}
