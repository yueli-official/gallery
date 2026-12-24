# gallery.yuelili.com 依赖与会话升级

2026-12-24 北京时间 22:00:20 完成 [生产切换](https://gallery.yuelili.com/)。中央登录有效时，公开页可以无交互建立本站会话。账户凭据与本站会话仍分别保存。

## 制品和验证

- 产品提交 `935b9d8c90c1c35c0aadaae5658da8f0293aa703`，Workspace `33b469b`。来源归档 SHA-256 为 `269985e27cbed1f40461f104b2d9ccceaebdb818cfd5a19f524d488e00e18ebc`。
- Web 包 SHA-256 为 `7ad4c5ec1e4938c4df00b1688b76d72824f87053b01176aeed48efefc3b895a0`，配套 API 包 SHA-256 为 `ba94615c5128d2965b7280b39da29cb38223862eb722b8ca211c2d7024163f78`。
- 安装 2m 33.2s，复用 666 个包，下载 0 个。隔离构建共 322.61 秒，本次交付文件共 66782463 字节，候选验证 9.54 秒，切换 27.13 秒。传输未单独计时。
- 冻结安装、依赖审计、类型检查、候选浏览器水合与资源核验通过。公网比对 8 个关键 JS 和 CSS 文件。匿名会话返回 200。实测无有效中央登录时静默授权返回原页，不循环跳转，更换提示后允许新尝试。检测到可认领游客凭据时不发起静默登录。

| 服务 | 动作 | 运行镜像 |
| --- | --- | --- |
| api | 原镜像复用 | `sha256:4cda92ad47ade1f0d6502fb6201336cbb0c054eda9b16442df8a1add282820df` |
| web | 更新 | `sha256:fcc8e503479b91e4fb93038dccbe815a629a5de8006667ea052265e64b30b502` |

## 恢复入口

生产回执位于 `/projects/yuelili.com/gallery/deployment-release.json`。`/projects/yuelili.com/releases/gallery/sso-deps-20261224/` 保存双端清单、运行时校验、上线复验与回收记录。`/projects/yuelili.com/backups/sso-deps-20261224/gallery/` 保存切换前的配置和 `rebuild.json`。旧镜像已回收，恢复时按清单核对归档和基础镜像，重建并在隔离环境复验，只替换本次更新的服务。保留现有数据库。
