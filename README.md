# RustDesk API

> **正式版本与维护说明：** 当前发行版为 [RustDesk API v3.0.0-api.157](https://github.com/HSOS6Miyabi/rustdesk-api/releases/tag/v3.0.0-api.157)，数据库迁移版本为 **294**。配套服务端为 [RustDesk Server v1.1.17-api.26](https://github.com/HSOS6Miyabi/rustdesk-server/releases/tag/v1.1.17-api.26)。控制台已改善宽屏和手机布局，管理员可以协助用户修改资料、重设密码与清除双重认证，个人账户可以注册、使用和移除 Passkey。日志保存期限、日志归档和手动清理也可以在后台管理。参见 [Passkey 与账户管理](docs/PASSKEY_AND_ACCOUNT_MANAGEMENT.md)、[日志保留与清理](docs/LOG_RETENTION.md) 及 [版本兼容性](docs/COMPATIBILITY.md)。

> 当前源码的数据库迁移版本为 **295**，升级说明见 [数据库更新](docs/UPGRADE.md)。

基于 [lejianwen/rustdesk-api](https://github.com/lejianwen/rustdesk-api) 继续维护的 RustDesk 自托管 API 与管理控制台。可与本项目的 [RustDesk Server](https://github.com/HSOS6Miyabi/rustdesk-server) 配合使用。

本项目提供设备和用户管理、地址簿、联系人共享、远程访问记录、OIDC/SSO 登录、WebClient v2，以及适合电脑和平板、手机使用的管理界面。

## 界面截图

以下截图由 Chromium 浏览器测试生成，使用示例数据展示实际界面。布局测试覆盖管理员与普通用户的桌面、平板和手机页面。

### 控制台概览

![RustDesk API 管理控制台概览](docs/screenshots/overview.png)

| 设备管理 | 设置中心 |
| :---: | :---: |
| <img src="docs/screenshots/devices.png" alt="设备列表与管理操作" width="600"> | <img src="docs/screenshots/settings.png" alt="全局设置中心与配置来源" width="600"> |

| 邮件事件通知 | 客户端安装包构建 |
| :---: | :---: |
| <img src="docs/screenshots/notifications.png" alt="邮件通知订阅与发送记录" width="600"> | <img src="docs/screenshots/client-builder.png" alt="客户端安装文件构建任务" width="600"> |

### 手机界面

| 控制台概览 | 设备管理 | 设置中心 |
| :---: | :---: | :---: |
| <img src="docs/screenshots/overview-mobile.png" alt="手机端控制台概览" width="270"> | <img src="docs/screenshots/devices-mobile.png" alt="手机端设备管理" width="270"> | <img src="docs/screenshots/settings-mobile.png" alt="手机端设置中心" width="270"> |

## 主要功能

- **控制台**：在 `/_admin/` 登录。导航分类可以折叠，切换页面时保留侧边栏滚动位置；电脑和手机均可使用管理功能。
- **设备与用户管理**：普通用户通过“我的设备”管理自己拥有的设备；管理员通过“设备管理”管理有权查看的设备。设备 ID、设备名称和用户名可打开详情。设备状态以绿色、红色或灰色圆点表示在线、离线或暂时无法确定。管理表格可以按列对所有分页记录进行升序和降序排列。
- **关联对象搜索**：在分组、设备策略、地址簿共享、角色设置和批量操作中打开统一搜索窗口，按名称、编号等信息选择对象。支持多选，关联信息会尽可能同时显示名称与编号。
- **服务器管理**：通过独立的一级导航管理 ID 服务器和中继服务器，将查询结果显示为表格、状态或数值，并支持读取修改后的设置。
- **个人连接与登录会话**：用户可查看名下设备的活动连接、结束连接记录以及自己的登录会话，并终止自己有权管理的连接或登录。
- **WebClient v2**：使用 RustDesk 1.5.3 官方浏览器客户端及原有远程操作栏，提供鼠标、键盘、显示器切换和全屏功能。桌面、文件传输、摄像头、终端和管理员终端分别显示在标签页中，切换标签时会保留已有连接。
- **地址簿**：同一个页面内管理地址簿分类及其中的设备。原有数据保留。
- **普通组**：成员只能在 RustDesk 客户端中查看自己的账户及设备。
- **共享组**：成员可以在 RustDesk 客户端中查看同组其他成员及其设备。
- **公共锚点组**：成员只能看到自己和管理员指定的公共成员及其设备。即使组内的某位成员是系统管理员，其 RustDesk 客户端也遵守相同的可见范围。管理员在后台仍可维护所有设备。公共成员可以随时修改。
- **个人群组**：所有用户都可通过“我的群组”创建普通组、共享组或公共锚点组，查看自己创建或加入的群组及成员，并管理自己创建的群组及其成员。管理员通过独立的“用户分组”页面管理全部群组，管理操作在服务端检查群组归属。
- **个人审计记录**：普通用户可以分别查看自己发起的远程连接、其他设备连接自己设备的记录，以及与本人设备有关的文件传输记录。日志记录连接方和被连接方的设备 ID、设备名称、账户和连接时间；原有记录会在读取时尽可能补充信息。
- **群组成员**：一个用户可以保留主要分组并加入其他分组。管理员可批量添加、移除或替换成员。
- **OIDC/SSO**：可以为每个身份认证服务指定自动加入的一个或多个分组。用户通过该服务登录后自动加入。
- **联系人**：A 添加 B 为联系人后，B 即可在共享设备页面查看 A 的全部设备，无须确认，也不会自动向 A 共享 B 的设备。A 可以随时撤销共享。
- **共享设备**：集中显示通过联系人、共享组和公共锚点组公开给自己的设备。支持按共享来源筛选、搜索并显示全部共享设备；同一设备只显示一次，并标明全部来源。
- **WebClient v2**：在 `/webclient2/` 连接 RustDesk 设备，可以选择共享设备，并在 WebRTC 直接连接和 WebSocket 中继之间切换。在 RustDesk 的密码窗口勾选“记住密码”后，浏览器会将经过加盐处理的认证凭据保存在 `localStorage` 中，下次连接同一服务器上的同一设备时自动尝试认证。连接设置中可以清除当前设备保存的密码。请仅在可信任的浏览器上启用密码记忆。 官方 WebClient 采用 GNU AGPL v3 许可证，详见 [许可证](resources/web/LICENCE) 和 [RustDesk 1.5.3 官方源码](https://github.com/rustdesk/rustdesk/tree/1.5.3)。
- **安全审计**：保存连接双方账户和设备、连接认证方式、双重认证方式、文件传输连接编号和安全告警。
- **日志管理**：管理员可分别设置连接记录、文件传输、安全告警、登录、管理操作、结束连接记录、设置修改历史、消息发送结果、失败事件以及服务器运行日志的保存期限；支持定时清理、手动预览和按类别清理。详细说明见 [日志保留与清理](docs/LOG_RETENTION.md)。
- **设备安全策略**：管理员可设置设备 ID 白名单、IP 白名单和可信设备有效期。策略分配后，客户端通过心跳请求自动取得相应设置。WebRTC 开关由客户端本地设置控制。

群组和联系人只控制 API 返回哪些账户与设备。即使某个设备未出现在列表中，用户在获得设备 ID 和必要的连接凭据后，仍可由 RustDesk 客户端直接发起连接。

## 运行环境

建议使用 Go 1.23 或更新版本。运行中的 API 仅支持目标数据库已启用 TimescaleDB 的 PostgreSQL。旧 SQLite、MySQL、MariaDB 只作为离线迁移来源。启动前请按 [TimescaleDB 升级说明](docs/UPGRADE.md) 准备目标并配置连接。

在服务器上执行：

```bash
git clone https://github.com/HSOS6Miyabi/rustdesk-api.git
cd rustdesk-api
cd resources/web/js
npm ci
npm run build
cd ../../..
go build -o apimain ./cmd/apimain.go
mkdir -p data runtime
./apimain
```

默认 HTTP 端口为 `21114`。首次启动时，会在服务端日志显示管理员 `admin` 的初始密码。登录后请立即修改密码，也可以运行 `./apimain reset-admin-pwd 新密码`。

打开 `http://服务器地址:21114/_admin/` 进入控制台。公网部署请通过 HTTPS 访问。

Docker 构建前也需要先运行上面的 `npm ci` 与 `npm run build`，以生成 WebClient v2 连接组件。使用 GitHub Release、GHCR 或 Docker Hub 的正式发行镜像时，所需网页文件已包含在发布内容中。

Docker 构建与运行。先在目标数据库启用 TimescaleDB，把连接设置写入权限为 `0600` 的本地 `rustdesk-api.env`，不得提交密码：

```dotenv
RUSTDESK_API_GORM_TYPE=postgresql
RUSTDESK_API_POSTGRESQL_HOST=db.example.com
RUSTDESK_API_POSTGRESQL_PORT=5432
RUSTDESK_API_POSTGRESQL_USER=rustdesk_api
RUSTDESK_API_POSTGRESQL_PASSWORD=<本地填写>
RUSTDESK_API_POSTGRESQL_DBNAME=rustdesk_api
RUSTDESK_API_POSTGRESQL_SSLMODE=verify-full
```

TCP 默认校验数据库证书及主机名，目标需提供受信证书。systemd 安装可通过 `/etc/rustdesk-api/timescale.env` 读取同一组变量。挂载的 `/app/data` 保存运行配置和文件，不是数据库。

```bash
docker build -t rustdesk-api .
docker run -d --name rustdesk-api -p 21114:21114 \
  --env-file ./rustdesk-api.env \
  -v "$PWD/data:/app/data" \
  --stop-timeout 75 --restart unless-stopped rustdesk-api
```

正式镜像同时发布到 GitHub Container Registry（GHCR）和 Docker Hub。两处均提供 Linux AMD64、ARM64 版本，并使用相同的发行版本号和 `latest` 标签：

```bash
docker pull ghcr.io/hsos6miyabi/rustdesk-api:v3.0.0-api.157
docker pull kenvix/rustdesk-api:v3.0.0-api.157
# 使用 Docker Hub 的最新正式版本
docker pull kenvix/rustdesk-api:latest
```

使用仓库的 `docker-compose.yaml` 时，可以选择镜像来源：

```bash
RUSTDESK_API_IMAGE=kenvix/rustdesk-api:v3.0.0-api.157 docker compose up -d
```

镜像内容和数据目录保持一致；升级时继续挂载 `/app/data`。

详细配置见 [部署与配置](docs/DEPLOYMENT.md)，接口说明见 [API 使用说明](docs/API.md)。

系统管理员可以从“系统管理 → 设置中心”查看全局配置的用途、当前运行值和来源，启用网页覆盖，并在重启后应用修改。网页覆盖值优先于环境变量。

维护与接手资料：

- [控制台与服务器管理](docs/CONSOLE_MANAGEMENT.md)、[设置中心](docs/SETTINGS_CENTER.md)和[完整配置参考](docs/CONFIG_REFERENCE.md)
- [分支功能差异](docs/FORK_CHANGELOG.md)和[上游合并步骤](docs/UPSTREAM_SYNC.md)
- [版本兼容性](docs/COMPATIBILITY.md)、[性能测试方法](docs/PERFORMANCE_TESTING.md)和[开发交接](docs/HANDOFF.md)

## 与 RustDesk Server 配合使用

在 `conf/config.yaml` 中填写 ID 服务器、中继服务器、公钥和 API 访问地址。启用 `MUST_LOGIN=Y` 时，请为 API 和 RustDesk Server 设置相同的 `RUSTDESK_API_JWT_KEY`，并在重启后保留原来的密钥。登录会话管理和有效期设置见 [登录会话说明](docs/login-sessions.md)。

服务器原有的 `MUST_LOGIN` 设置不受联系人和群组可见范围影响。需要所有连接都先登录时，再将其设置为 `Y`。

## 更新现有安装

从旧存储升级时先完成 TimescaleDB 导入和核对，再启动新版本。不要把已有站点指向一个空库。新版本不会自动降级到旧驱动。

## 构建、测试及发布

GitHub Actions 检查 Go 后端、浏览器交互、真实 HTTP 接口、数据库兼容性和页面布局。通过验证的 `master` 提交由 [正式版本发布工作流](https://github.com/HSOS6Miyabi/rustdesk-api/actions/workflows/verify-release.yml) 分配新的发行标签。发布流程会创建版本标签，重新执行测试，再生成 Linux AMD64、Linux ARM64、Windows AMD64 安装包，并将多架构 Docker 镜像同时发布到 GHCR 和 Docker Hub。

查看 [维护说明](docs/MAINTENANCE.md) 了解测试和升级过程。

## 许可证

沿用上游仓库的许可证及第三方组件各自的许可证。WebClient v2 复用本仓库已有的开源网页连接代码。

## 扩展功能

当前代码包含附加群组与所有用户共享地址簿、官方客户端 `--assign`、`--deploy` 接口、可选设备登记管理、设备与用户及设备组三级策略、活动连接管理和独立 API 管理令牌。后续修改通过独立拉取请求进行审核，正式发行仍按批准后的版本流程操作。

- [功能完成情况](docs/FEATURE_MATRIX.md)
- [API 使用说明](docs/API.md)
- [实施台账](docs/IMPLEMENTATION_LEDGER.md)
- [接手开发指南](docs/HANDOFF.md)
- [测试与升级说明](docs/TESTING.md)

## 邮件与地址簿增强

当前正式版本支持地址簿 CSV 导入导出和回收站恢复、SMTP 邮件服务、用户密码恢复以及成员邮件邀请。相关页面包括“地址簿”“地址簿回收站”“SMTP 邮件服务”和“成员邮件邀请”。使用 SMTP 密码时，需要设置 `RUSTDESK_API_MAIL_ENCRYPTION_KEY`，完整配置参见 [部署与配置](docs/DEPLOYMENT.md)。

## 连接记录备注

管理员可在“全部连接记录”中为历史远程连接添加备注，记录用途和处理过程。连接记录导出 CSV 时也包含备注，方便日常归档。

## 双重认证

个人设置中支持可选的 TOTP 动态验证码和六个一次性恢复码。启用后，官方 RustDesk 客户端与 Web 管理控制台的密码登录都需要进行双重认证。服务器需要配置持久化的 `RUSTDESK_API_MAIL_ENCRYPTION_KEY`，详情参见 [升级说明](docs/UPGRADE.md)。

## 邮箱验证码登录

可选启用邮箱登录验证。管理员配置 SMTP 后，用户可以在“个人设置”中完成邮箱绑定，后续密码登录会收到一次性验证码。若同时启用了 TOTP，将优先使用身份验证器。新安装默认不需要邮箱验证码。

## 多中继服务器

当前版本支持在 Web 管理控制台配置多个中继节点，并为每个节点设置优先使用的 IP 网络范围。`hbbs` 可以从 API 定期同步配置，在可用中继之间进行自动选择，并在节点断开连接时选择其他可用节点。具体设置参见 [部署说明](docs/DEPLOYMENT.md)。

## GeoLite2 国家级中继选择

为中继节点添加 `JP`、`US` 等国家代码后，hbbs 可以结合本地 GeoLite2 Country CSV，自动判断客户端 IP 所属国家并选择合适的中继节点。精确 CIDR 范围仍具有更高优先级。参见 [部署说明](docs/DEPLOYMENT.md)。

## 远程控制角色

开发分支支持官方 RustDesk 客户端的 14 项会话控制权限，可为设备、用户或设备组分配控制角色。管理员通过网页选择每项操作的“沿用设备设置”“禁止”或“允许”。启用时，hbbs 会在连接协商时向客户端传送生效角色。配置说明见 [部署文档](docs/DEPLOYMENT.md)。

## 管理员分级角色

可为团队成员分配多个管理角色，并逐项选择允许操作的后台功能。指定用户或用户组的角色可以限制用户与设备目录的查看范围。现有系统管理员拥有全部管理权限，普通成员默认不拥有后台管理权限。

管理页面新增“管理员角色”和“管理员角色分配”，详情参见 [API 说明](docs/API.md)。

## 可选的服务器连接访问规则

管理员可以通过“连接访问规则”设置哪些成员和用户组允许连接哪些设备。hbbs 可在普通连接和中继连接开始时请求 API 检查登录会话与设备访问权限。默认不启用，原有客户端可以继续使用。启用方法参见 [部署说明](docs/DEPLOYMENT.md)。


## 多平台客户端安装文件与自动化管理

当前管理控制台提供“客户端安装包构建”，可以选择 RustDesk 的正式发行版本，创建 Windows、Linux、macOS 的 x64/ARM64 安装文件任务。还可以直接使用本地 EXE、DEB 或 DMG 文件，由浏览器生成配置后的下载文件，全程不上传安装文件，也不计算 SHA-256。Windows 文件名包含服务器配置，Linux 和 macOS 提供附带配置脚本的 ZIP。详见 [客户端构建器说明](docs/CLIENT_BUILDER.md)。

管理员还可以创建独立 API 令牌、管理远程控制权限、编辑设备安全策略、批量维护共享关系及设备登记，并通过“邮件事件通知”选择需要提醒的操作。完整接口和启用方法见 [API 文档](docs/API.md) 及 [部署说明](docs/DEPLOYMENT.md)。

当前正式版本 `v3.0.0-api.157` 的数据库迁移版本为 **294**。正式 SMTP、真实跨系统客户端连接及生产数据库恢复演练应在各自部署环境完成，方法见 [测试说明](docs/TESTING.md) 和 [数据库备份与恢复](docs/DATABASE_BACKUP_RESTORE.md)。

数据库迁移、备份和恢复方法见 [数据库备份恢复说明](docs/DATABASE_BACKUP_RESTORE.md)。
### 迁移到 PostgreSQL

如果当前使用 MySQL、MariaDB 或 SQLite，可以通过仓库自带的 `scripts/convert_to_postgres.py` 生成 PostgreSQL 导入文件。详细操作见 [从 MySQL 或 SQLite 迁移到 PostgreSQL](docs/DATABASE_MIGRATION_TO_POSTGRES.md)。请先备份原数据库，并在新的空数据库中验证迁移结果。


## 个人事件推送与 GeoIP

用户可在控制台的“消息推送”页面添加 MessagePusher、SMTP 邮件和 Server酱渠道，并分别选择订阅事件。设备、连接和审计事件由后台异步发送。管理页面显示的 IP 地址将附注本地 GeoIP 查询结果。部署设置、事件说明及接口参见 [消息推送与 IP 地理位置](docs/PUSH_NOTIFICATIONS.md)。

历史开发与发行检查记录：[2026 年 11 月交接快照](docs/HANDOFF_SNAPSHOT_2026-11-09.md)、[T001–T022 逐项检查记录](docs/TASK_VERIFICATION_RECORD.md) 与 [实施台账](docs/IMPLEMENTATION_LEDGER.md)。

> SSE 事件订阅和自定义 HTTP JSON 推送的设置、接口示例及安全说明见 [消息推送文档](docs/PUSH_NOTIFICATIONS.md)。
