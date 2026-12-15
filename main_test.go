package main

import (
	"bytes"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestPairing(t *testing.T) {
	now := time.Now()
	h := newHost()
	h.issue(now)
	code := h.pin
	if len(code) != 6 || h.claim("", now) || h.claim(code, now.Add(6*time.Minute)) {
		t.Fatal("expired or blank code accepted")
	}
	h.issue(now)
	code = h.pin
	if !h.claim(code, now) || h.claim(code, now) {
		t.Fatal("code must be single use")
	}
	h.issue(now)
	code = h.pin
	for range 5 {
		h.claim("bad", now)
	}
	if h.claim(code, now) {
		t.Fatal("too many guesses")
	}
}

func TestWOL(t *testing.T) {
	packet, err := magicPacket("02-11-22-33-44-55")
	if err != nil || len(packet) != 102 || !bytes.Equal(packet[:6], bytes.Repeat([]byte{255}, 6)) || !bytes.Equal(packet[6:], bytes.Repeat([]byte{2, 17, 34, 51, 68, 85}, 16)) {
		t.Fatal(packet, err)
	}
	for _, bad := range []string{"00:00:00:00:00:00", "ff:ff:ff:ff:ff:ff", "01:02", "00:11:22:33:44:55:66:77"} {
		if _, err := magicPacket(bad); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestRelease(t *testing.T) {
	h := newHost()
	calls := 0
	h.release = func() { calls++ }
	h.until = time.Now()
	h.tick(time.Now())
	h.tick(time.Now())
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestConsentStream(t *testing.T) {
	h := newHost()
	h.screens = []image.Rectangle{image.Rect(-640, 0, 0, 480)}
	h.capture = func(r image.Rectangle) (image.Image, error) { return image.NewRGBA(r), nil }
	h.issue(time.Now())
	pin := h.pin
	ts := httptest.NewTLSServer(http.HandlerFunc(h.socket))
	defer ts.Close()
	h.url = ts.URL
	d := websocket.Dialer{TLSClientConfig: ts.Client().Transport.(*http.Transport).TLSClientConfig}
	conn, _, err := d.Dial("wss"+strings.TrimPrefix(ts.URL, "https"), http.Header{"Origin": {ts.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(4 * time.Second))
	send := func(msg string) {
		t.Helper()
		if err := conn.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(kind string) {
		t.Helper()
		var v struct{ Kind string }
		if err := conn.ReadJSON(&v); err != nil || v.Kind != kind {
			t.Fatal(v, err)
		}
	}
	send(`{"pin":"` + pin + `"}`)
	expect("waiting")
	h.mu.Lock()
	if h.peer == nil || h.peer.live {
		t.Fatal("unexpected live stream")
	}
	h.accept(false, false)
	h.mu.Unlock()
	expect("ready")
	send(`{"kind":"click"}`)
	expect("error")
	send(`{"kind":"clipboard","text":"hello"}`)
	expect("error")
	send(`{"kind":"frame","width":480}`)
	k, b, err := conn.ReadMessage()
	if err != nil || k != websocket.BinaryMessage {
		t.Fatal(k, string(b), err)
	}
	frame, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil || frame.Bounds().Dx() != 480 || frame.Bounds().Dy() != 360 {
		t.Fatal(frame, err)
	}
	h.mu.Lock()
	h.drop()
	h.mu.Unlock()
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("session still active")
	}
}

func TestPanelIsolation(t *testing.T) {
	h := newHost()
	req := httptest.NewRequest("POST", "http://127.0.0.1/api", strings.NewReader(`{"action":"state"}`))
	w := httptest.NewRecorder()
	h.panel(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
