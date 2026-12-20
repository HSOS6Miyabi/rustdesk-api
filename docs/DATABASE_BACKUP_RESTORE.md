# RustDesk API 数据库备份与恢复

独立候选 v297 为推送及 SMTP 投递新增可空失败原因码及只读标签视图，不回填历史。当前正式 API v3.0.0-api.161 使用数据库版本 296。

## 版本 296 校验和的恢复边界

历史版本 295 的创建或历史数据库仍可包含文本摘要。升到版本 296 时，只有格式有效的历史 64 位十六进制值才转为 32 字节；未完成任务的空值转为 NULL。缺失/无效的历史已就绪摘要会阻止升级，不静默丢弃原值或重建记录。先停止旧应用写入，验证原生 TimescaleDB 的实际迁移、文件路径和权限。已完成 296 迁移的数据库不能直接交给旧版程序。

当前正式 RustDesk API 数据库迁移版本为 **296**。API 运行数据库仅支持已启用 TimescaleDB 的 PostgreSQL，配置键仍为 `gorm.type: postgresql`。版本 292、293 的旧 SQLite、MySQL 和普通 PostgreSQL 备份可以作为离线迁移来源，不能直接用于启动新版 API。恢复前先确认各实例的 PostgreSQL 主版本、TimescaleDB 版本、数据库名和备份路径。

需要同时保存 API 数据、RustDesk Server 身份密钥，以及客户端安装文件；只保存数据库可能导致安装文件记录与实际文件不一致。

## 操作前检查

1. 记录当前正在运行的 API 与 Server 版本。API 与 Server 应使用相互兼容的正式版本，并分别核对已发布的镜像或可执行文件。
2. 查看实际生效的 `gorm.type` 和数据库连接设置。新版必须是 `postgresql` 且目标库的 `pg_extension` 存在 `timescaledb`；若仍在旧实例上，先确认来源类型。
3. 准备只有管理员能读取的备份目录，确认可用空间大于数据库及安装文件的大小。
4. 将 `conf` 配置文件及实际设置的环境变量保存在安全位置。邮件服务启用时尤其需要保存 `RUSTDESK_API_MAIL_ENCRYPTION_KEY`；密码、数据库连接信息和内部通信密钥不得上传 GitHub。
5. 按数据库类型备份；随后在单独的数据库或独立主机上恢复，检查记录后再进行正式升级。

数据库版本 293 在升级时检查数据库表、字段与索引，缺少的内容由程序自动补齐。短期认证请求与当前账户凭据关联；升级前已签发的恢复链接和未完成的双重认证请求需要重新发起。数据库版本 291 新增的 Passkey 凭证、账户句柄和短期认证请求表仍随用户数据一起备份。请同时备份日志归档文件及邮件、推送所需的加密密钥；在恢复后的独立环境中检查登录、管理员操作和日志保存期限。

## 旧版 SQLite：仅作为离线迁移来源

SQLite 默认数据库为 API 工作目录下的 `data/rustdeskapi.db`，Docker 部署通常对应容器内 `/app/data/rustdeskapi.db`。

**应当先停止 API 服务，使数据库连接正常关闭，再复制数据库文件。** 如果服务由 systemd 管理，可以先执行：

```bash
sudo systemctl stop rustdesk-api
```

如果使用 Docker Compose：

```bash
docker compose stop rustdesk-api
```

确认 API 进程结束后，按实际目录复制 SQLite 文件：

```bash
mkdir -p "$HOME/rustdesk-backup"
cp -p ./data/rustdeskapi.db "$HOME/rustdesk-backup/rustdeskapi.db"
sha256sum "$HOME/rustdesk-backup/rustdeskapi.db"
```

以上路径是假设当前位于 API 工作目录的示例。若数据库挂载在其他位置，请使用实际宿主机路径。备份时若存在 `-wal` 或 `-shm` 文件，应确认服务已经完全退出，避免在未同步的数据上创建副本。

恢复演练时将备份文件复制到独立测试目录，用 [离线转换说明](DATABASE_MIGRATION_TO_POSTGRES.md) 导入已启用 TimescaleDB 的空库，再用新版 API 核对管理员账户、设备数量、历史审计和版本迁移。不要覆盖原有数据库。

## 旧版 MySQL 8.4：仅作为离线迁移来源

先确认数据库名、服务器地址和具有备份权限的数据库账户。下面以数据库名 `rustdesk_api` 为例。执行时使用数据库客户端的安全密码提示。

```bash
mkdir -p "$HOME/rustdesk-backup"
mysqldump --host=127.0.0.1 --port=3306 --user=rustdesk \
  --single-transaction --no-tablespaces rustdesk_api \
  > "$HOME/rustdesk-backup/mysql-rustdesk.sql"
test -s "$HOME/rustdesk-backup/mysql-rustdesk.sql"
```

在独立测试环境中新建空数据库 `rustdesk_api_restore`，然后导入：

```bash
mysql --host=127.0.0.1 --user=rustdesk -e \
  "CREATE DATABASE rustdesk_api_restore CHARACTER SET utf8mb4;"
mysql --host=127.0.0.1 --user=rustdesk rustdesk_api_restore \
  < "$HOME/rustdesk-backup/mysql-rustdesk.sql"
```

备份账号需要读取目标表的权限；恢复账号需要创建表、索引及写入数据的权限。上述命令中的数据库名和账户应按实际情况修改。用于恢复测试的新数据库必须与正式数据库分开。这里恢复的是旧来源；接入新版 API 前须按 [离线转换说明](DATABASE_MIGRATION_TO_POSTGRES.md) 导入 TimescaleDB。

## TimescaleDB：版本 294 的逻辑备份与恢复

源端使用 `pg_dump` 的自定义归档格式。演练目标应是独立空库，先在目标服务器安装与其 PostgreSQL 主版本匹配的 TimescaleDB，并使目标扩展版本与源端一致。使用同主版本或兼容的 PostgreSQL 客户端工具；完成恢复验证后，再按供应商支持的路径单独升级。示例用两个预先配置的 PostgreSQL 服务名，分别指定源和测试目标的主机、TLS 与操作账号；不要把密码放进命令行或仓库。

```bash
set -e
umask 077
mkdir -p "$HOME/rustdesk-backup"
dump="$HOME/rustdesk-backup/rustdesk-api.dump"
PGSERVICE=rustdesk_backup_source pg_dump --format=custom \
  --file="$dump" --dbname=rustdesk_api
test -s "$dump"
pg_restore --list "$dump" > "$dump.list"

export PGSERVICE=rustdesk_restore_fixture
createdb --template=template0 rustdesk_api_restore
psql -X -v ON_ERROR_STOP=1 --dbname=rustdesk_api_restore \
  -c 'CREATE EXTENSION IF NOT EXISTS timescaledb' \
  -c 'SELECT timescaledb_pre_restore()'
pg_restore --no-owner --no-acl --exit-on-error \
  --dbname=rustdesk_api_restore "$dump"
psql -X -v ON_ERROR_STOP=1 --dbname=rustdesk_api_restore \
  -c 'SELECT timescaledb_post_restore()' \
  -c "SELECT extversion FROM pg_extension WHERE extname='timescaledb'" \
  -c 'SELECT max(version) FROM versions'
```

需要能建立数据库和扩展、运行恢复函数并还原对象的账号。不要并行运行 `pg_restore -j`。恢复失败时不要让 API 连接不完整的目标库；由数据库管理员处理测试库恢复状态与失败原因，重新在空库演练。示例不保留源对象所有者和授权；若恢复操作账号与 API 运行账号不同，须核对并按原有访问边界配置应用对象、序列及所有者所需权限，再以实际 API 角色验证版本 294 的启动与幂等迁移。未启用 TimescaleDB 的旧 PostgreSQL 备份仍应先恢复到已启用扩展的目标，并执行 [升级检查](UPGRADE.md)。参见 [TimescaleDB 官方逻辑备份与恢复](https://www.tigerdata.com/docs/deploy/self-hosted/backup-and-restore/logical-backup)。

## 还需保存的文件

数据库备份之外，应当保存以下内容：

- **RustDesk Server 身份文件**：`hbbs` 使用的数据目录，尤其是 `id_ed25519` 与 `id_ed25519.pub`。更新服务后必须继续使用原有服务器身份。
- **客户端安装文件**：API 的 `data/client-builds`，或 `RUSTDESK_CLIENT_BUILD_DIR` 指定目录。这里保存已生成的官方安装文件与配置 ZIP。
- **配置与环境变量**：API 的实际 `conf` 目录、相关密钥、SMTP 加密密钥及数据库连接参数。
- **GeoLite2 文件**：如果启用了国家识别，保存 MMDB 文件或 CSV 数据所在目录，以便恢复后的中继选择保持一致。

务必限制备份目录的读取权限，避免将管理员密码、数据库账号、服务器私钥及用户数据放进公共代码仓库。

## 恢复完成后检查

请在测试环境执行以下检查，记录每项结果：

1. API 启动并能够正常连接恢复后的数据库；版本迁移成功。
2. 原有管理员和用户可登录；用户所属群组及设备归属保持不变。
3. 设备、安全策略、控制角色、地址簿、回收站和历史审计记录可以读取。
4. 邮件通知设置和客户端构建任务记录仍存在；安装文件可以下载，SHA-256 校验通过。
5. `hbbs` 的服务器公钥与备份前一致，`hbbr` 和 WebClient 能够启动。
6. 重启 API 与 Server 后，再次检查重要记录和连接状态。

自动化恢复测试由 `service/database_restore_test.go`、`service/database_multi_driver_test.go`、`scripts/test_database_restore.sh` 和 `.github/workflows/verify-database-upgrades.yml` 组成。GitHub Actions 使用一次性数据库进行测试，不会访问实际部署环境。

**正式升级前应另行完成真实备份恢复演练。** 完成后再安排新版本切换；只有确认实际构建使用数据库版本 294 并通过上述检查后，再启用恢复后的服务。

## 设置中心的数据备份

数据库迁移版本 290 的设置中心将应用覆盖保存在 `system_setting_overrides`、`system_setting_revisions` 与 `system_setting_histories`。启动配置另存于 `data/settings-bootstrap.json`。备份 SQLite 时应同时保留数据库文件与启动配置文件；MySQL、PostgreSQL 备份时也要独立保存运行实例使用的启动配置文件和解密密钥。

恢复后重新启动 API，进入“设置中心”检查每项配置的当前值和来源。更换数据库连接参数之前，应在测试环境完成旧数据库的恢复与连接检查。

## 启动设置的上一版文件

设置中心将上一版启动配置保存为 `data/settings-bootstrap.json.previous`，文件包含管理员配置的敏感信息，备份时应与当前启动配置一起保护。如果更改监听地址或数据库连接参数后无法启动 API，可在停止服务后从上一版文件恢复，并将文件权限保持为 `0600`。恢复流程参见 [设置中心使用说明](SETTINGS_CENTER.md)。
