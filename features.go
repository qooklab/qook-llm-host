package main

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Settings of the optional features. Everything that lets text or requests cross
// the edge of this computer is off until the user turns it on.
type features struct {
	APIKey    string // serve the OpenAI style API to other programs on this PC
	LAN       bool   // serve chat to devices on the same network
	LANCode   string // pairing code, kept so that a phone's bookmark stays valid
	SearchURL string // SearXNG server
	BraveKey  string
	Idle      int // minutes before an idle model is unloaded, 0 for never
}

var featuresFile = "config/features.json"
var featuresMu sync.Mutex

func loadFeatures() features {
	featuresMu.Lock()
	defer featuresMu.Unlock()
	var f features
	if b, err := os.ReadFile(featuresFile); err == nil {
		json.Unmarshal(b, &f)
	}
	return f
}
func saveFeatures(f features) error {
	featuresMu.Lock()
	defer featuresMu.Unlock()
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(featuresFile, b, 0600)
}

// featureView never sends the search key back to the page.
func featureView() map[string]any {
	f := loadFeatures()
	return map[string]any{"api": f.APIKey, "apiBase": "http://" + addr + "/v1", "lan": f.LAN, "lanURL": remote.address(), "search": f.SearchURL, "brave": f.BraveKey != "", "mcp": len(mcpConfigs()), "idle": f.Idle}
}

// extraAPI handles the page's requests that must not hold the engine lock.
func extraAPI(w http.ResponseWriter, r *http.Request) {
	reply := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	if r.Method == "POST" && (r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Origin") != "http://"+addr) {
		w.WriteHeader(403)
		return
	}
	body := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	switch {
	case r.URL.Path == "/api/features" && r.Method == "GET":
		reply(featureView())
	case r.URL.Path == "/api/features" && r.Method == "POST":
		var q struct {
			API, LAN *bool
			Search   *string
			BraveKey *string
			Idle     *int
			HostName *string
			Renew    bool
		}
		if body.Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		f := loadFeatures()
		if q.API != nil {
			if !*q.API {
				f.APIKey = ""
			} else if f.APIKey == "" {
				f.APIKey = random()
			}
		}
		// A new key stops every program that holds the old one.
		if q.Renew && f.APIKey != "" {
			f.APIKey = random()
		}
		if q.LAN != nil {
			f.LAN = *q.LAN
			// Turning it off forgets the code, which signs every device out.
			if !f.LAN {
				f.LANCode = ""
			}
		}
		if f.LAN && f.LANCode == "" {
			f.LANCode = pairingCode()
		}
		if q.HostName != nil && setHostName(*q.HostName) != nil {
			w.WriteHeader(500)
			return
		}
		if q.Search != nil {
			f.SearchURL = strings.TrimSpace(*q.Search)
		}
		if q.BraveKey != nil {
			f.BraveKey = strings.TrimSpace(*q.BraveKey)
		}
		if q.Idle != nil {
			if !setIdle(*q.Idle) {
				w.WriteHeader(400)
				return
			}
			f.Idle = *q.Idle
		}
		if err := remote.set(f.LAN, f.LANCode); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if saveFeatures(f) != nil {
			w.WriteHeader(500)
			return
		}
		reply(featureView())
	case r.URL.Path == "/api/tools" && r.Method == "GET":
		defs, problems := toolList()
		list := []map[string]any{}
		for _, d := range defs {
			list = append(list, map[string]any{"name": d.Name, "ask": d.Ask})
		}
		reply(map[string]any{"tools": list, "problems": problems})
	case r.URL.Path == "/api/tool" && r.Method == "POST":
		var q struct {
			Name string
			Args json.RawMessage
		}
		if body.Decode(&q) != nil {
			w.WriteHeader(400)
			return
		}
		result, err := runTool(r.Context(), q.Name, q.Args)
		if err != nil {
			result = "Error: " + err.Error()
		}
		reply(map[string]string{"result": cut(result, 6000)})
	default:
		w.WriteHeader(404)
	}
}

// openAPI lets editors and scripts on this computer use the loaded model. A
// browser always sends Origin on such a request, so pages are refused.
func openAPI(w http.ResponseWriter, r *http.Request) {
	f := loadFeatures()
	since, from := time.Now(), "api"
	if r.Header.Get("X-Qook-Check") != "" {
		from = "check"
	}
	kind := strings.TrimPrefix(r.URL.Path, "/v1/")
	deny := func(status int, code string) {
		note(from, kind, code, since)
		refuse(w, status, code)
	}
	sent := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	switch {
	// A browser page always sends Origin here and learns nothing.
	case r.Header.Get("Origin") != "":
		w.WriteHeader(401)
		return
	case f.APIKey == "":
		deny(401, "api_off")
		return
	case subtle.ConstantTimeCompare([]byte(sent), []byte(f.APIKey)) != 1:
		deny(401, "auth")
		return
	}
	lock.Lock()
	if r.Method == "GET" && r.URL.Path == "/v1/models" {
		data := []map[string]string{}
		if cfg.Model != "" {
			data = append(data, map[string]string{"id": cfg.Model, "object": "model"})
		}
		lock.Unlock()
		note(from, kind, "ok", since)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
		return
	}
	if r.Method != "POST" || (r.URL.Path != "/v1/chat/completions" && r.URL.Path != "/v1/completions") {
		lock.Unlock()
		w.WriteHeader(404)
		return
	}
	wake(r.Context())
	why := busyReason()
	// Waiting is asked for, so that programs are not held without knowing it.
	if why != "" && why != "no_model" && r.Header.Get("X-Qook-Wait") == "1" {
		why = waitTurn(r.Context(), "api-"+random()[:8])
	}
	if why != "" {
		lock.Unlock()
		deny(503, why)
		return
	}
	state = "생성 중"
	event("API 요청")
	target, secret := endpoint, key
	lock.Unlock()
	result := "failed"
	defer func() {
		lock.Lock()
		state, lastUsed = "준비", time.Now()
		lock.Unlock()
		note(from, kind, result, since)
	}()
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	if err != nil {
		w.WriteHeader(413)
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), "POST", target+r.URL.Path, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		w.WriteHeader(502)
		return
	}
	defer res.Body.Close()
	w.Header().Set("Content-Type", res.Header.Get("Content-Type"))
	w.WriteHeader(res.StatusCode)
	if relay(w, res.Body) && res.StatusCode == 200 {
		result = "ok"
	}
}

// relay copies a streamed reply as it arrives and reports whether it finished.
func relay(w http.ResponseWriter, from io.Reader) bool {
	buf := make([]byte, 4096)
	for {
		n, e := from.Read(buf)
		if n > 0 {
			if _, err := w.Write(buf[:n]); err != nil {
				return false
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
		if e != nil {
			return e == io.EOF
		}
	}
}

var errNoNetwork = errors.New("No local network address found")

// remote serves chat, and nothing else, to devices that opened the pairing link.
type lanServer struct {
	mu                sync.Mutex
	server            *http.Server
	host, code, token string
}

var remote lanServer

const lanPort = "17832"

func lanAddress() string {
	addrs, _ := net.InterfaceAddrs()
	best := ""
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.To4() == nil || !n.IP.IsPrivate() {
			continue
		}
		// Home networks use 192.168; 172.x is often a virtual adapter.
		if strings.HasPrefix(n.IP.String(), "192.168.") {
			return n.IP.String()
		}
		best = n.IP.String()
	}
	return best
}
func (s *lanServer) address() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil {
		return ""
	}
	return "http://" + s.host + "/?code=" + s.code
}
func pairingCode() string { return random()[:20] }

func (s *lanServer) set(on bool, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !on {
		if s.server != nil {
			s.server.Close()
			s.server = nil
		}
		return nil
	}
	if s.server != nil {
		return nil
	}
	ip := lanAddress()
	if ip == "" {
		return errNoNetwork
	}
	host := net.JoinHostPort(ip, lanPort)
	l, err := net.Listen("tcp4", host)
	if err != nil {
		return err
	}
	s.host, s.code, s.token = host, code, random()
	s.server = &http.Server{Handler: http.HandlerFunc(s.serve), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second}
	go s.server.Serve(l)
	return nil
}
func (s *lanServer) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	host, code, token := s.host, s.code, s.token
	s.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	origin := r.Header.Get("Origin")
	if r.Host != host || (origin != "" && origin != "http://"+host) {
		w.WriteHeader(403)
		return
	}
	same := func(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
	if r.URL.Path == "/" && same(r.URL.Query().Get("code"), code) {
		http.SetCookie(w, &http.Cookie{Name: "qook", Value: code, Path: "/", MaxAge: 180 * 24 * 60 * 60, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if c, err := r.Cookie("qook"); err != nil || !same(c.Value, code) {
		w.WriteHeader(403)
		return
	}
	switch {
	case r.URL.Path == "/" && r.Method == "GET":
		servePage(w, token, true)
	case !same(r.Header.Get("X-Qook"), token):
		w.WriteHeader(403)
	case r.URL.Path == "/api/state" && r.Method == "GET", r.URL.Path == "/api/chat" && r.Method == "POST":
		q := r.URL.Query()
		// Tools and the agent grammar stay on the host computer.
		q.Del("tools")
		q.Del("agent")
		r.URL.RawQuery = q.Encode()
		r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
		engineAPI(w, r)
	default:
		w.WriteHeader(404)
	}
}
