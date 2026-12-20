# 测试、构建与 GitHub 同步

CNB 是源码权威仓库，GitHub 为整仓镜像。普通分支依次执行格式检查、模块校验、vet、race 测试与覆盖率、构建、四平台交叉构建、临时附件保留和 GitHub 镜像。tag 构建通过同样的检查与交叉构建后，校验发布集合，创建 CNB Release、上传下载文件、完成发布状态，再同步 Git 分支和标签。任一步失败都终止。PR 只验证，不创建 Release。

日常交付路径固定为：本地提交并推送 CNB → CNB 流水线验证、构建并同步 GitHub。测试和构建统一由 CNB 承担，GitHub 仅作为源码镜像，不配置 `.github` 工作流。本地不得实际运行镜像或直接推送 GitHub；脚本在实际写入前要求 CNB 构建环境标记、两个阶段令牌和已验证提交，本地仅允许 `--dry-run`。CNB 的非 main 分支使用官方 `$` 兜底触发。

## 镜像范围

源：`https://cnb.cool/wuyin.keji/Tools/tempo-ai-answer`。
目标：`https://github.com/Maimai06/tempo-ai-answer`。

用户确认无需备份 GitHub 原历史。仅镜像 `refs/heads/*` 与 `refs/tags/*`，包括删除 CNB 已不存在的分支/标签。Issue、PR、Release、Actions 运行记录和仓库设置不属于 Git 对象，不做迁移。不要在 GitHub 镜像上独立开发。分支保护阻止覆盖时，需调整镜像仓库规则。

脚本从 CNB 拉取完整历史到独立临时裸库，不使用 CI 浅克隆。记录目标每个 ref 的对象 ID，用逐 ref 的 `--force-with-lease` 和 `--atomic` 推送。通常创建、覆盖和删除在一次原子推送中完成。若 GitHub 上 CNB 已删除的旧 ref 阻止创建新的嵌套 ref（例如 `legacy` 阻止 `legacy/python-v1`），脚本先以观测到的对象 ID 和 lease 原子删除冲突旧 ref，再确认目标快照仅少了这些删除项、CNB 源快照未变化，最后带完整 lease 原子推送剩余 refs。任一阶段发现并发变化或拒绝即停止，不放宽 lease；冲突清理已完成而后续推送失败时，下一次验证通过的 CNB 流水线会按最新完整快照收敛镜像。源事件对应提交变化时拒绝镜像，等待新事件重新验证。

## 配置凭据

1. 创建仅允许目标 GitHub 仓库的 fine-grained PAT，Contents: Read and write；因为包含工作流，还需要 Workflows: Read and write。
2. 放入 CNB 密钥仓库文件，`allow_slugs` 仅允许 `wuyin.keji/Tools/tempo-ai-answer`。文件包含 `GITHUB_TOKEN`，不要把真实内容提交到源码仓库。
3. 已按用户提供的地址配置镜像阶段 imports：`https://cnb.cool/wuyin.keji/MM/api-token-key/-/blob/main/env.github.yml`，变量名 `GITHUB_TOKEN`。需在密钥仓库允许当前源仓库访问；未授权或 Token 无写权限时流水线失败。
4. 本地已有 Git 凭据时可执行 `go run ./tools/mirror --dry-run` 核对计划。实际同步由 CNB 检查与构建成功后的镜像阶段运行 `go run ./tools/mirror`，不得在本地代跑。Token 经临时 askpass 读取，不嵌入 remote URL 或命令参数。

私有 CNB 源仓库的完整拉取使用流水线内置的 `CNB_TOKEN`（用户名 `cnb`，流水线结束失效），无需再配置源仓库密钥。askpass 分别对固定 HTTPS 主机提供 CNB/GitHub 凭据，拒绝其他主机；没有环境令牌的本地执行沿用已有 Git 凭据。依据：[CNB 临时令牌](https://docs.cnb.cool/zh/build/env.md#cnb_token)、[Git 认证](https://docs.cnb.cool/zh/guide/git-access.md)。

PR 不导入密钥；只有源仓库中有写权限的成员可通过 push/tag 运行镜像阶段。密钥 allow_slugs 不允许 fork 仓库；审核 CI 与镜像脚本变更。GitHub 不执行构建或反向推送，没有同步回环。独立删除分支后，通过下一次 push/tag 事件或重新运行最新提交的 CNB 流水线使镜像收敛。

## 构建与验收

`go run ./tools/build` 使用 `CGO_ENABLED=0`，生成 Windows x64、macOS x64/arm64、Linux x64 的轻量 ZIP、构建清单和 SHA256SUMS。ZIP 包含可执行文件、README、项目许可、第三方许可和 `manifest.json`，不单独附带配置示例或 macOS 启动脚本；交互首次运行会通过内嵌模板创建 `config.json`。清单记录 commit、Go 版本与模块摘要。当前产物标为 executable-only，需要本机浏览器，不等于 PRD 含浏览器完整包。

完整包必须锁定浏览器来源、版本、摘要，携带许可证，并在支持的干净系统做断网启动/CDP 测试，验证 Linux 浏览器依赖和 macOS 隔离属性；未满足时不能发布为完整可用 v2。CNB 的 Linux 测试和交叉编译不代表各目标系统的原生运行、签名或公证验收。各目标系统运行及真实平台、DeepSeek 登录仍需单独验收。

`bash scripts/check.sh` 要求 scope/prompts/codemerge/config 各包语句覆盖率 ≥90%。镜像回归测试仅操作临时本地裸库，覆盖不同历史、标签、删除、目录/文件冲突、并发 lease 与幂等。`go run ./tools/mirror --dry-run` 只读取源和目标 refs，并打印冲突清理与后续原子同步计划，不写入 GitHub。

语法依据：[CNB grammar](https://docs.cnb.cool/zh/build/grammar.md)、[环境变量](https://docs.cnb.cool/zh/build/env.md)。

普通分支仍通过官方 `cnbcool/attachments` 将构建附件保留在 commit 下 14 天。tag 使用单独的发布阶段：

1. `go run ./tools/release` 只在 CNB `tag_push` 上接受 `v` 开头的 SemVer annotated tag；确认其提交与干净工作区一致，核对四平台 ZIP、包内 manifest 和 SHA256SUMS。
2. 原生 `git:release` 以叠加模式准备该 tag 的预发布记录，避免重跑时删除现有附件。上传成功前不标记最新正式版。
3. 附件插件显式设置 `tag: $CNB_BRANCH`，上传该版本的四个 ZIP 和 SHA256SUMS，`ttl: 0` 永久保留；不携带 commit 参数，不把覆盖率、元数据文件或其他版本产物上传到 Release。
4. 上传成功后用 annotated tag 的 `CNB_TAG_MESSAGE` 原文更新 Release 说明；SemVer 预发布（如 `v2.0.0-rc.3`）保持 `preRelease=true`、`latest=false`，正式版本设置 `preRelease=false`、`latest=true`。每个 tag 的发布由流水线锁串行执行。

Release 和附件步骤使用 CNB 临时票据，无需新增长期密钥。GitHub 阶段仍只同步 Git refs，CNB Release、说明和附件不会随 Git 镜像自动复制到 GitHub。

`v2.0.0-rc.2` 所指提交仍包含旧版附件流程；新配置只对包含此改动的后续 tag 生效。仅在旧 tag 上点击重跑不会读取主干的新流水线，也不应为补 Release 移动或强推已有 tag。补发旧版本必须使用该 tag 的匹配产物和说明单独处理。

依据：[git:release](https://docs.cnb.cool/zh/build/internal-steps/git/release.html)、[官方附件插件](https://cnb.cool/cnb/plugins/cnbcool/attachments)、[CNB 默认变量](https://docs.cnb.cool/zh/build/build-in-env.html)。本地校验和 fixture 不能证明 CNB 已创建实际 Release；验收需在目标 tag 构建中核对发布步骤与五个下载文件。

在已安装浏览器的原生测试环境中，可运行 `TEMPO_BROWSER_TEST=1 bash scripts/check.sh`，用 loopback 验证真实浏览器 Cookie、网关头、表单和异步 JS；CNB 当前 Go 镜像不包含浏览器，这些测试不会自动执行。

验收自动同步时必须检查 CNB 对应提交的测试、构建和镜像阶段结果，再核对 GitHub ref。仅两端 ref 一致不能单独证明 CNB 自动链路成功；缺少 CNB 日志权限时保留待验证状态，不改用本地同步代替。
