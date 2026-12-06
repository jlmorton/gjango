package update

import (
	"context"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestUpdate(t *testing.T) {
	t.Run("SimpleTest", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
		ctx := context.Background()
		db := tc.DB()

		// setUpTestData
		a1, err := AObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		a2, err := AObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		for i := 0; i < 20; i++ {
			_, err := BObjects(db).Create(ctx, orm.KV{"a": a1})
			ormtest.AssertNoError(t, err)
			_, err = DObjects(db).Create(ctx, orm.KV{"a": a1})
			ormtest.AssertNoError(t, err)
		}

		tc.RunCtx("test_nonempty_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
			bSet, err := a1.BSet(db)
			ormtest.AssertNoError(t, err)
			numUpdated, err := bSet.All().Update(ctx, orm.KV{"y": 100})
			ormtest.AssertNoError(t, err)
			if numUpdated != 20 {
				t.Fatalf("expected numUpdated=20, got %d", numUpdated)
			}
			cnt, err := BObjects(db).Filter(orm.KV{"y": 100}).Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 20 {
				t.Fatalf("expected cnt=20, got %d", cnt)
			}
		})

		tc.RunCtx("test_empty_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
			bSet, err := a2.BSet(db)
			ormtest.AssertNoError(t, err)
			numUpdated, err := bSet.All().Update(ctx, orm.KV{"y": 100})
			ormtest.AssertNoError(t, err)
			if numUpdated != 0 {
				t.Fatalf("expected numUpdated=0, got %d", numUpdated)
			}
			cnt, err := BObjects(db).Filter(orm.KV{"y": 100}).Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 0 {
				t.Fatalf("expected cnt=0, got %d", cnt)
			}
		})

		tc.RunCtx("test_nonempty_update_with_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
			dSet, err := a1.DSet(db)
			ormtest.AssertNoError(t, err)
			numUpdated, err := dSet.All().Update(ctx, orm.KV{"y": 100})
			ormtest.AssertNoError(t, err)
			if numUpdated != 20 {
				t.Fatalf("expected numUpdated=20, got %d", numUpdated)
			}
			cnt, err := DObjects(db).Filter(orm.KV{"y": 100}).Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 20 {
				t.Fatalf("expected cnt=20, got %d", cnt)
			}
		})

		tc.RunCtx("test_empty_update_with_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
			dSet, err := a2.DSet(db)
			ormtest.AssertNoError(t, err)
			numUpdated, err := dSet.All().Update(ctx, orm.KV{"y": 100})
			ormtest.AssertNoError(t, err)
			if numUpdated != 0 {
				t.Fatalf("expected numUpdated=0, got %d", numUpdated)
			}
			cnt, err := DObjects(db).Filter(orm.KV{"y": 100}).Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 0 {
				t.Fatalf("expected cnt=0, got %d", cnt)
			}
		})

		tc.RunCtx("test_foreign_key_update_with_id", func(t *testing.T, ctx context.Context, db *conn.DB) {
			dSet1, err := a1.DSet(db)
			ormtest.AssertNoError(t, err)
			numUpdated, err := dSet1.All().Update(ctx, orm.KV{"a_id": a2})
			ormtest.AssertNoError(t, err)
			if numUpdated != 20 {
				t.Fatalf("expected numUpdated=20, got %d", numUpdated)
			}
			dSet2, err := a2.DSet(db)
			ormtest.AssertNoError(t, err)
			cnt, err := dSet2.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 20 {
				t.Fatalf("expected a2.d_set.count()=20, got %d", cnt)
			}
		})
	})

	t.Run("AdvancedTests", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
		ctx := context.Background()
		db := tc.DB()

		// setUpTestData
		d0, err := DataPointObjects(db).Create(ctx, orm.KV{"name": "d0", "value": "apple"})
		ormtest.AssertNoError(t, err)
		_, err = DataPointObjects(db).Create(ctx, orm.KV{"name": "d2", "value": "banana"})
		ormtest.AssertNoError(t, err)
		d3, err := DataPointObjects(db).Create(ctx, orm.KV{"name": "d3", "value": "banana", "is_active": false})
		ormtest.AssertNoError(t, err)
		r1, err := RelatedPointObjects(db).Create(ctx, orm.KV{"name": "r1", "data": d3})
		ormtest.AssertNoError(t, err)

		tc.RunCtx("test_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
			resp, err := DataPointObjects(db).Filter(orm.KV{"value": "apple"}).Update(ctx, orm.KV{"name": "d1"})
			ormtest.AssertNoError(t, err)
			if resp != 1 {
				t.Fatalf("expected resp=1, got %d", resp)
			}
			ormtest.AssertQuerySetEqual(t, ctx, DataPointObjects(db).Filter(orm.KV{"value": "apple"}), []any{d0}, false)
		})

		tc.RunCtx("test_update_multiple_objects", func(t *testing.T, ctx context.Context, db *conn.DB) {
			resp, err := DataPointObjects(db).Filter(orm.KV{"value": "banana"}).Update(ctx, orm.KV{"value": "pineapple"})
			ormtest.AssertNoError(t, err)
			if resp != 2 {
				t.Fatalf("expected resp=2, got %d", resp)
			}
			got, err := DataPointObjects(db).Get(ctx, orm.KV{"name": "d2"})
			ormtest.AssertNoError(t, err)
			if got.Value != "pineapple" {
				t.Fatalf("expected Value='pineapple', got %q", got.Value)
			}
		})

		tc.RunCtx("test_update_fk", func(t *testing.T, ctx context.Context, db *conn.DB) {
			resp, err := RelatedPointObjects(db).Filter(orm.KV{"name": "r1"}).Update(ctx, orm.KV{"data": d0})
			ormtest.AssertNoError(t, err)
			if resp != 1 {
				t.Fatalf("expected resp=1, got %d", resp)
			}
			ormtest.AssertQuerySetEqual(t, ctx, RelatedPointObjects(db).Filter(orm.KV{"data__name": "d0"}), []any{r1}, false)
		})

		tc.RunCtx("test_update_multiple_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
			resp, err := DataPointObjects(db).Filter(orm.KV{"value": "apple"}).Update(ctx, orm.KV{
				"value":         "fruit",
				"another_value": "peach",
			})
			ormtest.AssertNoError(t, err)
			if resp != 1 {
				t.Fatalf("expected resp=1, got %d", resp)
			}
			d, err := DataPointObjects(db).Get(ctx, orm.KV{"name": "d0"})
			ormtest.AssertNoError(t, err)
			if d.Value != "fruit" || d.AnotherValue != "peach" {
				t.Fatalf("expected value='fruit', another_value='peach', got %+v", d)
			}
		})

		tc.RunCtx("test_update_all", func(t *testing.T, ctx context.Context, db *conn.DB) {
			cnt, err := DataPointObjects(db).All().Update(ctx, orm.KV{"value": "thing"})
			ormtest.AssertNoError(t, err)
			if cnt != 3 {
				t.Fatalf("expected cnt=3, got %d", cnt)
			}
			vals, err := DataPointObjects(db).ValuesQuery("value").Distinct().Maps(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, vals, []map[string]any{{"value": "thing"}})
		})

		tc.RunCtx("test_update_slice_fail", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := DataPointObjects(db).All().Slice(0, 2).Update(ctx, orm.KV{"another_value": "another thing"})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Cannot update a query once a slice has been taken.") {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_update_respects_to_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
			aFoo, err := FooObjects(db).Create(ctx, orm.KV{"target": "aaa"})
			ormtest.AssertNoError(t, err)
			bFoo, err := FooObjects(db).Create(ctx, orm.KV{"target": "bbb"})
			ormtest.AssertNoError(t, err)
			bar, err := BarObjects(db).Create(ctx, orm.KV{"foo": aFoo})
			ormtest.AssertNoError(t, err)
			if bar.FooID != aFoo.Target {
				t.Fatalf("expected bar.FooID=%q, got %q", aFoo.Target, bar.FooID)
			}

			barQS := BarObjects(db).Filter(orm.KV{"pk": bar.PK()})
			got, err := barQS.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if got[0].FooID != aFoo.Target {
				t.Fatalf("expected FooID=%q, got %q", aFoo.Target, got[0].FooID)
			}

			_, err = barQS.Update(ctx, orm.KV{"foo": bFoo})
			ormtest.AssertNoError(t, err)
			got, err = barQS.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if got[0].FooID != bFoo.Target {
				t.Fatalf("expected FooID=%q, got %q", bFoo.Target, got[0].FooID)
			}
		})

		tc.RunCtx("test_update_m2m_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := BarObjects(db).All().Update(ctx, orm.KV{"m2m_foo": "whatever"})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Cannot update model field") || !strings.Contains(err.Error(), "only non-relations and foreign keys permitted") {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_update_transformed_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := AObjects(db).Create(ctx, orm.KV{"x": 5})
			ormtest.AssertNoError(t, err)
			_, err = AObjects(db).Create(ctx, orm.KV{"x": -6})
			ormtest.AssertNoError(t, err)

			_, err = AObjects(db).All().Update(ctx, orm.KV{"x": orm.F("x__abs")})
			ormtest.AssertNoError(t, err)
			vals, err := AObjects(db).ValuesListFlat(ctx, "x")
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, vals, []any{int64(5), int64(6)}, false)
		})

		tc.RunCtx("test_update_annotated_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
			// Trivial annotated update
			qs := DataPointObjects(db).Annotate(map[string]orm.Expression{"alias": orm.F("value")})
			n, err := qs.Update(ctx, orm.KV{"another_value": "foo"})
			ormtest.AssertNoError(t, err)
			if n != 3 {
				t.Fatalf("expected n=3, got %d", n)
			}
			// Update where annotation is used for filtering
			qs = DataPointObjects(db).Annotate(map[string]orm.Expression{"alias": orm.F("value")}).Filter(orm.KV{"alias": "apple"})
			n, err = qs.Update(ctx, orm.KV{"another_value": "foo"})
			ormtest.AssertNoError(t, err)
			if n != 1 {
				t.Fatalf("expected n=1, got %d", n)
			}
			// Update where annotation is used in update parameters
			qs = DataPointObjects(db).Annotate(map[string]orm.Expression{"alias": orm.F("value")})
			n, err = qs.Update(ctx, orm.KV{"another_value": orm.F("alias")})
			ormtest.AssertNoError(t, err)
			if n != 3 {
				t.Fatalf("expected n=3, got %d", n)
			}
			// Update where aggregation annotation is used in update parameters
			qs = DataPointObjects(db).Annotate(map[string]orm.Expression{"max": orm.Max("value")})
			_, err = qs.Update(ctx, orm.KV{"another_value": orm.F("max")})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Aggregate functions are not allowed") {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_update_annotated_multi_table_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
			// Trivial annotated update
			qs := DataPointObjects(db).Annotate(map[string]orm.Expression{"related_count": orm.Count("relatedpoint")})
			n, err := qs.Update(ctx, orm.KV{"value": "Foo"})
			ormtest.AssertNoError(t, err)
			if n != 3 {
				t.Fatalf("expected n=3, got %d", n)
			}
			// Update where annotation is used for filtering
			qs = DataPointObjects(db).Annotate(map[string]orm.Expression{"related_count": orm.Count("relatedpoint")})
			n, err = qs.Filter(orm.KV{"related_count": 1}).Update(ctx, orm.KV{"value": "Foo"})
			ormtest.AssertNoError(t, err)
			if n != 1 {
				t.Fatalf("expected n=1, got %d", n)
			}
			// Update where aggregation annotation is used in update parameters
			rqs := RelatedPointObjects(db).Annotate(map[string]orm.Expression{"max": orm.Max("data__value")})
			_, err = rqs.Update(ctx, orm.KV{"name": orm.F("max")})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Joined field references are not permitted in this query") {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_update_with_joined_field_annotation", func(t *testing.T, ctx context.Context, db *conn.DB) {
			msg := "Joined field references are not permitted in this query"
			annotations := []orm.Expression{
				orm.F("data__name"),
				orm.F("data__name__lower"),
				orm.Lower("data__name"),
				orm.Concat("data__name", "data__value"),
			}
			for _, ann := range annotations {
				_, err := RelatedPointObjects(db).Annotate(map[string]orm.Expression{
					"new_name": ann,
				}).Update(ctx, orm.KV{"name": orm.F("new_name")})
				ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
				if !strings.Contains(err.Error(), msg) {
					t.Fatalf("expected %q, got %v", msg, err)
				}
			}
		})

		tc.RunCtx("test_update_ordered_by_m2m_aggregation_annotation", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := BarObjects(db).Annotate(map[string]orm.Expression{
				"m2m_count": orm.Count("m2m_foo"),
			}).OrderBy("m2m_count").Update(ctx, orm.KV{"x": 2})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Cannot update when ordering by an aggregate:") {
				t.Fatalf("unexpected error: %v", err)
			}
		})

		tc.RunCtx("test_update_ordered_by_inline_m2m_annotation", func(t *testing.T, ctx context.Context, db *conn.DB) {
			foo, err := FooObjects(db).Create(ctx, orm.KV{"target": "test"})
			ormtest.AssertNoError(t, err)
			_, err = BarObjects(db).Create(ctx, orm.KV{"foo": foo})
			ormtest.AssertNoError(t, err)

			_, err = BarObjects(db).OrderBy(orm.Abs("m2m_foo")).Update(ctx, orm.KV{"x": 2})
			ormtest.AssertNoError(t, err)
			b, err := BarObjects(db).Get(ctx)
			ormtest.AssertNoError(t, err)
			if b.X != 2 {
				t.Fatalf("expected b.X=2, got %d", b.X)
			}
		})

		tc.RunCtx("test_update_ordered_by_m2m_annotation", func(t *testing.T, ctx context.Context, db *conn.DB) {
			foo, err := FooObjects(db).Create(ctx, orm.KV{"target": "test"})
			ormtest.AssertNoError(t, err)
			_, err = BarObjects(db).Create(ctx, orm.KV{"foo": foo})
			ormtest.AssertNoError(t, err)

			_, err = BarObjects(db).Annotate(map[string]orm.Expression{
				"abs_id": orm.Abs("m2m_foo"),
			}).OrderBy("abs_id").Update(ctx, orm.KV{"x": 3})
			ormtest.AssertNoError(t, err)
			b, err := BarObjects(db).Get(ctx)
			ormtest.AssertNoError(t, err)
			if b.X != 3 {
				t.Fatalf("expected b.X=3, got %d", b.X)
			}
		})

		tc.RunCtx("test_update_ordered_by_m2m_annotation_desc", func(t *testing.T, ctx context.Context, db *conn.DB) {
			foo, err := FooObjects(db).Create(ctx, orm.KV{"target": "test"})
			ormtest.AssertNoError(t, err)
			_, err = BarObjects(db).Create(ctx, orm.KV{"foo": foo})
			ormtest.AssertNoError(t, err)

			_, err = BarObjects(db).Annotate(map[string]orm.Expression{
				"abs_id": orm.Abs("m2m_foo"),
			}).OrderBy("-abs_id").Update(ctx, orm.KV{"x": 4})
			ormtest.AssertNoError(t, err)
			b, err := BarObjects(db).Get(ctx)
			ormtest.AssertNoError(t, err)
			if b.X != 4 {
				t.Fatalf("expected b.X=4, got %d", b.X)
			}
		})

		tc.RunCtx("test_update_values_annotation", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := RelatedPointObjects(db).Annotate(map[string]orm.Expression{
				"abs_id": orm.Abs("id"),
			}).Filter(orm.KV{"data__is_active": false}).ValuesQuery("id", "abs_id").Update(ctx, orm.KV{"data": d0})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNoError(t, r1.RefreshFromDB(ctx, db, orm.WithRefreshFields("data_id")))
			if r1.DataID != d0.ID {
				t.Fatalf("expected r1.DataID=%d, got %d", d0.ID, r1.DataID)
			}
		})

		tc.RunCtx("test_update_negated_f", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := DataPointObjects(db).All().Update(ctx, orm.KV{"is_active": orm.F("is_active").Negate()})
			ormtest.AssertNoError(t, err)
			rows, err := DataPointObjects(db).ValuesList(ctx, "name", "is_active")
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, rows, [][]any{
				{"d0", false},
				{"d2", false},
				{"d3", true},
			}, false)

			_, err = DataPointObjects(db).All().Update(ctx, orm.KV{"is_active": orm.F("is_active").Negate()})
			ormtest.AssertNoError(t, err)
			rows, err = DataPointObjects(db).ValuesList(ctx, "name", "is_active")
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, rows, [][]any{
				{"d0", true},
				{"d2", true},
				{"d3", false},
			}, false)
		})

		tc.RunCtx("test_update_negated_f_conditional_annotation", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := DataPointObjects(db).Annotate(map[string]orm.Expression{
				"is_d2": orm.NewCase([]*orm.When{
					orm.NewWhen(orm.Q(orm.KV{"name": "d2"}), true),
				}, false, nil),
			}).Update(ctx, orm.KV{"is_active": orm.F("is_d2").Negate()})
			ormtest.AssertNoError(t, err)
			rows, err := DataPointObjects(db).ValuesList(ctx, "name", "is_active")
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, rows, [][]any{
				{"d0", true},
				{"d2", false},
				{"d3", true},
			}, false)
		})

		tc.RunCtx("test_updating_non_conditional_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := DataPointObjects(db).All().Update(ctx, orm.KV{"is_active": orm.F("name").Negate()})
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
			if !strings.Contains(err.Error(), "Cannot negate non-conditional expressions.") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	})

	t.Run("MySQLUpdateOrderByTest", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
		ctx := context.Background()
		db := tc.DB()

		_, err := UniqueNumberObjects(db).Create(ctx, orm.KV{"number": 1})
		ormtest.AssertNoError(t, err)
		_, err = UniqueNumberObjects(db).Create(ctx, orm.KV{"number": 2})
		ormtest.AssertNoError(t, err)

		skipUnlessMySQL := func(t *testing.T, db *conn.DB) {
			t.Helper()
			if db.Backend() == nil || db.Backend().Vendor() != "mysql" {
				t.Skip("UPDATE...ORDER BY syntax is supported on MySQL/MariaDB")
			}
		}

		tc.RunCtx("test_order_by_update_on_unique_constraint", func(t *testing.T, ctx context.Context, db *conn.DB) {
			skipUnlessMySQL(t, db)
			orderings := [][]any{
				{"-number", "id"},
				{orm.F("number").Desc(), "id"},
				{orm.F("number").Mul(-1), "id"},
			}
			for _, ord := range orderings {
				err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
					updated, uErr := UniqueNumberObjects(db).OrderBy(ord...).Update(txCtx, orm.KV{
						"number": orm.F("number").Add(1),
					})
					if uErr != nil {
						return uErr
					}
					if updated != 2 {
						t.Fatalf("expected updated=2, got %d", updated)
					}
					return nil
				})
				ormtest.AssertNoError(t, err)
			}
		})

		tc.RunCtx("test_order_by_update_on_unique_constraint_annotation", func(t *testing.T, ctx context.Context, db *conn.DB) {
			skipUnlessMySQL(t, db)
			updated, err := UniqueNumberObjects(db).Annotate(map[string]orm.Expression{
				"number_inverse": orm.F("number").Desc(),
			}).OrderBy("number_inverse").Update(ctx, orm.KV{"number": orm.F("number").Add(1)})
			ormtest.AssertNoError(t, err)
			if updated != 2 {
				t.Fatalf("expected updated=2, got %d", updated)
			}
		})

		tc.RunCtx("test_order_by_update_on_unique_constraint_annotation_desc", func(t *testing.T, ctx context.Context, db *conn.DB) {
			skipUnlessMySQL(t, db)
			updated, err := UniqueNumberObjects(db).Annotate(map[string]orm.Expression{
				"number_annotation": orm.F("number"),
			}).OrderBy("-number_annotation").Update(ctx, orm.KV{"number": orm.F("number").Add(1)})
			ormtest.AssertNoError(t, err)
			if updated != 2 {
				t.Fatalf("expected updated=2, got %d", updated)
			}
		})

		tc.RunCtx("test_order_by_update_on_parent_unique_constraint", func(t *testing.T, ctx context.Context, db *conn.DB) {
			skipUnlessMySQL(t, db)
			_, err := UniqueNumberChildObjects(db).Create(ctx, orm.KV{"number": 3})
			ormtest.AssertNoError(t, err)
			_, err = UniqueNumberChildObjects(db).Create(ctx, orm.KV{"number": 4})
			ormtest.AssertNoError(t, err)
			_, err = UniqueNumberChildObjects(db).OrderBy("number").Update(ctx, orm.KV{
				"number": orm.F("number").Add(1),
			})
			ormtest.AssertIntegrityError(t, err)
		})

		tc.RunCtx("test_order_by_update_on_related_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
			skipUnlessMySQL(t, db)
			data, err := DataPointObjects(db).Create(ctx, orm.KV{"name": "d0", "value": "apple"})
			ormtest.AssertNoError(t, err)
			related, err := RelatedPointObjects(db).Create(ctx, orm.KV{"name": "r0", "data": data})
			ormtest.AssertNoError(t, err)

			var updated int64
			queries := ormtest.CaptureQueries(t, db, func() {
				var uErr error
				updated, uErr = RelatedPointObjects(db).OrderBy("data__name").Update(ctx, orm.KV{"name": "new"})
				ormtest.AssertNoError(t, uErr)
			})
			if len(queries) != 1 {
				t.Fatalf("expected 1 query, got %d", len(queries))
			}
			if strings.Contains(queries[0].SQL, "ORDER BY") {
				t.Fatalf("expected no ORDER BY in SQL, got %s", queries[0].SQL)
			}
			if updated != 1 {
				t.Fatalf("expected updated=1, got %d", updated)
			}
			ormtest.AssertNoError(t, related.RefreshFromDB(ctx, db))
			if related.Name != "new" {
				t.Fatalf("expected related.Name='new', got %q", related.Name)
			}
		})
	})
}
