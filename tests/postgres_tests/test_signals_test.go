package postgres_tests

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestSignals ports postgres_tests/test_signals.py (5 tests).
func TestSignals(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	assertOIDs := func(t *testing.T, oids []int64) {
		t.Helper()
		if len(oids) == 0 {
			t.Fatalf("expected non-empty OIDs slice, got %v", oids)
		}
		for _, oid := range oids {
			if oid <= 0 {
				t.Fatalf("expected positive OID, got %d", oid)
			}
		}
	}

	// OIDTests (5)
	tc.RunCtx("OIDTests/test_hstore_cache", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		orm.ClearHStoreOIDCache()
		_, _, err := orm.GetHStoreOIDs(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, _, err := orm.GetHStoreOIDs(ctx, db)
			ormtest.AssertNoError(t, err)
		})
	})

	tc.RunCtx("OIDTests/test_citext_cache", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		orm.ClearCITextOIDCache()
		_, _, err := orm.GetCITextOIDs(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, _, err := orm.GetCITextOIDs(ctx, db)
			ormtest.AssertNoError(t, err)
		})
	})

	tc.RunCtx("OIDTests/test_hstore_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		oids, arrayOIDs, err := orm.GetHStoreOIDs(ctx, db)
		ormtest.AssertNoError(t, err)
		assertOIDs(t, oids)
		assertOIDs(t, arrayOIDs)
	})

	tc.RunCtx("OIDTests/test_citext_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		oids, citextOIDs, err := orm.GetCITextOIDs(ctx, db)
		ormtest.AssertNoError(t, err)
		assertOIDs(t, oids)
		assertOIDs(t, citextOIDs)
	})

	tc.RunCtx("OIDTests/test_register_type_handlers_no_db", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		nodb, err := conn.Open("_nodb", db.Backend(), db.DSN())
		ormtest.AssertNoError(t, err)
		defer nodb.Close()
		ormtest.AssertNumQueries(t, nodb, 0, func() {
			ormtest.AssertNoError(t, orm.RegisterTypeHandlers(ctx, nodb))
		})
	})
}
