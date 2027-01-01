package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"html"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type toolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
	// Ask is set when the page must get a click before running the tool.
	Ask bool `json:"-"`
}

func oneString(name, about string) json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"` + name + `":{"type":"string","description":"` + about + `"}},"required":["` + name + `"]}`)
}

// toolList is what the model may ask for. Web tools appear only once a search
// service is set, because they send text off this computer.
func toolList() ([]toolDef, []string) {
	defs := []toolDef{
		{Name: "calculate", Description: "Evaluate arithmetic exactly. Supports + - * / % ( ) sqrt pow round floor ceil abs.", Parameters: oneString("expression", "e.g. 12000*(1-0.15)")},
		{Name: "current_time", Description: "Today's date, weekday and time on this computer.", Parameters: json.RawMessage(`{"type":"object","properties":{}}`)},
	}
	if f := loadFeatures(); f.BraveKey != "" || f.SearchURL != "" {
		defs = append(defs,
			toolDef{Name: "web_search", Description: "Search the web for recent facts.", Parameters: oneString("query", "search words"), Ask: true},
			toolDef{Name: "web_fetch", Description: "Read one web page as text.", Parameters: oneString("url", "http or https address"), Ask: true})
	}
	extra, problems := mcpTools()
	for i := range extra {
		extra[i].Ask = true
	}
	return append(defs, extra...), problems
}

func runTool(ctx context.Context, name string, args json.RawMessage) (string, error) {
	var a struct{ Expression, Query, URL string }
	json.Unmarshal(args, &a)
	switch name {
	case "calculate":
		v, err := calculate(a.Expression)
		if err != nil {
			return "", err
		}
		return a.Expression + " = " + strconv.FormatFloat(v, 'f', -1, 64), nil
	case "current_time":
		return time.Now().Format("2006-01-02 (Monday) 15:04 MST"), nil
	case "web_search":
		return webSearch(ctx, loadFeatures(), a.Query)
	case "web_fetch":
		return webFetch(ctx, a.URL)
	}
	if strings.HasPrefix(name, "mcp__") {
		return mcpCall(name, args)
	}
	return "", errors.New("Unknown tool")
}

// calculate reads the expression with Go's parser and walks only arithmetic.
func calculate(text string) (float64, error) {
	if len(text) > 300 {
		return 0, errors.New("Expression too long")
	}
	text = strings.NewReplacer("×", "*", "÷", "/").Replace(text)
	// Commas group digits, except where they separate the arguments of pow.
	if !strings.Contains(text, "pow") {
		text = strings.ReplaceAll(text, ",", "")
	}
	tree, err := parser.ParseExpr(text)
	if err != nil {
		return 0, errors.New("Not an arithmetic expression")
	}
	v, err := evaluate(tree)
	if err == nil && (math.IsInf(v, 0) || math.IsNaN(v)) {
		err = errors.New("Result is not a number")
	}
	return v, err
}
func evaluate(e ast.Expr) (float64, error) {
	bad := errors.New("Not an arithmetic expression")
	switch n := e.(type) {
	case *ast.BasicLit:
		if n.Kind != gotoken.INT && n.Kind != gotoken.FLOAT {
			return 0, bad
		}
		// Leading zeros are decimal here, not Go's octal.
		return strconv.ParseFloat(strings.ReplaceAll(n.Value, "_", ""), 64)
	case *ast.ParenExpr:
		return evaluate(n.X)
	case *ast.UnaryExpr:
		v, err := evaluate(n.X)
		if n.Op == gotoken.SUB {
			return -v, err
		}
		if n.Op == gotoken.ADD {
			return v, err
		}
	case *ast.BinaryExpr:
		x, err := evaluate(n.X)
		if err != nil {
			return 0, err
		}
		y, err := evaluate(n.Y)
		if err != nil {
			return 0, err
		}
		switch n.Op {
		case gotoken.ADD:
			return x + y, nil
		case gotoken.SUB:
			return x - y, nil
		case gotoken.MUL:
			return x * y, nil
		case gotoken.QUO:
			return x / y, nil
		case gotoken.REM:
			return math.Mod(x, y), nil
		}
	case *ast.CallExpr:
		fn, ok := n.Fun.(*ast.Ident)
		if !ok {
			return 0, bad
		}
		args := []float64{}
		for _, a := range n.Args {
			v, err := evaluate(a)
			if err != nil {
				return 0, err
			}
			args = append(args, v)
		}
		one := map[string]func(float64) float64{"sqrt": math.Sqrt, "round": math.Round, "floor": math.Floor, "ceil": math.Ceil, "abs": math.Abs}
		if f := one[fn.Name]; f != nil && len(args) == 1 {
			return f(args[0]), nil
		}
		if fn.Name == "pow" && len(args) == 2 {
			return math.Pow(args[0], args[1]), nil
		}
	}
	return 0, bad
}

// publicOnly refuses this computer and the local network, so a page named by the
// model cannot reach QOOK itself or the router.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	ip := net.ParseIP(host)
	if err != nil || ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
		return errors.New("Local addresses are blocked")
	}
	return nil
}

var webClient = &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DialContext: (&net.Dialer{Control: publicOnly}).DialContext}}

var dropped = regexp.MustCompile(`(?is)<(script|style|noscript|svg)\b.*?</(script|style|noscript|svg)>|<!--.*?-->`)
var tags = regexp.MustCompile(`(?s)<[^>]*>`)
var blank = regexp.MustCompile(`[ \t\r]*\n\s*`)

func plainText(page string) string {
	text := html.UnescapeString(tags.ReplaceAllString(dropped.ReplaceAllString(page, " "), " "))
	return strings.TrimSpace(blank.ReplaceAllString(text, "\n"))
}
func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + " …"
	}
	return s
}
func webFetch(ctx context.Context, address string) (string, error) {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("Use an http or https address")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "QOOK local assistant")
	res, err := webClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	kind := res.Header.Get("Content-Type")
	if res.StatusCode != 200 || !(strings.Contains(kind, "text") || strings.Contains(kind, "json")) {
		return "", fmt.Errorf("Could not read the page (%d %s)", res.StatusCode, kind)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return "", err
	}
	return cut(plainText(string(b)), 4000), nil
}

// webSearch uses Brave with the user's key, or a SearXNG server they name. The
// server may be their own on this computer, so it is not held to publicOnly.
func webSearch(ctx context.Context, f features, query string) (string, error) {
	if strings.TrimSpace(query) == "" || len(query) > 300 {
		return "", errors.New("Enter a search text")
	}
	address := strings.TrimRight(f.SearchURL, "/") + "/search?format=json&q=" + url.QueryEscape(query)
	if f.BraveKey != "" {
		address = "https://api.search.brave.com/res/v1/web/search?count=5&q=" + url.QueryEscape(query)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return "", err
	}
	if f.BraveKey != "" {
		req.Header.Set("X-Subscription-Token", f.BraveKey)
	}
	res, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return "", errors.New("Search service is unreachable")
	}
	defer res.Body.Close()
	type hit struct{ Title, URL, Content, Description string }
	var out struct {
		Results []hit
		Web     struct{ Results []hit }
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&out) != nil {
		return "", fmt.Errorf("Search failed (%d)", res.StatusCode)
	}
	list := append(out.Results, out.Web.Results...)
	lines := []string{}
	for i, h := range list[:min(5, len(list))] {
		lines = append(lines, fmt.Sprintf("%d. %s\n%s\n%s", i+1, plainText(h.Title), h.URL, cut(plainText(h.Content+h.Description), 300)))
	}
	if len(lines) == 0 {
		return "No results.", nil
	}
	return strings.Join(lines, "\n\n"), nil
}
