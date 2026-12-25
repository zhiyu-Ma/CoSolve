package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSessionLifecycle(t *testing.T) {
	a := open(t.TempDir())
	defer a.close()
	mux := http.NewServeMux()
	a.routes(mux)
	a.addUser("tester", "fixture-only")
	var cookie *http.Cookie
	post := func(op, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", "https://example.invalid/api/"+op, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || !json.Valid(w.Body.Bytes()) {
			t.Fatalf("%s: status %d, expected %d and uncached JSON", op, w.Code, status)
		}
		return w
	}
	post("state", "{}", 401)
	post("login", "{", 400)
	w := post("login", `{"user":"tester","password":"fixture-only"}`, 200)
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected one session")
	}
	cookie = cookies[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" {
		t.Fatal("cookie attributes")
	}
	post("state", "{}", 200)
	post("unknown", "{}", 409)
	post("do", `{"action":"project","command":"create","name":"Demo"}`, 200)
	if !strings.Contains(post("state", "{}", 200).Body.String(), "Demo") {
		t.Fatal("project missing")
	}
	post("logout", "{}", 200)
	post("state", "{}", 401)
}

func TestAgentToolTransport(t *testing.T) {
	s, _ := collaborationRepo(t)
	s.do("agent", 0, Row{"ref": "test", "name": "general"})
	s.do("assign", 1, Row{"person": 3})
	s.do("start", 1, nil)
	s.tx(func(tx Tx) {
		tx.exec("update run set phase='running'")
		tx.exec("insert into run_auth values(1,?)", digest("fixture"))
	})
	send := func(body string, status int) Row {
		t.Helper()
		r := httptest.NewRequest("POST", "/mcp", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer fixture")
		w := httptest.NewRecorder()
		s.tools(w, r)
		if w.Code != status {
			t.Fatalf("status %d want %d", w.Code, status)
		}
		if status != 200 {
			return nil
		}
		var reply struct {
			ID            int
			JSONRPC       string
			Result, Error Row
		}
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || reply.ID != 1 || reply.JSONRPC != "2.0" {
			t.Fatal("invalid response", err)
		}
		if reply.Error != nil {
			return reply.Error
		}
		return reply.Result
	}
	rpc := func(method, name string, args Row) Row {
		return send(jsonText(Row{"id": 1, "method": method, "params": Row{"name": name, "arguments": args}}), 200)
	}
	send("{", 400)
	send(`{"method":"notifications/initialized"}`, 202)
	if rpc("initialize", "", nil)["capabilities"] == nil || len(rpc("ping", "", nil)) != 0 || rpc("unknown", "", nil).n("code") != -32601 {
		t.Fatal("protocol negotiation")
	}
	listed := map[string]bool{}
	for _, item := range rpc("tools/list", "", nil)["tools"].([]any) {
		tool := item.(map[string]any)
		name := tool["name"].(string)
		listed[name] = true
		props := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
		if humanDecision(name) || name == "handle" && props["events"] == nil || name == "await_provider" && props["providers"] == nil {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"get_issue", "report_progress", "handle", "await_provider"} {
		if !listed[name] {
			t.Fatal(name)
		}
	}
	call := func(name string, args Row, wantError bool) {
		t.Helper()
		res := rpc("tools/call", name, args)
		if res["isError"] != wantError || len(res["content"].([]any)) != 1 {
			t.Fatalf("%s error=%v", name, res["isError"])
		}
	}
	call("get_issue", nil, false)
	call("search", nil, false)
	call("adopt", Row{}, true)
	before := s.issue(1).n("version")
	call("report_progress", s.req("report_progress", 1, nil), false)
	if s.issue(1).n("version") != before+1 {
		t.Fatal("progress was not recorded")
	}
	s.do("stop", 1, nil)
	send("{}", 401)
}

// Windows cannot execute the extensionless shell fixtures directly. Reuse
// this test binary as a launcher only in the fixture's temporary directory.
func TestMain(m *testing.M) {
	exe, _ := os.Executable()
	if runtime.GOOS == "windows" && filepath.Base(exe) == "docker.exe" && os.Getenv("COSOLVE_TEST_SH") != "" {
		shell := os.Getenv("COSOLVE_TEST_SH")
		script := filepath.Join(filepath.Dir(exe), "docker")
		cmd := exec.Command(shell, append([]string{script}, os.Args[1:]...)...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			if e, ok := err.(*exec.ExitError); ok {
				os.Exit(e.ExitCode())
			}
			panic(err)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fixtureDockerPath(t *testing.T, dir string, keepPath bool) {
	t.Helper()
	if runtime.GOOS == "windows" {
		shell, err := exec.LookPath("sh.exe")
		if err != nil {
			git, err := exec.LookPath("git.exe")
			if err != nil {
				t.Fatal(err)
			}
			shell = filepath.Join(filepath.Dir(git), "..", "usr", "bin", "sh.exe")
			if _, err := os.Stat(shell); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("COSOLVE_TEST_SH", shell)
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(exe)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "docker.exe"), b, 0700); err != nil {
			t.Fatal(err)
		}
	}
	path := dir
	if keepPath {
		path += string(os.PathListSeparator) + os.Getenv("PATH")
	}
	t.Setenv("PATH", path)
}

// Stand in for the Docker CLI on PATH. Only the JSON stream crosses the pipe.
func TestAgentProtocol(t *testing.T) {
	dir := t.TempDir()
	fixtureDockerPath(t, dir, false)
	script := `#!/bin/sh
set -eu
request(){
 IFS= read -r line
 case "$line" in *"\"method\":\"$1\""*) ;; *) exit 1;; esac
}
request initialize
echo '{"id":1,"result":{}}'
request initialized
request thread/resume
echo '{"id":2,"error":{"code":404}}'
request thread/start
echo '{"id":3,"result":{"thread":{"id":"fresh"}}}'
request turn/start
echo '{"id":4,"result":{}}'
echo '{"method":"turn/started"}'
echo '{"id":42,"method":"approval"}'
IFS= read -r reply
case "$reply" in *-32601*) ;; *) exit 1;; esac
echo '{"method":"turn/completed","params":{"turn":{"status":"completed"}}}'
`
	var signals []string
	j := job{Session: "old", Profile: Profile{Image: "fixture", Bundle: "/bundle", Config: "/config", Model: "demo"}, Mounts: []Mount{{"/tmp/sample", "/work", false}}, Started: func() bool { return true }, Signal: func(s string) { signals = append(signals, s) }}
	args := j.args()
	for _, want := range []string{"type=bind,src=/bundle,dst=/opt/codex,readonly", "type=bind,src=/tmp/sample,dst=/work", "--cap-drop=ALL"} {
		if !slices.Contains(args, want) {
			t.Fatal(want)
		}
	}
	for _, tc := range []struct{ name, body, session, problem string }{
		{"fallback", script, "fresh", ""},
		{"failed", strings.Replace(script, `"status":"completed"`, `"status":"failed"`, 1), "fresh", "turn failed"},
		{"disconnected", "#!/bin/sh\nread line\n", "", "disconnected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			signals = nil
			check(os.WriteFile(filepath.Join(dir, "docker"), []byte(tc.body), 0700))
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			session, err := j.execute(ctx)
			if session != tc.session || (err == nil) != (tc.problem == "") || err != nil && !strings.Contains(err.Error(), tc.problem) {
				t.Fatalf("session=%q err=%v", session, err)
			}
			if session != "" && !slices.Equal(signals, []string{"received"}) {
				t.Fatal(signals)
			}
		})
	}
}

// A failed first launch should return the issue to its prior owner. Once a
// session exists, losing the transport must not transfer responsibility.
func TestLaunchOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, script, phase string
		owner               int64
	}{
		{"beforeThread", "exit 1", "failed", 1},
		{"afterThread", `read init
echo '{"id":1,"result":{}}'
read initialized
read start
echo '{"id":3,"result":{"thread":{"id":"active"}}}'
read turn
echo '{"id":4,"result":{}}'`, "failed", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := setup(t)
			s.repo()
			cfg := config()
			cfg.MCP = "http://example.invalid/mcp"
			check(os.WriteFile(os.Getenv("COLLAB_CONFIG"), []byte(jsonText(cfg)), 0600))
			s.do("agent", 0, Row{"ref": "test", "name": "general"})
			s.do("assign", 1, Row{"person": 3})
			s.do("start", 1, nil)
			run := s.one("select * from run")
			dir := t.TempDir()
			check(os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\nif [ \"$1\" = ps ]; then exit 0; fi\n"+tc.script+"\n"), 0700))
			fixtureDockerPath(t, dir, false)
			s.launch(run)
			finished := s.one("select * from run")
			s.assert(finished.s("phase") == tc.phase && finished.n("ended_at") > 0, "run ended")
			s.assert(s.one("select 1 from run_auth") == nil, "access revoked")
			s.assert(s.issue(1).n("owner_id") == tc.owner, "correct owner after failure")
			if tc.owner == 1 {
				s.assert(s.issue(1).n("owner_epoch") == run.n("owner_epoch")+1, "new epoch on restoration")
			} else {
				s.assert(finished.s("session_ref") == "active", "session retained for recovery")
			}
		})
	}
}
