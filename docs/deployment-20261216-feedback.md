# 2026-12-16 月离图库上线记录

浏览图片或图集时可以提交反馈，用户可选择在发送前附上截图。

## 发布版本

[生产入口](https://gallery.yuelili.com/) · 批次 `feedback-20261216` · 提交 `98930646f96098b0e3779572ad695da053c59cf8`

| 服务 | 操作 | 运行镜像 | 镜像 ID 前缀 | 制品 SHA-256 前缀 |
| --- | --- | --- | --- | --- |
| gallery-web | 更新 | `yueli/gallery-web:feedback-20261216` | `51bdb2f6300c` | `e733d99fc9c66891` |
| gallery-api | 复用 | `yueli/gallery-api:images-20261214` | `16972912dd1b` | `c31cf875ba2f2bb5` |

项目 `gallery` 使用 `/projects/yuelili.com/gallery/compose.yaml`。配套源码、完整制品摘要、运行身份和前一版记录保存在 `/projects/yuelili.com/gallery/deployment-release.json`。发布包位于 `/projects/yuelili.com/releases/gallery/feedback-20261216/`。

## 核验

已在浏览器核对账号署名、匿名提交、类型切换和历史查询入口。通过 HTTPS 核对页面及关键 JS、CSS 摘要，确认反馈配置来自本站，拒绝跨站请求和未登录的账号访问。提交、回查、回复与补充使用隔离库。生产未提交测试来信。未执行数据库迁移。原 API 镜像与制品摘要均匹配，就绪探测通过，容器未重建。

冻结依赖安装 32.19 秒，复用 723 个包，下载 0 个。Web 构建 70.0 秒。上传 38,389,760 字节，用时 93.32 秒。候选检查 6.72 秒。gallery-web 切换 3.6 秒。

## 恢复

已保存并校验原有配置。恢复材料在 `/projects/yuelili.com/backups/feedback-20261216/gallery/`。按回执核对原版本，从原发布包重建所需镜像并恢复 `config.tgz` 中对应的配置。仅切换受影响的 `gallery-web`，再核对健康和公网入口。保留已有查询码的回访入口和现有业务数据。不自动回退数据库。
