# 上游同步与 Fork 镜像

本地开发分支为 `feature/aipay-topup`，Git 远端 `upstream` 指向 `Wei-Shaw/sub2api`，`origin` 指向 `970thunder/sub2api`。AI付支付通道作为独立 provider 类型 `aipay` 与上游支付宝实现并行，避免修改既有支付宝配置和历史订单语义。

`.github/workflows/upstream-sync.yml` 每日读取上游 `main` 并创建或更新同步 Pull Request。它不会自动合并。同步 PR 必须通过上游已有的后端单元/集成测试、前端类型检查与 Vitest、部署脚本检查和静态分析。冲突或任一检查失败时由 PR 保持未合并状态，修复冲突后重新运行完整检查。

`.github/workflows/fork-image.yml` 在推送版本标签时先重跑后端单元与集成测试、前端测试和 lint，再构建 Fork 自己的 GHCR 镜像。镜像命名为 `ghcr.io/970thunder/sub2api:<tag>`，不跟随拉取上游官方镜像，也不由定时上游同步任务发布新镜像。生产部署仍需单独授权。

本地进行同步时使用 `git fetch upstream --tags`，基于 Fork 的功能分支 rebase 上游选定的发布标签或 `upstream/main`，解决并复核冲突后运行完整 CI。审查上游改动对订单创建、回调 provider 路由、订单金额/幂等、退款、密钥遮罩、支付设置 API 与 Docker 构建的影响。同步 PR 合并及 Fork 镜像发布均需人工决定。
