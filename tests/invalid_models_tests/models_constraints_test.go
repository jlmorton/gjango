package invalid_models_tests

import (
	"fmt"
	"testing"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

func TestModelsConstraints(t *testing.T) {
	b := getTestBackend(t)

	// --- ConstraintsTests (43) ---

	t.Run("ConstraintsTests/test_check_constraints", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("is_adult", orm.Q(orm.KV{"age__gte": 18})),
		}
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsTableCheckConstraints() {
			expected = []orm.CheckMessage{
				errMsg("models.W027", fmt.Sprintf("%s does not support check constraints.", b.DisplayName()), model, "A constraint won't be created. Silence this warning if you don't care about it."),
			}
		}
		assertChecksEqualUnordered(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("ConstraintsTests/test_check_constraints_required_db_features", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("is_adult", orm.Q(orm.KV{"age__gte": 18})),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_table_check_constraints")), nil)
	})

	t.Run("ConstraintsTests/test_check_constraint_pointing_to_missing_field", func(t *testing.T) {
		model := makeModel("Model")
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("name", orm.Q(orm.KV{"missing_field": 2})),
		}
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if b.Features().SupportsTableCheckConstraints() {
			expected = []orm.CheckMessage{
				errMsg("models.E012", "'constraints' refers to the nonexistent field 'missing_field'.", model),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_table_check_constraints")), expected)
	})

	t.Run("ConstraintsTests/test_check_constraint_pointing_to_reverse_fk", func(t *testing.T) {
		if !b.Features().SupportsTableCheckConstraints() {
			t.Skip("supports_table_check_constraints is false")
		}
		model := makeModel("Model", orm.NewForeignKey("parent", "self", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("parents")))
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("name", orm.Q(orm.KV{"parents": 3})),
		}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'constraints' refers to the nonexistent field 'parents'.", model),
		})
	})

	t.Run("ConstraintsTests/test_check_constraint_pointing_to_reverse_o2o", func(t *testing.T) {
		if !b.Features().SupportsTableCheckConstraints() {
			t.Skip("supports_table_check_constraints is false")
		}
		model := makeModel("Model", orm.NewOneToOneField("parent", "self", orm.WithOnDelete(types.CASCADE)))
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("name", orm.Q(orm.KV{"model__isnull": true})),
		}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'constraints' refers to the nonexistent field 'model'.", model),
		})
	})

	t.Run("ConstraintsTests/test_check_constraint_pointing_to_m2m_field", func(t *testing.T) {
		if !b.Features().SupportsTableCheckConstraints() {
			t.Skip("supports_table_check_constraints is false")
		}
		model := makeModel("Model", orm.NewManyToManyField("m2m", "self"))
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("name", orm.Q(orm.KV{"m2m": 2})),
		}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E013", "'constraints' refers to a ManyToManyField 'm2m', but ManyToManyFields are not permitted in 'constraints'.", model),
		})
	})

	t.Run("ConstraintsTests/test_check_constraint_pointing_to_fk", func(t *testing.T) {
		if !b.Features().SupportsTableCheckConstraints() {
			t.Skip("supports_table_check_constraints is false")
		}
		target := makeModel("Target")
		model := makeModel("Model",
			orm.NewForeignKey("fk_1", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("target_1")),
			orm.NewForeignKey("fk_2", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("target_2")),
		)
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("name", orm.Or(orm.Q(orm.KV{"fk_1_id": 2}), orm.Q(orm.KV{"fk_2": 2}))),
		}
		reg := registerAndFinalize(t, target, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("ConstraintsTests/test_check_constraint_pointing_to_pk", func(t *testing.T) {
		if !b.Features().SupportsTableCheckConstraints() {
			t.Skip("supports_table_check_constraints is false")
		}
		model := makeModel("Model", orm.NewSmallIntegerField("age"))
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("name", orm.And(orm.Q(orm.KV{"pk__gt": 5}), orm.Q(orm.KV{"age__gt": orm.F("pk")}))),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("ConstraintsTests/test_check_constraint_pointing_to_non_local_field", func(t *testing.T) {
		if !b.Features().SupportsTableCheckConstraints() {
			t.Skip("supports_table_check_constraints is false")
		}
		parent := makeModel("Parent", orm.NewIntegerField("field1"))
		parentPtr := orm.NewOneToOneField("parent_ptr", "invalid_models_tests.Parent", orm.WithTargetMeta(parent), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: parentPtr},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{parentPtr},
			Constraints: []orm.ConstraintDef{orm.CheckConstraint("name", orm.Q(orm.KV{"field1": 1}))},
		}
		child.Normalize()
		reg := registerAndFinalize(t, parent, child)
		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E016", "'constraints' refers to field 'field1' which is not local to model 'Child'.", child, "This issue may be caused by multi-table inheritance."),
		})
	})

	t.Run("ConstraintsTests/test_check_constraint_pointing_to_joined_fields", func(t *testing.T) {
		if !b.Features().SupportsTableCheckConstraints() {
			t.Skip("supports_table_check_constraints is false")
		}
		model := makeModel("Model",
			orm.NewCharField("name", orm.WithMaxLength(10)),
			orm.NewPositiveSmallIntegerField("field1"),
			orm.NewPositiveSmallIntegerField("field2"),
			orm.NewPositiveSmallIntegerField("field3"),
			orm.NewForeignKey("parent", "self", orm.WithOnDelete(types.CASCADE)),
			orm.NewOneToOneField("previous", "self", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("next")),
		)
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("name1", orm.Q(orm.KV{"field1__lt": orm.NewCombinedExpression(orm.F("parent__field1"), "+", orm.F("parent__field2"))})),
			orm.CheckConstraint("name2", orm.Q(orm.KV{"name": orm.Lower("parent__name")})),
			orm.CheckConstraint("name3", orm.Q(orm.KV{"parent__field3": orm.F("field1")})),
			orm.CheckConstraint("name4", orm.Q(orm.KV{"name": orm.Lower("previous__name")})),
		}
		reg := registerAndFinalize(t, model)
		joinedFields := []string{"parent__field1", "parent__field2", "parent__field3", "parent__name", "previous__name"}
		var expected []orm.CheckMessage
		for _, jf := range joinedFields {
			expected = append(expected, errMsg("models.E041", fmt.Sprintf("'constraints' refers to the joined field '%s'.", jf), model))
		}
		assertChecksEqualUnordered(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("ConstraintsTests/test_check_constraint_pointing_to_joined_fields_complex_check", func(t *testing.T) {
		if !b.Features().SupportsTableCheckConstraints() {
			t.Skip("supports_table_check_constraints is false")
		}
		model := makeModel("Model",
			orm.NewPositiveSmallIntegerField("name"),
			orm.NewPositiveSmallIntegerField("field1"),
			orm.NewPositiveSmallIntegerField("field2"),
			orm.NewForeignKey("parent", "self", orm.WithOnDelete(types.CASCADE)),
		)
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("name", orm.Or(
				orm.Or(
					orm.And(orm.Q(orm.KV{"name": "test"}), orm.Q(orm.KV{"field1__lt": orm.F("parent__field1")})),
					orm.And(
						orm.Q(orm.KV{"name__startswith": orm.Lower("parent__name")}),
						orm.Q(orm.KV{"field1__gte": orm.NewCombinedExpression(orm.F("parent__field1"), "+", orm.F("parent__field2"))}),
					),
				),
				orm.Q(orm.KV{"name": "test1"}),
			)),
		}
		reg := registerAndFinalize(t, model)
		joinedFields := []string{"parent__field1", "parent__field2", "parent__name"}
		var expected []orm.CheckMessage
		for _, jf := range joinedFields {
			expected = append(expected, errMsg("models.E041", fmt.Sprintf("'constraints' refers to the joined field '%s'.", jf), model))
		}
		assertChecksEqualUnordered(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("ConstraintsTests/test_check_constraint_raw_sql_check", func(t *testing.T) {
		model := makeModel("Model")
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("q_check", orm.Q(orm.KV{"id__gt": 0})),
			orm.CheckConstraintExpr("expression_wrapper_check", orm.NewExpressionWrapper(orm.Q(orm.KV{"price__gt": 20}), orm.NewBooleanField("out"))),
			orm.CheckConstraintExpr("raw_sql_check", orm.NewRawSQL("id = 0", nil, orm.NewBooleanField("out"))),
			orm.CheckConstraint("nested_raw_sql_check", orm.Q(orm.NewExpressionWrapper(orm.Q(orm.NewRawSQL("id = 0", nil, orm.NewBooleanField("out"))), orm.NewBooleanField("out")))),
		}
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if b.Features().SupportsTableCheckConstraints() {
			hint := "Silence this warning if you don't care about it."
			expected = []orm.CheckMessage{
				errMsg("models.W045", "Check constraint 'raw_sql_check' contains RawSQL() expression and won't be validated during the model full_clean().", model, hint),
				errMsg("models.W045", "Check constraint 'nested_raw_sql_check' contains RawSQL() expression and won't be validated during the model full_clean().", model, hint),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_table_check_constraints")), expected)
	})

	t.Run("ConstraintsTests/test_check_constraint_pointing_to_composite_primary_key", func(t *testing.T) {
		if !b.Features().SupportsTableCheckConstraints() {
			t.Skip("supports_table_check_constraints is false")
		}
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		model := makeModel("Model", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		model.Constraints = []orm.ConstraintDef{
			orm.CheckConstraint("name", orm.Q(orm.KV{"pk__gt": []any{7, "focal"}})),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E048", "'constraints' refers to a CompositePrimaryKey 'pk', but CompositePrimaryKeys are not permitted in 'constraints'.", model),
		})
	})

	t.Run("ConstraintsTests/test_unique_constraint_with_condition", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("unique_age_gte_100", []string{"age"}, orm.WithCondition(orm.Q(orm.KV{"age__gte": 100}))),
		}
		reg := registerAll(t, model)
		var expected []orm.CheckMessage
		if !b.Features().SupportsPartialIndexes() {
			expected = []orm.CheckMessage{
				errMsg("models.W036", fmt.Sprintf("%s does not support unique constraints with conditions.", b.DisplayName()), model, "A constraint won't be created. Silence this warning if you don't care about it."),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("ConstraintsTests/test_unique_constraint_with_condition_required_db_features", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("unique_age_gte_100", []string{"age"}, orm.WithCondition(orm.Q(orm.KV{"age__gte": 100}))),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_partial_indexes")), nil)
	})

	t.Run("ConstraintsTests/test_unique_constraint_condition_pointing_to_missing_field", func(t *testing.T) {
		model := makeModel("Model", orm.NewSmallIntegerField("age"))
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("name", []string{"age"}, orm.WithCondition(orm.Q(orm.KV{"missing_field": 2}))),
		}
		reg := registerAll(t, model)
		var expected []orm.CheckMessage
		if b.Features().SupportsPartialIndexes() {
			expected = []orm.CheckMessage{
				errMsg("models.E012", "'constraints' refers to the nonexistent field 'missing_field'.", model),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_partial_indexes")), expected)
	})

	t.Run("ConstraintsTests/test_unique_constraint_condition_pointing_to_joined_fields", func(t *testing.T) {
		model := makeModel("Model", orm.NewSmallIntegerField("age"), orm.NewForeignKey("parent", "self", orm.WithOnDelete(types.CASCADE)))
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("name", []string{"age"}, orm.WithCondition(orm.Q(orm.KV{"parent__age__lt": 2}))),
		}
		reg := registerAndFinalize(t, model)
		var expected []orm.CheckMessage
		if b.Features().SupportsPartialIndexes() {
			expected = []orm.CheckMessage{
				errMsg("models.E041", "'constraints' refers to the joined field 'parent__age__lt'.", model),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_partial_indexes")), expected)
	})

	t.Run("ConstraintsTests/test_unique_constraint_pointing_to_reverse_o2o", func(t *testing.T) {
		model := makeModel("Model", orm.NewOneToOneField("parent", "self", orm.WithOnDelete(types.CASCADE)))
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("name", []string{"parent"}, orm.WithCondition(orm.Q(orm.KV{"model__isnull": true}))),
		}
		reg := registerAndFinalize(t, model)
		var expected []orm.CheckMessage
		if b.Features().SupportsPartialIndexes() {
			expected = []orm.CheckMessage{
				errMsg("models.E012", "'constraints' refers to the nonexistent field 'model'.", model),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_partial_indexes")), expected)
	})

	t.Run("ConstraintsTests/test_deferrable_unique_constraint", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("unique_age_deferrable", []string{"age"}, orm.WithDeferrable(orm.DeferrableDeferred)),
		}
		reg := registerAll(t, model)
		var expected []orm.CheckMessage
		if !b.Features().SupportsDeferrableUniqueConstraints() {
			expected = []orm.CheckMessage{
				errMsg("models.W038", fmt.Sprintf("%s does not support deferrable unique constraints.", b.DisplayName()), model, "A constraint won't be created. Silence this warning if you don't care about it."),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("ConstraintsTests/test_deferrable_unique_constraint_required_db_features", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("unique_age_deferrable", []string{"age"}, orm.WithDeferrable(orm.DeferrableImmediate)),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_deferrable_unique_constraints")), nil)
	})

	t.Run("ConstraintsTests/test_unique_constraint_pointing_to_missing_field", func(t *testing.T) {
		model := makeModel("Model")
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraint("name", []string{"missing_field"})}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'constraints' refers to the nonexistent field 'missing_field'.", model),
		})
	})

	t.Run("ConstraintsTests/test_unique_constraint_pointing_to_m2m_field", func(t *testing.T) {
		model := makeModel("Model", orm.NewManyToManyField("m2m", "self"))
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraint("name", []string{"m2m"})}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E013", "'constraints' refers to a ManyToManyField 'm2m', but ManyToManyFields are not permitted in 'constraints'.", model),
		})
	})

	t.Run("ConstraintsTests/test_unique_constraint_pointing_to_non_local_field", func(t *testing.T) {
		parent := makeModel("Parent", orm.NewIntegerField("field1"))
		parentPtr := orm.NewOneToOneField("parent_ptr", "invalid_models_tests.Parent", orm.WithTargetMeta(parent), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: parentPtr},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{parentPtr, orm.NewIntegerField("field2")},
			Constraints: []orm.ConstraintDef{orm.UniqueConstraint("name", []string{"field2", "field1"})},
		}
		child.Normalize()
		reg := registerAndFinalize(t, parent, child)
		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E016", "'constraints' refers to field 'field1' which is not local to model 'Child'.", child, "This issue may be caused by multi-table inheritance."),
		})
	})

	t.Run("ConstraintsTests/test_unique_constraint_pointing_to_fk", func(t *testing.T) {
		target := makeModel("Target")
		model := makeModel("Model",
			orm.NewForeignKey("fk_1", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("target_1")),
			orm.NewForeignKey("fk_2", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("target_2")),
		)
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraint("name", []string{"fk_1_id", "fk_2"})}
		reg := registerAndFinalize(t, target, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("ConstraintsTests/test_unique_constraint_pointing_to_composite_primary_key", func(t *testing.T) {
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		model := makeModel("Model", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraint("name", []string{"pk"})}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E048", "'constraints' refers to a CompositePrimaryKey 'pk', but CompositePrimaryKeys are not permitted in 'constraints'.", model),
		})
	})

	t.Run("ConstraintsTests/test_unique_constraint_with_include", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("unique_age_include_id", []string{"age"}, orm.WithInclude("id")),
		}
		reg := registerAll(t, model)
		var expected []orm.CheckMessage
		if !b.Features().SupportsCoveringIndexes() {
			expected = []orm.CheckMessage{
				errMsg("models.W039", fmt.Sprintf("%s does not support unique constraints with non-key columns.", b.DisplayName()), model, "A constraint won't be created. Silence this warning if you don't care about it."),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("ConstraintsTests/test_unique_constraint_with_include_required_db_features", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("unique_age_include_id", []string{"age"}, orm.WithInclude("id")),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_covering_indexes")), nil)
	})

	t.Run("ConstraintsTests/test_unique_constraint_include_pointing_to_missing_field", func(t *testing.T) {
		if !b.Features().SupportsCoveringIndexes() {
			t.Skip("supports_covering_indexes is false")
		}
		model := makeModel("Model")
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("name", []string{"id"}, orm.WithInclude("missing_field")),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'constraints' refers to the nonexistent field 'missing_field'.", model),
		})
	})

	t.Run("ConstraintsTests/test_unique_constraint_include_pointing_to_m2m_field", func(t *testing.T) {
		if !b.Features().SupportsCoveringIndexes() {
			t.Skip("supports_covering_indexes is false")
		}
		model := makeModel("Model", orm.NewManyToManyField("m2m", "self"))
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraint("name", []string{"id"}, orm.WithInclude("m2m")),
		}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E013", "'constraints' refers to a ManyToManyField 'm2m', but ManyToManyFields are not permitted in 'constraints'.", model),
		})
	})

	t.Run("ConstraintsTests/test_unique_constraint_include_pointing_to_non_local_field", func(t *testing.T) {
		if !b.Features().SupportsCoveringIndexes() {
			t.Skip("supports_covering_indexes is false")
		}
		parent := makeModel("Parent", orm.NewIntegerField("field1"))
		parentPtr := orm.NewOneToOneField("parent_ptr", "invalid_models_tests.Parent", orm.WithTargetMeta(parent), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: parentPtr},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{parentPtr, orm.NewIntegerField("field2")},
			Constraints: []orm.ConstraintDef{orm.UniqueConstraint("name", []string{"field2"}, orm.WithInclude("field1"))},
		}
		child.Normalize()
		reg := registerAndFinalize(t, parent, child)
		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E016", "'constraints' refers to field 'field1' which is not local to model 'Child'.", child, "This issue may be caused by multi-table inheritance."),
		})
	})

	t.Run("ConstraintsTests/test_unique_constraint_include_pointing_to_fk", func(t *testing.T) {
		if !b.Features().SupportsCoveringIndexes() {
			t.Skip("supports_covering_indexes is false")
		}
		target := makeModel("Target")
		model := makeModel("Model",
			orm.NewForeignKey("fk_1", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("target_1")),
			orm.NewForeignKey("fk_2", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("target_2")),
		)
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraint("name", []string{"id"}, orm.WithInclude("fk_1_id", "fk_2"))}
		reg := registerAndFinalize(t, target, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("ConstraintsTests/test_unique_constraint_include_pointing_to_composite_primary_key", func(t *testing.T) {
		if !b.Features().SupportsCoveringIndexes() {
			t.Skip("supports_covering_indexes is false")
		}
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		model := makeModel("Model", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraint("name", []string{"version"}, orm.WithInclude("pk"))}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E048", "'constraints' refers to a CompositePrimaryKey 'pk', but CompositePrimaryKeys are not permitted in 'constraints'.", model),
		})
	})

	t.Run("ConstraintsTests/test_func_unique_constraint", func(t *testing.T) {
		model := makeModel("Model", orm.NewCharField("name", orm.WithMaxLength(10)))
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraintExpr("lower_name_uq", []orm.Expression{orm.Lower("name")})}
		reg := registerAll(t, model)
		var expected []orm.CheckMessage
		if !b.Features().SupportsExpressionIndexes() {
			expected = []orm.CheckMessage{
				errMsg("models.W044", fmt.Sprintf("%s does not support unique constraints on expressions.", b.DisplayName()), model, "A constraint won't be created. Silence this warning if you don't care about it."),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("ConstraintsTests/test_func_unique_constraint_required_db_features", func(t *testing.T) {
		model := makeModel("Model", orm.NewCharField("name", orm.WithMaxLength(10)))
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraintExpr("lower_name_unq", []orm.Expression{orm.Lower("name")})}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_expression_indexes")), nil)
	})

	t.Run("ConstraintsTests/test_unique_constraint_nulls_distinct", func(t *testing.T) {
		model := makeModel("Model", orm.NewCharField("name", orm.WithMaxLength(10)))
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraint("name_uq_distinct_null", []string{"name"}, orm.WithNullsDistinct(true))}
		reg := registerAll(t, model)
		var expected []orm.CheckMessage
		if !b.Features().SupportsNullsDistinctUniqueConstraints() {
			expected = []orm.CheckMessage{
				errMsg("models.W047", fmt.Sprintf("%s does not support unique constraints with nulls distinct.", b.DisplayName()), model, "A constraint won't be created. Silence this warning if you don't care about it."),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("ConstraintsTests/test_unique_constraint_nulls_distinct_required_db_features", func(t *testing.T) {
		model := makeModel("Model", orm.NewCharField("name", orm.WithMaxLength(10)))
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraint("name_uq_distinct_null", []string{"name"}, orm.WithNullsDistinct(true))}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_nulls_distinct_unique_constraints")), nil)
	})

	t.Run("ConstraintsTests/test_func_unique_constraint_expression_custom_lookup", func(t *testing.T) {
		if !b.Features().SupportsExpressionIndexes() {
			t.Skip("supports_expression_indexes is false")
		}
		height := orm.NewIntegerField("height")
		weight := orm.NewIntegerField("weight")
		weight.RegisterTransform("abs", func(lhs orm.Expression) *orm.Transform {
			return orm.NewFuncTransform("abs", lhs, false, orm.Abs)
		})
		model := makeModel("Model", height, weight)
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraintExpr("name", []orm.Expression{
				orm.NewCombinedExpression(orm.F("height"), "/", orm.NewCombinedExpression(orm.F("weight__abs"), "+", orm.NewValue(5))),
			}),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("ConstraintsTests/test_func_unique_constraint_pointing_to_missing_field", func(t *testing.T) {
		if !b.Features().SupportsExpressionIndexes() {
			t.Skip("supports_expression_indexes is false")
		}
		model := makeModel("Model")
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraintExpr("name", []orm.Expression{orm.NewOrderBy(orm.Lower("missing_field"), true)}),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'constraints' refers to the nonexistent field 'missing_field'.", model),
		})
	})

	t.Run("ConstraintsTests/test_func_unique_constraint_pointing_to_missing_field_nested", func(t *testing.T) {
		if !b.Features().SupportsExpressionIndexes() {
			t.Skip("supports_expression_indexes is false")
		}
		model := makeModel("Model")
		model.Constraints = []orm.ConstraintDef{
			orm.UniqueConstraintExpr("name", []orm.Expression{orm.Abs(orm.Round("missing_field"))}),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'constraints' refers to the nonexistent field 'missing_field'.", model),
		})
	})

	t.Run("ConstraintsTests/test_func_unique_constraint_pointing_to_m2m_field", func(t *testing.T) {
		if !b.Features().SupportsExpressionIndexes() {
			t.Skip("supports_expression_indexes is false")
		}
		model := makeModel("Model", orm.NewManyToManyField("m2m", "self"))
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraintExpr("name", []orm.Expression{orm.Lower("m2m")})}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E013", "'constraints' refers to a ManyToManyField 'm2m', but ManyToManyFields are not permitted in 'constraints'.", model),
		})
	})

	t.Run("ConstraintsTests/test_func_unique_constraint_pointing_to_non_local_field", func(t *testing.T) {
		if !b.Features().SupportsExpressionIndexes() {
			t.Skip("supports_expression_indexes is false")
		}
		foo := makeModel("Foo", orm.NewCharField("field1", orm.WithMaxLength(15)))
		fooPtr := orm.NewOneToOneField("foo_ptr", "invalid_models_tests.Foo", orm.WithTargetMeta(foo), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		bar := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "bar",
			ObjectName:  "Bar",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{foo: fooPtr},
			ParentOrder: []*orm.ModelMeta{foo},
			LocalFields: []orm.Field{fooPtr},
			Constraints: []orm.ConstraintDef{orm.UniqueConstraintExpr("name", []orm.Expression{orm.Lower("field1")})},
		}
		bar.Normalize()
		reg := registerAndFinalize(t, foo, bar)
		assertChecksEqual(t, orm.CheckModel(bar, reg, b), []orm.CheckMessage{
			errMsg("models.E016", "'constraints' refers to field 'field1' which is not local to model 'Bar'.", bar, "This issue may be caused by multi-table inheritance."),
		})
	})

	t.Run("ConstraintsTests/test_func_unique_constraint_pointing_to_fk", func(t *testing.T) {
		if !b.Features().SupportsExpressionIndexes() {
			t.Skip("supports_expression_indexes is false")
		}
		foo := makeModel("Foo", orm.NewCharField("id", orm.WithPrimaryKey(), orm.WithMaxLength(255)))
		bar := makeModel("Bar",
			orm.NewForeignKey("foo_1", "Foo", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("bar_1")),
			orm.NewForeignKey("foo_2", "Foo", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("bar_2")),
		)
		bar.Constraints = []orm.ConstraintDef{orm.UniqueConstraintExpr("name", []orm.Expression{orm.Lower("foo_1_id"), orm.Lower("foo_2")})}
		reg := registerAndFinalize(t, foo, bar)
		assertChecksEqual(t, orm.CheckModel(bar, reg, b), nil)
	})

	t.Run("ConstraintsTests/test_func_unique_constraint_pointing_composite_primary_key", func(t *testing.T) {
		if !b.Features().SupportsExpressionIndexes() {
			t.Skip("supports_expression_indexes is false")
		}
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		model := makeModel("Model", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		model.Constraints = []orm.ConstraintDef{orm.UniqueConstraintExpr("name", []orm.Expression{orm.Abs("pk")})}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E048", "'constraints' refers to a CompositePrimaryKey 'pk', but CompositePrimaryKeys are not permitted in 'constraints'.", model),
		})
	})
}
