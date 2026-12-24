package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Session is one session as the page shows it.
type Session struct {
	Tool    string   `json:"tool"`
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Project string   `json:"project"`
	Folder  string   `json:"folder"`
	Where   string   `json:"where"`
	State   string   `json:"state"` // waiting, working or idle
	Open    bool     `json:"open"`
	LastAt  float64  `json:"lastAt"`
	Waiting *Waiting `json:"waiting"`
	Stuck   string   `json:"stuck"` // why it may need a look, or empty
	Now     []Step   `json:"now"`
	Queued  []Step   `json:"queued"`
	Done    []Step   `json:"done"` // oldest first
	Recap   string   `json:"recap"`
	Actions []Action `json:"actions"` // newest first
	Link    string   `json:"link"`
	seat    *Seat    // set if it runs inside an editor
	*Detail
}

type Step struct {
	Text string  `json:"text"`
	At   float64 `json:"at"`
	Note string  `json:"note"`
}
type Action struct {
	Text string  `json:"text"`
	At   float64 `json:"at"`
}
type Waiting struct {
	Text    string   `json:"text"`
	At      float64  `json:"at"`
	Options []string `json:"options"`
}
type Request struct {
	Text    string
	At, End float64
}

// Use is what one reply cost, in tokens.
type Use struct {
	At                         float64
	New, Written, Cached, Made int64
}

const (
	kept     = 12        // pictures remembered for each session
	recent   = 7 * 86400 // how long a session that needs an answer stays on the page
	manyErrs = 4         // failures in a row before a session is called stuck
	longWait = 600       // seconds without a sign of life before a working session is called quiet
)

var pictureKinds = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp"}

// common is what both tools' transcripts have.
type common struct {
	actions  []Action
	pictures []string
	files    ordered[bool]  // files it changed
	uses     map[uint64]Use // by reply, so a reply written down twice counts once
	errors   int            // failures since the last thing that worked
	cwd      string
	firstAt  float64
	lastAt   float64
}

func (c *common) act(text string, at float64) {
	if text = clean(text, 160); text != "" {
		c.actions = append(c.actions[max(0, len(c.actions)-7):len(c.actions):len(c.actions)], Action{text, at})
	}
}

// see remembers picture files, newest last.
func (c *common) see(paths ...string) {
	for _, path := range paths {
		if !filepath.IsAbs(path) || pictureKinds[strings.ToLower(filepath.Ext(path))] == "" {
			continue
		}
		var others []string
		for _, p := range c.pictures {
			if p != path {
				others = append(others, p)
			}
		}
		c.pictures = append(others, path)
		c.pictures = c.pictures[max(0, len(c.pictures)-kept):]
	}
}

func (c *common) use(key string, u Use) {
	if u.New+u.Written+u.Cached+u.Made == 0 {
		return
	}
	if c.uses == nil {
		c.uses = map[uint64]Use{}
	}
	sum := fnv.New64a()
	io.WriteString(sum, key)
	id := binary.BigEndian.Uint64(sum.Sum(nil))
	if old, ok := c.uses[id]; ok {
		u.At = old.At
	}
	c.uses[id] = u
}

func (c *common) touch(at float64) {
	if c.firstAt == 0 {
		c.firstAt = at
	}
	c.lastAt = max(c.lastAt, at)
}

// stuck says why a working session may need a look.
func (c *common) stuck(lastAt float64) string {
	if c.errors >= manyErrs {
		return P("Failures in a row: {0}", c.errors)
	}
	if quiet := now() - lastAt; quiet > longWait {
		return P("No sign of life for {0} min", int(quiet/60))
	}
	return ""
}

func newestActions(all ...[]Action) []Action {
	found := []Action{}
	for _, one := range all {
		found = append(found, one...)
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].At > found[j].At })
	return found[:min(8, len(found))]
}

// state is a transcript being followed. feed takes each record once, in order.
type state interface {
	wants(line []byte) bool
	feed(entry object)
}

// Reader follows a transcript file, reading only what was added since last time.
type Reader[S state] struct {
	path  string
	at    int64
	fresh func() S
	state S
}

func follow[S state](path string, fresh func() S) *Reader[S] {
	return &Reader[S]{path: path, fresh: fresh, state: fresh()}
}

func (r *Reader[S]) read() (S, error) {
	info, err := os.Stat(r.path)
	if err != nil || info.Size() == r.at {
		return r.state, err
	}
	if info.Size() < r.at {
		r.at, r.state = 0, r.fresh()
	}
	file, err := os.Open(r.path)
	if err != nil {
		return r.state, err
	}
	defer file.Close()
	if _, err = file.Seek(r.at, io.SeekStart); err != nil {
		return r.state, err
	}
	in, long := bufio.NewReaderSize(file, 1<<18), []byte(nil)
	for {
		line, err := in.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			long = append(long, line...)
			continue
		}
		if err == io.EOF { // a half-written line is read again once it is whole
			return r.state, nil
		}
		if err != nil {
			return r.state, err
		}
		if len(long) > 0 {
			long = append(long, line...)
			line = long
		}
		r.at += int64(len(line))
		if r.state.wants(line) {
			var entry object
			if json.Unmarshal(line, &entry) == nil && entry != nil {
				r.state.feed(entry)
			}
		}
		if cap(long) > 1<<22 {
			long = nil
		}
		long = long[:0]
	}
}

func hasAny(line []byte, marks ...string) bool {
	for _, mark := range marks {
		if bytes.Contains(line, []byte(mark)) {
			return true
		}
	}
	return false
}
