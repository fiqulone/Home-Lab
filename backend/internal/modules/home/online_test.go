package home

import "testing"

func TestOnlineLinks(t *testing.T) {
	if !SafeURL("https://notes.home.arpa/start") {
		t.Fatal("local link rejected")
	}
	for _, raw := range []string{
		"http://notes.home.arpa",
		"https://homelabs.home.arpa",
		"https://notes.home.arpa:8443",
		"https://notes.home.arpa.example.org",
		"https://example.org@notes.home.arpa",
		"https://notes.home.arpa/?key=sample",
		"https://notes.home.arpa/#sample",
		"javascript:void(0)",
		"//notes.home.arpa",
	} {
		if SafeURL(raw) {
			t.Fatal("unsafe online link")
		}
	}
}
