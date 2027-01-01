package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

func hideWindow(c *exec.Cmd) {}

func alert(string) {}

// cpuTimes returns the busy and total processor time since start.
func cpuTimes() (busy, total uint64) {
	data, _ := os.ReadFile("/proc/stat")
	line, _, _ := strings.Cut(string(data), "\n")
	f := strings.Fields(line)
	if len(f) < 6 || f[0] != "cpu" {
		return 0, 0
	}
	// user nice system idle iowait irq softirq steal; guest time is in user.
	for i, text := range f[1:min(len(f), 9)] {
		v, _ := strconv.ParseUint(text, 10, 64)
		total += v
		if i != 3 && i != 4 {
			busy += v
		}
	}
	return busy, total
}

// cpuTempC reads the processor sensor of the kernel, where there is one.
func cpuTempC() *float64 {
	names, _ := filepath.Glob("/sys/class/hwmon/hwmon*/name")
	for _, name := range names {
		b, _ := os.ReadFile(name)
		if !slices.Contains([]string{"k10temp", "coretemp", "zenpower", "cpu_thermal"}, strings.TrimSpace(string(b))) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(filepath.Dir(name), "temp1_input"))
		if v, e := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil && e == nil {
			v /= 1000
			return &v
		}
	}
	return nil
}

func ramMiB() [2]uint64 {
	data, _ := os.ReadFile("/proc/meminfo")
	var t, a uint64
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if f[0] == "MemTotal:" {
			t, _ = strconv.ParseUint(f[1], 10, 64)
		}
		if f[0] == "MemAvailable:" {
			a, _ = strconv.ParseUint(f[1], 10, 64)
		}
	}
	if a == 0 || a > t {
		return [2]uint64{}
	}
	return [2]uint64{(t - a) / 1024, t / 1024}
}

func projectShell(ctx context.Context, line string) *exec.Cmd {
	c := exec.CommandContext(ctx, "/bin/sh", "-c", line)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	return c
}

// prepareConsole reports whether output goes to a terminal that takes colour codes.
func prepareConsole() bool {
	info, err := os.Stdout.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func consoleless(c *exec.Cmd) {}
