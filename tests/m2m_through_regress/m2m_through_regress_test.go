package m2m_through_regress

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type serializedObj struct {
	PK     any            `json:"pk"`
	Model  string         `json:"model"`
	Fields map[string]any `json:"fields"`
}

func serializeModelsJSON(t *testing.T, objs ...orm.Model) string {
	t.Helper()
	out := make([]serializedObj, 0, len(objs))
	for _, obj := range objs {
		meta := obj.ModelMeta()
		fields := make(map[string]any)
		for _, f := range meta.LocalConcreteFields {
			if f.IsPrimaryKey() {
				continue
			}
			val, err := obj.GetFieldValue(f.Attname())
			ormtest.AssertNoError(t, err)
			fields[f.Name()] = val
		}
		out = append(out, serializedObj{
			PK:     obj.PK(),
			Model:  meta.LabelLower(),
			Fields: fields,
		})
	}
	b, err := json.Marshal(out)
	ormtest.AssertNoError(t, err)
	return string(b)
}

func assertJSONEqual(t *testing.T, gotJSON, expectedJSON string) {
	t.Helper()
	var got, expected any
	ormtest.AssertNoError(t, json.Unmarshal([]byte(gotJSON), &got))
	ormtest.AssertNoError(t, json.Unmarshal([]byte(expectedJSON), &expected))
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("JSON mismatch:\n  got:      %s\n  expected: %s", gotJSON, expectedJSON)
	}
}

// TestMultiTableTests ports Django's MultiTableTests (6 tests) from test_multitable.py.
func TestMultiTableTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	alice, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Alice"})
	ormtest.AssertNoError(t, err)
	bob, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bob"})
	ormtest.AssertNoError(t, err)
	chris, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Chris"})
	ormtest.AssertNoError(t, err)
	dan, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Dan"})
	ormtest.AssertNoError(t, err)
	_ = alice
	_ = bob

	teamAlpha, err := GroupObjects(db).Create(ctx, orm.KV{"name": "Alpha"})
	ormtest.AssertNoError(t, err)
	_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": alice, "group": teamAlpha})
	ormtest.AssertNoError(t, err)
	_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": teamAlpha})
	ormtest.AssertNoError(t, err)

	event, err := EventObjects(db).Create(ctx, orm.KV{"name": "Exposition Match"})
	ormtest.AssertNoError(t, err)
	_, err = IndividualCompetitorObjects(db).Create(ctx, orm.KV{"event": event, "person": chris})
	ormtest.AssertNoError(t, err)
	_, err = IndividualCompetitorObjects(db).Create(ctx, orm.KV{"event": event, "person": dan})
	ormtest.AssertNoError(t, err)
	_, err = CompetingTeamObjects(db).Create(ctx, orm.KV{"event": event, "team": teamAlpha})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("MultiTableTests/test_m2m_query", func(t *testing.T, ctx context.Context, db *conn.DB) {
		teams, err := event.Teams(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, teams.All(), []any{teamAlpha}, false)
	})

	tc.RunCtx("MultiTableTests/test_m2m_reverse_query", func(t *testing.T, ctx context.Context, db *conn.DB) {
		events, err := chris.EventSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, events.All(), []any{event}, false)
	})

	tc.RunCtx("MultiTableTests/test_m2m_query_proxied", func(t *testing.T, ctx context.Context, db *conn.DB) {
		special, err := event.SpecialPeople(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, special.All(), []any{chris, dan}, false)
	})

	tc.RunCtx("MultiTableTests/test_m2m_reverse_query_proxied", func(t *testing.T, ctx context.Context, db *conn.DB) {
		specialEvents, err := chris.SpecialEventSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, specialEvents.All(), []any{event}, false)
	})

	tc.RunCtx("MultiTableTests/test_m2m_prefetch_proxied", func(t *testing.T, ctx context.Context, db *conn.DB) {
		qs := EventObjects(db).Filter(orm.KV{"name": "Exposition Match"}).PrefetchRelated("special_people")
		ormtest.AssertNumQueries(t, db, 2, func() {
			result, err := qs.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(result) != 1 || !orm.Equal(result[0], event) {
				t.Fatalf("expected [event], got %v", result)
			}
			sp, err := result[0].SpecialPeople(db)
			ormtest.AssertNoError(t, err)
			items, err := sp.All().Fetch(ctx)
			ormtest.AssertNoError(t, err)
			names := make([]string, len(items))
			for i, item := range items {
				names[i] = item.(*Person).Name
			}
			slices.Sort(names)
			if !reflect.DeepEqual(names, []string{"Chris", "Dan"}) {
				t.Fatalf("expected [Chris Dan], got %v", names)
			}
		})
	})

	tc.RunCtx("MultiTableTests/test_m2m_prefetch_reverse_proxied", func(t *testing.T, ctx context.Context, db *conn.DB) {
		qs := PersonObjects(db).Filter(orm.KV{"name": "Dan"}).PrefetchRelated("special_event_set")
		ormtest.AssertNumQueries(t, db, 2, func() {
			result, err := qs.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(result) != 1 || !orm.Equal(result[0], dan) {
				t.Fatalf("expected [dan], got %v", result)
			}
			se, err := result[0].SpecialEventSet(db)
			ormtest.AssertNoError(t, err)
			items, err := se.All().Fetch(ctx)
			ormtest.AssertNoError(t, err)
			names := make([]string, len(items))
			for i, item := range items {
				names[i] = item.(*Event).Name
			}
			if !reflect.DeepEqual(names, []string{"Exposition Match"}) {
				t.Fatalf("expected [Exposition Match], got %v", names)
			}
		})
	})
}

// TestM2MThroughTestCase ports Django's M2MThroughTestCase (6 tests).
func TestM2MThroughTestCase(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	bob, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bob"})
	ormtest.AssertNoError(t, err)
	jim, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Jim"})
	ormtest.AssertNoError(t, err)

	rock, err := GroupObjects(db).Create(ctx, orm.KV{"name": "Rock"})
	ormtest.AssertNoError(t, err)
	roll, err := GroupObjects(db).Create(ctx, orm.KV{"name": "Roll"})
	ormtest.AssertNoError(t, err)

	frank, err := createAuthUser(ctx, db, "frank", "frank@example.com", "password")
	ormtest.AssertNoError(t, err)
	jane, err := createAuthUser(ctx, db, "jane", "jane@example.com", "password")
	ormtest.AssertNoError(t, err)

	_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": rock})
	ormtest.AssertNoError(t, err)
	_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": roll, "price": 50})
	ormtest.AssertNoError(t, err)
	_, err = MembershipObjects(db).Create(ctx, orm.KV{"person": jim, "group": rock, "price": 50})
	ormtest.AssertNoError(t, err)

	_, err = UserMembershipObjects(db).Create(ctx, orm.KV{"user": frank, "group": rock})
	ormtest.AssertNoError(t, err)
	_, err = UserMembershipObjects(db).Create(ctx, orm.KV{"user": frank, "group": roll})
	ormtest.AssertNoError(t, err)
	_, err = UserMembershipObjects(db).Create(ctx, orm.KV{"user": jane, "group": rock})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("M2MThroughTestCase/test_retrieve_reverse_m2m_items", func(t *testing.T, ctx context.Context, db *conn.DB) {
		groups, err := bob.GroupSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, groups.All(), []any{rock, roll}, false)
	})

	tc.RunCtx("M2MThroughTestCase/test_retrieve_forward_m2m_items", func(t *testing.T, ctx context.Context, db *conn.DB) {
		members, err := roll.Members(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, members.All(), []any{bob})
	})

	tc.RunCtx("M2MThroughTestCase/test_retrieve_reverse_m2m_items_via_custom_id_intermediary", func(t *testing.T, ctx context.Context, db *conn.DB) {
		groups, err := frank.GroupSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, groups.All(), []any{rock, roll}, false)
	})

	tc.RunCtx("M2MThroughTestCase/test_retrieve_forward_m2m_items_via_custom_id_intermediary", func(t *testing.T, ctx context.Context, db *conn.DB) {
		uMembers, err := roll.UserMembers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, uMembers.All(), []any{frank})
	})

	tc.RunCtx("M2MThroughTestCase/test_join_trimming_forwards", func(t *testing.T, ctx context.Context, db *conn.DB) {
		members, err := rock.Members(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, members.Filter(orm.KV{"membership__price": 50}), []any{jim})
	})

	tc.RunCtx("M2MThroughTestCase/test_join_trimming_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		groups, err := bob.GroupSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, groups.Filter(orm.KV{"membership__price": 50}), []any{roll})
	})
}

// TestM2MThroughSerializationTestCase ports Django's M2MThroughSerializationTestCase (1 test).
func TestM2MThroughSerializationTestCase(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	bob, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bob"})
	ormtest.AssertNoError(t, err)
	roll, err := GroupObjects(db).Create(ctx, orm.KV{"name": "Roll"})
	ormtest.AssertNoError(t, err)
	bobRoll, err := MembershipObjects(db).Create(ctx, orm.KV{"person": bob, "group": roll})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("M2MThroughSerializationTestCase/test_serialization", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// m2m-through models aren't serialized as m2m fields on Group (#8134).
		for _, cf := range GroupMeta.ConcreteFields {
			if cf.Name() == "members" || cf.Name() == "user_members" {
				t.Fatalf("unexpected m2m-through field %q in Group.ConcreteFields", cf.Name())
			}
		}
		got := serializeModelsJSON(t, bobRoll, bob, roll)
		expected, err := json.Marshal([]serializedObj{
			{PK: bobRoll.PK(), Model: "m2m_through_regress.membership", Fields: map[string]any{"person": bob.PK(), "price": int64(100), "group": roll.PK()}},
			{PK: bob.PK(), Model: "m2m_through_regress.person", Fields: map[string]any{"name": "Bob"}},
			{PK: roll.PK(), Model: "m2m_through_regress.group", Fields: map[string]any{"name": "Roll"}},
		})
		ormtest.AssertNoError(t, err)
		assertJSONEqual(t, got, string(expected))
	})
}

// TestToFieldThroughTests ports Django's ToFieldThroughTests (13 tests).
func TestToFieldThroughTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	car, err := CarObjects(db).Create(ctx, orm.KV{"make": "Toyota"})
	ormtest.AssertNoError(t, err)
	driver, err := DriverObjects(db).Create(ctx, orm.KV{"name": "Ryan Briscoe"})
	ormtest.AssertNoError(t, err)
	_, err = CarDriverObjects(db).Create(ctx, orm.KV{"car": car, "driver": driver})
	ormtest.AssertNoError(t, err)

	unusedDriver, err := DriverObjects(db).Create(ctx, orm.KV{"name": "Barney Gumble"})
	ormtest.AssertNoError(t, err)
	_, err = CarObjects(db).Create(ctx, orm.KV{"make": "Trabant"})
	ormtest.AssertNoError(t, err)
	_, err = CarObjects(db).Create(ctx, orm.KV{"make": "Wartburg"})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("ToFieldThroughTests/test_to_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		drivers, err := car.Drivers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, drivers.All(), []any{driver})
	})

	tc.RunCtx("ToFieldThroughTests/test_to_field_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		cars, err := driver.CarSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, cars.All(), []any{car})
	})

	tc.RunCtx("ToFieldThroughTests/test_to_field_clear_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		cars, err := driver.CarSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, cars.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, cars.All(), []any{})
	})

	tc.RunCtx("ToFieldThroughTests/test_to_field_clear", func(t *testing.T, ctx context.Context, db *conn.DB) {
		drivers, err := car.Drivers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, drivers.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, drivers.All(), []any{})
	})

	tc.RunCtx("ToFieldThroughTests/test_add", func(t *testing.T, ctx context.Context, db *conn.DB) {
		drivers, err := car.Drivers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, drivers.All(), []any{driver})
		ormtest.AssertNoError(t, drivers.Add(ctx, unusedDriver))
		ormtest.AssertQuerySetEqual(t, ctx, drivers.All(), []any{unusedDriver, driver})
	})

	tc.RunCtx("ToFieldThroughTests/test_m2m_relations_unusable_on_null_to_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		nullCar, err := CarObjects(db).Create(ctx, orm.KV{"make": nil})
		ormtest.AssertNoError(t, err)
		_, err = nullCar.Drivers(db)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), `needs a value for "car" before using M2M relation`) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("ToFieldThroughTests/test_m2m_relations_unusable_on_null_pk_obj", func(t *testing.T, ctx context.Context, db *conn.DB) {
		unsavedCar := NewCar()
		unsavedCar.Make = types.Some("Ford")
		_, err := unsavedCar.Drivers(db)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Car instance needs to have a primary key value before a many-to-many relationship can be used.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("ToFieldThroughTests/test_add_related_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		nullDriver, err := DriverObjects(db).Create(ctx, orm.KV{"name": nil})
		ormtest.AssertNoError(t, err)
		drivers, err := car.Drivers(db)
		ormtest.AssertNoError(t, err)
		err = drivers.Add(ctx, nullDriver)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	tc.RunCtx("ToFieldThroughTests/test_add_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		car2, err := CarObjects(db).Create(ctx, orm.KV{"make": "Honda"})
		ormtest.AssertNoError(t, err)
		cars, err := driver.CarSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, cars.All(), []any{car}, false)
		ormtest.AssertNoError(t, cars.Add(ctx, car2))
		ormtest.AssertQuerySetEqual(t, ctx, cars.All(), []any{car, car2}, false)
	})

	tc.RunCtx("ToFieldThroughTests/test_add_null_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		nullCar, err := CarObjects(db).Create(ctx, orm.KV{"make": nil})
		ormtest.AssertNoError(t, err)
		cars, err := driver.CarSet(db)
		ormtest.AssertNoError(t, err)
		err = cars.Add(ctx, nullCar)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	tc.RunCtx("ToFieldThroughTests/test_add_null_reverse_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		nullDriver, err := DriverObjects(db).Create(ctx, orm.KV{"name": nil})
		ormtest.AssertNoError(t, err)
		_, err = nullDriver.CarSet(db)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), `needs a value for "driver" before using M2M relation`) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("ToFieldThroughTests/test_remove", func(t *testing.T, ctx context.Context, db *conn.DB) {
		drivers, err := car.Drivers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, drivers.All(), []any{driver})
		ormtest.AssertNoError(t, drivers.Remove(ctx, driver))
		ormtest.AssertQuerySetEqual(t, ctx, drivers.All(), []any{})
	})

	tc.RunCtx("ToFieldThroughTests/test_remove_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		cars, err := driver.CarSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, cars.All(), []any{car})
		ormtest.AssertNoError(t, cars.Remove(ctx, car))
		ormtest.AssertQuerySetEqual(t, ctx, cars.All(), []any{})
	})
}

// TestThroughLoadDataTestCase ports Django's ThroughLoadDataTestCase (1 test).
func TestThroughLoadDataTestCase(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("ThroughLoadDataTestCase/test_sequence_creation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// Verify no phantom auto-created m2m table exists for Group.user_members (#11107).
		tables, err := db.Introspection().TableNames(ctx, false)
		ormtest.AssertNoError(t, err)
		if slices.Contains(tables, "m2m_through_regress_group_user_members") {
			t.Fatalf("unexpected phantom auto-created table m2m_through_regress_group_user_members")
		}

		// Load fixture data with explicit PKs.
		p, err := PersonObjects(db).Create(ctx, orm.KV{"id": 1, "name": "Guido"})
		ormtest.AssertNoError(t, err)
		u, err := AuthUserObjects(db).Create(ctx, orm.KV{"id": 1, "username": "Guido", "email": "bdfl@python.org", "password": "abcde"})
		ormtest.AssertNoError(t, err)
		g, err := GroupObjects(db).Create(ctx, orm.KV{"id": 1, "name": "Python Core Group"})
		ormtest.AssertNoError(t, err)
		um, err := UserMembershipObjects(db).Create(ctx, orm.KV{"id": 1, "user": u, "group": g, "price": 100})
		ormtest.AssertNoError(t, err)

		// Match Django loaddata's post-fixture sequence_reset_sql() call.
		if sr, ok := db.Operations().(interface {
			SequenceResetSQL(tableName, pkColumn string) string
		}); ok {
			for _, meta := range []*orm.ModelMeta{PersonMeta, AuthUserMeta, GroupMeta, UserMembershipMeta} {
				if meta.PK != nil && meta.PK.IsAutoField() {
					_, err := db.ExecContext(ctx, sr.SequenceResetSQL(meta.DBTable, meta.PK.Column()))
					ormtest.AssertNoError(t, err)
				}
			}
		}

		got := serializeModelsJSON(t, um, p, g)
		expected := `[{"pk": 1, "model": "m2m_through_regress.usermembership", "fields": {"price": 100, "group": 1, "user": 1}}, {"pk": 1, "model": "m2m_through_regress.person", "fields": {"name": "Guido"}}, {"pk": 1, "model": "m2m_through_regress.group", "fields": {"name": "Python Core Group"}}]`
		assertJSONEqual(t, got, expected)

		// Creating another UserMembership succeeds with the next sequence ID.
		um2, err := UserMembershipObjects(db).Create(ctx, orm.KV{"user": u, "group": g})
		ormtest.AssertNoError(t, err)
		if um2.ID != 2 {
			t.Fatalf("expected next UserMembership ID=2, got %d", um2.ID)
		}
	})
}
