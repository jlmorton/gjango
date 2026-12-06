package from_db_value

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestFromDBValue ports Django's from_db_value.tests suite (6 tests).
func TestFromDBValue(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})
	tc := suite.TestCase(t)

	setupData := func(t *testing.T, ctx context.Context, db *conn.DB) {
		t.Helper()
		_, err := CashModelObjects(db).Create(ctx, orm.KV{"cash": "12.50"})
		ormtest.AssertNoError(t, err)
	}

	tc.RunCtx("FromDBValueTest/test_simple_load", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupData(t, ctx, db)
		instance, err := CashModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		val, ok := instance.State().GetFromDBValue("cash")
		if !ok {
			t.Fatal("expected FromDBValue to be recorded on instance state")
		}
		cash, isCash := val.(Cash)
		if !isCash {
			t.Fatalf("expected Cash, got %T", val)
		}
		want, _ := types.ParseDecimal("12.50")
		if cash.Currency != "USD" || !cash.Decimal.Equal(want) {
			t.Fatalf("got Cash=%+v, want 12.50 USD", cash)
		}
	})

	tc.RunCtx("FromDBValueTest/test_values_list", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupData(t, ctx, db)
		valuesList, err := CashModelObjects(db).ValuesListFlat(ctx, "cash")
		ormtest.AssertNoError(t, err)
		if len(valuesList) != 1 {
			t.Fatalf("len(valuesList) = %d, want 1", len(valuesList))
		}
		if _, isCash := valuesList[0].(Cash); !isCash {
			t.Fatalf("expected Cash in values_list, got %T", valuesList[0])
		}
	})

	tc.RunCtx("FromDBValueTest/test_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupData(t, ctx, db)
		values, err := CashModelObjects(db).Values(ctx, "cash")
		ormtest.AssertNoError(t, err)
		if len(values) != 1 {
			t.Fatalf("len(values) = %d, want 1", len(values))
		}
		if _, isCash := values[0]["cash"].(Cash); !isCash {
			t.Fatalf("expected Cash in values, got %T", values[0]["cash"])
		}
	})

	tc.RunCtx("FromDBValueTest/test_aggregation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupData(t, ctx, db)
		agg, err := CashModelObjects(db).Aggregate(ctx, map[string]orm.Expression{"m": orm.Max("cash")})
		ormtest.AssertNoError(t, err)
		if _, isCash := agg["m"].(Cash); !isCash {
			t.Fatalf("expected Cash in aggregate, got %T", agg["m"])
		}
	})

	tc.RunCtx("FromDBValueTest/test_defer", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupData(t, ctx, db)
		instance, err := CashModelObjects(db).Defer("cash").Get(ctx)
		ormtest.AssertNoError(t, err)
		if !instance.State().IsDeferred("cash") {
			t.Fatal("expected cash field to be deferred")
		}
		cash, err := instance.GetCash(ctx, db)
		ormtest.AssertNoError(t, err)
		want, _ := types.ParseDecimal("12.50")
		if cash.Currency != "USD" || !cash.Decimal.Equal(want) {
			t.Fatalf("got Cash=%+v, want 12.50 USD", cash)
		}
	})

	tc.RunCtx("FromDBValueTest/test_connection", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupData(t, ctx, db)
		instance, err := CashModelObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		cash, err := instance.GetCash(ctx, db)
		ormtest.AssertNoError(t, err)
		if cash.Vendor != db.Backend().Vendor() {
			t.Fatalf("cash.Vendor = %q, want %q", cash.Vendor, db.Backend().Vendor())
		}
	})
}
