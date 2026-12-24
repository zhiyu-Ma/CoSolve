package feishu

import (
	"context"
	"cosolve/internal/im"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type received struct{ messages []im.Message }

func (r *received) Receive(_ context.Context, m im.Message) error {
	r.messages = append(r.messages, m)
	return nil
}

func TestPrivateEvent(t *testing.T) {
	ctx := context.Background()
	r := &received{}
	d := Client{App: "cli_test"}.events(ctx, r)
	raw := `{"schema":"2.0","header":{"event_id":"event","app_id":"cli_test","tenant_key":"team","event_type":"im.message.receive_v1"},
 "event":{"sender":{"sender_id":{"open_id":"user"},"sender_type":"user","tenant_key":"team"},
 "message":{"message_id":"om_1","chat_type":"p2p","message_type":"text","content":"{\"text\":\"  我的待办  \"}"}}}`
	for _, body := range []string{raw, strings.Replace(raw, "p2p", "group", 1), strings.Replace(raw, "cli_test", "cli_other", 1), strings.Replace(raw, "team", "other", 1)} {
		if _, err := d.Do(ctx, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.messages) != 1 || r.messages[0].Text != "我的待办" || r.messages[0].User != "user" {
		t.Fatal(r.messages)
	}
}

func TestCheckAndSend(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	count := 0
	http.DefaultTransport = transport(func(req *http.Request) (*http.Response, error) {
		count++
		body := map[string]string{}
		if req.URL.Host != "open.feishu.cn" || json.NewDecoder(req.Body).Decode(&body) != nil {
			t.Fatal("unexpected request")
		}
		result := `{"code":0,"tenant_access_token":"fake"}`
		if count <= 2 {
			if body["app_id"] != "cli_test" || body["app_secret"] != "demo" {
				t.Fatal("bad credentials")
			}
		} else {
			if req.URL.RequestURI() != "/open-apis/im/v1/messages?receive_id_type=open_id" || body["receive_id"] != "user" || body["uuid"] != "test" || body["content"] != `{"text":"消息"}` || req.Header.Get("Authorization") != "Bearer fake" {
				t.Fatal("bad send")
			}
			result = `{"code":0}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result))}, nil
	})
	c := Client{"cli_test", "demo"}
	if c.Check(context.Background()) != nil || c.Send(context.Background(), "user", "消息", "test") != nil || count != 3 {
		t.Fatal("check or send failed")
	}
}
