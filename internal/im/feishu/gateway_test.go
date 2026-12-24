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

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReply(t *testing.T) {
	previous := http.DefaultTransport
	defer func() { http.DefaultTransport = previous }()
	calls := 0
	http.DefaultTransport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		var body map[string]string
		if r.Method != "POST" || r.URL.Host != "open.feishu.cn" || r.URL.Scheme != "https" || json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Fatal("bad request")
		}
		result := `{"code":0}`
		switch calls {
		case 1, 3:
			if r.URL.Path != "/open-apis/auth/v3/tenant_access_token/internal" || body["app_id"] != "demo" || body["app_secret"] != "test" {
				t.Fatal("bad auth request")
			}
			result = `{"code":0,"tenant_access_token":"fake"}`
		case 2, 4:
			if r.URL.Path != "/open-apis/im/v1/messages/om_local/reply" || r.Header.Get("Authorization") != "Bearer fake" || body["msg_type"] != "text" || body["content"] != `{"text":"确认"}` {
				t.Fatal("bad reply")
			}
			if calls == 4 {
				result = `{"code":123}`
			}
		default:
			t.Fatal("extra request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result))}, nil
	})
	c := Client{"demo", "test"}
	send := func() error { return c.Reply(context.Background(), im.Message{MessageID: "om_local"}, "确认") }
	if send() != nil || send() == nil || calls != 4 {
		t.Fatal("unexpected reply outcome")
	}
}
