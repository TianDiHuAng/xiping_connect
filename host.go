package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/boombuler/barcode/qr"
	"qiping/desktop"
)

type host struct {
	openLogin                                func(string) error
	mesh                                     *personal
	ticket                                   linkTicket
	grant                                    *grant
	meshClosing                              chan struct{}
	displays                                 func() ([]image.Rectangle, error)
	sendWake                                 func(string, string) error
	mu                                       sync.Mutex
	token, origin, url, fingerprint, pin, qr string
	expires, heartbeat, until                time.Time
	attempts                                 int
	server                                   *http.Server
	peer                                     *peer
	screens                                  []image.Rectangle
	capture                                  func(image.Rectangle) (image.Image, error)
	release                                  func()
	quit                                     chan struct{}
}

func newHost() *host {
	return &host{token: rand.Text(), openLogin: openBrowser, displays: desktop.Screens, sendWake: wake, capture: desktop.Capture, quit: make(chan struct{}, 1)}
}

func (h *host) issue(now time.Time) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		panic(err)
	}
	h.pin = fmt.Sprintf("%06d", n)
	h.expires = now.Add(5 * time.Minute)
	h.attempts = 0
}
func (h *host) claim(pin string, now time.Time) bool {
	if h.pin == "" || !now.Before(h.expires) || h.peer != nil {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(pin), []byte(h.pin)) != 1 {
		h.attempts++
		if h.attempts >= 5 {
			h.pin = ""
		}
		return false
	}
	h.pin = ""
	return true
}
func (h *host) sleep() {
	if h.release != nil {
		h.release()
		h.release = nil
	}
	h.until = time.Time{}
}
func (h *host) stop() {
	h.drop()
	if h.server != nil {
		h.server.Close()
		h.server = nil
	}
	h.url = ""
	h.fingerprint = ""
	h.pin = ""
	h.qr = ""
}
func (h *host) tick(now time.Time) {
	if !now.Before(h.until) {
		h.sleep()
	}
	if h.grant != nil && (!now.Before(h.grant.Expires) || now.Sub(h.heartbeat) > 90*time.Second) {
		h.grant = nil
	}
	if h.server == nil && h.peer == nil {
		return
	}
	if now.Sub(h.heartbeat) > 90*time.Second || (h.peer == nil && (h.pin == "" || !now.Before(h.expires))) || (h.peer != nil && now.After(h.peer.deadline)) {
		h.stop()
	}
}
func addresses() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			out = append(out, n.IP.String())
		}
	}
	return append(out, "127.0.0.1")
}
func qrImage(url string) string {
	code, err := qr.Encode(url, qr.M, qr.Auto)
	if err != nil {
		return ""
	}
	size := code.Bounds().Dx()
	img := image.NewGray(image.Rect(0, 0, (size+8)*8, (size+8)*8))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	for y := range size {
		for x := range size {
			if color.GrayModel.Convert(code.At(x, y)).(color.Gray).Y < 128 {
				draw.Draw(img, image.Rect((x+4)*8, (y+4)*8, (x+5)*8, (y+5)*8), image.Black, image.Point{}, draw.Src)
			}
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}
func (h *host) start(addr string) error {
	ip := net.ParseIP(addr)
	if ip == nil || ip.To4() == nil || (!ip.IsPrivate() && !ip.IsLoopback()) {
		return errors.New("请选择本机局域网地址")
	}
	screens, err := h.displays()
	if err != nil {
		return err
	}
	if len(screens) == 0 {
		return errors.New("未检测到显示器")
	}
	cert, fp, err := certificate(ip)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp4", ip.String()+":0")
	if err != nil {
		return err
	}
	h.stop()
	h.screens = screens
	h.url = "https://" + ln.Addr().String()
	h.fingerprint = fp
	h.qr = qrImage(h.url)
	h.issue(time.Now())
	h.server = &http.Server{Handler: serveUI(false, h), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	go h.server.Serve(tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}))
	return nil
}
func magicPacket(mac string) ([]byte, error) {
	m, err := net.ParseMAC(mac)
	if err != nil || len(m) != 6 || m[0]&1 != 0 || bytes.Equal(m, make([]byte, 6)) {
		return nil, errors.New("请输入有效的网卡 MAC 地址")
	}
	return append(bytes.Repeat([]byte{255}, 6), bytes.Repeat(m, 16)...), nil
}
func wake(mac, addr string) error {
	packet, err := magicPacket(mac)
	if err != nil {
		return err
	}
	ip := net.ParseIP(addr)
	if ip == nil || !ip.IsPrivate() {
		return errors.New("请先选择局域网网卡")
	}
	c, err := net.DialUDP("udp4", &net.UDPAddr{IP: ip}, &net.UDPAddr{IP: net.IPv4bcast, Port: 9})
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = c.Write(packet)
	return err
}

type command struct {
	Action, Addr, Mac, ID string
	Control, Clipboard    bool
	Minutes               int
}

func (h *host) run(c command) error {
	switch c.Action {
	case "state":
		return nil
	case "start":
		if h.peer == nil && h.grant == nil {
			return h.start(c.Addr)
		}
	case "personal":
		return h.startMesh()
	case "login":
		if h.mesh != nil && h.mesh.Status == "login" && strings.HasPrefix(h.mesh.Login, "https://login.tailscale.com/") {
			return h.openLogin(h.mesh.Login)
		}
		return errors.New("当前登录链接不可用，请重新开启个人网络")
	case "disconnect":
		h.stopMesh()
		return nil
	case "connect":
		return h.invite(c.ID)
	case "grant":
		return h.grantOnce(c)
	case "revoke":
		h.grant = nil
		return nil
	case "refresh":
		if h.server != nil && h.peer == nil {
			h.issue(time.Now())
			return nil
		}
	case "stop":
		h.stop()
		return nil
	case "accept":
		if h.peer != nil && h.peer.id == c.ID && !h.peer.live && time.Now().Before(h.peer.deadline) {
			if c.Mac != "" {
				if _, err := magicPacket(c.Mac); err != nil {
					return err
				}
				h.peer.wakeMAC = c.Mac
			}
			h.accept(c.Control, c.Clipboard)
			return nil
		}
	case "awake":
		if c.Minutes < 0 || c.Minutes > 1440 {
			break
		}
		h.sleep()
		if c.Minutes == 0 {
			return nil
		}
		release, err := desktop.Awake()
		if err != nil {
			return err
		}
		h.release = release
		h.until = time.Now().Add(time.Duration(c.Minutes) * time.Minute)
		return nil
	case "wake":
		return wake(c.Mac, c.Addr)
	case "quit":
		h.stopMesh()
		h.stop()
		h.sleep()
		return nil
	}
	return errors.New("请求已过期，请重试")
}
func (h *host) panel(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.Header.Get("Origin") != h.origin || "http://"+r.Host != h.origin || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Qiping")), []byte(h.token)) != 1 {
		http.Error(w, "本机控制台验证失败，请从启动窗口重新打开", 403)
		return
	}
	var c command
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&c) != nil {
		http.Error(w, "无效请求", 400)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.heartbeat = time.Now()
	if err := h.run(c); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	name, _ := os.Hostname()
	s := map[string]any{"name": name, "os": runtime.GOOS, "addresses": addresses(), "url": h.url, "fingerprint": h.fingerprint, "pin": h.pin, "remaining": max(0, int(time.Until(h.expires).Seconds())), "awake": max(0, int(time.Until(h.until).Seconds()))}
	if h.url != "" && h.peer == nil {
		s["qr"] = h.qr
	}
	s["mesh"] = h.mesh
	s["grant"] = h.grant
	if c.Action == "connect" {
		s["ticket"] = h.ticket.code
	}
	if p := h.peer; p != nil {
		s["personalSession"] = p.deviceID != ""
		s["peer"] = map[string]any{"id": p.id, "addr": p.addr, "live": p.live, "control": p.control, "clipboard": p.clipboard, "wake": p.wakeMAC != "", "seconds": int(time.Since(p.since).Seconds()), "remaining": max(0, int(time.Until(p.deadline).Seconds()))}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s)
	if c.Action == "quit" {
		select {
		case h.quit <- struct{}{}:
		default:
		}
	}
}
