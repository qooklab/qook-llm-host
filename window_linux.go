package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

func hideWindow(c *exec.Cmd) {}

func alert(string) {}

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
