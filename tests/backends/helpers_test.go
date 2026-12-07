package backends

import (
	"context"
	"os"
	"testing"

	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func newBackendsSuite(t *testing.T) (*backendsModels, *ormtest.Suite) {
	t.Helper()
	m := buildBackendsModels()
	if os.Getenv(ormtest.EnvBackend) == "postgresql" {
		m.Registry.TruncateDefaultTableNames(postgresql.New())
	}
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: m.Registry,
	})
	return m, suite
}

// openSecondaryConn opens an independent *conn.DB for multi-DB connection-level tests
// (e.g. "other" alias wrappers / nodb cursor) on both SQLite and PostgreSQL.
func openSecondaryConn(t *testing.T, primary *conn.DB) *conn.DB {
	t.Helper()
	dsn := os.Getenv(ormtest.EnvOtherDSN)
	if dsn == "" {
		if primary.Backend().Vendor() == "sqlite" {
			dsn = ":memory:"
		} else {
			dsn = os.Getenv(ormtest.EnvDSN)
		}
	}
	other, err := conn.Open("other", primary.Backend(), dsn)
	ormtest.AssertNoError(t, err)
	t.Cleanup(func() { _ = other.Close() })
	return other
}

func saveModel(t *testing.T, ctx context.Context, db *conn.DB, _ *orm.Registry, obj orm.Model) {
	t.Helper()
	if err := orm.Save(ctx, db, obj); err != nil {
		t.Fatalf("Save(%s) failed: %v", obj.ModelMeta().ObjectName, err)
	}
}

func assertEq[T comparable](t *testing.T, want, got T) {
	t.Helper()
	if want != got {
		t.Fatalf("want %v, got %v", want, got)
	}
}
