package invalid_models_tests

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

func TestOrdinaryFields(t *testing.T) {
	b := getTestBackend(t)

	// --- AutoFieldTests (3) ---

	t.Run("AutoFieldTests/test_valid_case", func(t *testing.T) {
		idField := orm.NewAutoField("id", orm.WithPrimaryKey())
		model := makeModel("Model", idField)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(idField, model, reg, b), nil)
	})

	t.Run("AutoFieldTests/test_primary_key", func(t *testing.T) {
		field := orm.NewAutoField("field", orm.WithExplicitPrimaryKey(false))
		another := orm.NewIntegerField("another", orm.WithPrimaryKey())
		model := makeModel("Model", field, another)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E100", "AutoFields must set primary_key=True.", field),
		})
	})

	t.Run("AutoFieldTests/test_max_length_warning", func(t *testing.T) {
		auto := orm.NewAutoField("auto", orm.WithPrimaryKey(), orm.WithMaxLength(2))
		model := makeModel("Model", auto)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(auto, model, reg, b), []orm.CheckMessage{
			errMsg("fields.W122", "'max_length' is ignored when used with AutoField.", auto, "Remove 'max_length' from field"),
		})
	})

	// --- BinaryFieldTests (2) ---

	t.Run("BinaryFieldTests/test_valid_default_value", func(t *testing.T) {
		f1 := orm.NewBinaryField("field1", orm.WithDefault([]byte("test")))
		f2 := orm.NewBinaryField("field2", orm.WithDefault(nil))
		model := makeModel("Model", f1, f2)
		reg := registerAll(t, model)

		for _, fld := range []orm.Field{f1, f2} {
			assertChecksEqual(t, orm.CheckField(fld, model, reg, b), nil)
		}
	})

	t.Run("BinaryFieldTests/test_str_default_value", func(t *testing.T) {
		field := orm.NewBinaryField("field", orm.WithDefault("test"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E170", "BinaryField's default cannot be a string. Use bytes content instead.", field),
		})
	})

	// --- CharFieldTests (22) ---

	t.Run("CharFieldTests/test_valid_field", func(t *testing.T) {
		field := orm.NewCharField("field",
			orm.WithMaxLength(255),
			orm.WithChoices(orm.Choice{Value: "1", Label: "item1"}, orm.Choice{Value: "2", Label: "item2"}),
			orm.WithDBIndex(),
		)
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("CharFieldTests/test_missing_max_length", func(t *testing.T) {
		field := orm.NewCharField("field")
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsUnlimitedCharField() {
			expected = []orm.CheckMessage{
				errMsg("fields.E120", "CharFields must define a 'max_length' attribute.", field),
			}
		}
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), expected)
	})

	t.Run("CharFieldTests/test_negative_max_length", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(-1))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E121", "'max_length' must be a positive integer.", field),
		})
	})

	t.Run("CharFieldTests/test_bad_max_length_value", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithRawMaxLength("bad"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E121", "'max_length' must be a positive integer.", field),
		})
	})

	t.Run("CharFieldTests/test_str_max_length_value", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithRawMaxLength("20"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E121", "'max_length' must be a positive integer.", field),
		})
	})

	t.Run("CharFieldTests/test_str_max_length_type", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithRawMaxLength(true))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E121", "'max_length' must be a positive integer.", field),
		})
	})

	t.Run("CharFieldTests/test_non_iterable_choices", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithRawChoices("bad"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E004", "'choices' must be a mapping (e.g. a dictionary) or an iterable (e.g. a list or tuple).", field),
		})
	})

	t.Run("CharFieldTests/test_non_iterable_choices_two_letters", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithRawChoices([]any{"ab"}))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E005", "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.", field),
		})
	})

	t.Run("CharFieldTests/test_iterable_of_iterable_choices", func(t *testing.T) {
		field := orm.NewCharField("thing", orm.WithMaxLength(100), orm.WithBlank(), orm.WithRawChoices([][]any{{1, 2}, {3, 4}}))
		model := makeModel("ThingWithIterableChoices", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("CharFieldTests/test_choices_containing_non_pairs", func(t *testing.T) {
		f1 := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithRawChoices([][]int{{1, 2, 3}, {1, 2, 3}}))
		m1 := makeModel("Model", f1)
		f2 := orm.NewIntegerField("field", orm.WithRawChoices([]int{0}))
		m2 := makeModel("Model2", f2)
		reg := registerAll(t, m1, m2)

		for _, tc := range []struct {
			m *orm.ModelMeta
			f orm.Field
		}{{m1, f1}, {m2, f2}} {
			assertChecksEqual(t, orm.CheckField(tc.f, tc.m, reg, b), []orm.CheckMessage{
				errMsg("fields.E005", "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.", tc.f),
			})
		}
	})

	t.Run("CharFieldTests/test_choices_containing_lazy", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithChoices(orm.Choice{Value: "1", Label: "1"}, orm.Choice{Value: "2", Label: "2"}))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("CharFieldTests/test_lazy_choices", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithChoicesFunc(func() []orm.Choice {
			return []orm.Choice{{Value: 1, Label: "1"}, {Value: 2, Label: "2"}}
		}))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("CharFieldTests/test_choices_named_group", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithRawChoices([]any{
			[]any{"knights", []any{[]any{"L", "Lancelot"}, []any{"G", "Galahad"}}},
			[]any{"wizards", []any{[]any{"T", "Tim the Enchanter"}}},
			[]any{"R", "Random character"},
		}))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("CharFieldTests/test_choices_named_group_non_pairs", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithRawChoices([]any{
			[]any{"knights", []any{[]any{"L", "Lancelot", "Du Lac"}}},
		}))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E005", "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.", field),
		})
	})

	t.Run("CharFieldTests/test_choices_named_group_bad_structure", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithRawChoices([]any{
			[]any{
				"knights",
				[]any{
					[]any{"Noble", []any{[]any{"G", "Galahad"}}},
					[]any{"Combative", []any{[]any{"L", "Lancelot"}}},
				},
			},
		}))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E005", "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.", field),
		})
	})

	t.Run("CharFieldTests/test_choices_named_group_lazy", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithChoices(
			orm.Choice{Group: "knights", Value: "L", Label: "Lancelot"},
			orm.Choice{Group: "knights", Value: "G", Label: "Galahad"},
			orm.Choice{Value: "R", Label: "Random character"},
		))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("CharFieldTests/test_choices_in_max_length", func(t *testing.T) {
		f1 := orm.NewCharField("field", orm.WithMaxLength(2), orm.WithRawChoices([]any{
			[]any{"ABC", "Value Too Long!"},
			[]any{"OK", "Good"},
		}))
		f2 := orm.NewCharField("group", orm.WithMaxLength(2), orm.WithRawChoices([]any{
			[]any{"Nested", []any{[]any{"OK", "Good"}, []any{"Longer", "Longer"}}},
			[]any{"Grouped", []any{[]any{"Bad", "Bad"}}},
		}))
		model := makeModel("Model", f1, f2)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(f1, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E009", "'max_length' is too small to fit the longest value in 'choices' (3 characters).", f1),
		})
		assertChecksEqual(t, orm.CheckField(f2, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E009", "'max_length' is too small to fit the longest value in 'choices' (6 characters).", f2),
		})
	})

	t.Run("CharFieldTests/test_bad_db_index_value", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithRawDBIndex("bad"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E006", "'db_index' must be None, True or False.", field),
		})
	})

	t.Run("CharFieldTests/test_bad_validators", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(10), orm.WithRawValidators(true))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E008", "All 'validators' must be callable.", field, "validators[0] (true) isn't a function or instance of a validator class."),
		})
	})

	t.Run("CharFieldTests/test_too_long_char_field_under_mysql", func(t *testing.T) {
		if b.Vendor() != "mysql" {
			t.Skip("Test valid only for MySQL")
		}
		field := orm.NewCharField("field", orm.WithUnique(), orm.WithMaxLength(256))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		_ = reg
	})

	t.Run("CharFieldTests/test_db_collation", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(100), orm.WithCollation("anything"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsCollationOnCharField() {
			expected = []orm.CheckMessage{
				errMsg("fields.E190", fmt.Sprintf("%s does not support a database collation on CharFields.", b.DisplayName()), field),
			}
		}
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), expected)
	})

	t.Run("CharFieldTests/test_db_collation_required_db_features", func(t *testing.T) {
		field := orm.NewCharField("field", orm.WithMaxLength(100), orm.WithCollation("anything"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		got := orm.CheckField(field, model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_collation_on_charfield"))
		assertChecksEqual(t, got, nil)
	})

	// --- DateFieldTests (3) ---

	t.Run("DateFieldTests/test_auto_now_and_auto_now_add_raise_error", func(t *testing.T) {
		nowFn := func() any { return time.Now() }
		f0 := orm.NewDateTimeField("field0", orm.WithAutoNow(), orm.WithAutoNowAdd(), orm.WithDefaultFunc(nowFn))
		f1 := orm.NewDateTimeField("field1", orm.WithAutoNow(), orm.WithDefaultFunc(nowFn))
		f2 := orm.NewDateTimeField("field2", orm.WithAutoNowAdd(), orm.WithDefaultFunc(nowFn))
		f3 := orm.NewDateTimeField("field3", orm.WithAutoNow(), orm.WithAutoNowAdd(), orm.WithDefault(nil))
		model := makeModel("Model", f0, f1, f2, f3)
		reg := registerAll(t, model)

		var checks []orm.CheckMessage
		var expected []orm.CheckMessage
		for _, fld := range []orm.Field{f0, f1, f2, f3} {
			expected = append(expected, errMsg("fields.E160", "The options auto_now, auto_now_add, and default are mutually exclusive. Only one of these options may be present.", fld))
			checks = append(checks, orm.CheckField(fld, model, reg, b)...)
			assertChecksEqual(t, checks, expected)
		}
	})

	runDateFieldFixedDefault := func(t *testing.T, useTZ bool) {
		t.Helper()
		restore := orm.OverrideTimezoneSettings(useTZ, time.UTC, nil)
		defer restore()

		nowTime := time.Now().UTC()
		fDT := orm.NewDateField("field_dt", orm.WithDefault(nowTime))
		fD := orm.NewDateField("field_d", orm.WithDefault(types.DateFromTime(nowTime)))
		fNow := orm.NewDateField("field_now", orm.WithDefaultFunc(func() any { return time.Now() }))
		model := makeModel("Model", fDT, fD, fNow)
		reg := registerAll(t, model)

		var got []orm.CheckMessage
		got = append(got, orm.CheckField(fDT, model, reg, b)...)
		got = append(got, orm.CheckField(fD, model, reg, b)...)
		got = append(got, orm.CheckField(fNow, model, reg, b)...)

		hint := "It seems you set a fixed date / time / datetime value as default for this field. This may not be what you want. If you want to have the current date as default, use `django.utils.timezone.now`"
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("fields.W161", "Fixed default value provided.", fDT, hint),
			errMsg("fields.W161", "Fixed default value provided.", fD, hint),
		})
	}

	t.Run("DateFieldTests/test_fix_default_value", func(t *testing.T) {
		runDateFieldFixedDefault(t, false)
	})

	t.Run("DateFieldTests/test_fix_default_value_tz", func(t *testing.T) {
		runDateFieldFixedDefault(t, true)
	})

	// --- DateTimeFieldTests (2) ---

	runDateTimeFieldFixedDefault := func(t *testing.T, useTZ bool) {
		t.Helper()
		restore := orm.OverrideTimezoneSettings(useTZ, time.UTC, nil)
		defer restore()

		nowTime := time.Now().UTC()
		fDT := orm.NewDateTimeField("field_dt", orm.WithDefault(nowTime))
		fD := orm.NewDateTimeField("field_d", orm.WithDefault(types.DateFromTime(nowTime)))
		fNow := orm.NewDateTimeField("field_now", orm.WithDefaultFunc(func() any { return time.Now() }))
		model := makeModel("Model", fDT, fD, fNow)
		reg := registerAll(t, model)

		var got []orm.CheckMessage
		got = append(got, orm.CheckField(fDT, model, reg, b)...)
		got = append(got, orm.CheckField(fD, model, reg, b)...)
		got = append(got, orm.CheckField(fNow, model, reg, b)...)

		hint := "It seems you set a fixed date / time / datetime value as default for this field. This may not be what you want. If you want to have the current date as default, use `django.utils.timezone.now`"
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("fields.W161", "Fixed default value provided.", fDT, hint),
			errMsg("fields.W161", "Fixed default value provided.", fD, hint),
		})
	}

	t.Run("DateTimeFieldTests/test_fix_default_value", func(t *testing.T) {
		runDateTimeFieldFixedDefault(t, false)
	})

	t.Run("DateTimeFieldTests/test_fix_default_value_tz", func(t *testing.T) {
		runDateTimeFieldFixedDefault(t, true)
	})

	// --- DecimalFieldTests (5) ---

	t.Run("DecimalFieldTests/test_required_attributes", func(t *testing.T) {
		field := orm.NewDecimalField("field", 0, 0, orm.WithRawMaxDigits(nil), orm.WithRawDecimalPlaces(nil))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E130", "DecimalFields must define a 'decimal_places' attribute.", field),
			errMsg("fields.E132", "DecimalFields must define a 'max_digits' attribute.", field),
		})
	})

	t.Run("DecimalFieldTests/test_negative_max_digits_and_decimal_places", func(t *testing.T) {
		field := orm.NewDecimalField("field", -1, -1)
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E131", "'decimal_places' must be a non-negative integer.", field),
			errMsg("fields.E133", "'max_digits' must be a positive integer.", field),
		})
	})

	t.Run("DecimalFieldTests/test_bad_values_of_max_digits_and_decimal_places", func(t *testing.T) {
		field := orm.NewDecimalField("field", 0, 0, orm.WithRawMaxDigits("bad"), orm.WithRawDecimalPlaces("bad"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E131", "'decimal_places' must be a non-negative integer.", field),
			errMsg("fields.E133", "'max_digits' must be a positive integer.", field),
		})
	})

	t.Run("DecimalFieldTests/test_decimal_places_greater_than_max_digits", func(t *testing.T) {
		field := orm.NewDecimalField("field", 9, 10)
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E134", "'max_digits' must be greater or equal to 'decimal_places'.", field),
		})
	})

	t.Run("DecimalFieldTests/test_valid_field", func(t *testing.T) {
		field := orm.NewDecimalField("field", 10, 10)
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	// --- FileFieldTests (5) ---

	t.Run("FileFieldTests/test_valid_default_case", func(t *testing.T) {
		field := orm.NewFileField("field")
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("FileFieldTests/test_valid_case", func(t *testing.T) {
		field := orm.NewFileField("field", orm.WithUploadTo("somewhere"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("FileFieldTests/test_primary_key", func(t *testing.T) {
		field := orm.NewFileField("field", orm.WithExplicitPrimaryKey(false), orm.WithUploadTo("somewhere"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E201", "'primary_key' is not a valid argument for a FileField.", field),
		})
	})

	t.Run("FileFieldTests/test_upload_to_starts_with_slash", func(t *testing.T) {
		field := orm.NewFileField("field", orm.WithUploadTo("/somewhere"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E202", "FileField's 'upload_to' argument must be a relative path, not an absolute path.", field, "Remove the leading slash."),
		})
	})

	t.Run("FileFieldTests/test_upload_to_callable_not_checked", func(t *testing.T) {
		field := orm.NewFileField("field", orm.WithUploadTo("/dynamic"), orm.WithCallableUploadTo())
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	// --- FilePathFieldTests (1) ---

	t.Run("FilePathFieldTests/test_forbidden_files_and_folders", func(t *testing.T) {
		field := orm.NewFilePathField("field", orm.WithAllowFiles(false), orm.WithAllowFolders(false))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E140", "FilePathFields must have either 'allow_files' or 'allow_folders' set to True.", field),
		})
	})

	// --- GenericIPAddressFieldTests (1) ---

	t.Run("GenericIPAddressFieldTests/test_non_nullable_blank", func(t *testing.T) {
		field := orm.NewGenericIPAddressField("field", orm.WithBlank())
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E150", "GenericIPAddressFields cannot have blank=True if null=False, as blank values are stored as nulls.", field),
		})
	})

	// --- ImageFieldTests (1) ---

	t.Run("ImageFieldTests/test_pillow_installed", func(t *testing.T) {
		field := orm.NewImageField("field", orm.WithUploadTo("somewhere"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b, orm.WithCheckImageLibraryInstalled(true)), nil)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b, orm.WithCheckImageLibraryInstalled(false)), []orm.CheckMessage{
			errMsg("fields.E210", "Cannot use ImageField because Pillow is not installed.", field, `Get Pillow at https://pypi.org/project/Pillow/ or run command "python -m pip install Pillow".`),
		})
	})

	// --- IntegerFieldTests (3) ---

	t.Run("IntegerFieldTests/test_max_length_warning", func(t *testing.T) {
		fields := []struct {
			fld orm.Field
			cls string
		}{
			{orm.NewIntegerField("integer", orm.WithMaxLength(2)), "IntegerField"},
			{orm.NewBigIntegerField("biginteger", orm.WithMaxLength(2)), "BigIntegerField"},
			{orm.NewSmallIntegerField("smallinteger", orm.WithMaxLength(2)), "SmallIntegerField"},
			{orm.NewPositiveIntegerField("positiveinteger", orm.WithMaxLength(2)), "PositiveIntegerField"},
			{orm.NewPositiveBigIntegerField("positivebiginteger", orm.WithMaxLength(2)), "PositiveBigIntegerField"},
			{orm.NewPositiveSmallIntegerField("positivesmallinteger", orm.WithMaxLength(2)), "PositiveSmallIntegerField"},
		}
		var modelFields []orm.Field
		for _, it := range fields {
			modelFields = append(modelFields, it.fld)
		}
		model := makeModel("Model", modelFields...)
		reg := registerAll(t, model)

		for _, it := range fields {
			assertChecksEqual(t, orm.CheckField(it.fld, model, reg, b), []orm.CheckMessage{
				errMsg("fields.W122", fmt.Sprintf("'max_length' is ignored when used with %s.", it.cls), it.fld, "Remove 'max_length' from field"),
			})
		}
	})

	t.Run("IntegerFieldTests/test_non_iterable_choices", func(t *testing.T) {
		field := orm.NewIntegerField("field", orm.WithRawChoices(123))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E004", "'choices' must be a mapping (e.g. a dictionary) or an iterable (e.g. a list or tuple).", field),
		})
	})

	t.Run("IntegerFieldTests/test_non_iterable_choices_number", func(t *testing.T) {
		field := orm.NewIntegerField("field", orm.WithRawChoices([]int{123}))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E005", "'choices' must be a mapping of actual values to human readable names or an iterable containing (actual value, human readable name) tuples.", field),
		})
	})

	// --- TimeFieldTests (2) ---

	runTimeFieldFixedDefault := func(t *testing.T, useTZ bool) {
		t.Helper()
		restore := orm.OverrideTimezoneSettings(useTZ, time.UTC, nil)
		defer restore()

		nowTime := time.Now().UTC()
		fDT := orm.NewTimeField("field_dt", orm.WithDefault(nowTime))
		fT := orm.NewTimeField("field_t", orm.WithDefault(types.TimeFromTime(nowTime)))
		fTZ := orm.NewTimeField("field_tz", orm.WithDefault(nowTime))
		fNow := orm.NewDateField("field_now", orm.WithDefaultFunc(func() any { return time.Now() }))
		model := makeModel("Model", fDT, fT, fTZ, fNow)
		reg := registerAll(t, model)

		var got []orm.CheckMessage
		for _, fld := range []orm.Field{fDT, fT, fTZ, fNow} {
			got = append(got, orm.CheckField(fld, model, reg, b)...)
		}

		hint := "It seems you set a fixed date / time / datetime value as default for this field. This may not be what you want. If you want to have the current date as default, use `django.utils.timezone.now`"
		assertChecksEqual(t, got, []orm.CheckMessage{
			errMsg("fields.W161", "Fixed default value provided.", fDT, hint),
			errMsg("fields.W161", "Fixed default value provided.", fT, hint),
			errMsg("fields.W161", "Fixed default value provided.", fTZ, hint),
		})
	}

	t.Run("TimeFieldTests/test_fix_default_value", func(t *testing.T) {
		runTimeFieldFixedDefault(t, false)
	})

	t.Run("TimeFieldTests/test_fix_default_value_tz", func(t *testing.T) {
		runTimeFieldFixedDefault(t, true)
	})

	// --- TextFieldTests (3) ---

	t.Run("TextFieldTests/test_max_length_warning", func(t *testing.T) {
		if b.Features().SupportsIndexOnTextField() {
			t.Skip("supports_index_on_text_field is true")
		}
		field := orm.NewTextField("value", orm.WithDBIndex())
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.W162", fmt.Sprintf("%s does not support a database index on %s columns.", b.DisplayName(), field.DBType(b)), field, "An index won't be created. Silence this warning if you don't care about it."),
		})
	})

	t.Run("TextFieldTests/test_db_collation", func(t *testing.T) {
		field := orm.NewTextField("field", orm.WithCollation("anything"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsCollationOnTextField() {
			expected = []orm.CheckMessage{
				errMsg("fields.E190", fmt.Sprintf("%s does not support a database collation on TextFields.", b.DisplayName()), field),
			}
		}
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), expected)
	})

	t.Run("TextFieldTests/test_db_collation_required_db_features", func(t *testing.T) {
		field := orm.NewTextField("field", orm.WithCollation("anything"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		got := orm.CheckField(field, model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_collation_on_textfield"))
		assertChecksEqual(t, got, nil)
	})

	// --- UUIDFieldTests (1) ---

	t.Run("UUIDFieldTests/test_choices_named_group", func(t *testing.T) {
		u1, _ := types.ParseUUID("5c859437-d061-4847-b3f7-e6b78852f8c8")
		u2, _ := types.ParseUUID("c7853ec1-2ea3-4359-b02d-b54e8f1bcee2")
		u3, _ := types.ParseUUID("25d405be-4895-4d50-9b2e-d6695359ce47")
		field := orm.NewUUIDField("field", orm.WithRawChoices([]any{
			[]any{"knights", []any{[]any{u1, "Lancelot"}, []any{u2, "Galahad"}}},
			[]any{u3, "Other"},
		}))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	// --- JSONFieldTests (4) ---

	t.Run("JSONFieldTests/test_invalid_default", func(t *testing.T) {
		if !b.Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		field := orm.NewJSONField("field", orm.WithDefault(map[string]any{}))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E010", "JSONField default should be a callable instead of an instance so that it's not shared between all field instances.", field, "Use a callable instead, e.g., use `dict` instead of `{}`."),
		})
	})

	t.Run("JSONFieldTests/test_valid_default", func(t *testing.T) {
		if !b.Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		field := orm.NewJSONField("field", orm.WithDefaultFunc(func() any { return map[string]any{} }))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("JSONFieldTests/test_valid_default_none", func(t *testing.T) {
		if !b.Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		field := orm.NewJSONField("field", orm.WithDefault(nil))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("JSONFieldTests/test_valid_callable_default", func(t *testing.T) {
		if !b.Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		field := orm.NewJSONField("field", orm.WithDefaultFunc(func() any { return map[string]any{"it": "works"} }))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	// --- DbCommentTests (2) ---

	t.Run("DbCommentTests/test_db_comment", func(t *testing.T) {
		field := orm.NewIntegerField("field", orm.WithComment("Column comment"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsComments() {
			expected = []orm.CheckMessage{
				errMsg("fields.W163", fmt.Sprintf("%s does not support comments on columns (db_comment).", b.DisplayName()), field),
			}
		}
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), expected)
	})

	t.Run("DbCommentTests/test_db_comment_required_db_features", func(t *testing.T) {
		field := orm.NewIntegerField("field", orm.WithComment("Column comment"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		got := orm.CheckField(field, model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_comments"))
		assertChecksEqual(t, got, nil)
	})

	// --- InvalidDBDefaultTests (8) ---

	t.Run("InvalidDBDefaultTests/test_db_default", func(t *testing.T) {
		field := orm.NewFloatField("field", orm.WithDBDefaultExpr(orm.Pi()))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsExpressionDefaults() {
			expected = []orm.CheckMessage{
				errMsg("fields.E011", fmt.Sprintf("%s does not support default database values with expressions (db_default).", b.DisplayName()), field),
			}
		}
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), expected)
	})

	t.Run("InvalidDBDefaultTests/test_db_default_literal", func(t *testing.T) {
		field := orm.NewIntegerField("field", orm.WithDBDefault("1"))
		model := makeModel("Model", field)
		reg := registerAll(t, model)
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), nil)
	})

	t.Run("InvalidDBDefaultTests/test_db_default_required_db_features", func(t *testing.T) {
		field := orm.NewFloatField("field", orm.WithDBDefaultExpr(orm.Pi()))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		got := orm.CheckField(field, model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_expression_defaults"))
		assertChecksEqual(t, got, nil)
	})

	t.Run("InvalidDBDefaultTests/test_db_default_expression_invalid", func(t *testing.T) {
		expr := orm.F("field_name")
		field := orm.NewFloatField("field", orm.WithDBDefaultExpr(expr))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if b.Features().SupportsExpressionDefaults() {
			expected = []orm.CheckMessage{
				errMsg("fields.E012", fmt.Sprintf("%s cannot be used in db_default.", expr.String()), field),
			}
		} else {
			expected = []orm.CheckMessage{
				errMsg("fields.E011", fmt.Sprintf("%s does not support default database values with expressions (db_default).", b.DisplayName()), field),
			}
		}
		assertChecksEqual(t, orm.CheckField(field, model, reg, b), expected)
	})

	t.Run("InvalidDBDefaultTests/test_db_default_expression_required_db_features", func(t *testing.T) {
		expr := orm.F("field_name")
		field := orm.NewFloatField("field", orm.WithDBDefaultExpr(expr))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if b.Features().SupportsExpressionDefaults() {
			expected = []orm.CheckMessage{
				errMsg("fields.E012", fmt.Sprintf("%s cannot be used in db_default.", expr.String()), field),
			}
		}
		got := orm.CheckField(field, model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_expression_defaults"))
		assertChecksEqual(t, got, expected)
	})

	t.Run("InvalidDBDefaultTests/test_db_default_combined_invalid", func(t *testing.T) {
		if !b.Features().SupportsExpressionDefaults() {
			t.Skip("supports_expression_defaults is false")
		}
		expr := orm.NewCombinedExpression(orm.NewValue(4.5), "+", orm.F("field_name"))
		field := orm.NewFloatField("field", orm.WithDBDefaultExpr(expr))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(field, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E012", fmt.Sprintf("%s cannot be used in db_default.", expr.String()), field),
		})
	})

	t.Run("InvalidDBDefaultTests/test_db_default_function_arguments_invalid", func(t *testing.T) {
		if !b.Features().SupportsExpressionDefaults() {
			t.Skip("supports_expression_defaults is false")
		}
		expr := orm.Coalesce(orm.NewValue(4.5), orm.F("field_name"))
		field := orm.NewFloatField("field", orm.WithDBDefaultExpr(expr))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		got := orm.CheckField(field, model, reg, b)
		if len(got) != 1 || got[0].ID != "fields.E012" || !strings.HasSuffix(got[0].Message, " cannot be used in db_default.") || got[0].Obj != field {
			t.Fatalf("expected fields.E012 for Coalesce with F(), got %+v", got)
		}
	})

	t.Run("InvalidDBDefaultTests/test_literals_not_treated_as_expressions", func(t *testing.T) {
		field := orm.NewFloatField("field", orm.WithDBDefaultExpr(orm.NewValue(1.0)))
		model := makeModel("Model", field)
		reg := registerAll(t, model)

		noExprBackend := stubBackend{
			Backend:  b,
			features: stubFeatures{Features: b.Features(), exprDefaults: boolPtr(false)},
		}
		assertChecksEqual(t, orm.CheckField(field, model, reg, noExprBackend), nil)
	})

	// --- GeneratedFieldTests (8) ---

	t.Run("GeneratedFieldTests/test_not_supported", func(t *testing.T) {
		dbPersist := b.Features().SupportsStoredGeneratedColumns()
		nameField := orm.NewIntegerField("name")
		genField := orm.NewGeneratedField("field", orm.F("name"), orm.NewIntegerField("out"), dbPersist)
		model := makeModel("Model", nameField, genField)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsStoredGeneratedColumns() && !b.Features().SupportsVirtualGeneratedColumns() {
			expected = append(expected, errMsg("fields.E220", fmt.Sprintf("%s does not support GeneratedFields.", b.DisplayName()), genField))
		}
		if !dbPersist && !b.Features().SupportsVirtualGeneratedColumns() {
			expected = append(expected, errMsg("fields.E221", fmt.Sprintf("%s does not support non-persisted GeneratedFields.", b.DisplayName()), genField, "Set db_persist=True on the field."))
		}
		assertChecksEqual(t, orm.CheckField(genField, model, reg, b), expected)
	})

	t.Run("GeneratedFieldTests/test_not_supported_stored_required_db_features", func(t *testing.T) {
		nameField := orm.NewIntegerField("name")
		genField := orm.NewGeneratedField("field", orm.F("name"), orm.NewIntegerField("out"), true)
		model := makeModel("Model", nameField, genField)
		reg := registerAll(t, model)

		got := orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_stored_generated_columns"))
		assertChecksEqual(t, got, nil)
	})

	t.Run("GeneratedFieldTests/test_not_supported_virtual_required_db_features", func(t *testing.T) {
		nameField := orm.NewIntegerField("name")
		genField := orm.NewGeneratedField("field", orm.F("name"), orm.NewIntegerField("out"), false)
		model := makeModel("Model", nameField, genField)
		reg := registerAll(t, model)

		got := orm.CheckModel(model, reg, b, orm.WithModelRequiredDBFeatures(model, "supports_virtual_generated_columns"))
		assertChecksEqual(t, got, nil)
	})

	t.Run("GeneratedFieldTests/test_not_supported_virtual", func(t *testing.T) {
		if !b.Features().SupportsStoredGeneratedColumns() {
			t.Skip("supports_stored_generated_columns is false")
		}
		nameField := orm.NewIntegerField("name")
		genField := orm.NewGeneratedField("field", orm.F("name"), orm.NewIntegerField("out"), false)
		aField := orm.NewTextField("a")
		model := makeModel("Model", nameField, genField, aField)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsVirtualGeneratedColumns() {
			expected = []orm.CheckMessage{
				errMsg("fields.E221", fmt.Sprintf("%s does not support non-persisted GeneratedFields.", b.DisplayName()), genField, "Set db_persist=True on the field."),
			}
		}
		assertChecksEqual(t, orm.CheckField(genField, model, reg, b), expected)
	})

	t.Run("GeneratedFieldTests/test_not_supported_stored", func(t *testing.T) {
		if !b.Features().SupportsVirtualGeneratedColumns() {
			t.Skip("supports_virtual_generated_columns is false")
		}
		nameField := orm.NewIntegerField("name")
		genField := orm.NewGeneratedField("field", orm.F("name"), orm.NewIntegerField("out"), true)
		aField := orm.NewTextField("a")
		model := makeModel("Model", nameField, genField, aField)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsStoredGeneratedColumns() {
			expected = []orm.CheckMessage{
				errMsg("fields.E222", fmt.Sprintf("%s does not support persisted GeneratedFields.", b.DisplayName()), genField, "Set db_persist=False on the field."),
			}
		}
		assertChecksEqual(t, orm.CheckField(genField, model, reg, b), expected)
	})

	t.Run("GeneratedFieldTests/test_output_field_check_error", func(t *testing.T) {
		if !b.Features().SupportsStoredGeneratedColumns() {
			t.Skip("supports_stored_generated_columns is false")
		}
		valField := orm.NewDecimalField("value", 5, 2)
		genField := orm.NewGeneratedField("field", orm.NewCombinedExpression(orm.F("value"), "*", orm.NewValue(2)), orm.NewDecimalField("out", -1, -1), true)
		model := makeModel("Model", valField, genField)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(genField, model, reg, b), []orm.CheckMessage{
			errMsg("fields.E223", "GeneratedField.output_field has errors:\n    'decimal_places' must be a non-negative integer. (fields.E131)\n    'max_digits' must be a positive integer. (fields.E133)", genField),
		})
	})

	t.Run("GeneratedFieldTests/test_output_field_charfield_unlimited_error", func(t *testing.T) {
		if !b.Features().SupportsStoredGeneratedColumns() {
			t.Skip("supports_stored_generated_columns is false")
		}
		nameField := orm.NewCharField("name", orm.WithMaxLength(255))
		genField := orm.NewGeneratedField("field", orm.NewFunc("LPAD", orm.F("name"), 7, orm.NewValue("xy")), orm.NewCharField("out"), true)
		model := makeModel("Model", nameField, genField)
		reg := registerAll(t, model)

		var expected []orm.CheckMessage
		if !b.Features().SupportsUnlimitedCharField() {
			expected = []orm.CheckMessage{
				errMsg("fields.E223", "GeneratedField.output_field has errors:\n    CharFields must define a 'max_length' attribute. (fields.E120)", genField),
			}
		}
		assertChecksEqual(t, orm.CheckField(genField, model, reg, b), expected)
	})

	t.Run("GeneratedFieldTests/test_output_field_check_warning", func(t *testing.T) {
		if !b.Features().SupportsStoredGeneratedColumns() {
			t.Skip("supports_stored_generated_columns is false")
		}
		valField := orm.NewIntegerField("value")
		genField := orm.NewGeneratedField("field", orm.NewCombinedExpression(orm.F("value"), "*", orm.NewValue(2)), orm.NewIntegerField("out", orm.WithMaxLength(40)), true)
		model := makeModel("Model", valField, genField)
		reg := registerAll(t, model)

		assertChecksEqual(t, orm.CheckField(genField, model, reg, b), []orm.CheckMessage{
			errMsg("fields.W224", "GeneratedField.output_field has warnings:\n    'max_length' is ignored when used with IntegerField. (fields.W122)", genField),
		})
	})
}
