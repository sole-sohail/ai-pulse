package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

// One file for each language, from the English text to its translation. What a language lacks appears in English.
//
//go:embed words/*.json
var wordFiles embed.FS

// Settings are what the person chose on the About page.
type Settings struct {
	Language string `json:"language"` // empty: the computer's
	Theme    string `json:"theme"`    // light, dark, or empty: the computer's
	Updates  bool   `json:"updates"`
	Checked  int64  `json:"checked"` // when we last asked for a newer version
}

var choices = struct {
	sync.RWMutex
	Settings
	words map[string]any
}{Settings: Settings{Updates: true}}

func settingsFile() string {
	folder, err := os.UserConfigDir()
	if err != nil {
		folder = home
	}
	return filepath.Join(folder, "AI Pulse", "settings.json")
}

func loadSettings() {
	choices.Lock()
	defer choices.Unlock()
	if text, err := os.ReadFile(settingsFile()); err == nil {
		if err := json.Unmarshal(text, &choices.Settings); err != nil {
			log.Print("settings: ", err)
		}
	}
	choices.words = wordsOf(tongueOf(choices.Language))
}

// choose changes one setting and keeps it.
func choose(change func(*Settings)) error {
	choices.Lock()
	next := choices.Settings
	change(&next)
	text, _ := json.Marshal(next)
	err := os.MkdirAll(filepath.Dir(settingsFile()), 0o700)
	if err == nil {
		err = os.WriteFile(settingsFile(), text, 0o600)
	}
	if err == nil {
		choices.Settings, choices.words = next, wordsOf(tongueOf(next.Language))
	}
	choices.Unlock()
	return err
}

func chosen() Settings {
	choices.RLock()
	defer choices.RUnlock()
	return choices.Settings
}

func wordsOf(tongue string) map[string]any {
	words := map[string]any{}
	text, err := wordFiles.ReadFile("words/" + tongue + ".json")
	if err == nil {
		err = json.Unmarshal(text, &words)
	}
	if err != nil {
		log.Print("words: ", err)
	}
	return words
}

// tongueOf finds the nearest language we have; without a choice, the computer's.
func tongueOf(tag string) string {
	tag = strings.ReplaceAll(first(tag, *spoken, systemLanguage(), "en"), "_", "-")
	parts := strings.Split(strings.ToLower(strings.Split(tag, ".")[0]), "-")
	name := parts[0]
	if other, ok := map[string]string{"no": "nb", "nn": "nb", "iw": "he", "in": "id"}[name]; ok {
		name = other
	}
	if name == "zh" {
		name = "zh-Hans"
		for _, part := range parts[1:] {
			if part == "hans" {
				break
			}
			if part == "hant" || part == "tw" || part == "hk" || part == "mo" {
				name = "zh-Hant"
			}
		}
	}
	if _, err := wordFiles.Open("words/" + name + ".json"); err != nil {
		return "en"
	}
	return name
}

func tongues() []string {
	files, _ := wordFiles.ReadDir("words")
	all := make([]string, len(files))
	for i, file := range files {
		all[i] = strings.TrimSuffix(file.Name(), ".json")
	}
	return all
}

// T says something in the person's language; {0} and {1} stand for the parts.
func T(text string, parts ...any) string {
	choices.RLock()
	said, ok := choices.words[text].(string)
	choices.RUnlock()
	if !ok {
		said = text
	}
	for i, part := range parts {
		said = strings.ReplaceAll(said, fmt.Sprintf("{%d}", i), fmt.Sprint(part))
	}
	return said
}

// P writes a phrase of ours into a session. It is put into the person's language only when it leaves (say), so what the
// history keeps, and what the alerts compare, stays the same when the language changes.
func P(text string, parts ...any) string {
	text = mark + text
	for _, part := range parts {
		text += mark + fmt.Sprint(part)
	}
	return text
}

const mark = "\x1f" // a character no text holds

func say(text string) string {
	all := strings.Split(text, mark)
	if len(all) < 2 || all[0] != "" {
		return text
	}
	parts := make([]any, len(all)-2)
	for i := range parts {
		parts[i] = all[i+2]
	}
	return T(all[1], parts...)
}

var marked = regexp.MustCompile(`"\\u001f(?:[^"\\]|\\.)*"`)

// said puts every phrase of ours in an answer into the person's language.
func said(answer []byte) []byte {
	return marked.ReplaceAllFunc(answer, func(quoted []byte) []byte {
		var text string
		if json.Unmarshal(quoted, &text) != nil {
			return quoted
		}
		quoted, _ = json.Marshal(say(text))
		return quoted
	})
}

func wordsNow() string {
	choices.RLock()
	defer choices.RUnlock()
	text, _ := json.Marshal(choices.words)
	return string(text)
}
