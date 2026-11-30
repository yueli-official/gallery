# 快捷入口发布

2026-11-30 发布 `quick-links-20261130-2`。Web 已切换，沿用原 API 容器。

快捷入口在展开时匿名读取 [WWW 公开目录](https://www.yuelili.com/shared/site-launcher/v1.json)。候选和公网已通过浏览器核对链接、图标与关闭交互。原线上源码和本版在相同环境运行测试，均有 6 个既有失败，涉及管理端组件结构等断言。

部署回执为 `/projects/yuelili.com/gallery/deployment-release.json`，制品与浏览器记录位于 `/projects/yuelili.com/releases/gallery/quick-links-20261130-2/`，恢复配置位于 `/projects/yuelili.com/backups/gallery-quick-links-20261130-2`。清理前后服务器 Docker 分区可用空间净变化 +79.3 MiB，清理后可用 62.1 GiB。
