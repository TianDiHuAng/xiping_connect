//go:build windows && amd64

package desktop

import (
	"errors"
	"image"
	"runtime"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user         = syscall.NewLazyDLL("user32.dll")
	gdi          = syscall.NewLazyDLL("gdi32.dll")
	kernel       = syscall.NewLazyDLL("kernel32.dll")
	deleteObject = gdi.NewProc("DeleteObject")
	selectObject = gdi.NewProc("SelectObject")
	dpiContext   = user.NewProc("SetThreadDpiAwarenessContext")
)

// Use physical pixels for monitor bounds, cursor positions and capture even
// with mixed scaling. Restore the context before returning to the Go scheduler.
func physicalPixels() func() {
	runtime.LockOSThread()
	var prev uintptr
	if dpiContext.Find() == nil {
		prev, _, _ = dpiContext.Call(^uintptr(3))
	} // PER_MONITOR_AWARE_V2
	return func() {
		if prev != 0 {
			dpiContext.Call(prev)
		}
		runtime.UnlockOSThread()
	}
}

type winRect struct{ left, top, right, bottom int32 }

var enumCallback = syscall.NewCallback(func(_ uintptr, _ uintptr, r *winRect, screens *[]image.Rectangle) uintptr {
	b := image.Rect(int(r.left), int(r.top), int(r.right), int(r.bottom))
	if validRect(b) {
		*screens = append(*screens, b)
	}
	return 1
})

func Screens() ([]image.Rectangle, error) {
	defer physicalPixels()()
	var screens []image.Rectangle
	ok, _, _ := user.NewProc("EnumDisplayMonitors").Call(0, 0, enumCallback, uintptr(unsafe.Pointer(&screens)))
	if ok == 0 || len(screens) == 0 {
		return nil, errors.New("no active Windows monitor")
	}
	return screens, nil
}

type cursorInfo struct {
	size, flags uint32
	handle      uintptr
	x, y        int32
}
type iconInfo struct {
	icon, hotX, hotY uint32
	mask, color      uintptr
}

func drawCursor(dc uintptr, origin image.Point) {
	var cursor cursorInfo
	cursor.size = uint32(unsafe.Sizeof(cursor))
	if ok, _, _ := user.NewProc("GetCursorInfo").Call(uintptr(unsafe.Pointer(&cursor))); ok == 0 || cursor.flags != 1 {
		return
	}
	var icon iconInfo
	if ok, _, _ := user.NewProc("GetIconInfo").Call(cursor.handle, uintptr(unsafe.Pointer(&icon))); ok == 0 {
		return
	}
	defer deleteObject.Call(icon.mask)
	if icon.color != 0 {
		defer deleteObject.Call(icon.color)
	}
	x := int(cursor.x) - int(icon.hotX) - origin.X
	y := int(cursor.y) - int(icon.hotY) - origin.Y
	user.NewProc("DrawIconEx").Call(dc, uintptr(x), uintptr(y), cursor.handle, 0, 0, 0, 0, 3)
}

func capture(r image.Rectangle) (image.Image, error) {
	defer physicalPixels()()
	w, h := uintptr(r.Dx()), uintptr(r.Dy())
	src, _, _ := user.NewProc("GetDC").Call(0)
	if src == 0 {
		return nil, errors.New("GetDC failed")
	}
	defer user.NewProc("ReleaseDC").Call(0, src)
	dc, _, _ := gdi.NewProc("CreateCompatibleDC").Call(src)
	if dc == 0 {
		return nil, errors.New("CreateCompatibleDC failed")
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	bmp, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(src, w, h)
	if bmp == 0 {
		return nil, errors.New("CreateCompatibleBitmap failed")
	}
	defer deleteObject.Call(bmp)
	old, _, _ := selectObject.Call(dc, bmp)
	if old == 0 {
		return nil, errors.New("SelectObject failed")
	}
	ok, _, _ := gdi.NewProc("BitBlt").Call(dc, 0, 0, w, h, src, uintptr(r.Min.X), uintptr(r.Min.Y), 0x40cc0020) // SRCCOPY | CAPTUREBLT
	if ok != 0 {
		drawCursor(dc, r.Min)
	}
	selectObject.Call(dc, old) // GetDIBits requires a deselected bitmap.
	if ok == 0 {
		return nil, errors.New("BitBlt failed")
	}
	img := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	// Top-down 32-bit BI_RGB with one plane, followed by an unused palette entry.
	header := [11]int32{40, int32(w), -int32(h), 1 | 32<<16}
	rows, _, _ := gdi.NewProc("GetDIBits").Call(dc, bmp, 0, h, uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&header)), 0)
	if rows != h {
		return nil, errors.New("incomplete GetDIBits frame")
	}
	bgraToRGBA(img.Pix)
	return img, nil
}

func bgraToRGBA(p []byte) {
	for len(p) >= 4 {
		p[0], p[2], p[3] = p[2], p[0], 255
		p = p[4:]
	}
}

// Win64 INPUT has an eight-byte-aligned union of MOUSEINPUT and KEYBDINPUT.
type winInput struct {
	kind uint32
	_    uint32
	data [8]uint32
}

func keyboard(e Event) []winInput {
	var events []winInput
	pair := func(key, flags uint32) {
		for _, f := range []uint32{flags, flags | 2} {
			events = append(events, winInput{kind: 1, data: [8]uint32{key, f}})
		}
	}
	if e.Kind == "key" {
		vk := keys[e.Key].vk
		var flags uint32
		if vk >= 0x21 && vk <= 0x2e {
			flags = 1
		} // extended navigation keys
		pair(vk, flags)
	} else {
		for _, c := range utf16.Encode([]rune(e.Text)) {
			pair(uint32(c)<<16, 4)
		}
	}
	return events
}

func input(p image.Point, e Event) error {
	var events []winInput
	if e.Kind == "key" || e.Kind == "text" {
		events = keyboard(e)
	} else {
		defer physicalPixels()()
		ok, _, _ := user.NewProc("SetCursorPos").Call(uintptr(p.X), uintptr(p.Y))
		if ok == 0 && e.Kind != "up" {
			return errors.New("SetCursorPos failed")
		}
		mouse := func(flag uint32) {
			events = append(events, winInput{data: [8]uint32{0, 0, uint32(e.Delta * 120), flag}})
		}
		switch e.Kind {
		case "move":
			return nil
		case "click":
			mouse(2)
			mouse(4)
		case "down":
			mouse(2)
		case "up":
			mouse(4)
		case "right":
			mouse(8)
			mouse(16)
		case "scroll":
			mouse(0x800)
		}
	}
	n, _, _ := user.NewProc("SendInput").Call(uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(winInput{}))
	if int(n) != len(events) {
		return errors.New("Windows rejected input")
	}
	return nil
}

func clipboard(text string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Provide a real clipboard owner. EmptyClipboard with a NULL owner can
	// prevent SetClipboardData from succeeding.
	class, _ := syscall.UTF16PtrFromString("STATIC")
	owner, _, _ := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if owner == 0 {
		return errors.New("cannot create clipboard owner")
	}
	defer user.NewProc("DestroyWindow").Call(owner)
	chars, _ := syscall.UTF16FromString(text)
	size := uintptr(len(chars) * 2)
	handle, _, _ := kernel.NewProc("GlobalAlloc").Call(2, size)
	if handle == 0 {
		return errors.New("GlobalAlloc failed")
	}
	defer func() {
		if handle != 0 {
			kernel.NewProc("GlobalFree").Call(handle)
		}
	}()
	ptr, _, _ := kernel.NewProc("GlobalLock").Call(handle)
	if ptr == 0 {
		return errors.New("GlobalLock failed")
	}
	kernel.NewProc("RtlMoveMemory").Call(ptr, uintptr(unsafe.Pointer(&chars[0])), size)
	kernel.NewProc("GlobalUnlock").Call(handle)
	if ok, _, _ := user.NewProc("OpenClipboard").Call(owner); ok == 0 {
		return errors.New("clipboard busy")
	}
	defer user.NewProc("CloseClipboard").Call()
	if ok, _, _ := user.NewProc("EmptyClipboard").Call(); ok == 0 {
		return errors.New("EmptyClipboard failed")
	}
	if ok, _, _ := user.NewProc("SetClipboardData").Call(13, handle); ok == 0 {
		return errors.New("SetClipboardData failed")
	}
	handle = 0 // Windows owns the memory now.
	return nil
}

func Awake() (func(), error) {
	// Execution state belongs to the calling thread, including its restoration.
	ready, stop, done := make(chan bool), make(chan struct{}), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		set := kernel.NewProc("SetThreadExecutionState")
		previous, _, _ := set.Call(0x80000001) // Continuous system requirement, allow display off.
		ready <- previous != 0
		if previous != 0 {
			<-stop
			set.Call(previous | 0x80000000)
		}
	}()
	if !<-ready {
		return nil, errors.New("cannot prevent sleep")
	}
	return sync.OnceFunc(func() { close(stop); <-done }), nil
}
