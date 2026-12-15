# MetaCubeXD for 懒猫微服

在微服网页中管理 [MetaCubeXD](https://github.com/MetaCubeX/metacubexd) 与 [Mihomo](https://github.com/MetaCubeX/mihomo)，支持导入订阅、AnyTLS、策略分流和宿主 TUN 透明代理。适用于运行懒猫系统 1.5.0 或更新版本的 **AMD64** 微服。

当前 LPK 为 `1.280.3`，包标识为 `cloud.lazycat.app.metacubexd`。上游镜像包含 MetaCubeXD `v1.280.1` 和 Mihomo `v1.19.27`。

## 构建和安装

在 `metacubexd` 目录执行。需要 Go 1.23+、`lzc-cli` 2.x、懒猫开发者账号以及已登录的微服客户端。

```sh
go test ./...
lzc-cli appstore login
./release.sh amd64
lzc-cli lpk install ./MetaCubeXD-1.280.3-amd64.lpk --apk n
```

`release.sh` 用开发者账号把固定摘要的上游镜像复制到懒猫仓库，显示复制进度，并在 LPK 检查通过后输出安装包。已有复制结果时，可用 `./release.sh amd64 --image '<懒猫仓库镜像地址>'` 复用。参考[懒猫镜像发布文档](https://developer.lazycat.cloud/publish-app.html)。

## 配置和验证

1. 从微服启动器打开应用。在 **配置文件** 中导入 Mihomo 订阅并激活，或编辑默认配置添加 [AnyTLS 节点](https://wiki.metacubex.one/config/proxies/anytls/)。在 **代理** 页测速，再设置需要使用的节点或策略组。
2. 初始配置是规则模式、`MATCH,DIRECT`，TUN 和显式代理端口均关闭。需要让其他容器透明接入时，先检查活动配置的监听端口，确认 `tun.auto-route`、`tun.auto-redirect` 和 `tun.auto-detect-interface` 已启用，再在 **配置** 页开启 TUN。需要在内核重启后按同一设置启动时，在活动配置的 YAML 中保存 `tun.enable: true`。
3. 在目标容器发起一次新连接。记录命令输出的源端口，在 MetaCubeXD **日志** 中核对同一条 TCP 连接使用的出站，同时比较 TUN 关闭时记录的公网 IP。

```sh
curl -q -4 --noproxy '*' --http1.1 --max-time 15 -sS \
  -w '\nlocal_port=%{local_port}\n' https://speed.cloudflare.com/cdn-cgi/trace \
  | grep -E '^(ip=|local_port=)'
```

日志显示 `using DIRECT` 时由 Mihomo 直连出站，显示指定节点时由该节点出站。核对日志时可用源端口和时间关联请求。这项验证覆盖目标容器的 IPv4 HTTPS 流量。

## 微服 DNS 和恢复

TUN 与 `auto-redirect` 会修改宿主的路由和重定向规则。包会在配置校验、启动和重载时合并以下平台地址与用户已有的 `tun.route-exclude-address`，订阅刷新也走同一流程。

| 默认排除地址 | 用途 |
| --- | --- |
| `6.6.6.6/32`、`2000::6666/128` | 微服虚拟地址 |
| `172.18.0.1/32` | 微服内部 DNS 和网关的默认排除地址 |

如果设备上的地址有差异，以微服生成的 Compose 中的 `dns:` 为准，把该地址追加到活动配置的路由排除列表。实际生效的值可从应用同域的 `/_mihomo/configs` 查看。

- **启用 TUN 后出现 502**。从启动器右键应用并查看日志。若出现 `.lzcapp` 在 `127.0.0.11:53` 解析失败，检查微服 DNS 的实际地址是否在排除列表。面板无法操作时，从启动器停止 MetaCubeXD，确认其他应用恢复后再排查。
- **面板偶发断连**。保存规则可能重启内核。管理服务用 `/_lpk/health` 核对，Mihomo 用 `/_mihomo/version` 核对。持续失败时查看 `app` 和 `core` 的日志。
- **升级和卸载**。按原包标识覆盖安装会沿用应用数据。更换透明代理应用前先关闭 TUN、停止应用，再验证 DNS 和其他应用仍可访问。排查异常退出时可检查宿主的 `ip rule`、`ip route show table all` 和 `nft list ruleset`。初始配置使用路由表 `27681`。

## 结构与许可证

`lzc-manifest.yml.in` 描述微服入口和服务，`gateway/` 包含同域网关、配置保护和健康检查。面板与 Mihomo API 走微服登录入口，应用内部通过 Unix 套接字转发。只有内核服务需要宿主网络和网络管理权限。

打包代码采用 [MIT](LICENSE) 许可。上游 [MetaCubeXD 许可](gateway/content/LICENSE-MetaCubeXD) 和 Go YAML 的许可证、声明随 LPK 附带。
