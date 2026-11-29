# Proposed design boundary

详细设计、证据、方案比较、Resolver 算法、迁移与风险见
[设计对照文档](../../../docs/research/issue75-file-first-memory-design.md)。

## Decisions proposed for review

1. 先扩展现有 ProjectRegistry 为明确版本的多 root/namespace 映射，保留旧稳定 ID；capture/recall 共用目标路径解析。
2. Markdown 经明确迁移后作为该项目唯一 canonical backend，现有 Gateway 保留 exact owner 和确认边界。
3. 现有 SQLite 数据库包含独立业务状态，不能视为可丢弃 FTS 索引；现有 JSON/Mem0 不自动删除或双写。
4. 未验证来源、普通发布确认和显式事实验证分开。声明和 Agent 内容不能授予权限。
5. 先 A/B/C/D 纵向交付并真实验收，再评估 V2 Hook 和 V3 索引；非确定性提取必须先定义可重复 eval。

## Implementation status

本提案的所有 SHALL 均为未来切片的审查/验收要求，不表示已实施；任务清单只记录本次设计交付。
主规范和现有行为不在此 PR 中改写。适用的 existing specs/test evidence、版本与平台未验证项见设计文档。
