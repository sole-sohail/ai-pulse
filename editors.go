package main

import (
	"errors"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Editor is a program whose extension runs sessions inside one of its windows.
type Editor struct {
	name   string // as shown
	app    string // as the system and Claude's own notes call it
	scheme string // its links
}

var editors = []Editor{{"VS Code", "Visual Studio Code", "vscode"}, {"VS Code Insiders", "Visual Studio Code - Insiders", "vscode-insiders"},
	{"Cursor", "Cursor", "cursor"}, {"Windsurf", "Windsurf", "windsurf"}}

// Seat is the editor window a session belongs to.
type Seat struct {
	Editor
	folder string // what that window shows, or empty if opening it could start a second window
	shown  bool   // the window is open now
}

// seatOf finds the window for a folder in the notes Claude's extension keeps about open windows.
func seatOf(cwd, notes string) Seat {
	best, length := Seat{editors[0], cwd, false}, 0
	for _, file := range glob(filepath.Join(notes, "*.lock")) {
		note := load(file)
		if !alive(int(num(note["pid"]))) {
			continue
		}
		folders := list(note["workspaceFolders"])
		for _, one := range folders {
			folder := str(one)
			inside := within(cwd, folder)
			if folder == "" || !inside || len(folder) <= length {
				continue
			}
			for _, e := range editors {
				if e.app == str(note["ideName"]) {
					best, length = Seat{e, folder, true}, len(folder)
					if len(folders) > 1 {
						best.folder = "" // a saved workspace: its folder alone would open in a window of its own
					}
				}
			}
		}
	}
	return best
}

// within ignores case, as Windows writes the same drive both ways.
func within(path, folder string) bool {
	return len(path) >= len(folder) && strings.EqualFold(path[:len(folder)], folder) &&
		(len(path) == len(folder) || path[len(folder)] == filepath.Separator)
}

func (s Seat) claudeLink(id string) string {
	return s.scheme + "://anthropic.claude-code/open?session=" + url.QueryEscape(id)
}
func (s Seat) codexLink(id string) string {
	return s.scheme + "://openai.chatgpt/local/" + url.PathEscape(id)
}

// openInEditor brings the session's window to the front, then its conversation. An editor hands a link to the window used last.
func openInEditor(tool, id string) error {
	for _, s := range readAll().sessions[tool] {
		if s.ID != id || s.seat == nil {
			continue
		}
		if s.seat.folder != "" && exists(s.seat.folder) {
			command := openFolder(s.seat.Editor, s.seat.folder)
			quietly(command)
			if err := command.Start(); err != nil {
				return err
			}
			go command.Wait()
			if s.seat.shown {
				time.Sleep(700 * time.Millisecond)
			} else {
				time.Sleep(3 * time.Second) // a new window first has to start its extensions
			}
		}
		return openLink(s.Link)
	}
	return errors.New("no such session in an editor")
}

// start runs a command that ends by itself.
func start(command *exec.Cmd) error {
	quietly(command)
	return command.Run()
}
