package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Everything here is only ever read. Claude Code: ~/.claude/sessions says which sessions are open, ~/.claude/projects holds
// the transcripts, and the desktop app keeps its own notes. Codex: everything is under ~/.codex.
var (
	home, _     = os.UserHomeDir()
	claudeLive  = filepath.Join(home, ".claude", "sessions")
	transcripts = filepath.Join(home, ".claude", "projects")
	codexHome   = filepath.Join(home, ".codex")
	sessionID   = regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)
	namedInPath = regexp.MustCompile(`/([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})/`)
	parentID    = regexp.MustCompile(`"parent_thread_id"\s*:\s*"([^"]+)"`)
	jsonText    = regexp.MustCompile(`"text"\s*:\s*("(?:[^"\\]|\\.)*")`)
)

// Detail is what only a picked session shows.
type Detail struct {
	Repo     *Repo     `json:"repo"`
	Pictures []Picture `json:"pictures"`
}
type Repo struct {
	Changed int     `json:"changed"`
	At      float64 `json:"at"`
	Subject string  `json:"subject"`
}
type Picture struct {
	Key  string  `json:"key"`
	At   float64 `json:"at"`
	Name string  `json:"name"`
	path string
}

// Board is one tool's sessions.
type Board interface {
	sessions() (found []*Session, problems []string)
	pictures(session string) []Picture
}

func load(path string) object {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var found object
	json.Unmarshal(text, &found)
	return found
}

func glob(parts ...string) []string {
	found, _ := filepath.Glob(filepath.Join(parts...))
	return found
}

// keep describes one session; one that can't be read must not hide the rest.
func keep(name string, problems *[]string, describe func() (*Session, error)) (s *Session) {
	defer func() {
		if failure := recover(); failure != nil {
			log.Print("Could not read a session: ", failure)
			*problems, s = append(*problems, clean(name, 80)), nil
		}
	}()
	s, err := describe()
	if err != nil {
		log.Print("Could not read a session: ", err)
		*problems = append(*problems, clean(name, 80))
		return nil
	}
	return s
}

func picturesOf(paths []string) []Picture {
	found := []Picture{}
	slices.Sort(paths)
	for _, path := range slices.Compact(paths) {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			sum := sha256.Sum256([]byte(path))
			found = append(found, Picture{hex.EncodeToString(sum[:8]), seconds(info.ModTime()), base(path), path})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].At > found[j].At })
	return found[:min(kept, len(found))]
}

// ---- Claude ----

type ClaudeBoard struct {
	sync.Mutex
	readers map[string]*Reader[*Transcript] // by session, or by path for a helper
}

func (b *ClaudeBoard) transcript(session string) (*Transcript, error) {
	if !sessionID.MatchString(session) {
		return &Transcript{}, nil
	}
	r := b.readers[session]
	if r == nil || !exists(r.path) {
		paths := glob(transcripts, "*", session+".jsonl")
		if len(paths) == 0 {
			return &Transcript{}, nil
		}
		newest := slices.MaxFunc(paths, func(a, b string) int { return int(modified(a) - modified(b)) })
		r = follow(newest, func() *Transcript { return &Transcript{} })
		b.readers[session] = r
	}
	return r.read()
}

// helpers are the transcripts of helpers that did something in the last ten minutes.
func (b *ClaudeBoard) helpers(session string) []*Transcript {
	var found []*Transcript
	r := b.readers[session]
	if r == nil {
		return nil
	}
	for _, path := range glob(strings.TrimSuffix(r.path, ".jsonl"), "subagents", "agent-*.jsonl") {
		if modified(path) < now()-600 {
			continue
		}
		if b.readers[path] == nil {
			b.readers[path] = follow(path, func() *Transcript { return &Transcript{helper: true} })
		}
		if t, err := b.readers[path].read(); err == nil {
			found = append(found, t)
		}
	}
	return found
}

// ownSteps are step lists kept for a live page, by session. The page's server.py names the session it follows.
var ownSteps = remembered(8, readOwnSteps)

func readOwnSteps() map[string][]any {
	found := map[string][]any{}
	paths := glob(scratch, "claude*", "s", "*", "scratchpad", "live", "steps.json")
	sort.Slice(paths, func(i, j int) bool { return modified(paths[i]) < modified(paths[j]) })
	for _, path := range paths {
		program, _ := os.ReadFile(filepath.Join(filepath.Dir(path), "server.py"))
		if named := namedInPath.FindSubmatch(program); named != nil {
			if steps := list(load(path)["steps"]); steps != nil {
				found[string(named[1])] = steps
			}
		}
	}
	return found
}

// deskNotes are the desktop app's own records, by session.
var deskNotes = remembered(8, readDeskNotes)

func readDeskNotes() map[string]object {
	found := map[string]object{}
	for _, path := range glob(claudeDesktop, "*", "*", "local_*.json") {
		if modified(path) < now()-60*86400 {
			continue
		}
		if record := load(path); str(record["cliSessionId"]) != "" {
			found[str(record["cliSessionId"])] = record
		}
	}
	return found
}

// isMemory tells the memory plugin's own background readers apart from the person's sessions.
func isMemory(cwd string) bool { return strings.Contains(filepath.ToSlash(cwd), "/.claude-mem/") }

func (b *ClaudeBoard) sessions() (shown []*Session, problems []string) {
	b.Lock()
	defer b.Unlock()
	desk, own, seen := deskNotes(), ownSteps(), map[string]bool{}
	for _, path := range glob(claudeLive, "*.json") {
		live := load(path)
		id := str(live["sessionId"])
		if live == nil || seen[id] || !alive(int(num(live["pid"]))) || isMemory(str(live["cwd"])) || live["entrypoint"] == "sdk-cli" {
			continue
		}
		seen[id] = true
		if s := keep(first(str(live["name"]), id), &problems, func() (*Session, error) {
			t, err := b.transcript(id)
			return describeClaude(t, live, desk[id], b.helpers(id), own[id]), err
		}); s != nil {
			shown = append(shown, s)
		}
	}
	for id, record := range desk { // closed ones that still need an answer
		if seen[id] || yes(record["isArchived"]) || str(obj(record["postTurnSummary"])["needs_action"]) == "" ||
			num(record["lastActivityAt"])/1000 < now()-recent {
			continue
		}
		if s := keep(first(str(record["title"]), id), &problems, func() (*Session, error) {
			t, err := b.transcript(id)
			return describeClaude(t, nil, record, nil, nil), err
		}); s != nil && s.Waiting != nil {
			shown = append(shown, s)
		}
	}
	return shown, problems
}

func (b *ClaudeBoard) pictures(session string) []Picture {
	b.Lock()
	defer b.Unlock()
	r := b.readers[session]
	if r == nil {
		return []Picture{}
	}
	paths := slices.Clone(r.state.common.pictures)
	for _, h := range b.helpers(session) {
		paths = append(paths, h.common.pictures...)
	}
	return picturesOf(paths)
}

// ---- Codex ----

type CodexBoard struct {
	sync.Mutex
	readers  map[string]*Reader[*CodexTranscript]
	children map[string][]codexHelper
}

// query reads the newest of Codex's own databases of that name. Codex not being installed is not an error.
func query(name, question string, each func(*sql.Rows) error) error {
	paths := glob(codexHome, name+"_*.sqlite")
	if len(paths) == 0 {
		return nil
	}
	newest := slices.MaxFunc(paths, func(a, b string) int { return int(modified(a) - modified(b)) })
	where := url.URL{Scheme: "file", OmitHost: true, Path: filepath.ToSlash(newest), RawQuery: "mode=ro&_pragma=busy_timeout(2000)"}
	base, err := sql.Open("sqlite", where.String())
	if err != nil {
		return err
	}
	defer base.Close()
	rows, err := base.Query(question)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := each(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// threads lists Codex's sessions, newest first.
func threads(since float64) (found []thread, err error) {
	err = query("state", `select id, rollout_path, cwd, coalesce(nullif(name, ''), title, ''), coalesce(source, ''), coalesce(originator, ''),
		coalesce(agent_path, ''), updated_at, archived from threads where updated_at > `+strconv.Itoa(int(since))+` order by updated_at desc`,
		func(rows *sql.Rows) error {
			var t thread
			err := rows.Scan(&t.id, &t.path, &t.cwd, &t.title, &t.source, &t.originator, &t.agent, &t.updated, &t.archived)
			t.path = strings.TrimPrefix(t.path, `\\?\`)
			found = append(found, t)
			return err
		})
	return found, err
}

// inCodex says whether a transcript really lies in Codex's own folder.
func inCodex(path string) bool {
	real, err := filepath.EvalSymlinks(path)
	root, _ := filepath.EvalSymlinks(codexHome)
	return err == nil && strings.HasPrefix(real, root+string(filepath.Separator))
}

func (b *CodexBoard) follow(t thread) (*CodexTranscript, error) {
	r := b.readers[t.id]
	if r == nil || r.path != t.path {
		if !inCodex(t.path) {
			return nil, nil
		}
		r = follow(t.path, func() *CodexTranscript { return &CodexTranscript{} })
		b.readers[t.id] = r
	}
	return r.read()
}

func (b *CodexBoard) sessions() (shown []*Session, problems []string) {
	b.Lock()
	defer b.Unlock()
	all, err := threads(now() - recent)
	queued := map[string][]string{}
	if err == nil {
		err = query("queue", "select thread_id, payload_json from queued_items order by thread_id, queue_order", func(rows *sql.Rows) error {
			var id, payload, text string
			err := rows.Scan(&id, &payload)
			if found := jsonText.FindStringSubmatch(payload); found != nil {
				json.Unmarshal([]byte(found[1]), &text)
			}
			queued[id] = append(queued[id], text)
			return err
		})
	}
	if err != nil {
		log.Print("codex: ", err)
		return nil, []string{"Codex"}
	}
	b.children = map[string][]codexHelper{}
	var own []thread
	for _, t := range all {
		if t.archived {
			continue
		}
		if !strings.HasPrefix(t.source, "{") {
			own = append(own, t)
			continue
		}
		if parent := parentID.FindStringSubmatch(t.source); parent != nil && t.updated > now()-600 {
			if state, err := b.follow(t); err == nil && state != nil {
				name := []rune(strings.ReplaceAll(first(base(t.agent), "helper"), "_", " "))
				b.children[parent[1]] = append(b.children[parent[1]], codexHelper{strings.ToUpper(string(name[:1])) + string(name[1:]), state})
			}
		}
	}
	for _, t := range own {
		if s := keep(t.title, &problems, func() (*Session, error) {
			state, err := b.follow(t)
			if state == nil {
				return nil, err
			}
			return describeCodex(state, t, queued[t.id], b.children[t.id], now()-modified(t.path)), err
		}); s != nil {
			shown = append(shown, s)
		}
	}
	return shown, problems
}

func (b *CodexBoard) pictures(session string) []Picture {
	b.Lock()
	defer b.Unlock()
	r := b.readers[session]
	if r == nil {
		return []Picture{}
	}
	paths := slices.Clone(r.state.common.pictures)
	for _, h := range b.children[session] {
		paths = append(paths, h.state.common.pictures...)
	}
	return picturesOf(paths)
}

// ---- The project's own state ----

var repos = struct {
	sync.Mutex
	found map[string]*Repo
	read  map[string]float64
}{found: map[string]*Repo{}, read: map[string]float64{}}

func git(folder string, words ...string) string {
	command := exec.Command("git", append([]string{"--no-optional-locks", "-C", folder}, words...)...)
	command.WaitDelay = time.Second
	quietly(command)
	timer := time.AfterFunc(8*time.Second, func() {
		if command.Process != nil {
			command.Process.Kill()
		}
	})
	defer timer.Stop()
	text, _ := command.Output()
	return strings.TrimSpace(string(text))
}

func repo(folder string) *Repo {
	if folder == "" {
		return nil
	}
	repos.Lock()
	defer repos.Unlock()
	if repos.read[folder] > now()-10 {
		return repos.found[folder]
	}
	full, found := strings.Replace(folder, "~", home, 1), (*Repo)(nil)
	if exists(filepath.Join(full, ".git")) {
		if at, subject, ok := strings.Cut(git(full, "log", "-1", "--format=%ct %s"), " "); ok {
			when, _ := strconv.ParseFloat(at, 64)
			changed := 0
			if status := git(full, "status", "--short"); status != "" {
				changed = strings.Count(status, "\n") + 1
			}
			found = &Repo{changed, when, clean(subject, 140)}
		}
	}
	repos.found[folder], repos.read[folder] = found, now()
	return found
}
