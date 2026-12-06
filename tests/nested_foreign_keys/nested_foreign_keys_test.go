package nested_foreign_keys

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func assertLen[T orm.Model](t *testing.T, ctx context.Context, qs *orm.QuerySet[T], want int) {
	t.Helper()
	got, err := qs.Fetch(ctx)
	ormtest.AssertNoError(t, err)
	if len(got) != want {
		t.Fatalf("expected %d rows, got %d", want, len(got))
	}
}

func assertValuesLen[T orm.Model](t *testing.T, ctx context.Context, qs *orm.QuerySet[T], want int, fields ...string) {
	t.Helper()
	got, err := qs.Values(ctx, fields...)
	ormtest.AssertNoError(t, err)
	if len(got) != want {
		t.Fatalf("expected %d value rows, got %d", want, len(got))
	}
}

func assertCount[T orm.Model](t *testing.T, ctx context.Context, qs *orm.QuerySet[T], want int64) {
	t.Helper()
	got, err := qs.Count(ctx)
	ormtest.AssertNoError(t, err)
	if got != want {
		t.Fatalf("expected count %d, got %d", want, got)
	}
}

// TestNestedForeignKeysTests ports Django's NestedForeignKeysTests (5 tests) and
// DeeplyNestedForeignKeysTests (2 tests).
func TestNestedForeignKeysTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			PersonMeta,
			MovieMeta,
			EventMeta,
			ScreeningMeta,
			ScreeningNullFKMeta,
			PackageMeta,
			PackageNullFKMeta,
		},
	})

	ctx := context.Background()
	db := suite.DB()
	director, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Terry Gilliam / Terry Jones"})
	ormtest.AssertNoError(t, err)
	movie, err := MovieObjects(db).Create(ctx, orm.KV{"title": "Monty Python and the Holy Grail", "director": director})
	ormtest.AssertNoError(t, err)

	suite.RunTestCase("NestedForeignKeysTests/test_inheritance", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		_, err := EventObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = ScreeningObjects(db).Create(ctx, orm.KV{"movie": movie})
		ormtest.AssertNoError(t, err)

		assertLen(t, ctx, EventObjects(db).All(), 2)
		assertLen(t, ctx, EventObjects(db).SelectRelated("screening"), 2)
		assertLen(t, ctx, EventObjects(db).SelectRelated("screening__movie"), 2)

		assertValuesLen(t, ctx, EventObjects(db).All(), 2)
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__pk")
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__movie__pk")
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__movie__title")
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__movie__pk", "screening__movie__title")

		assertCount(t, ctx, EventObjects(db).Filter(orm.KV{"screening__movie": movie}), 1)
		assertCount(t, ctx, EventObjects(db).Exclude(orm.KV{"screening__movie": movie}), 1)
	})

	suite.RunTestCase("NestedForeignKeysTests/test_inheritance_null_FK", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		_, err := EventObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = ScreeningNullFKObjects(db).Create(ctx, orm.KV{"movie": nil})
		ormtest.AssertNoError(t, err)
		_, err = ScreeningNullFKObjects(db).Create(ctx, orm.KV{"movie": movie})
		ormtest.AssertNoError(t, err)

		assertLen(t, ctx, EventObjects(db).All(), 3)
		assertLen(t, ctx, EventObjects(db).SelectRelated("screeningnullfk"), 3)
		assertLen(t, ctx, EventObjects(db).SelectRelated("screeningnullfk__movie"), 3)

		assertValuesLen(t, ctx, EventObjects(db).All(), 3)
		assertValuesLen(t, ctx, EventObjects(db).All(), 3, "screeningnullfk__pk")
		assertValuesLen(t, ctx, EventObjects(db).All(), 3, "screeningnullfk__movie__pk")
		assertValuesLen(t, ctx, EventObjects(db).All(), 3, "screeningnullfk__movie__title")
		assertValuesLen(t, ctx, EventObjects(db).All(), 3, "screeningnullfk__movie__pk", "screeningnullfk__movie__title")

		assertCount(t, ctx, EventObjects(db).Filter(orm.KV{"screeningnullfk__movie": movie}), 1)
		assertCount(t, ctx, EventObjects(db).Exclude(orm.KV{"screeningnullfk__movie": movie}), 2)
	})

	suite.RunTestCase("NestedForeignKeysTests/test_null_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		screening, err := ScreeningNullFKObjects(db).Create(ctx, orm.KV{"movie": nil})
		ormtest.AssertNoError(t, err)
		_, err = ScreeningNullFKObjects(db).Create(ctx, orm.KV{"movie": movie})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(t, ctx, ScreeningNullFKObjects(db).Exclude(orm.KV{"movie__id": movie.PK()}), []any{screening})
	})

	suite.RunTestCase("NestedForeignKeysTests/test_explicit_ForeignKey", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		_, err := PackageObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		screening, err := ScreeningObjects(db).Create(ctx, orm.KV{"movie": movie})
		ormtest.AssertNoError(t, err)
		_, err = PackageObjects(db).Create(ctx, orm.KV{"screening": screening})
		ormtest.AssertNoError(t, err)

		assertLen(t, ctx, PackageObjects(db).All(), 2)
		assertLen(t, ctx, PackageObjects(db).SelectRelated("screening"), 2)
		assertLen(t, ctx, PackageObjects(db).SelectRelated("screening__movie"), 2)

		assertValuesLen(t, ctx, PackageObjects(db).All(), 2)
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__pk")
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__movie__pk")
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__movie__title")
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__movie__pk", "screening__movie__title")

		assertCount(t, ctx, PackageObjects(db).Filter(orm.KV{"screening__movie": movie}), 1)
		assertCount(t, ctx, PackageObjects(db).Exclude(orm.KV{"screening__movie": movie}), 1)
	})

	suite.RunTestCase("NestedForeignKeysTests/test_explicit_ForeignKey_NullFK", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		_, err := PackageNullFKObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		screening, err := ScreeningNullFKObjects(db).Create(ctx, orm.KV{"movie": nil})
		ormtest.AssertNoError(t, err)
		screeningWithMovie, err := ScreeningNullFKObjects(db).Create(ctx, orm.KV{"movie": movie})
		ormtest.AssertNoError(t, err)
		_, err = PackageNullFKObjects(db).Create(ctx, orm.KV{"screening": screening})
		ormtest.AssertNoError(t, err)
		_, err = PackageNullFKObjects(db).Create(ctx, orm.KV{"screening": screeningWithMovie})
		ormtest.AssertNoError(t, err)

		assertLen(t, ctx, PackageNullFKObjects(db).All(), 3)
		assertLen(t, ctx, PackageNullFKObjects(db).SelectRelated("screening"), 3)
		assertLen(t, ctx, PackageNullFKObjects(db).SelectRelated("screening__movie"), 3)

		assertValuesLen(t, ctx, PackageNullFKObjects(db).All(), 3)
		assertValuesLen(t, ctx, PackageNullFKObjects(db).All(), 3, "screening__pk")
		assertValuesLen(t, ctx, PackageNullFKObjects(db).All(), 3, "screening__movie__pk")
		assertValuesLen(t, ctx, PackageNullFKObjects(db).All(), 3, "screening__movie__title")
		assertValuesLen(t, ctx, PackageNullFKObjects(db).All(), 3, "screening__movie__pk", "screening__movie__title")

		assertCount(t, ctx, PackageNullFKObjects(db).Filter(orm.KV{"screening__movie": movie}), 1)
		assertCount(t, ctx, PackageNullFKObjects(db).Exclude(orm.KV{"screening__movie": movie}), 2)
	})

	suite.RunTestCase("DeeplyNestedForeignKeysTests/test_inheritance", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		_, err := EventObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = ScreeningObjects(db).Create(ctx, orm.KV{"movie": movie})
		ormtest.AssertNoError(t, err)

		assertLen(t, ctx, EventObjects(db).All(), 2)
		assertLen(t, ctx, EventObjects(db).SelectRelated("screening__movie__director"), 2)

		assertValuesLen(t, ctx, EventObjects(db).All(), 2)
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__movie__director__pk")
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__movie__director__name")
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__movie__director__pk", "screening__movie__director__name")
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__movie__pk", "screening__movie__director__pk")
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__movie__pk", "screening__movie__director__name")
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__movie__title", "screening__movie__director__pk")
		assertValuesLen(t, ctx, EventObjects(db).All(), 2, "screening__movie__title", "screening__movie__director__name")

		assertCount(t, ctx, EventObjects(db).Filter(orm.KV{"screening__movie__director": director}), 1)
		assertCount(t, ctx, EventObjects(db).Exclude(orm.KV{"screening__movie__director": director}), 1)
	})

	suite.RunTestCase("DeeplyNestedForeignKeysTests/test_explicit_ForeignKey", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		_, err := PackageObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		screening, err := ScreeningObjects(db).Create(ctx, orm.KV{"movie": movie})
		ormtest.AssertNoError(t, err)
		_, err = PackageObjects(db).Create(ctx, orm.KV{"screening": screening})
		ormtest.AssertNoError(t, err)

		assertLen(t, ctx, PackageObjects(db).All(), 2)
		assertLen(t, ctx, PackageObjects(db).SelectRelated("screening__movie__director"), 2)

		assertValuesLen(t, ctx, PackageObjects(db).All(), 2)
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__movie__director__pk")
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__movie__director__name")
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__movie__director__pk", "screening__movie__director__name")
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__movie__pk", "screening__movie__director__pk")
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__movie__pk", "screening__movie__director__name")
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__movie__title", "screening__movie__director__pk")
		assertValuesLen(t, ctx, PackageObjects(db).All(), 2, "screening__movie__title", "screening__movie__director__name")

		assertCount(t, ctx, PackageObjects(db).Filter(orm.KV{"screening__movie__director": director}), 1)
		assertCount(t, ctx, PackageObjects(db).Exclude(orm.KV{"screening__movie__director": director}), 1)
	})
}
