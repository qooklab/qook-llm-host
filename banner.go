package main

import (
	"fmt"
	"os"
	"strings"
)

// The console window is the first thing seen after a double click, so it says
// what is running, how to use it and how to stop it.
func banner(color bool, folder string) string {
	paint := func(code, s string) string {
		if !color {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	red := func(s string) string { return paint("38;2;224;74;62", s) }
	bold := func(s string) string { return paint("1", s) }
	dim := func(s string) string { return paint("90", s) }
	rule := dim("  " + strings.Repeat("─", 62))
	lines := []string{
		"",
		bold("   ▄▀▀▀█  ▄▀▀▀▄  ▄▀▀▀▄  █  ▄▀"),
		bold("   █   █  █   █  █   █  █▀▀▄") + "        LLM",
		bold("    ▀▀▀█  ▀▄▄▄▀  ▀▄▄▄▀  █   █  ") + red("●") + dim("   LOCAL HOSTED"),
		bold("        █"),
		"   내 컴퓨터에서만 도는 AI 채팅 · 코드 도우미. 대화는 밖으로 나가지 않습니다.",
		rule,
		"   " + dim("주소") + "   " + paint("4;38;2;224;74;62", "http://"+addr) + dim("   Ctrl+클릭으로 열기"),
		"   " + dim("폴더") + "   " + folder + dim("   모델은 models 폴더에"),
		rule,
		"   " + bold("채팅") + "         질문하기 · 파일 첨부 · 음성 입력 · 새 주제",
		"   " + bold("Code Agent") + "   폴더를 연결해 읽고 고치기 · 저장과 실행은 확인 후",
		rule,
		"   " + bold("끄기") + "   화면 오른쪽 위 " + red("종료") + " · 알림 영역 아이콘 · 이 창에서 Ctrl+C",
		dim("          이 창을 닫아도 서버가 함께 종료됩니다."),
		rule,
		"",
	}
	return strings.Join(lines, "\n")
}

// showConsole prints the banner and from then on each log line as it happens.
func showConsole(folder string) {
	color := prepareConsole()
	if color {
		fmt.Print("\x1b]0;QOOK LLM\x07")
	}
	fmt.Println(banner(color, folder))
	echo = func(line string) {
		mark := "·"
		if color {
			mark = "\x1b[38;2;224;74;62m·\x1b[0m"
		}
		fmt.Fprintf(os.Stdout, "   %s %s\n", mark, line)
	}
}
