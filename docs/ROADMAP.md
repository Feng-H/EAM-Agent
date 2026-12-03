# EAM-Agent 需求与架构演进路线图

本文档记录 2026-12-03 需求与架构评审后锁定的演进目标与分阶段实施清单。边界遵循 [ADR-0001](./adr/0001-eam-scope-not-mes.md)（只做 EAM，不做 MES）与 [ADR-0002](./adr/0002-equipment-lifecycle-and-agent-proposals.md)。

---

## P0：安全、权限与一致性基线修复（优先落地）

在新增功能前，先消除代码审计发现的越权、状态机绕过与半成品桩代码：

1. **RBAC 与多工厂隔离补全（`internal/authz` & `api/v1`）**
   - `internal/agent/policy/policy.go`：`ValidateScope` 改用 `FactoryIDs`（兼容 `user_factories` 多工厂授权），不再仅校验旧字段 `FactoryID`。
   - `api/v1/equipment.go`：统一 `supervisor` 写权限与路由一致；`GetEquipmentByQRCode`、`GetEquipmentQRCode`、`GetEquipmentStatistics` 及写操作补齐 `authz` 工厂隔离校验。
   - `api/v1/repair.go`：`AssignRepairOrder` 补齐角色校验（`admin`/`supervisor`/`engineer`）；`ListRepairOrders` 与 `GetRepairOrder` 补齐工厂隔离；统一使用 `handleServiceError`。
   - `api/v1/analytics.go`：`GetFailureAnalysis` 与 `GetTopFailureEquipment` 接入 `analyticsScope(c)`，禁止传 `nil` scope。
   - `api/v1/knowledge.go` & `manual.go`：补齐创建/更新/上传的角色校验。
   - `api/v1/auth.go`：`GetUsers` 按调用者工厂范围过滤（仅 `admin` 可查全局）；`UpdateUser` 同步更新 `user_factories`。
2. **消除 Agent 工具状态机绕过（`internal/agent/service/tools_dispatch.go`）**
   - `handleUpdateRepairProgress`、`handleReportRepair`、`handleCloseRepairOrder` 不再直接裸写 `RepairOrder` 表，统一经由 `RepairOrderService` / `repairflow.Next` 推进，保证设备状态与维修日志一致。
3. **事件推送与自学习半成品收口（`internal/agent/service/learning_push.go` & `controller/agent.go`）**
   - `Subscribe` 接收并持久化 `secret`；Webhook 投递使用 `HMAC-SHA256` 签名（`X-EAM-Signature`）。
   - `NotifyEvent` 支持按 `event_type`（`ng_inspection`、`repair_request`、`low_stock`、`predictive_maintenance`）真实分发，不再忽略事件类型。
   - 清理 `asyncCollectExperience` 空桩。
4. **AI 驾驶舱去硬编码 & Swagger 死路由清理**
   - `frontend/src/views/agent/ManagementAssistantView.vue`：设备工况面板改为从工厂设备列表/高风险设备动态选择，技能数与审计日期区间改为动态读取/默认近 30 天。
   - 移除 `backend/main.go` 中无 spec 的 `/swagger/*any` 死路由，统一以 [API_REFERENCE.md](./API_REFERENCE.md) 为唯一接口真源。

---

## P1：核心业务闭环与可控智能化

1. **多工厂与基地级权限扩展**
   - 支持 `engineer` / `supervisor` 绑定多个工厂或整个基地（Base），由 `internal/authz` 统一解析。
2. **自动派单与 SLA 超时升级**
   - 激活并完善 `RepairOrderService.AutoAssign`：优先指派设备绑定维修工 → 同工厂在手未完结工单最少的在岗维修工 → 无可用人则留 `pending` 进入人工调度池（支持按工厂开关）。
   - 新增按工单优先级配置的响应 SLA 与修复 SLA；后台定时检查超时工单并触发升级通知（先工厂工程师，再主管）。
3. **站内消息中心与统一事件分发**
   - 新增 `Notification` 模型与未读角标接口，PC 与 H5 均支持消息列表与点击直达；与飞书、Webhook 共用同一套事件分发管线。
4. **Agent 受控写操作提案（`AgentProposal`）**
   - 写类型 Agent Tool 生成持久化 `AgentProposal`（含动作类型、参数、关联 `Evidence`、过期时间与所需角色/工厂范围）并推送确认通知；授权用户确认后以确认人身份调用正式领域服务落库。

---

## P2：设备全生命周期与备件供应链闭环

1. **设备正交双状态与生命周期单据流**
   - 拆分 `Equipment.LifecyclePhase`（`commissioning` / `in_service` / `mothballed` / `scrapped`）与 `OperationalStatus`。
   - 新增设备验收、跨厂/跨车间调拨、封存/启封、报废审批单据与状态流转；封存或报废后自动暂停关联点检与保养计划生成。
2. **备件保养领用、低库存申购与跨厂调拨**
   - 保养任务执行支持记录备件消耗并扣减库存。
   - 新增 `SparePartRequisition`（`draft` → `pending_approval` → `ordered` → `received`），支持低库存自动/手工发起申购、主管/管理员审批、分批入库写 `SparePartTransaction`。
   - 新增跨厂备件调拨两步确认流（`shipped` → `received`）。
