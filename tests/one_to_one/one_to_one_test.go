package one_to_one

import (
	"context"
	"fmt"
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

func placeStr(p *Place) string {
	return fmt.Sprintf("<Place: %s the place>", p.Name)
}

func restaurantStr(ctx context.Context, db *conn.DB, r *Restaurant) string {
	p, err := r.Place(ctx, db)
	if err != nil || p == nil {
		return fmt.Sprintf("<Restaurant: pk=%v>", r.PK())
	}
	return fmt.Sprintf("<Restaurant: %s the restaurant>", p.Name)
}

func waiterStr(ctx context.Context, db *conn.DB, w *Waiter) string {
	r, err := w.Restaurant(ctx, db)
	if err != nil || r == nil {
		return fmt.Sprintf("<Waiter: %s>", w.Name)
	}
	return fmt.Sprintf("<Waiter: %s the waiter at %s the restaurant>", w.Name, func() string {
		p, err := r.Place(ctx, db)
		if err != nil || p == nil {
			return ""
		}
		return p.Name
	}())
}

// TestOneToOneTests ports Django's OneToOneTests (40 tests).
func TestOneToOneTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	p1, err := PlaceObjects(db).Create(ctx, orm.KV{"name": "Demon Dogs", "address": "944 W. Fullerton"})
	ormtest.AssertNoError(t, err)
	p2, err := PlaceObjects(db).Create(ctx, orm.KV{"name": "Ace Hardware", "address": "1013 N. Ashland"})
	ormtest.AssertNoError(t, err)
	r1, err := RestaurantObjects(db).Create(ctx, orm.KV{"place": p1, "serves_hot_dogs": true, "serves_pizza": false})
	ormtest.AssertNoError(t, err)
	b1, err := BarObjects(db).Create(ctx, orm.KV{"place": p1, "serves_cocktails": false})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("OneToOneTests/test_getter", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1Local, err := PlaceObjects(db).Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		p2Local, err := PlaceObjects(db).Get(ctx, orm.KV{"pk": p2.PK()})
		ormtest.AssertNoError(t, err)
		r1Local, err := RestaurantObjects(db).Get(ctx, orm.KV{"pk": r1.PK()})
		ormtest.AssertNoError(t, err)

		rPlace, err := r1Local.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if placeStr(rPlace) != "<Place: Demon Dogs the place>" {
			t.Fatalf("unexpected place str: %s", placeStr(rPlace))
		}
		pRest, err := p1Local.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if restaurantStr(ctx, db, pRest) != "<Restaurant: Demon Dogs the restaurant>" {
			t.Fatalf("unexpected restaurant str: %s", restaurantStr(ctx, db, pRest))
		}

		_, err = p2Local.Restaurant(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
		if !strings.Contains(err.Error(), "Place has no restaurant") {
			t.Fatalf("expected 'Place has no restaurant' in error, got %q", err.Error())
		}
	})

	tc.RunCtx("OneToOneTests/test_setter", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1Local, err := PlaceObjects(db).Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		p2Local, err := PlaceObjects(db).Get(ctx, orm.KV{"pk": p2.PK()})
		ormtest.AssertNoError(t, err)
		r1Local, err := RestaurantObjects(db).Get(ctx, orm.KV{"pk": r1.PK()})
		ormtest.AssertNoError(t, err)

		r1Local.SetPlace(p2Local)
		ormtest.AssertNoError(t, r1Local.Save(ctx, db))
		p2Rest, err := p2Local.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if restaurantStr(ctx, db, p2Rest) != "<Restaurant: Ace Hardware the restaurant>" {
			t.Fatalf("unexpected restaurant str: %s", restaurantStr(ctx, db, p2Rest))
		}
		r1Place, err := r1Local.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if placeStr(r1Place) != "<Place: Ace Hardware the place>" {
			t.Fatalf("unexpected place str: %s", placeStr(r1Place))
		}
		if p2Local.PK() != r1Local.PK() {
			t.Fatalf("expected p2.PK()==r1.PK(), got %v vs %v", p2Local.PK(), r1Local.PK())
		}

		// Set the place back again, using assignment in the reverse direction.
		p1Local.SetRestaurant(r1Local)
		p1Rest, err := p1Local.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if restaurantStr(ctx, db, p1Rest) != "<Restaurant: Demon Dogs the restaurant>" {
			t.Fatalf("unexpected restaurant str: %s", restaurantStr(ctx, db, p1Rest))
		}
		rFetched, err := RestaurantObjects(db).Get(ctx, orm.KV{"pk": p1Local.ID})
		ormtest.AssertNoError(t, err)
		rFetchedPlace, err := rFetched.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if placeStr(rFetchedPlace) != "<Place: Demon Dogs the place>" {
			t.Fatalf("unexpected place str: %s", placeStr(rFetchedPlace))
		}
	})

	tc.RunCtx("OneToOneTests/test_manager_all", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertQuerySetEqual(t, ctx, RestaurantObjects(db).All(), []any{r1})
		ormtest.AssertQuerySetEqual(t, ctx, PlaceObjects(db).OrderBy("name"), []any{p2, p1})
	})

	tc.RunCtx("OneToOneTests/test_manager_get", func(t *testing.T, ctx context.Context, db *conn.DB) {
		assertGetRestaurant := func(params orm.KV) {
			t.Helper()
			got, err := RestaurantObjects(db).Get(ctx, params)
			ormtest.AssertNoError(t, err)
			if restaurantStr(ctx, db, got) != "<Restaurant: Demon Dogs the restaurant>" {
				t.Fatalf("unexpected restaurant for %v: %s", params, restaurantStr(ctx, db, got))
			}
		}
		assertGetRestaurant(orm.KV{"place__id__exact": p1.PK()})
		assertGetRestaurant(orm.KV{"place__id": p1.PK()})
		assertGetRestaurant(orm.KV{"place__exact": p1.PK()})
		assertGetRestaurant(orm.KV{"place__exact": p1})
		assertGetRestaurant(orm.KV{"place": p1.PK()})
		assertGetRestaurant(orm.KV{"place": p1})
		assertGetRestaurant(orm.KV{"pk": p1.PK()})
		assertGetRestaurant(orm.KV{"place__pk__exact": p1.PK()})
		assertGetRestaurant(orm.KV{"place__pk": p1.PK()})
		assertGetRestaurant(orm.KV{"place__name__startswith": "Demon"})

		assertGetPlace := func(params orm.KV) {
			t.Helper()
			got, err := PlaceObjects(db).Get(ctx, params)
			ormtest.AssertNoError(t, err)
			if placeStr(got) != "<Place: Demon Dogs the place>" {
				t.Fatalf("unexpected place for %v: %s", params, placeStr(got))
			}
		}
		assertGetPlace(orm.KV{"restaurant__place__exact": p1.PK()})
		assertGetPlace(orm.KV{"restaurant__place__exact": p1})
		assertGetPlace(orm.KV{"restaurant__place__pk": p1.PK()})
		assertGetPlace(orm.KV{"restaurant__exact": p1.PK()})
		assertGetPlace(orm.KV{"restaurant__exact": r1})
		assertGetPlace(orm.KV{"restaurant__pk": p1.PK()})
		assertGetPlace(orm.KV{"restaurant": p1.PK()})
		assertGetPlace(orm.KV{"restaurant": r1})
		assertGetPlace(orm.KV{"id__exact": p1.PK()})
		assertGetPlace(orm.KV{"pk": p1.PK()})
	})

	tc.RunCtx("OneToOneTests/test_foreign_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r1Local, err := RestaurantObjects(db).Get(ctx, orm.KV{"pk": r1.PK()})
		ormtest.AssertNoError(t, err)
		waiters, err := r1Local.WaiterSet(db)
		ormtest.AssertNoError(t, err)
		wRaw, err := waiters.Create(ctx, orm.KV{"name": "Joe"})
		ormtest.AssertNoError(t, err)
		w := wRaw.(*Waiter)
		if waiterStr(ctx, db, w) != "<Waiter: Joe the waiter at Demon Dogs the restaurant>" {
			t.Fatalf("unexpected waiter str: %s", waiterStr(ctx, db, w))
		}

		assertFilterWaiters := func(params orm.KV) {
			t.Helper()
			ormtest.AssertQuerySetEqual(t, ctx, WaiterObjects(db).Filter(params), []any{w})
		}
		assertFilterWaiters(orm.KV{"restaurant__place__exact": p1.PK()})
		assertFilterWaiters(orm.KV{"restaurant__place__exact": p1})
		assertFilterWaiters(orm.KV{"restaurant__place__pk": p1.PK()})
		assertFilterWaiters(orm.KV{"restaurant__exact": r1Local.PK()})
		assertFilterWaiters(orm.KV{"restaurant__exact": r1Local})
		assertFilterWaiters(orm.KV{"restaurant__pk": r1Local.PK()})
		assertFilterWaiters(orm.KV{"restaurant": r1Local.PK()})
		assertFilterWaiters(orm.KV{"restaurant": r1Local})
		assertFilterWaiters(orm.KV{"id__exact": w.PK()})
		assertFilterWaiters(orm.KV{"pk": w.PK()})

		rFetched, err := RestaurantObjects(db).Get(ctx, orm.KV{"pk": r1Local.PK()})
		ormtest.AssertNoError(t, err)
		_, _, err = rFetched.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		cnt, err := WaiterObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected waiter count=0 after deleting restaurant, got %d", cnt)
		}
	})

	tc.RunCtx("OneToOneTests/test_multiple_o2o", func(t *testing.T, ctx context.Context, db *conn.DB) {
		o1 := NewManualPrimaryKey()
		o1.PrimaryKey = "abc123"
		o1.Name = "primary"
		ormtest.AssertNoError(t, o1.Save(ctx, db))

		o2 := NewRelatedModel()
		o2.SetLink(o1)
		o2.Name = "secondary"
		ormtest.AssertNoError(t, o2.Save(ctx, db))

		x1 := NewMultiModel()
		x1.SetLink1(p1)
		x1.SetLink2(o1)
		x1.Name = "x1"
		ormtest.AssertNoError(t, x1.Save(ctx, db))

		mmGot, err := o1.Multimodel(ctx, db)
		ormtest.AssertNoError(t, err)
		if mmGot.Name != "x1" {
			t.Fatalf("expected Multimodel x1, got %q", mmGot.Name)
		}

		mm := NewMultiModel()
		mm.SetLink1(p2)
		mm.SetLink2(o1)
		mm.Name = "x1"
		err = mm.Save(ctx, db)
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("OneToOneTests/test_unsaved_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		place := NewPlace()
		place.Name = "User"
		place.Address = "London"
		_, err := place.Restaurant(ctx, db)
		ormtest.AssertDoesNotExist(t, err)

		_, err = RestaurantObjects(db).Create(ctx, orm.KV{
			"place":           place,
			"serves_hot_dogs": true,
			"serves_pizza":    false,
		})
		assertFieldErrorContains(t, err, "save() prohibited to prevent data loss due to unsaved related object 'place'.")

		// place should not cache restaurant.
		_, err = place.Restaurant(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
	})

	tc.RunCtx("OneToOneTests/test_reverse_relationship_cache_cascade", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1Local, err := PlaceObjects(db).Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		bar, err := UndergroundBarObjects(db).Create(ctx, orm.KV{"place": p1Local, "serves_cocktails": false})
		ormtest.AssertNoError(t, err)

		_, err = p1Local.Undergroundbar(ctx, db)
		ormtest.AssertNoError(t, err)
		barPlace, err := bar.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		barPlace.Name = "foo"
		bar.SetPlace(nil)
		ormtest.AssertNoError(t, bar.Save(ctx, db))
		_, _, err = p1Local.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		pCnt, err := PlaceObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if pCnt != 1 {
			t.Fatalf("expected Place count=1, got %d", pCnt)
		}
		ubCnt, err := UndergroundBarObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if ubCnt != 1 {
			t.Fatalf("expected UndergroundBar count=1, got %d", ubCnt)
		}
	})

	tc.RunCtx("OneToOneTests/test_create_models_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		f := NewFavorites()
		f.Name = "Fred"
		ormtest.AssertNoError(t, f.Save(ctx, db))
		fRests, err := f.Restaurants(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, fRests.Set(ctx, []any{r1}))
		ormtest.AssertQuerySetEqual(t, ctx, fRests.All(), []any{r1})
	})

	tc.RunCtx("OneToOneTests/test_reverse_object_cache", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1Local, err := PlaceObjects(db).Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		gotR, err := p1Local.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotR, r1) {
			t.Fatalf("expected %v, got %v", r1, gotR)
		}
		gotB, err := p1Local.Bar(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotB, b1) {
			t.Fatalf("expected %v, got %v", b1, gotB)
		}
	})

	tc.RunCtx("OneToOneTests/test_assign_none_reverse_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Demon Dogs"})
		ormtest.AssertNoError(t, err)
		ugBar, err := UndergroundBarObjects(db).Create(ctx, orm.KV{"place": p, "serves_cocktails": false})
		ormtest.AssertNoError(t, err)
		p.SetUndergroundbar(nil)
		ugPlace, err := ugBar.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if ugPlace != nil {
			t.Fatalf("expected nil ugBar.Place, got %v", ugPlace)
		}
		ormtest.AssertNoError(t, ugBar.Save(ctx, db))
		ormtest.AssertNoError(t, ugBar.RefreshFromDB(ctx, db))
		ugPlace, err = ugBar.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if ugPlace != nil {
			t.Fatalf("expected nil ugBar.Place after refresh, got %v", ugPlace)
		}
	})

	tc.RunCtx("OneToOneTests/test_assign_none_null_reverse_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Demon Dogs"})
		ormtest.AssertNoError(t, err)
		p.SetUndergroundbar(nil)
	})

	tc.RunCtx("OneToOneTests/test_assign_none_to_null_cached_reverse_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Demon Dogs"})
		ormtest.AssertNoError(t, err)
		_, err = p.Undergroundbar(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
		p.SetUndergroundbar(nil)
	})

	tc.RunCtx("OneToOneTests/test_assign_o2o_id_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b, err := UndergroundBarObjects(db).Create(ctx, orm.KV{"place": p1})
		ormtest.AssertNoError(t, err)
		b.PlaceID = types.Some(p2.ID)
		ormtest.AssertNoError(t, b.Save(ctx, db))
		if !b.PlaceID.Valid || b.PlaceID.V != p2.ID {
			t.Fatalf("expected place_id=%d, got %v", p2.ID, b.PlaceID)
		}
		if _, cached := b.State().GetCachedField("place"); cached {
			t.Fatal("expected place cache to be cleared after save")
		}
		gotP, err := b.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotP, p2) {
			t.Fatalf("expected %v, got %v", p2, gotP)
		}
		if _, cached := b.State().GetCachedField("place"); !cached {
			t.Fatal("expected place to be cached after access")
		}
		b.PlaceID = types.Some(p2.ID)
		if _, cached := b.State().GetCachedField("place"); !cached {
			t.Fatal("expected place cache to remain on same value")
		}
	})

	tc.RunCtx("OneToOneTests/test_assign_o2o_id_none", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b, err := UndergroundBarObjects(db).Create(ctx, orm.KV{"place": p1})
		ormtest.AssertNoError(t, err)
		b.PlaceID = types.None[int64]()
		ormtest.AssertNoError(t, b.Save(ctx, db))
		if b.PlaceID.Valid {
			t.Fatalf("expected place_id to be None, got %v", b.PlaceID)
		}
		if _, cached := b.State().GetCachedField("place"); cached {
			t.Fatal("expected place cache to be cleared after save")
		}
		gotP, err := b.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if gotP != nil {
			t.Fatalf("expected nil place, got %v", gotP)
		}
		if _, cached := b.State().GetCachedField("place"); !cached {
			t.Fatal("expected place=nil to be cached after access")
		}
	})

	tc.RunCtx("OneToOneTests/test_related_object_cache", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Demon Dogs"})
		ormtest.AssertNoError(t, err)
		r, err := p.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)

		rAgain, err := p.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if rAgain != r {
			t.Fatal("expected exact same cached Restaurant pointer")
		}

		p.State().DeleteCachedField("restaurant")
		rNew, err := p.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if rNew == r {
			t.Fatal("expected new Restaurant pointer after deleting cache")
		}

		r2, err := RestaurantObjects(db).Get(ctx, orm.KV{"pk": r.PK()})
		ormtest.AssertNoError(t, err)
		p.SetRestaurant(r2)
		rGot, err := p.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if rGot != r2 {
			t.Fatal("expected p.Restaurant to return r2 immediately")
		}

		ugBar, err := UndergroundBarObjects(db).Create(ctx, orm.KV{"place": p, "serves_cocktails": false})
		ormtest.AssertNoError(t, err)
		ugBar.SetPlace(nil)
		ugPlace, err := ugBar.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if ugPlace != nil {
			t.Fatalf("expected nil place, got %v", ugPlace)
		}

		// Assigning None will not fail: Place.restaurant is null=False.
		p.SetRestaurant(nil)

		// Wrong type raises FieldError.
		_, err = RestaurantObjects(db).Create(ctx, orm.KV{"place": r})
		assertFieldErrorContains(t, err, `"Restaurant.place" must be a "Place" instance.`)

		pFresh, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Demon Dogs"})
		ormtest.AssertNoError(t, err)
		rCreated := NewRestaurant()
		rCreated.SetPlace(pFresh)
		gotPFresh, err := rCreated.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if gotPFresh != pFresh {
			t.Fatal("expected cached pFresh pointer")
		}

		pUnsaved := NewPlace()
		rUnsaved := NewRestaurant()
		rUnsaved.SetPlace(pUnsaved)
		gotPUnsaved, err := rUnsaved.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if gotPUnsaved != pUnsaved {
			t.Fatal("expected cached pUnsaved pointer")
		}

		pFresh2, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Demon Dogs"})
		ormtest.AssertNoError(t, err)
		rByID := NewRestaurant()
		rByID.PlaceID = pFresh2.ID
		gotPByID, err := rByID.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if gotPByID == pFresh2 {
			t.Fatal("expected distinct pointer when fetched by place_id")
		}
		if !orm.Equal(gotPByID, pFresh2) {
			t.Fatalf("expected %v == %v", gotPByID, pFresh2)
		}
	})

	tc.RunCtx("OneToOneTests/test_filter_one_to_one_relations", func(t *testing.T, ctx context.Context, db *conn.DB) {
		target, err := TargetObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, TargetObjects(db).Filter(orm.KV{"pointer": nil}), []any{target})
		ormtest.AssertQuerySetEqual(t, ctx, TargetObjects(db).Exclude(orm.KV{"pointer": nil}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, TargetObjects(db).Filter(orm.KV{"second_pointer": nil}), []any{target})
		ormtest.AssertQuerySetEqual(t, ctx, TargetObjects(db).Exclude(orm.KV{"second_pointer": nil}), []any{})
	})

	tc.RunCtx("OneToOneTests/test_o2o_primary_key_delete", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tgt, err := TargetObjects(db).Create(ctx, orm.KV{"name": "name"})
		ormtest.AssertNoError(t, err)
		_, err = PointerObjects(db).Create(ctx, orm.KV{"other": tgt})
		ormtest.AssertNoError(t, err)
		numDeleted, objs, err := PointerObjects(db).Filter(orm.KV{"other__name": "name"}).Delete(ctx)
		ormtest.AssertNoError(t, err)
		if numDeleted != 1 {
			t.Fatalf("expected numDeleted=1, got %d", numDeleted)
		}
		if objs["one_to_one.Pointer"] != 1 {
			t.Fatalf("expected one_to_one.Pointer=1, got %v", objs)
		}
	})

	tc.RunCtx("OneToOneTests/test_save_nullable_o2o_after_parent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		place := NewPlace()
		place.Name = "Rose tattoo"
		bar := NewUndergroundBar()
		bar.SetPlace(place)
		ormtest.AssertNoError(t, place.Save(ctx, db))
		ormtest.AssertNoError(t, bar.Save(ctx, db))
		ormtest.AssertNoError(t, bar.RefreshFromDB(ctx, db))
		gotPlace, err := bar.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotPlace, place) {
			t.Fatalf("expected %v, got %v", place, gotPlace)
		}
	})

	tc.RunCtx("OneToOneTests/test_reverse_object_does_not_exist_cache", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p := NewPlace()
		p.Name = "Zombie Cats"
		p.Address = "Not sure"
		ormtest.AssertNoError(t, p.Save(ctx, db))
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, err := p.Restaurant(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
		})
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, err := p.Restaurant(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
		})
	})

	tc.RunCtx("OneToOneTests/test_reverse_object_cached_when_related_is_accessed", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := RestaurantObjects(db).Get(ctx, orm.KV{"pk": r1.PK()})
		ormtest.AssertNoError(t, err)
		p, err := r.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			gotR, err := p.Restaurant(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(gotR, r) {
				t.Fatalf("expected %v, got %v", r, gotR)
			}
		})
	})

	tc.RunCtx("OneToOneTests/test_related_object_cached_when_reverse_is_accessed", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PlaceObjects(db).Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		r, err := p.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			gotP, err := r.Place(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(gotP, p) {
				t.Fatalf("expected %v, got %v", p, gotP)
			}
		})
	})

	tc.RunCtx("OneToOneTests/test_reverse_object_cached_when_related_is_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p := NewPlace()
		p.Name = "Zombie Cats"
		p.Address = "Not sure"
		ormtest.AssertNoError(t, p.Save(ctx, db))
		rLocal, err := RestaurantObjects(db).Get(ctx, orm.KV{"pk": r1.PK()})
		ormtest.AssertNoError(t, err)
		rLocal.SetPlace(p)
		ormtest.AssertNoError(t, rLocal.Save(ctx, db))
		ormtest.AssertNumQueries(t, db, 0, func() {
			gotR, err := p.Restaurant(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(gotR, rLocal) {
				t.Fatalf("expected %v, got %v", rLocal, gotR)
			}
		})
	})

	tc.RunCtx("OneToOneTests/test_reverse_object_cached_when_related_is_unset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1Local, err := PlaceObjects(db).Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		b := NewUndergroundBar()
		b.SetPlace(p1Local)
		b.ServesCocktails = true
		ormtest.AssertNoError(t, b.Save(ctx, db))
		ormtest.AssertNumQueries(t, db, 0, func() {
			gotB, err := p1Local.Undergroundbar(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(gotB, b) {
				t.Fatalf("expected %v, got %v", b, gotB)
			}
		})
		b.SetPlace(nil)
		ormtest.AssertNoError(t, b.Save(ctx, db))
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, err := p1Local.Undergroundbar(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
		})
	})

	tc.RunCtx("OneToOneTests/test_get_reverse_on_unsaved_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p := NewPlace()
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, err := p.Undergroundbar(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
		})

		_, err := UndergroundBarObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, err := p.Undergroundbar(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
		})

		if db.Features().IgnoresNullsInUniqueConstraints() {
			_, err := UndergroundBarObjects(db).Create(ctx, nil)
			ormtest.AssertNoError(t, err)
			ormtest.AssertNumQueries(t, db, 0, func() {
				_, err := p.Undergroundbar(ctx, db)
				ormtest.AssertDoesNotExist(t, err)
			})
		}
	})

	tc.RunCtx("OneToOneTests/test_set_reverse_on_unsaved_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p := NewPlace()
		b, err := UndergroundBarObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)

		p.SetUndergroundbar(b)
		ormtest.AssertNumQueries(t, db, 0, func() {
			err := b.Save(ctx, db)
			assertFieldErrorContains(t, err, "save() prohibited to prevent data loss due to unsaved related object 'place'.")
		})
	})

	tc.RunCtx("OneToOneTests/test_nullable_o2o_delete", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1Local, err := PlaceObjects(db).Get(ctx, orm.KV{"pk": p1.PK()})
		ormtest.AssertNoError(t, err)
		u, err := UndergroundBarObjects(db).Create(ctx, orm.KV{"place": p1Local})
		ormtest.AssertNoError(t, err)
		u.PlaceID = types.None[int64]()
		ormtest.AssertNoError(t, u.Save(ctx, db))
		_, _, err = p1Local.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		exists, err := UndergroundBarObjects(db).Filter(orm.KV{"pk": u.PK()}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !exists {
			t.Fatal("expected UndergroundBar to still exist")
		}
		uFetched, err := UndergroundBarObjects(db).Get(ctx, orm.KV{"pk": u.PK()})
		ormtest.AssertNoError(t, err)
		uPlace, err := uFetched.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if uPlace != nil {
			t.Fatalf("expected nil place, got %v", uPlace)
		}
	})

	tc.RunCtx("OneToOneTests/test_hidden_accessor", func(t *testing.T, ctx context.Context, db *conn.DB) {
		targetField, err := HiddenPointerMeta.GetField("target")
		ormtest.AssertNoError(t, err)
		o2o := targetField.(*orm.OneToOneField)
		if o2o.RemoteRel == nil || !o2o.RemoteRel.IsHidden() {
			t.Fatalf("expected hidden remote rel on HiddenPointer.target, got %v", o2o.RemoteRel)
		}
		if _, err := TargetMeta.GetAnyField(o2o.RemoteRel.AccessorName()); err == nil {
			t.Fatalf("expected hidden accessor %q not to resolve on TargetMeta", o2o.RemoteRel.AccessorName())
		}
	})

	tc.RunCtx("OneToOneTests/test_related_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		publicSchool, err := SchoolObjects(db).Create(ctx, orm.KV{"is_public": true})
		ormtest.AssertNoError(t, err)
		publicDirector, err := DirectorObjects(db).Create(ctx, orm.KV{"school": publicSchool, "is_temp": false})
		ormtest.AssertNoError(t, err)

		privateSchool, err := SchoolObjects(db).Create(ctx, orm.KV{"is_public": false})
		ormtest.AssertNoError(t, err)
		privateDirector, err := DirectorObjects(db).Create(ctx, orm.KV{"school": privateSchool, "is_temp": true})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(t, ctx, SchoolObjects(db).All(), []any{publicSchool})
		ormtest.AssertQuerySetEqual(t, ctx, DirectorObjects(db).All(), []any{publicDirector})

		gotPubSchool, err := publicDirector.School(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotPubSchool, publicSchool) {
			t.Fatalf("expected %v, got %v", publicSchool, gotPubSchool)
		}
		gotPubDir, err := publicSchool.Director(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotPubDir, publicDirector) {
			t.Fatalf("expected %v, got %v", publicDirector, gotPubDir)
		}

		// Base manager allows accessing private school and private director.
		gotPrivSchool, err := privateDirector.School(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotPrivSchool, privateSchool) {
			t.Fatalf("expected %v, got %v", privateSchool, gotPrivSchool)
		}
		gotPrivDir, err := privateSchool.Director(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotPrivDir, privateDirector) {
			t.Fatalf("expected %v, got %v", privateDirector, gotPrivDir)
		}

		func() {
			SchoolMeta.BaseManagerUsesDefault = true
			defer func() { SchoolMeta.BaseManagerUsesDefault = false }()
			pd, err := orm.NewBaseManager[*Director](db, DirectorMeta).Get(ctx, orm.KV{"pk": privateDirector.PK()})
			ormtest.AssertNoError(t, err)
			_, err = pd.School(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
		}()

		func() {
			DirectorMeta.BaseManagerUsesDefault = true
			defer func() { DirectorMeta.BaseManagerUsesDefault = false }()
			ps, err := orm.NewBaseManager[*School](db, SchoolMeta).Get(ctx, orm.KV{"pk": privateSchool.PK()})
			ormtest.AssertNoError(t, err)
			_, err = ps.Director(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
		}()
	})

	tc.RunCtx("OneToOneTests/test_create_reverse_o2o_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PlaceObjects(db).Create(ctx, orm.KV{"restaurant": r1})
		assertFieldErrorContains(t, err, "The following fields do not exist in this model: restaurant")
	})

	tc.RunCtx("OneToOneTests/test_get_or_create_reverse_o2o_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r2, err := RestaurantObjects(db).Create(ctx, orm.KV{"place": p2, "serves_hot_dogs": true, "serves_pizza": false})
		ormtest.AssertNoError(t, err)
		_, _, err = PlaceObjects(db).GetOrCreate(ctx, orm.KV{"name": "nonexistent"}, orm.WithDefaults(orm.KV{"restaurant": r2}))
		assertFieldErrorContains(t, err, "The following fields do not exist in this model: restaurant")
	})

	tc.RunCtx("OneToOneTests/test_update_or_create_reverse_o2o_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r2, err := RestaurantObjects(db).Create(ctx, orm.KV{"place": p2, "serves_hot_dogs": true, "serves_pizza": false})
		ormtest.AssertNoError(t, err)
		_, _, err = PlaceObjects(db).UpdateOrCreate(ctx, orm.KV{"name": "nonexistent"}, orm.WithDefaults(orm.KV{"restaurant": r2}))
		assertFieldErrorContains(t, err, "The following fields do not exist in this model: restaurant")
	})

	tc.RunCtx("OneToOneTests/test_hasattr_related_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := NewSchool().Director(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
		_, err = NewDirector().School(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
	})

	tc.RunCtx("OneToOneTests/test_update_one_to_one_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		pl1, err := PlaceObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)
		pl2, err := PlaceObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)
		rest1, err := RestaurantObjects(db).Create(ctx, orm.KV{"place": pl1})
		ormtest.AssertNoError(t, err)
		rest2, err := RestaurantObjects(db).Create(ctx, orm.KV{"place": pl2})
		ormtest.AssertNoError(t, err)
		w, err := WaiterObjects(db).Create(ctx, orm.KV{"restaurant": rest1})
		ormtest.AssertNoError(t, err)

		_, err = WaiterObjects(db).All().Update(ctx, orm.KV{"restaurant": rest2})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, w.RefreshFromDB(ctx, db))
		gotRest, err := w.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotRest, rest2) {
			t.Fatalf("expected %v, got %v", rest2, gotRest)
		}
	})

	tc.RunCtx("OneToOneTests/test_rel_pk_subquery", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := RestaurantObjects(db).First(ctx)
		ormtest.AssertNoError(t, err)
		q1 := RestaurantObjects(db).Filter(orm.KV{"place_id": r.PK()})
		q2 := RestaurantObjects(db).Filter(orm.KV{"place_id__in": q1})
		ormtest.AssertQuerySetEqual(t, ctx, q2, []any{r})

		rPlace, err := r.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		q2b := RestaurantObjects(db).Filter(orm.KV{"pk__in": RestaurantObjects(db).Filter(orm.KV{"place__id": rPlace.PK()})})
		ormtest.AssertQuerySetEqual(t, ctx, q2b, []any{r})

		q3 := RestaurantObjects(db).Filter(orm.KV{"place__in": PlaceObjects(db).All()})
		ormtest.AssertQuerySetEqual(t, ctx, q3, []any{r})

		q4 := RestaurantObjects(db).Filter(orm.KV{"place__in": PlaceObjects(db).Filter(orm.KV{"id": r.PK()})})
		ormtest.AssertQuerySetEqual(t, ctx, q4, []any{r})
	})

	tc.RunCtx("OneToOneTests/test_rel_pk_exact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := RestaurantObjects(db).First(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := RestaurantObjects(db).Filter(orm.KV{"pk__exact": r}).First(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(r, r2) {
			t.Fatalf("expected %v == %v", r, r2)
		}
	})

	tc.RunCtx("OneToOneTests/test_primary_key_to_field_filter", func(t *testing.T, ctx context.Context, db *conn.DB) {
		target, err := TargetObjects(db).Create(ctx, orm.KV{"name": "foo"})
		ormtest.AssertNoError(t, err)
		pointer, err := ToFieldPointerObjects(db).Create(ctx, orm.KV{"target": target})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ToFieldPointerObjects(db).Filter(orm.KV{"target": target}), []any{pointer})
		ormtest.AssertQuerySetEqual(t, ctx, ToFieldPointerObjects(db).Filter(orm.KV{"pk__exact": pointer}), []any{pointer})
	})

	tc.RunCtx("OneToOneTests/test_cached_relation_invalidated_on_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bLocal, err := BarObjects(db).Get(ctx, orm.KV{"pk": b1.PK()})
		ormtest.AssertNoError(t, err)
		gotP1, err := bLocal.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotP1, p1) {
			t.Fatalf("expected %v, got %v", p1, gotP1)
		}
		bLocal.PlaceID = p2.ID
		ormtest.AssertNoError(t, bLocal.Save(ctx, db))
		gotP2, err := bLocal.Place(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotP2, p2) {
			t.Fatalf("expected %v, got %v", p2, gotP2)
		}
	})

	tc.RunCtx("OneToOneTests/test_get_prefetch_queryset_warning", func(t *testing.T, ctx context.Context, db *conn.DB) {
		places, err := PlaceObjects(db).All().FetchModels(ctx)
		ormtest.AssertNoError(t, err)
		barRelAny, err := PlaceMeta.GetAnyField("bar")
		ormtest.AssertNoError(t, err)
		barRel := barRelAny.(*orm.OneToOneRel)
		res, err := barRel.GetPrefetchQueryset(db, places)
		ormtest.AssertNoError(t, err)
		if res.QuerySet == nil {
			t.Fatal("expected non-nil prefetch QuerySet")
		}
	})

	tc.RunCtx("OneToOneTests/test_get_prefetch_querysets_invalid_querysets_length", func(t *testing.T, ctx context.Context, db *conn.DB) {
		places, err := PlaceObjects(db).All().FetchModels(ctx)
		ormtest.AssertNoError(t, err)
		barRelAny, err := PlaceMeta.GetAnyField("bar")
		ormtest.AssertNoError(t, err)
		barRel := barRelAny.(*orm.OneToOneRel)
		_, err = barRel.GetPrefetchQuerysets(db, places, BarObjects(db).All(), BarObjects(db).All())
		assertFieldErrorContains(t, err, "querysets argument of get_prefetch_querysets() should have a length of 1.")
	})
}
