package main

import (
	"os/exec"
	"syscall"
	"unsafe"
)

func hideWindow(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

func alert(s string) {
	p, _ := syscall.UTF16PtrFromString(s)
	title, _ := syscall.UTF16PtrFromString("QOOK")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(title)), 48)
}

func ramMiB() [2]uint64 {
	var m struct {
		Length, Load     uint32
		Total, Available uint64
		Other            [5]uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if ok == 0 {
		return [2]uint64{}
	}
	return [2]uint64{(m.Total - m.Available) >> 20, m.Total >> 20}
}
