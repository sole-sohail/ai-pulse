package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

var (
	claudeDesktop = filepath.Join(home, "Library", "Application Support", "Claude", "claude-code-sessions")
	scratch       = "/private/tmp"
	claudePlaces  = append(anywhere("claude", "anthropic.claude-code"), "/Applications/Claude.app", filepath.Join(home, "Applications", "Claude.app"),
		"/opt/homebrew/bin/claude", "/usr/local/bin/claude")
	codexPlaces = append(anywhere("codex", "openai.chatgpt"), "/Applications/Codex.app", "/Applications/ChatGPT.app",
		filepath.Join(home, "Applications", "Codex.app"), filepath.Join(home, "Applications", "ChatGPT.app"), "/opt/homebrew/bin/codex", "/usr/local/bin/codex")
	percent = regexp.MustCompile(`(\d+)%`)
)

func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return pid > 0 && (err == nil || errors.Is(err, syscall.EPERM))
}

// battery is the charge left if this computer runs on its battery, or nil.
func battery() *int {
	text, _ := exec.Command("/usr/bin/pmset", "-g", "batt").Output()
	left := percent.FindSubmatch(text)
	if left == nil || !strings.Contains(string(text), "Battery Power") {
		return nil
	}
	charge, _ := strconv.Atoi(string(left[1]))
	return &charge
}

func openFolder(e Editor, folder string) *exec.Cmd {
	return exec.Command("/usr/bin/open", "-a", e.app, folder)
}
func openLink(link string) error { return start(exec.Command("/usr/bin/open", link)) }

func quietly(*exec.Cmd) {}
