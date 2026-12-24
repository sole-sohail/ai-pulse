package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func ts(n int) string { return fmt.Sprintf("2026-12-24T10:00:%02d.000Z", n) }
func tool(n int, name string, given object) object {
	return object{"type": "assistant", "timestamp": ts(n), "message": object{"content": []any{object{"type": "tool_use", "id": fmt.Sprint("t", n), "name": name, "input": given}}}}
}
func result(n int, key, text string, failed bool) object {
	return object{"type": "user", "timestamp": ts(n), "message": object{"content": []any{object{"type": "tool_result", "tool_use_id": key, "content": text, "is_error": failed}}}}
}
func person(n int, text string) object {
	return object{"type": "user", "timestamp": ts(n), "message": object{"content": text}}
}
func says(n int, text string) object {
	return object{"type": "assistant", "timestamp": ts(n), "message": object{"content": []any{object{"type": "text", "text": text}}}}
}

const planTool = "mcp__ccd_turn__update_plan"

var steps = object{"items": []any{object{"content": "A", "status": "in_progress"}, object{"content": "B", "status": "pending"}, object{"content": "C", "status": "pending"}}}

func fed(entries []object) *Transcript {
	t := &Transcript{}
	for _, e := range entries {
		text, _ := json.Marshal(e) // as read from a file
		var entry object
		json.Unmarshal(text, &entry)
		t.feed(entry)
	}
	return t
}
func show(status string, entries ...object) *Session {
	return describeClaude(fed(entries), object{"status": status, "cwd": "/x", "sessionId": "s"}, nil, nil, nil)
}
func brief(s *Session) string {
	names := func(all []Step) string {
		var found []string
		for _, i := range all {
			found = append(found, say(i.Text))
		}
		return strings.Join(found, ",")
	}
	ask := ""
	if s.Waiting != nil {
		ask = say(s.Waiting.Text)
	}
	return s.State + " done:" + names(s.Done) + " now:" + names(s.Now) + " queued:" + names(s.Queued) + " ask:" + ask
}

func TestClaude(t *testing.T) {
	ask := tool(1, "AskUserQuestion", object{"questions": []any{object{"question": "Which?", "options": []any{object{"label": "One"}}}}})
	wrap := tool(1, "mcp__ccd_turn__wrap_up", object{"recap": "r", "ask": "Go on?"})
	run := []object{tool(1, "Agent", object{"description": "Review"}), result(2, "t1", "Async agent launched successfully. agentId: abc1 (x)", false)}
	report := "<task-notification><task-id>abc1</task-id></task-notification>"
	enqueue := func(text string) object {
		return object{"type": "queue-operation", "operation": "enqueue", "timestamp": ts(3), "content": text}
	}
	for name, c := range map[string]struct {
		status  string
		entries []object
		want    string
	}{
		"plan advances":              {"busy", []object{tool(1, planTool, steps), tool(2, planTool, object{"advance": true})}, "working done:A now:B queued:C ask:"},
		"plan by number":             {"busy", []object{tool(1, planTool, steps), tool(2, planTool, object{"done": []int{1, 2}, "start": 3})}, "working done:A,B now:C queued: ask:"},
		"finished survives new plan": {"busy", []object{tool(1, planTool, steps), tool(2, planTool, object{"advance": true}), tool(3, planTool, object{"items": []any{object{"content": "D", "status": "in_progress"}}})}, "working done:A now:D queued: ask:"},
		"stopped claims no progress": {"idle", []object{tool(1, planTool, steps)}, "idle done: now: queued:A,B,C ask:"},
		"question waits":             {"busy", []object{ask}, "waiting done: now: queued: ask:Which?"},
		"question answered":          {"busy", []object{ask, result(2, "t1", "One", false)}, "working done: now: queued: ask:"},
		"wrap-up asks":               {"idle", []object{wrap}, "waiting done: now: queued: ask:Go on?"},
		"wrap-up answered":           {"idle", []object{wrap, person(2, "yes")}, "idle done: now: queued: ask:"},
		"closing question":           {"idle", []object{person(1, "hi"), says(2, "Done.\n\nShall I **push** it?")}, "waiting done:hi now: queued: ask:Shall I push it?"},
		"not a closing question":     {"idle", []object{person(1, "hi"), says(2, "Why? Because.")}, "idle done:hi now: queued: ask:"},
		"permission":                 {"waiting", []object{says(1, "x")}, "waiting done: now: queued: ask:It is waiting for you to allow a step."},
		"helper runs":                {"busy", run, "working done: now:Review queued: ask:"},
		"helper reports":             {"busy", append(run[:2:2], person(3, report)), "working done:Review now: queued: ask:"},
		"helper reports mid-turn":    {"busy", append(run[:2:2], enqueue(report)), "working done:Review now: queued: ask:"},
		"helper resumed":             {"busy", append(run[:2:2], person(3, report), tool(4, "SendMessage", object{"to": "abc1"})), "working done: now:Review queued: ask:"},
		"requests without steps":     {"busy", []object{person(1, "First"), says(2, "ok"), person(3, "Second"), says(4, "on it")}, "working done:First now:Second queued: ask:"},
		"queued message":             {"busy", []object{enqueue("also this")}, "working done: now: queued:also this ask:"},
		"queued report is hidden":    {"busy", []object{enqueue("<task-notification>x")}, "working done: now: queued: ask:"},
		"queue read":                 {"busy", []object{enqueue("also this"), {"type": "queue-operation", "operation": "dequeue"}}, "working done: now: queued: ask:"},
	} {
		if got := brief(show(c.status, c.entries...)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

func TestOwnStepsWinAndOldNoteIsIgnored(t *testing.T) {
	own := []any{object{"name": "X", "state": "done", "note": "Finished 11:20"}, object{"name": "Y", "state": "now"}, object{"name": "Z", "state": "next"}}
	s := describeClaude(&Transcript{}, object{"status": "busy", "cwd": "/x"}, nil, nil, own)
	if brief(s) != "working done:X now:Y queued:Z ask:" || s.Done[0].Note != "Finished 11:20" {
		t.Error(brief(s), s.Done)
	}
	desk := object{"lastAssistantUuid": "new", "postTurnSummary": object{"needs_action": "Restart", "summarizes_uuid": "old"}}
	if s := describeClaude(&Transcript{}, object{"status": "idle", "cwd": "/x"}, desk, nil, nil); s.Waiting != nil {
		t.Error("an old note still asks")
	}
}

func TestStuckAfterFailuresInARow(t *testing.T) {
	entries := []object{person(1, "Fix it")}
	for i := range manyErrs {
		entries = append(entries, result(2+i, "x", "Exit code 1", true))
	}
	at := now()
	if got := fed(entries).stuck(at); say(got) != "Failures in a row: 4" {
		t.Error(got)
	}
	if got := fed(append(entries, result(9, "x", "ok", false))).stuck(at); got != "" {
		t.Error("still stuck after a success:", got)
	}
	if got := say((&common{}).stuck(at - 900)); got != "No sign of life for 15 min" {
		t.Error(got)
	}
}

func TestPicturesAreRememberedOnce(t *testing.T) {
	dir := t.TempDir()
	x, y := filepath.Join(dir, "x.png"), filepath.Join(dir, "y.jpg")
	got := fed([]object{tool(1, "Read", object{"file_path": x}), tool(2, "Read", object{"file_path": filepath.Join(dir, "a.txt")}),
		person(3, "look [Image: source: "+y+"]"), tool(4, "Read", object{"file_path": x})}).pictures
	if !reflect.DeepEqual(got, []string{y, x}) {
		t.Error(got)
	}
}

func TestReaderWaitsForTheWholeLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.jsonl")
	line, _ := json.Marshal(tool(1, planTool, steps))
	line = append(line, '\n')
	os.WriteFile(path, line[:40], 0o600)
	r := follow(path, func() *Transcript { return &Transcript{} })
	if s, err := r.read(); err != nil || len(s.plan) != 0 {
		t.Fatal(s.plan, err)
	}
	os.WriteFile(path, line, 0o600)
	if s, _ := r.read(); len(s.plan) != 3 {
		t.Error(s.plan)
	}
}

func event(n int, payload object) object {
	return object{"timestamp": ts(n), "type": "event_msg", "payload": payload}
}
func codexUser(n int, text string) object {
	return event(n, object{"type": "item_completed", "item": object{"type": "UserMessage", "content": []any{object{"type": "text", "text": text}}}})
}
func codexState(entries ...object) *CodexTranscript {
	state := &CodexTranscript{}
	for _, e := range entries {
		state.feed(e)
	}
	return state
}

func TestCodex(t *testing.T) {
	start := []object{event(1, object{"type": "task_started"}), codexUser(2, "# Files mentioned by the user:\n\n## My request:\nFix it")}
	ask := object{"timestamp": ts(3), "type": "response_item", "payload": object{"type": "function_call", "name": "request_user_input_async",
		"arguments": `{"questions":[{"title":"Which branch?","options":["a","b"]}]}`}}
	with := func(more ...object) []object { return append(start[:2:2], more...) }
	for name, c := range map[string]struct {
		entries []object
		queued  []string
		quiet   float64
		want    string
	}{
		"running":     {start, nil, 0, "working done: now:Fix it queued: ask:"},
		"finished":    {with(event(4, object{"type": "task_complete", "last_agent_message": "Fixed."})), nil, 0, "idle done:Fix it now: queued: ask:"},
		"asks":        {with(ask), nil, 0, "waiting done: now:Fix it queued: ask:Which branch?"},
		"answered":    {with(ask, codexUser(4, "<send_user_message_question_reply>a")), nil, 0, "working done: now:Fix it queued: ask:"},
		"interrupted": {with(event(3, object{"type": "turn_aborted"})), nil, 0, "idle done: now: queued:Fix it ask:"},
		"silent":      {start, nil, 99999, "idle done: now: queued:Fix it ask:"},
		"queued":      {start, []string{"then this"}, 0, "working done: now:Fix it queued:then this ask:"},
	} {
		if got := brief(describeCodex(codexState(c.entries...), thread{id: "i", cwd: "/x", title: "t"}, c.queued, nil, c.quiet)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

func TestWords(t *testing.T) {
	if got := plain(`::browser-complete{title="Opened it"}`); got != "Opened it" {
		t.Error(got)
	}
	if got := plain("Done.\n::git-commit{cwd=\"/x\"}"); got != "Done." {
		t.Error(got)
	}
	run := func(line string) string { return say(commandText(object{"command": []any{"bash", "-lc", line}})) }
	if got := run("git status -sb"); got != "Running git status" {
		t.Error(got)
	}
	if got := run("mysql -phunter2") + run("TOKEN=hunter2 curl x") + run("sshpass -p hunter2 ssh"); strings.Contains(got, "hunter2") {
		t.Error("shows a password:", got)
	}
}

func reply(n int, id string, made float64) object {
	return object{"type": "assistant", "timestamp": ts(n), "message": object{"id": id, "usage": object{"input_tokens": 1.0, "output_tokens": made}}}
}

func TestInstalled(t *testing.T) {
	folder := t.TempDir()
	program, trace := filepath.Join(folder, "Claude.app"), filepath.Join(folder, "old-session")
	os.WriteFile(trace, nil, 0o600)
	os.Chtimes(trace, time.Now(), time.Now().Add(-48*time.Hour))
	if onComputer([]string{program}, trace) {
		t.Error("old sessions count as an installed program")
	}
	os.Chtimes(trace, time.Now(), time.Now())
	if !onComputer([]string{program}, trace) {
		t.Error("a program in use is not recognised")
	}
	os.Remove(trace)
	os.Mkdir(program, 0o700)
	if !onComputer([]string{program}, trace) {
		t.Error("the program is not found")
	}
}

func TestHistory(t *testing.T) {
	before := installed
	installed = func() map[string]bool { return map[string]bool{"claude": true} }
	defer func() { installed = before }()
	past := func(id string, entries ...object) *Past {
		s := fed(entries)
		return &Past{ID: id, Tool: "claude", Title: s.firstPrompt, First: s.firstAt, Last: s.lastAt, Asked: s.requests, Finished: s.finishedSteps(nil), Files: s.files.keys, Uses: s.uses}
	}
	talk := []object{person(1, "Fix the login page"), reply(2, "m1", 5), reply(3, "m1", 9), tool(4, "Edit", object{"file_path": "/x/login.css"})}
	h := &History{past: map[string]*Past{
		"a": past("a", talk...),
		"b": past("b", append(talk[:4:4], reply(5, "m2", 3))...), // a copy of the conversation, carried on
	}}
	made := map[string]int64{}
	for _, row := range h.usage(366).Rows {
		made[row.ID] += row.Made
	}
	if made["a"]+made["b"] != 12 { // m1 once, at its last count, and m2
		t.Error("a reply counts more than once:", made)
	}
	day := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC).Local().Format(time.DateOnly)
	if got := h.day(day, nil).Projects; len(got) != 1 || got[0].Done[0].Text != "Fix the login page" {
		t.Error(got)
	}
	for asked, want := range map[string]int{"LOGIN fix": 2, "login.css": 2, "login nowhere": 0, "": 2} {
		if got := h.search(asked, "claude").Sessions; len(got) != want {
			t.Errorf("%q found %d, want %d", asked, len(got), want)
		}
	}
	installed = func() map[string]bool { return map[string]bool{"codex": true} }
	if len(h.search("", "").Sessions)+len(h.usage(366).Rows)+len(h.day(day, nil).Projects) > 0 {
		t.Error("shows a tool that isn't installed")
	}
}

func TestAlertsAreNewsOnce(t *testing.T) {
	ask := func(texts ...string) []Alert {
		sessions := []*Session{{ID: "s", Project: "Shop", State: "working", Stuck: "4 failures in a row", Title: "Import"}}
		for _, text := range texts {
			sessions = append(sessions, &Session{ID: "w", Project: "Shop", State: "waiting", Waiting: &Waiting{Text: text}})
		}
		return alertsOf(map[string][]*Session{"claude": sessions})
	}
	w, told := Watch{}, map[string]bool{}
	news := func(all []Alert) (count int) {
		w.look(all)
		for _, a := range w.now() {
			if a.NewAt > 0 && !told[a.Key] {
				told[a.Key] = true
				count++
			}
		}
		return count
	}
	for i, step := range []struct {
		all  []Alert
		want int
	}{{ask("Old?"), 0}, {ask("Old?"), 0}, {ask("Old?", "New?"), 0}, {ask("Old?", "New?"), 1}, {ask("Old?", "New?"), 0}, {ask("Brief?"), 0}, {ask(), 0}} {
		if got := news(step.all); got != step.want {
			t.Errorf("look %d gave %d notifications, want %d", i, got, step.want)
		}
	}
}

func TestIconIsAPicture(t *testing.T) {
	for _, count := range []int{0, 1, 12, 500} {
		icon, err := png.Decode(bytes.NewReader(drawIcon(count)))
		if err != nil || icon.Bounds().Dx() != 32 {
			t.Error(count, err)
		}
		if folder := os.Getenv("SHOW_ICONS"); folder != "" {
			os.WriteFile(filepath.Join(folder, fmt.Sprintf("icon-%d.png", count)), drawIcon(count), 0o600)
		}
	}
}

func TestSeat(t *testing.T) {
	notes := t.TempDir()
	note := func(name string, pid int, ide string, folders ...any) {
		text, _ := json.Marshal(object{"pid": pid, "ideName": ide, "workspaceFolders": folders})
		os.WriteFile(filepath.Join(notes, name+".lock"), text, 0o600)
	}
	at := func(parts ...string) string { return filepath.Join(append([]string{home, "work"}, parts...)...) }
	note("1", os.Getpid(), "Visual Studio Code", at("shop"))
	note("2", os.Getpid(), "Cursor", at("site"))
	note("3", os.Getpid(), "Visual Studio Code", at("both"), at("more"))
	note("4", 0, "Cursor", at("gone"))
	for cwd, want := range map[string]string{
		at("shop", "api"): "VS Code " + at("shop") + " true",
		at("site"):        "Cursor " + at("site") + " true",
		at("both"):        "VS Code  true",
		at("gone"):        "VS Code " + at("gone") + " false",
		at("shopping"):    "VS Code " + at("shopping") + " false",
	} {
		s := seatOf(cwd, notes)
		if got := fmt.Sprint(s.name, " ", s.folder, " ", s.shown); got != want {
			t.Errorf("%s: %s, not %s", cwd, got, want)
		}
	}
	if link := (Seat{Editor: editors[2]}).claudeLink("a&b"); link != "cursor://anthropic.claude-code/open?session=a%26b" {
		t.Error(link)
	}
}
