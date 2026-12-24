package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"os"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestEveryLanguageIsWhole(t *testing.T) {
	english, part := wordsOf("en"), regexp.MustCompile(`\{\d\}`)
	for _, tongue := range tongues() {
		words := wordsOf(tongue)
		for key := range english {
			forms, many := words[key].(map[string]any)
			if one, ok := words[key].(string); ok {
				forms = map[string]any{"other": one}
			}
			if forms["other"] == nil || forms["other"] == "" {
				t.Errorf("%s lacks %q", tongue, key)
			}
			for form, text := range forms {
				for _, p := range part.FindAllString(key, -1) {
					if !strings.Contains(text.(string), p) && !(many && form != "other") { // "one project" may leave the number out
						t.Errorf("%s: %q lacks %s", tongue, text, p)
					}
				}
			}
		}
		if len(words) != len(english) {
			t.Errorf("%s has %d texts, English %d", tongue, len(words), len(english))
		}
	}
}

// Every text the program says must be in the word lists, or it would stay English everywhere.
func TestEveryTextIsInTheWordLists(t *testing.T) {
	english, count := wordsOf("en"), 0
	for file, asks := range map[string]string{
		"page.js": `say\('([^']+)'`, "about.js": `say\('([^']+)'`, "page.html": `data-say>([^<]+)<`, "app/main.swift": `T\("([^"]+)"`,
		"claude.go": `P\("([^"]+)"`, "codex.go": `P\("([^"]+)"`, "session.go": `P\("([^"]+)"`, "alerts.go": `T\("([^"]+)"`, "window_windows.go": `T\("([^"]+)"`,
	} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range regexp.MustCompile(asks).FindAllStringSubmatch(string(text), -1) {
			if count++; english[found[1]] == nil {
				t.Errorf("%s says %q, which no list has", file, found[1])
			}
		}
	}
	if count < 80 {
		t.Error("found only", count)
	}
}

func TestSaying(t *testing.T) {
	defer func() { choices.words = nil }()
	choices.words = wordsOf("de")
	text, _ := json.Marshal(map[string]string{"a": P("Changing {0}", `x"y.go`), "b": "Changing {0}", "c": P("No project folder")})
	var got map[string]string
	if err := json.Unmarshal(said(text), &got); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got["a"], "Changing") || !strings.Contains(got["a"], `x"y.go`) || got["b"] != "Changing {0}" || strings.Contains(got["c"], "project") {
		t.Error(got)
	}
	for tag, want := range map[string]string{"de-AT": "de", "pt_BR.UTF-8": "pt", "zh-Hant-HK": "zh-Hant", "zh-TW": "zh-Hant", "zh-CN": "zh-Hans", "no": "nb", "xx": "en", "ar-AE": "ar"} {
		if got := tongueOf(tag); got != want {
			t.Errorf("%s gives %s, want %s", tag, got, want)
		}
	}
}

func TestOnlyOurNewerReleasesCount(t *testing.T) {
	defer func(v string) { version = v }(version)
	version = "1.2.0"
	public, private, _ := ed25519.GenerateKey(nil)
	key := base64.StdEncoding.EncodeToString(public)
	release := func(v, name string) []byte {
		body, _ := json.Marshal(Release{v, map[string]string{runtime.GOOS: name}, map[string]string{runtime.GOOS: "x"}})
		return append([]byte(base64.StdEncoding.EncodeToString(ed25519.Sign(private, body))+"\n"), body...)
	}
	if r, err := releaseIn(release("1.10.0", "a.zip"), key); err != nil || r == nil || r.Version != "1.10.0" {
		t.Error("refused a good one:", r, err)
	}
	for _, old := range []string{"1.2.0", "1.1.9", "0.9"} {
		if r, _ := releaseIn(release(old, "a.zip"), key); r != nil {
			t.Error("took the older", old)
		}
	}
	changed := []byte(strings.Replace(string(release("1.3.0", "a.zip")), "1.3.0", "9.9.9", 1))
	other, _, _ := ed25519.GenerateKey(nil)
	for name, try := range map[string]struct {
		text []byte
		key  string
	}{"changed": {changed, key}, "another key": {release("2.0.0", "a.zip"), base64.StdEncoding.EncodeToString(other)}, "no key": {release("2.0.0", "a.zip"), ""},
		"empty": {nil, key}, "a path": {release("2.0.0", "../a.zip"), key}} {
		if r, err := releaseIn(try.text, try.key); r != nil || err == nil {
			t.Error("took one that is", name)
		}
	}
}
