package main

import (
	"sort"
	"sync"
	"time"
)

// Alert is a session that needs the person: it waits for an answer, or it looks stuck.
type Alert struct {
	Key   string  `json:"key"` // the same for as long as it is about the same thing
	Page  string  `json:"page"`
	Title string  `json:"title"`
	Text  string  `json:"text"`
	At    float64 `json:"at"`
	Link  string  `json:"link"`
	Stuck bool    `json:"stuck"`
	NewAt float64 `json:"newAt"` // when it became worth a notification, or 0
}

// alertsOf lists what needs the person, newest first.
func alertsOf(every map[string][]*Session) []Alert {
	found := []Alert{}
	for tool, sessions := range every {
		for _, s := range sessions {
			page := tool + "/" + s.ID
			if s.Waiting != nil {
				found = append(found, Alert{page + "/" + clean(s.Waiting.Text, 500), "#" + page, T("{0} is waiting for you", say(s.Project)), say(s.Waiting.Text), s.Waiting.At, s.Link, false, 0})
			} else if s.State == "working" && s.Stuck != "" {
				found = append(found, Alert{page + "/stuck", "#" + page, T("{0} looks stuck", clean(say(s.Title), 60)), say(s.Stuck) + " · " + say(s.Project), s.LastAt, s.Link, true, 0})
			}
		}
	}
	sort.Slice(found, func(i, j int) bool {
		return found[i].At > found[j].At || found[i].At == found[j].At && found[i].Key < found[j].Key
	})
	return found
}

// Watch follows the alerts. An alert is news once it has lasted for two looks, so a question that answers itself stays quiet.
type Watch struct {
	sync.Mutex
	all  []Alert
	seen map[string]watched
}
type watched struct {
	looks int
	newAt float64
}

func (w *Watch) look(all []Alert) {
	w.Lock()
	defer w.Unlock()
	before := w.seen
	w.seen, w.all = map[string]watched{}, all
	for i, a := range all {
		one := before[a.Key]
		if one.looks++; before == nil {
			one.looks = 2 // it already waited when we started: counted, but not news
		} else if one.looks == 2 {
			one.newAt = now()
		}
		w.seen[a.Key], all[i].NewAt = one, one.newAt
	}
}

func (w *Watch) now() []Alert {
	w.Lock()
	defer w.Unlock()
	return append([]Alert{}, w.all...)
}

func (w *Watch) follow() {
	for ; ; time.Sleep(5 * time.Second) {
		w.look(alertsOf(readAll().sessions))
	}
}
