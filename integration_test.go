package main

import (
	"encoding/json"
	"image"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEmbeddedUI(t *testing.T) {
	h := newHost()
	for _, local := range []bool{true, false} {
		handler := serveUI(local, h)
		for path, mime := range map[string]string{"/": "text/html", "/style.css": "text/css", "/remote.mjs": "javascript", "/common.mjs": "javascript", "/host.mjs": "javascript", "/mapping.mjs": "javascript", "/logo.svg": "image/svg+xml"} {
			req := httptest.NewRequest("GET", path, nil)
			req.RemoteAddr = "127.0.0.1:4231"
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != 200 || !strings.Contains(res.Header().Get("Content-Type"), mime) {
				t.Errorf("%s status %d, type %s", path, res.Code, res.Header().Get("Content-Type"))
			}
		}
	}
}

func TestPanelLifecycle(t *testing.T) {
	h := newHost()
	h.origin = "http://127.0.0.1:45000"
	h.displays = func() ([]image.Rectangle, error) { return []image.Rectangle{image.Rect(0, 0, 1280, 720)}, nil }
	defer h.stop()
	post := func(action string) map[string]any {
		req := httptest.NewRequest("POST", h.origin+"/api", strings.NewReader(action))
		req.Header.Set("Origin", h.origin)
		req.Header.Set("X-Qiping", h.token)
		res := httptest.NewRecorder()
		h.panel(res, req)
		var data map[string]any
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &data) != nil {
			t.Fatal(res.Body)
		}
		return data
	}
	state := post(`{"action":"start","addr":"127.0.0.1"}`)
	if !strings.HasPrefix(state["url"].(string), "https://127.0.0.1:") || !strings.HasPrefix(state["qr"].(string), "data:image/png;base64,") || len(state["fingerprint"].(string)) != 64 {
		t.Fatal("no invite")
	}
	h.tick(time.Now().Add(91 * time.Second))
	if h.server != nil || h.pin != "" || h.url != "" {
		t.Fatal("stale host")
	}
}

func TestWakePermission(t *testing.T) {
	h := newHost()
	p := &peer{live: true, control: true}
	m := message{}
	m.Kind = "wake"
	called := 0
	h.sendWake = func(mac, addr string) error {
		if mac != "02-11-22-33-44-55" || addr != "192.168.1.20" {
			t.Fatal(mac, addr)
		}
		called++
		return nil
	}
	if h.input(p, m) == nil {
		t.Fatal("not opted in")
	}
	p.wakeMAC = "02-11-22-33-44-55"
	p.localAddr = "192.168.1.20"
	m.Text = "02-22-22-33-44-55"
	if h.input(p, m) != nil || h.input(p, m) == nil || called != 1 {
		t.Fatal("expected one wake of the approved device")
	}
}
