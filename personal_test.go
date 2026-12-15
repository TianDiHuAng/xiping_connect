package main

import (
	"context"
	"image"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
)

func TestOnlyMyDevices(t *testing.T) {
	s := &ipnstate.Status{BackendState: "Running", Self: &ipnstate.PeerStatus{ID: "self", UserID: 10}, Peer: map[key.NodePublic]*ipnstate.PeerStatus{}}
	for _, p := range []ipnstate.PeerStatus{{ID: "mine", UserID: 10, HostName: "qiping-home", Online: true}, {ID: "other", UserID: 12, HostName: "qiping-home"}, {ID: "shared", UserID: 10, AltSharerUserID: 55, HostName: "qiping-work"}, {ID: "otherApp", UserID: 10, HostName: "nas"}} {
		p.TailscaleIPs = []netip.Addr{netip.MustParseAddr("100.64.0.1")}
		s.Peer[key.NewNode().Public()] = &p
	}
	ds := myDevices(s)
	if len(ds) != 1 || ds[0].ID != "mine" || !ds[0].Online {
		t.Fatal(ds)
	}
	s.Self.UserID = 0
	if len(myDevices(s)) != 0 {
		t.Fatal("owner missing")
	}
}

// Exercise both endpoints with a loopback substitute for the encrypted network.
func testPair(t *testing.T) (*host, *host) {
	t.Helper()
	a, b := newHost(), newHost()
	a.heartbeat = time.Now()
	b.heartbeat = time.Now()
	b.displays = func() ([]image.Rectangle, error) { return []image.Rectangle{image.Rect(0, 0, 640, 480)}, nil }
	b.capture = func(r image.Rectangle) (image.Image, error) { return image.NewRGBA(r), nil }
	b.mesh = &personal{Status: "online", Devices: []device{{ID: "laptop", Name: "Laptop", Online: true}}, identify: func(context.Context, string) (string, error) { return "laptop", nil }}
	remote := httptest.NewServer(b.incoming(b.mesh))
	t.Cleanup(remote.Close)
	a.mesh = &personal{Status: "online", Devices: []device{{ID: "home", Name: "Home", Online: true, ip: "100.64.0.1"}}, dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "100.64.0.1:42816" {
			t.Errorf("unexpected target %q", addr)
		}
		return new(net.Dialer).DialContext(ctx, "tcp", remote.Listener.Addr().String())
	}}
	t.Cleanup(func() {
		for _, h := range []*host{a, b} {
			h.mu.Lock()
			h.stop()
			h.stopMesh()
			h.mu.Unlock()
		}
	})
	return a, b
}

func TestTwoPersonalClients(t *testing.T) {
	a, b := testPair(t)
	local := httptest.NewServer(serveUI(true, a))
	defer local.Close()
	a.origin = local.URL
	if err := a.run(command{Action: "connect", ID: "foreign"}); err == nil {
		t.Fatal("unknown peer")
	}
	if err := a.run(command{Action: "connect", ID: "home"}); err != nil {
		t.Fatal(err)
	}
	ticket := a.ticket.code
	open := func() *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(local.URL, "http")+"/link", http.Header{"Origin": {local.URL}})
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		c.WriteJSON(map[string]string{"ticket": ticket})
		return c
	}
	c := open()
	defer c.Close()
	var reply struct {
		Kind    string
		Control bool
	}
	if err := c.ReadJSON(&reply); err != nil || reply.Kind != "waiting" {
		t.Fatal(reply, err)
	}
	replay := open()
	defer replay.Close()
	if _, _, err := replay.ReadMessage(); err == nil {
		t.Fatal("ticket reused")
	}
	b.mu.Lock()
	if b.peer == nil || b.peer.live || b.peer.addr != "Laptop" {
		b.mu.Unlock()
		t.Fatal("remote consent missing")
	}
	err := b.run(command{Action: "accept", ID: b.peer.id})
	b.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ReadJSON(&reply); err != nil || reply.Kind != "ready" || reply.Control {
		t.Fatal(reply, err)
	}
	c.WriteJSON(map[string]string{"kind": "frame"})
	if k, _, err := c.ReadMessage(); err != nil || k != websocket.BinaryMessage {
		t.Fatal(k, err)
	}
	b.mu.Lock()
	b.tick(time.Now().Add(91 * time.Second))
	b.mu.Unlock()
	if _, _, err := c.ReadMessage(); err == nil {
		t.Fatal("session survived stale host")
	}
}

func TestPersonalGrant(t *testing.T) {
	_, b := testPair(t)
	if b.run(command{Action: "grant", ID: "other", Minutes: 60}) == nil {
		t.Fatal("foreign grant")
	}
	if err := b.run(command{Action: "grant", ID: "laptop", Minutes: 60, Control: true}); err != nil {
		t.Fatal(err)
	}
	if b.consumeGrant("other", time.Now()) != nil {
		t.Fatal("wrong device")
	}
	if g := b.consumeGrant("laptop", time.Now()); g == nil || !g.Control {
		t.Fatal("permission lost")
	}
	if b.consumeGrant("laptop", time.Now()) != nil {
		t.Fatal("grant reused")
	}
	if err := b.run(command{Action: "grant", ID: "laptop", Minutes: 60}); err != nil {
		t.Fatal(err)
	}
	if b.consumeGrant("laptop", time.Now().Add(time.Hour)) != nil {
		t.Fatal("expired grant")
	}
}
