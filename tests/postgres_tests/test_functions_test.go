package postgres_tests

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestFunctions ports postgres_tests/test_functions.py (2 tests).
func TestFunctions(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	// TestTransactionNow (1)
	tc.RunCtx("TestTransactionNow/test_transaction_now", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		m1, err := orm.Objects[*NowTestModel](db, NowTestModelMeta).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		m2, err := orm.Objects[*NowTestModel](db, NowTestModelMeta).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		_, err = orm.Objects[*NowTestModel](db, NowTestModelMeta).Filter(orm.KV{"id": m1.ID}).Update(ctx, orm.KV{"when": orm.TransactionNow()})
		ormtest.AssertNoError(t, err)
		time.Sleep(100 * time.Millisecond)
		_, err = orm.Objects[*NowTestModel](db, NowTestModelMeta).Filter(orm.KV{"id": m2.ID}).Update(ctx, orm.KV{"when": orm.TransactionNow()})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, m1))
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, m2))

		if m1.When == nil || m2.When == nil {
			t.Fatalf("expected non-nil timestamps, got m1=%v m2=%v", m1.When, m2.When)
		}
		if !m1.When.Equal(*m2.When) {
			t.Fatalf("expected TransactionNow timestamps in same tx to be equal: m1=%v m2=%v", m1.When, m2.When)
		}
	})

	// TestRandomUUID (1)
	tc.RunCtx("TestRandomUUID/test_random_uuid", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		m1, err := orm.Objects[*UUIDTestModel](db, UUIDTestModelMeta).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		m2, err := orm.Objects[*UUIDTestModel](db, UUIDTestModelMeta).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		_, err = orm.Objects[*UUIDTestModel](db, UUIDTestModelMeta).All().Update(ctx, orm.KV{"uuid": orm.RandomUUID()})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, m1))
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, m2))

		if m1.UUID == nil || m2.UUID == nil {
			t.Fatalf("expected non-nil UUIDs, got m1=%v m2=%v", m1.UUID, m2.UUID)
		}
		if *m1.UUID == uuid.Nil {
			t.Fatalf("expected non-zero UUID")
		}
		if *m1.UUID == *m2.UUID {
			t.Fatalf("expected distinct random UUIDs, both were %v", *m1.UUID)
		}
	})
}
