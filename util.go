package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type object = map[string]any

func obj(v any) object  { m, _ := v.(object); return m }
func list(v any) []any  { l, _ := v.([]any); return l }
func num(v any) float64 { n, _ := v.(float64); return n }
func yes(v any) bool    { b, _ := v.(bool); return b }
func str(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool, float64:
		return fmt.Sprint(t)
	}
	return ""
}

func first(all ...string) string {
	for _, s := range all {
		if s != "" {
			return s
		}
	}
	return ""
}

var (
	linkMark = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	textMark = regexp.MustCompile("[*`#]+")
)

// clean makes one plain line: no markdown marks, no runs of spaces.
func clean(text string, limit int) string {
	text = textMark.ReplaceAllString(linkMark.ReplaceAllString(text, "$1"), "")
	text = strings.Join(strings.Fields(text), " ")
	if letters := []rune(text); len(letters) > limit {
		return strings.TrimRight(string(letters[:limit-1]), " ") + "…"
	}
	return text
}

func stamp(v any) float64 {
	at, err := time.Parse(time.RFC3339, str(v))
	if err != nil {
		return 0
	}
	return seconds(at)
}

func seconds(t time.Time) float64 { return float64(t.UnixMicro()) / 1e6 }
func now() float64                { return seconds(time.Now()) }

// base is the file's own name, whichever system wrote the path.
func base(path string) string { return path[strings.LastIndexAny(path, `/\`)+1:] }

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func modified(path string) float64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return seconds(info.ModTime())
}

// projectOf finds the project a folder belongs to: the nearest one up that has its own .git.
func projectOf(cwd string) (name, folder string) {
	cwd = strings.TrimPrefix(cwd, `\\?\`)
	if cwd == "" || cwd == home || strings.Contains(filepath.ToSlash(cwd), "/scratch-workspaces/") {
		return P("No project folder"), ""
	}
	root := cwd
	for root != home && filepath.Dir(root) != root && !exists(filepath.Join(root, ".git")) {
		root = filepath.Dir(root)
	}
	if root == home || filepath.Dir(root) == root {
		root = cwd
	}
	return base(root), strings.Replace(root, home, "~", 1)
}

var blankLine = regexp.MustCompile(`\n\s*\n`)

// closingQuestion is the question a reply ends on, if it ends on one.
func closingQuestion(text string) string {
	parts := blankLine.Split(strings.TrimSpace(text), -1)
	last := clean(parts[len(parts)-1], 500)
	if strings.HasSuffix(last, "?") {
		return last
	}
	return ""
}

// ordered is a map that remembers the order its keys first arrived in.
type ordered[V any] struct {
	keys []string
	at   map[string]V
}

func (o *ordered[V]) get(key string) (V, bool) { v, ok := o.at[key]; return v, ok }
func (o *ordered[V]) set(key string, v V) {
	if o.at == nil {
		o.at = map[string]V{}
	}
	if _, ok := o.at[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.at[key] = v
}
func (o *ordered[V]) drop(key string) {
	if _, ok := o.at[key]; !ok {
		return
	}
	delete(o.at, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i:i], o.keys[i+1:]...)
			return
		}
	}
}
func (o *ordered[V]) values() []V {
	all := make([]V, 0, len(o.keys))
	for _, k := range o.keys {
		all = append(all, o.at[k])
	}
	return all
}

// remembered asks again only once the last answer is that many seconds old. Its answers are shared: read them, don't change them.
func remembered[T any](age float64, ask func() T) func() T {
	var (
		lock  sync.Mutex
		asked float64
		found T
	)
	return func() T {
		lock.Lock()
		defer lock.Unlock()
		if now()-asked > age {
			found, asked = ask(), now()
		}
		return found
	}
}
