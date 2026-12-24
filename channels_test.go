package main

import (
	"context"
	"cosolve/internal/im"
	"errors"
	"strings"
	"testing"
	"time"
)

type mockChannel struct {
	ready    chan struct{}
	outbound []string
	reply    string
	fail     bool
}

func (f *mockChannel) Listen(ctx context.Context, _ im.Callback, online func(bool)) error {
	online(true)
	f.ready <- struct{}{}
	<-ctx.Done()
	return ctx.Err()
}
func (f *mockChannel) Send(_ context.Context, user, text, id string) error {
	if f.fail {
		return errors.New("failed")
	}
	f.outbound = append(f.outbound, user+" "+text)
	return nil
}
func (f *mockChannel) Reply(_ context.Context, _ im.Message, text string) error {
	f.reply = text
	return nil
}
func (f *mockChannel) Check(context.Context) error {
	if f.fail {
		return errors.New("failed")
	}
	return nil
}

func TestHumanChannels(t *testing.T) {
	s := setup(t)
	mock := &mockChannel{ready: make(chan struct{}, 10)}
	factory := func(app, secret string) channelClient {
		s.assert(app == "cli_demo" && secret == "dummy-value", "credentials recovered")
		return mock
	}
	s.enableChannels(factory)
	who := Identity{User: "lead"}
	revision := ""
	call := func(action string) Row {
		c := Row{"project": 1, "action": action, "revision": revision}
		if action == "enable" || action == "check" {
			c["app"] = "cli_demo"
			if revision == "" {
				c["secret"] = "dummy-value"
			}
		}
		if action == "preferences" {
			c["todo"] = true
			c["progress"] = true
		}
		return s.channel(context.Background(), who, c)
	}
	deny := func(op string) { t.Helper(); s.assert(protect(func() { call(op) }) != nil, "rejected "+op) }
	wait := func() *connection {
		select {
		case <-mock.ready:
		case <-time.After(time.Second):
			t.Fatal("listener missing")
		}
		return s.channels.current(1, revision)
	}
	who = Identity{Key: "agent"}
	deny("status")
	who = Identity{User: "peer"}
	deny("enable")
	who.User = "lead"
	mock.fail = true
	deny("enable")
	mock.fail = false
	s.assert(call("check")["checked"] == true && call("status").s("revision") == "", "check does not save")
	revision = call("enable").s("revision")
	r := wait()
	s.assert(!strings.Contains(jsonText(s.one("select * from feishu_channel"))+jsonText(call("status"))+jsonText(s.read(who, 1)), "dummy-value"), "secret not disclosed")
	who.User = "peer"
	s.assert(call("status").s("app") == "", "member cannot read credentials")
	old := call("code").s("code")
	code := call("code").s("code")
	send := func(user, text, id string) string {
		mock.reply = ""
		err := r.Receive(r.ctx, im.Message{Account: im.Account{Channel: "feishu", App: r.app, Tenant: "tenant", User: user}, Text: text, MessageID: id, EventID: id})
		if err != nil {
			t.Fatal(err)
		}
		return mock.reply
	}
	s.assert(!strings.Contains(jsonText(s.one("select * from feishu_member")), code), "code hash only")
	s.assert(strings.Contains(send("peer", "绑定 "+old, "a"), "无效"), "reissued")
	s.tx(func(t Tx) { t.exec("update feishu_member set expires=unixepoch()") })
	s.assert(strings.Contains(send("peer", "绑定 "+code, "b"), "过期"), "expired")
	code = call("code").s("code")
	s.assert(strings.Contains(send("peer", "绑定 "+code, "c"), "已绑定") && call("status")["bound"] == true, "bound")
	s.assert(send("peer", "绑定 "+code, "c") == "" && strings.Contains(send("another", "绑定 "+code, "d"), "无效"), "no replay")
	s.assert(strings.Contains(send("peer", "任务 1", "e"), "缓存"), "project status")
	s.assert(!strings.Contains(send("another", "任务 1", "f"), "缓存"), "private only")
	s.do("project", 0, Row{"name": "Private"})
	s.do("goal", 0, Row{"project": 2, "person": 3, "title": "Internal", "criteria": "secret"})
	s.assert(!strings.Contains(send("peer", "任务 2", "foreign"), "Internal"), "project scope")
	s.do("assign", 1, Row{"person": 2})
	r.notify()
	s.assert(len(mock.outbound) == 0, "off by default")
	s.assert(strings.Contains(send("peer", "我的待办", "g"), "负责邀请"), "pending request")
	call("test")
	call("preferences")
	s.user = "peer"
	s.do("accept", 1, Row{"request": s.one("select id from pending_request where recipient_id=2").n("id")})
	s.do("report_progress", 1, Row{"reason": "已完成核对"})
	mock.fail = true
	r.notify()
	s.assert(call("status")["failed"] == true, "failed push visible")
	mock.fail = false
	r.notify()
	r.notify()
	s.assert(len(mock.outbound) == 2 && strings.Contains(mock.outbound[1], "peer 进展") && strings.Contains(mock.outbound[1], "已完成核对"), "progress delivered once")
	s.do("child", 1, Row{"title": "验证", "criteria": "通过", "person": 2})
	s.do("save_note", 3, Row{"key": "result", "kind": "artifact", "body": "已核对", "evidence": "verifiable"})
	r.notify()
	s.assert(len(mock.outbound) == 3 && strings.Contains(mock.outbound[2], "成果取舍"), "todo delivered")
	for _, text := range []string{"更新说明", "补充限制"} {
		s.do("save_note", 3, Row{"key": "result", "kind": "artifact", "body": text, "evidence": "verifiable"})
	}
	in := send("peer", "我的待办", "versions")
	s.assert(strings.Count(in, "#3 ") == 1 && strings.Contains(in, "3 个选择"), "one task in IM inbox")
	r.notify()
	r.notify()
	s.assert(len(mock.outbound) == 4 && strings.Contains(mock.outbound[3], "3 个选择"), "one notification for pending versions")
	who.User = "lead"
	revision = call("pause").s("revision")
	s.assert(r.ctx.Err() != nil && send("peer", "任务 1", "h") == "", "old listener revoked")
	revision = call("enable").s("revision")
	r = wait()
	s.channels.stop()
	s.enableChannels(factory)
	r = wait()
	who.User = "peer"
	s.assert(call("status")["bound"] == true, "restored")
	call("unbind")
	s.assert(!strings.Contains(send("peer", "任务 1", "i"), "缓存"), "unbind revokes")
	who.User = "lead"
	call("remove")
	s.assert(call("status").s("revision") == "", "removed")
}
