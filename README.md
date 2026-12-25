# CoSolve · 项目协同 V1.0 候选版

一台 Linux amd64 主机提供浏览器多人协作。Go 程序内嵌 Vue 页面和 SQLite 驱动。人可以独立使用。外部 Agent、Git 发布目标均为可选配置。验收情况见源码中的两份 CSV 与 reports 目录。

网页保留「待我处理」和「关系图」两个入口。新目标可先[预览分工、确认依赖再委派](docs/self-development.md#从一句目标到验收)。待办先展示功能影响和限制，核对授权范围后仍需分别确认授权与写入。

## 在新目录首次启动

需要 Git、Python 3.10+ 和本机磁盘。下例在发行包解压目录执行，使用普通服务账号。发布文件用同目录的 SHA256SUMS 核对。在独立目录保存数据，升级不覆盖它。

```bash
umask 077
export DATA="$HOME/cosolve-data"
read -rs -p '初始密码（10 至 72 字节） ' pass
printf '%s\n' "$pass" | ./collab -data "$DATA" -user lead
unset pass
./collab -data "$DATA" -listen 127.0.0.1:8181
```

访问 [本机页面](http://127.0.0.1:8181)，用 lead 登录。健康检查为 `curl -f http://127.0.0.1:8181/health`。其他机器可经 SSH 转发或 HTTPS 反向代理访问。反向代理时透传 Host，启用 `-secure-cookie`。未配置 TLS 时保持回环监听。

1. 打开项目菜单，点击「新建项目」。创建人在本项目具有全部管理权限。在空项目或「关系图」的管理树里点「新建目标」，填写标题与解决标准，选择人工决策人和负责人。
2. 其他本机账号也通过上述 `-user` 命令建立，需要先停止同一数据目录的服务。在「项目设置」用账号名添加成员，按需授予管理操作。
3. 「待我处理」只显示当前项目中需要你回应的事。收到邀请后在这里接手，原问题的解决标准调整后也在这里复核。日常进展可以从「关系图」进入具体问题查看。
4. 在「关系图」底部沿时间查看项目变化，选中一条变化可定位到对应任务。点「查找依据」可搜索项目记录。写概览时，先用一小段话说清谁受影响、发生了什么、还受哪些条件限制。把验证过程和依据另存为明细。搜索可以找回旧说法和原文。
5. 生产部署前请阅读 [运维手册](docs/operations.md)，特别是隔离、备份和恢复限制。

可选接入见[飞书机器人绑定](docs/feishu.md)。

## 在一张关系图里看分工和阻塞

打开「关系图」，选中问题就能看见上下级和直接依赖。没有依赖时仍保留整棵管理树。新项目可以用「查看示例」体验跨目标协作，示例只读。

- **谁负责**　实线从上层指向子问题。按标题、负责人、状态或编号筛选时保留上层路径。点节点边缘的加减号可以展开或收起分支。
- **谁需要谁**　虚线从需要成果的一方指向提供方。点虚线查看原因，从侧栏定位对端。打开「全部依赖」可以在同一张图上查其他问题之间的联系。
- **哪里卡住**　橙色虚线和「阻塞」标识表示需要方负责人明确报告遇到了阻塞。提供方还在推进时，普通依赖也可以继续并行。要求变了但旧结论尚未复核时，请先核对当前要求。
- **报告或恢复**　双方都在推进时，需要方负责人可以在对应依赖上点「报告阻塞」，只填写原因。能继续工作时点「更新进展」，保留这条依赖。每个问题以最后一份有效进展为准，一次突出一个当前阻塞。确认后会重新计算下次反馈时间，并办结该问题的待反馈提醒。
- **建立依赖**时，先选择自己负责的问题，再选择提供方，核对箭头方向并写明原因。依赖不改变管理权限。解除会移除附属订阅，保留历史记录。
- **操作画布**时，拖动平移，滚轮或双指缩放。键盘聚焦画布后可以用方向键平移、加减键缩放、`0` 适应画布、`Home` 定位当前问题。手机上点底部标题展开详情。

## 用 CoSolve 开发自身

准备独立源码仓库和开发镜像后，打开人工负责的目标，点「委派开发」。Codex 在独立副本复现、修改、测试并提交。审核人从「待我处理」阅读功能说明，需要核对时展开原文与技术详情，配置了复验镜像的新 Git 成果会在无网络、无开发凭据的容器内自动排队复验。采用、授权和写入由人分别确认。从待办新授予的单次权限在写入结束后自动收回。需要自己继续办理的事项会留在首页。新任务从已应用的分支开始，运行中的服务单独升级。

[自身开发指南](docs/self-development.md) 包含首次配置、任务示例、断线恢复、按提交复验和不影响正式分支的升级演练。使用助手拆分任务或接手旧问题时，参阅[协作与交接](docs/agent-collaboration.md)。运行包中的指南与 README 放在同一目录，开发脚本位于源码包。

## 源码目录导航

| 要做的事 | 从哪里开始 | 怎么验证 |
| --- | --- | --- |
| 修改协作流程 | 根目录的 Go 服务，入口为 `main.go`，消息接入在 `internal/im/` | 同目录的 `*_test.go`，构建页面后运行 `go test ./...` |
| 修改桌面页面 | `web/` 中的 Vue 和 TypeScript，浏览器场景在 `integration/` | `npm test` 和 `npm run check:desktop` |
| 调整发行包 | `deploy/release.py` 的 `RUNTIME_FILES` 列出随程序分发的文件，指南原文在 `docs/` | `integration/package_checks.py` 检查包内容，`integration/package_smoke.py` 继续验证安装和登录 |
| 核对初始验收 | `reference/` 保留初始设计和基线 SQL，`fixture/` 提供样例，`reports/` 保存历史证据 | `checks/schema.py` 检查基线，随包样例见下文 |

## 从源码构建

Go 1.25+、Node 22.12+、npm、GNU Make、Git 和 Python 3.10+。建议使用 CI 中锁定的工具版本。首次构建需要访问模块和 npm 仓库。保留 reference 目录。源码归档中没有 .git 元数据，构建时可显式传入 VERSION。

```bash
make build
make test
npx playwright install chromium
npm run check:desktop
SHOTS="$(mktemp -d)" make test-e2e
make test-release
```

`make release` 需要干净的 Git 检出，输出源码包、Linux amd64 包、独立二进制与 SHA256SUMS。浏览器测试使用短期账号与临时库。仅真实验收需要 Docker 及有效的 Codex 配置。

只核对发行文件时，在完成 `make release` 后从源码根目录运行以下命令。它会校验三个文件的摘要，解压到临时目录，核对版本、程序和随包文档的本地链接，不启动服务。

```bash
python3 integration/package_checks.py dist "$(git rev-parse --short=12 HEAD)"
```

GitHub Actions 的 Check 并行运行应用和发行包两组检查。应用组覆盖进展与关系图、数据库、Go 竞态检测、桌面和端到端场景。浏览器失败时保留测试截图 5 天。发行组以 Linux 普通账号运行，`make test-release` 可在相同条件下重现打包、校验、双人登录和故障恢复检查。故障测试使用临时 Git 仓库和模拟的容器命令，验证每一版成果必须单独复验后才能采用。

### 复查覆盖率

在 Linux 上运行 `make test`。Go 竞态测试会把其他包调用到的代码也计入覆盖率，语句覆盖率至少为 80%。查看 `.local/go-functions.txt` 中的函数明细，或用 `go tool cover -html=.local/go.cover` 查看未执行的代码。前端单测沿用离线镜像的入口，自动加载 `integration` 下的其他 `*.test.mjs`。Node 对加载的 TypeScript 模块分别检查行、函数、分支，最低为 90%、85%、80%。部署脚本用独立的功能用例验证。

浏览器另外统计 Vue 组件与 TypeScript 入口。安装 Chromium 后，在同一份源码上依次执行以下步骤。

```bash
make build
node integration/attention.mjs --desktop --coverage
SHOTS="$(mktemp -d)" npm run e2e -- --merge-coverage
node integration/progress-browser.mjs --merge-coverage
```

第一步浏览器检查重建 `.local/desktop-lines.json`，后两步合并同一构建的结果并检查 80% 的下限。统计范围是生产包中能映射回项目源码的行。每行至少有一个映射点执行就计为命中，未加载的分包也在分母中。第三方库、样式和构建后没有映射的行不计入。源码映射只在内存中生成。浏览器数据与单测分开解读。

## 真实接入与随包样例

按手册配置 test 引用与隔离账号。在**独立验收机**执行下列命令，使用真实模型会消耗该账号用量。服务端口须允许本机容器通过 host.docker.internal 访问。测试程序创建临时仓库并分配随机端口，请用入站规则限制可达范围。

```bash
export COLLAB_CONFIG=/etc/cosolve/config.json
LIVE_PROBE=1 go test -run TestLiveProbe -count=1 -v .
make test-live
```

脚本自行准备初始缺陷、委派和交接，不读取或写入配置中已有的 Git 仓库。完整通过须看到原始四测两败、明确采用、无授权拒绝、批准后仍为旧提交、显式应用后公共分支四测全过。也可手工按《项目协同_完整开发计划.md》第五节验证。不要在真实用户仓库中试写。
