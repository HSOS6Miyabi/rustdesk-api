# 更新现有安装

## 数据库迁移版本 293

API 启动时自动为 `password_reset_tokens`、`totp_login_challenges` 和 `email_code_challenges` 增加 `account_state` 字段，用于将短期认证请求与发起请求时的账户凭据关联。原有账户、登录会话、设备和认证配置保持不变。升级前已签发的密码恢复链接和未完成的双重认证请求需要重新发起。部署前请备份数据库与配置；如需恢复至较早版本，应使用升级前的数据库备份。

## 升级到 v3.0.0-api.127

数据库迁移版本更新为 **292**。API 启动时会检查数据库表、字段与索引，缺少时自动执行迁移，并保留已有的 OIDC/SSO 配置、账户、设备和登录会话。管理控制台现在可以跨标签页保存登录信息；API 暂时不可用时可重新连接。新安装默认使用 30 天登录有效期，已有安装继续使用原来的配置。开启 RustDesk 强制登录时，API 与 hbbs 必须使用相同且持久保存的 JWT 密钥。详见 [登录会话与数据库升级](login-sessions.md)。

## 升级到 v3.0.0-api.114

本次更新完善个人设置的桌面与手机布局，并增加 Passkey 注册、登录、查看和移除。管理员可以按照账户管理权限修改用户资料、重设密码、清除双重认证。重设密码与清除双重认证后，目标用户已有登录会话将失效。控制台已经对管理员和普通用户能够访问的全部页面开展多种窗口尺寸的截图检查。

数据库迁移版本更新为 **291**。程序启动时将新增 `user_passkeys`、`user_passkey_handles`、`user_passkey_challenges` 三张表，保留原有账户、设备、地址簿、会话和审计记录。使用 Passkey 时，应通过 HTTPS 域名访问控制台；本机开发可使用 localhost。反向代理应保留浏览器访问时的 Host。更换域名后，需要在新域名下重新注册 Passkey。操作说明见 [Passkey 与账户管理](PASSKEY_AND_ACCOUNT_MANAGEMENT.md)。

本版本包含 v3.0.0-api.113 新增的日志归档、各类日志保存期限及手动清理功能，原有数据库中的清理策略继续生效。升级前请备份数据库、密钥、配置以及需要长期保存的日志归档；部署后检查 [日志保留与清理](LOG_RETENTION.md) 及管理控制台的相关设置。

## 升级到 v3.0.0-api.111

本次更新增加多字段用户和设备搜索、共享设备详情，以及覆盖全部分页记录的表格排序。一级导航分类可以分别折叠并记住展开状态；设备白名单支持搜索并选择多个设备，同时允许填写尚未登记的外部设备 ID。

数据库迁移版本保持 **290**，部署方式及数据表无需调整。升级前请备份数据库、配置和加密密钥；更新程序后重新启动 API 并刷新浏览器网页。涉及共享设备的查询会继续检查当前账户的访问权限。详细功能及测试说明参阅 [功能清单](FEATURE_MATRIX.md) 与 [测试说明](TESTING.md)。

## 升级到 v3.0.0-api.110

安装包构建器支持从 RustDesk 官方正式发行版选择多个客户端版本，并可在浏览器内使用本地 EXE、DEB、DMG 生成带服务器配置的文件。浏览器本地处理时，原始文件不会上传到 API，也不计算 SHA-256。Linux 与 macOS 通过 ZIP 附带安装和配置脚本。

数据库迁移版本仍为 **290**，无需新增数据库表。升级前备份数据库、启动配置和密钥。旧版客户端的服务器配置方式可能不同，使用相应版本时应在目标系统检查配置能否生效。详细操作见 [客户端安装文件制作说明](CLIENT_BUILDER.md)。


## 升级到 v3.0.0-api.109

本次更新完善个人地址簿和相关设置的编辑操作，并增加前端 HTTP 接口回归测试。数据库迁移版本保持 **290**。请按照原有流程备份数据库和加密密钥，升级后重新启动 API 并刷新网页。保存地址簿条目时，服务端会保留请求中未提交修改的字段。

## v3.0.0-api.108 的界面更新

本次更新改进了管理控制台与 WebClient 的界面，数据库迁移版本继续为 **290**。升级前请备份数据库和加密密钥，更新后重新启动 API 并刷新浏览器网页。

普通用户使用“我的设备”管理自己拥有的设备；拥有管理权限的账户可以在“设备管理”查看相应设备。管理导航支持折叠，表格可按当前页的字段排序。服务器管理按具体功能填写参数，WebClient 的网页全屏和显示器全屏可以独立选择和退出。



升级前请备份 API 数据库以及 RustDesk 服务端设备注册数据库。保存 ID 服务器身份密钥、公钥及相关环境配置。

## 数据库更新

API 启动时自动为以下内容创建或增加字段：

- `device_deployments`：严格登记模式的设备信息。
- `peers.note`：设备备注。
- `address_books.note`：地址簿条目备注。

原有账户、设备、地址簿、群组、审计及策略记录保持不变。SQLite、MySQL 和 PostgreSQL 都使用 GORM 迁移结构。

## 默认配置

`app.require-device-deployment` 默认值为 `false`。未启用时设备注册方式与此前相同，客户端 `--deploy` 得到 `NOT_ENABLED`。

如需启用严格登记：

API 与 Server 都可以通过相同的环境变量设置：

```bash
export REQUIRE_DEVICE_DEPLOYMENT=Y
export RUSTDESK_API_INTERNAL_KEY="替换为随机且保密的内部通信密钥"
```

或者在 API 中使用 YAML 配置：

```yaml
app:
  require-device-deployment: true
  internal-key: "替换为随机且保密的内部通信密钥"
```

RustDesk Server 设置：

```bash
export REQUIRE_DEVICE_DEPLOYMENT=Y
export RUSTDESK_API_INTERNAL_KEY="与 API 一致的内部通信密钥"
export RUSTDESK_API_INTERNAL_URL="http://127.0.0.1:21114/internal/v1/device/authorize"
```

严格登记模式只应在 API 可访问且两边配置完成后启用。正式升级前使用测试设备验证注册和登录。

在独立主机部署时，应更换内部接口地址并限制访问来源。

## 发布

普通提交和版本标签不会自动创建 Release。完成里程碑后在标签上手动运行 GitHub Actions，并明确启用 `milestone_release`。

## 新增管理数据

新版本通过 GORM 自动建立以下表：

- `device_policy_user_assignments`：用户策略分配。
- `device_policy_group_assignments`：设备组策略分配。
- `device_active_connections`：最近上报的活动连接。
- `device_disconnect_requests`：管理员发出的结束连接请求及处理状态。
- `api_tokens`：独立管理令牌及撤销记录。

`device_policies.status` 用于启用或停用策略。历史策略默认启用，原有直接设备分配保持有效。

普通账户会话令牌和 API 管理令牌分别保存。升级后可在“API 管理令牌”页面按需创建新的自动化令牌。已有账户登录方式不改变。

## 地址簿数据恢复和邮件功能

数据库自动为 `address_books` 增加 `deleted_at` 字段。删除单个条目时记录删除时间；旧数据继续正常显示。删除整个地址簿分类会清除其所有相关条目，恢复操作需在分类仍然存在时进行。

新增表：`smtp_settings`、`password_reset_tokens`、`user_invitations`。这些表不会修改原有账户密码和群组关系。

若使用 SMTP 账号密码，启动 API 前设置：

```bash
export RUSTDESK_API_MAIL_ENCRYPTION_KEY="更换为长期保存的随机密钥，至少16个字符"
```

同一安装应长期保留此值，备份恢复时需要一起恢复。SMTP 密码仅以加密内容保存，重新配置密码时才会替换。邮件设置的 `base_url` 需要填写用户能实际访问的 Web 控制台地址，例如 `https://remote.example.com`。

忘记密码和邀请账户依靠 SMTP 发送邮件。未设置 SMTP 时，原有用户仍可通过已启用的登录方式访问系统。

## 连接记录备注

`audit_conns` 新增 `note` 和 `note_updated_by`。历史记录的备注默认为空，原有连接时间、身份信息及导出功能保留。管理员可在“全部连接记录”添加和查询备注。

## TOTP 双重认证

数据库自动新增 `user_totps`、`totp_recovery_codes`、`totp_login_challenges`。原有用户默认不启用 TOTP，已安装的普通客户端可继续登录。

如需启用身份验证器，在服务器设置并保存 `RUSTDESK_API_MAIL_ENCRYPTION_KEY`，例如：

```bash
export RUSTDESK_API_MAIL_ENCRYPTION_KEY="替换成至少32个随机字符的长期加密密钥"
```

该密钥同时用于加密 SMTP 密码和 TOTP 密钥。即使暂时不使用 SMTP，TOTP 仍需要此环境变量。备份数据库时应同时保存密钥，避免升级后无法验证已有的身份验证器。

用户在 Web 控制台“个人设置”中启用 TOTP、输入验证码并妥善保存六个恢复码。

## 可选邮箱验证码登录

数据库增加 `email_login_settings`、`email_code_challenges`，迁移版本为 275。原有账户默认不启用邮箱验证码，现有密码登录保持有效。

管理员在“SMTP 邮件服务”中设置邮件服务器，普通用户在“个人设置”中确认自己的账户邮箱，并选择“发送邮箱验证码并启用”。需要真实发送邮件才能完成绑定。

启用 TOTP 的用户优先使用 TOTP。若用户更改了账户邮箱，需要在个人设置重新验证该邮箱后才能继续使用邮箱验证码登录。

## 多中继服务器

API 数据库自动增加 `relay_nodes` 表，新增国家代码字段后的迁移版本为 277。已有服务器和设备记录不会更改。

管理员可以在 Web 控制台“中继节点管理”中增删节点。如果不需要集中管理多个中继，可以不配置任何节点，继续使用原有 `hbbs -r` 参数。

启用自动同步时，在 `hbbs` 环境中配置：

```bash
export RUSTDESK_API_RELAY_NODES_URL="http://127.0.0.1:21114/internal/v1/relay/nodes"
export RUSTDESK_API_INTERNAL_KEY="与 API 一致的内部访问密钥"
export RUSTDESK_API_RELAY_SYNC_SECONDS=30
```

建议将 API 内部接口放在受保护的网络中。多台服务器之间通信应使用 HTTPS。默认 30 秒同步一次，允许配置 10 至 3600 秒。动态配置全部清除后将恢复原有中继地址设置。

## GeoLite2 Country CSV 地理位置识别

仅使用国家级节点偏好时需要此项设置。获取官方 [GeoLite2 Country CSV](https://dev.maxmind.com/geoip/docs/databases/city-and-country/)，解压后将以下三个文件放在 hbbs 可读取的同一目录：

- `GeoLite2-Country-Locations-en.csv`
- `GeoLite2-Country-Blocks-IPv4.csv`
- `GeoLite2-Country-Blocks-IPv6.csv`

为 hbbs 设置：

```bash
export RUSTDESK_GEOIP_CSV_DIR="/opt/rustdesk/geoip"
```

重启 hbbs 后自动读取数据。更新 GeoLite2 文件后，可通过原有的本地服务端控制接口发送 `reload-geo`，无需重启服务端。

没有提供 Country CSV 时，系统保持原有 CIDR 规则和中继选择功能。GeoLite2 Country CSV 数据的下载及使用应遵守 MaxMind 的授权要求。

## 远程控制角色

API 数据库迁移版本为 278，自动增加 `control_roles` 与 `control_role_assignments`。原有设备和账户默认无控制角色分配，会继续使用现有远程会话权限设置。

若需要让 hbbs 在连接协商时下发控制角色，增加以下环境变量：

```bash
export RUSTDESK_API_CONTROL_ROLE_URL="http://127.0.0.1:21114/internal/v1/control/permissions"
export RUSTDESK_API_INTERNAL_KEY="与 API 配置相同的内部通信密钥"
export RUSTDESK_API_CONTROL_CACHE_SECONDS=5
```

使用 Docker 或不同服务器时，需要把同步 URL 换成 hbbs 实际可访问的 API 内部地址。可在 Web 管理界面“远程控制角色”和“远程控制角色分配”中创建角色并指定应用范围。

## 管理员分级权限

数据库迁移版本为 279，新增 `admin_roles` 和 `admin_role_assignments`。原有系统管理员保留 `is_admin=true` 和全部管理功能，普通用户不会自动获得管理权限。

管理员在“管理员角色”中创建角色、勾选操作权限，再通过“管理员角色分配”将角色分配给指定成员。

如果需要限制查看范围，选择“指定用户组”或“指定用户”，并填写对应编号。限定范围目前适用于用户目录、设备目录的查看操作。需要编辑或删除等操作时选择全局角色并勾选相应权限。

成员丢失双重认证凭据时，具备相应权限的管理员可以在“用户账户”中选择“重置双重认证”，系统会清除原有第二因素及登录会话。

## 可选的服务器连接访问规则

API 数据库迁移版本为 280，新增 `access_rules`。旧的账户、设备和群组资料保持不变。新安装默认没有连接规则，且 hbbs 不会主动启用严格模式。

管理员先在“连接访问规则”中建立许可，确保需要远程连接的用户能够访问对应设备。完成后在 hbbs 环境中设置：

```bash
export RUSTDESK_API_CONNECTION_ACCESS_URL="http://127.0.0.1:21114/internal/v1/connection/authorize"
export RUSTDESK_API_INTERNAL_KEY="与 API 一致的密钥"
```

启用严格模式需要客户端使用有效的账户登录令牌，并且目标设备已在 API 中登记。API 不可用时新的严格模式连接会被拒绝。关闭模式只需取消 `RUSTDESK_API_CONNECTION_ACCESS_URL` 并重启 hbbs。

单台服务器可使用本地地址；Docker 或独立服务器部署必须使用 hbbs 实际可访问的 API 地址。跨服务器部署推荐使用受保护的网络或 HTTPS。


## 数据库版本 281：邮件事件通知与扩展设备策略

数据库版本 281 使用 GORM 增加 `notification_settings` 与 `notification_deliveries`，同时为现有 `device_policies` 表增加远程连接和安全选项字段。已有策略的新增字段默认为空，保留原有行为。

升级前需备份数据库和 `RUSTDESK_API_MAIL_ENCRYPTION_KEY`。升级后先检查账户与设备数量，确认旧策略、审计记录和历史地址簿能够正常查询，再通过管理控制台创建一条测试策略，检查客户端心跳响应。邮件通知默认关闭，可以先使用本地测试邮箱确认发送功能。

管理员可在“邮件事件通知”页面指定收件人和通知事件。发送记录用于确认成功、重试或失败状态。实际 SMTP 服务商验证、旧数据库备份升级和回退仍需在正式部署环境进行。


## 数据库版本 282：客户端安装程序配置及任务记录

数据库版本 282 升级时新增 `client_build_profiles` 和 `client_build_tasks` 两张表，分别用于保存客户端服务器配置和构建任务历史。升级不会修改已有用户、设备、群组、地址簿及审计记录。

管理员在“客户端安装包构建”页面准备 Windows、Linux、macOS 的官方客户端文件。数据库保存配置、SHA-256 和任务状态，生成的安装程序默认存放于 `data/client-builds`。升级与备份时，应同时保留数据库和该目录。普通服务器运行和 Docker 挂载方式见 [客户端构建器说明](CLIENT_BUILDER.md)。

自动化模拟升级已覆盖 SQLite、MySQL 8.4 与 PostgreSQL 16，并检查旧设备策略及审计记录。临时 SQLite、MySQL 8.4、PostgreSQL 16 已通过数据库升级及备份恢复检查。正式部署前仍需使用实际数据库备份执行恢复演练，步骤见 [数据库备份恢复说明](DATABASE_BACKUP_RESTORE.md)。

## 数据库版本 285：审计记录清理索引

本次升级会为连接、文件、告警、登录和操作审计记录的创建时间建立索引。历史记录较多时，首次启动可能需要更长时间创建索引。升级前应先备份数据库。

默认 SQLite 数据库启用 WAL 日志模式，以改善查询与写入同时进行时的表现。正常停止 API 后，程序会等待已接受的通知事件保存完成，然后关闭数据库连接。备份 SQLite 数据库时，应先停止 API 服务，确认写入进程已经退出，再复制数据库文件。

系统会分批清理超过保存期限的审计记录，以缩短每次删除操作占用数据库的时间。

## 数据库版本 286：通知事件保存与后台任务停止

数据库版本 286 新增 `push_event_outboxes` 和 `notification_event_outboxes`，分别保存已经接受、尚待处理的设备事件和管理员邮件事件。程序处理事件并生成发送记录后，删除对应的暂存记录。新表只在订阅相应通知时有新的事件写入。

升级前先备份数据库。更新 API 后，程序会自动创建新表；旧的设备、用户、策略、地址簿及通知发送记录保持不变。后台任务在启动时会读取未完成的事件，继续生成发送记录。升级后可以在测试环境分别触发一条设备事件和一条管理员通知，再重启 API，检查发送记录是否保留。

正常停止 API 时，程序会等待已经接受的设备在线状态事件处理完成，并通知后台任务停止，然后关闭数据库连接。如果后台任务在限定时间内未能结束，程序会记录错误并避免主动关闭仍在使用的数据库连接。SQLite 备份仍应在服务进程完全退出后进行。

## 数据库版本 287：通知发送记录自动清理

升级后，管理员可以在“日志保留设置”页面分别设置个人推送和管理员邮件的成功记录、失败记录保存期限。成功记录默认保存 30 天，失败记录默认保存 90 天；填写 0 可长期保留。原有五类审计记录继续使用各自的期限设置，默认永久保留。

升级前请备份数据库。程序会为历史记录保存策略增加四个字段。清理任务在启动时运行一次，以后每天执行一次，每批最多删除 500 条过期记录。处于等待发送、重试、发送中或暂停状态的通知不会被自动删除。通知事件暂存记录在成功生成发送记录后删除，未完成的事件会保留，供重新启动后继续处理。

## 数据库版本 288：多实例事件处理

事件暂存表新增任务处理期限字段。在一台服务器上运行一个 API 实例时，无需额外配置，通知处理仍由新事件直接唤醒。

如果多个 API 实例连接同一个数据库，可在每个实例设置 `RUSTDESK_API_SHARED_EVENT_WORKERS=1`。各实例处理暂存事件前会先在数据库中认领记录，避免不同实例同时处理同一条事件；异常退出后的记录可在认领期限结束后继续处理。共享模式每五秒检查一次其他实例写入的事件，单实例默认模式不执行这一检查。多个实例应使用相同的数据库和通知渠道配置。

启用共享处理前，请备份数据库，并确保所有 API 实例已经升级到包含此字段的版本。升级过程中避免旧版本和新版本并行处理同一个事件暂存表。

## 数据库版本 289：全局设置中心

新增 `system_setting_overrides`、`system_setting_revisions` 与 `system_setting_histories`。应用设置在数据库中保存，启动设置独立保存在 `data/settings-bootstrap.json`。首次升级后默认没有网页覆盖，仍使用现有环境变量和 YAML 配置。

修改网页覆盖后需要重新启动 API。正式服务器升级之前，应备份数据库、启动设置文件和使用的密钥，并验证旧数据库恢复流程。

## 数据库版本 290：共享通知事件处理

事件暂存表新增认领者标识。多个 API 实例共用数据库时，当前认领者才可修改失败状态或删除记录。处理期限结束后，其他实例可以接续处理。新增失败状态和重试时间的记录会在原有迁移流程中创建。

升级后应检查长期积压的通知、SMTP 和个人推送队列，并按照 [性能测试说明](PERFORMANCE_TESTING.md) 验证处理和恢复流程。

## v3.0.0-api.107 升级说明

本版本对应数据库迁移版本 **290**，更新内容包括全局设置中心、通知事件恢复、多实例通知处理、设备策略缓存与安装包任务管理。

从 `v3.0.0-api.106` 升级时，程序会在启动阶段将数据库从迁移版本 288 更新到 290。新增的设置表初始为空，原有 YAML 和环境变量仍然有效。管理员可以通过 `/_admin/` 的“系统管理 → 设置中心”查看配置的当前运行值、来源和修改状态。启用网页覆盖后，需要重新启动 API 才能生效。

升级前应备份 SQLite、MySQL 或 PostgreSQL 中的业务数据、`conf/config.yaml`、RustDesk Server 身份密钥及 SMTP、TOTP 和推送服务所用的加密密钥。若已有 `data/settings-bootstrap.json`，还要备份该文件及其上一版配置。修改数据库地址之前，应先在目标数据库恢复原有数据并通过连接测试。

Docker 部署使用 `ghcr.io/hsos6miyabi/rustdesk-api:v3.0.0-api.107`，并将 `/app/data` 挂载到可长期保存的目录。将容器停止期限设置为至少 75 秒，以便 HTTP 请求和后台任务正常结束。

程序不自动将旧数据库的数据迁移到新的数据库服务器。需要回退到旧版本时，应先检查迁移版本差异，必要时恢复升级前的数据库备份。多实例运行时，分别重新启动各 API 实例，并核对通信密钥与配套 RustDesk Server 设置。

升级步骤与测试方法见 [设置中心使用说明](SETTINGS_CENTER.md)、[备份恢复说明](DATABASE_BACKUP_RESTORE.md) 和 [性能测试说明](PERFORMANCE_TESTING.md)。
