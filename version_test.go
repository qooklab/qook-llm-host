package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersion(t *testing.T) {
	if !versionShape.MatchString(version) {
		t.Fatal("VERSION file", version)
	}
	if !newer("0.22.0", "0.21.9") || !newer("v1.0.0", "0.99.0") || newer("0.21.0", "0.21.0") || newer("0.9.0", "0.21.0") || newer("junk", "0.1.0") {
		t.Error("compare")
	}
	status, body := 200, `{"tag_name":"v99.0.0","html_url":"https://example.com/evil"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer server.Close()
	old := releaseAPI
	releaseAPI = server.URL
	defer func() { releaseAPI = old }()
	v, err := checkUpdate(context.Background())
	if err != nil || v["newer"] != true || v["url"] != releasesPage {
		t.Fatal(v, err)
	}
	status = 404
	if v, err = checkUpdate(context.Background()); err != nil || v["newer"] != false || v["latest"] != "" {
		t.Fatal(v, err)
	}
	status, body = 200, `{"tag_name":"nightly"}`
	if _, err = checkUpdate(context.Background()); err == nil {
		t.Error("accepted an unreadable version")
	}
}
