### skip-bridge（后端桥服务骨架）

这个仓库提供一个 Go（标准库为主）的后端服务骨架，用于对接 Skip API，给前端跨链桥提供：

- **meta**：资产列表、venue 列表
- **quote**：路线与报价（基于 Skip `v2/fungible/route`）
- **route**：生成可签名交易（基于 Skip `v2/fungible/route` + `v2/fungible/msgs`）
- **1 次签名优先策略**：默认强制 `txs_required == 1` 且 `msgs.txs` 仅 1 笔

详细实施方案与验收标准见 `docs/实施方案.md`。

### OpenAPI（Swagger）

接口文档见 `docs/openapi.yaml`（OpenAPI 3.0）。

### 本地启动

```bash
go run ./cmd/bridge-api
```

默认监听 `:8080`。

### 一键联调（PowerShell）

启动服务后，运行：

```bash
powershell -ExecutionPolicy Bypass -File scripts/demo.ps1
```

如服务不是跑在本机 `:8080`，可以设置：

- `BRIDGE_BASE_URL`：例如 `http://127.0.0.1:8080`

### 配置（环境变量）

- **BRIDGE_LISTEN_ADDR**：HTTP 监听地址（默认 `:8080`）
- **BRIDGE_LOG_LEVEL**：`DEBUG|INFO|WARN|ERROR`（默认 `INFO`）
- **SKIP_BASE_URL**：Skip API BaseURL（默认 `https://api.skip.build`）
- **SKIP_API_KEY**：Skip API Key（可选，建议申请以解除速率限制）
- **SKIP_AUTH_HEADER**：鉴权头名称（默认 `Authorization`，可改为 `x-api-key` 等）
- **SKIP_AUTH_FORMAT**：鉴权值格式，`raw`（直接填 key）或 `bearer`（Bearer 前缀）（默认 `raw`）
- **SKIP_TIMEOUT**：请求 Skip 超时（默认 `30s`）
- **BRIDGE_REQUIRE_ONE_TX**：是否强制 1 次签名（默认 `true`）
- **BRIDGE_DEFAULT_SLIPPAGE_TOLERANCE_PERCENT**：默认滑点（默认 `1`）

### 申请 Skip API Key

1. 加入 [Skip Discord](https://discord.gg/skip)
2. 提交 support ticket，提供：项目名称、联系方式、简要描述
3. 获取 API Key 后设置环境变量 `SKIP_API_KEY`

> 不带 API Key 也可调用，但会受全局速率限制。带 Key 可享受无限速、更低手续费分成、月度统计等权益。


