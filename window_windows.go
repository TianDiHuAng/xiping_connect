package main

import (
	webview "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"unsafe"
)

const title = "栖屏 Qiping · 个人版"

var windowAPI = windows.NewLazySystemDLL("user32.dll")

func instanceLock(name string) (windows.Handle, error) {
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	handle, err := windows.CreateMutex(nil, false, ptr)
	if err == windows.ERROR_ALREADY_EXISTS {
		if handle != 0 {
			windows.CloseHandle(handle)
		}
		return 0, nil
	}
	return handle, err
}

func focusWindow() {
	class, _ := windows.UTF16PtrFromString("webview")
	name, _ := windows.UTF16PtrFromString(title)
	hwnd, _, _ := windowAPI.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(name)))
	if hwnd != 0 {
		if minimized, _, _ := windowAPI.NewProc("IsIconic").Call(hwnd); minimized != 0 {
			windowAPI.NewProc("ShowWindow").Call(hwnd, 9)
		}
		windowAPI.NewProc("SetForegroundWindow").Call(hwnd)
	}
}

func runWindow() bool {
	dir, err := os.UserCacheDir()
	if err != nil {
		return false
	}
	if version, err := webviewloader.GetInstalledVersion(); err != nil || version == "" {
		return false
	}
	handle, err := instanceLock(`Local\Qiping.Personal.Main`)
	if err != nil {
		return false
	}
	if handle == 0 {
		focusWindow()
		return true
	}
	defer windows.CloseHandle(handle)
	metric := windowAPI.NewProc("GetSystemMetrics")
	width, _, _ := metric.Call(0)
	height, _, _ := metric.Call(1)
	w := webview.NewWithOptions(webview.WebViewOptions{AutoFocus: true, DataPath: filepath.Join(dir, "Qiping", "WebView2"), WindowOptions: webview.WindowOptions{Title: title, Width: min(1120, uint(width)*94/100), Height: min(900, uint(height)*89/100), Center: true, IconId: 1}})
	if w == nil {
		return false
	}
	w.SetSize(440, 420, webview.HintMin)
	runHost(false, func(address string, done <-chan struct{}) {
		go func() { <-done; w.Dispatch(w.Destroy) }()
		w.Navigate(address)
		w.Run()
	})
	return true
}
