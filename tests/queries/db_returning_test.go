package queries

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestReturningValues(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	suite.RunTestCase("ReturningValuesTests/test_insert_returning", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().CanReturnColumnsFromInsert() {
			t.Skip("backend does not support can_return_columns_from_insert")
		}
		queries := ormtest.CaptureQueries(t, db, func() {
			_, err := DumbCategoryObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
		})
		if len(queries) == 0 {
			t.Fatal("expected at least 1 captured query")
		}
		qn := db.Backend().Operations().QuoteName
		expectedFrag := fmt.Sprintf("RETURNING %s.%s", qn(DumbCategoryMeta.DBTable), qn("id"))
		lastSQL := queries[len(queries)-1].SQL
		if !strings.Contains(lastSQL, expectedFrag) && !strings.Contains(lastSQL, "RETURNING "+qn("id")) {
			t.Fatalf("expected RETURNING fragment in SQL %q", lastSQL)
		}
	})

	suite.RunTestCase("ReturningValuesTests/test_insert_returning_non_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().CanReturnColumnsFromInsert() {
			t.Skip("backend does not support can_return_columns_from_insert")
		}
		obj, err := NonIntegerPKReturningModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		if obj.Created.IsZero() {
			t.Fatal("expected non-zero Created timestamp from RETURNING")
		}
	})

	suite.RunTestCase("ReturningValuesTests/test_insert_returning_multiple", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().CanReturnColumnsFromInsert() {
			t.Skip("backend does not support can_return_columns_from_insert")
		}
		var obj *ReturningModel
		queries := ormtest.CaptureQueries(t, db, func() {
			var err error
			obj, err = ReturningModelObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
		})
		if len(queries) == 0 {
			t.Fatal("expected at least 1 captured query")
		}
		lastSQL := queries[len(queries)-1].SQL
		if !strings.Contains(lastSQL, "RETURNING") || !strings.Contains(lastSQL, "created") || !strings.Contains(lastSQL, "id") {
			t.Fatalf("expected RETURNING id, created in SQL %q", lastSQL)
		}
		if obj.ID == 0 {
			t.Fatal("expected non-zero PK")
		}
		if obj.Created.IsZero() {
			t.Fatal("expected non-zero Created timestamp")
		}
	})

	suite.RunTestCase("ReturningValuesTests/test_bulk_insert", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		feat := db.Backend().Features()
		if !feat.CanReturnColumnsFromInsert() || !feat.CanReturnColumnsFromBulkInsert() {
			t.Skip("backend does not support can_return_rows_from_bulk_insert")
		}
		objs := []*ReturningModel{
			NewReturningModel(),
			func() *ReturningModel { m := NewReturningModel(); m.ID = 1 << 11; return m }(),
			NewReturningModel(),
		}
		_, err := ReturningModelObjects(db).BulkCreate(ctx, objs)
		ormtest.AssertNoError(t, err)
		for i, obj := range objs {
			if obj.ID == 0 {
				t.Fatalf("obj[%d]: expected non-zero PK", i)
			}
			if obj.Created.IsZero() {
				t.Fatalf("obj[%d]: expected non-zero Created timestamp", i)
			}
		}
	})
}
