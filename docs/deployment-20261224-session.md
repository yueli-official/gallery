# 图库会话升级上线记录

2026-12-24 北京时间 17:22:50 完成切换。[gallery.yuelili.com](https://gallery.yuelili.com)。

重新检查了游客浏览、图片加载、桌面和手机布局。候选首次因隔离网络缺少依赖而显示加载错误，接入身份与资源服务后复验通过。没有在生产投稿。

## 制品与验收

产品提交为 `11c9a7fd45c36372360bec2f946cfb755cf36a31`，Workspace 固定在 `c2e98b80a3a5`，Foundation Go 固定在 `a57e15ef258a`。源码归档 SHA-256 为 `8d073c027cb5bb66eeb383f6980b86e3123ae77ea2073753fa73040b630611a0`。

| 服务 | 生产镜像 | 镜像 ID 前 12 位 | 制品 SHA-256 前 16 位 | 组装耗时 |
| --- | --- | --- | --- | --- |
| gallery-gallery-api-1 | `yueli/gallery-api:session-20261224` | `4cda92ad47ad` | `ba94615c5128d296` | 5.94 秒 |
| gallery-gallery-web-1 | `yueli/gallery-web:session-20261224` | `e9fc479fd759` | `3eb09770ded008c4` | 5.96 秒 |

已验证基础镜像、候选和在运行的镜像 ID，复查容器健康和重启次数。各组件网络内探测两个会话接口，未知会话均返回 `active=false` 且禁止缓存。用户令牌的退出、授权撤销和会话隔离使用独立测试环境验证，没有借用生产账号。

前端依赖基线为 `275b97b97acfce98470f929c98943e240581d1f5163d784707e8f64340384711`。冻结安装用时 39.8s，复用 723 个包，下载 0 个。Web 构建流程耗时 130.34s。候选与公网均使用 Playwright 复查。公网落地路径为 `/`，比对了 8 个关键 JS 和 CSS 文件的摘要。

API 构建用时 38.344 秒。传输记录为 93,427,946 字节、213.09 秒。候选启动至验收耗时 26.73 秒，切换至源站复验耗时 18.86 秒，含等待时间。

## 恢复入口

没有新增待执行的迁移，未重跑初始化或迁移。对照上一版归档中的 65 份 SQL。其中 61 份仅换行符不同，保留原执行文件。

- 生产回执在 `/projects/yuelili.com/gallery/deployment-release.json`。
- 发布目录 `/projects/yuelili.com/releases/gallery/session-20261224/` 保存来源、制品、完整摘要、候选校验、会话探测和生产复验结果。
- 恢复目录 `/projects/yuelili.com/backups/session-20261224/gallery/` 保存原配置、完整读取过的数据库归档和 `rebuild.json`。

上一版运行镜像已经退役。需要恢复时，按重建索引核对旧归档、配套配置与基础镜像，在隔离环境复验后只替换对应服务。站群恢复次序见 [Identity 接入合同](../../identity/docs/consumer-integration.md)。保留当前数据库和上线后的新增数据。
