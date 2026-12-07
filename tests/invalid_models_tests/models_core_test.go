package invalid_models_tests

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

func TestModelsCore(t *testing.T) {
	b := getTestBackend(t)

	// --- UniqueTogetherTests (8) ---

	t.Run("UniqueTogetherTests/test_non_iterable", func(t *testing.T) {
		model := makeModel("Model")
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRawUniqueTogether(model, 42)), []orm.CheckMessage{
			errMsg("models.E010", "'unique_together' must be a list or tuple.", model),
		})
	})

	t.Run("UniqueTogetherTests/test_list_containing_non_iterable", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("one"), orm.NewIntegerField("two"))
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRawUniqueTogether(model, []any{[]string{"a", "b"}, 42})), []orm.CheckMessage{
			errMsg("models.E011", "All 'unique_together' elements must be lists or tuples.", model),
		})
	})

	t.Run("UniqueTogetherTests/test_non_list", func(t *testing.T) {
		model := makeModel("Model")
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRawUniqueTogether(model, "not-a-list")), []orm.CheckMessage{
			errMsg("models.E010", "'unique_together' must be a list or tuple.", model),
		})
	})

	t.Run("UniqueTogetherTests/test_valid_model", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("one"), orm.NewIntegerField("two"))
		model.UniqueTogether = [][]string{{"one", "two"}}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("UniqueTogetherTests/test_pointing_to_missing_field", func(t *testing.T) {
		model := makeModel("Model")
		model.UniqueTogether = [][]string{{"missing_field"}}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'unique_together' refers to the nonexistent field 'missing_field'.", model),
		})
	})

	t.Run("UniqueTogetherTests/test_pointing_to_m2m", func(t *testing.T) {
		model := makeModel("Model", orm.NewManyToManyField("m2m", "self"))
		model.UniqueTogether = [][]string{{"m2m"}}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E013", "'unique_together' refers to a ManyToManyField 'm2m', but ManyToManyFields are not permitted in 'unique_together'.", model),
		})
	})

	t.Run("UniqueTogetherTests/test_pointing_to_fk", func(t *testing.T) {
		foo := makeModel("Foo")
		bar := makeModel("Bar",
			orm.NewForeignKey("foo_1", "Foo", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("bar_1")),
			orm.NewForeignKey("foo_2", "Foo", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("bar_2")),
		)
		bar.UniqueTogether = [][]string{{"foo_1_id", "foo_2"}}
		reg := registerAndFinalize(t, foo, bar)
		assertChecksEqual(t, orm.CheckModel(bar, reg, b), nil)
	})

	t.Run("UniqueTogetherTests/test_pointing_to_composite_primary_key", func(t *testing.T) {
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		model := makeModel("Model", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		model.UniqueTogether = [][]string{{"pk"}}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E048", "'unique_together' refers to a CompositePrimaryKey 'pk', but CompositePrimaryKeys are not permitted in 'unique_together'.", model),
		})
	})

	// --- IndexesTests (25) ---

	t.Run("IndexesTests/test_pointing_to_missing_field", func(t *testing.T) {
		model := makeModel("Model")
		model.Indexes = []orm.IndexDef{orm.Index([]string{"missing_field"}, orm.WithIndexName("name"))}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'indexes' refers to the nonexistent field 'missing_field'.", model),
		})
	})

	t.Run("IndexesTests/test_pointing_to_m2m_field", func(t *testing.T) {
		model := makeModel("Model", orm.NewManyToManyField("m2m", "self"))
		model.Indexes = []orm.IndexDef{orm.Index([]string{"m2m"}, orm.WithIndexName("name"))}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E013", "'indexes' refers to a ManyToManyField 'm2m', but ManyToManyFields are not permitted in 'indexes'.", model),
		})
	})

	t.Run("IndexesTests/test_pointing_to_non_local_field", func(t *testing.T) {
		foo := makeModel("Foo", orm.NewIntegerField("field1"))
		fooPtr := orm.NewOneToOneField("foo_ptr", "invalid_models_tests.Foo", orm.WithTargetMeta(foo), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		bar := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "bar",
			ObjectName:  "Bar",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{foo: fooPtr},
			ParentOrder: []*orm.ModelMeta{foo},
			LocalFields: []orm.Field{fooPtr, orm.NewIntegerField("field2")},
			Indexes:     []orm.IndexDef{orm.Index([]string{"field2", "field1"}, orm.WithIndexName("name"))},
		}
		bar.Normalize()
		reg := registerAndFinalize(t, foo, bar)
		assertChecksEqual(t, orm.CheckModel(bar, reg, b), []orm.CheckMessage{
			errMsg("models.E016", "'indexes' refers to field 'field1' which is not local to model 'Bar'.", bar, "This issue may be caused by multi-table inheritance."),
		})
	})

	t.Run("IndexesTests/test_pointing_to_fk", func(t *testing.T) {
		foo := makeModel("Foo")
		bar := makeModel("Bar",
			orm.NewForeignKey("foo_1", "Foo", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("bar_1")),
			orm.NewForeignKey("foo_2", "Foo", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("bar_2")),
		)
		bar.Indexes = []orm.IndexDef{orm.Index([]string{"foo_1_id", "foo_2"}, orm.WithIndexName("index_name"))}
		reg := registerAndFinalize(t, foo, bar)
		assertChecksEqual(t, orm.CheckModel(bar, reg, b), nil)
	})

	t.Run("IndexesTests/test_pointing_to_composite_primary_key", func(t *testing.T) {
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		model := makeModel("Model", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		model.Indexes = []orm.IndexDef{orm.Index([]string{"pk", "name"}, orm.WithIndexName("name"))}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E048", "'indexes' refers to a CompositePrimaryKey 'pk', but CompositePrimaryKeys are not permitted in 'indexes'.", model),
		})
	})

	t.Run("IndexesTests/test_name_constraints", func(t *testing.T) {
		model := makeModel("Model")
		model.Indexes = []orm.IndexDef{
			orm.Index([]string{"id"}, orm.WithIndexName("_index_name")),
			orm.Index([]string{"id"}, orm.WithIndexName("5index_name")),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E033", "The index name '_index_name' cannot start with an underscore or a number.", model),
			errMsg("models.E033", "The index name '5index_name' cannot start with an underscore or a number.", model),
		})
	})

	t.Run("IndexesTests/test_max_name_length", func(t *testing.T) {
		indexName := strings.Repeat("x", 31)
		model := makeModel("Model")
		model.Indexes = []orm.IndexDef{orm.Index([]string{"id"}, orm.WithIndexName(indexName))}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E034", fmt.Sprintf("The index name '%s' cannot be longer than 30 characters.", indexName), model),
		})
	})

	t.Run("IndexesTests/test_index_with_condition", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Indexes = []orm.IndexDef{
			orm.Index([]string{"age"}, orm.WithIndexName("index_age_gte_10"), orm.WithIndexCondition(orm.Q(orm.KV{"age__gte": 10}))),
		}
		reg := registerAll(t, model)
		var expected []orm.CheckMessage
		if !b.Features().SupportsPartialIndexes() {
			expected = []orm.CheckMessage{
				errMsg("models.W037", fmt.Sprintf("%s does not support indexes with conditions.", b.DisplayName()), model, "Conditions will be ignored. Silence this warning if you don't care about it."),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("IndexesTests/test_index_with_condition_required_db_features", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Indexes = []orm.IndexDef{
			orm.Index([]string{"age"}, orm.WithIndexName("index_age_gte_10"), orm.WithIndexCondition(orm.Q(orm.KV{"age__gte": 10}))),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_partial_indexes")), nil)
	})

	t.Run("IndexesTests/test_index_with_include", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Indexes = []orm.IndexDef{
			orm.Index([]string{"age"}, orm.WithIndexName("index_age_include_id"), orm.WithIndexInclude("id")),
		}
		reg := registerAll(t, model)
		var expected []orm.CheckMessage
		if !b.Features().SupportsCoveringIndexes() {
			expected = []orm.CheckMessage{
				errMsg("models.W040", fmt.Sprintf("%s does not support indexes with non-key columns.", b.DisplayName()), model, "Non-key columns will be ignored. Silence this warning if you don't care about it."),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("IndexesTests/test_index_with_include_required_db_features", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("age"))
		model.Indexes = []orm.IndexDef{
			orm.Index([]string{"age"}, orm.WithIndexName("index_age_include_id"), orm.WithIndexInclude("id")),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_covering_indexes")), nil)
	})

	t.Run("IndexesTests/test_index_include_pointing_to_missing_field", func(t *testing.T) {
		if !b.Features().SupportsCoveringIndexes() {
			t.Skip("supports_covering_indexes is false")
		}
		model := makeModel("Model")
		model.Indexes = []orm.IndexDef{
			orm.Index([]string{"id"}, orm.WithIndexName("name"), orm.WithIndexInclude("missing_field")),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'indexes' refers to the nonexistent field 'missing_field'.", model),
		})
	})

	t.Run("IndexesTests/test_index_include_pointing_to_m2m_field", func(t *testing.T) {
		if !b.Features().SupportsCoveringIndexes() {
			t.Skip("supports_covering_indexes is false")
		}
		model := makeModel("Model", orm.NewManyToManyField("m2m", "self"))
		model.Indexes = []orm.IndexDef{
			orm.Index([]string{"id"}, orm.WithIndexName("name"), orm.WithIndexInclude("m2m")),
		}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E013", "'indexes' refers to a ManyToManyField 'm2m', but ManyToManyFields are not permitted in 'indexes'.", model),
		})
	})

	t.Run("IndexesTests/test_index_include_pointing_to_non_local_field", func(t *testing.T) {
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
			Indexes:     []orm.IndexDef{orm.Index([]string{"field2"}, orm.WithIndexName("name"), orm.WithIndexInclude("field1"))},
		}
		child.Normalize()
		reg := registerAndFinalize(t, parent, child)
		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E016", "'indexes' refers to field 'field1' which is not local to model 'Child'.", child, "This issue may be caused by multi-table inheritance."),
		})
	})

	t.Run("IndexesTests/test_index_include_pointing_to_fk", func(t *testing.T) {
		if !b.Features().SupportsCoveringIndexes() {
			t.Skip("supports_covering_indexes is false")
		}
		target := makeModel("Target")
		model := makeModel("Model",
			orm.NewForeignKey("fk_1", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("target_1")),
			orm.NewForeignKey("fk_2", "Target", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("target_2")),
		)
		model.Indexes = []orm.IndexDef{
			orm.Index([]string{"id"}, orm.WithIndexName("name"), orm.WithIndexInclude("fk_1_id", "fk_2")),
		}
		reg := registerAndFinalize(t, target, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("IndexesTests/test_index_include_pointing_to_composite_primary_key", func(t *testing.T) {
		if !b.Features().SupportsCoveringIndexes() {
			t.Skip("supports_covering_indexes is false")
		}
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		model := makeModel("Model", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		model.Indexes = []orm.IndexDef{
			orm.Index([]string{"name"}, orm.WithIndexName("name"), orm.WithIndexInclude("pk")),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E048", "'indexes' refers to a CompositePrimaryKey 'pk', but CompositePrimaryKeys are not permitted in 'indexes'.", model),
		})
	})

	t.Run("IndexesTests/test_func_index", func(t *testing.T) {
		model := makeModel("Model", orm.NewCharField("name", orm.WithMaxLength(10)))
		model.Indexes = []orm.IndexDef{orm.IndexExpr("index_lower_name", []orm.Expression{orm.Lower("name")})}
		reg := registerAll(t, model)
		var expected []orm.CheckMessage
		if !b.Features().SupportsExpressionIndexes() {
			expected = []orm.CheckMessage{
				errMsg("models.W043", fmt.Sprintf("%s does not support indexes on expressions.", b.DisplayName()), model, "An index won't be created. Silence this warning if you don't care about it."),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("IndexesTests/test_func_index_required_db_features", func(t *testing.T) {
		model := makeModel("Model", orm.NewCharField("name", orm.WithMaxLength(10)))
		model.Indexes = []orm.IndexDef{orm.IndexExpr("index_lower_name", []orm.Expression{orm.Lower("name")})}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_expression_indexes")), nil)
	})

	t.Run("IndexesTests/test_func_index_complex_expression_custom_lookup", func(t *testing.T) {
		height := orm.NewIntegerField("height")
		weight := orm.NewIntegerField("weight")
		weight.RegisterTransform("abs", func(lhs orm.Expression) *orm.Transform {
			return orm.NewFuncTransform("abs", lhs, false, orm.Abs)
		})
		model := makeModel("Model", height, weight)
		model.Indexes = []orm.IndexDef{
			orm.IndexExpr("name", []orm.Expression{
				orm.NewCombinedExpression(orm.F("height"), "/", orm.NewCombinedExpression(orm.F("weight__abs"), "+", orm.NewValue(5))),
			}),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("IndexesTests/test_func_index_pointing_to_missing_field", func(t *testing.T) {
		model := makeModel("Model")
		model.Indexes = []orm.IndexDef{
			orm.IndexExpr("name", []orm.Expression{orm.NewOrderBy(orm.Lower("missing_field"), true)}),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'indexes' refers to the nonexistent field 'missing_field'.", model),
		})
	})

	t.Run("IndexesTests/test_func_index_pointing_to_missing_field_nested", func(t *testing.T) {
		model := makeModel("Model")
		model.Indexes = []orm.IndexDef{
			orm.IndexExpr("name", []orm.Expression{orm.Abs(orm.Round("missing_field"))}),
		}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E012", "'indexes' refers to the nonexistent field 'missing_field'.", model),
		})
	})

	t.Run("IndexesTests/test_func_index_pointing_to_m2m_field", func(t *testing.T) {
		model := makeModel("Model", orm.NewManyToManyField("m2m", "self"))
		model.Indexes = []orm.IndexDef{orm.IndexExpr("name", []orm.Expression{orm.Lower("m2m")})}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E013", "'indexes' refers to a ManyToManyField 'm2m', but ManyToManyFields are not permitted in 'indexes'.", model),
		})
	})

	t.Run("IndexesTests/test_func_index_pointing_to_non_local_field", func(t *testing.T) {
		foo := makeModel("Foo", orm.NewCharField("field1", orm.WithMaxLength(15)))
		fooPtr := orm.NewOneToOneField("foo_ptr", "invalid_models_tests.Foo", orm.WithTargetMeta(foo), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		bar := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "bar",
			ObjectName:  "Bar",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{foo: fooPtr},
			ParentOrder: []*orm.ModelMeta{foo},
			LocalFields: []orm.Field{fooPtr},
			Indexes:     []orm.IndexDef{orm.IndexExpr("name", []orm.Expression{orm.Lower("field1")})},
		}
		bar.Normalize()
		reg := registerAndFinalize(t, foo, bar)
		assertChecksEqual(t, orm.CheckModel(bar, reg, b), []orm.CheckMessage{
			errMsg("models.E016", "'indexes' refers to field 'field1' which is not local to model 'Bar'.", bar, "This issue may be caused by multi-table inheritance."),
		})
	})

	t.Run("IndexesTests/test_func_index_pointing_to_fk", func(t *testing.T) {
		foo := makeModel("Foo")
		bar := makeModel("Bar",
			orm.NewForeignKey("foo_1", "Foo", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("bar_1")),
			orm.NewForeignKey("foo_2", "Foo", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("bar_2")),
		)
		bar.Indexes = []orm.IndexDef{orm.IndexExpr("index_name", []orm.Expression{orm.Lower("foo_1_id"), orm.Lower("foo_2")})}
		reg := registerAndFinalize(t, foo, bar)
		assertChecksEqual(t, orm.CheckModel(bar, reg, b), nil)
	})

	t.Run("IndexesTests/test_func_index_pointing_to_composite_primary_key", func(t *testing.T) {
		cpk, _ := orm.NewCompositePrimaryKey([]string{"version", "name"})
		model := makeModel("Model", cpk, orm.NewIntegerField("version"), orm.NewCharField("name", orm.WithMaxLength(20)))
		model.Indexes = []orm.IndexDef{orm.IndexExpr("name", []orm.Expression{orm.Abs("pk")})}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E048", "'indexes' refers to a CompositePrimaryKey 'pk', but CompositePrimaryKeys are not permitted in 'indexes'.", model),
		})
	})

	// --- FieldNamesTests (6) ---

	t.Run("FieldNamesTests/test_ending_with_underscore", func(t *testing.T) {
		f1 := orm.NewCharField("field_", orm.WithMaxLength(10))
		f2 := orm.NewManyToManyField("m2m_", "self")
		model := makeModel("Model", f1, f2)
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E001", "Field names must not end with an underscore.", f1),
			errMsg("fields.E001", "Field names must not end with an underscore.", f2),
		})
	})

	t.Run("FieldNamesTests/test_M2M_long_column_name", func(t *testing.T) {
		maxLen := b.Operations().MaxNameLength()
		if maxLen == 0 {
			t.Skip("The database doesn't have a column name length limit.")
		}
		longModelName := "VeryLongModelNamezzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"
		longTarget := makeModel(longModelName, orm.NewCharField("title", orm.WithMaxLength(11)))
		m2mSimple := makeModel("m2msimple")
		m2mComplex := makeModel("m2mcomplex")

		mainModel := makeModel("ModelWithLongField",
			orm.NewManyToManyField("m2m_field", longModelName, orm.WithRelatedName("rn1")),
			orm.NewManyToManyField("m2m_field2", longModelName, orm.WithRelatedName("rn2"), orm.WithThrough("m2msimple")),
			orm.NewManyToManyField("m2m_field3", longModelName, orm.WithRelatedName("rn3"), orm.WithThrough("m2mcomplex")),
			orm.NewForeignKey("fk", longModelName, orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("rn4")),
		)

		m2mSimple.LocalFields = append(m2mSimple.LocalFields, orm.NewForeignKey("id2", "ModelWithLongField", orm.WithOnDelete(types.CASCADE)))
		m2mComplex.LocalFields = append(m2mComplex.LocalFields, orm.NewForeignKey("id2", "ModelWithLongField", orm.WithOnDelete(types.CASCADE)))

		longFieldName := strings.Repeat("a", maxLen+1)
		m2mSimple.LocalFields = append(m2mSimple.LocalFields, orm.NewForeignKey(longFieldName, longModelName, orm.WithOnDelete(types.CASCADE)))
		m2mComplex.LocalFields = append(m2mComplex.LocalFields, orm.NewForeignKey(longFieldName, longModelName, orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithExplicitDBColumn(longFieldName))))
		m2mSimple.Normalize()
		m2mComplex.Normalize()

		reg := registerAndFinalize(t, longTarget, m2mSimple, m2mComplex, mainModel)

		got := orm.CheckModel(mainModel, reg, b, orm.WithCheckDatabase("default", b), orm.WithCheckDatabase("other", b))
		var expected []orm.CheckMessage
		m2mLongName := strings.ToLower(longModelName) + "_id"
		if maxLen <= len(m2mLongName) {
			expected = append(expected, errMsg("models.E019",
				fmt.Sprintf(`Autogenerated column name too long for M2M field "%s". Maximum length is "%d" for database "default".`, m2mLongName, maxLen),
				mainModel,
				"Use 'through' to create a separate model for M2M and then set column_name using 'db_column'.",
			))
		}
		expected = append(expected, errMsg("models.E019",
			fmt.Sprintf(`Autogenerated column name too long for M2M field "%s_id". Maximum length is "%d" for database "default".`, longFieldName, maxLen),
			mainModel,
			"Use 'through' to create a separate model for M2M and then set column_name using 'db_column'.",
		))
		assertChecksEqual(t, got, expected)
		assertChecksEqual(t, orm.CheckModel(mainModel, reg, b, orm.WithCheckNoDatabases()), nil)
	})

	t.Run("FieldNamesTests/test_local_field_long_column_name", func(t *testing.T) {
		maxLen := b.Operations().MaxNameLength()
		if maxLen == 0 {
			t.Skip("The database doesn't have a column name length limit.")
		}
		longName := strings.Repeat("a", maxLen+1)
		longName2 := strings.Repeat("b", maxLen+1)
		model := makeModel("ModelWithLongField",
			orm.NewCharField("title", orm.WithMaxLength(11)),
			orm.NewCharField(longName, orm.WithMaxLength(11)),
			orm.NewCharField(longName2, orm.WithMaxLength(11), orm.WithExplicitDBColumn("vlmn")),
		)
		reg := registerAll(t, model)

		got := orm.CheckModel(model, reg, b, orm.WithCheckDatabase("default", b), orm.WithCheckDatabase("other", b))
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("models.E018",
				fmt.Sprintf(`Autogenerated column name too long for field "%s". Maximum length is "%d" for database "default".`, longName, maxLen),
				model,
				"Set the column name manually using 'db_column'.",
			),
		})
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithCheckNoDatabases()), nil)
	})

	t.Run("FieldNamesTests/test_including_separator", func(t *testing.T) {
		fld := orm.NewIntegerField("some__field")
		model := makeModel("Model", fld)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E002", `Field names must not contain "__".`, fld),
		})
	})

	t.Run("FieldNamesTests/test_pk", func(t *testing.T) {
		fld := orm.NewIntegerField("pk")
		model := makeModel("Model", fld)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("fields.E003", "'pk' is a reserved word that cannot be used as a field name.", fld),
		})
	})

	t.Run("FieldNamesTests/test_db_column_clash", func(t *testing.T) {
		model := makeModel("Model",
			orm.NewIntegerField("foo"),
			orm.NewIntegerField("bar", orm.WithColumn("foo")),
		)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E007", "Field 'bar' has column name 'foo' that is used by another field.", model, "Specify a 'db_column' for the field."),
		})
	})

	// --- ShadowingFieldsTests (7) ---

	t.Run("ShadowingFieldsTests/test_field_name_clash_with_child_accessor", func(t *testing.T) {
		parent := makeModel("Parent")
		parentPtr := orm.NewOneToOneField("parent_ptr", "invalid_models_tests.Parent", orm.WithTargetMeta(parent), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		childFld := orm.NewCharField("child", orm.WithMaxLength(100))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: parentPtr},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{parentPtr, childFld},
		}
		child.Normalize()
		reg := registerAll(t, parent, child)

		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E006", "The field 'child' clashes with the field 'child' from model 'invalid_models_tests.parent'.", childFld),
		})
	})

	t.Run("ShadowingFieldsTests/test_field_name_clash_with_m2m_through", func(t *testing.T) {
		parent := makeModel("Parent", orm.NewIntegerField("clash_id"))
		parentPtr := orm.NewOneToOneField("parent_ptr", "invalid_models_tests.Parent", orm.WithTargetMeta(parent), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		clashFK := orm.NewForeignKey("clash", "Child", orm.WithOnDelete(types.CASCADE))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: parentPtr},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{parentPtr, clashFK},
		}
		child.Normalize()
		model := makeModel("Model", orm.NewManyToManyField("parents", "Parent", orm.WithTargetMeta(parent), orm.WithThrough("Through"), orm.WithThroughFields("parent", "model")))
		through := makeModel("Through",
			orm.NewForeignKey("parent", "Parent", orm.WithTargetMeta(parent), orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("model", "Model", orm.WithTargetMeta(model), orm.WithOnDelete(types.CASCADE)),
		)
		reg := registerAll(t, parent, child, model, through)

		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E006", "The field 'clash' clashes with the field 'clash_id' from model 'invalid_models_tests.parent'.", clashFK),
		})
	})

	t.Run("ShadowingFieldsTests/test_multiinheritance_clash", func(t *testing.T) {
		mother := makeModel("Mother", orm.NewIntegerField("clash"))
		father := makeModel("Father", orm.NewIntegerField("clash"))
		motherPtr := orm.NewOneToOneField("mother_ptr", "invalid_models_tests.Mother", orm.WithTargetMeta(mother), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		fatherPtr := orm.NewOneToOneField("father_ptr", "invalid_models_tests.Father", orm.WithTargetMeta(father), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{mother: motherPtr, father: fatherPtr},
			ParentOrder: []*orm.ModelMeta{mother, father},
			LocalFields: []orm.Field{motherPtr, fatherPtr},
		}
		child.Normalize()
		reg := registerAll(t, mother, father, child)

		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E005", "The field 'id' from parent model 'invalid_models_tests.mother' clashes with the field 'id' from parent model 'invalid_models_tests.father'.", child),
			errMsg("models.E005", "The field 'clash' from parent model 'invalid_models_tests.mother' clashes with the field 'clash' from parent model 'invalid_models_tests.father'.", child),
		})
	})

	t.Run("ShadowingFieldsTests/test_inheritance_clash", func(t *testing.T) {
		parent := makeModel("Parent", orm.NewIntegerField("f_id"))
		target := makeModel("Target", orm.NewIntegerField("f_id"))
		parentPtr := orm.NewOneToOneField("parent_ptr", "invalid_models_tests.Parent", orm.WithTargetMeta(parent), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		fk := orm.NewForeignKey("f", "Target", orm.WithTargetMeta(target), orm.WithOnDelete(types.CASCADE))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: parentPtr},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{parentPtr, fk},
		}
		child.Normalize()
		reg := registerAll(t, parent, target, child)

		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E006", "The field 'f' clashes with the field 'f_id' from model 'invalid_models_tests.parent'.", fk),
		})
	})

	t.Run("ShadowingFieldsTests/test_multigeneration_inheritance", func(t *testing.T) {
		gp := makeModel("GrandParent", orm.NewIntegerField("clash"))
		gpPtr := orm.NewOneToOneField("grandparent_ptr", "invalid_models_tests.GrandParent", orm.WithTargetMeta(gp), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		parent := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "parent",
			ObjectName:  "Parent",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{gp: gpPtr},
			ParentOrder: []*orm.ModelMeta{gp},
			LocalFields: []orm.Field{gpPtr},
		}
		parent.Normalize()
		pPtr := orm.NewOneToOneField("parent_ptr", "invalid_models_tests.Parent", orm.WithTargetMeta(parent), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: pPtr},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{pPtr},
		}
		child.Normalize()
		cPtr := orm.NewOneToOneField("child_ptr", "invalid_models_tests.Child", orm.WithTargetMeta(child), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		clashFld := orm.NewIntegerField("clash")
		gc := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "grandchild",
			ObjectName:  "GrandChild",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{child: cPtr},
			ParentOrder: []*orm.ModelMeta{child},
			LocalFields: []orm.Field{cPtr, clashFld},
		}
		gc.Normalize()
		reg := registerAll(t, gp, parent, child, gc)

		assertChecksEqual(t, orm.CheckModel(gc, reg, b), []orm.CheckMessage{
			errMsg("models.E006", "The field 'clash' clashes with the field 'clash' from model 'invalid_models_tests.grandparent'.", clashFld),
		})
	})

	t.Run("ShadowingFieldsTests/test_diamond_mti_common_parent", func(t *testing.T) {
		gp := makeModel("GrandParent")
		gpPtr := orm.NewOneToOneField("grandparent_ptr", "invalid_models_tests.GrandParent", orm.WithTargetMeta(gp), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		parent := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "parent",
			ObjectName:  "Parent",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{gp: gpPtr},
			ParentOrder: []*orm.ModelMeta{gp},
			LocalFields: []orm.Field{gpPtr},
		}
		parent.Normalize()
		pPtr := orm.NewOneToOneField("parent_ptr", "invalid_models_tests.Parent", orm.WithTargetMeta(parent), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		child := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "child",
			ObjectName:  "Child",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{parent: pPtr},
			ParentOrder: []*orm.ModelMeta{parent},
			LocalFields: []orm.Field{pPtr},
		}
		child.Normalize()
		cPtr := orm.NewOneToOneField("child_ptr", "invalid_models_tests.Child", orm.WithTargetMeta(child), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		gpPtr2 := orm.NewOneToOneField("grandparent_ptr", "invalid_models_tests.GrandParent", orm.WithTargetMeta(gp), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		mti := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "mticommonparentmodel",
			ObjectName:  "MTICommonParentModel",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{child: cPtr, gp: gpPtr2},
			ParentOrder: []*orm.ModelMeta{child, gp},
			LocalFields: []orm.Field{cPtr},
		}
		mti.Normalize()
		reg := registerAll(t, gp, parent, child, mti)

		assertChecksEqual(t, orm.CheckModel(mti, reg, b), []orm.CheckMessage{
			errMsg("models.E006", "The field 'grandparent_ptr' clashes with the field 'grandparent_ptr' from model 'invalid_models_tests.parent'.", mti),
		})
	})

	t.Run("ShadowingFieldsTests/test_id_clash", func(t *testing.T) {
		target := makeModel("Target")
		fk := orm.NewForeignKey("fk", "Target", orm.WithOnDelete(types.CASCADE))
		fkID := orm.NewIntegerField("fk_id")
		model := makeModel("Model", fk, fkID)
		reg := registerAndFinalize(t, target, model)

		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E006", "The field 'fk_id' clashes with the field 'fk' from model 'invalid_models_tests.model'.", fkID),
		})
	})

	// --- OtherModelTests (38) ---

	t.Run("OtherModelTests/test_unique_primary_key", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("id"))
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E004", "'id' can only be used as a field name if the field also sets 'primary_key=True'.", model),
		})
	})

	t.Run("OtherModelTests/test_ordering_non_iterable", func(t *testing.T) {
		model := makeModel("Model")
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRawOrdering(model, "missing_field")), []orm.CheckMessage{
			errMsg("models.E014", "'ordering' must be a tuple or list (even if you want to order by only one field).", model),
		})
	})

	t.Run("OtherModelTests/test_just_ordering_no_errors", func(t *testing.T) {
		model := makeModel("Model", orm.NewPositiveIntegerField("order"))
		model.Ordering = []string{"order"}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("OtherModelTests/test_just_order_with_respect_to_no_errors", func(t *testing.T) {
		question := makeModel("Question")
		answer := makeModel("Answer", orm.NewForeignKey("question", "Question", orm.WithOnDelete(types.CASCADE)))
		answer.OrderWithRespectTo = "question"
		reg := registerAndFinalize(t, question, answer)
		assertChecksEqual(t, orm.CheckModel(answer, reg, b), nil)
	})

	t.Run("OtherModelTests/test_ordering_with_order_with_respect_to", func(t *testing.T) {
		question := makeModel("Question")
		answer := makeModel("Answer",
			orm.NewForeignKey("question", "Question", orm.WithOnDelete(types.CASCADE)),
			orm.NewIntegerField("order"),
		)
		answer.OrderWithRespectTo = "question"
		answer.Ordering = []string{"order"}
		reg := registerAndFinalize(t, question, answer)
		assertChecksEqual(t, orm.CheckModel(answer, reg, b), []orm.CheckMessage{
			errMsg("models.E021", "'ordering' and 'order_with_respect_to' cannot be used together.", answer),
		})
	})

	t.Run("OtherModelTests/test_non_valid", func(t *testing.T) {
		relModel := makeModel("RelationModel")
		model := makeModel("Model", orm.NewManyToManyField("relation", "RelationModel"))
		model.Ordering = []string{"relation"}
		reg := registerAndFinalize(t, relModel, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E015", "'ordering' refers to the nonexistent field, related field, or lookup 'relation'.", model),
		})
	})

	t.Run("OtherModelTests/test_ordering_pointing_to_missing_field", func(t *testing.T) {
		model := makeModel("Model")
		model.Ordering = []string{"missing_field"}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E015", "'ordering' refers to the nonexistent field, related field, or lookup 'missing_field'.", model),
		})
	})

	t.Run("OtherModelTests/test_ordering_pointing_to_missing_foreignkey_field", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("missing_fk_field"))
		model.Ordering = []string{"missing_fk_field_id"}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E015", "'ordering' refers to the nonexistent field, related field, or lookup 'missing_fk_field_id'.", model),
		})
	})

	t.Run("OtherModelTests/test_ordering_pointing_to_missing_related_field", func(t *testing.T) {
		model := makeModel("Model", orm.NewIntegerField("test"))
		model.Ordering = []string{"missing_related__id"}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E015", "'ordering' refers to the nonexistent field, related field, or lookup 'missing_related__id'.", model),
		})
	})

	t.Run("OtherModelTests/test_ordering_pointing_to_missing_related_model_field", func(t *testing.T) {
		parent := makeModel("Parent")
		child := makeModel("Child", orm.NewForeignKey("parent", "Parent", orm.WithOnDelete(types.CASCADE)))
		child.Ordering = []string{"parent__missing_field"}
		reg := registerAndFinalize(t, parent, child)
		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E015", "'ordering' refers to the nonexistent field, related field, or lookup 'parent__missing_field'.", child),
		})
	})

	t.Run("OtherModelTests/test_ordering_pointing_to_non_related_field", func(t *testing.T) {
		child := makeModel("Child", orm.NewIntegerField("parent"))
		child.Ordering = []string{"parent__missing_field"}
		reg := registerAll(t, child)
		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E015", "'ordering' refers to the nonexistent field, related field, or lookup 'parent__missing_field'.", child),
		})
	})

	t.Run("OtherModelTests/test_ordering_pointing_to_two_related_model_field", func(t *testing.T) {
		p2 := makeModel("Parent2")
		p1 := makeModel("Parent1", orm.NewForeignKey("parent2", "Parent2", orm.WithOnDelete(types.CASCADE)))
		child := makeModel("Child", orm.NewForeignKey("parent1", "Parent1", orm.WithOnDelete(types.CASCADE)))
		child.Ordering = []string{"parent1__parent2__missing_field"}
		reg := registerAndFinalize(t, p2, p1, child)
		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E015", "'ordering' refers to the nonexistent field, related field, or lookup 'parent1__parent2__missing_field'.", child),
		})
	})

	t.Run("OtherModelTests/test_ordering_pointing_multiple_times_to_model_fields", func(t *testing.T) {
		parent := makeModel("Parent", orm.NewCharField("field1", orm.WithMaxLength(100)), orm.NewCharField("field2", orm.WithMaxLength(100)))
		child := makeModel("Child", orm.NewForeignKey("parent", "Parent", orm.WithOnDelete(types.CASCADE)))
		child.Ordering = []string{"parent__field1__field2"}
		reg := registerAndFinalize(t, parent, child)
		assertChecksEqual(t, orm.CheckModel(child, reg, b), []orm.CheckMessage{
			errMsg("models.E015", "'ordering' refers to the nonexistent field, related field, or lookup 'parent__field1__field2'.", child),
		})
	})

	t.Run("OtherModelTests/test_ordering_allows_registered_lookups", func(t *testing.T) {
		testFld := orm.NewCharField("test", orm.WithMaxLength(100))
		testFld.RegisterTransform("lower", func(lhs orm.Expression) *orm.Transform {
			return orm.NewFuncTransform("lower", lhs, false, orm.Lower)
		})
		model := makeModel("Model", testFld)
		model.Ordering = []string{"test__lower"}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("OtherModelTests/test_ordering_pointing_to_lookup_not_transform", func(t *testing.T) {
		model := makeModel("Model", orm.NewCharField("test", orm.WithMaxLength(100)))
		model.Ordering = []string{"test__isnull"}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("OtherModelTests/test_ordering_pointing_to_related_model_pk", func(t *testing.T) {
		parent := makeModel("Parent")
		child := makeModel("Child", orm.NewForeignKey("parent", "Parent", orm.WithOnDelete(types.CASCADE)))
		child.Ordering = []string{"parent__pk"}
		reg := registerAndFinalize(t, parent, child)
		assertChecksEqual(t, orm.CheckModel(child, reg, b), nil)
	})

	t.Run("OtherModelTests/test_ordering_pointing_to_foreignkey_field", func(t *testing.T) {
		parent := makeModel("Parent")
		child := makeModel("Child", orm.NewForeignKey("parent", "Parent", orm.WithOnDelete(types.CASCADE)))
		child.Ordering = []string{"parent_id"}
		reg := registerAndFinalize(t, parent, child)
		assertChecksEqual(t, orm.CheckModel(child, reg, b), nil)
	})

	t.Run("OtherModelTests/test_name_beginning_with_underscore", func(t *testing.T) {
		model := makeModel("_Model")
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E023", "The model name '_Model' cannot start or end with an underscore as it collides with the query lookup syntax.", model),
		})
	})

	t.Run("OtherModelTests/test_name_ending_with_underscore", func(t *testing.T) {
		model := makeModel("Model_")
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E023", "The model name 'Model_' cannot start or end with an underscore as it collides with the query lookup syntax.", model),
		})
	})

	t.Run("OtherModelTests/test_name_contains_double_underscores", func(t *testing.T) {
		model := makeModel("Test__Model")
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E024", "The model name 'Test__Model' cannot contain double underscores as it collides with the query lookup syntax.", model),
		})
	})

	t.Run("OtherModelTests/test_property_and_related_field_accessor_clash", func(t *testing.T) {
		model := makeModel("Model", orm.NewForeignKey("fk", "self", orm.WithOnDelete(types.CASCADE)))
		model.PropertyGetters = map[string]func(orm.Model) (any, error){
			"fk_id": func(orm.Model) (any, error) { return "ERROR", nil },
		}
		reg := registerAndFinalize(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E025", "The property 'fk_id' clashes with a related field accessor.", model),
		})
	})

	t.Run("OtherModelTests/test_inherited_overriden_property_no_clash", func(t *testing.T) {
		sandwich := makeModel("Sandwich", orm.NewForeignKey("filling", "self", orm.WithOnDelete(types.CASCADE)))
		reg := registerAndFinalize(t, sandwich)
		assertChecksEqual(t, orm.CheckModel(sandwich, reg, b), nil)
	})

	t.Run("OtherModelTests/test_single_primary_key", func(t *testing.T) {
		model := makeModel("Model",
			orm.NewIntegerField("foo", orm.WithPrimaryKey()),
			orm.NewIntegerField("bar", orm.WithPrimaryKey()),
		)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), []orm.CheckMessage{
			errMsg("models.E026", "The model cannot have more than one field with 'primary_key=True'.", model),
		})
	})

	t.Run("OtherModelTests/test_swappable_missing_app_name", func(t *testing.T) {
		model := makeModel("Model")
		model.Swappable = "TEST_SWAPPED_MODEL_BAD_VALUE"
		reg := registerAll(t, model)
		got := orm.CheckModel(model, reg, b, orm.WithCheckSettings(map[string]string{"TEST_SWAPPED_MODEL_BAD_VALUE": "not-a-model"}))
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("models.E001", "'TEST_SWAPPED_MODEL_BAD_VALUE' is not of the form 'app_label.app_name'.", nil),
		})
	})

	t.Run("OtherModelTests/test_swappable_missing_app", func(t *testing.T) {
		model := makeModel("Model")
		model.Swappable = "TEST_SWAPPED_MODEL_BAD_MODEL"
		reg := registerAll(t, model)
		got := orm.CheckModel(model, reg, b, orm.WithCheckSettings(map[string]string{"TEST_SWAPPED_MODEL_BAD_MODEL": "not_an_app.Target"}))
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("models.E002", "'TEST_SWAPPED_MODEL_BAD_MODEL' references 'not_an_app.Target', which has not been installed, or is abstract.", nil),
		})
	})

	t.Run("OtherModelTests/test_two_m2m_through_same_relationship", func(t *testing.T) {
		person := makeModel("Person")
		group := makeModel("Group",
			orm.NewManyToManyField("primary", "Person", orm.WithThrough("Membership"), orm.WithRelatedName("primary")),
			orm.NewManyToManyField("secondary", "Person", orm.WithThrough("Membership"), orm.WithRelatedName("secondary")),
		)
		membership := makeModel("Membership",
			orm.NewForeignKey("person", "Person", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("group", "Group", orm.WithOnDelete(types.CASCADE)),
		)
		reg := registerAndFinalize(t, person, group, membership)
		assertChecksEqual(t, orm.CheckModel(group, reg, b), []orm.CheckMessage{
			errMsg("models.E003", "The model has two identical many-to-many relations through the intermediate model 'invalid_models_tests.Membership'.", group),
		})
	})

	t.Run("OtherModelTests/test_two_m2m_through_same_model_with_different_through_fields", func(t *testing.T) {
		country := makeModel("Country")
		sm := makeModel("ShippingMethod",
			orm.NewManyToManyField("to_countries", "Country", orm.WithThrough("ShippingMethodPrice"), orm.WithThroughFields("method", "to_country")),
			orm.NewManyToManyField("from_countries", "Country", orm.WithThrough("ShippingMethodPrice"), orm.WithThroughFields("method", "from_country"), orm.WithRelatedName("+")),
		)
		smp := makeModel("ShippingMethodPrice",
			orm.NewForeignKey("method", "ShippingMethod", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("to_country", "Country", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("from_country", "Country", orm.WithOnDelete(types.CASCADE)),
		)
		reg := registerAndFinalize(t, country, sm, smp)
		assertChecksEqual(t, orm.CheckModel(sm, reg, b), nil)
	})

	t.Run("OtherModelTests/test_onetoone_with_parent_model", func(t *testing.T) {
		place := makeModel("Place")
		placePtr := orm.NewOneToOneField("place_ptr", "invalid_models_tests.Place", orm.WithTargetMeta(place), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		otherPlace := orm.NewOneToOneField("other_place", "invalid_models_tests.Place", orm.WithTargetMeta(place), orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("other_parking"))
		lot := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "parkinglot",
			ObjectName:  "ParkingLot",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{place: placePtr},
			ParentOrder: []*orm.ModelMeta{place},
			LocalFields: []orm.Field{placePtr, otherPlace},
		}
		lot.Normalize()
		reg := registerAndFinalize(t, place, lot)
		assertChecksEqual(t, orm.CheckModel(lot, reg, b), nil)
	})

	t.Run("OtherModelTests/test_onetoone_with_explicit_parent_link_parent_model", func(t *testing.T) {
		place := makeModel("Place")
		placeLink := orm.NewOneToOneField("place", "invalid_models_tests.Place", orm.WithTargetMeta(place), orm.WithParentLink(), orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		otherPlace := orm.NewOneToOneField("other_place", "invalid_models_tests.Place", orm.WithTargetMeta(place), orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("other_parking"))
		lot := &orm.ModelMeta{
			AppLabel:    "invalid_models_tests",
			ModelName:   "parkinglot",
			ObjectName:  "ParkingLot",
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{place: placeLink},
			ParentOrder: []*orm.ModelMeta{place},
			LocalFields: []orm.Field{placeLink, otherPlace},
		}
		lot.Normalize()
		reg := registerAndFinalize(t, place, lot)
		assertChecksEqual(t, orm.CheckModel(lot, reg, b), nil)
	})

	t.Run("OtherModelTests/test_m2m_table_name_clash", func(t *testing.T) {
		bar := makeModel("Bar")
		bar.DBTable = "myapp_bar"
		m2m := orm.NewManyToManyField("bar", "Bar", orm.WithM2MDBTable("myapp_bar"))
		foo := makeModel("Foo", m2m)
		foo.DBTable = "myapp_foo"
		reg := registerAndFinalize(t, bar, foo)

		assertChecksEqual(t, orm.CheckModel(foo, reg, b), []orm.CheckMessage{
			errMsg("fields.E340", "The field's intermediary table 'myapp_bar' clashes with the table name of 'invalid_models_tests.Bar'.", m2m),
		})
	})

	t.Run("OtherModelTests/test_m2m_table_name_clash_database_routers_installed", func(t *testing.T) {
		bar := makeModel("Bar")
		bar.DBTable = "myapp_bar"
		m2m := orm.NewManyToManyField("bar", "Bar", orm.WithM2MDBTable("myapp_bar"))
		foo := makeModel("Foo", m2m)
		foo.DBTable = "myapp_foo"
		reg := registerAndFinalize(t, bar, foo)

		assertChecksEqual(t, orm.CheckModel(foo, reg, b, orm.WithCheckHasDatabaseRouters(true)), []orm.CheckMessage{
			errMsg("fields.W344",
				"The field's intermediary table 'myapp_bar' clashes with the table name of 'invalid_models_tests.Bar'.",
				m2m,
				"You have configured settings.DATABASE_ROUTERS. Verify that the table of 'invalid_models_tests.Bar' is correctly routed to a separate database.",
			),
		})
	})

	t.Run("OtherModelTests/test_m2m_field_table_name_clash", func(t *testing.T) {
		foo := makeModel("Foo")
		m2mBar := orm.NewManyToManyField("foos", "Foo", orm.WithM2MDBTable("clash"))
		bar := makeModel("Bar", m2mBar)
		m2mBaz := orm.NewManyToManyField("foos", "Foo", orm.WithM2MDBTable("clash"))
		baz := makeModel("Baz", m2mBaz)
		reg := registerAndFinalize(t, foo, bar, baz)

		got := append(orm.CheckModel(bar, reg, b), orm.CheckModel(baz, reg, b)...)
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("fields.E340", "The field's intermediary table 'clash' clashes with the table name of 'invalid_models_tests.Baz.foos'.", m2mBar),
			errMsg("fields.E340", "The field's intermediary table 'clash' clashes with the table name of 'invalid_models_tests.Bar.foos'.", m2mBaz),
		})
	})

	t.Run("OtherModelTests/test_m2m_field_table_name_clash_database_routers_installed", func(t *testing.T) {
		foo := makeModel("Foo")
		m2mBar := orm.NewManyToManyField("foos", "Foo", orm.WithM2MDBTable("clash"))
		bar := makeModel("Bar", m2mBar)
		m2mBaz := orm.NewManyToManyField("foos", "Foo", orm.WithM2MDBTable("clash"))
		baz := makeModel("Baz", m2mBaz)
		reg := registerAndFinalize(t, foo, bar, baz)

		got := append(orm.CheckModel(bar, reg, b, orm.WithCheckHasDatabaseRouters(true)), orm.CheckModel(baz, reg, b, orm.WithCheckHasDatabaseRouters(true))...)
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("fields.W344",
				"The field's intermediary table 'clash' clashes with the table name of 'invalid_models_tests.Baz.foos'.",
				m2mBar,
				"You have configured settings.DATABASE_ROUTERS. Verify that the table of 'invalid_models_tests.Baz.foos' is correctly routed to a separate database.",
			),
			errMsg("fields.W344",
				"The field's intermediary table 'clash' clashes with the table name of 'invalid_models_tests.Bar.foos'.",
				m2mBaz,
				"You have configured settings.DATABASE_ROUTERS. Verify that the table of 'invalid_models_tests.Bar.foos' is correctly routed to a separate database.",
			),
		})
	})

	t.Run("OtherModelTests/test_m2m_autogenerated_table_name_clash", func(t *testing.T) {
		foo := makeModel("Foo")
		foo.DBTable = "bar_foos"
		m2m := orm.NewManyToManyField("foos", "Foo")
		bar := makeModel("Bar", m2m)
		bar.DBTable = "bar"
		reg := registerAndFinalize(t, foo, bar)

		assertChecksEqual(t, orm.CheckModel(bar, reg, b), []orm.CheckMessage{
			errMsg("fields.E340", "The field's intermediary table 'bar_foos' clashes with the table name of 'invalid_models_tests.Foo'.", m2m),
		})
	})

	t.Run("OtherModelTests/test_m2m_autogenerated_table_name_clash_database_routers_installed", func(t *testing.T) {
		foo := makeModel("Foo")
		foo.DBTable = "bar_foos"
		m2m := orm.NewManyToManyField("foos", "Foo")
		bar := makeModel("Bar", m2m)
		bar.DBTable = "bar"
		reg := registerAndFinalize(t, foo, bar)

		assertChecksEqual(t, orm.CheckModel(bar, reg, b, orm.WithCheckHasDatabaseRouters(true)), []orm.CheckMessage{
			errMsg("fields.W344",
				"The field's intermediary table 'bar_foos' clashes with the table name of 'invalid_models_tests.Foo'.",
				m2m,
				"You have configured settings.DATABASE_ROUTERS. Verify that the table of 'invalid_models_tests.Foo' is correctly routed to a separate database.",
			),
		})
	})

	t.Run("OtherModelTests/test_m2m_unmanaged_shadow_models_not_checked", func(t *testing.T) {
		a1 := makeModel("A1")
		c1 := makeModel("C1", orm.NewManyToManyField("mm_a", "A1", orm.WithM2MDBTable("d1")))
		a2 := makeModel("A2")
		a2.Managed = false
		a2.ManagedSet = true
		c2 := makeModel("C2", orm.NewManyToManyField("mm_a", "A2", orm.WithThrough("Intermediate")))
		c2.Managed = false
		c2.ManagedSet = true
		inter := makeModel("Intermediate",
			orm.NewForeignKey("a2", "A2", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithColumn("a1_id"))),
			orm.NewForeignKey("c2", "C2", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithColumn("c1_id"))),
		)
		inter.DBTable = "d1"
		inter.Managed = false
		inter.ManagedSet = true
		reg := registerAndFinalize(t, a1, c1, a2, c2, inter)

		assertChecksEqual(t, orm.CheckModel(c1, reg, b), nil)
		assertChecksEqual(t, orm.CheckModel(c2, reg, b), nil)
	})

	t.Run("OtherModelTests/test_m2m_to_concrete_and_proxy_allowed", func(t *testing.T) {
		a := makeModel("A")
		through := makeModel("Through",
			orm.NewForeignKey("a", "A", orm.WithOnDelete(types.CASCADE)),
			orm.NewForeignKey("c", "C", orm.WithOnDelete(types.CASCADE)),
		)
		throughProxy := &orm.ModelMeta{
			AppLabel:      "invalid_models_tests",
			ModelName:     "throughproxy",
			ObjectName:    "ThroughProxy",
			Proxy:         true,
			ProxyForModel: through,
			Parents:       map[*orm.ModelMeta]*orm.OneToOneField{through: nil},
		}
		throughProxy.Normalize()
		c := makeModel("C",
			orm.NewManyToManyField("mm_a", "A", orm.WithTargetMeta(a), orm.WithThroughMeta(through)),
			orm.NewManyToManyField("mm_aproxy", "A", orm.WithTargetMeta(a), orm.WithThroughMeta(throughProxy), orm.WithRelatedName("proxied_m2m")),
		)
		reg := registerAndFinalize(t, a, c, through, throughProxy)

		assertChecksEqual(t, orm.CheckModel(c, reg, b), nil)
	})

	t.Run("OtherModelTests/test_lazy_reference_checks", func(t *testing.T) {
		authorFK := orm.NewForeignKey("author", "Author", orm.WithOnDelete(types.CASCADE))
		dummyModel := makeModel("DummyModel", authorFK)
		reg := registerAll(t, dummyModel)

		dummyFn := func() {}
		got := orm.CheckLazyReferences(
			reg,
			orm.WithCheckInstalledApps("django.contrib.auth"),
			orm.WithCheckLazyOperations(
				orm.LazyOperation{Op: "<function dummy_function>", TargetLabel: "auth.imaginarymodel", Obj: "dummy_function"},
				orm.LazyOperation{Op: "<function dummy_function>", TargetLabel: "fanciful_app.imaginarymodel", Obj: "dummy_function"},
			),
			orm.WithCheckLazySignals(
				orm.LazySignalConnection{ReceiverDesc: "The function 'dummy_function'", SignalName: "post_init", SenderLabel: "missing-app.model", Obj: "invalid_models_tests.test_models"},
				orm.LazySignalConnection{ReceiverDesc: "An instance of class 'DummyClass'", SignalName: "post_init", SenderLabel: "missing-app.model", Obj: "invalid_models_tests.test_models"},
				orm.LazySignalConnection{ReceiverDesc: "Bound method 'DummyClass.dummy_method'", SignalName: "post_init", SenderLabel: "missing-app.model", Obj: "invalid_models_tests.test_models"},
			),
		)
		_ = dummyFn

		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("models.E022", "<function dummy_function> contains a lazy reference to auth.imaginarymodel, but app 'auth' doesn't provide model 'imaginarymodel'.", "dummy_function"),
			errMsg("models.E022", "<function dummy_function> contains a lazy reference to fanciful_app.imaginarymodel, but app 'fanciful_app' isn't installed.", "dummy_function"),
			errMsg("signals.E001", "An instance of class 'DummyClass' was connected to the 'post_init' signal with a lazy reference to the sender 'missing-app.model', but app 'missing-app' isn't installed.", "invalid_models_tests.test_models"),
			errMsg("signals.E001", "Bound method 'DummyClass.dummy_method' was connected to the 'post_init' signal with a lazy reference to the sender 'missing-app.model', but app 'missing-app' isn't installed.", "invalid_models_tests.test_models"),
			errMsg("fields.E307", "The field invalid_models_tests.DummyModel.author was declared with a lazy reference to 'invalid_models_tests.author', but app 'invalid_models_tests' isn't installed.", authorFK),
			errMsg("signals.E001", "The function 'dummy_function' was connected to the 'post_init' signal with a lazy reference to the sender 'missing-app.model', but app 'missing-app' isn't installed.", "invalid_models_tests.test_models"),
		})
	})

	// --- DbTableCommentTests (2) ---

	t.Run("DbTableCommentTests/test_db_table_comment", func(t *testing.T) {
		model := makeModel("Model")
		model.DBTableComment = "Table comment"
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsComments() {
			expected = []orm.CheckMessage{
				errMsg("models.W046", fmt.Sprintf("%s does not support comments on tables (db_table_comment).", b.DisplayName()), model),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("DbTableCommentTests/test_db_table_comment_required_db_features", func(t *testing.T) {
		model := makeModel("Model")
		model.DBTableComment = "Table comment"
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_comments")), nil)
	})

	// --- MultipleAutoFieldsTests (1) ---

	t.Run("MultipleAutoFieldsTests/test_multiple_autofields", func(t *testing.T) {
		model := makeModel("MultipleAutoFields",
			orm.NewAutoField("auto1", orm.WithPrimaryKey()),
			orm.NewAutoField("auto2", orm.WithPrimaryKey()),
		)
		err := orm.ValidateModelCreation(model)
		if err == nil || err.Error() != "Model invalid_models_tests.MultipleAutoFields can't have more than one auto-generated field." {
			t.Fatalf("expected ValueError for multiple autofields, got: %v", err)
		}
	})

	// --- JSONFieldTests (3) ---

	t.Run("JSONFieldTests/test_ordering_pointing_to_json_field_value", func(t *testing.T) {
		if !b.Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		model := makeModel("Model", orm.NewJSONField("field"))
		model.Ordering = []string{"field__value"}
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b), nil)
	})

	t.Run("JSONFieldTests/test_check_jsonfield", func(t *testing.T) {
		model := makeModel("Model", orm.NewJSONField("field"))
		reg := registerAll(t, model)
		var expected []orm.CheckMessage
		if !b.Features().SupportsJSONField() {
			expected = []orm.CheckMessage{
				errMsg("fields.E180", fmt.Sprintf("%s does not support JSONFields.", b.DisplayName()), model),
			}
		}
		assertChecksEqual(t, orm.CheckModel(model, reg, b), expected)
	})

	t.Run("JSONFieldTests/test_check_jsonfield_required_db_features", func(t *testing.T) {
		model := makeModel("Model", orm.NewJSONField("field"))
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_json_field")), nil)
	})
}
