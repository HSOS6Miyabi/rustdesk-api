# 部署与配置

## 1. 运行 API

API 默认监听 `21114`。在 `conf/config.yaml` 中修改 `gin.api-addr`，可以指定其他监听地址。运行数据库须启用 TimescaleDB 扩展。仍须持久保存应用的 data 目录（启动配置及应用文件）；旧 SQLite 仅作为离线迁移来源。

执行：

```bash
go mod download
go build -o apimain ./cmd/apimain.go
mkdir -p data runtime
./apimain
```

首次运行后，打开 `http://服务器地址:21114/_admin/`，使用 `admin` 和启动日志中的初始密码登录。建议在反向代理服务器上配置 HTTPS。

## 2. 配置 RustDesk 服务器

在 `conf/config.yaml` 中填写：

```yaml
rustdesk:
  id-server: "desk.example.com:21116"
  relay-server: "desk.example.com:21117"
  api-server: "https://api.example.com"
  key: "这里填写服务器公钥"
  personal: 1
jwt:
  key: "请填写至少32位随机字符串"
```

也可使用环境变量 `RUSTDESK_API_RUSTDESK_ID_SERVER`、`RUSTDESK_API_RUSTDESK_RELAY_SERVER`、`RUSTDESK_API_RUSTDESK_API_SERVER` 和 `RUSTDESK_API_JWT_KEY`。

使用配套 RustDesk Server 时，将相同的 `RUSTDESK_API_JWT_KEY` 配置给服务端，使服务器能够验证用户登录令牌。可通过 `MUST_LOGIN=Y` 要求设备连接前登录。默认 `MUST_LOGIN=N`。

### 服务器管理的部署条件

系统管理员可以在独立的“服务器管理”页面查询 `hbbs` 和 `hbbr` 的设置。API 通过本机回环地址访问 `hbbs` 的控制端口（默认 `127.0.0.1:21115`）和 `hbbr` 的控制端口（默认 `127.0.0.1:21117`）。端口分别由 `admin.id-server-port` 减 1 和 `admin.relay-server-port` 决定。

普通服务器部署时，API 与两个 RustDesk Server 进程应共享相同的网络空间。使用 Docker 时，可以让 API、`hbbs` 和 `hbbr` 共同使用 Linux 宿主机网络。若采用宿主机网络，应删除 Compose 配置中与之冲突的 `ports` 映射。请勿将本地管理接口转发到公网。

设备、用户、共享和审计记录仍通过 API 与数据库工作。服务器管理连接失败时，请检查服务进程、控制端口和容器网络。更多说明见 [控制台与服务器管理](CONSOLE_MANAGEMENT.md)。

## 3. 为 WebClient v2 配置 HTTPS 和 WebSocket

在浏览器中打开 `https://api.example.com/webclient2/` 后，可以使用设备 ID 连接 RustDesk 服务。网页登录后，页面会自动读取 ID 服务器、公钥和共享设备列表。

RustDesk 服务端使用 `21118` 端口提供 ID 服务器的 WebSocket，使用 `21119` 端口提供中继 WebSocket。浏览器通过 HTTPS 访问 API 时，WebSocket 也必须使用有效的 TLS 证书。可以在 Nginx 上设置两个 HTTPS WebSocket 代理入口：

```nginx
server {
    listen 443 ssl;
    server_name desk.example.com;
    ssl_certificate /etc/letsencrypt/live/desk.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/desk.example.com/privkey.pem;

    location = /ws/id {
        proxy_pass http://127.0.0.1:21118/;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header X-Real-IP $remote_addr;
        proxy_read_timeout 3600s;
    }

    location = /ws/relay {
        proxy_pass http://127.0.0.1:21119/;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header X-Real-IP $remote_addr;
        proxy_read_timeout 3600s;
    }
}
```

如果 RustDesk 服务端在另一台机器上运行，请将 `127.0.0.1` 替换为其内网地址，并确保 WebSocket 代理能够访问端口 `21118` 和 `21119`。证书路径应根据实际的域名与证书位置填写。

为保证来源 IP 的准确性，应限制服务器的 `21118` 和 `21119` 端口，仅允许受信任的反向代理访问。反向代理必须自行填写 `X-Real-IP` 请求头，避免使用外部请求中提供的值。

在 API 的 `conf/config.yaml` 中设置：

```yaml
rustdesk:
  id-server: "desk.example.com:21116"
  relay-server: "desk.example.com:21117"
  api-server: "https://api.example.com"
  ws-host: "wss://desk.example.com"
```

`ws-host` 用于生成 `wss://desk.example.com/ws/id` 和 `wss://desk.example.com/ws/relay` 两个连接地址。修改配置后重新启动 API。已有的设备 ID 与远程连接密码不受影响。

从源代码部署时，需要先构建网页连接组件：

```bash
cd resources/web/js
npm ci
npm run build
cd ../../..
```

GitHub Release、GHCR 和 Docker Hub 的正式发行镜像均包含已构建的网页文件。

## 4. Docker

使用仓库自带的 Dockerfile：

```bash
docker build -t rustdesk-api .
docker run --name rustdesk-api -d \
  -p 21114:21114 \
  -e RUSTDESK_API_RUSTDESK_API_SERVER=https://api.example.com \
  -v "$PWD/data:/app/data" \
  --restart unless-stopped rustdesk-api
```

也可以从 GHCR 或 Docker Hub 获取发行镜像，两处均支持 Linux AMD64 和 ARM64：

```bash
docker pull ghcr.io/hsos6miyabi/rustdesk-api:v3.0.0-api.129
docker pull kenvix/rustdesk-api:v3.0.0-api.129
```

使用本仓库的 Compose 配置时，默认从 GHCR 获取镜像。改用 Docker Hub 时执行：

```bash
RUSTDESK_API_IMAGE=kenvix/rustdesk-api:v3.0.0-api.129 docker compose up -d
```

正式版本也会发布 `latest` 标签。建议正式部署时明确指定版本号。管理员密码和数据库保存在挂载的数据目录中；升级容器时继续挂载同一个 `/app/data` 目录。

## 5. 群组和联系人

管理员在“用户分组”页面创建普通组、共享组或公共锚点组。创建公共锚点组后，打开“公共成员”选择需要对组员公开的账户。用户可通过主要分组或附加分组加入公共锚点组。

“批量管理成员”支持添加、移除及替换，成员变更后会影响下一次客户端请求。属于公共锚点组的管理员在 RustDesk 客户端也只看到自己和选中的公共成员及其设备。后台的管理员设备管理页面仍可查看全部设备。

任何用户都可以在“联系人”页面填写其他用户的用户名。添加后，自己的设备会展示在对方的“共享设备”页面。对方不需要接受邀请；撤销联系人后，相关设备从共享列表消失。通过其他方式得到设备 ID 的用户仍可按照原有 RustDesk 连接规则发起连接。

## 6. 个人群组和审计记录

所有用户都可以在“我的群组”页面创建群组，管理群组名称、成员和公共锚点成员。个人群组的创建者会自动加入该群组，并保留原来的主要分组。群组所有者只能编辑自己创建的群组，管理员可在独立的“用户分组”页面管理所有群组。

添加成员时可以填写已知用户的完整用户名。为防止用户通过群组管理接口查看其他群组的成员，个人群组的查找功能仅按完整用户名查询。普通用户无法通过接口修改管理员的群组成员关系。

“我的连接记录”展示用户主动连接远程设备和其他人连接自己设备的日志。“我的文件传输”展示本人设备参与的文件传输。历史日志会利用设备 ID 查询现有归属信息；新日志保存连接双方的信息，在设备更换归属后仍能显示原有记录。

## 7. OIDC / SSO

管理员在“OIDC / SSO”页面设置身份认证服务的 Client ID、Client Secret、Issuer、Scopes，并在“自动加入的分组 ID”中填写用逗号分隔的群组编号，例如 `2,3`。

每次通过该身份认证服务成功登录时，系统会检查并添加相应成员关系，且不会重复添加。一个用户可以属于多个分组。管理员修改自动加入的群组后，新规则会在下次登录时应用。

## 8. 地址簿

控制台“地址簿”页面有“设备条目”和“地址簿分类”两个视图。每个分类可以包含多个设备条目。已有数据库中的分类及条目会继续保留，RustDesk 客户端原有的地址簿接口也可继续使用。

## 9. 升级与备份

升级前先备份数据库。SQLite 使用 `data/rustdeskapi.db`；MySQL 和 PostgreSQL 请使用相应数据库管理工具。更新代码或镜像后重新启动 API。程序启动时自动检查数据库结构并添加新字段和表。


## 10. WebRTC 连接

本项目的 RustDesk Server 可传递 RustDesk 1.5.x 的 SDP 和 ICE 候选地址信息，并保留原有 TCP、UDP 和 WebSocket 中继连接方式。

桌面客户端需要在本地启用 `enable-webrtc=Y`。使用 `/webclient2/` 时，可勾选“优先通过 WebRTC 直接连接”。浏览器会优先尝试 WebRTC，失败后重新尝试 WebSocket 中继。浏览器需要支持 `RTCPeerConnection`，建议使用 HTTPS；网络需要允许必要的 UDP 通信。浏览器端会检查被控设备签名的 DTLS 证书指纹，以验证连接身份。

## 11. 设备安全策略

管理员在“设备安全策略”中创建策略，再在“设备策略分配”中填写设备 ID 和策略编号。RustDesk 1.5.x 客户端通过 `/api/heartbeat` 自动接收设备 ID 白名单、IP 白名单、可信设备有效期，以及可选的访问模式、键盘鼠标、剪贴板、文件传输和连接确认方式。

设备需要先通过 `/api/sysinfo` 向服务器报告 ID 和 UUID。API 在心跳期间检查二者一致后才会返回对应设备的安全策略。管理员修改或撤销分配后，客户端会在之后的心跳中更新设置。

WebRTC 设置保存在官方客户端本地。策略中记录的 WebRTC 选项可供管理员参考，需要在客户端中单独启用。

## 12. 日志管理

普通用户可以查看“我的安全告警”，管理员可以查看全部安全告警、管理操作记录并下载 CSV。管理员也可以在“日志保留设置”中分别设置连接、文件传输、告警、登录和管理操作记录的保留期限。

默认永久保留。启用自动清理后，服务启动时和每隔 24 小时检查并删除超过期限的记录。建议在调整期限前备份数据库。

## 13. 设备部署、管理令牌与活动连接

小型团队可以继续使用默认的设备注册方式，无须执行额外的部署步骤。希望限制新设备登记时，按照 [升级说明](UPGRADE.md) 启用严格设备登记，并确保 API 与 `hbbs` 配置一致。

管理员在“API 管理令牌”中创建适当权限的令牌，便于在已安装的 RustDesk 客户端执行 `--assign` 或 `--deploy`。令牌可随时在控制台撤销，不需要把管理员登录密码写入部署脚本。

“设备安全策略”页面管理策略，“设备策略分配”管理单台设备，“用户策略分配”和“设备组策略分配”管理批量设备。客户端会根据优先级取得生效策略。

“活动远程连接”仅显示近期通过心跳上报的会话。管理员可以请求结束某个连接，并在“结束连接记录”查看客户端通知和结束结果。

上述功能使用同一套 API 和数据库，普通服务器与 Docker 部署都可以使用。

## 14. 与其他用户共享地址簿

普通用户可以在控制台“我的地址簿共享规则”页面，选择自己创建的地址簿，指定分享给某位用户、某个群组或所有用户，并设置只读、读写、完全控制三种权限。

同一用户加入多个群组时，所有群组的共享权限都会参与计算。用户加入或退出群组后，下次从客户端读取共享地址簿时就会取得新的结果。

如果同时设置了个人规则、群组规则和所有用户规则，个人规则优先，其次为群组规则，最后为所有用户规则。公共锚点组的成员可见范围继续按原有设置生效。

## 15. 地址簿 CSV 与回收站

在“地址簿”页面选择“导入 CSV”或“导出 CSV”可以批量维护设备，数据格式参见 [API 使用说明](API.md)。普通用户操作自己的地址簿，系统管理员可以指定需要维护的账户。

误删的设备条目可进入“地址簿回收站”恢复；恢复后原有连接信息继续保留。删除整个地址簿分类时会永久删除该分类相关条目，执行前建议导出一份 CSV，并确保数据库已有备份。

## 16. SMTP 邮件服务、密码恢复与邀请成员

在服务运行环境配置 `RUSTDESK_API_MAIL_ENCRYPTION_KEY`。如果使用需要密码的 SMTP 服务，建议生成至少 32 个随机字符，并长期保存，不能在升级时随意改变。

管理员在“SMTP 邮件服务”页面填写主机、端口、连接方式、账户、发件邮箱以及用户能够访问的控制台 URL。保存设置后，向自己的邮箱发送测试邮件检查是否能够正常接收。

SMTP 可用后，登录页面提供“忘记密码”功能；管理员还可以在“成员邮件邀请”中指定邮箱与用户组，向新成员发送注册链接。默认不会强制现有用户启用这些功能。

## 17. 多中继节点

在“中继节点管理”中输入中继服务器的公开地址，按需填写优先使用该节点的 IP 网络范围和优先级。已启用的节点会通过 API 内部接口供 `hbbs` 查询。

如果 API 与 `hbbs` 在同一台服务器，可设置：

```bash
export RUSTDESK_API_RELAY_NODES_URL="http://127.0.0.1:21114/internal/v1/relay/nodes"
export RUSTDESK_API_INTERNAL_KEY="与 API 配置一致的密钥"
```

分离部署时将同步地址换成实际的内部 API 地址，并使用受信任的网络或 HTTPS。默认约 30 秒同步一次。

未配置上述同步地址时，仍使用原有中继地址及配置方式，不影响单中继部署。

## 18. 根据 GeoLite2 自动选择国家级中继

在“中继节点管理”中填写各节点的国家代码，例如日本 `JP`、美国 `US` 或加拿大 `CA`。如已有精确的办公室 IP 网络范围，可以继续设置 CIDR，此规则将优先使用。

从 [MaxMind 官方文档](https://dev.maxmind.com/geoip/docs/databases/city-and-country/)获取 GeoLite2 Country CSV，把 `Locations-en` 和 IPv4、IPv6 的 `Blocks` 三个 CSV 文件放入服务器的同一目录，然后设置：

```bash
export RUSTDESK_GEOIP_CSV_DIR="/opt/rustdesk/geoip"
```

hbbs 启动后会读取这些数据，在匹配国家的活动中继之间选择节点。GeoLite2 文件更新后，可以通过本地服务管理接口使用 `reload-geo` 重新加载。没有国家数据库时仍可使用现有 CIDR 和轮流选择方式。

Docker 安装需要将 GeoLite2 文件目录挂载给运行 hbbs 的容器，并将 `RUSTDESK_GEOIP_CSV_DIR` 设置为容器内路径。

## 19. 远程控制角色

管理员在“远程控制角色”中新建角色，为远程会话操作逐项选择“沿用设备设置”“禁止”或“允许”。在“远程控制角色分配”中将角色授予设备、设备所有者或设备组。

如果需要由 hbbs 在连接时向客户端发送这些权限，设置：

```bash
export RUSTDESK_API_CONTROL_ROLE_URL="http://127.0.0.1:21114/internal/v1/control/permissions"
export RUSTDESK_API_INTERNAL_KEY="与 API 一致的内部通信密钥"
```

Server 默认缓存角色查询结果 5 秒，使用 `RUSTDESK_API_CONTROL_CACHE_SECONDS` 修改缓存时间。保留默认设置或不配置控制角色时，已有连接方式和远程设备权限继续有效。

## 20. 管理员分级角色

系统管理员在“管理员角色”页面创建角色并勾选允许的管理操作，随后在“管理员角色分配”中选择成员。成员仍保持普通账户状态，即可访问已授权的管理页面。

支持多个角色同时授予一个成员。可以使用全局角色管理某类后台功能，也可以选择指定用户或指定用户组，让成员只查看相应用户和设备。对限定范围以外的账户，后台不会返回用户资料或设备信息。

如果成员无法使用身份验证器或原来的邮箱验证方式，具有 `users.manage_2fa` 全局权限的管理员可以重置其双重认证，帮助成员重新配置。

此功能只需要 API 和现有数据库，无需新增 Server 环境变量。

## 21. 可选的连接访问规则

管理员在“连接访问规则”页面选择来源用户、用户组以及可访问的设备范围，可以按规则允许或禁止连接。建议先创建团队需要的允许规则，再开启严格模式。

在 hbbs 环境中设置：

```bash
export RUSTDESK_API_CONNECTION_ACCESS_URL="http://127.0.0.1:21114/internal/v1/connection/authorize"
export RUSTDESK_API_INTERNAL_KEY="与 API 相同的内部通信密钥"
```

开启后，普通连接和中继连接会使用客户端当前账户令牌向 API 询问访问权限。目标设备必须已登记，账户必须已登录。没有匹配的允许规则时会拒绝跨账户连接；设备所有者始终可以连接自己设备。

如果 API 与 hbbs 在不同主机或容器，请使用可从 hbbs 访问的 API 内部地址。API 暂时不可用时，严格模式会拒绝新的连接。未设置 `RUSTDESK_API_CONNECTION_ACCESS_URL` 时，仍使用原有连接方式。

此功能控制经过 hbbs 协商的连接，直接通过 IP 地址连接设备的方式继续由客户端处理。


## 可选邮件通知与发送记录

使用“SMTP 邮件服务”配置并测试发件地址后，在“邮件事件通知”页面启用通知。支持登录失败、设备部署许可变更、远程连接结束请求和完成、文件传输记录。可设置最多 5 个邮箱收件人，并查看发送成功、待发送和失败的记录。

新建数据库版本 281 的通知设置默认为关闭。发送任务由 API 后台在出现待发送消息时处理；如果邮件服务不可用，远程连接及设备管理操作继续正常运行。发送失败可以在管理页面重新提交。

## GeoLite2 Country MMDB 与 CSV

`hbbs` 可通过 `RUSTDESK_GEOIP_MMDB_FILE` 指定 GeoLite2 Country MMDB 文件，也可继续使用 `RUSTDESK_GEOIP_CSV_DIR` 指定 CSV 目录。两者同时配置时优先查询 MMDB，未找到国家信息的地址再查 CSV。文件更新后使用本地控制命令 `reload-geo` 重新载入。正式数据库需要部署者自行获取，Docker 部署时应挂载相关文件或目录。


## Windows、Linux、macOS 客户端安装文件及数据目录

管理员可以在“客户端安装包构建”页面准备 Windows、Linux、macOS 的 x64 或 ARM64 官方 RustDesk 1.5.1 安装文件。系统保存服务器配置并创建处理任务，从 GitHub 获取对应文件并核对 SHA-256。Windows 通过文件名携带配置，Linux/macOS 使用 ZIP 保存原始安装文件和设置脚本；所有官方安装文件内容保持不变。

普通服务器运行时，默认文件目录为 `data/client-builds`，可设置 `RUSTDESK_CLIENT_BUILD_DIR` 修改目录。Docker 镜像默认将数据保存在 `/app/data/client-builds`，需要持久挂载 `/app/data`。维护和备份时同时保存数据库和构建文件，避免任务记录与文件不一致。详细操作见 [客户端构建器说明](CLIENT_BUILDER.md)。


## 数据库和数据文件备份

正式更新 API、Server 或 Docker 镜像之前，应同时备份数据库、Server 身份密钥、API 配置以及客户端构建文件。SQLite、MySQL、PostgreSQL 的备份和恢复命令见 [数据库备份恢复说明](DATABASE_BACKUP_RESTORE.md)。先在独立测试环境恢复并检查业务数据，再安排正式系统升级。


## 个人消息推送及 GeoIP

用户可自行配置 MessagePusher、SMTP 和 Server酱通知。若需显示 IP 地址对应的城市和地区，请放置 GeoLite2-City 数据库文件并配置 `RUSTDESK_API_GEOIP_DB`。完整说明见 [消息推送与 IP 地理位置](PUSH_NOTIFICATIONS.md)。

## 设置中心与配置优先级

系统管理员在 `/_admin/` 的“系统管理 → 设置中心”查看配置的用途、实际运行值、来源、网页覆盖和待重启状态。每个项目都可以独立启用覆盖；已启用的网页覆盖优先于环境变量，关闭覆盖后重新启动程序会恢复使用较低优先级的设置。

数据库连接、监听端口和密钥等启动设置保存在 `data/settings-bootstrap.json`。Docker 运行时需要把 `/app/data` 挂载到持久化数据目录；普通服务器应备份 `data/` 及加密密钥。一般应用覆盖设置保存在数据库中，多实例部署后需要逐台重启 API。

详细说明见 [设置中心](SETTINGS_CENTER.md)、[配置参考](CONFIG_REFERENCE.md) 与 [兼容版本](COMPATIBILITY.md)。

## 多台 API 实例共享数据库

需要多个 API 实例共同处理设备心跳时，可在各实例设置 `RUSTDESK_API_MULTI_INSTANCE_CACHE=1`，把策略分配和通知订阅的缓存刷新时间缩短至约 5 秒。如果还需要多个实例共同处理通知事件，再设置 `RUSTDESK_API_SHARED_EVENT_WORKERS=1`。两项功能独立启用；单实例使用默认配置即可。更改配置后逐台重启，并检查 API 与配套 RustDesk Server 的连接许可设置。

## Docker 容器停止时间

程序收到停止信号后，会先停止接收新的 HTTP 请求，再等待正在处理的请求，并让后台任务保存当前状态。容器建议保留至少 75 秒用于完成停止操作。

仓库的 `docker-compose.yaml` 与 `docker-compose.build.yaml` 已设置 `stop_grace_period: 75s`。使用 `docker run` 启动时，可以添加 `--stop-timeout 75`。如任务未完成，数据库中的通知暂存记录会在下一次启动时继续处理。
