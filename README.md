<p align="center">
  <img src="docs/assets/logo.svg" width="96" height="96" alt="QueryNest Logo" />
</p>

<h1 align="center">QueryNest</h1>

<p align="center">本地运行的开源数据库管理工具 · MySQL / MariaDB / Redis</p>

<p align="center">
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-2f6feb.svg" /></a>
  <img alt="Go 1.23" src="https://img.shields.io/badge/Go-1.23-00add8.svg" />
  <img alt="Vue 3" src="https://img.shields.io/badge/Vue-3-42b883.svg" />
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-4b5563.svg" />
  <img alt="Single binary" src="https://img.shields.io/badge/single%20binary-go%3Aembed-2f6feb.svg" />
</p>

<p align="center">
  <a href="https://shaoyj.github.io/querynest/"><img alt="官网" src="https://img.shields.io/badge/官网-在线浏览-2f6feb.svg" /></a>
  <a href="https://github.com/shaoyj/querynest/releases"><img alt="下载" src="https://img.shields.io/badge/下载-Releases-16a34a.svg" /></a>
</p>

> **推荐先访问官网**：<https://shaoyj.github.io/querynest/> —— 在线了解功能、界面预览、快速开始与各平台下载入口（纯静态介绍页，无需安装或运行）。

轻量级、本地运行的开源数据库管理工具（MySQL / MariaDB / Redis）。单个可执行文件同时内置 Go 本地服务与 Vue 3 Web 界面，启动后自动打开浏览器，**无需安装 Node/Go、无需远程服务器或云端账号**，数据与配置全部保存在本机。

QueryNest（querynest）是一款开源、本地优先的数据库管理工具 / 数据库客户端：可作为 MySQL 客户端、MariaDB 图形化工具与 Redis 可视化工具使用，内置 SQL 工作台、常用 SQL 语句模板、表结构与数据编辑、Redis 命令控制台与键空间浏览，适合寻找**单文件、免安装、本地运行的 Web 数据库管理工具**的开发者。

<p align="center">
  <a href="docs/assets/screenshot-sql.png"><img src="docs/assets/screenshot-sql.png" alt="QueryNest SQL 工作台界面截图：深色主题、SQL 编辑与查询结果表格" width="960" /></a>
</p>

> 真实界面截图：深色模式下的 SQL 工作台（语法高亮、多语句执行与结果表格）。

> 界面与交互参考了桌面数据库工具的常见使用习惯，但前后端代码、品牌与视觉均为独立设计与实现，未使用任何第三方客户端的源码或素材。

## 功能概览

| 模块 | 能力 |
| --- | --- |
| 数据源管理 | 新增 / 编辑 / 删除 / 测试连接 / 状态与版本探测 / 快速切换；**账号与密码本机记住**（账号写入本地 SQLite，密码保存在系统凭据库或本地 AES-256-GCM 加密文件，接口永不返回密码） |
| 数据源分组 | 数据源支持分组保存与折叠展示；支持**拖拽数据源到分组**（或卡片上的「移动到分组」菜单）调整归属；支持新建分组、新建/编辑数据源时直接输入新分组名就地创建、重命名、删除分组（删除分组不删除数据源） |
| 数据库管理 | 数据库列表（仅展示当前账号有权限访问的库；系统库默认折叠；默认库与常用库置顶排序；支持展示全部 / 指定展示 / 隐藏全部）、创建、删除（需输入库名二次确认，系统库禁止删除）、库信息与建库 SQL、表 / 视图浏览、搜索与刷新 |
| 数据表结构 | 单击表名即打开多标签表页面（可同时打开多个表），页内标签切换：**字段 / 索引 / 数据 / 建表 SQL**（建表 SQL 带语法高亮，类似 Sequel Ace 的表视图，不再纵向堆叠）；新增 / 编辑（含字段备注）/ 删除字段、创建 / 删除索引、重命名表、修改表备注、删除表；所有结构变更先生成 SQL 预览并确认后执行 |
| 表数据（DML） | 分页、字段筛选（多条件 AND）、字符字段搜索、点击表头排序、新增 / 编辑 / 删除 / 批量删除 / 复制记录、单条详情、NULL / JSON / 日期 / 二进制（十六进制预览）展示、复制单元格 / 整行、CSV 导出（流式）、**导入 CSV**（自动识别 UTF-8 / GBK，按表头映射字段，单事务批量写入）、当前查询 SQL 预览；无主键表安全处理 |
| SQL 工作台 | Monaco 编辑器（语法高亮、SQL 关键字补全、当前库表名联想：前缀优先 + 模糊匹配、top 10，切换库刷新缓存）、执行全部 / 执行选中、**可自定义快捷键**（智能执行：首次高亮选中光标附近最近一条完整 SQL，再按一次执行）、多语句、多标签、耗时 / 影响行数 / 错误信息、取消查询、超时与结果行数上限、格式化、**所见即所得复制结果**（与页面显示一致、制表符分隔）、**导出 CSV / Excel（.xlsx）**、执行历史（最多 200 条）、**SQL 收藏并支持分组保存**（新建 / 重命名 / 移动 / 删除分组与收藏）、**查询文件保存到本地 SQLite 文件库**（点击保存直接写入、无需选文件夹，`Ctrl/⌘ + S` 快捷键；双击标签名或文件库内重命名；文件库按**文件夹分组**，支持选择 / 新建文件夹移动查询、重命名或删除文件夹（删除仅移回未分组），以及打开 / 直接执行） |
| 常用语句 | 内置 **36 个 SQL 模板 + 20 个 Redis 命令模板**：MySQL 按 6 个分组（账号与权限、数据库、表与结构、DML 数据操作、DDL 结构变更、诊断与查询），Redis 按 3 个分组（键与浏览、数据读写、运维与诊断）；**按当前数据源引擎过滤**（Redis 数据源只展示 Redis 命令模板并可直接执行）。左侧分组**默认全部收起、同一时刻只展开一个**，展开后以组色容器与分组标签标明归属；支持搜索、表单参数、实时预览 → **直接执行**或插入编辑器（仅 MySQL）；按当前权限模式限制，高危模板执行前二次确认，更新 / 删除数据必须填写 WHERE 条件 |
| Redis 数据源 | 独立于 SQL 工作台的查询界面：**命令控制台**（REPL 提示符、命令历史、快捷命令条、按回复类型结构化展示：哈希/配置成表、INFO 分区、键列表可点击）、**键空间浏览器**（SCAN 分页、模式匹配、类型徽章与 TTL、新建 / 删除键）、**分类型键详情**（String 编辑、Hash / List / Set / ZSet 增删改、TTL 设置与持久化、Stream 只读查看）；AUTH / ACL 用户名、默认 DB 选择 |
| 操作权限 | 每个数据源单独配置只读 / 普通 / 管理三种模式，由 Go 服务端强制校验；MySQL 基于 SQL 词法分析判定语句类型，Redis 基于命令分级白名单；无法可靠识别时保守拒绝 |
| AI 集成（MCP） | 内置本地 MCP（Model Context Protocol）服务：`querynest mcp` 通过 stdio 接入 AI 客户端，**全部功能（数据源 / 库表 / 表结构 / 数据增删改查 / SQL 工作台 / CSV 导入导出 / SQL 文件库 / Redis）均有对应工具**；工具调用回环走完整本地 API 与服务端权限校验；路由与工具覆盖由测试强制保证，详见 [docs/mcp.md](docs/mcp.md) |
| 界面 | 左侧数据源 + 数据库 / 表树（Redis 为键空间），数据源与数据库两区之间可拖动调整高度（双击恢复默认）；中间多标签工作区，底部结果区，顶部工具栏；浅色 / 深色主题；虚拟滚动表格（列宽按内容自适应并铺满容器，可拖动表头分隔线调整、双击恢复自适应、按表记忆）；紧凑清晰的桌面级布局；右上角提供「快捷键」与启动端口设置入口 |
| 快捷键 | 界面右上角「快捷键」按钮可自定义并保存生效（全局生效、冲突检测、一键恢复默认，保存到本机 SQLite）：新建查询、智能执行光标处 SQL、打开常用语句、切换主题、关闭当前标签页 |
| 启动端口 | 默认从 `127.0.0.1:54321` 启动；被占用时自动顺延尝试后续端口（最多 20 个），仍失败回退随机端口；支持 `-port` 指定；启动后可在界面设置「下次启动端口」，下次启动优先使用 |


**默认快捷键**（界面右上角「快捷键」可自定义并保存生效；macOS 显示为 `⌘ + Option`，Windows / Linux 为 `Ctrl + Alt`）：

| 动作 | 默认快捷键 | 说明 |
| --- | --- | --- |
| 新建查询 / Redis 控制台 | `Ctrl/⌘ + Alt + N` | 按当前数据源类型新建查询标签页或 Redis 控制台 |
| 智能执行光标处 SQL | `Ctrl/⌘ + Alt + Enter` | 第一次按下选中并高亮光标附近最近一条以分号结尾的完整 SQL，再按一次才执行 |
| 打开常用语句 | `Ctrl/⌘ + Alt + Q` | 打开当前数据源的常用语句面板（按引擎展示对应模板） |
| 切换浅色 / 深色主题 | `Ctrl/⌘ + Alt + T` | 主题立即切换并保存 |
| 关闭当前标签页 | `Ctrl/⌘ + Alt + W` | 关闭当前标签页 |

## 技术架构

```
┌──────────────────── 单个可执行文件 (go:embed) ────────────────────┐
│  Go 1.23 本地服务（默认 127.0.0.1:54321，占用时顺延）              │
│   ├─ net/http ServeMux：本地 API + 安全中间件（Host/Origin/Token）│
│   ├─ internal/api       路由与处理器（统一错误码）                 │
│   ├─ internal/guard     SQL 词法分析与权限守卫                     │
│   ├─ internal/sqlx      连接池、元数据、DML、DDL 生成、结果集      │
│   ├─ internal/redisx    RESP2 客户端、连接池与 Redis 命令守卫      │
│   ├─ internal/config    本地 SQLite（modernc.org/sqlite，纯 Go）   │
│   ├─ internal/secret    系统凭据库 / AES-256-GCM 加密文件          │
│   └─ internal/web       嵌入的前端构建产物（Vue 3 + Element Plus）│
└────────────────────────────────────────────────────────────────────┘
          ▲ 同源 HTTP（X-App-Token）        │ 连接池 → MySQL / MariaDB / Redis
          │                                ▼
   浏览器（自动打开）          本机或远程的 MySQL / MariaDB / Redis
```

- **前端**：Vue 3 + TypeScript + Vite + Element Plus（按需引入）+ Monaco Editor（动态加载）+ 自研虚拟滚动表格。
- **后端**：Go 标准库 `http.ServeMux`（Go 1.22+ 方法 / 路径参数路由）+ `database/sql` + `go-sql-driver/mysql`；Redis 客户端为自研纯标准库 RESP2 实现（`internal/redisx`，无第三方依赖）；不引入 Web 框架。
- **本地存储**：SQLite 单文件 `querynest.db`（数据源、分组、历史、收藏、设置）；旧版 `config.json` 首次启动自动迁移。
- **密码存储**：优先系统凭据库（macOS Keychain / Windows Credential Manager / Linux Secret Service），不可用时回退本地 AES-256-GCM 加密文件（密钥文件与数据文件权限 0600）。

更完整的设计说明见 [docs/architecture.md](docs/architecture.md)。

## 快速开始

### 使用预编译版本

无需安装 Node.js / Go，按你的系统下载单个可执行文件直接运行：

| 平台 | 下载运行包 | 运行方式 |
| --- | --- | --- |
| macOS Apple Silicon（M1–M4） | [querynest-darwin-arm64](https://github.com/shaoyj/querynest/releases/latest/download/querynest-darwin-arm64) | `chmod +x querynest-darwin-arm64 && ./querynest-darwin-arm64` |
| macOS Intel | [querynest-darwin-amd64](https://github.com/shaoyj/querynest/releases/latest/download/querynest-darwin-amd64) | `chmod +x querynest-darwin-amd64 && ./querynest-darwin-amd64` |
| Windows x64 | [querynest-windows-amd64.exe](https://github.com/shaoyj/querynest/releases/latest/download/querynest-windows-amd64.exe) | 双击运行，或 PowerShell 执行 `.\querynest-windows-amd64.exe` |
| Linux x64 | [querynest-linux-amd64](https://github.com/shaoyj/querynest/releases/latest/download/querynest-linux-amd64) | `chmod +x querynest-linux-amd64 && ./querynest-linux-amd64` |
| Linux arm64 | [querynest-linux-arm64](https://github.com/shaoyj/querynest/releases/latest/download/querynest-linux-arm64) | `chmod +x querynest-linux-arm64 && ./querynest-linux-arm64` |

> 访问[官网「快速开始」](https://shaoyj.github.io/querynest/#quickstart) 会自动识别当前设备、直接下载对应平台的运行包并给出该平台的运行步骤；其他版本见 [Releases](https://github.com/shaoyj/querynest/releases)。也可以本地构建到 `dist/`（见下方「从源码构建」）。

运行后终端会输出本地地址（默认 `http://127.0.0.1:54321/`）并自动打开默认浏览器，无需安装 Node 或 Go。首次运行若 macOS 提示「无法验证开发者」，请到「系统设置 → 隐私与安全性」点击「仍要打开」（或右键可执行文件选择「打开」）；Windows 若出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

**启动端口**：默认从 `127.0.0.1:54321` 启动；端口被占用时自动顺延尝试后续端口（最多 20 个），均不可用时回退随机端口并打印实际地址。启动后点击顶部工具栏右上角齿轮按钮，可查看当前运行端口并配置「下次启动端口」——保存后下次启动优先使用该端口（若被占用仍会自动顺延）。优先级：`-port` 参数 > 界面保存的端口 > 默认 `54321`。

常用参数：

| 参数 | 说明 |
| --- | --- |
| `-port 8080` | 指定首选端口（优先于界面保存的端口）；被占用时自动顺延后续端口，均不可用时回退随机端口 |
| `-no-browser` | 启动后不自动打开浏览器 |
| `-data-dir <目录>` | 配置与数据目录，默认 `系统用户配置目录/querynest`（macOS 为 `~/Library/Application Support/querynest`） |

### 从源码构建

前置：Go 1.23+、Node.js 20+（推荐 pnpm）。一条命令完成前端构建、资源嵌入与跨平台编译：

```bash
./scripts/build.sh                      # 构建前端 + 5 个平台到 dist/
VERSION=1.2.0 ./scripts/build.sh        # 指定版本号
TARGETS="darwin/arm64 linux/amd64" ./scripts/build.sh   # 只构建部分平台
SKIP_FRONTEND=1 ./scripts/build.sh      # 仅重编 Go
```

Windows 可使用 `.\scripts\build.ps1`。

### 本地开发

```bash
./scripts/dev.sh
```

同时启动 Go 后端（`127.0.0.1:18080`，不打开浏览器）与 Vite 开发服务器（`http://127.0.0.1:5173/`，`/api` 代理到后端）。开发模式通过 `QUERYNEST_TOKEN` 固定令牌；生产运行始终使用每次启动生成的随机令牌。

### 数据文件位置与备份

数据目录下：

| 文件 | 说明 |
| --- | --- |
| `querynest.db`（含 `-wal` / `-shm`） | SQLite：数据源、分组、执行历史、SQL 收藏与分组、设置（不含密码） |
| `secrets.key` / `secrets.json` | 仅在系统凭据库不可用时出现：AES-256-GCM 加密的密码文件（0600） |
| `config.json.migrated` | 旧版 JSON 配置迁移后的备份 |

备份/迁移时复制整个数据目录即可；密码若在系统凭据库中，需要在目标机器的凭据库中重新保存。

## 操作权限说明

每个数据源单独设置，服务端强制校验，**不能替代 MySQL 自身账号权限**：

| 模式 | 允许 | 禁止 |
| --- | --- | --- |
| 只读（默认） | `SELECT` / `SHOW` / `DESC` / `EXPLAIN` / `USE` / `TABLE` / `VALUES` 等查询 | 所有写操作、DDL、`SELECT ... INTO OUTFILE`、`FOR UPDATE` 等 |
| 普通 | 查询 + `INSERT` / `UPDATE` / `DELETE` / `REPLACE`（无 WHERE 会警告并二次确认） | 库 / 表 / 字段结构管理等 DDL |
| 管理 | 常见 DDL 与 DML（删除操作仍需确认）、账号权限管理（`CREATE / ALTER / DROP / RENAME USER`、`GRANT`、`REVOKE`、`FLUSH PRIVILEGES`） | 存储过程 / 触发器 / 事件、服务器管理、`SET` / `CALL` / `LOAD` / 事务控制 / `KILL` / `SHUTDOWN`、其他 `FLUSH` 形式等，一律拒绝 |

多语句逐条判定，任一条超出权限则整批拒绝；判定基于词法分析（正确跳过字符串、反引号标识符、注释与 MySQL 条件注释），无法可靠识别时保守拒绝。

Redis 数据源使用独立的命令分级守卫（`internal/redisx`）：只读模式仅允许 `GET` / `SCAN` / `TYPE` / `TTL` / `HGETALL` 等读取命令；普通模式额外允许 `SET` / `HSET` / `DEL` / `EXPIRE` 等数据写入；管理模式额外允许 `FLUSHDB` / `FLUSHALL` / `CONFIG SET` / `ACL SETUSER` 等管理命令；`SELECT` / `AUTH` / 事务 / 订阅 / 阻塞弹出 / `SHUTDOWN` / `DEBUG` / `MONITOR` 等命令一律拒绝，未登记命令保守拒绝。

## 安全设计

- 默认仅监听 `127.0.0.1`，优先使用固定端口 `54321`；被占用时依次顺延尝试后续端口，仍不可用才回退系统随机端口。
- 本地 API 防护：Host 白名单（防 DNS Rebinding）、`Origin` 必须与 Host 同源、自定义头令牌 `X-App-Token`（防 CSRF，跨站页面无法读取首页注入的令牌）、非 GET 请求必须 `Content-Type: application/json`。
- 响应头：CSP、`X-Frame-Options: DENY`、`nosniff`、`Referrer-Policy: no-referrer`。
- 密码不写入日志、不返回前端、不进入 URL；SQLite 与加密文件中不含明文密码。
- 查询支持超时、取消、结果行数上限、并发限制（16）与连接池上限（每数据源 4 连接）。
- 危险操作（删除库 / 表 / 字段、清空、DROP / TRUNCATE）需输入名称或通过 SQL 预览确认，不会静默执行。

## 已知限制

- MySQL 侧仅支持 MySQL / MariaDB，不适用于 PostgreSQL、SQLite 等其他关系库。
- Redis 支持单实例（RESP2、AUTH 账号密码、逻辑库 SELECT），暂不支持 Cluster / Sentinel 拓扑；Stream 键仅支持只读查看；单值超过 256KB 或集合超过展示上限时会截断并提示；键空间浏览受 `SCAN` 语义影响，不保证强一致快照。
- 浏览器首次向远程主机发起连接时，需要该 MySQL 账号允许从本机连接。
- SQL 权限守卫不是完整的 MySQL 语法解析器：对视图 / 存储函数内部副作用、动态 SQL、复杂注释混淆等极端场景可能偏保守（拒绝执行），请以 MySQL 账号权限作为最终边界。
- 二进制字段仅展示十六进制预览（默认前 64 字节），编辑需在 SQL 工作台完成。
- CSV 导出单次上限 50 万行；CSV 导入单次上限 5 万行（界面导入文件 ≤16MB，读取本机 CSV 上限 32MB 且须为 UTF-8）；SQL 结果集默认上限 1000 行（可调至 10000 行），超出会截断并提示；查询结果导出（Excel / CSV）单次上限 10 万行、500 列。
- MCP 的 stdio 桥接默认连接最近启动的 QueryNest 实例（以数据目录 `runtime.json` 为准）；多实例并存时请用 `QUERYNEST_URL` / `QUERYNEST_TOKEN` 显式指定。
- 表数据编辑要求表有主键或整行可唯一匹配（无主键表会按整行匹配并校验仅影响 1 行，失败时回滚）。
- 仅本机单用户使用，不提供多人协作或远程访问模式。
- 本地 SQLite 存储不加密数据源配置（不含密码）；密码依赖系统凭据库或本机加密文件保护，请妥善保护本机账户与数据目录权限。

## 文档索引

- [AGENTS.md](AGENTS.md) — AI 工程入口：目录地图、架构、硬约束、修改配方与验证要求（`CLAUDE.md` 为指向它的符号链接）
- [llms.txt](llms.txt) — 面向 AI 工具与 AI 搜索的精简项目索引
- [docs/architecture.md](docs/architecture.md) — 架构、目录结构、数据流、存储模型、权限与安全设计
- [docs/api.md](docs/api.md) — 本地 API、错误码与权限矩阵
- [docs/mcp.md](docs/mcp.md) — 本地 MCP 服务：客户端配置、全量工具清单与安全边界
- [docs/usage.md](docs/usage.md) — 基本使用教程
- [docs/security-performance.md](docs/security-performance.md) — 性能与安全验证方法与实测结果
- [docs/third-party-licenses.md](docs/third-party-licenses.md) — 第三方依赖许可证清单
- [docs/seo.md](docs/seo.md) — SEO、社交封面与 GitHub 仓库元信息配置
- [docs/INDEX.md](docs/INDEX.md) — 文档导航

## 参与贡献

- 想新增功能或修复问题？先读 [AGENTS.md](AGENTS.md)，其中列出了目录地图、关键约束与常见需求的修改配方，适合直接交给 AI 编码工具按步骤完成。
- 修改后请运行 `cd backend && go test ./...` 与 `cd frontend && pnpm build`，涉及数据库或界面时用真实实例与浏览器验证。
- 文档索引见 [docs/INDEX.md](docs/INDEX.md)；新增文档请同步登记。

## 许可证

[MIT](LICENSE)
