package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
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
