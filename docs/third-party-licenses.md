# 第三方依赖与许可证清单

QueryNest 自身以 [MIT 许可证](../LICENSE) 发布。以下为构建产物中包含或构建过程使用的第三方组件及其许可证信息（版本为当前 `go.mod` / `pnpm-lock.yaml` 锁定的版本）。各组件完整许可证文本见其源码仓库或 `node_modules` / Go 模块缓存中的 LICENSE 文件。

## Go 运行时依赖

| 模块 | 版本 | 许可证 | 用途 |
| --- | --- | --- | --- |
| github.com/go-sql-driver/mysql | v1.9.3 | MPL-2.0 | MySQL / MariaDB 驱动 |
| github.com/zalando/go-keyring | v0.2.6 | MIT | 系统凭据库访问（macOS Keychain / Windows Credential Manager / Linux Secret Service） |
| modernc.org/sqlite | v1.34.5 | BSD-3-Clause | 纯 Go SQLite 驱动（本地配置 / 历史 / 收藏存储） |
| filippo.io/edwards25519 | v1.1.0 | BSD-3-Clause | MySQL 驱动间接依赖（认证） |
| github.com/danieljoos/wincred | v1.2.2 | MIT | Windows 凭据管理器间接依赖 |
| github.com/godbus/dbus/v5 | v5.1.0 | BSD-2-Clause | Linux Secret Service 间接依赖 |
| al.essio.dev/pkg/shellescape | v1.5.1 | MIT | go-keyring 间接依赖 |
| github.com/dustin/go-humanize | v1.0.1 | MIT | modernc sqlite 间接依赖 |
| github.com/google/uuid | v1.6.0 | BSD-3-Clause | modernc sqlite 间接依赖 |
| github.com/mattn/go-isatty | v0.0.20 | MIT | modernc sqlite 间接依赖 |
| github.com/ncruces/go-strftime | v0.1.9 | MIT | modernc sqlite 间接依赖 |
| github.com/remyoudompheng/bigfft | v0.0.0-20230129092748-24d4a6f8daec | BSD-3-Clause | modernc 间接依赖 |
| golang.org/x/sys | v0.26.0 | BSD-3-Clause | 间接依赖 |
| modernc.org/libc | v1.55.3 | BSD-3-Clause | modernc sqlite 间接依赖 |
| modernc.org/mathutil | v1.6.0 | BSD-3-Clause | modernc sqlite 间接依赖 |
| modernc.org/memory | v1.8.0 | BSD-3-Clause | modernc sqlite 间接依赖 |

> MPL-2.0 说明：`go-sql-driver/mysql` 以 MPL-2.0 发布，QueryNest 仅以未修改的依赖形式链接使用；其源码可从对应模块获取。其余 Go 依赖均为 MIT 或 BSD 系列宽松许可证。

## 前端运行时依赖（打包进前端产物）

| 包 | 版本 | 许可证 | 用途 |
| --- | --- | --- | --- |
| vue | 3.5.48 | MIT | 前端框架 |
| element-plus | 2.14.10 | MIT | UI 组件库（按需引入） |
| @element-plus/icons-vue | 2.3.2 | MIT | 图标 |
| monaco-editor | 0.52.2 | MIT | SQL 编辑器（动态加载） |
| sql-formatter | 15.10.1 | MIT | SQL 格式化 |

## 前端构建 / 开发依赖（不随产物分发）

| 包 | 版本 | 许可证 | 用途 |
| --- | --- | --- | --- |
| vite | 6.4.6 | MIT | 构建工具 |
| @vitejs/plugin-vue | 5.2.1 | MIT | Vue 单文件组件编译 |
| typescript | 5.7.3 | Apache-2.0 | 类型检查 |
| vue-tsc | 2.2.0 | MIT | Vue 类型检查 |
| unplugin-auto-import | 19.0.0 | MIT | 自动导入（Element Plus API 按需） |
| unplugin-vue-components | 28.1.0 | MIT | 组件按需注册 |

## 说明

- 本项目未使用 Sequel Ace 或任何第三方数据库客户端的源码、品牌、图标与素材。
- Redis 客户端（`backend/internal/redisx`）为自研实现，仅使用 Go 标准库，未引入第三方 Redis 依赖。
- 如后续增删依赖，请同步更新本文件与 `README.md` 中的技术架构说明。
