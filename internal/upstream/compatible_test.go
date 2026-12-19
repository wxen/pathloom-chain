package upstream

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestHeaderlessConnectCompatibility(t *testing.T) {
	for _, test := range []struct {
		line      string
		optIn, ok bool
	}{
		{"HTTP/1.0 200 Connection established\r\n\r\n", true, true},
		{"HTTP/1.0 200 Connection established\r\n\r\n", false, false},
		{"HTTP/1.0 200 OK\r\nX-Other: yes\r\n\r\n", true, false},
		{"HTTP/1.0 200 OK\r\nContent-Length: 0\r\n\r\n", true, false},
		{"HTTP/1.0 407 Failed\r\n\r\n", true, false},
		{"HTTP/1.0 302 Redirect\r\n\r\n", true, false},
		{"HTTP/1.1 200 OK\r\nConnection: close\r\n\r\n", true, false},
		{"HTTP/1.1 200 OK\r\n\r\n", false, true},
	} {
		e := readConnectReply(context.Background(), bufio.NewReader(strings.NewReader(test.line)), &http.Request{Method: "CONNECT"}, test.optIn)
		if (e == nil) != test.ok {
			t.Errorf("unexpected result for %q %v", test.line, e)
		}
	}
}
