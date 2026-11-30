# AGENTS.md

This file provides mandatory guidance and engineering discipline for AI agents (Hermes, Claude Code, Codex, Cursor) working with code in this repository.

## 🛡️ Engineering Discipline & Quality Gates (pstack Methodology)

All AI agents (Hermes, Claude Code, Codex, Cursor) modifying this repository MUST strictly follow these three non-negotiable engineering gates before declaring any task complete:

### Gate 1: Evidence-First Forensics (取证先行)
- **Never guess or touch code prematurely**: Do not modify application code until the issue is positively isolated with runtime evidence (log output, reproducible failing test case, or direct DB query).
- **Isolate before fixing**: Clearly identify root cause vs superficial symptoms. For Bug fixes, write a reproduction test or trace script first.

### Gate 2: Minimal LOC & Blast-Radius Control (极简变更与影响面收敛)
- **Surgical precision over broad rewrites**: Solve problems with the minimum necessary lines of code (Minimal LOC).
- **No speculative refactoring**: Do NOT refactor unrelated files, do NOT arbitrarily introduce new npm/Go dependencies, and do NOT alter working architecture under the guise of 'cleanup'.
- **Backward compatibility**: Any change to DB schema or API routes must preserve existing 5-level RBAC and 7-state repair workflow contracts.

### Gate 3: Dual-Stack Verification Gate (双端闭环硬核验证)
Before reporting completion or opening a PR, the agent MUST run and provide the real terminal command output showing exit code 0:
1. **Backend Verification**:
   ```bash
   cd backend && go test ./... -v
   ```
2. **Frontend Type-Safety & Build**:
   ```bash
   cd frontend && npm run type-check && npm run build
   ```
*If a test fails or build produces type errors, the work is NOT done. Never submit an untested assumption.*

### Gate 4: Build Environment (Insta box only, 2026-11-30 user directive)

The local VPS is resource-constrained (2 vCPU / 3.6 GB RAM; port 8080 is occupied by Nextcloud). **Do NOT install Go or run Docker for this project locally.** All builds, tests, runs and demos happen in the Insta box cloud sandbox:

- CLI: `instabox` (`~/.local/bin/instabox`), sandbox: `eam-dev` (agent-browser template, ships Go 1.27 + Node 22 + Docker)
- Push code (tracked files only): `instabox push eam-dev /home/ubuntu/eam-agent eam-agent`
- Backend gate: `instabox exec --background eam-dev --cwd /data/home/eam-agent/backend -- 'go build ./... && go test ./...'` then `instabox jobs wait eam-dev <job>` / `instabox jobs logs eam-dev <job>`
- Tests need PostgreSQL inside the box: `docker run -d --name ems-test-pg -p 5432:5432 -e POSTGRES_USER=ems -e POSTGRES_PASSWORD=ems123 -e POSTGRES_DB=ems_test postgres:15-alpine`, then `EMS_TEST_DATABASE_DSN='host=127.0.0.1 port=5432 user=ems password=ems123 dbname=ems_test sslmode=disable'`
- Frontend gate: same, in `frontend/`: `npm install && npm run build && npx vue-tsc --noEmit` (no `type-check` script exists; vue-tsc is the equivalent)
- **No public demo is running right now.** It was taken down on 2026-11-30: the
  box was serving a build from before the storage-mode refactor, so what it
  showed no longer matched the code. Rebuild it after the refactor lands, from
  the merged commit only:
  ```bash
  instabox create --name eam-demo            # never reuse a stale box
  instabox push eam-demo /home/ubuntu/eam-agent eam-app
  instabox exec --background eam-demo -- 'cd /data/home/eam-app && cp .env.example .env \
    && sed -i "s/^EMS_DATABASE_PASSWORD=.*/EMS_DATABASE_PASSWORD=<pass>/" .env \
    && echo EMS_JWT_SECRET=<secret> >> .env && docker compose up -d --build'
  instabox port publish eam-demo 3000 --name demo   # nginx serves SPA + proxies /api
  ```
  Accounts: `demo_supervisor` (supervisor on the demo factory — the public one),
  `admin` (global), `operator_*` / `maint_*` / `eng_*` (factory-scoped). All seeded
  with `admin123`. Change the global `admin` password before any real user exists.
- Free tier: auto-suspends after 30 min idle (`instabox wake eam-dev`), max 480 min per run

This section overrides local-run instructions elsewhere in this file (`start-dev.sh`, `go run`, `docker-compose`) — those remain as reference for other machines only.

---
## Project Overview

EMS (Equipment Management System) is a unified equipment management platform for group factories. The system manages approximately 50,000 devices across 10+ bases, 40+ factories, and 100+ workshops, serving 10,000+ users. Current version: v1.0 (stable release).

### Core Problem Being Solved

- Large-scale equipment distributed across multiple locations
- Fake inspection reports ("cloud inspection" fraud)
- Slow maintenance response times
- Data silos between different factory units
- High concurrent access during shift changes

### Key Highlights (v1.0)

- **Agent Platform**: MCP-compatible tool discovery, API key management, proactive event push
- **Equipment Lifecycle**: RUL prediction, TCO calculation, retirement evaluation, sub-health detection
- **Repair Management**: 7-state closed-loop workflow, manual dispatch with knowledge conversion
- **Management Dashboard**: Multi-dimensional analytics with MTTR/MTBF and factory-level drill-down
- **Brand Color**: Orange (#E8753A) - vibrant, professional industrial aesthetic

## User Roles and Permissions

| Role | Level | Responsibilities | Access Scope |
|------|-------|------------------|--------------|
| **admin** | 5 | Basic data maintenance, user/permission configuration, approve accounts | Global access |
| **supervisor** | 4 | View reports, monitor equipment status, analyze OEE | Data view for assigned factory/base |
| **engineer** | 3 | Create inspection/maintenance plans, audit repair records, manage knowledge base | Planning and audit for assigned factory |
| **maintenance** | 2 | Execute repair tasks, Level 2 maintenance, consume spare parts | Receive work orders, fill repair records |
| **operator** | 1 | Execute daily inspections, Level 1 maintenance, report faults | Access only to equipment they operate |

Users can apply for accounts (requires admin approval). All new users have `must_change_password=true` by default, including seeded accounts; public demo accounts have that flag cleared after seeding.

## Tech Stack

### Backend (Go 1.24)
- **Framework**: Gin
- **ORM**: GORM + PostgreSQL driver
- **Cache**: Redis (go-redis/v9)
- **Auth**: JWT (golang-jwt/v5) + bcrypt
- **Config**: Viper (YAML + environment variable overrides via `EMS_` prefix)
- **LLM**: OpenAI-compatible client (default: SiliconFlow/DeepSeek-V3)
- **QR Code**: go-qrcode
- **API Docs**: Swagger (swaggo)

### Frontend (Vue 3 + TypeScript)
- **Build**: Vite 7
- **State**: Pinia 3
- **Router**: Vue Router 4 with auth guards and role-based access
- **PC UI**: Element Plus 2.13 + @element-plus/icons-vue
- **Mobile UI**: Vant 4.8
- **Charts**: ECharts 5.6
- **HTTP**: Axios

## Architecture

### Backend Architecture

```
main.go (routing, startup: connect → migrate → seed → serve)
  |
  +-- api/v1/              HTTP handlers (Gin controllers)
  |     auth.go, equipment.go, inspection.go, repair.go,
  |     maintenance.go, sparepart.go, analytics.go, knowledge.go, lark.go
  |
  +-- internal/
  |     model/model.go        All GORM models (30+ entities)
  |     dto/                  Request/response DTOs (per domain)
  |     middleware/auth.go    JWT / API key auth + role-based access control
  |     service/              Business logic layer
  |     repository/           Data access layer (GORM) + SeedDatabase
  |     repairflow/           The seven-state repair workflow (only owner)
  |     authz/                Factory scope resolution for multi-factory access
  |     mcpdispatch/          JSON-RPC / MCP dispatch (stdio + SSE)
  |     testdb/               Per-process PostgreSQL schema for tests
  |
  +-- internal/agent/         AI Agent subsystem (self-contained domain module)
  |     controller/           Agent HTTP handlers
  |     service/agent.go      Core orchestration (chat, skills, learning);
  |                           split into responsibility files (tools_dispatch,
  |                           skills_exec, sessions, learning_push, ...)
  |     repository/           Agent data access (IAgentRepository)
  |     analyzer/             Domain analyzers (predictive, repair audit, maintenance)
  |     tool/                 Agent tools (retrieval, repair data, maintenance data, SQL)
  |     policy/policy.go      Authorization/scoping per factory
  |     prompt/prompt.go      LLM prompt templates
  |     dto/                  Agent-specific DTOs
  |
  +-- cmd/eam-mcp/            Local stdio MCP bridge
  |
  +-- pkg/                    Shared/reusable packages
        config/               Viper config loader
        database/             PostgreSQL connection (GORM)
        redis/                Redis client + CacheService
        jwt/                  JWT token generation/parsing
        llm/                  OpenAI-compatible LLM HTTP client
        lark/                 Lark/Feishu API client
        qrcode/               QR code generation
        trace/                Trace ID generator
```

### Single Storage Mode

PostgreSQL only. There is no in-memory mode: `pkg/memory`, the parallel memory
route tree and the 33 `Storage.Mode` branches were deleted (T01/T03), so one
code path runs everywhere — dev, CI and production.

- Startup: connect → GORM AutoMigrate (`model.AllModels()`) → seed → serve.
- `EMS_STORAGE_MODE` is no longer read; a non-`database` value logs a warning
  and is ignored rather than silently changing behaviour.
- Tests use the same path against a real database (`internal/testdb`).

### Frontend Architecture

```
src/
  api/              Axios-based API modules (per domain)
    request.ts        Base Axios instance with JWT interceptor
    auth.ts, equipment.ts, inspection.ts, repair.ts,
    maintenance.ts, sparepart.ts, analytics.ts,
    knowledge.ts, agent.ts, user.ts
  router/index.ts    Route definitions with auth guards + role checks
  stores/
    auth.ts          Token, user info, login/logout, role hierarchy
    theme.ts         Dark/light theme toggle (persisted)
  views/
    layout/          MainLayout.vue (PC), MobileLayout.vue (H5)
    auth/            Login, ChangePassword
    equipment/       Equipment list, detail, Organization
    inspection/      Templates, Tasks, Execute
    repair/          Orders, Execute, Report + components/
    maintenance/     Plans, Tasks, Execute
    sparepart/       SparePart list
    analytics/       Charts & statistics
    knowledge/       Knowledge base
    agent/           AI Management Assistant cockpit, AgentIntegrationView
    user/            User management
    h5/              Mobile views (Vant-based)
  components/        Shared: StatItem, MobileHeader, MobileActionBar, SparePartSelector, MobileQRScanner
  repair/components/ RepairReportDialog, RepairExecuteDialog, RepairAuditDialog, RepairToKnowledgeDialog
  composables/       useDeviceDetection
  utils/             device.ts (isMobile/isTablet/isDesktop)
  styles/            design-system.css, pc.css, h5.css, utilities.css
```

PC and mobile use **separate route trees** and **separate UI libraries**:
- PC: `/` routes + `MainLayout` + Element Plus
- Mobile: `/h5` routes + `MobileLayout` + Vant

## Core Functionality (Implemented)

### 1. Equipment Ledger Management
- Three-tier organization: Base (基地) -> Factory (工厂) -> Workshop (车间)
- Equipment profiles with technical parameters, financial fields (purchase_price, scrap_value, hourly_loss, service_life), and dedicated maintenance engineer binding
- QR code for each equipment (unique identifier for on-site scanning)
- Equipment types management

### 2. Inspection Management (点检)
- Configurable templates by equipment type with check items
- Auto-generated daily/periodic inspection tasks
- GPS coordinate recording on inspection start
- My-tasks and my-stats endpoints for mobile workers
- **Auto-repair trigger**: NG inspection results automatically create repair orders

### 3. Repair Management (维修)
- Full 7-state closed-loop workflow: pending -> assigned -> in_progress -> testing -> confirmed -> audited -> closed
- Manual dispatch by admin/supervisor/engineer; the equipment's bound maintenance worker is the recommended assignee (no automatic dispatch is wired up)
- Spare parts consumption linked to repair orders with cost tracking
- Priority levels, repair logs, and cost detail breakdowns
- **Standalone dialog components**: RepairReportDialog, RepairExecuteDialog, RepairAuditDialog, RepairToKnowledgeDialog
- **Knowledge conversion**: One-click convert completed repairs to knowledge base entries

### 4. Maintenance Management (保养)
- Tiered maintenance levels (Level 1 by operators, Level 2 by maintenance workers)
- Plan items as checklists, task generation from plans
- Flexible scheduling with execution window
- GPS coordinate recording on maintenance start

### 5. Spare Parts Management (备件)
- Spare part catalog with safety stock thresholds
- Per-factory inventory management
- Stock in/out with consumption tracking linked to work orders
- Low stock alert system
- **Transaction history**: Detailed in/out records with SparePartTransaction model

### 6. Analytics (统计分析)
- Dashboard overview with key metrics
- MTTR (Mean Time To Repair), MTBF (Mean Time Between Failures)
- Trend data, failure analysis, top failure equipment
- **Management Dashboard**: Multi-dimensional analytics with factory-level drill-down
- **Equipment reliability ranking**: Top 10 failure equipment, downtime loss ranking, availability blacklist
- **Task trend board**: 30-day inspection, repair, maintenance task trend comparison

### 7. Knowledge Base (知识库)
- Articles with fault phenomenon, cause, solution, tags
- Search functionality
- Convert excellent repair records to knowledge base entries
- Equipment manual documents with text chunking for retrieval

### 8. AI Agent / Smart O&M Assistant
- Multi-turn conversational AI chat with LLM (OpenAI-compatible API)
- Skill system: pre-defined analysis workflows (maintenance recommendation, repair audit, predictive analysis)
- Self-learning: async extraction of knowledge and skills from chat history
- Predictive analytics: RUL (Remaining Useful Life), TCO (Total Cost of Ownership), sub-health symptom detection, retirement evaluation
- Evidence-based analysis with traceable data chains
- Factory-level data isolation via policy service
- Frontend cockpit: chat interface, audit mode, knowledge review, real-time equipment health panel

### 10. Agent Platform (External Integration)
- **MCP-compatible tool discovery**: Standardized JSON Schema for external Agent integration
- **API Key management**: Secure key generation with lifecycle management (ems_ prefix)
- **Tool call interface**: `POST /api/v1/agent/tools/call` for executing operations
- **Proactive event push**: Configurable webhooks for NG inspections, repair requests, low stock alerts
- **Hybrid RAG retrieval**: Expert knowledge base + technical manual chunking with weighted scoring
- **Agent Integration UI**: Frontend view for API key management and tool discovery

### 9. Lark (Feishu) Integration
- Webhook handler for Lark events (URL verification + message events)
- Signature verification, auto-cached tenant access token
- Text and interactive card message sending
- User account binding (Lark OpenID <-> EMS user) via `/h5/bind-lark`
- Agent bridge: Lark messages forwarded to AI agent, responses sent back via Lark

## API Structure

All API routes prefixed with `/api/v1`. Base URL configured via `VITE_API_BASE_URL` (dev: `http://localhost:8080/api/v1`).

**Public**: `POST /auth/login`, `POST /auth/refresh`, `POST /auth/apply`, `POST /lark/webhook`

**Protected** (JWT required): `/auth/me`, `/auth/change-password`, `/auth/bind-lark`, `/users/*`, `/organization/*`, `/equipment/*`, `/inspection/*`, `/repair/*`, `/maintenance/*`, `/spareparts/*`, `/analytics/*`, `/knowledge/*`, `/agent/*`

**Agent Platform** (API Key or JWT):
- `GET /api/v1/agent/tools` - Tool discovery (MCP-compatible schema)
- `POST /api/v1/agent/tools/call` - Execute tool operations
- `GET /api/v1/agent/knowledges` - Hybrid RAG knowledge retrieval
- API Key via `X-API-KEY` header (inherits user role permissions)

## Common Development Commands

### Backend (Go)
```bash
cd backend

# Requires PostgreSQL + Redis (single storage mode: there is no in-memory mode)
# Local: docker compose up -d postgres redis
go run main.go

# Run tests
go test ./...

# Build binary
go build -o bin/ems main.go

# Generate Swagger docs
swag init -g main.go
```

### Frontend (Vue3)
```bash
cd frontend

# Install dependencies
npm install

# Run dev server (http://localhost:5173)
npm run dev

# Build for production
npm run build

# Run linting
npm run lint
```

### Database
```bash
# Schema and data are auto-created by GORM AutoMigrate + Go seeder on startup
# db/schema.sql and db/seeds/seed.sql are reference documentation only

# Start PostgreSQL and Redis via Docker
docker-compose up -d postgres redis

# Connect to database
psql -h localhost -p 5432 -U ems -d ems_db
# Password: ems123
```

### Docker
```bash
# Start all services
docker-compose up -d --build

# Full rebuild with clean database (when schema changes)
docker-compose down -v && docker-compose up -d --build

# View logs
docker-compose logs -f backend
```

### Scripts
```bash
# Start full dev environment
./start-dev.sh

# Stop dev environment
./stop-dev.sh

# Switch to dev mode
./switch-to-dev.sh

# Sync to production
./sync-to-prod.sh
```

### CI/CD

Single pipeline: `.github/workflows/ci.yml`, on every push/PR to `main`.
GitHub Actions is only the launcher — the work runs in a throwaway Insta box
(`instabox create`), which is the same environment Gate 4 uses.

```text
ci.yml
  launch sandbox (eam-ci-<run>-<attempt>, retried on quota contention)
  push the checked-out commit into /data/home/app     ← tests THIS commit
  backend:  postgres:15-alpine → go build / go vet / go test ./...
  frontend: npm ci → npm run build → npx vue-tsc --noEmit
  smoke:    docker compose up postgres redis backend → /health 200, login → 401
  teardown sandbox (always)
```

The old `instabox-e2e` job ran `docker compose up` inside a **snapshot** at
`/data/home/EMS`, so a green check said nothing about the branch under test.
Code is now pushed from the checkout, and CNB (`.cnb.yml`) is retired —
Insta box is the only CI.

## Key File Locations

### Backend
- **Entry point**: `backend/main.go`
- **Models**: `backend/internal/model/model.go`
- **Handlers**: `backend/api/v1/*.go`
- **Services**: `backend/internal/service/*.go`
- **Repositories**: `backend/internal/repository/*.go`
- **Agent subsystem**: `backend/internal/agent/`
- **Auth middleware**: `backend/internal/middleware/auth.go`
- **Dev config**: `backend/config/config.yaml` (points at local PostgreSQL/Redis)
- **Docker config**: `backend/config/config.docker.yaml` (database mode)

### Frontend
- **Vite config**: `frontend/vite.config.ts`
- **Router**: `frontend/src/router/index.ts`
- **API layer**: `frontend/src/api/*.ts`
- **Stores**: `frontend/src/stores/auth.ts`, `frontend/src/stores/theme.ts`
- **PC layout**: `frontend/src/views/layout/MainLayout.vue`
- **Mobile layout**: `frontend/src/views/layout/MobileLayout.vue`
- **AI cockpit**: `frontend/src/views/agent/ManagementAssistantView.vue`
- **Agent integration**: `frontend/src/views/agent/AgentIntegrationView.vue`
- **Repair dialogs**: `frontend/src/views/repair/components/*.vue`

### Infrastructure
- **DB schema**: `db/schema.sql` (reference only; runtime schema managed by GORM AutoMigrate)
- **Seed data**: `db/seeds/seed.sql` (reference only; runtime data from Go seeder `repository.SeedDatabase()`)
- **Migrations**: `backend/scripts/migrations/` (manual performance indexes, optional)
- **Docker-compose**: `docker-compose.yml` (postgres + redis + backend + frontend)
- **Nginx config**: `frontend/nginx.conf` (copied into frontend image at build time)
- **Env template**: `.env.example`

### Documentation
- **Docs index**: `docs/README.md` (who should read what; maintenance rules)
- **Operation manual**: `docs/OPERATIONS_MANUAL.md` (roles, PC/H5 procedures, end-to-end walkthrough, FAQ)
- **Deployment & operations**: `docs/DEPLOYMENT.md` (topology, env vars, proxy, backup, upgrade, troubleshooting)
- **API reference**: `docs/API_REFERENCE.md` (routes, roles, 19 agent tools and scopes)
- **MCP guide**: `docs/MCP_GUIDE.md` (SSE and stdio clients)
- **Agent integration**: `docs/AGENT_INTEGRATION.md` (tool discovery, API keys, webhook, RAG)
- **Agent architecture**: `docs/AGENT_ARCHITECTURE.md`
- **README.md**: Project overview + quick start
- There is no `docs/archive/`: outdated documents are deleted, git history is the archive.

## Environment Variables

Key variables (set in `.env`, all prefixed with `EMS_`):

| Variable | Description | Default |
|----------|-------------|---------|
| `EMS_STORAGE_MODE` | Ignored (PostgreSQL only; a non-`database` value logs a warning) | — |
| `EMS_DATABASE_HOST` | PostgreSQL host | `localhost` |
| `EMS_DATABASE_PORT` | PostgreSQL port | `5432` |
| `EMS_DATABASE_USER` | PostgreSQL user | `ems` |
| `EMS_DATABASE_PASSWORD` | PostgreSQL password | `ems123` |
| `EMS_DATABASE_NAME` | Database name | `ems_db` |
| `EMS_REDIS_HOST` | Redis host | `localhost` |
| `EMS_REDIS_PORT` | Redis port | `6379` |
| `EMS_LLM_PROVIDER` | LLM provider name | `openai` |
| `EMS_LLM_BASE_URL` | LLM API base URL | (SiliconFlow) |
| `EMS_LLM_API_KEY` | LLM API key | - |
| `EMS_LLM_MODEL` | LLM model name | `deepseek-ai/DeepSeek-V3` |
| `EMS_LARK_APP_ID` | Lark app ID | - |
| `EMS_LARK_APP_SECRET` | Lark app secret | - |
| `EMS_DOMAIN` | Application domain | `ems.example.com` |

## Architecture Notes

- Follow the three-tier organization model (Base -> Factory -> Workshop)
- QR code scanning is a critical mechanism for on-site equipment identification
- Mobile-first experience for on-site workers (separate H5 views with Vant)
- One storage path in dev, CI and production, so a green test means the shipped path works
- The Agent subsystem is self-contained with its own controller/service/repository layers
- Factory-level data isolation is enforced by the Agent policy service
- All agent conclusions should be backed by traceable evidence from database records
- Repair status writes must go through `internal/repairflow`; never set a status directly
- New documentation goes in `docs/` and is linked from `docs/README.md`; do not add an archive folder
- Scope: this repository is EAM (equipment/asset reliability). Do not add MES concepts (production orders, routing, BOM, WIP, serial genealogy, quality-gate workflows) here — see `docs/adr/0001-eam-scope-not-mes.md`

### Agent Platform Architecture

The Agent platform follows MCP (Model Context Protocol) principles:
- **Tool Discovery**: `GET /api/v1/agent/tools` returns JSON Schema definitions
- **Tool Execution**: `POST /api/v1/agent/tools/call` with `{name, arguments}` payload
- **Proactive Push**: Event-driven webhooks for critical alerts (NG inspection, low stock, faults)
- **Hybrid RAG**: Weighted scoring (1.0 for expert knowledge, 0.8 for manual chunks)
- **API Key Auth**: `X-API-KEY` header with `ems_` prefix, inherits user role permissions

### Equipment Lifecycle Analytics

- **RUL Prediction**: Remaining Useful Life based on MTBF, load factor, and failure history
- **TCO Calculation**: Total Cost of Ownership = repair cost + downtime loss + depreciation
- **Retirement Evaluation**: Maintenance-to-asset ratio thresholds (40% watchlist, 60% retire)
- **Sub-health Detection**: Micro-stop frequency, PM effectiveness, MTTR drift analysis

### Important: GORM Column Naming

GORM converts Go field names to snake_case column names. Consecutive uppercase letters are treated as one word:
- `LarkOpenID` -> column `lark_open_id` (NOT `lark_openid`)
- `EquipmentTypeID` -> column `equipment_type_id`

When writing raw SQL queries in repository layer, always use the GORM-generated column name, not the Go field name. Test with `docker compose exec backend sh -c "psql -U ems -d ems_db -c '\\d users'"` to verify column names.

## Testing Guidelines

- All new Go packages with business logic must include `_test.go` files covering core functions
- **Tests run against real PostgreSQL** (the memory storage mode was removed in T01/T03). A test that never touches the database is not exercising the path production uses.
- Test pattern: `db := testdb.Setup(t)` (in `internal/testdb`) then seed with `testdb.SeedOrg` / `SeedEquipment` / `SeedUser`. `Setup` migrates every model into a per-process schema, wires `repository.DB` and `config.Cfg`, and truncates before/after each test.
- Each test binary gets its own PostgreSQL schema, so `go test ./...` may run packages in parallel without tests stepping on each other's rows.
- Local prerequisite (tests **fail**, never skip, when the database is unreachable):
  ```bash
  docker run -d --name ems-test-pg -e POSTGRES_USER=ems -e POSTGRES_PASSWORD=ems123 \
    -e POSTGRES_DB=ems_test -p 5432:5432 postgres:15-alpine
  ```
  Override the connection with `EMS_TEST_DATABASE_DSN` when needed.
- **Seeding through the database surfaces real constraints** (foreign keys, unique indexes) that the memory store never enforced. When a fixture needs a parent row, seed it — don't relax the constraint.
- Use standard library `testing.T` for assertions, no third-party assertion libraries
- Pure data definition packages (model, dto) do not need tests
- HTTP handler layer (api/v1, controller) is exempt for now; focus on service/analyzer/tool/policy layers
- Run `cd backend && go test ./...` before every PR — all tests must pass
