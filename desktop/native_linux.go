package desktop

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

func requireX11() error {
	if os.Getenv("DISPLAY") == "" || strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") {
		return errors.New("requires an X11 desktop session")
	}
	return nil
}

func Screens() ([]image.Rectangle, error) {
	if err := requireX11(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "xrandr", "--listactivemonitors").Output()
	if err != nil {
		return nil, fmt.Errorf("xrandr: %w", err)
	}
	return parseMonitors(string(out))
}

func capture(r image.Rectangle) (image.Image, error) {
	if err := requireX11(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	size := fmt.Sprintf("%dx%d", r.Dx(), r.Dy())
	source := fmt.Sprintf("%s+%d,%d", os.Getenv("DISPLAY"), r.Min.X, r.Min.Y)
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-loglevel", "error", "-f", "x11grab", "-draw_mouse", "1", "-video_size", size, "-i", source, "-frames:v", "1", "-pix_fmt", "rgba", "-f", "rawvideo", "pipe:1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	_, readErr := io.ReadFull(out, img.Pix)
	if err = cmd.Wait(); err != nil {
		return nil, fmt.Errorf("ffmpeg x11grab: %w", err)
	}
	if readErr != nil {
		return nil, readErr
	}
	return img, nil
}

func input(p image.Point, e Event) error {
	if err := requireX11(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "xdotool", xArgs(p, e)...)
	if e.Kind == "text" {
		cmd.Stdin = strings.NewReader(e.Text)
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("xdotool: %w", err)
	}
	return nil
}

func clipboard(text string) error {
	if err := requireX11(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// The selection owner remains until another application replaces it.
	cmd := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-in")
	// Leave stdout/stderr on /dev/null so the forked owner cannot hold
	// output pipes open. Bound waiting for stdin in case xclip stalls.
	cmd.WaitDelay = 250 * time.Millisecond
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("xclip: %w", err)
	}
	return nil
}

func Awake() (func(), error) {
	// cat echoes a probe only after logind grants the inhibitor, then remains
	// alive until we close stdin. A host crash also closes the pipe.
	cmd := exec.Command("systemd-inhibit", "--what=idle:sleep", "--mode=block", "--who=Qiping", "--why=Desktop sharing", "cat")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	stop := sync.OnceFunc(func() {
		in.Close()
		timer := time.AfterFunc(2*time.Second, func() { _ = cmd.Process.Kill() })
		defer timer.Stop()
		_ = cmd.Wait()
	})
	ready := make(chan error, 1)
	go func() {
		_, err := in.Write([]byte{1})
		if err == nil {
			var reply [1]byte
			_, err = io.ReadFull(out, reply[:])
		}
		ready <- err
	}()
	select {
	case err := <-ready:
		if err == nil {
			return stop, nil
		}
	case <-time.After(3 * time.Second):
	}
	stop()
	return nil, errors.New("systemd-inhibit could not prevent sleep")
}
