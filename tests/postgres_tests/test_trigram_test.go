package postgres_tests

import (
	"context"
	"math"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestTrigram ports postgres_tests/test_trigram.py (10 tests; exercising CharFieldModel and TextFieldModel).
func TestTrigram(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	seed := func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		t.Helper()
		for _, val := range []string{"Matthew", "Cat sat on mat.", "Dog sat on rug."} {
			_, err := orm.Objects[orm.Model](db, meta).Create(ctx, orm.KV{"field": val})
			ormtest.AssertNoError(t, err)
		}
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

	// TrigramTest (10)
	runForBothModels("TrigramTest/test_trigram_search", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		rows, err := orm.Objects[orm.Model](db, meta).Filter(orm.KV{"field__trigram_similar": "Mathew"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 {
			t.Fatalf("expected 1 row, got %d", len(rows))
		}
		v, _ := rows[0].GetFieldValue("field")
		if toString(v) != "Matthew" {
			t.Fatalf("expected Matthew, got %v", v)
		}
	})

	runForBothModels("TrigramTest/test_trigram_word_search", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		obj, err := orm.Objects[orm.Model](db, meta).Create(ctx, orm.KV{"field": "Gumby rides on the path of Middlesbrough"})
		ormtest.AssertNoError(t, err)
		for _, needle := range []string{"Middlesborough", "Middle"} {
			rows, err := orm.Objects[orm.Model](db, meta).Filter(orm.KV{"field__trigram_word_similar": needle}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(rows) != 1 || rows[0].PK() != obj.PK() {
				t.Fatalf("needle=%q expected [%v], got %v", needle, obj.PK(), rows)
			}
		}
	})

	runForBothModels("TrigramTest/test_trigram_strict_word_search_matched", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		obj, err := orm.Objects[orm.Model](db, meta).Create(ctx, orm.KV{"field": "Gumby rides on the path of Middlesbrough"})
		ormtest.AssertNoError(t, err)
		rows, err := orm.Objects[orm.Model](db, meta).Filter(orm.KV{"field__trigram_strict_word_similar": "Middlesborough"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].PK() != obj.PK() {
			t.Fatalf("expected [%v], got %v", obj.PK(), rows)
		}
		rows, err = orm.Objects[orm.Model](db, meta).Filter(orm.KV{"field__trigram_strict_word_similar": "Middle"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 0 {
			t.Fatalf("expected 0 rows, got %d", len(rows))
		}
	})

	runForBothModels("TrigramTest/test_trigram_similarity", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		search := "Bat sat on cat."
		vals, err := orm.Objects[orm.Model](db, meta).
			Filter(orm.KV{"field__trigram_similar": search}).
			Annotate(map[string]orm.Expression{"similarity": orm.TrigramSimilarity("field", search)}).
			OrderBy("-similarity").
			ValuesList(ctx, "field", "similarity")
		ormtest.AssertNoError(t, err)
		want := []struct {
			field string
			sim   float64
		}{
			{"Cat sat on mat.", 0.625},
			{"Dog sat on rug.", 0.333333},
		}
		if len(vals) != len(want) {
			t.Fatalf("expected %d rows, got %d (%v)", len(want), len(vals), vals)
		}
		for i, w := range want {
			gotF := toString(vals[i][0])
			gotS := math.Round(*toFloat64Ptr(vals[i][1])*1e6) / 1e6
			if gotF != w.field || gotS != w.sim {
				t.Fatalf("row %d: got (%q, %v), want (%q, %v)", i, gotF, gotS, w.field, w.sim)
			}
		}
	})

	runForBothModels("TrigramTest/test_trigram_word_similarity", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		search := "mat"
		vals, err := orm.Objects[orm.Model](db, meta).
			Filter(orm.KV{"field__trigram_word_similar": search}).
			Annotate(map[string]orm.Expression{"word_similarity": orm.TrigramWordSimilarity(search, "field")}).
			OrderBy("-word_similarity").
			Values(ctx, "field", "word_similarity")
		ormtest.AssertNoError(t, err)
		if len(vals) != 2 {
			t.Fatalf("expected 2 rows, got %v", vals)
		}
		if vals[0]["field"] != "Cat sat on mat." || *toFloat64Ptr(vals[0]["word_similarity"]) != 1.0 {
			t.Fatalf("row 0 unexpected: %v", vals[0])
		}
		if vals[1]["field"] != "Matthew" || *toFloat64Ptr(vals[1]["word_similarity"]) != 0.75 {
			t.Fatalf("row 1 unexpected: %v", vals[1])
		}
	})

	runForBothModels("TrigramTest/test_trigram_strict_word_similarity", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		search := "matt"
		vals, err := orm.Objects[orm.Model](db, meta).
			Filter(orm.KV{"field__trigram_word_similar": search}).
			Annotate(map[string]orm.Expression{"word_similarity": orm.TrigramStrictWordSimilarity(search, "field")}).
			OrderBy("-word_similarity").
			Values(ctx, "field", "word_similarity")
		ormtest.AssertNoError(t, err)
		if len(vals) != 2 {
			t.Fatalf("expected 2 rows, got %v", vals)
		}
		if vals[0]["field"] != "Cat sat on mat." || *toFloat64Ptr(vals[0]["word_similarity"]) != 0.5 {
			t.Fatalf("row 0 unexpected: %v", vals[0])
		}
		got1 := math.Round(*toFloat64Ptr(vals[1]["word_similarity"])*1e7) / 1e7
		if vals[1]["field"] != "Matthew" || math.Abs(got1-0.44444445) > 1e-6 {
			t.Fatalf("row 1 unexpected: %v", vals[1])
		}
	})

	runForBothModels("TrigramTest/test_trigram_similarity_alternate", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		vals, err := orm.Objects[orm.Model](db, meta).
			Annotate(map[string]orm.Expression{"distance": orm.TrigramDistance("field", "Bat sat on cat.")}).
			Filter(orm.KV{"distance__lte": 0.7}).
			OrderBy("distance").
			ValuesList(ctx, "field", "distance")
		ormtest.AssertNoError(t, err)
		want := []struct {
			field string
			dist  float64
		}{
			{"Cat sat on mat.", 0.375},
			{"Dog sat on rug.", 0.666667},
		}
		if len(vals) != len(want) {
			t.Fatalf("expected %d rows, got %d (%v)", len(want), len(vals), vals)
		}
		for i, w := range want {
			gotF := toString(vals[i][0])
			gotD := math.Round(*toFloat64Ptr(vals[i][1])*1e6) / 1e6
			if gotF != w.field || gotD != w.dist {
				t.Fatalf("row %d: got (%q, %v), want (%q, %v)", i, gotF, gotD, w.field, w.dist)
			}
		}
	})

	runForBothModels("TrigramTest/test_trigram_word_similarity_alternate", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		vals, err := orm.Objects[orm.Model](db, meta).
			Annotate(map[string]orm.Expression{"word_distance": orm.TrigramWordDistance("mat", "field")}).
			Filter(orm.KV{"word_distance__lte": 0.7}).
			OrderBy("word_distance").
			Values(ctx, "field", "word_distance")
		ormtest.AssertNoError(t, err)
		if len(vals) != 2 {
			t.Fatalf("expected 2 rows, got %v", vals)
		}
		if vals[0]["field"] != "Cat sat on mat." || *toFloat64Ptr(vals[0]["word_distance"]) != 0 {
			t.Fatalf("row 0 unexpected: %v", vals[0])
		}
		if vals[1]["field"] != "Matthew" || *toFloat64Ptr(vals[1]["word_distance"]) != 0.25 {
			t.Fatalf("row 1 unexpected: %v", vals[1])
		}
	})

	runForBothModels("TrigramTest/test_trigram_strict_word_distance", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		vals, err := orm.Objects[orm.Model](db, meta).
			Annotate(map[string]orm.Expression{"word_distance": orm.TrigramStrictWordDistance("matt", "field")}).
			Filter(orm.KV{"word_distance__lte": 0.7}).
			OrderBy("word_distance").
			Values(ctx, "field", "word_distance")
		ormtest.AssertNoError(t, err)
		if len(vals) != 2 {
			t.Fatalf("expected 2 rows, got %v", vals)
		}
		if vals[0]["field"] != "Cat sat on mat." || *toFloat64Ptr(vals[0]["word_distance"]) != 0.5 {
			t.Fatalf("row 0 unexpected: %v", vals[0])
		}
		if vals[1]["field"] != "Matthew" || math.Abs(*toFloat64Ptr(vals[1]["word_distance"])-0.5555556) > 1e-6 {
			t.Fatalf("row 1 unexpected: %v", vals[1])
		}
	})

	runForBothModels("TrigramTest/test_trigram_concat_precedence", func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta) {
		seed(t, ctx, db, meta)
		f, _ := meta.GetField("field")
		concatExpr := orm.Concat(orm.NewValue("I'm "), orm.F("field"))
		concatExpr.OutputField = f
		vals, err := orm.Objects[orm.Model](db, meta).
			Annotate(map[string]orm.Expression{"concat_result": concatExpr}).
			Filter(orm.KV{"concat_result__trigram_similar": "im matthew"}).
			Values(ctx, "field")
		ormtest.AssertNoError(t, err)
		if len(vals) != 1 || vals[0]["field"] != "Matthew" {
			t.Fatalf("expected [{field: Matthew}], got %v", vals)
		}
	})
}
