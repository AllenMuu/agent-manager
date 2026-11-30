# Four-Agent Skill capability audit (IOG2-6 / GitHub #76)

核查日期：**2026-11-29 UTC**（上海时间 11 月 29 日至 30 日）。交付性质：现状证据及后续范围修正，未增加适配器、安装逻辑、存储、Hook 或网络同步。对应 [#76](https://github.com/AllenMuu/agent-manager/issues/76)；仅完成其第一个验收项所需的核查切片，不能据此关闭整单。

## Baseline and evidence rules

- 干净独立 clone，`origin/main`：`980d2022dcae42bc179bc7aadc2f2b89d37ffc5d`（PR #72）；未读取或搬入用户绑定目录的未提交修改。实现证据均以此 SHA 为准。
- 本机：macOS / Darwin 25.6.0，arm64；Go 1.27.4；OpenSpec 1.10.0。无 Windows/WSL 运行环境，未创建远程环境或升级 Agent。
- 已安装版本：Codex CLI **0.172.0**；Claude Code **2.1.326**；Pi **0.85.1**（`@earendil-works/pi-coding-agent`，原 pi-mono 地址会重定向）；Hermes **vgit.8c9fe96 (2026.9.24)**，本地源码 `8c9fe964009096e46f44292d036c1e0ac33c3026`，remote 为 `NousResearch/hermes-agent`。这些是本机版本，不是“最新稳定版”的声明。
- **C** = 已读实现；**S** = 已读 OpenSpec 契约，不能替代实现；**T** = 既有自动化测试，按下表区分真实运行结果；**R** = 本机 Agent 原生发现/加载器的有限实测。**U（unknown）** = 未核实/未运行；**N（unsupported）** = 当前实现明确没有该能力。未知不等于不支持。
- 所有在线资料于上述日期重新读取；官方文档是滚动文档，未给出的最低版本仍是 U。版本、配置、原生发现和管理器写入必须分开验收。详细探针见 [运行证据](issue76-native-discovery.md)。

## Native locations and configuration

下表来自官方资料与注明的本机探针；不是 Agent Manager 已实现的路径覆盖。

| Agent | Global 原生入口 | Project 原生入口及发现 | 配置覆盖 / 本机证据 |
|---|---|---|---|
| Codex | 官方当前文档：`~/.agents/skills/<id>/SKILL.md` | 从 CWD 到仓库根沿途的 `.agents/skills`；支持目录软链接 | 官方页面未将 `CODEX_HOME` 当作 `.agents` 根覆盖。其他配置/历史 Global 路径关系 U；本机 0.172.0 `skills/list` 同时发现项目 `.agents/skills` 和旧 `.codex/skills` 的 copy/link。不能由项目兼容推断 Global 兼容。[官方 Skills](https://learn.chatgpt.com/docs/build-skills#where-codex-loads-local-skills) |
| Claude Code | `~/.claude/skills/<id>/SKILL.md` | `.claude/skills`；CWD 向仓库根发现，嵌套目录和额外 `--add-dir` 有独立规则；目录软链接可发现 | `CLAUDE_CONFIG_DIR` 覆盖配置根；自定义根下 Skills 的具体运行发现本次 U。仅运行 `--version`，未调用模型。[Skills](https://code.claude.com/docs/en/skills#choose-where-skills-load)、[环境变量](https://code.claude.com/docs/en/env-vars) |
| Pi | 默认 `~/.pi/agent/skills`，也有 `~/.agents/skills` | `.pi/skills`；当前官方还支持 `.agents/skills` 沿父目录至仓库根；项目资源受 trust 状态影响 | `PI_CODING_AGENT_DIR` 改用户配置根；`skills` settings/`--skill` 可补充入口。安装版源码 `core/package-manager.js` 明确以 `isProjectTrusted()` 控制项目扫描。本机低层 `loadSkills` 只证明指定 agentDir 与 CWD `.pi/skills` 的 copy/link 可读，不等于完整 trust/session 验收。[Skills](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/skills.md)、[Settings](https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/settings.md) |
| Hermes (Nous Research) | 默认 `~/.hermes/skills`；profile/`HERMES_HOME` 对应各自 `skills` | 当前文档和本机源码已有仓库根 `.hermes/skills`、`.agents/skills`；须显式信任项目 | `skills.external_dirs` / `skills.create_dir`；项目开关 `project_discovery`、允许列表 `trusted_project_dirs`。来源优先级 project → profile → create_dir → external。本机 `skills list` 超时；最低支持版本及完整发现实测 U，不能把 Global 目录拼接当项目支持证明。[官方 Skills](https://hermes-agent.nousresearch.com/docs/user-guide/features/skills#project-local-skills) |

Hermes 身份已确定为 **NousResearch/hermes-agent**，不是任意同名工具。其项目发现实现可复核 [固定版本 `agent/skill_utils.py`](https://github.com/NousResearch/hermes-agent/blob/8c9fe964009096e46f44292d036c1e0ac33c3026/agent/skill_utils.py) 中 `PROJECT_SKILLS_SUBDIRS`、`find_project_root`、`get_project_skills_dirs`，以及 [`tools/skills_tool.py`](https://github.com/NousResearch/hermes-agent/blob/8c9fe964009096e46f44292d036c1e0ac33c3026/tools/skills_tool.py) 的 `_skill_search_dirs`。信任、隔离扫描和同名优先级均不能由管理器静默绕过；Project/SubAgent 不是一个能力。Hermes SubAgent 适配仍为 N，原生格式评估不在本次 Skill 范围。

## Manager capability × Agent × scope matrix

本表和下一节环境矩阵组合使用：每个 Agent/scope 行的 C/S/T，再叠加对应环境的 R；不能将 macOS 测试提升为 WSL 通过。`V/P/A/R/U/J` 依次表示 **查看、预览、激活、移除、显式更新/Resync、Undo**。库导入与版本/来源是共享能力，见 Web 表。

| Agent | Scope / 当前代码目标 | C：CLI/领域核心 V/P/A/R/U/J | C：Web V/P/A/R/U/J | S / T 证据 | R：原生发现 |
|---|---|---|---|---|---|
| Claude Code | G `~/.claude/skills/<id>` | C/C/C/C/C/C | C/缺/缺/缺/C/C* | S1–S4；T1–T6（按具体测试范围） | U（仅版本） |
| Claude Code | P `<project>/.claude/skills/<id>` | C/C/C/C/C/C | C/C/C/C/C/C | 同上 | U |
| Codex | G `~/.codex/skills/<id>` | C/C/C/C/C/C | C/缺/缺/缺/C/C* | 同上；Global 原生目录兼容另验 | U |
| Codex | P `<project>/.codex/skills/<id>` | C/C/C/C/C/C | C/C/C/C/C/C | 同上 | R：0.172.0 copy/link 发现，非完整安装闭环 |
| Pi | G `~/.pi/agent/skills/<id>` | C/C/C/C/C/C | C/缺/缺/缺/C/C* | 同上；自定义配置根未映射 | R：指定 agentDir 的低层 loader，非 CLI/session |
| Pi | P `<project>/.pi/skills/<id>` | C/C/C/C/C/C | C/C/C/C/C/C | 同上；信任状态另验 | R：低层 loader copy/link，非完整 trust/session |
| Hermes | G 原生默认 `~/.hermes/skills` | 只读识别†/N/N/N/N/N | 只读识别†/N/N/N/N/N | 无注册 adapter/目标选项；无 Hermes 安装 T | U（CLI list 超时） |
| Hermes | P 原生仓库入口见上表 | 只读识别†/N/N/N/N/N | 只读识别†/N/N/N/N/N | 仅通用目录识别，托管生命周期仍 N；不代表原生不支持 | U |

G/P = Global/Project；Web 的“缺”为特定 UI/API 闭环缺口，不代表领域核心不支持。† Hermes 的 V 仅为通用只读目录识别：真实的 `.hermes/skills` 可进入 [`unsupportedInventory`](../../internal/adapter/inventory.go)；项目 CLI 的 [`unsupportedProjectSkills`](../../internal/lifecycle/service.go) 还可枚举条目。它不是 Hermes 专用 Global 浏览、托管生命周期或原生发现证据；其余五项仍为 N。

`C/C*` 的 Global Undo 已有 **Resync、reference migration 的各自 scope 入口**，不能概括为普通 Global 安装/移除均有通用 Web Undo。Web Resync Undo 要求该 scope 最新操作仍为该次 Skill Resync，并验证后态；引用迁移也使用相应 scope journal 和自己的 Undo 校验。**upstream update/Undo 另用专用 `~/.agent-manager/journal/upstream-skills.json`**（[`newUpstreamJournal`](../../internal/webconsole/upstream_journal.go)），不属于 Resync/引用迁移的 scope Undo。各入口均须验证自己的 journal、路径边界及当前状态，不能覆盖新所有者。

**实现索引（固定于 baseline）：**

- **C1** [`internal/adapter/adapter.go`](../../internal/adapter/adapter.go)：`supported` 仅 Claude Code/Codex/Pi；`ProjectSkillPath`、`GlobalSkillPath` 硬编码目录；未消费 Agent 自定义 root/profile/settings。`Detect` 只证明目录存在，不证明二进制、版本或原生加载。
- **C2** [`internal/installation/service.go`](../../internal/installation/service.go)：`Request.Global`、`Versions`、preview ID/会话/到期、状态指纹与 apply；[`internal/cli/install.go`](../../internal/cli/install.go) / [`internal/lifecycle/service.go`](../../internal/lifecycle/service.go)：Global/Project 安装、精确版本、list/remove/Undo。
- **C3** [`internal/config/config.go`](../../internal/config/config.go)、[`internal/adapter/materialization.go`](../../internal/adapter/materialization.go)、[`internal/lifecycle/resync.go`](../../internal/lifecycle/resync.go)：现有三模式、受保护复制、作用域 Resync、版本绑定及日志。Resync 纳入经验证的托管激活，包括无历史 journal 但指向当前库有效版本的绝对链接；副本依赖匹配的 journal 归属和指纹。确认转换后写 scope journal；Web Undo 另要求该 scope 最新操作仍为该次 Resync（[`handleResyncUndoPreview`](../../internal/webconsole/sync_api.go)）。
- **C4** [`internal/skillsync`](../../internal/skillsync)：来源扫描、本地导入、版本归组、reference migration、上游更新与恢复。来源扫描包括中性 `.agents` 位置，不等于安装适配器能写这些路径。
- **C5** [`internal/webui/server.go`](../../internal/webui/server.go)：`previewRequest` 只有 `skillIds`、`targets`、`replaceConflicts`；构造 `installation.Request` 时不传 Global/Versions。`replaceConflicts: true` 会显式设置 `ConflictReplace + Force`，确认计划后可替换未管理文件；现有 [`installation_api_test.go`](../../internal/webconsole/installation_api_test.go) 约 279–303 行验证该例外。默认拒绝与已存在的显式替换入口必须分开描述，不能把“默认不覆盖”写成全部入口都不覆盖。
- **C6** [`web/src/App.tsx`](../../web/src/App.tsx)：`existingSkillIDs` 聚合来源后按 ID 禁用整行（约 188、1396、1411 行）；SkillsPage 无安装版本/作用域选择。项目 remove/Undo 已有确认流程，Global 来源视图不是 Global 管理闭环。
- **C6 补充**：`groupWorkspaceSkillSources`（约 141–150 行）按 identifier/checksum 归组，`SkillSourceScope`（约 1331–1340 行）只要组内任一来源 `alreadyManaged` 就将整组标为 Managed。该组状态不代表其他目标也托管；IOG2-7 需逐目标展示归属/占用，不能用整组 Managed 禁用其他目标。适配路径本身不含 version（`adapter.go:176–185`），冲突应按规范化 `(targetPath, scope)` 判断，version 是该位置的绑定，不是另一个可共存占用键。
- **C7** [`internal/webconsole/read_api.go`](../../internal/webconsole/read_api.go)：`toRecommendationsDTO` **已有 Score 与证据字段**；主界面走 `/api/v1/projects/<id>/recommendations`。旧 `/api/recommend` DTO 不带 Score，但不能据此声称实际 Web 推荐普遍缺评分。Workspace 已聚合排序，SkillsPage 按 scope 展示；是否统一展示需复用现有聚合，仅按确认缺陷处理。
- **C8** [`internal/diagnostic/doctor.go`](../../internal/diagnostic/doctor.go)、[`internal/webconsole/diagnostic_repair.go`](../../internal/webconsole/diagnostic_repair.go)：项目 orphan/ambiguous/unmanaged、Git 提示、单 finding reconcile/gitignore 计划及拒绝陈旧状态。Doctor 约 56、67 行只枚举现存位置，非链接直接报 unmanaged；因此会漏掉已删除副本，也不能区分历史托管副本被修改与无可信记录的目录。[`RecordedMaterialization`](../../internal/operation/journal.go)（约 359 行）仅在当前对象匹配记录后态及目标指纹时返回归属，不能用其匹配失败替代历史诊断对照。历史证据可供只读诊断，不授予清理/Undo 权限；不能承诺已有完整 Global/copy 健康诊断。

**规范索引：**

| ID | OpenSpec | 已有约束与边界 |
|---|---|---|
| S1 | [`project-skill-installation`](../../openspec/specs/project-skill-installation/spec.md) | 三模式、默认 auto、scope Resync/Undo、批量原子性；不能回退默认或重新发明复制分发 |
| S2 | [`webui-skill-source-sync`](../../openspec/specs/webui-skill-source-sync/spec.md) | G/P 来源发现、显式导入、保留源、认证本地接口 |
| S3 | [`unify-skill-browse-and-install`](../../openspec/changes/unify-skill-browse-and-install/specs/project-skill-installation/spec.md) | 已有统一库选择和 Project 安装；新增 Global/版本入口在 IOG2-7 更新对应规范 |
| S4 | [`web-diagnostics-repair`](../../openspec/changes/web-diagnostics-repair/specs/web-diagnostic-repair/spec.md) | 只修复有证据且可恢复的 finding；其余人工指引 |
| S5 | [`track-skill-sources-and-updates`](../../openspec/changes/track-skill-sources-and-updates) | 来源、显式上游检查/更新/Undo；不自动访问网络 |

**测试索引：以下 Go 测试随 `go test ./...` 在本机通过，不是实际 Agent/WSL 发现测试。**

| ID | 现有文件 / 用例 | 证明范围 |
|---|---|---|
| T1 | [`adapter_test.go`](../../internal/adapter/adapter_test.go)：`TestSupportedProjectAndGlobalLocations`、`TestValidateGlobalResourcePlacementRejectsEscapesAndSymlinkParents` | 三 Agent G/P 生成路径及边界；不证明配置覆盖或原生发现 |
| T2 | 同文件：`TestPlaceFilesystemAutoFallsBackToCopyOnlyForLinkCapabilityFailure`、`TestPlaceFilesystemDoesNotFallbackForUnrelatedFailuresOrSymlinkOnly`、parent swap/late conflict 用例 | link/copy 分类、竞态与失败保留的夹具；不证明 Windows 权限行为 |
| T3 | [`lifecycle/service_test.go`](../../internal/lifecycle/service_test.go)：`TestCopyOnlyActivationCopiesGlobalAndProjectSkillsWithoutChangingSources`、`TestResyncAppliesOnlyJournalOwnedPlacementsAsOneUndoableScopeOperation`、`TestResyncPreservesDifferentVersionsPerEntryAndUndoRestoresEachBinding` | Codex 夹具覆盖两 scope 的 copy、remove/Undo、Resync 与版本前态，不是四 Agent 全排列 |
| T4 | [`cli/install_test.go`](../../internal/cli/install_test.go)：`TestGlobalInstallSelectsVersionAndSupportsSafeRemoval`、`TestUndoGlobalDoesNotUndoProjectOperationRootedAtHome`；[`installation/service_test.go`](../../internal/installation/service_test.go) 的历史版本与陈旧 Global 计划 | 三目标 Global CLI、scope 隔离；领域版本选择与陈旧保护 |
| T5 | [`webconsole/installation_api_test.go`](../../internal/webconsole/installation_api_test.go)、[`sync_api_test.go`](../../internal/webconsole/sync_api_test.go)：session/origin、copy-only、Global/Project Resync 和 Undo | API 集成测试；普通 Global 安装参数缺口仍在 |
| T6 | [`diagnostic/doctor_test.go`](../../internal/diagnostic/doctor_test.go)、[`webconsole/diagnostic_api_test.go`](../../internal/webconsole/diagnostic_api_test.go)、[`skillsync/service_test.go`](../../internal/skillsync/service_test.go) | 未管理/歧义链接保留、陈旧修复拒绝、导入源保留与失败回滚 |
| T7 | [`web/src/App.test.tsx`](../../web/src/App.test.tsx) 等 | 本机 49 项：46 pass / **3 fail**，详见运行证据。不能把“有测试”写成 Web 全绿 |

## Environment × scope overlay

下表每个单元格覆盖上表全部六项管理能力；实际原生 R 只对明确列出的动作成立。Windows 路径中的 `~` 必须在 **Agent 进程所在系统** 解析，不是浏览器或管理器字符串替换。

| Agent (G + P) | macOS 本机 | WSL 内 Linux Agent | Windows 原生 Agent | 跨 Windows/WSL |
|---|---|---|---|---|
| Codex | 管理器 T；P 发现 R；G 原生 U | C/S/T 可作参考；G/P 的实际 V/P/A/R/U/J + 发现均 U | 上游有原生 Windows 支持；本项目全流程 U | N：管理器无跨端适配/权限契约；实验行为 U |
| Claude Code | 管理器 T；发现 U | 上游文档支持 WSL；本项目 G/P 全流程 U | 上游文档支持原生；本项目全流程 U | 同上 |
| Pi | 管理器 T；有限 loader R | 本项目 G/P 全流程 U | 本项目全流程 U（未据 macOS/npm 包推断支持） | 同上 |
| Hermes | 无管理器 adapter（N）；版本/源码已确认，list 超时 | 原生上游有 WSL 方案；本项目 G/P 管理 N，未来集成实测 U | 当前上游也有原生方案，不能沿用“只支持 WSL”旧结论；本项目管理 N、实测 U | 同上；不能据路径可读承诺写入/更新/Undo |

官方环境来源：[Codex Windows](https://learn.chatgpt.com/docs/windows/windows-sandbox)、[Claude Code setup](https://code.claude.com/docs/en/setup#set-up-on-windows)、[Hermes platform support](https://hermes-agent.nousresearch.com/docs/getting-started/platform-support)。上游平台支持不等于 Agent Manager 集成通过。

- **WSL Linux / Linux 文件系统**：G 为 Linux 用户 home 下的上述目录，P 为 Linux 项目绝对路径；`auto`/link/copy 的代码存在，仍须分别验证目标权限、链接解析、更新、journal/Undo。不能用 macOS 测试替代。
- **WSL Linux / `/mnt/c` 等 Windows 挂载盘**：单独记录挂载参数、case 行为及权限；并非 Linux home 的等价环境。copy-only 能避免链接能力问题，但不能解决目标不可写、已有冲突或所有权问题。
- **Windows 原生**：G 的 home 取 Windows 进程用户配置，P 是 Windows 规范路径；原生 Windows symlink privilege、ACL 和文件替换必须实测。代码有 `link_capability_windows.go` 与 Windows publication 实现，不能由“可交叉构建”宣称运行通过。
- **跨端**：`C:\…` / `/mnt/c/…` / `\\wsl.localhost\<distro>\…` 只是命名空间入口。管理器目前无将两端身份、权限、所有权及 journal 原子性统一的实现；不自动转换、不承诺混用 journal。Linux 绝对软链接也不能据字符串映射推断被 Windows Agent 正确解析。[Microsoft 文件系统说明](https://learn.microsoft.com/en-us/windows/wsl/filesystems)

`auto` 仅在**建链阶段**被分类为 `ErrLinkUnavailable` 时回退复制；[`link_capability_unix.go:13–15`](../../internal/adapter/link_capability_unix.go) 包含该阶段的 `os.ErrPermission`、`EPERM`、`EACCES`、`ENOSYS`、`ENOTSUP`/`EOPNOTSUPP`，[`link_capability_windows.go:13–15`](../../internal/adapter/link_capability_windows.go) 包含 `os.ErrPermission`、`ERROR_PRIVILEGE_NOT_HELD`、`ERROR_NOT_SUPPORTED`。它不代表绕过权限：目录创建/校验不可写、冲突、源变更、发布等其他阶段失败不静默回退。不能笼统写成“权限错误都回退”或“权限错误绝不回退”。IOG2-8 须分别验收建链能力错误与其他阶段失败；改变分类规则需要独立行为决策与测试。

## Web lifecycle and #76 acceptance mapping

| #76 原始 AC / 期望 | 已有能力 | 确认缺口 / 待决 | 后续责任 |
|---|---|---|---|
| AC1 现状、规范、独立交付 | 本审计 C/S/T/R 分层；现有 copy/Resync 保留 | 审查并合入本 PR；不表示其余 AC 满足 | IOG2-6 |
| AC2 WSL 四 Agent G/P 查看→预览→激活 | 三 adapter 的领域核心；官方原生入口已核查 | Hermes adapter N；四 Agent 实机 WSL 全部 U；自定义根映射及跨端支持另定 | IOG2-8；父单提供机器 |
| AC3 本地导入→版本/目标/scope→受保护激活→Web/文件一致 | source inventory、导入/归组/保留源、版本库、CLI G/P+version、Web Project 安装 | Web 普通安装缺 G/P 与版本参数/控件，目标相关禁用逻辑不完整，Global 移除及对应 Undo 入口缺；版本/来源/管理态展示应补齐而非重建库 | IOG2-7 |
| AC4 未管理/同名/坏链接/权限提示，撤销或说明 | guarded preview、journal、默认拒绝冲突、指纹、回滚、scope Undo、歧义链接保留；但旧 Web Project 安装的 `replaceConflicts` → `ConflictReplace + Force` 在确认后允许显式替换未管理文件（C5） | IOG2-7/8 新默认路径不得自动继承强制覆盖；新 Global/Hermes 入口是否开放既有替换语义，须维护者明确兼容边界并更新规范，未批准前拒绝且保留目标。既有显式入口也不得被此文档静默移除或扩大。Doctor 对 Global/copy 健康状态未完整覆盖；真实权限/跨端 U | IOG2-7/8/9 |
| AC5 推荐有依据且绑定项目 | `recommend`、versioned API Score/MatchingEvidence、Workspace 聚合排序、SkillsPage 按 scope 显示 | **没有证据要求新评分系统**；旧 API 与版本化 API 需区分；若统一 SkillsPage 展示，先复用聚合并定义具体排序缺陷测试。项目切换失效另由 #74 处理 | IOG2-7（仅确认缺口）；IOG2-5 |
| AC6 领域/适配器/失败/Web 测试与真实结果 | Go 全量通过；Web 构建通过；既有失败测试已记录 | 3 项 Web baseline failure；四 Agent 的 WSL/原生完整生命周期 U；夹具不能替代实机 | IOG2-7/8/9 |
| 来源与管理状态 | versioned repo metadata、catalog source、upstream/source 页面显示 Unknown source、reference migration/recovery | SkillsPage 仍把无 source 显示为 `Local library`；不能以此推断具体来源或可信。管理状态需区分 journal-owned、unmanaged、unknown、modified | IOG2-7/9 |
| 诊断和清理 | Doctor、单项 reconcile/gitignore、scope Resync/recovery 已有 | 不新增第二个 Doctor；补 G/P、copy 修改基线、缺失目标诊断及可恢复的具体清理计划；无 usage 数据不能推断 unused | IOG2-9 |

## Follow-up scope corrections and decisions

| 执行单 | 审核结论 / 可直接实施的边界 | 验收补充 |
|---|---|---|
| **IOG2-7 Web** | 复用 installation.Request 的 Global/Versions 和 scope journal；补 UI/API，按规范化 `(targetPath, scope)` 判断占用，version 作为位置绑定：同版本幂等，异版本走受保护切换预览；逐目标展示管理状态，不能以归组 Managed 代替各位置归属。已有导入、source sync、Resync、migration/upstream Undo 不重做 | 为未装的第二目标仍可预览；准确历史版本路径；Global 普通移除/Undo；未知来源显示；先记录/处理 T7 现有失败。普通及强制请求均覆盖未管理文件、目录、坏链接：新入口未批准强制替换时拒绝并保留；既有获准显式替换路径验证精确预览、确认、备份/恢复及陈旧替换拒绝。完整扫描失败仍须禁用不安全写入 |
| **IOG2-8 Hermes/WSL** | 身份已明确，**不能一律把 Hermes Project 标 unsupported**。按固定版本能力/信任条件支持，未达版本或缺证据时报告 unsupported/unverified 原因。保留 Global 与 Project 能力分离、SubAgent unsupported | adapter/CLI/Web/sources 共用显式选定的 root/profile，预览→确认→Undo 绑定不漂移；覆盖两个项目目录的同名优先级及可信/未信任发现差异。普通与强制请求覆盖未管理文件、目录、坏链接；默认保留，未批准的强制入口拒绝，兼容例外按 AC4 验收。Codex 不自动迁移/双写；安装不自动信任项目 |
| **IOG2-9 诊断** | 复用 Doctor 与 recovery；从各 scope 最新有效目标记录做只读对照，不只枚举现存路径或依赖 `RecordedMaterialization` 当前匹配；历史证据不等于当前可操作归属 | 覆盖健康、已删除、内容修改、对象被替换、缺可信基线副本；后续已正常移除/撤销/覆盖的旧记录不得误报缺失。无可信 baseline 仅报 unknown；清理/Undo 必须再次校验当前目标、scope、归属与可恢复性，拒绝未管理/歧义/陈旧目标；不能代替 #8 实测 |

选择比较：

| 方案 | 优点 | 缺点 / 适用 / 风险缓解 |
|---|---|---|
| **保留三模式、先修事实文档（推荐，当前交付）** | 兼容既有用户与 journal；只补确认缺口 | 路径/平台仍有未知；通过版本化矩阵和真实 WSL 验收约束承诺 |
| 改回 symlink-only 或重做复制分发 | 可以另定更窄行为 | 破坏现有默认/Resync/复制归属；只适合另有明确产品决策与迁移回滚的任务，本单未授权 |
| 等所有平台实测后才做文档 | 可一次收齐运行证据 | 无 WSL 会拖住独立 Web 缺口；不采用。文档现在交付，缺失实测明确保持 U |

后续决策：支持哪些最小 Agent 版本；自定义 Global root/profile 是否进入首期；是否及如何改变 Codex 默认写入目录；是否承诺 `/mnt/c` 和任一跨端组合。**待人类确认：手工创建但指向配置库内有效版本的绝对链接是否保留 Resync 资格。** 按现有 [ADR 0001](../adr/0001-project-state-is-derived-from-links.md) 和实现，这类链接可直接识别为 managed 并纳入 Resync，不以创建者或历史 journal 区分；本审计如实记录现状，不改变其资格。默认不扩入 Global↔Project 原子移动、复杂发布者信任评级、AI 推荐、在线市场或新同步服务。

```mermaid
flowchart LR
  Audit[IOG2-6 证据矩阵与文档] --> Review[人工审查与必要规范合入]
  Review --> Web[IOG2-7 Web 生命周期缺口]
  Review --> Platform[IOG2-8 Hermes 与 WSL]
  Review --> Doctor[IOG2-9 诊断与清理缺口]
  Machine[父单提供 Windows/WSL 实机] --> Platform
  Platform --> Evidence[逐 Agent 逐作用域运行记录]
```

该图表示技术前置，不替代父单的排期批准；本审计不启动兄弟任务。CRITICAL 安全验收门禁仍为：拒绝未授权路径/链接逃逸、未经明确授权的未管理内容覆盖与陈旧计划；既有显式替换例外及新入口的兼容决策按 AC4 单独验收，新增诊断/适配不得削弱原有受保护操作。本次未据缺失实测断言已发现此类漏洞。

## Required real-environment record

父单需安排可用的 Windows + WSL2 机器、发行版及四 Agent；不需要向 issue 粘贴凭据。每个 Agent × G/P × 环境（WSL Linux 文件系统、需要支持时 `/mnt/c`、Windows 原生、任何另行批准跨端）至少记录：

1. OS build、WSL/发行版、Agent `--version`、管理器 commit、实际配置根/profile、CWD、挂载/权限条件；不记录 token/私有 Skill 内容。
2. 使用无脚本的本地 fixture，显式预览/确认导入并选版本；选择 target/scope，保存精确预览目标。
3. 分别验证 `auto`、`symlink-only`、`copy-only`：实际 method、原生 skill listing/发现（不要求执行 Skill）、Web/CLI 与文件一致。
4. 原生不支持/信任未授权必须明确显示；不能因文件写入成功标 native passed。配置覆盖不得写回默认目录充数。
5. 已装到第二目标/另一 scope、同名未管理项、坏链接、不可写目录、preview 后目标替换、批量中途失败：保存错误及实际保留状态。
6. 显式选另一版本或 Resync，移除并 Undo；校验版本、内容/link、scope journal 精确前态。修改托管副本后必须拒绝危险撤销；无法支持时说明原因。

此记录缺失不阻塞 **IOG2-6 文档** 供人工审查，但阻塞 IOG2-8 对“真实 WSL 验收完成”的声明，也阻塞 #76 整体关闭。后续实现可以先交付离线证据，运行缺项仍需如实报告。
