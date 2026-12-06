package queryset_pickle

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func assertPickles[T orm.Model](t *testing.T, ctx context.Context, db *conn.DB, reg *orm.Registry, qs *orm.QuerySet[T]) {
	t.Helper()
	expected, err := qs.Fetch(ctx)
	ormtest.AssertNoError(t, err)
	data, err := orm.PickleQuerySet(ctx, qs)
	ormtest.AssertNoError(t, err)
	unpickled, warnings, err := orm.UnpickleQuerySetWithWarnings[T](data, db, reg)
	ormtest.AssertNoError(t, err)
	if len(warnings) > 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	got, err := unpickled.Fetch(ctx)
	ormtest.AssertNoError(t, err)
	ormtest.AssertModelsEqual(t, got, expected)
}

func TestQuerysetPickle(t *testing.T) {
	reg := newPickleRegistry()
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: reg})

	suite.RunTestCase("PickleabilityTestCase/test_binaryfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := BinaryFieldModelObjects(db).Create(ctx, orm.KV{"data": []byte("binary data")})
		ormtest.AssertNoError(t, err)
		assertPickles(t, ctx, db, reg, BinaryFieldModelObjects(db).All())
	})

	suite.RunTestCase("PickleabilityTestCase/test_related_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		g, err := GroupObjects(db).Create(ctx, orm.KV{"name": "Ponies Who Own Maybachs"})
		ormtest.AssertNoError(t, err)
		assertPickles(t, ctx, db, reg, EventObjects(db).Filter(orm.KV{"group": g.ID}))
	})

	suite.RunTestCase("PickleabilityTestCase/test_datetime_callable_default_all", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := HappeningObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		assertPickles(t, ctx, db, reg, HappeningObjects(db).All())
	})

	suite.RunTestCase("PickleabilityTestCase/test_datetime_callable_default_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := HappeningObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		assertPickles(t, ctx, db, reg, HappeningObjects(db).Filter(orm.KV{"when": time.Now().UTC()}))
	})

	suite.RunTestCase("PickleabilityTestCase/test_string_as_default", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := HappeningObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		assertPickles(t, ctx, db, reg, HappeningObjects(db).Filter(orm.KV{"name": "test"}))
	})

	suite.RunTestCase("PickleabilityTestCase/test_standalone_method_as_default", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := HappeningObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		assertPickles(t, ctx, db, reg, HappeningObjects(db).Filter(orm.KV{"number1": 1}))
	})

	suite.RunTestCase("PickleabilityTestCase/test_staticmethod_as_default", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := HappeningObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		assertPickles(t, ctx, db, reg, HappeningObjects(db).Filter(orm.KV{"number2": 1}))
	})

	suite.RunTestCase("PickleabilityTestCase/test_filter_reverse_fk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		assertPickles(t, ctx, db, reg, GroupObjects(db).Filter(orm.KV{"event": 1}))
	})

	suite.RunTestCase("PickleabilityTestCase/test_doesnotexist_exception", func(t *testing.T, tc *ormtest.TestCase) {
		original := dberr.NewDoesNotExistError("Event", "Doesn't exist", nil)
		data, err := orm.PickleError(original)
		ormtest.AssertNoError(t, err)
		unpickled, err := orm.UnpickleError(data)
		ormtest.AssertNoError(t, err)
		var dne *dberr.DoesNotExistError
		if !errors.As(unpickled, &dne) {
			t.Fatalf("expected DoesNotExistError, got %T", unpickled)
		}
		if dne.Model != original.Model || dne.Message != original.Message {
			t.Fatalf("mismatch: got %+v, expected %+v", dne, original)
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_doesnotexist_class", func(t *testing.T, tc *ormtest.TestCase) {
		original := dberr.NewDoesNotExistError("Event", "Event matching query does not exist.", nil)
		data, err := orm.PickleError(original)
		ormtest.AssertNoError(t, err)
		unpickled, err := orm.UnpickleError(data)
		ormtest.AssertNoError(t, err)
		if !errors.Is(unpickled, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("expected ErrObjectDoesNotExist, got %v", unpickled)
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_multipleobjectsreturned_class", func(t *testing.T, tc *ormtest.TestCase) {
		original := dberr.NewMultipleObjectsReturnedError("Event", 2, "", nil)
		data, err := orm.PickleError(original)
		ormtest.AssertNoError(t, err)
		unpickled, err := orm.UnpickleError(data)
		ormtest.AssertNoError(t, err)
		if !errors.Is(unpickled, dberr.ErrMultipleObjectsReturned) {
			t.Fatalf("expected ErrMultipleObjectsReturned, got %v", unpickled)
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_forward_relatedobjectdoesnotexist_class", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		// Event.group and Happening.event both raise DoesNotExistError when missing.
		e := NewEvent()
		_, err := e.Group(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
		data, perr := orm.PickleError(err)
		ormtest.AssertNoError(t, perr)
		unpickled, uerr := orm.UnpickleError(data)
		ormtest.AssertNoError(t, uerr)
		ormtest.AssertDoesNotExist(t, unpickled)

		h := NewHappening()
		h.EventID = types.Null[int64]{V: 99999, Valid: true}
		_, err = h.Event(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
		data, perr = orm.PickleError(err)
		ormtest.AssertNoError(t, perr)
		unpickled, uerr = orm.UnpickleError(data)
		ormtest.AssertNoError(t, uerr)
		ormtest.AssertDoesNotExist(t, unpickled)
	})

	suite.RunTestCase("PickleabilityTestCase/test_reverse_one_to_one_relatedobjectdoesnotexist_class", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		e := NewEvent()
		_, err := e.Happening(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
		data, perr := orm.PickleError(err)
		ormtest.AssertNoError(t, perr)
		unpickled, uerr := orm.UnpickleError(data)
		ormtest.AssertNoError(t, uerr)
		ormtest.AssertDoesNotExist(t, unpickled)
	})

	suite.RunTestCase("PickleabilityTestCase/test_manager_pickle", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		data, err := orm.PickleManager(HappeningObjects(db))
		ormtest.AssertNoError(t, err)
		mgr, err := orm.UnpickleManager[*Happening](data, db, reg)
		ormtest.AssertNoError(t, err)
		if mgr.ModelMeta() != HappeningMeta {
			t.Fatalf("expected HappeningMeta, got %v", mgr.ModelMeta())
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_model_pickle", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		original := &SomeModel{ID: 1}
		data, err := orm.PickleModel(original)
		ormtest.AssertNoError(t, err)
		reloadedAny, err := orm.UnpickleModel(data, reg)
		ormtest.AssertNoError(t, err)
		reloaded := reloadedAny.(*SomeModel)
		ormtest.AssertModelsEqual(t, []*SomeModel{reloaded}, []*SomeModel{original})

		// Also, deferred model works.
		_, err = SomeModelObjects(db).Create(ctx, orm.KV{"somefield": 1})
		ormtest.AssertNoError(t, err)
		items, err := SomeModelObjects(db).Defer("somefield").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		origDef := items[0]
		data, err = orm.PickleModel(origDef)
		ormtest.AssertNoError(t, err)
		reloadedDefAny, err := orm.UnpickleModel(data, reg)
		ormtest.AssertNoError(t, err)
		reloadedDef := reloadedDefAny.(*SomeModel)
		ormtest.AssertModelsEqual(t, []*SomeModel{reloadedDef}, []*SomeModel{origDef})

		v1, err := orm.GetDeferredField(ctx, db, origDef, "somefield")
		ormtest.AssertNoError(t, err)
		v2, err := orm.GetDeferredField(ctx, db, reloadedDef, "somefield")
		ormtest.AssertNoError(t, err)
		if v1 != v2 {
			t.Fatalf("deferred somefield mismatch: got %v, expected %v", v2, v1)
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_model_pickle_m2m", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		m1, err := M2MModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		g1, err := GroupObjects(db).Create(ctx, orm.KV{"name": "foof"})
		ormtest.AssertNoError(t, err)
		mgr, err := m1.Groups(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, mgr.Add(ctx, g1))

		original, err := M2MModelGroupsObjects(db).Get(ctx)
		ormtest.AssertNoError(t, err)
		data, err := orm.PickleModel(original)
		ormtest.AssertNoError(t, err)
		reloadedAny, err := orm.UnpickleModel(data, reg)
		ormtest.AssertNoError(t, err)
		reloaded := reloadedAny.(*M2MModelGroups)
		ormtest.AssertModelsEqual(t, []*M2MModelGroups{reloaded}, []*M2MModelGroups{original})
	})

	suite.RunTestCase("PickleabilityTestCase/test_model_pickle_dynamic", func(t *testing.T, tc *ormtest.TestCase) {
		original := &DynamicEventSubclass{Event: Event{ID: 1}}
		data, err := orm.PickleModel(original)
		ormtest.AssertNoError(t, err)
		reloadedAny, err := orm.UnpickleModel(data, reg)
		ormtest.AssertNoError(t, err)
		reloaded, ok := reloadedAny.(*DynamicEventSubclass)
		if !ok {
			t.Fatalf("expected *DynamicEventSubclass, got %T", reloadedAny)
		}
		if !orm.Equal(original, reloaded) {
			t.Fatalf("expected Equal, got %v vs %v", original, reloaded)
		}
		if reloaded.ModelMeta() != DynamicEventSubclassMeta {
			t.Fatalf("expected DynamicEventSubclassMeta, got %v", reloaded.ModelMeta())
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_specialized_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := HappeningObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		vqs1 := HappeningObjects(db).ValuesQuery("name")
		exp1, err := vqs1.Maps(ctx)
		ormtest.AssertNoError(t, err)
		data1, err := orm.PickleValuesQuerySet(ctx, vqs1)
		ormtest.AssertNoError(t, err)
		uqs1, warns, err := orm.UnpickleValuesQuerySet(data1, db, reg)
		ormtest.AssertNoError(t, err)
		if len(warns) > 0 {
			t.Fatalf("unexpected warnings: %v", warns)
		}
		got1, err := uqs1.Maps(ctx)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(got1, exp1) {
			t.Fatalf("values('name') mismatch: got %v, expected %v", got1, exp1)
		}

		// With dates() after values() -> Dates()
		datesExp, err := HappeningObjects(db).Dates(ctx, "when", "year", "ASC")
		ormtest.AssertNoError(t, err)
		qDates, err := orm.PickleQuery(HappeningObjects(db).ValuesQuery("name").RawQuery())
		ormtest.AssertNoError(t, err)
		uqDates, err := orm.UnpickleQuery(qDates, db, reg)
		ormtest.AssertNoError(t, err)
		gotDates, err := HappeningObjects(db).All().WithLoadedQuery(uqDates).Dates(ctx, "when", "year", "ASC")
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(gotDates, datesExp) {
			t.Fatalf("dates mismatch: got %v, expected %v", gotDates, datesExp)
		}

		// With related field (#14515)
		g, err := GroupObjects(db).Create(ctx, orm.KV{"name": "g1"})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(db).Create(ctx, orm.KV{"title": "t1", "group": g})
		ormtest.AssertNoError(t, err)
		vqs2 := EventObjects(db).SelectRelated("group").OrderBy("title").ValuesListQuery("title", "group__name")
		exp2, err := vqs2.Rows(ctx)
		ormtest.AssertNoError(t, err)
		data2, err := orm.PickleValuesQuerySet(ctx, vqs2)
		ormtest.AssertNoError(t, err)
		uqs2, _, err := orm.UnpickleValuesQuerySet(data2, db, reg)
		ormtest.AssertNoError(t, err)
		got2, err := uqs2.Rows(ctx)
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(got2, exp2) {
			t.Fatalf("values_list mismatch: got %v, expected %v", got2, exp2)
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_prefetch_related_idempotence", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		g, err := GroupObjects(db).Create(ctx, orm.KV{"name": "foo"})
		ormtest.AssertNoError(t, err)
		groups := GroupObjects(db).PrefetchRelated("event_set")

		// First pickling
		d1, err := orm.PickleQuerySet(ctx, groups)
		ormtest.AssertNoError(t, err)
		groups, err = orm.UnpickleQuerySet[*Group](d1, db, reg)
		ormtest.AssertNoError(t, err)
		got1, err := groups.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got1, []*Group{g})

		// Second pickling
		d2, err := orm.PickleQuerySet(ctx, groups)
		ormtest.AssertNoError(t, err)
		groups, err = orm.UnpickleQuerySet[*Group](d2, db, reg)
		ormtest.AssertNoError(t, err)
		got2, err := groups.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got2, []*Group{g})
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_prefetch_queryset_usable_outside_of_prefetch", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := GroupObjects(db).Create(ctx, orm.KV{"name": "foo"})
		ormtest.AssertNoError(t, err)
		events := EventObjects(db).OrderBy("id")
		_ = GroupObjects(db).PrefetchRelated(orm.Prefetch("event_set", events))

		var data []byte
		ormtest.AssertNumQueries(t, db, 1, func() {
			var perr error
			data, perr = orm.PickleQuerySet(ctx, events)
			ormtest.AssertNoError(t, perr)
		})
		events2, err := orm.UnpickleQuerySet[*Event](data, db, reg)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, ferr := events2.Fetch(ctx)
			ormtest.AssertNoError(t, ferr)
		})
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_prefetch_queryset_still_usable", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		g, err := GroupObjects(db).Create(ctx, orm.KV{"name": "foo"})
		ormtest.AssertNoError(t, err)
		groups := GroupObjects(db).PrefetchRelated(
			orm.Prefetch("event_set", EventObjects(db).OrderBy("id")),
		)
		data, err := orm.PickleQuerySet(ctx, groups)
		ormtest.AssertNoError(t, err)
		groups2, err := orm.UnpickleQuerySet[*Group](data, db, reg)
		ormtest.AssertNoError(t, err)

		got, err := groups2.Filter(orm.KV{"id__gte": 0}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Group{g})
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_prefetch_queryset_not_evaluated", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := GroupObjects(db).Create(ctx, orm.KV{"name": "foo"})
		ormtest.AssertNoError(t, err)
		groups := GroupObjects(db).PrefetchRelated(
			orm.Prefetch("event_set", EventObjects(db).OrderBy("id")),
		)
		_, err = groups.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, perr := orm.PickleQuerySet(ctx, groups)
			ormtest.AssertNoError(t, perr)
		})
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_prefetch_related_with_m2m_and_objects_deletion", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		g, err := GroupObjects(db).Create(ctx, orm.KV{"name": "foo"})
		ormtest.AssertNoError(t, err)
		m2m, err := M2MModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		mgr, err := m2m.Groups(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, mgr.Add(ctx, g))
		_, _, err = GroupObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)

		m2ms := M2MModelObjects(db).PrefetchRelated("groups")
		data, err := orm.PickleQuerySet(ctx, m2ms)
		ormtest.AssertNoError(t, err)
		m2msReloaded, err := orm.UnpickleQuerySet[*M2MModel](data, db, reg)
		ormtest.AssertNoError(t, err)
		got, err := m2msReloaded.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*M2MModel{m2m})
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_boolean_expression_in_Q__queryset", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		group, err := GroupObjects(db).Create(ctx, orm.KV{"name": "group"})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(db).Create(ctx, orm.KV{"title": "event", "group": group})
		ormtest.AssertNoError(t, err)

		groups := GroupObjects(db).Filter(
			orm.Q(orm.NewExists(EventObjects(db).Filter(orm.KV{"group_id": orm.OuterRef("id")}).RawQuery())),
		)
		data, err := orm.PickleQuerySet(ctx, groups)
		ormtest.AssertNoError(t, err)
		groups2, err := orm.UnpickleQuerySet[*Group](data, db, reg)
		ormtest.AssertNoError(t, err)
		got, err := groups2.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Group{group})
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_exists_queryset_still_usable", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		group, err := GroupObjects(db).Create(ctx, orm.KV{"name": "group"})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(db).Create(ctx, orm.KV{"title": "event", "group": group})
		ormtest.AssertNoError(t, err)

		groups := GroupObjects(db).Annotate(map[string]orm.Expression{
			"has_event": orm.NewExists(EventObjects(db).Filter(orm.KV{"group_id": orm.OuterRef("id")}).RawQuery()),
		})
		data, err := orm.PickleQuerySet(ctx, groups)
		ormtest.AssertNoError(t, err)
		groups2, err := orm.UnpickleQuerySet[*Group](data, db, reg)
		ormtest.AssertNoError(t, err)
		got, err := groups2.Filter(orm.KV{"has_event": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Group{group})
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_exists_queryset_not_evaluated", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		group, err := GroupObjects(db).Create(ctx, orm.KV{"name": "group"})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(db).Create(ctx, orm.KV{"title": "event", "group": group})
		ormtest.AssertNoError(t, err)

		groups := GroupObjects(db).Annotate(map[string]orm.Expression{
			"has_event": orm.NewExists(EventObjects(db).Filter(orm.KV{"group_id": orm.OuterRef("id")}).RawQuery()),
		})
		_, err = groups.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			assertPickles(t, ctx, db, reg, groups)
		})
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_exists_kwargs_queryset_not_evaluated", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		group, err := GroupObjects(db).Create(ctx, orm.KV{"name": "group"})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(db).Create(ctx, orm.KV{"title": "event", "group": group})
		ormtest.AssertNoError(t, err)

		groups := GroupObjects(db).Annotate(map[string]orm.Expression{
			"has_event": orm.NewExists(EventObjects(db).Filter(orm.KV{"group_id": orm.OuterRef("id")}).RawQuery()),
		})
		_, err = groups.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			assertPickles(t, ctx, db, reg, groups)
		})
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_subquery_queryset_not_evaluated", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		group, err := GroupObjects(db).Create(ctx, orm.KV{"name": "group"})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(db).Create(ctx, orm.KV{"title": "event", "group": group})
		ormtest.AssertNoError(t, err)

		groups := GroupObjects(db).Annotate(map[string]orm.Expression{
			"event_title": orm.NewSubquery(EventObjects(db).Filter(orm.KV{"group_id": orm.OuterRef("id")}).ValuesQuery("title").RawQuery()),
		})
		_, err = groups.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			assertPickles(t, ctx, db, reg, groups)
		})
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_filteredrelation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		group, err := GroupObjects(db).Create(ctx, orm.KV{"name": "group"})
		ormtest.AssertNoError(t, err)
		event1, err := EventObjects(db).Create(ctx, orm.KV{"title": "Big event", "group": group})
		ormtest.AssertNoError(t, err)
		event2, err := EventObjects(db).Create(ctx, orm.KV{"title": "Small event", "group": group})
		ormtest.AssertNoError(t, err)

		h1 := NewHappening()
		h1.SetEvent(event1)
		h1.Number1 = 5
		h2 := NewHappening()
		h2.SetEvent(event2)
		h2.Number1 = 3
		_, err = HappeningObjects(db).BulkCreate(ctx, []*Happening{h1, h2})
		ormtest.AssertNoError(t, err)

		groups := GroupObjects(db).Annotate(map[string]orm.Expression{
			"big_events": orm.NewFilteredRelation("event", orm.Q(orm.KV{"event__title__startswith": "Big"})),
		}).Annotate(map[string]orm.Expression{
			"sum_number": orm.Sum("big_events__happening__number1"),
		})
		data, err := orm.PickleQuery(groups.RawQuery())
		ormtest.AssertNoError(t, err)
		groupsQuery, err := orm.UnpickleQuery(data, db, reg)
		ormtest.AssertNoError(t, err)

		reloaded := GroupObjects(db).All().WithLoadedQuery(groupsQuery)
		got, err := reloaded.Get(ctx)
		ormtest.AssertNoError(t, err)
		sumVal, ok := got.State().GetAnnotation("sum_number")
		if !ok || fmt.Sprint(sumVal) != "5" {
			t.Fatalf("expected sum_number=5, got %v (ok=%v)", sumVal, ok)
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_pickle_filteredrelation_m2m", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		group, err := GroupObjects(db).Create(ctx, orm.KV{"name": "group"})
		ormtest.AssertNoError(t, err)
		m2m, err := M2MModelObjects(db).Create(ctx, orm.KV{"added": time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		mgr, err := m2m.Groups(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, mgr.Add(ctx, group))

		groups := GroupObjects(db).Annotate(map[string]orm.Expression{
			"first_m2mmodels": orm.NewFilteredRelation("m2mmodel", orm.Q(orm.KV{"m2mmodel__added__year": 2020})),
		}).Annotate(map[string]orm.Expression{
			"count_groups": orm.Count("first_m2mmodels__groups"),
		})
		data, err := orm.PickleQuery(groups.RawQuery())
		ormtest.AssertNoError(t, err)
		groupsQuery, err := orm.UnpickleQuery(data, db, reg)
		ormtest.AssertNoError(t, err)

		reloaded := GroupObjects(db).All().WithLoadedQuery(groupsQuery)
		got, err := reloaded.Get(ctx)
		ormtest.AssertNoError(t, err)
		cntVal, ok := got.State().GetAnnotation("count_groups")
		if !ok || fmt.Sprint(cntVal) != "1" {
			t.Fatalf("expected count_groups=1, got %v (ok=%v)", cntVal, ok)
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_annotation_with_callable_default", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := HappeningObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		qs := HappeningObjects(db).Annotate(map[string]orm.Expression{"latest_time": orm.Max("when")})
		assertPickles(t, ctx, db, reg, qs)
	})

	suite.RunTestCase("PickleabilityTestCase/test_annotation_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		h, err := HappeningObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		qs := HappeningObjects(db).ValuesQuery("name").Annotate(map[string]orm.Expression{"latest_time": orm.Max("when")})
		data, err := orm.PickleQuery(qs.RawQuery())
		ormtest.AssertNoError(t, err)
		uq, err := orm.UnpickleQuery(data, db, reg)
		ormtest.AssertNoError(t, err)

		reloaded := orm.NewValuesQuerySetFromQuery(db, uq)
		got, err := reloaded.Get(ctx)
		ormtest.AssertNoError(t, err)
		if got["name"] != "test" {
			t.Fatalf("expected name=test, got %v", got)
		}
		lt, ok := got["latest_time"].(time.Time)
		if !ok || !lt.UTC().Equal(h.When.UTC()) {
			t.Fatalf("expected latest_time=%v, got %T(%v)", h.When, got["latest_time"], got["latest_time"])
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_annotation_values_list", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := HappeningObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		tests := []*orm.ValuesQuerySet{
			HappeningObjects(db).ValuesListQuery("name"),
			HappeningObjects(db).ValuesListQuery("name"),
			HappeningObjects(db).ValuesListQuery("name"),
		}
		for _, vqs := range tests {
			data, err := orm.PickleQuery(vqs.RawQuery())
			ormtest.AssertNoError(t, err)
			uq, err := orm.UnpickleQuery(data, db, reg)
			ormtest.AssertNoError(t, err)
			reloaded := orm.NewValuesQuerySetFromQuery(db, uq)
			got, err := reloaded.Get(ctx)
			ormtest.AssertNoError(t, err)
			if !reflect.DeepEqual(got, map[string]any{"name": "test"}) {
				t.Fatalf("expected map[name:test], got %v", got)
			}
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_filter_deferred", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := HappeningObjects(db).All()
		qs = qs.Filter(orm.KV{"id": 0})
		assertPickles(t, ctx, db, reg, qs)
	})

	suite.RunTestCase("PickleabilityTestCase/test_missing_django_version_unpickling", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := GroupObjects(db).All()
		data, err := orm.PickleQuerySet(ctx, qs, orm.WithOmitPickleVersion())
		ormtest.AssertNoError(t, err)
		_, warnings, err := orm.UnpickleQuerySetWithWarnings[*Group](data, db, reg)
		ormtest.AssertNoError(t, err)
		msg := "Pickled queryset instance's Django version is not specified."
		if len(warnings) == 0 || !strings.Contains(warnings[0], msg) {
			t.Fatalf("expected warning %q, got %v", msg, warnings)
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_unsupported_unpickle", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := GroupObjects(db).All()
		data, err := orm.PickleQuerySet(ctx, qs, orm.WithPickleVersion("1.0"))
		ormtest.AssertNoError(t, err)
		_, warnings, err := orm.UnpickleQuerySetWithWarnings[*Group](data, db, reg)
		ormtest.AssertNoError(t, err)
		msg := fmt.Sprintf(
			"Pickled queryset instance's Django version 1.0 does not match the current version %s.",
			orm.PickleVersion,
		)
		if len(warnings) == 0 || !strings.Contains(warnings[0], msg) {
			t.Fatalf("expected warning %q, got %v", msg, warnings)
		}
	})

	suite.RunTestCase("PickleabilityTestCase/test_order_by_model_with_abstract_inheritance_and_meta_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		group, err := GroupObjects(db).Create(ctx, orm.KV{"name": "test"})
		ormtest.AssertNoError(t, err)
		event, err := MyEventObjects(db).Create(ctx, orm.KV{"title": "test event", "group": group})
		ormtest.AssertNoError(t, err)
		rm, err := event.EditionSet(db)
		ormtest.AssertNoError(t, err)
		_, err = rm.Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		assertPickles(t, ctx, db, reg, rm.OrderBy("event"))
	})

	// --- InLookupTests ---

	suite.RunTestCase("InLookupTests/test_in_lookup_queryset_evaluation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		var lastGroup *Group
		for i := 1; i <= 2; i++ {
			var err error
			lastGroup, err = GroupObjects(db).Create(ctx, orm.KV{"name": fmt.Sprintf("Group %d", i)})
			ormtest.AssertNoError(t, err)
		}
		e1, err := EventObjects(db).Create(ctx, orm.KV{"title": "Event 1", "group": lastGroup})
		ormtest.AssertNoError(t, err)

		events := EventObjects(db).Filter(orm.KV{"group__in": GroupObjects(db).All()})

		var dumped []byte
		ormtest.AssertNumQueries(t, db, 0, func() {
			var perr error
			dumped, perr = orm.PickleQuery(events.RawQuery())
			ormtest.AssertNoError(t, perr)
		})

		var reloadedEvents *orm.QuerySet[*Event]
		ormtest.AssertNumQueries(t, db, 0, func() {
			reloaded, uerr := orm.UnpickleQuery(dumped, db, reg)
			ormtest.AssertNoError(t, uerr)
			reloadedEvents = EventObjects(db).None().WithLoadedQuery(reloaded)
		})

		got, err := reloadedEvents.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Event{e1})
	})

	suite.RunTestCase("InLookupTests/test_in_lookup_query_evaluation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		var lastGroup *Group
		for i := 1; i <= 2; i++ {
			var err error
			lastGroup, err = GroupObjects(db).Create(ctx, orm.KV{"name": fmt.Sprintf("Group %d", i)})
			ormtest.AssertNoError(t, err)
		}
		e1, err := EventObjects(db).Create(ctx, orm.KV{"title": "Event 1", "group": lastGroup})
		ormtest.AssertNoError(t, err)

		events := EventObjects(db).Filter(orm.KV{"group__in": GroupObjects(db).ValuesQuery("id").RawQuery()})

		var dumped []byte
		ormtest.AssertNumQueries(t, db, 0, func() {
			var perr error
			dumped, perr = orm.PickleQuery(events.RawQuery())
			ormtest.AssertNoError(t, perr)
		})

		var reloadedEvents *orm.QuerySet[*Event]
		ormtest.AssertNumQueries(t, db, 0, func() {
			reloaded, uerr := orm.UnpickleQuery(dumped, db, reg)
			ormtest.AssertNoError(t, uerr)
			reloadedEvents = EventObjects(db).None().WithLoadedQuery(reloaded)
		})

		got, err := reloadedEvents.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Event{e1})
	})
}
