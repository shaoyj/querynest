# QueryNest — GitHub Copilot 指令

完整工程指南见仓库根目录 **`AGENTS.md`**（目录地图、架构、硬约束、修改配方、验证要求）。改动前先读它。

关键约束速览：

- **最小改动**：先读调用链再改，不做无关重构，不新增 Manager/Wrapper 等抽象层，不新增第三方依赖（Redis 客户端 `internal/redisx` 为纯标准库自研）。
- **权限必须在服务端**：MySQL 走 `internal/guard`，Redis 走 `internal/redisx.Check`；前端隐藏按钮只是体验。
- **前端不用 `v-html`**；Element Plus 组件自动导入，图标需显式 import；图标统一用 `@element-plus/icons-vue`。
- **密码不落库、不进日志、不回传前端**，只经 `internal/secret` 存取。
- **SQLite 变更**需同步 `schema`、`migrateColumns()`、`connCols`、`scanConnections`、`SaveConnection` 与测试。
- **改了前端必须 `cd frontend && pnpm build`**，否则 `go build` 嵌入的仍是旧 `dist`。
- **新增/修改 API 同步更新 `docs/api.md`**；新增文档登记到 `docs/INDEX.md`。
- **验证**：`cd backend && go test ./...`、`cd frontend && pnpm build`；数据库/Redis 改动需真实实例验证，UI 改动需真实浏览器检查浅/深色主题。
- 界面、注释、文档使用简体中文。
