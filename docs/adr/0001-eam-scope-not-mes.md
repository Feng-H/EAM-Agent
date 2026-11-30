# EAM stays an equipment management system; MES is a separate project

2026-11-30. After researching excavator production lines and Caterpillar's
production model, we considered adding production orders, routing, workstations,
quality gates, serial traceability and WIP to this repository. We decided **not
to**: EAM owns equipment/asset reliability (ledger, inspection, repair,
maintenance, spare parts, analytics and the agent platform), while manufacturing
process execution belongs in a separate MES project. The two will integrate
through events and the existing factory-scoped APIs if that ever becomes useful.

This is a scope decision, not a claim that EAM can run a production line. The
excavator dataset in `db/seeds/excavator_demo.sql` is a demo of equipment in a
production layout, not an MES: quality-gate results live in knowledge articles
and manual chunks, not in an executable per-product gate workflow.

**Status**: accepted

**Considered options**

- Extend EAM with a production module: rejected because it would put two
  different objects (equipment and product-in-process) behind one data model,
  blur the repair workflow, and make both systems shallow.
- Build MES inside this repo: rejected for now. If MES is needed it gets its own
  project, reusing factory-scoped auth and event contracts from EAM.
- Keep EAM focused and integrate externally: accepted. Cheapest to maintain and
  keeps the seven-state repair workflow and single storage mode intact.

**Consequences**

- Do not add production-order, routing, BOM, genealogy or quality-gate entities
  to `internal/model` or `api/v1` here. New contributors should route those
  requests to the MES project.
- EAM may still expose equipment health, maintenance windows, repair events and
  spare-part consumption to MES through existing APIs and Webhooks.
- Production-specific demo data must be labelled as a demo, not presented as
  manufacturing execution capability.
