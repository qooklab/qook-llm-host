package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// VERSION is the one place the version is written; package.go reads it too.
//
//go:embed VERSION
var versionText string

var version = strings.TrimSpace(versionText)

const releasesPage = "https://github.com/qooklab/qook-llm-host/releases"

var releaseAPI = "https://api.github.com/repos/qooklab/qook-llm-host/releases/latest"

var versionShape = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)

// newer compares two versions written as 1.2.3.
func newer(a, b string) bool {
	x, y := versionShape.FindStringSubmatch(a), versionShape.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}

// checkUpdate asks GitHub only when the user presses the button. Nothing is
// downloaded or installed here.
func checkUpdate(ctx context.Context) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", releaseAPI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "qook-llm-host")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("GitHub에 연결할 수 없습니다")
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return map[string]any{"current": version, "latest": "", "newer": false, "url": releasesPage}, nil
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&release) != nil || !versionShape.MatchString(release.Tag) {
		return nil, errors.New("배포 버전을 읽지 못했습니다")
	}
	latest := strings.TrimPrefix(release.Tag, "v")
	// The address is ours, never one taken from the answer.
	return map[string]any{"current": version, "latest": latest, "newer": newer(latest, version), "url": releasesPage}, nil
}

func updateAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.Header.Get("Origin") != "http://"+addr {
		w.WriteHeader(403)
		return
	}
	v, err := checkUpdate(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
