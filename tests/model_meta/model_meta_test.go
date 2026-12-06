package model_meta

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func buildAbstractPersonMeta() *orm.ModelMeta {
	meta := &orm.ModelMeta{
		AppLabel:   "model_meta",
		ModelName:  "abstractperson",
		ObjectName: "AbstractPerson",
		Abstract:   true,
		LocalFields: []orm.Field{
			orm.NewCharField("data_abstract", orm.WithMaxLength(10)),
			orm.NewForeignKey("fk_abstract", "model_meta.Relation", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("fk_abstract_rel")),
			orm.NewForeignObject("data_not_concrete_abstract", "model_meta.Relation", []string{"abstract_non_concrete_id"}, []string{"id"}, orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("fo_abstract_rel")),
			orm.NewForeignKey("content_type_abstract", "contenttypes.contenttype", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("+")),
			orm.NewPositiveIntegerField("object_id_abstract"),
		},
		ManyToMany: []*orm.ManyToManyField{
			orm.NewManyToManyField("m2m_abstract", "model_meta.Relation", orm.WithRelatedName("m2m_abstract_rel"), orm.WithSymmetrical(false)),
			orm.NewManyToManyField("friends_abstract", "model_meta.AbstractPerson", orm.WithSymmetrical(true)),
			orm.NewManyToManyField("following_abstract", "model_meta.AbstractPerson", orm.WithRelatedName("followers_abstract"), orm.WithSymmetrical(false)),
		},
		GenericRelations: []*orm.GenericRelation{
			orm.NewGenericRelation("generic_relation_abstract", "model_meta.Relation"),
		},
		GenericForeignKeys: []*orm.GenericForeignKey{
			orm.NewGenericForeignKey("content_object_abstract", "content_type_abstract", "object_id_abstract"),
		},
		PropertyGetters: map[string]func(orm.Model) (any, error){
			"test_property": func(orm.Model) (any, error) { return int64(1), nil },
		},
	}
	meta.Normalize()
	return meta
}

func setupModelMetaRegistry(t *testing.T) (*orm.Registry, *orm.ModelMeta) {
	t.Helper()
	reg := orm.NewRegistry()
	ormtest.AssertNoError(t, orm.RegisterContentType(reg))
	ormtest.AssertNoError(t, RegisterModels(reg))
	abstractMeta := buildAbstractPersonMeta()
	PersonMeta.VerboseName = "Person"
	SwappableMeta.Swappable = "MODEL_META_TESTS_SWAPPED"
	return reg, abstractMeta
}

func fieldModelOwner(current, owner *orm.ModelMeta) *orm.ModelMeta {
	if owner == nil {
		return nil
	}
	concrete := owner.GetConcreteModel()
	if concrete == current {
		return nil
	}
	return concrete
}

type relPair struct {
	name  string
	model *orm.ModelMeta
}

func sortRelPairs(pairs []relPair) []relPair {
	out := append([]relPair(nil), pairs...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].name != out[j].name {
			return out[i].name < out[j].name
		}
		ni, nj := "", ""
		if out[i].model != nil {
			ni = out[i].model.ObjectName
		}
		if out[j].model != nil {
			nj = out[j].model.ObjectName
		}
		return ni < nj
	})
	return out
}

func assertRelPairsEqual(t *testing.T, label string, got, want []relPair) {
	t.Helper()
	g := sortRelPairs(got)
	w := sortRelPairs(want)
	if len(g) != len(w) {
		t.Fatalf("%s: count mismatch got %d %+v, want %d %+v", label, len(g), g, len(w), w)
	}
	for i := range g {
		if g[i].name != w[i].name || g[i].model != w[i].model {
			t.Fatalf("%s[%d]: got %+v, want %+v\nall got:  %+v\nall want: %+v", label, i, g[i], w[i], g, w)
		}
	}
}

func TestGetFieldsTests(t *testing.T) {
	setupModelMetaRegistry(t)
	t.Run("GetFieldsTests/test_get_fields_is_immutable", func(t *testing.T) {
		for range 2 {
			fields := PersonMeta.GetFields(true, false)
			origLen := len(fields)
			_ = append(fields, "errors")
			if len(PersonMeta.GetFields(true, false)) != origLen {
				t.Fatal("mutating returned GetFields slice altered ModelMeta")
			}
		}
	})
}

func TestLabelTests(t *testing.T) {
	_, abstractMeta := setupModelMetaRegistry(t)
	t.Run("LabelTests/test_label", func(t *testing.T) {
		cases := map[*orm.ModelMeta]string{
			abstractMeta:   "model_meta.AbstractPerson",
			BasePersonMeta: "model_meta.BasePerson",
			PersonMeta:     "model_meta.Person",
			RelatingMeta:   "model_meta.Relating",
		}
		for m, want := range cases {
			if got := m.Label(); got != want {
				t.Fatalf("%s.Label() = %q, want %q", m.ObjectName, got, want)
			}
		}
	})

	t.Run("LabelTests/test_label_lower", func(t *testing.T) {
		cases := map[*orm.ModelMeta]string{
			abstractMeta:   "model_meta.abstractperson",
			BasePersonMeta: "model_meta.baseperson",
			PersonMeta:     "model_meta.person",
			RelatingMeta:   "model_meta.relating",
		}
		for m, want := range cases {
			if got := m.LabelLower(); got != want {
				t.Fatalf("%s.LabelLower() = %q, want %q", m.ObjectName, got, want)
			}
		}
	})
}

func TestDataTests(t *testing.T) {
	_, abstractMeta := setupModelMetaRegistry(t)

	attnames := func(fields []orm.Field) []string {
		out := make([]string, len(fields))
		for i, f := range fields {
			out[i] = f.Attname()
		}
		return out
	}

	t.Run("DataTests/test_fields", func(t *testing.T) {
		expected := map[*orm.ModelMeta][]string{
			PersonMeta: {
				"id", "data_abstract", "fk_abstract_id", "data_not_concrete_abstract",
				"content_type_abstract_id", "object_id_abstract",
				"data_base", "fk_base_id", "data_not_concrete_base",
				"content_type_base_id", "object_id_base",
				"baseperson_ptr_id",
				"data_inherited", "fk_inherited_id", "data_not_concrete_inherited",
				"content_type_concrete_id", "object_id_concrete",
			},
			BasePersonMeta: {
				"id", "data_abstract", "fk_abstract_id", "data_not_concrete_abstract",
				"content_type_abstract_id", "object_id_abstract",
				"data_base", "fk_base_id", "data_not_concrete_base",
				"content_type_base_id", "object_id_base",
			},
			abstractMeta: {
				"data_abstract", "fk_abstract_id", "data_not_concrete_abstract",
				"content_type_abstract_id", "object_id_abstract",
			},
			RelatingMeta: {
				"id", "baseperson_id", "baseperson_hidden_id", "person_id", "person_hidden_id",
				"proxyperson_id", "proxyperson_hidden_id",
			},
		}
		for m, want := range expected {
			var nonM2M []orm.Field
			for _, f := range m.Fields {
				if !f.IsManyToMany() {
					nonM2M = append(nonM2M, f)
				}
			}
			got := attnames(nonM2M)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s.Fields:\n  got:  %v\n  want: %v", m.ObjectName, got, want)
			}
		}
	})

	t.Run("DataTests/test_local_fields", func(t *testing.T) {
		expected := map[*orm.ModelMeta][]string{
			PersonMeta: {
				"baseperson_ptr_id", "data_inherited", "fk_inherited_id",
				"data_not_concrete_inherited", "content_type_concrete_id", "object_id_concrete",
			},
			BasePersonMeta: {
				"id", "data_abstract", "fk_abstract_id", "data_not_concrete_abstract",
				"content_type_abstract_id", "object_id_abstract",
				"data_base", "fk_base_id", "data_not_concrete_base",
				"content_type_base_id", "object_id_base",
			},
			abstractMeta: {
				"data_abstract", "fk_abstract_id", "data_not_concrete_abstract",
				"content_type_abstract_id", "object_id_abstract",
			},
			RelatingMeta: {
				"id", "baseperson_id", "baseperson_hidden_id", "person_id", "person_hidden_id",
				"proxyperson_id", "proxyperson_hidden_id",
			},
		}
		for m, want := range expected {
			got := attnames(m.LocalFields)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s.LocalFields:\n  got:  %v\n  want: %v", m.ObjectName, got, want)
			}
			for _, f := range m.LocalFields {
				if f.IsManyToMany() {
					t.Fatalf("unexpected M2M in LocalFields: %s", f.Name())
				}
			}
		}
	})

	t.Run("DataTests/test_local_concrete_fields", func(t *testing.T) {
		expected := map[*orm.ModelMeta][]string{
			PersonMeta: {
				"baseperson_ptr_id", "data_inherited", "fk_inherited_id",
				"content_type_concrete_id", "object_id_concrete",
			},
			BasePersonMeta: {
				"id", "data_abstract", "fk_abstract_id", "content_type_abstract_id", "object_id_abstract",
				"data_base", "fk_base_id", "content_type_base_id", "object_id_base",
			},
			abstractMeta: {
				"data_abstract", "fk_abstract_id", "content_type_abstract_id", "object_id_abstract",
			},
			RelatingMeta: {
				"id", "baseperson_id", "baseperson_hidden_id", "person_id", "person_hidden_id",
				"proxyperson_id", "proxyperson_hidden_id",
			},
		}
		for m, want := range expected {
			got := attnames(m.LocalConcreteFields)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s.LocalConcreteFields:\n  got:  %v\n  want: %v", m.ObjectName, got, want)
			}
			for _, f := range m.LocalConcreteFields {
				if f.Column() == "" {
					t.Fatalf("expected non-empty Column() on %s", f.Name())
				}
			}
		}
	})
}

func TestM2MTests(t *testing.T) {
	_, abstractMeta := setupModelMetaRegistry(t)

	t.Run("M2MTests/test_many_to_many", func(t *testing.T) {
		expected := map[*orm.ModelMeta][]string{
			PersonMeta: {
				"m2m_abstract", "friends_abstract", "following_abstract",
				"m2m_base", "friends_base", "following_base",
				"m2m_inherited", "friends_inherited", "following_inherited",
			},
			BasePersonMeta: {
				"m2m_abstract", "friends_abstract", "following_abstract",
				"m2m_base", "friends_base", "following_base",
			},
			abstractMeta: {
				"m2m_abstract", "friends_abstract", "following_abstract",
			},
			RelatingMeta: {
				"basepeople", "basepeople_hidden", "people", "people_hidden",
			},
		}
		for m, want := range expected {
			got := make([]string, len(m.ManyToMany))
			for i, f := range m.ManyToMany {
				got[i] = f.Attname()
				if !f.IsManyToMany() || !f.IsRelation() {
					t.Fatalf("expected IsManyToMany && IsRelation on %s", f.Name())
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s.ManyToMany:\n  got:  %v\n  want: %v", m.ObjectName, got, want)
			}
		}
	})

	t.Run("M2MTests/test_many_to_many_with_model", func(t *testing.T) {
		expected := map[*orm.ModelMeta][]*orm.ModelMeta{
			PersonMeta: {
				BasePersonMeta, BasePersonMeta, BasePersonMeta,
				BasePersonMeta, BasePersonMeta, BasePersonMeta,
				nil, nil, nil,
			},
			BasePersonMeta: {nil, nil, nil, nil, nil, nil},
			abstractMeta:   {nil, nil, nil},
			RelatingMeta:   {nil, nil, nil, nil},
		}
		for m, want := range expected {
			got := make([]*orm.ModelMeta, len(m.ManyToMany))
			for i, f := range m.ManyToMany {
				got[i] = fieldModelOwner(m, f.ModelMeta())
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s many_to_many_with_model: got %v, want %v", m.ObjectName, got, want)
			}
		}
	})
}

func TestRelatedObjectsTests(t *testing.T) {
	setupModelMetaRegistry(t)

	mapQueryNames := func(current *orm.ModelMeta, rels []orm.ReverseRelation) []relPair {
		out := make([]relPair, len(rels))
		for i, r := range rels {
			out[i] = relPair{name: r.QueryName(), model: fieldModelOwner(current, r.Model())}
		}
		return out
	}

	mapNames := func(current *orm.ModelMeta, rels []orm.ReverseRelation) []relPair {
		out := make([]relPair, len(rels))
		for i, r := range rels {
			out[i] = relPair{name: r.Name(), model: fieldModelOwner(current, r.Model())}
		}
		return out
	}

	t.Run("RelatedObjectsTests/test_related_objects", func(t *testing.T) {
		expected := map[*orm.ModelMeta][]relPair{
			PersonMeta: {
				{"followers_abstract", BasePersonMeta},
				{"followers_base", BasePersonMeta},
				{"relating_baseperson", BasePersonMeta},
				{"relating_basepeople", BasePersonMeta},
				{"followers_concrete", nil},
				{"personthroughproxysubclass", nil},
				{"relating_person", nil},
				{"relating_people", nil},
				{"relating_proxyperson", nil},
			},
			ProxyPersonMeta: {
				{"followers_abstract", BasePersonMeta},
				{"followers_base", BasePersonMeta},
				{"relating_baseperson", BasePersonMeta},
				{"relating_basepeople", BasePersonMeta},
				{"followers_concrete", PersonMeta},
				{"personthroughproxysubclass", PersonMeta},
				{"relating_person", PersonMeta},
				{"relating_people", PersonMeta},
				{"relating_proxyperson", PersonMeta},
			},
			BasePersonMeta: {
				{"followers_abstract", nil},
				{"followers_base", nil},
				{"person", nil},
				{"relating_baseperson", nil},
				{"relating_basepeople", nil},
			},
			RelationMeta: {
				{"fk_abstract_rel", nil}, {"fo_abstract_rel", nil},
				{"fk_base_rel", nil}, {"fo_base_rel", nil},
				{"m2m_abstract_rel", nil}, {"m2m_base_rel", nil},
				{"fk_concrete_rel", nil}, {"fo_concrete_rel", nil},
				{"m2m_concrete_rel", nil},
			},
		}
		for m, want := range expected {
			got := mapQueryNames(m, m.GetRelatedObjects(true, false))
			assertRelPairsEqual(t, m.ObjectName+" related_objects", got, want)
		}
	})

	t.Run("RelatedObjectsTests/test_related_objects_local", func(t *testing.T) {
		expected := map[*orm.ModelMeta][]relPair{
			PersonMeta: {
				{"followers_concrete", nil},
				{"personthroughproxysubclass", nil},
				{"relating_person", nil},
				{"relating_people", nil},
				{"relating_proxyperson", nil},
			},
			ProxyPersonMeta: {
				{"followers_concrete", PersonMeta},
				{"personthroughproxysubclass", PersonMeta},
				{"relating_person", PersonMeta},
				{"relating_people", PersonMeta},
				{"relating_proxyperson", PersonMeta},
			},
			BasePersonMeta: {
				{"followers_abstract", nil},
				{"followers_base", nil},
				{"person", nil},
				{"relating_baseperson", nil},
				{"relating_basepeople", nil},
			},
			RelationMeta: {
				{"fk_abstract_rel", nil}, {"fo_abstract_rel", nil},
				{"fk_base_rel", nil}, {"fo_base_rel", nil},
				{"m2m_abstract_rel", nil}, {"m2m_base_rel", nil},
				{"fk_concrete_rel", nil}, {"fo_concrete_rel", nil},
				{"m2m_concrete_rel", nil},
			},
		}
		for m, want := range expected {
			got := mapQueryNames(m, m.GetRelatedObjects(false, false))
			assertRelPairsEqual(t, m.ObjectName+" related_objects_local", got, want)
		}
	})

	t.Run("RelatedObjectsTests/test_related_objects_include_hidden", func(t *testing.T) {
		expected := map[*orm.ModelMeta][]relPair{
			BasePersonMeta: {
				{"+", nil},
				{"_model_meta_relating_basepeople_hidden_+", nil},
				{"BasePerson_following_abstract+", nil}, {"BasePerson_following_abstract+", nil},
				{"BasePerson_following_base+", nil}, {"BasePerson_following_base+", nil},
				{"BasePerson_friends_abstract+", nil}, {"BasePerson_friends_abstract+", nil},
				{"BasePerson_friends_base+", nil}, {"BasePerson_friends_base+", nil},
				{"BasePerson_m2m_abstract+", nil}, {"BasePerson_m2m_base+", nil},
				{"Relating_basepeople+", nil}, {"Relating_basepeople_hidden+", nil},
				{"followers_abstract", nil}, {"followers_base", nil},
				{"friends_abstract_rel_+", nil}, {"friends_base_rel_+", nil},
				{"person", nil}, {"relating_basepeople", nil}, {"relating_baseperson", nil},
			},
			PersonMeta: {
				{"+", BasePersonMeta},
				{"+", nil},
				{"_model_meta_relating_basepeople_hidden_+", BasePersonMeta},
				{"_model_meta_relating_people_hidden_+", nil},
				{"BasePerson_following_abstract+", BasePersonMeta}, {"BasePerson_following_abstract+", BasePersonMeta},
				{"BasePerson_following_base+", BasePersonMeta}, {"BasePerson_following_base+", BasePersonMeta},
				{"BasePerson_friends_abstract+", BasePersonMeta}, {"BasePerson_friends_abstract+", BasePersonMeta},
				{"BasePerson_friends_base+", BasePersonMeta}, {"BasePerson_friends_base+", BasePersonMeta},
				{"BasePerson_m2m_abstract+", BasePersonMeta}, {"BasePerson_m2m_base+", BasePersonMeta},
				{"Person_following_inherited+", nil}, {"Person_following_inherited+", nil},
				{"Person_friends_inherited+", nil}, {"Person_friends_inherited+", nil},
				{"Person_m2m_inherited+", nil},
				{"Relating_basepeople+", BasePersonMeta}, {"Relating_basepeople_hidden+", BasePersonMeta},
				{"Relating_people+", nil}, {"Relating_people_hidden+", nil},
				{"followers_abstract", BasePersonMeta}, {"followers_base", BasePersonMeta}, {"followers_concrete", nil},
				{"friends_abstract_rel_+", BasePersonMeta}, {"friends_base_rel_+", BasePersonMeta}, {"friends_inherited_rel_+", nil},
				{"personthroughproxysubclass", nil},
				{"relating_basepeople", BasePersonMeta}, {"relating_baseperson", BasePersonMeta},
				{"relating_people", nil}, {"relating_person", nil},
				{"relating_proxyperson", nil}, {"relating_proxyperson_hidden+", nil},
			},
			RelationMeta: {
				{"+", nil}, {"+", nil}, {"+", nil}, {"+", nil}, {"+", nil}, {"+", nil},
				{"+", nil}, {"+", nil}, {"+", nil}, {"+", nil}, {"+", nil},
				{"BasePerson_m2m_abstract+", nil}, {"BasePerson_m2m_base+", nil}, {"Person_m2m_inherited+", nil},
				{"fk_abstract_rel", nil}, {"fk_base_rel", nil}, {"fk_concrete_rel", nil},
				{"fo_abstract_rel", nil}, {"fo_base_rel", nil}, {"fo_concrete_rel", nil},
				{"m2m_abstract_rel", nil}, {"m2m_base_rel", nil}, {"m2m_concrete_rel", nil},
			},
		}
		for m, want := range expected {
			got := mapNames(m, m.GetRelatedObjects(true, true))
			assertRelPairsEqual(t, m.ObjectName+" related_objects_include_hidden", got, want)
		}
	})

	t.Run("RelatedObjectsTests/test_related_objects_include_hidden_local_only", func(t *testing.T) {
		expected := map[*orm.ModelMeta][]relPair{
			BasePersonMeta: {
				{"+", nil},
				{"_model_meta_relating_basepeople_hidden_+", nil},
				{"BasePerson_following_abstract+", nil}, {"BasePerson_following_abstract+", nil},
				{"BasePerson_following_base+", nil}, {"BasePerson_following_base+", nil},
				{"BasePerson_friends_abstract+", nil}, {"BasePerson_friends_abstract+", nil},
				{"BasePerson_friends_base+", nil}, {"BasePerson_friends_base+", nil},
				{"BasePerson_m2m_abstract+", nil}, {"BasePerson_m2m_base+", nil},
				{"Relating_basepeople+", nil}, {"Relating_basepeople_hidden+", nil},
				{"followers_abstract", nil}, {"followers_base", nil},
				{"friends_abstract_rel_+", nil}, {"friends_base_rel_+", nil},
				{"person", nil}, {"relating_basepeople", nil}, {"relating_baseperson", nil},
			},
			PersonMeta: {
				{"+", nil},
				{"_model_meta_relating_people_hidden_+", nil},
				{"Person_following_inherited+", nil}, {"Person_following_inherited+", nil},
				{"Person_friends_inherited+", nil}, {"Person_friends_inherited+", nil},
				{"Person_m2m_inherited+", nil},
				{"Relating_people+", nil}, {"Relating_people_hidden+", nil},
				{"followers_concrete", nil}, {"friends_inherited_rel_+", nil},
				{"personthroughproxysubclass", nil},
				{"relating_people", nil}, {"relating_person", nil},
				{"relating_proxyperson", nil}, {"relating_proxyperson_hidden+", nil},
			},
		}
		for m, want := range expected {
			got := mapNames(m, m.GetRelatedObjects(false, true))
			assertRelPairsEqual(t, m.ObjectName+" related_objects_include_hidden_local", got, want)
		}
	})
}

func TestPrivateFieldsTests(t *testing.T) {
	_, abstractMeta := setupModelMetaRegistry(t)
	privateNames := func(m *orm.ModelMeta) []string {
		pfs := m.PrivateFields()
		out := make([]string, len(pfs))
		for i, pf := range pfs {
			switch x := pf.(type) {
			case *orm.GenericRelation:
				out[i] = x.Name
			case *orm.GenericForeignKey:
				out[i] = x.Name
			}
		}
		sort.Strings(out)
		return out
	}

	t.Run("PrivateFieldsTests/test_private_fields", func(t *testing.T) {
		expected := map[*orm.ModelMeta][]string{
			abstractMeta:   {"content_object_abstract", "generic_relation_abstract"},
			BasePersonMeta: {"content_object_abstract", "content_object_base", "generic_relation_abstract", "generic_relation_base"},
			PersonMeta: {
				"content_object_abstract", "content_object_base", "content_object_concrete",
				"generic_relation_abstract", "generic_relation_base", "generic_relation_concrete",
			},
		}
		for m, want := range expected {
			got := privateNames(m)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s.PrivateFields() = %v, want %v", m.ObjectName, got, want)
			}
		}
	})
}

func TestGetFieldByNameTests(t *testing.T) {
	reg, _ := setupModelMetaRegistry(t)

	t.Run("GetFieldByNameTests/test_get_data_field", func(t *testing.T) {
		raw, err := PersonMeta.GetAnyField("data_abstract")
		ormtest.AssertNoError(t, err)
		cf, ok := raw.(*orm.CharField)
		if !ok {
			t.Fatalf("got %T, want *orm.CharField", raw)
		}
		if fieldModelOwner(PersonMeta, cf.ModelMeta()) != BasePersonMeta {
			t.Fatalf("owner = %v, want BasePerson", cf.ModelMeta())
		}
	})

	t.Run("GetFieldByNameTests/test_get_m2m_field", func(t *testing.T) {
		raw, err := PersonMeta.GetAnyField("m2m_base")
		ormtest.AssertNoError(t, err)
		mf, ok := raw.(*orm.ManyToManyField)
		if !ok {
			t.Fatalf("got %T, want *orm.ManyToManyField", raw)
		}
		if fieldModelOwner(PersonMeta, mf.ModelMeta()) != BasePersonMeta {
			t.Fatalf("owner = %v, want BasePerson", mf.ModelMeta())
		}
	})

	t.Run("GetFieldByNameTests/test_get_related_object", func(t *testing.T) {
		raw, err := PersonMeta.GetAnyField("relating_baseperson")
		ormtest.AssertNoError(t, err)
		rel, ok := raw.(orm.ReverseRelation)
		if !ok || rel.IsManyToMany() {
			t.Fatalf("got %T, want non-M2M ReverseRelation", raw)
		}
		if fieldModelOwner(PersonMeta, rel.Model()) != BasePersonMeta {
			t.Fatalf("owner = %v, want BasePerson", rel.Model())
		}
	})

	t.Run("GetFieldByNameTests/test_get_related_m2m", func(t *testing.T) {
		raw, err := PersonMeta.GetAnyField("relating_people")
		ormtest.AssertNoError(t, err)
		rel, ok := raw.(orm.ReverseRelation)
		if !ok || !rel.IsManyToMany() {
			t.Fatalf("got %T, want M2M ReverseRelation", raw)
		}
		if fieldModelOwner(PersonMeta, rel.Model()) != nil {
			t.Fatalf("owner = %v, want nil", rel.Model())
		}
	})

	t.Run("GetFieldByNameTests/test_get_generic_relation", func(t *testing.T) {
		raw, err := PersonMeta.GetAnyField("generic_relation_base")
		ormtest.AssertNoError(t, err)
		if _, ok := raw.(*orm.GenericRelation); !ok {
			t.Fatalf("got %T, want *orm.GenericRelation", raw)
		}
	})

	t.Run("GetFieldByNameTests/test_get_fields_only_searches_forward_on_apps_not_ready", func(t *testing.T) {
		reg.SetModelsReady(false)
		defer reg.SetModelsReady(true)

		_, err := PersonMeta.GetAnyField("data_abstract")
		ormtest.AssertNoError(t, err)

		_, err = PersonMeta.GetAnyField("relating_baseperson")
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		want := "Person has no field named 'relating_baseperson'. The app cache isn't ready yet, so if this is an auto-created related field, it won't be available yet."
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("got %q, want substring %q", err.Error(), want)
		}
	})
}

func TestVerboseNameRawTests(t *testing.T) {
	setupModelMetaRegistry(t)

	t.Run("VerboseNameRawTests/test_string", func(t *testing.T) {
		if got := RelationMeta.VerboseNameRaw(); got != "relation" {
			t.Fatalf("got %q, want relation", got)
		}
	})

	t.Run("VerboseNameRawTests/test_gettext", func(t *testing.T) {
		if got := PersonMeta.VerboseNameRaw(); got != "Person" {
			t.Fatalf("got %q, want Person", got)
		}
	})
}

func TestSwappedTests(t *testing.T) {
	setupModelMetaRegistry(t)

	t.Run("SwappedTests/test_plain_model_none", func(t *testing.T) {
		if got := RelationMeta.ResolvedSwapped(nil); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})

	t.Run("SwappedTests/test_unset", func(t *testing.T) {
		if got := SwappableMeta.ResolvedSwapped(nil); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})

	t.Run("SwappedTests/test_set_and_unset", func(t *testing.T) {
		if got := SwappableMeta.ResolvedSwapped(map[string]string{"MODEL_META_TESTS_SWAPPED": "model_meta.Relation"}); got != "model_meta.Relation" {
			t.Fatalf("got %q, want model_meta.Relation", got)
		}
		if got := SwappableMeta.ResolvedSwapped(nil); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})

	t.Run("SwappedTests/test_setting_none", func(t *testing.T) {
		if got := SwappableMeta.ResolvedSwapped(map[string]string{"MODEL_META_TESTS_SWAPPED": ""}); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})

	t.Run("SwappedTests/test_setting_non_label", func(t *testing.T) {
		if got := SwappableMeta.ResolvedSwapped(map[string]string{"MODEL_META_TESTS_SWAPPED": "not-a-label"}); got != "not-a-label" {
			t.Fatalf("got %q, want not-a-label", got)
		}
	})

	t.Run("SwappedTests/test_setting_self", func(t *testing.T) {
		if got := SwappableMeta.ResolvedSwapped(map[string]string{"MODEL_META_TESTS_SWAPPED": "model_meta.swappable"}); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})
}

func TestRelationTreeTests(t *testing.T) {
	reg, abstractMeta := setupModelMetaRegistry(t)
	allModels := []*orm.ModelMeta{RelationMeta, abstractMeta, BasePersonMeta, PersonMeta, ProxyPersonMeta, RelatingMeta}

	t.Run("RelationTreeTests/test_clear_cache_clears_relation_tree", func(t *testing.T) {
		reg.ClearCache()
		for _, m := range allModels {
			if !m.Abstract && m.HasRelationTreeCache() {
				t.Fatalf("%s still has relation tree cache", m.ObjectName)
			}
		}
	})

	t.Run("RelationTreeTests/test_first_relation_tree_access_populates_all", func(t *testing.T) {
		reg.ClearCache()
		if len(RelationMeta.RelationTree()) == 0 {
			t.Fatal("expected non-empty RelationMeta.RelationTree()")
		}
		if len(abstractMeta.RelationTree()) != 0 {
			t.Fatal("expected empty AbstractPerson.RelationTree()")
		}
		for _, m := range allModels {
			if m == abstractMeta {
				continue
			}
			if !m.HasRelationTreeCache() {
				t.Fatalf("%s expected relation tree cache to be populated", m.ObjectName)
			}
		}
	})

	t.Run("RelationTreeTests/test_relations_related_objects", func(t *testing.T) {
		var nonHidden []string
		for _, r := range RelationMeta.RelationTree() {
			if !r.IsHidden() {
				nonHidden = append(nonHidden, r.QueryName())
			}
		}
		sort.Strings(nonHidden)
		wantNonHidden := []string{
			"fk_abstract_rel", "fk_base_rel", "fk_concrete_rel",
			"fo_abstract_rel", "fo_base_rel", "fo_concrete_rel",
			"m2m_abstract_rel", "m2m_base_rel", "m2m_concrete_rel",
		}
		if !reflect.DeepEqual(nonHidden, wantNonHidden) {
			t.Fatalf("Relation nonHidden = %v, want %v", nonHidden, wantNonHidden)
		}

		var baseRels []string
		for _, r := range BasePersonMeta.RelationTree() {
			baseRels = append(baseRels, r.QueryName())
		}
		sort.Strings(baseRels)
		wantBaseRels := []string{
			"+",
			"BasePerson_following_abstract+", "BasePerson_following_abstract+",
			"BasePerson_following_base+", "BasePerson_following_base+",
			"BasePerson_friends_abstract+", "BasePerson_friends_abstract+",
			"BasePerson_friends_base+", "BasePerson_friends_base+",
			"BasePerson_m2m_abstract+", "BasePerson_m2m_base+",
			"Relating_basepeople+", "Relating_basepeople_hidden+",
			"_model_meta_relating_basepeople_hidden_+",
			"followers_abstract", "followers_base",
			"friends_abstract_rel_+", "friends_base_rel_+",
			"person", "relating_basepeople", "relating_baseperson",
		}
		if !reflect.DeepEqual(baseRels, wantBaseRels) {
			t.Fatalf("BasePerson rels:\n  got:  %v\n  want: %v", baseRels, wantBaseRels)
		}

		if got := abstractMeta.RelationTree(); len(got) != 0 {
			t.Fatalf("expected empty AbstractPerson RelationTree, got %v", got)
		}
	})
}

func TestAllParentsTests(t *testing.T) {
	setupModelMetaRegistry(t)

	t.Run("AllParentsTests/test_all_parents", func(t *testing.T) {
		if len(CommonAncestorMeta.AllParents()) != 0 {
			t.Fatalf("CommonAncestor parents = %v, want empty", CommonAncestorMeta.AllParents())
		}
		if !reflect.DeepEqual(FirstParentMeta.AllParents(), []*orm.ModelMeta{CommonAncestorMeta}) {
			t.Fatalf("FirstParent parents = %v", FirstParentMeta.AllParents())
		}
		if !reflect.DeepEqual(SecondParentMeta.AllParents(), []*orm.ModelMeta{CommonAncestorMeta}) {
			t.Fatalf("SecondParent parents = %v", SecondParentMeta.AllParents())
		}
		want := []*orm.ModelMeta{FirstParentMeta, SecondParentMeta, CommonAncestorMeta}
		if !reflect.DeepEqual(ChildMeta.AllParents(), want) {
			t.Fatalf("Child AllParents = %v, want %v", ChildMeta.AllParents(), want)
		}
	})

	t.Run("AllParentsTests/test_get_parent_list", func(t *testing.T) {
		if !reflect.DeepEqual(ChildMeta.GetParentList(), ChildMeta.AllParents()) {
			t.Fatalf("GetParentList != AllParents")
		}
	})
}

func TestPropertyNamesTests(t *testing.T) {
	_, abstractMeta := setupModelMetaRegistry(t)

	t.Run("PropertyNamesTests/test_person", func(t *testing.T) {
		props := abstractMeta.PropertyNames()
		sort.Strings(props)
		want := []string{"pk", "test_property"}
		if !reflect.DeepEqual(props, want) {
			t.Fatalf("PropertyNames = %v, want %v", props, want)
		}
	})
}

func TestReturningFieldsTests(t *testing.T) {
	setupModelMetaRegistry(t)

	t.Run("ReturningFieldsTests/test_pk", func(t *testing.T) {
		got := RelationMeta.DBReturningFields()
		want := []orm.Field{RelationMeta.PK}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("DBReturningFields = %v, want %v", got, want)
		}
	})
}

func TestAbstractModelTests(t *testing.T) {
	_, abstractMeta := setupModelMetaRegistry(t)

	t.Run("AbstractModelTests/test_abstract_model_not_instantiated", func(t *testing.T) {
		_, err := abstractMeta.NewInstance()
		if err == nil || !strings.Contains(err.Error(), "Abstract models cannot be instantiated.") {
			t.Fatalf("got err = %v", err)
		}
	})
}
