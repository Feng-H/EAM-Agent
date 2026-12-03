# EAM-Agent · 设备管理系统

面向集团多工厂的设备全生命周期管理平台：台账 → 点检 → 维修 → 保养 → 备件 → 知识 → 分析，并提供 **MCP-Ready 的 Agent 能力底座**。

- 后端：Go 1.24 + Gin + GORM + PostgreSQL 15 + Redis 7
- 前端：Vue 3 + TypeScript + Vite 7；PC 用 Element Plus，手机用 Vant 4
- 部署：Docker Compose + Nginx（单机可跑，多厂隔离内置）
- 许可：GPL-3.0（见 [LICENSE](./LICENSE)）

> **在线演示已下线**。此前部署的是存储模式重构前的旧构建，与当前代码不一致。需要演示环境时按 [部署手册 §11](./docs/DEPLOYMENT.md#11-演示环境内部) 从已合并的 `main` 重新构建。

---

## 能做什么

| 模块 | 关键能力 |
|---|---|
| 设备台账 | 基地/工厂/车间三级组织、车间平面图（`/layout`）、二维码、财务字段、**正交生命周期审批**（验收/调拨/封存/启封/报废） |
| 点检 | 类型模板、周期任务、扫码 + GPS 执行、NG **自动报修**（封存/报废设备自动跳过） |
| 维修 | **七态闭环**（待派单→已派单→维修中→待测试→待审核→已审核→已关闭）、**规则自动派单**、**SLA 超时升级**、备件成本、一键转知识库 |
| 保养 | 一级/二级计划、按周期生成任务、现场执行、**领用备件扣减**、NG 自动报修 |
| 备件 | 目录、按工厂库存、出入库流水、安全库存预警、**备件申购审批入库**、**跨厂两步调拨**、工单消耗归集 |
| 分析 | 管理驾驶舱：MTTR/MTBF、可用率、完成率、故障 TOP、可靠性排名、30 天趋势、多工厂/基地筛选 |
| 知识库 | 故障→原因→方案文章、检索、PDF 手册上传与分片、混合 RAG（专家 1.0 / 手册 0.8） |
| AI 助手 | 多轮对话、技能 SOP、维修/保养审计、RUL/TCO/亚健康/退役评估、证据链、**动态工况面板**、知识草稿审核 |
| Agent 平台 | MCP 工具发现与调用、哈希 API Key + Scope + 频控、**HMAC-SHA256 签名 Webhook**、**Human-in-the-loop 提案确认**、站内消息中心 |
| 飞书 | 每用户独立机器人、Webhook 校验、账号绑定、对话转 Agent |

## 角色

`operator`(1) < `maintenance`(2) < `engineer`(3) < `supervisor`(4) < `admin`(5)

等级决定能做什么，工厂归属决定能看哪些数据；`admin` 全局可见。详见 [操作手册 §1](./docs/OPERATIONS_MANUAL.md#1-系统概览)。

---

## 快速开始

### 方式一：Docker Compose（推荐）

```bash
git clone https://github.com/Feng-H/EAM-Agent.git
cd EAM-Agent

cp .env.example .env
# 必改：数据库密码 + JWT 密钥
sed -i "s/^EMS_DATABASE_PASSWORD=.*/EMS_DATABASE_PASSWORD=$(openssl rand -hex 16)/" .env
echo "EMS_JWT_SECRET=$(openssl rand -hex 32)" >> .env

docker compose up -d --build
```

访问 `http://<服务器IP>:3000`，默认账号 `admin / admin123`（**上线前必须改密**）。

首次启动自动建表并写入演示数据：1 基地 / 1 工厂 / 2 车间 / 5 类设备 / 20+ 备件 / 100 台设备 / 15 天以上历史。

### 方式二：本地开发

依赖 Go 1.24+、Node 20+、PostgreSQL 15、Redis 7。

```bash
docker compose up -d postgres redis
cd backend && go run main.go        # :8080
cd frontend && npm install && npm run dev   # :5173
```

或直接 `./start-dev.sh`（脚本会起容器、跑后端、跑前端并写日志）。

### 验证

```bash
curl -i http://localhost:3000/health
curl -X POST http://localhost:3000/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}'
```

---

## 文档

完整索引见 [docs/README.md](./docs/README.md)。

| 文档 | 内容 |
|---|---|
| [系统操作手册](./docs/OPERATIONS_MANUAL.md) | 各角色怎么用：登录、设备、点检、维修、保养、备件、驾驶舱、助手、飞书，含端到端演练与 FAQ |
| [部署与运维](./docs/DEPLOYMENT.md) | 架构与端口、环境变量、反向代理、备份恢复、升级、排障、发布清单 |
| [API 参考](./docs/API_REFERENCE.md) | REST 路由、认证、分页、角色要求、19 个 Agent 工具与 Scope |
| [MCP 接入](./docs/MCP_GUIDE.md) | Claude Desktop / Cursor 等客户端的 SSE 与 stdio 接入 |
| [Agent 集成](./docs/AGENT_INTEGRATION.md) | 工具发现、API Key 生命周期、Webhook、RAG、Skill |
| [Agent 架构](./docs/AGENT_ARCHITECTURE.md) | 双路径运行、工具注册表、技能系统、反思学习 |
| [GLOSSARY](./GLOSSARY.md) | 领域词汇：Base/Factory/Workshop、生命周期阶段 vs 运行状态、七态、SLA、Agent 提案… |
| [演进路线图](./docs/ROADMAP.md) | P0–P2 需求、架构演进与验收清单 |
| [ADR-0002](./docs/adr/0002-equipment-lifecycle-and-agent-proposals.md) | 设备正交双状态与 Agent 提案人工确认架构决策 |
| [已知问题](./docs/KNOWN_ISSUES.md) | 已核实但未修复的问题与验证方式 |
| [CHANGELOG](./CHANGELOG.md) | 版本变更 |
| [AGENTS.md](./AGENTS.md) | 开发规范、工程门禁、测试与 CI 约定 |

---

## 项目结构

```
EAM-Agent/
├── backend/
│   ├── api/v1/               HTTP handlers（Gin）
│   ├── internal/
│   │   ├── model/            30+ GORM 实体
│   │   ├── dto/              请求/响应 DTO
│   │   ├── service/          业务逻辑
│   │   ├── repository/       数据访问 + 种子数据
│   │   ├── repairflow/       七态维修状态机（唯一所有者）
│   │   ├── authz/            多工厂授权
│   │   ├── agent/            Agent 子系统（controller/service/analyzer/tool/policy）
│   │   ├── mcpdispatch/      JSON-RPC / MCP 协议分发
│   │   └── testdb/           测试用 PostgreSQL schema 隔离
│   ├── cmd/eam-mcp/          本地 stdio MCP 桥接
│   └── pkg/                  config / database / redis / jwt / llm / lark / qrcode / trace
├── frontend/
│   ├── src/api/              Axios 模块（含 workflow.ts 状态词表）
│   ├── src/router/           PC 与 H5 两套路由 + 角色守卫
│   ├── src/views/            PC（Element Plus）/ h5（Vant）
│   ├── src/composables/      useRepairActions 等
│   └── src/styles/           设计系统
├── db/                       建表与种子 SQL（参考）
├── docs/                     文档
├── docker-compose.yml
└── .env.example
```

---

## 工程约定

- **单一存储模式**：只有 PostgreSQL。`EMS_STORAGE_MODE=memory` 已删除，设置其它值只会警告并被忽略。
- **单一工作流所有者**：维修状态只能经 `internal/repairflow` 流转，任何接口都不能跳步。
- **测试跑真库**：`go test ./...` 使用真实 PostgreSQL（`internal/testdb`），不 mock、不跳过。
- **CI 跑真提交**：GitHub Actions 在原生 `ubuntu-latest` Runner 上执行后端（真实 PostgreSQL 15 服务）`go build / vet / test`、前端 `npm run build / vue-tsc --noEmit` 与 Compose 冒烟；文档变更推送到 `main` 时可自动同步静态手册到站外文档站。
- 开发门禁与命令见 [AGENTS.md](./AGENTS.md)。

```bash
# 后端
cd backend && go test ./...

# 前端
cd frontend && npm run build && npx vue-tsc --noEmit
```

---

## 安全提醒

1. 修改 `admin` 默认密码；对外提供访问前删除或改密演示账号。
2. `EMS_JWT_SECRET` 使用随机长串，且不要提交到仓库。
3. 数据库与 Redis 不暴露公网，只开 443。
4. API Key 使用最小 Scope + 有效期，离职人员及时停用。

安全基线详见 [部署手册 §10](./docs/DEPLOYMENT.md#10-安全基线)。

---

## License

Copyright © 2025 Feng-H · [GNU GPL v3.0](./LICENSE)
