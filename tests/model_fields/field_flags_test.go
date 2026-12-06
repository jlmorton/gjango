package model_fields

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
)

func TestModelFieldsFlags(t *testing.T) {
	// Ensure AllFieldsModelMeta is finalized so RelatedObjects is populated.
	if !orm.DefaultRegistry.IsFinalized() {
		if err := orm.DefaultRegistry.Finalize(); err != nil {
			t.Fatalf("Finalize failed: %v", err)
		}
	}

	localFields := append([]orm.Field(nil), AllFieldsModelMeta.LocalFields...)
	var allFields []orm.Field
	allFields = append(allFields, localFields...)
	for _, m2m := range AllFieldsModelMeta.ManyToMany {
		allFields = append(allFields, m2m)
	}

	type fieldObj struct {
		name        string
		concrete    bool
		editable    bool
		isRelation  bool
		autoCreated bool
		hidden      bool
		oneToMany   bool
		manyToOne   bool
		manyToMany  bool
		oneToOne    bool
		hasModel    bool
		hasRelModel bool
		raw         any
	}

	buildObjs := func() []fieldObj {
		var out []fieldObj
		for _, f := range allFields {
			o := fieldObj{
				name:        f.Name(),
				concrete:    f.IsConcrete(),
				editable:    f.IsEditable(),
				isRelation:  f.IsRelation(),
				autoCreated: f.IsAutoCreated(),
				manyToMany:  f.IsManyToMany(),
				hasModel:    f.ModelMeta() != nil,
				raw:         f,
			}
			switch r := f.(type) {
			case *orm.OneToOneField:
				o.oneToOne = true
				o.hasRelModel = r.TargetModelMeta() != nil
			case *orm.ForeignKey:
				o.manyToOne = true
				o.hasRelModel = r.TargetModelMeta() != nil
			case *orm.ManyToManyField:
				o.manyToMany = true
				o.hasRelModel = r.TargetModelMeta() != nil
			}
			out = append(out, o)
		}
		for _, gr := range AllFieldsModelMeta.GenericRelations {
			out = append(out, fieldObj{
				name:        gr.Name,
				concrete:    false,
				editable:    false,
				isRelation:  true,
				oneToMany:   true,
				hasModel:    true,
				hasRelModel: gr.TargetModel != "",
				raw:         gr,
			})
		}
		for _, rel := range AllFieldsModelMeta.RelatedObjects {
			o := fieldObj{
				name:        rel.AccessorName(),
				isRelation:  true,
				autoCreated: true,
				hidden:      rel.IsHidden(),
				oneToOne:    rel.IsOneToOne(),
				manyToMany:  rel.IsManyToMany(),
				oneToMany:   !rel.IsOneToOne() && !rel.IsManyToMany(),
				hasModel:    rel.Model() != nil,
				hasRelModel: rel.RelatedModel() != nil,
				raw:         rel,
			}
			if o.name == "" {
				o.name = rel.QueryName()
			}
			out = append(out, o)
		}
		return out
	}

	allAndReverse := buildObjs()

	t.Run("FieldFlagsTests/test_each_field_should_have_a_concrete_attribute", func(t *testing.T) {
		for _, f := range localFields {
			_ = f.IsConcrete()
		}
	})

	t.Run("FieldFlagsTests/test_each_field_should_have_an_editable_attribute", func(t *testing.T) {
		for _, f := range allFields {
			_ = f.IsEditable()
		}
	})

	t.Run("FieldFlagsTests/test_each_field_should_have_a_has_rel_attribute", func(t *testing.T) {
		for _, f := range allFields {
			_ = f.IsRelation()
		}
	})

	t.Run("FieldFlagsTests/test_each_object_should_have_auto_created", func(t *testing.T) {
		for _, o := range allAndReverse {
			_ = o.autoCreated
		}
	})

	t.Run("FieldFlagsTests/test_non_concrete_fields", func(t *testing.T) {
		for _, o := range allAndReverse {
			switch o.raw.(type) {
			case *orm.GenericRelation, *orm.ManyToManyField, *orm.ManyToOneRel, *orm.OneToOneRel, *orm.ManyToManyRel:
				if o.concrete {
					t.Fatalf("expected non-concrete for %T (%s)", o.raw, o.name)
				}
			default:
				if !o.concrete {
					t.Fatalf("expected concrete for %T (%s)", o.raw, o.name)
				}
			}
		}
	})

	t.Run("FieldFlagsTests/test_non_editable_fields", func(t *testing.T) {
		for _, o := range allAndReverse {
			switch o.raw.(type) {
			case *orm.BinaryField, *orm.GenericRelation, *orm.ManyToOneRel, *orm.OneToOneRel, *orm.ManyToManyRel:
				if o.editable {
					t.Fatalf("expected non-editable %s", o.name)
				}
			default:
				if !o.editable {
					t.Fatalf("expected editable %s (%T)", o.name, o.raw)
				}
			}
		}
	})

	t.Run("FieldFlagsTests/test_related_fields", func(t *testing.T) {
		for _, f := range allFields {
			switch f.(type) {
			case *orm.ForeignKey, *orm.OneToOneField, *orm.ManyToManyField:
				if !f.IsRelation() {
					t.Fatalf("expected IsRelation=true for %s", f.Name())
				}
			default:
				if f.IsRelation() {
					t.Fatalf("expected IsRelation=false for %s", f.Name())
				}
			}
		}
	})

	t.Run("FieldFlagsTests/test_field_names_should_always_be_available", func(t *testing.T) {
		for _, o := range allAndReverse {
			if o.name == "" {
				t.Fatalf("empty name for %T", o.raw)
			}
		}
	})

	t.Run("FieldFlagsTests/test_all_field_types_should_have_flags", func(t *testing.T) {
		for _, o := range allAndReverse {
			if !o.hasModel {
				t.Fatalf("missing ModelMeta on %s", o.name)
			}
			if o.isRelation {
				count := 0
				for _, b := range []bool{o.oneToMany, o.manyToOne, o.manyToMany, o.oneToOne} {
					if b {
						count++
					}
				}
				if count != 1 {
					t.Fatalf("expected exactly 1 cardinality flag on %s (%T), got %d", o.name, o.raw, count)
				}
			}
		}
	})

	t.Run("FieldFlagsTests/test_cardinality_m2m", func(t *testing.T) {
		for _, f := range allFields {
			if f.IsRelation() && f.IsManyToMany() {
				m2m, ok := f.(*orm.ManyToManyField)
				if !ok {
					t.Fatalf("unexpected m2m type %T", f)
				}
				if m2m.RemoteRel != nil {
					if !m2m.RemoteRel.IsManyToMany() || m2m.RemoteRel.RelatedModel() == nil {
						t.Fatalf("invalid reverse m2m %+v", m2m.RemoteRel)
					}
				}
			}
		}
	})

	t.Run("FieldFlagsTests/test_cardinality_o2m", func(t *testing.T) {
		for _, o := range allAndReverse {
			if o.isRelation && o.oneToMany {
				switch v := o.raw.(type) {
				case *orm.ManyToOneRel, *orm.GenericRelation:
					if rel, ok := v.(*orm.ManyToOneRel); ok && rel.FieldRel != nil {
						if !rel.FieldRel.IsRelation() {
							t.Fatal("expected forward FK relation")
						}
					}
				default:
					t.Fatalf("unexpected o2m type %T", o.raw)
				}
			}
		}
	})

	t.Run("FieldFlagsTests/test_cardinality_m2o", func(t *testing.T) {
		for _, o := range allAndReverse {
			if o.isRelation && o.manyToOne {
				fk, ok := o.raw.(*orm.ForeignKey)
				if !ok {
					t.Fatalf("unexpected m2o type %T", o.raw)
				}
				if fk.RemoteRel != nil && fk.RemoteRel.IsOneToOne() {
					t.Fatal("expected non-o2o reverse rel")
				}
			}
		}
	})

	t.Run("FieldFlagsTests/test_cardinality_o2o", func(t *testing.T) {
		for _, o := range allAndReverse {
			if o.isRelation && o.oneToOne {
				switch v := o.raw.(type) {
				case *orm.OneToOneField:
					if v.RemoteRel != nil && !v.RemoteRel.IsOneToOne() {
						t.Fatal("expected o2o reverse rel")
					}
				case *orm.OneToOneRel:
					if !v.IsOneToOne() {
						t.Fatal("expected o2o reverse")
					}
				default:
					t.Fatalf("unexpected o2o type %T", o.raw)
				}
			}
		}
	})

	t.Run("FieldFlagsTests/test_hidden_flag", func(t *testing.T) {
		for _, rel := range AllFieldsModelMeta.RelatedObjects {
			expectedHidden := rel.AccessorName() == ""
			if rel.IsHidden() != expectedHidden {
				t.Fatalf("rel %q IsHidden=%v, AccessorName=%q", rel.QueryName(), rel.IsHidden(), rel.AccessorName())
			}
		}
	})

	t.Run("FieldFlagsTests/test_model_and_reverse_model_should_equal_on_relations", func(t *testing.T) {
		for _, f := range allFields {
			if rf, ok := f.(orm.RelatedField); ok && f.IsConcrete() && rf.TargetModelMeta() != nil {
				rel := rf.RemoteFieldRel()
				if rel != nil {
					if f.ModelMeta() != rel.RelatedModel() {
						t.Fatalf("forward model %v != reverse related_model %v", f.ModelMeta(), rel.RelatedModel())
					}
					if rf.TargetModelMeta() != rel.Model() {
						t.Fatalf("target model %v != reverse model %v", rf.TargetModelMeta(), rel.Model())
					}
				}
			}
		}
	})

	t.Run("FieldFlagsTests/test_null", func(t *testing.T) {
		m2m := lookupField(AllFieldsModelMeta, "m2m")
		if m2m.IsNull() {
			t.Fatal("expected M2M IsNull() == false")
		}
		var rev2 orm.ReverseRelation
		for _, rel := range AllFieldsModelMeta.RelatedObjects {
			if rel.AccessorName() == "reverse2" {
				rev2 = rel
				break
			}
		}
		if rev2 == nil {
			t.Fatal("missing reverse2 relation")
		}
		if !rev2.IsMultiple() {
			t.Fatal("expected reverse2 nullable / multiple")
		}
	})
}
