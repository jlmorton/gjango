package postgres_tests

import (
	"context"
	"sort"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestUnaccent ports postgres_tests/test_unaccent.py (4 tests; exercising both CharFieldModel and TextFieldModel).
func TestUnaccent(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	seed := func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		t.Helper()
		for _, val := range []string{"àéÖ", "aeO", "aeo"} {
			_, err := orm.Objects[orm.Model](db, meta).Create(ctx, orm.KV{"field": val})
			ormtest.AssertNoError(t, err)
		}
	}

	fieldVals := func(t *testing.T, ctx context.Context, qs *orm.QuerySet[orm.Model]) []string {
		t.Helper()
		rows, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		out := make([]string, len(rows))
		for i, r := range rows {
			v, _ := r.GetFieldValue("field")
			out[i] = toString(v)
		}
		sort.Strings(out)
		return out
	}

	assertSet := func(t *testing.T, got, want []string) {
		t.Helper()
		w := append([]string(nil), want...)
		sort.Strings(w)
		ormtest.AssertValuesEqual(t, got, w, true)
	}

	runForBothModels := func(subName string, fn func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta)) {
		tc.RunCtx(subName, func(t *testing.T, ctx context.Context, db *conn.DB) {
			requirePostgres(t, db)
			t.Run("CharFieldModel", func(t *testing.T) {
				fn(t, ctx, db, CharFieldModelMeta)
			})
			t.Run("TextFieldModel", func(t *testing.T) {
				fn(t, ctx, db, TextFieldModelMeta)
			})
		})
	}

	// UnaccentTest (4)
	runForBothModels("UnaccentTest/test_unaccent", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		got := fieldVals(t, ctx, orm.Objects[orm.Model](db, meta).Filter(orm.KV{"field__unaccent": "aeO"}))
		assertSet(t, got, []string{"àéÖ", "aeO"})
	})

	runForBothModels("UnaccentTest/test_unaccent_chained", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		got := fieldVals(t, ctx, orm.Objects[orm.Model](db, meta).Filter(orm.KV{"field__unaccent__iexact": "aeO"}))
		assertSet(t, got, []string{"àéÖ", "aeO", "aeo"})

		got = fieldVals(t, ctx, orm.Objects[orm.Model](db, meta).Filter(orm.KV{"field__unaccent__endswith": "éÖ"}))
		assertSet(t, got, []string{"àéÖ", "aeO"})
	})

	runForBothModels("UnaccentTest/test_unaccent_with_conforming_strings_off", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		var val string
		ormtest.AssertNoError(t, db.QueryRowContext(ctx, "SHOW standard_conforming_strings").Scan(&val))
		disableConformingStrings := val == "on"
		if disableConformingStrings {
			_, err := db.ExecContext(ctx, "SET standard_conforming_strings TO off")
			ormtest.AssertNoError(t, err)
			defer func() {
				_, _ = db.ExecContext(ctx, "SET standard_conforming_strings TO on")
			}()
		}
		got := fieldVals(t, ctx, orm.Objects[orm.Model](db, meta).Filter(orm.KV{"field__unaccent__endswith": "éÖ"}))
		assertSet(t, got, []string{"àéÖ", "aeO"})
	})

	runForBothModels("UnaccentTest/test_unaccent_accentuated_needle", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		got := fieldVals(t, ctx, orm.Objects[orm.Model](db, meta).Filter(orm.KV{"field__unaccent": "aéÖ"}))
		assertSet(t, got, []string{"àéÖ", "aeO"})
	})
}
