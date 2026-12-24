package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gofrs/flock"
	"log"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"sync"
	"time"
)

//go:embed reference/项目协同_数据模型.sql
var baseline string

//go:embed migration.sql
var migration string

type Row map[string]any

func (r Row) s(k string) string {
	if r[k] == nil {
		return ""
	}
	return fmt.Sprint(r[k])
}
func (r Row) n(k string) int64 {
	switch v := r[k].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		if float64(int64(v)) == v {
			return int64(v)
		}
	}
	return 0
}
func jsonText(v any) string { b, e := json.Marshal(v); check(e); return string(b) }
func token() string {
	b := make([]byte, 32)
	_, e := rand.Read(b)
	check(e)
	return hex.EncodeToString(b)
}
func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func now() int64             { return time.Now().Unix() }

type invalid string

func require(ok bool, msg string) {
	if !ok {
		panic(invalid(msg))
	}
}
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func protect(fn func()) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if m, ok := v.(invalid); ok {
				err = errors.New(string(m))
			} else {
				log.Printf("internal error: %v", v)
				err = errors.New("操作失败，请检查参数、关联对象或服务日志")
			}
		}
	}()
	fn()
	return
}

type App struct {
	channels *channelHub
	db       *sql.DB
	dir      string
	lock     *flock.Flock
	gate     sync.Mutex
	workers  sync.Map
	signals  sync.Map // ephemeral protocol activity keyed by run id
	ancestry sync.Map // latest confirmed comparison per immutable snapshot, for display only
}

func open(dir string) *App {
	dir, e := filepath.Abs(dir)
	check(e)
	check(os.MkdirAll(dir, 0700))
	lock := flock.New(filepath.Join(dir, "service.lock"))
	ok, e := lock.TryLock()
	check(e)
	require(ok, "数据目录已被占用")
	path := filepath.Join(dir, "collab.db")
	db, e := sql.Open("sqlite", filepath.ToSlash(path)+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	check(e)
	db.SetMaxOpenConns(1)
	a := &App{db: db, dir: dir, lock: lock}
	ready := false
	defer func() {
		if !ready {
			a.close()
		}
	}()
	var v, count int
	check(db.QueryRow("pragma user_version").Scan(&v))
	check(db.QueryRow("select count(*) from sqlite_master where name not like 'sqlite_%'").Scan(&count))
	if v == 0 && count == 0 {
		_, e = db.Exec(baseline)
		check(e)
		v = 2
	}
	if v != 2 && v != 3 {
		backup := path + ".unknown-" + token()[:8]
		_, e = db.Exec("VACUUM INTO ?", backup)
		check(e)
		panic(invalid(fmt.Sprintf("数据库版本 %d 未知，保留原库，快照 %s", v, backup)))
	}
	if v == 2 {
		_, e = db.Exec(migration)
		check(e)
	}
	_, e = db.Exec("pragma journal_mode=WAL")
	check(e)
	_, e = db.Exec(singleWriteSchema)
	check(e)
	ready = true
	return a
}
func (a *App) close() {
	if a.channels != nil {
		a.channels.stop()
	}
	a.db.Close()
	a.lock.Unlock()
}

type Tx struct{ *sql.Tx }

// Database failures and explicit business rejections unwind the entire command.
func (a *App) tx(fn func(Tx)) {
	tx, e := a.db.Begin()
	check(e)
	defer tx.Rollback()
	fn(Tx{tx})
	check(tx.Commit())
}
func (t Tx) exec(q string, args ...any) int64 {
	r, e := t.Exec(q, args...)
	check(e)
	n, e := r.LastInsertId()
	check(e)
	return n
}
func (t Tx) all(q string, args ...any) []Row {
	rows, e := t.Query(q, args...)
	check(e)
	defer rows.Close()
	cols, e := rows.Columns()
	check(e)
	out := []Row{}
	for rows.Next() {
		r := Row{}
		vals := make([]any, len(cols))
		for i := range vals {
			vals[i] = new(any)
		}
		check(rows.Scan(vals...))
		for i, k := range cols {
			r[k] = *vals[i].(*any)
		}
		out = append(out, r)
	}
	check(rows.Err())
	return out
}
func (t Tx) one(q string, args ...any) Row {
	rows := t.all(q, args...)
	if len(rows) > 0 {
		return rows[0]
	}
	return nil
}
func (t Tx) has(q string, args ...any) bool { return t.one(q, args...) != nil }
func null(i int64) any {
	if i == 0 {
		return nil
	}
	return i
}
func (t Tx) record(p, actor, run, origin, issue int64, c Row) (int64, Row) {
	key := c.s("command")
	require(key != "" && len(key) <= 160, "需要有效的命令编号")
	input := jsonText(c)
	old := t.one("select id,input_ref,result from activity where project_id=? and actor_id is ? and run_id is ? and command_id=?", p, null(actor), null(run), key)
	if old != nil {
		require(old.s("input_ref") == input, "命令编号已被其他输入使用")
		var res Row
		check(json.Unmarshal([]byte(old.s("result")), &res))
		return old.n("id"), res
	}
	id := t.exec("insert into activity(project_id,actor_id,run_id,origin_issue_id,issue_id,kind,command_id,input_ref,reason,created_at) values(?,?,?,?,?,?,?,?,?,unixepoch())", p, null(actor), null(run), null(origin), null(issue), c.s("action"), key, input, c.s("reason"))
	return id, nil
}
func (t Tx) finish(event int64, result Row) Row {
	result["event"] = event
	t.exec("update activity set result=? where id=?", jsonText(result), event)
	t.exec("insert into outbox select id,project_id from activity where id=?", event)
	return result
}
