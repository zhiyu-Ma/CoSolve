# 自身开发与关系图实测

2026 年 12 月 23 日。本机 Windows 试用服务和 Linux amd64 发行物使用源码提交 `ea7bdb192c1dc7af6fa1a247501edf0f0697174f`。原签收基线和历史证据保留在 [报告索引](../README.md)。新一轮在 ea7bdb192c1d 上重新执行 31 项验收对应的检查。两次升级演练在隔离 Linux 容器中执行，正式自研仓库没有发生应用。

## 一项真实开发任务

| 步骤 | 实际结果 | 证据 |
| --- | --- | --- |
| 发现问题 | 在管理树和依赖网浏览器回归中，成员失去项目权限后进入另一项目，原项目的错误提示仍截获手机详情按钮的点击。 | [修复前日志](before-graphs.log) |
| 委派 | 由本机网页从问题 #4 委派 #5，平台分配独立可写副本并启动真实 Codex 运行 #2。工作区基线 `f0496629911fcde1db5e1969d574ff9df593903c`。 | [委派表单](screens/start-dev-form.png) · [启动回执](screens/start-dev-run.png) · [基线快速检查](baseline-quick.log) |
| 修复 | Codex 通过 MCP 报告原始回归失败，修复项目切换的提示与迟到响应，再运行全量测试并保存概览、测试记录与 Git 成果 #6。结果提交 `a5980e57606fb8f0c21217d8e9736fac9ad5a782`，只修改 `web/App.vue` 和 `integration/graphs.mjs`。 | [运行、记录和事件节选](real-flow.json) |
| 复验 | 仅从封存的 Git 提交导出文件，断网运行构建、5 项图测试、SQLite、Go 与双账号浏览器，验证撤权仍返回 409，切换到新项目后手机详情可点。 | [独立日志](codex-result.log) · [手机](screens/23-mobile.png) |
| 网页审核 | 在 6cb4461e02a1 通过真实按钮启动一次复验并刷新。结果通过。切换到 ea7bdb192c1d 后确认仍可查看结果和日志，待办 #2 保持打开，无采用、授权或写入。 | [复验中](screens/review-running.png) · [完成](screens/review-passed.png) · [手机](screens/review-mobile.png) · [首次](review.log) · [升级后](review-after.log) |
| 验证可继续开发 | 使用真实封存提交、临时账号与临时裸仓库。旧版采用和授权后仍为 f0496629911f，显式应用后为 a5980e57606f。重新检出并构建，用原测试数据启动，确认历史可读，新副本 HEAD 为 a5980e57606f，工作树干净、无远端。 | [首次升级](upgrade.log) |

本地预览分支的 d2178ff 与封存成果的 Git 树一致。随后增加了审核页复验、断线回归、权限切换保护、Git 维护等待改进和自研运维指南。试用服务已加载这些功能。运行版本和被管理的源码分支各自独立，后者仍待人工选择。

## 后续改动怎样接上

发行目录的 `next/after-a5980e57606f.patch` 仅包含上述后续改动。已在另一个临时副本用 `git apply --index --check` 和 `git apply --index` 验证。以 a5980e57606f 为父提交创建的测试提交为 `76acefba22eb94fc5c496ba9d643f2afd4c38770`。它的文件树与发行源码 ea7bdb192c1d 完全一致，历史不同。再次从 a5980e57606f 采用、授权、应用这份后续提交，重建后的服务成功创建下一份独立副本。参见 [文件树和补丁校验](tree-match.log) 与 [第二次升级记录](second-upgrade.log)。

如果项目负责人后续选择这两批变更，先正常审核并应用成果 #6。再为后续改动建立独立工作区，确认基线为 a5980e57606f 后在该副本核对补丁、提交并复验，按相同流程交由上层确认。此处没有把后续改动混进 Codex 的原始成果，也没有改写既有副本。

## 同一发行构建的交付检查

[构建与环境](build.log) 记录了源提交、Git 树、开发镜像、CLI 版本及本机健康检查。两张清单逐项关联本次证据。应用源码包中的清单是构建时的历史快照，更新版随同名证据包交付。

| 项目 | 实测结果 | 记录 |
| --- | --- | --- |
| 干净安装 | 校验运行包、源码包和程序，Linux 非特权账号解包、初始化、登录、加载关系图资源并建立依赖。 | [校验值](SHA256SUMS) · [安装](install.log) |
| 源码回归 | 从 ea7bdb192c1d 的 Git 归档断网安装缓存依赖、构建前端，运行关系图、SQLite、Go、双账号浏览器。另在 Linux 运行 Go 竞态测试和 vet，在 Windows 运行原生 Go 测试。 | [完整复验](verification.log) · [竞态与 vet](race-vet.log) · [Windows](native.log) |
| Codex | 通过真实只读 MCP 探针，运行退出后再次访问返回 401。在独立样例中真实修改代码、报告、交接、换人复核、采用与应用，公共分支通过 4 项原始测试。 | [探针](probe.log) · [完整交付](live.log) |
| 运行与故障 | 实际 Docker 和受控协议端执行同时唤醒、两种中断和分配补偿。补充测试使用受控 Docker 命令，真实中止服务，核查中断、重复请求、未完成时禁止备份、失败重试和取舍不变。 | [引擎](engine.log) · [故障](faults.log) |
| 备份与回退 | 从 f9f566f3ce6b 的测试数据备份并校验 54 项，恢复到 ea7bdb192c1d 后验证记录与 Git 对象，再用原版和配套快照回退。公共分支未受恢复影响。 | [恢复与故障验收](recovery.log) |
| 人工操作页 | Windows Edge 双账号会话办理六类待办。390 像素移动视口可用，旧权限错误保留在原项目。断线时复用子问题和工作区。CI 的委派测试拦截最后的模型启动请求，真实委派另见上文。 | [浏览器](browser.log) · [页面截图目录](screens/) |

### 计费样例

- 解压的 Linux 程序在临时仓库 `8f0d569faa0f7a0809329b483393b4012afdd087` 重现 4 测 2 败。事件 9 至 14 记录真实 Codex 的运行、复现、概览、提交和解决。
- 事件 15、16 由另一账号接受负责，取回此前的证据与成果。事件 17 采用版本。无授权的请求被拒绝。事件 18、19 申请并批准授权，分支仍在初始提交。
- 事件 20 显式应用至 `ef57a4dc33d8532fd6781e933bbe282206170233`，只改 meter.py。按实际公共分支执行未修改的样例验证器，4 测全过。事件 22 解决根问题。

## 关系图与页面

[自研目标](screens/review-goal.png) · [实际管理树](screens/review-tree.png) · [实际依赖网](screens/review-net.png) · [多目标管理树](screens/19-tree.png) · [跨目标依赖网](screens/20-dependencies.png) · [依赖原因](screens/21-edge.png) · [叠加依赖](screens/22-overlay.png) · [手机详情](screens/23-mobile.png) · [只读示例](screens/24-example.png) · [手机委派](screens/25-delegate.png)

[邀请](screens/01-invite.png) · [问题树](screens/02-tree.png) · [新目标](screens/03-goal.png) · [反馈](screens/04-feedback.png) · [取舍](screens/05-adoption.png) · [授权](screens/06-grant.png) · [检索](screens/07-search.png) · [证据](screens/08-knowledge.png) · [订阅](screens/09-subscription.png) · [项目设置](screens/10-settings.png) · [提醒](screens/11-reminder.png) · [上报](screens/12-escalation.png) · [评价](screens/13-evaluation.png) · [错误](screens/14-error.png) · [审核差异](screens/15-review.png) · [应用前](screens/16-apply.png) · [等待进度](screens/17-writing.png) · [应用回执](screens/18-applied.png)

## 复现条件与限制

- Linux amd64 容器运行在 Docker Desktop 上，执行命令见 [自身开发指南](../../docs/self-development.md) 和 [运维手册](../../docs/operations.md)。测试服务使用容器间可达的 MCP 主机地址。只有受信任的服务端验收容器能控制 Docker。开发副本和独立复验容器没有该接口。探针省略随机值和短期实例名，真实交付日志中的主机临时目录已替换。
- 真实模型用于自身修复、计费交付和探针。验收程序通过临时账号模拟人类操作。引擎可重复故障使用确定性协议端，未把故障替身当作真实模型。托管 CI 已配置，本轮为本地实测，没有推送。
- Windows 本机部分 Git 子进程启动仍可能延迟。原生测试约 108 秒。浏览器测试在临时目录清理遇到占用后增加重试和阶段记录，最终通过。不会重发有歧义的应用命令。
- 发行物按 ea7bdb192c1d 构建。6f4845c 只补充中断回归用例，单独对同一解包程序验证。证据清单在构建后生成，见 [开发清单](../../开发清单.csv) 和 [验收清单](../../验收清单.csv)。未变更 reference 或随包样例测试。
