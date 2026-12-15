package main

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tsnet"
)

const meshPort = ":42816"

type device struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	OS     string `json:"os"`
	Online bool   `json:"online"`
	ip     string
}
type personal struct {
	Status   string   `json:"status"`
	Login    string   `json:"login,omitempty"`
	Account  string   `json:"account,omitempty"`
	Message  string   `json:"message,omitempty"`
	Devices  []device `json:"devices"`
	identify func(context.Context, string) (string, error)
	dial     func(context.Context, string, string) (net.Conn, error)
	cancel   context.CancelFunc
	done     chan struct{}
	outbound *websocket.Conn
}
type grant struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Control bool      `json:"control"`
	Expires time.Time `json:"expires"`
}
type linkTicket struct {
	code, id string
	until    time.Time
}

func myDevices(s *ipnstate.Status) []device {
	var ds []device
	if s == nil || s.Self == nil || s.Self.UserID == 0 || s.BackendState != "Running" {
		return ds
	}
	for _, p := range s.Peer {
		if p == nil || p.ID == "" || p.ID == s.Self.ID || p.UserID != s.Self.UserID || p.AltSharerUserID != 0 || !strings.HasPrefix(p.HostName, "qiping-") {
			continue
		}
		for _, ip := range p.TailscaleIPs {
			if netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
				ds = append(ds, device{ID: string(p.ID), Name: strings.TrimPrefix(p.HostName, "qiping-"), OS: p.OS, Online: p.Online, ip: ip.String()})
				break
			}
		}
	}
	sort.Slice(ds, func(i, j int) bool {
		if ds[i].Name == ds[j].Name {
			return ds[i].ID < ds[j].ID
		}
		return ds[i].Name < ds[j].Name
	})
	return ds
}
func (m *personal) find(id string) (device, bool) {
	if m != nil && m.Status == "online" && id != "" {
		for _, d := range m.Devices {
			if d.ID == id {
				return d, true
			}
		}
	}
	return device{}, false
}
func (h *host) grantOnce(c command) error {
	d, ok := h.mesh.find(c.ID)
	if !ok || h.peer != nil || h.server != nil || c.Minutes < 1 || c.Minutes > 240 {
		return errors.New("请先停止当前共享，再选择自己的设备和有效时长")
	}
	h.grant = &grant{ID: d.ID, Name: d.Name, Control: c.Control, Expires: time.Now().Add(time.Duration(c.Minutes) * time.Minute)}
	return nil
}
func (h *host) consumeGrant(id string, now time.Time) *grant {
	g := h.grant
	if g == nil || g.ID != id || !now.Before(g.Expires) {
		return nil
	}
	h.grant = nil
	return g
}
func (h *host) startMesh() error {
	if h.mesh != nil {
		return errors.New("个人网络已开启")
	}
	if h.meshClosing != nil {
		select {
		case <-h.meshClosing:
		default:
			return errors.New("正在断开，请稍后再试")
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	name, _ := os.Hostname()
	if name == "" {
		name = "desktop"
	}
	dir := filepath.Join(base, "Qiping", "personal")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &personal{Status: "starting", cancel: cancel, done: make(chan struct{})}
	h.mesh = m
	server := &tsnet.Server{Dir: dir, Hostname: "qiping-" + name, UserLogf: func(string, ...any) {}}
	go h.runMesh(ctx, m, server)
	return nil
}
func (h *host) stopMesh() {
	m := h.mesh
	if m == nil {
		return
	}
	h.mesh = nil
	h.grant = nil
	h.ticket = linkTicket{}
	if h.peer != nil && h.peer.deviceID != "" {
		h.drop()
	}
	if m.outbound != nil {
		m.outbound.Close()
	}
	if m.cancel != nil {
		m.cancel()
	}
	h.meshClosing = m.done
}
func (h *host) runMesh(ctx context.Context, m *personal, server *tsnet.Server) {
	defer close(m.done)
	fail := func(msg string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		m.Status = "error"
		m.Message = msg
		m.Login = ""
		m.Devices = nil
	}
	lc, err := server.LocalClient()
	if err != nil {
		fail("无法启动个人网络，请检查网络及本机配置目录。")
		return
	}
	defer server.Close()
	h.mu.Lock()
	m.dial = server.Dial
	m.identify = func(ctx context.Context, addr string) (string, error) {
		w, err := lc.WhoIs(ctx, addr)
		if err != nil || w.Node == nil {
			return "", errors.New("身份校验失败")
		}
		return string(w.Node.StableID), nil
	}
	h.mu.Unlock()
	listener, err := server.Listen("tcp", meshPort)
	if err != nil {
		fail("无法开启设备连接，请重新连接个人网络。")
		return
	}
	svc := &http.Server{Handler: h.incoming(m), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 8192}
	defer svc.Close()
	exited := make(chan error, 1)
	go func() { exited <- svc.Serve(listener) }()
	for {
		timeout, cancel := context.WithTimeout(ctx, 4*time.Second)
		s, err := lc.Status(timeout)
		cancel()
		if ctx.Err() != nil {
			return
		}
		h.mu.Lock()
		m.Status = "starting"
		m.Login = ""
		m.Account = ""
		m.Message = ""
		m.Devices = nil
		switch {
		case err != nil:
			m.Message = "暂时无法查询网络状态，正在重试"
		case s.BackendState == "Running" && s.Self != nil && s.Self.UserID != 0:
			m.Status = "online"
			m.Account = s.User[s.Self.UserID].LoginName
			m.Devices = myDevices(s)
		case s.BackendState == "NeedsMachineAuth":
			m.Message = "请在 Tailscale 管理页批准这台电脑"
		case s.AuthURL != "":
			if u, err := url.Parse(s.AuthURL); err == nil && u.Scheme == "https" && u.Host == "login.tailscale.com" && u.User == nil {
				m.Login = s.AuthURL
				m.Status = "login"
			} else {
				m.Message = "无法识别登录地址，请检查 Tailscale 服务"
			}
		default:
			m.Message = "正连接 Tailscale，请检查网络是否可达"
		}
		if h.mesh == m && h.peer != nil && h.peer.deviceID != "" {
			if _, ok := m.find(h.peer.deviceID); !ok {
				h.drop()
			}
		}
		if h.mesh == m && h.grant != nil {
			if _, ok := m.find(h.grant.ID); !ok {
				h.grant = nil
			}
		}
		h.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-exited:
			fail("个人网络服务已停止，请重新开启。")
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// This handler is only bound to the embedded WireGuard network. The caller's
// identity comes from tsnet, never from an HTTP header or user-supplied name.
func (h *host) incoming(m *personal) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/qiping" || r.Header.Get("Origin") != "" {
			http.NotFound(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		id, err := m.identify(ctx, r.RemoteAddr)
		h.mu.Lock()
		d, ok := m.find(id)
		if err != nil || h.mesh != m || !ok || time.Since(h.heartbeat) > 90*time.Second {
			h.mu.Unlock()
			http.Error(w, "unavailable", 403)
			return
		}
		if h.peer != nil || h.server != nil || h.grant != nil && h.grant.ID != id {
			h.mu.Unlock()
			http.Error(w, "busy", 409)
			return
		}
		displays, err := h.displays()
		if err != nil || len(displays) == 0 {
			h.mu.Unlock()
			http.Error(w, "no display", 503)
			return
		}
		u := websocket.Upgrader{HandshakeTimeout: 4 * time.Second}
		ws, err := u.Upgrade(w, r, nil)
		if err != nil {
			h.mu.Unlock()
			return
		}
		defer ws.Close()
		ws.SetReadLimit(16384)
		now := time.Now()
		h.screens = displays
		p := &peer{conn: ws, id: rand.Text(), deviceID: id, addr: d.Name, since: now, deadline: now.Add(time.Minute)}
		h.peer = p
		h.servePeer(p, h.consumeGrant(id, now))
	})
}

func (h *host) invite(id string) error {
	d, ok := h.mesh.find(id)
	if !ok || !d.Online || h.mesh.outbound != nil {
		return errors.New("设备已离线或已有连接，请检查两端状态")
	}
	h.ticket = linkTicket{code: rand.Text(), id: id, until: time.Now().Add(30 * time.Second)}
	return nil
}
func (h *host) link(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != h.origin || "http://"+r.Host != h.origin {
		http.Error(w, "forbidden", 403)
		return
	}
	u := websocket.Upgrader{}
	ws, err := u.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	ws.SetReadLimit(16384)
	var req struct{ Ticket string }
	ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	if ws.ReadJSON(&req) != nil {
		return
	}
	h.mu.Lock()
	m := h.mesh
	t := h.ticket
	d, ok := m.find(t.id)
	if !ok || !d.Online || m.outbound != nil || req.Ticket == "" || t.code != req.Ticket || !time.Now().Before(t.until) {
		h.mu.Unlock()
		return
	}
	h.ticket = linkTicket{}
	m.outbound = ws
	h.mu.Unlock()
	defer func() { h.mu.Lock(); m.outbound = nil; h.mu.Unlock() }()
	dialer := websocket.Dialer{HandshakeTimeout: 12 * time.Second, NetDialContext: m.dial}
	// Only the selected peer's tailnet IP and the private Qiping port can be dialed.
	conn, res, err := dialer.DialContext(r.Context(), "ws://"+d.ip+meshPort+"/qiping", nil)
	if err != nil {
		msg := "未能连接，请检查两端的个人网络是否开启"
		if res != nil {
			res.Body.Close()
			switch res.StatusCode {
			case 409:
				msg = "对端正在共享或已给其他设备预授权"
			case 503:
				msg = "对端没有可用的显示器"
			case 403:
				msg = "对端控制台未就绪，请检查两端账号和网络"
			}
		}
		ws.WriteJSON(map[string]string{"kind": "unavailable", "message": msg})
		return
	}
	defer conn.Close()
	conn.SetReadLimit(32 << 20)
	copyFrames := func(dst, src *websocket.Conn) {
		for {
			src.SetReadDeadline(time.Now().Add(90 * time.Second))
			kind, data, err := src.ReadMessage()
			if err != nil {
				return
			}
			dst.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if dst.WriteMessage(kind, data) != nil {
				return
			}
		}
	}
	go func() { copyFrames(conn, ws); conn.Close() }()
	copyFrames(ws, conn)
}
