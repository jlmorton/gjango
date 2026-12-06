package prefetch_related

import (
	"context"
	"fmt"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestUUIDPrefetchRelated(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("UUIDPrefetchRelated/test_prefetch_related_from_uuid_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		fifi, err := PetObjects(db).Create(ctx, orm.KV{"name": "Fifi"})
		ormtest.AssertNoError(t, err)
		ellen, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Ellen"})
		ormtest.AssertNoError(t, err)
		george, err := PersonObjects(db).Create(ctx, orm.KV{"name": "George"})
		ormtest.AssertNoError(t, err)
		pMgr, err := fifi.People(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, pMgr.Add(ctx, ellen, george))

		var pet *Pet
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			pet, err = PetObjects(db).PrefetchRelated("people").Get(ctx, orm.KV{"name": "Fifi"})
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			mgr, err := pet.People(db)
			if err != nil {
				return err
			}
			items, err := mgr.All().Fetch(ctx)
			if err != nil {
				return err
			}
			if len(items) != 2 {
				return fmt.Errorf("expected 2 people, got %d", len(items))
			}
			return nil
		})
	})

	tc.RunCtx("UUIDPrefetchRelated/test_prefetch_related_to_uuid_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bella, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bella"})
		ormtest.AssertNoError(t, err)
		socks, err := PetObjects(db).Create(ctx, orm.KV{"name": "Socks"})
		ormtest.AssertNoError(t, err)
		coffee, err := PetObjects(db).Create(ctx, orm.KV{"name": "Coffee"})
		ormtest.AssertNoError(t, err)
		petsMgr, err := bella.Pets(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, petsMgr.Add(ctx, socks, coffee))

		var person *Person
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			person, err = PersonObjects(db).PrefetchRelated("pets").Get(ctx, orm.KV{"name": "Bella"})
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			mgr, err := person.Pets(db)
			if err != nil {
				return err
			}
			items, err := mgr.All().Fetch(ctx)
			if err != nil {
				return err
			}
			if len(items) != 2 {
				return fmt.Errorf("expected 2 pets, got %d", len(items))
			}
			return nil
		})
	})

	tc.RunCtx("UUIDPrefetchRelated/test_prefetch_related_from_uuid_model_to_uuid_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		fleas := make([]any, 3)
		for i := range fleas {
			f, err := FleaObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
			fleas[i] = f
		}
		fifi, err := PetObjects(db).Create(ctx, orm.KV{"name": "Fifi"})
		ormtest.AssertNoError(t, err)
		bobo, err := PetObjects(db).Create(ctx, orm.KV{"name": "Bobo"})
		ormtest.AssertNoError(t, err)
		fh1, err := fifi.FleasHosted(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, fh1.Add(ctx, fleas...))
		fh2, err := bobo.FleasHosted(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, fh2.Add(ctx, fleas...))

		var pet *Pet
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			pet, err = PetObjects(db).PrefetchRelated("fleas_hosted").Get(ctx, orm.KV{"name": "Fifi"})
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			mgr, err := pet.FleasHosted(db)
			if err != nil {
				return err
			}
			items, err := mgr.All().Fetch(ctx)
			if err != nil {
				return err
			}
			if len(items) != 3 {
				return fmt.Errorf("expected 3 fleas, got %d", len(items))
			}
			return nil
		})

		var flea *Flea
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			flea, err = FleaObjects(db).PrefetchRelated("pets_visited").Get(ctx, orm.KV{"pk": fleas[0].(*Flea).PK()})
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			mgr, err := flea.PetsVisited(db)
			if err != nil {
				return err
			}
			items, err := mgr.All().Fetch(ctx)
			if err != nil {
				return err
			}
			if len(items) != 2 {
				return fmt.Errorf("expected 2 pets, got %d", len(items))
			}
			return nil
		})
	})

	tc.RunCtx("UUIDPrefetchRelated/test_prefetch_related_from_uuid_model_to_uuid_model_with_values_flat", func(t *testing.T, ctx context.Context, db *conn.DB) {
		pet, err := PetObjects(db).Create(ctx, orm.KV{"name": "Fifi"})
		ormtest.AssertNoError(t, err)
		ellen, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Ellen"})
		ormtest.AssertNoError(t, err)
		george, err := PersonObjects(db).Create(ctx, orm.KV{"name": "George"})
		ormtest.AssertNoError(t, err)
		pMgr, err := pet.People(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, pMgr.Add(ctx, ellen, george))

		vals, err := PetObjects(db).PrefetchRelated("fleas_hosted").ValuesListFlat(ctx, "id")
		ormtest.AssertNoError(t, err)
		if len(vals) != 1 || fmt.Sprint(vals[0]) != fmt.Sprint(pet.ID) {
			t.Fatalf("expected [%v], got %v", pet.ID, vals)
		}
	})
}

func TestUUIDPrefetchRelatedLookups(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	house, err := HouseObjects(db).Create(ctx, orm.KV{"name": "Redwood", "address": "Arcata"})
	ormtest.AssertNoError(t, err)
	room, err := RoomObjects(db).Create(ctx, orm.KV{"name": "Racoon", "house": house})
	ormtest.AssertNoError(t, err)
	fleas := make([]any, 3)
	for i := range fleas {
		f, err := FleaObjects(db).Create(ctx, orm.KV{"current_room": room})
		ormtest.AssertNoError(t, err)
		fleas[i] = f
	}
	pet, err := PetObjects(db).Create(ctx, orm.KV{"name": "Spooky"})
	ormtest.AssertNoError(t, err)
	pfh, err := pet.FleasHosted(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, pfh.Add(ctx, fleas...))
	person, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bob"})
	ormtest.AssertNoError(t, err)
	ph, err := person.Houses(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, ph.Add(ctx, house))
	pp, err := person.Pets(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, pp.Add(ctx, pet))
	pefh, err := person.FleasHosted(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, pefh.Add(ctx, fleas...))

	tc.RunCtx("UUIDPrefetchRelatedLookups/test_from_uuid_pk_lookup_uuid_pk_integer_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var spooky *Pet
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			var err error
			spooky, err = PetObjects(db).PrefetchRelated("fleas_hosted__current_room__house").Get(ctx, orm.KV{"name": "Spooky"})
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			fh, err := spooky.FleasHosted(db)
			if err != nil {
				return err
			}
			fls, err := fh.All().Fetch(ctx)
			if err != nil {
				return err
			}
			rm, err := fls[0].(*Flea).CurrentRoom(ctx, db)
			if err != nil {
				return err
			}
			if rm.Name != "Racoon" {
				return fmt.Errorf("expected Racoon, got %q", rm.Name)
			}
			return nil
		})
	})

	tc.RunCtx("UUIDPrefetchRelatedLookups/test_from_uuid_pk_lookup_integer_pk2_uuid_pk2", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var spooky *Pet
		ormtest.AssertNumQueriesCtx(t, ctx, db, 5, func(ctx context.Context) error {
			var err error
			spooky, err = PetObjects(db).PrefetchRelated("people__houses__rooms__fleas").Get(ctx, orm.KV{"name": "Spooky"})
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			pm, err := spooky.People(db)
			if err != nil {
				return err
			}
			ps, err := pm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			hm, err := ps[0].(*Person).Houses(db)
			if err != nil {
				return err
			}
			hs, err := hm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			rm, err := hs[0].(*House).Rooms(db)
			if err != nil {
				return err
			}
			rs, err := rm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			fm, err := rs[0].(*Room).Fleas(db)
			if err != nil {
				return err
			}
			fs, err := fm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			if len(fs) != 3 {
				return fmt.Errorf("expected 3 fleas, got %d", len(fs))
			}
			return nil
		})
	})

	tc.RunCtx("UUIDPrefetchRelatedLookups/test_from_integer_pk_lookup_uuid_pk_integer_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var racoon *Room
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			racoon, err = RoomObjects(db).PrefetchRelated("fleas__people_visited").Get(ctx, orm.KV{"name": "Racoon"})
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			fm, err := racoon.Fleas(db)
			if err != nil {
				return err
			}
			fs, err := fm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			pvm, err := fs[0].(*Flea).PeopleVisited(db)
			if err != nil {
				return err
			}
			pvs, err := pvm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			if pvs[0].(*Person).Name != "Bob" {
				return fmt.Errorf("expected Bob, got %q", pvs[0].(*Person).Name)
			}
			return nil
		})
	})

	tc.RunCtx("UUIDPrefetchRelatedLookups/test_from_integer_pk_lookup_integer_pk_uuid_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var redwood *House
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			redwood, err = HouseObjects(db).PrefetchRelated("rooms__fleas").Get(ctx, orm.KV{"name": "Redwood"})
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			rm, err := redwood.Rooms(db)
			if err != nil {
				return err
			}
			rs, err := rm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			fm, err := rs[0].(*Room).Fleas(db)
			if err != nil {
				return err
			}
			fs, err := fm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			if len(fs) != 3 {
				return fmt.Errorf("expected 3 fleas, got %d", len(fs))
			}
			return nil
		})
	})

	tc.RunCtx("UUIDPrefetchRelatedLookups/test_from_integer_pk_lookup_integer_pk_uuid_pk_uuid_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var redwood *House
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			var err error
			redwood, err = HouseObjects(db).PrefetchRelated("rooms__fleas__pets_visited").Get(ctx, orm.KV{"name": "Redwood"})
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			rm, err := redwood.Rooms(db)
			if err != nil {
				return err
			}
			rs, err := rm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			fm, err := rs[0].(*Room).Fleas(db)
			if err != nil {
				return err
			}
			fs, err := fm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			pvm, err := fs[0].(*Flea).PetsVisited(db)
			if err != nil {
				return err
			}
			pvs, err := pvm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			if pvs[0].(*Pet).Name != "Spooky" {
				return fmt.Errorf("expected Spooky, got %q", pvs[0].(*Pet).Name)
			}
			return nil
		})
	})
}
