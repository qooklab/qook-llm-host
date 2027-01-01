package main

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"
)

func hideWindow(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

func alert(s string) {
	p, _ := syscall.UTF16PtrFromString(s)
	title, _ := syscall.UTF16PtrFromString("QOOK")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(title)), 48)
}

// cpuTimes returns the busy and total processor time since start.
func cpuTimes() (busy, total uint64) {
	var idle, kernel, user syscall.Filetime
	ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemTimes").Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		return 0, 0
	}
	ticks := func(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	// Kernel time includes the idle time.
	total = ticks(kernel) + ticks(user)
	return total - ticks(idle), total
}

// Windows gives no processor temperature without a driver or administrator rights.
func cpuTempC() *float64 { return nil }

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

func projectShell(ctx context.Context, line string) *exec.Cmd {
	base := os.Getenv("SystemRoot") + "\\System32\\"
	c := exec.CommandContext(ctx, base+"WindowsPowerShell\\v1.0\\powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false); $ErrorActionPreference='Stop'; "+line+"\nif($null -ne $LASTEXITCODE){exit $LASTEXITCODE}")
	hideWindow(c)
	c.Cancel = func() error {
		k := exec.Command(base+"taskkill.exe", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid))
		hideWindow(k)
		if k.Run() != nil {
			return c.Process.Kill()
		}
		return nil
	}
	return c
}

// prepareConsole turns on colour codes. It reports false when output is redirected.
func prepareConsole() bool {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	handle, err := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	var mode uint32
	if err != nil || syscall.GetConsoleMode(handle, &mode) != nil {
		return false
	}
	const virtualTerminal = 0x0004
	ok, _, _ := kernel.NewProc("SetConsoleMode").Call(uintptr(handle), uintptr(mode|virtualTerminal))
	return ok != 0
}

// consoleless hides a child's console without SW_HIDE, which would also hide the
// first window the child opens itself.
func consoleless(c *exec.Cmd) {
	const createNoWindow = 0x08000000
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}
