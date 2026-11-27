# 投稿额度按本站账号计数

2026-11-27 已上线 `account-quota-20261127-51d75538c8`。本站管理员每 24 小时可投稿 9999 次。普通投稿额度为会员图片投稿 20 次，游客仍为每小时 5 次。网页和个人投稿令牌使用同一账号计数，令牌仍须获得本次操作的授权。

API 镜像为 `yueli/gallery-api:account-quota-20261127-51d75538c8`，镜像 ID 为 `sha256:5bf4047d2590893732a4f5c665f4b15fe83af1c3db28b4623511ead48ba1c03b`。网页复用 `yueli/gallery-web:central-admin-20261127-1`。生产数据库版本为 27，状态正常。候选基于生产备份恢复，生产回读核对了 64 个静态资源。账号与令牌分档夹具、API 测试和制品校验通过。

生产回执和制品在 `/projects/yuelili.com/.deploy/gallery-account-quota-20261127-51d75538c8`，发布前备份和上一版回执在 `/projects/yuelili.com/backups/account-quota-20261127-51d75538c8/gallery`。

图库反滥用目录升级到版本 3，沿用会员网络频控及原有历史状态。恢复旧版本前需核对其反滥用目录版本。
