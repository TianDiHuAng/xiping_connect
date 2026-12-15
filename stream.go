package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"image"
	"image/jpeg"
	"net"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/image/draw"
	"qiping/desktop"
)

type peer struct {
	deviceID                       string
	wakeMAC, localAddr             string
	conn                           *websocket.Conn
	id, addr                       string
	live, control, clipboard, drag bool
	last                           desktop.Event
	screen                         int
	since, deadline                time.Time
}

// State transitions and input are serialized with the host's stop action.
func (h *host) releaseMouse() {
	p := h.peer
	if p != nil && p.drag {
		p.last.Kind = "up"
		desktop.Input(h.screens[p.screen], p.last)
		p.drag = false
	}
}
func (h *host) drop() {
	if h.peer != nil {
		h.releaseMouse()
		h.peer.conn.Close()
		h.peer = nil
	}
}
func (p *peer) send(data any) error {
	p.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	return p.conn.WriteJSON(data)
}
func (h *host) accept(control, clipboard bool) {
	p := h.peer
	p.live = true
	p.control = control
	p.clipboard = clipboard
	p.since = time.Now()
	p.deadline = p.since.Add(4 * time.Hour)
	sizes := [][2]int{}
	for _, r := range h.screens {
		sizes = append(sizes, [2]int{r.Dx(), r.Dy()})
	}
	if p.send(map[string]any{"kind": "ready", "screens": sizes, "control": control, "clipboard": clipboard, "wake": p.wakeMAC != ""}) != nil {
		h.drop()
	}
}

type message struct {
	desktop.Event
	Screen, Width, Quality int
}

func (h *host) socket(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin != "https://"+r.Host {
		http.Error(w, "invalid origin", 403)
		return
	}
	u := websocket.Upgrader{HandshakeTimeout: 4 * time.Second}
	ws, err := u.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	ws.SetReadLimit(16384)
	ws.SetReadDeadline(time.Now().Add(12 * time.Second))
	var first struct{ Pin string }
	if ws.ReadJSON(&first) != nil {
		return
	}
	addr, _, _ := net.SplitHostPort(r.RemoteAddr)
	localAddr, _, _ := net.SplitHostPort(ws.LocalAddr().String())
	now := time.Now()
	p := &peer{conn: ws, id: rand.Text(), addr: addr, localAddr: localAddr, since: now, deadline: now.Add(time.Minute)}
	h.mu.Lock()
	if origin != h.url || !h.claim(first.Pin, now) {
		h.mu.Unlock()
		p.send(map[string]string{"kind": "denied"})
		return
	}
	h.peer = p
	h.servePeer(p, nil)
}

// Called with h.mu held. Both transports share the same authorization and input checks.
func (h *host) servePeer(p *peer, g *grant) {
	ws := p.conn
	var err error
	if g != nil {
		h.accept(g.Control, false)
	} else {
		err = p.send(map[string]string{"kind": "waiting"})
	}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.peer == p {
			h.stop()
		}
	}()
	if err != nil {
		return
	}
	var next time.Time
	for {
		ws.SetReadDeadline(time.Now().Add(75 * time.Second))
		var m message
		if ws.ReadJSON(&m) != nil {
			return
		}
		h.mu.Lock()
		if h.peer != p || !p.live || !time.Now().Before(p.deadline) {
			h.mu.Unlock()
			return
		}
		if m.Screen < 0 || m.Screen >= len(h.screens) {
			h.mu.Unlock()
			return
		}
		rect := h.screens[m.Screen]
		if m.Kind == "frame" {
			if m.Screen != p.screen {
				h.releaseMouse()
				p.screen = m.Screen
			}
			h.mu.Unlock()
			if delay := time.Until(next); delay > 0 {
				time.Sleep(delay)
			}
			next = time.Now().Add(50 * time.Millisecond)
			h.mu.Lock()
			active := h.peer == p
			h.mu.Unlock()
			if !active {
				return
			}
			data, err := h.frame(rect, m.Width, m.Quality)
			h.mu.Lock()
			active = h.peer == p
			h.mu.Unlock()
			if !active {
				return
			}
			if err != nil {
				p.send(map[string]string{"kind": "captureError", "message": err.Error()})
				return
			}
			ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if ws.WriteMessage(websocket.BinaryMessage, data) != nil {
				return
			}
			continue
		}
		err := h.input(p, m)
		h.mu.Unlock()
		if err != nil {
			if p.send(map[string]string{"kind": "error", "message": err.Error()}) != nil {
				return
			}
		} else if m.Kind == "wake" {
			if p.send(map[string]string{"kind": "woke"}) != nil {
				return
			}
		} else if m.Kind == "clipboard" || m.Kind == "text" {
			if p.send(map[string]string{"kind": "sent"}) != nil {
				return
			}
		}
	}
}
func (h *host) input(p *peer, m message) error {
	if m.Kind == "wake" && p.wakeMAC != "" {
		if err := h.sendWake(p.wakeMAC, p.localAddr); err != nil {
			return err
		}
		p.wakeMAC = ""
		return nil
	}
	if m.Kind == "clipboard" && p.clipboard {
		return desktop.Clipboard(m.Text)
	}
	if !p.control || m.Screen != p.screen || m.Kind == "clipboard" {
		return errors.New("主机未允许此操作")
	}
	switch m.Kind {
	case "move", "click", "right", "down", "up", "scroll", "key", "text":
	default:
		return errors.New("不支持此操作")
	}
	if err := desktop.Input(h.screens[p.screen], m.Event); err != nil {
		return err
	}
	switch m.Kind {
	case "down":
		p.drag = true
		p.last = m.Event
	case "move":
		p.last = m.Event
	case "up":
		p.drag = false
	}
	return nil
}
func (h *host) frame(rect image.Rectangle, width, quality int) ([]byte, error) {
	img, err := h.capture(rect)
	if err != nil {
		return nil, err
	}
	width = min(2560, max(480, width))
	if quality == 0 {
		quality = 74
	}
	b := img.Bounds()
	if b.Dx() > width {
		dst := image.NewRGBA(image.Rect(0, 0, width, max(1, b.Dy()*width/b.Dx())))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		img = dst
	}
	var buf bytes.Buffer
	err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: min(92, max(35, quality))})
	return buf.Bytes(), err
}
