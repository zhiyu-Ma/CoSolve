package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLiveProbe(t *testing.T) {
	if os.Getenv("LIVE_PROBE") != "1" {
		t.Skip("opt-in live Codex")
	}
	c := config()
	p := c.Profiles["test"]
	key, nonce := token(), token()
	var active, called atomic.Bool
	active.Store(true)
	bind := ":0"
	if runtime.GOOS == "windows" {
		bind = "127.0.0.1:0"
	}
	listener, e := net.Listen("tcp", bind)
	check(e)
	_, port, e := net.SplitHostPort(listener.Addr().String())
	check(e)
	addr := "http://host.docker.internal:" + port + "/mcp"
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !active.Load() || bearer(r) != key {
			w.WriteHeader(401)
			return
		}
		t.Log("authenticated MCP", r.Method)
		if r.Method != "POST" {
			w.WriteHeader(405)
			return
		}
		mcp(w, r, func(method, name string, args Row) any {
			if method == "tools/list" {
				return []Row{{"name": "read_nonce", "description": "Read the server's random value", "inputSchema": Row{"type": "object", "properties": Row{}}}}
			}
			require(name == "read_nonce", "unknown")
			called.Store(true)
			t.Log("read_nonce", nonce)
			return nonce
		})
	})}
	go server.Serve(listener)
	defer server.Close()
	j := job{Name: "cosolve-probe-" + key[:10], Key: key, URL: addr, Profile: p, Started: func() bool { t.Log("initialized"); return true }, Input: "Call the collab MCP tool read_nonce exactly once, report its result and stop. No shell or file operations."}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	t.Log("run", j.Name, "push=false")
	_, err := j.execute(ctx)
	active.Store(false)
	if !stopContainer(j.Name) {
		t.Fatal("unconfirmed exit")
	}
	req, _ := http.NewRequest("POST", strings.Replace(addr, "host.docker.internal", "127.0.0.1", 1), nil)
	req.Header.Set("Authorization", "Bearer "+key)
	resp, e := http.DefaultClient.Do(req)
	check(e)
	resp.Body.Close()
	t.Log("after exit", resp.StatusCode)
	if err != nil || !called.Load() || resp.StatusCode != 401 {
		t.Fatal("live probe", err, called.Load())
	}
}
