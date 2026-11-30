# 已知问题与限制（2026-11-30）

本文件记录**已在代码中核实**、且**当前仍存在**的问题。每条都给出验证方式，方便下次接手时确认是否仍然存在。修复后移到文末"已修复"段落，不要留在表里。

| # | 问题 | 影响 | 验证方式 |
|---|---|---|---|
| 1 | `RepairOrderService.AutoAssign` 未接入任何路由，且维修工列表是 `TODO`，`technicians` 始终为空 | 不会自动派单，只有人工派单可用 | `grep -rn AutoAssign backend/ --include=*.go` |
| 2 | 后端注册了 `/swagger/*any`，但仓库没有生成的 spec（`backend/docs` 不存在，main.go 未 import docs 包） | Swagger UI 没有接口定义；请以 [API 参考](./API_REFERENCE.md) 为准 | `git ls-files backend/docs` |
| 3 | `docs/AGENT_INTEGRATION.md` 中部分示例（工具清单、目录结构）是节选，完整清单以代码与 [API 参考](./API_REFERENCE.md#12-agent-工具mcp-ready) 为准 | 文档可能与代码不完全同步 | 见 `backend/internal/agent/service/agent.go` 的 `toolRegistry.Register` |
| 4 | 种子账号和自助申请账号的 `must_change_password` 默认是 `true`（模型列默认值） | 公开演示需在种子后显式清标志（见 [部署手册 §11](./DEPLOYMENT.md#11-演示环境内部)）；生产环境应保留并要求改密 | `grep -n 'MustChangePassword' backend/internal/model/model.go` |
| 5 | 首页的设备总数卡片走 `/equipment/statistics`，未做工厂过滤；台账列表和管理驾驶舱是过滤的 | 单工厂用户首页看到的是全局数字（例如挖掘机 demo 主管首页显示 135，台账只有 35） | `grep -n 'func GetEquipmentStatistics' -A 3 backend/api/v1/equipment.go` |

## 说明

- 1 是**未实现的功能**，不是缺陷：当前流程由工程师/主管/管理员人工派单。要上自动派单需要单独设计维修工负载与技能匹配。
- 2 不影响 API 使用，仓库已有完整的 Markdown API 参考。
- 3 是文档精度问题，不影响运行。
- 4 是刻意的安全默认，不是缺陷。

## 已修复（2026-11-30）

| 原编号 | 问题 | 修复 |
|---|---|---|
| 原 #1 | 知识草稿/技能接口判断 `manager` 角色（系统中不存在） | 改为 `supervisor`，主管现在可以审核知识草稿与管理技能 |
| 原 #4 | 前端 Nginx 上传上限 10 MB | 提高到 50 MB（外层反向代理仍需按部署手册同步调整） |
| 原 #5 | 仓库跟踪了 42 MB 的编译产物 `backend/ems-api` | 已从 git 删除，构建产物统一走 `bin/` |
| 原 #8 | H5 维修执行页读 `route.params.orderId`，而任务页传 query | 兼容 `?orderId=` 与路径参数，页面可正常打开工单 |
| 原 #9 | 工单列表对 `testing` 也显示"审核"，点击会撞状态机 500 | 审核按钮只在 `confirmed` 状态出现 |

> 历史评审报告（`agent_review_by_codex*.md`）已删除，原文仍可从 git 历史找回。图文操作指南见 https://feng-h.github.io/eam-agent/guide/ 。
