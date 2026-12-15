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

首次打开应用时，在 Kuma 的设置向导里选用 SQLite 并创建管理员账号。添加一个 HTTP(s) 监控，确认收到首个心跳后关闭页面。稍后重新打开应用，确认后台监控仍在记录。若需监控局域网服务，请为应用授予局域网权限。

## 运行与数据

- 微服应用域名的根路径转发到 Kuma 的 `3001`，仪表盘通过同一入口建立 WebSocket 连接。管理和状态页默认走微服应用入口。包仅声明互联网权限和可选局域网权限。[反向代理要求](https://github.com/louislam/uptime-kuma/wiki/Reverse-Proxy)
- 后台运行已开启。服务通过上游镜像自带的健康检查后，应用入口才就绪。
- 数据持久化在 `/lzcapp/var/data`，容器内路径为 `/app/data`。本包按全新安装设计。同包名的已有实例请先确认安装目标并备份原数据。要备份新实例，停止应用后备份完整目录，再启动应用。[上游安装文档](https://github.com/louislam/uptime-kuma/wiki/🔧-How-to-Install)

## 更新镜像

从上游选定稳定版本，将官方镜像复制到懒猫镜像仓库。核对目标架构，更新 `lzc-manifest.yml` 的镜像引用和 `package.yml` 的版本，再制包。当前上游版本对应的多架构索引摘要为 `sha256:d4cc60d8f4f2b103425ae4206ddbb2f2cc8f01b3280c7b9f9b4f1a5dc9eb279e`。[发布文档](https://developer.lazycat.cloud/publish-app.html) · [上游镜像索引](https://hub.docker.com/layers/louislam/uptime-kuma/2.5.13/images/sha256-40531fec1d263ba23e07325de2fe32a21a9631e058e2393de9afd5f92a0dacc7)

## 许可证

打包配置和文档采用 MIT。Uptime Kuma 和应用图标来自上游，见 [LICENSE](LICENSE) 和 [上游许可证](https://github.com/louislam/uptime-kuma/blob/2.5.13/LICENSE)。
