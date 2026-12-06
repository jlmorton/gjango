package defer_pkg

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func assertDelayed(t *testing.T, m orm.Model, num int) {
	t.Helper()
	got := len(m.State().DeferredFields)
	if got != num {
		t.Fatalf("expected %d deferred fields, got %d (%v)", num, got, m.State().DeferredFields)
	}
}

func firstModel[T orm.Model](t *testing.T, ctx context.Context, qs *orm.QuerySet[T]) T {
	t.Helper()
	items, err := qs.Limit(1).Fetch(ctx)
	ormtest.AssertNoError(t, err)
	if len(items) == 0 {
		t.Fatalf("expected at least 1 row")
	}
	return items[0]
}

// TestDeferTests ports Django's DeferTests (19), BigChildDeferTests (5), TestDefer2 (6),
// InvalidDeferTests (4), and DeferredRelationTests (2) = 36 tests.
func TestDeferTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			SecondaryMeta,
			PrimaryMeta,
			PrimaryOneToOneMeta,
			ChildMeta,
			BigChildMeta,
			ChildProxyMeta,
			RefreshPrimaryProxyMeta,
			ShadowParentMeta,
			ShadowChildMeta,
		},
	})

	ctx := context.Background()
	db := suite.DB()

	s1, err := SecondaryObjects(db).Create(ctx, orm.KV{"first": "x1", "second": "y1"})
	ormtest.AssertNoError(t, err)
	p1, err := PrimaryObjects(db).Create(ctx, orm.KV{"name": "p1", "value": "xx", "related": s1})
	ormtest.AssertNoError(t, err)

	suite.RunTestCase("DeferTests/test_defer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := PrimaryObjects(db).All()
		assertDelayed(t, firstModel(t, ctx, qs.Defer("name")), 1)
		got, err := qs.Defer("name").Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, got, 1)
		assertDelayed(t, firstModel(t, ctx, qs.Defer("related__first")), 0)
		assertDelayed(t, firstModel(t, ctx, qs.Defer("name").Defer("value")), 2)
	})

	suite.RunTestCase("DeferTests/test_only", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := PrimaryObjects(db).All()
		assertDelayed(t, firstModel(t, ctx, qs.Only("name")), 2)
		got, err := qs.Only("name").Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, got, 2)
		assertDelayed(t, firstModel(t, ctx, qs.Only("name").Only("value")), 2)
		assertDelayed(t, firstModel(t, ctx, qs.Only("related__first")), 2)
		assertDelayed(t, firstModel(t, ctx, qs.Only("pk")), 3)

		pSet, err := s1.PrimarySet(db)
		ormtest.AssertNoError(t, err)
		items, err := pSet.All().Only("pk").Limit(1).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertDelayed(t, items[0], 2)
	})

	suite.RunTestCase("DeferTests/test_defer_only_chaining", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := PrimaryObjects(db).All()
		assertDelayed(t, firstModel(t, ctx, qs.Only("name", "value").Defer("name")), 2)
		assertDelayed(t, firstModel(t, ctx, qs.Defer("name").Only("value", "name")), 2)
		assertDelayed(t, firstModel(t, ctx, qs.Defer("name").Only("name").Only("value")), 2)
		assertDelayed(t, firstModel(t, ctx, qs.Defer("name").Only("value")), 2)
		assertDelayed(t, firstModel(t, ctx, qs.Only("name").Defer("value")), 2)
		assertDelayed(t, firstModel(t, ctx, qs.Only("name").Defer("name").Defer("value")), 1)
		assertDelayed(t, firstModel(t, ctx, qs.Only("name").Defer("name", "value")), 1)
	})

	suite.RunTestCase("DeferTests/test_defer_only_clear", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := PrimaryObjects(db).All()
		assertDelayed(t, firstModel(t, ctx, qs.Only("name").Defer("name")), 0)
		assertDelayed(t, firstModel(t, ctx, qs.Defer("name").Only("name")), 0)
	})

	suite.RunTestCase("DeferTests/test_defer_on_an_already_deferred_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := PrimaryObjects(db).All()
		assertDelayed(t, firstModel(t, ctx, qs.Defer("name")), 1)
		assertDelayed(t, firstModel(t, ctx, qs.Defer("name").Defer("name")), 1)
	})

	suite.RunTestCase("DeferTests/test_defer_none_to_clear_deferred_set", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := PrimaryObjects(db).All()
		assertDelayed(t, firstModel(t, ctx, qs.Defer("name", "value")), 2)
		assertDelayed(t, firstModel(t, ctx, qs.Defer()), 0)
		assertDelayed(t, firstModel(t, ctx, qs.Only("name").Defer()), 0)
	})

	suite.RunTestCase("DeferTests/test_only_none_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		if err := PrimaryObjects(db).Only().Err(); err == nil {
			t.Fatalf("expected error for empty Only()")
		}
		if err := PrimaryObjects(db).Only("").Err(); err == nil {
			t.Fatalf("expected error for Only(\"\")")
		}
	})

	suite.RunTestCase("DeferTests/test_defer_extra", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := PrimaryObjects(db).All()
		assertDelayed(t, firstModel(t, ctx, qs.Defer("name").Extra(map[string]string{"a": "1"})), 1)
		assertDelayed(t, firstModel(t, ctx, qs.Extra(map[string]string{"a": "1"}).Defer("name")), 1)
	})

	suite.RunTestCase("DeferTests/test_defer_values_does_not_defer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		vals, err := PrimaryObjects(db).Defer("name").Values(ctx)
		ormtest.AssertNoError(t, err)
		want := map[string]any{
			"id":         p1.ID,
			"name":       "p1",
			"value":      "xx",
			"related_id": s1.ID,
		}
		ormtest.AssertValuesEqual(t, vals, []map[string]any{want})
	})

	suite.RunTestCase("DeferTests/test_only_values_does_not_defer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		vals, err := PrimaryObjects(db).Only("name").Values(ctx)
		ormtest.AssertNoError(t, err)
		want := map[string]any{
			"id":         p1.ID,
			"name":       "p1",
			"value":      "xx",
			"related_id": s1.ID,
		}
		ormtest.AssertValuesEqual(t, vals, []map[string]any{want})
	})

	suite.RunTestCase("DeferTests/test_get", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := PrimaryObjects(db).All()
		got1, err := qs.Defer("name").Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, got1, 1)

		got2, err := qs.Only("name").Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, got2, 2)
	})

	suite.RunTestCase("DeferTests/test_defer_with_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		obj := firstModel(t, ctx, PrimaryObjects(db).SelectRelated().Defer("related__first", "related__second"))
		assertDelayed(t, obj.CachedRelated(), 2)
		assertDelayed(t, obj, 0)
	})

	suite.RunTestCase("DeferTests/test_only_with_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		obj := firstModel(t, ctx, PrimaryObjects(db).SelectRelated().Only("related__first"))
		assertDelayed(t, obj, 2)
		assertDelayed(t, obj.CachedRelated(), 1)
		if obj.RelatedID != s1.ID {
			t.Fatalf("expected related_id %d, got %d", s1.ID, obj.RelatedID)
		}
		v, err := orm.GetDeferredField(ctx, db, obj, "name")
		ormtest.AssertNoError(t, err)
		if v != "p1" {
			t.Fatalf("expected 'p1', got %v", v)
		}
	})

	suite.RunTestCase("DeferTests/test_defer_foreign_keys_are_deferred_and_not_traversed", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			obj := firstModel(t, txCtx, PrimaryObjects(db).Defer("related").SelectRelated())
			assertDelayed(t, obj, 1)
			rel, err := obj.Related(txCtx, db)
			ormtest.AssertNoError(t, err)
			if rel.ID != s1.ID {
				t.Fatalf("expected related id %d, got %d", s1.ID, rel.ID)
			}
			return nil
		})
	})

	suite.RunTestCase("DeferTests/test_saving_object_with_deferred_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := PrimaryObjects(db).Create(ctx, orm.KV{"name": "p2", "value": "xy", "related": s1})
		ormtest.AssertNoError(t, err)
		obj, err := PrimaryObjects(db).Defer("value").Get(ctx, orm.KV{"name": "p2"})
		ormtest.AssertNoError(t, err)
		obj.Name = "a new name"
		ormtest.AssertNoError(t, obj.Save(ctx, db))
		ormtest.AssertQuerySetEqualTransform(t, ctx, PrimaryObjects(db).All(), []string{"p1", "a new name"}, func(p *Primary) string {
			return p.Name
		}, false)
	})

	suite.RunTestCase("DeferTests/test_defer_baseclass_when_subclass_has_no_added_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ChildObjects(db).Create(ctx, orm.KV{"name": "c1", "value": "foo", "related": s1})
		ormtest.AssertNoError(t, err)
		obj, err := ChildObjects(db).Defer("value").Get(ctx, orm.KV{"name": "c1"})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, obj, 1)
		if obj.Name != "c1" {
			t.Fatalf("expected c1, got %q", obj.Name)
		}
		v, err := orm.GetDeferredField(ctx, db, obj, "value")
		ormtest.AssertNoError(t, err)
		if v != "foo" {
			t.Fatalf("expected foo, got %v", v)
		}
	})

	suite.RunTestCase("DeferTests/test_only_baseclass_when_subclass_has_no_added_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ChildObjects(db).Create(ctx, orm.KV{"name": "c1", "value": "foo", "related": s1})
		ormtest.AssertNoError(t, err)
		obj, err := ChildObjects(db).Only("name").Get(ctx, orm.KV{"name": "c1"})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, obj, 3)
		if obj.Name != "c1" {
			t.Fatalf("expected c1, got %q", obj.Name)
		}
		v, err := orm.GetDeferredField(ctx, db, obj, "value")
		ormtest.AssertNoError(t, err)
		if v != "foo" {
			t.Fatalf("expected foo, got %v", v)
		}
	})

	suite.RunTestCase("DeferTests/test_defer_of_overridden_scalar", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ShadowChildObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		obj, err := ShadowChildObjects(db).Defer("name").Get(ctx)
		ormtest.AssertNoError(t, err)
		v, err := orm.GetDeferredField(ctx, db, obj, "name")
		ormtest.AssertNoError(t, err)
		if v != "adonis" {
			t.Fatalf("expected adonis, got %v", v)
		}
	})

	suite.RunTestCase("DeferTests/test_defer_fk_attname", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		primary, err := PrimaryObjects(db).Defer("related_id").Get(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, primary, "related_id")
			ormtest.AssertNoError(t, err)
			if v != p1.RelatedID {
				t.Fatalf("expected %d, got %v", p1.RelatedID, v)
			}
			return nil
		})
	})

	// BigChildDeferTests
	suite.RunTestCase("BigChildDeferTests/test_defer_baseclass_when_subclass_has_added_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := BigChildObjects(db).Create(ctx, orm.KV{"name": "b1", "value": "foo", "related": s1, "other": "bar"})
		ormtest.AssertNoError(t, err)
		obj, err := BigChildObjects(db).Defer("value").Get(ctx, orm.KV{"name": "b1"})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, obj, 1)
		if obj.Name != "b1" || obj.Other != "bar" {
			t.Fatalf("unexpected name/other: %q %q", obj.Name, obj.Other)
		}
		v, err := orm.GetDeferredField(ctx, db, obj, "value")
		ormtest.AssertNoError(t, err)
		if v != "foo" {
			t.Fatalf("expected foo, got %v", v)
		}
	})

	suite.RunTestCase("BigChildDeferTests/test_defer_subclass", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := BigChildObjects(db).Create(ctx, orm.KV{"name": "b1", "value": "foo", "related": s1, "other": "bar"})
		ormtest.AssertNoError(t, err)
		obj, err := BigChildObjects(db).Defer("other").Get(ctx, orm.KV{"name": "b1"})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, obj, 1)
		if obj.Name != "b1" || obj.Value != "foo" {
			t.Fatalf("unexpected name/value: %q %q", obj.Name, obj.Value)
		}
		v, err := orm.GetDeferredField(ctx, db, obj, "other")
		ormtest.AssertNoError(t, err)
		if v != "bar" {
			t.Fatalf("expected bar, got %v", v)
		}
	})

	suite.RunTestCase("BigChildDeferTests/test_defer_subclass_both", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := BigChildObjects(db).Create(ctx, orm.KV{"name": "b1", "value": "foo", "related": s1, "other": "bar"})
		ormtest.AssertNoError(t, err)
		obj, err := BigChildObjects(db).Defer("other", "value").Get(ctx, orm.KV{"name": "b1"})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, obj, 2)
	})

	suite.RunTestCase("BigChildDeferTests/test_only_baseclass_when_subclass_has_added_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := BigChildObjects(db).Create(ctx, orm.KV{"name": "b1", "value": "foo", "related": s1, "other": "bar"})
		ormtest.AssertNoError(t, err)
		obj, err := BigChildObjects(db).Only("name").Get(ctx, orm.KV{"name": "b1"})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, obj, 4)
		if obj.Name != "b1" {
			t.Fatalf("expected b1, got %q", obj.Name)
		}
		v, err := orm.GetDeferredField(ctx, db, obj, "value")
		ormtest.AssertNoError(t, err)
		o, err := orm.GetDeferredField(ctx, db, obj, "other")
		ormtest.AssertNoError(t, err)
		if v != "foo" || o != "bar" {
			t.Fatalf("expected foo/bar, got %v/%v", v, o)
		}
	})

	suite.RunTestCase("BigChildDeferTests/test_only_subclass", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := BigChildObjects(db).Create(ctx, orm.KV{"name": "b1", "value": "foo", "related": s1, "other": "bar"})
		ormtest.AssertNoError(t, err)
		obj, err := BigChildObjects(db).Only("other").Get(ctx, orm.KV{"name": "b1"})
		ormtest.AssertNoError(t, err)
		assertDelayed(t, obj, 4)
		if obj.Other != "bar" {
			t.Fatalf("expected bar, got %q", obj.Other)
		}
		n, err := orm.GetDeferredField(ctx, db, obj, "name")
		ormtest.AssertNoError(t, err)
		v, err := orm.GetDeferredField(ctx, db, obj, "value")
		ormtest.AssertNoError(t, err)
		if n != "b1" || v != "foo" {
			t.Fatalf("expected b1/foo, got %v/%v", n, v)
		}
	})

	// TestDefer2
	suite.RunTestCase("TestDefer2/test_defer_proxy", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		related, err := SecondaryObjects(db).Create(ctx, orm.KV{"first": "x1", "second": "x2"})
		ormtest.AssertNoError(t, err)
		_, err = ChildProxyObjects(db).Create(ctx, orm.KV{"name": "p1", "value": "xx", "related": related})
		ormtest.AssertNoError(t, err)
		children, err := ChildProxyObjects(db).SelectRelated().Only("id", "name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(children) != 1 {
			t.Fatalf("expected 1 child, got %d", len(children))
		}
		child := children[0]
		assertDelayed(t, child, 2)
		if child.Name != "p1" {
			t.Fatalf("expected p1, got %q", child.Name)
		}
		v, err := orm.GetDeferredField(ctx, db, child, "value")
		ormtest.AssertNoError(t, err)
		if v != "xx" {
			t.Fatalf("expected xx, got %v", v)
		}
	})

	suite.RunTestCase("TestDefer2/test_defer_inheritance_pk_chaining", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		bc, err := BigChildObjects(db).Create(ctx, orm.KV{"name": "b1", "value": "foo", "related": s1, "other": "bar"})
		ormtest.AssertNoError(t, err)
		bcDeferred, err := BigChildObjects(db).Only("name").Get(ctx, orm.KV{"pk": bc.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			if bcDeferred.ID != bc.ID || bcDeferred.PK() != bcDeferred.ID {
				t.Fatalf("expected pk == id (%v vs %v)", bcDeferred.PK(), bcDeferred.ID)
			}
			return nil
		})
	})

	suite.RunTestCase("TestDefer2/test_eq", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1Defer, err := SecondaryObjects(db).Only("pk").Get(ctx, orm.KV{"pk": s1.PK()})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(s1, s1Defer) || !orm.Equal(s1Defer, s1) {
			t.Fatalf("expected s1 == s1Defer")
		}
	})

	suite.RunTestCase("TestDefer2/test_refresh_not_loading_deferred_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s, err := SecondaryObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		rf, err := PrimaryObjects(db).Create(ctx, orm.KV{"name": "foo", "value": "bar", "related": s})
		ormtest.AssertNoError(t, err)
		rf2, err := PrimaryObjects(db).Only("related", "value").Get(ctx, orm.KV{"pk": rf.PK()})
		ormtest.AssertNoError(t, err)
		rf.Name = "new foo"
		rf.Value = "new bar"
		ormtest.AssertNoError(t, rf.Save(ctx, db))
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			ormtest.AssertNoError(t, rf2.RefreshFromDB(txCtx, db))
			if rf2.Value != "new bar" {
				t.Fatalf("expected 'new bar', got %q", rf2.Value)
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			v, err := orm.GetDeferredField(txCtx, db, rf2, "name")
			ormtest.AssertNoError(t, err)
			if v != "new foo" {
				t.Fatalf("expected 'new foo', got %v", v)
			}
			return nil
		})
	})

	suite.RunTestCase("TestDefer2/test_custom_refresh_on_deferred_loading", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s, err := SecondaryObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		rf, err := RefreshPrimaryProxyObjects(db).Create(ctx, orm.KV{"name": "foo", "value": "bar", "related": s})
		ormtest.AssertNoError(t, err)
		rf2, err := RefreshPrimaryProxyObjects(db).Only("related").Get(ctx, orm.KV{"pk": rf.PK()})
		ormtest.AssertNoError(t, err)
		rf.Name = "new foo"
		rf.Value = "new bar"
		ormtest.AssertNoError(t, rf.Save(ctx, db))
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			n, err := orm.GetDeferredField(txCtx, db, rf2, "name")
			ormtest.AssertNoError(t, err)
			v, err := orm.GetDeferredField(txCtx, db, rf2, "value")
			ormtest.AssertNoError(t, err)
			if n != "new foo" || v != "new bar" {
				t.Fatalf("expected new foo/bar, got %v/%v", n, v)
			}
			return nil
		})
	})

	suite.RunTestCase("TestDefer2/test_refresh_when_one_field_deferred", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s, err := SecondaryObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = PrimaryOneToOneObjects(db).Create(ctx, orm.KV{"name": "foo", "value": "bar", "related": s})
		ormtest.AssertNoError(t, err)
		sGot, err := SecondaryObjects(db).Defer("first").Get(ctx, orm.KV{"pk": s.PK()})
		ormtest.AssertNoError(t, err)
		pBefore, err := sGot.PrimaryO2o(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, sGot.RefreshFromDB(ctx, db))
		pAfter, err := sGot.PrimaryO2o(ctx, db)
		ormtest.AssertNoError(t, err)
		if pBefore == pAfter {
			t.Fatalf("expected refresh_from_db to clear cached primary_o2o")
		}
	})

	// InvalidDeferTests
	suite.RunTestCase("InvalidDeferTests/test_invalid_defer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := PrimaryObjects(db).Defer("missing").Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		if !strings.Contains(err.Error(), "Primary") || !strings.Contains(err.Error(), "missing") {
			t.Fatalf("unexpected error: %v", err)
		}
		_, err = PrimaryObjects(db).Defer("value__missing").Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		_, err = PrimaryObjects(db).Defer("related__missing").Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		if !strings.Contains(err.Error(), "Secondary") || !strings.Contains(err.Error(), "missing") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	suite.RunTestCase("InvalidDeferTests/test_invalid_only", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := PrimaryObjects(db).Only("missing").Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		if !strings.Contains(err.Error(), "Primary") || !strings.Contains(err.Error(), "missing") {
			t.Fatalf("unexpected error: %v", err)
		}
		_, err = PrimaryObjects(db).Only("value__missing").Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		_, err = PrimaryObjects(db).Only("related__missing").Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		if !strings.Contains(err.Error(), "Secondary") || !strings.Contains(err.Error(), "missing") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	suite.RunTestCase("InvalidDeferTests/test_defer_select_related_raises_invalid_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := PrimaryObjects(db).Defer("related").SelectRelated("related").Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		expected := "Field Primary.related cannot be both deferred and traversed using select_related at the same time."
		if !strings.Contains(err.Error(), expected) {
			t.Fatalf("expected %q, got %v", expected, err)
		}
	})

	suite.RunTestCase("InvalidDeferTests/test_only_select_related_raises_invalid_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := PrimaryObjects(db).Only("name").SelectRelated("related").Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		expected := "Field Primary.related cannot be both deferred and traversed using select_related at the same time."
		if !strings.Contains(err.Error(), expected) {
			t.Fatalf("expected %q, got %v", expected, err)
		}
	})

	// DeferredRelationTests
	suite.RunTestCase("DeferredRelationTests/test_defer_not_clear_cached_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sec, err := SecondaryObjects(db).Create(ctx, orm.KV{"first": "a", "second": "b"})
		ormtest.AssertNoError(t, err)
		_, err = PrimaryOneToOneObjects(db).Create(ctx, orm.KV{"name": "Bella", "value": "Baxter", "related": sec})
		ormtest.AssertNoError(t, err)
		obj, err := SecondaryObjects(db).Defer("first").Get(ctx, orm.KV{"pk": sec.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, err := obj.PrimaryO2o(txCtx, db)
			return err
		})
		_, err = orm.GetDeferredField(ctx, db, obj, "first")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			_, err := obj.PrimaryO2o(txCtx, db)
			return err
		})
	})

	suite.RunTestCase("DeferredRelationTests/test_only_not_clear_cached_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sec, err := SecondaryObjects(db).Create(ctx, orm.KV{"first": "a", "second": "b"})
		ormtest.AssertNoError(t, err)
		_, err = PrimaryOneToOneObjects(db).Create(ctx, orm.KV{"name": "Bella", "value": "Baxter", "related": sec})
		ormtest.AssertNoError(t, err)
		obj, err := SecondaryObjects(db).Only("first").Get(ctx, orm.KV{"pk": sec.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(txCtx context.Context) error {
			_, err := obj.PrimaryO2o(txCtx, db)
			return err
		})
		_, err = orm.GetDeferredField(ctx, db, obj, "second")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(txCtx context.Context) error {
			_, err := obj.PrimaryO2o(txCtx, db)
			return err
		})
	})
}
