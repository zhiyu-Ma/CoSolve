// Package feishu handles v2 direct text events via HTTPS or a long connection.
package feishu

import (
	"context"
	"cosolve/internal/im"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
)

type Adapter struct {
	App, Tenant, Token string
	Handler            im.Callback
}
type envelope struct {
	Type, Token, Challenge, Schema string
	Header                         struct {
		Token  string
		App    string `json:"app_id"`
		Tenant string `json:"tenant_key"`
		ID     string `json:"event_id"`
		Type   string `json:"event_type"`
	}
	Event struct {
		Sender struct {
			ID struct {
				Open string `json:"open_id"`
			} `json:"sender_id"`
			Type   string `json:"sender_type"`
			Tenant string `json:"tenant_key"`
		}
		Message struct {
			ID      string `json:"message_id"`
			Chat    string `json:"chat_type"`
			Type    string `json:"message_type"`
			Content string
		}
	}
}

var identifier = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,160}$`)

func (a Adapter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var e envelope
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil || json.Unmarshal(data, &e) != nil {
		w.WriteHeader(400)
		return
	}
	h := e.Header
	token := h.Token
	if e.Type == "url_verification" {
		token = e.Token
	}
	if a.Token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(a.Token)) != 1 {
		w.WriteHeader(403)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if e.Type == "url_verification" {
		if e.Challenge == "" {
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"challenge": e.Challenge})
		return
	}
	if h.App != a.App || h.Tenant != a.Tenant || e.Event.Sender.Tenant != a.Tenant {
		w.WriteHeader(403)
		return
	}
	if status := e.deliver(r.Context(), a.Handler); status != 200 {
		w.WriteHeader(status)
		return
	}
	io.WriteString(w, "{}")
}

func (e envelope) deliver(ctx context.Context, handler im.Callback) int {
	h, s, m := e.Header, e.Event.Sender, e.Event.Message
	if e.Schema == "2.0" && h.Type == "im.message.receive_v1" && s.Type == "user" && m.Chat == "p2p" && m.Type == "text" {
		var body struct{ Text string }
		if !identifier.MatchString(h.ID) || !identifier.MatchString(m.ID) || !identifier.MatchString(s.ID.Open) || json.Unmarshal([]byte(m.Content), &body) != nil {
			return 400
		}
		err := handler.Receive(ctx, im.Message{
			Account: im.Account{Channel: "feishu", App: h.App, Tenant: h.Tenant, User: s.ID.Open},
			EventID: h.ID, MessageID: m.ID, Text: strings.TrimSpace(body.Text)})
		if err != nil {
			return 503
		}
	}
	return 200
}
