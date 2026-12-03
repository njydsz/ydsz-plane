#!/usr/bin/env bash
# ============================================================================
# scripts/airgap/backup.sh — Ydsz Plane 离线备份：导出 → 打包 → 生成校验和
#
# 用途：
#   在隔离/内网环境中，把数据库（及可选的配置清单）导出为单个 tar.gz 备份包，
#   并输出同名 .sha256 校验文件，供 restore-verify.sh 在恢复前校验完整性。
#
# 前置条件：
#   - bash、tar、gzip、sha256sum、mktemp
#   - 数据库导出工具：优先 ydsz-plane CLI 的 backup 子命令；
#     若不可用，则回退到 PostgreSQL 的 pg_dump（或使用 SQLite 文件拷贝）。
#   - 环境变量 YDSZ_DATABASE_URL（pg_dump/SQLite 分支需要），例如：
#       postgres://user:pass@host:5432/ydsz-plane?sslmode=disable
#
# 用法：
#   scripts/airgap/backup.sh -o /backup/ydsz-plane-$(date +%F).tar.gz
#   scripts/airgap/backup.sh -o /backup/plane.tar.gz --db-url "$YDSZ_DATABASE_URL"
#   YDSZ_BACKUP_CLI=/usr/local/bin/ydsz-plane scripts/airgap/backup.sh -o ./b.tar.gz
#
# 说明：
#   仓库当前没有 `ydsz-plane backup` 子命令（已核实 cmd/ 下仅有 api/worker/migrate/
#   projectctl/notification-service/search-service/dev_secrets）。因此默认走
#   pg_dump 分支；当 CLI 提供 backup 子命令后，可用 --cli 指向该二进制自动切换，
#   或按下方 TODO(对接 CLI backup) 移除 pg_dump 分支。
# ============================================================================
set -euo pipefail

PROG="$(basename "$0")"

usage() {
    cat <<EOF
Usage:
  ${PROG} -o <archive.tar.gz> [options]

Required:
  -o, --output <path>        目标备份包路径（必须以 .tar.gz 或 .tgz 结尾）

Options:
  --db-url <url>             数据库连接串（默认取环境变量 YDSZ_DATABASE_URL）
                             PostgreSQL: postgres://user:pass@host:5432/db
                             SQLite:     sqlite:///path/to/file.db（拷贝文件）
  --cli <binary>             备份 CLI 二进制名/路径（默认取 YDSZ_BACKUP_CLI 或 ydsz-plane）
  --label <text>             写入备份清单的标签（如 "daily"、"pre-upgrade"）
  -h, --help                 显示本帮助

Examples:
  ${PROG} -o /backup/ydsz-plane-\$(date +%F).tar.gz
  ${PROG} -o /backup/plane.tgz --db-url "\$YDSZ_DATABASE_URL" --label pre-upgrade

Outputs:
  <archive.tar.gz>           备份包（权限 0600）
  <archive.tar.gz>.sha256    SHA-256 校验文件（权限 0600）
EOF
}

log()  { printf '[%s] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" >&2; }
die()  { log "ERROR: $*"; exit 1; }
warn() { log "WARN:  $*" >&2; }

# ---------------------------------------------------------------------------
# 参数解析
# ---------------------------------------------------------------------------
OUTPUT=""
DB_URL="${YDSZ_DATABASE_URL:-}"
CLI_BIN="${YDSZ_BACKUP_CLI:-ydsz-plane}"
LABEL="manual"

while [[ $# -gt 0 ]]; do
    case "$1" in
        -o|--output)
            [[ $# -ge 2 ]] || die "选项 $1 缺少参数"
            OUTPUT="$2"; shift 2 ;;
        --db-url)
            [[ $# -ge 2 ]] || die "选项 $1 缺少参数"
            DB_URL="$2"; shift 2 ;;
        --cli)
            [[ $# -ge 2 ]] || die "选项 $1 缺少参数"
            CLI_BIN="$2"; shift 2 ;;
        --label)
            [[ $# -ge 2 ]] || die "选项 $1 缺少参数"
            LABEL="$2"; shift 2 ;;
        -h|--help)
            usage; exit 0 ;;
        --*=*)
            die "无法识别的选项: $1（未知长选项）" ;;
        -*)
            die "无法识别的选项: $1" ;;
        *)
            die "不接受位置参数: $1" ;;
    esac
done

[[ -n "$OUTPUT" ]] || { usage >&2; die "缺少必需参数 -o/--output"; }
case "$OUTPUT" in
    *.tar.gz|*.tgz) ;;
    *) die "输出路径必须以 .tar.gz 或 .tgz 结尾: $OUTPUT" ;;
esac

OUT_DIR="$(dirname -- "$OUTPUT")"
[[ -d "$OUT_DIR" ]] || die "输出目录不存在: $OUT_DIR"
[[ -w "$OUT_DIR" ]] || die "输出目录不可写: $OUT_DIR"
if [[ -e "$OUTPUT" ]]; then
    die "输出文件已存在，为避免覆盖请先删除或改名: $OUTPUT"
fi

# ---------------------------------------------------------------------------
# 依赖检查
# ---------------------------------------------------------------------------
for bin in tar gzip sha256sum mktemp dirname; do
    command -v "$bin" >/dev/null 2>&1 || die "缺少必需命令: $bin"
done

# ---------------------------------------------------------------------------
# 临时工作区
# ---------------------------------------------------------------------------
STAGE="$(mktemp -d "${TMPDIR:-/tmp}/ydsz-backup.XXXXXX")"
cleanup() { rm -rf -- "$STAGE"; }
trap cleanup EXIT HUP INT TERM

DUMP_FILE="$STAGE/database.dump"
MANIFEST="$STAGE/manifest.json"
DB_KIND=""
DB_TOOL_VERSION=""

sanitize_url() {
    # 去除连接串中的密码，避免写入清单后泄露。
    printf '%s' "$1" | sed -E 's#//([^:/@[:space:]]+):([^@[:space:]]*)@#//\1:***@#g'
}

# ---------------------------------------------------------------------------
# 导出方式判定
#   优先级：CLI backup 子命令 > pg_dump / SQLite 占位
# ---------------------------------------------------------------------------
cli_has_backup() {
    local bin="$1"
    command -v "$bin" >/dev/null 2>&1 || return 1
    # 帮助信息中出现 backup 子命令即视为支持；失败时返回非 0。
    "$bin" --help 2>/dev/null | grep -q 'backup'
}

dump_via_cli() {
    log "使用 CLI 备份: $CLI_BIN backup --output $DUMP_FILE"
    "$CLI_BIN" backup --output "$DUMP_FILE"
    DB_KIND="external-cli"
    DB_TOOL_VERSION="$CLI_BIN backup"
}

# TODO(对接 CLI backup):
#  当 ydsz-plane 提供 `backup` 子命令后，可删除下方 pg_dump/SQLite 占位分支，
#  仅保留 dump_via_cli。占位实现仅为让离线恢复流程在 CLI 缺失时可运行。
dump_via_pg() {
    local url="$1"
    [[ -n "$url" ]] || die "未指定数据库连接串：请设置 YDSZ_DATABASE_URL 或使用 --db-url"

    case "$url" in
        sqlite://*|*.sqlite|*.sqlite3|*.db)
            # SQLite 占位：直接拷贝数据库文件（需停写或使用 sqlite3 .backup）。
            local src="${url#sqlite://}"
            [[ -f "$src" ]] || die "SQLite 数据库文件不存在: $src"
            log "检测到 SQLite，执行文件拷贝: $src"
            DB_KIND="sqlite"
            command -v sqlite3 >/dev/null 2>&1 || die "处理 SQLite 需要 sqlite3 命令"
            sqlite3 "$src" ".backup '$DUMP_FILE'"
            DB_TOOL_VERSION="$(sqlite3 --version 2>/dev/null | head -n1)"
            return 0
            ;;
        postgres://*|postgresql://*)
            command -v pg_dump >/dev/null 2>&1 || \
                die "未找到 pg_dump；请安装 PostgreSQL 客户端，或改用 --cli 指定备份 CLI"
            log "使用 pg_dump 导出（custom 格式）: $(sanitize_url "$url")"
            DB_KIND="postgres"
            # --no-owner/--no-privileges 便于跨角色恢复；失败立即退出（set -e）。
            pg_dump --format=custom --no-owner --no-privileges \
                    --file="$DUMP_FILE" "$url"
            DB_TOOL_VERSION="$(pg_dump --version 2>/dev/null | head -n1)"
            return 0
            ;;
        *)
            die "不支持的数据库连接串协议: ${url%%://*}（支持 postgres/postgresql/sqlite）"
            ;;
    esac
}

if cli_has_backup "$CLI_BIN"; then
    dump_via_cli
else
    warn "未检测到 '$CLI_BIN backup' 子命令，回退到 pg_dump/SQLite 占位导出"
    dump_via_pg "$DB_URL"
fi

[[ -s "$DUMP_FILE" ]] || die "导出结果为空: $DUMP_FILE"

# ---------------------------------------------------------------------------
# 备份清单（不含任何密钥明文）
# ---------------------------------------------------------------------------
ARCHIVE_BASENAME="$(basename -- "$OUTPUT")"
{
    printf '{\n'
    printf '  "tool": "ydsz-plane-airgap-backup",\n'
    printf '  "label": "%s",\n' "$LABEL"
    printf '  "created_at_utc": "%s",\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    printf '  "hostname": "%s",\n' "$(hostname 2>/dev/null || echo unknown)"
    printf '  "database_kind": "%s",\n' "$DB_KIND"
    printf '  "database_url_sanitized": "%s",\n' "$(sanitize_url "$DB_URL")"
    printf '  "dump_tool_version": "%s",\n' "$DB_TOOL_VERSION"
    printf '  "archive": "%s",\n' "$ARCHIVE_BASENAME"
    printf '  "entries": ["manifest.json", "database.dump"]\n'
    printf '}\n'
} > "$MANIFEST"

# ---------------------------------------------------------------------------
# 打包 + 校验和
# ---------------------------------------------------------------------------
log "打包备份: $OUTPUT"
tar -czf "$OUTPUT" -C "$STAGE" .

chmod 0600 -- "$OUTPUT"
sha256sum -- "$OUTPUT" > "$OUTPUT.sha256"
chmod 0600 -- "$OUTPUT.sha256"

# 自检：压缩包必须可被 gzip/tar 完整读取。
gzip -t -- "$OUTPUT"
tar -tzf "$OUTPUT" >/dev/null

log "完成："
log "  备份包:   $OUTPUT"
log "  校验和:   $OUTPUT.sha256  ($(cut -d' ' -f1 < "$OUTPUT.sha256"))"
log "下一步：恢复前请先运行 scripts/airgap/restore-verify.sh \"$OUTPUT\""
