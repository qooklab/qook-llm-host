package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
)

// MCP servers are programs the user lists in config/mcp.json. The page cannot
// add one, and every call is confirmed in the page before it runs.
var mcpFile = "config/mcp.json"

type mcpConfig struct {
	Command string
	Args    []string
	Env     map[string]string
}
type mcpServer struct {
	mu    sync.Mutex
	cmd   *exec.Cmd
	in    io.WriteCloser
	lines chan []byte
	next  int
	tools []toolDef
}

var mcp = struct {
	sync.Mutex
	servers map[string]*mcpServer
}{servers: map[string]*mcpServer{}}

func mcpConfigs() map[string]mcpConfig {
	var f struct{ McpServers map[string]mcpConfig }
	if b, err := os.ReadFile(mcpFile); err == nil {
		json.Unmarshal(b, &f)
	}
	return f.McpServers
}

func startMCP(c mcpConfig) (*mcpServer, error) {
	cmd := exec.Command(c.Command, c.Args...)
	consoleless(cmd)
	cmd.Env = os.Environ()
	for k, v := range c.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &mcpServer{cmd: cmd, in: in, lines: make(chan []byte, 16)}
	go func() {
		scan := bufio.NewScanner(out)
		scan.Buffer(make([]byte, 64<<10), 4<<20)
		for scan.Scan() {
			s.lines <- append([]byte{}, scan.Bytes()...)
		}
		close(s.lines)
		cmd.Wait()
	}()
	_, err = s.call("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "qook", "version": "1"}})
	if err == nil {
		err = s.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	}
	var list json.RawMessage
	if err == nil {
		list, err = s.call("tools/list", map[string]any{})
	}
	if err != nil {
		s.close()
		return nil, err
	}
	var found struct {
		Tools []struct {
			Name, Description string
			InputSchema       json.RawMessage
		}
	}
	json.Unmarshal(list, &found)
	for _, t := range found.Tools {
		s.tools = append(s.tools, toolDef{Name: t.Name, Description: t.Description, Parameters: t.InputSchema})
	}
	return s, nil
}
func (s *mcpServer) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.in.Write(append(b, '\n'))
	return err
}
func (s *mcpServer) call(method string, params any) (json.RawMessage, error) {
	s.next++
	if err := s.send(map[string]any{"jsonrpc": "2.0", "id": s.next, "method": method, "params": params}); err != nil {
		return nil, err
	}
	timeout := time.After(60 * time.Second)
	for {
		select {
		case line, ok := <-s.lines:
			if !ok {
				return nil, errors.New("MCP server stopped")
			}
			var reply struct {
				ID     *int
				Method string
				Result json.RawMessage
				Error  *struct{ Message string }
			}
			// Notifications, requests from the server and log noise are skipped.
			if json.Unmarshal(line, &reply) != nil || reply.Method != "" || reply.ID == nil || *reply.ID != s.next {
				continue
			}
			if reply.Error != nil {
				return nil, errors.New(reply.Error.Message)
			}
			return reply.Result, nil
		case <-timeout:
			return nil, errors.New("MCP server did not answer")
		}
	}
}
func (s *mcpServer) close() {
	s.in.Close()
	if s.cmd.Process != nil {
		s.cmd.Process.Kill()
	}
	go func() {
		for range s.lines {
		}
	}()
}

// mcpTools starts the configured servers once and lists their tools as
// mcp__server__tool. A server that fails to start is reported and skipped.
func mcpTools() ([]toolDef, []string) {
	mcp.Lock()
	defer mcp.Unlock()
	defs, problems := []toolDef{}, []string{}
	configs := mcpConfigs()
	names := []string{}
	for name := range configs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		s := mcp.servers[name]
		if s == nil {
			var err error
			if s, err = startMCP(configs[name]); err != nil {
				problems = append(problems, name+": "+err.Error())
				continue
			}
			mcp.servers[name] = s
		}
		for _, t := range s.tools {
			t.Name = "mcp__" + name + "__" + t.Name
			defs = append(defs, t)
		}
	}
	return defs, problems
}
func mcpCall(full string, args json.RawMessage) (string, error) {
	server, tool, ok := strings.Cut(strings.TrimPrefix(full, "mcp__"), "__")
	mcp.Lock()
	s := mcp.servers[server]
	mcp.Unlock()
	if !ok || s == nil {
		return "", errors.New("Unknown tool")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := s.call("tools/call", map[string]any{"name": tool, "arguments": args})
	if err != nil {
		mcp.Lock()
		delete(mcp.servers, server)
		mcp.Unlock()
		s.close()
		return "", err
	}
	var result struct {
		Content []struct{ Type, Text string }
	}
	json.Unmarshal(raw, &result)
	text := []string{}
	for _, c := range result.Content {
		if c.Type == "text" {
			text = append(text, c.Text)
		}
	}
	if len(text) == 0 {
		return string(raw), nil
	}
	return strings.Join(text, "\n"), nil
}
func stopMCP() {
	mcp.Lock()
	defer mcp.Unlock()
	for name, s := range mcp.servers {
		s.close()
		delete(mcp.servers, name)
	}
}
