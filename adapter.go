package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Profile struct {
	Image, Bundle, Auth, Config, Model string
}
type Config struct {
	MCP      string
	Profiles map[string]Profile
	Targets  map[string]Target
}
type Target struct {
	Project      int64
	Repo, Branch string
	CheckImage   string
}

func config() Config {
	var c Config
	if file := os.Getenv("COLLAB_CONFIG"); file != "" {
		b, e := os.ReadFile(file)
		check(e)
		check(json.Unmarshal(b, &c))
	}
	return c
}

type Mount struct {
	Host, Guest string
	ReadOnly    bool
}
type job struct {
	Name, Key, URL, Input, Session string
	Profile                        Profile
	Mounts                         []Mount
	Started                        func() bool
	Signal                         func(string)
}

func (j job) args() []string {
	p := j.Profile
	a := []string{"run", "--rm", "--name", j.Name, "--label", "cosolve.run=" + j.Name, "--add-host", "host.docker.internal:host-gateway", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit", "256", "--memory", "2g", "--cpus", "2", "-i", "-w", "/work", "-e", "GIT_CONFIG_COUNT=1", "-e", "GIT_CONFIG_KEY_0=safe.directory", "-e", "GIT_CONFIG_VALUE_0=/work", "-e", "COSOLVE_TOKEN", "-e", "CODEX_HOME=/home/agent", "-e", "HOME=/home/agent", "-e", "GIT_AUTHOR_NAME=CoSolve", "-e", "GIT_AUTHOR_EMAIL=agent@example.invalid", "-e", "GIT_COMMITTER_NAME=CoSolve", "-e", "GIT_COMMITTER_EMAIL=agent@example.invalid"}
	mounts := append([]Mount{}, j.Mounts...)
	if p.Bundle != "" {
		mounts = append(mounts, Mount{p.Bundle, "/opt/codex", true})
	}
	if p.Auth != "" {
		mounts = append(mounts, Mount{p.Auth, "/home/agent/auth.json", true})
	}
	if p.Config != "" {
		mounts = append(mounts, Mount{p.Config, "/home/agent/config.toml", true})
	}
	for _, m := range mounts {
		spec := "type=bind,src=" + m.Host + ",dst=" + m.Guest
		if m.ReadOnly {
			spec += ",readonly"
		}
		a = append(a, "--mount", spec)
	}
	return append(a, p.Image, "/opt/codex/bin/codex", "-c", fmt.Sprintf("mcp_servers.collab.url=%q", j.URL), "-c", `mcp_servers.collab.bearer_token_env_var="COSOLVE_TOKEN"`, "-c", "mcp_servers.collab.required=true", "-c", `projects."/work".trust_level="trusted"`, "app-server")
}

// Only protocol status and the thread reference are retained. Model prose never acts as a command.
func (j *job) execute(ctx context.Context) (session string, err error) {
	cmd := exec.CommandContext(ctx, "docker", j.args()...)
	cmd.Env = append(os.Environ(), "COSOLVE_TOKEN="+j.Key)
	stdin, e := cmd.StdinPipe()
	if e != nil {
		return "", e
	}
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return "", e
	}
	if e = cmd.Start(); e != nil {
		return "", e
	}
	defer func() {
		stdin.Close()
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		cmd.Wait()
	}()
	enc := json.NewEncoder(stdin)
	s := bufio.NewScanner(stdout)
	s.Buffer(nil, 16<<20)
	exchange := func(id int64, method string, params Row) (Row, error) {
		if id != 0 {
			if e := enc.Encode(Row{"id": id, "method": method, "params": params}); e != nil {
				return nil, e
			}
		}
		for s.Scan() {
			var f struct {
				ID                    any
				Method                string
				Result, Params, Error Row
			}
			if json.Unmarshal(s.Bytes(), &f) != nil {
				continue
			}
			if j.Signal != nil && f.ID == nil {
				if stage := protocolSignal(f.Method, f.Params); stage != "" {
					j.Signal(stage)
				}
			}
			if f.Method != "" && f.ID != nil {
				enc.Encode(Row{"id": f.ID, "error": Row{"code": -32601, "message": "interactive requests disabled"}})
			} else if id == 0 && f.Method == "turn/completed" {
				return f.Params, nil
			} else if id > 0 && f.ID == float64(id) {
				if f.Error != nil {
					return nil, fmt.Errorf("%s failed (%v)", method, f.Error["code"])
				}
				return f.Result, nil
			}
		}
		return nil, fmt.Errorf("Codex disconnected during %s", method)
	}
	hello, e := exchange(1, "initialize", Row{"clientInfo": Row{"name": "cosolve", "version": "1.0.0"}})
	if e != nil {
		return "", e
	}
	_ = hello
	enc.Encode(Row{"method": "initialized"})
	if !j.Started() {
		return "", errors.New("run stopped")
	}
	opts := Row{"cwd": "/work", "approvalPolicy": "never", "sandbox": "danger-full-access"}
	if j.Profile.Model != "" {
		opts["model"] = j.Profile.Model
	}
	var thread Row
	if j.Session != "" {
		opts["threadId"] = j.Session
		thread, e = exchange(2, "thread/resume", opts)
		delete(opts, "threadId")
	}
	if thread == nil || e != nil {
		thread, e = exchange(3, "thread/start", opts)
		if e != nil {
			return "", e
		}
	}
	obj, _ := thread["thread"].(map[string]any)
	session, _ = obj["id"].(string)
	if session == "" {
		return "", errors.New("thread id missing")
	}
	_, e = exchange(4, "turn/start", Row{"threadId": session, "input": []Row{{"type": "text", "text": j.Input}}})
	if e != nil {
		return session, e
	}
	result, e := exchange(0, "turn/completed", nil)
	if e != nil {
		return session, e
	}
	turn, _ := result["turn"].(map[string]any)
	if turn["status"] != "completed" {
		return session, fmt.Errorf("turn %v", turn["status"])
	}
	return session, nil
}

type toolsHandler func(method, name string, args Row) any

func mcp(w http.ResponseWriter, r *http.Request, handler toolsHandler) {
	var req struct {
		ID     any
		Method string
		Params struct {
			Name      string
			Arguments Row
		}
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req) != nil {
		http.Error(w, "invalid", 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if req.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	reply := Row{"id": req.ID, "jsonrpc": "2.0"}
	switch req.Method {
	case "initialize":
		reply["result"] = Row{"protocolVersion": "2025-06-18", "capabilities": Row{"tools": Row{}}, "serverInfo": Row{"name": "cosolve", "version": version}}
	case "ping":
		reply["result"] = Row{}
	case "tools/list", "tools/call":
		var data any
		e := protect(func() { data = handler(req.Method, req.Params.Name, req.Params.Arguments) })
		if req.Method == "tools/list" && e == nil {
			reply["result"] = Row{"tools": data}
		} else {
			if e != nil {
				data = e.Error()
			}
			reply["result"] = Row{"isError": e != nil, "content": []Row{{"type": "text", "text": jsonText(data)}}}
		}
	default:
		reply["error"] = Row{"code": -32601, "message": "unsupported method"}
	}
	json.NewEncoder(w).Encode(reply)
}
func bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}
func stopContainer(name string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, e := exec.CommandContext(ctx, "docker", "ps", "-a", "--filter", "name=^/"+name+"$", "--format", "{{.Names}} {{.Label \"cosolve.run\"}}").Output()
	if e != nil {
		return false
	}
	if len(out) == 0 {
		return true
	}
	if strings.TrimSpace(string(out)) != name+" "+name {
		return false
	}
	if exec.CommandContext(ctx, "docker", "rm", "-f", name).Run() == nil {
		return true
	}
	// --rm can win the race between ps and rm. Never infer absence from
	// a failed removal or an unreachable engine.
	for range 4 {
		time.Sleep(200 * time.Millisecond)
		left, err := exec.CommandContext(ctx, "docker", "ps", "-aq", "--filter", "name=^/"+name+"$").Output()
		if err != nil {
			return false
		}
		if len(left) == 0 {
			return true
		}
	}
	return false
}
