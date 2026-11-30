package testdb

import (
	"strings"
	"testing"
)

func TestDSN_DefaultPinsProcessSchema(t *testing.T) {
	t.Setenv("EMS_TEST_DATABASE_DSN", "")

	dsn := DSN()
	if !strings.Contains(dsn, defaultDSN) {
		t.Errorf("expected default DSN to be the base, got %q", dsn)
	}
	if !strings.Contains(dsn, "search_path="+schemaName+",public") {
		t.Errorf("expected process schema pinned in search_path, got %q", dsn)
	}
}

func TestDSN_EnvWinsAndGetsSchemaAppended(t *testing.T) {
	custom := "host=db.internal port=6543 user=x password=y dbname=z sslmode=require"
	t.Setenv("EMS_TEST_DATABASE_DSN", custom)

	dsn := DSN()
	if !strings.Contains(dsn, custom) {
		t.Errorf("expected env DSN to win, got %q", dsn)
	}
	if !strings.Contains(dsn, "search_path="+schemaName+",public") {
		t.Errorf("expected process schema appended to env DSN, got %q", dsn)
	}
	if strings.Contains(dsn, defaultDSN) {
		t.Errorf("default DSN must not leak into env-provided value: %q", dsn)
	}
}

func TestDSN_ExplicitSearchPathIsNotOverridden(t *testing.T) {
	custom := "host=h port=1 user=u dbname=d search_path=custom_schema"
	t.Setenv("EMS_TEST_DATABASE_DSN", custom)

	if got := DSN(); got != custom {
		t.Errorf("an explicit search_path must be respected, got %q", got)
	}
}
