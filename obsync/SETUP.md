# Obsync 使用指南

用 Mac 上已有的笔记建立同步，再让 iPhone 或 Android 手机通过公网地址取回笔记。全文以 `obsync.mybox.heiyu.space` 为微服应用域名，以 `obs.demo.com` 为自己的公网域名。照着填写时换成你的实际域名。

## 一、在外网接通 Obsync

先用微服管理员账号打开 **Obsync**，确认控制台能进。记下浏览器地址栏里的微服应用域名。准备一个已接入 Cloudflare DNS 的域名，并在同一台微服的应用商店安装 [局域网端口转发工具](https://lazycat.cloud/appstore/detail/cloud.lazycat.app.forward) 和 [Cloudflared UI](https://lazycat.cloud/appstore/detail/community.lazycat.czyt.cfui)。

### 1. 添加端口转发规则

打开 **局域网端口转发工具 → 添加转发规则**。这条规则让同一台微服里的 Cloudflared UI 通过 `host.lzcapp:18443` 连到 Obsync 的 HTTPS 入口。

| 设置项 | 填写内容 |
| --- | --- |
| 备注 | `Obsync HTTPS` |
| 协议 | `TCP` |
| 局域网入口类型 | **微服虚拟网卡（仅微服应用容器内可访问）** |
| 入口地址 | `host.lzcapp`，由工具带出 |
| 监听端口 | `18443`，如已占用可换一个并同步修改下一节 |
| 转发目标类型 | **其他网络地址** |
| 目标地址 | `obsync.mybox.heiyu.space`，换成你记下的应用域名 |
| 目标端口 | `443` |

点 **测试目标连接**，通过后再点 **创建规则**。如果测试失败，先在微服启动器打开 Obsync，再核对目标是完整的应用域名和端口 `443`。测试仍失败就先停在这一步，确认当前微服的转发工具能访问该应用域名，再添加公网路由。[懒猫端口转发教程](https://lazycat.cloud/playground/guideline/1413)

### 2. 创建并启动 Cloudflare Tunnel

1. 登录 Cloudflare 控制台，进入 **Networking → Tunnels**。旧界面入口可能在 **Zero Trust → Networks → Tunnels**。已有运行在这台微服上的 Tunnel 可以复用，直接配置下一节。
2. 点 **Create a tunnel**，选择 **Cloudflared**，取名 `obsync`。在安装连接器页面复制命令里 `--token` 后的整段隧道令牌。
3. 回到微服的 **Cloudflared UI → 隧道配置（Tunnel Configuration）**，新增配置，填名称和刚复制的隧道令牌，保存并启动。
4. 回 Cloudflare 的隧道列表确认状态为 **Healthy**。公网路由在 Cloudflare 控制台添加，本地 Cloudflared UI 使用隧道令牌即可。[Cloudflare 创建隧道](https://developers.cloudflare.com/tunnel/get-started/) · [Cloudflared UI 使用说明](https://github.com/dockers-x/cfui#快速开始)

### 3. 给 Tunnel 添加公网地址

在 Cloudflare 打开该隧道，进入 **Routes → Add route → Published application**。旧界面称为 **Public Hostnames → Add a public hostname**。

| 设置项 | 填写内容 |
| --- | --- |
| Subdomain / Domain | `obs` / `demo.com` |
| Path | 复制下方的 `/sync` 匹配规则 |
| Service URL | `https://host.lzcapp:18443`。如果协议单独选择，选 **HTTPS**，URL 填 `host.lzcapp:18443` |
| Additional application settings → HTTP → HTTP Host Header | `obsync.mybox.heiyu.space` |
| Additional application settings → TLS → Origin Server Name | `obsync.mybox.heiyu.space` |
| Disable TLS certificate verification | 关闭，保留证书校验 |

将下面一行完整粘贴到 **Path**，包括开头的 `^`。它匹配 `/sync` 及其子路径。

```text
^/sync(/|$)
```

保存路由后，Cloudflare 为公网域名创建 DNS 记录。这条同步路由使用 Obsync 的设备凭据认证。已有 Cloudflare Access 网页登录或浏览器挑战规则时，让它们避开 `/sync`。管理控制台从微服客户端打开。[Cloudflare 公网应用路由](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/routing-to-tunnel/) · [路径匹配规则](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/do-more-with-tunnels/local-management/configuration-file/) · [回源设置](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/configure-tunnels/origin-parameters/)

### 4. 在手机上检查外网能否访问

1. 手机关闭 Wi-Fi、断开懒猫微服客户端，用蜂窝网络打开 `https://obs.demo.com/sync/`。看到用户名密码提示，或返回含 `unauthorized` 的 `401`，表示已到 Obsync。此时可关掉提示，稍后在插件里填设备凭据。
2. 打开 `https://obs.demo.com/` 应返回 `404`。如果看到微服登录页或控制台，检查这条路由的 **Path**，以及同一个域名是否还有一条覆盖全部路径的规则。
3. 如果 `/sync/` 返回 `502`，先检查转发工具的目标连接和监听端口，再对照 Tunnel 的 **HTTP Host Header**、**Origin Server Name**。Tunnel 显示 **Healthy** 只表示连接器在线。

## 二、Mac 和手机接入 LiveSync

先确定现有笔记最完整的设备。本指南用 Mac 上现有的 Obsidian 笔记库上传，手机用空笔记库下载。开始前备份 Mac 上的笔记文件夹，同一个笔记库只启用一种同步方式。手机新建本地笔记库，iPhone 创建时关闭 **Store in iCloud**。[LiveSync 快速入门](https://github.com/vrtmrz/obsidian-livesync/blob/main/docs/quick_setup.md)

### 1. 在 Obsync 创建仓库和设备

1. 在微服启动器打开 **Obsync**，进入 **仓库 → 新建仓库**。给仓库起个名字。第一次建仓库时，填 **归属用户的简称**，例如 `alice`，Obsync 会同时创建用户。等仓库状态变成 **就绪**。
2. 打开仓库，点 **添加设备**，命名为 `Mac`，访问级别选 **读写**。保存连接信息中的用户名、密码和数据库名。设备令牌只显示一次。
3. Mac 首次上传完成后，回到同一个仓库再添加一台 **读写** 设备，例如 `iPhone`。把这台设备自己的用户名和令牌填入手机。

以下四项在 Mac 和手机的向导中都要填写。走 Tunnel 时，使用下表的公网 URI，控制台的二维码和复制地址按微服域名生成。

| LiveSync 字段 | 填写内容 |
| --- | --- |
| URL / URI | `https://obs.demo.com/sync`，填到 `/sync` 为止 |
| Username | 当前设备的用户名 `login` |
| Password | 当前设备的令牌 `token` |
| Database Name | 仓库的数据库名，形如 `v_…`，与 Mac 上填写的一致 |

### 2. 在要同步的笔记库里安装插件

Mac 和手机各做一遍。Mac 从左下角齿轮进入 **设置**，手机打开左侧栏后点齿轮。

1. 进入 **第三方插件（Community plugins）**，关闭 **Restricted mode**，或点 **启用第三方插件（Turn on community plugins）**。
2. 点 **浏览（Browse）**，搜索 **Self-hosted LiveSync**，确认作者为 `vrtmrz`，点 **安装（Install）**，再点 **启用（Enable）**。
3. 点 `Welcome to Self-hosted LiveSync` 通知打开向导。错过通知时，进入 **设置 → Self-hosted LiveSync → Quick Setup → Rerun Onboarding Wizard**。[Obsidian 插件安装说明](https://obsidian.md/help/community-plugins) · [Self-hosted LiveSync 插件页](https://community.obsidian.md/plugins/obsidian-livesync)

### 3. 让 Mac 上传已有笔记

1. 在 Mac 打开那份要上传的笔记库。在向导中选 **I am setting this up for the first time**，确认建立新的同步。接着选 **Configure a remote manually → Proceed with manual configuration**。
2. 在 **End-to-End Encryption** 开启加密并设置口令。妥善保存口令，手机稍后会填同一个。每台设备的令牌仍按上表各填各的。
3. 远端选 **CouchDB → Continue to CouchDB setup**，按上表填 Mac 的四项连接信息，点 **Create or connect to database and continue**。高级认证项保留默认。
4. 看到 **Preparing to Initialise Server** 后按提示点 **Restart and Initialise Server**。Obsidian 重启后，按提示确认用本机文件初始化服务器。如果提示远端没有同步设置，选 **Use this device’s settings**。只有新建、尚无同步数据的仓库才在这一步用本机文件初始化。
5. 等待首次上传结束。进入 **Self-hosted LiveSync → Sync Settings → Sync Mode** 选 **LiveSync**，有 **Apply** 时点击。创建一篇 `同步测试` 笔记，等同步进度完成，再配置手机。

### 4. 让手机从服务器拉取笔记

1. 在手机打开新建的空笔记库，按第 2 步安装插件。向导选择 **I am adding a device to an existing synchronisation setup**，确认加入已有同步。
2. 选 **Configure a remote manually**，填跟 Mac 一样的加密口令。选 **CouchDB**，填同一个公网 URI、同一个数据库名和手机自己的用户名及令牌。点 **Connect to existing database and continue**。
3. 看到 **Preparing to Fetch** 后继续，点 **Restart and Fetch Data**。如果向导询问如何写入这份空笔记库，选 **Overwrite all with remote files**。保持 Obsidian 在前台，等 `同步测试` 出现在手机上。
4. 拉取后到 **Self-hosted LiveSync → Sync Settings → Sync Mode** 选 **LiveSync**，有 **Apply** 时点击。在手机修改 `同步测试`，确认修改出现在 Mac 上。要测试外网，在手机断开 Wi-Fi 和微服客户端后做这一轮。

插件版本不同，按钮文字可能略有变化。若你已在 **Remote Configuration → Saved connections** 手动保存并启用了连接，第一台设备可在 **Maintenance** 里用 **Overwrite Server Data with This Device’s Files** 初始化新仓库，额外设备用 **Fetch** 拉取。每台设备第一次传输完成后再开自动同步。[LiveSync 设置说明](https://github.com/vrtmrz/obsidian-livesync/blob/main/docs/settings.md)

### 5. 日常同步和排查

| 遇到的情况 | 怎么操作 |
| --- | --- |
| Mac 或手机在前台，连接稳定 | 保持 **LiveSync**，编辑后等同步进度完成。 |
| 手机频繁切换网络，已确认公网地址可用 | 在这台手机改用 **Periodic w/ batch**，部分版本显示 **Periodic and on events**。定时间隔填 `300` 秒，并启用 **Sync on Startup**。 |
| 手机写完准备退出 | 在命令面板执行 **Self-hosted LiveSync: Sync now**，旧版可搜索 **Replicate now**。等同步完成再切出 Obsidian。iOS 可在应用退到后台时挂起同步。 |
| 插件连接返回 `401` | 检查 Username 和 Password 是否来自当前设备，及令牌是否已经轮换。 |
| 只有 **Check Database Configuration** 报 `403` | 此检查会请求 CouchDB 管理权限。用实际笔记上传、拉取验证连接，跳过 **Fix**。 |
| 连接或实际同步返回 `403` | 先看返回的是 Obsync、微服还是 Cloudflare 的页面或日志。核对 `/sync`、数据库名、当前设备所属仓库和读写权限。覆盖服务器时报仓库已有数据时，改走已有同步的 **Fetch** 流程。 |

想确认某台设备的凭据时，在 Mac 终端运行下面的命令，换成自己的设备用户名、域名和完整数据库名。终端提示输入密码时粘贴设备令牌。返回 `200` 且正文包含 `db_name`，即可继续配置插件。

```sh
curl -i --user '设备用户名' 'https://obs.demo.com/sync/v_实际数据库名'
```
