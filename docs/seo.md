# SEO 与仓库元信息

本项目面向 GitHub 开源发布。搜索收录主要依赖两处：**GitHub 仓库页面**（README、About 描述、Topics）与**可被爬虫读取的页面元信息**（`frontend/index.html` 的 meta / JSON-LD、`robots.txt`、`site.webmanifest`）。两者均已配置，清单如下。

## 1. 仓库内已配置的 SEO 内容

| 位置 | 内容 | 作用 |
| --- | --- | --- |
| `README.md` | Logo、功能徽章、首段关键词描述、功能表、文档索引 | GitHub 搜索与 Google / Bing 收录的主要文本来源 |
| `frontend/index.html` | 标题、`description`、`keywords`、`canonical`、`robots`、`theme-color`、Open Graph（含 1200×630 封面图）、Twitter Card、`SoftwareApplication` JSON-LD、`<noscript>` 降级说明 | 页面被托管 / 分享时提供完整摘要与富结果信息 |
| `frontend/public/robots.txt` | `User-agent: * / Allow: /` | 允许抓取静态页面 |
| `frontend/public/site.webmanifest` | 应用名、主题色、192 / 512 图标 | PWA / 移动端图标与名称 |
| `frontend/public/favicon.svg`、`icon-32.png`、`icon-192.png`、`icon-512.png`、`apple-touch-icon.png` | 站点图标 | 浏览器标签页、收藏与搜索结果站点图标 |
| `docs/assets/logo.svg`、`logo-wordmark.svg`、`logo-512.png` | 品牌 Logo 源文件 | README、官网、社交封面复用 |
| `docs/assets/og-cover.png` | 1200×630 社交分享封面 | 上传到 GitHub Settings → Social preview，并由 `og:image` 引用 |
| `llms.txt` | 面向 AI 工具 / AI 搜索的精简项目索引与文档链接 | 便于 AI 搜索与代码助手理解项目 |
| `AGENTS.md` / `CLAUDE.md` | AI 工程入口与修改指南 | 便于用户拉源码后让 AI 继续优化 |

> 当前 SEO 元信息中的仓库地址按 `https://github.com/shaoyongjun/querynest` 填写（默认分支 `main`）。如实际账号、仓库名或分支不同，全局替换 `frontend/index.html`、`docs/seo.md`、`llms.txt`、`README.md` 中的对应地址即可。

## 2. GitHub 仓库设置（发布时手动填写一次）

进入仓库 **Settings** 与首页 **About** 齿轮：

- **Description**（约 120 字符，中英关键词兼顾）：

  ```text
  QueryNest — 本地运行的开源数据库管理工具（MySQL / MariaDB / Redis）：SQL 工作台、常用语句模板、表数据与结构编辑、Redis 控制台与键空间，单文件运行，MIT 开源。
  ```

- **Website**：可留空；如有 Release 或文档页则填写其地址。
- **Topics**（建议 12–15 个，GitHub 按 topic 检索）：

  ```text
  database-gui mysql-client mariadb redis-client redis-gui sql-editor sql-workbench
  database-management database-tools local-first single-binary golang vue3 typescript open-source
  ```

- **Social preview**：上传 `docs/assets/og-cover.png`（Settings → General → Social preview）。
- **Releases**：首个 Release 上传 `dist/` 下五个平台可执行文件，标题写 `QueryNest v0.1.0`，正文含功能摘要与校验说明；Release 页面会被搜索引擎索引。
- **README 顶部**：保持 Logo、徽章与首段关键词完整（已配置）。
- 仓库不要勾选「Private」，否则无法被搜索引擎收录；如启用 **Discussions** 可增加可索引的问答长尾页。

## 3. 若后续托管落地页 / GitHub Pages

当前应用是本地工具（前端需要 Go 后端提供令牌与 API），不直接托管到 Pages。如未来增加静态落地页（或仅发布文档）：

1. 将站点部署到 GitHub Pages / 自定义域名；
2. 将 `frontend/index.html` 中的 `canonical`、`og:url`、`og:image` 改为最终域名（绝对地址）；
3. 新增 `sitemap.xml`（列出首页、文档页）并在 `robots.txt` 增加 `Sitemap: https://<域名>/sitemap.xml`；
4. 在 Google Search Console / Bing Webmaster Tools 提交站点与 sitemap。

## 4. 关键词策略

- 品牌词：`QueryNest`、`querynest`、`QueryNest 数据库管理工具`
- 核心长尾：`本地数据库管理工具`、`开源 MySQL 客户端`、`MySQL 图形化客户端`、`MariaDB 客户端`、`Redis 可视化工具`、`Redis 客户端`、`SQL 工作台`、`常用 SQL 语句模板`、`单文件 数据库工具`、`本地运行 数据库管理`、`Web 数据库管理工具`
- 英文长尾：`open source database gui`、`mysql client`、`redis gui`、`local database tool`、`single binary database client`、`sql workbench`

上述关键词已自然分布在 README 首段、功能表与 `index.html` 的 `description` / `keywords` / JSON-LD 中；新增功能时请在 README 功能表补一行，并同步 `index.html` 的描述与结构化数据。

## 5. 发布前自检

1. `cd frontend && pnpm build` 后启动 `dist/querynest-darwin-arm64 --no-browser --port <port> --data-dir /tmp/<dir>`；
2. 访问首页查看源码，确认 `<title>`、`description`、`og:*`、`JSON-LD` 均存在且为最终文案；
3. 确认 `/favicon.svg`、`/icon-32.png`、`/apple-touch-icon.png`、`/site.webmanifest`、`/robots.txt`、`/logo.svg` 均返回 200；
4. 用 JSON 解析器校验 `application/ld+json` 内容合法；
5. 在 GitHub 仓库 About / Topics / Social preview 中核对与上述一致。
