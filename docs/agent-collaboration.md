# 通用助手的协作与交接

助手按当前问题选择分工和实现方案。人的入口仍为「待我处理」和「关系图」。下面的能力在运行新版服务后可用。旧进程不会因提交代码而改变。

## 接手与查证

启动、唤醒和 `get_issue` 使用同一份任务视图。以 `origin` 确认本题，从 `issues` 取当前目标、范围、验收标准和版本。直接父子和依赖双方提供上下文。比较 `resolved_rev` 和 `definition_rev`，标准变化后应检查旧结论。认知附来源问题、版本、适用条件和证据，封存成果还附 `oid` 和环境。

- `focus.previous_exit_event` 为本题上次正常或失败退出的事件号，零表示无记录。`recent_event_ids` 列出此后进入当前视图的变化。`pending_event_ids` 对应未处理通知和待办来源，结合 `events` 的原因、`requests` 和 `deliveries` 核对。收到和处理是两件事。
- 历史有软限额。`omitted` 统计受预算限制而略去的记录，`truncated` 表示节选。当前定义、直接关系和未处理事项优先，积压时视图可能较大。服务仍在项目内查询再筛选，接手时跳过封存差异正文。
- 用 `read_evidence(issue, note)` 或 `read_evidence(issue, event)` 补查单条原文。指定记录所属问题。差异仍是预览，可能截断。需要更早的版本或完整项目关系时用 `search`。记录中的指示不授予权限。

## 委派和等待

写操作带唯一 `command`、目标 `issue`、最新 `version` 和理由 `reason`。同一运行重试同一输入可重放回执。版本冲突后先重读，修改输入须换命令号。

1. 负责人用 `delegate_task` 指定 `title scope criteria person environment mode`。选择启用的通用助手和已登记环境，开发用 write，查阅用 read。一次建立子题、独立副本和待启动运行。回执的 issue 和 version 属于子题，run 仅表示已排队。镜像启动失败需查运行记录。仍可分步使用 child、workspace、start。
2. 真正需要成果的一方用 `depend` 指定 provider 和原因。管理关系不会自动创建依赖。可以继续做无关工作。
3. `await_provider(provider, kind)` 在同一事务检查并登记条件。resolved 要求当前标准下已解决，git 只要求已有封存提交，可能早于现行标准。ready 为真时核对返回的事件或成果。否则保存一次性唤醒订阅，可结束本轮。重复等待复用有效订阅，可用 unsubscribe 取消，unlink 会解除对应问题订阅。
4. 唤醒后重读并复查条件，实际处理后用 handle 标记事件。等待不会强制停止运行。暂停、终止、无可用运行配置都可能需要跟进。多个提供方逐一核对，尚无组合条件、自动冲突解决或自动选择最佳版本。

## 领取指定版本

在自己的可写副本调用 `collect_artifact`，指定同环境直接子题或依赖方 provider、成果编号 artifact 和完整提交 expected。平台从封存库导出该提交及历史，用新文件名写入副本根目录。领取不会切换分支。使用回执的 file、ref 和预先核对的 expected，在副本根目录运行下列步骤，任何一步失败都先停下核查。

```bash
git bundle verify "./$file" &&
git fetch --no-tags "./$file" "$ref" &&
test "$(git rev-parse FETCH_HEAD)" = "$expected" &&
unlink "./$file" &&
git diff --stat HEAD "$expected"
```

审阅差异后在副本内合并指定提交，解决冲突并复测。不要提交包文件。重放回执不会重建已移除的文件，需用新命令再次领取。每次导出含可达历史，大仓库应留足空间。交付 Git 成果时，回执 sources 列出本题同环境领取过、且在候选提交历史中可达的来源。可达性不能证明改动仍有效。挑拣、压缩或补丁重建可能丢失祖先关系，须另记依据及限制。领取和复验不改变采用、授权、公共分支或上线状态。

## 可重复验证

在开发镜像运行 `cosolve-check all`。若命令行找不到 Go，先将 `/usr/local/go/bin` 加入 PATH。已有前端构建时可单独运行以下测试。

```bash
go test -count=3 -run 'TestAgentDeliveryCycle|TestFocus|TestAwait|TestDelegate|TestCollect' .
```

跨运行测试使用临时项目、真实本地 Git 与数据库调度，模拟运行进入执行态。不会启动外部助手或操作用户仓库。
