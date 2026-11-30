# Proposed design boundary

详细设计、证据、方案比较、Resolver 算法、迁移与风险见
[设计对照文档](../../../docs/research/issue75-file-first-memory-design.md)。

## Decisions proposed for review

1. 扩展现有 ProjectRegistry 为多 root/namespace 映射，保留旧 ID。可信 Resolver 先按完整边界判归属再授权；无权/失效子 root 不回退父项目，拒绝结果不暴露子项目元数据。
2. A 接入既有 canonical、pipeline、roles 与原生证据入口；区分匹配 root、固定 pipelineRoot 和原会话 CWD，alias 不另建工作流库，普通读不初始化。
3. Markdown 经明确迁移后作为该项目唯一 canonical backend。C 必须证明 CLI/MCP 旧句柄、旧配置及 Mem0 旧凭据停写，不能仅依赖 registry revision/新文件锁；回滚按 owner 校验恢复，保留其他 owner 的新数据和绑定。
4. 未验证来源、普通发布确认和显式事实验证分开。声明和 Agent 内容不能授予权限。
5. 先 A/B/C/D 纵向交付并真实验收，再评估 V2 Hook 和 V3 索引；非确定性提取必须先定义可重复 eval。
6. 现有 SQLite 包含独立业务状态，不能视为可丢弃索引；旧 publishing/reconcile_required 按原发布代次/receipt 对账，缺证据则人工处理，不能只查新 current 或自动重放。
7. C 启用前审定 Manager 强制权限或明确接受 cooperative-only 与 #69 的验收差异，覆盖全部 mutation 和 legacy accept 入口，并验证 Git 仅跟踪人工选择的长期 Markdown。D 固定版本证明 Codex/Claude/Hermes 各自候选提交及新 Claude 复述/出处、Hermes 同记录召回。
8. B 自行提供操作员 preview/confirm 的 inbox-only 初始化：A 的 memoryRoot 可缺省，B 确认唯一根并只创建候选/私有状态，不启用 Markdown 或切换 provider；主根与 alias 共 inbox，重复 init 返回原 receipt，异根竞争/失效/中断 fail closed。C 冻结 capture 后原位接手，保留所有候选、intent、receipt 与审核状态；接手 AC 在 C 执行，不反向阻塞 B 或 A。
9. B 的稳定候选主键为 (projectID, runtime, nativeRunID, candidateID)，sourceHash/extractorVersion 只参与涵盖完整内容与来源的版本化 intentHash。授权重试同 K 同 intent 返回原提交 receipt，同 K 异 intent conflict；显式重提取分配新 candidateID/revises。提交 envelope/receipt 原子发布、丢响应/崩溃按原 K 对账，候选提交与 C 的 canonical 发布 receipt 分开。

## Implementation status

本提案的所有 SHALL 均为未来切片的审查/验收要求，不表示已实施；任务清单只记录本次设计交付。
主规范和现有行为不在此 PR 中改写。适用的 existing specs/test evidence、版本与平台未验证项见设计文档。
