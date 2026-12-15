package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestViewerFramePolicy(t *testing.T) {
	for _, tc := range []struct {
		path  string
		local bool
		want  string
	}{{"/", true, "'none'"}, {"/viewer", true, "'self'"}, {"/", false, "'none'"}} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.RemoteAddr = "127.0.0.1:443"
		w := httptest.NewRecorder()
		serveUI(tc.local, newHost()).ServeHTTP(w, r)
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors "+tc.want) {
			t.Error(tc.path, w.Header())
		}
	}
}

func TestLoginOnlyFromCurrentNetwork(t *testing.T) {
	h := newHost()
	var opened string
	h.openLogin = func(u string) error { opened = u; return nil }
	c := command{Action: "login", Addr: "https://example.org"}
	if h.run(c) == nil || opened != "" {
		t.Fatal("login while offline")
	}
	h.mesh = &personal{Status: "login", Login: "https://login.tailscale.com/a/example"}
	if h.run(c) != nil || opened != h.mesh.Login {
		t.Fatal("login must open the current official URL")
	}
}
