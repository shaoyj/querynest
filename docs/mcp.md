# 本地 MCP（Model Context Protocol）服务

QueryNest 内置本地 MCP 服务，让 AI 客户端（Claude Code / Claude Desktop / Cursor / WorkBuddy 等）**像人一样操作 QueryNest**：数据源管理、库表浏览、表结构与数据增删改查、SQL 工作台、CSV 导入 / 导出、SQL 文件、Redis 命令与键浏览等全部功能都有对应的 MCP 工具。

> 设计目标：**工具目录是 API 能力的完整投影**。`backend/internal/mcp/catalog.go` 为每条本地 API 路由登记工具，`backend/internal/api/routes.go` 的路由表与工具目录由单元测试 `TestEveryRouteCoveredByMCPTool` 强制对齐——新增 API 路由若没有对应 MCP 工具（或未在路由表 `skipMCP` 写明原因），`go test ./...` 直接失败。

## 1. 架构与数据流

```
AI 客户端 ──stdio JSON-RPC──▶ querynest mcp（桥接子进程）
                                     │  读取数据目录 runtime.json（URL + 会话令牌）
                                     ▼
                        POST http://127.0.0.1:<port>/api/mcp
                                     │  （X-App-Token + Content-Type，和界面同一安全中间件）
                                     ▼
                    工具目录（internal/mcp）→ 进程内回环 HTTP 调用本地 API
                                     │  （走完整路由 → 权限校验 / SQL 守卫 / Redis 守卫）
                                     ▼
                               MySQL / Redis / 本地文件
```

- **单一事实源**：MCP 工具不复制业务逻辑，只做「参数 → 本地 API 请求」映射；权限、校验、错误码与界面完全一致（只读模式拒绝写操作、DDL 需要 admin、危险操作校验 `confirm`）。
- **传输方式**：
  - **stdio（推荐）**：`querynest mcp` 子命令作为 stdio MCP 服务，逐行转发 JSON-RPC 到运行中的 QueryNest；主程序启动时把 `{ url, token, pid, version }` 写入数据目录 `runtime.json`（权限 `0600`），退出时清理。
  - **HTTP**：也可直接 `POST http://127.0.0.1:<port>/api/mcp`，请求头带 `X-App-Token: <令牌>` 与 `Content-Type: application/json`（令牌见启动打印地址或 `runtime.json`，也可通过 `get_meta` 工具获取）。
- 协议：JSON-RPC 2.0，支持 `initialize`、`notifications/initialized`（通知不回响应，HTTP 202）、`ping`、`tools/list`、`tools/call`；协议版本 `2024-11-05`。

## 2. 配置 MCP 客户端

先正常启动 QueryNest（保持运行），再在 MCP 客户端中把 `querynest` 可执行文件配置为 stdio 服务：

```json
{
  "mcpServers": {
    "querynest": {
      "command": "/path/to/querynest",
      "args": ["mcp"]
    }
  }
}
```

- 若 QueryNest 使用 `-data-dir <目录>` 启动，子命令必须指向同一数据目录：`"args": ["-data-dir", "/your/data/dir", "mcp"]`（参数需写在 `mcp` 之前）。
- 也可用环境变量显式指定：`QUERYNEST_URL=http://127.0.0.1:<port>` 与 `QUERYNEST_TOKEN=<令牌>`（优先于 `runtime.json`）。
- 未发现运行中的实例时，`querynest mcp` 会直接退出并在 stderr 给出提示；启动后再连接即可。
- HTTP 直连方式：`POST http://127.0.0.1:<port>/api/mcp`，每条请求附带 `X-App-Token` 与 `Content-Type: application/json`，响应为 JSON-RPC 结果（通知返回 202 无响应体）。

## 3. 工具清单

`tools/list` 返回全部工具及 JSON Schema（`inputSchema`）；工具调用结果统一为 `content: [{ type: "text", text }]`，成功时 `text` 是 API 返回的 JSON（原始文本不做美化），失败时 `isError: true` 且 `text` 为「错误信息（错误码）」。

参数约定：路径参数（如 `connectionId` / `database` / `table` / `path` 等）作为工具参数传入；标记为「查询串」的字段走 URL query（如 `preview`、`dir`、`pattern`），其余非路径参数作为 JSON 请求体。

### 元信息与设置

| 工具 | 对应接口 | 说明 |
| --- | --- | --- |
| `get_meta` | `GET /api/meta` | 版本、系统凭据库是否可用、会话令牌 |
| `get_settings` | `GET /api/settings` | 主题与界面偏好 |
| `set_theme` | `PUT /api/settings` | 设置 `light` / `dark` 主题 |
| `save_prefs` | `PUT /api/settings/prefs` | 保存 / 删除界面偏好（键需 `querynest.` 前缀，值 `null` 删除） |

### 分组

| 工具 | 对应接口 | 说明 |
| --- | --- | --- |
| `list_groups` | `GET /api/groups` | 数据源分组与 SQL 收藏分组 |
| `create_group` | `POST /api/groups` | `kind`：`connection` / `query` |
| `update_group` | `PUT /api/groups/{id}` | 重命名分组 |
| `delete_group` | `DELETE /api/groups/{id}` | 删除分组（不删内部数据源 / 收藏） |

### 数据源

| 工具 | 对应接口 | 说明 |
| --- | --- | --- |
| `list_connections` | `GET /api/connections` | 全部数据源（ID、引擎、主机端口、权限模式等） |
| `create_connection` | `POST /api/connections` | 新建 MySQL / Redis 数据源（密码只写不出） |
| `update_connection` | `PUT /api/connections/{id}` | 更新配置；`password` 留空保持原密码，`clearPassword` 可清除 |
| `delete_connection` | `DELETE /api/connections/{id}` | 删除数据源及已保存密码 |
| `test_connection` | `POST /api/connections/test` | 用参数试连（不保存） |
| `ping_connection` | `POST /api/connections/{id}/ping` | 探测已保存数据源是否连通 |

### 数据库

| 工具 | 对应接口 | 说明 |
| --- | --- | --- |
| `list_databases` | `GET /api/connections/{id}/databases` | 有权限访问的数据库（系统库带 `system: true`） |
| `create_database` | `POST /api/connections/{id}/databases` | 新建库（admin） |
| `drop_database` | `DELETE /api/connections/{id}/databases/{db}` | 删库（admin，不可撤销，自动附带 `confirm`） |
| `database_info` | `GET /api/connections/{id}/databases/{db}/info` | 库信息与建库 DDL |
| `list_objects` | `GET /api/connections/{id}/databases/{db}/objects` | 表与视图列表 |
| `list_tables` | `GET /api/connections/{id}/databases/{db}/tables` | 表与视图列表（同 `list_objects`） |

### 表结构与 DDL

| 工具 | 对应接口 | 说明 |
| --- | --- | --- |
| `create_table` | `POST /api/connections/{id}/databases/{db}/tables` | 建表（admin）；`preview: true` 仅返回 SQL |
| `get_table_structure` | `GET .../tables/{table}/structure` | 字段、索引、主键、自增与建表 DDL |
| `alter_table` | `POST .../tables/{table}/alter` | 加 / 改 / 删字段、索引、重命名表、改注释（admin）；`preview` 仅预览 |
| `drop_table` | `DELETE .../tables/{table}` | 删表（admin，不可撤销，自动附带 `confirm`） |

### 表数据 CRUD 与导入导出

| 工具 | 对应接口 | 说明 |
| --- | --- | --- |
| `query_rows` | `POST .../tables/{table}/rows/query` | 分页查询，`filters` / `filterLogic`（`and` 默认 / `or`）/ `search` / `sort`，单页最多 500 行 |
| `insert_row` | `POST .../tables/{table}/rows` | 插入一行（normal+），`values` 为字段 → `{set, null?, value?}` |
| `update_row` | `PUT .../tables/{table}/rows` | 更新一行（normal+），`old` 定位 + `changes` 修改 |
| `delete_rows` | `DELETE .../tables/{table}/rows` | 删除一至多行（normal+，最多 1000 行，事务回滚） |
| `duplicate_row` | `POST .../tables/{table}/rows/duplicate` | 复制一行（排除自增列与生成列） |
| `export_table_rows` | `POST .../tables/{table}/rows/export` | 导出表数据 CSV（最多 50 万行）；传 `path` 写文件，否则返回 CSV 文本 |
| `import_csv` | `POST .../tables/{table}/rows/import` | CSV 导入表（normal+，单事务，最多 5 万行）；`csv` 文本或 `path` 二选一，默认首行表头、空字段写 NULL |
| `export_rows` | `POST /api/export` | 把 `columns + rows` 导出为 CSV / XLSX 文件（`path` 必填，写入本机）；`columns` 可直接传 `execute_sql` 返回的列描述数组 |

### SQL 工作台与收藏

| 工具 | 对应接口 | 说明 |
| --- | --- | --- |
| `execute_sql` | `POST /api/query` | 执行 SQL（受权限模式与 SQL 守卫约束，可多语句） |
| `cancel_query` | `POST /api/query/cancel` | 取消查询（`execute_sql` 传入 `queryId`） |
| `list_history` | `GET /api/history` | 最近 200 条 SQL 执行历史（可按数据源过滤） |
| `clear_history` | `DELETE /api/history` | 清空历史（不可撤销） |
| `list_favorites` | `GET /api/favorites` | 全部 SQL 收藏 |
| `add_favorite` | `POST /api/favorites` | 收藏 SQL |
| `update_favorite` | `PUT /api/favorites/{id}` | 重命名 / 移动收藏分组 |
| `delete_favorite` | `DELETE /api/favorites/{id}` | 删除收藏 |

### SQL 文件库（本地 SQLite）

| 工具 | 对应接口 | 说明 |
| --- | --- | --- |
| `list_sql_files` | `GET /api/sql-files` | 列出 SQL 文件库中的全部文件元信息（含 `folder` 所属文件夹，按更新时间倒序） |
| `save_sql_file` | `POST /api/sql-files` | 新建 SQL 文件（可选 `folder` 放入文件夹；同名忽略大小写会返回冲突） |
| `read_sql_file` | `GET /api/sql-files/{fileId}` | 读取文件完整内容 |
| `update_sql_file` | `PUT /api/sql-files/{fileId}` | 更新内容、重命名或移动到文件夹（`name` / `folder` / `content` 至少传一个；`folder` 传空串移回未分组） |
| `rename_sql_folder` | `PUT /api/sql-files/folders/{folder}` | 重命名文件夹（`folder` 原名称 + `name` 新名称，其中文件一起移动） |
| `delete_sql_folder` | `DELETE /api/sql-files/folders/{folder}` | 删除文件夹并把其中查询移回未分组（不删除查询本身） |

### Redis

| 工具 | 对应接口 | 说明 |
| --- | --- | --- |
| `redis_exec` | `POST /api/redis/exec` | 执行 Redis 命令（`args` 数组或 `command` 文本，受命令守卫约束） |
| `redis_scan_keys` | `GET /api/redis/keys` | SCAN 扫描键（pattern / cursor / count） |
| `redis_get_key` | `GET /api/redis/key` | 读取键详情（按类型解析） |

### MCP 协议入口

`POST /api/mcp` 是 MCP 协议入口自身，在路由表中以 `skipMCP` 标注，不映射回工具（避免递归调用）。

## 4. 安全与边界

- `/api/mcp` 与界面共用同一套安全中间件：Host 白名单、`X-App-Token`、同源校验与 `Content-Type` 校验；stdio 桥接从 `runtime.json`（`0600`）读取令牌，不经过网络暴露。
- 所有工具都经由本地 API 的完整处理链执行：MySQL 走 `guard.Check` 与 `requireMode`，Redis 走 `redisx.Check`，DDL / 数据修改读取连接自身的 `accessMode`；危险操作仍需 `confirm` 语义（工具已自动附带目标名）。
- 工具返回的错误不会包含密码；`list_connections` 只返回 `hasPassword`。
- 本地文件能力边界：`export_rows` / `export_table_rows` / `import_csv` 的 `path` 是运行 QueryNest 的**本机**路径（支持 `~`），属于本机单用户工具的信任模型；SQL 文件库保存在本地 SQLite（`sql_files` 表），不读写用户目录文件。
- 限制：`import_csv` 单次最多 5 万行、通过 `path` 读取的 CSV 限 32MB 且须为 UTF-8（界面导入会自动识别 GBK/GB18030）；`export_rows` 单次最多 10 万行、请求体 32MB；`export_table_rows` 最多 50 万行；`query_rows` 单页最多 500 行。
- 已知限制：`runtime.json` 只记录最近启动的实例，同时运行多个不同端口的 QueryNest 时，stdio 桥接默认连接最近写入的那个实例；需要指定实例时用 `QUERYNEST_URL` / `QUERYNEST_TOKEN`。

## 5. 后续开发：新增 API 时如何保持 MCP 不遗漏

1. 在 `backend/internal/api/routes.go` 的 `routeTable()` 增加路由条目（`method` / `pattern` / `handler` / `skipMCP`）；不要绕过路由表直接 `mux.HandleFunc`。
2. 在 `backend/internal/mcp/catalog.go` 增加对应 `Tool`：填写 `Name`、`Description`、`Schema`、`Route`（与路由表完全一致）、`Path`（参数占位符使用便于 AI 理解的参数名）、需要走 query 的参数放入 `Query`；文件流等非 JSON 响应标记 `Raw: true`。
3. 运行 `go test ./...`：`TestEveryRouteCoveredByMCPTool` 会检查「路由 → 工具」与「工具 → 路由」双向一致（重复工具名、缺少说明、`inputSchema` 非 object 都会失败）。
4. 在 `docs/api.md` 与本文件工具清单中补充说明；若涉及权限变化，同步更新 `README.md` 与 `docs/architecture.md` / `docs/usage.md`。
5. UI 专属、确实不应暴露给 AI 的路由，在 `apiRoute.skipMCP` 写明原因，测试会放行但要求给出理由。
