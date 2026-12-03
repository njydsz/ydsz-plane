#!/usr/bin/env bash
# ============================================================================
# scripts/airgap/restore-verify.sh — 备份包完整性与关键文件清单校验
#
# 用途：
#   在把备份包用于恢复之前，校验：
#     1) SHA-256 是否与随包生成的 .sha256 一致（防传输/存储损坏）；
#     2) gzip/tar 结构是否完整可解包；
#     3) 关键文件（manifest.json、database.dump）是否存在；
#     4) 可选：解包到指定目录并确认导出文件非空。
#
# 前置条件：
#   bash、sha256sum、gzip、tar、awk
#
# 用法：
#   scripts/airgap/restore-verify.sh /backup/ydsz-plane-2026-12-01.tar.gz
#   scripts/airgap/restore-verify.sh ./b.tar.gz --checksum ./b.tar.gz.sha256
#   scripts/airgap/restore-verify.sh ./b.tar.gz --extract-to /restore/stage
#
# 退出码：
#   0 校验通过；1 校验失败或参数错误。
# ============================================================================
set -euo pipefail

PROG="$(basename "$0")"

usage() {
    cat <<EOF
Usage:
  ${PROG} <archive.tar.gz> [options]

Arguments:
  <archive.tar.gz>           待校验的备份包（.tar.gz/.tgz）

Options:
  --checksum <file>          校验和文件；默认使用 <archive>.sha256，
                             若不存在则回退到 <archive> 同目录下的 .sha256
  --extract-to <dir>         校验通过后解包到该目录（目录需可写；不会自动清空）
  --no-extract               不解包（默认行为，显式声明用）
  -h, --help                 显示本帮助
EOF
}

log()  { printf '[%s] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" >&2; }
die()  { log "ERROR: $*"; exit 1; }
warn() { log "WARN:  $*" >&2; }

ARCHIVE=""
CHECKSUM_FILE=""
EXTRACT_TO=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        -h|--help) usage; exit 0 ;;
        --checksum)
            [[ $# -ge 2 ]] || die "选项 $1 缺少参数"
            CHECKSUM_FILE="$2"; shift 2 ;;
        --extract-to)
            [[ $# -ge 2 ]] || die "选项 $1 缺少参数"
            EXTRACT_TO="$2"; shift 2 ;;
        --no-extract) EXTRACT_TO=""; shift ;;
        --*=*) die "无法识别的选项: $1" ;;
        -* ) die "无法识别的选项: $1" ;;
        *)
            [[ -z "$ARCHIVE" ]] || die "只能指定一个备份包（已收到: $ARCHIVE 与 $1）"
            ARCHIVE="$1"; shift ;;
    esac
done

[[ -n "$ARCHIVE" ]] || { usage >&2; die "缺少备份包参数"; }
[[ -f "$ARCHIVE" ]] || die "备份包不存在或不是普通文件: $ARCHIVE"

for bin in sha256sum gzip tar awk; do
    command -v "$bin" >/dev/null 2>&1 || die "缺少必需命令: $bin"
done

# ---------------------------------------------------------------------------
# 1) 校验和
# ---------------------------------------------------------------------------
if [[ -z "$CHECKSUM_FILE" ]]; then
    if [[ -f "$ARCHIVE.sha256" ]]; then
        CHECKSUM_FILE="$ARCHIVE.sha256"
    else
        base="${ARCHIVE%.tar.gz}"; base="${base%.tgz}"
        if [[ -f "$base.sha256" ]]; then
            CHECKSUM_FILE="$base.sha256"
        fi
    fi
fi

if [[ -n "$CHECKSUM_FILE" && -f "$CHECKSUM_FILE" ]]; then
    log "校验 SHA-256: $CHECKSUM_FILE"
    expected="$(awk 'NF{print $1; exit}' "$CHECKSUM_FILE")"
    [[ -n "$expected" ]] || die "校验和文件为空或格式错误: $CHECKSUM_FILE"
    actual="$(sha256sum -- "$ARCHIVE" | awk '{print $1}')"
    if [[ "$expected" != "$actual" ]]; then
        die "SHA-256 不匹配！期望=$expected 实际=$actual（备份包可能已损坏或被篡改）"
    fi
    log "SHA-256 校验通过"
else
    log "WARN: 未找到校验和文件，跳过哈希校验（建议始终保留 .sha256）"
fi

# ---------------------------------------------------------------------------
# 2) 归档结构完整性
# ---------------------------------------------------------------------------
log "校验 gzip/tar 结构: $ARCHIVE"
gzip -t -- "$ARCHIVE" || die "gzip 完整性检查失败"
tar -tzf "$ARCHIVE" >/dev/null || die "tar 清单读取失败"

# ---------------------------------------------------------------------------
# 3) 关键文件清单
# ---------------------------------------------------------------------------
ENTRY_LIST="$(tar -tzf "$ARCHIVE")"
DUMP_ENTRY=""
while IFS= read -r entry; do
    [[ -n "$entry" ]] || continue
    name="${entry#./}"
    if [[ "$name" == "database.dump" || "$name" == *.dump || "$name" == *.sql ]]; then
        DUMP_ENTRY="$name"
    fi
done <<< "$ENTRY_LIST"

printf '备份包内文件清单（权限/大小/时间/名称）:\n' >&2
tar -tvzf "$ARCHIVE" | sed 's/^/  /' >&2

[[ -n "$DUMP_ENTRY" ]] || die "备份包内未找到数据库导出文件（database.dump/*.dump/*.sql）"

# 打印 manifest（若存在）
if printf '%s\n' "$ENTRY_LIST" | grep -qx './manifest.json'; then
    printf '备份清单 (manifest.json):\n' >&2
    tar -xOzf "$ARCHIVE" ./manifest.json | sed 's/^/  /' >&2 || warn "manifest.json 读取失败"
fi

# ---------------------------------------------------------------------------
# 4) 可选解包
# ---------------------------------------------------------------------------
if [[ -n "$EXTRACT_TO" ]]; then
    [[ -d "$EXTRACT_TO" ]] || die "解包目标目录不存在: $EXTRACT_TO"
    [[ -w "$EXTRACT_TO" ]] || die "解包目标目录不可写: $EXTRACT_TO"
    log "解包到: $EXTRACT_TO"
    tar -xzf "$ARCHIVE" -C "$EXTRACT_TO"
    extracted="$EXTRACT_TO/${DUMP_ENTRY#./}"
    [[ -s "$extracted" ]] || die "解包后导出文件缺失或为空: $extracted"
    log "解包完成，导出文件: $extracted"
fi

log "校验通过：$ARCHIVE"
