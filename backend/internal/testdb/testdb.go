// Package testdb provides a real PostgreSQL fixture for tests.
//
// Tests used to seed pkg/memory and exercise the memory branch of services and
// agent tools. Since T01 removed the memory HTTP layer and T03 removes the
// remaining memory branches, tests must exercise the same path production does.
// This package boots that path: connect, migrate, truncate, wire globals.
package testdb

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/pkg/config"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const defaultDSN = "host=127.0.0.1 port=5432 user=ems password=ems123 dbname=ems_test sslmode=disable TimeZone=UTC"

// DSN resolves the test database connection string, with this process's private
// schema pinned in search_path so every connection lands there regardless of
// pool recycling.
//
// EMS_TEST_DATABASE_DSN wins; otherwise the local docker postgres default.
func DSN() string {
	dsn := defaultDSN
	if env := os.Getenv("EMS_TEST_DATABASE_DSN"); env != "" {
		dsn = env
	}
	if strings.Contains(dsn, "search_path=") {
		return dsn
	}
	return dsn + fmt.Sprintf(" search_path=%s,public", schemaName)
}

// schema is created per test binary (one process per package), so packages run
// in parallel by `go test ./...` never truncate each other's rows.
var schemaName = fmt.Sprintf("testdb_%d", os.Getpid())

// migrateOnce migrates the per-process schema a single time: AutoMigrate
// introspects 36 models, and Setup runs once per test.
var migrateOnce sync.Once

// Setup connects to the test database, migrates every model into a private
// schema, wires the package globals the production code reads, and truncates
// all tables before and after the test so cases never see each other's rows.
//
// A connection failure is fatal, not skipped: a suite that silently skips its
// only real assertions is worse than a red build.
func Setup(t *testing.T) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(postgres.Open(DSN()), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("testdb: connect %s: %v\n(hint: run `docker run -d --name ems-test-pg -e POSTGRES_USER=ems -e POSTGRES_PASSWORD=ems123 -e POSTGRES_DB=ems_test -p 5432:5432 postgres:15-alpine`)", DSN(), err)
	}

	// search_path travels in the DSN (see DSN), so it survives connection
	// recycling and the pool does not need pinning to one connection.
	migrateOnce.Do(func() {
		// Drop first: a recycled PID would otherwise inherit a stale schema.
		// Step off it first — PostgreSQL will not drop the current schema.
		if err := db.Exec("SET search_path TO public").Error; err != nil {
			t.Fatalf("testdb: reset search_path: %v", err)
		}
		if err := db.Exec("DROP SCHEMA IF EXISTS " + schemaName + " CASCADE").Error; err != nil {
			t.Fatalf("testdb: drop schema %s: %v", schemaName, err)
		}
		if err := db.Exec("CREATE SCHEMA " + schemaName).Error; err != nil {
			t.Fatalf("testdb: create schema %s: %v", schemaName, err)
		}
		if err := db.Exec("SET search_path TO " + schemaName + ", public").Error; err != nil {
			t.Fatalf("testdb: set search_path %s: %v", schemaName, err)
		}
		for _, m := range model.AllModels() {
			if err := db.AutoMigrate(m); err != nil {
				t.Fatalf("testdb: automigrate %T: %v", m, err)
			}
		}
	})

	truncate(t, db)

	// Wire the globals production reads.
	repository.Init(db)
	config.Cfg = &config.Config{
		Server:  config.ServerConfig{Mode: "test"},
		JWT:     config.JWTConfig{Secret: "test-secret-not-for-production"},
		Storage: config.StorageConfig{Mode: "database"},
	}

	t.Cleanup(func() { truncate(t, db) })
	return db
}

// truncate empties every model's table and resets identity, so the next case
// starts from a clean schema with predictable IDs.
func truncate(t *testing.T, db *gorm.DB) {
	t.Helper()

	names := make([]string, 0, len(model.AllModels()))
	for _, m := range model.AllModels() {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(m); err != nil {
			t.Fatalf("testdb: parse table name for %T: %v", m, err)
		}
		names = append(names, stmt.Schema.Table)
	}

	sql := "TRUNCATE TABLE " + join(names) + " RESTART IDENTITY CASCADE"
	if err := db.Exec(sql).Error; err != nil {
		t.Fatalf("testdb: truncate: %v", err)
	}
}

// Org is a seeded organization chain: Base -> Factory -> Workshop, plus an
// equipment type. Most fixtures need the chain because users, equipment and
// tasks carry real foreign keys in PostgreSQL (the memory store never enforced
// them).
type Org struct {
	Base          model.Base
	Factory       model.Factory
	Workshop      model.Workshop
	EquipmentType model.EquipmentType
}

// SeedOrg creates one Base -> Factory -> Workshop chain and returns it with
// database-assigned IDs. Codes are fixed so a second call in the same test
// fails loudly instead of silently creating a parallel tree.
func SeedOrg(t *testing.T, db *gorm.DB) Org {
	t.Helper()
	return SeedOrgNamed(t, db, "T")
}

// SeedOrgNamed is SeedOrg with a code suffix, for tests that need a second
// independent factory (factory isolation, cross-factory permission cases).
func SeedOrgNamed(t *testing.T, db *gorm.DB, suffix string) Org {
	t.Helper()

	org := Org{
		Base:     model.Base{Code: "BASE-" + suffix, Name: "Test Base " + suffix},
		Factory:  model.Factory{Code: "FAC-" + suffix, Name: "Test Factory " + suffix},
		Workshop: model.Workshop{Code: "WS-" + suffix, Name: "Test Workshop " + suffix},
	}

	if err := db.Create(&org.Base).Error; err != nil {
		t.Fatalf("testdb: seed base: %v", err)
	}
	org.Factory.BaseID = org.Base.ID
	if err := db.Create(&org.Factory).Error; err != nil {
		t.Fatalf("testdb: seed factory: %v", err)
	}
	org.Workshop.FactoryID = org.Factory.ID
	if err := db.Create(&org.Workshop).Error; err != nil {
		t.Fatalf("testdb: seed workshop: %v", err)
	}

	org.EquipmentType = model.EquipmentType{Name: "Test Equipment Type " + suffix, Category: "生产设备"}
	if err := db.Create(&org.EquipmentType).Error; err != nil {
		t.Fatalf("testdb: seed equipment type: %v", err)
	}

	return org
}

// SeedEquipment creates an equipment under the workshop and returns it with a
// database-assigned ID.
func SeedEquipment(t *testing.T, db *gorm.DB, org Org, code string) model.Equipment {
	t.Helper()

	eq := model.Equipment{
		Code:       code,
		Name:       "Equipment " + code,
		QRCode:     code,
		WorkshopID: org.Workshop.ID,
		TypeID:     org.EquipmentType.ID,
		Status:     "running",
	}
	if err := db.Create(&eq).Error; err != nil {
		t.Fatalf("testdb: seed equipment %s: %v", code, err)
	}
	return eq
}

// SeedUser creates a user bound to the org's factory and returns it with a
// database-assigned ID. Password hash is empty: fixtures never authenticate.
func SeedUser(t *testing.T, db *gorm.DB, org Org, username string, role model.UserRole) model.User {
	t.Helper()

	factoryID := org.Factory.ID
	u := model.User{
		Username:       username,
		Name:           username,
		Role:           role,
		FactoryID:      &factoryID,
		IsActive:       true,
		ApprovalStatus: model.ApprovalStatusApproved,
	}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("testdb: seed user %s: %v", username, err)
	}
	return u
}

func join(names []string) string {
	out := ""
	for i, n := range names {
		if i > 0 {
			out += ", "
		}
		out += fmt.Sprintf("%q", n)
	}
	return out
}
