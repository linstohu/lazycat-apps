# lazycat-apps

本仓库维护开源应用在懒猫微服上的移植和 LPK 打包。以下约定适用于整个仓库。构建、安装和排查步骤以各应用的 `README.md` 为准。

## 移植与打包

- 使用 LPK v2 和 `lzc-cli` 2.x 打包。按镜像和二进制确认目标架构，按所用平台能力声明最低懒猫系统版本。
- 每个应用放在独立目录，优先复用上游发布镜像和原生功能。微服入口、持久化和权限通过打包配置接入。确需增加适配代码时，将它放在对应应用目录并说明用途。
- 在 `package.yml` 维护包标识、版本、系统要求、权限和本地化信息，在 `lzc-manifest.yml` 维护路由、服务、挂载和启动配置，在 `lzc-build.yml` 维护制包配置。MetaCubeXD 的运行配置源文件是 `lzc-manifest.yml.in`，修改应落在模板或生成脚本中。
- 保持现有包标识、子域名和数据挂载路径稳定。将持久化数据挂载到 `/lzcapp/var` 下，把 `/lzcapp/pkg/content` 视为只读包内容。涉及数据迁移时，说明受影响版本、备份和恢复步骤。
- 默认通过微服应用域名和平台登录入口访问 Web 服务。按功能声明最少权限。新增公开路径、宿主网络、网络管理权限或 Compose 覆盖时，在应用文档中说明用途和影响范围。凭据使用平台生成的密钥或用户配置，提交前检查源码、配置和示例有无真实凭据。
- 更新镜像时，核对上游发布版本、目标架构和镜像摘要，使用懒猫镜像仓库返回的固定镜像引用。同步修改受影响的版本信息和应用文档，随包保留上游所需的许可证和声明。
- 按应用组织提交。源码、模板和文档纳入 Git，生成的 `.lpk`、构建目录和编译产物由对应应用的忽略规则处理。

## 验证

- 按应用文档运行本地检查和构建命令。制包时对最终产物执行 `lzc-cli lpk lint`。
- MetaCubeXD 保持新装默认关闭 TUN 和显式代理端口。修改配置处理时，保留平台路由排除项并合并用户已有的排除项，覆盖启动、重载和订阅刷新。涉及 TUN 时，验证目标容器的出口、其他应用的可访问性和停用后的网络恢复。内部 DNS 以目标设备 Compose 的 `dns:` 为准。
- Uptime Kuma 新装自动初始化 SQLite，并通过微服管理员账号进入。涉及鉴权时检查普通用户和未登录会话访问仪表盘及 Socket.IO 的结果。数据挂载保持 `/lzcapp/var/data` 到 `/app/data`。涉及路由时检查仪表盘的 WebSocket。涉及后台运行或数据挂载时，验证关闭页面后监控仍在记录，且重启后监控配置仍在。用现有实例测试覆盖安装时，先备份数据并确认安装目标。
- 记录实际通过的检查，并注明需要真机验证的项目。安装到微服、向懒猫仓库复制镜像和提交应用商店审核是独立操作，按任务授权执行。

## 官方参考

- [开发环境](https://developer.lazycat.cloud/getting-started/env-setup.html) · [LPK 机制](https://developer.lazycat.cloud/getting-started/lpk-how-it-works.html)
- [`package.yml`](https://developer.lazycat.cloud/spec/package.html) · [`lzc-manifest.yml`](https://developer.lazycat.cloud/spec/manifest.html) · [`lzc-build.yml`](https://developer.lazycat.cloud/spec/build.html)
- [HTTP 路由与应用数据](https://developer.lazycat.cloud/getting-started/http-route-backend.html) · [镜像复制与应用发布](https://developer.lazycat.cloud/publish-app.html)
