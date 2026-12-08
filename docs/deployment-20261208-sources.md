# 2026-12-08 共享源码与访问统计

[gallery.yuelili.com](https://gallery.yuelili.com) 的 Web 已更新，沿用原 API 镜像。前端按固定提交准备共享源码，Linux 冻结安装、类型检查和构建通过。构建提交为 `98135573d42aabe5da3b632470dc4c34e7f8d8bb`。候选和公网均通过 Playwright 页面检查，切换后已核对运行镜像和健康状态。

另已核对公网画廊的四张图片均可加载。

## 发布与恢复

本批次为 `sources-20261208`，上一个批次为 `webp-color-20261206-1`。制品摘要、来源清单和验收结果见 `/projects/yuelili.com/releases/gallery/sources-20261208/deployment-release.json`，当前版本以运行目录的同名回执为准。

恢复前核对在用版本与 `/projects/yuelili.com/backups/gallery-sources-20261208/` 的记录。已移除标签的镜像按本批次目录中对应的 `restore-*.json` 校验旧制品并重建。按上一版配置切换受影响服务，再核对健康状态和公网入口。
