package desktop

import (
	"bytes"
	"syscall"
	"testing"
	"unsafe"
)

func TestWinAPIAvailability(t *testing.T) {
	for dll, names := range map[*syscall.LazyDLL][]string{
		user:   {"EnumDisplayMonitors", "GetCursorInfo", "GetIconInfo", "DrawIconEx", "GetDC", "ReleaseDC", "SetCursorPos", "SendInput", "CreateWindowExW", "DestroyWindow", "OpenClipboard", "EmptyClipboard", "SetClipboardData", "CloseClipboard"},
		gdi:    {"CreateCompatibleDC", "DeleteDC", "CreateCompatibleBitmap", "BitBlt", "GetDIBits", "SelectObject", "DeleteObject"},
		kernel: {"GlobalAlloc", "GlobalLock", "GlobalUnlock", "GlobalFree", "RtlMoveMemory", "SetThreadExecutionState"},
	} {
		for _, name := range names {
			if err := dll.NewProc(name).Find(); err != nil {
				t.Error(err)
			}
		}
	}
}

func TestWinLayoutAndEvents(t *testing.T) {
	if unsafe.Sizeof(winInput{}) != 40 || unsafe.Sizeof(cursorInfo{}) != 24 || unsafe.Sizeof(iconInfo{}) != 32 {
		t.Fatal("incorrect Win64 ABI")
	}
	k := keyboard(Event{Kind: "key", Key: "ArrowLeft"})
	if len(k) != 2 || k[0].data[0] != 0x25 || k[0].data[1] != 1 || k[1].data[1] != 3 {
		t.Errorf("arrow: %v", k)
	}
	u := keyboard(Event{Kind: "text", Text: "😀"})
	if len(u) != 4 || u[0].data[0] != 0xd83d0000 || u[2].data[0] != 0xde000000 || u[3].data[1] != 6 {
		t.Errorf("text: %v", u)
	}
}

func TestOpaqueFrame(t *testing.T) {
	pix := []byte{1, 2, 3, 0, 4, 5, 6, 99}
	bgraToRGBA(pix)
	if !bytes.Equal(pix, []byte{3, 2, 1, 255, 6, 5, 4, 255}) {
		t.Fatalf("%v", pix)
	}
}
