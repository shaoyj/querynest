# 架构设计

## 1. 设计目标

- **单文件交付**：前端构建产物通过 `go:embed` 嵌入 Go 可执行文件，用户只运行一个程序；不需要安装 Node/Go，也不依赖 Electron 等重量级桌面框架。
- **本地优先**：只监听 `127.0.0.1`，所有数据保存在本机数据目录；不上传任何信息到外部。
- **简单直接、方便迭代**：
  - 按职责分包，每个包只做一件事；不引入 Manager / Wrapper 等中间层、不为未来数据库预设计复杂框架。
  - API 路由集中登记在一处（`internal/api/routes.go`），新增功能按「路由 → handler → 前端 `api/index.ts` 封装 → 页面」四步接入。
  - 前端界面按标签页类型（SQL / 数据 / 结构 / 库信息）拆分独立组件，新增一种标签页只需：`types.ts` 的 `TabType`、`stores/app.ts` 的打开函数、`App.vue` 的组件映射与 `TabBar` 标题逻辑。
  - 分组等通用概念以 `groups(kind, ...)` 一张表承载，`connection` 与 `query` 两种分组共用同一套接口与前端状态，后续增加新的分组对象只需新增 kind。
  - 数据库结构变更统一走「生成 SQL → 预览确认 → 执行」一条链路（`alter.go` 生成与执行共用逻辑，`?preview=1` 仅返回 SQL）。
- **安全边界在服务端**：前端隐藏按钮只是体验优化，所有权限校验、确认参数、输入校验都在 Go 层强制执行。

## 2. 技术选型

| 层 | 选型 | 说明 |
| --- | --- | --- |
| 后端语言 | Go 1.23 | 单二进制、交叉编译简单、并发模型成熟 |
| HTTP | 标准库 `net/http` + `ServeMux` | 使用 Go 1.22+ 的方法与路径参数路由，无需第三方 Web 框架 |
| MySQL 驱动 | `github.com/go-sql-driver/mysql` v1.9.3 | 纯 Go；`ClientFoundRows=true`、默认关闭多语句；`interpolateParams` 未开启，参数均通过占位符传递 |
| Redis 客户端 | 自研 `internal/redisx`（纯标准库） | RESP2 编解码、连接池、命令解析与分级权限守卫；不引入第三方 Redis 依赖 |
| 本地存储 | `modernc.org/sqlite`（纯 Go SQLite） | 无需 CGO，保证 `CGO_ENABLED=0` 跨平台交叉编译；WAL 模式 |
| 密码存储 | `github.com/zalando/go-keyring` + 自研 AES-256-GCM 回退 | macOS Keychain / Windows Credential Manager / Linux Secret Service |
| 前端 | Vue 3 + TypeScript + Vite | `<script setup>`；Element Plus 与 Monaco 均按需加载 |
| 表格 | 自研 `DataGrid.vue` | 固定行高虚拟滚动，避免大数据结果渲染卡顿与整体深度响应式 |
| 编辑器 | monaco-editor（动态 `import()`） | 仅打开 SQL 标签页时加载，独立 chunk |

后端不引入 Gin 等框架，原因：路由数量有限（约 40 个接口）、标准库 `ServeMux` 已支持方法与路径参数、中间件链很短（单一 `secure` 中间件），少一个依赖即可减少体积与升级面。

## 3. 目录结构

```
.
├── README.md                     用户向介绍（Logo / 徽章 / 功能 / 快速开始 / 权限 / 限制）
├── AGENTS.md                      AI 工程入口（CLAUDE.md 为符号链接）
├── llms.txt                       AI / 搜索引擎可读的精简项目索引
├── LICENSE
├── .github/copilot-instructions.md   Copilot 精简指令（指向 AGENTS.md）
├── .cursor/rules/querynest.mdc       Cursor 规则（指向 AGENTS.md）
├── docs/
│   ├── INDEX.md                  文档导航
│   ├── mcp.md                    本地 MCP 服务：桥接方式、工具清单、安全边界与同步流程
│   ├── seo.md                    SEO 与仓库元信息
│   └── assets/                   Logo（SVG / PNG）、OG 封面图与真实界面截图（screenshot-sql.png）
├── scripts/
│   ├── build.sh                  前端构建 + 跨平台 Go 编译
│   ├── build.ps1                 Windows 构建脚本
│   ├── dev.sh                    后端 + Vite 开发环境
│   └── e2e.py                    真实 MySQL / MariaDB 端到端回归脚本
├── backend/
│   ├── main.go                   参数解析、随机令牌、端口策略（默认 54321 / 占用顺延 / 保存端口）、自动打开浏览器、优雅退出
│   ├── go.mod / go.sum
│   └── internal/
│       ├── api/                  HTTP 层：安全中间件、路由、处理器、错误规范
│       │   ├── server.go         Server 结构、secure 中间件、JSON 响应与错误
│       │   ├── routes.go         全部路由登记 + 静态资源 / index 注入令牌
│       │   ├── connections.go    数据源 CRUD、测试、ping、库管理
│       │   ├── groups.go         分组 CRUD（数据源分组 / SQL 收藏分组）
│       │   ├── tables.go         表 / 视图对象、结构、建表、改表（预览）、删表
│       │   ├── rows.go           分页查询、增改删、复制、流式 CSV 导出
│       │   ├── import.go         CSV 导入表（normal+，单事务批量写入）
│       │   ├── query.go          SQL 工作台执行、取消、历史、收藏
│       │   ├── export.go         二维数据导出 CSV / Excel（可选写入本地文件）
│       │   ├── mcp.go            /api/mcp 入口与 MCP 工具的进程内回环执行
│       │   ├── sqlfiles.go       SQL 文件库（本地 SQLite 查询文件）列出、新建、读取、重命名
│       │   ├── paths.go          本机路径解析辅助（~ 展开、转绝对路径）
│       │   └── redis.go          Redis 命令执行、键空间扫描、键详情读取
│       ├── mcp/                  MCP 协议与工具目录（纯标准库）
│       │   ├── catalog.go        全部 MCP 工具声明（与路由表一一覆盖）
│       │   ├── rpc.go            JSON-RPC 2.0 分发（initialize / tools/list / tools/call）
│       │   ├── stdio.go          `querynest mcp` stdio 桥接
│       │   └── runtime.go        数据目录 runtime.json（地址 + 令牌）读写
│       ├── xlsx/                 最小单工作表 .xlsx 生成器（archive/zip + XML，纯标准库）
│       ├── guard/                SQL 词法分析与操作权限判定
│       ├── sqlx/                 MySQL 访问层
│       │   ├── pool.go           连接池缓存、标识符 / 类型 / 字符串校验、友好错误
│       │   ├── meta.go           版本、库列表、对象列表、表结构、库 / 表 DDL
│       │   ├── result.go         同连接多语句执行、结果集扫描与值转换
│       │   ├── dml.go            筛选 / 排序 / 分页查询、单行增改删、复制、CSV 导出
│       │   ├── import.go         CSV 解析、表头映射、事务批量 INSERT（附 planCSVImport 纯函数单测）
│       │   └── alter.go          ColumnDef / AlterOp → ALTER / CREATE SQL 生成与执行
│       ├── redisx/               Redis 访问层（纯标准库）
│       │   ├── resp.go           RESP2 编解码、批量截断与数组上限
│       │   ├── command.go        命令行解析 / 格式化（引号与转义）
│       │   ├── client.go         连接池（按连接 + 配置缓存、按逻辑库分组）、AUTH / SELECT、Pipeline、ServerInfo
│       │   └── guard.go          Redis 命令分级权限守卫
│       ├── config/               本地 SQLite 持久化（连接、分组、历史、收藏、SQL 文件库、设置、旧 JSON 迁移）
│       ├── secret/               系统凭据库探测与 AES-256-GCM 回退
│       └── web/                  go:embed dist 前端静态资源
└── frontend/
    ├── index.html                <meta name="app-token" content="__APP_TOKEN__">、SEO meta / JSON-LD / 图标
    ├── public/                   favicon / 图标 PNG / site.webmanifest / robots.txt / logo.svg
    ├── vite.config.ts            构建输出到 backend/internal/web/dist；按需引入；dev 代理
    └── src/
        ├── api/                 request 封装（自动附带令牌、统一错误）与接口定义
        ├── stores/app.ts        全局状态：连接 / 分组 / 库 / 对象缓存 / 标签页 / 主题 / 对话框
        ├── components/          TopBar、Sidebar、TabBar、StatusBar、各标签页、对话框、DataGrid、MonacoEditor
        │   ├── BrandLogo.vue        品牌 Logo（内联 SVG，随主题/尺寸复用）
        │   ├── QuickSqlDrawer.vue    常用语句面板（按引擎过滤 / 手风琴分组 / 搜索 / 参数表单 / 预览 / MySQL 与 Redis 直接执行）
        │   ├── ShortcutDialog.vue    快捷键自定义对话框（录制组合键 / 冲突检测 / 恢复默认 / 保存生效）
        │   ├── RedisConsoleTab.vue   Redis 命令控制台（REPL）
        │   ├── RedisReplyView.vue    按命令与回复类型结构化渲染
        │   ├── RedisKeyBrowser.vue   键空间 SCAN 浏览与新建 / 删除键
        │   └── RedisKeyTab.vue       分类型键详情与编辑
        ├── utils/format.ts      单元格展示、所见即所得 TSV（toDisplayTSV）、剪贴板、时间与字节格式化等
        ├── utils/quickSql.ts    内置 SQL / Redis 命令模板注册表（按引擎过滤）、参数校验、生成与词法着色
        ├── utils/shortcuts.ts   快捷键动作定义、偏好读写、组合键规范化 / 匹配 / 格式化
        ├── utils/redis.ts       Redis 类型标签、TTL 格式化、回复文本化
        └── styles/theme.css     浅 / 深主题 CSS 变量与通用样式
```

## 4. 启动与请求数据流

1. `main.go` 解析参数（`-port` `-no-browser` `-data-dir`），打开数据目录下的 SQLite（首次自动建表、迁移旧 `config.json`），初始化密码存储（探测系统凭据库）。首选端口解析顺序：命令行 `-port` > SQLite 中界面保存的「下次启动端口」（`settings` 表 `pref:querynest.listenPort`）> 默认 `54321`；保存值非法时记录日志并回落默认端口。
2. 生成 32 字节随机令牌（或使用开发环境的 `QUERYNEST_TOKEN`），在 `127.0.0.1` 上监听首选端口；被占用时依次顺延尝试后续端口（`portScanWindow = 20`），全部不可用时回退系统随机端口，并打印首选 / 实际监听地址。
3. 访问首页时，`serveIndex` 读取嵌入的 `index.html`，将 `__APP_TOKEN__` 替换为本次会话令牌后返回（`Cache-Control: no-store`）。
4. 前端 `initApp()` 从 `<meta name="app-token">` 读取令牌；之后每次请求在 `X-App-Token` 头附带令牌，并发请求 `/api/meta`、`/api/settings`、`/api/connections`、`/api/groups`。
5. `secure` 中间件依次校验：Host 白名单 → 令牌 → `Origin` 同源 → `Sec-Fetch-Site` → 写请求 `Content-Type` → 请求体大小（4MB）。通过后进入路由。
6. 业务处理器按 `connectionId` 取连接配置与已保存密码，从连接池取 `*sql.DB`；对写操作做权限校验与参数校验，再访问数据库。
7. SQL 工作台流程：`guard.Check(mode, sql)` 词法分析并逐条判定权限 → 在超时 context 中登记可取消的 `queryId` → 获取并发信号量 → 在**同一个** `*sql.Conn` 上执行 `USE db` 与全部语句（保证多语句会话一致）→ 结果或错误映射为统一结构返回 → 写入历史（最多 200 条）。常用语句面板的 MySQL 模板复用该流程（前端生成 SQL 后调用 `/api/query`）。
8. Redis 流程：处理器按 `connectionId` 解析配置与密码 → `redisx.Check(mode, args)` 分级校验命令 → 从 Redis 连接池取连接（`AUTH` / `SELECT db` 后复用）→ 以 RESP 数组写入参数并读取回复（批量超过 256KB 截断、数组最多 5000 项、嵌套 32 层）→ 写入历史；键空间通过 `SCAN` 游标分页并 pipeline 回填 `TYPE` / `TTL`，键详情按类型读取前 500 项 / 256KB。常用语句面板的 Redis 模板按当前数据源引擎过滤后展示（3 个分组 20 个模板），前端生成命令文本并调用 `/api/redis/exec`，同样经过 `redisx.Check` 守卫。
9. MCP 流程：主程序启动后把 `{ url, token, pid, version }` 写入数据目录 `runtime.json`（0600，退出时仅清理属于本进程的文件）；AI 客户端通过 `querynest mcp` 子命令（stdio 桥接）逐行转发 JSON-RPC 到 `POST /api/mcp`。服务端 `internal/mcp` 解析 `initialize` / `tools/list` / `tools/call`，工具调用按 `internal/mcp/catalog.go` 的声明映射为一次**进程内回环 HTTP 请求**（带 `X-App-Token`，走完整 `secure` 中间件与权限守卫），再原样返回 API JSON 或错误文本。路由表 `routeTable()` 与工具目录由单测强制覆盖，新增路由必须同步登记工具。
10. 进程收到 SIGINT / SIGTERM 后 `http.Server.Shutdown`（5 秒超时）、关闭全部连接池（MySQL 与 Redis）、关闭 SQLite，打印退出提示。

## 5. 数据模型（本地 SQLite）

数据库文件：`<data-dir>/querynest.db`，`journal_mode=WAL`、`busy_timeout=5000`、`synchronous=NORMAL`，单连接 + 进程内互斥锁；数据库与 `-wal` / `-shm` 文件权限均为 0600，数据目录 0700。时间字段以 RFC3339Nano 文本保存。

| 表 | 字段 | 说明 |
| --- | --- | --- |
| `connections` | id, name, **engine**(默认 `mysql`；`redis`), host, port, user, database_name, charset, connect_timeout, access_mode, group_id, has_password, created_at, updated_at | 数据源非敏感配置；**不含密码**，`has_password` 仅标记是否已保存；旧库启动时通过 `PRAGMA table_info` 检测并自动补 `engine` 列 |
| `groups` | id, kind, name, sort_order, created_at，唯一约束 (kind, name) | `kind` 为 `connection`（数据源分组）或 `query`（SQL 收藏分组） |
| `history` | id, connection_id, database_name, sql_text, success, elapsed_ms, executed_at | SQL 工作台执行历史，保留最近 200 条 |
| `favorites` | id, connection_id, database_name, group_id, title, sql_text, created_at | 收藏的 SQL 查询，可归入 `query` 分组 |
| `sql_files` | id, name, folder(默认 `''`，未分组), content, created_at, updated_at；唯一索引 (name COLLATE NOCASE) | SQL 文件库：SQL 工作台保存的查询文件（单文件 ≤1MB，名称忽略大小写唯一）；文件夹由文件上的 `folder` 字段分组（无文件的文件夹不保留），支持在标签上重命名与在文件库中移动 / 重命名 / 删除文件夹（删除仅移回未分组） |
| `settings` | key, value | 应用设置（`theme`、界面偏好 `pref:querynest.*`，含快捷键 `pref:querynest.shortcuts` 与下次启动端口 `pref:querynest.listenPort`）与内部标记（旧 JSON 是否已迁移）；启动端口由 `main.go` 在监听前读取 `pref:querynest.listenPort` |

- 删除分组：事务内将组内 `connections.group_id` 与 `favorites.group_id` 置空后删除分组，成员数据保留并变为未分组。
- 删除数据源：删除连接并将该数据源的收藏 `connection_id` 置空（收藏保留），同时删除凭据库中的 `conn:<id>` 密码。
- 旧版 `config.json`：首次打开若存在且未迁移，导入连接 / 历史 / 收藏 / 设置后重命名为 `config.json.migrated`，通过 `settings` 中的标记保证只导入一次。
- 凭据引用：`secret` 包以 `conn:<id>` 为键存储密码；系统凭据库不可用时使用 `secrets.key`（32 字节随机密钥，0600）与 `secrets.json`（AES-256-GCM 密文，0600）。

## 6. 权限守卫（internal/guard）

`guard.Check(mode, sql)` 使用自研词法切分：

- 正确识别并跳过：单 / 双引号字符串、反引号标识符、`#` / `--` / `/* */` 注释；MySQL 条件注释 `/*! ... */` 内的内容按真实代码参与判定（防止用条件注释隐藏写操作）。
- 按顶层分号切句；`CREATE PROCEDURE / FUNCTION / TRIGGER / EVENT` 函数体中的分号不切分（整条作为被拒绝对象）。
- 语句分类：
  - 只读（KindRead）：`SELECT`、`SHOW`、`DESC`、`EXPLAIN`、`USE`、`TABLE`、`VALUES`。其中 `SELECT ... INTO OUTFILE / DUMPFILE`、`FOR UPDATE`、`LOCK IN SHARE MODE` 直接拒绝。
  - 写（KindWrite）：`INSERT`、`UPDATE`、`DELETE`、`REPLACE`；无顶层 `WHERE` 的 UPDATE / DELETE 标记为危险并附带警告。
  - DDL（KindDDL）：`CREATE / ALTER / DROP TABLE / INDEX / VIEW / DATABASE / SCHEMA`、`TRUNCATE`、`RENAME TABLE`、账号权限管理（`CREATE / ALTER / DROP / RENAME USER`、`GRANT`、`REVOKE`、`FLUSH PRIVILEGES`）；`DROP USER` 标记为危险。
  - 始终拒绝（KindDeny）：`CREATE PROCEDURE / FUNCTION / TRIGGER / EVENT`、服务器管理、`SET`、`CALL`、`LOAD`、事务控制、`LOCK`、`KILL`、`SHUTDOWN`、`PREPARE`、`EXECUTE`、非 `FLUSH PRIVILEGES` 的其他 `FLUSH` 形式、`OPTIMIZE`、`ANALYZE`、`DELIMITER` 以及无法识别的语句；`EXPLAIN ANALYZE` 若包含写关键字也拒绝。
  - `WITH ...`（CTE）：跳过 CTE 定义部分，按主语句（SELECT / INSERT / UPDATE / DELETE）判定。
- 模式判定：只读禁止写与 DDL；普通禁止 DDL；管理允许查询 / 写 / DDL；所有模式都禁止「始终拒绝」列表。
- 多语句：逐条判定，任意一条超出权限则整批拒绝并返回中文原因（`PermissionError`）。
- 失败关闭（fail-closed）：词法异常、空语句、未知语句一律拒绝。

该守卫是应用层「防误操作」与「未授权默认只读」的强制边界，不替代 MySQL 账号自身的权限控制。

数据库列表（`sqlx.ListDatabases`）以 `SHOW TABLES FROM db LIKE ...` 逐库校验当前账号的实际访问权限，剔除只凭全局 `SHOW DATABASES` 才能看到、实际无权访问的库（覆盖全局、库级、表级与角色授权）；系统库由 API 标记 `system`，界面默认折叠展示。

Redis 使用 `redisx.Check(mode, args)` 分级守卫：读取命令（`GET` / `SCAN` / `TYPE` / `TTL` / `HGETALL` 等）全模式允许；写入命令（`SET` / `HSET` / `DEL` / `EXPIRE` 等）普通及以上允许；管理命令（`FLUSHDB` / `FLUSHALL` / `CONFIG SET` / `ACL SETUSER` / `EVAL` 等）仅管理允许；`SELECT` / `AUTH` / 事务 / 订阅 / 阻塞弹出 / `SHUTDOWN` / `DEBUG` / `MONITOR` / 客户端连接管理等禁止命令在所有模式都拒绝；带子命令的命令（`CONFIG` / `CLIENT` / `ACL` / `CLUSTER` / `SLOWLOG` / `MEMORY` / `LATENCY`）与 `SORT ... STORE` 按子命令细分；未登记命令保守拒绝。

## 7. 查询执行与结果安全

- 连接池：`sqlx.Pool` 按连接 ID 缓存 `*sql.DB`，DSN 变化自动重建；`MaxOpenConns=4`、`MaxIdle=2`、连接与空闲生命周期 5 / 2 分钟。DSN 不含数据库名，每条查询按需 `USE`。
- Redis 连接池：`redisx.Pool` 按 `connID + 配置签名` 缓存、按逻辑库分组复用空闲连接（每组最多 4 条）；`AUTH password` / `AUTH username password` 与 `SELECT db` 在建立或切换逻辑库时完成；上下文取消时设置读写 deadline 中断阻塞操作。
- 并发与超时：全局信号量限制同时执行的查询为 16，超出返回 `QUERY_BUSY`；每次 SQL 工作台请求默认 30 秒超时（可 1–300 秒），支持通过 `queryId` 主动取消。
- 结果集：SQL 工作台默认最多 1000 行（可调至 10000 行），超过上限时取消查询、返回已读取行并标记 `truncated`；表数据分页默认 100 行、上限 500 行，默认按主键排序，不一次读整表。
- 值转换：`[]byte` 在二进制类型下转为 `{"$binary":"0x...","$size":N,"$truncated":true}`（预览前 64 字节）返回，避免二进制内容破坏 JSON；时间统一格式化。
- DML 安全：标识符白名单校验并反引号引用；筛选值全部参数化；有主键按主键 `<=>` 定位，无主键按整行所有列 `<=>` 匹配并在事务内断言 `RowsAffected()==1`，否则回滚报错；UPDATE / DELETE 追加 `LIMIT 1`。批量删除最多 1000 行，事务内逐条执行，失败整体回滚。
- 连接与扫描器：每条语句的 `Rows` 立即 `Close`；导出使用流式写出并在结束时释放结果集。
- CSV 导出：UTF-8 BOM、`Content-Disposition` 文件名、单次上限 50 万行、每行直接 `Flush`。

## 8. 安全方案

| 风险 | 措施 |
| --- | --- |
| 远程访问 | 仅监听 `127.0.0.1`；默认端口 `54321`，被占用时顺延（最多 20 个）后回退随机端口；`-port` 或界面保存的端口仅改变首选端口，仍只绑定本机回环地址 |
| DNS Rebinding | Host 白名单只允许当前 `127.0.0.1:<port>`、`localhost:<port>`、`[::1]:<port>` |
| CSRF | 令牌通过首页 `<meta>` 注入，API 要求 `X-App-Token`（`subtle.ConstantTimeCompare`）；`Origin` 必须等于 `http://<Host>`；`Sec-Fetch-Site` 仅允许 `same-origin` / `none`；写请求强制 `Content-Type: application/json`，跨站表单无法满足 |
| 点击劫持 / XSS | CSP `default-src 'self'`、`frame-ancestors 'none'`、`X-Frame-Options: DENY`、`nosniff`；前端全部用 Vue 文本插值，不使用 `v-html`（SQL 预览的高亮同样以词法片段 + 文本插值渲染） |
| 密码泄漏 | 密码只存于凭据库 / 加密文件；API 响应只返回 `hasPassword`；日志与错误信息不打印密码；SQLite 结构中没有密码列 |
| 越权操作 | 服务端 `requireMode` 强制校验 + SQL 词法守卫 + Redis 命令分级守卫；数据库 / 表删除必须 `?confirm=<name>` 精确匹配；系统库禁止删除；常用语句高危模板执行前二次确认 |
| SQL 注入 | 元数据与 DML 的表名 / 列名均经 `ValidateIdent` 并反引号引用；值参数化；LIKE 通配符转义；DDL 类型经 `ValidateType` 字符白名单，默认值表达式仅允许白名单函数；常用语句模板对标识符反引号转义、对字符串单引号与反斜杠转义；Redis 参数以 RESP 二进制块写入，不拼接命令文本 |
| 本地文件访问 | 不提供任意文件读写接口；除嵌入的 `dist` 静态资源（路径经 `fs.ValidPath` 校验）外，仅提供本机单用户工具所需的受限文件能力（均受 `X-App-Token` 与同源校验保护）：SQL 工作台的查询文件保存在本地 SQLite `sql_files` 表（`/api/sql-files*`，内容 ≤1MB，名称禁路径分隔符与控制字符），不读写用户目录；导出接口 `POST /api/export` 仅在显式传 `path` 时写入该本地路径（扩展名必须为 `.csv` / `.xlsx`）；CSV 导入 `rows/import` 的 `path` 仅读取 ≤32MB 的 UTF-8 CSV 文件；MCP 运行时信息 `runtime.json` 以 0600 保存于数据目录 |
| AI 越权调用 | 本地 MCP 不附带任何旁路：`/api/mcp` 需要会话令牌，工具执行通过进程内回环调用完整 API（`secure` 中间件 + `requireMode` + SQL / Redis 守卫）；stdio 桥接仅从 0600 的 `runtime.json` 或环境变量读取令牌；`/api/mcp` 自身不映射回工具 |

## 9. 性能方案

- 后端：连接池复用、查询并发上限、超时与取消、分页（LIMIT/OFFSET）、结果行数上限、流式 CSV 导出、结构变更后只清理相关缓存（`pool.Close(id)`）；CSV 导入按占位符上限分批多行 INSERT（单事务），导出完全在内存生成且 Excel 由纯标准库 zip+XML 写出，不引入第三方依赖。
- 本地存储：SQLite 单连接 + WAL + 互斥锁，单次写入为本地事务，避免每次操作读写整个 JSON 文件；历史表超过 200 条在同一事务内裁剪。
- Redis：连接复用与逻辑库分组、哈希 / ZSet 等成对结果用 pipeline 批量回填，键空间 `SCAN` 分页而非 `KEYS *`，键详情按类型限制扫描字段数与数组长度，避免大 key 阻塞。
- 前端：Monaco 与 Element Plus 按需加载；`DataGrid` 虚拟滚动（固定行高，仅渲染可视区域）；结果与表格数据用普通 `ref` 而非深层 `reactive`；标签页用 `KeepAlive` 保持编辑状态，切换标签不重复执行 SQL；结构信息按 `conn:db` 缓存，表数据通过 `tableRev` 版本号在结构变更后精确刷新；搜索输入防抖。
- 前端界面偏好（`querynest.*`，主题除外）写入浏览器 localStorage 并同步到本机 SQLite `settings` 表（`pref:` 前缀，`GET /api/settings` 返回、`PUT /api/settings/prefs` 更新/删除；同一轮连续写入按微任务合并成一次批量请求），应用挂载前由服务端恢复，因此更换端口或重启后仍保留：侧栏高度、表格列宽、最近数据源与当前库、数据库显示范围（`querynest.dbView.<connId>`：all / pick / hidden）、数据库使用频次（`querynest.dbUsage.<connId>`，用于常用库置顶排序）、自定义快捷键（`querynest.shortcuts`，JSON）与下次启动端口（`querynest.listenPort`，同时被 `main.go` 读取）；主题仍由 `PUT /api/settings` 单独持久化，localStorage 仅作挂载前缓存；显示范围始终与后端返回的可访问库取交集，无权限库在任意模式下都不会出现。
- 前端快捷键：`utils/shortcuts.ts` 维护动作定义与当前映射（`ref`），`App.vue` 在捕获阶段监听 `keydown` 并拦截匹配的组合键后分发动作；`ShortcutDialog.vue` 录制组合键并做冲突校验；智能执行经 `store.state.smartRun` 信号通知当前 SQL 标签页，由 `MonacoEditor.smartExecute()` 用轻量 SQL 扫描定位最近完整语句（跳过字符串 / 注释），首次设置选区与背景装饰高亮、再次按同一快捷键时把该文本通过 `smart-run` 事件交给 `SqlTab.executeText()` 执行；内容变更或选区移出时自动清除待执行状态。
- 实测数据见 [security-performance.md](security-performance.md)。
