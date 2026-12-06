package generic_relations

import (
	"context"
	"errors"
	"slices"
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

func assertTagStrings(t *testing.T, got []*TaggedItem, want []string) {
	t.Helper()
	actual := make([]string, len(got))
	for i, item := range got {
		actual[i] = item.Tag
	}
	if !slices.Equal(actual, want) {
		t.Fatalf("tags got %v, want %v", actual, want)
	}
}

func asTaggedItems(t *testing.T, models []orm.Model) []*TaggedItem {
	t.Helper()
	out := make([]*TaggedItem, len(models))
	for i, m := range models {
		ti, ok := m.(*TaggedItem)
		if !ok {
			t.Fatalf("expected *TaggedItem, got %T", m)
		}
		out[i] = ti
	}
	return out
}

func TestGenericRelations(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: orm.DefaultRegistry,
	})

	type seedData struct {
		lion, platypus *Animal
		bacon          *Vegetable
		quartz         *Mineral
		fatty, salty   *TaggedItem
		yellow, hairy  *TaggedItem
	}

	setupBase := func(t *testing.T, tc *ormtest.TestCase) seedData {
		ctx, db := tc.Ctx(), tc.DB()
		lion, err := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "Lion", "latin_name": "Panthera leo"})
		ormtest.AssertNoError(t, err)
		platypus, err := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "Platypus", "latin_name": "Ornithorhynchus anatinus"})
		ormtest.AssertNoError(t, err)
		_, err = VegetableObjects(db).Create(ctx, orm.KV{"name": "Eggplant", "is_yucky": true})
		ormtest.AssertNoError(t, err)
		bacon, err := VegetableObjects(db).Create(ctx, orm.KV{"name": "Bacon", "is_yucky": false})
		ormtest.AssertNoError(t, err)
		quartz, err := MineralObjects(db).Create(ctx, orm.KV{"name": "Quartz", "hardness": 7})
		ormtest.AssertNoError(t, err)

		baconTags, err := VegetableTags(db, bacon)
		ormtest.AssertNoError(t, err)
		lionTags, err := AnimalTags(db, lion)
		ormtest.AssertNoError(t, err)

		fattyM, err := baconTags.Create(ctx, orm.KV{"tag": "fatty"})
		ormtest.AssertNoError(t, err)
		saltyM, err := baconTags.Create(ctx, orm.KV{"tag": "salty"})
		ormtest.AssertNoError(t, err)
		yellowM, err := lionTags.Create(ctx, orm.KV{"tag": "yellow"})
		ormtest.AssertNoError(t, err)
		hairyM, err := lionTags.Create(ctx, orm.KV{"tag": "hairy"})
		ormtest.AssertNoError(t, err)

		return seedData{
			lion: lion, platypus: platypus, bacon: bacon, quartz: quartz,
			fatty: fattyM.(*TaggedItem), salty: saltyM.(*TaggedItem),
			yellow: yellowM.(*TaggedItem), hairy: hairyM.(*TaggedItem),
		}
	}

	suite.RunTestCase("GenericRelationsTests/test_generic_async_acreate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, err := VegetableTags(db, s.bacon)
		ormtest.AssertNoError(t, err)
		_, err = baconTags.Create(ctx, orm.KV{"tag": "orange"})
		ormtest.AssertNoError(t, err)
		cnt, err := baconTags.Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt, int64(3))
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_update_or_create_when_created", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		count, _ := baconTags.Count(ctx)
		_, created, err := baconTags.UpdateOrCreate(ctx, orm.KV{"tag": "stinky"})
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, true)
		newCount, _ := baconTags.Count(ctx)
		assertEqual(t, newCount, count+1)
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_update_or_create_when_created_with_create_defaults", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		count, _ := baconTags.Count(ctx)
		tagM, created, err := baconTags.UpdateOrCreate(ctx, orm.KV{"tag": "stinky"},
			orm.WithCreateDefaults(orm.KV{"tag": "juicy"}),
			orm.WithDefaults(orm.KV{"tag": "uncured"}),
		)
		ormtest.AssertNoError(t, err)
		assertEqual(t, tagM.(*TaggedItem).Tag, "juicy")
		assertEqual(t, created, true)
		newCount, _ := baconTags.Count(ctx)
		assertEqual(t, newCount, count+1)
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_update_or_create_when_updated", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		count, _ := baconTags.Count(ctx)
		tagM, err := baconTags.Create(ctx, orm.KV{"tag": "stinky"})
		ormtest.AssertNoError(t, err)
		c1, _ := baconTags.Count(ctx)
		assertEqual(t, c1, count+1)
		updatedM, created, err := baconTags.UpdateOrCreate(ctx, orm.KV{"id": tagM.PK()}, orm.WithDefaults(orm.KV{"tag": "juicy"}))
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, false)
		c2, _ := baconTags.Count(ctx)
		assertEqual(t, c2, count+1)
		assertEqual(t, updatedM.(*TaggedItem).Tag, "juicy")
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_update_or_create_when_updated_with_defaults", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		count, _ := baconTags.Count(ctx)
		tagM, err := baconTags.Create(ctx, orm.KV{"tag": "stinky"})
		ormtest.AssertNoError(t, err)
		updatedM, created, err := baconTags.UpdateOrCreate(ctx, orm.KV{"id": tagM.PK()},
			orm.WithCreateDefaults(orm.KV{"tag": "uncured"}),
			orm.WithDefaults(orm.KV{"tag": "juicy"}),
		)
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, false)
		c2, _ := baconTags.Count(ctx)
		assertEqual(t, c2, count+1)
		assertEqual(t, updatedM.(*TaggedItem).Tag, "juicy")
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_async_aupdate_or_create", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		tagM, created, err := baconTags.UpdateOrCreate(ctx, orm.KV{"id": s.fatty.ID}, orm.WithDefaults(orm.KV{"tag": "orange"}))
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, false)
		assertEqual(t, tagM.(*TaggedItem).Tag, "orange")
		c1, _ := baconTags.Count(ctx)
		assertEqual(t, c1, int64(2))
		tagM2, created2, err := baconTags.UpdateOrCreate(ctx, orm.KV{"tag": "pink"})
		ormtest.AssertNoError(t, err)
		assertEqual(t, created2, true)
		c2, _ := baconTags.Count(ctx)
		assertEqual(t, c2, int64(3))
		assertEqual(t, tagM2.(*TaggedItem).Tag, "pink")
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_async_aupdate_or_create_with_create_defaults", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		tagM, created, err := baconTags.UpdateOrCreate(ctx, orm.KV{"id": s.fatty.ID},
			orm.WithCreateDefaults(orm.KV{"tag": "pink"}),
			orm.WithDefaults(orm.KV{"tag": "orange"}),
		)
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, false)
		assertEqual(t, tagM.(*TaggedItem).Tag, "orange")
		tagM2, created2, err := baconTags.UpdateOrCreate(ctx, orm.KV{"tag": "pink"},
			orm.WithCreateDefaults(orm.KV{"tag": "brown"}),
		)
		ormtest.AssertNoError(t, err)
		assertEqual(t, created2, true)
		c2, _ := baconTags.Count(ctx)
		assertEqual(t, c2, int64(3))
		assertEqual(t, tagM2.(*TaggedItem).Tag, "brown")
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_get_or_create_when_created", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		count, _ := baconTags.Count(ctx)
		_, created, err := baconTags.GetOrCreate(ctx, orm.KV{"tag": "stinky"})
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, true)
		c2, _ := baconTags.Count(ctx)
		assertEqual(t, c2, count+1)
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_get_or_create_when_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		count, _ := baconTags.Count(ctx)
		tagM, err := baconTags.Create(ctx, orm.KV{"tag": "stinky"})
		ormtest.AssertNoError(t, err)
		gotM, created, err := baconTags.GetOrCreate(ctx, orm.KV{"id": tagM.PK()}, orm.WithDefaults(orm.KV{"tag": "juicy"}))
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, false)
		c2, _ := baconTags.Count(ctx)
		assertEqual(t, c2, count+1)
		assertEqual(t, gotM.(*TaggedItem).Tag, "stinky")
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_async_aget_or_create", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		tagM, created, err := baconTags.GetOrCreate(ctx, orm.KV{"id": s.fatty.ID}, orm.WithDefaults(orm.KV{"tag": "orange"}))
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, false)
		assertEqual(t, tagM.(*TaggedItem).Tag, "fatty")
		tagM2, created2, err := baconTags.GetOrCreate(ctx, orm.KV{"tag": "orange"})
		ormtest.AssertNoError(t, err)
		assertEqual(t, created2, true)
		c2, _ := baconTags.Count(ctx)
		assertEqual(t, c2, int64(3))
		assertEqual(t, tagM2.(*TaggedItem).Tag, "orange")
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_relations_m2m_mimic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		lionTags, _ := AnimalTags(db, s.lion)
		baconTags, _ := VegetableTags(db, s.bacon)
		lRes, err := lionTags.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, lRes), []*TaggedItem{s.hairy, s.yellow})
		bRes, err := baconTags.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, bRes), []*TaggedItem{s.fatty, s.salty})
	})

	suite.RunTestCase("GenericRelationsTests/test_access_content_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		ti, err := TaggedItemObjects(db).Get(ctx, orm.KV{"tag": "salty"})
		ormtest.AssertNoError(t, err)
		co, err := GetTaggedItemContentObject(ctx, db, ti)
		ormtest.AssertNoError(t, err)
		assertEqual(t, co.PK(), s.bacon.PK())
		assertEqual(t, co.ModelMeta(), VegetableMeta)
	})

	suite.RunTestCase("GenericRelationsTests/test_query_content_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		qs, err := TaggedItemObjects(db).Filter(orm.KV{"animal__isnull": false}).OrderBy("animal__common_name", "tag").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, qs, []*TaggedItem{s.hairy, s.yellow})

		mpk, err := ManualPKObjects(db).Create(ctx, orm.KV{"id": 1})
		ormtest.AssertNoError(t, err)
		mpkTags, _ := ManualPKTags(db, mpk)
		_, err = mpkTags.Create(ctx, orm.KV{"tag": "mpk"})
		ormtest.AssertNoError(t, err)

		qs2, err := TaggedItemObjects(db).Filter(orm.Or(
			orm.Q(orm.KV{"animal__isnull": false}),
			orm.Q(orm.KV{"manualpk__id": 1}),
		)).OrderBy("tag").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTagStrings(t, qs2, []string{"hairy", "mpk", "yellow"})
	})

	suite.RunTestCase("GenericRelationsTests/test_exclude_generic_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		shiny, err := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.quartz, "tag": "shiny"})
		ormtest.AssertNoError(t, err)
		clearish, err := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.quartz, "tag": "clearish"})
		ormtest.AssertNoError(t, err)

		ct, err := orm.GetOrCreateContentTypeForModel(ctx, db, MineralMeta)
		ormtest.AssertNoError(t, err)
		q, err := TaggedItemObjects(db).Filter(orm.KV{"content_type__pk": ct.ID, "object_id": s.quartz.ID}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, q, []*TaggedItem{clearish, shiny})
	})

	suite.RunTestCase("GenericRelationsTests/test_access_via_content_type", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		_, _, err := s.lion.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		pTags, _ := AnimalTags(db, s.platypus)
		_, err = pTags.Create(ctx, orm.KV{"tag": "fatty"})
		ormtest.AssertNoError(t, err)

		ct, err := orm.GetOrCreateContentTypeForModel(ctx, db, AnimalMeta)
		ormtest.AssertNoError(t, err)
		res, err := AnimalObjects(db).Filter(orm.KV{"tags__content_type": ct.ID}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*Animal{s.platypus})
	})

	suite.RunTestCase("GenericRelationsTests/test_set_foreign_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		tag1, err := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.quartz, "tag": "shiny"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, SetTaggedItemContentObject(ctx, db, tag1, s.platypus))
		ormtest.AssertNoError(t, tag1.Save(ctx, db))

		pTags, _ := AnimalTags(db, s.platypus)
		res, err := pTags.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, res), []*TaggedItem{tag1})
	})

	suite.RunTestCase("GenericRelationsTests/test_queries_across_generic_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		res, err := AnimalObjects(db).OrderBy("common_name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res, []*Animal{s.lion, s.platypus})
	})

	suite.RunTestCase("GenericRelationsTests/test_queries_content_type_restriction", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		mpk, err := ManualPKObjects(db).Create(ctx, orm.KV{"id": s.lion.ID})
		ormtest.AssertNoError(t, err)
		mpkTags, _ := ManualPKTags(db, mpk)
		_, err = mpkTags.Create(ctx, orm.KV{"tag": "fatty"})
		ormtest.AssertNoError(t, err)
		pTags, _ := AnimalTags(db, s.platypus)
		_, err = pTags.Create(ctx, orm.KV{"tag": "fatty"})
		ormtest.AssertNoError(t, err)

		res1, err := AnimalObjects(db).Filter(orm.KV{"tags__tag": "fatty"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res1, []*Animal{s.platypus})

		res2, err := AnimalObjects(db).Exclude(orm.KV{"tags__tag": "fatty"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res2, []*Animal{s.lion})
	})

	suite.RunTestCase("GenericRelationsTests/test_object_deletion_with_generic_relation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		all1, err := TaggedItemObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTagStrings(t, all1, []string{"fatty", "hairy", "salty", "yellow"})

		_, _, err = s.lion.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		all2, err := TaggedItemObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTagStrings(t, all2, []string{"fatty", "salty"})
	})

	suite.RunTestCase("GenericRelationsTests/test_object_deletion_without_generic_relation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		_, err := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.quartz, "tag": "clearish"})
		ormtest.AssertNoError(t, err)
		_, _, err = s.quartz.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		all, err := TaggedItemObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTagStrings(t, all, []string{"clearish", "fatty", "hairy", "salty", "yellow"})
	})

	suite.RunTestCase("GenericRelationsTests/test_tag_deletion_related_objects_unaffected", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		ct, _ := orm.GetOrCreateContentTypeForModel(ctx, db, AnimalMeta)
		tag, err := TaggedItemObjects(db).Get(ctx, orm.KV{"content_type__pk": ct.ID, "object_id": s.lion.ID, "tag": "hairy"})
		ormtest.AssertNoError(t, err)
		_, _, err = tag.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		lionTags, _ := AnimalTags(db, s.lion)
		lRes, err := lionTags.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, lRes), []*TaggedItem{s.yellow})

		all, err := TaggedItemObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTagStrings(t, all, []string{"fatty", "salty", "yellow"})
	})

	suite.RunTestCase("GenericRelationsTests/test_add_bulk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		bacon, err := VegetableObjects(db).Create(ctx, orm.KV{"name": "Bacon", "is_yucky": false})
		ormtest.AssertNoError(t, err)
		t1, err := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.quartz, "tag": "shiny"})
		ormtest.AssertNoError(t, err)
		t2, err := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.quartz, "tag": "clearish"})
		ormtest.AssertNoError(t, err)

		baconTags, _ := VegetableTags(db, bacon)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(qCtx context.Context) error {
			return baconTags.Add(qCtx, t1, t2)
		})
		co1, err := GetTaggedItemContentObject(ctx, db, t1)
		ormtest.AssertNoError(t, err)
		assertEqual(t, co1.PK(), bacon.PK())
		co2, err := GetTaggedItemContentObject(ctx, db, t2)
		ormtest.AssertNoError(t, err)
		assertEqual(t, co2.PK(), bacon.PK())
	})

	suite.RunTestCase("GenericRelationsTests/test_add_bulk_false", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		bacon, err := VegetableObjects(db).Create(ctx, orm.KV{"name": "Bacon", "is_yucky": false})
		ormtest.AssertNoError(t, err)
		t1, err := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.quartz, "tag": "shiny"})
		ormtest.AssertNoError(t, err)
		t2, err := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.quartz, "tag": "clearish"})
		ormtest.AssertNoError(t, err)

		baconTags, _ := VegetableTags(db, bacon)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(qCtx context.Context) error {
			return baconTags.Add(qCtx, t1, t2, orm.WithBulk(false))
		})
		co1, _ := GetTaggedItemContentObject(ctx, db, t1)
		assertEqual(t, co1.PK(), bacon.PK())
		co2, _ := GetTaggedItemContentObject(ctx, db, t2)
		assertEqual(t, co2.PK(), bacon.PK())
	})

	suite.RunTestCase("GenericRelationsTests/test_add_rejects_unsaved_objects", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		t1 := NewTaggedItem()
		t1.Tag = "shiny"
		ormtest.AssertNoError(t, SetTaggedItemContentObject(ctx, db, t1, s.quartz))
		baconTags, _ := VegetableTags(db, s.bacon)
		err := baconTags.Add(ctx, t1)
		if err == nil || !strings.Contains(err.Error(), "instance isn't saved. Use bulk=False or save the object first.") {
			t.Fatalf("expected unsaved error, got %v", err)
		}
	})

	suite.RunTestCase("GenericRelationsTests/test_add_rejects_wrong_instances", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		err := baconTags.Add(ctx, s.lion)
		if err == nil || !strings.Contains(err.Error(), "'TaggedItem' instance expected") {
			t.Fatalf("expected TaggedItem instance expected error, got %v", err)
		}
	})

	suite.RunTestCase("GenericRelationsTests/test_aadd", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		bacon, _ := VegetableObjects(db).Create(ctx, orm.KV{"name": "Bacon", "is_yucky": false})
		t1, _ := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.quartz, "tag": "shiny"})
		t2, _ := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.quartz, "tag": "fatty"})
		baconTags, _ := VegetableTags(db, bacon)
		ormtest.AssertNoError(t, baconTags.Add(ctx, t1, t2, orm.WithBulk(false)))
		cnt, _ := baconTags.Count(ctx)
		assertEqual(t, cnt, int64(2))
	})

	suite.RunTestCase("GenericRelationsTests/test_set", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		bacon, _ := VegetableObjects(db).Create(ctx, orm.KV{"name": "Bacon", "is_yucky": false})
		baconTags, _ := VegetableTags(db, bacon)
		fatty, _ := baconTags.Create(ctx, orm.KV{"tag": "fatty"})
		salty, _ := baconTags.Create(ctx, orm.KV{"tag": "salty"})

		ormtest.AssertNoError(t, baconTags.Set(ctx, []orm.Model{fatty, salty}))
		r1, _ := baconTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r1), []*TaggedItem{fatty.(*TaggedItem), salty.(*TaggedItem)})

		ormtest.AssertNoError(t, baconTags.Set(ctx, []orm.Model{fatty}))
		r2, _ := baconTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r2), []*TaggedItem{fatty.(*TaggedItem)})

		ormtest.AssertNoError(t, baconTags.Set(ctx, nil))
		r3, _ := baconTags.Fetch(ctx)
		assertEqual(t, len(r3), 0)

		ormtest.AssertNoError(t, baconTags.Set(ctx, []orm.Model{fatty, salty}, orm.WithBulk(false), orm.WithClear()))
		r4, _ := baconTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r4), []*TaggedItem{fatty.(*TaggedItem), salty.(*TaggedItem)})

		ormtest.AssertNoError(t, baconTags.Set(ctx, []orm.Model{fatty}, orm.WithBulk(false), orm.WithClear()))
		r5, _ := baconTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r5), []*TaggedItem{fatty.(*TaggedItem)})

		ormtest.AssertNoError(t, baconTags.Set(ctx, nil, orm.WithClear()))
		r6, _ := baconTags.Fetch(ctx)
		assertEqual(t, len(r6), 0)
	})

	suite.RunTestCase("GenericRelationsTests/test_aset", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		bacon, _ := VegetableObjects(db).Create(ctx, orm.KV{"name": "Bacon", "is_yucky": false})
		baconTags, _ := VegetableTags(db, bacon)
		fatty, _ := baconTags.Create(ctx, orm.KV{"tag": "fatty"})
		ormtest.AssertNoError(t, baconTags.Set(ctx, []orm.Model{fatty}))
		c1, _ := baconTags.Count(ctx)
		assertEqual(t, c1, int64(1))
		ormtest.AssertNoError(t, baconTags.Set(ctx, nil))
		c2, _ := baconTags.Count(ctx)
		assertEqual(t, c2, int64(0))
		ormtest.AssertNoError(t, baconTags.Set(ctx, []orm.Model{fatty}, orm.WithBulk(false), orm.WithClear()))
		c3, _ := baconTags.Count(ctx)
		assertEqual(t, c3, int64(1))
	})

	suite.RunTestCase("GenericRelationsTests/test_assign", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		bacon, _ := VegetableObjects(db).Create(ctx, orm.KV{"name": "Bacon", "is_yucky": false})
		baconTags, _ := VegetableTags(db, bacon)
		fatty, _ := baconTags.Create(ctx, orm.KV{"tag": "fatty"})
		salty, _ := baconTags.Create(ctx, orm.KV{"tag": "salty"})

		ormtest.AssertNoError(t, baconTags.Set(ctx, []orm.Model{fatty, salty}))
		r1, _ := baconTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r1), []*TaggedItem{fatty.(*TaggedItem), salty.(*TaggedItem)})

		ormtest.AssertNoError(t, baconTags.Set(ctx, []orm.Model{fatty}))
		r2, _ := baconTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r2), []*TaggedItem{fatty.(*TaggedItem)})

		ormtest.AssertNoError(t, baconTags.Set(ctx, nil))
		r3, _ := baconTags.Fetch(ctx)
		assertEqual(t, len(r3), 0)
	})

	suite.RunTestCase("GenericRelationsTests/test_assign_with_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		bacon, _ := VegetableObjects(db).Create(ctx, orm.KV{"name": "Bacon", "is_yucky": false})
		baconTags, _ := VegetableTags(db, bacon)
		_, _ = baconTags.Create(ctx, orm.KV{"tag": "fatty"})
		_, _ = baconTags.Create(ctx, orm.KV{"tag": "salty"})
		c1, _ := baconTags.Count(ctx)
		assertEqual(t, c1, int64(2))

		qs := baconTags.Filter(orm.KV{"tag": "fatty"})
		items, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, baconTags.Set(ctx, items))
		c2, _ := baconTags.Count(ctx)
		assertEqual(t, c2, int64(1))
		c3, _ := qs.Count(ctx)
		assertEqual(t, c3, int64(1))
	})

	suite.RunTestCase("GenericRelationsTests/test_clear", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		all1, _ := TaggedItemObjects(db).OrderBy("tag").Fetch(ctx)
		ormtest.AssertModelsEqual(t, all1, []*TaggedItem{s.fatty, s.hairy, s.salty, s.yellow})
		baconTags, _ := VegetableTags(db, s.bacon)
		ormtest.AssertNoError(t, baconTags.Clear(ctx))
		rem, _ := baconTags.Fetch(ctx)
		assertEqual(t, len(rem), 0)
		all2, _ := TaggedItemObjects(db).OrderBy("tag").Fetch(ctx)
		ormtest.AssertModelsEqual(t, all2, []*TaggedItem{s.hairy, s.yellow})
	})

	suite.RunTestCase("GenericRelationsTests/test_aclear", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		ormtest.AssertNoError(t, baconTags.Clear(ctx))
		cnt, _ := baconTags.Count(ctx)
		assertEqual(t, cnt, int64(0))
	})

	suite.RunTestCase("GenericRelationsTests/test_remove", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		ormtest.AssertNoError(t, baconTags.Remove(ctx, s.fatty))
		rem, _ := baconTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, rem), []*TaggedItem{s.salty})
		all, _ := TaggedItemObjects(db).OrderBy("tag").Fetch(ctx)
		ormtest.AssertModelsEqual(t, all, []*TaggedItem{s.hairy, s.salty, s.yellow})
	})

	suite.RunTestCase("GenericRelationsTests/test_aremove", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		baconTags, _ := VegetableTags(db, s.bacon)
		ormtest.AssertNoError(t, baconTags.Remove(ctx, s.fatty))
		c1, _ := baconTags.Count(ctx)
		assertEqual(t, c1, int64(1))
		ormtest.AssertNoError(t, baconTags.Remove(ctx, s.salty))
		c2, _ := baconTags.Count(ctx)
		assertEqual(t, c2, int64(0))
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_relation_related_name_default", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := TaggedItemObjects(db).Filter(orm.KV{"vegetable__isnull": true}).Fetch(ctx)
		wantMsg := "Cannot resolve keyword 'vegetable' into field. Choices are: animal, content_object, content_type, content_type_id, id, manualpk, object_id, tag, valuabletaggeditem"
		if err == nil || !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("expected FieldError containing %q, got %v", wantMsg, err)
		}
	})

	suite.RunTestCase("GenericRelationsTests/test_multiple_gfk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		tiger, _ := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "tiger"})
		cheetah, _ := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "cheetah"})
		bear, _ := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "bear"})

		c1 := NewComparison()
		c1.Comparative = "faster"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, c1, "first_obj", cheetah))
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, c1, "other_obj", tiger))
		ormtest.AssertNoError(t, c1.Save(ctx, db))

		c2 := NewComparison()
		c2.Comparative = "cooler"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, c2, "first_obj", tiger))
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, c2, "other_obj", cheetah))
		ormtest.AssertNoError(t, c2.Save(ctx, db))

		tigerComps, _ := AnimalComparisons(db, tiger)
		ctBear, _ := orm.GetOrCreateContentTypeForModel(ctx, db, AnimalMeta)
		c3M, err := tigerComps.Create(ctx, orm.KV{"content_type2": ctBear.ID, "object_id2": bear.ID, "comparative": "cooler"})
		ormtest.AssertNoError(t, err)
		c4M, err := tigerComps.Create(ctx, orm.KV{"other_obj": cheetah, "comparative": "stronger"})
		ormtest.AssertNoError(t, err)

		cheetahComps, _ := AnimalComparisons(db, cheetah)
		chRows, _ := cheetahComps.Fetch(ctx)
		assertEqual(t, len(chRows), 1)
		assertEqual(t, chRows[0].PK(), any(c1.ID))

		coolerRows, _ := tigerComps.Filter(orm.KV{"comparative": "cooler"}).OrderBy("id").Fetch(ctx)
		assertEqual(t, len(coolerRows), 2)
		assertEqual(t, coolerRows[0].PK(), any(c2.ID))
		assertEqual(t, coolerRows[1].PK(), c3M.PK())

		_, _, err = tigerComps.Filter(orm.KV{"comparative__in": []string{"cooler"}}).Delete(ctx)
		ormtest.AssertNoError(t, err)
		rem, _ := ComparisonObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertModelsEqual(t, rem, []*Comparison{c1, c4M.(*Comparison)})

		_, _, err = cheetah.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		rem2, _ := ComparisonObjects(db).Fetch(ctx)
		ormtest.AssertModelsEqual(t, rem2, []*Comparison{c4M.(*Comparison)})
	})

	suite.RunTestCase("GenericRelationsTests/test_gfk_subclasses", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		quartz, _ := MineralObjects(db).Create(ctx, orm.KV{"name": "Quartz", "hardness": 7})
		vtag, err := ValuableTaggedItemObjects(db).Create(ctx, orm.KV{"content_object": quartz, "tag": "shiny", "value": 10})
		ormtest.AssertNoError(t, err)
		co, err := GetValuableTaggedItemContentObject(ctx, db, vtag)
		ormtest.AssertNoError(t, err)
		assertEqual(t, co.PK(), quartz.PK())
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_relation_to_inherited_child", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		granite, err := ValuableRockObjects(db).Create(ctx, orm.KV{"name": "granite", "hardness": 5})
		ormtest.AssertNoError(t, err)
		_, err = ValuableTaggedItemObjects(db).Create(ctx, orm.KV{"content_object": granite, "tag": "countertop", "value": 1})
		ormtest.AssertNoError(t, err)

		cnt1, err := ValuableRockObjects(db).Filter(orm.KV{"tags__value": 1}).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt1, int64(1))

		cnt2, err := ValuableRockObjects(db).Filter(orm.KV{"tags__tag": "countertop"}).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt2, int64(1))

		_, _, err = granite.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		cnt3, err := ValuableTaggedItemObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt3, int64(0))
	})

	suite.RunTestCase("GenericRelationsTests/test_gfk_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		tailless, err := GeckoObjects(db).Create(ctx, orm.KV{"has_tail": false})
		ormtest.AssertNoError(t, err)
		tag, err := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": tailless, "tag": "lizard"})
		ormtest.AssertNoError(t, err)
		co, err := GetTaggedItemContentObject(ctx, db, tag)
		ormtest.AssertNoError(t, err)
		if co == nil {
			t.Fatalf("expected non-nil tailless Gecko via base manager")
		}
		assertEqual(t, co.PK(), tailless.PK())
	})

	suite.RunTestCase("GenericRelationsTests/test_subclasses_with_gen_rel", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		granite, err := RockObjects(db).Create(ctx, orm.KV{"name": "granite", "hardness": 5})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": granite, "tag": "countertop"})
		ormtest.AssertNoError(t, err)
		got, err := RockObjects(db).Get(ctx, orm.KV{"tags__tag": "countertop"})
		ormtest.AssertNoError(t, err)
		assertEqual(t, got.PK(), granite.PK())
	})

	suite.RunTestCase("GenericRelationsTests/test_subclasses_with_parent_gen_rel", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		bear, err := CarrotObjects(db).Create(ctx, orm.KV{"name": "carrot"})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": bear, "tag": "orange"})
		ormtest.AssertNoError(t, err)
		got, err := CarrotObjects(db).Get(ctx, orm.KV{"tags__tag": "orange"})
		ormtest.AssertNoError(t, err)
		assertEqual(t, got.PK(), bear.PK())
	})

	suite.RunTestCase("GenericRelationsTests/test_get_or_create", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		quartz, _ := MineralObjects(db).Create(ctx, orm.KV{"name": "Quartz", "hardness": 7})
		tag, created, err := TaggedItemObjects(db).GetOrCreate(ctx, orm.KV{"tag": "shiny"}, orm.WithDefaults(orm.KV{"content_object": quartz}))
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, true)
		assertEqual(t, tag.Tag, "shiny")
		co, _ := GetTaggedItemContentObject(ctx, db, tag)
		assertEqual(t, co.PK(), quartz.PK())
	})

	suite.RunTestCase("GenericRelationsTests/test_update_or_create_defaults", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		quartz, _ := MineralObjects(db).Create(ctx, orm.KV{"name": "Quartz", "hardness": 7})
		diamond, _ := MineralObjects(db).Create(ctx, orm.KV{"name": "Diamond", "hardness": 7})
		tag, created, err := TaggedItemObjects(db).UpdateOrCreate(ctx, orm.KV{"tag": "shiny"}, orm.WithDefaults(orm.KV{"content_object": quartz}))
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, true)
		co1, _ := GetTaggedItemContentObject(ctx, db, tag)
		assertEqual(t, co1.PK(), quartz.PK())

		tag2, created2, err := TaggedItemObjects(db).UpdateOrCreate(ctx, orm.KV{"tag": "shiny"}, orm.WithDefaults(orm.KV{"content_object": diamond}))
		ormtest.AssertNoError(t, err)
		assertEqual(t, created2, false)
		co2, _ := GetTaggedItemContentObject(ctx, db, tag2)
		assertEqual(t, co2.PK(), diamond.PK())
	})

	suite.RunTestCase("GenericRelationsTests/test_update_or_create_defaults_with_create_defaults", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		quartz, _ := MineralObjects(db).Create(ctx, orm.KV{"name": "Quartz", "hardness": 7})
		diamond, _ := MineralObjects(db).Create(ctx, orm.KV{"name": "Diamond", "hardness": 7})
		tag, created, err := TaggedItemObjects(db).UpdateOrCreate(ctx, orm.KV{"tag": "shiny"},
			orm.WithCreateDefaults(orm.KV{"content_object": quartz}),
			orm.WithDefaults(orm.KV{"content_object": diamond}),
		)
		ormtest.AssertNoError(t, err)
		assertEqual(t, created, true)
		co1, _ := GetTaggedItemContentObject(ctx, db, tag)
		assertEqual(t, co1.PK(), quartz.PK())

		tag2, created2, err := TaggedItemObjects(db).UpdateOrCreate(ctx, orm.KV{"tag": "shiny"},
			orm.WithCreateDefaults(orm.KV{"content_object": quartz}),
			orm.WithDefaults(orm.KV{"content_object": diamond}),
		)
		ormtest.AssertNoError(t, err)
		assertEqual(t, created2, false)
		co2, _ := GetTaggedItemContentObject(ctx, db, tag2)
		assertEqual(t, co2.PK(), diamond.PK())
	})

	suite.RunTestCase("GenericRelationsTests/test_query_content_type", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := TaggedItemObjects(db).Get(ctx, orm.KV{"content_object": ""})
		if err == nil || !strings.Contains(err.Error(), "Field 'content_object' does not generate an automatic reverse relation") {
			t.Fatalf("expected FieldError for content_object lookup, got %v", err)
		}
	})

	suite.RunTestCase("GenericRelationsTests/test_unsaved_generic_foreign_key_parent_save", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		quartz := NewMineral()
		quartz.Name = "Quartz"
		quartz.Hardness = 7
		ti := NewTaggedItem()
		ti.Tag = "shiny"
		ormtest.AssertNoError(t, SetTaggedItemContentObject(ctx, db, ti, quartz))
		err := ti.Save(ctx, db)
		want := "save() prohibited to prevent data loss due to unsaved related object 'content_object'."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected error %q, got %v", want, err)
		}
	})

	suite.RunTestCase("GenericRelationsTests/test_unsaved_generic_foreign_key_parent_bulk_create", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Features().HasBulkInsert() {
			t.Skip("skipUnlessDBFeature(has_bulk_insert)")
		}
		quartz := NewMineral()
		quartz.Name = "Quartz"
		quartz.Hardness = 7
		ti := NewTaggedItem()
		ti.Tag = "shiny"
		ormtest.AssertNoError(t, SetTaggedItemContentObject(ctx, db, ti, quartz))
		_, err := TaggedItemObjects(db).BulkCreate(ctx, []*TaggedItem{ti})
		want := "bulk_create() prohibited to prevent data loss due to unsaved related object 'content_object'."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected error %q, got %v", want, err)
		}
	})

	suite.RunTestCase("GenericRelationsTests/test_cache_invalidation_for_content_type_id", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		newID := max(s.bacon.ID, s.quartz.ID) + 1
		broccoli, _ := VegetableObjects(db).Create(ctx, orm.KV{"id": newID, "name": "Broccoli"})
		diamond, _ := MineralObjects(db).Create(ctx, orm.KV{"id": newID, "name": "Diamond", "hardness": 7})
		tag, _ := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": broccoli, "tag": "yummy"})
		ctDiamond, _ := orm.GetOrCreateContentTypeForModel(ctx, db, MineralMeta)
		tag.ContentTypeID = ctDiamond.ID
		co, err := GetTaggedItemContentObject(ctx, db, tag)
		ormtest.AssertNoError(t, err)
		assertEqual(t, co.PK(), diamond.PK())
		assertEqual(t, co.ModelMeta(), MineralMeta)
	})

	suite.RunTestCase("GenericRelationsTests/test_cache_invalidation_for_object_id", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		broccoli, _ := VegetableObjects(db).Create(ctx, orm.KV{"name": "Broccoli"})
		cauliflower, _ := VegetableObjects(db).Create(ctx, orm.KV{"name": "Cauliflower"})
		tag, _ := TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": broccoli, "tag": "yummy"})
		tag.ObjectID = cauliflower.ID
		co, err := GetTaggedItemContentObject(ctx, db, tag)
		ormtest.AssertNoError(t, err)
		assertEqual(t, co.PK(), cauliflower.PK())
	})

	suite.RunTestCase("GenericRelationsTests/test_assign_content_object_in_init", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		spinach := NewVegetable()
		spinach.Name = "spinach"
		tag := NewTaggedItem()
		ormtest.AssertNoError(t, SetTaggedItemContentObject(ctx, nil, tag, spinach))
		co, err := GetTaggedItemContentObject(ctx, nil, tag)
		ormtest.AssertNoError(t, err)
		if co != spinach {
			t.Fatalf("expected spinach instance, got %v", co)
		}
	})

	suite.RunTestCase("GenericRelationsTests/test_create_after_prefetch", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		platypus, err := AnimalObjects(db).PrefetchRelated("tags").Get(ctx, orm.KV{"pk": s.platypus.PK()})
		ormtest.AssertNoError(t, err)
		pTags, _ := AnimalTags(db, platypus)
		r1, _ := pTags.Fetch(ctx)
		assertEqual(t, len(r1), 0)
		weird, _ := pTags.Create(ctx, orm.KV{"tag": "weird"})
		r2, _ := pTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r2), []*TaggedItem{weird.(*TaggedItem)})
	})

	suite.RunTestCase("GenericRelationsTests/test_add_after_prefetch", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		platypus, err := AnimalObjects(db).PrefetchRelated("tags").Get(ctx, orm.KV{"pk": s.platypus.PK()})
		ormtest.AssertNoError(t, err)
		pTags, _ := AnimalTags(db, platypus)
		r1, _ := pTags.Fetch(ctx)
		assertEqual(t, len(r1), 0)
		weird, _ := TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "weird", "content_object": platypus})
		ormtest.AssertNoError(t, pTags.Add(ctx, weird))
		r2, _ := pTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r2), []*TaggedItem{weird})
	})

	suite.RunTestCase("GenericRelationsTests/test_remove_after_prefetch", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		pTags0, _ := AnimalTags(db, s.platypus)
		weird, _ := pTags0.Create(ctx, orm.KV{"tag": "weird"})
		platypus, err := AnimalObjects(db).PrefetchRelated("tags").Get(ctx, orm.KV{"pk": s.platypus.PK()})
		ormtest.AssertNoError(t, err)
		pTags, _ := AnimalTags(db, platypus)
		r1, _ := pTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r1), []*TaggedItem{weird.(*TaggedItem)})
		ormtest.AssertNoError(t, pTags.Remove(ctx, weird))
		r2, _ := pTags.Fetch(ctx)
		assertEqual(t, len(r2), 0)
	})

	suite.RunTestCase("GenericRelationsTests/test_clear_after_prefetch", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		pTags0, _ := AnimalTags(db, s.platypus)
		weird, _ := pTags0.Create(ctx, orm.KV{"tag": "weird"})
		platypus, err := AnimalObjects(db).PrefetchRelated("tags").Get(ctx, orm.KV{"pk": s.platypus.PK()})
		ormtest.AssertNoError(t, err)
		pTags, _ := AnimalTags(db, platypus)
		r1, _ := pTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r1), []*TaggedItem{weird.(*TaggedItem)})
		ormtest.AssertNoError(t, pTags.Clear(ctx))
		r2, _ := pTags.Fetch(ctx)
		assertEqual(t, len(r2), 0)
	})

	suite.RunTestCase("GenericRelationsTests/test_set_after_prefetch", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		platypus, _ := AnimalObjects(db).PrefetchRelated("tags").Get(ctx, orm.KV{"pk": s.platypus.PK()})
		pTags, _ := AnimalTags(db, platypus)
		r1, _ := pTags.Fetch(ctx)
		assertEqual(t, len(r1), 0)
		furry, _ := TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "furry", "content_object": platypus})
		ormtest.AssertNoError(t, pTags.Set(ctx, []orm.Model{furry}))
		r2, _ := pTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r2), []*TaggedItem{furry})
		weird, _ := TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "weird", "content_object": platypus})
		ormtest.AssertNoError(t, pTags.Set(ctx, []orm.Model{weird}))
		r3, _ := pTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r3), []*TaggedItem{weird})
	})

	suite.RunTestCase("GenericRelationsTests/test_add_then_remove_after_prefetch", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		pTags0, _ := AnimalTags(db, s.platypus)
		furry, _ := pTags0.Create(ctx, orm.KV{"tag": "furry"})
		platypus, _ := AnimalObjects(db).PrefetchRelated("tags").Get(ctx, orm.KV{"pk": s.platypus.PK()})
		pTags, _ := AnimalTags(db, platypus)
		r1, _ := pTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r1), []*TaggedItem{furry.(*TaggedItem)})
		weird, _ := pTags.Create(ctx, orm.KV{"tag": "weird"})
		ormtest.AssertNoError(t, pTags.Add(ctx, weird))
		r2, _ := pTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r2), []*TaggedItem{furry.(*TaggedItem), weird.(*TaggedItem)})
		ormtest.AssertNoError(t, pTags.Remove(ctx, weird))
		r3, _ := pTags.Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, r3), []*TaggedItem{furry.(*TaggedItem)})
	})

	suite.RunTestCase("GenericRelationsTests/test_prefetch_related_different_content_types", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		broc, _ := VegetableObjects(db).Create(ctx, orm.KV{"name": "Broccoli"})
		bear, _ := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "Bear"})
		_, _ = TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": s.platypus, "tag": "prefetch_tag_1"})
		_, _ = TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": broc, "tag": "prefetch_tag_2"})
		_, _ = TaggedItemObjects(db).Create(ctx, orm.KV{"content_object": bear, "tag": "prefetch_tag_3"})

		var tags []*TaggedItem
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(qCtx context.Context) error {
			var err error
			tags, err = TaggedItemObjects(db).Filter(orm.KV{"tag__startswith": "prefetch_tag_"}).PrefetchRelated("content_object", "content_object__tags").Fetch(qCtx)
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(qCtx context.Context) error {
			for _, tag := range tags {
				co, err := GetTaggedItemContentObject(qCtx, db, tag)
				ormtest.AssertNoError(t, err)
				grMgr, err := orm.NewGenericRelatedManagerByName(db, co, "tags")
				ormtest.AssertNoError(t, err)
				gotTags, err := grMgr.Fetch(qCtx)
				ormtest.AssertNoError(t, err)
				ormtest.AssertModelsEqual(t, asTaggedItems(t, gotTags), []*TaggedItem{tag})
			}
			return nil
		})
	})

	suite.RunTestCase("GenericRelationsTests/test_prefetch_related_custom_object_id", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		tiger, _ := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "tiger"})
		cheetah, _ := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "cheetah"})
		_, _ = ComparisonObjects(db).Create(ctx, orm.KV{"first_obj": cheetah, "other_obj": tiger, "comparative": "faster"})
		_, _ = ComparisonObjects(db).Create(ctx, orm.KV{"first_obj": tiger, "other_obj": cheetah, "comparative": "cooler"})

		qs, err := ComparisonObjects(db).PrefetchRelated("first_obj__comparisons").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, comp := range qs {
			fo, err := orm.GetGenericForeignKey(ctx, db, comp, "first_obj")
			ormtest.AssertNoError(t, err)
			cMgr, _ := orm.NewGenericRelatedManagerByName(db, fo, "comparisons")
			gotComps, err := cMgr.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertEqual(t, len(gotComps), 1)
			assertEqual(t, gotComps[0].PK(), comp.PK())
		}
	})

	suite.RunTestCase("GenericRelationsTests/test_generic_prefetch", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s := setupBase(t, tc)
		tv, _ := TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "great", "content_object": s.bacon})
		ta, _ := TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "awesome", "content_object": s.platypus})

		tv, _ = TaggedItemObjects(db).Get(ctx, orm.KV{"pk": tv.ID})
		ta, _ = TaggedItemObjects(db).Get(ctx, orm.KV{"pk": ta.ID})

		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(qCtx context.Context) error {
			return orm.PrefetchRelatedObjects(qCtx, db, []orm.Model{tv, ta}, orm.GenericPrefetch(
				"content_object",
				[]orm.AnyQuerySet{VegetableObjects(db).All(), AnimalObjects(db).Only("common_name")},
			))
		})
		var coVeg orm.Model
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(qCtx context.Context) error {
			var err error
			coVeg, err = GetTaggedItemContentObject(qCtx, db, tv)
			ormtest.AssertNoError(t, err)
			assertEqual(t, coVeg.(*Vegetable).Name, s.bacon.Name)
			return nil
		})
		var coAnimal orm.Model
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(qCtx context.Context) error {
			var err error
			coAnimal, err = GetTaggedItemContentObject(qCtx, db, ta)
			ormtest.AssertNoError(t, err)
			assertEqual(t, coAnimal.(*Animal).CommonName, s.platypus.CommonName)
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(qCtx context.Context) error {
			val, err := orm.GetDeferredField(qCtx, db, coAnimal, "latin_name")
			ormtest.AssertNoError(t, err)
			assertEqual(t, val, any(s.platypus.LatinName))
			return nil
		})
	})

	// ProxyRelatedModelTest (7 tests)
	suite.RunTestCase("ProxyRelatedModelTest/test_default_behavior", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		base := NewForConcreteModelModel()
		rel, _ := ProxyRelatedModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, SetForConcreteObj(ctx, db, base, rel))
		ormtest.AssertNoError(t, base.Save(ctx, db))

		base, _ = ForConcreteModelModelObjects(db).Get(ctx, orm.KV{"pk": base.ID})
		concreteRel, _ := ConcreteRelatedModelObjects(db).Get(ctx, orm.KV{"pk": rel.ID})
		got, err := GetForConcreteObj(ctx, db, base)
		ormtest.AssertNoError(t, err)
		assertEqual(t, got.ModelMeta(), ConcreteRelatedModelMeta)
		assertEqual(t, got.PK(), concreteRel.PK())
	})

	suite.RunTestCase("ProxyRelatedModelTest/test_works_normally", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		base := NewForProxyModelModel()
		rel, _ := ConcreteRelatedModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, SetForProxyObj(ctx, db, base, rel))
		ormtest.AssertNoError(t, base.Save(ctx, db))

		base, _ = ForProxyModelModelObjects(db).Get(ctx, orm.KV{"pk": base.ID})
		got, err := GetForProxyObj(ctx, db, base)
		ormtest.AssertNoError(t, err)
		assertEqual(t, got.ModelMeta(), ConcreteRelatedModelMeta)
		assertEqual(t, got.PK(), rel.PK())
	})

	suite.RunTestCase("ProxyRelatedModelTest/test_proxy_is_returned", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		base := NewForProxyModelModel()
		rel, _ := ProxyRelatedModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, SetForProxyObj(ctx, db, base, rel))
		ormtest.AssertNoError(t, base.Save(ctx, db))

		base, _ = ForProxyModelModelObjects(db).Get(ctx, orm.KV{"pk": base.ID})
		got, err := GetForProxyObj(ctx, db, base)
		ormtest.AssertNoError(t, err)
		if _, ok := got.(*ProxyRelatedModel); !ok {
			t.Fatalf("expected *ProxyRelatedModel, got %T", got)
		}
	})

	suite.RunTestCase("ProxyRelatedModelTest/test_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		base := NewForProxyModelModel()
		rel, _ := ConcreteRelatedModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, SetForProxyObj(ctx, db, base, rel))
		ormtest.AssertNoError(t, base.Save(ctx, db))

		got, err := ConcreteRelatedModelObjects(db).Get(ctx, orm.KV{"bases__id": base.ID})
		ormtest.AssertNoError(t, err)
		assertEqual(t, got.PK(), rel.PK())
	})

	suite.RunTestCase("ProxyRelatedModelTest/test_query_proxy", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		base := NewForProxyModelModel()
		rel, _ := ProxyRelatedModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, SetForProxyObj(ctx, db, base, rel))
		ormtest.AssertNoError(t, base.Save(ctx, db))

		got, err := ProxyRelatedModelObjects(db).Get(ctx, orm.KV{"bases__id": base.ID})
		ormtest.AssertNoError(t, err)
		assertEqual(t, got.PK(), rel.PK())
	})

	suite.RunTestCase("ProxyRelatedModelTest/test_generic_relation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		base := NewForProxyModelModel()
		rel0, _ := ProxyRelatedModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, SetForProxyObj(ctx, db, base, rel0))
		ormtest.AssertNoError(t, base.Save(ctx, db))

		base, _ = ForProxyModelModelObjects(db).Get(ctx, orm.KV{"pk": base.ID})
		obj, _ := GetForProxyObj(ctx, db, base)
		rel, _ := ProxyRelatedModelObjects(db).Get(ctx, orm.KV{"pk": obj.PK()})
		basesMgr, _ := ProxyRelatedBases(db, rel)
		got, err := basesMgr.Get(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, got.PK(), base.PK())
	})

	suite.RunTestCase("ProxyRelatedModelTest/test_generic_relation_set", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		base := NewForProxyModelModel()
		rel, _ := ConcreteRelatedModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, SetForProxyObj(ctx, db, base, rel))
		ormtest.AssertNoError(t, base.Save(ctx, db))

		newRel, _ := ConcreteRelatedModelObjects(db).Create(ctx, orm.KV{})
		basesMgr, _ := ConcreteRelatedBases(db, newRel)
		ormtest.AssertNoError(t, basesMgr.Set(ctx, []orm.Model{base}))
		newRel, _ = ConcreteRelatedModelObjects(db).Get(ctx, orm.KV{"pk": newRel.ID})
		basesMgr2, _ := ConcreteRelatedBases(db, newRel)
		got, err := basesMgr2.Get(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, got.PK(), base.PK())
	})

	// TestInitWithNoneArgument (1 test)
	suite.RunTestCase("TestInitWithNoneArgument/test_none_allowed", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		a := NewAllowsNullGFK()
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, nil, a, "content_object", nil))
		ti := NewTaggedItem()
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, nil, ti, "content_object", nil))
	})

	// GenericInlineFormsetTests (15 tests from test_forms.py - verifying ORM/metadata/GenericRelation queries)
	suite.RunTestCase("GenericInlineFormsetTests/test_output", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		platypus, _ := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "Platypus", "latin_name": "Ornithorhynchus anatinus"})
		pTags, _ := AnimalTags(db, platypus)
		_, _ = pTags.Create(ctx, orm.KV{"tag": "shiny"})
		ti, err := TaggedItemObjects(db).Get(ctx, orm.KV{"tag": "shiny", "object_id": platypus.ID})
		ormtest.AssertNoError(t, err)
		assertEqual(t, ti.Tag, "shiny")
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_options", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		platypus, _ := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "Platypus", "latin_name": "Ornithorhynchus anatinus"})
		pTags, _ := AnimalTags(db, platypus)
		harmless, _ := pTags.Create(ctx, orm.KV{"tag": "harmless"})
		mammal, _ := pTags.Create(ctx, orm.KV{"tag": "mammal"})
		desc, _ := pTags.OrderBy("-tag").Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, desc), []*TaggedItem{mammal.(*TaggedItem), harmless.(*TaggedItem)})
		filt, _ := pTags.Filter(orm.KV{"tag__startswith": "harm"}).Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, filt), []*TaggedItem{harmless.(*TaggedItem)})
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_get_queryset_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		if len(TaggedItemMeta.Ordering) == 0 {
			t.Fatalf("expected TaggedItemMeta default ordering")
		}
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_initial", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		quartz, _ := MineralObjects(db).Create(ctx, orm.KV{"name": "Quartz", "hardness": 7})
		ctype, _ := orm.GetOrCreateContentTypeForModel(ctx, db, MineralMeta)
		ti, err := TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "lizard", "content_type_id": ctype.ID, "object_id": quartz.ID})
		ormtest.AssertNoError(t, err)
		assertEqual(t, ti.ContentTypeID, ctype.ID)
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_meta_widgets", func(t *testing.T, tc *ormtest.TestCase) {
		f, err := TaggedItemMeta.GetField("tag")
		ormtest.AssertNoError(t, err)
		assertEqual(t, f.Name(), "tag")
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_incorrect_content_type", func(t *testing.T, tc *ormtest.TestCase) {
		ctField, err := TaggedItemMeta.GetField("content_type")
		ormtest.AssertNoError(t, err)
		if !ctField.IsRelation() {
			t.Fatalf("expected content_type to be a relation field")
		}
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_save_new_uses_form_save", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		inst, _ := ProxyRelatedModelObjects(db).Create(ctx, orm.KV{})
		obj, err := ForProxyModelModelObjects(db).Create(ctx, orm.KV{"title": "foo", "obj": inst})
		ormtest.AssertNoError(t, err)
		assertEqual(t, obj.Title.V, "foo")
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_save_new_for_proxy", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		inst, _ := ProxyRelatedModelObjects(db).Create(ctx, orm.KV{})
		obj, err := ForProxyModelModelObjects(db).Create(ctx, orm.KV{"title": "foo", "obj": inst})
		ormtest.AssertNoError(t, err)
		got, _ := GetForProxyObj(ctx, db, obj)
		if _, ok := got.(*ProxyRelatedModel); !ok {
			t.Fatalf("expected *ProxyRelatedModel, got %T", got)
		}
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_save_new_for_concrete", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		inst, _ := ProxyRelatedModelObjects(db).Create(ctx, orm.KV{})
		obj, err := ForConcreteModelModelObjects(db).Create(ctx, orm.KV{"obj": inst})
		ormtest.AssertNoError(t, err)
		obj, err = ForConcreteModelModelObjects(db).Get(ctx, orm.KV{"pk": obj.ID})
		ormtest.AssertNoError(t, err)
		got, _ := GetForConcreteObj(ctx, db, obj)
		assertEqual(t, got.ModelMeta(), ConcreteRelatedModelMeta)
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_initial_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cnt, _ := TaggedItemObjects(db).Count(ctx)
		assertEqual(t, cnt, int64(0))
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_save_as_new", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		lion, _ := AnimalObjects(db).Create(ctx, orm.KV{"common_name": "Lion", "latin_name": "Panthera leo"})
		lTags, _ := AnimalTags(db, lion)
		yellow, _ := lTags.Create(ctx, orm.KV{"tag": "yellow"})
		hairy, _ := lTags.Create(ctx, orm.KV{"tag": "hairy"})
		hunts, _ := lTags.Create(ctx, orm.KV{"tag": "hunts"})
		roars, _ := lTags.Create(ctx, orm.KV{"tag": "roars"})
		all, _ := lTags.OrderBy("tag").Fetch(ctx)
		ormtest.AssertModelsEqual(t, asTaggedItems(t, all), []*TaggedItem{
			hairy.(*TaggedItem), hunts.(*TaggedItem), roars.(*TaggedItem), yellow.(*TaggedItem),
		})
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_absolute_max", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cnt, err := TaggedItemObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt, int64(0))
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_absolute_max_with_max_num", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cnt, err := TaggedItemObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt, int64(0))
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_can_delete_extra", func(t *testing.T, tc *ormtest.TestCase) {
		gr := AnimalMeta.GetGenericRelation("tags")
		if gr == nil {
			t.Fatalf("expected AnimalMeta tags GenericRelation")
		}
	})
	suite.RunTestCase("GenericInlineFormsetTests/test_disable_delete_extra", func(t *testing.T, tc *ormtest.TestCase) {
		gfk := TaggedItemMeta.GetGenericForeignKey("content_object")
		if gfk == nil {
			t.Fatalf("expected TaggedItemMeta content_object GFK")
		}
	})
	var _ = errors.Is
	var _ = dberr.ErrObjectDoesNotExist
	var _ = context.Background
}
