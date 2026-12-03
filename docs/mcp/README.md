# Ydsz Plane MCP Server 使用指南

MCP（Model Context Protocol）让 Claude / Cursor / ChatGPT / Codex 等 AI 客户端以标准协议**读写** Ydsz Plane 数据，用于「读 issue → 写代码 → 回写状态」这类跨工具闭环。

## 1. 端点与鉴权

| 端点 | 说明 |
|---|---|
| `POST /mcp` | JSON-RPC 2.0 主端点（initialize / tools/list / tools/call / resources/list / ping） |
| `GET /mcp` | 能力发现（server info + 协议版本） |
| `GET /mcp/tools` | **工具目录**（需带 token；返回该 token 在只读/读写模式下可见的工具） |

鉴权：`Authorization: Bearer <token>`，token 可以是个人 API Token（`ydz_` 前缀）。
会话 JWT 仅用于浏览器内部转发，推荐使用 API Token，便于审计与 scope 控制。

```bash
curl -H "Authorization: Bearer $YDSZ_API_TOKEN" \
     -H "Content-Type: application/json" \
     -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' \
     http://127.0.0.1:8080/mcp
```

## 2. 只读模式（readonly）

两种方式开启，二选一：

- 请求头 `X-MCP-Mode: readonly`
- API Token scope 含 `mcp:readonly`（scope 含 `mcp:*` 视为非只读）

只读模式下：

- `tools/list` 只返回 `readOnly=true` 的工具；
- `tools/call` 调用写工具（create_/update_/delete_/transition/assign/add_comment/start_cycle/complete_cycle/release_version 等）会返回 JSON-RPC error `-32003`。

所有工具的 `readOnly` 标记见 `internal/application/mcpserver/tools.go`（命名约定：`list_*`/`get_*`/`search`/`pql_reference`/`*_analytics` 为只读）。

## 3. 工具调用示例

所有工具都需要 `workspace_id`（必填，>0）；项目级工具另需 `project_id`。

```json
{
  "jsonrpc": "2.0", "id": 2, "method": "tools/call",
  "params": {
    "name": "list_work_items",
    "arguments": { "workspace_id": 1, "project_id": 1, "type": "requirement", "limit": 20 }
  }
}
```

写操作（如流转、评论、创建迭代）携带相同参数并附目标字段即可，后端按 token 身份走既有 RBAC 校验——**MCP 不会越过权限边界**。

## 4. 审计

每次 `tools/call`（无论成功失败）都会写入 `audit_logs`：

- `action = mcp.tool_call`
- `target = <工具名>`
- `detail = { readOnly, error? }`

可在工作空间「审计」页面按 action 检索，实现对外 Agent 的可追溯治理。

## 5. 安全建议（部署方）

1. 为外部 Agent 生成**最小 scope** 的 API Token：只读分析用 `mcp:readonly`；需要回写时再放开；
2. 定期轮换 token，轮换记录可从审计中核对；
3. 生产环境给 MCP 入口加反代限流（与业务 API 同策略）；
4. air-gapped 部署时，Agent 运行在内网、经 MCP 直连，数据不出域。
