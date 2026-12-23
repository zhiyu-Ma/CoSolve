# 安装、隔离和恢复

## 安装和服务

发布目录保留每一版二进制与校验值。普通账号 cosolve 独占 /var/lib/cosolve，权限 0700。使用 /opt/cosolve/collab 和 /etc/cosolve/config.json 时可复制 cosolve.service 到 /etc/systemd/system 后执行 `systemctl daemon-reload`、`systemctl enable --now cosolve`。首次启动前用同一账号、同一数据路径创建本机账号。通过 `journalctl -u cosolve` 查看故障。不要在共享文件系统或多服务实例中打开同一 SQLite 库。

只做人协作时配置文件内容可为 `{}`。服务外部配置通过 COLLAB_CONFIG 指向一个仅服务账号可读的 JSON 文件。示例见 config.example.json。手工部署时默认只监听 127.0.0.1。网页和 MCP 使用同一监听器。需要容器接入时，配置能从 Docker 网桥访问的监听地址并在主机防火墙限定回环和执行网段，网页只经 HTTPS 或 SSH 访问。示例服务单元默认不开放容器访问。

### 目标与 Agent

- targets 键为「项目设置 → 登记公共目标」使用的引用名。project 填界面显示的项目编号，repo 为受信任的本机裸仓库绝对路径，branch 形如 refs/heads/main。主机 Git 需要能读写该仓库。用独立路径，不与平台数据、代码检出或工作区重叠。登记后不可把同一引用静默改到另一个路径。Git 成果导入当前支持 SHA-1 格式仓库。
- profiles 引用名填入「登记 Agent」。一个引用对应一组受管理员控制的镜像、Codex 原生配置和凭据路径。mcp 为容器可访问的服务 /mcp URL，示例使用 host.docker.internal。配置中不可直接放 token。sample 脚本要求使用小写 profiles.test。config 可省略。多个项目共享服务时只登记可供这些项目使用的配置。
- 可用带 git、Python 3、基础命令的 node:24-bookworm，预先拉取并在部署时固定镜像摘要。通过 `npm pack @openai/codex@0.180.0-linux-x64` 取得 Linux 包，解压后将 vendor/x86_64-unknown-linux-musl 目录作为 bundle，确保 bin/codex 有执行权限。通过官方 CLI 为隔离的验收账号登录，把专用 auth.json 以路径引用。原生配置须允许非交互 App Server 和 MCP 调用。不要挂载整个用户主目录或其他项目配置。
- Docker 守护进程权限等同主机高权限，必须限制服务账号和配置写入者。运行容器需要对模型服务和 MCP 的网络访问。容器内 Codex 具有工作目录内执行能力，原生配置和专用凭据文件以只读方式挂载，容器中的代码可能读到它们。只使用专用、权限受限的测试身份和可信仓库，禁止将本候选版用于不可信代码。平台库、公共裸仓库和 Docker 控制接口不挂入容器。凭据过期时在服务外重新登录。
- 定时和外部事件由接收问题订阅。外部入口为有 manage_settings 权限的已登录用户 POST /api/do，JSON 示例 `{"project":1,"action":"external","ref":"lab","event_kind":"done","command":"lab-20261223-1","reason":"实验完成"}`。按同一调用身份和编号重放，换输入拒绝。

### 自身开发与独立复验

参见 [自身开发指南](self-development.md)。只有配置了完整 `checkImage` 镜像 ID 的目标才启用复验。服务一次执行一项复验，使用封存成果构建临时容器。复验结果、镜像 ID、提交号及测试日志尾部可由项目成员查阅，测试不得输出秘密。备份或升级前应先确认复验已结束，服务意外重启会把未得到结果的复验标为中断。若旧容器未确认退出，应按活动记录的运行名与 Docker 标签核对。

## 停机备份

1. 禁止新写入。到工作页检查运行状态与应用记录，先停止所有 Agent 并等退出。用 `docker ps -a --filter name=cosolve-` 逐项核对运行标识。停止服务。未核实的实例和待应用记录必须先由原服务核对。
2. 以服务用户运行下列命令。快照必须放到新目录。数据含账号散列、工作区与私有会话，应限制权限并在传输和离线存储中加密。目录外的凭据、服务配置、裸仓库和外部报告不在切片中，须分别备份。记录每个公共分支的 `git -C 仓库 rev-parse refs/heads/main` 与发行包版本。

```bash
python3 snapshot.py backup /var/lib/cosolve /backup/cosolve-001
python3 snapshot.py verify /backup/cosolve-001
python3 snapshot.py restore /backup/cosolve-001 /var/lib/cosolve-restored
```

3. 还原会清除旧登录会话和运行令牌。使用原版二进制在隔离主机或原机空目录启动，先不配置 Agent 和仓库。核对健康版本、成员、待办、认知、成果哈希和历史。确认不存在其他活动服务、容器和冲突的外部引用，再恢复配置与访问。恢复工具只检查本机成果对象，不会回写外部仓库。原命令引用的外部仓库应使用原绝对路径，防止误写其他目标。

## 升级、回退和故障

- 升级前停机，留下二进制、配置和配套数据快照。先在副本试升级。空库创建原始 v2 后增量升级，未知版本停止并生成 unknown 快照。发现未知库不要手改 user_version。
- 回退时停止新版本，另备份新数据。把旧快照恢复到另一空目录，配套切换旧版本和配置，再验证关键记录。回退会使快照之后的记录不可见，需先核对差异。Git 引用独立核查，不随数据恢复自动回退。
- 登录失败核对数据路径、账号、HTTPS Cookie。运行卡住先核对 Docker 在线、镜像、凭据和网桥。服务重启会逐个检查遗留容器，无法查实则保留占位。不要强改数据库释放。
- 分支冲突后先核对真实 HEAD，再在新环境集成并重新提交取舍。应用中断时只核对分支，若无法确认则标为待核查并阻止该目标继续自动写入。本版没有人工解锁页面，请保留证据和快照并由维护者核实。不要用强推或重发命令消除冲突。
