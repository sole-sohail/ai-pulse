package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// CodexTranscript is the running state of one Codex session. Codex keeps no step list, so its steps are the person's
// requests: each one finished, running or queued.
type CodexTranscript struct {
	common
	turn     *Request // the running request
	stopped  *Request // the last request, if it was interrupted
	finished []Request
	asks     []Waiting // questions not answered yet
	said     string
	saidAt   float64
	total    float64 // tokens counted so far
}

const (
	codexQuiet = 1800 // seconds: a request silent for this long is no longer called running
	unnamedRun = "\x1fScheduled or follow-up run"
)

var (
	appMark  = regexp.MustCompile(`::[\w-]+\{(?:[^{}]*?\btitle="([^"]*)")?[^{}]*\}`)
	program  = regexp.MustCompile(`^\s*([\w./-]+)(?:\s+([a-z][a-z-]*)(?:\s|$))?`)
	stageSet = regexp.MustCompile(`^(cd|set|unset|export|if|for|while|echo|printf|source)$`)
)

func (t *CodexTranscript) wants(line []byte) bool {
	// "compacted" records are copies of the whole conversation, many megabytes each
	return !hasAny(line[:min(200, len(line))], `"type":"compacted"`) &&
		hasAny(line, `"item_completed"`, `"task_started"`, `"task_complete"`, `"turn_aborted"`, `"request_user_input`, `"token_count"`, `"session_meta"`)
}

// plain turns the app's own marks, ::name{title="…"}, into their title.
func plain(text string) string {
	return strings.TrimSpace(html.UnescapeString(appMark.ReplaceAllString(text, "$1")))
}

// requestText is what the person typed, without the file list and tags the app puts around it.
func requestText(text string) string {
	if _, after, ok := strings.Cut(text, "## My request:"); ok {
		text = after
	}
	if strings.HasPrefix(strings.TrimSpace(text), "<") {
		return ""
	}
	return clean(strings.TrimRight(strings.ReplaceAll(plain(text), "\\\n", "\n"), `\`), 160)
}

// commandText names the program only: a full command line can hold a password.
func commandText(item object) string {
	for _, p := range list(item["parsed_cmd"]) {
		switch part := obj(p); {
		case part["type"] == "read" && str(part["name"]) != "":
			return P("Reading {0}", base(str(part["name"])))
		case part["type"] == "search":
			return P("Searching the files")
		case part["type"] == "list_files":
			return P("Listing files")
		}
	}
	line := ""
	if command := list(item["command"]); len(command) > 0 {
		line = str(command[len(command)-1])
	}
	words := program.FindStringSubmatch(line)
	if head, _, _ := strings.Cut(line, " "); words == nil || strings.Contains(head, "=") {
		return P("Running a command")
	}
	if stageSet.MatchString(words[1]) {
		return "" // only sets the stage for the real command
	}
	return P("Running {0}", clean(base(words[1])+" "+words[2], 52))
}

func contentText(item object) string {
	var all []string
	for _, c := range list(item["content"]) {
		if part := obj(c); part != nil {
			all = append(all, str(part["text"]))
		}
	}
	return strings.Join(all, " ")
}

func (t *CodexTranscript) act(text string, at float64) {
	if n := len(t.actions); n == 0 || t.actions[n-1].Text != clean(text, 160) {
		t.common.act(text, at)
	}
}

func (t *CodexTranscript) feed(entry object) {
	given := obj(entry["payload"])
	kind, at := str(given["type"]), stamp(entry["timestamp"])
	if entry["type"] == "session_meta" && t.cwd == "" {
		t.cwd = str(given["cwd"])
	}
	switch {
	case kind == "token_count":
		t.count(obj(given["info"]), str(entry["timestamp"]), at)
		return
	case kind == "task_started":
		t.turn, t.stopped, t.errors = &Request{At: at}, nil, 0
	case kind == "task_complete":
		if t.turn != nil {
			t.finished = append(t.finished, Request{first(t.turn.Text, unnamedRun), t.turn.At, at})
		}
		t.turn, t.said, t.saidAt = nil, plain(str(given["last_agent_message"])), at
	case kind == "turn_aborted":
		t.stopped, t.turn = t.turn, nil
	case kind == "function_call" && strings.HasPrefix(str(given["name"]), "request_user_input"):
		t.ask(str(given["arguments"]), at)
	case kind == "item_completed" && obj(given["item"]) != nil:
		t.item(obj(given["item"]), at)
	default:
		return
	}
	t.touch(at)
}

// count reads the running total, which is written down more than once.
func (t *CodexTranscript) count(info object, stamp string, at float64) {
	last, total := obj(info["last_token_usage"]), num(obj(info["total_token_usage"])["total_tokens"])
	if last == nil || total == t.total {
		return
	}
	t.total = total
	n := func(key string) int64 { return int64(num(last[key])) }
	cached, written := n("cached_input_tokens"), n("cache_write_input_tokens")
	t.use(fmt.Sprint(stamp, total), Use{at, max(0, n("input_tokens")-cached-written), written, cached, n("output_tokens")})
}

func (t *CodexTranscript) ask(arguments string, at float64) {
	var given object
	if json.Unmarshal([]byte(arguments), &given) != nil {
		return
	}
	for _, q := range list(given["questions"]) {
		question := obj(q)
		if question == nil {
			continue
		}
		options := []string{}
		for _, o := range list(question["options"]) {
			if label := first(str(o), str(obj(o)["label"])); label != "" {
				options = append(options, clean(label, 60))
			}
		}
		t.asks = append(t.asks, Waiting{clean(first(str(question["title"]), str(question["question"])), 500), at, options})
	}
}

func (t *CodexTranscript) item(item object, at float64) {
	switch str(item["type"]) {
	case "UserMessage":
		t.asks = nil
		if t.turn != nil && t.turn.Text == "" {
			t.turn.Text = requestText(contentText(item))
		}
	case "AgentMessage":
		if item["phase"] == "commentary" {
			t.act(plain(contentText(item)), at)
		}
	case "CommandExecution":
		if t.errors++; item["status"] != "failed" {
			t.errors = 0
		}
		t.act(commandText(item), at)
	case "McpToolCall":
		t.act(str(obj(item["arguments"])["title"]), at)
	case "FileChange":
		var names []string
		for path := range obj(item["changes"]) {
			names = append(names, path)
			t.files.set(path, true)
		}
		sort.Strings(names)
		if len(names) == 1 {
			t.act(P("Changing {0}", base(names[0])), at)
		} else if len(names) > 1 {
			t.act(P("Changing {0} and {1} more", base(names[0]), len(names)-1), at)
		}
	case "Extension":
		if item["kind"] == "web.search" {
			t.act(P("Searching the web"), at)
		}
	case "ImageView":
		path := str(item["path"])
		if link, err := url.Parse(path); err == nil && link.Scheme == "file" {
			path = link.Path
			if drive := strings.TrimPrefix(path, "/"); filepath.VolumeName(drive) != "" {
				path = filepath.FromSlash(drive) // file:///C:/… on Windows
			}
		}
		t.see(path)
		t.act(P("Looking at {0}", base(path)), at)
	}
}

type thread struct {
	id, path, cwd, title, source, originator, agent string
	updated                                         float64
	archived                                        bool
}
type codexHelper struct {
	name  string
	state *CodexTranscript
}

func codexLink(id string) string { return "codex://threads/" + id }

func codexProject(cwd string) (string, string) {
	if strings.Contains(strings.ReplaceAll(cwd, `\`, "/"), "/Documents/Codex/") {
		return P("No project folder"), ""
	}
	return projectOf(cwd)
}

func describeCodex(t *CodexTranscript, th thread, queued []string, helpers []codexHelper, quiet float64) *Session {
	working := t.turn != nil && quiet < codexQuiet
	s := &Session{ID: th.id, Title: first(requestText(th.title), P("Untitled session")), Where: P("Codex app"), State: "idle", Open: true,
		Now: []Step{}, Queued: []Step{}, Done: []Step{}, Link: codexLink(th.id), LastAt: t.lastAt}
	s.Project, s.Folder = codexProject(th.cwd)
	if strings.Contains(strings.ToLower(th.originator), "vscode") {
		seat := seatOf(strings.TrimPrefix(th.cwd, `\\?\`), filepath.Join(home, ".claude", "ide"))
		s.seat, s.Where, s.Link = &seat, seat.name, seat.codexLink(th.id)
	} else if th.source == "cli" {
		s.Where = P("Terminal")
	}
	if s.LastAt == 0 {
		s.LastAt = th.updated
	}
	acts := [][]Action{t.actions}
	if working {
		s.State = "working"
		s.Now = append(s.Now, Step{Text: first(t.turn.Text, unnamedRun)})
	}
	for _, h := range helpers {
		if working && h.state.turn != nil {
			s.Now = append(s.Now, Step{Text: h.name, Note: P("Helper")})
		}
		s.LastAt = max(s.LastAt, h.state.lastAt)
		acts = append(acts, h.state.actions)
	}
	s.Actions = newestActions(acts...)
	unfinished := t.stopped
	if unfinished == nil && !working {
		unfinished = t.turn
	}
	if unfinished != nil && unfinished.Text != "" {
		s.Queued = append(s.Queued, Step{Text: unfinished.Text, Note: P("Not marked finished")})
	}
	for _, text := range queued {
		s.Queued = append(s.Queued, Step{Text: first(requestText(text), P("A message you sent")), Note: P("Not sent yet")})
	}
	for _, r := range t.finished {
		s.Done = append(s.Done, Step{Text: r.Text, At: r.End})
	}
	if len(t.asks) > 0 {
		var texts []string
		for _, a := range t.asks {
			texts = append(texts, a.Text)
		}
		s.Waiting = &Waiting{strings.Join(texts, " "), t.asks[0].At, t.asks[0].Options}
	} else if ask := closingQuestion(t.said); ask != "" && t.turn == nil {
		s.Waiting = &Waiting{ask, t.saidAt, []string{}}
	}
	if !working {
		s.Recap = clean(t.said, 400)
	}
	if s.Waiting != nil {
		s.State = "waiting"
	}
	if s.State == "working" {
		s.Stuck = t.stuck(s.LastAt)
	}
	return s
}
