package feishu

import (
	"cosolve/internal/im"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

func Register(mux *http.ServeMux, db *sql.DB, input io.Reader, gateway im.Gateway) error {
	var cfg struct {
		App      string `json:"app_id"`
		Tenant   string `json:"tenant_key"`
		Token    string `json:"verification_token"`
		Secret   string `json:"app_secret"`
		Accounts []struct {
			Open string `json:"open_id"`
			im.Member
		} `json:"accounts"`
	}
	bad := errors.New("invalid Feishu configuration")
	dec := json.NewDecoder(input)
	dec.DisallowUnknownFields()
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF || !identifier.MatchString(cfg.App) || !identifier.MatchString(cfg.Tenant) || strings.TrimSpace(cfg.Token) == "" || len(cfg.Accounts) == 0 {
		return bad
	}
	if gateway == nil {
		if strings.TrimSpace(cfg.Secret) == "" {
			return bad
		}
		gateway = Client{cfg.App, cfg.Secret}
	}
	allowed := map[im.Account]im.Member{}
	for _, v := range cfg.Accounts {
		key := im.Account{Channel: "feishu", App: cfg.App, Tenant: cfg.Tenant, User: v.Open}
		if _, exists := allowed[key]; exists || !identifier.MatchString(v.Open) || v.Project <= 0 || v.ID <= 0 {
			return bad
		}
		allowed[key] = v.Member
	}
	store, err := im.Open(db)
	if err != nil {
		return err
	}
	mux.Handle("POST /im/feishu", Adapter{cfg.App, cfg.Tenant, cfg.Token, im.Bot{Store: store, Allowed: allowed, Gateway: gateway}})
	return nil
}
