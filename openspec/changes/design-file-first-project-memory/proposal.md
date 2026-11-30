# 对照现有能力并定义 File-first Project Memory 增量

## Why

Issue #69 的 Markdown+Git/Project Resolver 与现有 JSON Gateway 和 SQLite experience pipeline 需要明确兼容边界。
IOG2-10 / #75 先交付可审查设计，避免重复身份注册、双权威或把未信任会话自动升级为长期事实。

## What Changes

- 增加 #69 V1 代码/规范/离线测试/历史真实运行证据矩阵。
- 提议统一 capture/recall 的稳定项目解析：完整注册边界先归属后授权，无权/失效子项目不得回退；既有 pipeline/roles 共用固定数据根，alias 不另建库。
- 提议 Markdown 权威 + Gateway 的逐项目迁移，验证 CLI/MCP/Mem0 旧 writer 隔离、按 owner 回滚及旧提案原代次对账。
- 将 Manager 权限模式审定、全部写入口门禁及 Git 仅长期 Markdown 审查放到 C，D 要求三端分别提交候选与真实召回证据。
- 定义 A Resolver → B 手动候选 → C file-first 迁移/检索 → D 原生验收的纵向切片，V2/V3 暂缓。
- 明确 B 独立执行 inbox-only preview/confirm 初始化、主根/alias 共根、重复初始化及 C 原位接手不丢/不重候选的 AC，不改变 A 的范围。
- 固定 B 候选身份 K，内容、sourceHash 和 extractorVersion 绑定 intentHash；同 K 同 intent 复用原 receipt、异 intent conflict，重提取显式生成新候选并保留 lineage。

这是设计提案；不在本次实现任何 capability，不改变现行主规范或运行时行为。

## Impact

- 设计证据：`docs/research/issue75-file-first-memory-design.md`。
- 提案能力：`file-first-project-memory`，后续实施前仍需人工审定细节和对应切片规范。
- 兼容约束：沿用 `internal/memory` owner、Gateway、现有 registry ID，保留 JSON/SQLite/Mem0 原有用户行为。
- 无业务代码、存储、Hook、外部依赖或全局配置变更；无自动合并。

Refs #75；路线图 #69/#7，兼容 #23/#56，仅继承 #35 的知识信任部分。
