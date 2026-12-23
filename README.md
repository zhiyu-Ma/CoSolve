# CoSolve · 项目协同 V1.0 候选版

一台 Linux amd64 主机提供浏览器多人协作。Go 程序内嵌 Vue 页面和 SQLite 驱动。人可以独立使用。外部 Agent、Git 发布目标均为可选配置。验收情况见源码中的两份 CSV 与 reports 目录。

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

1. 点击「新建项目」。创建人在本项目具有全部管理权限。点击「新建目标」，填写标题与解决标准，选择人工决策人和负责人。
2. 其他本机账号也通过上述 `-user` 命令建立，需要先停止同一数据目录的服务。在「项目设置」用账号名添加成员，按需授予管理操作。
3. 负责人可拆分、报告进展、保存认知、提交成果和显式解决。邀请人在「待我处理」接受后才接手。调整标准后到原问题复核。认知检索包含历史版本。
4. Git 成果采用后，执行问题仍须获得该分支的 apply 权限。在「环境与订阅」核对差异，选定成果和授权，逐项确认后才执行快进。
5. 生产部署前请阅读 [运维手册](docs/operations.md)（运行包中为 operations.md），特别是隔离、备份和恢复限制。

## 从源码构建

Go 1.25+、Node 22.12+、npm、GNU Make、Git 和 Python 3.10+。建议使用 CI 中锁定的工具版本。首次构建需要访问模块和 npm 仓库。保留 reference 目录。源码归档中没有 .git 元数据，构建时可显式传入 VERSION。

```bash
make build
make test
npx playwright install chromium
make test-e2e
make release
```

`make release` 需要干净的 Git 检出，输出源码包、Linux amd64 包、独立二进制与 SHA256SUMS。浏览器测试使用短期账号与临时库。仅真实验收需要 Docker 及有效的 Codex 配置。

## 真实接入与随包样例

按手册配置 test 引用与隔离账号。在**独立验收机**执行下列命令，使用真实模型会消耗该账号用量。服务端口须允许本机容器通过 host.docker.internal 访问。测试程序创建临时仓库并分配随机端口，请用入站规则限制可达范围。

```bash
export COLLAB_CONFIG=/etc/cosolve/config.json
LIVE_PROBE=1 go test -run TestLiveProbe -count=1 -v .
make test-live
```

脚本自行准备初始缺陷、委派和交接，不读取或写入配置中已有的 Git 仓库。完整通过须看到原始四测两败、明确采用、无授权拒绝、批准后仍为旧提交、显式应用后公共分支四测全过。也可手工按《项目协同_完整开发计划.md》第五节验证。不要在真实用户仓库中试写。
