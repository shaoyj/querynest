# AGENTS.md — QueryNest AI 工程指南

> 本文件是 AI 编码工具（Claude Code / Codex / Cursor / Copilot / Gemini CLI 等）进入本仓库的**唯一入口**。
> 目标：不改动无关代码的前提下，准确理解项目结构、数据流与约束，快速完成需求并给出真实验证。
> 修改项目前请先读完「硬约束」和对应「修改配方」，再动手。

## 1. 项目一句话

**QueryNest** 是本地运行的开源数据库管理工具（MySQL / MariaDB / Redis）：Go 1.23 本地服务 + Vue 3 Web 界面，前端构建产物通过 `go:embed` 打进单个可执行文件，启动后只监听 `127.0.0.1` 并自动打开浏览器；数据保存在本机 SQLite 与系统凭据库，无云端依赖。

- 仓库名 / 品牌名：`QueryNest`（小写标识 `querynest`；环境变量 `QUERYNEST_TOKEN`；可执行文件 `querynest-<os>-<arch>`）
- 许可证：MIT
- 版本号：`0.1.1`（`backend/main.go` 的 `version`、`frontend/package.json`、`scripts/build.sh` 默认 `VERSION`）；**未经用户明确要求不要改版本号**

## 2. 快速命令

```bash
# 后端单元测试（config / guard / redisx）
cd backend && gofmt -l internal main.go && go test ./...

# 前端类型检查 + 构建（产物写入 backend/internal/web/dist，供 go:embed 打包）
cd frontend && pnpm build          # vue-tsc --noEmit && vite build

# 一键构建 5 平台单文件到 dist/
./scripts/build.sh                 # VERSION=1.2.0 ./scripts/build.sh 可指定版本
SKIP_FRONTEND=1 ./scripts/build.sh # 仅重编 Go（复用已有前端产物）

# 本地开发（Go 127.0.0.1:18080 + Vite 127.0.0.1:5173，固定开发令牌）
./scripts/dev.sh

# 端到端回归（需要真实 MySQL 8 / MariaDB 11，见 scripts/e2e.py 文件头）
python3 scripts/e2e.py
```

> 只改前端后若直接 `go build`，打包进二进制的仍是旧 `dist` —— **先 `pnpm build`**。

## 3. 目录地图

```
.
├── AGENTS.md / CLAUDE.md（符号链接）  本文件：AI 工程入口
├── llms.txt                            AI / 搜索引擎可读的简短项目说明
├── README.md                           用户向：功能、快速开始、权限摘要、限制
├── LICENSE                             MIT
├── docs/
│   ├── INDEX.md                        文档导航（新增/修改文档必须登记）
│   ├── architecture.md                 架构、数据流、SQLite 模型、权限守卫、安全与性能
│   ├── api.md                          API 契约、请求头、错误码、权限矩阵
│   ├── mcp.md                          本地 MCP 服务：桥接配置、工具清单、安全边界与同步流程
│   ├── usage.md                        使用教程（MySQL 工作台 / 常用语句 / Redis）
│   ├── security-performance.md         测试环境、验证方法、实测结果、未覆盖项
│   ├── third-party-licenses.md         第三方依赖与许可证
│   ├── seo.md                          SEO 与 GitHub 仓库元信息配置
│   └── assets/                         Logo（SVG / PNG）、OG 封面图
├── scripts/
│   ├── build.sh / build.ps1            前端构建 + 跨平台 Go 编译
│   ├── dev.sh                          后端 + Vite 开发环境
│   └── e2e.py                          真实 MySQL/MariaDB 端到端回归脚本
├── frontend/
│   ├── index.html                      页面模板（注入 __APP_TOKEN__、SEO meta / JSON-LD / 图标）
│   ├── public/                         静态资源：favicon / 图标 PNG / site.webmanifest / robots.txt / logo.svg
│   └── src/
│       ├── main.ts / App.vue           入口；App.vue 负责标签页组件映射与全局对话框挂载
│       ├── types.ts                    全部共享类型（Connection / TabType / Redis* 等）
│       ├── api/http.ts                 请求封装（X-App-Token、错误转换、取消查询）
│       ├── api/index.ts                按领域封装的后端 API 调用
│       ├── stores/app.ts               全局单例状态与标签页管理（无 Pinia）
│       ├── styles/theme.css            浅 / 深主题 CSS 变量与通用样式
│       ├── utils/
│       │   ├── format.ts               单元格展示、所见即所得 TSV、剪贴板、时间/字节格式化
│       │   ├── quickSql.ts             常用 SQL / Redis 命令模板注册表（按引擎过滤）、参数校验、生成、词法着色
│       │   ├── shortcuts.ts            全局快捷键动作定义、偏好读写、组合键规范化与匹配
│       │   └── redis.ts                Redis 类型标签、TTL 格式化、回复文本化、写命令判断
│       └── components/
│           ├── 布局：TopBar / Sidebar / TabBar / StatusBar / WelcomeView / BrandLogo
│           ├── MySQL：SqlTab（Monaco 工作台）/ DataTab + DataGrid（数据）/ StructureTab（结构）
│           │         DatabaseInfoTab（库信息）/ 各类 Dialog / DdlPreviewDialog
│           ├── 常用语句：QuickSqlDrawer（按引擎过滤 + 默认全收 / 手风琴分组 + 搜索 + 参数表单 + 预览 + 直接执行）
│           ├── 快捷键：ShortcutDialog（录制 / 冲突检测 / 恢复默认 / 保存生效，TopBar 右上角入口）
│           └── Redis：RedisConsoleTab（REPL）/ RedisReplyView（回复渲染）
│                     RedisKeyBrowser（侧栏键空间）/ RedisKeyTab（分类型键详情）
└── backend/
    ├── main.go                         参数解析、`mcp` stdio 子命令、随机令牌、端口策略（-port > 界面保存端口 > 默认 54321，占用顺延、回落随机）、runtime.json、自动打开浏览器、优雅退出
    └── internal/
        ├── api/                        HTTP 层：安全中间件、路由、处理器、统一错误
        │   ├── server.go               Server、secure 中间件（Host/Origin/Token/CSP）、JSON 与错误
        │   ├── routes.go               声明式路由表 routeTable（含 skipMCP 标注）+ 静态资源服务（index.html 注入令牌）
        │   ├── connections.go          数据源 CRUD、测试、ping、逻辑库列表（按 engine 分支）
        │   ├── groups.go               数据源分组 / SQL 收藏分组（同一套 kind 模型）
        │   ├── query.go                SQL 工作台执行、取消、历史、收藏
        │   ├── export.go               导出 CSV / Excel（POST /api/export，可选 path 写本地）
        │   ├── import.go               CSV 导入表（POST .../rows/import，normal+）
        │   ├── mcp.go                  POST /api/mcp 与 MCP 工具的进程内回环执行
        │   ├── redis.go                Redis 命令执行、键空间扫描、键详情读取
        │   ├── tables.go               库/表 DDL、表结构、结构变更（?preview=1 仅生成 SQL）
        │   └── rows.go                 表数据分页查询、增改删、复制、CSV 导出
        ├── mcp/                        MCP 协议与工具目录（catalog / rpc / stdio / runtime）
        ├── xlsx/                       最小单工作表 .xlsx 生成器（纯标准库）
        ├── guard/                      MySQL SQL 词法分析与三级权限守卫（guard.go + guard_test.go）
        ├── sqlx/                       MySQL 访问层：pool / meta / result / dml / alter / import
        ├── redisx/                     Redis 访问层（纯标准库）：resp / command / client / guard + 测试
        ├── config/                     SQLite 本地存储（store.go + store_test.go）
        ├── secret/                     系统凭据库 + AES-256-GCM 回退（接口永不返回密码）
        ├── web/                        embed.go：go:embed all:dist 前端构建产物
        └── web/dist/                   前端构建输出（生成物，勿手改）
```

## 4. 架构与关键数据流

### 4.1 请求链路
`浏览器 → secure 中间件（Host 白名单 / Origin 同源 / X-App-Token / JSON Content-Type / CSP）→ ServeMux 路由 → handler → 解析 connectionId 取配置与密码 → guard 权限校验 → 连接池执行 → 统一 JSON 响应 / 错误码 →（查询类）写历史`

- 路由集中在 `internal/api/routes.go`，使用 Go 1.22+ `"METHOD /api/..."` 模式。
- 错误响应统一 `{ "error": { "code": "...", "message": "..." } }`；常见 code：`BAD_REQUEST`、`NOT_FOUND`、`PERMISSION_DENIED`、`CONFIRM_REQUIRED`、`QUERY_TIMEOUT`、`QUERY_CANCELED` 等，完整表见 `docs/api.md`。
- 部署形态：`GET /` 返回注入 `__APP_TOKEN__` 的 `index.html`，前端从 `<meta name="app-token">` 读取并放到 `X-App-Token`。

### 4.2 数据源与引擎
- `connections.engine`：`mysql`（默认）/ `redis`；类型由 `config.EngineMysql` / `config.EngineRedis` 表示，前端统一用 `store.engineOf(conn)` / `store.activeEngine`。
- MySQL 专属路由（库表结构、DML、DDL、`/api/query`）遇到 Redis 数据源返回 400 提示使用 Redis 控制台。
- Redis 逻辑库 `GET /api/connections/{id}/databases` 返回 `{ version, databases: [{name:"0"}, ...] }`（数量来自 `CONFIG GET databases`，默认 16）。

### 4.3 权限守卫（必须服务端强制）
- MySQL：`internal/guard.Check(mode, sql)` 词法分析（跳过字符串、反引号、注释、条件注释）逐条判定 `KindRead / KindDML / KindDDL / KindDeny`；多语句任一条越权即整批拒绝；无法可靠识别时保守拒绝。账号权限语句（`CREATE/ALTER/DROP/RENAME USER`、`GRANT`、`REVOKE`、`FLUSH PRIVILEGES`）为 `KindDDL`（仅管理），`DROP USER` 标记 `Dangerous`；其他 `FLUSH`、存储过程/触发器/事件、`SET`、`CALL`、`LOAD`、事务控制、`KILL`、`SHUTDOWN` 等永远拒绝。
- Redis：`internal/redisx.Check(mode, args)` 分级白名单——`readCmds`（全模式）、`writeCmds`（normal/admin）、`adminCmds`（仅 admin）、`denyCmds`（永不执行）；带子命令的 `CONFIG/CLIENT/ACL/CLUSTER/SLOWLOG/MEMORY/LATENCY` 与 `SORT STORE` 细分处理；**未登记命令默认拒绝**。
- 危险操作：删库 / 删表 / 删数据等需 `?confirm=<名称>` 或前端二次确认；DDL 走「生成 SQL → 预览 → 确认 → 执行」。

### 4.4 本地存储（SQLite，`querynest.db`）
- 表：`connections`、`groups`（`kind` = `connection` / `query`）、`history`、`favorites`、`settings`；密码**不落库**，存系统凭据库，不可用时回退 `secrets.json`（AES-256-GCM，`secrets.key` 0600）。
- 旧库升级通过 `migrateColumns()`（`PRAGMA table_info` 检测补列），`CREATE TABLE IF NOT EXISTS` 不会修改已有表。
- 旧版 `config.json` 首次启动自动迁移。

### 4.5 前端状态与标签页
- 全局单例：`import * as store from '@/stores/app'`，使用 `store.state.*` 与导出的动作函数（`openSqlTab` / `openRedisTab` / `openRedisKeyTab` / `bumpRedis` 等），不引入 Pinia/Vuex。
- 标签页类型 `TabType`：`sql` / `data` / `structure` / `dbinfo` / `redis` / `rediskey`；新增类型需改 `types.ts` → `stores/app.ts` 打开函数与 `tabTypeLabel` → `App.vue` 组件映射 → `TabBar.vue` 标题，若侧栏入口需要则改 `Sidebar.vue`。
- Element Plus 组件通过 `unplugin-vue-components` 自动导入；**图标需显式 import**（`@element-plus/icons-vue`）。`auto-imports.d.ts` / `components.d.ts` 为自动生成文件。

## 5. 硬约束（违反即返工）

1. **最小改动**：先读调用链与数据流再改；只改与需求相关的文件，不做无关重构、不新增 Manager/Wrapper 等抽象层、不添加无依据兜底。
2. **权限校验必须在 Go 层**：前端隐藏/禁用按钮只是体验；新增接口要调用 `requireMode`，SQL 走 `guard`，Redis 走 `redisx.Check`。
3. **不新增第三方依赖**：Redis 客户端 `internal/redisx` 是纯标准库自研实现；后端不引入 Web 框架；前端不新增 UI 库。新增依赖前先说明理由并获授权。
4. **不用 `v-html`**：前端全部文本插值；SQL 高亮用 `tokenizeSql()` 产出 token 再文本插值渲染（CSP `script-src 'self'`）。
5. **密码安全**：密码只经 `secret.Manager` 存取，不写日志、不进历史、不在任何 API 响应中返回（列表只返回 `hasPassword`）。
6. **数据库 schema 变更**：必须同步 `schema` 常量、`migrateColumns()`、`connCols`/`scanConnections`/`SaveConnection`、`store_test.go`。
7. **契约与文档同步**：新增/修改 API 必须更新 `docs/api.md`；权限规则变化更新 `README.md`、`docs/architecture.md`、`docs/api.md`；新增或修改文档在 `docs/INDEX.md` 登记。
8. **中文**：界面文案、注释、文档均为简体中文；技术标识（如 `SELECT`、`HSET`）保留原文。
9. **真实数据验证**：`go test ./...` 与 `pnpm build` 只是最低门槛；涉及数据库/Redis 的改动要用真实实例验证（见第 7 节），UI 改动要在真实浏览器检查布局、交互与浅/深色主题。
10. **不手改生成物**：`backend/internal/web/dist/`、`frontend/src/auto-imports.d.ts`、`frontend/src/components.d.ts` 是构建/插件产物；`dist/` 与 `.dev-data/` 已忽略。
11. **`__APP_TOKEN__` 占位符**：`frontend/index.html` 必须保留 `<meta name="app-token" content="__APP_TOKEN__" />`，后端 `serveIndex` 依赖它注入会话令牌。
12. **API 与 MCP 同步**：新增 / 修改 API 路由必须在 `backend/internal/mcp/catalog.go` 登记对应工具（或在该路由 `skipMCP` 写明不暴露原因）；`go test ./...` 的 `TestEveryRouteCoveredByMCPTool` 会强制校验「路由 ↔ 工具」双向一致，遗漏即失败。工具调用只做「参数 → 本地 API」映射，不得绕过服务端校验。

## 6. 常见修改配方

### 6.1 新增 API 接口
1. `internal/api/routes.go` 的 `routeTable()` 登记路由（必须走路由表，勿直接 `mux.HandleFunc`）；
2. 在对应 handler 文件中实现（`connections.go` / `tables.go` / `rows.go` / `query.go` / `export.go` / `import.go` / `redis.go` / `groups.go` / `sqlfiles.go`），复用 `decodeBody`、`respondError`、`requireMode`、`writeJSON`；
3. 在 `internal/mcp/catalog.go` 增加对应 MCP 工具（`Route` 与路由表完全一致，`Path` 用业务参数名占位，`Query` 列出查询串参数，非 JSON 响应标 `Raw: true`），并运行 `go test ./...` 确认 `TestEveryRouteCoveredByMCPTool` 通过；
4. 前端 `api/index.ts` 加封装，`types.ts` 加类型；
5. 更新 `docs/api.md` 与 `docs/mcp.md` 工具清单（及权限矩阵如涉及）。

### 6.2 新增常用 SQL 模板
- 只改 `frontend/src/utils/quickSql.ts`：在 `QUICK_SQL_TEMPLATES` 增加模板（`engine` 缺省 `mysql`、分类、id、标题、描述、所需权限 `requires`、字段定义、`build(values, ctx)`、是否 `danger` / `readonly`）；Redis 模板需同时满足 `redisx` 守卫分级（只读 / 写入 / 管理），面板按当前数据源引擎用 `categoriesForEngine/templatesForEngine` 过滤。
- 标识符用反引号 + 校验规则 `identRule`，字符串单引号/反斜杠转义；执行复用 `POST /api/query`，抽屉无需改。
- 完成后用 Node 加载该模块自检全部模板默认值校验通过，并在真实 MySQL 执行新模板。

### 6.3 新增 / 调整 Redis 命令权限
- 只改 `internal/redisx/guard.go` 的 `readCmds` / `writeCmds` / `adminCmds` / `denyCmds` 或子命令分支，**同步补 `redisx_test.go` 用例**（各模式允许/拒绝、子命令、未登记命令拒绝）。
- 新增 Redis 前端能力优先复用现有 `POST /api/redis/exec` 与 `RedisReplyView`；键空间接口只有 `keys` 与 `key` 两个读接口。

### 6.4 新增连接字段 / 数据源类型
- 字段：`config/store.go` schema + `migrateColumns` + `connCols` + `scanConnections` + `SaveConnection` + `store_test.go`；`api/connections.go` 的 `connectionInput` 与 `normalize` 校验；前端 `types.ts`、`ConnectionDialog.vue`。
- 新引擎（如第三类数据源）：新增 `backend/internal/<engine>` 包；`config.Engine*` 常量；`api/connections.go` 按类型分支（校验、测试、`/databases`）、`pool` 生命周期（创建/更新/删除/关闭）；新路由文件 + `routes.go`；前端 `Engine` 类型、`ConnectionDialog` 引擎卡片、`engineOf/activeEngine`、独立标签页组件与侧栏浏览组件、`App.vue` 注册、`TabBar/TopBar/StatusBar/WelcomeView` 文案。**不同数据源使用各自独立的查询风格与界面，不共用 SQL 编辑器。**

### 6.5 修改 MySQL 权限规则
- 只改 `internal/guard/guard.go`（`classify` / denied 表 / `Dangerous` 标记），**必须补 `guard_test.go`**（含注释/字符串/条件注释混淆与多语句越权用例），并同步 `docs/api.md` 权限表、`README.md`、`docs/architecture.md`。

### 6.6 Redis 前端界面
- 控制台：`RedisConsoleTab.vue`（REPL、历史、快捷命令、取消）；渲染：`RedisReplyView.vue`；侧栏键列表：`RedisKeyBrowser.vue`；键详情：`RedisKeyTab.vue`；展示辅助：`utils/redis.ts`。
- 写命令执行成功后调用 `store.bumpRedis()`，键浏览器与当前键详情依赖 `store.state.redisRev` 自动刷新。

## 7. 验证要求与已知环境

| 改动类型 | 最低验证 |
| --- | --- |
| 后端逻辑 / 守卫 | `gofmt -l internal main.go`、`go test ./...`；涉及 SQL/Redis 时启动真实服务用真实 MySQL 8 / Redis 7 验证接口、权限拦截与数据结果 |
| 前端界面 | `cd frontend && pnpm build`（含 `vue-tsc`）；用真实浏览器（Playwright/Chromium）点击验证并截图检查布局、浅/深色主题与交互，控制台无异常 |
| 打包 / 文档 | `./scripts/build.sh` 后启动 `dist/querynest-darwin-arm64 --no-browser --port <port> --data-dir /tmp/<dir>` 冒烟，确认首页与静态资源 200 |

- 测试临时实例建议 Docker（`mysql:8.0`、`redis:7`），不要碰宿主机已有数据库；临时容器、`/tmp` 数据与截图在收尾时清理。
- 后端可固定令牌启动便于接口验证：`QUERYNEST_TOKEN=devtoken123 ./querynest --no-browser --port 18081 --data-dir /tmp/qn-dev`，请求带 `X-App-Token: devtoken123`。
- 禁止伪造测试结果或跳过验证；未验证项在交付时明确标注。

## 8. 文档地图

| 文件 | 用途 |
| --- | --- |
| `AGENTS.md`（本文件） | AI 工程入口：结构、约束、修改配方 |
| `llms.txt` | 面向 AI 工具 / 搜索引擎的简短项目索引 |
| `README.md` | 用户向介绍：功能、快速开始、权限、限制、文档索引 |
| `docs/INDEX.md` | 全部文档导航（新增文档必须登记） |
| `docs/architecture.md` | 架构、目录、数据流、SQLite 模型、守卫、安全与性能设计 |
| `docs/api.md` | 接口契约、错误码、SQL / Redis 权限矩阵 |
| `docs/mcp.md` | 本地 MCP 服务配置、全量工具清单、安全边界与新增 API 同步流程 |
| `docs/usage.md` | 使用教程（含常用语句模板与 Redis 数据源） |
| `docs/security-performance.md` | 验证环境、测试方法、实测数据、未覆盖项 |
| `docs/third-party-licenses.md` | 第三方依赖与许可证 |
| `docs/seo.md` | SEO 元信息、OG 图、GitHub 仓库描述与 topics |
