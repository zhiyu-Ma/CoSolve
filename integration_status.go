package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Compare two exact commits without fetching into the public target. The
// private vault may not have seen the latest public merge, or vice versa.
func (a *App) compareCommits(ctx context.Context, d Target, s Row, head string) string {
	oid := s.s("oid")
	if !oidPattern.MatchString(head) || !oidPattern.MatchString(oid) {
		return "unavailable"
	}
	if head == oid {
		return "included"
	}
	env := []string{"GIT_ALTERNATE_OBJECT_DIRECTORIES=" + filepath.Join(a.vault(s.n("environment")), "objects"), "GIT_NO_LAZY_FETCH=1"}
	base, err := gitOutput(ctx, d.Repo, env, "merge-base", head, oid)
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok && e.ExitCode() == 1 {
			return "diverged"
		}
		return "unavailable"
	}
	switch base {
	case oid:
		return "included"
	case head:
		return "ready"
	}
	if oidPattern.MatchString(base) {
		return "diverged"
	}
	return "unavailable"
}

func (a *App) relation(d Target, s Row, head string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	return a.compareCommits(ctx, d, s, head)
}

type observedPair struct {
	target              Target
	head, oid, relation string
	checked             time.Time
}

// For a previously verified loose ref, compare its value on every poll.
// Never infer a new head from a file. Packed, symbolic or changing refs,
// and periodic rechecks, always go through Git.
func (a *App) unchangedRef(d Target, s Row) string {
	prior, ok := a.ancestry.Load(s.n("artifact"))
	if !ok {
		return ""
	}
	pair := prior.(observedPair)
	if pair.target != d || time.Since(pair.checked) > time.Minute {
		return ""
	}
	root, err := os.OpenRoot(d.Repo)
	if err != nil {
		return ""
	}
	defer root.Close()
	b, err := root.ReadFile(filepath.FromSlash(d.Branch))
	if err != nil || strings.TrimSpace(string(b)) != pair.head {
		return ""
	}
	return pair.head
}

// Receipt history remains immutable. Only undecided writes need live checks.
// One head per target and a shared deadline, outside both locks.
func (a *App) observeTargets(out Row, targets map[int64]Target) {
	if len(targets) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	heads := map[int64]string{}
	for _, s := range out["snapshots"].([]Row) {
		if s.s("relation") == "" {
			continue
		}
		env := s.n("environment")
		d, ok := targets[env]
		if !ok || ctx.Err() != nil {
			continue
		}
		head, seen := heads[env]
		if !seen {
			head = a.unchangedRef(d, s)
			seen = head != ""
			heads[env] = head
		}
		if !seen {
			v, err := gitOutput(ctx, d.Repo, []string{"GIT_NO_LAZY_FETCH=1"}, "rev-parse", "--is-bare-repository", "--verify", d.Branch+"^{commit}")
			fields := strings.Fields(v)
			if err == nil && len(fields) == 2 && fields[0] == "true" && oidPattern.MatchString(fields[1]) {
				head = fields[1]
			} else {
				log.Printf("target %d: branch unavailable (git=%v, deadline=%v)", env, err, ctx.Err())
			}
			heads[env] = head
		}
		if oidPattern.MatchString(head) {
			s["head"] = head
			// Always read the live ref. Only memoize ancestry of the two
			// exact objects. Never reuse this result in apply or delegation.
			id := s.n("artifact")
			if prior, ok := a.ancestry.Load(id); ok {
				pair := prior.(observedPair)
				if pair.target == d && pair.head == head && pair.oid == s.s("oid") && time.Since(pair.checked) < time.Minute {
					s["relation"] = pair.relation
					continue
				}
			}
			relation := a.compareCommits(ctx, d, s, head)
			s["relation"] = relation
			if relation != "unavailable" {
				a.ancestry.Store(id, observedPair{d, head, s.s("oid"), relation, time.Now()})
			} else {
				log.Printf("target %d: ancestry unavailable for result %d (deadline=%v)", env, id, ctx.Err())
			}
		}
	}
}

func (t Tx) integrationSource(p, parent, id int64) Row {
	s := t.one(`select s.* from snapshot s join selection z on z.artifact=s.artifact
 join request r on r.close_event_id=z.event and r.project_id=z.project_id
 where z.project_id=? and z.decision='adopt' and r.kind='adoption'
 and coalesce(r.to_issue_id,r.issue_id)=? and s.artifact=?
 and not exists(select 1 from apply_operation where artifact_id=s.artifact and stage!='failed')`, p, parent, id)
	require(s != nil, "请核对负责的问题、采用决定和写入记录")
	return s
}

func (a *App) checkIntegration(auth Identity, c Row) {
	var d Target
	var source Row
	a.tx(func(t Tx) {
		x := t.bind(auth, c.n("project"))
		if t.has("select 1 from activity where actor_id=? and run_id is ? and command_id=?", x.me, null(x.run), c.s("command")) {
			return
		}
		require(x.run == 0 && x.owns(c.n("issue")), "请由当前负责人安排整合")
		source = t.integrationSource(x.p, c.n("issue"), c.n("integration"))
		d = t.bound(x.p, source.n("environment"))
	})
	if source != nil {
		require(a.relation(d, source, d.head()) == "diverged", "目标已变化，请刷新后重新核对")
	}
}
