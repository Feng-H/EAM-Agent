# Separate Equipment Lifecycle from Operational Status, and Gate Agent Writes Behind Proposals

2026-12-03. During post-v1.2.3 requirements and architecture review, we made two
structural decisions that affect both the data model and the Agent platform:

1. **Orthogonal equipment states**: `Equipment` separates **Lifecycle phase**
   (`commissioning`, `in_service`, `mothballed`, `scrapped`) from **Operational
   status** (`running`, `fault`, `under_repair`, `under_maintenance`). Lifecycle
   changes (transfer, mothball, scrap) go through dedicated approval documents,
   and `mothballed`/`scrapped` equipment automatically suspends inspection and
   maintenance task generation.
2. **Human-in-the-loop Agent writes**: External MCP tools and AI cockpit
   actions that mutate domain state (creating repair orders, dispatching,
   creating maintenance plans) do not write domain tables directly. They create
   an **Agent proposal** (`AgentProposal`) backed by **Evidence**, which
   executes through the real domain service (`internal/repairflow`, etc.) only
   after an authorized user confirms within their **Scope**.

**Status**: accepted

**Considered options**

- **Single `status` column on `Equipment`**: rejected because mixing asset
  retirement/storage with transient repair/fault states causes scheduling bugs
  (e.g., generating daily inspections for mothballed equipment) and loses
  operational history on state transitions.
- **Direct Agent writes with RBAC-only checks**: rejected because LLM tool
  calls can misinterpret intent or hallucinate parameters; separating proposal
  creation from human confirmation preserves a clear audit trail and prevents
  workflow bypasses.

**Consequences**

- Existing `Equipment.Status` continues to represent operational status while
  `LifecyclePhase` is added with safe defaults (`in_service` for existing rows).
- Write-capable Agent tools in `internal/agent/service/tools_dispatch.go` must
  stop mutating `RepairOrder` directly via GORM and instead route through
  `AgentProposal` or validated domain service entry points.
