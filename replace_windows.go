package main

import (
	"flag"
	"io"
	"log"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// replaceProgram puts the new program where this one is, and starts it. Windows lets a running program be renamed, not overwritten.
func replaceProgram(file string, showing bool) error {
	me, err := os.Executable()
	if err != nil {
		return err
	}
	fresh, old := me+".new", me+".old"
	if err := copyFile(file, fresh); err != nil {
		os.Remove(fresh)
		return err
	}
	os.Remove(old)
	if err := os.Rename(me, old); err != nil {
		os.Remove(fresh)
		return err
	}
	if err = os.Rename(fresh, me); err == nil {
		words := []string{"-after", strconv.Itoa(os.Getpid()), "-port", *port}
		if !showing {
			words = append(words, "-quiet")
		}
		err = exec.Command(me, words...).Start()
	}
	if err != nil {
		os.Remove(me)
		os.Rename(old, me)
		return err
	}
	leaveTray()
	os.Exit(0)
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closed := out.Close(); err == nil {
		err = closed
	}
	return err
}

var (
	after = flag.Int("after", 0, "the older version to wait for")
	quiet = flag.Bool("quiet", false, "start with the tray icon only")
)

func beforeStart() {
	windowOpen.Store(!*quiet)
	if *after != 0 {
		waitFor(*after)
	}
}

// waitFor waits until the version that started us has ended.
func waitFor(pid int) {
	process, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(process)
	syscall.WaitForSingleObject(process, 10000)
}

// cleanUp removes the version this one replaced.
func cleanUp() {
	me, err := os.Executable()
	if err != nil {
		return
	}
	for range 10 {
		if err = os.Remove(me + ".old"); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(time.Second)
	}
	log.Print("update: ", err)
}

func systemLanguage() string {
	tags, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(tags) == 0 {
		return ""
	}
	return tags[0]
}
