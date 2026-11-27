# 2026-11-27 Gallery 管理入口调整

图库控制台显示投稿、处理单、公开图片和收藏趋势。站点访问统计及资源运维从 Admin 管理。

- [Admin 图库访问统计](https://admin.yuelili.com/traffic/sites/gallery)
- [Admin 资源管理](https://admin.yuelili.com/assets)

Web 制品 central-admin-20261127-1，源码提交 6252f616169b4a94a3c504fa7d0e4f12b6d83a95。复用当前 Gallery API，本次无数据库迁移。

发布前使用正式 Web 制品核对桌面和手机控制台及收藏周期切换。生产确认旧后台资源引用页面返回 404，引用管理 API 继续要求授权。公网 52 个静态资源摘要与制品一致。公开页面浏览和心跳均返回 204，中心采集库确认验证浏览归属图库且未计入报表。

生产回执位于 /projects/yuelili.com/gallery/deployment-release.json。发布制品及回执在 /projects/yuelili.com/releases/gallery/central-admin-20261127-1/。恢复配置和上版回执在 /projects/yuelili.com/backups/gallery-central-admin-20261127-1/。
