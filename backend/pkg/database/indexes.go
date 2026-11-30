package database

import (
	"log"

	"gorm.io/gorm"
)

// indexStatement is one idempotent DDL statement. index is the real index name,
// used both in the DDL and to verify it landed.
type indexStatement struct {
	index string
	sql   string
}

// analyticsIndexes are the indexes the analytics queries actually need.
//
// scripts/migrations/add_indexes.sql was the only place these existed, and
// nothing ever ran it: the schema carried just GORM's own single-column indexes,
// so a factory-scoped statistic planned as "seq scan equipment, then filter".
// They are applied from code so every environment gets them.
//
// Each statement runs on its own: a missing extension (pg_trgm) or an older
// PostgreSQL must not stop the rest.
var analyticsIndexes = []indexStatement{
	{"idx_workshops_factory_id", `CREATE INDEX IF NOT EXISTS idx_workshops_factory_id ON workshops(factory_id)`},
	{"idx_equipment_workshop_id", `CREATE INDEX IF NOT EXISTS idx_equipment_workshop_id ON equipment(workshop_id)`},
	{"idx_equipment_workshop_status", `CREATE INDEX IF NOT EXISTS idx_equipment_workshop_status ON equipment(workshop_id, status)`},

	// Repair orders: per-equipment history and the audited/closed window MTTR uses.
	{"idx_repair_orders_equipment_status_created", `CREATE INDEX IF NOT EXISTS idx_repair_orders_equipment_status_created ON repair_orders(equipment_id, status, created_at DESC)`},
	{"idx_repair_orders_created_at", `CREATE INDEX IF NOT EXISTS idx_repair_orders_created_at ON repair_orders(created_at)`},

	{"idx_inspection_tasks_equipment_status", `CREATE INDEX IF NOT EXISTS idx_inspection_tasks_equipment_status ON inspection_tasks(equipment_id, status)`},
	{"idx_inspection_tasks_created_at", `CREATE INDEX IF NOT EXISTS idx_inspection_tasks_created_at ON inspection_tasks(created_at)`},
	{"idx_inspection_tasks_completed_at", `CREATE INDEX IF NOT EXISTS idx_inspection_tasks_completed_at ON inspection_tasks(completed_at)`},

	{"idx_maintenance_tasks_equipment_status", `CREATE INDEX IF NOT EXISTS idx_maintenance_tasks_equipment_status ON maintenance_tasks(equipment_id, status)`},
	{"idx_maintenance_tasks_created_at", `CREATE INDEX IF NOT EXISTS idx_maintenance_tasks_created_at ON maintenance_tasks(created_at)`},
	{"idx_maintenance_tasks_completed_at", `CREATE INDEX IF NOT EXISTS idx_maintenance_tasks_completed_at ON maintenance_tasks(completed_at)`},

	// Multi-factory authorization (T06): "which factories does this user own?"
	{"idx_user_factories_user_id", `CREATE INDEX IF NOT EXISTS idx_user_factories_user_id ON user_factories(user_id)`},
}

// EnsureIndexes applies the analytics indexes. It is idempotent and safe to run
// on every startup; a statement that fails is logged and does not block the
// others (or the server).
// EnsureIndexes returns the failures so a caller (or a test) can tell "nothing
// to do" from "could not create".
func EnsureIndexes(db *gorm.DB) []error {
	var errs []error
	for _, stmt := range analyticsIndexes {
		if err := db.Exec(stmt.sql).Error; err != nil {
			log.Printf("Warning: index %s not applied: %v", stmt.index, err)
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		log.Printf("Indexes: %d applied, %d failed", len(analyticsIndexes)-len(errs), len(errs))
	} else {
		log.Printf("Indexes: %d ensured", len(analyticsIndexes))
	}
	return errs
}
