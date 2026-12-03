# Changelog

All notable changes to EAM-Agent are documented here.

## [1.3.0] - 2026-12-03

### Added
- **Equipment orthogonal lifecycle (`PR #38`, `PR #40`)**: separated `Equipment.LifecyclePhase` (`commissioning`, `in_service`, `mothballed`, `scrapped`) from operational `Status`, added lifecycle approval orders (acceptance/transfer/mothball/unseal/scrap), dual-state cards in floor-plan `/layout`, and the PC lifecycle approval tab.
- **Repair auto-dispatch & SLA escalation (`PR #38`, `PR #39`)**: factory-level `auto_assign_enabled` switch, load-balanced `AutoAssign`, per-priority response/repair SLA deadlines, periodic SLA escalation notifications, and countdown/overdue indicators in repair order views.
- **Human-in-the-loop Agent proposals & unified notifications (`PR #38`, `PR #39`)**: persistent `AgentProposal` workflow with confirm/reject desk inside `/agent/assistant`, unified in-app `Notification` service, PC bell drawer, and H5 `/h5/notifications` center.
- **Spare-part supply chain & maintenance consumption (`PR #38`, `PR #40`)**: spare-part requisitions (`draft` → `pending_approval` → `ordered` → `received`), two-step cross-factory transfers (`shipped` → `received`), and transactional `spare_parts[]` deduction on `POST /maintenance/complete`.

### Security & Reliability
- Hardened factory-level `authz` across equipment, repair, analytics, knowledge, and user endpoints; unified webhook signing with `HMAC-SHA256` (`X-EAM-Signature`) and real `event_type` filtering.
- Migrated CI to native GitHub Actions runners (`.github/workflows/ci.yml`) with PostgreSQL 15 service and container smoke verification.

## [1.2.3] - 2026-11-30

### Added
- Workshop floor-plan board (`/layout`): equipment placement by workshop with live status colours, filter by factory, detail popover, and drag-to-reposition saved as `position_x`/`position_y` (admin/engineer).
- Excavator demo positions for all 35 production-line devices.

## [1.2.2] - 2026-11-30

### Fixed
- Agent knowledge/skill endpoints rejected everyone except `admin` because they checked a non-existent `manager` role; they now accept `supervisor`.
- H5 repair execution page read `route.params.orderId` while the task page passes `?orderId=`; it now accepts both, so the reporter can open and confirm an order on mobile.
- Repair order list showed the audit action for `testing` orders; backend rejected the jump with a 500. The button now appears only for `confirmed`.
- Frontend upload limit raised from 10 MB to 50 MB for PDF manuals.
- Removed the 42 MB checked-in `backend/ems-api` binary; builds output to `bin/`.

### Docs
- `KNOWN_ISSUES.md` now separates remaining limitations from fixed items.

## [1.2.1] - 2026-11-30

### Added
- **Analytics cache**: successful statistics GETs are cached in Redis for 30 seconds, keyed by endpoint, resolved factory scope, non-factory query parameters and a time bucket. Errors are never cached; Redis failures fall back to the database. `X-Analytics-Cache` reports HIT/MISS. Measured on the demo box: dashboard p50 180ms → 8ms on a cache hit.

### Docs
- API reference and operation manual now state the 30-second freshness window.

## [1.2.0] - 2026-11-30

Architecture consolidation release: one storage path, one authorization entry, one workflow owner, one MCP protocol owner, and documentation that matches the code.

### Added
- **Repair workflow module** (`internal/repairflow`): the seven states and their legal transitions now live in one place. Guards, timestamps, logs and equipment status are derived from the transition, so no handler or agent tool can skip a state.
- **Multi-factory authorization** (`internal/authz`): one scope type resolves a user's accessible factories for lists, analytics and agent tools.
- **Multi-factory analytics**: dashboards and rankings accept a set of factories, not just one.
- **Equipment type update/delete** endpoints.
- **Statistics indexes** for the queries the dashboards actually run.
- **MCP dispatcher** (`internal/mcpdispatch`): a single JSON-RPC/MCP implementation shared by stdio (`cmd/eam-mcp`) and SSE, with protocol tests.
- **Frontend workflow vocabulary** (`api/workflow.ts`) and a shared action composable (`useRepairActions`), so PC and H5 cannot drift on states or operation order.
- **Documentation set**: operation manual, deployment/operations guide, API reference, and a documentation index.

### Changed
- **PostgreSQL is the only storage mode.** `pkg/memory`, the parallel memory route tree and 33 `Storage.Mode` branches were removed. `EMS_STORAGE_MODE` is no longer read; a non-`database` value logs a warning and is ignored.
- **Tests run against a real PostgreSQL** (`internal/testdb`), one schema per test process, with truncation around each test. Failures are never skipped.
- **Agent service split** from a 1,609-line `agent.go` into responsibility-scoped files (largest 381 lines), with no behavior change.
- **CI replaced** CNB and the snapshot-based e2e job with a single Insta box pipeline that tests the commit under review.
- **Transport toast** follows the active UI kit instead of rendering Element Plus toasts on H5.
- **Docs restructured**: stale phase plans, old deployment notes, review reports and the v0.2 progress file were removed; current guides live in `docs/`.

### Fixed
- Text-to-SQL tool could read rows outside the caller's factory scope.
- Agent tool execution could panic when the database handle was nil.
- Analytics endpoints did not enforce factory permission on all paths.
- H5 task list showed "completed"/"rejected" states the backend never had, so audited/closed orders rendered raw English.
- CI could report green while testing a stale snapshot rather than the pushed commit.
- Documentation: seeded accounts also require a password change on first login (model column default); the demo recipe now clears that flag for the public account.

### Security
- API keys stored as SHA-256 hashes with per-key scopes, expiry and minute-level rate limiting.
- Agent conclusions carry traceable evidence; factory isolation is enforced in the policy layer and in SQL analysis.

## [1.1.0] - 2026-05-06

### 🎨 Visual Design Update
- **New Brand Identity**: Transitioned from dull terracotta to vibrant orange (#E8753A).
- **Login Experience**: Completely redesigned login page with improved layout, typography, and depth effects.
- **UI Enhancements**:
  - Brighter primary brand color across the entire system.
  - Improved card shadows and elevation for better visual hierarchy.
  - Refined input focus states and button styling.
  - Cleaned up background effects for a more modern look.

## [1.0.0] - 2026-04-30

### 🚀 Milestone: Initial Release
This is the first stable release of the EMS Equipment Management System.

### Added
- **Equipment Management**: Full lifecycle tracking, category management, and workshop/factory organization.
- **QR Code Support**: Real-time generation and download of equipment QR codes (scans as equipment ID).
- **Core Operations**: Inspection, Maintenance plans, Repair ticketing, and Spare parts inventory.
- **AI Agent Integration**: Intelligent maintenance recommendations, failure analysis, and multi-bot Feishu (Lark) integration.
- **Analytics**: MTTR/MTBF tracking and failure trend analysis.
- **Security**: JWT authentication with role-based access control (Admin/Engineer/Operator/Maintenance).
- **Deployment**: Comprehensive Docker Compose setup with Nginx reverse proxy.

### Fixed
- Backend route definitions and corrupted setup functions.
- Frontend variable redeclaration in Equipment list view.
- Feishu Webhook verification sequencing instructions.
