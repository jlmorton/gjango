package m2m_signals

import (
	"context"
	"reflect"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

type signalMessage struct {
	instance orm.Model
	action   string
	reverse  bool
	model    *orm.ModelMeta
	objects  []orm.Model
}

func assertMessagesEqual(t *testing.T, got, expected []signalMessage) {
	t.Helper()
	if len(got) != len(expected) {
		t.Fatalf("signal message count mismatch: got %d, expected %d\n  got:      %#v\n  expected: %#v", len(got), len(expected), got, expected)
	}
	for i := range got {
		g, e := got[i], expected[i]
		if g.action != e.action || g.reverse != e.reverse || g.model != e.model {
			t.Fatalf("message[%d] mismatch:\n  got:      %#v\n  expected: %#v", i, g, e)
		}
		if !orm.Equal(g.instance, e.instance) || g.instance.ModelMeta() != e.instance.ModelMeta() {
			t.Fatalf("message[%d] instance mismatch: got %T(pk=%v), expected %T(pk=%v)", i, g.instance, g.instance.PK(), e.instance, e.instance.PK())
		}
		if len(g.objects) != len(e.objects) {
			t.Fatalf("message[%d] objects len mismatch: got %d, expected %d", i, len(g.objects), len(e.objects))
		}
		for j := range g.objects {
			if !orm.Equal(g.objects[j], e.objects[j]) {
				t.Fatalf("message[%d] object[%d] mismatch: got %v, expected %v", i, j, g.objects[j].PK(), e.objects[j].PK())
			}
		}
	}
}

// TestManyToManySignalsTest ports Django's ManyToManySignalsTest (14 tests).
func TestManyToManySignalsTest(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	vw, err := CarObjects(db).Create(ctx, orm.KV{"name": "VW"})
	ormtest.AssertNoError(t, err)
	bmw, err := CarObjects(db).Create(ctx, orm.KV{"name": "BMW"})
	ormtest.AssertNoError(t, err)
	toyota, err := CarObjects(db).Create(ctx, orm.KV{"name": "Toyota"})
	ormtest.AssertNoError(t, err)

	wheelset, err := PartObjects(db).Create(ctx, orm.KV{"name": "Wheelset"})
	ormtest.AssertNoError(t, err)
	doors, err := PartObjects(db).Create(ctx, orm.KV{"name": "Doors"})
	ormtest.AssertNoError(t, err)
	engine, err := PartObjects(db).Create(ctx, orm.KV{"name": "Engine"})
	ormtest.AssertNoError(t, err)
	airbag, err := PartObjects(db).Create(ctx, orm.KV{"name": "Airbag"})
	ormtest.AssertNoError(t, err)
	sunroof, err := PartObjects(db).Create(ctx, orm.KV{"name": "Sunroof"})
	ormtest.AssertNoError(t, err)

	alice, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Alice"})
	ormtest.AssertNoError(t, err)
	bob, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bob"})
	ormtest.AssertNoError(t, err)
	chuck, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Chuck"})
	ormtest.AssertNoError(t, err)
	daisy, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Daisy"})
	ormtest.AssertNoError(t, err)

	newRecorder := func(t *testing.T) (*[]signalMessage, orm.M2MChangedHook) {
		var msgs []signalMessage
		fn := func(ev orm.M2MChangedEvent) error {
			msg := signalMessage{
				instance: ev.Instance,
				action:   ev.Action,
				reverse:  ev.Reverse,
				model:    ev.Model,
			}
			if len(ev.PKSet) > 0 {
				objs, err := orm.NewManager[orm.Model](ev.DB, ev.Model).Filter(orm.KV{"pk__in": ev.PKSet}).Fetch(ev.Ctx)
				if err != nil {
					return err
				}
				msg.objects = objs
			}
			msgs = append(msgs, msg)
			return nil
		}
		return &msgs, fn
	}

	initSignalCar := func(t *testing.T, ctx context.Context, db *conn.DB, addDefaultBefore bool, hook orm.M2MChangedHook) {
		unsub1 := orm.ConnectM2MChanged(CarOptionalPartsMeta, hook)
		t.Cleanup(unsub1)
		if addDefaultBefore {
			vwParts, err := vw.DefaultParts(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertNoError(t, vwParts.Add(ctx, sunroof))
		}
		unsub2 := orm.ConnectM2MChanged(CarDefaultPartsMeta, hook)
		t.Cleanup(unsub2)
	}

	initSignalPerson := func(t *testing.T, hook orm.M2MChangedHook) {
		unsub1 := orm.ConnectM2MChanged(PersonFansMeta, hook)
		t.Cleanup(unsub1)
		unsub2 := orm.ConnectM2MChanged(PersonFriendsMeta, hook)
		t.Cleanup(unsub2)
	}

	tc.RunCtx("ManyToManySignalsTest/test_pk_set_on_repeated_add_remove", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var pkSetsSent [][]any
		unsub := orm.ConnectM2MChanged(CarDefaultPartsMeta, func(ev orm.M2MChangedEvent) error {
			if ev.Action == "pre_add" || ev.Action == "pre_remove" {
				cp := make([]any, len(ev.PKSet))
				copy(cp, ev.PKSet)
				pkSetsSent = append(pkSetsSent, cp)
			}
			return nil
		})
		defer unsub()

		vwParts, err := vw.DefaultParts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, vwParts.Add(ctx, wheelset))
		ormtest.AssertNoError(t, vwParts.Add(ctx, wheelset))
		ormtest.AssertNoError(t, vwParts.Remove(ctx, wheelset))
		ormtest.AssertNoError(t, vwParts.Remove(ctx, wheelset))

		expected := [][]any{
			{wheelset.PK()},
			{},
			{wheelset.PK()},
			{wheelset.PK()},
		}
		if !reflect.DeepEqual(pkSetsSent, expected) {
			t.Fatalf("pk_sets mismatch: got %#v, expected %#v", pkSetsSent, expected)
		}
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_add_remove_clear", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalCar(t, ctx, db, true, hook)

		vwParts, err := vw.DefaultParts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, vwParts.Add(ctx, wheelset, doors, engine))

		expected := []signalMessage{
			{instance: vw, action: "pre_add", reverse: false, model: PartMeta, objects: []orm.Model{doors, engine, wheelset}},
			{instance: vw, action: "post_add", reverse: false, model: PartMeta, objects: []orm.Model{doors, engine, wheelset}},
		}
		assertMessagesEqual(t, *msgs, expected)

		doorsCars, err := doors.CarSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, doorsCars.Add(ctx, bmw, toyota))
		expected = append(expected,
			signalMessage{instance: doors, action: "pre_add", reverse: true, model: CarMeta, objects: []orm.Model{bmw, toyota}},
			signalMessage{instance: doors, action: "post_add", reverse: true, model: CarMeta, objects: []orm.Model{bmw, toyota}},
		)
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_signals_remove_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalCar(t, ctx, db, false, hook)

		vwParts, err := vw.DefaultParts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, vwParts.Remove(ctx, engine, airbag))

		expected := []signalMessage{
			{instance: vw, action: "pre_remove", reverse: false, model: PartMeta, objects: []orm.Model{airbag, engine}},
			{instance: vw, action: "post_remove", reverse: false, model: PartMeta, objects: []orm.Model{airbag, engine}},
		}
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_signals_give_the_self_vw_some_optional_parts", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalCar(t, ctx, db, false, hook)

		vwOpt, err := vw.OptionalParts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, vwOpt.Add(ctx, airbag, sunroof))

		expected := []signalMessage{
			{instance: vw, action: "pre_add", reverse: false, model: PartMeta, objects: []orm.Model{airbag, sunroof}},
			{instance: vw, action: "post_add", reverse: false, model: PartMeta, objects: []orm.Model{airbag, sunroof}},
		}
		assertMessagesEqual(t, *msgs, expected)

		airbagCars, err := airbag.CarsOptional(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, airbagCars.Add(ctx, vw, bmw, toyota))
		expected = append(expected,
			signalMessage{instance: airbag, action: "pre_add", reverse: true, model: CarMeta, objects: []orm.Model{bmw, toyota}},
			signalMessage{instance: airbag, action: "post_add", reverse: true, model: CarMeta, objects: []orm.Model{bmw, toyota}},
		)
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_signals_reverse_relation_with_custom_related_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalCar(t, ctx, db, false, hook)

		airbagCars, err := airbag.CarsOptional(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, airbagCars.Remove(ctx, vw))

		expected := []signalMessage{
			{instance: airbag, action: "pre_remove", reverse: true, model: CarMeta, objects: []orm.Model{vw}},
			{instance: airbag, action: "post_remove", reverse: true, model: CarMeta, objects: []orm.Model{vw}},
		}
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_signals_clear_all_parts_of_the_self_vw", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalCar(t, ctx, db, false, hook)

		vwParts, err := vw.DefaultParts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, vwParts.Clear(ctx))

		expected := []signalMessage{
			{instance: vw, action: "pre_clear", reverse: false, model: PartMeta},
			{instance: vw, action: "post_clear", reverse: false, model: PartMeta},
		}
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_signals_all_the_doors_off_of_cars", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalCar(t, ctx, db, false, hook)

		doorsCars, err := doors.CarSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, doorsCars.Clear(ctx))

		expected := []signalMessage{
			{instance: doors, action: "pre_clear", reverse: true, model: CarMeta},
			{instance: doors, action: "post_clear", reverse: true, model: CarMeta},
		}
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_signals_reverse_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalCar(t, ctx, db, false, hook)

		airbagCars, err := airbag.CarsOptional(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, airbagCars.Clear(ctx))

		expected := []signalMessage{
			{instance: airbag, action: "pre_clear", reverse: true, model: CarMeta},
			{instance: airbag, action: "post_clear", reverse: true, model: CarMeta},
		}
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_signals_alternative_ways", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalCar(t, ctx, db, false, hook)

		vwParts, err := vw.DefaultParts(db)
		ormtest.AssertNoError(t, err)
		_, err = vwParts.Create(ctx, orm.KV{"name": "Windows"})
		ormtest.AssertNoError(t, err)
		p6, err := PartObjects(db).Get(ctx, orm.KV{"name": "Windows"})
		ormtest.AssertNoError(t, err)

		expected := []signalMessage{
			{instance: vw, action: "pre_add", reverse: false, model: PartMeta, objects: []orm.Model{p6}},
			{instance: vw, action: "post_add", reverse: false, model: PartMeta, objects: []orm.Model{p6}},
		}
		assertMessagesEqual(t, *msgs, expected)

		ormtest.AssertNoError(t, vwParts.Set(ctx, []any{wheelset, doors, engine}))
		expected = append(expected,
			signalMessage{instance: vw, action: "pre_remove", reverse: false, model: PartMeta, objects: []orm.Model{p6}},
			signalMessage{instance: vw, action: "post_remove", reverse: false, model: PartMeta, objects: []orm.Model{p6}},
			signalMessage{instance: vw, action: "pre_add", reverse: false, model: PartMeta, objects: []orm.Model{doors, engine, wheelset}},
			signalMessage{instance: vw, action: "post_add", reverse: false, model: PartMeta, objects: []orm.Model{doors, engine, wheelset}},
		)
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_signals_clearing_removing", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalCar(t, ctx, db, true, hook)

		vwParts, err := vw.DefaultParts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, vwParts.Set(ctx, []any{wheelset, doors, engine}, orm.WithClear()))

		expected := []signalMessage{
			{instance: vw, action: "pre_clear", reverse: false, model: PartMeta},
			{instance: vw, action: "post_clear", reverse: false, model: PartMeta},
			{instance: vw, action: "pre_add", reverse: false, model: PartMeta, objects: []orm.Model{doors, engine, wheelset}},
			{instance: vw, action: "post_add", reverse: false, model: PartMeta, objects: []orm.Model{doors, engine, wheelset}},
		}
		assertMessagesEqual(t, *msgs, expected)

		ormtest.AssertNoError(t, vwParts.Set(ctx, []any{wheelset, doors}))
		expected = append(expected,
			signalMessage{instance: vw, action: "pre_remove", reverse: false, model: PartMeta, objects: []orm.Model{engine}},
			signalMessage{instance: vw, action: "post_remove", reverse: false, model: PartMeta, objects: []orm.Model{engine}},
		)
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_signals_when_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalCar(t, ctx, db, true, hook)

		c4, err := SportsCarObjects(db).Create(ctx, orm.KV{"name": "Bugatti", "price": 1000000})
		ormtest.AssertNoError(t, err)
		c4b, err := CarObjects(db).Get(ctx, orm.KV{"name": "Bugatti"})
		ormtest.AssertNoError(t, err)

		c4Parts, err := c4.DefaultParts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c4Parts.Set(ctx, []any{doors}))

		expected := []signalMessage{
			{instance: c4, action: "pre_add", reverse: false, model: PartMeta, objects: []orm.Model{doors}},
			{instance: c4, action: "post_add", reverse: false, model: PartMeta, objects: []orm.Model{doors}},
		}
		assertMessagesEqual(t, *msgs, expected)

		engineCars, err := engine.CarSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, engineCars.Add(ctx, c4))
		expected = append(expected,
			signalMessage{instance: engine, action: "pre_add", reverse: true, model: CarMeta, objects: []orm.Model{c4b}},
			signalMessage{instance: engine, action: "post_add", reverse: true, model: CarMeta, objects: []orm.Model{c4b}},
		)
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_with_self_add_friends", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalPerson(t, hook)

		aliceFriends, err := alice.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, aliceFriends.Set(ctx, []any{bob, chuck}))

		expected := []signalMessage{
			{instance: alice, action: "pre_add", reverse: false, model: PersonMeta, objects: []orm.Model{bob, chuck}},
			{instance: alice, action: "post_add", reverse: false, model: PersonMeta, objects: []orm.Model{bob, chuck}},
		}
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_with_self_add_fan", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalPerson(t, hook)

		aliceFans, err := alice.Fans(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, aliceFans.Set(ctx, []any{daisy}))

		expected := []signalMessage{
			{instance: alice, action: "pre_add", reverse: false, model: PersonMeta, objects: []orm.Model{daisy}},
			{instance: alice, action: "post_add", reverse: false, model: PersonMeta, objects: []orm.Model{daisy}},
		}
		assertMessagesEqual(t, *msgs, expected)
	})

	tc.RunCtx("ManyToManySignalsTest/test_m2m_relations_with_self_add_idols", func(t *testing.T, ctx context.Context, db *conn.DB) {
		msgs, hook := newRecorder(t)
		initSignalPerson(t, hook)

		chuckIdols, err := chuck.Idols(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, chuckIdols.Set(ctx, []any{alice, bob}))

		expected := []signalMessage{
			{instance: chuck, action: "pre_add", reverse: true, model: PersonMeta, objects: []orm.Model{alice, bob}},
			{instance: chuck, action: "post_add", reverse: true, model: PersonMeta, objects: []orm.Model{alice, bob}},
		}
		assertMessagesEqual(t, *msgs, expected)
	})
}
