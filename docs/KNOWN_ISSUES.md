# 已知问题与限制（2026-12-03）

本文件记录**已在代码中核实**、且**当前仍存在**的问题。每条都给出验证方式，方便下次接手时确认是否仍然存在。修复后移到文末“已修复”段落，不要留在表里。

| # | 问题 | 影响 | 验证方式 |
|---|---|---|---|
| 1 | `docs/AGENT_INTEGRATION.md` 中部分示例（工具清单、目录结构）是节选，完整清单以代码与 [API 参考](./API_REFERENCE.md#12-agent-工具mcp-ready) 为准 | 文档可能与代码不完全同步 | 见 `backend/internal/agent/service/agent.go` 的 `toolRegistry.Register` |
| 2 | 种子账号和自助申请账号的 `must_change_password` 默认是 `true`（模型列默认值） | 公开演示需在种子后显式清标志（见 [部署手册 §11](./DEPLOYMENT.md#11-演示环境内部)）；生产环境应保留并要求改密 | `grep -n 'MustChangePassword' backend/internal/model/model.go` |
| 3 | P1/P2 新能力的前端界面尚未全部上线（当前仅后端 API 就绪：PC `AgentProposal` 确认台、工厂 `auto_assign_enabled` 开关与工单 SLA 展示、H5 消息中心、生命周期审批页、备件申购/跨厂调拨页面与保养领用备件） | 需通过 API 或后续 Stage 2/3 前端 PR 补齐 | 见 `frontend/src/api/` 与 [演进路线图](./ROADMAP.md) |

## 说明

- 1 是文档精度问题，不影响运行。
- 2 是刻意的安全默认，不是缺陷。
- 3 将按先 P1 前端、再 P2 前端的节奏分批补齐。

## 已修复

| 原编号 | 问题 | 修复 |
|---|---|---|
| 原 #1 (2026-11-30) | 知识草稿/技能接口判断 `manager` 角色（系统中不存在） | 改为 `supervisor`，主管现在可以审核知识草稿与管理技能 |
| 原 #4 (2026-11-30) | 前端 Nginx 上传上限 10 MB | 提高到 50 MB（外层反向代理仍需按部署手册同步调整） |
| 原 #5 (2026-11-30) | 仓库跟踪了 42 MB 的编译产物 `backend/ems-api` | 已从 git 删除，构建产物统一走 `bin/` |
| 原 #8 (2026-11-30) | H5 维修执行页读 `route.params.orderId`，而任务页传 query | 兼容 `?orderId=` 与路径参数，页面可正常打开工单 |
| 原 #9 (2026-11-30) | 工单列表对 `testing` 也显示“审核”，点击会撞状态机 500 | 审核按钮只在 `confirmed` 状态出现 |
| P0 #2 (2026-11-30) | 后端注册了无 spec 的 `/swagger/*any` 死路由 | 已移除该死路由，统一以 [API 参考](./API_REFERENCE.md) 为唯一真源 |
| P0 #5 (2026-11-30) | `/equipment/statistics` 未做工厂过滤 | 已接入 `authz.Resolve` 工厂作用域过滤 |
| 旧 #1 (2026-12-03) | `RepairOrderService.AutoAssign` 未接入任何路由，且维修工列表为 `TODO` | 已实现在岗维修工负载分配并在 `CreateOrder`（受 `Factory.AutoAssignEnabled` 控制）及 `POST /api/v1/repair/orders/auto-assign` 接入 |

> 历史评审报告（`agent_review_by_codex*.md`）已删除，原文仍可从 git 历史找回。图文操作指南见 https://feng-h.github.io/eam-agent/guide/ 。
