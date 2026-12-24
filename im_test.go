package main

import (
	"context"
	"cosolve/internal/im"
	"cosolve/internal/im/feishu"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type testGateway struct {
	sync.Mutex
	replies []string
	fail    bool
}

func (g *testGateway) Reply(_ context.Context, m im.Message, text string) error {
	g.Lock()
	defer g.Unlock()
	if g.fail {
		return errors.New("offline")
	}
	g.replies = append(g.replies, m.User+"/"+m.MessageID+"/"+text)
	return nil
}

func TestFeishu(t *testing.T) {
	dir := t.TempDir()
	a := open(dir)
	defer func() { a.close() }()
	a.tx(func(tx Tx) {
		tx.exec("insert into project values(1,'测试',3600,1)")
		tx.exec(`insert into participant(id,project_id,kind,ref,name,enabled) values
 (1,1,'human','a','甲',1),(2,1,'human','b','乙',1),(3,1,'agent','c','助手',1),(4,1,'human','d','丁',0)`)
	})
	g := new(testGateway)
	config := `{"app_id":"app","tenant_key":"tenant","verification_token":"local","accounts":[
 {"open_id":"alice","project":1,"member":1},{"open_id":"agent","project":1,"member":3},
 {"open_id":"disabled","project":1,"member":4},{"open_id":"cross","project":2,"member":2}]}`
	var mux *http.ServeMux
	register := func(cfg string) error {
		mux = http.NewServeMux()
		a.routes(mux)
		return feishu.Register(mux, a.db, strings.NewReader(cfg), g)
	}
	if register(strings.Replace(config, "agent", "alice", 1)) == nil {
		t.Fatal("ambiguous config")
	}
	check(register(config))
	post := func(payload string, status int) string {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/im/feishu", strings.NewReader(payload)))
		if w.Code != status {
			t.Errorf("status %d want %d", w.Code, status)
		}
		return w.Body.String()
	}
	if strings.TrimSpace(post(`{"type":"url_verification","challenge":"abc","token":"local"}`, 200)) != `{"challenge":"abc"}` {
		t.Fatal("challenge")
	}
	post(`{"type":"url_verification","challenge":"abc"}`, 403)
	post("{", 400)
	event := func(id, user, cmd string) string {
		return jsonText(Row{"schema": "2.0", "header": Row{"app_id": "app", "tenant_key": "tenant", "token": "local", "event_id": "e" + id, "event_type": "im.message.receive_v1"},
			"event": Row{"sender": Row{"sender_id": Row{"open_id": user}, "sender_type": "user", "tenant_key": "tenant"},
				"message": Row{"message_id": "m" + id, "message_type": "text", "chat_type": "p2p", "content": jsonText(Row{"text": cmd})}}})
	}
	binding := event("1", "alice", "绑定")
	for _, key := range []string{"\"local\"", `"app"`, `"tenant"`} {
		post(strings.Replace(binding, key, `"wrong"`, 1), 403)
	}
	post(strings.Replace(binding, "p2p", "group", 1), 200)
	for _, user := range []string{"unknown", "agent", "disabled", "cross"} {
		post(event(user, user, "绑定"), 200)
	}
	post(event("2", "alice", "绑定状态"), 200)
	post(event("3", "alice", "绑定 2"), 200)
	post(event("4", "unknown", "采用"), 200)
	a.tx(func(tx Tx) {
		if tx.has("select * from im_binding") || len(g.replies) != 0 {
			t.Fatal("unauthorized")
		}
	})
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { post(binding, 200) })
	}
	wg.Wait()
	if len(g.replies) != 1 || g.replies[0] != "alice/m1/已绑定 CoSolve 成员「甲」。审批请到网页办理。" {
		t.Fatal(g.replies)
	}
	a.close()
	a = open(dir)
	check(register(config))
	post(binding, 200)
	post(strings.Replace(binding, "m1", "m9", 1), 200)
	post(strings.Replace(binding, "e1", "e9", 1), 200)
	post(event("5", "alice", "采用"), 200)
	post(event("6", "alice", "绑定状态"), 200)
	if len(g.replies) != 2 || !strings.Contains(g.replies[1], "alice/m6/") {
		t.Fatal(g.replies)
	}
	check(register(strings.Replace(config, `"member":1`, `"member":2`, 1)))
	post(event("7", "alice", "绑定"), 200)
	check(register(config))
	g.fail = true
	post(event("8", "alice", "绑定状态"), 503)
	g.fail = false
	post(event("8", "alice", "绑定状态"), 200)
	a.tx(func(tx Tx) { tx.exec("update participant set enabled=0 where id=1") })
	post(event("9", "alice", "绑定状态"), 200)
	a.tx(func(tx Tx) {
		if len(g.replies) != 2 || tx.one("select count(*) n from im_binding").n("n") != 1 || !tx.has("select * from im_binding where account='alice' and member=1") || tx.has("select * from activity") || tx.has("select * from outbox") {
			t.Fatal("unexpected side effects", g.replies)
		}
	})
}
