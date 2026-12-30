package chain

import (
	"bytes"
	"testing"
)

func TestLocalConsoleFont(t *testing.T) {
	a, _ := nodeFixture(t)
	w := browserRequest(a, "/console-han.woff2", "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "font/woff2" || !bytes.HasPrefix(w.Body.Bytes(), []byte("wOF2")) || w.Body.Len() > 220*1024 {
		t.Fatal("font response", w.Code, w.Body.Len())
	}
	for _, name := range []string{"nodes.css", "lan.css", "panel.css"} {
		styles, e := assets.ReadFile("ui/" + name)
		if e != nil || !bytes.Contains(styles, []byte("url(\"/console-han.woff2\")")) || !bytes.Contains(styles, []byte("unicode-range:")) {
			t.Fatal(name)
		}
	}
}
