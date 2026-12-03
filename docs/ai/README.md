# AI Agent 使用与模型接入指南

Ydsz Plane 内置两类 AI 能力：**对话助手 / Agent（读与写）** 与 **MCP Server**（标准协议接入外部编码 Agent）。本文聚焦前者；MCP 见 [../mcp/README.md](../mcp/README.md)。

## 1. 模型接入（含 BYOK / 本地推理）

LLM 客户端通过环境变量配置，OpenAI 兼容协议，因此可接公有云模型，也可接**本地推理网关**（Ollama / vLLM / Xinference 等）：

```bash
# 主模型
YDSZ_LLM_PROVIDER=deepseek                 # provider 名（展示用）
YDSZ_LLM_API_BASE=https://api.deepseek.com # 或 http://127.0.0.1:11434/v1（Ollama）
YDSZ_LLM_API_KEY=sk-xxx                    # BYOK：使用方自带 Key
YDSZ_LLM_MODEL=deepseek-chat
# 备用模型（主模型失败时降级）
YDSZ_LLM_FALLBACK_PROVIDER=
YDSZ_LLM_FALLBACK_API_BASE=
YDSZ_LLM_FALLBACK_API_KEY=
YDSZ_LLM_FALLBACK_MODEL=
# 其它
YDSZ_LLM_TIMEOUT=30s
YDSZ_LLM_MAX_RETRIES=2
```

信创/air-gapped 场景推荐组合：

- `API_BASE` 指向内网自建推理服务（模型权重本地部署），数据不出域；
- `API_KEY` 由部署方持有（BYOK 语义），便于轮换与计量；
- 未配置模型时，`/ai/conversations` 会明确返回「AI 模型未配置」提示而非静默失败。

代码位置：`internal/infrastructure/llm/client.go`（`LoadFromEnv`）、`internal/application/aiagent/`（Agent 执行）。

## 2. Agent 与动作审批（数字队友）

工作空间设置中可创建 Agent（角色/提示词/模式），在 AI 助手中对话。涉及写入的动作遵循状态机：

```
pending ──approve──▶ approved ──execute──▶ executed
   │                   │
   └─────reject────────┴──────────────────▶ rejected
approved ──execute 失败────────────────────▶ failed
```

- **先批准后执行**：`POST /ai/actions/{id}/execute` 只接受 `status=approved` 的动作，否则返回 409；不存在绕过审批直接执行的路径。
- **动作白名单**：执行仅接受执行器已实现的动作类型（create/update_work_item、update_state、assign、add_comment、log_time、create_module、create_cycle、delete_work_item）；其余一律 400。
- **审计**：approve / reject / execute 均写入 `audit_logs`（action = `ai.action_approve|reject|execute`），可在工作空间审计页检索。
- **Run 可观测性**：每次对话生成一条 Run 记录（含步骤、工具调用、token 用量、终态）：
  - `GET /api/v1/workspaces/:ws/ai/runs?agent_id=` 列表
  - `GET .../ai/runs/:run_id` 详情
  - `GET .../ai/runs/:run_id/steps` 步骤
  - `POST .../ai/runs/:run_id/stop` 停止

## 3. 权限边界（重要）

- AI 路由挂在工作空间层，要求 `workspace:read`；所有写操作最终落到既有业务 API 的 RBAC 校验上，Agent 无法越权。
- 建议：为不同用途创建不同 Agent，并在提示词中限制其可操作的项目范围；敏感操作（删除等）保留人工审批。
- 审计中发现异常调用时，停用对应 Agent 并轮换 LLM Key。

## 4. 已知边界

- 桥接层工具（`WorkspaceToolProvider`）在调用时即时执行并回填结果；对话中产生的动作卡片如需「先确认后执行」，走 `/ai/actions` 审批流。
- 模型供应商如不支持 tool calling，Agent 退化为纯文本回复（不影响普通助手功能）。
