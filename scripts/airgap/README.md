# Air-gapped 备份与恢复工具（scripts/airgap）

> **定位**：为内网/隔离（air-gapped）环境提供**数据层**的备份打包、完整性校验与离线恢复辅助。
> **范围**：仅覆盖数据库导出与备份包校验；**不包含**镜像构建/导入（见第 4 节衔接说明）。
>
> 关联文档：[13-部署运维与可靠性设计](../../docs/architecture/13-部署运维与可靠性设计.md) §3/§6、
> [安全与合规专章](../../docs/security/README.md) §3.4/§3.5。

---

## 1. 文件清单

| 文件 | 作用 |
|------|------|
| `backup.sh` | 导出数据库 → 打 `tar.gz` 包 → 生成同名 `.sha256` 校验文件（权限 0600） |
| `restore-verify.sh` | 校验备份包 SHA-256 与归档结构 → 打印关键文件清单 → 可选解包 |
| `README.md` | 本文件：前置条件、操作步骤、与部署文档的衔接 |

---

## 2. 前置条件

**运行机（执行备份/校验）**

- Linux + bash，且具备：`tar`、`gzip`、`sha256sum`、`mktemp`、`awk`。
- 二选一的导出能力：
  - `ydsz-plane backup` 子命令（若你的发行版 CLI 提供；脚本会自动探测）；或
  - PostgreSQL 客户端 `pg_dump`（连接串为 `postgres://` / `postgresql://`）；或
  - `sqlite3`（连接串指向 `.db`/`.sqlite` 文件，脚本执行文件级拷贝）。
- 环境变量 `YDSZ_DATABASE_URL`（也可用 `--db-url` 传入），例如：
  `postgres://user:pass@host:5432/ydsz-plane?sslmode=disable`

> **已核实**：本仓库当前 `cmd/` 下没有 `backup` 子命令（仅 `api`/`worker`/`migrate`/
> `projectctl`/`notification-service`/`search-service`/`dev_secrets`）。因此脚本默认走
> `pg_dump`（或 SQLite 占位）分支，并在代码中保留 `TODO(对接 CLI backup)`。
> 当 CLI 补齐 `backup` 后，可用 `--cli /path/to/ydsz-plane` 自动切换，无需改脚本。

---

## 3. 操作步骤

### 3.1 备份（联网/业务机执行）

```bash
# 方式一：默认 pg_dump（读取 YDSZ_DATABASE_URL）
scripts/airgap/backup.sh -o /backup/ydsz-plane-$(date +%F).tar.gz

# 方式二：显式连接串 + 标签
scripts/airgap/backup.sh \
  -o /backup/ydsz-plane-$(date +%F).tar.gz \
  --db-url "$YDSZ_DATABASE_URL" \
  --label pre-upgrade

# 方式三：使用 CLI 子命令（如已提供）
YDSZ_BACKUP_CLI=/usr/local/bin/ydsz-plane \
  scripts/airgap/backup.sh -o /backup/plane.tar.gz
```

产物：

```
/backup/ydsz-plane-2026-12-01.tar.gz        # 含 manifest.json + database.dump
/backup/ydsz-plane-2026-12-01.tar.gz.sha256 # 校验和
```

脚本会自检 `gzip -t` 与 `tar -tzf`，并在完成后提示下一步校验命令。
建议将备份包与 `.sha256` **成对**离线保存（异机/异介质），保留最近 30 天。

### 3.2 校验（恢复到新环境前执行）

```bash
# 基本校验（自动寻找同名 .sha256）
scripts/airgap/restore-verify.sh /backup/ydsz-plane-2026-12-01.tar.gz

# 指定校验和文件
scripts/airgap/restore-verify.sh /backup/plane.tgz --checksum /backup/plane.tgz.sha256

# 校验并解包到恢复暂存目录
scripts/airgap/restore-verify.sh /backup/plane.tgz --extract-to /restore/stage
```

校验内容：SHA-256 一致性 → gzip/tar 结构 → 关键文件（`database.dump`/`manifest.json`）存在性 → 可选解包非空检查。
任一项失败即以非 0 退出，**不得**继续恢复。

### 3.3 恢复（隔离区执行）

```bash
cd /restore/stage   # 由 restore-verify.sh --extract-to 得到，或直接解包

# PostgreSQL（custom 格式）
pg_restore --no-owner --no-privileges \
  --dbname="$YDSZ_DATABASE_URL" \
  ./database.dump

# SQLite（确认服务已停止写入后覆盖文件）
install -m 0600 ./database.dump /var/lib/ydsz-plane/ydsz-plane.db

# 执行迁移（如未随容器自动执行）
./migrate up

# 启动服务并验证
docker compose -f docs/deployments/docker-compose.yml up -d
curl -fsS http://localhost:8080/healthz
curl -fsS http://localhost:8080/readyz
```

> 若使用 `pg_restore` 到新建库，请先 `CREATE DATABASE` 并确认 `YDSZ_DATABASE_URL` 指向该库；
> 达梦/人大金仓环境请改用对应原生备份/恢复工具（如 DMRMAN/Kingbase 恢复），本脚本仅产出通用 dump 包。

---

## 4. 与部署物料 / 「离线镜像导入」的衔接

**真实存在的部署物料**（本仓库）：

| 物料 | 路径 | 用途 |
|------|------|------|
| Compose | `docs/deployments/docker-compose.yml` | 一键拉起 postgres/redis/rabbitmq/api/worker/web |
| API 镜像 | `docs/deployments/Dockerfile.api` | 构建 `api`/`worker`/`migrate`，容器以非 root 运行 |
| Web 镜像 | `docs/deployments/Dockerfile.web` + `nginx/web.conf` | SPA 与反代（API/WS） |
| 信创交付说明 | `docs/architecture/13-部署运维与可靠性设计.md` §6 | 双架构镜像、达梦/金仓、国密 TLS 网关终结 |

**离线镜像导入的典型衔接顺序**（人工执行，仓库未提供脚本化流程）：

1. 在可联网构建机按上述 Dockerfile 构建镜像，并 `docker save ... -o images.tar`；
2. 将 `images.tar`、`docker-compose.yml`、nginx 配置与**本目录备份包**一并拷贝进隔离区；
3. `docker load -i images.tar` 导入镜像，`docker compose up -d postgres redis rabbitmq`；
4. 用 `restore-verify.sh` 校验备份包，再按第 3.3 节恢复数据；
5. 启动 `api/worker/web`，验证 `/healthz`、`/readyz`、`/metrics`。

> **注意（如实说明）**：仓库当前**没有 Helm chart，也没有自动化镜像导入脚本**，且没有一份名为
> 「离线镜像导入流程」的独立用户手册；`docs/optimization/S21-竞品借鉴与参考意义_2026-12-01.md`
> 亦记录“用户手册已提及离线镜像，但未工具化”。本目录的 `backup.sh`/`restore-verify.sh`
> 只把**备份/恢复校验**工具化；镜像导入仍需按 `docs/deployments/` 人工执行。详见
> [安全与合规专章 §6](../../docs/security/README.md#6-已知差距与整改建议)。

---

## 5. 安全与运维约定

- 备份包含全量业务数据，属敏感资产：脚本产出文件权限固定 `0600`，**禁止**提交到 Git 或明文传输。
- 备份包与校验和分开存放，防止单点损坏无法发现。
- 恢复后应核对版本：`manifest.json` 中的 `created_at_utc`/`database_kind` 与目标环境一致。
- 建议每季度做一次“备份 → 校验 → 恢复到全新环境”演练，并记录实测 RTO。
