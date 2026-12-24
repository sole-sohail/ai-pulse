package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	claudeDesktop = filepath.Join(os.Getenv("APPDATA"), "Claude", "claude-code-sessions")
	scratch       = os.TempDir()
	local         = os.Getenv("LOCALAPPDATA")
	claudePlaces  = append(anywhere("claude", "anthropic.claude-code"), filepath.Join(local, "AnthropicClaude", "claude.exe"),
		filepath.Join(local, "Packages", "Claude_*"), filepath.Join(os.Getenv("APPDATA"), "npm", "claude.cmd"),
		filepath.Join(local, "Microsoft", "WinGet", "Links", "claude.exe"))
	codexPlaces = append(anywhere("codex", "openai.chatgpt"), filepath.Join(local, "Packages", "OpenAI.*"),
		filepath.Join(local, "Programs", "Codex", "Codex.exe"), filepath.Join(os.Getenv("APPDATA"), "npm", "codex.cmd"),
		filepath.Join(local, "Microsoft", "WinGet", "Links", "codex.exe"))
	powerStatus = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemPowerStatus")
)

func alive(pid int) bool {
	const query, stillActive = 0x1000, 259
	process, err := syscall.OpenProcess(query, false, uint32(pid))
	if err != nil {
		return err == syscall.ERROR_ACCESS_DENIED
	}
	defer syscall.CloseHandle(process)
	var code uint32
	return syscall.GetExitCodeProcess(process, &code) == nil && code == stillActive
}

// battery is the charge left if this computer runs on its battery, or nil.
func battery() *int {
	var status struct {
		line, flag, percent, saver byte
		left, full                 uint32
	}
	if ok, _, _ := powerStatus.Call(uintptr(unsafe.Pointer(&status))); ok == 0 || status.line != 0 || status.percent > 100 {
		return nil
	}
	charge := int(status.percent)
	return &charge
}

// openFolder starts the program Windows has registered for the editor's links.
func openFolder(e Editor, folder string) *exec.Cmd {
	program := e.scheme
	if key, err := registry.OpenKey(registry.CLASSES_ROOT, e.scheme+`\shell\open\command`, registry.QUERY_VALUE); err == nil {
		defer key.Close()
		if line, _, err := key.GetStringValue(""); err == nil {
			if parts := strings.SplitN(line, `"`, 3); len(parts) == 3 {
				program = parts[1]
			}
		}
	}
	return exec.Command(program, folder)
}

func openLink(link string) error {
	return windows.ShellExecute(0, nil, wide(link), nil, nil, windows.SW_SHOWNORMAL)
}

// quietly keeps a console window from flashing up.
func quietly(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
