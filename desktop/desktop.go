// Package desktop provides local desktop operations. Callers must authorize each request.
package desktop

import (
	"errors"
	"image"
	"strings"
	"unicode/utf8"
)

type Event struct {
	Kind  string  `json:"kind"`
	Key   string  `json:"key"`
	Text  string  `json:"text"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Delta int     `json:"delta"` // Signed wheel detents, positive is up.
}

var keys = map[string]struct {
	vk     uint32
	symbol string
}{
	"ArrowLeft": {0x25, "Left"}, "ArrowUp": {0x26, "Up"}, "ArrowRight": {0x27, "Right"}, "ArrowDown": {0x28, "Down"},
	"Home": {0x24, "Home"}, "End": {0x23, "End"}, "PageUp": {0x21, "Prior"}, "PageDown": {0x22, "Next"},
	"Enter": {13, "Return"}, "Escape": {27, "Escape"}, "Tab": {9, "Tab"}, "Backspace": {8, "BackSpace"},
	"Delete": {0x2e, "Delete"}, "Insert": {0x2d, "Insert"}, " ": {32, "space"}, "Space": {32, "space"},
}

func validRect(r image.Rectangle) bool {
	return !r.Empty() && r.Min.X >= -65536 && r.Min.Y >= -65536 && r.Max.X <= 65536 && r.Max.Y <= 65536 && r.Dx()*r.Dy() <= 40_000_000
}

func validText(s string, limit int) bool {
	return len(s) <= limit && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func validate(r image.Rectangle, e Event) (image.Point, error) {
	ok := false
	switch e.Kind {
	case "click", "move", "right", "down", "up":
		ok = true
	case "scroll":
		ok = e.Delta != 0 && e.Delta >= -10 && e.Delta <= 10
	case "key":
		_, ok = keys[e.Key]
	case "text":
		ok = e.Text != "" && validText(e.Text, 4096)
	}
	if !ok || !validRect(r) || !(e.X >= 0 && e.X <= 1 && e.Y >= 0 && e.Y <= 1) {
		return image.Point{}, errors.New("invalid desktop event")
	}
	// Rectangle.Max is exclusive, but the normalized right/bottom edges are legal.
	return r.Min.Add(image.Pt(min(int(e.X*float64(r.Dx())), r.Dx()-1), min(int(e.Y*float64(r.Dy())), r.Dy()-1))), nil
}

func Input(r image.Rectangle, e Event) error {
	p, err := validate(r, e)
	if err != nil {
		return err
	}
	return input(p, e)
}

func Clipboard(text string) error {
	if !validText(text, 1<<20) {
		return errors.New("invalid clipboard text")
	}
	return clipboard(text)
}

func Capture(r image.Rectangle) (image.Image, error) {
	if !validRect(r) {
		return nil, errors.New("invalid screen dimensions")
	}
	return capture(r)
}
