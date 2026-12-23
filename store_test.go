package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestB01B03(t *testing.T) {
	d := t.TempDir()
	a := open(d)
	a.close()
	a = open(d)
	c := Row{"command": "abc", "action": "project"}
	save := func(fail bool) {
		a.tx(func(tx Tx) {
			tx.exec("insert or ignore into project values(1,'测试',3600,1)")
			tx.exec("insert or ignore into participant(id,project_id,kind,ref,name) values(1,1,'human','a','a')")
			id, old := tx.record(1, 1, 0, 0, 0, c)
			if old != nil {
				require(old.n("id") == 1, "结果错误")
				return
			}
			tx.finish(id, Row{"id": 1})
			require(!fail, "模拟中断")
		})
	}
	if protect(func() { save(true) }) == nil {
		t.Fatal("rollback")
	}
	a.tx(func(tx Tx) {
		for _, table := range []string{"project", "activity", "outbox"} {
			if tx.has("select * from " + table) {
				t.Fatal(table)
			}
		}
	})
	save(false)
	save(false)
	c["reason"] = "更改"
	if protect(func() { save(false) }) == nil {
		t.Fatal("input")
	}
	a.tx(func(tx Tx) {
		require(tx.one("select count(*) n from activity").n("n") == 1, "重复")
		tx.exec("pragma user_version=88")
	})
	a.close()
	err := protect(func() { open(d) })
	if err == nil || !strings.Contains(err.Error(), "88") {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(d, "*.unknown-*"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	if _, err := os.Stat(filepath.Join(d, "collab.db")); err != nil {
		t.Fatal(err)
	}
	t.Log("empty → v2 → v3, reopen, rollback, replay, changed input rejected, v88 stopped with snapshot")
}
