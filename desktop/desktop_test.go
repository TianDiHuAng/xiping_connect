package desktop

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestMapNegativeMonitor(t *testing.T) {
	r := image.Rect(-1920, -120, 0, 960)
	for _, tt := range []struct {
		x, y float64
		want image.Point
	}{
		{0, 0, image.Pt(-1920, -120)}, {.5, .5, image.Pt(-960, 420)}, {1, 1, image.Pt(-1, 959)},
	} {
		p, err := validate(r, Event{Kind: "move", X: tt.x, Y: tt.y})
		if err != nil || p != tt.want {
			t.Errorf("got %v %v, want %v", p, err, tt.want)
		}
	}
}

func TestRejectInvalidEventsBeforeDispatch(t *testing.T) {
	r := image.Rect(0, 0, 10, 10)
	for _, e := range []Event{{Kind: "move", X: math.NaN()}, {Kind: "down", Y: math.Inf(1)}, {Kind: "click", X: -.1}, {Kind: "right", Y: 1.1}, {Kind: "scroll", Delta: 11}, {Kind: "scroll"}, {Kind: "key", Key: "ctrl+alt+t"}, {Kind: "text", Text: "a\x00b"}, {Kind: "text", Text: "\xff"}, {Kind: "text", Text: strings.Repeat("a", 4097)}, {Kind: "exec"}} {
		if _, err := validate(r, e); err == nil {
			t.Errorf("accepted %q", e.Kind)
		}
	}
	if _, err := validate(image.Rectangle{}, Event{Kind: "move"}); err == nil {
		t.Error("empty screen")
	}
}

func TestX11MonitorGeometry(t *testing.T) {
	got, err := parseMonitors("Monitors: 2\n 0: +*eDP 1920/309x1080/174+1080+0  eDP\n 1: +DP-1 1080/210x1920/360+0+15 DP-1\n")
	if err != nil || !slices.Equal(got, []image.Rectangle{image.Rect(1080, 0, 3000, 1080), image.Rect(0, 15, 1080, 1935)}) {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := parseMonitors("Monitors: 0"); err == nil {
		t.Error("missing monitors")
	}
}

func TestX11InputArgs(t *testing.T) {
	for _, tt := range []struct {
		e    Event
		want []string
	}{
		{Event{Kind: "scroll", Delta: -2}, []string{"mousemove", "10", "20", "click", "--repeat", "2", "--delay", "10", "5"}},
		{Event{Kind: "key", Key: "PageUp"}, []string{"key", "Prior"}},
		{Event{Kind: "text", Text: "--help"}, []string{"type", "--delay", "1", "--file", "-"}},
	} {
		if args := xArgs(image.Pt(10, 20), tt.e); !slices.Equal(args, tt.want) {
			t.Errorf("%v want %v", args, tt.want)
		}
	}
}
