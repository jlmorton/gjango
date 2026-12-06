package many_to_one_null

import (
	"context"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func assertFieldErrorContains(t *testing.T, err error, substr string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	if !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error containing %q, got %q", substr, err.Error())
	}
}

// TestManyToOneNullTests ports Django's ManyToOneNullTests (14 tests).
func TestManyToOneNullTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	r := NewReporter()
	r.Name = "John Smith"
	ormtest.AssertNoError(t, r.Save(ctx, db))

	a := NewArticle()
	a.Headline = "First"
	a.SetReporter(r)
	ormtest.AssertNoError(t, a.Save(ctx, db))

	rArticles, err := r.ArticleSet(db)
	ormtest.AssertNoError(t, err)
	a2Raw, err := rArticles.Create(ctx, orm.KV{"headline": "Second"})
	ormtest.AssertNoError(t, err)
	a2 := a2Raw.(*Article)

	a3 := NewArticle()
	a3.Headline = "Third"
	a3.SetReporter(nil)
	ormtest.AssertNoError(t, a3.Save(ctx, db))

	r2 := NewReporter()
	r2.Name = "Paul Jones"
	ormtest.AssertNoError(t, r2.Save(ctx, db))

	r2Articles, err := r2.ArticleSet(db)
	ormtest.AssertNoError(t, err)
	a4Raw, err := r2Articles.Create(ctx, orm.KV{"headline": "Fourth"})
	ormtest.AssertNoError(t, err)
	a4 := a4Raw.(*Article)

	tc.RunCtx("ManyToOneNullTests/test_get_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rep, err := a.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if rep == nil || rep.ID != r.ID {
			t.Fatalf("expected reporter id %d, got %v", r.ID, rep)
		}
		// Article objects have access to their related Reporter objects.
		rep2, err := a.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if rep2 == nil || rep2.ID != r.ID {
			t.Fatalf("expected reporter id %d, got %v", r.ID, rep2)
		}
	})

	tc.RunCtx("ManyToOneNullTests/test_created_via_related_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rep, err := a2.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if rep == nil || rep.ID != r.ID {
			t.Fatalf("expected reporter id %d, got %v", r.ID, rep)
		}
	})

	tc.RunCtx("ManyToOneNullTests/test_related_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rSet, err := r.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, rSet.All(), []any{a, a2})
		ormtest.AssertQuerySetEqual(t, ctx, rSet.Filter(orm.KV{"headline__startswith": "Fir"}), []any{a})
		cnt, err := rSet.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count=2, got %d", cnt)
		}
	})

	tc.RunCtx("ManyToOneNullTests/test_created_without_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rep, err := a3.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if rep != nil {
			t.Fatalf("expected nil reporter, got %v", rep)
		}
		// Need to reget a3 to refresh the cache
		freshA3, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a3.PK()})
		ormtest.AssertNoError(t, err)
		repFresh, err := freshA3.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if repFresh != nil {
			t.Fatalf("expected nil reporter on fresh a3, got %v", repFresh)
		}
		// Retrieve articles with no reporters set.
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__isnull": true}), []any{freshA3})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter": nil}), []any{freshA3})

		// Set the reporter for the Third article.
		rSet, err := r.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, rSet.All(), []any{a, a2})
		ormtest.AssertNoError(t, rSet.Add(ctx, freshA3))
		ormtest.AssertQuerySetEqual(t, ctx, rSet.All(), []any{a, a2, freshA3})

		// Remove an article from the set, and check that it was removed.
		ormtest.AssertNoError(t, rSet.Remove(ctx, freshA3))
		ormtest.AssertQuerySetEqual(t, ctx, rSet.All(), []any{a, a2})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__isnull": true}), []any{freshA3})
	})

	tc.RunCtx("ManyToOneNullTests/test_remove_from_wrong_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r2Set, err := r2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, r2Set.All(), []any{a4})

		rSet, err := r.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		err = rSet.Remove(ctx, a4)
		ormtest.AssertDoesNotExist(t, err)

		ormtest.AssertQuerySetEqual(t, ctx, r2Set.All(), []any{a4})
	})

	tc.RunCtx("ManyToOneNullTests/test_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r2Set, err := r2.ArticleSet(db)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, r2Set.Set(ctx, []orm.Model{a2, a3}))
		ormtest.AssertQuerySetEqual(t, ctx, r2Set.All(), []any{a2, a3})

		ormtest.AssertNoError(t, r2Set.Set(ctx, []orm.Model{a3, a4}, orm.WithClear()))
		ormtest.AssertQuerySetEqual(t, ctx, r2Set.All(), []any{a4, a3})

		ormtest.AssertNoError(t, r2Set.Set(ctx, nil))
		ormtest.AssertQuerySetEqual(t, ctx, r2Set.All(), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__isnull": true}), []any{a4, a2, a3})
	})

	tc.RunCtx("ManyToOneNullTests/test_set_clear_non_bulk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rSet, err := r.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		// 2 queries for clear(), 1 for add(), and 1 to select objects.
		ormtest.AssertNumQueries(t, db, 4, func() {
			ormtest.AssertNoError(t, rSet.Set(ctx, []orm.Model{a}, orm.WithBulk(false), orm.WithClear()))
		})
	})

	tc.RunCtx("ManyToOneNullTests/test_assign_clear_related_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r2Set, err := r2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, r2Set.Set(ctx, []orm.Model{a2, a3}))
		ormtest.AssertQuerySetEqual(t, ctx, r2Set.All(), []any{a2, a3})

		rSet, err := r.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rSet.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, rSet.All(), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__isnull": true}), []any{a, a4})
	})

	tc.RunCtx("ManyToOneNullTests/test_assign_with_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r2Set, err := r2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, r2Set.Set(ctx, []orm.Model{a2, a3}))

		qs := r2Set.Filter(orm.KV{"headline": "Second"})
		objs, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, r2Set.Set(ctx, objs))

		cnt, err := r2Set.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected r2Set.Count=1, got %d", cnt)
		}
		qsCnt, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if qsCnt != 1 {
			t.Fatalf("expected qs.Count=1, got %d", qsCnt)
		}
	})

	tc.RunCtx("ManyToOneNullTests/test_add_efficiency", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rep, err := ReporterObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)
		articles := make([]orm.Model, 0, 3)
		for range 3 {
			art, err := ArticleObjects(db).Create(ctx, nil)
			ormtest.AssertNoError(t, err)
			articles = append(articles, art)
		}
		repSet, err := rep.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 1, func() {
			ormtest.AssertNoError(t, repSet.Add(ctx, articles...))
		})
		cnt, err := repSet.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("expected count=3, got %d", cnt)
		}
	})

	tc.RunCtx("ManyToOneNullTests/test_clear_efficiency", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rep, err := ReporterObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)
		repSet, err := rep.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		for range 3 {
			_, err := repSet.Create(ctx, nil)
			ormtest.AssertNoError(t, err)
		}
		ormtest.AssertNumQueries(t, db, 1, func() {
			ormtest.AssertNoError(t, repSet.Clear(ctx))
		})
		cnt, err := repSet.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected count=0, got %d", cnt)
		}
	})

	tc.RunCtx("ManyToOneNullTests/test_related_null_to_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c1, err := CarObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)
		d1, err := DriverObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)
		car, err := d1.Car(ctx, db)
		ormtest.AssertNoError(t, err)
		if car != nil {
			t.Fatalf("expected d1.Car to be nil, got %v", car)
		}
		c1Drivers, err := c1.Drivers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			ormtest.AssertQuerySetEqual(t, ctx, c1Drivers.All(), []any{})
		})
	})

	tc.RunCtx("ManyToOneNullTests/test_unsaved", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c := NewCar()
		c.Make = types.Some("Ford")
		_, err := c.Drivers(db)
		assertFieldErrorContains(t, err, "'Car' instance needs to have a primary key value before this relationship can be used.")
	})

	tc.RunCtx("ManyToOneNullTests/test_related_null_to_field_related_managers", func(t *testing.T, ctx context.Context, db *conn.DB) {
		car, err := CarObjects(db).Create(ctx, orm.KV{"make": nil})
		ormtest.AssertNoError(t, err)
		driver, err := DriverObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)

		drivers, err := car.Drivers(db)
		ormtest.AssertNoError(t, err)

		msg := `needs to have a value for field "make" before this relationship can be used.`
		assertFieldErrorContains(t, drivers.Add(ctx, driver), msg)
		_, err = drivers.Create(ctx, nil)
		assertFieldErrorContains(t, err, msg)
		_, _, err = drivers.GetOrCreate(ctx, nil)
		assertFieldErrorContains(t, err, msg)
		_, _, err = drivers.UpdateOrCreate(ctx, nil)
		assertFieldErrorContains(t, err, msg)
		assertFieldErrorContains(t, drivers.Remove(ctx, driver), msg)
		assertFieldErrorContains(t, drivers.Clear(ctx), msg)
		assertFieldErrorContains(t, drivers.Set(ctx, []orm.Model{driver}), msg)

		ormtest.AssertNumQueries(t, db, 0, func() {
			cnt, err := drivers.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 0 {
				t.Fatalf("expected count=0, got %d", cnt)
			}
		})
	})
}
