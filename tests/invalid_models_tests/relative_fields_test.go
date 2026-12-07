package invalid_models_tests

import (
	"fmt"
	"testing"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

func TestRelativeFields(t *testing.T) {
	b := getTestBackend(t)

	// --- RelativeFieldTests (41) ---

	t.Run("RelativeFieldTests/test_valid_foreign_key_without_accessor", func(t *testing.T) {
		target := makeModel("Target", orm.NewIntegerField("model"))
		fld := orm.NewForeignKey("field", "invalid_models_tests.Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("+"))
		model := makeModel("Model", fld)
		reg := registerAndFinalize(t, target, model)
		assertChecksEqual(t, orm.CheckField(fld, model, reg, b), nil)
	})

	t.Run("RelativeFieldTests/test_foreign_key_to_missing_model", func(t *testing.T) {
		fld := orm.NewForeignKey("foreign_key", "Rel1", orm.WithOnDelete(types.CASCADE))
		model := makeModel("Model", fld)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(fld, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E300", "Field defines a relation with model 'Rel1', which is either not installed, or is abstract.", fld),
		})
	})

	t.Run("RelativeFieldTests/test_foreign_key_to_isolate_apps_model", func(t *testing.T) {
		other := makeModel("OtherModel")
		fld := orm.NewForeignKey("foreign_key", "OtherModel", orm.WithOnDelete(types.CASCADE))
		model := makeModel("Model", fld)
		reg := registerAndFinalize(t, other, model)
		assertChecksEqual(t, orm.CheckField(fld, model, reg, b, orm.WithFromModel(model)), nil)
	})

	t.Run("RelativeFieldTests/test_many_to_many_to_missing_model", func(t *testing.T) {
		m2m := orm.NewManyToManyField("m2m", "Rel2")
		model := makeModel("Model", m2m)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(m2m, model, reg, b, orm.WithFromModel(model)), []orm.CheckMessage{
			errMsg("fields.E300", "Field defines a relation with model 'Rel2', which is either not installed, or is abstract.", m2m),
		})
	})

	t.Run("RelativeFieldTests/test_many_to_many_to_isolate_apps_model", func(t *testing.T) {
		other := makeModel("OtherModel")
		m2m := orm.NewManyToManyField("m2m", "OtherModel")
		model := makeModel("Model", m2m)
		reg := registerAndFinalize(t, other, model)
		assertChecksEqual(t, orm.CheckField(m2m, model, reg, b, orm.WithFromModel(model)), nil)
	})

	t.Run("RelativeFieldTests/test_auto_created_through_model", func(t *testing.T) {
		other := makeModel("OtherModel")
		m2m := orm.NewManyToManyField("many_to_many_rel", "invalid_models_tests.OtherModel")
		m2mModel := makeModel("M2MModel", m2m)
		o2o := orm.NewOneToOneField("one_to_one_rel", "invalid_models_tests.M2MModel_many_to_many_rel", orm.WithOnDelete(types.CASCADE))
		o2oModel := makeModel("O2OModel", o2o)
		reg := registerAndFinalize(t, other, m2mModel, o2oModel)
		assertChecksEqual(t, orm.CheckField(o2o, o2oModel, reg, b, orm.WithFromModel(o2oModel)), nil)
	})

	t.Run("RelativeFieldTests/test_many_to_many_with_useless_options", func(t *testing.T) {
		model := makeModel("Model", orm.NewCharField("name", orm.WithMaxLength(20)))
		m2m := orm.NewManyToManyField("m2m", "invalid_models_tests.Model",
			orm.WithRelFieldOption(orm.WithNull()),
			orm.WithRelFieldOption(orm.WithValidators(orm.ValidatorFunc(func(any) error { return nil }))),
			orm.WithRelFieldOption(orm.WithComment("Column comment")),
		)
		modelM2M := makeModel("ModelM2M", m2m)
		reg := registerAndFinalize(t, model, modelM2M)

		assertChecksEqual(t, orm.CheckModel(modelM2M, reg, b), []orm.CheckMessage{
			errMsg("fields.W340", "null has no effect on ManyToManyField.", m2m),
			errMsg("fields.W341", "ManyToManyField does not support validators.", m2m),
			errMsg("fields.W346", "db_comment has no effect on ManyToManyField.", m2m),
		})
	})

	t.Run("RelativeFieldTests/test_many_to_many_with_useless_related_name", func(t *testing.T) {
		m2m := orm.NewManyToManyField("m2m", "self", orm.WithRelatedName("children"))
		modelM2M := makeModel("ModelM2M", m2m)
		reg := registerAndFinalize(t, modelM2M)

		assertChecksEqual(t, orm.CheckModel(modelM2M, reg, b), []orm.CheckMessage{
			errMsg("fields.W345", `related_name has no effect on ManyToManyField with a symmetrical relationship, e.g. to "self".`, m2m),
		})
	})

	t.Run("RelativeFieldTests/test_ambiguous_relationship_model_from", func(t *testing.T) {
		person := makeModel("Person")
		m2m := orm.NewManyToManyField("field", "Person", orm.WithThrough("AmbiguousRelationship"))
		group := makeModel("Group", m2m)
		ambig := makeModel("AmbiguousRelationship",
			orm.NewForeignKey("person", "Person", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("first_group", "Group", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("first")),
			orm.NewForeignKey("second_group", "Group", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("second")),
		)
		reg := registerAll(t, person, group, ambig)

		assertChecksEqual(t, orm.CheckField(m2m, group, reg, b, orm.WithFromModel(group)), []orm.CheckMessage{
			errMsg("fields.E334",
				"The model is used as an intermediate model by 'invalid_models_tests.Group.field', but it has more than one foreign key from 'Group', which is ambiguous. You must specify which foreign key Django should use via the through_fields keyword argument.",
				m2m,
				`If you want to create a recursive relationship, use ManyToManyField("self", through="AmbiguousRelationship").`,
			),
		})
	})

	t.Run("RelativeFieldTests/test_ambiguous_relationship_model_to", func(t *testing.T) {
		person := makeModel("Person")
		m2m := orm.NewManyToManyField("field", "Person", orm.WithThrough("AmbiguousRelationship"), orm.WithRelatedName("tertiary"))
		group := makeModel("Group", m2m)
		ambig := makeModel("AmbiguousRelationship",
			orm.NewForeignKey("first_person", "Person", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("first")),
			orm.NewForeignKey("second_person", "Person", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("second")),
			orm.NewForeignKey("second_model", "Group", orm.WithOnDelete(types.CASCADE)),
		)
		reg := registerAll(t, person, group, ambig)

		assertChecksEqual(t, orm.CheckField(m2m, group, reg, b, orm.WithFromModel(group)), []orm.CheckMessage{
			errMsg("fields.E335",
				"The model is used as an intermediate model by 'invalid_models_tests.Group.field', but it has more than one foreign key to 'Person', which is ambiguous. You must specify which foreign key Django should use via the through_fields keyword argument.",
				m2m,
				`If you want to create a recursive relationship, use ManyToManyField("self", through="AmbiguousRelationship").`,
			),
		})
	})

	t.Run("RelativeFieldTests/test_relationship_model_with_foreign_key_to_wrong_model", func(t *testing.T) {
		wrong := makeModel("WrongModel")
		person := makeModel("Person")
		m2m := orm.NewManyToManyField("members", "Person", orm.WithThrough("InvalidRelationship"))
		group := makeModel("Group", m2m)
		invRel := makeModel("InvalidRelationship",
			orm.NewForeignKey("person", "Person", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("wrong_foreign_key", "WrongModel", orm.WithOnDelete(types.CASCADE)),
		)
		reg := registerAll(t, wrong, person, group, invRel)

		assertChecksEqual(t, orm.CheckField(m2m, group, reg, b, orm.WithFromModel(group)), []orm.CheckMessage{
			errMsg("fields.E336", "The model is used as an intermediate model by 'invalid_models_tests.Group.members', but it does not have a foreign key to 'Group' or 'Person'.", invRel),
		})
	})

	t.Run("RelativeFieldTests/test_relationship_model_missing_foreign_key", func(t *testing.T) {
		person := makeModel("Person")
		m2m := orm.NewManyToManyField("members", "Person", orm.WithThrough("InvalidRelationship"))
		group := makeModel("Group", m2m)
		invRel := makeModel("InvalidRelationship",
			orm.NewForeignKey("group", "Group", orm.WithOnDelete(types.CASCADE)),
		)
		reg := registerAll(t, person, group, invRel)

		assertChecksEqual(t, orm.CheckField(m2m, group, reg, b, orm.WithFromModel(group)), []orm.CheckMessage{
			errMsg("fields.E336", "The model is used as an intermediate model by 'invalid_models_tests.Group.members', but it does not have a foreign key to 'Group' or 'Person'.", invRel),
		})
	})

	t.Run("RelativeFieldTests/test_missing_relationship_model", func(t *testing.T) {
		person := makeModel("Person")
		m2m := orm.NewManyToManyField("members", "Person", orm.WithThrough("MissingM2MModel"))
		group := makeModel("Group", m2m)
		reg := registerAll(t, person, group)

		assertChecksEqual(t, orm.CheckField(m2m, group, reg, b, orm.WithFromModel(group)), []orm.CheckMessage{
			errMsg("fields.E331", "Field specifies a many-to-many relation through model 'MissingM2MModel', which has not been installed.", m2m),
		})
	})

	t.Run("RelativeFieldTests/test_missing_relationship_model_on_model_check", func(t *testing.T) {
		person := makeModel("Person")
		m2m := orm.NewManyToManyField("members", "Person", orm.WithThrough("MissingM2MModel"))
		group := makeModel("Group", m2m)
		reg := registerAll(t, person, group)

		assertChecksEqual(t, orm.CheckModel(group, reg, b), []orm.CheckMessage{
			errMsg("fields.E331", "Field specifies a many-to-many relation through model 'MissingM2MModel', which has not been installed.", m2m),
		})
	})

	t.Run("RelativeFieldTests/test_many_to_many_through_isolate_apps_model", func(t *testing.T) {
		gm := makeModel("GroupMember",
			orm.NewForeignKey("person", "Person", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("group", "Group", orm.WithOnDelete(types.CASCADE)),
		)
		person := makeModel("Person")
		m2m := orm.NewManyToManyField("members", "Person", orm.WithThrough("GroupMember"))
		group := makeModel("Group", m2m)
		reg := registerAndFinalize(t, gm, person, group)

		assertChecksEqual(t, orm.CheckField(m2m, group, reg, b, orm.WithFromModel(group)), nil)
	})

	t.Run("RelativeFieldTests/test_too_many_foreign_keys_in_self_referential_model", func(t *testing.T) {
		m2m := orm.NewManyToManyField("friends", "self", orm.WithThrough("InvalidRelationship"), orm.WithSymmetrical(false))
		person := makeModel("Person", m2m)
		invRel := makeModel("InvalidRelationship",
			orm.NewForeignKey("first", "Person", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("rel_from_set_2")),
			orm.NewForeignKey("second", "Person", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("rel_to_set_2")),
			orm.NewForeignKey("third", "Person", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("too_many_by_far")),
		)
		reg := registerAll(t, person, invRel)

		assertChecksEqual(t, orm.CheckField(m2m, person, reg, b, orm.WithFromModel(person)), []orm.CheckMessage{
			errMsg("fields.E333",
				"The model is used as an intermediate model by 'invalid_models_tests.Person.friends', but it has more than two foreign keys to 'Person', which is ambiguous. You must specify which two foreign keys Django should use via the through_fields keyword argument.",
				invRel,
				"Use through_fields to specify which two foreign keys Django should use.",
			),
		})
	})

	t.Run("RelativeFieldTests/test_foreign_key_to_abstract_model", func(t *testing.T) {
		abs := makeAbstractModel("AbstractModel")
		f1 := orm.NewForeignKey("rel_string_foreign_key", "AbstractModel", orm.WithOnDelete(types.CASCADE))
		f2 := orm.NewForeignKey("rel_class_foreign_key", "AbstractModel", orm.WithTargetMeta(abs), orm.WithOnDelete(types.CASCADE))
		model := makeModel("Model", f1, f2)
		reg := registerAll(t, abs, model)

		for _, fld := range []orm.Field{f1, f2} {
			assertChecksEqual(t, orm.CheckField(fld, model, reg, b), []orm.CheckMessage{
				errMsg("fields.E300", "Field defines a relation with model 'AbstractModel', which is either not installed, or is abstract.", fld),
			})
		}
	})

	t.Run("RelativeFieldTests/test_m2m_to_abstract_model", func(t *testing.T) {
		abs := makeAbstractModel("AbstractModel")
		f1 := orm.NewManyToManyField("rel_string_m2m", "AbstractModel")
		f2 := orm.NewManyToManyField("rel_class_m2m", "AbstractModel", orm.WithTargetMeta(abs))
		model := makeModel("Model", f1, f2)
		reg := registerAll(t, abs, model)

		for _, fld := range []orm.Field{f1, f2} {
			assertChecksEqual(t, orm.CheckField(fld, model, reg, b, orm.WithFromModel(model)), []orm.CheckMessage{
				errMsg("fields.E300", "Field defines a relation with model 'AbstractModel', which is either not installed, or is abstract.", fld),
			})
		}
	})

	t.Run("RelativeFieldTests/test_unique_m2m", func(t *testing.T) {
		person := makeModel("Person", orm.NewCharField("name", orm.WithMaxLength(5)))
		m2m := orm.NewManyToManyField("members", "Person", orm.WithRelFieldOption(orm.WithUnique()))
		group := makeModel("Group", m2m)
		reg := registerAndFinalize(t, person, group)

		assertChecksEqual(t, orm.CheckField(m2m, group, reg, b, orm.WithFromModel(group)), []orm.CheckMessage{
			errMsg("fields.E330", "ManyToManyFields cannot be unique.", m2m),
		})
	})

	t.Run("RelativeFieldTests/test_foreignkey_to_model_with_composite_primary_key", func(t *testing.T) {
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		parent := makeModel("Parent", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		fClass := orm.NewForeignKey("rel_class_parent", "Parent", orm.WithTargetMeta(parent), orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("child_class_set"))
		fStr := orm.NewForeignKey("rel_string_parent", "Parent", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("child_string_set"))
		child := makeModel("Child", fClass, fStr)
		reg := registerAll(t, parent, child)

		msg := "Field defines a relation involving model 'Parent' which has a CompositePrimaryKey and such relations are not supported."
		assertChecksEqual(t, orm.CheckField(fStr, child, reg, b), []orm.CheckMessage{errMsg("fields.E347", msg, fStr)})
		assertChecksEqual(t, orm.CheckField(fClass, child, reg, b), []orm.CheckMessage{errMsg("fields.E347", msg, fClass)})
	})

	t.Run("RelativeFieldTests/test_many_to_many_to_model_with_composite_primary_key", func(t *testing.T) {
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		parent := makeModel("Parent", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		fClass := orm.NewManyToManyField("rel_class_parent", "Parent", orm.WithTargetMeta(parent), orm.WithRelatedName("child_class_set"))
		fStr := orm.NewManyToManyField("rel_string_parent", "Parent", orm.WithRelatedName("child_string_set"))
		child := makeModel("Child", fClass, fStr)
		reg := registerAll(t, parent, child)

		msg := "Field defines a relation involving model 'Parent' which has a CompositePrimaryKey and such relations are not supported."
		assertChecksEqual(t, orm.CheckField(fStr, child, reg, b, orm.WithFromModel(child)), []orm.CheckMessage{errMsg("fields.E347", msg, fStr)})
		assertChecksEqual(t, orm.CheckField(fClass, child, reg, b, orm.WithFromModel(child)), []orm.CheckMessage{errMsg("fields.E347", msg, fClass)})
	})

	t.Run("RelativeFieldTests/test_many_to_many_from_model_with_composite_primary_key", func(t *testing.T) {
		parent := makeModel("Parent", orm.NewCharField("name", orm.WithMaxLength(20)))
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		parentsM2M := orm.NewManyToManyField("parents", "Parent", orm.WithTargetMeta(parent))
		child := makeModel("Child", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)), parentsM2M)
		reg := registerAll(t, parent, child)

		msg := "Field defines a relation involving model 'Child' which has a CompositePrimaryKey and such relations are not supported."
		assertChecksEqual(t, orm.CheckField(parentsM2M, child, reg, b, orm.WithFromModel(child)), []orm.CheckMessage{errMsg("fields.E347", msg, parentsM2M)})
	})

	t.Run("RelativeFieldTests/test_foreign_key_to_non_unique_field", func(t *testing.T) {
		target := makeModel("Target", orm.NewIntegerField("bad"))
		fk := orm.NewForeignKey("foreign_key", "Target", orm.WithOnDelete(types.CASCADE), orm.WithToField("bad"))
		model := makeModel("Model", fk)
		reg := registerAndFinalize(t, target, model)

		assertChecksEqual(t, orm.CheckField(fk, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E311", "'Target.bad' must be unique because it is referenced by a foreign key.", fk, "Add unique=True to this field or add a UniqueConstraint (without condition) in the model Meta.constraints."),
		})
	})

	t.Run("RelativeFieldTests/test_foreign_key_to_non_unique_field_under_explicit_model", func(t *testing.T) {
		target := makeModel("Target", orm.NewIntegerField("bad"))
		fk := orm.NewForeignKey("field", "Target", orm.WithTargetMeta(target), orm.WithOnDelete(types.CASCADE), orm.WithToField("bad"))
		model := makeModel("Model", fk)
		reg := registerAndFinalize(t, target, model)

		assertChecksEqual(t, orm.CheckField(fk, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E311", "'Target.bad' must be unique because it is referenced by a foreign key.", fk, "Add unique=True to this field or add a UniqueConstraint (without condition) in the model Meta.constraints."),
		})
	})

	t.Run("RelativeFieldTests/test_foreign_key_to_partially_unique_field", func(t *testing.T) {
		target := makeModel("Target", orm.NewIntegerField("source"))
		target.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("tfktpuf_partial_unique", []string{"source"}, orm.WithCondition(orm.Q(orm.KV{"pk__gt": 2}))),
		}
		fk := orm.NewForeignKey("field", "Target", orm.WithTargetMeta(target), orm.WithOnDelete(types.CASCADE), orm.WithToField("source"))
		model := makeModel("Model", fk)
		reg := registerAndFinalize(t, target, model)

		assertChecksEqual(t, orm.CheckField(fk, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E311", "'Target.source' must be unique because it is referenced by a foreign key.", fk, "Add unique=True to this field or add a UniqueConstraint (without condition) in the model Meta.constraints."),
		})
	})

	t.Run("RelativeFieldTests/test_foreign_key_to_unique_field_with_meta_constraint", func(t *testing.T) {
		target := makeModel("Target", orm.NewIntegerField("source"))
		target.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("tfktufwmc_unique", []string{"source"}),
		}
		fk := orm.NewForeignKey("field", "Target", orm.WithTargetMeta(target), orm.WithOnDelete(types.CASCADE), orm.WithToField("source"))
		model := makeModel("Model", fk)
		reg := registerAndFinalize(t, target, model)

		assertChecksEqual(t, orm.CheckField(fk, model, reg, b), nil)
	})

	t.Run("RelativeFieldTests/test_foreign_object_to_non_unique_fields", func(t *testing.T) {
		person := makeModel("Person", orm.NewIntegerField("country_id"), orm.NewIntegerField("city_id"))
		fo := orm.NewForeignObject("person", "Person", []string{"person_country_id", "person_city_id"}, []string{"country_id", "city_id"}, orm.WithTargetMeta(person), orm.WithOnDelete(types.CASCADE))
		mem := makeModel("MMembership", orm.NewIntegerField("person_country_id"), orm.NewIntegerField("person_city_id"), fo)
		reg := registerAndFinalize(t, person, mem)

		assertChecksEqual(t, orm.CheckField(fo, mem, reg, b), []orm.CheckMessage{
			errMsg("fields.E310", "No subset of the fields 'country_id', 'city_id' on model 'Person' is unique.", fo, "Mark a single field as unique=True or add a set of fields to a unique constraint (via unique_together or a UniqueConstraint (without condition) in the model Meta.constraints)."),
		})
	})

	t.Run("RelativeFieldTests/test_foreign_object_to_partially_unique_field", func(t *testing.T) {
		person := makeModel("Person", orm.NewIntegerField("country_id"), orm.NewIntegerField("city_id"))
		person.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("tfotpuf_partial_unique", []string{"country_id", "city_id"}, orm.WithCondition(orm.Q(orm.KV{"pk__gt": 2}))),
		}
		fo := orm.NewForeignObject("person", "Person", []string{"person_country_id", "person_city_id"}, []string{"country_id", "city_id"}, orm.WithTargetMeta(person), orm.WithOnDelete(types.CASCADE))
		mem := makeModel("MMembership", orm.NewIntegerField("person_country_id"), orm.NewIntegerField("person_city_id"), fo)
		reg := registerAndFinalize(t, person, mem)

		assertChecksEqual(t, orm.CheckField(fo, mem, reg, b), []orm.CheckMessage{
			errMsg("fields.E310", "No subset of the fields 'country_id', 'city_id' on model 'Person' is unique.", fo, "Mark a single field as unique=True or add a set of fields to a unique constraint (via unique_together or a UniqueConstraint (without condition) in the model Meta.constraints)."),
		})
	})

	t.Run("RelativeFieldTests/test_foreign_object_to_unique_field_with_meta_constraint", func(t *testing.T) {
		person := makeModel("Person", orm.NewIntegerField("country_id"), orm.NewIntegerField("city_id"))
		person.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("tfotpuf_unique", []string{"country_id", "city_id"}),
		}
		fo := orm.NewForeignObject("person", "Person", []string{"person_country_id", "person_city_id"}, []string{"country_id", "city_id"}, orm.WithTargetMeta(person), orm.WithOnDelete(types.CASCADE))
		mem := makeModel("MMembership", orm.NewIntegerField("person_country_id"), orm.NewIntegerField("person_city_id"), fo)
		reg := registerAndFinalize(t, person, mem)

		assertChecksEqual(t, orm.CheckField(fo, mem, reg, b), nil)
	})

	t.Run("RelativeFieldTests/test_on_delete_set_null_on_non_nullable_field", func(t *testing.T) {
		person := makeModel("Person")
		fk := orm.NewForeignKey("foreign_key", "Person", orm.WithOnDelete(types.SET_NULL))
		model := makeModel("Model", fk)
		reg := registerAndFinalize(t, person, model)

		assertChecksEqual(t, orm.CheckField(fk, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E320", "Field specifies on_delete=SET_NULL, but cannot be null.", fk, "Set null=True argument on the field, or change the on_delete rule."),
		})
	})

	t.Run("RelativeFieldTests/test_on_delete_set_default_without_default_value", func(t *testing.T) {
		person := makeModel("Person")
		fk := orm.NewForeignKey("foreign_key", "Person", orm.WithOnDelete(types.SET_DEFAULT))
		model := makeModel("Model", fk)
		reg := registerAndFinalize(t, person, model)

		assertChecksEqual(t, orm.CheckField(fk, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E321", "Field specifies on_delete=SET_DEFAULT, but has no default value.", fk, "Set a default value, or change the on_delete rule."),
		})
	})

	t.Run("RelativeFieldTests/test_nullable_primary_key", func(t *testing.T) {
		fld := orm.NewIntegerField("field", orm.WithPrimaryKey(), orm.WithNull())
		model := makeModel("Model", fld)
		reg := registerAll(t, model)

		noEmptyNullBackend := stubBackend{
			Backend:  b,
			features: stubFeatures{Features: b.Features(), emptyStringsAsNull: boolPtr(false)},
		}
		assertChecksEqual(t, orm.CheckField(fld, model, reg, noEmptyNullBackend), []orm.CheckMessage{
			errMsg("fields.E007", "Primary keys must not have null=True.", fld, "Set null=False on the field, or remove primary_key=True argument."),
		})
	})

	t.Run("RelativeFieldTests/test_not_swapped_model", func(t *testing.T) {
		swappable := makeModel("SwappableModel")
		swappable.Swappable = "TEST_SWAPPABLE_MODEL"
		fk1 := orm.NewForeignKey("explicit_fk", "invalid_models_tests.SwappableModel", orm.WithTargetMeta(swappable), orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("explicit_fk"))
		fk2 := orm.NewForeignKey("implicit_fk", "invalid_models_tests.SwappableModel", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("implicit_fk"))
		m2m1 := orm.NewManyToManyField("explicit_m2m", "invalid_models_tests.SwappableModel", orm.WithTargetMeta(swappable), orm.WithRelatedName("explicit_m2m"))
		m2m2 := orm.NewManyToManyField("implicit_m2m", "invalid_models_tests.SwappableModel", orm.WithRelatedName("implicit_m2m"))
		model := makeModel("Model", fk1, fk2, m2m1, m2m2)
		reg := registerAndFinalize(t, swappable, model)

		assertChecksEqual(t, orm.CheckField(fk1, model, reg, b), nil)
		assertChecksEqual(t, orm.CheckField(fk2, model, reg, b), nil)
		assertChecksEqual(t, orm.CheckField(m2m1, model, reg, b, orm.WithFromModel(model)), nil)
		assertChecksEqual(t, orm.CheckField(m2m2, model, reg, b, orm.WithFromModel(model)), nil)
	})

	t.Run("RelativeFieldTests/test_referencing_to_swapped_model", func(t *testing.T) {
		replacement := makeModel("Replacement")
		swapped := makeModel("SwappedModel")
		swapped.Swappable = "TEST_SWAPPED_MODEL"
		fk1 := orm.NewForeignKey("explicit_fk", "invalid_models_tests.SwappedModel", orm.WithTargetMeta(swapped), orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("explicit_fk"))
		fk2 := orm.NewForeignKey("implicit_fk", "invalid_models_tests.SwappedModel", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("implicit_fk"))
		m2m1 := orm.NewManyToManyField("explicit_m2m", "invalid_models_tests.SwappedModel", orm.WithTargetMeta(swapped), orm.WithRelatedName("explicit_m2m"))
		m2m2 := orm.NewManyToManyField("implicit_m2m", "invalid_models_tests.SwappedModel", orm.WithRelatedName("implicit_m2m"))
		model := makeModel("Model", fk1, fk2, m2m1, m2m2)
		reg := registerAll(t, replacement, swapped, model)

		settingsOpt := orm.WithCheckSettings(map[string]string{"TEST_SWAPPED_MODEL": "invalid_models_tests.Replacement"})
		for _, fld := range []orm.Field{fk1, fk2, m2m1, m2m2} {
			assertChecksEqual(t, orm.CheckField(fld, model, reg, b, orm.WithFromModel(model), settingsOpt), []orm.CheckMessage{
				errMsg("fields.E301", "Field defines a relation with the model 'invalid_models_tests.SwappedModel', which has been swapped out.", fld, "Update the relation to point at 'settings.TEST_SWAPPED_MODEL'."),
			})
		}
	})

	t.Run("RelativeFieldTests/test_related_field_has_invalid_related_name", func(t *testing.T) {
		invalidNames := []string{
			"0_begins_with_digit",
			"!_begins_with_illegal_non_alphanumeric",
			"\t_begins_with_whitespace",
			"contains_!_illegal_non_alphanumeric",
			"contains_\t_whitespace",
			"ends_with_with_illegal_non_alphanumeric_!",
			"ends_with_whitespace_\t",
			"with",
			"related_name\n",
			"",
			"，",
		}
		parent := makeModel("Parent")
		for _, inv := range invalidNames {
			fk := orm.NewForeignKey("parent", "Parent", orm.WithOnDelete(types.CASCADE), orm.WithExplicitRelatedName(inv))
			childName := "Child" + inv
			child := makeModel(childName, fk)
			reg := registerAll(t, parent, child)

			assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
				errMsg("fields.E306", fmt.Sprintf("The name '%s' is invalid related_name for field %s.parent", inv, childName), fk, "Related name must be a valid Python identifier or end with a '+'"),
			})
		}
	})

	t.Run("RelativeFieldTests/test_related_field_has_valid_related_name", func(t *testing.T) {
		validNames := []string{
			"a_starts_with_lowercase",
			"A_tarts_with_uppercase",
			"_starts_with_underscore",
			"contains_0_digit",
			"ends_with_plus+",
			"_+",
			"+",
			"試",
			"試驗+",
		}
		parent := makeModel("Parent")
		for _, rn := range validNames {
			fk := orm.NewForeignKey("parent", "Parent", orm.WithOnDelete(types.CASCADE), orm.WithExplicitRelatedName(rn))
			child := makeModel("Child"+rn, fk)
			reg := registerAndFinalize(t, parent, child)
			assertChecksEqual(t, orm.CheckModel(child, reg, b), nil)
		}
	})

	t.Run("RelativeFieldTests/test_to_fields_exist", func(t *testing.T) {
		parent := makeModel("Parent")
		fo := orm.NewForeignObject("parent", "Parent", []string{"a", "b"}, []string{"a", "b"}, orm.WithTargetMeta(parent), orm.WithOnDelete(types.SET_NULL))
		child := makeModel("Child", orm.NewPositiveIntegerField("a"), orm.NewPositiveIntegerField("b"), fo)
		reg := registerAll(t, parent, child)

		assertChecksEqual(t, orm.CheckField(fo, child, reg, b), []orm.CheckMessage{
			errMsg("fields.E312", "The to_field 'a' doesn't exist on the related model 'invalid_models_tests.Parent'.", fo),
			errMsg("fields.E312", "The to_field 'b' doesn't exist on the related model 'invalid_models_tests.Parent'.", fo),
		})
	})

	t.Run("RelativeFieldTests/test_to_fields_not_checked_if_related_model_doesnt_exist", func(t *testing.T) {
		fo := orm.NewForeignObject("parent", "invalid_models_tests.Parent", []string{"a", "b"}, []string{"a", "b"}, orm.WithOnDelete(types.SET_NULL))
		child := makeModel("Child", orm.NewPositiveIntegerField("a"), orm.NewPositiveIntegerField("b"), fo)
		reg := registerAll(t, child)

		assertChecksEqual(t, orm.CheckField(fo, child, reg, b), []orm.CheckMessage{
			errMsg("fields.E300", "Field defines a relation with model 'invalid_models_tests.Parent', which is either not installed, or is abstract.", fo),
		})
	})

	t.Run("RelativeFieldTests/test_to_fields_with_composite_primary_key", func(t *testing.T) {
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		parent := makeModel("Parent", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		fo := orm.NewForeignObject("parent", "Parent", []string{"a", "b"}, []string{"pk", "version"}, orm.WithTargetMeta(parent), orm.WithOnDelete(types.SET_NULL))
		child := makeModel("Child", orm.NewIntegerField("a"), orm.NewIntegerField("b"), fo)
		reg := registerAll(t, parent, child)

		assertChecksEqual(t, orm.CheckField(fo, child, reg, b), []orm.CheckMessage{
			errMsg("fields.E347", "Field defines a relation involving model 'Parent' which has a CompositePrimaryKey and such relations are not supported.", fo),
		})
	})

	t.Run("RelativeFieldTests/test_to_field_to_composite_primery_key", func(t *testing.T) {
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		parent := makeModel("Parent", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		fk := orm.NewForeignKey("parent", "Parent", orm.WithTargetMeta(parent), orm.WithOnDelete(types.CASCADE), orm.WithToField("pk"))
		child := makeModel("Child", fk)
		reg := registerAll(t, parent, child)

		assertChecksEqual(t, orm.CheckField(fk, child, reg, b), []orm.CheckMessage{
			errMsg("fields.E347", "Field defines a relation involving model 'Parent' which has a CompositePrimaryKey and such relations are not supported.", fk),
		})
	})

	t.Run("RelativeFieldTests/test_invalid_related_query_name", func(t *testing.T) {
		target := makeModel("Target")
		f1 := orm.NewForeignKey("first", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("contains__double"))
		f2 := orm.NewForeignKey("second", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedQueryName("ends_underscore_"))
		model := makeModel("Model", f1, f2)
		reg := registerAndFinalize(t, target, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E309", "Reverse query name 'contains__double' must not contain '__'.", f1, "Add or change a related_name or related_query_name argument for this field."),
			errMsg("fields.E308", "Reverse query name 'ends_underscore_' must not end with an underscore.", f2, "Add or change a related_name or related_query_name argument for this field."),
		})
	})

	// --- AccessorClashTests (9) ---

	runAccessorClash := func(t *testing.T, targetField, relField orm.Field) {
		t.Helper()
		another := makeModel("Another")
		target := makeModel("Target", targetField)
		model := makeModel("Model", relField)
		reg := registerAndFinalize(t, another, target, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E302",
				"Reverse accessor 'Target.model_set' for 'invalid_models_tests.Model.rel' clashes with field name 'invalid_models_tests.Target.model_set'.",
				relField,
				"Rename field 'invalid_models_tests.Target.model_set', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.rel'.",
			),
		})
	}

	t.Run("AccessorClashTests/test_fk_to_integer", func(t *testing.T) {
		runAccessorClash(t, orm.NewIntegerField("model_set"), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE)))
	})
	t.Run("AccessorClashTests/test_fk_to_fk", func(t *testing.T) {
		runAccessorClash(t, orm.NewForeignKey("model_set", "Another", orm.WithOnDelete(types.CASCADE)), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE)))
	})
	t.Run("AccessorClashTests/test_fk_to_m2m", func(t *testing.T) {
		runAccessorClash(t, orm.NewManyToManyField("model_set", "Another"), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE)))
	})
	t.Run("AccessorClashTests/test_m2m_to_integer", func(t *testing.T) {
		runAccessorClash(t, orm.NewIntegerField("model_set"), orm.NewManyToManyField("rel", "Target"))
	})
	t.Run("AccessorClashTests/test_m2m_to_fk", func(t *testing.T) {
		runAccessorClash(t, orm.NewForeignKey("model_set", "Another", orm.WithOnDelete(types.CASCADE)), orm.NewManyToManyField("rel", "Target"))
	})
	t.Run("AccessorClashTests/test_m2m_to_m2m", func(t *testing.T) {
		runAccessorClash(t, orm.NewManyToManyField("model_set", "Another"), orm.NewManyToManyField("rel", "Target"))
	})

	t.Run("AccessorClashTests/test_clash_between_accessors", func(t *testing.T) {
		target := makeModel("Target")
		fk := orm.NewForeignKey("foreign", "Target", orm.WithOnDelete(types.CASCADE))
		m2m := orm.NewManyToManyField("m2m", "Target")
		model := makeModel("Model", fk, m2m)
		reg := registerAndFinalize(t, target, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E304",
				"Reverse accessor 'Target.model_set' for 'invalid_models_tests.Model.foreign' clashes with reverse accessor for 'invalid_models_tests.Model.m2m'.",
				fk,
				"Add or change a related_name argument to the definition for 'invalid_models_tests.Model.foreign' or 'invalid_models_tests.Model.m2m'.",
			),
			errMsg("fields.E304",
				"Reverse accessor 'Target.model_set' for 'invalid_models_tests.Model.m2m' clashes with reverse accessor for 'invalid_models_tests.Model.foreign'.",
				m2m,
				"Add or change a related_name argument to the definition for 'invalid_models_tests.Model.m2m' or 'invalid_models_tests.Model.foreign'.",
			),
		})
	})

	t.Run("AccessorClashTests/test_m2m_to_m2m_with_inheritance", func(t *testing.T) {
		target := makeModel("Target")
		childrenM2M := orm.NewManyToManyField("children", "Child", orm.WithRelatedName("m2m_clash"), orm.WithRelatedQueryName("no_clash"))
		model := makeModel("Model", childrenM2M)
		parent := makeModel("Parent", orm.NewManyToManyField("m2m_clash", "Target"))
		parentPtr := orm.NewOneToOneField("parent_ptr", "invalid_models_tests.Parent", orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: parentPtr},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{parentPtr},
		}
		child.Normalize()
		reg := registerAndFinalize(t, target, parent, child, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E302",
				"Reverse accessor 'Child.m2m_clash' for 'invalid_models_tests.Model.children' clashes with field name 'invalid_models_tests.Child.m2m_clash'.",
				childrenM2M,
				"Rename field 'invalid_models_tests.Child.m2m_clash', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.children'.",
			),
		})
	})

	t.Run("AccessorClashTests/test_no_clash_for_hidden_related_name", func(t *testing.T) {
		stub := makeModel("Stub")
		m2mRel := makeModel("ManyToManyRel",
			orm.NewManyToManyField("thing1", "Stub", orm.WithRelatedName("+")),
			orm.NewManyToManyField("thing2", "Stub", orm.WithRelatedName("+")),
		)
		fkRel := makeModel("FKRel",
			orm.NewForeignKey("thing1", "Stub", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("+")),
			orm.NewForeignKey("thing2", "Stub", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("+")),
		)
		reg := registerAndFinalize(t, stub, m2mRel, fkRel)

		assertChecksEqual(t, orm.CheckModel(m2mRel, reg, b), nil)
		assertChecksEqual(t, orm.CheckModel(fkRel, reg, b), nil)
	})

	// --- ReverseQueryNameClashTests (7) ---

	runReverseQueryNameClash := func(t *testing.T, targetField, relField orm.Field) {
		t.Helper()
		another := makeModel("Another")
		target := makeModel("Target", targetField)
		model := makeModel("Model", relField)
		reg := registerAndFinalize(t, another, target, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E303",
				"Reverse query name for 'invalid_models_tests.Model.rel' clashes with field name 'invalid_models_tests.Target.model'.",
				relField,
				"Rename field 'invalid_models_tests.Target.model', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.rel'.",
			),
		})
	}

	t.Run("ReverseQueryNameClashTests/test_fk_to_integer", func(t *testing.T) {
		runReverseQueryNameClash(t, orm.NewIntegerField("model"), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE)))
	})
	t.Run("ReverseQueryNameClashTests/test_fk_to_fk", func(t *testing.T) {
		runReverseQueryNameClash(t, orm.NewForeignKey("model", "Another", orm.WithOnDelete(types.CASCADE)), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE)))
	})
	t.Run("ReverseQueryNameClashTests/test_fk_to_m2m", func(t *testing.T) {
		runReverseQueryNameClash(t, orm.NewManyToManyField("model", "Another"), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE)))
	})
	t.Run("ReverseQueryNameClashTests/test_m2m_to_integer", func(t *testing.T) {
		runReverseQueryNameClash(t, orm.NewIntegerField("model"), orm.NewManyToManyField("rel", "Target"))
	})
	t.Run("ReverseQueryNameClashTests/test_m2m_to_fk", func(t *testing.T) {
		runReverseQueryNameClash(t, orm.NewForeignKey("model", "Another", orm.WithOnDelete(types.CASCADE)), orm.NewManyToManyField("rel", "Target"))
	})
	t.Run("ReverseQueryNameClashTests/test_m2m_to_m2m", func(t *testing.T) {
		runReverseQueryNameClash(t, orm.NewManyToManyField("model", "Another"), orm.NewManyToManyField("rel", "Target"))
	})

	t.Run("ReverseQueryNameClashTests/test_no_clash_across_apps_without_accessor", func(t *testing.T) {
		target := makeModelWithApp("invalid_models_tests", "Target")
		mBasic := makeModelWithApp("basic", "Model", orm.NewManyToManyField("m2m", "invalid_models_tests.Target", orm.WithTargetMeta(target), orm.WithRelatedName("+")))
		mInvalid := makeModelWithApp("invalid_models_tests", "Model", orm.NewManyToManyField("m2m", "invalid_models_tests.Target", orm.WithTargetMeta(target), orm.WithRelatedName("+")))
		reg := registerAndFinalize(t, target, mBasic, mInvalid)

		assertChecksEqual(t, orm.CheckModel(mInvalid, reg, b), nil)
		assertChecksEqual(t, orm.CheckModel(mBasic, reg, b), nil)
	})

	// --- ExplicitRelatedNameClashTests (6) ---

	runExplicitRelatedNameClash := func(t *testing.T, targetField, relField orm.Field) {
		t.Helper()
		another := makeModel("Another")
		target := makeModel("Target", targetField)
		model := makeModel("Model", relField)
		reg := registerAndFinalize(t, another, target, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E302",
				"Reverse accessor 'Target.clash' for 'invalid_models_tests.Model.rel' clashes with field name 'invalid_models_tests.Target.clash'.",
				relField,
				"Rename field 'invalid_models_tests.Target.clash', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.rel'.",
			),
			errMsg("fields.E303",
				"Reverse query name for 'invalid_models_tests.Model.rel' clashes with field name 'invalid_models_tests.Target.clash'.",
				relField,
				"Rename field 'invalid_models_tests.Target.clash', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.rel'.",
			),
		})
	}

	t.Run("ExplicitRelatedNameClashTests/test_fk_to_integer", func(t *testing.T) {
		runExplicitRelatedNameClash(t, orm.NewIntegerField("clash"), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("clash")))
	})
	t.Run("ExplicitRelatedNameClashTests/test_fk_to_fk", func(t *testing.T) {
		runExplicitRelatedNameClash(t, orm.NewForeignKey("clash", "Another", orm.WithOnDelete(types.CASCADE)), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("clash")))
	})
	t.Run("ExplicitRelatedNameClashTests/test_fk_to_m2m", func(t *testing.T) {
		runExplicitRelatedNameClash(t, orm.NewManyToManyField("clash", "Another"), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("clash")))
	})
	t.Run("ExplicitRelatedNameClashTests/test_m2m_to_integer", func(t *testing.T) {
		runExplicitRelatedNameClash(t, orm.NewIntegerField("clash"), orm.NewManyToManyField("rel", "Target", orm.WithRelatedName("clash")))
	})
	t.Run("ExplicitRelatedNameClashTests/test_m2m_to_fk", func(t *testing.T) {
		runExplicitRelatedNameClash(t, orm.NewForeignKey("clash", "Another", orm.WithOnDelete(types.CASCADE)), orm.NewManyToManyField("rel", "Target", orm.WithRelatedName("clash")))
	})
	t.Run("ExplicitRelatedNameClashTests/test_m2m_to_m2m", func(t *testing.T) {
		runExplicitRelatedNameClash(t, orm.NewManyToManyField("clash", "Another"), orm.NewManyToManyField("rel", "Target", orm.WithRelatedName("clash")))
	})

	// --- ExplicitRelatedQueryNameClashTests (12) ---

	runExplicitRelatedQueryNameClash := func(t *testing.T, targetField, relField orm.Field) {
		t.Helper()
		another := makeModel("Another")
		target := makeModel("Target", targetField)
		model := makeModel("Model", relField)
		reg := registerAndFinalize(t, another, target, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E303",
				"Reverse query name for 'invalid_models_tests.Model.rel' clashes with field name 'invalid_models_tests.Target.clash'.",
				relField,
				"Rename field 'invalid_models_tests.Target.clash', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.rel'.",
			),
		})
	}

	t.Run("ExplicitRelatedQueryNameClashTests/test_fk_to_integer", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewIntegerField("clash"), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_hidden_fk_to_integer", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewIntegerField("clash"), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("+"), orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_fk_to_fk", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewForeignKey("clash", "Another", orm.WithOnDelete(types.CASCADE)), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_hidden_fk_to_fk", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewForeignKey("clash", "Another", orm.WithOnDelete(types.CASCADE)), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("+"), orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_fk_to_m2m", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewManyToManyField("clash", "Another"), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_hidden_fk_to_m2m", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewManyToManyField("clash", "Another"), orm.NewForeignKey("rel", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("+"), orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_m2m_to_integer", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewIntegerField("clash"), orm.NewManyToManyField("rel", "Target", orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_hidden_m2m_to_integer", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewIntegerField("clash"), orm.NewManyToManyField("rel", "Target", orm.WithRelatedName("+"), orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_m2m_to_fk", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewForeignKey("clash", "Another", orm.WithOnDelete(types.CASCADE)), orm.NewManyToManyField("rel", "Target", orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_hidden_m2m_to_fk", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewForeignKey("clash", "Another", orm.WithOnDelete(types.CASCADE)), orm.NewManyToManyField("rel", "Target", orm.WithRelatedName("+"), orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_m2m_to_m2m", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewManyToManyField("clash", "Another"), orm.NewManyToManyField("rel", "Target", orm.WithRelatedQueryName("clash")))
	})
	t.Run("ExplicitRelatedQueryNameClashTests/test_hidden_m2m_to_m2m", func(t *testing.T) {
		runExplicitRelatedQueryNameClash(t, orm.NewManyToManyField("clash", "Another"), orm.NewManyToManyField("rel", "Target", orm.WithRelatedName("+"), orm.WithRelatedQueryName("clash")))
	})

	// --- SelfReferentialM2MClashTests (5) ---

	t.Run("SelfReferentialM2MClashTests/test_clash_between_accessors", func(t *testing.T) {
		f1 := orm.NewManyToManyField("first_m2m", "self", orm.WithSymmetrical(false))
		f2 := orm.NewManyToManyField("second_m2m", "self", orm.WithSymmetrical(false))
		model := makeModel("Model", f1, f2)
		reg := registerAndFinalize(t, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E304",
				"Reverse accessor 'Model.model_set' for 'invalid_models_tests.Model.first_m2m' clashes with reverse accessor for 'invalid_models_tests.Model.second_m2m'.",
				f1,
				"Add or change a related_name argument to the definition for 'invalid_models_tests.Model.first_m2m' or 'invalid_models_tests.Model.second_m2m'.",
			),
			errMsg("fields.E304",
				"Reverse accessor 'Model.model_set' for 'invalid_models_tests.Model.second_m2m' clashes with reverse accessor for 'invalid_models_tests.Model.first_m2m'.",
				f2,
				"Add or change a related_name argument to the definition for 'invalid_models_tests.Model.second_m2m' or 'invalid_models_tests.Model.first_m2m'.",
			),
		})
	})

	t.Run("SelfReferentialM2MClashTests/test_accessor_clash", func(t *testing.T) {
		fld := orm.NewManyToManyField("model_set", "self", orm.WithSymmetrical(false))
		model := makeModel("Model", fld)
		reg := registerAndFinalize(t, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E302",
				"Reverse accessor 'Model.model_set' for 'invalid_models_tests.Model.model_set' clashes with field name 'invalid_models_tests.Model.model_set'.",
				fld,
				"Rename field 'invalid_models_tests.Model.model_set', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.model_set'.",
			),
		})
	})

	t.Run("SelfReferentialM2MClashTests/test_reverse_query_name_clash", func(t *testing.T) {
		fld := orm.NewManyToManyField("model", "self", orm.WithSymmetrical(false))
		model := makeModel("Model", fld)
		reg := registerAndFinalize(t, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E303",
				"Reverse query name for 'invalid_models_tests.Model.model' clashes with field name 'invalid_models_tests.Model.model'.",
				fld,
				"Rename field 'invalid_models_tests.Model.model', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.model'.",
			),
		})
	})

	t.Run("SelfReferentialM2MClashTests/test_clash_under_explicit_related_name", func(t *testing.T) {
		m2m := orm.NewManyToManyField("m2m", "self", orm.WithSymmetrical(false), orm.WithRelatedName("clash"))
		model := makeModel("Model", orm.NewIntegerField("clash"), m2m)
		reg := registerAndFinalize(t, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E302",
				"Reverse accessor 'Model.clash' for 'invalid_models_tests.Model.m2m' clashes with field name 'invalid_models_tests.Model.clash'.",
				m2m,
				"Rename field 'invalid_models_tests.Model.clash', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.m2m'.",
			),
			errMsg("fields.E303",
				"Reverse query name for 'invalid_models_tests.Model.m2m' clashes with field name 'invalid_models_tests.Model.clash'.",
				m2m,
				"Rename field 'invalid_models_tests.Model.clash', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.m2m'.",
			),
		})
	})

	t.Run("SelfReferentialM2MClashTests/test_valid_model", func(t *testing.T) {
		model := makeModel("Model",
			orm.NewManyToManyField("first", "self", orm.WithSymmetrical(false), orm.WithRelatedName("first_accessor")),
			orm.NewManyToManyField("second", "self", orm.WithSymmetrical(false), orm.WithRelatedName("second_accessor")),
		)
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	// --- SelfReferentialFKClashTests (3) ---

	t.Run("SelfReferentialFKClashTests/test_accessor_clash", func(t *testing.T) {
		fld := orm.NewForeignKey("model_set", "Model", orm.WithOnDelete(types.CASCADE))
		model := makeModel("Model", fld)
		reg := registerAndFinalize(t, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E302",
				"Reverse accessor 'Model.model_set' for 'invalid_models_tests.Model.model_set' clashes with field name 'invalid_models_tests.Model.model_set'.",
				fld,
				"Rename field 'invalid_models_tests.Model.model_set', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.model_set'.",
			),
		})
	})

	t.Run("SelfReferentialFKClashTests/test_reverse_query_name_clash", func(t *testing.T) {
		fld := orm.NewForeignKey("model", "Model", orm.WithOnDelete(types.CASCADE))
		model := makeModel("Model", fld)
		reg := registerAndFinalize(t, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E303",
				"Reverse query name for 'invalid_models_tests.Model.model' clashes with field name 'invalid_models_tests.Model.model'.",
				fld,
				"Rename field 'invalid_models_tests.Model.model', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.model'.",
			),
		})
	})

	t.Run("SelfReferentialFKClashTests/test_clash_under_explicit_related_name", func(t *testing.T) {
		fk := orm.NewForeignKey("foreign", "Model", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("clash"))
		model := makeModel("Model", orm.NewCharField("clash", orm.WithMaxLength(10)), fk)
		reg := registerAndFinalize(t, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E302",
				"Reverse accessor 'Model.clash' for 'invalid_models_tests.Model.foreign' clashes with field name 'invalid_models_tests.Model.clash'.",
				fk,
				"Rename field 'invalid_models_tests.Model.clash', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.foreign'.",
			),
			errMsg("fields.E303",
				"Reverse query name for 'invalid_models_tests.Model.foreign' clashes with field name 'invalid_models_tests.Model.clash'.",
				fk,
				"Rename field 'invalid_models_tests.Model.clash', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.foreign'.",
			),
		})
	})

	// --- ComplexClashTests (2) ---

	t.Run("ComplexClashTests/test_complex_clash", func(t *testing.T) {
		target := makeModel("Target",
			orm.NewCharField("tgt_safe", orm.WithMaxLength(10)),
			orm.NewCharField("clash", orm.WithMaxLength(10)),
			orm.NewCharField("model", orm.WithMaxLength(10)),
			orm.NewCharField("clash1_set", orm.WithMaxLength(10)),
		)
		fk1 := orm.NewForeignKey("foreign_1", "Target", orm.WithTargetMeta(target), orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("id"))
		fk2 := orm.NewForeignKey("foreign_2", "Target", orm.WithTargetMeta(target), orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("src_safe"))
		m2m1 := orm.NewManyToManyField("m2m_1", "Target", orm.WithTargetMeta(target), orm.WithRelatedName("id"))
		m2m2 := orm.NewManyToManyField("m2m_2", "Target", orm.WithTargetMeta(target), orm.WithRelatedName("src_safe"))
		model := makeModel("Model", orm.NewCharField("src_safe", orm.WithMaxLength(10)), fk1, fk2, m2m1, m2m2)
		reg := registerAndFinalize(t, target, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E302", "Reverse accessor 'Target.id' for 'invalid_models_tests.Model.foreign_1' clashes with field name 'invalid_models_tests.Target.id'.", fk1, "Rename field 'invalid_models_tests.Target.id', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.foreign_1'."),
			errMsg("fields.E303", "Reverse query name for 'invalid_models_tests.Model.foreign_1' clashes with field name 'invalid_models_tests.Target.id'.", fk1, "Rename field 'invalid_models_tests.Target.id', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.foreign_1'."),
			errMsg("fields.E304", "Reverse accessor 'Target.id' for 'invalid_models_tests.Model.foreign_1' clashes with reverse accessor for 'invalid_models_tests.Model.m2m_1'.", fk1, "Add or change a related_name argument to the definition for 'invalid_models_tests.Model.foreign_1' or 'invalid_models_tests.Model.m2m_1'."),
			errMsg("fields.E305", "Reverse query name for 'invalid_models_tests.Model.foreign_1' clashes with reverse query name for 'invalid_models_tests.Model.m2m_1'.", fk1, "Add or change a related_name argument to the definition for 'invalid_models_tests.Model.foreign_1' or 'invalid_models_tests.Model.m2m_1'."),
			errMsg("fields.E304", "Reverse accessor 'Target.src_safe' for 'invalid_models_tests.Model.foreign_2' clashes with reverse accessor for 'invalid_models_tests.Model.m2m_2'.", fk2, "Add or change a related_name argument to the definition for 'invalid_models_tests.Model.foreign_2' or 'invalid_models_tests.Model.m2m_2'."),
			errMsg("fields.E305", "Reverse query name for 'invalid_models_tests.Model.foreign_2' clashes with reverse query name for 'invalid_models_tests.Model.m2m_2'.", fk2, "Add or change a related_name argument to the definition for 'invalid_models_tests.Model.foreign_2' or 'invalid_models_tests.Model.m2m_2'."),
			errMsg("fields.E302", "Reverse accessor 'Target.id' for 'invalid_models_tests.Model.m2m_1' clashes with field name 'invalid_models_tests.Target.id'.", m2m1, "Rename field 'invalid_models_tests.Target.id', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.m2m_1'."),
			errMsg("fields.E303", "Reverse query name for 'invalid_models_tests.Model.m2m_1' clashes with field name 'invalid_models_tests.Target.id'.", m2m1, "Rename field 'invalid_models_tests.Target.id', or add/change a related_name argument to the definition for field 'invalid_models_tests.Model.m2m_1'."),
			errMsg("fields.E304", "Reverse accessor 'Target.id' for 'invalid_models_tests.Model.m2m_1' clashes with reverse accessor for 'invalid_models_tests.Model.foreign_1'.", m2m1, "Add or change a related_name argument to the definition for 'invalid_models_tests.Model.m2m_1' or 'invalid_models_tests.Model.foreign_1'."),
			errMsg("fields.E305", "Reverse query name for 'invalid_models_tests.Model.m2m_1' clashes with reverse query name for 'invalid_models_tests.Model.foreign_1'.", m2m1, "Add or change a related_name argument to the definition for 'invalid_models_tests.Model.m2m_1' or 'invalid_models_tests.Model.foreign_1'."),
			errMsg("fields.E304", "Reverse accessor 'Target.src_safe' for 'invalid_models_tests.Model.m2m_2' clashes with reverse accessor for 'invalid_models_tests.Model.foreign_2'.", m2m2, "Add or change a related_name argument to the definition for 'invalid_models_tests.Model.m2m_2' or 'invalid_models_tests.Model.foreign_2'."),
			errMsg("fields.E305", "Reverse query name for 'invalid_models_tests.Model.m2m_2' clashes with reverse query name for 'invalid_models_tests.Model.foreign_2'.", m2m2, "Add or change a related_name argument to the definition for 'invalid_models_tests.Model.m2m_2' or 'invalid_models_tests.Model.foreign_2'."),
		})
	})

	t.Run("ComplexClashTests/test_clash_parent_link", func(t *testing.T) {
		parent := makeModel("Parent")
		parentPtr := orm.NewOneToOneField("parent_ptr", "invalid_models_tests.Parent", orm.WithTargetMeta(parent), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		otherParent := orm.NewOneToOneField("other_parent", "invalid_models_tests.Parent", orm.WithTargetMeta(parent), orm.WithOnDelete(types.CASCADE))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: parentPtr},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{parentPtr, otherParent},
		}
		child.Normalize()
		reg := registerAndFinalize(t, parent, child)

		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("fields.E304", "Reverse accessor 'Parent.child' for 'invalid_models_tests.Child.parent_ptr' clashes with reverse accessor for 'invalid_models_tests.Child.other_parent'.", parentPtr, "Add or change a related_name argument to the definition for 'invalid_models_tests.Child.parent_ptr' or 'invalid_models_tests.Child.other_parent'."),
			errMsg("fields.E305", "Reverse query name for 'invalid_models_tests.Child.parent_ptr' clashes with reverse query name for 'invalid_models_tests.Child.other_parent'.", parentPtr, "Add or change a related_name argument to the definition for 'invalid_models_tests.Child.parent_ptr' or 'invalid_models_tests.Child.other_parent'."),
			errMsg("fields.E304", "Reverse accessor 'Parent.child' for 'invalid_models_tests.Child.other_parent' clashes with reverse accessor for 'invalid_models_tests.Child.parent_ptr'.", otherParent, "Add or change a related_name argument to the definition for 'invalid_models_tests.Child.other_parent' or 'invalid_models_tests.Child.parent_ptr'."),
			errMsg("fields.E305", "Reverse query name for 'invalid_models_tests.Child.other_parent' clashes with reverse query name for 'invalid_models_tests.Child.parent_ptr'.", otherParent, "Add or change a related_name argument to the definition for 'invalid_models_tests.Child.other_parent' or 'invalid_models_tests.Child.parent_ptr'."),
		})
	})

	// --- M2mThroughFieldsTests (6) ---

	t.Run("M2mThroughFieldsTests/test_m2m_field_argument_validation", func(t *testing.T) {
		fan := makeModel("Fan")
		_ = fan
		m2m := orm.NewManyToManyField("fans", "Fan", orm.WithThroughFields("f1", "f2"))
		err := orm.ValidateManyToManyField(m2m)
		if err == nil || err.Error() == "" {
			t.Fatalf("expected error for through_fields without through, got nil")
		}
		if err.Error() != "Cannot specify through_fields without a through model" {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("M2mThroughFieldsTests/test_invalid_order", func(t *testing.T) {
		fan := makeModel("Fan")
		invitees := orm.NewManyToManyField("invitees", "Fan", orm.WithThrough("Invitation"), orm.WithThroughFields("invitee", "event"))
		event := makeModel("Event", invitees)
		invitation := makeModel("Invitation",
			orm.NewForeignKey("event", "Event", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("invitee", "Fan", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("inviter", "Fan", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("+")),
		)
		reg := registerAll(t, fan, event, invitation)

		assertChecksEqual(t, orm.CheckField(invitees, event, reg, b, orm.WithFromModel(event)), []orm.CheckMessage{
			errMsg("fields.E339", "'Invitation.invitee' is not a foreign key to 'Event'.", invitees, "Did you mean one of the following foreign keys to 'Event': event?"),
			errMsg("fields.E339", "'Invitation.event' is not a foreign key to 'Fan'.", invitees, "Did you mean one of the following foreign keys to 'Fan': invitee, inviter?"),
		})
	})

	t.Run("M2mThroughFieldsTests/test_invalid_field", func(t *testing.T) {
		fan := makeModel("Fan")
		invitees := orm.NewManyToManyField("invitees", "Fan", orm.WithThrough("Invitation"), orm.WithThroughFields("invalid_field_1", "invalid_field_2"))
		event := makeModel("Event", invitees)
		invitation := makeModel("Invitation",
			orm.NewForeignKey("event", "Event", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("invitee", "Fan", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("inviter", "Fan", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("+")),
		)
		reg := registerAll(t, fan, event, invitation)

		assertChecksEqual(t, orm.CheckField(invitees, event, reg, b, orm.WithFromModel(event)), []orm.CheckMessage{
			errMsg("fields.E338", "The intermediary model 'invalid_models_tests.Invitation' has no field 'invalid_field_1'.", invitees, "Did you mean one of the following foreign keys to 'Event': event?"),
			errMsg("fields.E338", "The intermediary model 'invalid_models_tests.Invitation' has no field 'invalid_field_2'.", invitees, "Did you mean one of the following foreign keys to 'Fan': invitee, inviter?"),
		})
	})

	t.Run("M2mThroughFieldsTests/test_explicit_field_names", func(t *testing.T) {
		fan := makeModel("Fan")
		invitees := orm.NewManyToManyField("invitees", "Fan", orm.WithThrough("Invitation"), orm.WithExplicitThroughFields("", "invitee"))
		event := makeModel("Event", invitees)
		invitation := makeModel("Invitation",
			orm.NewForeignKey("event", "Event", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("invitee", "Fan", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("inviter", "Fan", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("+")),
		)
		reg := registerAll(t, fan, event, invitation)

		assertChecksEqual(t, orm.CheckField(invitees, event, reg, b, orm.WithFromModel(event)), []orm.CheckMessage{
			errMsg("fields.E337", "Field specifies 'through_fields' but does not provide the names of the two link fields that should be used for the relation through model 'invalid_models_tests.Invitation'.", invitees, "Make sure you specify 'through_fields' as through_fields=('field1', 'field2')"),
		})
	})

	t.Run("M2mThroughFieldsTests/test_superset_foreign_object", func(t *testing.T) {
		parent := makeModel("Parent", orm.NewPositiveIntegerField("a"), orm.NewPositiveIntegerField("b"), orm.NewPositiveIntegerField("c"))
		parent.UniqueTogether = [][]string{{"a", "b", "c"}}
		fo := orm.NewForeignObject("parent", "Parent", []string{"a", "b"}, []string{"a", "b"}, orm.WithTargetMeta(parent), orm.WithOnDelete(types.SET_NULL), orm.WithRelatedName("children"))
		child := makeModel("Child", orm.NewPositiveIntegerField("a"), orm.NewPositiveIntegerField("b"), orm.NewCharField("value", orm.WithMaxLength(255)), fo)
		reg := registerAndFinalize(t, parent, child)

		assertChecksEqual(t, orm.CheckField(fo, child, reg, b, orm.WithFromModel(child)), []orm.CheckMessage{
			errMsg("fields.E310", "No subset of the fields 'a', 'b' on model 'Parent' is unique.", fo, "Mark a single field as unique=True or add a set of fields to a unique constraint (via unique_together or a UniqueConstraint (without condition) in the model Meta.constraints)."),
		})
	})

	t.Run("M2mThroughFieldsTests/test_intersection_foreign_object", func(t *testing.T) {
		parent := makeModel("Parent", orm.NewPositiveIntegerField("a"), orm.NewPositiveIntegerField("b"), orm.NewPositiveIntegerField("c"), orm.NewPositiveIntegerField("d"))
		parent.UniqueTogether = [][]string{{"a", "b", "c"}}
		fo := orm.NewForeignObject("parent", "Parent", []string{"a", "b", "d"}, []string{"a", "b", "d"}, orm.WithTargetMeta(parent), orm.WithOnDelete(types.SET_NULL), orm.WithRelatedName("children"))
		child := makeModel("Child", orm.NewPositiveIntegerField("a"), orm.NewPositiveIntegerField("b"), orm.NewPositiveIntegerField("d"), orm.NewCharField("value", orm.WithMaxLength(255)), fo)
		reg := registerAndFinalize(t, parent, child)

		assertChecksEqual(t, orm.CheckField(fo, child, reg, b, orm.WithFromModel(child)), []orm.CheckMessage{
			errMsg("fields.E310", "No subset of the fields 'a', 'b', 'd' on model 'Parent' is unique.", fo, "Mark a single field as unique=True or add a set of fields to a unique constraint (via unique_together or a UniqueConstraint (without condition) in the model Meta.constraints)."),
		})
	})
}
