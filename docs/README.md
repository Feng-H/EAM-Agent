# 文档索引

EAM-Agent 的全部长期文档都在本目录。历史设计稿、旧部署说明与已完成的规划已删除（仍可在 git 历史中找回），这里只保留与当前代码一致的文档。

## 按读者找

| 你是 | 先读 | 再读 |
|---|---|---|
| 第一次部署 / 实施 | [部署与运维](./DEPLOYMENT.md) | [系统操作手册](./OPERATIONS_MANUAL.md) |
| 现场操作工 / 维修工 | [操作手册 2–7 章](./OPERATIONS_MANUAL.md) | [FAQ](./OPERATIONS_MANUAL.md#14-常见问题-faq) |
| 设备主管 / 管理层 | [操作手册 8 章：驾驶舱](./OPERATIONS_MANUAL.md#8-统计分析管理驾驶舱) | [术语表](../GLOSSARY.md) |
| 对接外部 Agent | [MCP 接入指南](./MCP_GUIDE.md) | [Agent 集成](./AGENT_INTEGRATION.md)、[API 参考](./API_REFERENCE.md) |
| 二次开发 | [开发规范](../AGENTS.md) | [Agent 架构](./AGENT_ARCHITECTURE.md)、[API 参考](./API_REFERENCE.md) |
| 改了这个仓库的 AI Agent | [AGENTS.md](../AGENTS.md) | [GLOSSARY.md](../GLOSSARY.md) |

## 文档清单

| 文档 | 内容 | 维护时机 |
|---|---|---|
| [OPERATIONS_MANUAL.md](./OPERATIONS_MANUAL.md) | 系统操作手册：角色、双端、各模块操作步骤、端到端演练、FAQ | 功能或界面变化时 |
| [DEPLOYMENT.md](./DEPLOYMENT.md) | 部署与运维：架构、环境变量、反向代理、备份恢复、升级、排障、发布清单 | 部署方式或配置项变化时 |
| [API_REFERENCE.md](./API_REFERENCE.md) | REST API、认证、分页、角色要求、19 个 Agent 工具与 Scope | 路由或工具变化时 |
| [MCP_GUIDE.md](./MCP_GUIDE.md) | MCP 客户端接入：SSE / stdio、客户端配置、调用示例 | 协议或接入方式变化时 |
| [AGENT_INTEGRATION.md](./AGENT_INTEGRATION.md) | Agent 平台集成详解：工具发现、API Key、Webhook、RAG、Skill | Agent 能力变化时 |
| [AGENT_ARCHITECTURE.md](./AGENT_ARCHITECTURE.md) | Agent 子系统架构：双路径、工具注册表、技能、反思学习 | 架构调整时 |
| [../GLOSSARY.md](../GLOSSARY.md) | 领域词汇（代码/提交/评审统一用词） | 出现新概念时 |
| [KNOWN_ISSUES.md](./KNOWN_ISSUES.md) | 已核实但未修复的问题与验证方式 | 修复后删除条目 |
| [adr/0001-eam-scope-not-mes.md](./adr/0001-eam-scope-not-mes.md) | 为什么 EAM 不扩展成 MES；生产系统另开项目 | 范围边界变化时 |
| [adr/0002-equipment-lifecycle-and-agent-proposals.md](./adr/0002-equipment-lifecycle-and-agent-proposals.md) | 设备正交双状态与 Agent 提案人工确认架构决策 | 状态机或 Agent 写边界变化时 |
| [ROADMAP.md](./ROADMAP.md) | P0–P2 需求、架构演进路线图与验收标准 | 里程碑推进时 |
| [EXCAVATOR_DEMO.md](./EXCAVATOR_DEMO.md) | 挖机生产线调研与 demo 数据映射（设备视角，非 MES） | 产线 demo 变化时 |
| [../CHANGELOG.md](../CHANGELOG.md) | 版本变更 | 每次发布 |
| [../AGENTS.md](../AGENTS.md) | AI Agent 开发规约与工程门禁 | 流程变化时 |

## 约定

1. **单一事实来源**：同一事实只写一处，其他文档链接过去。
2. **写当前状态**：文档描述"现在是什么"，不写"曾经计划什么"；计划与过程留在 Issue / PR。
3. **可执行**：命令、路径、按钮名必须与实际一致，改代码时顺手改文档。
4. **不归档旧稿**：过时文档直接删除，git 历史就是归档。

## 快速验证文档是否过期

```bash
# 路由是否还在
grep -n "router.Group\|GET(\|POST(" backend/main.go

# 工具数量与 Scope
grep -n "toolRegistry.Register" backend/internal/agent/service/agent.go | wc -l

# 前端菜单与角色
sed -n '1,260p' frontend/src/router/index.ts
```
