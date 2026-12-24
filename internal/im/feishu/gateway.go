package feishu

import (
	"bytes"
	"context"
	"cosolve/internal/im"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

type Client struct{ App, Secret string }

var unavailable = errors.New("feishu reply unavailable")

func post(ctx context.Context, path, token string, body map[string]string) (string, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://open.feishu.cn/open-apis/"+path, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", unavailable
	}
	defer res.Body.Close()
	var result struct {
		Code  *int
		Token string `json:"tenant_access_token"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result) != nil || result.Code == nil || *result.Code != 0 {
		return "", unavailable
	}
	return result.Token, nil
}

func (c Client) accessToken(ctx context.Context) (string, error) {
	token, err := post(ctx, "auth/v3/tenant_access_token/internal", "", map[string]string{"app_id": c.App, "app_secret": c.Secret})
	if err != nil || token == "" {
		return "", unavailable
	}
	return token, nil
}

func (c Client) Reply(ctx context.Context, m im.Message, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return err
	}
	content, _ := json.Marshal(map[string]string{"text": text})
	_, err = post(ctx, "im/v1/messages/"+m.MessageID+"/reply", token, map[string]string{"msg_type": "text", "content": string(content)})
	return err
}
