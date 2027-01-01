package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// A notification area icon, so QOOK can be seen and stopped without any window.
// Standard library only: the few Win32 calls are made directly.

const (
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmTray        = 0x8000 + 1
	nimAdd        = 0
	nimDelete     = 2
	nifMessage    = 1
	nifIcon       = 2
	nifTip        = 4
	mfString      = 0
	tpmReturnCmd  = 0x0100
	tpmRight      = 0x0002
	idiApp        = 32512
	ownIcon       = 1 // The group icon in rsrc_windows_amd64.syso.
	trayOpen      = 1
	trayQuit      = 2
	trayClassName = "QookTray"
)

type wndClass struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

type notifyIcon struct {
	Size                       uint32
	Wnd                        uintptr
	ID, Flags, CallbackMessage uint32
	Icon                       uintptr
	Tip                        [128]uint16
	State, StateMask           uint32
	Info                       [256]uint16
	Version                    uint32
	InfoTitle                  [64]uint16
	InfoFlags                  uint32
	GUID                       [16]byte
	BalloonIcon                uintptr
}

type trayMessage struct {
	Wnd            uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
}

var (
	user32     = syscall.NewLazyDLL("user32.dll")
	shell32    = syscall.NewLazyDLL("shell32.dll")
	sendNotify = shell32.NewProc("Shell_NotifyIconW")
	defProc    = user32.NewProc("DefWindowProcW")
	postMsg    = user32.NewProc("PostMessageW")
)

// startTray shows the icon and returns a function that removes it.
// It reports false when Windows refuses the icon, for example without a desktop.
func startTray(open, stop func()) (func(), bool) {
	ready := make(chan uintptr)
	finished := make(chan struct{})
	go func() {
		// Window messages are delivered to the thread that made the window.
		runtime.LockOSThread()
		defer close(finished)
		var icon notifyIcon
		proc := syscall.NewCallback(func(wnd, message, wParam, lParam uintptr) uintptr {
			switch message {
			case wmTray:
				switch lParam {
				case wmLButtonUp:
					go open()
				case wmRButtonUp:
					switch trayMenu(wnd) {
					case trayOpen:
						go open()
					case trayQuit:
						stop()
					}
				}
				return 0
			case wmClose:
				sendNotify.Call(nimDelete, uintptr(unsafe.Pointer(&icon)))
				user32.NewProc("DestroyWindow").Call(wnd)
				return 0
			case wmDestroy:
				user32.NewProc("PostQuitMessage").Call(0)
				return 0
			}
			r, _, _ := defProc.Call(wnd, message, wParam, lParam)
			return r
		})
		name, _ := syscall.UTF16PtrFromString(trayClassName)
		class := wndClass{WndProc: proc, ClassName: name}
		class.Size = uint32(unsafe.Sizeof(class))
		user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class)))
		wnd, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, 0, 0)
		if wnd == 0 {
			ready <- 0
			return
		}
		icon = notifyIcon{Wnd: wnd, ID: 1, Flags: nifMessage | nifIcon | nifTip, CallbackMessage: wmTray}
		icon.Size = uint32(unsafe.Sizeof(icon))
		icon.Icon = trayImage()
		copy(icon.Tip[:], syscall.StringToUTF16("QOOK · 실행 중"))
		if ok, _, _ := sendNotify.Call(nimAdd, uintptr(unsafe.Pointer(&icon))); ok == 0 {
			ready <- 0
			return
		}
		ready <- wnd
		var m trayMessage
		get := user32.NewProc("GetMessageW")
		for {
			if r, _, _ := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
				return
			}
			user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	wnd := <-ready
	if wnd == 0 {
		return func() {}, false
	}
	return func() {
		postMsg.Call(wnd, wmClose, 0, 0)
		<-finished
	}, true
}

// trayImage loads the program's own mark at the small icon size.
func trayImage() uintptr {
	instance, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	metric := user32.NewProc("GetSystemMetrics")
	width, _, _ := metric.Call(49)
	height, _, _ := metric.Call(50)
	image, _, _ := user32.NewProc("LoadImageW").Call(instance, ownIcon, 1, width, height, 0)
	if image == 0 {
		image, _, _ = user32.NewProc("LoadIconW").Call(0, idiApp)
	}
	return image
}

func trayMenu(wnd uintptr) uintptr {
	menu, _, _ := user32.NewProc("CreatePopupMenu").Call()
	defer user32.NewProc("DestroyMenu").Call(menu)
	add := user32.NewProc("AppendMenuW")
	for id, label := range []string{"QOOK 열기", "QOOK 종료"} {
		text, _ := syscall.UTF16PtrFromString(label)
		add.Call(menu, mfString, uintptr(id+1), uintptr(unsafe.Pointer(text)))
	}
	var point struct{ X, Y int32 }
	user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&point)))
	// Without this the menu stays open when the user clicks elsewhere.
	user32.NewProc("SetForegroundWindow").Call(wnd)
	choice, _, _ := user32.NewProc("TrackPopupMenu").Call(menu, tpmReturnCmd|tpmRight, uintptr(point.X), uintptr(point.Y), 0, wnd, 0)
	postMsg.Call(wnd, 0, 0, 0)
	return choice
}
