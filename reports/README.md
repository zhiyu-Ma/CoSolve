# CoSolve V1.0 · 本机验收记录

## e2d7a107a8a9 · 两轮自举已交付

**2026-12-23**　[当前报告](bootstrap/README.md) · [图文回顾](bootstrap/index.html) · [22 个开发项](bootstrap/开发清单.csv) · [31 项验收](bootstrap/验收清单.csv) · [发行校验值](bootstrap/SHA256SUMS)。

同一个通用 Codex 配置先完成审核页，再用该页核对第二轮目标速览。两轮都经项目负责人批准、正式快进、离线备份、原地址升级和下一份副本核对。自研 main、运行版和验收副本对应同一提交。真实计费样例使用 Windows 构建，Linux 发行包完成安装、故障、恢复和回退。可从[自研目标](http://127.0.0.1:8181/#2/1/4/0/0)继续开发。

## ea7bdb192c1d · 历史验收

**2026-12-23**　开发项 22/22，验收项 31/31。[该版报告](ea7bdb192c1d/README.md) 包含真实 Codex 修复自身前端、独立复验、两次隔离升级、计费样例交付与当时的版本回归。首次自身开发与正式取舍分开记录。

[开发清单](ea7bdb192c1d/开发清单.csv)　[验收清单](ea7bdb192c1d/验收清单.csv)　[发行物校验值](ea7bdb192c1d/SHA256SUMS)　[直接试用与配置](../docs/self-development.md)

## 5c78cf1f8870 · 历史验收

**构建 5c78cf1f8870，2026-12-23。** 源码提交为 5c78cf1f88705b1a611ea3c4c6405071ca8e1220。开发清单 22 项与验收清单 31 项均已填写，证据路径逐项检查存在。本报告包含本地执行结果，未推送远端，未触发托管 CI。程序、源码和证据分包提供。源码归档保留构建时的上轮清单，签收以本次证据包中的 CSV 和日志为准。

[当时的开发清单](5c78cf1f8870/开发清单.csv)　[当时的验收清单](5c78cf1f8870/验收清单.csv)　[校验值](5c78cf1f8870/SHA256SUMS)　[构建日志](5c78cf1f8870/build.log)

## 从重复计费到公共分支修复

[完整 Linux 验收日志](5c78cf1f8870/live.log) 来自解压的 Linux amd64 发行程序、全新临时裸仓库及真实 Codex CLI 0.180.0。测试用 Docker Desktop 29.10.2 运行 Linux 服务，容器内使用 Docker CLI 29.1.3 管理独立运行容器。仅受信任的服务端有 Docker 控制接口。测试脚本将 MCP 主机名改成测试服务的网桥地址。原始测试文件和验证器未修改。人的操作由自动化脚本通过 lead 与 reviewer 两个独立账号执行。

| 阶段 | 观察结果 |
|---|---|
| 初始 main | 90a6cb3ebd6772165ed0372b24d22879447c6a30，4 项测试中 2 项失败 |
| 运行 #1 | 事件 9 启动，10 报告复现，11 保存交接，12 提交成果，13 显式解决，14 退出 |
| 交接 | 事件 15、16 换为 reviewer，交接序号递增。新账号可读取复现依据、提交及差异，未读取旧会话 |
| 采用和授权 | 事件 17 采用成果 #2。无授权写入被拒。事件 18、19 申请与批准授权 #1。三个时点 main 均保持初始值 |
| 显式应用 | 事件 20 对应应用 #1，仅改 meter.py，main 快进到 fa669a96f8a71fb646df14f0e9758b471a6a5dbc |
| 分支复验 | 不指定提交号检查实际 main，原始 4 项全过。事件 22 才解决根问题 |

[独立 MCP 探针](5c78cf1f8870/probe.log) 留存服务端生成的随机值，退出后同一身份返回 401。推送能力关闭，采用退出后重查。初次 Windows 测试曾在主机低活动状态时超时。主机恢复后在新目录执行，未放宽原始测试超时。

## 验收与故障覆盖

- [Linux 应用测试](5c78cf1f8870/tests.log) 覆盖空库、未知库快照、命令幂等、事务回滚、成员隔离、状态复核、交接、订阅、下放、成果保留、非快进与目标前移。模型探针单独执行，普通测试显示 SKIP。[竞态检测](5c78cf1f8870/race.log) 使用 Go 1.27.5 Linux amd64 和 go test -race，独立编译后端测试时嵌入占位首页，实际网页由真实浏览器另测。
- [真实容器生命周期](5c78cf1f8870/engine.log) 使用实际 Docker 和确定性的协议测试端。两个内部评审函数并行查询不同条件，共用单一实例，无新增问题、负责人或授权。两次外部唤醒争用同一问题。分别在启动和停止期间杀掉服务，暂时断开测试进程的引擎连接，确认原占位保留且不能再开。故意指定不存在的配置挂载，首次启动失败后恢复原负责人并递增交接序号。真实模型动作另见交付样例。
- [实际进程中断](5c78cf1f8870/faults.log) 通过受控 Git 包装器在真实 update-ref 前后向发布程序发送 SIGKILL。写前中断保留 unknown 并阻止重试，写后中断按真实分支补记 applied。还覆盖换人后拒绝旧应用请求、跨问题无权编辑、MCP 与 Web 的认知读写权限对照、延迟投递和通知/唤醒差异。运行部分使用可控 CLI。末尾的期限与范围约束错误为预期拒绝。
- [备份、安装与回退](5c78cf1f8870/recovery.log) 在 Linux x86_64 上核对发行物校验值。旧程序 ee9b464 建库并提交 Git 对象，离线备份、校验 54 项。用发行包恢复至新目录，再用上版和配套快照回退。核查工作区、Git 成果、报告、两条待办及公共分支不变。
- [浏览器记录](5c78cf1f8870/browser.log) 使用同一源码和前端构建的 Windows 服务、Edge 和 Playwright，两账号独立会话。实际办理六类请求，停用后旧页面请求被拒。未进行全量动作组合穷举或大规模负载测试。

## 页面索引

[邀请](5c78cf1f8870/screens/01-invite.png) · [目标树](5c78cf1f8870/screens/02-tree.png) · [创建](5c78cf1f8870/screens/03-goal.png) · [进展](5c78cf1f8870/screens/04-feedback.png) · [采用](5c78cf1f8870/screens/05-adoption.png) · [授权](5c78cf1f8870/screens/06-grant.png) · [检索](5c78cf1f8870/screens/07-search.png) · [认知](5c78cf1f8870/screens/08-knowledge.png) · [订阅](5c78cf1f8870/screens/09-subscription.png) · [设置](5c78cf1f8870/screens/10-settings.png)

[空态](5c78cf1f8870/screens/00-empty.png) · [催问](5c78cf1f8870/screens/11-reminder.png) · [上层取舍](5c78cf1f8870/screens/12-escalation.png) · [评价](5c78cf1f8870/screens/13-evaluation.png) · [错误](5c78cf1f8870/screens/14-error.png) · [窄屏](5c78cf1f8870/screens/mobile.png)

## 使用限制与复验

只在受信任环境使用专用测试身份。Codex 的原生凭据文件以只读方式挂载，容器内代码仍可能读取。不要用个人生产凭据处理不可信仓库。Git 成果导入支持 SHA-1 格式的受控本机裸仓库。待核查的写入不自动重试，没有强制解锁页面。外部报告链接的目标文件需另行备份。

执行说明见 [快速开始](../README.md) 和 [运维手册](../docs/operations.md)。Linux 隔离机可用 python3 integration/faults.py /absolute/path/collab 运行故障测试。使用 integration/engine.py 时配置 Docker 可访问的 MCP_HOST 并准备 node:24-bookworm。integration/restore.py 接受当前和上一版可执行文件的绝对路径。Windows 本机未装 Make，构建命令分步执行。证据提交中调整了 CI 截图输出目录，避免覆盖已提交的验收截图。
