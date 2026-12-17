# Uptime Kuma

Uptime Kuma 是 Louis Lam 和贡献者维护的自托管可用性监控工具。这个移植使用上游 2.5.13 正式版镜像，包名为 `cloud.lazycat.app.kuma.uptime`。[上游源码](https://github.com/louislam/uptime-kuma) · [2.5.13 发布说明](https://github.com/louislam/uptime-kuma/releases/tag/2.5.13)

## 构建与安装

需要 `lzc-cli 2.x`、系统 1.5.0 或以上版本，以及一台 AMD64 微服。安装时由微服从懒猫镜像仓库拉取固定的 Uptime Kuma 2.5.13 镜像。在本目录运行以下命令。[镜像版本](https://hub.docker.com/r/louislam/uptime-kuma/tags?name=2.5.13) · [懒猫开发环境](https://developer.lazycat.cloud/getting-started/env-setup.html)

```sh
mkdir -p dist
lzc-cli project lint .
lzc-cli project release . -o dist/Uptime-Kuma-2.5.13.lpk
lzc-cli lpk lint dist/Uptime-Kuma-2.5.13.lpk
lzc-cli box default
lzc-cli lpk install dist/Uptime-Kuma-2.5.13.lpk --apk n
```

新装时应用会在后台初始化 SQLite。用微服管理员账号从启动器打开应用，首次启动完成后直接进入仪表盘。添加一个 HTTP(s) 监控，确认收到首个心跳后关闭页面。稍后重新打开应用，确认后台监控仍在记录。若需监控局域网服务，请为应用授予局域网权限。

## 运行与数据

- 微服负责验证登录状态和管理员角色。应用入口把经过鉴权的 HTTP 和 Socket.IO 请求转发到容器内的 Kuma。Kuma 仅监听容器回环地址。微服生成的内部凭据用于初始化，用户平时使用微服账号进入。管理和状态页均受微服入口保护。[微服请求头](https://developer.lazycat.cloud/http-request-headers.html) · [Kuma 反向代理要求](https://github.com/louislam/uptime-kuma/wiki/Reverse-Proxy)
- 后台运行已开启。首次初始化完成后，入口才会通过健康检查。启动异常时，在微服中查看 `kuma` 服务日志。
- 数据持久化在 `/lzcapp/var/data`，容器内路径为 `/app/data`。覆盖安装前先停止应用并备份完整目录。已有 SQLite 实例会保留监控和历史数据。如果原实例已手动建过账号，首次进入时用原账号登录，在 **设置 → 安全** 关闭 Kuma 自身的鉴权，之后便只需微服账号。使用 MariaDB 的实例需要先迁移到 SQLite。[上游安装文档](https://github.com/louislam/uptime-kuma/wiki/🔧-How-to-Install)

## 验证

- 用空数据安装，确认微服管理员直接进入仪表盘，能新建监控并收到心跳。
- 用普通微服账号和未登录会话分别检查应用地址和 `/socket.io/`。管理员的仪表盘 WebSocket 应能正常连接，局域网应无法直接访问 Kuma 的 `3001`。
- 重启应用后确认监控和历史数据仍在，关闭仪表盘后监控继续运行。
- 运行 `node --test test/*.test.cjs` 检查启动流程和入口的授权分支。生产镜像的 Socket.IO 协议、微服的请求注入和实际网络隔离需要用该镜像在微服上验证。

## 更新镜像

从上游选定稳定版本，将官方镜像复制到懒猫镜像仓库。核对目标架构，更新 `lzc-manifest.yml` 的镜像引用和 `package.yml` 的版本，再制包。当前上游版本对应的多架构索引摘要为 `sha256:d4cc60d8f4f2b103425ae4206ddbb2f2cc8f01b3280c7b9f9b4f1a5dc9eb279e`。[发布文档](https://developer.lazycat.cloud/publish-app.html) · [上游镜像索引](https://hub.docker.com/r/louislam/uptime-kuma/tags?name=2.5.13)

## 许可证

打包配置和文档采用 MIT。Uptime Kuma 和应用图标来自上游，见 [LICENSE](LICENSE) 和 [上游许可证](https://github.com/louislam/uptime-kuma/blob/2.5.13/LICENSE)。
