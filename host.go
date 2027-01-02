package main

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
)

// A PC and a server reached through a tunnel share one browser address, so each
// install has its own ID and the page keeps their records apart.
type hostInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Machine string `json:"machine"`
}

const hostFile = "config/host.json"

var hostLock sync.Mutex

// thisHost reads the ID, making a new one for a new install or when the folder
// was copied to another machine.
func thisHost() hostInfo {
	hostLock.Lock()
	defer hostLock.Unlock()
	machine, _ := os.Hostname()
	var h hostInfo
	if b, err := os.ReadFile(hostFile); err == nil && json.Unmarshal(b, &h) == nil && validHostID(h.ID) && h.Machine == machine {
		return h
	}
	h = hostInfo{ID: random()[:16], Machine: machine}
	writeJSON(hostFile, h)
	return h
}

func validHostID(id string) bool {
	return len(id) == 16 && strings.Trim(id, "0123456789abcdef") == ""
}

func setHostName(name string) error {
	h := thisHost()
	hostLock.Lock()
	defer hostLock.Unlock()
	if r := []rune(strings.TrimSpace(name)); len(r) > 30 {
		h.Name = string(r[:30])
	} else {
		h.Name = string(r)
	}
	return writeJSON(hostFile, h)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
