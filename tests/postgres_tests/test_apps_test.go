package postgres_tests

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestApps ports postgres_tests/test_apps.py (3 tests).
func TestApps(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	// PostgresConfigTests (3)
	tc.RunCtx("PostgresConfigTests/test_install_app_no_warning", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		orm.ClearHStoreOIDCache()
		queries := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertNoError(t, orm.RegisterTypeHandlers(ctx, db))
		})
		if len(queries) < 1 {
			t.Fatalf("expected >= 1 query when registering type handlers with cleared OID cache, got %d", len(queries))
		}
	})

	tc.RunCtx("PostgresConfigTests/test_register_type_handlers_connection", func(t *testing.T, _ context.Context, db *conn.DB) {
		requirePostgres(t, db)
		orm.DisconnectPostgresTypeHandlers()
		if orm.ConnectionCreated.ReceiverCount() != 0 {
			t.Fatalf("expected 0 ConnectionCreated receivers before ready, got %d", orm.ConnectionCreated.ReceiverCount())
		}
		orm.ConnectPostgresTypeHandlers()
		if orm.ConnectionCreated.ReceiverCount() != 1 {
			t.Fatalf("expected 1 ConnectionCreated receiver when postgres app installed, got %d", orm.ConnectionCreated.ReceiverCount())
		}
		orm.DisconnectPostgresTypeHandlers()
		if orm.ConnectionCreated.ReceiverCount() != 0 {
			t.Fatalf("expected 0 ConnectionCreated receivers after uninstall, got %d", orm.ConnectionCreated.ReceiverCount())
		}
	})

	tc.RunCtx("PostgresConfigTests/test_register_serializer_for_migrations", func(t *testing.T, _ context.Context, _ *conn.DB) {
		migrations.UnregisterPostgresSerializers()
		defer migrations.UnregisterPostgresSerializers()

		d1 := orm.NewEmptyRange()
		d2 := orm.NewRangeValue(nil, nil, "[]")
		dec1, _ := types.ParseDecimal("1.0")
		dec5, _ := types.ParseDecimal("5.0")
		d3 := orm.NewRangeValue(dec1, dec5, "()")
		d4 := orm.NewRangeValue(1, 10)
		d5 := orm.NewRangeValue(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC), "[)")

		cases := []struct {
			name string
			val  orm.RangeValue
			f    orm.Field
		}{
			{"DateRange_empty", d1, orm.NewDateRangeField("", orm.WithDefault(d1))},
			{"DateTimeRange_closed", d2, orm.NewDateTimeRangeField("", orm.WithDefault(d2))},
			{"DecimalRange", d3, orm.NewDecimalRangeField("", orm.WithDefault(d3))},
			{"IntegerRange", d4, orm.NewIntegerRangeField("", orm.WithDefault(d4))},
			{"DateTimeRange_bounds", d5, orm.NewDateTimeRangeField("", orm.WithDefault(d5))},
		}

		writer := migrations.MigrationWriter{}
		assertNotSerializable := func() {
			for _, tc := range cases {
				t.Run(tc.name+"_unregistered", func(t *testing.T) {
					_, _, err := writer.Serialize(tc.f)
					if err == nil || !strings.Contains(err.Error(), "Cannot serialize") {
						t.Fatalf("expected Cannot serialize error, got %v", err)
					}
				})
			}
		}

		assertNotSerializable()
		migrations.RegisterPostgresSerializers()
		for _, tc := range cases {
			t.Run(tc.name+"_registered", func(t *testing.T) {
				code, imports, err := writer.Serialize(tc.f)
				ormtest.AssertNoError(t, err)
				if _, ok := imports["import psycopg.types.range"]; !ok {
					t.Fatalf("expected import psycopg.types.range in %v", imports)
				}
				if !strings.Contains(code, "psycopg.types.range.Range(") {
					t.Fatalf("expected psycopg.types.range.Range in %q", code)
				}
			})
		}
		migrations.UnregisterPostgresSerializers()
		assertNotSerializable()
	})
}
