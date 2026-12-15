package desktop

import "testing"

func TestUnsupportedDisplay(t *testing.T) {
	t.Setenv("DISPLAY", ":0")
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	if err := requireX11(); err == nil {
		t.Error("allowed Wayland via XWayland")
	}
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if err := requireX11(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DISPLAY", "")
	if err := requireX11(); err == nil {
		t.Error("allowed missing display")
	}
}
