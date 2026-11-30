# 已知问题与限制（2026-11-30）

本文件记录**已在代码中核实**、但尚未修复的问题。每条都给出验证方式，方便下次接手时确认是否仍然存在。修复后请直接删除对应条目。

| # | 问题 | 影响 | 验证方式 |
|---|---|---|---|
| 1 | 知识草稿、技能的审核/管理接口判断的是 `manager` 角色，而系统只有 `admin / supervisor / engineer / maintenance / operator` 五个角色（见 `internal/model/model.go`） | 除 `admin` 外，任何人都不能审核知识草稿或管理技能；前端相关按钮对 supervisor/engineer 可见但会 403 | `grep -n '"manager"' backend/internal/agent/controller/agent.go` |
| 2 | `RepairOrderService.AutoAssign` 未接入任何路由，且维修工列表是 `TODO`，`technicians` 始终为空 | 不会自动派单，只有人工派单可用 | `grep -rn AutoAssign backend/ --include=*.go` |
| 3 | 后端注册了 `/swagger/*any`，但仓库没有生成的 spec（`backend/docs` 不存在，main.go 未 import docs 包） | Swagger UI 没有接口定义；请以 [API 参考](./API_REFERENCE.md) 为准 | `git ls-files backend/docs` |
| 4 | 前端 Nginx `client_max_body_size` 为 10 MB | 超过 10 MB 的 PDF 手册上传返回 413 | `grep client_max_body_size frontend/nginx.conf` |
| 5 | `backend/ems-api` 是一个 42 MB 的已跟踪编译产物；Makefile 实际输出到 `bin/ems-api` | 仓库体积虚增，且该二进制不是任何构建脚本的产物 | `git ls-files -s backend/ems-api` |
| 6 | `docs/AGENT_INTEGRATION.md` 中部分示例（工具清单、目录结构）是节选，完整清单以代码与 [API 参考](./API_REFERENCE.md#12-agent-工具mcp-ready) 为准 | 文档可能与代码不完全同步 | 见 `backend/internal/agent/service/agent.go` 的 `toolRegistry.Register` |
| 7 | 种子账号和自助申请账号的 `must_change_password` 默认是 `true`（模型列默认值）；公开演示若不处理，访客首次登录会被强制改掉共享密码 | 演示环境需在种子后显式清标志（见 [部署手册 §11](./DEPLOYMENT.md#11-演示环境内部)）；生产环境应保留并要求改密 | `grep -n 'MustChangePassword' backend/internal/model/model.go` |
| 8 | H5 维修执行页 `ExecuteView.vue` 读 `route.params.orderId`，而 `TasksView.vue` 跳转传的是 `?orderId=`（query） | 手机端点维修任务后页面跳回工作台并报"服务器错误"；报修人无法在 H5 做确认 | `grep -n 'route.params.orderId\|orderId=' frontend/src/views/repair/ExecuteView.vue frontend/src/views/h5/TasksView.vue` |
| 9 | 工单列表对 `testing` 状态也显示"审核"按钮，但后端状态机只接受 `confirmed → audited` | 在"待测试"点审核会弹"非法状态流转: testing → audited"并返回 500；必须先由报修人确认 | `grep -n 'testing.*\\|.*confirmed' frontend/src/views/repair/OrderListView.vue` 与 [repairflow.go](../backend/internal/repairflow/repairflow.go) |

## 处理建议

1、2、8 属于功能缺口，建议分别开 issue：1 把 `manager` 改为 `supervisor`（或加入角色映射）；2 要么接上自动派单，要么明确从文档中移除该能力；8 把组件改为读 query（`route.query.orderId`）。
3、4、5 是工程卫生项，改动小、风险低。
6、7 属于文档与安全提醒，按本手册操作即可规避。
9 属于 UI 与状态机不一致：让 `审核` 按钮只在 `confirmed` 状态出现，避免用户撞到后端 500。

> 8、9 是在 2026-11-30 用真实浏览器操作演示站时发现的，截图与复现步骤见项目主页的 [图文操作指南](https://feng-h.github.io/eam-agent/guide/)。

> 历史评审报告（`agent_review_by_codex*.md`）已删除，原文仍可从 git 历史找回；本文件只保留当前仍成立、且已核实的条目。
