# CoSolve V1.0 候选版验收记录

被测源码为 93b5b3c16c75131ea67dd952b1e9cbf849e41d26。Windows 端与 Linux 端共用该提交和相同前端产物。后续提交 1e7b10f 只扩展验收脚本。运行包和源码包的 SHA-256 见 [校验清单](SHA256SUMS)。两份 CSV 及新增的实测脚本随证据包提供，覆盖源码包中的排程初稿。

**判定为候选版。** 31 项中 26 项通过，5 项部分验证。项目启动时没有平台实现。已沿 W01 至 W22 完成工程集成、构建及候选版验收。开发清单把待复验的工作单独标出，checks/progress.py 按所有上游均完成才计数，因此会在 W07 处阻断后续里程碑的签收计数。没有向远端推送或触发托管 CI。

## 公共分支实测

[Linux 发行程序验收日志](linux-live.log) 使用临时 bare 仓库和随包保留的原始测试。Docker 内运行解压的 Linux amd64 服务，单独容器运行 Codex CLI 0.180.0。验收脚本只将 MCP 主机名替换为测试服务的容器网桥地址。Docker 控制接口仅供受信任的服务端使用。真实模型通过 MCP 写入平台。人的操作由脚本以 lead 和 reviewer 两个独立测试账号执行。

| 阶段 | 观察结果 |
|---|---|
| 初始 main | 3030b46d9a235bbdef0d3f0ed67f35e2e6d74110，4 项中 2 项失败 |
| 运行 #1 | 事件 9 启动，10 报告复现，11 保存交接，12 提交成果，13 显式解决，14 退出 |
| 交接 | 事件 15、16 更换为 reviewer，交接序号递增，完整证据与代码差异仍在 |
| 采用与授权 | 事件 17 采用成果 #2，无授权应用被拒。事件 18、19 申请及批准授权 #1，main 始终是旧提交 |
| 显式应用 | 事件 20，对应应用 #1，仅改 meter.py，main 快进到 ca837325e09ecb02d6b510805d7ad50867073a89 |
| 公共分支复验 | 不指定提交号重新执行原始测试，4 项全过。事件 22 才解决根问题 |

[Windows 主机复验](release-live.log) 使用另一全新仓库，独立完成相同闭环。两个仓库的提交号不同。[最小工具探针](probe-rc.log) 记录服务端随机值与退出后 401。推送能力为关闭，采用退出后重查。第一次测试曾因主机进入低活动状态导致 Python 子进程超时。主机唤醒并恢复 Docker 后从新建目录重新执行，未修改原始 fixture。

## 检查索引

| 证据 | 内容 |
|---|---|
| [构建日志](package.log) | 干净本地克隆、Vue 类型检查、内嵌资源、Linux 发布产物与校验值。Windows 本机未安装 Make，按构建脚本分步执行 |
| [Linux 测试](linux-tests.log) | 同提交交叉编译 Go 测试，在 Linux 容器中执行。真实探针独立运行，普通测试中显示 SKIP |
| [故障测试](wakes.log) | 实际发布程序、真实 Git 引用更新前后 SIGKILL，启动和停止中杀服务、订阅、交接、授权范围及过期处理。运行框架使用可控 CLI 替身。末尾两次约束错误是越权输入被拒的预期结果 |
| [安装与回退](recovery.log) | Linux x86_64 中核对三份校验值，旧版 ee9b464 建数据，离线备份及校验 54 项，解压新发行程序恢复到空目录，再用旧版和配套快照回退。核对工作区、Git 成果、报告、两条待办及未变化的公共引用 |
| [浏览器测试](extended-browser.log) | 本机 Edge、Playwright、两个隔离会话、成员停用和撤权。交互包含六类请求和 390 像素窄屏 |

十页对应 [邀请](screens/01-invite.png)、[目标树](screens/02-tree.png)、[创建](screens/03-goal.png)、[进展](screens/04-feedback.png)、[采用](screens/05-adoption.png)、[授权](screens/06-grant.png)、[检索](screens/07-search.png)、[认知](screens/08-knowledge.png)、[订阅](screens/09-subscription.png)、[设置](screens/10-settings.png)。另有 [空态](screens/00-empty.png)、[催问](screens/11-reminder.png)、[上层取舍](screens/12-escalation.png)、[评价](screens/13-evaluation.png)、[错误](screens/14-error.png) 和 [窄屏](screens/mobile.png)。

## 签收缺口

- A03 检查了记录协助前后的参与者、负责人及授权。仍需由外部框架实际并行调用多个内部助手，并保留前后清单。
- B05 已覆盖运行中拒绝换人、确认退出后交接、旧身份失效。尚未覆盖更换配置后新实例启动失败时的原分配恢复。分配与启动目前分开提交，新配置提交后启动失败需人工重新分配。
- B09 真实服务在启动中和停止中被杀后保留了占位。CLI 是可控替身。仍需让并发唤醒在真实 Docker 生命周期边界争用并复核容器清单。
- B14 已实测非快进、目标前移及指定授权被撤销。还需单独留存换负责人后以旧页面发起同一应用的前后值和拒绝记录。
- B16 六类待办均已通过浏览器办理，核心 MCP 调用可追溯。未逐一对照所有管理动作的工具参数、过期页面和失败提示。

本候选版供受信任团队在隔离环境试用。使用专用测试身份。Codex 原生凭据挂载到运行容器，即使只读也可能被容器内程序读取。不要处理不可信代码。工作区只支持本地 Git，成果导入按 SHA-1 对象格式。对无法确认的应用保留人工核查，没有自动重写或界面解锁。全项目快照与轮询适合小规模试用，未做大规模容量测试。外部证据链接指向的文件需另行备份。

复跑命令见项目 README。附加故障脚本在装有 Python、Git 的一次性 Linux 环境使用 `python3 integration/faults.py /absolute/path/collab`。回退脚本使用 `python3 integration/restore.py /absolute/path/collab /absolute/path/previous`。备份工具只接受未使用的新目录。
