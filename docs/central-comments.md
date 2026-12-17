# 图片评论接入与迁移

图库负责图片可见性、账号和开发者令牌权限、发言风控、作者资料及管理页的图片信息。评论中心保存留言、回复、点赞、举报和审核记录。网页和开发者继续走 [Gallery API](developer-tokens.md)，读写都只访问评论中心。未配置时评论接口返回 `gallery.not_initialized`，服务不可用时返回 `gallery.upstream_failed`。图库不把失败当作空列表，也不读写旧表。

## 启用

在评论中心的 `COMMENTS_SITES_FILE` 中按 Admin 仓库的 `collector/comments.sites.example.json` 登记 `gallery`，资源类型为 `image`，开启 `siteModeration` 以保留图库后台审核能力。登记 `allowGuests` 后可在 Admin 的「评论设置」切换游客和登录模式。图库后端负责验证身份，站点登记不填 `clientId` 和 `audience`。

将以下环境变量只注入 Gallery API 进程。

| 变量 | 取值 |
| --- | --- |
| `YUELI_COMMENTS_BASE` | 评论中心的内部服务地址，不含 `/v1` |
| `YUELI_COMMENTS_SITE_TOKEN` | 与中心的 `COMMENTS_WRITE_GALLERY` 一致，独立生成，至少 32 字节 |

列表、发布、点赞和举报只对公开可读的图片开放。审核、回收站和永久删除分别检查图库的管理权限。图库权限检查通过后，中心接收经验证的公开用户标识。客户端无法指定操作者。

## 一次性迁移

1. 备份图库与评论中心数据库。暂停旧站点、后台和 PAT 的评论写入，等在途请求结束。首次导入前确保中心尚无该站点的评论。先在中心执行 `comments migrate`。
2. 在 Gallery 的 `api/` 目录，通过环境注入只读 PostgreSQL 连接 `GALLERY_DATABASE_URL`。将 `$snapshot` 指向仓库外仅迁移人员可访问的全新文件。运行 `go run ./cmd/comment-export -output $snapshot`，记录导出条数与文件的 SHA-256。导出器不会覆盖已有文件，失败后不要使用残留文件。
3. 通过受保护通道把原文件交给中心。导出为零条时跳过导入。有记录时在中心配置 `COMMENTS_DATABASE_URL` 和 `COMMENTS_SITES_FILE`，执行 `comments import gallery $snapshot`。核对文件摘要以及导入与导出条数。导入使用单个事务，重复提交同一文件只复核摘要，不会恢复已删除的评论。导入失败应保持停写，排查源数据或站点登记。
4. 切换 Gallery API，核对已通过的评论及回复、待审内容、非公开图片拦截和管理页图片信息后恢复写入。保留旧表作为历史快照。恢复写入后如需回滚，先停写并核对中心新增记录，避免旧版继续写旧表。按数据保留规范销毁迁移文件。

快照按图片排列，主评论先于回复。图片和评论使用 22 位公开 ID，保留原审核状态、作者公开标识或匿名昵称、图片标题、正文和 UTC 时间。未公开图片的评论也随快照迁移，其可见性仍由图库控制。已永久删除的记录及失去父评论的回复不迁移。邮箱、IP、浏览器标识和图片网页短地址均不导出。若历史作者标识不符合公开用户键格式，应先核查身份映射，禁止将内部标识当作公开键。
