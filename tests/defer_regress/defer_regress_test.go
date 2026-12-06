package defer_regress

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestDeferRegressionTest ports Django's DeferRegressionTest (16 tests) and
// DeferDeletionSignalsTests (2 tests) = 18 tests.
func TestDeferRegressionTest(t *testing.T) {
	_ = orm.RegisterContentType(orm.DefaultRegistry)
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: orm.DefaultRegistry,
	})

	suite.RunTestCase("DeferRegressionTest/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()

		_, err := ItemObjects(db).Create(ctx, orm.KV{"name": "first", "value": 42})
		ormtest.AssertNoError(t, err)
		obj, err := ItemObjects(db).Only("name", "other_value").Get(ctx, orm.KV{"name": "first"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			if obj.Name != "first" || obj.OtherValue != 0 {
				t.Fatalf("unexpected name/other_value: %q %d", obj.Name, obj.OtherValue)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, obj, "value")
			ormtest.AssertNoError(t, err)
			if v != int64(42) {
				t.Fatalf("expected 42, got %v", v)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, obj, "text")
			ormtest.AssertNoError(t, err)
			if v != "xyzzy" {
				t.Fatalf("expected xyzzy, got %v", v)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, obj, "text")
			ormtest.AssertNoError(t, err)
			if v != "xyzzy" {
				t.Fatalf("expected xyzzy, got %v", v)
			}
			return nil
		})

		i, err := ItemObjects(db).Create(ctx, orm.KV{"name": "no I'm first", "value": 37})
		ormtest.AssertNoError(t, err)
		items, err := ItemObjects(db).Only("value").OrderBy("-value").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		n0, err := orm.GetDeferredField(ctx, db, items[0], "name")
		ormtest.AssertNoError(t, err)
		n1, err := orm.GetDeferredField(ctx, db, items[1], "name")
		ormtest.AssertNoError(t, err)
		if n0 != "first" || n1 != "no I'm first" {
			t.Fatalf("unexpected names: %v %v", n0, n1)
		}

		_, err = RelatedItemObjects(db).Create(ctx, orm.KV{"item": i})
		ormtest.AssertNoError(t, err)
		r, err := RelatedItemObjects(db).Defer("item").Get(ctx)
		ormtest.AssertNoError(t, err)
		riID, err := orm.GetDeferredField(ctx, db, r, "item_id")
		ormtest.AssertNoError(t, err)
		if riID != i.ID {
			t.Fatalf("expected item_id %d, got %v", i.ID, riID)
		}
		riItem, err := r.Item(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(riItem, i) {
			t.Fatalf("expected item %v, got %v", i, riItem)
		}

		c1, err := ChildObjects(db).Create(ctx, orm.KV{"name": "c1", "value": 42})
		ormtest.AssertNoError(t, err)
		c2, err := ChildObjects(db).Create(ctx, orm.KV{"name": "c2", "value": 37})
		ormtest.AssertNoError(t, err)
		_, err = LeafObjects(db).Create(ctx, orm.KV{"name": "l1", "child": c1, "second_child": c2})
		ormtest.AssertNoError(t, err)

		leaves, err := LeafObjects(db).Only("name", "child").SelectRelated().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if leaves[0].CachedChild().Name != "c1" {
			t.Fatalf("expected c1, got %q", leaves[0].CachedChild().Name)
		}

		ormtest.AssertQuerySetEqualTransform(t, ctx,
			LeafObjects(db).SelectRelated().Only("child__name", "second_child__name"),
			[]string{"l1"},
			func(l *Leaf) string {
				v, err := orm.GetDeferredField(ctx, db, l, "name")
				ormtest.AssertNoError(t, err)
				return v.(string)
			},
		)

		// ContentType for deferred models matches non-deferred.
		allItems, err := ItemObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		defItems, err := ItemObjects(db).Defer("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		onlyItems, err := ItemObjects(db).Only("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ct1, err := orm.GetOrCreateContentTypeForModel(ctx, db, allItems[0].ModelMeta())
		ormtest.AssertNoError(t, err)
		ct2, err := orm.GetOrCreateContentTypeForModel(ctx, db, defItems[0].ModelMeta())
		ormtest.AssertNoError(t, err)
		ct3, err := orm.GetOrCreateContentTypeForModel(ctx, db, onlyItems[0].ModelMeta())
		ormtest.AssertNoError(t, err)
		if ct1.ID != ct2.ID || ct2.ID != ct3.ID {
			t.Fatalf("expected matching content type IDs, got %d, %d, %d", ct1.ID, ct2.ID, ct3.ID)
		}

		// Two foreign keys with only()
		results, err := LeafObjects(db).Only("name", "child", "second_child").SelectRelated().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		rc1, err := results[0].Child(ctx, db)
		ormtest.AssertNoError(t, err)
		rc2, err := results[0].SecondChild(ctx, db)
		ormtest.AssertNoError(t, err)
		cName1, err := orm.GetDeferredField(ctx, db, rc1, "name")
		ormtest.AssertNoError(t, err)
		cName2, err := orm.GetDeferredField(ctx, db, rc2, "name")
		ormtest.AssertNoError(t, err)
		if cName1 != "c1" || cName2 != "c2" {
			t.Fatalf("expected c1/c2, got %v/%v", cName1, cName2)
		}

		results2, err := LeafObjects(db).Only("name", "child", "second_child", "child__name", "second_child__name").SelectRelated().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2c1, err := results2[0].Child(ctx, db)
		ormtest.AssertNoError(t, err)
		r2c2, err := results2[0].SecondChild(ctx, db)
		ormtest.AssertNoError(t, err)
		if r2c1.Name != "c1" || r2c2.Name != "c2" {
			t.Fatalf("expected c1/c2, got %q/%q", r2c1.Name, r2c2.Name)
		}

		_, err = SimpleItemObjects(db).Annotate(map[string]orm.Expression{"fc": orm.Count("feature")}).Defer("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		_, err = SimpleItemObjects(db).Annotate(map[string]orm.Expression{"fc": orm.Count("feature")}).Only("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("DeferRegressionTest/test_ticket_16409", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := SimpleItemObjects(db).Annotate(map[string]orm.Expression{"fc": orm.Count("feature")}).Defer("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		_, err = SimpleItemObjects(db).Annotate(map[string]orm.Expression{"fc": orm.Count("feature")}).Only("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("DeferRegressionTest/test_ticket_23270", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		d, err := DerivedObjects(db).Create(ctx, orm.KV{"text": "foo", "other_text": "bar"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			objs, err := BaseObjects(db).SelectRelated("derived").Defer("text").Fetch(txCtx)
			ormtest.AssertNoError(t, err)
			obj := objs[0]
			derived := obj.CachedDerived()
			if derived == nil {
				t.Fatalf("expected cached derived")
			}
			if derived.OtherText != "bar" {
				t.Fatalf("expected 'bar', got %q", derived.OtherText)
			}
			if !obj.State().IsDeferred("text") {
				t.Fatalf("expected text to be deferred on Base")
			}
			if derived.BasePtrID != d.ID {
				t.Fatalf("expected base_ptr_id %d, got %d", d.ID, derived.BasePtrID)
			}
			return nil
		})
	})

	suite.RunTestCase("DeferRegressionTest/test_only_and_defer_usage_on_proxy_models", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		proxy, err := ProxyObjects(db).Create(ctx, orm.KV{"name": "proxy", "value": 42})
		ormtest.AssertNoError(t, err)

		dp, err := ProxyObjects(db).Only("other_value").Get(ctx, orm.KV{"pk": proxy.PK()})
		ormtest.AssertNoError(t, err)
		n, err := orm.GetDeferredField(ctx, db, dp, "name")
		ormtest.AssertNoError(t, err)
		v, err := orm.GetDeferredField(ctx, db, dp, "value")
		ormtest.AssertNoError(t, err)
		if n != proxy.Name || v != proxy.Value {
			t.Fatalf("proxy only() mismatch: %v/%v", n, v)
		}

		dp2, err := ProxyObjects(db).Defer("name", "text", "value").Get(ctx, orm.KV{"pk": proxy.PK()})
		ormtest.AssertNoError(t, err)
		n2, err := orm.GetDeferredField(ctx, db, dp2, "name")
		ormtest.AssertNoError(t, err)
		v2, err := orm.GetDeferredField(ctx, db, dp2, "value")
		ormtest.AssertNoError(t, err)
		if n2 != proxy.Name || v2 != proxy.Value {
			t.Fatalf("proxy defer() mismatch: %v/%v", n2, v2)
		}
	})

	suite.RunTestCase("DeferRegressionTest/test_resolve_columns", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ResolveThisObjects(db).Create(ctx, orm.KV{"num": 5.0, "name": "Foobar"})
		ormtest.AssertNoError(t, err)
		qs := ResolveThisObjects(db).Defer("num")
		cnt, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count 1, got %d", cnt)
		}
		got, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if got[0].Name != "Foobar" {
			t.Fatalf("expected Foobar, got %q", got[0].Name)
		}
	})

	suite.RunTestCase("DeferRegressionTest/test_reverse_one_to_one_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		item, err := ItemObjects(db).Create(ctx, orm.KV{"name": "first", "value": 42})
		ormtest.AssertNoError(t, err)
		o2o, err := OneToOneItemObjects(db).Create(ctx, orm.KV{"item": item, "name": "second"})
		ormtest.AssertNoError(t, err)

		for _, qs := range []*orm.QuerySet[*Item]{
			ItemObjects(db).Defer("one_to_one_item__name"),
			ItemObjects(db).SelectRelated("one_to_one_item"),
			ItemObjects(db).SelectRelated("one_to_one_item").Defer("one_to_one_item__name"),
			ItemObjects(db).SelectRelated("one_to_one_item").Defer("value"),
			ItemObjects(db).Only("one_to_one_item"),
		} {
			got, err := qs.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 1 {
				t.Fatalf("expected 1 row, got %d", len(got))
			}
		}

		var i *Item
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			items, err := ItemObjects(db).SelectRelated("one_to_one_item").Fetch(txCtx)
			ormtest.AssertNoError(t, err)
			i = items[0]
			if i.CachedOneToOneItem().PK() != o2o.PK() || i.CachedOneToOneItem().Name != "second" {
				t.Fatalf("unexpected cached o2o: %v", i.CachedOneToOneItem())
			}
			return nil
		})

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			items, err := ItemObjects(db).SelectRelated("one_to_one_item").Defer("value", "one_to_one_item__name").Fetch(txCtx)
			ormtest.AssertNoError(t, err)
			i = items[0]
			if i.CachedOneToOneItem().PK() != o2o.PK() || i.Name != "first" {
				t.Fatalf("unexpected cached o2o/item")
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, i.CachedOneToOneItem(), "name")
			ormtest.AssertNoError(t, err)
			if v != "second" {
				t.Fatalf("expected second, got %v", v)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, i, "value")
			ormtest.AssertNoError(t, err)
			if v != int64(42) {
				t.Fatalf("expected 42, got %v", v)
			}
			return nil
		})

		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			items, err := ItemObjects(db).SelectRelated("one_to_one_item").Only("name", "one_to_one_item__item").Fetch(txCtx)
			ormtest.AssertNoError(t, err)
			i = items[0]
			if i.CachedOneToOneItem().PK() != o2o.PK() || i.Name != "first" {
				t.Fatalf("unexpected cached o2o/item")
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, i.CachedOneToOneItem(), "name")
			ormtest.AssertNoError(t, err)
			if v != "second" {
				t.Fatalf("expected second, got %v", v)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, i, "value")
			ormtest.AssertNoError(t, err)
			if v != int64(42) {
				t.Fatalf("expected 42, got %v", v)
			}
			return nil
		})
	})

	suite.RunTestCase("DeferRegressionTest/test_defer_with_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		item1, err := ItemObjects(db).Create(ctx, orm.KV{"name": "first", "value": 47})
		ormtest.AssertNoError(t, err)
		item2, err := ItemObjects(db).Create(ctx, orm.KV{"name": "second", "value": 42})
		ormtest.AssertNoError(t, err)
		simple, err := SimpleItemObjects(db).Create(ctx, orm.KV{"name": "simple", "value": 23})
		ormtest.AssertNoError(t, err)
		_, err = ItemAndSimpleItemObjects(db).Create(ctx, orm.KV{"item": item1, "simple": simple})
		ormtest.AssertNoError(t, err)

		obj, err := ItemAndSimpleItemObjects(db).Defer("item").SelectRelated("simple").Get(ctx)
		ormtest.AssertNoError(t, err)
		gotItem1, err := obj.Item(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotItem1, item1) || obj.ItemID != item1.ID {
			t.Fatalf("expected item1 (%d), got %v (%d)", item1.ID, gotItem1, obj.ItemID)
		}

		obj.SetItem(item2)
		ormtest.AssertNoError(t, obj.Save(ctx, db))

		obj, err = ItemAndSimpleItemObjects(db).Defer("item").SelectRelated("simple").Get(ctx)
		ormtest.AssertNoError(t, err)
		gotItem2, err := obj.Item(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotItem2, item2) || obj.ItemID != item2.ID {
			t.Fatalf("expected item2 (%d), got %v (%d)", item2.ID, gotItem2, obj.ItemID)
		}
	})

	suite.RunTestCase("DeferRegressionTest/test_proxy_model_defer_with_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		item, err := ItemObjects(db).Create(ctx, orm.KV{"name": "first", "value": 47})
		ormtest.AssertNoError(t, err)
		_, err = RelatedItemObjects(db).Create(ctx, orm.KV{"item": item})
		ormtest.AssertNoError(t, err)

		objs, err := ProxyRelatedObjects(db).SelectRelated().Only("item__name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		obj := objs[0]
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			it, err := obj.Item(txCtx, db)
			ormtest.AssertNoError(t, err)
			if it.Name != "first" {
				t.Fatalf("expected first, got %q", it.Name)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			it, err := obj.Item(txCtx, db)
			ormtest.AssertNoError(t, err)
			v, err := orm.GetDeferredField(txCtx, db, it, "value")
			ormtest.AssertNoError(t, err)
			if v != int64(47) {
				t.Fatalf("expected 47, got %v", v)
			}
			return nil
		})
	})

	suite.RunTestCase("DeferRegressionTest/test_only_with_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		item, err := SimpleItemObjects(db).Create(ctx, orm.KV{"name": "first", "value": 47})
		ormtest.AssertNoError(t, err)
		feature, err := FeatureObjects(db).Create(ctx, orm.KV{"item": item})
		ormtest.AssertNoError(t, err)
		_, err = SpecialFeatureObjects(db).Create(ctx, orm.KV{"feature": feature})
		ormtest.AssertNoError(t, err)

		fRes, err := FeatureObjects(db).Only("item__name").SelectRelated("item").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(fRes) != 1 {
			t.Fatalf("expected 1 feature, got %d", len(fRes))
		}
		sfRes, err := SpecialFeatureObjects(db).Only("feature__item__name").SelectRelated("feature__item").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(sfRes) != 1 {
			t.Fatalf("expected 1 special feature, got %d", len(sfRes))
		}
	})

	suite.RunTestCase("DeferRegressionTest/test_defer_annotate_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loc, err := LocationObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = RequestObjects(db).Create(ctx, orm.KV{"location": loc})
		ormtest.AssertNoError(t, err)

		_, err = RequestObjects(db).Annotate(map[string]orm.Expression{"ic": orm.Count("items")}).SelectRelated("profile", "location").Only("profile", "location").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		_, err = RequestObjects(db).Annotate(map[string]orm.Expression{"ic": orm.Count("items")}).SelectRelated("profile", "location").Only("profile__profile1", "location__location1").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		_, err = RequestObjects(db).Annotate(map[string]orm.Expression{"ic": orm.Count("items")}).SelectRelated("profile", "location").Defer("request1", "request2", "request3", "request4").Fetch(ctx)
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("DeferRegressionTest/test_common_model_different_mask", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		child, err := ChildObjects(db).Create(ctx, orm.KV{"name": "Child", "value": 42})
		ormtest.AssertNoError(t, err)
		secondChild, err := ChildObjects(db).Create(ctx, orm.KV{"name": "Second", "value": 64})
		ormtest.AssertNoError(t, err)
		_, err = LeafObjects(db).Create(ctx, orm.KV{"child": child, "second_child": secondChild})
		ormtest.AssertNoError(t, err)

		var leaf *Leaf
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			leaf, err = LeafObjects(db).SelectRelated("child", "second_child").Defer("child__name", "second_child__value").Get(txCtx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(leaf.CachedChild(), child) || !orm.Equal(leaf.CachedSecondChild(), secondChild) {
				t.Fatalf("unexpected cached children")
			}
			return nil
		})
		if len(leaf.CachedChild().State().DeferredFields) != 1 || !leaf.CachedChild().State().IsDeferred("name") {
			t.Fatalf("expected only name deferred on child, got %v", leaf.CachedChild().State().DeferredFields)
		}
		if len(leaf.CachedSecondChild().State().DeferredFields) != 1 || !leaf.CachedSecondChild().State().IsDeferred("value") {
			t.Fatalf("expected only value deferred on second_child, got %v", leaf.CachedSecondChild().State().DeferredFields)
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			if leaf.CachedChild().Value != 42 || leaf.CachedSecondChild().Name != "Second" {
				t.Fatalf("unexpected non-deferred values")
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, leaf.CachedChild(), "name")
			ormtest.AssertNoError(t, err)
			if v != "Child" {
				t.Fatalf("expected Child, got %v", v)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, leaf.CachedSecondChild(), "value")
			ormtest.AssertNoError(t, err)
			if v != int64(64) {
				t.Fatalf("expected 64, got %v", v)
			}
			return nil
		})
	})

	suite.RunTestCase("DeferRegressionTest/test_defer_many_to_many_ignored", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loc, err := LocationObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		req, err := RequestObjects(db).Create(ctx, orm.KV{"location": loc})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			got, err := RequestObjects(db).Defer("items").Get(txCtx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, req) {
				t.Fatalf("expected %v, got %v", req, got)
			}
			return nil
		})
	})

	suite.RunTestCase("DeferRegressionTest/test_only_many_to_many_ignored", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loc, err := LocationObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		req, err := RequestObjects(db).Create(ctx, orm.KV{"location": loc})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			got, err := RequestObjects(db).Only("items").Get(txCtx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, req) {
				t.Fatalf("expected %v, got %v", req, got)
			}
			return nil
		})
	})

	suite.RunTestCase("DeferRegressionTest/test_defer_reverse_many_to_many_ignored", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loc, err := LocationObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		req, err := RequestObjects(db).Create(ctx, orm.KV{"location": loc})
		ormtest.AssertNoError(t, err)
		item, err := ItemObjects(db).Create(ctx, orm.KV{"value": 1})
		ormtest.AssertNoError(t, err)
		itemsM2M, err := req.Items(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, itemsM2M.Add(ctx, item))
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			got, err := ItemObjects(db).Defer("request").Get(txCtx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, item) {
				t.Fatalf("expected %v, got %v", item, got)
			}
			return nil
		})
	})

	suite.RunTestCase("DeferRegressionTest/test_only_reverse_many_to_many_ignored", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		loc, err := LocationObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		req, err := RequestObjects(db).Create(ctx, orm.KV{"location": loc})
		ormtest.AssertNoError(t, err)
		item, err := ItemObjects(db).Create(ctx, orm.KV{"value": 1})
		ormtest.AssertNoError(t, err)
		itemsM2M, err := req.Items(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, itemsM2M.Add(ctx, item))
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			got, err := ItemObjects(db).Only("request").Get(txCtx)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, item) {
				t.Fatalf("expected %v, got %v", item, got)
			}
			return nil
		})
	})

	suite.RunTestCase("DeferRegressionTest/test_self_referential_one_to_one", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		first, err := ItemObjects(db).Create(ctx, orm.KV{"name": "first", "value": 1})
		ormtest.AssertNoError(t, err)
		second, err := ItemObjects(db).Create(ctx, orm.KV{"name": "second", "value": 2, "source": first})
		ormtest.AssertNoError(t, err)

		var defFirst, defSecond *Item
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			res, err := ItemObjects(db).SelectRelated("source", "destination").Only("name", "source__name", "destination__value").OrderBy("pk").Fetch(txCtx)
			ormtest.AssertNoError(t, err)
			defFirst, defSecond = res[0], res[1]
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			if defFirst.Name != first.Name || defSecond.Name != second.Name {
				t.Fatalf("unexpected names")
			}
			if defSecond.CachedSource().Name != first.Name || defFirst.CachedDestination().Value != second.Value {
				t.Fatalf("unexpected cached related values")
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, defFirst, "value")
			ormtest.AssertNoError(t, err)
			if v != first.Value {
				t.Fatalf("expected %d, got %v", first.Value, v)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, defSecond.CachedSource(), "value")
			ormtest.AssertNoError(t, err)
			if v != first.Value {
				t.Fatalf("expected %d, got %v", first.Value, v)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, defFirst.CachedDestination(), "name")
			ormtest.AssertNoError(t, err)
			if v != second.Name {
				t.Fatalf("expected %q, got %v", second.Name, v)
			}
			return nil
		})
	})

	// DeferDeletionSignalsTests
	suite.RunTestCase("DeferDeletionSignalsTests/test_delete_defered_model", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		item, err := ItemObjects(db).Create(ctx, orm.KV{"value": 1})
		ormtest.AssertNoError(t, err)

		var preSenders, postSenders []*orm.ModelMeta
		unsubPre := orm.ConnectPreDelete(ItemMeta, func(_ context.Context, meta *orm.ModelMeta, _ orm.Model) error {
			preSenders = append(preSenders, meta)
			return nil
		})
		defer unsubPre()
		unsubPost := orm.ConnectPostDelete(ItemMeta, func(_ context.Context, meta *orm.ModelMeta, _ orm.Model) error {
			postSenders = append(postSenders, meta)
			return nil
		})
		defer unsubPost()

		got, err := ItemObjects(db).Only("value").Get(ctx, orm.KV{"pk": item.PK()})
		ormtest.AssertNoError(t, err)
		_, _, err = got.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, preSenders, []*orm.ModelMeta{ItemMeta})
		ormtest.AssertValuesEqual(t, postSenders, []*orm.ModelMeta{ItemMeta})
	})

	suite.RunTestCase("DeferDeletionSignalsTests/test_delete_defered_proxy_model", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		item, err := ItemObjects(db).Create(ctx, orm.KV{"value": 1})
		ormtest.AssertNoError(t, err)

		var preSenders, postSenders []*orm.ModelMeta
		unsubPre := orm.ConnectPreDelete(ProxyMeta, func(_ context.Context, meta *orm.ModelMeta, _ orm.Model) error {
			preSenders = append(preSenders, meta)
			return nil
		})
		defer unsubPre()
		unsubPost := orm.ConnectPostDelete(ProxyMeta, func(_ context.Context, meta *orm.ModelMeta, _ orm.Model) error {
			postSenders = append(postSenders, meta)
			return nil
		})
		defer unsubPost()

		got, err := ProxyObjects(db).Only("value").Get(ctx, orm.KV{"pk": item.PK()})
		ormtest.AssertNoError(t, err)
		_, _, err = got.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, preSenders, []*orm.ModelMeta{ProxyMeta})
		ormtest.AssertValuesEqual(t, postSenders, []*orm.ModelMeta{ProxyMeta})
	})
}
