# 本地 API 参考

所有接口由本机 Go 服务提供，默认监听 `127.0.0.1` 随机端口。请求与响应均为 UTF-8 JSON（CSV 导出除外）。

## 通用约定

### 必需的请求头

| 头 | 要求 |
| --- | --- |
| `X-App-Token` | 启动时随机生成的会话令牌；前端从首页 `<meta name="app-token">` 读取后附带 |
| `Origin` | 若携带，必须等于 `http://<Host>`（同源） |
| `Content-Type` | 非 GET / DELETE 请求必须为 `application/json`（否则 `BAD_CONTENT_TYPE`） |

Host 必须是 `127.0.0.1:<port>`、`localhost:<port>` 或 `[::1]:<port>` 之一，否则返回 `FORBIDDEN_HOST`。

### 错误响应

```json
{ "error": { "code": "BAD_REQUEST", "message": "中文错误说明" } }
```

| HTTP | code | 含义 |
| --- | --- | --- |
| 400 | `BAD_REQUEST` | 参数校验失败 |
| 400 | `BAD_CONTENT_TYPE` | 写请求 Content-Type 不是 `application/json` |
| 400 / 502 | `DB_ERROR` | 数据库返回错误（`MySQL 错误 N: message`）或连接失败 |
| 400 | `CONNECT_ERROR` | 连接参数无效或无法连接 |
| 401 | `UNAUTHORIZED` | 令牌缺失或无效 |
| 403 | `FORBIDDEN_HOST` | Host 不在本地白名单 |
| 403 | `FORBIDDEN_ORIGIN` | Origin / Sec-Fetch-Site 不同源 |
| 403 | `PERMISSION_DENIED` | 当前数据源权限模式不允许该操作 |
| 404 | `NOT_FOUND` | 资源不存在 |
| 405 / 409 | `QUERY_BUSY` | 并发查询已达上限（16） |
| 500 | `SECRET_ERROR` | 密码存取失败 |

### `/api/query` 的特殊约定

该接口总是返回 HTTP 200，执行结果在响应体中：

```json
{
  "results": [
    { "kind": "rows", "statement": "SELECT ...", "type": "SELECT", "columns": [{"name":"id","type":"INT"}], "rows": [[1]], "rowCount": 1, "truncated": false, "elapsedMs": 3, "message": "查询成功，返回 1 行" },
    { "kind": "exec", "statement": "UPDATE ...", "type": "UPDATE", "affected": 2, "lastInsertId": 0, "elapsedMs": 1, "message": "执行成功，影响 2 行" }
  ],
  "error": { "code": "PERMISSION_DENIED", "message": "..." },
  "elapsedMs": 5,
  "canceled": false,
  "warnings": ["UPDATE 未包含 WHERE 条件，将影响整张表"]
}
```

- 失败语句不会出现在 `results` 中（后续语句不再执行）。
- `error.code` 可能为 `PERMISSION_DENIED`、`QUERY_TIMEOUT`、`QUERY_CANCELED`、`QUERY_BUSY`、`DB_ERROR`。
- 结果行超过 `maxRows` 时查询被取消并标记 `truncated: true`，只返回已读取部分。

## 接口列表

### 元信息与设置

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/meta` | 版本、密码存储方式（`keyring`）、令牌 |
| GET | `/api/settings` | `{ "theme": "light" \| "dark" \| "", "prefs": { "querynest.*": "..." } }`；`prefs` 为按数据源等维度保存的客户端界面偏好（本机 SQLite `settings` 表 `pref:` 前缀）；其中 `querynest.shortcuts` 保存自定义快捷键 JSON，`querynest.listenPort` 保存下次启动首选端口（后端在监听前读取 `pref:querynest.listenPort`） |
| PUT | `/api/settings` | 保存主题 |
| PUT | `/api/settings/prefs` | 保存或删除界面偏好：请求体 `{ "prefs": { "querynest.*": "值" } }`，值为 `null` 表示删除；键必须以 `querynest.` 开头；`querynest.shortcuts` 与 `querynest.listenPort` 由界面写入、后端读取（非法端口保存值启动时忽略并回落默认 54321） |

### 分组（数据源分组 / SQL 收藏分组）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/groups[?kind=connection\|query]` | 分组列表；`kind` 为空返回全部 |
| POST | `/api/groups` | `{ "kind": "connection"\|"query", "name": "生产环境" }` → 201 `{ "group": ... }`；同类型同名返回 400；名称 1–40 字符 |
| PUT | `/api/groups/{id}` | `{ "name": "..." }` 重命名；同名冲突 400 |
| DELETE | `/api/groups/{id}` | 删除分组，组内数据源 / 收藏变为未分组（不删除成员） |

### 数据源

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/connections` | 连接列表（不含密码，只含 `hasPassword`、`groupId`） |
| POST | `/api/connections` | 创建；字段：name, **type(`mysql`\|`redis`，默认 mysql)**, host, port, user, password, database, charset, connectTimeout(1-60), accessMode(readonly\|normal\|admin), groupId；`groupId` 为空或必须为已存在的 `connection` 分组。Redis 类型：port 默认 6379，user 可空（Redis 6 ACL 用户名），database 为默认逻辑库序号 0-63（默认 `"0"`），charset 忽略 |
| PUT | `/api/connections/{id}` | 更新；`password` 为空且未设置 `clearPassword` 时保留已保存密码；`groupId` 为空表示移到未分组 |
| DELETE | `/api/connections/{id}` | 删除连接、删除已保存密码、解除收藏关联 |
| POST | `/api/connections/test` | 测试连接（可带 `id` 复用已保存密码），返回 `{ ok, version?, message, elapsedMs }` |
| POST | `/api/connections/{id}/ping` | 用已保存密码检测连接状态，返回同上 |

### 数据库

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/connections/{id}/databases` | MySQL：`{ version, databases: [{ name, charset, collation, system? }] }`，仅返回当前账号实际可访问的库（拥有全局 `SHOW DATABASES` 但无库访问权限的库会被过滤），系统库（mysql / information_schema / performance_schema / sys）带 `system: true`；Redis：`{ version: "Redis 7.x.y", databases: [{ name: "0" }, ...] }`（逻辑库数量取自 `CONFIG GET databases`，默认 16 个） |
| POST | `/api/connections/{id}/databases` | `{ name, charset?, collation? }` 创建数据库（需 admin） |
| DELETE | `/api/connections/{id}/databases/{db}?confirm={db}` | 删除数据库（需 admin、名称精确匹配、系统库禁止） |
| GET | `/api/connections/{id}/databases/{db}/info` | 库信息与建库 SQL |
| GET | `/api/connections/{id}/databases/{db}/objects` | 表与视图列表 `{ tables, elapsedMs }` |
| GET | `/api/connections/{id}/databases/{db}/tables` | 同 `/objects` |

> 表结构、表数据、建删数据库等 MySQL 专属接口遇到 Redis 数据源会返回 400 `BAD_REQUEST` 并提示使用 Redis 控制台。

### 表结构（DDL）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/connections/{id}/databases/{db}/tables[?preview=1]` | 建表 `{ name, comment?, columns: ColumnDef[], indexes: IndexDef[] }`；`preview=1` 仅返回 `{ sql, executed:false }` |
| GET | `/api/connections/{id}/databases/{db}/tables/{table}/structure` | 字段、索引、主键、引擎、注释、建表 SQL |
| POST | `/api/connections/{id}/databases/{db}/tables/{table}/alter[?preview=1]` | `{ ops: AlterOp[] }`：`add_column` / `modify_column` / `drop_column` / `add_index` / `drop_index` / `rename_table` / `comment`；`preview=1` 仅生成 SQL |
| DELETE | `/api/connections/{id}/databases/{db}/tables/{table}?confirm={table}` | 删除表 / 视图（需 admin、名称精确匹配） |

### 表数据（DML）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/connections/{id}/databases/{db}/tables/{table}/rows/query` | 分页查询：`{ filters?, filterLogic?: "and" \| "or", search?, sort?: [{column,desc}], page?, pageSize? }`；`filterLogic` 默认 `and`（全部满足），`or` 时筛选条件任一满足并与 `search` 取交集；默认 100 行，上限 500 行；返回 `{ columns, rows, total }` |
| POST | `/api/connections/{id}/databases/{db}/tables/{table}/rows` | 新增记录（normal+）：`{ values: { col: CellInput } }` |
| PUT | `/api/connections/{id}/databases/{db}/tables/{table}/rows` | 更新记录（normal+）：`{ old, changes }`，按主键或整行唯一匹配，影响行数不为 1 则回滚报错 |
| DELETE | `/api/connections/{id}/databases/{db}/tables/{table}/rows` | 批量删除（normal+）：`{ rows: [...] }`，最多 1000 行，事务内逐条执行 |
| POST | `/api/connections/{id}/databases/{db}/tables/{table}/rows/duplicate` | 复制记录（排除自增主键与生成列） |
| POST | `/api/connections/{id}/databases/{db}/tables/{table}/rows/export` | 按当前筛选（含 `filterLogic`）/ 排序导出 CSV（流式，UTF-8 BOM，最多 50 万行） |
| POST | `/api/connections/{id}/databases/{db}/tables/{table}/rows/import` | CSV 导入（normal+）：`{ csv?, path?, hasHeader?(默认 true), delimiter?(默认 ","), emptyAsNull?(默认 true) }`；`csv` 与 `path` 二选一（`path` 为 UTF-8 本地 CSV 文件，≤32MB）；默认首行按列名映射字段、空字段写 NULL，最多 5 万行，单事务批量写入（失败整体回滚，报错含记录序号）；返回 `{ inserted, rows, columns }` |

`CellInput`：`{ "set": true, "value": "..." }` 或 `{ "set": false }` 表示 NULL。二进制值在响应中为 `{"$binary":"0x..","$size":N,"$truncated":true}`。

### SQL 工作台

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/query` | `{ queryId?, connectionId, database?, sql, maxRows?(默认1000,上限10000), timeoutMs?(默认30000, 1000-300000) }` |
| POST | `/api/query/cancel` | `{ queryId }` 取消正在执行的查询 |
| GET | `/api/history[?connectionId=]` | 执行历史（最多 200 条） |
| DELETE | `/api/history` | 清空历史 |
| GET | `/api/favorites` | 收藏列表（含 `groupId`, `title`, `sql`） |
| POST | `/api/favorites` | `{ connectionId?, database?, groupId?, title?, sql }` 收藏当前 SQL；标题为空取首行前 60 字符 |
| PUT | `/api/favorites/{id}` | `{ title?, groupId? }` 重命名或移动分组（`groupId: ""` 移到未分组） |
| DELETE | `/api/favorites/{id}` | 删除收藏 |

### 导出（CSV / Excel）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/export` | 把二维数据导出为 `csv` 或 `xlsx`：`{ format, columns, rows, name?, path? }`；`columns` 为列名字符串数组，也可直接传查询结果的 `{ name, type }` 列描述数组（自动取 `name`）；`rows` 最多 10 万行、列数 ≤500、请求体 ≤32MB，每行长度必须与 `columns` 一致；CSV 带 UTF-8 BOM（NULL 为空串、二进制对象输出十六进制摘要、对象输出 JSON），Excel 数字保持数值类型、二进制输出同样的十六进制摘要文本、表头加粗、冻结首行、列宽自适应；不传 `path` 时返回文件下载（`Content-Disposition`），传 `path`（支持 `~`，缺扩展名自动补，已有扩展名必须匹配 `.csv` / `.xlsx`，覆盖写入）时保存到本机并返回 `{ path, format, rows, bytes }` |

### SQL 文件库（保存在本地 SQLite）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/sql-files` | 列出 SQL 文件库中的全部文件元信息（按更新时间倒序，不含内容）：`{ files: [{ id, name, folder, size, createdAt, updatedAt }] }`；`folder` 为空字符串表示未分组 |
| POST | `/api/sql-files` | 新建 SQL 文件：`{ name, content, folder? }`（内容上限 1MB）；`name` 去首尾空白，不能含路径分隔符或控制字符，最长 120 个字符，忽略大小写唯一；`folder` 可省略或为空表示未分组，放到不存在的文件夹名时自动创建；成功返回 201 与 `{ id, name, folder, size, createdAt, updatedAt }`，同名返回 409 `SQL_FILE_EXISTS` |
| GET | `/api/sql-files/{fileId}` | 读取文件完整内容：`{ id, name, folder, content, size, createdAt, updatedAt }`；文件不存在 404 `NOT_FOUND` |
| PUT | `/api/sql-files/{fileId}` | 更新内容、重命名或移动到文件夹：`{ name?, folder?, content? }`（至少传一个；`folder` 传空字符串表示移回未分组；内容上限 1MB）；返回更新后的元信息；文件不存在 404，重名 409 `SQL_FILE_EXISTS` |
| PUT | `/api/sql-files/folders/{folder}` | 重命名文件夹（其中全部文件一起移动）：`{ name }`（新文件夹名不能为空，规则同文件名）；返回 `{ folder, files: 移动的文件数 }`；原文件夹无文件 404，目标文件夹已存在 409 `SQL_FOLDER_EXISTS` |
| DELETE | `/api/sql-files/folders/{folder}` | 删除文件夹：其中文件移回未分组（不删除文件），返回 `{ folder, moved }`；文件夹无文件 404 |

> SQL 文件库保存在本地 SQLite（`sql_files` 表），支撑 SQL 工作台的「保存 / 文件库 / 重命名 / 文件夹分组」，不读写用户目录下的 `.sql` 文件；文件夹按文件上的 `folder` 字段分组（无文件的文件夹不会保留），重命名 / 删除文件夹即批量修改该字段。受 `X-App-Token` 与同源校验保护；执行文件内容时仍由前端调用 `POST /api/query`，同样经过权限守卫。

### Redis（命令控制台 / 键空间）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/redis/exec` | 执行单条 Redis 命令。请求：`{ queryId?, connectionId, db?, args?: string[], command?: string, timeoutMs? }`（`args` 为结构化参数优先，否则解析 `command` 命令行，支持单双引号与反斜杠转义）。总是返回 HTTP 200：`{ reply?, error?, elapsedMs, canceled?, command }`；`reply` 为 `{ type: "simple"\|"error"\|"integer"\|"bulk"\|"nil"\|"array", text?, int?, items?, truncated?, size? }`，批量字符串超过 256KB 截断并带 `truncated/size`，数组最多 5000 项。权限拒绝返回 403 `PERMISSION_DENIED`；执行结果写入历史记录（`SQL=command`）。 |
| GET | `/api/redis/keys?connectionId=&db=&pattern=&cursor=&count=` | 以 `SCAN` 分页列出键：`{ keys: [{ key, type, ttl }], cursor, done, elapsedMs }`；`type` / `ttl` 由 SCAN 结果经 pipeline 回填；`count` 默认 200（上限 1000），重复游标自动去重。 |
| GET | `/api/redis/key?connectionId=&db=&key=` | 读取单个键的结构化内容：`{ key, type, exists, ttl, length, truncated, value?, valueSize?, pairs?, list?, members?, zset?, stream? }`。String 读取前 256KB；Hash 通过 `HSCAN` 收集前 500 个字段；List 前 500 项；Set 前 500 个成员；ZSet 前 500 个成员及分数；Stream 前 100 条（只读）。 |

### MCP（Model Context Protocol）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/mcp` | JSON-RPC 2.0 入口（`X-App-Token` + 同源校验）：支持 `initialize`、`ping`、`tools/list`、`tools/call`，通知返回 202 无响应体；工具目录与配置见 [mcp.md](mcp.md) |

> 每次 `tools/call` 都通过进程内回环请求走完整本地 API 链路（路由 → 安全中间件 → `requireMode` / `guard.Check` / `redisx.Check`），与界面操作受同一套权限与校验约束。

### 静态资源

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/`、`/index.html` | 返回注入本次令牌的首页（`Cache-Control: no-store`） |
| GET | `/assets/*` | 带内容哈希的构建产物（长缓存） |

## 权限矩阵（服务端强制执行）

| 操作 | 只读 | 普通 | 管理 |
| --- | --- | --- | --- |
| 浏览库 / 表 / 结构 / 数据、导出 CSV、测试连接 | ✅ | ✅ | ✅ |
| 新增 / 编辑 / 复制 / 删除记录 | ❌ | ✅ | ✅ |
| 建表 / 改表 / 删表 / 建删数据库 / 删字段 / 删索引 | ❌ | ❌ | ✅ |
| SQL 查询（`SELECT` 等） | ✅ | ✅ | ✅ |
| SQL 写入（`INSERT` / `UPDATE` / `DELETE` / `REPLACE`） | ❌ | ✅（无 WHERE 警告） | ✅ |
| SQL DDL（`CREATE` / `ALTER` / `DROP` / `TRUNCATE` / `RENAME`） | ❌ | ❌ | ✅ |
| 账号权限管理（`CREATE / ALTER / DROP / RENAME USER`、`GRANT`、`REVOKE`、`FLUSH PRIVILEGES`） | ❌ | ❌ | ✅（`DROP USER` 标记危险） |
| 存储过程 / 触发器 / 事件、服务器管理、`SET`、`CALL`、`LOAD`、其他 `FLUSH` 形式、事务控制、`KILL` 等 | ❌ | ❌ | ❌ |
| Redis 读取命令（`GET` / `SCAN` / `TYPE` / `TTL` / `HGETALL` 等） | ✅ | ✅ | ✅ |
| Redis 写入命令（`SET` / `HSET` / `DEL` / `EXPIRE` 等） | ❌ | ✅ | ✅ |
| Redis 管理命令（`FLUSHDB` / `FLUSHALL` / `CONFIG SET` / `ACL SETUSER` 等） | ❌ | ❌ | ✅ |
| Redis 禁止命令（`SELECT` / `AUTH` / 事务 / 订阅 / 阻塞弹出 / `SHUTDOWN` / `DEBUG` / `MONITOR` / 未登记命令） | ❌ | ❌ | ❌ |
