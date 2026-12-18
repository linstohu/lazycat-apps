# Obsync

这是 [Obsync](https://github.com/linstohu/obsync) 的懒猫微服移植。用 Web 控制台创建仓库、为每台设备发放独立凭据，再用 Obsidian 的 [Self-hosted LiveSync](https://github.com/vrtmrz/obsidian-livesync) 插件同步。Obsync 是独立项目，与 Obsidian 官方同步服务无关。

| 项目 | 值 |
| --- | --- |
| 包标识 | `cloud.lazycat.app.obsync` |
| 懒猫包版本 | `1.0.0` |
| 目标 | `linux/amd64`，懒猫系统 1.6.0 或更新版本 |
| 上游 | Obsync 0.1.0 源码快照，提交 `cc771d7158e1` |
| 存储 | Obsync 的 SQLite 控制库和主密钥，加 Apache CouchDB 3.5.3 |

## 构建与安装

准备 `lzc-cli` 2.0.9 或更新的 2.x 版本、Go 1.20 或更新版本、可用的 Docker BuildKit 和包含指定提交的 Obsync Git 仓库。默认读取 `lazycat-apps` 的同级目录 `obsync`。首编需要下载基础镜像和 Rust、Web 依赖。构建从指定提交导出源码，复用上游 Dockerfile 的编译阶段，LPK 内嵌 Obsync 和官方 CouchDB 镜像。微服登录网关作为 LPK 内容单独编译。

```sh
cd obsync
lzc-cli project lint .
./release.sh
lzc-cli lpk info dist/Obsync-1.0.0-amd64.lpk
```

上游仓库位于其他位置时运行 `OBSYNC_SOURCE=/path/to/obsync ./release.sh`。脚本会先检查本地 Docker 镜像库中的 Debian 和 CouchDB 基础镜像，缺少 `linux/amd64` 镜像时先拉取。制包后逐层校验镜像内容，再执行 `lzc-cli lpk lint`。[内嵌镜像](https://developer.lazycat.cloud/getting-started/advanced-vnc-embed-image.html)

`lzc-cli` 2.0.9 的本地打包器可能在读取镜像层时丢失数据，导致微服导入镜像时报 `unexpected EOF`。发布脚本为该版本创建临时 CLI 副本，修正镜像层的读取方式。遇到此错误时，用更新后的 `./release.sh` 重新制包，然后从微服覆盖安装新包。

`lzc-cli` 2.0.9 的静态字段表遗漏了 `application.run_as`，因此 `project lint` 和制包时会提示该字段未识别。该版本仍会把它写入 LPK 的 `manifest.yml`。懒猫系统 1.6.0 起读取此字段，以 UID/GID `65532:65532` 运行应用并映射持久目录的属主。[Manifest 规范](https://developer.lazycat.cloud/spec/manifest.html#_4-5-run-as-配置)

确认当前微服后安装。若从 0.1.x 覆盖安装，CouchDB 会从 3.5.4 降到 3.5.3。用已有数据测试前，先按下文停机备份两个持久目录。

```sh
lzc-cli box default
lzc-cli lpk install dist/Obsync-1.0.0-amd64.lpk --apk=n
```

## 首次使用

手机在外网同步时，按 [Obsync 使用指南](SETUP.md) 配置局域网端口转发和 Cloudflare Tunnel，再在 Mac 上上传笔记、在手机上拉取。指南也适用于已经有同步地址的用户，可直接从 LiveSync 配置开始。

1. 用微服管理员账号登录懒猫微服，从启动器打开 **Obsync** 进入控制台。
2. 在控制台创建用户和仓库，等待仓库就绪，再为每台设备分别添加设备。通过微服客户端同步时可扫码导入。通过公网域名同步时，按使用指南手动填写含 `/sync` 的公网地址。

| LiveSync 字段 | 填写内容 |
| --- | --- |
| URI | `https://<微服应用域名>/sync` 或 `https://<公网域名>/sync` |
| Username | 当前设备的 login |
| Password | 当前设备的 token |
| Database name | 控制台给出的数据库名 |

应用内网关将 `/sync` 和其子路径转发给 Obsync 同步端口，由插件的 HTTP Basic 设备凭据认证。控制台请求由微服验证管理员后，网关通过 Obsync 原有登录接口建立会话。新装的内部管理员密码由微服生成，管理员账号由移植层维护。CouchDB 只在应用网络内可达，Obsync 自行生成控制库主密钥。[懒猫独立鉴权](https://developer.lazycat.cloud/advanced-public-api.html) · [微服身份请求头](https://developer.lazycat.cloud/http-request-headers.html)

## 排查与备份

```sh
lzc-cli project info --release
lzc-cli project log --release --service app --follow=false --tail 500
lzc-cli project exec -- /usr/local/bin/obsync doctor
```

如果 `project log` 提示应用未运行，先在微服启动器打开 Obsync，再用 `project info --release` 查看实例状态和启动错误。

应用运行后，可以执行下列命令检查容器默认用户和持久目录的属主。`id` 的 UID、GID 和 `stat` 的属主应分别显示 `65532`、`65532` 和 `65532:65532`。

```sh
lzc-cli project exec --service app --workdir / -- id
lzc-cli project exec --service app --workdir / -- stat -c '%u:%g %n' /lzcapp/var/obsync
```

删库和重置仓库沿用 Obsync 的确认及重新验证。如果控制台要求再次输入密码，有权进入应用容器的管理员可以在自己的终端读取内部密码。密码由移植层管理，读取后在 Obsync 的重新验证对话框中使用。

```sh
lzc-cli project exec --service app --workdir / -- cat /lzcapp/run/obsync-managed-admin-password
```

升级前先停止应用并备份下列两个持久目录。恢复时停止应用，将同一批次的备份成套放回原路径，保留文件权限和属主，再启动应用。首次安装使用独立包标识和数据目录。已有的 Compose 实例需单独迁移其控制库、主密钥和 CouchDB 数据。

| 微服容器路径 | 内容 |
| --- | --- |
| `/lzcapp/var/obsync` | SQLite 控制库、主密钥及迁移快照 |
| `/lzcapp/var/couchdb` | CouchDB 仓库、文档和系统数据库 |

## 真机验收

- 使用微服管理员从启动器直接进入控制台，检查刷新、会话续期和实时状态更新。微服普通账号及未登录请求无法访问控制台和管理 API。
- 从已接入微服网络的客户端访问同步地址，确认无设备凭据时 `/sync/` 返回 Obsync 的 JSON `401`，使用有效设备凭据时 `/sync/` 与 `/sync/<数据库名>` 返回 `200`。检查 LiveSync 的 CORS 预检、长轮询，以及审计记录能否区分设备来源地址。
- 确认无微服会话的请求无法由 `/sync` 到达控制台或 `/api`，`5984` 没有转发入口。从两台设备做首次拉取与双向编辑，关闭控制台后继续同步。重启应用并确认原仓库和设备凭据仍可用。

Obsync 和图标使用 Apache-2.0 许可，LPK 的 Obsync 镜像附带上游许可证。CouchDB 使用 Apache-2.0 许可，随官方镜像保留其许可和声明。[Obsync 许可](https://github.com/linstohu/obsync/blob/main/LICENSE) · [CouchDB 官方镜像](https://hub.docker.com/_/couchdb)
