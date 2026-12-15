# 2026-12-14 图库浏览稳定性更新

[月离图库](https://gallery.yuelili.com/images) 统一了网格和收藏卡片的画框。切换图片时，首页画选和详情页工具栏保持原位。手机横屏时可在右侧选图，从相关图片返回时可以接着看原来的位置。

## 上线范围

Gallery `main` 的 `5724f64e66e6083c03930fe285739aa85e103912` 已发布为 `browse-20261214`，仅切换 `gallery-web`。API 继续使用[上一批次](deployment-20261214-images.md)的 `images-20261214` 镜像。API 和数据库容器均未重建，数据库仍为第 31 版，权限目录仍为第 5 版。

正式构建通过类型检查及 6 个共享包的来源核验。候选和公网均检查了画选、方向筛选、紧凑网格、大图、预览切换、缩放、横竖屏和返回列表。公网读取到 677 张图片，横图 41 张。首页脚本、样式表与发布制品摘要一致。页面浏览和心跳请求均返回 204，本站当日报表可读。手机检查使用 Chrome 模拟视口，未使用生产管理员账号或实测真人在线人数。收藏操作沿用本地模拟数据验收。

## 回执与恢复

生产回执在 `/projects/yuelili.com/gallery/deployment-release.json`。本次 Web 归档、镜像校验、依赖清单、候选和切换记录在 `/projects/yuelili.com/releases/gallery/browse-20261214/`。Web 归档 SHA256 为 `9ba8b378fdec74bd1689e0df4a2c1527d0210550360993e75950932d250e8c7c`，运行镜像 ID 为 `sha256:261affe735b55d8786510d98ec0417687ecf8c1e098072b19b70a10a490f30f9`。

切换前的 Compose、Web 配置、上一版回执和通过可读性检查的 `before-cutover.dump` 保存在 `/projects/yuelili.com/backups/gallery-browse-20261214/`。如需恢复上一版 Web，按备份回执核对 `/projects/yuelili.com/releases/gallery/images-20261214/` 下的 `web.tgz` 与 `Dockerfile.web`，用对应 Node 基础镜像重新组装，验证候选后仅切换 `gallery-web`，复查入口与资源并更新回执。此次没有数据迁移，恢复 Web 无需回退数据库。

已回收候选容器、解包副本、无引用的旧 Web 镜像和旧制品专用构建缓存。清理期间生产分区可用空间净增 60,690,432 字节，清理后剩余 38,953,295,872 字节。当前镜像共享层仍在使用。
