package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"time"
)

//go:embed web/*
var files embed.FS

func serveUI(local bool, h *host) http.Handler {
	mux := http.NewServeMux()
	page := "remote.html"
	if local {
		page = "host.html"
		mux.HandleFunc("/api", h.panel)
		mux.HandleFunc("/link", h.link)
		mux.HandleFunc("GET /viewer", func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, files, "web/remote.html") })
	} else {
		mux.HandleFunc("/ws", h.socket)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, files, "web/"+page) })
	for _, name := range []string{"style.css", "logo.svg", "mapping.mjs", "common.mjs", "remote.mjs", "host.mjs"} {
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(name, ".mjs") {
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			}
			http.ServeFileFS(w, r, files, "web/"+name)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		proto := "wss://"
		if local {
			proto = "ws://"
		}
		ancestors := "'none'"
		if local && r.URL.Path == "/viewer" {
			ancestors = "'self'"
		}
		w.Header().Set("Content-Security-Policy", `default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src 'self' `+proto+r.Host+`; frame-ancestors `+ancestors+`; base-uri 'none'; object-src 'none'`)
		if !local {
			addr, _, _ := net.SplitHostPort(r.RemoteAddr)
			ip := net.ParseIP(addr)
			if !ip.IsPrivate() && !ip.IsLoopback() {
				http.Error(w, "Private network only", 403)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func certificate(ip net.IP) (tls.Certificate, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, "", err
	}
	now := time.Now()
	spec := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Qiping LAN"}, IPAddresses: []net.IP{ip}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	raw, err := x509.CreateCertificate(rand.Reader, spec, spec, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	return tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key}, fmt.Sprintf("%X", sha256.Sum256(raw)), nil
}

func openBrowser(address string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address)
	} else {
		cmd = exec.Command("xdg-open", address)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func main() {
	noBrowser := flag.Bool("no-browser", false, "显示本机控制台网址，不自动打开")
	browser := flag.Bool("browser", false, "在系统浏览器打开控制台")
	flag.Parse()
	if !*noBrowser && !*browser && runWindow() {
		return
	}
	runHost(*noBrowser, nil)
}

func runHost(noBrowser bool, window func(string, <-chan struct{})) {
	h := newHost()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	h.origin = "http://" + ln.Addr().String()
	url := h.origin + "/#" + h.token
	server := &http.Server{Handler: serveUI(true, h), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 75 * time.Second}
	go server.Serve(ln)
	defer server.Close()
	fmt.Println("栖屏 Qiping | 本机管理地址，请勿分享：", url, "\n关闭此窗口或按 Ctrl+C 退出。")
	if !noBrowser && window == nil {
		if err := openBrowser(url); err != nil {
			log.Print(err)
		}
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	defer func() {
		h.mu.Lock()
		h.stop()
		h.sleep()
		h.stopMesh()
		done := h.meshClosing
		h.mu.Unlock()
		if done != nil {
			select {
			case <-done:
			case <-time.After(4 * time.Second):
			}
		}
	}()
	if window != nil {
		done := make(chan struct{})
		go func() { defer close(done); h.loop(stop, ticker.C, server) }()
		window(url, done)
		select {
		case h.quit <- struct{}{}:
		default:
		}
		<-done
		return
	}
	h.loop(stop, ticker.C, server)
}

func (h *host) loop(stop <-chan os.Signal, ticks <-chan time.Time, server *http.Server) {
	for {
		select {
		case <-stop:
			return
		case <-h.quit:
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			server.Shutdown(ctx)
			cancel()
			return
		case now := <-ticks:
			h.mu.Lock()
			h.tick(now)
			h.mu.Unlock()
		}
	}
}
