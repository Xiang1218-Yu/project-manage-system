# Openfolio

个人开源项目展示与聚合平台。项目按 `domain -> repository -> service -> handler -> api/web` 分层，每个包只负责一个明确的职责。

## 特性

- 注册、登录、HMAC 签名令牌认证、修改密码与 JWT 重置密码
- 项目新增、编辑、删除、置顶字段、状态和标签
- 项目截图、版本历史、封面图管理（封面留空时同步会自动从 README 提取首图）
- GitHub / Gitee 单项目同步、按用户名批量导入
- 项目 Stars、Forks、语言、状态和标签统计，状态分布环形图、标签词云、活跃度趋势
- 公开展示页：`/u/用户名`（服务端渲染，含 SEO Meta、Open Graph）
- 项目详情页：`/u/用户名/p/项目ID`（完整介绍、截图、版本、部署地址）
- 个人开源徽标：`/badge/用户名.svg`，可嵌入 README
- 多模板切换（卡片 / 时间线 / 列表）、主题色、圆角、字号、布局真正生效
- 明暗主题切换
- 同步状态提示、失败重试（指数退避）、同步日志
- 个人资料、社交链接、主题颜色、页面标题配置
- JSON 文件持久化，零外部数据库依赖
- 每日自动同步 worker、统计心跳 worker
- 原生 HTML/CSS/JavaScript 管理台与公开页，Go 单二进制嵌入前端资源

## 运行

```bash
go build -o opensource-hub ./cmd/server
./opensource-hub
```

默认访问 `http://localhost:8080`。可通过环境变量配置：

```bash
PORT=8080 \
DATA_FILE=data/store.json \
APP_SECRET=replace-with-a-long-random-secret \
GITHUB_TOKEN=optional-github-token \
GITEE_TOKEN=optional-gitee-token \
OPENFOLIO_RESET_ALLOW=0 \
./opensource-hub
```

- `GITHUB_TOKEN` / `GITEE_TOKEN`：同步与导入时提高接口配额（可选）。
- `OPENFOLIO_RESET_ALLOW=1`：仅本地开发/演示用。开启后请求重置密码会直接返回重置 token（无邮件基础设施时便于测试）；生产环境保持关闭，重置 token 仅记录在服务端日志。

## API

```text
# 认证
POST /api/v1/auth/login
POST /api/v1/auth/register
POST /api/v1/profile/password               # 修改密码（需登录）
POST /api/v1/auth/password/reset/request    # 请求重置（公开）
POST /api/v1/auth/password/reset             # 用 token 重置密码（公开）

# 项目仓库
GET    /api/v1/repos
POST   /api/v1/repos
GET    /api/v1/repos/:id
PUT    /api/v1/repos/:id                     # 截图/版本/封面随 PUT 一并提交
DELETE /api/v1/repos/:id
POST   /api/v1/repos/:id/pin                 # 切换置顶
POST   /api/v1/repos/:id/order               # 上移/下移 {direction:"up"|"down"}
POST   /api/v1/repos/:id/sync                # 手动同步（失败自动入队重试）
GET    /api/v1/repos/:id/sync-logs           # 项目同步日志
POST   /api/v1/repos/github/import
POST   /api/v1/repos/gitee/import

# 统计与日志
GET /api/v1/stats
GET /api/v1/sync-logs

# 公开页（服务端渲染 / JSON）
GET /u/{username}                 # HTML 公开页（SEO + JSON island）
GET /u/{username}/p/{projectID}   # HTML 项目详情页
GET /badge/{username}.svg         # 个人开源徽标
GET /api/v1/page/{username}       # JSON（legacy）
```

## 设计说明

- 截图与封面图均为 **URL 形式**，不经文件上传；同步 GitHub/Gitee 时若项目无封面，会自动从 README 提取首张图片作为封面（手动封面永远优先）。
- 公开页采用**服务端渲染**（`text/template`）以利于 SEO/社交分享，前端仅从内嵌 JSON island hydrate（详情 modal、分享、主题切换），不重复渲染。
- `system.md` 技术栈表写的是 Gin/GORM/PostgreSQL/Redis/React/ECharts；本项目刻意选用标准库 `net/http` + JSON 文件 + 原生 HTML/CSS/JS，全部 embed 进单二进制，零外部依赖即可运行。

生产部署时建议把 JSON 存储替换成 PostgreSQL repository，把 GitHub/Gitee 客户端缓存接入 Redis；服务层和处理器不需要变化。
