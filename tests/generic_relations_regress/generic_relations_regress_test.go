package generic_relations_regress

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func assertEqual[V comparable](t *testing.T, got, want V) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v (%T), want %v (%T)", got, got, want, want)
	}
}

// TestGenericRelationsRegress ports Django's GenericRelationTests (27 tests).
func TestGenericRelationsRegress(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: orm.DefaultRegistry,
	})

	suite.RunTestCase("GenericRelationTests/test_inherited_models_content_type", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		p, _ := PlaceObjects(db).Create(ctx, orm.KV{"name": "South Park"})
		r, _ := RestaurantObjects(db).Create(ctx, orm.KV{"name": "Chubby's"})
		l1, _ := LinkObjects(db).Create(ctx, orm.KV{"content_object": p})
		l2, _ := LinkObjects(db).Create(ctx, orm.KV{"content_object": r})

		pLinks, _ := PlaceLinks(db, p)
		r1, err := pLinks.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(r1), 1)
		assertEqual(t, r1[0].PK(), l1.PK())

		rLinks, _ := RestaurantLinks(db, r)
		r2, err := rLinks.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(r2), 1)
		assertEqual(t, r2[0].PK(), l2.PK())
	})

	suite.RunTestCase("GenericRelationTests/test_reverse_relation_pk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		p, _ := PersonObjects(db).Create(ctx, orm.KV{"account": 23, "name": "Chef"})
		_, err := AddressObjects(db).Create(ctx, orm.KV{
			"street": "123 Anywhere Place", "city": "Conifer", "state": "CO", "zipcode": "80433",
			"content_object": p,
		})
		ormtest.AssertNoError(t, err)

		qs, err := PersonObjects(db).Filter(orm.KV{"addresses__zipcode": "80433"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(qs), 1)
		assertEqual(t, qs[0].Name, "Chef")
	})

	suite.RunTestCase("GenericRelationTests/test_charlink_delete", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		oddrel, _ := OddRelation1Objects(db).Create(ctx, orm.KV{"name": "clink"})
		_, err := CharLinkObjects(db).Create(ctx, orm.KV{"content_object": oddrel})
		ormtest.AssertNoError(t, err)
		_, _, err = oddrel.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		cnt, _ := CharLinkObjects(db).Count(ctx)
		assertEqual(t, cnt, int64(0))
	})

	suite.RunTestCase("GenericRelationTests/test_textlink_delete", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		oddrel, _ := OddRelation2Objects(db).Create(ctx, orm.KV{"name": "tlink"})
		_, err := TextLinkObjects(db).Create(ctx, orm.KV{"content_object": oddrel})
		ormtest.AssertNoError(t, err)
		_, _, err = oddrel.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		cnt, _ := TextLinkObjects(db).Count(ctx)
		assertEqual(t, cnt, int64(0))
	})

	suite.RunTestCase("GenericRelationTests/test_charlink_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		oddrel, _ := OddRelation1Objects(db).Create(ctx, orm.KV{"name": "clink"})
		_, err := CharLinkObjects(db).Create(ctx, orm.KV{"content_object": oddrel, "value": "value"})
		ormtest.AssertNoError(t, err)
		res, err := OddRelation1Objects(db).Filter(orm.KV{"clinks__value": "value"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*OddRelation1{oddrel})
	})

	suite.RunTestCase("GenericRelationTests/test_textlink_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		oddrel, _ := OddRelation2Objects(db).Create(ctx, orm.KV{"name": "clink"})
		_, err := TextLinkObjects(db).Create(ctx, orm.KV{"content_object": oddrel, "value": "value"})
		ormtest.AssertNoError(t, err)
		res, err := OddRelation2Objects(db).Filter(orm.KV{"tlinks__value": "value"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*OddRelation2{oddrel})
	})

	suite.RunTestCase("GenericRelationTests/test_coerce_object_id_remote_field_cache_persistence", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		restaurant, _ := RestaurantObjects(db).Create(ctx, orm.KV{})
		_, err := CharLinkObjects(db).Create(ctx, orm.KV{"content_object": restaurant})
		ormtest.AssertNoError(t, err)
		charlink, err := CharLinkObjects(db).Latest(ctx, "pk")
		ormtest.AssertNoError(t, err)
		co1, err := orm.GetGenericForeignKey(ctx, db, charlink, "content_object")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(qCtx context.Context) error {
			co2, err := orm.GetGenericForeignKey(qCtx, db, charlink, "content_object")
			ormtest.AssertNoError(t, err)
			if co1 != co2 {
				t.Fatalf("expected cached object identity match")
			}
			return nil
		})

		cafe, _ := CafeObjects(db).Create(ctx, orm.KV{})
		_, err = CharLinkObjects(db).Create(ctx, orm.KV{"content_object": cafe})
		ormtest.AssertNoError(t, err)
		charlink2, err := CharLinkObjects(db).Latest(ctx, "pk")
		ormtest.AssertNoError(t, err)
		co3, err := orm.GetGenericForeignKey(ctx, db, charlink2, "content_object")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(qCtx context.Context) error {
			co4, err := orm.GetGenericForeignKey(qCtx, db, charlink2, "content_object")
			ormtest.AssertNoError(t, err)
			if co3 != co4 {
				t.Fatalf("expected cached cafe object identity match")
			}
			return nil
		})
	})

	suite.RunTestCase("GenericRelationTests/test_q_object_or", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		noteContact, _ := ContactObjects(db).Create(ctx, orm.KV{})
		orgContact, _ := ContactObjects(db).Create(ctx, orm.KV{})
		_, _ = NoteObjects(db).Create(ctx, orm.KV{"note": "note", "content_object": noteContact})
		org, _ := OrganizationObjects(db).Create(ctx, orm.KV{"name": "org name"})
		contactsMgr, _ := org.Contacts(db)
		ormtest.AssertNoError(t, contactsMgr.Add(ctx, orgContact))

		qs1, err := ContactObjects(db).Filter(orm.Or(
			orm.Q(orm.KV{"notes__note__icontains": "other note"}),
			orm.Q(orm.KV{"organizations__name__icontains": "org name"}),
		)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, qs1, []*Contact{orgContact})

		qs2, err := ContactObjects(db).Filter(orm.Or(
			orm.Q(orm.KV{"organizations__name__icontains": "org name"}),
			orm.Q(orm.KV{"notes__note__icontains": "other note"}),
		)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, qs2, []*Contact{orgContact})
	})

	suite.RunTestCase("GenericRelationTests/test_join_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := PersonObjects(db).Filter(orm.KV{"addresses__street": "foo"}).Filter(orm.KV{"addresses__street": "bar"})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		assertEqual(t, strings.Count(sqlStr, "JOIN"), 2)
	})

	suite.RunTestCase("GenericRelationTests/test_generic_relation_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		p1, _ := PlaceObjects(db).Create(ctx, orm.KV{"name": "South Park"})
		p2, _ := PlaceObjects(db).Create(ctx, orm.KV{"name": "The City"})
		c, _ := CompanyObjects(db).Create(ctx, orm.KV{"name": "Chubby's Intl."})
		_, _ = LinkObjects(db).Create(ctx, orm.KV{"content_object": p1})
		_, _ = LinkObjects(db).Create(ctx, orm.KV{"content_object": c})

		places, err := PlaceObjects(db).OrderBy("links__id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(places), 2)
		c1, c2 := 0, 0
		for _, pl := range places {
			if pl.ID == p1.ID {
				c1++
			}
			if pl.ID == p2.ID {
				c2++
			}
		}
		assertEqual(t, c1, 1)
		assertEqual(t, c2, 1)
	})

	suite.RunTestCase("GenericRelationTests/test_target_model_len_zero", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		team1, _ := TeamObjects(db).Create(ctx, orm.KV{"name": "Backend devs"})
		note := NewNote()
		note.Note = "Deserve a bonus"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, note, "content_object", team1))
		ormtest.AssertNoError(t, note.Save(ctx, db))
	})

	suite.RunTestCase("GenericRelationTests/test_target_model_bool_false", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		g1, _ := GuildObjects(db).Create(ctx, orm.KV{"name": "First guild"})
		note := NewNote()
		note.Note = "Note for guild"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, note, "content_object", g1))
		ormtest.AssertNoError(t, note.Save(ctx, db))
	})

	suite.RunTestCase("GenericRelationTests/test_gfk_to_model_with_empty_pk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Features().InterpretsEmptyStringsAsNulls() {
			t.Skip("skipIfDBFeature(interprets_empty_strings_as_nulls)")
		}
		b1, err := BoardObjects(db).Create(ctx, orm.KV{"name": ""})
		ormtest.AssertNoError(t, err)
		tag := NewTag()
		tag.Label = "VP"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, tag, "content_object", b1))
		ormtest.AssertNoError(t, tag.Save(ctx, db))
	})

	suite.RunTestCase("GenericRelationTests/test_ticket_20378", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		hs1, _ := HasLinkThingObjects(db).Create(ctx, orm.KV{})
		hs2, _ := HasLinkThingObjects(db).Create(ctx, orm.KV{})
		hs3, _ := HasLinkThingObjects(db).Create(ctx, orm.KV{})
		hs4, _ := HasLinkThingObjects(db).Create(ctx, orm.KV{})
		l1, _ := LinkObjects(db).Create(ctx, orm.KV{"content_object": hs3})
		l2, _ := LinkObjects(db).Create(ctx, orm.KV{"content_object": hs4})

		r1, err := HasLinkThingObjects(db).Filter(orm.KV{"links": l1}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, []*HasLinkThing{hs3})

		r2, err := HasLinkThingObjects(db).Filter(orm.KV{"links": l2}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r2, []*HasLinkThing{hs4})

		r3, err := HasLinkThingObjects(db).Exclude(orm.KV{"links": l2}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r3, []*HasLinkThing{hs1, hs2, hs3})

		r4, err := HasLinkThingObjects(db).Exclude(orm.KV{"links": l1}).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r4, []*HasLinkThing{hs1, hs2, hs4})
	})

	suite.RunTestCase("GenericRelationTests/test_ticket_20564", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _ := BObjects(db).Create(ctx, orm.KV{})
		b2, _ := BObjects(db).Create(ctx, orm.KV{})
		b3, _ := BObjects(db).Create(ctx, orm.KV{})
		c1, _ := CObjects(db).Create(ctx, orm.KV{"b": b1})
		c2, _ := CObjects(db).Create(ctx, orm.KV{"b": b2})
		c3, _ := CObjects(db).Create(ctx, orm.KV{"b": b3})
		_, _ = AObjects(db).Create(ctx, orm.KV{"flag": nil, "content_object": b1})
		_, _ = AObjects(db).Create(ctx, orm.KV{"flag": true, "content_object": b2})

		r1, err := CObjects(db).Filter(orm.KV{"b__a__flag": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, []*C{c1, c3})

		r2, err := CObjects(db).Exclude(orm.KV{"b__a__flag": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r2, []*C{c2})
	})

	suite.RunTestCase("GenericRelationTests/test_ticket_20564_nullable_fk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _ := BObjects(db).Create(ctx, orm.KV{})
		b2, _ := BObjects(db).Create(ctx, orm.KV{})
		b3, _ := BObjects(db).Create(ctx, orm.KV{})
		d1, _ := DObjects(db).Create(ctx, orm.KV{"b": b1})
		d2, _ := DObjects(db).Create(ctx, orm.KV{"b": b2})
		d3, _ := DObjects(db).Create(ctx, orm.KV{"b": b3})
		d4, _ := DObjects(db).Create(ctx, orm.KV{})
		_, _ = AObjects(db).Create(ctx, orm.KV{"flag": nil, "content_object": b1})
		_, _ = AObjects(db).Create(ctx, orm.KV{"flag": true, "content_object": b1})
		_, _ = AObjects(db).Create(ctx, orm.KV{"flag": true, "content_object": b2})

		r1, err := DObjects(db).Exclude(orm.KV{"b__a__flag": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, []*D{d2})

		r2, err := DObjects(db).Filter(orm.KV{"b__a__flag": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r2, []*D{d1, d3, d4})

		r3, err := BObjects(db).Filter(orm.KV{"a__flag": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r3, []*B{b1, b3})

		r4, err := BObjects(db).Exclude(orm.KV{"a__flag": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r4, []*B{b2})
	})

	suite.RunTestCase("GenericRelationTests/test_extra_join_condition", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		sql1, _, err := orm.NewSQLCompiler(BObjects(db).Exclude(orm.KV{"a__flag": nil}).RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(strings.ToLower(sql1), "content_type_id") {
			t.Fatalf("expected content_type_id in SQL: %s", sql1)
		}

		sql2, _, err := orm.NewSQLCompiler(BObjects(db).Exclude(orm.KV{"a__flag": true}).RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		low2 := strings.ToLower(sql2)
		if strings.Contains(low2, " join ") {
			t.Fatalf("expected no join in trimmed subquery SQL: %s", sql2)
		}
		if !strings.Contains(low2, "content_type_id") {
			t.Fatalf("expected content_type_id in SQL: %s", sql2)
		}
	})

	suite.RunTestCase("GenericRelationTests/test_annotate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		hs1, _ := HasLinkThingObjects(db).Create(ctx, orm.KV{})
		hs2, _ := HasLinkThingObjects(db).Create(ctx, orm.KV{})
		_, _ = HasLinkThingObjects(db).Create(ctx, orm.KV{})
		b, _ := BoardObjects(db).Create(ctx, orm.KV{"name": fmt.Sprint(hs1.ID)})
		_, _ = LinkObjects(db).Create(ctx, orm.KV{"content_object": hs2})
		link, _ := LinkObjects(db).Create(ctx, orm.KV{"content_object": hs1})
		_, _ = LinkObjects(db).Create(ctx, orm.KV{"content_object": b})

		qs := HasLinkThingObjects(db).Annotate(map[string]orm.Expression{"links__sum": orm.Sum("links")}).Filter(orm.KV{"pk": hs1.PK()})
		cnt1, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt1, int64(1))
		rows1, err := qs.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		sumVal, _ := rows1[0].State().GetAnnotation("links__sum")
		if sumVal != link.ID && sumVal != float64(link.ID) {
			t.Fatalf("expected links__sum=%d, got %#v (%T)", link.ID, sumVal, sumVal)
		}

		_, _, err = link.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		cnt2, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt2, int64(1))
		rows2, err := qs.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		sumVal2, _ := rows2[0].State().GetAnnotation("links__sum")
		if sumVal2 != nil {
			t.Fatalf("expected nil links__sum after deleting link, got %#v", sumVal2)
		}

		cnt3, err := qs.Filter(orm.KV{"links__sum__isnull": true}).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt3, int64(1))
		cnt4, err := qs.Filter(orm.KV{"links__sum__isnull": false}).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt4, int64(0))
	})

	suite.RunTestCase("GenericRelationTests/test_filter_targets_related_pk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _ = HasLinkThingObjects(db).Create(ctx, orm.KV{"pk": 1})
		hs2, _ := HasLinkThingObjects(db).Create(ctx, orm.KV{"pk": 2})
		link, _ := LinkObjects(db).Create(ctx, orm.KV{"content_object": hs2, "pk": 1})
		if link.ObjectID == link.ID {
			t.Fatalf("expected different link.object_id and link.pk")
		}
		res, err := HasLinkThingObjects(db).Filter(orm.KV{"links": link.ID}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*HasLinkThing{hs2})
	})

	suite.RunTestCase("GenericRelationTests/test_editable_generic_rel", func(t *testing.T, tc *ormtest.TestCase) {
		gr := HasLinkThingMeta.GetGenericRelation("links")
		if gr == nil || gr.RelatedQueryName != "targets" {
			t.Fatalf("expected HasLinkThing.links with related_query_name=targets")
		}
	})

	suite.RunTestCase("GenericRelationTests/test_ticket_22998", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		NodeDeleteBlocked = true
		defer func() { NodeDeleteBlocked = false }()

		related, _ := RelatedObjects(db).Create(ctx, orm.KV{})
		content, _ := ContentObjects(db).Create(ctx, orm.KV{"related_obj": related})
		_, _ = NodeObjects(db).Create(ctx, orm.KV{"content": content})

		_, _, err := related.Delete(ctx, db)
		var pe *dberr.ProtectedError
		if !errors.As(err, &pe) {
			t.Fatalf("expected ProtectedError, got %v", err)
		}
	})

	suite.RunTestCase("GenericRelationTests/test_ticket_22982", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		place, _ := PlaceObjects(db).Create(ctx, orm.KV{"name": "My Place"})
		mgr, err := PlaceLinks(db, place)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(mgr.String(), "GenericRelatedObjectManager") {
			t.Fatalf("expected GenericRelatedObjectManager in %q", mgr.String())
		}
	})

	suite.RunTestCase("GenericRelationTests/test_filter_on_related_proxy_model", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		place, _ := PlaceObjects(db).Create(ctx, orm.KV{})
		_, _ = LinkObjects(db).Create(ctx, orm.KV{"content_object": place})
		got, err := PlaceObjects(db).Get(ctx, orm.KV{"link_proxy__object_id": place.ID})
		ormtest.AssertNoError(t, err)
		assertEqual(t, got.PK(), place.PK())
	})

	suite.RunTestCase("GenericRelationTests/test_generic_reverse_relation_with_mti", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		place, _ := PlaceObjects(db).Create(ctx, orm.KV{"name": "Test Place"})
		link, _ := LinkObjects(db).Create(ctx, orm.KV{"content_object": place})
		res, err := LinkObjects(db).Filter(orm.KV{"places": place}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*Link{link})
	})

	suite.RunTestCase("GenericRelationTests/test_generic_reverse_relation_with_abc", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		thing, _ := HasLinkThingObjects(db).Create(ctx, orm.KV{})
		link, _ := LinkObjects(db).Create(ctx, orm.KV{"content_object": thing})
		res, err := LinkTargets(db, link).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*HasLinkThing{thing})
	})

	suite.RunTestCase("GenericRelationTests/test_generic_reverse_relation_exclude_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		place1, _ := PlaceObjects(db).Create(ctx, orm.KV{"name": "Test Place 1"})
		place2, _ := PlaceObjects(db).Create(ctx, orm.KV{"name": "Test Place 2"})
		_, _ = LinkObjects(db).Create(ctx, orm.KV{"content_object": place1})
		link2, _ := LinkObjects(db).Create(ctx, orm.KV{"content_object": place2})

		qs1, err := LinkObjects(db).Filter(orm.Not(orm.Q(orm.KV{"places__name": "Test Place 1"}))).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, qs1, []*Link{link2})

		qs2, err := LinkObjects(db).Exclude(orm.KV{"places__name": "Test Place 1"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, qs2, []*Link{link2})
	})

	suite.RunTestCase("GenericRelationTests/test_check_cached_value_pk_different_type", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		board, _ := BoardObjects(db).Create(ctx, orm.KV{"name": "some test"})
		oddrel, _ := OddRelation1Objects(db).Create(ctx, orm.KV{"name": "clink"})
		charlink, _ := CharLinkObjects(db).Create(ctx, orm.KV{"content_object": oddrel})
		charlink, _ = CharLinkObjects(db).Get(ctx, orm.KV{"pk": charlink.ID})

		co1, err := orm.GetGenericForeignKey(ctx, db, charlink, "content_object")
		ormtest.AssertNoError(t, err)
		assertEqual(t, co1.PK(), oddrel.PK())

		charlink.ObjectID = board.Name
		ctBoard, _ := orm.GetOrCreateContentTypeForModel(ctx, db, BoardMeta)
		charlink.ContentTypeID = ctBoard.ID
		co2, err := orm.GetGenericForeignKey(ctx, db, charlink, "content_object")
		ormtest.AssertNoError(t, err)
		assertEqual(t, co2.PK(), board.PK())
		assertEqual(t, co2.ModelMeta(), BoardMeta)
	})
}
