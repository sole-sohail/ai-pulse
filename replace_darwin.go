package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const relaunch = `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; rm -rf "$4"; exec /usr/bin/open $3 "$2" --args "$5"`

// bundle is the app this engine runs in, or "".
func bundle() string {
	me, err := os.Executable()
	if err != nil {
		return ""
	}
	app, inside := strings.CutSuffix(me, ".app/Contents/MacOS/engine")
	if !inside || !*withApp {
		return ""
	}
	return app + ".app"
}

// replaceProgram swaps the app for the one in the zip file, then ends it; a small script starts the new one.
func replaceProgram(file string, showing bool) error {
	app := bundle()
	if app == "" {
		return errors.New("this engine is not in the app")
	}
	work, err := os.MkdirTemp(filepath.Dir(app), ".ai-pulse-") // next to the app, so that it only needs to be renamed
	if err != nil {
		return err
	}
	fresh, old := filepath.Join(work, "AI Pulse.app"), filepath.Join(work, "old.app")
	run := func(name string, words ...string) error {
		if text, err := exec.Command(name, words...).CombinedOutput(); err != nil {
			return errors.New(filepath.Base(name) + ": " + strings.TrimSpace(string(text)))
		}
		return nil
	}
	err = run("/usr/bin/ditto", "-x", "-k", file, work)
	if err == nil {
		err = run("/usr/bin/codesign", "--verify", "--deep", "--strict", fresh)
	}
	if err == nil {
		err = os.Rename(app, old)
	}
	if err == nil {
		if err = os.Rename(fresh, app); err != nil {
			err = errors.Join(err, os.Rename(old, app))
		}
	}
	if err != nil {
		if !exists(old) {
			os.RemoveAll(work)
		}
		return err
	}
	behind, word := "-g", "--quiet"
	if showing {
		behind, word = "", "--about"
	}
	owner := os.Getppid()
	next := exec.Command("/bin/sh", "-c", relaunch, "sh", strconv.Itoa(owner), app, behind, work, word)
	next.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // it outlives us
	if err := next.Start(); err != nil {
		return err
	}
	return syscall.Kill(owner, syscall.SIGTERM) // and with it our input ends, and so do we
}

func cleanUp() {}

func systemLanguage() string { return os.Getenv("LANG") }

func beforeStart() { windowOpen.Store(true) } // until the app says otherwise
