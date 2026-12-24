package main

import "testing"

func TestAMessageFromAProjectThread(t *testing.T) {
	s := &Transcript{}
	wake := "@\"/tmp/a.png\" <wake reason=\"mention\">\n<project id=\"p\"><message trigger=\"true\" from=\"human\">Make it &#39;blue&#39;\n<attachment kind=\"image\" name=\"a.png\"/></message></project></wake>"
	s.feedUser(object{}, wake, 1)
	s.feedUser(object{}, "<system-note>nothing typed</system-note>", 2)
	if len(s.requests) != 1 || s.requests[0].Text != "Make it 'blue'" {
		t.Fatal(s.requests)
	}
}
