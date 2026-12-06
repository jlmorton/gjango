package model_inheritance

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func strValues(vals []string) []string {
	return vals
}

func TestModelInheritance(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	// =========================================================================
	// AbstractInheritanceTests (15 tests)
	// =========================================================================

	tc.RunCtx("AbstractInheritanceTests/test_single_parent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		abstractBase := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractbase", ObjectName: "AbstractBase",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("name", orm.WithMaxLength(30)),
			},
		}
		abstractDesc := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractdescendant", ObjectName: "AbstractDescendant",
			Abstract:    true,
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{abstractBase: nil},
			ParentOrder: []*orm.ModelMeta{abstractBase},
			LocalFields: []orm.Field{
				orm.NewCharField("name", orm.WithMaxLength(50)),
			},
		}
		derivedChild := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "derivedchild", ObjectName: "DerivedChild",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{abstractBase: nil},
			ParentOrder: []*orm.ModelMeta{abstractBase},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewCharField("name", orm.WithMaxLength(50)),
			},
		}
		derivedGrandChild := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "derivedgrandchild", ObjectName: "DerivedGrandChild",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{abstractDesc: nil},
			ParentOrder: []*orm.ModelMeta{abstractDesc},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		ormtest.AssertNoError(t, reg.Register(abstractBase, abstractDesc, derivedChild, derivedGrandChild))
		ormtest.AssertNoError(t, reg.Finalize())

		for _, meta := range []*orm.ModelMeta{abstractDesc, derivedChild, derivedGrandChild} {
			f, err := meta.GetField("name")
			ormtest.AssertNoError(t, err)
			if cf, ok := f.(*orm.CharField); !ok || cf.MaxLength != 50 {
				t.Fatalf("%s.name: expected CharField(50), got %#v", meta.ObjectName, f)
			}
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_multiple_inheritance_allows_inherited_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		parentA := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "parenta", ObjectName: "ParentA",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("name", orm.WithMaxLength(255)),
			},
		}
		parentB := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "parentb", ObjectName: "ParentB",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewIntegerField("name"),
			},
		}
		child := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "child", ObjectName: "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parentA: nil, parentB: nil},
			ParentOrder: []*orm.ModelMeta{parentA, parentB},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		ormtest.AssertNoError(t, reg.Register(parentA, parentB, child))
		ormtest.AssertNoError(t, reg.Finalize())
		if errs := reg.CheckModel(child); len(errs) != 0 {
			t.Fatalf("expected no check errors, got %+v", errs)
		}
		f, err := child.GetField("name")
		ormtest.AssertNoError(t, err)
		cf, ok := f.(*orm.CharField)
		if !ok || cf.MaxLength != 255 {
			t.Fatalf("expected CharField(255), got %#v", f)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_diamond_shaped_multiple_inheritance_is_depth_first", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		root := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "root", ObjectName: "Root",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("name", orm.WithMaxLength(255)),
			},
		}
		parentA := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "parenta", ObjectName: "ParentA",
			Abstract:    true,
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{root: nil},
			ParentOrder: []*orm.ModelMeta{root},
		}
		parentB := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "parentb", ObjectName: "ParentB",
			Abstract:    true,
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{root: nil},
			ParentOrder: []*orm.ModelMeta{root},
			LocalFields: []orm.Field{
				orm.NewIntegerField("name"),
			},
		}
		child := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "child", ObjectName: "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parentA: nil, parentB: nil},
			ParentOrder: []*orm.ModelMeta{parentA, parentB},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		ormtest.AssertNoError(t, reg.Register(root, parentA, parentB, child))
		ormtest.AssertNoError(t, reg.Finalize())
		if errs := reg.CheckModel(child); len(errs) != 0 {
			t.Fatalf("expected no check errors, got %+v", errs)
		}
		f, err := child.GetField("name")
		ormtest.AssertNoError(t, err)
		cf, ok := f.(*orm.CharField)
		if !ok || cf.MaxLength != 255 {
			t.Fatalf("expected depth-first CharField(255) from Root, got %#v", f)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_target_field_may_be_pushed_down", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		root := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "root", ObjectName: "Root",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("name", orm.WithMaxLength(255)),
			},
		}
		parentA := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "parenta", ObjectName: "ParentA",
			Abstract:    true,
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{root: nil},
			ParentOrder: []*orm.ModelMeta{root},
		}
		parentB := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "parentb", ObjectName: "ParentB",
			Abstract:    true,
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{root: nil},
			ParentOrder: []*orm.ModelMeta{root},
			LocalFields: []orm.Field{
				orm.NewIntegerField("name"),
			},
		}
		child := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "child", ObjectName: "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parentA: nil, parentB: nil},
			ParentOrder: []*orm.ModelMeta{parentA, parentB},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewIntegerField("name"),
			},
		}
		ormtest.AssertNoError(t, reg.Register(root, parentA, parentB, child))
		ormtest.AssertNoError(t, reg.Finalize())
		if errs := reg.CheckModel(child); len(errs) != 0 {
			t.Fatalf("expected no check errors, got %+v", errs)
		}
		f, err := child.GetField("name")
		ormtest.AssertNoError(t, err)
		if _, ok := f.(*orm.IntegerField); !ok {
			t.Fatalf("expected IntegerField, got %#v", f)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_multiple_inheritance_cannot_shadow_concrete_inherited_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		concreteParent := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "concreteparent", ObjectName: "ConcreteParent",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewCharField("name", orm.WithMaxLength(255)),
			},
		}
		abstractParent := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractparent", ObjectName: "AbstractParent",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewIntegerField("name"),
			},
		}
		fcLink := orm.NewOneToOneField("concreteparent_ptr", "model_inheritance.ConcreteParent", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		firstChild := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "firstchild", ObjectName: "FirstChild",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{concreteParent: fcLink, abstractParent: nil},
			ParentOrder: []*orm.ModelMeta{concreteParent, abstractParent},
			LocalFields: []orm.Field{fcLink},
		}
		acLink := orm.NewOneToOneField("concreteparent_ptr", "model_inheritance.ConcreteParent", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		anotherChild := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "anotherchild", ObjectName: "AnotherChild",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{abstractParent: nil, concreteParent: acLink},
			ParentOrder: []*orm.ModelMeta{abstractParent, concreteParent},
			LocalFields: []orm.Field{acLink},
		}
		ormtest.AssertNoError(t, reg.Register(concreteParent, abstractParent, firstChild, anotherChild))
		ormtest.AssertNoError(t, reg.Finalize())

		f, err := firstChild.GetField("name")
		ormtest.AssertNoError(t, err)
		if _, ok := f.(*orm.CharField); !ok {
			t.Fatalf("expected CharField on FirstChild, got %#v", f)
		}

		errs := reg.CheckModel(anotherChild)
		if len(errs) != 1 || errs[0].ID != "models.E006" || !strings.Contains(errs[0].Msg, "model_inheritance.concreteparent") {
			t.Fatalf("expected models.E006 clash on AnotherChild, got %+v", errs)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_virtual_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		relModel := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "relationmodel", ObjectName: "RelationModel",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("content_type", "contenttypes.ContentType", orm.WithOnDelete(types.CASCADE)),
				orm.NewPositiveIntegerField("object_id"),
			},
		}
		relatedAbstract := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "relatedmodelabstract", ObjectName: "RelatedModelAbstract",
			Abstract: true,
			GenericRelations: []*orm.GenericRelation{
				orm.NewGenericRelation("field", "model_inheritance.RelationModel"),
			},
		}
		modelAbstract := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "modelabstract", ObjectName: "ModelAbstract",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("field", orm.WithMaxLength(100)),
			},
		}
		overrideRelated := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "overriderelatedmodelabstract", ObjectName: "OverrideRelatedModelAbstract",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{relatedAbstract: nil},
			ParentOrder: []*orm.ModelMeta{relatedAbstract},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewCharField("field", orm.WithMaxLength(100)),
			},
		}
		extendModel := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "extendmodelabstract", ObjectName: "ExtendModelAbstract",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{modelAbstract: nil},
			ParentOrder: []*orm.ModelMeta{modelAbstract},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
			GenericRelations: []*orm.GenericRelation{
				orm.NewGenericRelation("field", "model_inheritance.RelationModel"),
			},
		}
		ormtest.AssertNoError(t, reg.Register(relModel, relatedAbstract, modelAbstract, overrideRelated, extendModel))
		ormtest.AssertNoError(t, reg.Finalize())

		f, err := overrideRelated.GetField("field")
		ormtest.AssertNoError(t, err)
		if _, ok := f.(*orm.CharField); !ok {
			t.Fatalf("expected CharField, got %#v", f)
		}
		if len(extendModel.GenericRelations) != 1 || extendModel.GenericRelations[0].Name != "field" {
			t.Fatalf("expected GenericRelation field on ExtendModelAbstract, got %+v", extendModel.GenericRelations)
		}
		if _, err := extendModel.GetField("field"); err == nil {
			t.Fatalf("expected concrete CharField 'field' to be shadowed by GenericRelation")
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_cannot_override_indirect_abstract_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		abstractBase := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractbase", ObjectName: "AbstractBase",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("name", orm.WithMaxLength(30)),
			},
		}
		concreteDesc := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "concretedescendant", ObjectName: "ConcreteDescendant",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{abstractBase: nil},
			ParentOrder: []*orm.ModelMeta{abstractBase},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		descLink := orm.NewOneToOneField("concretedescendant_ptr", "model_inheritance.ConcreteDescendant", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		descendant := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "descendant", ObjectName: "Descendant",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{concreteDesc: descLink},
			ParentOrder: []*orm.ModelMeta{concreteDesc},
			LocalFields: []orm.Field{
				descLink,
				orm.NewIntegerField("name"),
			},
		}
		ormtest.AssertNoError(t, reg.Register(abstractBase, concreteDesc, descendant))
		err := reg.Finalize()
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		expectedMsg := "Local field 'name' in class 'Descendant' clashes with field of the same name from base class 'ConcreteDescendant'."
		if !strings.Contains(err.Error(), expectedMsg) {
			t.Fatalf("expected %q, got %v", expectedMsg, err)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_override_field_with_attr", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		abstractBase := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractbase", ObjectName: "AbstractBase",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("first_name", orm.WithMaxLength(50)),
				orm.NewCharField("last_name", orm.WithMaxLength(50)),
				orm.NewCharField("middle_name", orm.WithMaxLength(30)),
				orm.NewCharField("full_name", orm.WithMaxLength(150)),
			},
		}
		descendant := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "descendant", ObjectName: "Descendant",
			Parents:       map[*orm.ModelMeta]*orm.OneToOneField{abstractBase: nil},
			ParentOrder:   []*orm.ModelMeta{abstractBase},
			RemovedFields: map[string]struct{}{"middle_name": {}, "full_name": {}},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		ormtest.AssertNoError(t, reg.Register(abstractBase, descendant))
		ormtest.AssertNoError(t, reg.Finalize())

		for _, missing := range []string{"middle_name", "full_name"} {
			_, err := descendant.GetField(missing)
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		}
		if _, err := descendant.GetField("first_name"); err != nil {
			t.Fatalf("expected first_name to be inherited, got %v", err)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_overriding_field_removed_by_concrete_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		abstractModel := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractmodel", ObjectName: "AbstractModel",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("foo", orm.WithMaxLength(30)),
			},
		}
		removedModel := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "removedabstractmodelfield", ObjectName: "RemovedAbstractModelField",
			Parents:       map[*orm.ModelMeta]*orm.OneToOneField{abstractModel: nil},
			ParentOrder:   []*orm.ModelMeta{abstractModel},
			RemovedFields: map[string]struct{}{"foo": {}},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		link := orm.NewOneToOneField("removedabstractmodelfield_ptr", "model_inheritance.RemovedAbstractModelField", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		overrideModel := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "overrideremovedfieldbyconcretemodel", ObjectName: "OverrideRemovedFieldByConcreteModel",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{removedModel: link},
			ParentOrder: []*orm.ModelMeta{removedModel},
			LocalFields: []orm.Field{
				link,
				orm.NewCharField("foo", orm.WithMaxLength(50)),
			},
		}
		ormtest.AssertNoError(t, reg.Register(abstractModel, removedModel, overrideModel))
		ormtest.AssertNoError(t, reg.Finalize())

		f, err := overrideModel.GetField("foo")
		ormtest.AssertNoError(t, err)
		if cf, ok := f.(*orm.CharField); !ok || cf.MaxLength != 50 {
			t.Fatalf("expected CharField(50), got %#v", f)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_shadowed_fkey_id", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		foo := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "foo", ObjectName: "Foo",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		abstractBase := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractbase", ObjectName: "AbstractBase",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewForeignKey("foo", "model_inheritance.Foo", orm.WithOnDelete(types.CASCADE)),
			},
		}
		descendant := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "descendant", ObjectName: "Descendant",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{abstractBase: nil},
			ParentOrder: []*orm.ModelMeta{abstractBase},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewIntegerField("foo_id"),
			},
		}
		ormtest.AssertNoError(t, reg.Register(foo, abstractBase, descendant))
		ormtest.AssertNoError(t, reg.Finalize())

		errs := reg.CheckModel(descendant)
		if len(errs) != 1 || errs[0].ID != "models.E006" || !strings.Contains(errs[0].Msg, "'foo_id' clashes with the field 'foo'") {
			t.Fatalf("expected models.E006 foo_id clash, got %+v", errs)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_shadow_related_name_when_set_to_none", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		abstractBase := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractbase", ObjectName: "AbstractBase",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewIntegerField("bar"),
			},
		}
		foo := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "foo", ObjectName: "Foo",
			Parents:       map[*orm.ModelMeta]*orm.OneToOneField{abstractBase: nil},
			ParentOrder:   []*orm.ModelMeta{abstractBase},
			RemovedFields: map[string]struct{}{"bar": {}},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewIntegerField("foo"),
			},
		}
		bar := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "bar", ObjectName: "Bar",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("bar", "model_inheritance.Foo", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("bar")),
			},
		}
		ormtest.AssertNoError(t, reg.Register(abstractBase, foo, bar))
		ormtest.AssertNoError(t, reg.Finalize())

		if errs := reg.CheckModel(bar); len(errs) != 0 {
			t.Fatalf("expected no check errors, got %+v", errs)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_reverse_foreign_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		abstractBase := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractbase", ObjectName: "AbstractBase",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("foo", orm.WithMaxLength(100)),
			},
		}
		descendant := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "descendant", ObjectName: "Descendant",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{abstractBase: nil},
			ParentOrder: []*orm.ModelMeta{abstractBase},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		foo := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "foo", ObjectName: "Foo",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("foo", "model_inheritance.Descendant", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("foo")),
			},
		}
		ormtest.AssertNoError(t, reg.Register(abstractBase, descendant, foo))
		ormtest.AssertNoError(t, reg.Finalize())

		errs := reg.CheckModel(foo)
		if len(errs) != 2 || errs[0].ID != "fields.E302" || errs[1].ID != "fields.E303" {
			t.Fatalf("expected fields.E302 and fields.E303, got %+v", errs)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_multi_inheritance_field_clashes", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		abstractBase := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractbase", ObjectName: "AbstractBase",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("name", orm.WithMaxLength(30)),
			},
		}
		concreteBase := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "concretebase", ObjectName: "ConcreteBase",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{abstractBase: nil},
			ParentOrder: []*orm.ModelMeta{abstractBase},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		absDescLink := orm.NewOneToOneField("concretebase_ptr", "model_inheritance.ConcreteBase", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		abstractDesc := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractdescendant", ObjectName: "AbstractDescendant",
			Abstract:    true,
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{concreteBase: absDescLink},
			ParentOrder: []*orm.ModelMeta{concreteBase},
			LocalFields: []orm.Field{absDescLink},
		}
		concreteDesc := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "concretedescendant", ObjectName: "ConcreteDescendant",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{abstractDesc: nil},
			ParentOrder: []*orm.ModelMeta{abstractDesc},
			LocalFields: []orm.Field{
				orm.NewCharField("name", orm.WithMaxLength(100)),
			},
		}
		ormtest.AssertNoError(t, reg.Register(abstractBase, concreteBase, abstractDesc, concreteDesc))
		ormtest.AssertNoError(t, reg.Finalize())

		errs := reg.CheckModel(concreteDesc)
		if len(errs) != 1 || errs[0].ID != "models.E006" || !strings.Contains(errs[0].Msg, "model_inheritance.concretebase") {
			t.Fatalf("expected models.E006 clash, got %+v", errs)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_override_one2one_relation_auto_field_clashes", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		concreteParent := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "concreteparent", ObjectName: "ConcreteParent",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewCharField("name", orm.WithMaxLength(255)),
			},
		}
		abstractParent := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractparent", ObjectName: "AbstractParent",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewIntegerField("name"),
			},
		}
		descendant := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "descendant", ObjectName: "Descendant",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{concreteParent: nil, abstractParent: nil},
			ParentOrder: []*orm.ModelMeta{concreteParent, abstractParent},
			LocalFields: []orm.Field{
				orm.NewCharField("concreteparent_ptr", orm.WithMaxLength(30)),
			},
		}
		ormtest.AssertNoError(t, reg.Register(concreteParent, abstractParent, descendant))
		err := reg.Finalize()
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		expectedMsg := "Auto-generated field 'concreteparent_ptr' in class 'Descendant' for parent_link to base class 'ConcreteParent' clashes with declared field of the same name."
		if !strings.Contains(err.Error(), expectedMsg) {
			t.Fatalf("expected %q, got %v", expectedMsg, err)
		}
	})

	tc.RunCtx("AbstractInheritanceTests/test_abstract_model_with_regular_python_mixin_mro", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// In Go, non-ORM mixin structs can carry plain Go fields while ORM models inherit
		// concrete and abstract ORM ModelMeta fields via Parents / ParentOrder.
		reg := orm.NewRegistry()
		abstractModel := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "abstractmodel", ObjectName: "AbstractModel",
			Abstract: true,
			LocalFields: []orm.Field{
				orm.NewCharField("name", orm.WithMaxLength(255)),
				orm.NewIntegerField("age"),
			},
		}
		concreteModel := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "concretemodel", ObjectName: "ConcreteModel",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewIntegerField("foo"),
			},
		}
		cmLink := orm.NewOneToOneField("concretemodel_ptr", "model_inheritance.ConcreteModel", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		concreteModel2 := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "concretemodel2", ObjectName: "ConcreteModel2",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{concreteModel: cmLink},
			ParentOrder: []*orm.ModelMeta{concreteModel},
			LocalFields: []orm.Field{
				cmLink,
				orm.NewSmallIntegerField("age"),
			},
		}
		model1 := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "model1", ObjectName: "Model1",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{abstractModel: nil},
			ParentOrder: []*orm.ModelMeta{abstractModel},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		model2 := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "model2", ObjectName: "Model2",
			Parents:       map[*orm.ModelMeta]*orm.OneToOneField{abstractModel: nil},
			ParentOrder:   []*orm.ModelMeta{abstractModel},
			RemovedFields: map[string]struct{}{"age": {}},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		cm2Link := orm.NewOneToOneField("concretemodel2_ptr", "model_inheritance.ConcreteModel2", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		model5 := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "model5", ObjectName: "Model5",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{concreteModel2: cm2Link, abstractModel: nil},
			ParentOrder: []*orm.ModelMeta{concreteModel2, abstractModel},
			LocalFields: []orm.Field{cm2Link},
		}
		ormtest.AssertNoError(t, reg.Register(abstractModel, concreteModel, concreteModel2, model1, model2, model5))
		ormtest.AssertNoError(t, reg.Finalize())

		fieldNames := func(m *orm.ModelMeta) []string {
			out := make([]string, len(m.Fields))
			for i, f := range m.Fields {
				out[i] = f.Name()
			}
			return out
		}
		if got := strings.Join(fieldNames(model1), ","); got != "id,name,age" {
			t.Fatalf("Model1 fields: expected id,name,age, got %s", got)
		}
		if got := strings.Join(fieldNames(model2), ","); got != "id,name" {
			t.Fatalf("Model2 fields: expected id,name, got %s", got)
		}
		if got := strings.Join(fieldNames(model5), ","); got != "id,foo,concretemodel_ptr,age,concretemodel2_ptr,name" {
			t.Fatalf("Model5 fields: expected id,foo,concretemodel_ptr,age,concretemodel2_ptr,name, got %s", got)
		}
	})

	// =========================================================================
	// ModelInheritanceTests (22 tests)
	// =========================================================================

	tc.RunCtx("ModelInheritanceTests/test_abstract", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := WorkerObjects(db).Create(ctx, orm.KV{"name": "Fred", "age": 35, "job": "Quarry worker"})
		ormtest.AssertNoError(t, err)
		_, err = WorkerObjects(db).Create(ctx, orm.KV{"name": "Barney", "age": 34, "job": "Quarry worker"})
		ormtest.AssertNoError(t, err)
		_, err = StudentObjects(db).Create(ctx, orm.KV{"name": "Pebbles", "age": 5, "school_class": "1B"})
		ormtest.AssertNoError(t, err)

		rows, err := WorkerObjects(db).Values(ctx, "name")
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 || rows[0]["name"] != "Barney" || rows[1]["name"] != "Fred" {
			t.Fatalf("expected Barney then Fred (inherited ordering=['name']), got %+v", rows)
		}

		if len(StudentMeta.Ordering) != 0 {
			t.Fatalf("expected StudentMeta.Ordering empty, got %v", StudentMeta.Ordering)
		}

		if _, ok := orm.DefaultRegistry.GetModel("model_inheritance", "CommonInfo"); ok {
			t.Fatalf("expected abstract CommonInfo not registered as concrete model")
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_reverse_relation_for_different_hierarchy_tree", func(t *testing.T, ctx context.Context, db *conn.DB) {
		places, err := PlaceObjects(db).Filter(orm.KV{"supplier__name": "foo"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(places) != 0 {
			t.Fatalf("expected 0 places, got %d", len(places))
		}
		_, err = RestaurantObjects(db).Filter(orm.KV{"supplier__name": "foo"}).Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	tc.RunCtx("ModelInheritanceTests/test_model_with_distinct_accessors", func(t *testing.T, ctx context.Context, db *conn.DB) {
		post, err := PostObjects(db).Create(ctx, orm.KV{"title": "Lorem Ipsum"})
		ormtest.AssertNoError(t, err)

		cm, err := post.AttachedCommentSet(db)
		ormtest.AssertNoError(t, err)
		_, err = cm.Create(ctx, orm.KV{"content": "Save $ on V1agr@", "is_spam": true})
		ormtest.AssertNoError(t, err)

		lm, err := post.AttachedLinkSet(db)
		ormtest.AssertNoError(t, err)
		_, err = lm.Create(ctx, orm.KV{"content": "The web framework for perfections with deadlines.", "url": "http://www.djangoproject.com/"})
		ormtest.AssertNoError(t, err)

		if _, err := PostMeta.GetAnyField("attached_%(class)s_set"); err == nil {
			t.Fatalf("Post should not have literal field/accessor 'attached_%%(class)s_set'")
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_model_with_distinct_related_query_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		res, err := PostObjects(db).Filter(orm.KV{"attached_model_inheritance_comments__is_spam": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 0 {
			t.Fatalf("expected 0 posts, got %d", len(res))
		}
		_, err = PostObjects(db).Filter(orm.KV{"attached_comment_set__is_spam": true}).Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	tc.RunCtx("ModelInheritanceTests/test_meta_fields_and_ordering", func(t *testing.T, ctx context.Context, db *conn.DB) {
		getNames := func(m *orm.ModelMeta) []string {
			out := make([]string, len(m.Fields))
			for i, f := range m.Fields {
				out[i] = f.Name()
			}
			return out
		}
		wantRest := "id,name,address,place_ptr,rating,serves_hot_dogs,serves_pizza,chef"
		if got := strings.Join(getNames(RestaurantMeta), ","); got != wantRest {
			t.Fatalf("Restaurant fields: want %s, got %s", wantRest, got)
		}
		wantIR := "id,name,address,place_ptr,rating,serves_hot_dogs,serves_pizza,chef,restaurant_ptr,serves_gnocchi"
		if got := strings.Join(getNames(ItalianRestaurantMeta), ","); got != wantIR {
			t.Fatalf("ItalianRestaurant fields: want %s, got %s", wantIR, got)
		}
		if len(RestaurantMeta.Ordering) != 1 || RestaurantMeta.Ordering[0] != "-rating" {
			t.Fatalf("Restaurant ordering: want [-rating], got %v", RestaurantMeta.Ordering)
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_custompk_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b, err := BaseObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		title, err := TitleObjects(db).Create(ctx, orm.KV{"title": "foof"})
		ormtest.AssertNoError(t, err)
		bt, err := b.Titles(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bt.Add(ctx, title))

		s, err := SubBaseObjects(db).Create(ctx, orm.KV{"sub_id": b.ID})
		ormtest.AssertNoError(t, err)
		bReload, err := BaseObjects(db).Get(ctx, orm.KV{"pk": s.ID})
		ormtest.AssertNoError(t, err)
		if bReload.PK() == s.PK() {
			t.Fatalf("expected b.pk (%v) != s.pk (%v)", bReload.PK(), s.PK())
		}
		st, err := s.Titles(db)
		ormtest.AssertNoError(t, err)
		sTitles, err := st.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(sTitles) != 0 {
			t.Fatalf("expected 0 titles on SubBase, got %d", len(sTitles))
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_create_diamond_mti_default_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var cc *CommonChild
		ormtest.AssertNumQueries(t, db, 4, func() {
			var err error
			cc, err = CommonChildObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
		})
		ormtest.AssertNumQueries(t, db, 4, func() {
			ormtest.AssertNoError(t, cc.Save(ctx, db))
		})
	})

	tc.RunCtx("ModelInheritanceTests/test_create_diamond_mti_common_parent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var child *ItalianRestaurantCommonParent
		ormtest.AssertNumQueries(t, db, 4, func() {
			var err error
			child, err = ItalianRestaurantCommonParentObjects(db).Create(ctx, orm.KV{
				"name":    "Ristorante Miron",
				"address": "1234 W. Ash",
			})
			ormtest.AssertNoError(t, err)
		})
		irPtr, err := child.ItalianrestaurantPtr(ctx, db)
		ormtest.AssertNoError(t, err)
		irPlace, err := irPtr.PlacePtr(ctx, db)
		ormtest.AssertNoError(t, err)
		placeTwo, err := child.PlacePtrTwo(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(irPlace, placeTwo) {
			t.Fatalf("expected irPtr.PlacePtr == child.PlacePtrTwo")
		}
		irRest, err := irPtr.RestaurantPtr(ctx, db)
		ormtest.AssertNoError(t, err)
		restPtr, err := child.RestaurantPtr(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(irRest, restPtr) {
			t.Fatalf("expected irPtr.RestaurantPtr == child.RestaurantPtr")
		}
		restPlace, err := restPtr.PlacePtr(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(restPlace, placeTwo) {
			t.Fatalf("expected restPtr.PlacePtr == child.PlacePtrTwo")
		}
		if child.Name != "Ristorante Miron" || child.Address != "1234 W. Ash" {
			t.Fatalf("unexpected child fields: %q / %q", child.Name, child.Address)
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_update_parent_filtering", func(t *testing.T, ctx context.Context, db *conn.DB) {
		supplier, err := SupplierObjects(db).Create(ctx, orm.KV{
			"name":    "Central market",
			"address": "610 some street",
		})
		ormtest.AssertNoError(t, err)

		expectedQueries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(c context.Context) error {
			_, uerr := PlaceObjects(db).Filter(orm.KV{"pk": supplier.PK()}).Update(c, orm.KV{"name": supplier.Name})
			return uerr
		})
		ormtest.AssertNoError(t, err)
		if len(expectedQueries) == 0 {
			t.Fatalf("expected UPDATE query")
		}
		expectedSQL := expectedQueries[0].SQL

		saveQueries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(c context.Context) error {
			return supplier.Save(c, db, orm.WithUpdateFields("name"))
		})
		ormtest.AssertNoError(t, err)
		for _, q := range saveQueries {
			if strings.Contains(q.SQL, "UPDATE") {
				if q.SQL != expectedSQL {
					t.Fatalf("expected UPDATE SQL %q, got %q", expectedSQL, q.SQL)
				}
			}
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_create_child_no_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a := func(c context.Context) error {
			_, err := GrandChildObjects(db).Create(c, orm.KV{
				"email":      "grand_parent@example.com",
				"first_name": "grand",
				"last_name":  "parent",
			})
			return err
		}
		b := func(c context.Context) error {
			gc := NewGrandChild()
			gc.Email = "grand_child2@example.com"
			return gc.Save(c, db)
		}
		for i, fn := range []func(context.Context) error{a, b} {
			queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, fn)
			ormtest.AssertNoError(t, err)
			if len(queries) != 4 {
				t.Fatalf("subtest %d: expected 4 queries, got %d", i, len(queries))
			}
			for _, q := range queries {
				if !strings.Contains(q.SQL, "INSERT INTO") {
					t.Fatalf("subtest %d: expected INSERT INTO in %q", i, q.SQL)
				}
			}
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_create_copy_with_inherited_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		restaurant, err := RestaurantObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		supplier, err := CustomSupplierObjects(db).Create(ctx, orm.KV{
			"name":    "Central market",
			"address": "944 W. Fullerton",
		})
		ormtest.AssertNoError(t, err)
		custMgr, err := supplier.Customers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, custMgr.Set(ctx, []any{restaurant}))

		oldCustomers, err := custMgr.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, supplier.SetPK(nil))
		ormtest.AssertNoError(t, supplier.SetFieldValue("id", nil))
		supplier.State().Adding = true
		ormtest.AssertNoError(t, supplier.Save(ctx, db))

		custMgr2, err := supplier.Customers(db)
		ormtest.AssertNoError(t, err)
		oldCustomerArgs := make([]any, len(oldCustomers))
		for i, c := range oldCustomers {
			oldCustomerArgs[i] = c
		}
		ormtest.AssertNoError(t, custMgr2.Set(ctx, oldCustomerArgs))

		reloaded, err := SupplierObjects(db).Get(ctx, orm.KV{"pk": supplier.PK()})
		ormtest.AssertNoError(t, err)
		reloadedCustMgr, err := reloaded.Customers(db)
		ormtest.AssertNoError(t, err)
		gotCustomers, err := reloadedCustMgr.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(gotCustomers) != 1 || !orm.Equal(gotCustomers[0], restaurant) {
			t.Fatalf("expected [restaurant], got %+v", gotCustomers)
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_eq", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p := &Place{ID: 1}
		r := &Restaurant{PlacePtrID: 1, ID: 1}
		if orm.Equal(p, r) || orm.Equal(r, p) {
			t.Fatalf("expected Place(1) != Restaurant(1)")
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_mixin_init", func(t *testing.T, ctx context.Context, db *conn.DB) {
		type goMixin struct {
			otherAttr int
		}
		type goMixinModel struct {
			MixinModel
			goMixin
		}
		m := &goMixinModel{
			MixinModel: *NewMixinModel(),
			goMixin:    goMixin{otherAttr: 1},
		}
		if m.otherAttr != 1 || m.ModelMeta() != MixinModelMeta {
			t.Fatalf("expected MixinModel initialized with otherAttr=1")
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_abstract_parent_link", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		a := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "a", ObjectName: "A",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		aLink := orm.NewOneToOneField("a", "model_inheritance.A", orm.WithParentLink(), orm.WithOnDelete(types.CASCADE))
		b := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "b", ObjectName: "B",
			Abstract:    true,
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{a: aLink},
			ParentOrder: []*orm.ModelMeta{a},
			LocalFields: []orm.Field{aLink},
		}
		c := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "c", ObjectName: "C",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{b: nil, a: aLink},
			ParentOrder: []*orm.ModelMeta{b},
		}
		ormtest.AssertNoError(t, reg.Register(a, b, c))
		ormtest.AssertNoError(t, reg.Finalize())
		af, err := c.GetField("a")
		ormtest.AssertNoError(t, err)
		if c.Parents[a] != af {
			t.Fatalf("expected C.Parents[A] == C.GetField('a')")
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_init_subclass", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// In Go, subclass/registry hooks can inspect registered models via ModelMeta options.
		reg := orm.NewRegistry()
		a := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "a", ObjectName: "A",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		b := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "b", ObjectName: "B",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{a: orm.NewOneToOneField("a_ptr", "model_inheritance.A", orm.WithParentLink())},
			ParentOrder: []*orm.ModelMeta{a},
		}
		b.LocalFields = []orm.Field{b.Parents[a]}
		ormtest.AssertNoError(t, reg.Register(a, b))
		ormtest.AssertNoError(t, reg.Finalize())
		if !b.IsSubclass(a) {
			t.Fatalf("expected B to be subclass of A")
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_set_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// In Go, Field objects receive their ModelMeta backpointer during Normalize()/Finalize().
		reg := orm.NewRegistry()
		attrField := orm.NewIntegerField("attr")
		a := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "a", ObjectName: "A",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				attrField,
			},
		}
		ormtest.AssertNoError(t, reg.Register(a))
		ormtest.AssertNoError(t, reg.Finalize())
		if attrField.ModelMeta() != a || attrField.Name() != "attr" {
			t.Fatalf("expected attrField bound to (A, 'attr'), got (%v, %q)", attrField.ModelMeta(), attrField.Name())
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_inherited_ordering_pk_desc", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1, err := ParentObjects(db).Create(ctx, orm.KV{"first_name": "Joe", "email": "joe@email.com"})
		ormtest.AssertNoError(t, err)
		p2, err := ParentObjects(db).Create(ctx, orm.KV{"first_name": "Jon", "email": "jon@email.com"})
		ormtest.AssertNoError(t, err)

		qs := ParentObjects(db).All()
		got, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != 2 || got[0].GrandparentPtrID != p2.GrandparentPtrID || got[1].GrandparentPtrID != p1.GrandparentPtrID {
			t.Fatalf("expected [p2, p1], got %+v", got)
		}
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		expectedOrder := `ORDER BY "model_inheritance_parent"."grandparent_ptr_id" DESC`
		if !strings.Contains(sqlStr, expectedOrder) {
			t.Fatalf("expected %q in SQL %q", expectedOrder, sqlStr)
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_queryset_class_getitem", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// In Go, QuerySet[T] is type-parameterized at compile time.
		qs := PostObjects(db).All()
		var _ *orm.QuerySet[*Post] = qs
	})

	tc.RunCtx("ModelInheritanceTests/test_shadow_parent_attribute_with_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		parent := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "scalarparent", ObjectName: "ScalarParent",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		link := orm.NewOneToOneField("scalarparent_ptr", "model_inheritance.ScalarParent", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		override := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "scalaroverride", ObjectName: "ScalarOverride",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: link},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{link, orm.NewIntegerField("foo")},
		}
		ormtest.AssertNoError(t, reg.Register(parent, override))
		ormtest.AssertNoError(t, reg.Finalize())
		f, err := override.GetField("foo")
		ormtest.AssertNoError(t, err)
		if _, ok := f.(*orm.IntegerField); !ok {
			t.Fatalf("expected IntegerField foo, got %#v", f)
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_shadow_parent_property_with_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		parent := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "propertyparent", ObjectName: "PropertyParent",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		link := orm.NewOneToOneField("propertyparent_ptr", "model_inheritance.PropertyParent", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		override := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "propertyoverride", ObjectName: "PropertyOverride",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: link},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{link, orm.NewIntegerField("foo")},
		}
		ormtest.AssertNoError(t, reg.Register(parent, override))
		ormtest.AssertNoError(t, reg.Finalize())
		f, err := override.GetField("foo")
		ormtest.AssertNoError(t, err)
		if _, ok := f.(*orm.IntegerField); !ok {
			t.Fatalf("expected IntegerField foo, got %#v", f)
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_shadow_parent_method_with_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		parent := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "methodparent", ObjectName: "MethodParent",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		link := orm.NewOneToOneField("methodparent_ptr", "model_inheritance.MethodParent", orm.WithParentLink(), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		override := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "methodoverride", ObjectName: "MethodOverride",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: link},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{link, orm.NewIntegerField("foo")},
		}
		ormtest.AssertNoError(t, reg.Register(parent, override))
		ormtest.AssertNoError(t, reg.Finalize())
		f, err := override.GetField("foo")
		ormtest.AssertNoError(t, err)
		if _, ok := f.(*orm.IntegerField); !ok {
			t.Fatalf("expected IntegerField foo, got %#v", f)
		}
	})

	tc.RunCtx("ModelInheritanceTests/test_full_clean", func(t *testing.T, ctx context.Context, db *conn.DB) {
		restaurant, err := RestaurantObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			err := orm.FullClean(ctx, db, restaurant)
			ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
		})
	})

	// =========================================================================
	// ModelInheritanceDataTests (17 tests)
	// =========================================================================

	setupDataTests := func(t *testing.T, ctx context.Context, db *conn.DB) (*Restaurant, *ItalianRestaurant) {
		t.Helper()
		r, err := RestaurantObjects(db).Create(ctx, orm.KV{
			"name":            "Demon Dogs",
			"address":         "944 W. Fullerton",
			"serves_hot_dogs": true,
			"serves_pizza":    false,
			"rating":          2,
		})
		ormtest.AssertNoError(t, err)
		chef, err := ChefObjects(db).Create(ctx, orm.KV{"name": "Albert"})
		ormtest.AssertNoError(t, err)
		ir, err := ItalianRestaurantObjects(db).Create(ctx, orm.KV{
			"name":            "Ristorante Miron",
			"address":         "1234 W. Ash",
			"serves_hot_dogs": false,
			"serves_pizza":    false,
			"serves_gnocchi":  true,
			"rating":          4,
			"chef":            chef,
		})
		ormtest.AssertNoError(t, err)
		return r, ir
	}

	tc.RunCtx("ModelInheritanceDataTests/test_filter_inherited_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		res, err := ItalianRestaurantObjects(db).Filter(orm.KV{"address": "1234 W. Ash"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 1 || res[0].Name != "Ristorante Miron" {
			t.Fatalf("expected [Ristorante Miron], got %+v", res)
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_update_inherited_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, ir := setupDataTests(t, ctx, db)
		ir.Address = "1234 W. Elm"
		ormtest.AssertNoError(t, ir.Save(ctx, db))
		res, err := ItalianRestaurantObjects(db).Filter(orm.KV{"address": "1234 W. Elm"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 1 || res[0].Name != "Ristorante Miron" {
			t.Fatalf("expected [Ristorante Miron], got %+v", res)
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_parent_fields_available_for_filtering_in_child_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		rRes, err := RestaurantObjects(db).Filter(orm.KV{"name": "Demon Dogs"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rRes) != 1 || rRes[0].Name != "Demon Dogs" {
			t.Fatalf("expected [Demon Dogs], got %+v", rRes)
		}
		irRes, err := ItalianRestaurantObjects(db).Filter(orm.KV{"address": "1234 W. Ash"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(irRes) != 1 || irRes[0].Name != "Ristorante Miron" {
			t.Fatalf("expected [Ristorante Miron], got %+v", irRes)
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_filter_on_parent_returns_object_of_parent_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		p, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Demon Dogs"})
		ormtest.AssertNoError(t, err)
		if p.ModelMeta() != PlaceMeta {
			t.Fatalf("expected PlaceMeta, got %v", p.ModelMeta())
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_parent_child_one_to_one_link", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		pDemon, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Demon Dogs"})
		ormtest.AssertNoError(t, err)
		pDemonRest, err := pDemon.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		rDemon, err := RestaurantObjects(db).Get(ctx, orm.KV{"name": "Demon Dogs"})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(pDemonRest, rDemon) {
			t.Fatalf("expected Place.restaurant == Restaurant")
		}

		pMiron, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Ristorante Miron"})
		ormtest.AssertNoError(t, err)
		pMironRest, err := pMiron.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		pMironIR, err := pMironRest.Italianrestaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		irMiron, err := ItalianRestaurantObjects(db).Get(ctx, orm.KV{"name": "Ristorante Miron"})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(pMironIR, irMiron) {
			t.Fatalf("expected Place.restaurant.italianrestaurant == ItalianRestaurant")
		}

		rMiron, err := RestaurantObjects(db).Get(ctx, orm.KV{"name": "Ristorante Miron"})
		ormtest.AssertNoError(t, err)
		rMironIR, err := rMiron.Italianrestaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(rMironIR, irMiron) {
			t.Fatalf("expected Restaurant.italianrestaurant == ItalianRestaurant")
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_parent_child_one_to_one_link_on_nonrelated_objects", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		pDemon, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Demon Dogs"})
		ormtest.AssertNoError(t, err)
		pDemonRest, err := pDemon.Restaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		_, err = pDemonRest.Italianrestaurant(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
	})

	tc.RunCtx("ModelInheritanceDataTests/test_inherited_does_not_exist_exception", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		_, err := ItalianRestaurantObjects(db).Get(ctx, orm.KV{"name": "The Noodle Void"})
		ormtest.AssertDoesNotExist(t, err)
		if !errors.Is(err, dberr.ErrObjectDoesNotExist) {
			t.Fatalf("expected ErrObjectDoesNotExist, got %v", err)
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_inherited_multiple_objects_returned_exception", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		_, err := RestaurantObjects(db).Get(ctx)
		ormtest.AssertMultipleObjectsReturned(t, err)
		if !errors.Is(err, dberr.ErrMultipleObjectsReturned) {
			t.Fatalf("expected ErrMultipleObjectsReturned, got %v", err)
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_related_objects_for_inherited_models", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rest, ir := setupDataTests(t, ctx, db)
		s1, err := SupplierObjects(db).Create(ctx, orm.KV{"name": "Joe's Chickens", "address": "123 Sesame St"})
		ormtest.AssertNoError(t, err)
		s1Cust, err := s1.Customers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, s1Cust.Set(ctx, []any{rest, ir}))

		s2, err := SupplierObjects(db).Create(ctx, orm.KV{"name": "Luigi's Pasta", "address": "456 Sesame St"})
		ormtest.AssertNoError(t, err)
		s2Cust, err := s2.Customers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, s2Cust.Set(ctx, []any{ir}))

		p, err := PlaceObjects(db).Get(ctx, orm.KV{"name": "Joe's Chickens"})
		ormtest.AssertNoError(t, err)
		_, err = p.Restaurant(ctx, db)
		ormtest.AssertDoesNotExist(t, err)

		pSupp, err := p.Supplier(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(pSupp, s1) {
			t.Fatalf("expected p.Supplier == s1")
		}

		prov, err := orm.NewM2MManager(db, ir, "provider")
		ormtest.AssertNoError(t, err)
		provRows, err := prov.OrderBy("-name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(provRows) != 2 || provRows[0].(*Supplier).Name != "Luigi's Pasta" || provRows[1].(*Supplier).Name != "Joe's Chickens" {
			t.Fatalf("unexpected providers: %+v", provRows)
		}

		rFiltered, err := RestaurantObjects(db).Filter(orm.KV{"provider__name__contains": "Chickens"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rFiltered) != 2 || rFiltered[0].Name != "Ristorante Miron" || rFiltered[1].Name != "Demon Dogs" {
			t.Fatalf("unexpected restaurants: %+v", rFiltered)
		}

		irFiltered, err := ItalianRestaurantObjects(db).Filter(orm.KV{"provider__name__contains": "Chickens"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(irFiltered) != 1 || irFiltered[0].Name != "Ristorante Miron" {
			t.Fatalf("unexpected italian restaurants: %+v", irFiltered)
		}

		_, err = ParkingLotObjects(db).Create(ctx, orm.KV{"name": "Main St", "address": "111 Main St", "main_site": s1})
		ormtest.AssertNoError(t, err)
		_, err = ParkingLotObjects(db).Create(ctx, orm.KV{"name": "Well Lit", "address": "124 Sesame St", "main_site": ir})
		ormtest.AssertNoError(t, err)

		gotR, err := RestaurantObjects(db).Get(ctx, orm.KV{"lot__name": "Well Lit"})
		ormtest.AssertNoError(t, err)
		if gotR.Name != "Ristorante Miron" {
			t.Fatalf("expected 'Ristorante Miron', got %q", gotR.Name)
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_update_works_on_parent_and_child_models_at_once", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rest, _ := setupDataTests(t, ctx, db)
		rows, err := RestaurantObjects(db).Filter(orm.KV{"serves_hot_dogs": true, "name__contains": "D"}).Update(ctx, orm.KV{
			"name":            "Demon Puppies",
			"serves_hot_dogs": false,
		})
		ormtest.AssertNoError(t, err)
		if rows != 1 {
			t.Fatalf("expected 1 row updated, got %d", rows)
		}
		r1, err := RestaurantObjects(db).Get(ctx, orm.KV{"pk": rest.PK()})
		ormtest.AssertNoError(t, err)
		if r1.ServesHotDogs || r1.Name != "Demon Puppies" {
			t.Fatalf("expected Demon Puppies with serves_hot_dogs=false, got %+v", r1)
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_values_works_on_parent_model_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		vals, err := ItalianRestaurantObjects(db).Values(ctx, "name", "rating")
		ormtest.AssertNoError(t, err)
		if len(vals) != 1 || vals[0]["name"] != "Ristorante Miron" || vals[0]["rating"] != int64(4) {
			t.Fatalf("unexpected values: %+v", vals)
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_select_related_works_on_parent_model_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		ormtest.AssertNumQueries(t, db, 2, func() {
			items, err := ItalianRestaurantObjects(db).All().Fetch(ctx)
			ormtest.AssertNoError(t, err)
			chef, err := items[0].Chef(ctx, db)
			ormtest.AssertNoError(t, err)
			if chef == nil || chef.Name != "Albert" {
				t.Fatalf("expected Albert, got %+v", chef)
			}
		})
		ormtest.AssertNumQueries(t, db, 1, func() {
			items, err := ItalianRestaurantObjects(db).SelectRelated("chef").Fetch(ctx)
			ormtest.AssertNoError(t, err)
			chef, err := items[0].Chef(ctx, db)
			ormtest.AssertNoError(t, err)
			if chef == nil || chef.Name != "Albert" {
				t.Fatalf("expected Albert, got %+v", chef)
			}
		})
	})

	tc.RunCtx("ModelInheritanceDataTests/test_select_related_defer", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		qs := RestaurantObjects(db).SelectRelated("italianrestaurant").Defer("italianrestaurant__serves_gnocchi").OrderBy("rating")

		var objs []*Restaurant
		ormtest.AssertNumQueries(t, db, 1, func() {
			var err error
			objs, err = qs.All().Fetch(ctx)
			ormtest.AssertNoError(t, err)
		})
		irChild, err := objs[1].Italianrestaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if !irChild.State().IsDeferred("serves_gnocchi") {
			t.Fatalf("expected serves_gnocchi to be deferred on objs[1].Italianrestaurant")
		}
		ormtest.AssertNumQueries(t, db, 1, func() {
			ormtest.AssertNoError(t, irChild.RefreshFromDB(ctx, db, orm.WithRefreshFields("serves_gnocchi")))
		})
		if !irChild.ServesGnocchi {
			t.Fatalf("expected ServesGnocchi=true after refresh")
		}

		reloaded, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if reloaded[0].Name != "Demon Dogs" || reloaded[0].Rating.V != 2 {
			t.Fatalf("unexpected objs[0]: %+v", reloaded[0])
		}
		ir1, err := reloaded[1].Italianrestaurant(ctx, db)
		ormtest.AssertNoError(t, err)
		if ir1.Name != "Ristorante Miron" || ir1.Rating.V != 4 {
			t.Fatalf("unexpected objs[1].italianrestaurant: %+v", ir1)
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_parent_cache_reuse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		place, err := PlaceObjects(db).Create(ctx, orm.KV{"name": "P", "address": "A"})
		ormtest.AssertNoError(t, err)
		_, err = GrandChildObjects(db).Create(ctx, orm.KV{"email": "gc@example.com", "place": place})
		ormtest.AssertNoError(t, err)

		grandParent, err := GrandParentObjects(db).Latest(ctx, "pk")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 1, func() {
			got, err := grandParent.Place(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, place) {
				t.Fatalf("expected grandParent.Place == place")
			}
		})
		parent, err := grandParent.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			got, err := parent.Place(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, place) {
				t.Fatalf("expected parent.Place == place")
			}
		})
		child, err := parent.Child(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			got, err := child.Place(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, place) {
				t.Fatalf("expected child.Place == place")
			}
		})
		grandchild, err := child.Grandchild(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			got, err := grandchild.Place(ctx, db)
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, place) {
				t.Fatalf("expected grandchild.Place == place")
			}
		})
	})

	tc.RunCtx("ModelInheritanceDataTests/test_update_query_counts", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, ir := setupDataTests(t, ctx, db)
		ormtest.AssertNumQueries(t, db, 3, func() {
			ormtest.AssertNoError(t, ir.Save(ctx, db))
		})
	})

	tc.RunCtx("ModelInheritanceDataTests/test_filter_inherited_on_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		_, err := SupplierObjects(db).Create(ctx, orm.KV{"name": "Central market", "address": "610 some street"})
		ormtest.AssertNoError(t, err)

		res1, err := PlaceObjects(db).Filter(orm.KV{"supplier__isnull": false}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res1) != 1 || res1[0].Name != "Central market" {
			t.Fatalf("expected [Central market], got %+v", res1)
		}

		res2, err := PlaceObjects(db).Filter(orm.KV{"supplier__isnull": true}).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res2) != 2 || res2[0].Name != "Demon Dogs" || res2[1].Name != "Ristorante Miron" {
			t.Fatalf("expected [Demon Dogs, Ristorante Miron], got %+v", res2)
		}
	})

	tc.RunCtx("ModelInheritanceDataTests/test_exclude_inherited_on_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		setupDataTests(t, ctx, db)
		_, err := SupplierObjects(db).Create(ctx, orm.KV{"name": "Central market", "address": "610 some street"})
		ormtest.AssertNoError(t, err)

		res1, err := PlaceObjects(db).Exclude(orm.KV{"supplier__isnull": false}).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res1) != 2 || res1[0].Name != "Demon Dogs" || res1[1].Name != "Ristorante Miron" {
			t.Fatalf("expected [Demon Dogs, Ristorante Miron], got %+v", res1)
		}

		res2, err := PlaceObjects(db).Exclude(orm.KV{"supplier__isnull": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(res2) != 1 || res2[0].Name != "Central market" {
			t.Fatalf("expected [Central market], got %+v", res2)
		}
	})

	// =========================================================================
	// InheritanceSameModelNameTests (1 test)
	// =========================================================================

	tc.RunCtx("InheritanceSameModelNameTests/test_abstract_fk_related_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		referenced := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "referenced", ObjectName: "Referenced",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		relatedPattern := "%(app_label)s_%(class)s_references"
		localReferent := &orm.ModelMeta{
			AppLabel: "model_inheritance", ModelName: "referent", ObjectName: "Referent",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("reference", "model_inheritance.Referenced", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName(relatedPattern)),
			},
		}
		foreignReferent := &orm.ModelMeta{
			AppLabel: "tests", ModelName: "referent", ObjectName: "Referent",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("reference", "model_inheritance.Referenced", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName(relatedPattern)),
			},
		}
		ormtest.AssertNoError(t, reg.Register(referenced, localReferent, foreignReferent))
		ormtest.AssertNoError(t, reg.Finalize())

		if _, err := referenced.GetAnyField(relatedPattern); err == nil {
			t.Fatalf("expected unexpanded pattern %q not present on Referenced", relatedPattern)
		}
		r1, err := referenced.GetAnyField("model_inheritance_referent_references")
		ormtest.AssertNoError(t, err)
		if rel1, ok := r1.(orm.ReverseRelation); !ok || rel1.RelatedModel() != localReferent {
			t.Fatalf("expected model_inheritance_referent_references -> localReferent, got %#v", r1)
		}
		r2, err := referenced.GetAnyField("tests_referent_references")
		ormtest.AssertNoError(t, err)
		if rel2, ok := r2.(orm.ReverseRelation); !ok || rel2.RelatedModel() != foreignReferent {
			t.Fatalf("expected tests_referent_references -> foreignReferent, got %#v", r2)
		}
	})

	// =========================================================================
	// InheritanceUniqueTests (2 tests)
	// =========================================================================

	tc.RunCtx("InheritanceUniqueTests/test_unique", func(t *testing.T, ctx context.Context, db *conn.DB) {
		gp, err := GrandParentObjects(db).Create(ctx, orm.KV{
			"email":      "grand_parent@example.com",
			"first_name": "grand",
			"last_name":  "parent",
		})
		ormtest.AssertNoError(t, err)

		gc := NewGrandChild()
		gc.Email = gp.Email
		gc.FirstName = "grand"
		gc.LastName = "child"
		err = orm.ValidateUnique(ctx, db, gc)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
		if !strings.Contains(err.Error(), "Grand parent with this Email already exists.") {
			t.Fatalf("unexpected validation message: %v", err)
		}
	})

	tc.RunCtx("InheritanceUniqueTests/test_unique_together", func(t *testing.T, ctx context.Context, db *conn.DB) {
		gp, err := GrandParentObjects(db).Create(ctx, orm.KV{
			"email":      "grand_parent@example.com",
			"first_name": "grand",
			"last_name":  "parent",
		})
		ormtest.AssertNoError(t, err)

		gc := NewGrandChild()
		gc.Email = "grand_child@example.com"
		gc.FirstName = gp.FirstName
		gc.LastName = gp.LastName
		err = orm.ValidateUnique(ctx, db, gc)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
		if !strings.Contains(err.Error(), "Grand parent with this First name and Last name already exists.") {
			t.Fatalf("unexpected validation message: %v", err)
		}
	})
}

var _ = strValues
