package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// Optional, loopback-only UI fixture for smoke.py. No desktop capture involved.
func TestScreenFixture(t *testing.T) {
	if os.Getenv("QIPING_FIXTURE") != "1" {
		t.Skip("interactive fixture")
	}
	client, h := testPair(t)
	clientServer := httptest.NewServer(serveUI(true, client))
	defer clientServer.Close()
	client.origin = clientServer.URL
	h.displays = func() ([]image.Rectangle, error) {
		return []image.Rectangle{image.Rect(0, 0, 1280, 720), image.Rect(0, 0, 720, 1280)}, nil
	}
	h.capture = func(r image.Rectangle) (image.Image, error) {
		f := image.NewRGBA(r)
		draw.Draw(f, r, &image.Uniform{C: color.RGBA{10, 120, 100, 255}}, image.Point{}, draw.Src)
		return f, nil
	}
	ts := httptest.NewServer(serveUI(true, h))
	defer ts.Close()
	h.origin = ts.URL
	fmt.Println(h.origin + "/#" + h.token)
	fmt.Println(client.origin + "/#" + client.token)
	select {
	case <-h.quit:
	case <-time.After(time.Minute):
		t.Fatal("fixture timed out")
	}
}
