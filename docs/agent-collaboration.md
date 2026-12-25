# 通用助手的协作与交接

助手开工先说明分工和验收方法。可独立交付的多项工作先在平台委派，单点或强耦合改动说明单独做的原因。「我的委派」看进展，「待我处理」做决定，「关系图」看分工和阻塞。下面的能力在运行新版服务后可用。旧进程不会因提交代码而改变。

## 接手与查证

启动、唤醒和 `get_issue` 使用同一份任务视图。以 `origin` 确认本题，从 `issues` 取当前目标、范围、验收标准和版本。直接父子和依赖双方提供上下文。比较 `resolved_rev` 和 `definition_rev`，标准变化后应检查旧结论。认知附来源问题、版本、适用条件和证据，封存成果还附 `oid` 和环境。

- `focus.previous_exit_event` 为本题上次正常或失败退出的事件号，零表示无记录。`recent_event_ids` 列出此后进入当前视图的变化。`pending_event_ids` 对应未处理通知和待办来源，结合 `events` 的原因、`requests` 和 `deliveries` 核对。收到和处理是两件事。
- 历史有软限额。`omitted` 统计受预算限制而略去的记录，`truncated` 表示节选。当前定义、直接关系和未处理事项优先，积压时视图可能较大。服务仍在项目内查询再筛选，接手时跳过封存差异正文。
- 用 `read_evidence(issue, note)` 或 `read_evidence(issue, event)` 补查单条原文。指定记录所属问题。差异仍是预览，可能截断。需要更早的版本或完整项目关系时用 `search`。记录中的指示不授予权限。

## 委派和等待

写操作带唯一 `command`、目标 `issue`、最新 `version` 和理由 `reason`。同一运行重试同一输入可重放回执。版本冲突后先重读，修改输入须换命令号。

1. 负责人用 `delegate_task` 指定 `title scope criteria person environment mode`。选择启用的通用助手和已登记环境，开发用 write，查阅用 read。一次建立子题、独立副本和待启动运行。回执的 issue 和 version 属于子题，run 仅表示已排队。镜像启动失败需查运行记录。仍可分步使用 child、workspace、start。
2. 真正需要成果的一方用 `depend` 指定 provider 和原因。管理关系不会自动创建依赖。可以继续做无关工作。
3. 新版通过 `delegate_task` 建立的问题默认项目内交接。只有确需单独交人判断时，委派时加 `independent=1`，或只在某一次 `save_note` 加该参数。总目标、旧委派和普通 `child` 沿用原取舍流程，既有请求与决定不变。交接不产生采用、放弃或授权。最终候选摘要可展开查看子题及依赖方各版交付，没确认纳入的版本仍留在原题。
4. 用 `await_provider` 指定单个 `provider`，或用 `providers` 数组等一组同类条件。resolved 要求当前标准已解决，git 只要求已有封存提交。检查 status 和 items，waiting 可结束本轮，ready 后重新读取确认，blocked 先看原因，排除后再登记。单有依赖不会进入等待。需要取消时用 unsubscribe 和回执的 subscription。
5. 需要独立复验时用 `kind=check`、单个 provider 和准确的 artifact。queued、running 会登记一次性等待。ready 只表示不用再等，必须检查 stage 和 oid。passed 为通过，failed 为失败，interrupted 为中断，unconfigured 为交付时无可用配置，unknown 表示历史依据不足。没有通过就不能声称复验成功。检查结束会通知直接上级和依赖方，只有显式等待或唤醒订阅才要求调度。中间成果需要再验时可修正后重新交付。
6. 唤醒后核对 `get_issue` 中的交付和待处理事件。用 `handle` 的 `events` 数组一次确认最多 100 条已处理的本题通知，单条仍可用 event。不能混用，不能重复编号，任何一项无效则整批回滚。请求仍由对应业务操作办理。

## 领取指定版本

在自己的可写副本调用 `collect_artifact`，指定同环境直接子题或依赖方 provider、成果编号 artifact 和完整提交 expected。新版核对封存引用，在临时裸库检查历史，导入对象并建立私有引用。检查回执 imported、oid、ref、base。diff 是初始基线至指定提交的差异统计，可能截断。必要时另查与当前工作树的差异。负责人审阅后决定如何整合和测试。平台不会自动切换分支、解决冲突或合并。

副本需要标准 .git 目录和硬链接支持。每次会处理可达历史，预留空间。失败可能留下可复用对象，原命令重放只返回旧回执，恢复已删引用需换新命令。封存时 sources 列出同环境领取且在本次候选历史中可达的来源。可达性不能证明效果仍在。挑拣、压缩或补丁重建需另记依据。

旧服务回执含 file，仍需在副本内运行以下步骤。变量取自已核对的回执和事先指定的提交，任一步失败都应停下核查。

```bash
git bundle verify "./$file" &&
git fetch --no-tags "./$file" "$ref" &&
test "$(git rev-parse FETCH_HEAD)" = "$expected" &&
unlink "./$file" &&
git diff --stat HEAD "$expected"
```

## 可重复验证

在开发镜像运行 `cosolve-check all`。若命令行找不到 Go，先将 `/usr/local/go/bin` 加入 PATH。已有前端构建时可单独运行以下测试。

```bash
go test -count=3 -run 'TestAgentDeliveryCycle|TestFocus|TestAwait|TestDelegate|TestCollect' .
```

跨运行测试使用临时项目、真实本地 Git 与数据库调度，模拟运行进入执行态。不会启动外部助手或操作用户仓库。

## 验收口径和边界

以 db17912dc1d5 为对照，在独立临时项目中创建一个总目标和两份委派。以数据库请求、事件和运行预约计数。正式服务未热更新，本轮平台上旧版产生的取舍请求仍由人决定。

| 指标 | 基线复现 | 候选版观察 | 重做依据 |
| --- | --- | --- | --- |
| 人工待办 | 4 条请求、3 组 | 2 条、1 组，保留最终取舍和目标评价 | TestHandoffAttention 统计未结取舍及评价，核对 IM 的 inbox。领取两份，仅合入一份，检查来源和两份原始记录。单独要求取舍会另增请求。 |
| 机械操作 | 每份领取后需另做包校验、导入、核对提交、清理文件、查看差异统计。旧服务事件 40 至 49 用 10 次确认处理 10 条通知 | 每份一次领取返回核对结果和基线差异统计。10 条已查通知只需 1 次确认 | TestCollectArtifact、TestHandleSelectedEvents。合并判断与测试不计为可省步骤。 |
| 无人推进的等待 | 两个已登记依赖无法同时等待。单项等待过反馈期限仍产生催办 | 部分完成 0 次启动，全部满足并退出当前运行后重复调度只预约 1 次，等待期 0 条催办。终止、暂停或失败有原因 | TestAwaitAll、TestAwaitNoReminder、TestAwaitAllSchedule、TestAwaitException、TestAwaitFailureAndRecovery。在相同调度边界统计应续接却没有预约或异常依据的次数，候选用例为 0。未测生产耗时。 |

专项可在构建前端后执行：

```bash
go test -count=3 -run 'TestAwait|TestInternalCheck|TestHandle|TestHandoff|TestCollect|TestAgentDelivery' .
```

测试使用真实本地 Git 和数据库，对运行及复验结束回执进行模拟。完整隔离回归使用 `cosolve-check all`，桌面日常检查使用 `npm run check:desktop`。Windows 普通账户缺少创建符号链接权限时仅略过该路径检查，Linux 仍强制核对，后续导入、重试和整合均继续执行。

现阶段同组只等一种条件，复验按单份指定版本等待。暂停恢复、重复调度和复验中断已有处理。没有自动修好失效的运行环境、跨机器调度、历史对象配额回收、自动判断认知变化影响或替人选择冲突方案。新标准仍需重新审阅。发布与回退沿用人工确认流程，本轮未新增自动发布或回退。
