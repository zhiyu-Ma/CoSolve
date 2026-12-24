// Package im handles identity confirmation only. It has no project command interface.
package im

import (
	"context"
	"database/sql"
)

type Account struct{ Channel, App, Tenant, User string }
type Member struct {
	Project int64 `json:"project"`
	ID      int64 `json:"member"`
}
type Message struct {
	Account
	EventID, MessageID, Text string
}
type Callback interface {
	Receive(context.Context, Message) error
}
type Gateway interface {
	Reply(context.Context, Message, string) error
}
type Bindings interface {
	// Accept atomically records the delivery and checks or creates the binding.
	Accept(context.Context, Message, Member) (string, error)
}

type Bot struct {
	Store   Bindings
	Allowed map[Account]Member
	Gateway Gateway
}

func (b Bot) Receive(ctx context.Context, m Message) error {
	reply, err := b.Store.Accept(ctx, m, b.Allowed[m.Account])
	if err != nil || reply == "" {
		return err
	}
	return b.Gateway.Reply(ctx, m, reply)
}

type SQLite struct{ db *sql.DB }

func Open(db *sql.DB) (*SQLite, error) {
	_, err := db.Exec(`
 CREATE TABLE IF NOT EXISTS im_binding(
 channel TEXT NOT NULL, app TEXT NOT NULL, tenant TEXT NOT NULL, account TEXT NOT NULL,
 project INTEGER NOT NULL, member INTEGER NOT NULL,
 PRIMARY KEY(channel,app,tenant,account),
 FOREIGN KEY(project,member) REFERENCES participant(project_id,human_id));
 CREATE TABLE IF NOT EXISTS im_receipt(
 channel TEXT NOT NULL, app TEXT NOT NULL, tenant TEXT NOT NULL,
 event TEXT NOT NULL, message TEXT NOT NULL, received INTEGER NOT NULL DEFAULT(unixepoch()),
 PRIMARY KEY(channel,app,tenant,event), UNIQUE(channel,app,tenant,message));`)
	return &SQLite{db}, err
}

func (s *SQLite) Accept(ctx context.Context, m Message, to Member) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO im_receipt(channel,app,tenant,event,message)
 VALUES(?,?,?,?,?) ON CONFLICT DO NOTHING`, m.Channel, m.App, m.Tenant, m.EventID, m.MessageID)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return "", err
	}

	// Even an ignored delivery must stay ignored after later authorization.
	reply := ""
	if to.Project > 0 && to.ID > 0 && (m.Text == "绑定" || m.Text == "绑定状态") {
		args := []any{m.Channel, m.App, m.Tenant, m.User, to.Project, to.ID}
		if m.Text == "绑定" {
			_, err = tx.ExecContext(ctx, `INSERT INTO im_binding
 SELECT ?,?,?,?,project_id,id FROM participant WHERE project_id=? AND human_id=? AND enabled
 ON CONFLICT DO NOTHING`, args...)
			if err != nil {
				return "", err
			}
		}
		var name string
		err = tx.QueryRowContext(ctx, `SELECT p.name FROM im_binding b JOIN participant p
 ON p.project_id=b.project AND p.human_id=b.member
 WHERE b.channel=? AND b.app=? AND b.tenant=? AND b.account=? AND b.project=? AND b.member=? AND p.enabled`, args...).Scan(&name)
		if err == nil {
			reply = "已绑定 CoSolve 成员「" + name + "」。审批请到网页办理。"
		} else if err != sql.ErrNoRows {
			return "", err
		}
	}
	return reply, tx.Commit()
}
