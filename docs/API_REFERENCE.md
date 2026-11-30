# API 参考

> 适用版本：v1.2（2026-11）
> Base URL：`https://<域名>/api/v1`
> 认证：JWT（Web/H5）或 API Key（外部 Agent）
> 相关：[MCP 接入](./MCP_GUIDE.md) · [Agent 集成](./AGENT_INTEGRATION.md) · [操作手册](./OPERATIONS_MANUAL.md)

---

## 1. 通用约定

### 1.1 认证

| 方式 | 请求头 | 适用 |
|---|---|---|
| JWT | `Authorization: Bearer <token>` | Web / H5 |
| API Key | `X-API-KEY: ems_...` 或 `Authorization: Bearer ems_...` | 外部 Agent |

API Key 的权限 = 生成者的角色 + 工厂 + 密钥自身的 Scopes / 频控。

### 1.2 响应与错误

普通接口：

```json
{ "error": "message" }
```

Agent 接口使用统一信封：

```json
{
  "success": false,
  "trace_id": "trace-...",
  "error": { "code": "FORBIDDEN", "message": "..." }
}
```

常见状态码：`200` 成功、`400` 参数错误、`401` 未认证、`403` 无权限/越界、`404` 不存在、`409` 冲突、`429` 频控、`500` 服务端错误。

### 1.3 分页与时间

- 分页参数：`page`（从 1 开始）、`page_size`（默认 20，部分接口上限 100）。
- 列表返回：`{ "total": 0, "items": [] }`。
- 日期参数：`date_from` / `date_to`，格式 `YYYY-MM-DD`。
- 时间字段：RFC3339。

---

## 2. 认证与账号

| 方法 | 路径 | 说明 | 认证 |
|---|---|---|---|
| POST | `/auth/login` | 用户名密码登录，返回 token 与 `must_change_password` | 无 |
| POST | `/auth/refresh` | 刷新 token | 无 |
| POST | `/auth/apply` | 在线申请账号（仅 operator / maintenance） | 无 |
| GET | `/auth/me` | 当前用户与工厂列表 | JWT |
| POST | `/auth/change-password` | 修改密码（新密码 ≥ 6 位） | JWT |
| POST | `/auth/bind-lark` | 绑定飞书 OpenID | JWT |
| GET/PUT | `/auth/lark-config` | 读取/保存个人飞书机器人配置 | JWT |
| GET/POST | `/auth/apikeys` | 列出 / 创建 API Key | JWT |
| DELETE | `/auth/apikeys/:id` | 删除 API Key | JWT |

登录请求：

```json
{ "username": "admin", "password": "admin123" }
```

登录响应（节选）：

```json
{
  "token": "eyJ...",
  "expire_at": 1790000000,
  "must_change_password": false,
  "user_info": { "id": 1, "username": "admin", "role": "admin", "factory_ids": [] }
}
```

创建 API Key（节选）：

```json
{
  "name": "报表机器人",
  "scopes": ["read:equipment", "read:repair"],
  "expires_in_days": 90,
  "rate_limit": 60
}
```

明文密钥只在创建响应里出现一次。

---

## 3. 组织与用户

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | `/organization/bases` | 基地列表 | 登录 |
| GET | `/organization/factories` | 工厂列表 | 登录 |
| GET | `/organization/workshops` | 车间列表（可按 `factory_id`） | 登录 |
| POST/PUT/DELETE | `/organization/bases[/:id]` | 基地维护 | admin |
| POST/PUT/DELETE | `/organization/factories[/:id]` | 工厂维护 | admin |
| POST/PUT/DELETE | `/organization/workshops[/:id]` | 车间维护 | admin |
| GET | `/users` | 用户列表 | 登录 |
| POST | `/users` | 创建用户 | admin |
| GET | `/users/applications` | 待审批申请 | admin |
| PUT | `/users/:id` | 修改用户 | admin |
| PUT | `/users/:id/approve` | 审批通过/驳回 | admin |
| PUT | `/users/:id/factories` | 设置用户可访问工厂 | admin |

---

## 4. 设备台账

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | `/equipment` | 分页列表 | 登录 |
| GET | `/equipment/statistics` | 状态统计 | 登录 |
| GET | `/equipment/types` | 设备类型列表 | 登录 |
| GET | `/equipment/:id` | 设备详情 | 登录 |
| GET | `/equipment/:id/qrcode` | 二维码（Base64 PNG） | 登录 |
| GET | `/equipment/qr/:code` | 按二维码编码查设备 | 登录 |
| POST/PUT/DELETE | `/equipment[/:id]` | 新增/编辑/删除 | admin、engineer |
| POST/PUT/DELETE | `/equipment/types[/:id]` | 类型维护 | admin、engineer |
| POST | `/equipment/:id/scrap` | 报废 | admin、engineer |
| POST | `/equipment/:id/seal` | 封存（状态置 stopped） | admin、engineer |
| POST | `/equipment/:id/enable` | 启用（状态置 running） | admin、engineer |

列表查询参数：`page`、`page_size`、`code`、`name`、`type_id`、`factory_id`、`workshop_id`、`status`。

设备状态：`running` / `stopped` / `maintenance` / `scrapped`。

设备对象还包含 `position_x` / `position_y`（产线布局看板上的摆放坐标，`0,0` 表示未设置，界面会自动排布）。创建/更新设备时可写入这两个字段；布局看板拖拽保存走的就是 `PUT /equipment/:id`。

---

## 5. 点检

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | `/inspection/templates` | 模板列表 | 登录 |
| GET | `/inspection/templates/:id` | 模板详情（含检查项） | 登录 |
| POST/PUT/DELETE | `/inspection/templates[/:id]` | 模板维护 | admin、engineer |
| POST/PUT/DELETE | `/inspection/items[/:id]` | 检查项维护 | admin、engineer |
| GET | `/inspection/tasks` | 任务列表（status/date_from/date_to/assigned_to） | 登录 |
| GET | `/inspection/tasks/:id` | 任务详情 | 登录 |
| GET | `/inspection/my-tasks` | 我的任务 | 登录 |
| GET | `/inspection/my-stats` | 我的统计 | 登录 |
| GET | `/inspection/statistics` | 全局统计 | 登录 |
| POST | `/inspection/start` | 扫码开始点检 | 登录 |
| POST | `/inspection/complete` | 提交点检结果 | 登录 |

开始点检：

```json
{
  "equipment_id": 1024,
  "qr_code": "QR-EQ-1024",
  "latitude": 31.2989,
  "longitude": 120.5853,
  "timestamp": 1790000000
}
```

`equipment_id` 与 `qr_code` 必须匹配；`latitude/longitude` 可选但建议传。

提交点检：

```json
{
  "task_id": 88,
  "records": [
    { "item_id": 1, "result": "OK" },
    { "item_id": 2, "result": "NG", "remark": "异响", "photos": ["/uploads/a.jpg"] }
  ],
  "latitude": 31.2989,
  "longitude": 120.5853
}
```

响应返回 `ok_count` / `ng_count` / `ng_items`。**存在 NG 时后端自动创建 `pending` 维修工单。**

---

## 6. 维修

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | `/repair/orders` | 工单列表（status/priority/assigned_to/date_from/date_to） | 登录 |
| POST | `/repair/orders` | 创建报修 | 登录 |
| GET | `/repair/orders/:id` | 工单详情（含日志） | 登录 |
| POST | `/repair/orders/:id/assign` | 派单 | 登录（按组织约定） |
| POST | `/repair/orders/:id/start` | 开始维修（可带 GPS） | 登录 |
| POST | `/repair/orders/:id/update` | 提交维修结果 | 登录 |
| POST | `/repair/orders/:id/confirm` | 报修人确认/驳回 | 登录 |
| POST | `/repair/orders/:id/audit` | 审核（通过即关单） | admin、engineer、supervisor |
| GET | `/repair/my-tasks` | 我的维修任务 | 登录 |
| GET | `/repair/my-stats` | 我的统计 | 登录 |
| GET | `/repair/statistics` | 全局统计 | 登录 |

创建报修：

```json
{
  "equipment_id": 1024,
  "fault_description": "主轴异响并伴随温升",
  "fault_code": "E-301",
  "priority": 1,
  "photos": ["/uploads/f.jpg"]
}
```

提交维修结果：

```json
{
  "solution": "更换主轴轴承并补充润滑脂，试运行 30 分钟正常",
  "spare_parts": "深沟球轴承 6205 x2",
  "actual_hours": 3.5,
  "spare_part_cost": 320,
  "labor_cost": 280,
  "other_cost": 0,
  "downtime_loss": 1200,
  "next_status": "testing"
}
```

`next_status` 只接受 `testing`（等待报修人确认）或 `confirmed`（直接进入待审核）。

确认：

```json
{ "accepted": true, "comment": "试机正常", "photos": [] }
```

审核：

```json
{ "approved": true, "comment": "费用合理", "actual_hours": 3.5, "spare_part_cost": 320 }
```

> 状态机见 [操作手册 5.1](./OPERATIONS_MANUAL.md#51-七态流程图)。非法跳转返回 500/400 与错误信息，不会写库。

---

## 7. 保养

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET/POST | `/maintenance/plans` | 计划列表 / 新建 | GET 登录，POST admin、engineer |
| POST | `/maintenance/items` | 新增计划项 | admin、engineer |
| POST | `/maintenance/tasks/generate` | 按周期生成任务 | admin、engineer |
| GET | `/maintenance/tasks` | 任务列表 | 登录 |
| GET | `/maintenance/tasks/:id` | 任务详情 | 登录 |
| GET | `/maintenance/my-tasks` | 我的任务 | 登录 |
| POST | `/maintenance/start` | 开始保养（GPS） | 登录 |
| POST | `/maintenance/complete` | 提交保养结果 | 登录 |
| GET | `/maintenance/statistics` | 统计 | 登录 |

`start` / `complete` 的请求结构与点检一致（`task_id` + `records`）。NG 同样自动报修。

---

## 8. 备件

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | `/spareparts` | 备件目录 | 登录 |
| POST/PUT/DELETE | `/spareparts[/:id]` | 目录维护 | POST/PUT admin、engineer；DELETE admin |
| GET | `/spareparts/inventory` | 工厂库存 | 登录 |
| POST | `/spareparts/stock-in` | 入库 | admin、engineer |
| POST | `/spareparts/stock-out` | 出库 | 登录 |
| GET | `/spareparts/alerts` | 低库存预警 | 登录 |
| GET | `/spareparts/consumptions` | 消耗记录 | 登录 |
| POST | `/spareparts/consumptions` | 记录消耗 | 登录 |
| GET | `/spareparts/statistics` | 统计 | 登录 |

入库 / 出库：

```json
{ "spare_part_id": 12, "factory_id": 1, "quantity": 5, "remark": "月度补货" }
```

出库可带 `order_id`（维修工单）或 `task_id`（保养任务），用于成本归集；数量不得超过库存。

---

## 9. 统计分析

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/analytics/dashboard` | 驾驶舱概览（设备、MTTR/MTBF、可用率、完成率、待办） |
| GET | `/analytics/mttr-mtbf` | MTTR / MTBF |
| GET | `/analytics/trends` | 任务趋势 |
| GET | `/analytics/failures` | 故障分析 |
| GET | `/analytics/top-failures` | TOP 故障设备 |
| GET | `/analytics/rankings/mtbf` | MTBF 排名 |
| GET | `/analytics/rankings/downtime` | 停机损失排名 |
| GET | `/analytics/rankings/performance` | 可用性表现排名 |

工厂范围来自登录用户（支持多工厂）。管理员可显式传 `factory_ids`（逗号分隔）筛选。

成功的统计 GET 会被 Redis 缓存 **30 秒**（响应头 `X-Analytics-Cache: HIT|MISS`）：缓存键由接口名、**解析后的工厂集合**、非工厂查询参数（如 `limit`、`start_date`）与时间桶组成，不同勾选组合不会互串数据；错误响应（400/401/403/500）不缓存。Redis 不可用时自动退化为直查数据库。因此驾驶舱数字可能最多滞后 30 秒。

---

## 10. 知识库

| 方法 | 路径 | 说明 | 角色 |
|---|---|---|---|
| GET | `/knowledge` | 文章列表 | 登录 |
| GET | `/knowledge/search` | 关键字检索 | 登录 |
| GET | `/knowledge/:id` | 详情 | 登录 |
| POST/PUT/DELETE | `/knowledge[/:id]` | 维护 | 登录（建议 engineer） |
| POST | `/knowledge/convert-repair` | 从工单转知识 | 登录 |
| POST | `/knowledge/manual/upload` | 上传 PDF 手册并分片 | 登录 |

上传限制：前端 Nginx 默认 **50 MB**（`client_max_body_size`），超限返回 413；外层反向代理如另有更小限制需同步调整。解析异步进行。

---

## 11. 智能助手

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/agent/chat` | 多轮对话 |
| POST | `/agent/analyze` | 通用分析 |
| POST | `/agent/maintenance/recommend` | 保养推荐 |
| POST | `/agent/audit/repair` | 维修审计 |
| POST | `/agent/audit/maintenance` | 保养审计 |
| GET | `/agent/equipment/:id/prediction` | RUL / TCO / 亚健康 / 退役 |
| GET | `/agent/conversations` | 会话列表 |
| GET | `/agent/conversations/:id` | 会话详情 |
| GET | `/agent/sessions` | 分析会话 |
| GET | `/agent/artifacts/:id` | 分析产物 |
| GET | `/agent/skills` | 技能列表 |
| POST/PUT | `/agent/skills[/:id]` | 技能维护 |
| GET | `/agent/knowledges` | 知识草稿（`status`、`query`、`equipment_type_id`） |
| PUT | `/agent/knowledge/:id/status` | 审核知识草稿 |
| POST | `/agent/subscribe` | 创建事件订阅 |
| GET | `/agent/subscriptions` | 订阅列表 |

对话请求：

```json
{ "message": "3 号车间哪台设备最该大修？", "session_id": 0 }
```

响应包含回答、`trace_id`、证据卡片与会话 ID。

> 知识草稿列表当前仅 `admin` 可访问（控制器判断 `admin` / `manager`，而 `manager` 不是系统角色）。

---

## 12. Agent 工具（MCP-Ready）

| 方法 | 路径 | 认证 |
|---|---|---|
| GET | `/agent/tools` | JWT 或 API Key |
| POST | `/agent/tools/call` | JWT 或 API Key |
| GET | `/agent/mcp/sse` | API Key（SSE 会话） |
| POST | `/agent/mcp/message` | API Key |
| GET | `/mcp/sse`、POST | `/mcp/message`（等价别名） |

调用：

```json
{ "name": "get_equipment_health", "arguments": { "equipment_id": 1024 } }
```

### 12.1 工具清单（19 个）

| 工具 | 用途 | 必填参数 | Scope |
|---|---|---|---|
| `search_equipment` | 按名称/编码/型号检索设备 | `keyword` | `read:equipment` |
| `get_equipment_profile` | 设备档案与规格 | `equipment_id` | `read:equipment` |
| `get_equipment_financials` | 原值、残值、停机损失 | `equipment_id` | `read:equipment` |
| `get_equipment_health` | 健康评分 + RUL | `equipment_id` | `read:equipment` / `read:prediction` |
| `predict_remaining_life` | RUL 预测 | `equipment_id` | `read:prediction` |
| `detect_symptoms` | 亚健康征兆 | `equipment_id` | `read:prediction` |
| `get_tco_analysis` | TCO 分析 | `equipment_id` | `read:equipment` / `read:repair` |
| `get_retirement_recommendation` | 退役/更新建议 | `equipment_id` | `read:equipment` / `read:prediction` |
| `get_failure_stats` | 故障频率、MTTR、MTBF | `equipment_id` | `read:repair` |
| `get_failure_distribution` | 按设备类型的故障分布 | `equipment_type_id` | `read:repair` |
| `get_repair_costs` | 累计维修成本 | `equipment_id` | `read:repair` |
| `get_cost_analysis` | 同上（别名） | `equipment_id` | `read:repair` |
| `report_repair` | 创建报修工单 | `equipment_id`、`fault_description` | `write:repair` |
| `update_repair_progress` | 记录维修进度 | `order_id`、`progress_note` | `write:repair` |
| `close_repair_order` | 结案关单（按状态机） | `order_id`、`solution` | `write:repair` |
| `get_maintenance_compliance` | 点检/保养依从性 | `equipment_id` | `read:maintenance` |
| `get_spare_part_inventory` | 工厂备件余量与预警 | `spare_part_id` | `read:sparepart` |
| `search_manual_knowledge` | 知识库 + 手册混合检索 | `query` | `read:knowledge` |
| `sql_data_analyst` | 只读 SQL（自动工厂隔离） | `sql_query` | `read:all` |

> 工具表以代码 `backend/internal/agent/service/agent.go` 的注册为准；新增工具请同步本表与 [MCP_GUIDE.md](./MCP_GUIDE.md)。

### 12.2 Scopes

`read:equipment`、`read:repair`、`read:maintenance`、`read:sparepart`、`read:knowledge`、`read:prediction`、`read:all`、`write:repair`。

一个工具声明多个 Scope 时，密钥命中其中任意一个即可。

---

## 13. 飞书与系统

| 方法 | 路径 | 说明 | 认证 |
|---|---|---|---|
| POST | `/lark/webhook` | 飞书事件回调（全局） | 签名校验 |
| POST | `/lark/webhook/:user_id` | 按用户路由的机器人回调 | 签名校验 |
| GET/HEAD | `/health` | 健康检查 | 无 |

---

## 14. 调用示例

```bash
BASE=https://ems.example.com/api/v1

# 1) 登录拿 token
TOKEN=$(curl -s -X POST $BASE/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' | jq -r .token)

# 2) 查设备
curl -s "$BASE/equipment?page=1&page_size=5&status=running" \
  -H "Authorization: Bearer $TOKEN" | jq

# 3) 报修
curl -s -X POST "$BASE/repair/orders" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"equipment_id":1024,"fault_description":"主轴异响","priority":1}' | jq

# 4) 外部 Agent 调工具
curl -s -X POST "$BASE/agent/tools/call" \
  -H "X-API-KEY: ems_xxx" -H 'Content-Type: application/json' \
  -d '{"name":"get_equipment_health","arguments":{"equipment_id":1024}}' | jq
```

> 仓库当前的 Swagger 只保留了 `/swagger/*` 路由，未生成 spec 文件；以本文档与实际路由为准。
