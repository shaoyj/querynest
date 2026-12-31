# 文档索引

> 官网（在线介绍、界面预览与下载引导）：<https://shaoyj.github.io/querynest/>

| 文档 | 内容 |
| --- | --- |
| [README.md](../README.md) | 项目介绍、功能概览、快速开始、权限与安全摘要、已知限制 |
| [AGENTS.md](../AGENTS.md) | **AI 工程入口**：目录地图、架构与数据流、硬约束、常见修改配方、验证要求（`CLAUDE.md` 为其符号链接） |
| [llms.txt](../llms.txt) | 面向 AI 工具 / AI 搜索的精简项目索引与文档链接 |
| [architecture.md](architecture.md) | 设计目标、技术选型、目录结构、数据流、SQLite 数据模型、SQL / Redis 权限守卫、查询与安全方案、性能方案 |
| [api.md](api.md) | 本地 API 约定、请求头与错误码、全部接口、权限矩阵 |
| [mcp.md](mcp.md) | 本地 MCP 服务：stdio 桥接配置、全量工具清单、安全边界与新增 API 时的工具同步流程 |
| [usage.md](usage.md) | 基本使用教程：数据源与分组、表数据、结构修改、SQL 工作台、常用语句模板、Redis 数据源、SQL 收藏分组、常见问题 |
| [security-performance.md](security-performance.md) | 测试环境、自动化测试范围、性能实测数据、安全验证清单、未覆盖的验证项 |
| [third-party-licenses.md](third-party-licenses.md) | 第三方依赖版本与许可证清单 |
| [seo.md](seo.md) | SEO 元信息（meta / JSON-LD / robots / manifest）、社交封面、GitHub Pages 静态官网与仓库 About / Topics 配置 |
| [index.html](index.html) | GitHub Pages 官网首页（纯静态单页，入口 `/docs`）；配套 `.nojekyll`、`robots.txt`、`sitemap.xml` |
| [assets/logo.svg](assets/logo.svg) | QueryNest 品牌 Logo（图标、字标与 PNG 见同目录） |
| [assets/screenshot-sql.png](assets/screenshot-sql.png) | 真实界面截图：深色主题 SQL 工作台（README 顶部与官网展示区引用） |
| [../LICENSE](../LICENSE) | MIT 许可证 |
| [../scripts/build.sh](../scripts/build.sh) | 一键构建（前端 + 跨平台 Go 可执行文件） |
| [../scripts/dev.sh](../scripts/dev.sh) | 本地开发环境 |
| [../scripts/e2e.py](../scripts/e2e.py) | 真实 MySQL / MariaDB 端到端回归脚本 |
| [../.github/workflows/release.yml](../.github/workflows/release.yml) | GitHub Actions 发布流程：推送 `v*` 标签或手动触发，构建五平台运行包并发布到 Releases（官网与 README 下载直链依赖其资产命名） |
