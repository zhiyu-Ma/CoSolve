"""Check the supplied v0.2 SQL in memory. No application services required."""
from pathlib import Path
import sqlite3

db = sqlite3.connect(":memory:")
db.executescript((Path(__file__).resolve().parents[1]/"reference"/"项目协同_数据模型.sql").read_text(encoding="utf-8"))
def require(test, detail):
    if not test:
        raise SystemExit("FAIL " + detail)

for kind, count in (("table",15),("view",5),("trigger",17)):
    actual = db.execute("SELECT count(*) FROM sqlite_master WHERE type=? AND name NOT LIKE 'sqlite_%'",(kind,)).fetchone()[0]
    require(actual==count, kind)
require(db.execute("PRAGMA user_version").fetchone()==(2,), "user_version")
require(db.execute("PRAGMA foreign_keys").fetchone()==(1,), "foreign_keys")
require(not db.execute("PRAGMA foreign_key_check").fetchall(), "foreign_key_check")
require(db.execute("PRAGMA integrity_check").fetchall()==[("ok",)], "integrity_check")
db.execute("BEGIN")
db.execute("INSERT INTO project VALUES(1,'Example',3600,1)")
db.execute("INSERT INTO participant(id,project_id,kind,ref,name) VALUES(1,1,'human','local:1','Test')")
db.execute("INSERT INTO issue(id,project_id,decision_person_id,owner_id,created_at) VALUES(1,1,1,1,0)")
db.execute("INSERT INTO issue_revision VALUES(1,1,1,'Latency','Example','800ms',1,'Create',0)")
db.commit()
db.execute("UPDATE issue SET state='resolved',resolved_rev=1,version=version+1 WHERE id=1")
db.execute("INSERT INTO issue_revision VALUES(1,1,2,'Latency','Example','600ms',1,'Change',1)")
db.execute("UPDATE issue SET definition_rev=2,version=version+1 WHERE id=1")
require(db.execute("SELECT resolved_rev,definition_rev FROM resolution_review").fetchall()==[(1,2)], "review")
db.execute("UPDATE issue SET resolved_rev=definition_rev,version=version+1 WHERE id=1")
require(not db.execute("SELECT * FROM resolution_review").fetchall(), "confirm")
db.commit()
db.close()
print("PASS  SQLite baseline v2 · 15 tables · 5 views · 17 triggers · review query")
