package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

type step struct{ text, state, note string }
type helper struct {
	text, agent, state string
	at                 float64
}
type call struct {
	name  string
	given object
	at    float64
}
type wrapUp struct {
	recap, ask string
	options    []string
	at         float64
}

// Transcript is the running state of one Claude session.
type Transcript struct {
	common
	helper      bool // a helper's own transcript: every record is a side one
	title       string
	firstPrompt string
	requests    []Request // what the person asked for
	plan        []*step
	finished    ordered[float64] // step -> when it was finished, over the whole session
	tasks       ordered[*step]
	helpers     ordered[*helper] // by the call that started it
	pending     ordered[call]    // calls without a result yet
	queue       []Action         // messages waiting to be read by the session
	wrap        *wrapUp
	said        string // the last text the session wrote
	saidAt      float64
	promptAt    float64 // when the person last wrote
}

var (
	pictureNote = regexp.MustCompile(`\[Image: source: ([^\]\n]+)\]`)                    // how a pasted picture or screenshot is noted
	threadWords = regexp.MustCompile(`(?s)<message trigger="true"[^>]*>(.*?)</message>`) // a message that came through a project thread
	reportIDs   = regexp.MustCompile(`<(?:task-id|tool-use-id)>([^<]+)<`)
	taskNumber  = regexp.MustCompile(`#(\w+)`)
	agentID     = regexp.MustCompile(`agentId: (\w+)`)
)

func (t *Transcript) wants(line []byte) bool {
	return hasAny(line, `"type":"assistant"`, `"type":"user"`, `"type":"queue-operation"`, `"type":"ai-title"`,
		`"type": "assistant"`, `"type": "user"`, `"type": "queue-operation"`, `"type": "ai-title"`)
}

func (t *Transcript) setPlan(items []any, at float64) {
	t.plan = nil
	for _, i := range items {
		item := obj(i)
		if str(item["content"]) == "" {
			continue
		}
		s := &step{text: clean(str(item["content"]), 160), state: first(str(item["status"]), "pending")}
		t.plan = append(t.plan, s)
		if _, known := t.finished.get(s.text); s.state == "completed" && !known {
			t.finished.set(s.text, at)
		}
	}
}

func (t *Transcript) finish(s *step, at float64) {
	s.state = "completed"
	t.finished.set(s.text, at)
}

func (t *Transcript) updatePlan(given object, at float64) {
	if items, ok := given["items"].([]any); ok {
		t.setPlan(items, at)
		return
	}
	pick := func(v any) *step {
		if n, ok := v.(float64); ok && n >= 1 && int(n) <= len(t.plan) {
			return t.plan[int(n)-1]
		}
		return nil
	}
	for _, n := range list(given["done"]) {
		if s := pick(n); s != nil {
			t.finish(s, at)
		}
	}
	if yes(given["advance"]) {
		for _, s := range t.plan {
			if s.state == "in_progress" {
				t.finish(s, at)
			}
		}
		for _, s := range t.plan {
			if s.state == "pending" {
				s.state = "in_progress"
				break
			}
		}
	}
	if s := pick(given["start"]); s != nil {
		s.state = "in_progress"
	}
}

func (t *Transcript) feed(entry object) {
	kind, at := str(entry["type"]), stamp(entry["timestamp"])
	if t.cwd == "" {
		t.cwd = str(entry["cwd"])
	}
	switch kind {
	case "ai-title":
		t.title = clean(str(entry["aiTitle"]), 120)
	case "queue-operation":
		t.feedQueue(entry, at)
	case "assistant", "user":
		if !t.helper && yes(entry["isSidechain"]) {
			return
		}
		t.touch(at)
		message := obj(entry["message"])
		if kind == "user" {
			t.feedUser(entry, message["content"], at)
			return
		}
		if len(t.requests) > 0 {
			t.requests[len(t.requests)-1].End = at
		}
		if yes(entry["isApiErrorMessage"]) {
			t.errors++
		}
		if usage := obj(message["usage"]); usage != nil {
			n := func(key string) int64 { return int64(num(usage[key])) }
			t.use(str(message["id"]), Use{at, n("input_tokens"), n("cache_creation_input_tokens"), n("cache_read_input_tokens"), n("output_tokens")})
		}
		for _, b := range list(message["content"]) {
			block := obj(b)
			if text := str(block["text"]); block["type"] == "text" && strings.TrimSpace(text) != "" {
				t.said, t.saidAt = text, at
			} else if block["type"] == "tool_use" {
				t.feedTool(block, at)
			}
		}
	}
}

func (t *Transcript) feedQueue(entry object, at float64) {
	text := str(entry["content"])
	switch operation := str(entry["operation"]); {
	case operation == "enqueue":
		t.feedNotice(text, at) // read mid-turn, a report never becomes a user record
		t.queue = append(t.queue, Action{text, at})
	case operation != "dequeue" && operation != "remove":
		t.queue = nil
	case len(t.queue) == 0:
	case operation == "dequeue":
		t.queue = t.queue[1:]
	default:
		match := slices.IndexFunc(t.queue, func(q Action) bool { return q.Text == text })
		if match < 0 {
			match = len(t.queue) - 1
		}
		t.queue = slices.Delete(t.queue, match, match+1)
	}
}

func (t *Transcript) seeNoted(text string) {
	for _, found := range pictureNote.FindAllStringSubmatch(text, -1) {
		t.see(found[1])
	}
}

func (t *Transcript) feedUser(entry object, content any, at float64) {
	blocks, ok := content.([]any)
	if !ok {
		blocks = []any{object{"type": "text", "text": content}}
	}
	for _, b := range blocks {
		block := obj(b)
		if block["type"] == "tool_result" {
			t.feedResult(block, at)
		}
		if block["type"] != "text" {
			continue
		}
		text := str(block["text"])
		t.seeNoted(text)
		t.feedNotice(text, at)
		if found := threadWords.FindStringSubmatch(text); found != nil && strings.Contains(text, "<wake ") {
			said, _, _ := strings.Cut(found[1], "<attachment ") // the files sent along
			text = plain(said)
		}
		origin := str(obj(entry["origin"])["kind"])
		if yes(entry["isMeta"]) || yes(entry["isCompactSummary"]) || (origin != "" && origin != "human") ||
			strings.HasPrefix(strings.TrimSpace(text), "<") || strings.TrimSpace(text) == "" {
			continue
		}
		t.promptAt, t.errors = at, 0
		t.requests = append(t.requests, Request{Text: clean(text, 160), At: at})
		t.firstPrompt = first(t.firstPrompt, clean(text, 90))
	}
}

// feedNotice hears a helper report back under its own id, or under the call that started it.
func (t *Transcript) feedNotice(text string, at float64) {
	for i, part := range strings.Split(text, "<task-notification>") {
		if i == 0 {
			continue
		}
		for _, id := range reportIDs.FindAllStringSubmatch(part, -1) {
			for _, key := range t.helpers.keys {
				if h := t.helpers.at[key]; key == id[1] || h.agent == id[1] {
					h.state, h.at = "completed", at
				}
			}
		}
	}
}

func (t *Transcript) markHelper(agent, state string, at float64) {
	for _, h := range t.helpers.at {
		if h.agent != "" && h.agent == agent {
			h.state, h.at = state, at
		}
	}
}

func (t *Transcript) feedTool(block object, at float64) {
	name, given, key := str(block["name"]), obj(block["input"]), str(block["id"])
	name = name[strings.LastIndex(name, "__")+1:]
	name = strings.TrimPrefix(name, "_")
	path := str(given["file_path"])
	label := ""
	switch name {
	case "update_plan":
		t.updatePlan(given, at)
	case "TodoWrite":
		t.setPlan(list(given["todos"]), at)
	case "wrap_up":
		t.wrap = &wrapUp{clean(str(given["recap"]), 700), clean(str(given["ask"]), 500), labels(given["actions"], "label"), at}
	case "AskUserQuestion", "ExitPlanMode", "TaskCreate":
		t.pending.set(key, call{name, given, at})
	case "TaskUpdate":
		id, status := str(given["taskId"]), str(given["status"])
		if task, ok := t.tasks.get(id); ok && status == "deleted" {
			t.tasks.drop(id)
		} else if ok && status == "completed" {
			t.finish(task, at)
		} else if ok && status != "" {
			task.state = status
		}
	case "Agent":
		t.helpers.set(key, &helper{clean(first(str(given["description"]), P("Helper")), 160), "", "in_progress", at})
		t.pending.set(key, call{name, given, at})
	case "SendMessage":
		t.markHelper(str(given["to"]), "in_progress", at)
	case "TaskStop":
		t.markHelper(str(given["task_id"]), "stopped", at)
	case "Edit":
		label = "Changing {0}"
	case "Write":
		label = "Writing {0}"
	case "Read":
		label = "Reading {0}"
		t.see(path)
	case "SendUserFile":
		for _, file := range list(given["files"]) {
			t.see(str(file))
		}
	}
	if label != "" {
		if name != "Read" && path != "" {
			t.files.set(path, true)
		}
		t.act(P(label, base(path)), at)
	} else {
		t.act(str(given["description"]), at)
	}
}

// labels are the names on a question's buttons.
func labels(from any, key string) []string {
	found := []string{}
	for _, one := range list(from) {
		if o := obj(one); o != nil {
			found = append(found, clean(str(o[key]), 60))
		}
	}
	return found
}

func (t *Transcript) feedResult(block object, at float64) {
	text := str(block["content"])
	if parts := list(block["content"]); parts != nil {
		var all []string
		for _, p := range parts {
			if part := obj(p); part != nil {
				all = append(all, str(part["text"]))
			}
		}
		text = strings.Join(all, " ")
	}
	t.seeNoted(text)
	failed := yes(block["is_error"])
	if failed {
		t.errors++
	} else {
		t.errors = 0
	}
	id := str(block["tool_use_id"])
	asked, ok := t.pending.get(id)
	if !ok {
		return
	}
	t.pending.drop(id)
	switch asked.name {
	case "TaskCreate":
		if number := taskNumber.FindStringSubmatch(text); number != nil {
			t.tasks.set(number[1], &step{text: clean(str(asked.given["subject"]), 160), state: "pending"})
		}
	case "Agent":
		h := t.helpers.at[id]
		h.agent = ""
		if found := agentID.FindStringSubmatch(text); found != nil {
			h.agent = found[1]
		}
		if !strings.Contains(text, "launched successfully") { // it ran to the end, or never started
			h.state, h.at = "completed", at
			if failed {
				h.state = "stopped"
			}
		}
	}
}

// waitingFor is what this session needs from the person, or nil.
func waitingFor(t *Transcript, live, note object, idle bool) *Waiting {
	for _, asked := range t.pending.values() {
		switch asked.name {
		case "AskUserQuestion":
			w := &Waiting{At: asked.at, Options: []string{}}
			var texts []string
			for i, q := range list(asked.given["questions"]) {
				texts = append(texts, clean(str(obj(q)["question"]), 300))
				if i == 0 {
					w.Options = labels(obj(q)["options"], "label")
				}
			}
			w.Text = strings.Join(texts, " ")
			return w
		case "ExitPlanMode":
			return &Waiting{P("Read its plan and approve it."), asked.at, []string{}}
		}
	}
	if status := str(live["status"]); status != "busy" && status != "idle" && status != "shell" && status != "" {
		w := &Waiting{P("It is waiting for you to allow a step."), num(live["statusUpdatedAt"]) / 1000, []string{}}
		if need := clean(str(live["waitingFor"]), 200); need != "" {
			w.Text = P("It is waiting for you: {0}", need)
		}
		if w.At == 0 {
			w.At = t.lastAt
		}
		return w
	}
	if !idle {
		return nil
	}
	if t.wrap != nil && t.wrap.at >= t.promptAt {
		if t.wrap.ask != "" {
			return &Waiting{t.wrap.ask, t.wrap.at, t.wrap.options}
		}
	} else if ask := closingQuestion(t.said); ask != "" && t.saidAt >= t.promptAt {
		return &Waiting{ask, t.saidAt, []string{}}
	}
	if need := str(note["needs_action"]); need != "" {
		return &Waiting{clean(need, 500), t.lastAt, []string{}}
	}
	return nil
}

// describeClaude turns what is known about a session into what the page shows. live is nil for a closed one.
func describeClaude(t *Transcript, live, desk object, helpers []*Transcript, ownSteps []any) *Session {
	idle := live == nil || live["status"] == "idle"
	note := obj(desk["postTurnSummary"])
	if last := str(desk["lastAssistantUuid"]); last != "" && str(note["summarizes_uuid"]) != last {
		note = nil // the app's note counts only while it is about the newest reply
	}
	s := &Session{Open: live != nil, Waiting: waitingFor(t, live, note, idle), Now: []Step{}, Queued: []Step{}, Done: []Step{}, State: "working"}

	steps, own := append(slices.Clone(t.plan), t.tasks.values()...), false
	if len(ownSteps) > 0 {
		steps, own = nil, true
		names := map[string]string{"done": "completed", "now": "in_progress"}
		for _, i := range ownSteps {
			if item := obj(i); item != nil {
				steps = append(steps, &step{clean(str(item["name"]), 160), first(names[str(item["state"])], "pending"), clean(str(item["note"]), 60)})
			}
		}
	}
	for _, i := range steps {
		if i.state == "in_progress" {
			s.Now = append(s.Now, Step{Text: i.text, Note: i.note})
		} else if i.state == "pending" {
			s.Queued = append(s.Queued, Step{Text: i.text, Note: i.note})
		}
	}
	if idle { // nothing is running, so an open step is unfinished, not in progress
		for i := range s.Now {
			s.Now[i].Note = P("Not marked finished")
		}
		s.Now, s.Queued = []Step{}, append(s.Now, s.Queued...)
	} else {
		since := num(live["startedAt"]) / 1000
		for _, h := range t.helpers.values() {
			if !own && h.state == "in_progress" && h.at >= since {
				s.Now = append(s.Now, Step{Text: h.text})
			}
		}
		for _, m := range t.queue {
			if m.At >= since && !strings.HasPrefix(strings.TrimSpace(m.Text), "<") {
				s.Queued = append(s.Queued, Step{Text: first(clean(m.Text, 160), P("A message you sent")), Note: P("Not read yet")})
			}
		}
	}

	if own {
		for _, i := range steps {
			if i.state == "completed" {
				s.Done = append(s.Done, Step{Text: i.text, Note: i.note})
			}
		}
	} else {
		s.Done = t.finishedSteps(append(slices.Clone(s.Now), s.Queued...))
	}
	if n := len(t.requests); n > 0 && len(steps)+len(s.Done)+len(s.Now) == 0 { // no step list at all: show what the person asked for
		for i, r := range t.requests {
			if r.End > 0 && (idle || i < n-1) {
				s.Done = append(s.Done, Step{Text: r.Text, At: r.End})
			}
		}
	}
	if n := len(t.requests); n > 0 && !idle && !own && len(s.Now) == 0 { // busy between steps
		s.Now = []Step{{Text: t.requests[n-1].Text}}
	}

	s.LastAt = t.lastAt
	acts := [][]Action{t.actions}
	for _, h := range helpers {
		s.LastAt = max(s.LastAt, h.lastAt)
		acts = append(acts, h.actions)
	}
	s.Actions = newestActions(acts...)
	name := str(live["name"])
	if name == "" || live["nameSource"] == "derived" {
		name = first(str(desk["title"]), t.title, t.firstPrompt, name, P("Untitled session"))
	}
	s.Title = clean(name, 120)
	s.ID = first(str(live["sessionId"]), str(desk["cliSessionId"]))
	s.Project, s.Folder = projectOf(first(str(live["cwd"]), str(desk["cwd"])))
	if idle {
		s.State = "idle"
		s.Recap = clean(t.said, 400)
		if t.wrap != nil && t.wrap.at >= t.promptAt {
			s.Recap = t.wrap.recap
		}
	}
	if s.Waiting != nil {
		s.State = "waiting"
	}
	if s.State == "working" {
		s.Stuck = t.stuck(s.LastAt)
	}
	host := first(str(live["hostSessionId"]), str(desk["sessionId"]))
	s.Where = map[string]string{"claude-desktop": P("Desktop app"), "claude-vscode": "VS Code", "cli": P("Terminal")}[str(live["entrypoint"])]
	s.Link = claudeLink(host)
	if s.Where == "VS Code" {
		seat := seatOf(str(live["cwd"]), filepath.Join(home, ".claude", "ide"))
		s.seat, s.Where, s.Link = &seat, seat.name, seat.claudeLink(s.ID)
	}
	if s.Where == "" && host != "" {
		s.Where = P("Desktop app")
	}
	s.Where = first(s.Where, "Claude Code")
	return s
}

func claudeLink(host string) string {
	if host == "" {
		return ""
	}
	return "claude://claude.ai/epitaxy/" + host
}

// finishedSteps are the finished plan steps, tasks and helpers, oldest first, without those open again.
func (t *Transcript) finishedSteps(open []Step) []Step {
	found := ordered[float64]{}
	for _, k := range t.finished.keys {
		found.set(k, t.finished.at[k])
	}
	for _, h := range t.helpers.values() {
		if h.state == "completed" {
			found.set(h.text, max(h.at, found.at[h.text]))
		}
	}
	for _, o := range open {
		found.drop(o.Text)
	}
	done := []Step{}
	for _, k := range found.keys {
		done = append(done, Step{Text: k, At: found.at[k]})
	}
	sort.SliceStable(done, func(i, j int) bool { return done[i].At < done[j].At })
	return done
}
