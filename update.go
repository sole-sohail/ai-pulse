package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// app/release.sh fills these in. A program built without them never asks for updates.
var (
	version    = "0.0.0"
	updateFrom string // the folder that holds update.signed and the downloads
	updateKey  string // the public half of the key every release is signed with, in base64
	codeHome   string // the project's page on GitHub
)

// Release is what update.signed describes. Its first line is the signature of all that follows.
type Release struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"` // by system: the file's name
	Sums    map[string]string `json:"sums"`  // by system: its SHA-256
}

// Updates is what the About page shows.
type Updates struct {
	sync.Mutex
	State   string `json:"state"` // "", checking, newest, downloading, ready or failed; off when this build has no address
	Version string `json:"version"`
	file    string
	busy    sync.Mutex
}

var (
	updates    Updates
	windowOpen atomic.Bool // the window is on screen, so an update waits for the person
	web        = http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(to *http.Request, before []*http.Request) error {
		if len(before) > 9 || to.URL.Scheme != "https" && before[0].URL.Scheme == "https" {
			return errors.New("not a safe address")
		}
		return nil
	}}
)

func (u *Updates) set(state, version string) {
	u.Lock()
	defer u.Unlock()
	u.State, u.Version = state, version
}

func (u *Updates) now() (state, version string) {
	u.Lock()
	defer u.Unlock()
	return u.State, u.Version
}

func updateFolder() string {
	folder, err := os.UserCacheDir()
	if err != nil {
		folder = os.TempDir()
	}
	return filepath.Join(folder, "AI Pulse", "update")
}

// releaseIn checks who signed it, and gives nothing unless it is newer than this program.
func releaseIn(text []byte, key string) (*Release, error) {
	signature, body, _ := bytes.Cut(text, []byte("\n"))
	signed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	public, err2 := base64.StdEncoding.DecodeString(key)
	if err != nil || err2 != nil || len(public) != ed25519.PublicKeySize || !ed25519.Verify(public, body, signed) {
		return nil, errors.New("the update is not signed by us")
	}
	var r Release
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	name := r.Files[runtime.GOOS]
	if name == "" || !newer(r.Version, version) {
		return nil, nil
	}
	if name != filepath.Base(name) || strings.ContainsAny(name, `/\:`) {
		return nil, errors.New("a strange file name")
	}
	return &r, nil
}

func newer(a, b string) bool {
	left, right := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(left), len(right)) {
		var x, y int
		if i < len(left) {
			x, _ = strconv.Atoi(left[i])
		}
		if i < len(right) {
			y, _ = strconv.Atoi(right[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func sumOf(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	sum := sha256.New()
	io.Copy(sum, file)
	return hex.EncodeToString(sum.Sum(nil))
}

// download brings one file of a release, at most limit bytes.
func download(name string, into io.Writer, limit int64) error {
	ask, err := http.NewRequest(http.MethodGet, strings.TrimRight(updateFrom, "/")+"/"+name, nil)
	if err != nil {
		return err
	}
	ask.Header.Set("User-Agent", "AI-Pulse") // nothing about this computer
	answer, err := web.Do(ask)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return errors.New(name + ": " + answer.Status)
	}
	size, err := io.Copy(into, io.LimitReader(answer.Body, limit+1))
	if err == nil && size > limit {
		err = errors.New(name + " is too large")
	}
	return err
}

// check asks for the newest release and brings it here. What was brought before is only checked again.
func (u *Updates) check() {
	if !u.busy.TryLock() {
		return
	}
	defer u.busy.Unlock()
	if state, _ := u.now(); state != "ready" {
		u.set("checking", "")
	}
	err := func() error {
		var text bytes.Buffer
		if err := download("update.signed", &text, 1<<16); err != nil {
			return err
		}
		choose(func(s *Settings) { s.Checked = time.Now().Unix() })
		r, err := releaseIn(text.Bytes(), updateKey)
		if err != nil {
			return err
		}
		if r == nil {
			u.set("newest", "")
			return nil
		}
		folder := updateFolder()
		path, sum := filepath.Join(folder, r.Files[runtime.GOOS]), r.Sums[runtime.GOOS]
		if sumOf(path) != sum {
			u.set("downloading", r.Version)
			os.RemoveAll(folder)
			if err := os.MkdirAll(folder, 0o700); err != nil {
				return err
			}
			file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
			if err != nil {
				return err
			}
			err = download(r.Files[runtime.GOOS], file, 200<<20)
			if closed := file.Close(); err == nil {
				err = closed
			}
			if err == nil && sumOf(path) != sum {
				err = errors.New("the download is damaged")
			}
			if err != nil {
				os.Remove(path)
				return err
			}
		}
		if err := os.WriteFile(filepath.Join(folder, "update.signed"), text.Bytes(), 0o600); err != nil {
			return err
		}
		u.found(r, path)
		return nil
	}()
	if err != nil {
		log.Print("update: ", err)
		if state, _ := u.now(); state != "ready" {
			u.set("failed", "")
		}
	}
}

func (u *Updates) found(r *Release, path string) {
	u.Lock()
	defer u.Unlock()
	u.State, u.Version, u.file = "ready", r.Version, path
}

// install puts the new version in place and starts it. The program is stopped only once the new one is there.
func (u *Updates) install(showing bool) error {
	if !u.busy.TryLock() {
		return errors.New("busy")
	}
	defer u.busy.Unlock()
	u.Lock()
	state, file := u.State, u.file
	u.Unlock()
	if state != "ready" {
		return errors.New("no update is ready")
	}
	text, err := os.ReadFile(filepath.Join(updateFolder(), "update.signed"))
	if err != nil {
		return err
	}
	r, err := releaseIn(text, updateKey)
	if err != nil {
		return err
	}
	if r == nil || sumOf(file) != r.Sums[runtime.GOOS] { // it lay on the disk since
		u.set("", "")
		return errors.New("the update has changed")
	}
	if err := replaceProgram(file, showing); err != nil {
		u.set("failed", "")
		return fmt.Errorf("could not put it in place: %w", err)
	}
	return nil
}

func (u *Updates) follow() {
	if updateFrom == "" || updateKey == "" {
		u.set("off", "")
		return
	}
	cleanUp()
	time.Sleep(20 * time.Second)                                                              // starting comes first; by now the app has also said whether its window is open
	if text, err := os.ReadFile(filepath.Join(updateFolder(), "update.signed")); err == nil { // brought here, but not started yet
		r, err := releaseIn(text, updateKey)
		if r == nil || err != nil {
			os.RemoveAll(updateFolder()) // this is that version
		} else if path := filepath.Join(updateFolder(), r.Files[runtime.GOOS]); sumOf(path) == r.Sums[runtime.GOOS] {
			u.found(r, path)
		}
	}
	for ; ; time.Sleep(every) {
		if !chosen().Updates {
			continue
		}
		state, _ := u.now()
		if state != "ready" && time.Now().Unix()-chosen().Checked > 86400 {
			u.check()
			state, _ = u.now()
		}
		if state == "ready" && !windowOpen.Load() {
			if err := u.install(false); err != nil {
				log.Print("update: ", err)
			}
		}
	}
}

var every = time.Minute
