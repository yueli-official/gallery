# gallery.yuelili.com 共享前端更新

2026-12-25 北京时间 00:44:53 切换 [Web 服务](https://gallery.yuelili.com/)。本次沿用后端运行镜像及数据库，无迁移。

## 发布证据

- 产品提交 `6b62744a806c443a64239845eb6761dc81f068c6`，Foundation `a1df10bc8459b67750fae3ff66c1af5c991ad0b9`。Workspace 以 `77bf1cee9b8c` 为基础，发布时的固定版本保存在制品目录的 `repos.lock.yaml`，SHA-256 为 `3b9a60a3ea225518b7ec711f3768f52791b8d834b75844b45bdc1be995625b4e`。
- 源码归档 SHA-256 为 `6f7e196bd8670c98756aa0b5dada2d9f4304bb3754b576be57fefecc4d2b6120`，Web 归档为 `ed2ec44c81a102e7022b09538a230a159cf01eff85ac497721197c12f8eb25fb`，复用 API 制品为 `ba94615c5128d2965b7280b39da29cb38223862eb722b8ca211c2d7024163f78`。
- 冻结安装 38.1 秒，复用 666 个包，下载 0 个包。隔离构建总计 179.06 秒。传输 65977203 字节用时 282.8 秒，远端已有 0 个相同文件。组装镜像 8.63 秒，候选校验 5.42 秒，切换 10.94 秒。
- 候选浏览器核验 59 个加载的脚本和样式。公网浏览器加载正常，服务端核对 8 个关键资源摘要。匿名会话接口返回 HTTP 200。未使用真实用户身份或执行交易。

| 服务 | 动作 | 运行镜像 |
| --- | --- | --- |
| api | 复用 | `sha256:4cda92ad47ade1f0d6502fb6201336cbb0c054eda9b16442df8a1add282820df` |
| web | 切换 | `sha256:a9e372cfd3059c7806a0cd0b982694df113718f495b66f49bfbebf862ec84c62` |

## 恢复

线上回执为 `/projects/yuelili.com/gallery/deployment-release.json`。本次制品和验证证据保存在 `/projects/yuelili.com/releases/gallery/foundation-20261225/`，配置备份与 `rebuild.json` 位于 `/projects/yuelili.com/backups/foundation-20261225/gallery/`。已核实旧 Web 镜像不再被引用并回收。如需恢复，核对上一版 `sso-deps-20261224` 的 Web 制品、运行时和配置摘要，重建并在隔离环境验证，按原 Compose 入口仅切换 Web。
