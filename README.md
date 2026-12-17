# lazycat-apps

面向懒猫微服的开源应用移植仓库。每个应用都有独立的打包配置和文档，可单独构建为 `.lpk` 安装包。

## 应用

| 应用 | 功能 | 构建与使用 |
| --- | --- | --- |
| [MetaCubeXD](metacubexd/) | 通过网页管理 Mihomo，支持订阅、AnyTLS 节点、规则分流和 TUN 透明代理。 | [构建、配置与排查](metacubexd/README.md) |
| [Uptime Kuma](uptime-kuma/) | 自托管网站和服务的可用性监控，支持故障通知和状态页。 | [构建、安装与首次设置](uptime-kuma/README.md) |
| [ObsidianSync](obsidian-sync/) | 基于 Obsync 的自托管 LiveSync 服务，提供 Web 控制台与独立设备凭据。 | [构建、安装与同步配置](obsidian-sync/README.md) |

三个应用均以 AMD64 微服为目标。MetaCubeXD 和 Uptime Kuma 要求懒猫系统 1.5.0 或更新版本，ObsidianSync 要求 1.6.0 或更新版本。请在对应目录中使用 `lzc-cli` 2.x 按文档构建和安装。

使用 MetaCubeXD 时，可在要检查的终端或容器里运行 [check-public-ip.sh](metacubexd/scripts/check-public-ip.sh)，对比开启 TUN 前后的公网 IPv4。

## 许可证

本仓库的打包配置和代码采用 MIT 许可。上游组件的许可说明见各应用文档。[MetaCubeXD 打包许可](metacubexd/LICENSE) · [Uptime Kuma 打包许可](uptime-kuma/LICENSE)
