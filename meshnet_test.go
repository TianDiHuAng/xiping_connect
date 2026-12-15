//go:build meshcheck

package main

import (
	"context"
	"image"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
	"tailscale.com/types/logger"
)

// Real WireGuard nodes, local test coordination and relay, no external account.
func TestPrivateNetwork(t *testing.T) {
	control := &testcontrol.Server{AllNodesSameUser: true, DERPMap: integration.RunDERPAndSTUN(t, logger.Discard, "127.0.0.1"), Logf: logger.Discard}
	control.HTTPTestServer = httptest.NewUnstartedServer(control)
	control.HTTPTestServer.Start()
	defer control.HTTPTestServer.Close()
	node := func(name string) *host {
		h := newHost()
		h.heartbeat = time.Now()
		h.displays = func() ([]image.Rectangle, error) { return []image.Rectangle{image.Rect(0, 0, 640, 480)}, nil }
		h.capture = func(r image.Rectangle) (image.Image, error) { return image.NewRGBA(r), nil }
		ctx, cancel := context.WithCancel(context.Background())
		m := &personal{Status: "starting", done: make(chan struct{}), cancel: cancel}
		h.mesh = m
		go h.runMesh(ctx, m, &tsnet.Server{Dir: t.TempDir(), Hostname: "qiping-" + name, ControlURL: control.HTTPTestServer.URL, UserLogf: logger.Discard})
		return h
	}
	a, b := node("laptop"), node("home")
	defer func() {
		for _, h := range []*host{a, b} {
			h.mu.Lock()
			h.stopMesh()
			h.mu.Unlock()
			<-h.meshClosing
		}
	}()
	deadline := time.After(25 * time.Second)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		a.mu.Lock()
		b.mu.Lock()
		ok := len(a.mesh.Devices) == 1 && len(b.mesh.Devices) == 1
		b.mu.Unlock()
		a.mu.Unlock()
		if ok {
			break
		}
		select {
		case <-deadline:
			t.Fatal("devices not discovered")
		case <-tick.C:
		}
	}
	a.mu.Lock()
	dest := a.mesh.Devices[0]
	dial := a.mesh.dial
	a.mu.Unlock()
	b.mu.Lock()
	err := b.grantOnce(command{ID: b.mesh.Devices[0].ID, Minutes: 10})
	b.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	d := websocket.Dialer{NetDialContext: dial, HandshakeTimeout: 10 * time.Second}
	c, _, err := d.Dial("ws://"+dest.ip+meshPort+"/qiping", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(8 * time.Second))
	var v struct{ Kind string }
	if err := c.ReadJSON(&v); err != nil || v.Kind != "ready" {
		t.Fatal(err, v)
	}
	c.WriteJSON(map[string]string{"kind": "frame"})
	if k, _, err := c.ReadMessage(); err != nil || k != websocket.BinaryMessage {
		t.Fatal(err, k)
	}
}
