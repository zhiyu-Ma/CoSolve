package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// A check is a read-only review of a sealed Git artifact. It never starts
// Codex, opens the author's checkout, or decides the adoption request.
var imageID = regexp.MustCompile("^sha256:[0-9a-f]{64}$")
var checkName = regexp.MustCompile("^cosolve-check-[0-9a-f]{24}$")

const pendingChecks = `select a.id,a.project_id,a.issue_id,
 json_extract(a.result,'$.job') job, json_extract(a.result,'$.artifact') artifact,
 json_extract(a.result,'$.oid') oid, json_extract(a.result,'$.image') image
 from activity a where a.kind='verify_result'
 and not exists(select 1 from activity f where f.reply_to_id=a.id and f.kind='verify_finished')`

func (a *App) reserveCheck(x *Action, post *func()) {
	require(x.run == 0, "只有负责取舍的人可以发起独立复验")
	c := x.c
	s := x.one(`select s.* from pending_request q join snapshot s on s.artifact=json_extract(q.details,'$.artifact')
    join note n on n.id=s.artifact and q.project_id=n.project_id and q.issue_id=n.issue_id
    where q.id=? and q.project_id=? and q.issue_id=? and q.recipient_id=? and q.kind='adoption'`,
		c.n("request"), x.p, x.id, x.me)
	require(s != nil && s.n("artifact") == c.n("artifact") && oidPattern.MatchString(s.s("oid")) && s.s("oid") == c.s("oid"), "请核对待审核的成果和提交号")
	env := s.n("environment")
	image := x.bound(x.p, env).CheckImage
	require(imageID.MatchString(image), "此目标未配置独立复验镜像")
	// One bounded offline build at a time on a single-host installation.
	require(!x.has(pendingChecks+" and a.id<>?", x.event), "已有独立复验正在运行，请稍后再试")
	a.startCheck(x, s, image, post)
}

func (a *App) startCheck(x *Action, s Row, image string, post *func()) {
	env := s.n("environment")
	name := "cosolve-check-" + token()[:24]
	x.res = Row{"artifact": s.n("artifact"), "oid": s.s("oid"), "image": image, "job": name, "stage": "running"}
	event := x.event
	oid := s.s("oid")
	*post = func() { go a.runCheck(event, env, oid, image, name) }
}

// Retain only a small tail of the in-container test output for the reviewer.
type checkTail []byte

func (t *checkTail) Write(p []byte) (int, error) {
	const limit = 4096
	n := len(p)
	if n >= limit {
		*t = append((*t)[:0], p[n-limit:]...)
	} else {
		if over := len(*t) + n - limit; over > 0 {
			*t = (*t)[over:]
		}
		*t = append(*t, p...)
	}
	return n, nil
}

func checkArgs(image, name string) []string {
	return []string{"run", "--rm", "--pull=never", "-i", "--name", name, "--label", "cosolve.run=" + name,
		"--network=none", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--memory=2g", "--cpus=2",
		"--pids-limit=256", "--workdir=/work", image, "timeout", "-k", "10s", "12m", "bash", "-ec",
		"exec 2>&1; tar --no-same-owner -xf -; git init -q -b check; git add -f .; exec cosolve-check all"}
}

func (a *App) offlineCheck(env int64, oid, image, name string, tail io.Writer) (string, string) {
	vault := a.vault(env)
	ref := "refs/results/" + oid
	if actual, err := rawGit(vault, "rev-parse", "--verify", ref+"^{commit}"); err != nil || actual != oid {
		return "interrupted", "封存的成果引用与本次提交不一致"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 13*time.Minute)
	defer cancel()
	archive := exec.CommandContext(ctx, "git", "-C", vault, "-c", "core.hooksPath="+os.DevNull, "archive", "--format=tar", oid)
	archive.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_NO_REPLACE_OBJECTS=1")
	stream, err := archive.StdoutPipe()
	if err != nil {
		return "interrupted", "无法准备源码归档"
	}
	defer stream.Close()
	if archive.Start() != nil {
		return "interrupted", "无法导出封存源码"
	}
	runner := exec.CommandContext(ctx, "docker", checkArgs(image, name)...)
	runner.Stdin = stream
	runner.Stdout = tail
	runner.WaitDelay = 5 * time.Second
	runErr := runner.Run()
	stream.Close()
	archiveErr := archive.Wait()
	if ctx.Err() != nil {
		return "interrupted", "复验超时，请检查开发镜像或测试耗时"
	}
	if runErr != nil {
		if ee, ok := runErr.(*exec.ExitError); ok {
			return checkExit(ee.ExitCode())
		}
		return "interrupted", "无法启动复验，请检查本机容器服务后重试"
	}
	if archiveErr != nil {
		return "interrupted", "源码导出未完成"
	}
	return "passed", "独立复验通过"
}

func checkExit(code int) (string, string) {
	switch code {
	case 124:
		return "interrupted", "测试超过 12 分钟，请核对测试耗时后重试"
	case -1, 125, 126, 127, 137:
		return "interrupted", "复验环境未完成检查，请核对容器服务、镜像和资源后重试"
	}
	return "failed", "构建或测试未通过，请查看复验记录并修订"
}

func (a *App) runCheck(event, env int64, oid, image, name string) {
	var tail checkTail
	var stage, reason string
	err := protect(func() { stage, reason = a.offlineCheck(env, oid, image, name, &tail) })
	if err != nil {
		stage, reason = "interrupted", err.Error()
	}
	if stage != "passed" {
		if !stopContainer(name) {
			reason += "。容器退出状态待运维核查"
		}
	}
	a.finishCheck(event, stage, reason, strings.TrimSpace(string(tail)))
}

func (a *App) finishCheck(event int64, stage, reason, tail string) {
	if err := protect(func() {
		a.tx(func(t Tx) {
			start := t.one(pendingChecks+" and a.id=?", event)
			if start == nil {
				return
			}
			note := fmt.Sprintf("成果 #%d · %s · %s", start.n("artifact"), start.s("oid")[:12], reason)
			id, _ := t.record(start.n("project_id"), 0, 0, 0, start.n("issue_id"), Row{"action": "verify_finished", "reason": note, "command": token()})
			t.exec("update activity set reply_to_id=? where id=?", event, id)
			t.finish(id, Row{"check": event, "stage": stage, "detail": reason, "artifact": start.n("artifact"), "oid": start.s("oid"), "image": start.s("image"), "log": tail})
			t.feedbackCheck(start, id)
		})
	}); err != nil {
		log.Print("verify: ", err)
	}
}

// Never replay a build on restart or infer success from a disappeared container.
func (a *App) recoverChecks() {
	var pending []Row
	a.tx(func(t Tx) { pending = t.all(pendingChecks) })
	for _, r := range pending {
		msg := "服务重启，结果未确认，请重新复验"
		if name := r.s("job"); !checkName.MatchString(name) || !stopContainer(name) {
			msg = "服务重启，未能核实旧复验容器退出，请先联系运维核查"
		}
		a.finishCheck(r.n("id"), "interrupted", msg, "")
	}
}
