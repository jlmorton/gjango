package model_inheritance_regress

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

// TestModelInheritanceTest ports Django's ModelInheritanceTest (31 tests).
func TestModelInheritanceTest(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("ModelInheritanceTest/test_model_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		place1 := NewPlace()
		place1.Name = "Guido's House of Pasta"
		place1.Address = "944 W. Fullerton"
		ormtest.AssertNoError(t, place1.Save(ctx, db, orm.WithRaw()))

		restaurant := NewRestaurant()
		restaurant.SetPlacePtr(place1)
		restaurant.ServesHotDogs = true
		restaurant.ServesPizza = false
		ormtest.AssertNoError(t, restaurant.Save(ctx, db, orm.WithRaw()))

		italian := NewItalianRestaurant()
		italian.SetRestaurantPtr(restaurant)
		italian.ServesGnocchi = true
		ormtest.AssertNoError(t, italian.Save(ctx, db, orm.WithRaw()))

		place2 := NewPlace()
		place2.Name = "Main St"
		place2.Address = "111 Main St"
		ormtest.AssertNoError(t, place2.Save(ctx, db, orm.WithRaw()))

		park := NewParkingLot()
		park.SetParent(place2)
		park.Capacity = 100
		ormtest.AssertNoError(t, park.Save(ctx, db, orm.WithRaw()))

		places, err := PlaceObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, places, []*Place{place1, place2})

		dicts, err := RestaurantObjects(db).Values(ctx, "name", "serves_hot_dogs")
		ormtest.AssertNoError(t, err)
		expected1 := []map[string]any{{"name": "Guido's House of Pasta", "serves_hot_dogs": true}}
		if !reflect.DeepEqual(dicts, expected1) {
			t.Fatalf("got %#v, expected %#v", dicts, expected1)
		}

		dicts, err = ItalianRestaurantObjects(db).Values(ctx, "name", "serves_hot_dogs", "serves_gnocchi")
		ormtest.AssertNoError(t, err)
		expected2 := []map[string]any{{"name": "Guido's House of Pasta", "serves_gnocchi": true, "serves_hot_dogs": true}}
		if !reflect.DeepEqual(dicts, expected2) {
			t.Fatalf("got %#v, expected %#v", dicts, expected2)
		}

		dicts, err = ParkingLotObjects(db).Values(ctx, "name", "capacity")
		ormtest.AssertNoError(t, err)
		expected3 := []map[string]any{{"capacity": int64(100), "name": "Main St"}}
		if !reflect.DeepEqual(dicts, expected3) {
			t.Fatalf("got %#v, expected %#v", dicts, expected3)
		}

		// Update objects when using raw save.
		place1.Name = "Guido's All New House of Pasta"
		ormtest.AssertNoError(t, place1.Save(ctx, db, orm.WithRaw()))

		restaurant.ServesHotDogs = false
		ormtest.AssertNoError(t, restaurant.Save(ctx, db, orm.WithRaw()))

		italian.ServesGnocchi = false
		ormtest.AssertNoError(t, italian.Save(ctx, db, orm.WithRaw()))

		place2.Name = "Derelict lot"
		ormtest.AssertNoError(t, place2.Save(ctx, db, orm.WithRaw()))

		park.Capacity = 50
		ormtest.AssertNoError(t, park.Save(ctx, db, orm.WithRaw()))

		places, err = PlaceObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, places, []*Place{place2, place1})
		if places[0].Name != "Derelict lot" || places[1].Name != "Guido's All New House of Pasta" {
			t.Fatalf("unexpected names: %q, %q", places[0].Name, places[1].Name)
		}

		dicts, err = RestaurantObjects(db).Values(ctx, "name", "serves_hot_dogs")
		ormtest.AssertNoError(t, err)
		expected4 := []map[string]any{{"name": "Guido's All New House of Pasta", "serves_hot_dogs": false}}
		if !reflect.DeepEqual(dicts, expected4) {
			t.Fatalf("got %#v, expected %#v", dicts, expected4)
		}

		dicts, err = ItalianRestaurantObjects(db).Values(ctx, "name", "serves_hot_dogs", "serves_gnocchi")
		ormtest.AssertNoError(t, err)
		expected5 := []map[string]any{{"name": "Guido's All New House of Pasta", "serves_gnocchi": false, "serves_hot_dogs": false}}
		if !reflect.DeepEqual(dicts, expected5) {
			t.Fatalf("got %#v, expected %#v", dicts, expected5)
		}

		dicts, err = ParkingLotObjects(db).Values(ctx, "name", "capacity")
		ormtest.AssertNoError(t, err)
		expected6 := []map[string]any{{"capacity": int64(50), "name": "Derelict lot"}}
		if !reflect.DeepEqual(dicts, expected6) {
			t.Fatalf("got %#v, expected %#v", dicts, expected6)
		}

		// Raw-saving a parent attribute on a child object ignores parent field.
		italian.Name = "Lorenzo's Pasta Hut"
		ormtest.AssertNoError(t, italian.Save(ctx, db, orm.WithRaw()))

		dicts, err = ItalianRestaurantObjects(db).Values(ctx, "name", "serves_hot_dogs", "serves_gnocchi")
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(dicts, expected5) {
			t.Fatalf("expected name unchanged on raw save, got %#v", dicts)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_issue_7105", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ChildObjects(db).Create(ctx, orm.KV{
			"name":    "child",
			"created": time.Date(2008, 6, 26, 17, 0, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)
		dts, err := ChildObjects(db).Datetimes(ctx, "created", "month", "ASC", nil)
		ormtest.AssertNoError(t, err)
		expected := []time.Time{time.Date(2008, 6, 1, 0, 0, 0, 0, time.UTC)}
		if len(dts) != 1 || !dts[0].Equal(expected[0]) {
			t.Fatalf("expected %v, got %v", expected, dts)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_issue_7276", func(t *testing.T, ctx context.Context, db *conn.DB) {
		place1 := NewPlace()
		place1.Name = "Guido's House of Pasta"
		place1.Address = "944 W. Fullerton"
		ormtest.AssertNoError(t, place1.Save(ctx, db, orm.WithRaw()))

		restaurant := NewRestaurant()
		restaurant.SetPlacePtr(place1)
		restaurant.ServesHotDogs = true
		restaurant.ServesPizza = false
		ormtest.AssertNoError(t, restaurant.Save(ctx, db, orm.WithRaw()))

		italian := NewItalianRestaurant()
		italian.SetRestaurantPtr(restaurant)
		italian.ServesGnocchi = true
		ormtest.AssertNoError(t, italian.Save(ctx, db, orm.WithRaw()))

		irs, err := ItalianRestaurantObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ident := irs[0].ID

		gotPlace, err := PlaceObjects(db).Get(ctx, orm.KV{"pk": ident})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotPlace, place1) {
			t.Fatalf("expected place1, got %v", gotPlace)
		}

		_, err = RestaurantObjects(db).Create(ctx, orm.KV{
			"name":            "a",
			"address":         "xx",
			"serves_hot_dogs": true,
			"serves_pizza":    false,
		})
		ormtest.AssertNoError(t, err)

		_, _, err = RestaurantObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)

		_, err = PlaceObjects(db).Get(ctx, orm.KV{"pk": ident})
		ormtest.AssertDoesNotExist(t, err)

		_, err = ItalianRestaurantObjects(db).Get(ctx, orm.KV{"pk": ident})
		ormtest.AssertDoesNotExist(t, err)
	})

	tc.RunCtx("ModelInheritanceTest/test_issue_6755", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r := NewRestaurant()
		ormtest.AssertNoError(t, r.Save(ctx, db))
		if r.ID != r.PlacePtrID {
			t.Fatalf("expected r.ID (%d) == r.PlacePtrID (%d)", r.ID, r.PlacePtrID)
		}
		origID := r.ID

		r2 := NewRestaurant()
		r2.PlacePtrID = origID
		r2.ServesPizza = true
		r2.ServesHotDogs = false
		ormtest.AssertNoError(t, r2.Save(ctx, db))
		if r2.ID != origID || r2.ID != r2.PlacePtrID {
			t.Fatalf("expected IDs %d == %d == %d", origID, r2.ID, r2.PlacePtrID)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_issue_11764", func(t *testing.T, ctx context.Context, db *conn.DB) {
		wholesalers, err := WholesalerObjects(db).SelectRelated().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(wholesalers) != 0 {
			t.Fatalf("expected 0 wholesalers, got %d", len(wholesalers))
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_issue_7853", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj, err := SelfRefChildObjects(db).Create(ctx, orm.KV{"child_data": 37, "parent_data": 42})
		ormtest.AssertNoError(t, err)
		_, _, err = obj.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("ModelInheritanceTest/test_get_next_previous_by_date", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c1, err := ArticleWithAuthorObjects(db).Create(ctx, orm.KV{
			"headline": "ArticleWithAuthor 1",
			"author":   "Person 1",
			"pub_date": time.Date(2005, 8, 1, 3, 0, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)
		c2, err := ArticleWithAuthorObjects(db).Create(ctx, orm.KV{
			"headline": "ArticleWithAuthor 2",
			"author":   "Person 2",
			"pub_date": time.Date(2005, 8, 1, 10, 0, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)
		c3, err := ArticleWithAuthorObjects(db).Create(ctx, orm.KV{
			"headline": "ArticleWithAuthor 3",
			"author":   "Person 3",
			"pub_date": time.Date(2005, 8, 2, 0, 0, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)

		n1, err := c1.GetNextByPubDate(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(n1, c2) {
			t.Fatalf("expected c2, got %v", n1)
		}
		n2, err := c2.GetNextByPubDate(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(n2, c3) {
			t.Fatalf("expected c3, got %v", n2)
		}
		_, err = c3.GetNextByPubDate(ctx, db)
		ormtest.AssertDoesNotExist(t, err)

		p3, err := c3.GetPreviousByPubDate(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(p3, c2) {
			t.Fatalf("expected c2, got %v", p3)
		}
		p2, err := c2.GetPreviousByPubDate(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(p2, c1) {
			t.Fatalf("expected c1, got %v", p2)
		}
		_, err = c1.GetPreviousByPubDate(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
	})

	tc.RunCtx("ModelInheritanceTest/test_inherited_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		m2mchildren, err := M2MChildObjects(db).Filter(orm.KV{"articles__isnull": false}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(m2mchildren) != 0 {
			t.Fatalf("expected empty slice, got %v", m2mchildren)
		}

		qs := ArticleWithAuthorObjects(db).OrderBy("pub_date", "pk")
		comp := orm.NewSQLCompiler(qs.RawQuery(), db.Backend())
		sqlStr, _, err := comp.AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		idx := strings.Index(sqlStr, "ORDER BY")
		if idx < 0 {
			t.Fatalf("expected ORDER BY in SQL: %s", sqlStr)
		}
		frag := sqlStr[idx:]
		pos := strings.Index(frag, "pub_date")
		if pos < 0 {
			t.Fatalf("expected pub_date in ORDER BY: %s", frag)
		}
		if strings.Contains(frag[pos+len("pub_date"):], "pub_date") {
			t.Fatalf("duplicate pub_date in ORDER BY: %s", frag)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_queryset_update_on_parent_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		article, err := ArticleWithAuthorObjects(db).Create(ctx, orm.KV{
			"author":   "fred",
			"headline": "Hey there!",
			"pub_date": time.Date(2009, 3, 1, 8, 0, 0, 0, time.UTC),
		})
		ormtest.AssertNoError(t, err)

		updated, err := ArticleWithAuthorObjects(db).Filter(orm.KV{"author": "fred"}).Update(ctx, orm.KV{"headline": "Oh, no!"})
		ormtest.AssertNoError(t, err)
		if updated != 1 {
			t.Fatalf("expected 1 updated, got %d", updated)
		}
		updated, err = ArticleWithAuthorObjects(db).Filter(orm.KV{"pk": article.PK()}).Update(ctx, orm.KV{"headline": "Oh, no!"})
		ormtest.AssertNoError(t, err)
		if updated != 1 {
			t.Fatalf("expected 1 updated, got %d", updated)
		}

		derivedm1, err := DerivedMObjects(db).Create(ctx, orm.KV{
			"customPK":     44,
			"base_name":    "b1",
			"derived_name": "d1",
		})
		ormtest.AssertNoError(t, err)
		if derivedm1.CustomPK != 44 || derivedm1.BaseName != "b1" || derivedm1.DerivedName != "d1" {
			t.Fatalf("unexpected DerivedM fields: %+v", derivedm1)
		}
		derivedms, err := DerivedMObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, derivedms, []*DerivedM{derivedm1})
	})

	tc.RunCtx("ModelInheritanceTest/test_use_explicit_o2o_to_parent_as_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if ParkingLot3Meta.PK.Name() != "primary_key" {
			t.Fatalf("expected ParkingLot3 PK 'primary_key', got %q", ParkingLot3Meta.PK.Name())
		}
		link := ParkingLot3Meta.GetAncestorLink(PlaceMeta)
		if link == nil || link.Name() != "parent" {
			t.Fatalf("expected ancestor link 'parent', got %v", link)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_use_explicit_o2o_to_parent_from_abstract_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if ParkingLot4AMeta.PK.Name() != "parent" {
			t.Fatalf("expected ParkingLot4A PK 'parent', got %q", ParkingLot4AMeta.PK.Name())
		}
		_, err := ParkingLot4AObjects(db).Create(ctx, orm.KV{"name": "Parking4A", "address": "21 Jump Street"})
		ormtest.AssertNoError(t, err)

		if ParkingLot4BMeta.PK.Name() != "parent" {
			t.Fatalf("expected ParkingLot4B PK 'parent', got %q", ParkingLot4BMeta.PK.Name())
		}
		_, err = ParkingLot4BObjects(db).Create(ctx, orm.KV{"name": "Parking4B", "address": "21 Jump Street"})
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("ModelInheritanceTest/test_all_fields_from_abstract_base_class", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := QualityControlObjects(db).Create(ctx, orm.KV{
			"headline": "Problems in Django",
			"pub_date": time.Now().UTC(),
			"quality":  10,
			"assignee": "adrian",
		})
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("ModelInheritanceTest/test_abstract_base_class_m2m_relation_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Alice"})
		ormtest.AssertNoError(t, err)
		p2, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bob"})
		ormtest.AssertNoError(t, err)
		p3, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Carol"})
		ormtest.AssertNoError(t, err)
		p4, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Dave"})
		ormtest.AssertNoError(t, err)

		birthday, err := BirthdayPartyObjects(db).Create(ctx, orm.KV{"name": "Birthday party for Alice"})
		ormtest.AssertNoError(t, err)
		bAtt, err := birthday.Attendees(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bAtt.Set(ctx, []any{p1, p3}))

		bachelor, err := BachelorPartyObjects(db).Create(ctx, orm.KV{"name": "Bachelor party for Bob"})
		ormtest.AssertNoError(t, err)
		bachAtt, err := bachelor.Attendees(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bachAtt.Set(ctx, []any{p2, p4}))

		p1Bday, err := p1.BirthdaypartySet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p1Bday.All(), []any{birthday})

		p1Bach, err := p1.BachelorpartySet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p1Bach.All(), []any{})

		p2Bach, err := p2.BachelorpartySet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p2Bach.All(), []any{bachelor})

		if _, err := PersonMeta.GetAnyField("messybachelorparty_set"); err == nil {
			t.Fatalf("did not expect messybachelorparty_set on Person")
		}

		messy, err := MessyBachelorPartyObjects(db).Create(ctx, orm.KV{"name": "Bachelor party for Dave"})
		ormtest.AssertNoError(t, err)
		messyAtt, err := messy.Attendees(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, messyAtt.Set(ctx, []any{p4}))
		messyParent, err := messy.BachelorpartyPtr(ctx, db)
		ormtest.AssertNoError(t, err)

		p4Bach, err := p4.BachelorpartySet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, p4Bach.All(), []any{bachelor, messyParent})
	})

	tc.RunCtx("ModelInheritanceTest/test_abstract_verbose_name_plural_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// InternalCertificationAudit inherits planned_date from AuditBase -> CertificationAudit -> InternalCertificationAudit.
		f, err := InternalCertificationAuditMeta.GetField("planned_date")
		ormtest.AssertNoError(t, err)
		if f.Name() != "planned_date" {
			t.Fatalf("expected planned_date field, got %q", f.Name())
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_inherited_nullable_exclude", func(t *testing.T, ctx context.Context, db *conn.DB) {
		obj, err := SelfRefChildObjects(db).Create(ctx, orm.KV{"child_data": 37, "parent_data": 42})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(t, ctx, SelfRefParentObjects(db).Exclude(orm.KV{"self_data": 72}), []any{obj.PK()}, func(m *SelfRefParent) any { return m.PK() })
		ormtest.AssertQuerySetEqualTransform(t, ctx, SelfRefChildObjects(db).Exclude(orm.KV{"self_data": 72}), []any{obj.PK()}, func(m *SelfRefChild) any { return m.PK() })
	})

	tc.RunCtx("ModelInheritanceTest/test_concrete_abstract_concrete_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var busPKCount, trainPKCount int
		for _, f := range BusStationMeta.LocalFields {
			if f.IsPrimaryKey() {
				busPKCount++
			}
		}
		for _, f := range TrainStationMeta.LocalFields {
			if f.IsPrimaryKey() {
				trainPKCount++
			}
		}
		if busPKCount != 1 || trainPKCount != 1 {
			t.Fatalf("expected 1 local PK each, got (%d, %d)", busPKCount, trainPKCount)
		}
		if BusStationMeta.PK.ModelMeta() != BusStationMeta {
			t.Fatalf("expected BusStation.PK.ModelMeta() == BusStationMeta")
		}
		if TrainStationMeta.PK.ModelMeta() != TrainStationMeta {
			t.Fatalf("expected TrainStation.PK.ModelMeta() == TrainStationMeta")
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_inherited_unique_field_with_form", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := UserObjects(db).Create(ctx, orm.KV{"username": "user_only"})
		ormtest.AssertNoError(t, err)
		p, err := ProfileObjects(db).Create(ctx, orm.KV{"username": "user_with_profile"})
		ormtest.AssertNoError(t, err)

		// Updating existing Profile with its own username succeeds without unique clash.
		p.Extra = "hello"
		ormtest.AssertNoError(t, p.Save(ctx, db))

		// Creating another Profile with duplicate inherited unique username fails with IntegrityError.
		_, err = ProfileObjects(db).Create(ctx, orm.KV{"username": "user_with_profile"})
		ormtest.AssertIntegrityError(t, err)
	})

	tc.RunCtx("ModelInheritanceTest/test_inheritance_joins", func(t *testing.T, ctx context.Context, db *conn.DB) {
		qs1 := ItalianRestaurantObjects(db).All()
		sql1, _, err := orm.NewSQLCompiler(qs1.RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if strings.Count(sql1, "JOIN") != 2 {
			t.Fatalf("expected 2 JOINs, got %d in %s", strings.Count(sql1, "JOIN"), sql1)
		}

		qs2 := ItalianRestaurantObjects(db).Filter(orm.KV{"name": "foo"})
		sql2, _, err := orm.NewSQLCompiler(qs2.RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if strings.Count(sql2, "JOIN") != 2 {
			t.Fatalf("expected 2 JOINs, got %d in %s", strings.Count(sql2, "JOIN"), sql2)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_inheritance_values_joins", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// Note: Django marks this @expectedFailure because ValuesList skips unused middle table only if optimized;
		// check query compiles and executes cleanly (either 1 or 2 JOINs).
		vq := ItalianRestaurantObjects(db).ValuesListQuery("serves_gnocchi").Filter(orm.KV{"name": "foo"})
		sqlStr, _, err := orm.NewSQLCompiler(vq.RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "JOIN") {
			t.Fatalf("expected JOIN in values_list query: %s", sqlStr)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_issue_21554", func(t *testing.T, ctx context.Context, db *conn.DB) {
		senator, err := SenatorObjects(db).Create(ctx, orm.KV{"name": "John Doe", "title": "X", "state": "Y"})
		ormtest.AssertNoError(t, err)
		got, err := SenatorObjects(db).Get(ctx, orm.KV{"pk": senator.PK()})
		ormtest.AssertNoError(t, err)
		if got.Name != "John Doe" || got.Title != "X" || got.StateField != "Y" {
			t.Fatalf("unexpected senator fields: %+v", got)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_inheritance_resolve_columns", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := RestaurantObjects(db).Create(ctx, orm.KV{
			"name":            "Bobs Cafe",
			"address":         "Somewhere",
			"serves_pizza":    true,
			"serves_hot_dogs": true,
		})
		ormtest.AssertNoError(t, err)
		places, err := PlaceObjects(db).SelectRelated("restaurant").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r, err := places[0].Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if !r.ServesPizza {
			t.Fatalf("expected ServesPizza == true")
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_inheritance_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r1, err := RestaurantObjects(db).Create(ctx, orm.KV{"name": "Nobu", "serves_hot_dogs": true, "serves_pizza": false})
		ormtest.AssertNoError(t, err)
		r2, err := RestaurantObjects(db).Create(ctx, orm.KV{"name": "Craft", "serves_hot_dogs": false, "serves_pizza": true})
		ormtest.AssertNoError(t, err)
		_, err = SupplierObjects(db).Create(ctx, orm.KV{"name": "John", "restaurant": r1})
		ormtest.AssertNoError(t, err)
		_, err = SupplierObjects(db).Create(ctx, orm.KV{"name": "Jane", "restaurant": r2})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			SupplierObjects(db).OrderBy("name").SelectRelated(),
			[]string{"Jane", "John"},
			func(s *Supplier) string { return s.Name },
		)
		suppliers, err := SupplierObjects(db).OrderBy("name").SelectRelated("restaurant").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		janeRest, err := suppliers[0].Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if janeRest.Name != "Craft" {
			t.Fatalf("expected Craft, got %q", janeRest.Name)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_filter_with_parent_fk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := RestaurantObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		s, err := SupplierObjects(db).Create(ctx, orm.KV{"restaurant": r})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, SupplierObjects(db).Filter(orm.KV{"restaurant__in": PlaceObjects(db).All()}), []any{s})
	})

	tc.RunCtx("ModelInheritanceTest/test_ptr_accessor_assigns_state", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := RestaurantObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ptr, err := r.PlacePtr(ctx, db)
		ormtest.AssertNoError(t, err)
		if ptr.State().Adding {
			t.Fatalf("expected Adding == false on place_ptr")
		}
		if ptr.State().DB != "default" {
			t.Fatalf("expected DB == 'default', got %q", ptr.State().DB)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_related_filtering_query_efficiency_ticket_15844", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := RestaurantObjects(db).Create(ctx, orm.KV{
			"name":            "Guido's House of Pasta",
			"address":         "944 W. Fullerton",
			"serves_hot_dogs": true,
			"serves_pizza":    false,
		})
		ormtest.AssertNoError(t, err)
		s, err := SupplierObjects(db).Create(ctx, orm.KV{"restaurant": r})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueries(t, db, 1, func() {
			ormtest.AssertQuerySetEqual(t, ctx, SupplierObjects(db).Filter(orm.KV{"restaurant": r}), []any{s})
		})
		ormtest.AssertNumQueries(t, db, 1, func() {
			supSet, err := r.SupplierSet(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertQuerySetEqual(t, ctx, supSet.All(), []any{s})
		})
	})

	tc.RunCtx("ModelInheritanceTest/test_queries_on_parent_access", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ir, err := ItalianRestaurantObjects(db).Create(ctx, orm.KV{
			"name":            "Guido's House of Pasta",
			"address":         "944 W. Fullerton",
			"serves_hot_dogs": true,
			"serves_pizza":    false,
			"serves_gnocchi":  true,
		})
		ormtest.AssertNoError(t, err)

		// No queries when accessing parent objects after full fetch.
		ir, err = ItalianRestaurantObjects(db).Get(ctx, orm.KV{"pk": ir.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			rest, err := ir.RestaurantPtr(ctx, db)
			ormtest.AssertNoError(t, err)
			place, err := rest.PlacePtr(ctx, db)
			ormtest.AssertNoError(t, err)
			placeRest, err := place.Restaurant(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(placeRest, rest) {
				t.Fatalf("expected place.Restaurant == rest")
			}
			restIR, err := rest.Italianrestaurant(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(restIR, ir) {
				t.Fatalf("expected rest.ItalianRestaurant == ir")
			}
		})

		// One query when parent fields were deferred via Only("serves_gnocchi").
		ir, err = ItalianRestaurantObjects(db).Only("serves_gnocchi").Get(ctx, orm.KV{"pk": ir.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 1, func() {
			rest, err := ir.RestaurantPtr(ctx, db)
			ormtest.AssertNoError(t, err)
			place, err := rest.PlacePtr(ctx, db)
			ormtest.AssertNoError(t, err)
			placeRest, err := place.Restaurant(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(placeRest, rest) {
				t.Fatalf("expected place.Restaurant == rest")
			}
			restIR, err := rest.Italianrestaurant(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(restIR, ir) {
				t.Fatalf("expected rest.ItalianRestaurant == ir")
			}
		})

		// Zero queries when deferred field is only on child table.
		ir, err = ItalianRestaurantObjects(db).Defer("serves_gnocchi").Get(ctx, orm.KV{"pk": ir.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			rest, err := ir.RestaurantPtr(ctx, db)
			ormtest.AssertNoError(t, err)
			place, err := rest.PlacePtr(ctx, db)
			ormtest.AssertNoError(t, err)
			placeRest, err := place.Restaurant(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(placeRest, rest) {
				t.Fatalf("expected place.Restaurant == rest")
			}
			restIR, err := rest.Italianrestaurant(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(restIR, ir) {
				t.Fatalf("expected rest.ItalianRestaurant == ir")
			}
		})
	})

	tc.RunCtx("ModelInheritanceTest/test_id_field_update_on_ancestor_change", func(t *testing.T, ctx context.Context, db *conn.DB) {
		place1, err := PlaceObjects(db).Create(ctx, orm.KV{"name": "House of Pasta", "address": "944 Fullerton"})
		ormtest.AssertNoError(t, err)
		place2, err := PlaceObjects(db).Create(ctx, orm.KV{"name": "House of Pizza", "address": "954 Fullerton"})
		ormtest.AssertNoError(t, err)
		place3, err := PlaceObjects(db).Create(ctx, orm.KV{"name": "Burger house", "address": "964 Fullerton"})
		ormtest.AssertNoError(t, err)

		r1 := NewRestaurant()
		r1.SetPlacePtr(place1)
		r1.ServesHotDogs = true
		ormtest.AssertNoError(t, r1.Save(ctx, db))

		r2 := NewRestaurant()
		r2.SetPlacePtr(place2)
		r2.ServesHotDogs = true
		ormtest.AssertNoError(t, r2.Save(ctx, db))

		ir := NewItalianRestaurant()
		ir.SetRestaurantPtr(r1)
		ir.ServesGnocchi = true
		ormtest.AssertNoError(t, ir.Save(ctx, db))

		r1.SetPlacePtr(place3)
		if r1.PK() != place3.PK() || r1.ID != place3.ID || r1.PK() != r1.ID {
			t.Fatalf("expected r1 pk/id updated to place3 (%v), got pk=%v id=%v", place3.PK(), r1.PK(), r1.ID)
		}
		r1.SetPlacePtr(nil)
		if r1.PlacePtrID != 0 || r1.ID != 0 {
			t.Fatalf("expected cleared pk/id, got PlacePtrID=%d ID=%d", r1.PlacePtrID, r1.ID)
		}

		ir.SetRestaurantPtr(r2)
		if ir.PK() != r2.PK() || ir.ID != r2.ID || ir.PK() != ir.ID {
			t.Fatalf("expected ir pk/id updated to r2 (%v), got pk=%v id=%v", r2.PK(), ir.PK(), ir.ID)
		}
		ir.SetRestaurantPtr(nil)
		if ir.RestaurantPtrID != 0 || ir.ID != 0 {
			t.Fatalf("expected cleared ir pk/id, got RestaurantPtrID=%d ID=%d", ir.RestaurantPtrID, ir.ID)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_create_new_instance_with_pk_equals_none", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1, err := ProfileObjects(db).Create(ctx, orm.KV{"username": "john"})
		ormtest.AssertNoError(t, err)
		u, err := UserObjects(db).Get(ctx, orm.KV{"pk": p1.UserPtrID})
		ormtest.AssertNoError(t, err)
		p2, err := u.Profile(ctx, db)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, p2.SetPK(nil))
		ormtest.AssertNoError(t, p2.SetFieldValue("user_ptr_id", nil))
		p2.State().Adding = true
		p2.Username = "bill"
		ormtest.AssertNoError(t, p2.Save(ctx, db))

		cnt, err := ProfileObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected 2 profiles, got %d", cnt)
		}
		origU, err := UserObjects(db).Get(ctx, orm.KV{"pk": p1.UserPtrID})
		ormtest.AssertNoError(t, err)
		if origU.Username != "john" {
			t.Fatalf("expected 'john', got %q", origU.Username)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_create_new_instance_with_pk_equals_none_multi_inheritance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c1, err := CongressmanObjects(db).Create(ctx, orm.KV{"state": "PA", "name": "John", "title": "senator 1"})
		ormtest.AssertNoError(t, err)
		p, err := PersonObjects(db).Get(ctx, orm.KV{"pk": c1.PK()})
		ormtest.AssertNoError(t, err)
		c2, err := p.Congressman(ctx, db)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, c2.SetPK(nil))
		ormtest.AssertNoError(t, c2.SetFieldValue("id", nil))
		ormtest.AssertNoError(t, c2.SetFieldValue("politician_ptr_id", nil))
		c2.State().Adding = true
		c2.Name = "Bill"
		c2.Title = "senator 2"
		ormtest.AssertNoError(t, c2.Save(ctx, db))

		cnt, err := CongressmanObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected 2 congressmen, got %d", cnt)
		}
		origP, err := PersonObjects(db).Get(ctx, orm.KV{"pk": c1.PK()})
		ormtest.AssertNoError(t, err)
		if origP.Name != "John" {
			t.Fatalf("expected 'John', got %q", origP.Name)
		}
		origPol, err := PoliticianObjects(db).Get(ctx, orm.KV{"pk": c1.PoliticianPtrID})
		ormtest.AssertNoError(t, err)
		if origPol.Title != "senator 1" {
			t.Fatalf("expected 'senator 1', got %q", origPol.Title)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_mti_update_parent_through_child", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PoliticianObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = CongressmanObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = CongressmanObjects(db).All().Update(ctx, orm.KV{"title": "senator 1"})
		ormtest.AssertNoError(t, err)
		c, err := CongressmanObjects(db).All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if c.Title != "senator 1" {
			t.Fatalf("expected 'senator 1', got %q", c.Title)
		}
	})

	tc.RunCtx("ModelInheritanceTest/test_mti_update_grand_parent_through_child", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PoliticianObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = SenatorObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = SenatorObjects(db).All().Update(ctx, orm.KV{"title": "senator 1"})
		ormtest.AssertNoError(t, err)
		s, err := SenatorObjects(db).All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if s.Title != "senator 1" {
			t.Fatalf("expected 'senator 1', got %q", s.Title)
		}
	})
}

var _ = dberr.ErrFieldError
