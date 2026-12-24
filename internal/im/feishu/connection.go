package feishu

import (
	"context"
	"cosolve/internal/im"
	"encoding/json"
	"net/http"
	"time"

	larkevent "github.com/larksuite/oapi-sdk-go/v3/event"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	"github.com/larksuite/oapi-sdk-go/v3/ws"
)

// The SDK may include event contents and connection URLs in diagnostic logs.
type quiet struct{}

func (quiet) Debug(context.Context, ...interface{}) {}
func (quiet) Info(context.Context, ...interface{})  {}
func (quiet) Warn(context.Context, ...interface{})  {}
func (quiet) Error(context.Context, ...interface{}) {}

func (c Client) events(ctx context.Context, receiver im.Callback) *dispatcher.EventDispatcher {
	d := dispatcher.NewEventDispatcher("", "")
	d.InitConfig(larkevent.WithLogger(quiet{}))
	return d.OnP2MessageReceiveV1(func(_ context.Context, event *larkim.P2MessageReceiveV1) error {
		var e envelope
		if event.EventReq == nil || len(event.Body) > 256<<10 || json.Unmarshal(event.Body, &e) != nil ||
			e.Header.App != c.App || !identifier.MatchString(e.Header.Tenant) || e.Event.Sender.Tenant != e.Header.Tenant {
			return nil
		}
		if e.deliver(ctx, receiver) == http.StatusServiceUnavailable {
			return unavailable
		}
		return nil
	})
}

func (c Client) Listen(ctx context.Context, receiver im.Callback, connected func(bool)) error {
	up := func() { connected(true) }
	down := func() { connected(false) }
	return ws.NewClient(c.App, c.Secret, ws.WithEventHandler(c.events(ctx, receiver)), ws.WithLogger(quiet{}),
		ws.WithHttpClient(&http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}),
		ws.WithOnReady(up), ws.WithOnReconnected(up), ws.WithOnReconnecting(down), ws.WithOnDisconnected(down),
		ws.WithOnError(func(error) { down() })).Start(ctx)
}

func (c Client) Check(ctx context.Context) error {
	_, err := c.accessToken(ctx)
	return err
}

func (c Client) Send(ctx context.Context, user, text, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return err
	}
	content, _ := json.Marshal(map[string]string{"text": text})
	_, err = post(ctx, "im/v1/messages?receive_id_type=open_id", token, map[string]string{"receive_id": user, "content": string(content), "msg_type": "text", "uuid": id})
	return err
}
