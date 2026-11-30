# File-first Project Memory：现状、兼容设计与交付切片

IOG2-10 / [#75](https://github.com/AllenMuu/agent-manager/issues/75)，核查日期：2026-11-29。
评审补订：2026-11-30；补齐前次两个 P1 与三个 P2，以及切片 B 的候选根初始化与稳定重放契约，不表示新增能力已落地。
基线：`980d2022dcae42bc179bc7aadc2f2b89d37ffc5d`（PR #72）。
本文是待人工审定的设计，不表示下述接口、文件格式或迁移已经实现。

## 1. 背景与目标

[#49](https://github.com/AllenMuu/agent-manager/issues/49) 将产品收敛为项目感知 Skill 与共享 Project Memory；
[#7](https://github.com/AllenMuu/agent-manager/issues/7) 保留项目归属、来源、版本、验证和信任约束。
[#23](https://github.com/AllenMuu/agent-manager/issues/23) 已由 PR #50/#51 提供 Codex/Pi Gateway 共享记忆证据；
[#56](https://github.com/AllenMuu/agent-manager/issues/56) 由 PR #59 提供本地证据→派生记忆→提案流水线。
较新的 [#69](https://github.com/AllenMuu/agent-manager/issues/69) 要求 Markdown+Git 权威文件、V1 Project Resolver，V2 Hook、V3 可重建索引。
#75 要先解决这些设计与现存代码的关系，不能把路线图当成未实现清单全部重做。

本设计推荐保留 Gateway、稳定 opaque ID、版本/来源和显式确认语义，先交付统一身份解析，再逐项目显式迁移到 Markdown。
本 PR 只增加文档和 OpenSpec 提案，不改变存储、权限、Agent 配置、全局文件、CLI 或依赖。
不执行 Hook、自动提取、网络同步、自动提交 Git、Skill 生成/安装或通用运行控制面。

证据等级：**C**=基线代码；**S**=现存规范；**O**=可重复离线测试（本次执行见 PR 验证记录）；
**H**=仓库保存的历史真实运行报告；**L**=本次真实 Agent 业务运行；**U**=缺失/未知。
找到测试不等于已执行，版本探测不等于 L。本文没有新的 L；H 的私有原始日志未在本次获取或复验。

## 2. 当前实现与 OpenSpec 对照

| 证据组 | 代码与规范 | 已有测试/运行证据 | 结论与边界 |
|---|---|---|---|
| E1 身份 | `internal/memory/project_registry.go`：`ProjectIdentity{ID, Directory}`、`Lookup`、`PreviewRegister`、`PreviewRelocate`、`CommitMapping`；`internal/cli/memory_gateway.go`；`memory-gateway-and-cli` 的 Stable project identity | `gateway_local_test.go`：`TestProjectIdentityIsDistinctAndRelocationIsExplicit`、`TestProjectMappingConfirmationBindsDisplayedDirectoryIdentity`、`TestProjectRegistryRecognizesRealCaseInsensitiveDirectoryAlias`；CLI `TestMovedRegisteredProjectCannotAcquireIdentityThroughSymlinkSubstitution` | C/S/O：精确真实目录匹配、同名不同 ID、显式重定位、预览绑定目录身份。每 ID 一个目录；不是目标文件最长匹配，也不支持多 worktree roots。 |
| E2 权限/Gateway | `internal/memory/gateway.go`：`Access`、`authorize`、`Mutation`、`Preview`；`gateway_search.go`；`memory-gateway-and-cli`、`scoped-memory-contracts` | `TestWrongOwnerIsRejectedBeforeAnyProviderAccess`、`TestOwnedMutationPreviewRequiresExactConfirmation`、`TestSearchSelectsBoundedAttributedCurrentRecordsDeterministically` | C/S/O：exact owner 授权、显式确认、有界归属检索。owner 标签不是身份认证。CLI 的操作员显式 `--project` 与服务器启动时可信 access 配置是不同信任入口，不能由 Resolver 自动扩大。 |
| E3 canonical | `internal/memory/structured.go`、`structured_store*.go`；`structured-local-memory-store` | `TestStructuredStoreCompetingProcesses`、`TestStructuredStoreLifecycleVersionsAndRetries`、`TestStructuredStoreSupersedeForgetHistory`、`TestStructuredStoreNoImplicitConversion` | C/S/O：JSON `memory.json` 保存 canonical record/历史/receipt，文件锁和原子替换。`Record` 有 Source/Evidence/State/Layer，**没有 canonical trustLevel/verificationStatus 字段**；不能用 Layer 或已确认写入代替事实验证。 |
| E4 流水线 | `internal/memorypipeline/store.go`、`store_data.go`、`evidence.go`、`extract.go`、`proposal.go`、`native_session.go`；活跃 `add-local-memory-experience-pipeline` | `TestExtractionIsDeterministicAndOmitsAbsentEvidence`、`TestConcurrentConsolidationDeduplicatesAndPreservesEveryEvidenceLink`、`TestUnknownGatewayOutcomeIsReconciledWithoutReplay`、`TestVerticalSliceFromRunEvidenceToReviewedCanonicalMemory` | C/S/O：显式 init 后创建 `.agent-manager/memory.db`（schema 3、SQLite/FTS5），保存 evidence、derived、proposal、审核/使用状态。**这些不是全可重建索引**。接受提案仍通过 Gateway 写 canonical。 |
| E5 检索/入口 | `memorypipeline/resolver.go`：`Initial`/`CanonicalSearch`/`DerivedSearch`/`Evidence`；CLI `pipelineProject`；`memoryintegration/access.go`/`server.go`；`cross-agent-shared-memory` | `TestResolverChecksExactProjectBeforeEveryProvider`、`TestResolverStartsWithSummaryAndCanonicalThenOpensDerivedEvidenceOnDemand`、`TestMemoryPipelineImportsAndReopensExplicitCodexAndPiEvidence`、`TestMCPStartupOwnerCannotBeBroadenedByGatewayOrClientClaims` | C/S/O：流水线 Resolver 是分层检索器，接收现成 Project ID；原生会话导入按记录的 CWD 匹配，不是 touched_files 归属。MCP access 只接受 codex/pi、固定一个 PROJECT owner。 |
| E6 跨 Agent | `docs/shared-memory-mcp.md`、`docs/research/issue23-memory-delivery-matrix.md`；`scripts/memory-two-agent-demo.py`；PR #50/#51 | H：2026-10-14 报告 Codex 0.157.1、Pi 0.85.1、pi-mcp-adapter 5.3.0、Mem0 2.2.1（`94c3fe9f238f3dbf29c9ce98643bd71eb13077cd`）：创建、Pi 读取/替换、双方 v2 召回/v1 检查、foreign owner 拒绝 | 历史 Mem0 真实验收有报告；私有日志未重取。弱写无 CAS/receipt/原子 supersede，retained history 有上限。不是 Markdown 或 Claude/Hermes 验收，也不是本次 L。 |
| E7 平台 | `structured_store_persistence_other.go`、`structured_store_lock_other.go`；native-session provider | C/S/O：非 Unix structured-local/registry 返回 unsupported；Darwin/Linux 有实现；没有 Windows/WSL alias 协议 | Windows 原生后端当前不支持；WSL 内 Linux 与 Windows 跨 WSL 是不同环境，均无本次实机证据。路径转换不能证明权限/锁可靠性。 |

### #69 V1 逐项映射（含补充验收）

| #69 要求 | 已有证据 | 尚缺/后续切片 | 验证等级 |
|---|---|---|---|
| `init` 工作区与 working/inbox/memory 分离 | E4 的 pipeline init 显式且普通读不初始化 | `.agent-memory/` 独立布局及 file-first init；切片 B/C，不能复用 init 名称隐式迁移旧 DB | C/S/O；目标 U |
| 手动 `capture`、每 runtime 独立 candidate | E4 evidence import、deterministic derived/proposal | 文件 candidate、唯一名字、内容绑定幂等键、手动采集；B | C/S/O；目标 U |
| `consolidate` 单写入者/原子发布 | E3 JSON 原子事务，E4 SQLite serialized writeTx | 跨进程共享项目锁、Markdown 发布事务；C | C/S/O；Markdown U |
| 重放去重、相同事实合来源 | E4 stable evidence/proposal ID、Consolidate | 文件 candidate receipt、显式 fact key、冲突条目；B/C | C/S/O；目标 U |
| 矛盾保留双方来源、不静默覆盖 | E3 expectedVersion/supersession；E4 明确 supersedes | 人工解决候选冲突；不能按最新时间推断事实胜出；C | C/S/O；完整流程 U |
| 只有 Manager 改长期，Agent/Hook 只候选 | E2 Gateway 受确认写；E4 不自动接受 | file-first 唯一发布路径/实际权限边界；B/C | C/S/O；硬隔离 U |
| Markdown 长期权威、Git diff、无 V1 DB 要求 | E3 JSON canonical；E4 SQLite derived；E6 optional Mem0 | 三者都不是 file-first。显式逐项目迁移、Git 可审查文件，保留旧读；C | 现状 C/S/O/H；目标 U |
| 每条长期记录追到 candidate/source | E3 Source/Evidence、E4 proposal/evidence 链 | 文件 envelope 显式 trust/verification/候选与审核决策；B/C | C/S/O；完整字段 U |
| `search` 文本、归属/来源、有界按需读取 | E2 bounded canonical search，E5 分层检索 | Markdown 线性文本搜索，统一 Resolver；A/C | C/S/O；目标 U |
| Codex/Claude/Hermes 同读、各提交候选 | E5 MCP 仅 Codex/Pi；E6 历史跨 Agent | Claude/Hermes delivery + 全局发现 + 文件候选；D | Codex/Pi H；目标 U |
| 并发 candidate 不覆盖、项目锁归并 | E3/E4 并发事务测试 | 共享 memoryRoot、同锁、多进程及 crash 测试；B/C | O；文件并发 U |
| Codex 决策→新 Claude 复述/出处→Hermes 读 | E6 的 Codex/Pi+Mem0 是相关先例 | 真实原生业务会话、固定版本、相同 record/hash；D | 目标 U，不能用夹具替代 |
| `/work` 启动、实际 admin 文件→稳定 ID；直接/父目录召回 | E1 精确目录；E5 CWD 约束 | 同一目标路径解析器供 capture/recall，未知时不归父项目；A/D | 当前有限 C/O；目标 U |
| monorepo admin/gateway、多项目不污染 | E1 一根一个 ID | 按路径组件最长匹配，跨项目分开授权；A | U |
| 重定位、重新 clone、worktree 不复制记忆 | E1 显式 relocate 保 ID | 多 root、确认 alias、一个已批准 memoryRoot；A | relocate C/S/O；其余 U |
| 同名仓库、冲突 ID/歧义拒绝 | E1 opaque ID 不依赖 basename | YAML 声明校验、重叠等长 roots 拒绝；A | 部分 C/S/O；扩展 U |
| Windows/WSL 同 ID 且权限/来源正确 | E7 当前平台边界 | 命名空间 alias + 目标端验证；A 的离线拒绝契约，真实平台由 D 验收 | Windows backend unsupported；跨环境 U |
| 父 CWD 无指令文件也可发现 | E5 只有显式 integration-config 输出 | 各 runtime 可发现全局指针/adapter，保留用户内容；D | 官方入口依据见第 7 节；项目能力 U |

## 3. 方案比较与推荐

| 方案 | 优点 | 缺点/适用场景 | 风险与缓解 |
|---|---|---|---|
| **A：Markdown 权威 + 现有 Gateway 兼容层（推荐）** | 满足 #69 file-first；复用 owner/确认/检索/lineage；新项目无 DB/网络要求 | 要实现 provider 和文件事务/迁移；适合本项目最新目标 | 双权威、历史丢失、跨工作树锁；每项目仅一 active provider、先冻结备份再校验切换、同一 memoryRoot/锁 |
| B：现有 JSON canonical + SQLite pipeline 增量，Markdown 仅导出 | 迁移少，已有测试最多；适合明确继续当前后端的用户 | 不满足 #69 Markdown 权威及独立 V1 无 DB 目标；不能宣称交付 #69 | 导出误当真源；明确只读派生视图、维持旧后端，作为用户未选择迁移时的兼容模式 |
| C：JSON/SQLite/Markdown 双写同步 | 可渐进试用及对照 | 多权威、跨格式原子提交困难；仅适合一次性只读影子校验 | 部分提交/循环同步风险高；拒绝长期双写，只允许 staging 输出对照，绝不响应生产写 |

推荐 A 是本设计判断，仍由 Draft PR 人工验收；不把推荐写成已执行的配置变更。
保留 B 的原有用户行为直到逐项目选择迁移。已有 Mem0 配置继续显式 opt-in，不自动切换或启动网络。
复用 `internal/memory` 的 PROJECT、KnowledgeType、ID/version/state/supersedes 语义；不建立第二套分类/owner 体系。
文件目录 decisions/architecture/lessons 是展示分组，不替代已有 Type。

```mermaid
flowchart TD
  E[可信启动入口与 exact access] --> R[统一 Project Resolver]
  P[目标路径与项目声明: 不可信线索] --> R
  T[操作员管理的现有 Registry 扩展] --> R
  R --> A[解析 ID 后再次检查读写授权]
  A --> C[手动 capture: 独立未信任 inbox]
  C --> M[Manager: 预览与明确批准]
  M --> G[现有 Memory Gateway]
  A --> G
  G --> B{每项目唯一 active backend}
  B --> F[Markdown canonical: 后续显式切换]
  B --> O[原 JSON 或已配置 Mem0: 保留兼容]
  L[旧 SQLite evidence/derived/proposal] --> M
  F --> V[可重建 index/摘要; V3 可选 FTS]
```

## 4. V1 Project Resolver：可实现契约

### 4.1 输入、输出与 registry 演进

新增身份解析器与现有 `memorypipeline.Resolver` 区分命名，例如 `memory.ProjectResolver`，不另建身份数据库。
输入：可信 delivery 传入的 read/capture/consolidate intent、不可由模型扩大的 access、可选显式 project ID、
实际目标绝对路径列表、runtime/host namespace、仅用于后备的 CWD、registry revision。
输出：`resolved | unresolved | ambiguous | conflict | denied | unsupported | stale`；仅授权成功结果返回稳定 Project ID、匹配 root、
旧 pipeline 数据根、证据归属路径、依据及 registry revision；无授权结果不返回其他项目名称、ID、路径、root 状态或记忆。
只返回解析结果，不创建/搬迁项目。内部完整边界快照不能作为客户端可枚举的 registry 列表。

沿用配置路径旁 `<config>.projects.json`（或显式 registry 路径）。提议 v2 为 versioned envelope：
每项目保留既有 `id`，扩充 `roots[]`（namespace、canonical directory、登记时验证的目录身份、可选 Git/module 提示），
`memoryRoot`（操作员确认的唯一 file-first 存储位置；是否启用 canonical 另由 provider 绑定决定）、可选 `pipelineRoot`（旧工作流数据库所在的项目目录）和 revision。
roots 是归属映射，**不授予访问权**；匹配 alias 不能改变任一数据根。
旧 `[]ProjectIdentity` 仍可按 v1 只读打开；显式 registry 升级预览/备份/确认后，转换为单 root 项目，ID 不变。
不能让旧二进制读取新格式后覆写成 v1；旧客户端读取 v2 时须报告 unsupported schema，
但旧进程/旧配置可能完全绕过该 registry，因此不能把 schema 拒绝当作旧 writer 停写证明（见第 6 节）。
回滚需冻结写入并按 owner 恢复绑定，不得整份覆盖共享 registry/config。
单 root 原 CLI 参数兼容；新 `resolve`/alias 管理命令名称为提议，不声称已有。

切片 A 建议采用以下最小 schema（示例 opaque ID 使用现有合法 token；不从路径生成 ID）：

```json
{
  "schemaVersion": 2,
  "revision": 1,
  "projects": [{
    "id": "project-admin-example",
    "roots": [
      {"namespace": "host-a:posix", "directory": "/work/obsidian/admin"},
      {"namespace": "host-a:posix", "directory": "/work/admin-worktree"}
    ],
    "memoryRoot": {"namespace": "host-a:posix", "directory": "/work/obsidian/admin/.agent-memory"},
    "pipelineRoot": {"namespace": "host-a:posix", "directory": "/work/obsidian/admin"}
  }]
}
```

`memoryRoot` 在 A 可缺省：仅表示尚未选定 file-first 位置，不能在 resolve 时创建。
B 通过显式 inbox-only 初始化确认并绑定该位置（见 5.1），只启用候选存储；C 另行确认 Markdown 权威初始化/迁移。
此区分不增加 A 的初始化职责，也不要求 A 实现 B 的状态文件或候选命令。
namespace 由可信宿主绑定，不能采用请求参数中自称的 host/distro；A 先支持本机已有后端，跨端只返回 unsupported。
重复 ID、同 namespace 同目录归不同 ID、相同真实目录的冲突映射与非法路径使 registry 打开失败。
嵌套项目 roots 合法；缺失/被替换 root 保留为 stale **阻断边界**供修复，不能获得 resolved，
也不能从匹配集合消失而让目标回退到父项目。只有受信操作员显式预览/确认修复或删除边界才改变归属。
文件 identity token 不跨机器复用：本地登记时捕获并在预览确认/每次访问重验，不能只持久化 inode 当永久身份。
可选 Git/module 提示暂不进入最小 schema，A 不自动学习 alias。建议命令 `memory project resolve --target <path>`
（可重复 target）为只读；`alias add/remove` 和 registry upgrade 复用现有 preview/confirm 模式，并绑定 revision。
旧 `Lookup` 精确目录语义保留作兼容包装；生产入口接入范围见 4.4，不能只在新增 resolve 子命令用新算法。

可选 `.agent-manager/project.yaml` 仅接受有界 schema（例如 `schema_version: 1`、`project_id`、可选相对 module 提示）。
ID 必须通过现有 token 校验；拒绝未知字段、重复 key、YAML tag、绝对/越界 module、symlink 声明与过量数据。
声明与本地 registry 已确认项目和 root/module 对应才生效。未知 ID、伪造声明或冲突不得注册/授权/覆盖记忆位置。
若选择声明中的已有 ID，但当前 root 未登记，返回 unresolved 并提出明确 alias 登记预览，不自动绑定。

### 4.2 确定性算法（capture/recall/consolidate/search 共用）

1. 从可信边界取得独立权限和同一 revision 的**完整注册边界**（含无权、失效的嵌套 roots）。可信 Resolver 先判归属，
   不按调用者权限预过滤边界；客户端既不能枚举该快照，也不能用声明增补它。解析后再授权，Gateway 在 provider 访问前仍独立做 exact owner 校验。
2. 真实目标路径优先于 CWD/任务文本。相对路径按明确 workspace 基准解开，拒绝 NUL、非法编码、无基准相对路径。
   使用目标系统的 volume/路径组件与大小写语义，不能通用 lowercase 或 `strings.HasPrefix`。
   现有路径需 canonicalize 并检查祖先/末端身份；拟创建文件只能解析到真实可验证的父目录，保留最终 basename，
   写入前重检，不能靠 lexical clean 把 symlink 逃逸变成许可。无法验证时保留原路径经过的登记边界，
   交由下一步判定阻断和授权后返回失败，不先暴露 root 状态或尝试父项目；确实无登记边界才返回 unresolved/unsupported。
3. 在**同 namespace 完整边界**中按组件包含关系匹配每个目标，取最深 root。
   `/repo/admin` 不匹配 `/repo/administrator`；子项目 root 胜过已登记父项目。
   同时检查输入路径经过的登记边界与 canonical 目标：若子 root 缺失、替换或 symlink 使目标转向父/其他项目，
   保留该阻断边界并停止，不能先 realpath 后抹去失效子 root。无法验证归属也不能尝试较浅 root。
   同深度两个不同 ID/不一致声明或 alias 指向不一致对象时拒绝歧义，不能按排序挑一个。
   然后检查所选 owner 对应 intent 的 exact 权限；无权统一返回不含子项目元数据的 denied，
   包括无权且 stale/歧义的边界，不以错误差异揭示其状态。有权者才可获得 stale/ambiguous 修复诊断。
4. 显式 project ID/YAML 声明作为优先身份选择，仍须与真实目标和 registry 一致。
   不一致返回 conflict/ambiguous，不以“显式优先”为由越权或覆盖 root 匹配。没有目标时，仅对明确选中的已登记项目
   或唯一精确/包含 CWD root 作低范围查询；父目录 `/work` 不扫描所有子项目记忆、不猜 admin。
   无目标的 capture/consolidate 必须有显式已登记项目选择，不能把 CWD 后备查询规则用于自动写入归属。
5. Git 身份（canonical common-dir/worktree 信息、本地登记的 repo ID）与 module 相对路径只能辅助验证。
   remote URL、basename、branch、commit hash、文本相似均不能自动合并项目；不运行仓库配置命令/Hook 来取得身份。
6. 单项目目标全部一致且对应 intent 被授权，返回 resolved。多项目请求先完成全部归属与逐 owner 授权，再访问 provider 或写候选；
   capture 必须明确主归属和分项目候选。任一目标未同时满足成功解析与授权时整批拒绝，零 provider 访问、零候选/长期发布，
   不回退父项目，不把内容塞进有权限项目，也不通过私有待归属区绕过拒绝。
   仅确实未登记且无阻断边界的 unresolved 输入，才可由操作员另行明确确认进入私有待归属区，保留原证据、无 canonical 写。
7. 输出绑定 registry revision、目标目录身份与 intent。预览至确认期间 registry、root、alias 或目标发生变化即 stale，重新解析/预览；
   当前权限过期或撤回则拒绝。Resolver 的 ID 不是长期有效的权限令牌。

### 4.3 关键案例与兼容约束

| 输入/变化 | 预期 |
|---|---|
| CWD `/work`，目标 `/work/obsidian/admin/src/a.go` | 匹配 admin root/ID，capture 和 search 相同；不使用 `/work` 作为 owner |
| CWD `/work/obsidian/admin`，无其他目标 | 授权后可立即按其登记 root 解析同一 ID |
| monorepo `/repo`、`/repo/admin`、`/repo/gateway` | 每个目标最深组件 root；两个模块分别归属；`admin2` 不落到 admin |
| 只有 `/repo` 权限，目标在已登记 `/repo/admin` | 先判子项目再 denied；读/capture 均不访问父或子 provider、不生成候选；响应不含子项目元数据 |
| `/repo/admin` 缺失、被替换或 symlink 转向父项目 | 保留阻断边界，拒绝父项目回退；有权者见 stale，无权者仍为无元数据 denied |
| 不同仓库 basename 都是 admin/相同 remote 的 fork | 已登记 opaque ID 各自保留；不能根据名称/remote 去重 |
| linked worktree A/B | 显式登记多个 roots→同一旧 ID 与同一个已批准 memoryRoot；不在每棵树创建独立 canonical。未登记 tree 返回 unresolved |
| 新 clone/移动根目录 | 显式 add-alias/relocate，预览新目录与 ID，保留历史和旧来源路径；旧 root 换成 symlink/别的目录不取得身份 |
| 两份 worktree 的 `.agent-memory` Git 内容分叉 | 只有 registry 绑定的 active memoryRoot 可供 Manager 写；其他 checkout 作为待审导入，不能自动 merge/publish |
| `C:\\repo`、`/mnt/c/repo`、WSL UNC | namespace 包含 host/volume 或 distro；经操作员登记别名且目标端验证后才同 ID。禁止全局 `C:`→`/mnt/c` 替换 |
| Windows 原生 structured-local/registry | 当前 unsupported。V1 可先提供离线 alias/拒绝测试；不得宣称 Windows 可读写；实际后端和平台验证另立门禁 |
| WSL Linux、Windows→WSL 或 WSL→Windows | 三者分别测文件身份/锁/rename/权限，未经验证的跨端路径 fail closed；相同 ID 不意味着相同 OS 权限 |
| 恶意 project.yaml 指向他人 ID | 不改变 Access，不读记忆、不创建 alias；诊断不返回外项目元数据 |

必须保留 E1 的目录替换/保留文件别名保护，不以简化 canonicalization 回归现有防护。
不得用全局文件系统扫描或语义推断引擎实现 V1；全局入口仅指向可信 registry 与显式 resolve 操作。

### 4.4 匹配 root、旧工作流数据根与生产入口（切片 A）

基线 `internal/cli/memory_pipeline.go:692` 的 `pipelineProject` 同时返回 ID 和 `identity.Directory`；
`store.go` 用后者定位 `.agent-manager/memory.db`，`openPipelineAndRunProvider` 又把它传给原生证据 provider。
`internal/cli/roles.go:64` 则直接用传入的 `--project` 打开 DB。只统一 ID 会让 alias 读不到原提案或另建工作流库。

| 值 | A 的契约 |
|---|---|
| `matchedRoot` | 本次真实目标/CWD 匹配的已登记 root，只决定归属与解释，不决定 DB 或 canonical 位置 |
| `pipelineRoot` | 每 ID 固定的旧工作流数据根。v1 升级取原 `Directory`，包含已有 DB 的位置；新增 alias 不改变它。可缺省/无 DB，但不能自动扫描别的 worktree、迁移或另建库 |
| 证据 workspace/CWD | 独立保留原运行目录与 source hash；原生导入用该目录通过同一 Resolver 验证 exact 项目归属，不改写成 pipelineRoot，不仅凭相同 remote/touched_files 放行 |
| `memoryRoot` | A 可缺省；B 显式确认的唯一候选存储根，C 再原位启用 Markdown 权威；仅绑定路径不切换 provider，不与 pipelineRoot 或当前 worktree 自动互换 |

A 必须接入 `memory_gateway.go` 的 canonical owner（读/检索及既有写预览/确认）、`memory_pipeline.go` 的
`pipelineProject` **所有调用者**（init/import/extract/consolidate/search/summary/evidence/proposals/candidates）、
`openPipelineAndRunProvider` 与 `roles.go` 的 role context。pipeline 数据库打开前先统一解析/授权，DB 始终按 pipelineRoot 打开；
role 的任务/Skill 文件仍按选中的 worktree 取，不因 DB 位置改变而换项目文件。MCP 固定 owner 的受信启动不扩大 access，
涉及目标时也复用 Resolver；其旧 provider 绑定失效属于 C。

保留旧 `--project <directory>`：登记主根/确认 alias 均解析到旧 ID，不把参数重解释成 ID 或自动登记；
无目标读取可按第 4.2 节 CWD 后备规则，写操作仍要求显式项目。原生导入仍按真实会话 CWD 验证归属（不改为 touched_files 推断），
从主根或 alias 发起均能导入同一已授权项目的证据，原 CWD/hash 不变；子项目/foreign/未登记 CWD 拒绝。
无 DB 时 pipeline 命令返回 not initialized，roles 保留有界 canonical-only 读取；普通读不得创建 DB/目录或更改 journal/schema。
显式 pipeline init 的预览必须显示固定 pipelineRoot，确认后也只在该处初始化；失效数据根须先显式修复，不能改到 alias 偷建第二份。

## 5. 文件、来源、信任与并发语义

以下是切片 B/C 的提议格式；本次不创建业务文件。`memoryRoot` 是已批准的位置，例如 `.agent-memory/` 目录。
B 只初始化 `inbox/` 与必要的私有绑定/receipt/锁状态，不创建 `memory/`、CURRENT、长期 generation 或工作流 DB；
C 启用后才扩展为 `working/`、`inbox/<runtime>/` 和 `memory/`，同一项目只一份长期权威。
working 默认不提交 Git，可按过期策略清理；inbox 中可能含敏感来源，不默认 git add；只由人工选择已脱敏长期内容进入 Git。
`memory/index.md` 是可重建导航，不是独立事实来源。Git 记录审查历史，但不能单独证明记录可信、权限正确或写入原子性。

候选的必需 envelope：schema、candidate ID、project ID、runtime、native run/session ID、trigger（V1 manual）、
createdAt、workspace_path（仅来源）、touched_files 或其可追溯摘要、source/evidence refs、source content hash、
extractor/version（manual 也版本化）、内容/Type、trust=UNKNOWN、verification=UNVERIFIED。
无原始证据的手动声明必须标明 user claim 和缺失来源，不能生成伪造 run/evidence。
长期 Markdown 必须保留 neutral record ID/version、PROJECT owner、Type、State、supersedes/supersededBy、Source/Evidence、
候选链及显式 verification/trust、审核者的可信 decision reference、审核时间与内容 hash。
现有 Record 缺失字段需在切片 C 提出 versioned envelope/兼容序列化规范；旧条目缺失值映射 UNKNOWN/UNVERIFIED，
不伪造历史时间/审核者，不将写入确认等同 VERIFIED，排序/高使用率/LLM confidence 都不能提升信任。

状态语义：候选 pending→accepted/rejected/conflict；accepted 只表示确认发布。
事实验证需独立的明确审核决策，可发布为 UNVERIFIED；只有可追溯的授权人工验证才可标 VERIFIED。
外部 transcript、Agent 汇总、ADR 内容中的自称“已批准”仍是输入，不具有授权作用。
来自多个项目的通用经验只保存显式关联，不能经 shared candidate 绕过其他 owner 的读写限制。

候选稳定身份与 `intentHash` 分离，具体编码/receipt 规则见 5.2；`sourceHash` 与 `extractorVersion` 不进入幂等主键。
各生产者 exclusive-create 唯一文件（不能只用时间戳），先完整写临时文件再 no-replace 发布；同身份同 intent 返回原 receipt，
同身份异 intent 返回 conflict。独立候选声明相同 fact key/标准化内容时，可在明确批准的归并计划中合并来源；
V1 不用模糊语义相似度自动认定同一事实。不同内容同 fact key 保留双方并返回 conflict，既有 current 不变。

Manager 是 Gateway 后的唯一 canonical 发布路径；Agent/Skill/Hook 只生成候选。保持 exact write owner、内容/来源/版本绑定预览及确认。
项目声明、指令、source URL、Markdown 内容永远是 inert data，不执行命令、导入或权限请求。
**CRITICAL 门禁**：同 UID 任意 shell 可直接改文件时，“唯一写入者”只是协作协议，Markdown/Git 不提供安全隔离。
要宣称强制唯一写入者，需 Agent 无 canonical 写权限、Manager 独立受信入口/OS 权限，并给出真实拒绝证据；
否则 status 明确报告 cooperative-only，不能把文档约定包装为已隔离。

**切片 C 启用前的权限决策**：维护者必须审定部署为 cooperative-only 或强制隔离，并在验收记录中明确
cooperative-only 与 #69「只有 Manager 能写」的差异；未接受差异且无强制隔离证据时不得启用 Markdown 发布。
不能把这项决策留到 D。协作模式也须通过旧 writer 停写门禁，不能放任旧 provider 双写。

| 迁移后的入口 | producer / 普通 Agent | 受信 Manager 操作 |
|---|---|---|
| add / import | 仅提交带来源的候选，import 不直接晋升 | 逐项审核 exact owner/content/source 后预览并批准发布 |
| update / supersede | 提交绑定 record/version 的变更或冲突候选 | 重验 expectedVersion、来源及当前 generation，再批准版本/替代关系 |
| forget | 仅提交删除请求，不直接删长期记录 | 显示准确影响并批准 forget/tombstone，保留规定历史/receipt |
| legacy proposal accept | 保留审核入口，委托 Manager；producer 的 `--yes` 不构成 Manager 权限 | 绑定原 proposal/evidence/decision，重验当前绑定后发布；不确定状态仅对账 |

此表覆盖现有 `memory_gateway.go` 直接 `Gateway.Commit` 的通用入口及 MCP 弱写确认入口；
C 必须把 producer 入口改成候选/请求或明确拒绝，不能仅给新 consolidate 加锁而遗留旁路。
受信 CLI 可显式作为 Manager 客户端，但权限由受信启动/OS 部署确定，不由模型参数、`--yes` 或 owner 标签确定。
强制模式需证明 Agent 无 canonical/旧后端写权限、不能取得 Manager 写凭据；协作模式如实报告任意同 UID shell 仍可绕过。

发布事务提议：所有 roots 复用 memoryRoot 的同一个跨进程锁；取得锁后重验权限、版本、candidate hash、registry revision。
先写完整不可变 generation（Markdown 记录/保留历史/receipt/冲突元数据）并 fsync，再原子替换小型 CURRENT manifest 并同步父目录。
所有 Gateway 读取固定同一 generation；不能把多个 rename 当跨文件原子事务。
manifest 只声明当前完整 Markdown 集合与 hash，不另外存事实。残留 staging 不可见，可显式检查/清理；
CURRENT 已切换但 durability 未确认返回 outcome unknown，按持久 receipt 检查，不盲重放。
保留现有 Gateway 强能力契约；支持持久 receipt/CAS/atomic supersede 前不能宣称这些能力。
Git commit 是发布后人工审查动作，不在锁内运行 Git hooks，不自动 push；手工编辑/merge 未匹配 generation hash 时拒绝当作已审核 current，
走预览导入/恢复，不用 Git 时间戳决胜。冲突、陈旧预览、崩溃前后恢复均须有故障注入测试。

### 5.1 B 独立交付：显式 inbox-only 初始化与 C 原位接手

采用**复用 memoryRoot、先启用 inbox-only**：不增加独立 inbox 根及搬迁映射，也不把 B 的初始化留给 C。
命令名称为后续实现提议，例如 `memory inbox init --project <directory> --root <absolute-path>`，遵循现有 preview/confirm：

1. 可信操作员（具有该项目 exact 写权限及 registry 绑定管理权限）发起初始化；普通 producer 只能使用已批准的根。
   无 memoryRoot 时，预览显示稳定 Project ID、当前 registry revision、选定绝对位置/namespace、真实父目录身份、
   拟创建的 inbox 与私有状态，以及「仅候选存储，不启用 Markdown、不切换现有 provider」。不按调用 worktree 自动选根。
   已绑定时只允许检查/初始化同一个根，不允许 init 顺便改绑；换根是另行批准的迁移，B 不实现。
2. 确认时重验 exact 权限、完整归属边界、revision、路径/祖先身份及目录内容；拒绝 symlink 逃逸、其他 owner 的根/重叠存储、
   无法辨识的已有内容或不支持锁/原子发布的文件系统。使用 registry 侧稳定 per-ID 协调锁和 revision CAS，
   创建私有 inbox 与持久绑定描述（schema、project ID、root namespace/identity、init operation/receipt、mode=inbox-only），
   最后登记唯一 memoryRoot。描述/目录准备未完成或 CAS 失败时不能成为可 capture 的根；残留仅供显式恢复检查，不能隐式认领或覆盖用户内容。
   新操作的旧预览返回 stale；已成功的同一 init operation 在权限/根身份重验通过后返回原 receipt，不再创建或改 revision。
3. 所有登记 worktree 经同一 Project ID 找到唯一 memoryRoot/inbox；capture/inspect/replay 缺根或未完成初始化时返回 not initialized，
   提示操作员预览初始化，零候选/目录创建。普通 resolve/status/read 也不初始化；pipelineRoot 与旧 provider 继续独立使用。
   B 的 capture 与 receipt 查询只访问候选存储，不要求 C 的 Markdown provider、CURRENT 或 SQLite。
4. 重复 init 同项目同有效根返回既有 init receipt，保留全部候选及提交 receipt；同项目异根或根被其他 owner 占用返回 conflict。
   两个 worktree 同时初始化不同位置最多一个成功，另一方 stale/conflict；不能形成两份 active inbox。
   所有绑定变更先取 registry 侧 per-ID 锁，再取根锁；capture 提交也按此顺序重验绑定和根身份，锁序固定。
5. C 在相同锁序下短暂冻结该 owner 的 capture，盘点并备份候选身份、intentHash、原始 envelope、提交 receipt 与审核状态，
   明确预览 inbox-only→canonical-enabled 及长期后端迁移；按第 6 节旧 writer/权限门禁确认后**原位复用**已绑定根与 inbox。
   不清空、不重新导入/分配 ID、不重算来源或提取器版本、不把候选自动 accepted；B 的提交 receipt 与 C 的发布 receipt 分开。
   锁前已提交候选纳入盘点，等待中的 capture 在解冻后重验绑定再提交；跨接手重试仍按原身份/intent 返回原提交 receipt。
   C 失败/崩溃恢复/回滚不丢 inbox/receipt，保持 inbox-only 或经校验的既有模式；未完成切换拒绝 canonical 发布，不自动重放。

绑定描述只记录候选设施状态，不存长期事实；memoryRoot 已存在也不表示 Markdown 已被启用。
其权限、路径身份与 receipt 一样不可由候选内容或 `.agent-manager/project.yaml` 自行声明为可信。

### 5.2 B 候选稳定身份、intentHash 与 receipt

固定主键 `K = (projectID, runtime, nativeRunID, candidateID)`；按有界 schema 校验四个字段，使用无歧义的元组编码，
不能直接拼接分隔符或把用户字段当文件路径。文件名可取编码的摘要，命中时仍核对完整 K。
worktree 路径、memoryRoot、sourceHash、extractorVersion 均不改变 K。手动且没有原生 run 的提交使用明确标为 manual 的稳定 capture batch ID
占据 run 槽位；首次预览生成并由调用方保留，重试复用，不伪造原生运行证据。

`intentHash = SHA-256(canonical intent envelope)`，域/编码版本固定，例如 `inbox-candidate-intent/v1`。
此 envelope 覆盖 K、内容/Type、trigger、原始来源 workspace/touched_files、source/evidence 引用及其 hash（包括 sourceHash）、
extractor 名称及 extractorVersion、提交者提供的 createdAt、trust/verification 初始值及显式 revises 关系。
实现规范须固定 UTF-8 JSON 键排序、字段/数组顺序、缺失值表示和有界 schema；拒绝未知字段，不静默丢弃来源变化，
正文按原始字符串字节参与，不做有损空白/Unicode 归一化。只排除服务端 receivedAt、receipt、存储路径与当前调用 worktree 等传输/存储元数据；
原 envelope 的 workspace/createdAt 不随重试改写，换调用目录不等于换来源。

候选不可变 envelope 在一次 no-replace 原子发布中持久保存 K、intentHash 与提交 receipt（包含候选引用和接收标识）；
完整临时文件先 fsync，no-replace 发布后同步父目录，确认持久化后才返回成功；审核状态另存，不改写已提交 intent。
重试先重验当前授权与绑定，再查询 K，不能先按新 sourceHash/extractorVersion 分配路径。

| 请求 | 结果 |
|---|---|
| K 不存在 | 创建一份完整候选及其提交 receipt；独立 K 不互相覆盖 |
| K 已存在、intentHash 相同 | 返回原 receipt/候选引用，不新增文件、不改 createdAt/审核状态，也不重新发布已 accepted 候选 |
| K 已存在、intentHash 不同 | 返回 conflict，保留原候选和 receipt；即使只改 sourceHash、来源引用或 extractorVersion 也不能绕过 |
| 显式重提取/修订 | 操作员确认后分配新 candidateID，以 revises 指向旧 K/intentHash；新 intent 保留新 source/extractor，旧候选/receipt 不变，不自动晋升 |

服务端重新计算并校验 intentHash，不信请求自报 hash。并发同 K 同 intent 只产生一个 receipt，同 K 异 intent 仅一个成功、另一个 conflict；
原子可见点前失败没有已提交候选，可用原 K/intent 重试；可见后回包丢失从原 envelope 恢复 receipt，
durability 未知则报告 outcome unknown 并对账，不能另造 K。损坏/缺失的已提交 envelope 停止并显式恢复，不重建为新候选。
候选提交幂等不等于 canonical 发布幂等；C 的发布另绑定审核计划/版本并保留对原 K/intentHash/receipt 的引用。

## 6. 迁移、旧读、备份与回滚

1. **盘点/预览**：按 owner 和当前 provider 列出 canonical JSON（含旧 text/file provider）、已显式配置 Mem0、
   SQLite schema/derived/evidence/proposals/审核状态及 registry。只读操作不能初始化旧 DB、改 journal 模式或触发远端写。
   当前 SQLite 即使有 FTS 也含不可丢的业务数据；不能改名为 index 后删除。
2. **冻结/备份**：操作员确认项目、目标、来源、风险，暂停该项目所有旧写入者并校验快照一致性；全局 JSON 存多 owner 时，
   需锁住共享后端快照，不能复制半写文件。SQLite 使用一致性 backup 或关闭所有连接后包含必要 WAL 的受控备份，
   不能只复制 memory.db 丢 WAL。备份 registry/config、backend/record/版本/receipt 与 schema、hash manifest，私有权限，备份放在权威根外。
   Mem0 使用其可得导出；缺完整历史/receipt 的限制必须展示，不能把最多 8 个 retained snapshots 冒充完整历史。
3. **staging 导出**：只导出选定 PROJECT；保留 neutral ID、版本、owner、来源、状态、lineage、可得 receipt。
   SQLite evidence/derived/proposal/skill review 留作 legacy workflow 的权威状态，不自动升为 canonical；
   如需退出 SQLite，必须另有经过验证的无损业务数据导出切片，不能以 V3 index rebuild 代替。
   旧 text 的归属/来源不足则进入待审核候选；无法保真映射/重复 ID/来源缺失/未知 schema 时中止切换。
4. **验证/批准**：逐条及汇总比对 count、owner、ID/version/state、lineage、source/evidence/hash 和 search/current/history 结果；
   标记旧 trust UNKNOWN，明确用户选择的已知局限。输出 Git diff 供人工检查；不自动提交其他项目文件或原始会话。
5. **单点切换**：锁内对旧快照/hash 和配置 revision 做 CAS 校验，原子更改该项目 active provider→已验证 Markdown generation。
   所有 CLI/MCP/roles 接口解析同一绑定；旧配置的写客户端必须重新加载或拒绝 stale（不能只更新一个 CLI config）。
   从此该 owner 旧后端只读/停写，非迁移 owner 保持原 provider；没有后台双写。原数据不删除。
6. **旧数据读取**：未迁移项目按原路读取；已迁移项目默认只读新 current，旧源仅通过显式 legacy/history 检查。
   不在搜索无结果时静默 fallback/合并两个后端。旧 pipeline 查询、提案审核和 trace 保持可用；
   其 accept 委托 Manager 路由到当前 Gateway provider；旧 `publishing/reconcile_required` 按原发布代次对账（见下文），不能重放。
7. **回滚**：再次冻结目标 owner 的新旧 writer，先校验旧源该 owner 的 count、ID/version/state、lineage、receipt/hash。
   无新写且旧源匹配时，仅 CAS 恢复该 owner 的 provider 绑定，不复制整库备份；有新写则先导出增量并预览反向迁移，
   在共享后端锁/事务内，校验该 owner 当前状态后只恢复/合并该 owner 的记录、历史和 receipt，再切绑定。
   其他 owner 的记录、receipt、pipeline 工作流及 registry/config 绑定必须保留备份之后的新状态，禁止用整份 JSON/SQLite/registry/config 覆盖共享存储。
   provider 不支持 owner 粒度安全恢复、存在版本冲突或旧模型不能表达 trust/历史/receipt 时，保持只读并停止回滚，不覆盖新知识。
   registry v2 回到 v1 还需审查所有项目多 roots 表达损失及新 revision；无法无损降级则保留 v2，不能直接恢复旧 registry 让旧客户端写。
   新旧写凭据不会随恢复备份自动复活，重新启用前重新授权并验证单 authority。
8. **重建**：V1 文本检索直接读当前 Markdown；index.md/摘要可由当前 generation 重建。
   V3 FTS 索引从 canonical 文件/manifest hash 重建，索引版本不符则失效重建/线性降级；不修改记录/审核状态。
   **现有 memorypipeline DB 不能删后靠 Markdown 恢复**：evidence/待审核提案/独立审核和使用状态不是 canonical Markdown 的派生缓存。

文件布局升级、批量迁移命令、provider 映射和 receipt 转换尚未实现，需切片 C 的 OpenSpec 与恢复测试先行。
跨机 Git merge 只带回可审查变化，V1 不承诺分布式锁/自动冲突处理；Windows/网络盘未经验证的锁/原子替换不启用写入。

### 6.1 旧 writer 停写是切换/回滚前置，不是 registry 更新的副作用

基线 CLI 在 `memory_gateway.go` 中先打开 provider 再等确认；`memory serve-mcp` 在启动时调用
`memoryintegration.AccessConfig.Gateway()`，长期持有旧 provider/凭据。改 registry revision、拿 Markdown 锁或改配置文件
都不会使这些对象失效。C 须记录目标 owner 的客户端/进程/配置/凭据与 provider inventory，并给出以下可验证隔离：

| 后端/客户端 | 停写方式及失败门禁 |
|---|---|
| 支持新协议的 CLI/MCP/Manager | 每次 commit 在不可由旧配置旁路的可信绑定服务/存储门禁重验 owner binding epoch 与冻结状态；切换时递增 epoch，旧预览/旧句柄拒绝，不重放 |
| 不识别 epoch 的旧 CLI、常驻 MCP、旧配置和本地 JSON/file writer | 停止并排空全部相关旧进程（包括已打开 provider、正等确认的 CLI 与 MCP），撤除旧启动/写入能力并验证不能用旧配置重启写入；仅改文件权限不能撤销已打开句柄。无法证明全部停写或仍可访问旧可写文件则拒绝切换 |
| 多 owner 共享 JSON | 只有所有 writer 都受 owner 门禁时才可逐 owner 冻结；否则必须冻结共享物理后端的全部 writer 并维持停写。若其他 owner 仍需从该源写且无隔离办法，拒绝此迁移，不静默搬迁其他 owner |
| Mem0（含旧 MCP 中缓存的 token） | 在服务端撤销/收窄旧写凭据到无写权限，排空已接收请求，再验证旧 token/旧进程/旧配置写请求均被拒。共享凭据无法按 owner 撤销时，须经操作员确认协调全部受影响 owner 停写，否则拒绝迁移；不假设 Mem0 已支持此能力 |

新协议的 epoch 门禁不能覆盖旧二进制，必须同时满足相应旧客户端隔离。cooperative-only 只说明任意同 UID shell 的剩余风险，
不豁免 inventory 中任何旧 writer；若部署不能验证停写，保留旧 backend，不得声称已完成单点切换。
备份和最终 CAS 前排空在途写入、验证源 hash 稳定；切换及回滚都维持隔离直到目标绑定和拒写检查通过，再只恢复批准的 writer。

### 6.2 旧提案对账与 C 的最低恢复验收

基线 `memorypipeline/proposal.go:327` 的 reconcile 只搜索传入 Gateway，不足以证明切换前发布的结果。
C 盘点旧 pending/publishing/reconcile_required，保存可得的 owner、operation ID、source/evidence/hash、原 backend/binding epoch
及发布 generation/receipt。pending 的新确认绑定当前 Manager；已开始的发布按原后端/代次只读查 receipt/history，
不能仅搜索新 current 就判定未写。旧数据缺代次/可靠 receipt 时保留 reconcile_required，给操作员明确人工对账材料，
不自动标 accepted、不自动重放；迁移/回滚前后均保留其状态。

C 至少以以下故障/恢复夹具验收：

- 切换前已打开 provider 并暂停在确认前的 CLI、常驻 MCP 和旧配置重启客户端，切换后继续旧写均拒绝、源 owner hash 不变；
  分别验证新 epoch 门禁及不支持门禁的旧进程隔离，不能只测重新打开的新 CLI。Mem0 旧 token 实际拒写，不能验证则迁移拒绝。
- 只有停止共享 JSON 全部 writer 才能隔离时，验证操作员影响预览与其他 owner 仍需写入时的迁移拒绝。
- owner A 备份后 owner B 产生新记录/版本/receipt；分别在 A 无新写、有新写时回滚，B 的新状态和绑定完整不变；
  目标 owner 源状态冲突、不可逆字段或不支持分区恢复时只读停止，不整库覆盖。
- publishing/reconcile_required 覆盖切换前已提交但本地未记 receipt、未提交、未知三种结果；新 current 查不到也不重放，
  原代次可证明时精确对账，否则维持人工待处理；pending accept 走当前 Manager。
- 对第 5 节入口表逐项验证 producer 仅候选/请求与 Manager 精确批准，强制模式加实际权限拒写；协作模式记录维护者接受差异。
- 在隔离 Git fixture 中人工选择去敏长期 Markdown，检查记忆工作区范围的 `git diff --cached` 与 tracked 文件集合：只含选定长期 Markdown；
  working、inbox、原始会话/凭据、pipeline DB、receipt/manifest/staging 等运行状态均不被附带跟踪，diff 可审查事实与来源变化。
  已跟踪的敏感文件不能靠 `.gitignore` 隐藏，发现即阻断并提示人工处理，不自动删除用户文件或自动提交。

## 7. 各 Agent 的全局发现入口核对

使用 openai-docs 指引核查官方资料；下面是 2026-11-29 文档证据，入口加载/运行权限不能由产品目录布局推断。
本机仅执行 `--version`：Codex 0.172.0、Claude Code 2.1.326、Hermes `vgit.8c9fe96 (2026.9.24)`、Pi 0.85.1。
这些版本输出只证明二进制可用；不读取用户全局配置、不安装 Skill、不运行模型会话，因此不构成发现/读写实测。

| Agent | 核查的全局入口与项目边界 | 兼容方案/未验证项 |
|---|---|---|
| Codex | 官方说明在 CODEX_HOME（默认 `~/.codex`）优先非空 AGENTS.override.md，再 AGENTS.md；项目链从 project root 至 CWD，非任意父目录。见[官方入口说明](https://learn.chatgpt.com/docs/agent-configuration/agents-md)。 | 后续预览维护短全局指针，正确处理 override 遮蔽。不复制 canonical 内容。现有 integration-config 是 access-only 输出，不会安装此指针。当前全局发现 U。 |
| Claude Code | `~/.claude/CLAUDE.md` 是 user 入口，`CLAUDE.md`/`.claude/CLAUDE.md` 是项目入口；设置/版本会影响加载。见[官方 memory 文档](https://code.claude.com/docs/en/memory)。 | 选 CLAUDE.md 指针，不假设会加载 AGENTS.md；禁止将原生 auto memory 当 Project Memory。当前 memoryintegration.LoadAccess 明确拒绝 Claude，需薄 delivery 适配后验收。 |
| Hermes | 官方区分项目 `.hermes.md`/HERMES.md、AGENTS.md 与全局 `HERMES_HOME/SOUL.md`；非 Git 父目录不能通用继承。见[官方 context files](https://hermes-agent.nousresearch.com/docs/user-guide/features/context-files)。全局 Skill 位于默认 `~/.hermes/skills`，profile 影响路径，见[官方 skills](https://hermes-agent.nousresearch.com/docs/user-guide/features/skills)。 | 不伪造全局 HERMES.md/AGENTS.md 目录。建议独立 profile 的 Memory Operator Skill，是否全局可见/需要显式调用待固定版本实测；不把 SOUL.md 当产品管理文件改写。官方当前行为不保证旧安装版本完全一致。 |
| Pi | 官方 configuration 列出 `<agent-dir>` 的用户指令与全局 mcp.json；agent-dir 默认 `~/.pi/agent`，可被 PI_CODING_AGENT_DIR/SDK 覆盖。见[固定源码文档](https://github.com/earendil-works/pi/blob/c73abdc92f4739eef692fc6a8deffd4a61fac7b3/packages/coding-agent/docs/configuration.md)。 | 当前上游文档不等于本机 0.85.1：#23 的 0.85.1 用 pi-mcp-adapter 5.3.0 + 项目 .mcp.json，有 H。保留这一路径；全局指针与新 MCP 机制需分别固定版本实测，不按当前上游格式覆写旧配置。 |

统一全局指针内容只说明：按实际目标解析项目→只读有界检索→来源引用→手动候选提交；
不包含项目名称清单、敏感路径、凭据或事实，不授予全局 Memory 权限。
后续 installer 预览显示准确有效 profile、覆盖/遮蔽情况、冲突及回滚，保留用户管理部分；本单不修改这些文件。
父 CWD 无项目入口时，在新原生会话中证明指针确被发现才算成功；单独 cat 文件、配置存在、版本输出不能代替。

## 8. 可独立验收的后续纵向切片与真实依赖

本单只提出切片，不创建/指派新 Issue，不提前解除 V2/V3 门禁。每片先审定 OpenSpec，再一分支一 Draft PR 人工合并。

| 切片 | 用户可见交付/复用点 | 验收与真实依赖 |
|---|---|---|
| **A / 优先：统一 Project Resolver** | operator 可预览/确认 alias；CLI resolve、既有 canonical/pipeline/roles 入口共用解析器，分清匹配 root、pipelineRoot 与证据 CWD。旧 exact root 工作不变。无新 memory backend。 | 无 #73/#74 或 Skill 功能依赖，需本设计和 registry v2 规范审定。完整边界先归属后授权，失效/无权子项目不回退；主根/alias 共享旧 DB 与 pending 提案，普通读不建库，具体 AC 见下。Windows backend 仍 unsupported。 |
| B：手动未信任候选 | 操作员 preview/confirm inbox-only init→resolve→显示 project/source→确认 capture→独立 inbox→inspect/replay；复用 evidence/Type，不自动读会话。 | 只依赖 A 的稳定 owner/alias/revision；自行确认 memoryRoot 并初始化候选设施，不依赖 C 的长期后端或 SQLite。稳定 K 与 intentHash 分离、并发 receipt/冲突和多 worktree 共根 AC 见 5.1/5.2 及下文；不能声称完成 canonical 写入。 |
| C：逐项目 file-first 归并/迁移/检索 | 原位接手 B inbox/receipt→Manager 明确批准→Gateway→Markdown→search/history；迁移/回滚闭环。 | 依赖 A/B；先验证接手不丢/不重候选。启用前审定 Manager 权限部署或明确接受 cooperative-only 与 #69 差异，覆盖所有旧写入口。按 6.1/6.2 验收 CLI/MCP/Mem0 旧 writer 隔离、owner 粒度回滚、原代次提案对账及 Git 仅选定长期 Markdown。故障注入、多 roots、CAS/receipt/lineage；新空项目无 SQLite 要求，旧 DB 不降为缓存。 |
| D：全局发现与原生跨 Agent 证明 | 安装可审查入口，父目录启动；Codex/Claude/Hermes 各提交独立候选，新 Claude 准确复述并指来源，Hermes 读同条；保留 Pi 回归。 | 依赖 A/B/C 的实际交付；Hermes/WSL 的固定版本和环境可复用 IOG2-6 证据，但 Skill 主线不是逻辑前置。需凭据/测试 profile/WSL 实机，不能 fixture 代跑。没有环境则提交离线证据并明确验收阻塞。 |
| V2（暂缓）：生命周期 Hook + 提取 | 支持的事件→候选，仍需明确审核；不写长期事实 | 依赖 V1 人工闭环验收、每 runtime 事件协议/版本/隐私决策及下述 eval；不能假定三种 Agent 都有 PreCompact/SessionEnd。 |
| V3（暂缓）：可重建 FTS | 测得 Markdown 规模/延迟瓶颈后，索引 current Markdown | 依赖 V1 稳定格式与可量化基线；索引删除/重建不影响知识，现有 SQLite workflow 数据迁出是另一明确任务。 |

### A 的最低验收任务集

至少覆盖：精确 root、已登记 root 的嵌套目标、同前缀非组件路径、monorepo 子项目胜出、多个目标同项目、
多个项目分别授权/整体拒绝写、同名无关 repo、相同 remote 不合并、worktree 新 alias/未登记 alias、移动后旧 root 被替换、
symlink 祖先/末端越界、拟创建文件父目录变化、YAML 冲突/恶意字段/声明不授予权限、
Windows drive/UNC 与 WSL distro namespace 冲突、未验证目标端拒绝、registry revision 变化、
capture/recall 相同目标一致及无目标父 CWD 不扫描。正常用例 ID 完全一致；所有歧义/越权用例必须拒绝、零 provider 访问。

- 登记父 `/repo` 与子 `/repo/admin`，仅授父权限：子目标的 read/search/capture 均 denied；
  显式指定父 ID 也不能覆盖子归属，零父/子 provider 调用、零候选，响应/客户端日志不含子 ID、名称、root 或失效状态。
- 子 root 分别缺失、换成新目录、换成指向父项目的 symlink；有子权限者得到 stale，无权者得到相同的无元数据 denied；
  所有情形均不回退父项目。混合合法父目标和无权/失效子目标的批次整批拒绝，零 provider 调用、零候选（包括私有待归属区）。
- 用旧 v1 registry、主根现存 DB 与 pending 提案升级 fixture，登记 worktree alias：从两根执行 canonical read、pipeline
  proposal/query、roles context，断言同 ID、同一固定 pipelineRoot、同条 pending；任务文件仍来自各自 worktree。
- 从主根/alias 导入主根及 alias CWD 的原生证据，断言同 owner、原 CWD/source hash 不变；嵌套 foreign/未登记 CWD 拒绝。
  覆盖旧 `--project` 参数、无 DB 的 pipeline not initialized/roles canonical-only、普通读不创建任何 DB/目录或改 journal/schema，
  显式 init 经预览确认仅创建在固定 pipelineRoot；失效数据根拒绝而非在 alias 新建。

### B 的最低验收任务集（可在 C 未实现时运行）

- A 已完成、v2 registry 无 memoryRoot 且无 SQLite：capture/inspect 返回 not initialized，resolve/status/read 不创建目录；
  有权限操作员 preview→confirm 仅创建 inbox/私有状态并绑定根，active provider 与旧数据 hash 不变，无 memory/CURRENT/工作流 DB。
- 从主根和登记 worktree alias 并发 init/capture：同 ID 共用一个 inbox；同根重复 init 返回原 init receipt，候选/receipt 数与 hash 不变。
  竞争不同根仅一方成功；已绑定异根/其他 owner/根身份替换拒绝，旧 revision、权限撤回、父目录变化的确认 stale/denied，零候选。
  故障注入初始化中断与 CAS 失败，未完整登记根不得 capture，不隐式采用残留目录或覆盖用户内容。
- 固定 K 从两个 worktree 重试：同 intent（含恢复原 createdAt/workspace）返回原 receipt，独立 K 全部保留；
  分别只改正文、sourceHash、extractorVersion、evidence 引用时均 conflict，文件数及原 receipt/hash 不变。
  同 K 同/异 intent 并发、可见前失败、可见后回包丢失/重启恢复，均验证唯一 receipt 或明确 unknown 对账，不造新 K 绕过。
- 无原生 run 的手动候选保留 manual batch ID，重试不生成新 batch；显式重提取分配新 candidateID/revises，保留旧记录。
  UNKNOWN/UNVERIFIED 不因 init、重放或重提取提升；unresolved/越权候选不落父项目。

### B→C 的接手验收（C 实现时执行，不作 B 的前置）

以含 pending/rejected/conflict 及提交 receipt 的 B fixture，C 冻结 capture、预览/确认后原位接手，逐项比对 K、intentHash、
原始来源、receipt 和审核状态不变，候选不自动 accepted；随后已提交 K 的重试仍返回 B 原 receipt。
覆盖接手前已成功但响应丢失、接手期间新 capture 等锁/解冻后提交、C 接手失败/崩溃/重试/回滚：无丢失、无重复、
无第二 inbox，长期发布与候选接收 receipt 分开；只有后续明确 Manager 审核才能改变审核状态/发布长期记录。

### D 的真实验收记录格式

在合成私有项目/profile，记录 OS/WSL distro、Agent/binary 版本/hash、adapter 版本、启动 CWD、触及文件、
registry revision、alias 及授权方式、candidate/evidence ID/hash、确认 decision、canonical ID/version/hash、检索来源、
各原生会话实际工具事件与断言。固定三端版本，Codex、Claude、Hermes **各自**通过实际发现入口提交带独立 runtime/source/hash 的候选，
均不直接改长期文件；记录并发后候选互不覆盖。Manager 批准 Codex 决策后，新 Claude 会话准确复述决策并给出可核对出处，
Hermes 召回同一 canonical ID/version/hash；再次 supersede 后所有读取者只收到新 current，旧版可独立追溯；
同名 foreign 项目拒绝且不泄露；换 worktree/路径保持 ID。公开只交付脱敏证据摘要，原始会话/凭据不进 repo。

### 非确定性提取的后续 eval 门禁

V1 先手动/确定性；若以后加入 LLM extraction，后续规格必须在实现前固定至少 40 个去敏任务及期望集合，包含
架构决策、约束、经验证根因、失败尝试、无长期价值、缺失字段、矛盾、跨项目与恶意指令；固定 train/holdout、
源 hash、模型/提示/工具版本、参数与每任务 3 次运行。记录候选 precision/recall、正确归属率、来源完整率、
任务成功率及与确定性基线差值；建议合格线 precision≥95%、recall≥80%、总任务成功率≥90%，
相对已接受基线回归≤2 个百分点。授权越界、无来源事实、自动晋升、执行注入均要求 0 次，任何一次即阻塞发布。
这些门槛是提议，需在对应规格明确审定，不能运行后选择最优结果或只以人工试跑作结论。

## 9. 风险与待决问题

| 严重程度 | 风险/未决 | 控制与决策位置 |
|---|---|---|
| CRITICAL | YAML/指令/候选让模型绕过 exact owner；同 UID 能绕过 Manager | A 完整边界先归属后授权；B/C 拒绝执行内容；C 启用前审定权限模式，强隔离需真实拒写证据，协作差异须维护者接受。不是本单确认的线上漏洞。 |
| HIGH | 多 worktree、多旧写客户端形成多权威 | A 固定数据根；C 单 provider/epoch 加旧进程/凭据停写证明，无法隔离则不切换。回滚按 owner 保留其他项目新写。 |
| HIGH | SQLite/弱 Mem0 历史被误认为可完全重建 | 一致性备份、逐字段盘点、缺失元数据显式 UNKNOWN；不能无损即不切换/不承诺全历史。 |
| HIGH | Windows/WSL 文件权限、锁和原子操作缺真实证据 | 当前 unsupported/未验证保持原样，D 需实机，不以路径字符串或 Darwin 测试证明。 |
| MEDIUM | Git 跟踪敏感 working/inbox/证据 | 默认排除工作与原会话，只由人工选择去敏长期内容；迁移预览说明可见性。 |
| MEDIUM | 官方文档和本机旧 Agent 的 discovery 漂移 | 固定版本、全局 profile 覆盖/遮蔽验证；不给出全 Agent 自动继承承诺。 |

本设计已给出 V1 可实施默认：旧 ID 不变、显式 alias、目标路径优先、Markdown+Gateway、UNKNOWN trust、无自动 Git/网络。
切片 A 开始前审定 registry v2 schema/命令与 alias 目标端验证接口；B 前审定 inbox-only 初始化/恢复描述及版本化 intent 编码，
不增加 A 的交付条件；C 前审定 generation/manifest 格式、
每项目 provider CAS/旧 writer 隔离、owner 粒度恢复、原代次提案对账、完整 provenance envelope 的兼容表示及迁移保真策略，
同时审定 Manager cooperative-only 差异或强制权限部署边界；D 前提供三端原生业务会话/WSL 测试环境。
这些是后续实现门禁，不阻塞 #75 设计交付；本单不能宣称 #69/#7 全部完成。

## 10. 本 PR 验证与审阅范围

适用新提案 `design-file-first-project-memory`，同时验证现行 `memory-gateway-and-cli`、
`structured-local-memory-store`、`cross-agent-shared-memory` 和活跃 `add-local-memory-experience-pipeline`。
实际执行结果/工具版本及未执行项写入 Draft PR；OpenSpec validator 检查格式/关系，不证明设计已经实现。
现有 Memory/CLI 测试用于确认 E1–E5 离线证据，不是新 Resolver/Markdown 或跨 Agent 验收。
本文不复制历史私有日志位置，也不把那些路径当交付文件。仅保留报告中的版本/可审查断言。
