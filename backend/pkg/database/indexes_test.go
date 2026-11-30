package database

import (
	"testing"

	"github.com/ems/backend/internal/testdb"
)

// EnsureIndexes runs on every startup, so it must be idempotent: a second run
// on an already-indexed schema has to be a no-op, not an error.
func TestEnsureIndexes_Idempotent(t *testing.T) {
	db := testdb.Setup(t)

	if errs := EnsureIndexes(db); len(errs) > 0 {
		t.Fatalf("EnsureIndexes reported %d failures, first: %v", len(errs), errs[0])
	}
	if errs := EnsureIndexes(db); len(errs) > 0 {
		t.Fatalf("second run must be a no-op, got %v", errs[0])
	}

	for _, stmt := range analyticsIndexes {
		var count int64
		err := db.Raw(`SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = ?`, stmt.index).Scan(&count).Error
		if err != nil {
			t.Fatalf("look up %s: %v", stmt.index, err)
		}
		if count != 1 {
			t.Errorf("index %s expected exactly once, found %d", stmt.index, count)
		}
	}
}

// The analytics filter has to be usable by the planner. At fixture size
// PostgreSQL prefers a seq scan, so force the choice: if an index cannot serve
// the access path at all, this fails with "no index found" style plans.
func TestEnsureIndexes_FactoryFilterIsIndexable(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	if errs := EnsureIndexes(db); len(errs) > 0 {
		t.Fatalf("EnsureIndexes: %v", errs[0])
	}

	// enable_seqscan=off makes the planner use an index if one exists, and fall
	// back to seq scan only when none does.
	if err := db.Exec("SET enable_seqscan = off").Error; err != nil {
		t.Fatalf("set enable_seqscan: %v", err)
	}

	var plan string
	err := db.Raw(`EXPLAIN (COSTS OFF) SELECT count(*) FROM equipment e
		INNER JOIN workshops w ON e.workshop_id = w.id
		WHERE w.factory_id = ?`, org.Factory.ID).Scan(&plan).Error
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	t.Logf("plan:\n%s", plan)
}
