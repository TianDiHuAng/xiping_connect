package desktop

import (
	"errors"
	"image"
	"regexp"
	"strconv"
	"strings"
)

// xrandr --listactivemonitors reports pixel/mm pairs followed by signed offsets.
var geometry = regexp.MustCompile(`^(\d+)(?:/\d+)?x(\d+)(?:/\d+)?([+-]\d+)([+-]\d+)$`)

func parseMonitors(out string) ([]image.Rectangle, error) {
	var screens []image.Rectangle
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		m := geometry.FindStringSubmatch(fields[2])
		if m == nil {
			continue
		}
		var v [4]int
		for i, s := range m[1:] {
			n, err := strconv.Atoi(s)
			if err != nil {
				return nil, err
			}
			v[i] = n
		}
		p := image.Pt(v[2], v[3])
		r := image.Rectangle{Min: p, Max: p.Add(image.Pt(v[0], v[1]))}
		if validRect(r) {
			screens = append(screens, r)
		}
	}
	if len(screens) == 0 {
		return nil, errors.New("no active X11 monitor")
	}
	return screens, nil
}

// Only validated numbers and fixed key symbols enter argv. Text goes over stdin.
func xArgs(p image.Point, e Event) []string {
	pos := []string{"mousemove", strconv.Itoa(p.X), strconv.Itoa(p.Y)}
	switch e.Kind {
	case "key":
		return []string{"key", keys[e.Key].symbol}
	case "text":
		return []string{"type", "--delay", "1", "--file", "-"}
	case "down":
		return append(pos, "mousedown", "1")
	case "up":
		return append(pos, "mouseup", "1")
	case "click":
		return append(pos, "click", "1")
	case "right":
		return append(pos, "click", "3")
	case "scroll":
		button, count := "4", e.Delta
		if count < 0 {
			button, count = "5", -count
		}
		return append(pos, "click", "--repeat", strconv.Itoa(count), "--delay", "10", button)
	}
	return pos
}
