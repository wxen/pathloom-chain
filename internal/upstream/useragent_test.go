package upstream

import (
	"strings"
	"testing"
)

func TestBrowserUserAgentHidesProjectIdentity(t *testing.T) {
	ua := strings.ToLower(BrowserUserAgent)
	for _, word := range []string{"pathloom", "claude", "anthropic"} {
		if strings.Contains(ua, word) {
			t.Fatalf("user-agent contains %q", word)
		}
	}
	if !strings.HasPrefix(BrowserUserAgent, "Mozilla/5.0 ") || !strings.Contains(BrowserUserAgent, " Chrome/") {
		t.Fatal("user-agent is not a desktop Chrome identity")
	}
}
