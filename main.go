// AI Pulse serves its page on this computer only: http://127.0.0.1:5291/
package main

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed page.html page.css page.js motion.js about.js sohail.jpg LICENSE fonts/*.woff2
var page embed.FS

var (
	port    = flag.String("port", "5291", "where the page is served, on this computer only")
	withApp = flag.Bool("with-app", false, "stop when the app that started this closes our input")
	window  = flag.Bool("window", runtime.GOOS == "windows", "show the page in a window of its own")
	spoken  = flag.String("language", "", "the computer's language, when the app that started this knows it")
	words   = flag.Bool("words", false, "print the words in the chosen language, for the app around the page")
	boards  = map[string]Board{
		"claude": &ClaudeBoard{readers: map[string]*Reader[*Transcript]{}},
		"codex":  &CodexBoard{readers: map[string]*Reader[*CodexTranscript]{}},
	}
	history *History
	watch   Watch
)

var pages = map[string][2]string{
	"/": {"page.html", "text/html"}, "/page.css": {"page.css", "text/css"}, "/motion.js": {"motion.js", "text/javascript"},
	"/page.js": {"page.js", "text/javascript"}, "/about.js": {"about.js", "text/javascript"}, "/license.txt": {"LICENSE", "text/plain"}, "/sohail.jpg": {"sohail.jpg", "image/jpeg"},
	"/figtree-300.woff2": {"fonts/figtree-300.woff2", "font/woff2"}, "/figtree-400.woff2": {"fonts/figtree-400.woff2", "font/woff2"},
	"/figtree-500.woff2": {"fonts/figtree-500.woff2", "font/woff2"}, "/figtree-600.woff2": {"fonts/figtree-600.woff2", "font/woff2"},
	"/figtree-ext-300.woff2": {"fonts/figtree-ext-300.woff2", "font/woff2"}, "/figtree-ext-400.woff2": {"fonts/figtree-ext-400.woff2", "font/woff2"},
	"/figtree-ext-500.woff2": {"fonts/figtree-ext-500.woff2", "font/woff2"}, "/figtree-ext-600.woff2": {"fonts/figtree-ext-600.woff2", "font/woff2"},
}

type Status struct {
	At       float64    `json:"at"`
	Sessions []*Session `json:"sessions"`
	Problems []string   `json:"problems"`
	Battery  *int       `json:"battery"`
	Tools    []string   `json:"tools"`  // the ones installed here
	Update   string     `json:"update"` // the version that is ready to start
}

// look is one reading of both tools, shared by the page and the alerts.
type look struct {
	sessions map[string][]*Session
	problems map[string][]string
}

var (
	readAll = remembered(2, func() look {
		found := look{map[string][]*Session{}, map[string][]string{}}
		for tool, board := range boards {
			if !installed()[tool] {
				continue
			}
			found.sessions[tool], found.problems[tool] = board.sessions()
			for _, s := range found.sessions[tool] {
				s.Tool = tool
			}
		}
		return found
	})
	charge = remembered(30, battery)
)

func status(tool, id string) Status {
	seen := readAll()
	every, problems := seen.sessions, seen.problems
	s := Status{At: now(), Sessions: append([]*Session{}, slices.Concat(every["claude"], every["codex"])...), Problems: append([]string{}, slices.Concat(problems["claude"], problems["codex"])...)}
	s.Tools = []string{}
	for _, name := range []string{"claude", "codex"} {
		if installed()[name] {
			s.Tools = append(s.Tools, name)
		}
	}
	working := false
	for i, one := range s.Sessions {
		working = working || one.State == "working"
		if one.Tool == tool && one.ID == id && id != "" {
			picked := *one
			picked.Detail = &Detail{repo(one.Folder), boards[tool].pictures(id)}
			s.Sessions[i] = &picked
		}
	}
	if working {
		s.Battery = charge()
	}
	if state, version := updates.now(); state == "ready" {
		s.Update = version
	}
	return s
}

// About is what the About page shows and changes.
type About struct {
	Version   string   `json:"version"`
	Language  string   `json:"language"` // the one chosen, or empty
	Languages []string `json:"languages"`
	Updates   bool     `json:"updates"`
	State     string   `json:"state"`
	Next      string   `json:"next"`
	Home      string   `json:"home"` // where the code is, once it is public
}

func serve(w http.ResponseWriter, r *http.Request) {
	head, asked := w.Header(), r.URL.Query()
	for name, value := range map[string]string{
		"Cache-Control": "private, no-store",
		"Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; " +
			"font-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'",
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              "no-referrer",
		"Permissions-Policy":           "camera=(), microphone=(), geolocation=(), payment=()",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Server":                       "dashboard", // how the app recognises its own page
		"Content-Type":                 "text/plain; charset=utf-8",
	} {
		head.Set(name, value)
	}
	refuse := func(code int, why string) {
		w.WriteHeader(code)
		io.WriteString(w, why)
	}
	answer := func(found any) {
		text, err := json.Marshal(found)
		if err != nil {
			log.Print(err)
			refuse(500, "The page could not read the sessions.")
			return
		}
		head.Set("Content-Type", "application/json; charset=utf-8")
		w.Write(said(text))
	}
	// Another website can point its own name at 127.0.0.1; only our own address may read this.
	if r.Host != "127.0.0.1:"+*port && r.Host != "localhost:"+*port {
		refuse(403, "Forbidden")
		return
	}
	// The only requests that do something. Another website can't add this header without asking first, and we don't answer that.
	if act := deeds[r.URL.Path]; act != nil && r.Method == http.MethodPost && r.Header.Get("X-AI-Pulse") != "" {
		if err := act(asked); err != nil {
			log.Print(err)
			refuse(404, "That did not work.")
			return
		}
		w.WriteHeader(204)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		refuse(405, "Not allowed")
		return
	}
	tool := first(asked.Get("tool"), "claude")
	if boards[tool] == nil {
		refuse(404, "Not found")
		return
	}
	switch r.URL.Path {
	case "/status":
		answer(status(tool, asked.Get("id")))
		return
	case "/alerts":
		if window := asked.Get("window"); window != "" { // the Mac app says whether its window is open
			windowOpen.Store(window == "true")
		}
		answer(watch.now())
		return
	case "/about":
		state, next := updates.now()
		answer(About{version, chosen().Language, tongues(), chosen().Updates, state, next, codeHome})
		return
	case "/words.js":
		head.Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, "'use strict';\nconst LANGUAGE = \""+tongueOf(chosen().Language)+"\", SAID = "+wordsNow()+";\nlet THEME = \""+chosen().Theme+"\";\n"+
			"document.documentElement.dataset.theme = THEME || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');\n") // before the first paint
		return
	case "/usage":
		days, err := strconv.Atoi(first(asked.Get("days"), "30"))
		if err != nil || days < 1 || days > 366 {
			refuse(400, "Ask for 1 to 366 days.")
			return
		}
		answer(history.usage(days))
		return
	case "/day":
		day := first(asked.Get("date"), dayOf(now()))
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			refuse(400, "Write the date as 2026-12-24.")
			return
		}
		answer(history.day(day, readAll().sessions))
		return
	case "/search":
		answer(history.search(asked.Get("q"), asked.Get("only")))
		return
	case "/picture": // only a file the session itself opened; the address never names one
		for _, p := range boards[tool].pictures(asked.Get("id")) {
			if p.Key != asked.Get("key") {
				continue
			}
			if file, err := os.Open(p.path); err == nil {
				defer file.Close()
				head.Set("Content-Type", pictureKinds[strings.ToLower(filepath.Ext(p.path))])
				head.Set("Cache-Control", "private, max-age=3600") // its address changes with the file
				io.Copy(w, file)
				return
			}
		}
	}
	if file, ok := pages[r.URL.Path]; ok {
		text, _ := page.ReadFile(file[0])
		if strings.HasPrefix(file[1], "text/") {
			file[1] += "; charset=utf-8"
		}
		head.Set("Content-Type", file[1])
		w.Write(text)
		return
	}
	refuse(404, "Not found")
}

// deeds are the things the page can ask for.
var deeds = map[string]func(url.Values) error{
	"/open": func(asked url.Values) error { return openInEditor(asked.Get("tool"), asked.Get("id")) },
	"/settings": func(asked url.Values) error {
		tag := asked.Get("language")
		if tag != "" && !slices.Contains(tongues(), tag) {
			return errors.New("no such language: " + tag)
		}
		theme := asked.Get("theme")
		if !slices.Contains([]string{"", "light", "dark"}, theme) {
			return errors.New("no such theme: " + theme)
		}
		return choose(func(s *Settings) {
			if asked.Has("theme") {
				s.Theme = theme
			}
			if asked.Has("language") {
				s.Language = tag
			}
			if asked.Has("updates") {
				s.Updates = asked.Get("updates") == "true"
			}
		})
	},
	"/check": func(url.Values) error {
		if state, _ := updates.now(); state == "off" {
			return errors.New("this build has no updates")
		}
		go updates.check()
		return nil
	},
	"/place": func(asked url.Values) error { // the About page names one of these; it can't open anything else
		place := map[string]string{"code": codeHome, "site": "https://sohailahmad.com", "github": "https://github.com/sole-sohail",
			"blog": "https://blog.sohailahmad.com", "linkedin": "https://www.linkedin.com/in/sohail-ahmad-15097922/"}[asked.Get("name")]
		if place == "" {
			return errors.New("no such place")
		}
		return openLink(place)
	},
	"/restart": func(url.Values) error { return updates.install(true) },
}

func main() {
	flag.Parse()
	loadSettings()
	if *words {
		os.Stdout.WriteString(wordsNow())
		return
	}
	beforeStart()
	debug.SetGCPercent(40) // small rather than fast
	history = newHistory()
	go history.follow()
	go watch.follow()
	go updates.follow()
	if *withApp {
		go func() { // the app holds our input open; when it quits, for any reason, the input ends and so do we
			io.Copy(io.Discard, os.Stdin)
			os.Exit(0)
		}()
	}
	server := http.Server{Addr: "127.0.0.1:" + *port, Handler: http.HandlerFunc(serve), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.ListenAndServe(); *window {
			log.Print(err) // the window says what is wrong, or shows the page already being served
		} else {
			log.Fatal(err)
		}
	}()
	if *window {
		runtime.LockOSThread() // Windows wants a window to stay on the thread that made it
		showWindow()
	}
	select {}
}
