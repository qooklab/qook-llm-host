package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func alreadyRunning() bool {
	c := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := c.Get("http://" + addr + "/")
	if e != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1024))
	return r.StatusCode == 200 && bytes.Contains(b, []byte("<title>QOOK · 로컬 채팅</title>"))
}

// showApp opens the page from the tray icon, whatever the start arguments were.
func showApp() {
	if runtime.GOOS == "windows" {
		exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "http://"+addr).Run()
	}
}
func openApp() {
	fmt.Println("http://" + addr)
	if runtime.GOOS == "windows" && len(os.Args) == 1 {
		if err := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "http://"+addr).Run(); err != nil {
			startupError("브라우저에서 http://" + addr + " 을 열어주세요.")
		}
	}
}
func startupError(message string) {
	fmt.Fprintln(os.Stderr, message)
	if runtime.GOOS == "windows" && len(os.Args) == 1 {
		alert(message)
	}
}

var tokenPattern = regexp.MustCompile("sessionToken='([0-9a-f]+)'")

// stopRunning asks the running instance to exit, using the token on its page.
func stopRunning() error {
	c := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := c.Get("http://" + addr + "/")
	if e != nil {
		return errors.New("실행 중인 QOOK이 없습니다.")
	}
	defer r.Body.Close()
	// The page embeds its fonts, so the token sits several MiB in.
	b, e := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	m := tokenPattern.FindSubmatch(b)
	if e != nil || m == nil {
		return errors.New("17831 포트의 프로그램이 QOOK이 아닙니다.")
	}
	req, e := http.NewRequest("POST", "http://"+addr+"/api/shutdown", strings.NewReader("{}"))
	if e != nil {
		return e
	}
	req.Header.Set("X-Qook", string(m[1]))
	req.Header.Set("Content-Type", "application/json")
	res, e := c.Do(req)
	if e != nil {
		return e
	}
	res.Body.Close()
	if res.StatusCode == 409 {
		return errors.New("모델 로딩 또는 답변 생성 중입니다. 끝난 뒤 다시 실행하세요.")
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("종료 실패 %d", res.StatusCode)
	}
	return nil
}

// Opt-in export only. The normal application never binds the old address.
func serveExport() {
	const old = "127.0.0.1:8080"
	fmt.Println("http://" + old + " · 이전 대화 내보내기 전용 · Ctrl+C 종료")
	server := http.Server{Addr: old, ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != old || r.URL.Path != "/" || r.Method != "GET" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "text/html;charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; frame-ancestors 'none'")
		io.WriteString(w, `<!doctype html><meta charset=utf-8><h1>QOOK 대화 이전</h1><p>백업에는 첨부 내용이 포함됩니다. 이동 후 백업 파일을 안전하게 관리하세요.</p><button>기존 대화 파일 저장</button><p id="info"></p><script>
 document.querySelector('button').onclick=()=>{
 const op=indexedDB.open('qook-local')
 op.onupgradeneeded=()=>op.transaction.abort()
 op.onerror=()=>info.textContent='저장한 대화를 찾지 못했습니다.'
 op.onsuccess=()=>{const read=op.result.transaction('threads').objectStore('threads').getAll()
 read.onsuccess=()=>{const a=document.createElement('a');a.href=URL.createObjectURL(new Blob([JSON.stringify(read.result)],{type:'application/json'}));a.download='qook-history.json';a.click();info.textContent=read.result.length+'개 대화 · 17831 설정에서 가져오세요.'}}
 }</script>`)
	})}
	time.AfterFunc(5*time.Minute, func() { server.Close() })
	if e := server.ListenAndServe(); e != http.ErrServerClosed {
		fmt.Println(e)
	}
}
