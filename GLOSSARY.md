# GLOSSARY

Domain language for the EMS / EAM-Agent codebase. Use these words in code,
commit messages, tickets and review notes — one term per concept, no synonyms.
Maintained alongside the code (see the `domain-modeling` skill).

## Organisation

**Base** (基地) — the top of the organisation tree. A group-level site.
*Not* "site", "region", "org".

**Factory** (工厂) — one plant under a Base. The unit data isolation is scoped
to: a user with a factory sees that factory's equipment and work, nothing else.
*Not* "plant", "tenant", "workspace".

**Workshop** (车间) — a production area under a Factory. Equipment lives in a
Workshop, which is how it acquires a factory.

**Demo factory** (演示工厂) — the seeded Factory that the public demo shows.
It is a normal factory in the production schema, isolated by the same factory
scope as any other; there is no demo *mode*. Demo accounts (`demo_supervisor`,
`operator_*`, `maint_*`, `eng_*`) are bound to it and cannot see outside it.

## Assets

**Equipment** (设备) — one physical machine. Carries a QR code, an **Equipment
type**, a **Workshop**, financial fields (purchase price, scrap value, hourly
loss, service life), a **Lifecycle phase**, and an **Operational status**.

**Lifecycle phase** (生命周期阶段) — where an **Equipment** sits in its asset
life: `commissioning` → `in_service` ↔ `mothballed` → `scrapped`. *Not*
"operational status" or "running status".

**Operational status** (运行状态) — real-time working state of an `in_service`
**Equipment** (`running`, `fault`, `under_repair`, `under_maintenance`).
Orthogonal to **Lifecycle phase**; a `mothballed` or `scrapped` machine cannot
enter `under_repair` or receive **Inspection** tasks.

**Equipment type** (设备类型) — a category of equipment. A type that still owns
equipment cannot be deleted.

**RUL** — remaining useful life, in days, derived from MTBF and failure history.

**TCO** — total cost of ownership: repair cost + downtime loss + depreciation.

**Sub-health** — a machine that is technically running but showing
pre-failure symptoms (micro-stops, drifting MTTR, ineffective maintenance).

## Work

**Inspection** (点检) — a scheduled check of an equipment item against a
template. An NG result automatically opens a repair order.

**Repair order** (维修工单) — a fault report and its resolution, moving through
seven states:

```
pending → assigned → in_progress → testing → confirmed → audited → closed
```

Each transition has its own guard and side effects (equipment status, logs,
cost detail). Nothing may write a repair status without going through the
states in order.

**Maintenance** (保养) — preventive work in two levels: Level 1 by operators,
Level 2 by maintenance workers. Derived from a plan, executed as a task.

**Spare part** (备件) — stock consumed by **Repair order** and **Maintenance**
tasks, tracked per **Factory** inventory with a safety-stock threshold.

**Spare part requisition** (备件申购单) — a replenishment request triggered
manually or by low-stock alert (`draft` → `pending_approval` → `ordered` →
`received`) that writes inventory transactions on receipt. *Not* "purchase
order" or "ERP procurement".

**SLA escalation** (超时升级) — automatic notification escalation to an
**Engineer** and then a **Supervisor** when a **Repair order** breaches its
priority-based response or resolution time limit.

**Notification** (站内通知) — a persisted in-app alert with unread state and
deep link, emitted alongside Lark/Webhook dispatches for assignments, **SLA
escalation**, low stock, and **Agent proposal** confirmations.

**Knowledge article** (知识库) — a curated fault→cause→solution record. An
audited repair can be converted into one.

## Agent platform

**Tool** — an operation exposed to external agents over MCP-compatible
discovery (`GET /agent/tools`) and execution (`POST /agent/tools/call`).
Declared with a JSON Schema and a required scope.

**Scope** — the permission a tool call needs, and the factory/workshop boundary
the policy service enforces on it.

**Evidence** — a traceable record backing an agent conclusion (a repair order,
a manual chunk, a knowledge article). Agent output without evidence is invalid.

**Manual chunk** — a slice of an uploaded PDF manual, retrieved in the same
hybrid ranking as **Knowledge article**, weighted lower (0.8 vs 1.0).

**Agent proposal** (Agent 提案) — a persisted, human-in-the-loop action draft
created when a write-capable **Tool** proposes a state change; executed against
domain services only after an authorized user confirms within their **Scope**.
*Not* "auto-execution" or "unconfirmed write".

## Roles

Five levels, ascending: `operator` (1) < `maintenance` (2) < `engineer` (3)
< `supervisor` (4) < `admin` (5). Highest wins; `admin` sees every factory,
everyone else is bounded by their factory.

## Architecture vocabulary

Architecture discussions use the `codebase-design` skill's terms:
**module**, **interface**, **implementation**, **depth**, **seam**, **adapter**,
**leverage**, **locality**. Do not substitute "component", "service", "API" or
"boundary" for these.
