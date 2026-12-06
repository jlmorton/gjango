package migrations_test

import (
	"context"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/orm"
)

// customWriterOp implements migrations.WriterOperation for OperationWriterTests.
type customWriterOp struct {
	mod      string
	name     string
	args     []any
	kwargs   map[string]any
	argNames []string
	expand   []string
}

func (c *customWriterOp) Deconstruct() (string, []any, map[string]any) {
	return c.name, c.args, c.kwargs
}
func (c *customWriterOp) StateForwards(string, *migrations.ProjectState) error { return nil }
func (c *customWriterOp) DatabaseForwards(context.Context, string, backend.SchemaEditor, *migrations.ProjectState, *migrations.ProjectState) error {
	return nil
}
func (c *customWriterOp) DatabaseBackwards(context.Context, string, backend.SchemaEditor, *migrations.ProjectState, *migrations.ProjectState) error {
	return nil
}
func (c *customWriterOp) Describe() string                  { return c.name }
func (c *customWriterOp) MigrationNameFragment() string     { return strings.ToLower(c.name) }
func (c *customWriterOp) ReferencesModel(string, string) bool { return false }
func (c *customWriterOp) ReferencesField(string, string, string) bool { return false }
func (c *customWriterOp) Reduce(migrations.Operation, string) migrations.ReduceResult {
	return migrations.ReduceResult{}
}
func (c *customWriterOp) Reversible() bool                { return true }
func (c *customWriterOp) Atomic() *bool                   { return nil }
func (c *customWriterOp) Elidable() bool                  { return false }
func (c *customWriterOp) OperationModule() string         { return c.mod }
func (c *customWriterOp) OperationArgNames() []string     { return c.argNames }
func (c *customWriterOp) SerializationExpandArgs() []string { return c.expand }

type customComplex struct {
	Real float64
	Imag float64
}

type customComplexSerializer struct {
	Value customComplex
}

func (s customComplexSerializer) Serialize() (string, []string, error) {
	return "complex(" + strings.TrimSuffix(strings.TrimSuffix(
		func() string {
			b, _, _ := (migrations.MigrationWriter{}).Serialize([]any{s.Value.Real, s.Value.Imag})
			return strings.TrimSuffix(strings.TrimPrefix(b, "["), "]")
		}(), ""), "") + ")", nil, nil
}

type nonSerializerModel struct{}

func assertWriterResult(t *testing.T, val any, wantCode string, wantImports ...string) {
	t.Helper()
	gotCode, gotImps, err := (migrations.MigrationWriter{}).Serialize(val)
	if err != nil {
		t.Fatalf("Serialize(%#v) failed: %v", val, err)
	}
	if gotCode != wantCode {
		t.Fatalf("code mismatch:\n  got:  %s\n  want: %s", gotCode, wantCode)
	}
	wantMap := make(map[string]struct{}, len(wantImports))
	for _, imp := range wantImports {
		wantMap[imp] = struct{}{}
	}
	if !reflect.DeepEqual(gotImps, wantMap) {
		t.Fatalf("imports mismatch:\n  got:  %v\n  want: %v", gotImps, wantMap)
	}
}

func TestOperationWriterTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("OperationWriterTests/"+name, fn)
	}

	const mod = "custom_migration_operations.operations"

	run("test_empty_signature", func(t *testing.T) {
		op := &customWriterOp{mod: mod, name: "TestOperation"}
		buff, imps, err := migrations.NewOperationWriter(op, 0).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(imps, map[string]struct{}{"import " + mod: {}}) {
			t.Fatalf("imports=%v", imps)
		}
		want := mod + ".TestOperation(\n),"
		assertStrEq(t, "buff", buff, want)
	})

	run("test_args_signature", func(t *testing.T) {
		op := &customWriterOp{mod: mod, name: "ArgsOperation", args: []any{1, 2}, argNames: []string{"arg1", "arg2"}}
		buff, imps, err := migrations.NewOperationWriter(op, 0).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(imps, map[string]struct{}{"import " + mod: {}}) {
			t.Fatalf("imports=%v", imps)
		}
		want := mod + ".ArgsOperation(\n    arg1=1,\n    arg2=2,\n),"
		assertStrEq(t, "buff", buff, want)
	})

	run("test_kwargs_signature", func(t *testing.T) {
		op := &customWriterOp{mod: mod, name: "KwargsOperation", kwargs: map[string]any{"kwarg1": 1}, argNames: []string{"kwarg1"}}
		buff, _, err := migrations.NewOperationWriter(op, 0).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		want := mod + ".KwargsOperation(\n    kwarg1=1,\n),"
		assertStrEq(t, "buff", buff, want)
	})

	run("test_args_kwargs_signature", func(t *testing.T) {
		op := &customWriterOp{
			mod: mod, name: "ArgsKwargsOperation",
			args: []any{1, 2}, kwargs: map[string]any{"kwarg2": 4},
			argNames: []string{"arg1", "arg2", "kwarg1", "kwarg2"},
		}
		buff, _, err := migrations.NewOperationWriter(op, 0).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		want := mod + ".ArgsKwargsOperation(\n    arg1=1,\n    arg2=2,\n    kwarg2=4,\n),"
		assertStrEq(t, "buff", buff, want)
	})

	run("test_keyword_only_args_signature", func(t *testing.T) {
		op := &customWriterOp{
			mod: mod, name: "ArgsAndKeywordOnlyArgsOperation",
			args: []any{1, 2}, kwargs: map[string]any{"kwarg1": 3, "kwarg2": 4},
			argNames: []string{"arg1", "arg2", "kwarg1", "kwarg2"},
		}
		buff, _, err := migrations.NewOperationWriter(op, 0).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		want := mod + ".ArgsAndKeywordOnlyArgsOperation(\n    arg1=1,\n    arg2=2,\n    kwarg1=3,\n    kwarg2=4,\n),"
		assertStrEq(t, "buff", buff, want)
	})

	run("test_nested_args_signature", func(t *testing.T) {
		op := &customWriterOp{
			mod: mod, name: "ArgsOperation",
			args: []any{
				&customWriterOp{mod: mod, name: "ArgsOperation", args: []any{1, 2}, argNames: []string{"arg1", "arg2"}},
				&customWriterOp{mod: mod, name: "KwargsOperation", kwargs: map[string]any{"kwarg1": 3, "kwarg2": 4}, argNames: []string{"kwarg1", "kwarg2"}},
			},
			argNames: []string{"arg1", "arg2"},
		}
		buff, _, err := migrations.NewOperationWriter(op, 0).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		want := mod + ".ArgsOperation(\n" +
			"    arg1=" + mod + ".ArgsOperation(\n" +
			"        arg1=1,\n" +
			"        arg2=2,\n" +
			"    ),\n" +
			"    arg2=" + mod + ".KwargsOperation(\n" +
			"        kwarg1=3,\n" +
			"        kwarg2=4,\n" +
			"    ),\n" +
			"),"
		assertStrEq(t, "buff", buff, want)
	})

	run("test_multiline_args_signature", func(t *testing.T) {
		op := &customWriterOp{mod: mod, name: "ArgsOperation", args: []any{"test\n    arg1", "test\narg2"}, argNames: []string{"arg1", "arg2"}}
		buff, _, err := migrations.NewOperationWriter(op, 0).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		want := mod + ".ArgsOperation(\n    arg1='test\\n    arg1',\n    arg2='test\\narg2',\n),"
		assertStrEq(t, "buff", buff, want)
	})

	run("test_expand_args_signature", func(t *testing.T) {
		op := &customWriterOp{
			mod: mod, name: "ExpandArgsOperation",
			args: []any{[]any{1, 2}}, argNames: []string{"arg"}, expand: []string{"arg"},
		}
		buff, _, err := migrations.NewOperationWriter(op, 0).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		want := mod + ".ExpandArgsOperation(\n    arg=[\n        1,\n        2,\n    ],\n),"
		assertStrEq(t, "buff", buff, want)
	})

	run("test_nested_operation_expand_args_signature", func(t *testing.T) {
		op := &customWriterOp{
			mod: mod, name: "ExpandArgsOperation",
			kwargs: map[string]any{
				"arg": []any{
					&customWriterOp{mod: mod, name: "KwargsOperation", kwargs: map[string]any{"kwarg1": 1, "kwarg2": 2}, argNames: []string{"kwarg1", "kwarg2"}},
				},
			},
			argNames: []string{"arg"},
			expand:   []string{"arg"},
		}
		buff, _, err := migrations.NewOperationWriter(op, 0).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		want := mod + ".ExpandArgsOperation(\n    arg=[\n        " + mod + ".KwargsOperation(\n            kwarg1=1,\n            kwarg2=2,\n        ),\n    ],\n),"
		assertStrEq(t, "buff", buff, want)
	})
}

func TestWriterTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("WriterTests/"+name, fn)
	}

	run("test_serialize_numbers", func(t *testing.T) {
		assertWriterResult(t, 1, "1")
		assertWriterResult(t, 1.2, "1.2")
		assertWriterResult(t, math.Inf(1), `float("inf")`)
		assertWriterResult(t, math.Inf(-1), `float("-inf")`)
		assertWriterResult(t, math.NaN(), `float("nan")`)
		assertWriterResult(t, migrations.DecimalValue{Value: "1.3"}, "Decimal('1.3')", "from decimal import Decimal")
		assertWriterResult(t,
			migrations.CustomDeconstructible{Path: "migrations.test_writer.Money", Args: []any{"1.3"}},
			"migrations.test_writer.Money('1.3')", "import migrations.test_writer",
		)
	})

	run("test_serialize_constants", func(t *testing.T) {
		assertWriterResult(t, nil, "None")
		assertWriterResult(t, true, "True")
		assertWriterResult(t, false, "False")
	})

	run("test_serialize_strings", func(t *testing.T) {
		assertWriterResult(t, []byte("foobar"), "b'foobar'")
		assertWriterResult(t, "föobár", "'föobár'")
		assertWriterResult(t, "foobar", "'foobar'")
	})

	run("test_serialize_multiline_strings", func(t *testing.T) {
		assertWriterResult(t, []byte("foo\nbar"), `b'foo\nbar'`)
		assertWriterResult(t, "foo\nbar", `'foo\nbar'`)
	})

	run("test_serialize_collections", func(t *testing.T) {
		assertWriterResult(t, map[int]int{1: 2}, "{1: 2}")
		assertWriterResult(t, []any{"a", 2, true, nil}, "['a', 2, True, None]")
		assertWriterResult(t, migrations.SetValue{2, 3, "eighty"}, "{'eighty', 2, 3}")
		assertWriterResult(t, map[string]any{"lalalala": []string{"yeah", "no", "maybe"}}, "{'lalalala': ['yeah', 'no', 'maybe']}")
	})

	run("test_serialize_builtin_types", func(t *testing.T) {
		builtins := []any{
			migrations.BuiltinRef{Code: "list"},
			migrations.BuiltinRef{Code: "tuple"},
			migrations.BuiltinRef{Code: "dict"},
			migrations.BuiltinRef{Code: "set"},
			migrations.BuiltinRef{Code: "frozenset"},
		}
		assertWriterResult(t, builtins, "[list, tuple, dict, set, frozenset]")
	})

	run("test_serialize_lazy_objects", func(t *testing.T) {
		lazy := migrations.LazyValue{Resolve: func() any { return migrations.RegexObject{Pattern: `^foo$`} }}
		assertWriterResult(t, lazy, `re.compile('^foo$')`, "import re")
	})

	run("test_serialize_enums", func(t *testing.T) {
		assertWriterResult(t,
			migrations.EnumValue{Module: "migrations.test_writer", Qualname: "TextEnum", MemberName: "A"},
			"migrations.test_writer.TextEnum['A']", "import migrations.test_writer",
		)
		assertWriterResult(t,
			migrations.EnumValue{Module: "migrations.test_writer", Qualname: "WriterTests.NestedEnum", MemberName: "A"},
			"migrations.test_writer.WriterTests.NestedEnum['A']", "import migrations.test_writer",
		)
		fld := migrations.CustomDeconstructible{
			Path: "django.db.models.CharField",
			Kwargs: map[string]any{
				"choices": []migrations.TupleValue{
					{"a-value", migrations.EnumValue{Module: "migrations.test_writer", Qualname: "TextEnum", MemberName: "A"}},
					{"value-b", migrations.EnumValue{Module: "migrations.test_writer", Qualname: "TextEnum", MemberName: "B"}},
				},
				"default": migrations.EnumValue{Module: "migrations.test_writer", Qualname: "TextEnum", MemberName: "B"},
			},
		}
		assertWriterResult(t, fld,
			"models.CharField(choices=[('a-value', migrations.test_writer.TextEnum['A']), ('value-b', migrations.test_writer.TextEnum['B'])], default=migrations.test_writer.TextEnum['B'])",
			"from django.db import models", "import migrations.test_writer",
		)
	})

	run("test_serialize_enum_flags", func(t *testing.T) {
		assertWriterResult(t,
			migrations.EnumFlagsValue{Module: "migrations.test_writer", Qualname: "IntFlagEnum", Members: []string{"A", "B"}},
			"migrations.test_writer.IntFlagEnum['A'] | migrations.test_writer.IntFlagEnum['B']",
			"import migrations.test_writer",
		)
	})

	run("test_serialize_choices", func(t *testing.T) {
		fld := migrations.FieldState{
			Type:       "CharField",
			Choices:    []orm.Choice{{Value: "A", Label: "A value"}, {Value: "B", Label: "B value"}},
			HasDefault: true,
			Default:    "B",
		}
		assertWriterResult(t, fld,
			"models.CharField(choices=[('A', 'A value'), ('B', 'B value')], default='B')",
			"from django.db import models",
		)
	})

	run("test_serialize_dictionary_choices", func(t *testing.T) {
		fld := migrations.CustomDeconstructible{
			Path: "django.db.models.IntegerField",
			Kwargs: map[string]any{
				"choices": []migrations.TupleValue{
					{"Group", []migrations.TupleValue{{2, "2"}, {1, "1"}}},
				},
			},
		}
		assertWriterResult(t, fld,
			"models.IntegerField(choices=[('Group', [(2, '2'), (1, '1')])])",
			"from django.db import models",
		)
	})

	run("test_serialize_callable_choices", func(t *testing.T) {
		fld := migrations.CustomDeconstructible{
			Path:   "django.db.models.IntegerField",
			Kwargs: map[string]any{"choices": migrations.FunctionRef{Module: "migrations.test_writer", Qualname: "get_choices"}},
		}
		assertWriterResult(t, fld,
			"models.IntegerField(choices=migrations.test_writer.get_choices)",
			"from django.db import models", "import migrations.test_writer",
		)
	})

	run("test_serialize_nested_class", func(t *testing.T) {
		assertWriterResult(t,
			migrations.BuiltinRef{Code: "migrations.test_writer.WriterTests.NestedEnum", Imports: []string{"import migrations.test_writer"}},
			"migrations.test_writer.WriterTests.NestedEnum", "import migrations.test_writer",
		)
	})

	run("test_serialize_nested_class_method", func(t *testing.T) {
		assertWriterResult(t,
			migrations.FunctionRef{Module: "migrations.test_writer", Qualname: "WriterTests.NestedChoices.method"},
			"migrations.test_writer.WriterTests.NestedChoices.method", "import migrations.test_writer",
		)
	})

	run("test_serialize_uuid", func(t *testing.T) {
		ua := uuid.MustParse("5c859437-d061-4847-b3f7-e6b78852f8c8")
		ub := uuid.MustParse("c7853ec1-2ea3-4359-b02d-b54e8f1bcee2")
		assertWriterResult(t, ua, "uuid.UUID('5c859437-d061-4847-b3f7-e6b78852f8c8')", "import uuid")
		assertWriterResult(t, ub, "uuid.UUID('c7853ec1-2ea3-4359-b02d-b54e8f1bcee2')", "import uuid")
		fld := migrations.FieldState{
			Type:       "UUIDField",
			Choices:    []orm.Choice{{Value: ua, Label: "UUID A"}, {Value: ub, Label: "UUID B"}},
			HasDefault: true,
			Default:    ua,
		}
		assertWriterResult(t, fld,
			"models.UUIDField(choices=[(uuid.UUID('5c859437-d061-4847-b3f7-e6b78852f8c8'), 'UUID A'), (uuid.UUID('c7853ec1-2ea3-4359-b02d-b54e8f1bcee2'), 'UUID B')], default=uuid.UUID('5c859437-d061-4847-b3f7-e6b78852f8c8'))",
			"from django.db import models", "import uuid",
		)
	})

	run("test_serialize_pathlib", func(t *testing.T) {
		assertWriterResult(t, migrations.PurePathValue{Class: "PurePosixPath", Path: ""}, "pathlib.PurePosixPath()", "import pathlib")
		assertWriterResult(t, migrations.PurePathValue{Class: "PurePosixPath", Path: "/path/file.txt"}, "pathlib.PurePosixPath('/path/file.txt')", "import pathlib")
		assertWriterResult(t, migrations.PurePathValue{Class: "PureWindowsPath", Path: `A:\File.txt`}, "pathlib.PureWindowsPath('A:/File.txt')", "import pathlib")
	})

	run("test_serialize_path_like", func(t *testing.T) {
		assertWriterResult(t, "/tmp/test", "'/tmp/test'")
	})

	run("test_serialize_functions", func(t *testing.T) {
		_, _, err := (migrations.MigrationWriter{}).Serialize(migrations.FunctionRef{IsLambda: true})
		if err == nil || !strings.Contains(err.Error(), "Cannot serialize function: lambda") {
			t.Fatalf("expected lambda error, got %v", err)
		}
		assertWriterResult(t, migrations.BuiltinRef{Code: "models.SET_NULL", Imports: []string{"from django.db import models"}},
			"models.SET_NULL", "from django.db import models")
		assertWriterResult(t, migrations.CustomDeconstructible{Path: "django.db.models.SET", Args: []any{42}},
			"models.SET(42)", "from django.db import models")
	})

	run("test_serialize_decorated_functions", func(t *testing.T) {
		assertWriterResult(t,
			migrations.FunctionRef{Module: "migrations.test_writer", Qualname: "function_with_decorator"},
			"migrations.test_writer.function_with_decorator", "import migrations.test_writer",
		)
	})

	run("test_serialize_datetime", func(t *testing.T) {
		assertWriterResult(t, time.Date(2014, 1, 1, 1, 1, 0, 0, time.Local),
			"datetime.datetime(2014, 1, 1, 1, 1)", "import datetime")
		assertWriterResult(t, time.Date(2012, 1, 1, 1, 1, 0, 0, time.UTC),
			"datetime.datetime(2012, 1, 1, 1, 1, tzinfo=datetime.timezone.utc)", "import datetime")
		paris := time.FixedZone("Europe/Paris", 3600)
		assertWriterResult(t, time.Date(2012, 1, 1, 2, 1, 0, 0, paris),
			"datetime.datetime(2012, 1, 1, 1, 1, tzinfo=datetime.timezone.utc)", "import datetime")
	})

	run("test_serialize_fields", func(t *testing.T) {
		assertWriterResult(t, migrations.FieldState{Type: "CharField", MaxLength: 255},
			"models.CharField(max_length=255)", "from django.db import models")
		assertWriterResult(t, migrations.FieldState{Type: "TextField", Null: true, Blank: true},
			"models.TextField(blank=True, null=True)", "from django.db import models")
	})

	run("test_serialize_settings", func(t *testing.T) {
		assertWriterResult(t, migrations.SettingsReference{Value: "someapp.model", SettingName: "AUTH_USER_MODEL"},
			"settings.AUTH_USER_MODEL", "from django.conf import settings")
	})

	run("test_serialize_iterators", func(t *testing.T) {
		seq := migrations.TupleValue{migrations.TupleValue{0, 0}, migrations.TupleValue{1, 1}, migrations.TupleValue{2, 4}}
		assertWriterResult(t, seq, "((0, 0), (1, 1), (2, 4))")
	})

	run("test_serialize_compiled_regex", func(t *testing.T) {
		assertWriterResult(t, migrations.RegexObject{Pattern: `^\w+$`}, `re.compile('^\\w+$')`, "import re")
	})

	run("test_serialize_class_based_validators", func(t *testing.T) {
		assertWriterResult(t,
			migrations.CustomDeconstructible{Path: "django.core.validators.RegexValidator", Kwargs: map[string]any{"message": "hello"}},
			"django.core.validators.RegexValidator(message='hello')", "import django.core.validators",
		)
		assertWriterResult(t,
			migrations.CustomDeconstructible{Path: "django.core.validators.RegexValidator", Kwargs: map[string]any{"regex": migrations.RegexObject{Pattern: `^\w+$`}}},
			`django.core.validators.RegexValidator(regex=re.compile('^\\w+$'))`, "import django.core.validators", "import re",
		)
		assertWriterResult(t,
			migrations.CustomDeconstructible{Path: "django.core.validators.RegexValidator", Args: []any{"^[0-9]+$"}, Kwargs: map[string]any{
				"flags": migrations.EnumValue{Module: "re", Qualname: "RegexFlag", MemberName: "DOTALL"},
			}},
			"django.core.validators.RegexValidator('^[0-9]+$', flags=re.RegexFlag['DOTALL'])",
			"import django.core.validators", "import re",
		)
		assertWriterResult(t,
			migrations.CustomDeconstructible{Path: "django.core.validators.RegexValidator", Args: []any{"^[-a-zA-Z0-9_]+$", "Invalid", "invalid"}},
			"django.core.validators.RegexValidator('^[-a-zA-Z0-9_]+$', 'Invalid', 'invalid')",
			"import django.core.validators",
		)
		assertWriterResult(t,
			migrations.CustomDeconstructible{Path: "django.core.validators.EmailValidator", Kwargs: map[string]any{"message": "hello"}},
			"django.core.validators.EmailValidator(message='hello')", "import django.core.validators",
		)
		assertWriterResult(t,
			migrations.CustomDeconstructible{Path: "migrations.test_writer.EmailValidator", Kwargs: map[string]any{"message": "hello"}},
			"migrations.test_writer.EmailValidator(message='hello')", "import migrations.test_writer",
		)
		_, _, err := (migrations.MigrationWriter{}).Serialize(migrations.CustomDeconstructible{ImportErr: "No module named 'custom'"})
		if err == nil || !strings.Contains(err.Error(), "No module named 'custom'") {
			t.Fatalf("expected custom ImportError, got %v", err)
		}
		_, _, err = (migrations.MigrationWriter{}).Serialize(migrations.CustomDeconstructible{ObjectErr: "Could not find object EmailValidator2 in django.core.validators."})
		if err == nil || !strings.Contains(err.Error(), "Could not find object EmailValidator2 in django.core.validators.") {
			t.Fatalf("expected object error, got %v", err)
		}
	})

	run("test_serialize_complex_func_index", func(t *testing.T) {
		idx := migrations.IndexState{
			Name: "complex_func_index",
			Expressions: []string{
				"models.Func('rating', function='ABS')",
				"models.Case(models.When(name='special', then=models.Value('X')), default=models.Value('other'))",
				"models.ExpressionWrapper(models.F('pages'), output_field=models.IntegerField())",
				"models.OrderBy(models.OrderBy(models.F('name'), descending=True))",
			},
		}
		assertWriterResult(t, idx,
			"models.Index(models.Func('rating', function='ABS'), models.Case(models.When(name='special', then=models.Value('X')), default=models.Value('other')), models.ExpressionWrapper(models.F('pages'), output_field=models.IntegerField()), models.OrderBy(models.OrderBy(models.F('name'), descending=True)), name='complex_func_index')",
			"from django.db import models",
		)
	})

	run("test_serialize_empty_nonempty_tuple", func(t *testing.T) {
		assertWriterResult(t, migrations.TupleValue{}, "()")
		assertWriterResult(t, migrations.TupleValue{"a"}, "('a',)")
		assertWriterResult(t, migrations.TupleValue{"a", "b", "c"}, "('a', 'b', 'c')")
	})

	run("test_serialize_range", func(t *testing.T) {
		assertWriterResult(t, migrations.RangeValue{Start: 1, Stop: 5}, "range(1, 5)")
	})

	run("test_serialize_builtins", func(t *testing.T) {
		assertWriterResult(t, migrations.BuiltinRef{Code: "range"}, "range")
	})

	run("test_serialize_unbound_method_reference", func(t *testing.T) {
		fld := migrations.FieldState{
			Type:     "FileField",
			UploadTo: migrations.FunctionRef{Module: "migrations.test_writer", Qualname: "TestModel1.upload_to"},
		}
		assertWriterResult(t, fld,
			"models.FileField(upload_to=migrations.test_writer.TestModel1.upload_to)",
			"from django.db import models", "import migrations.test_writer",
		)
	})

	run("test_serialize_local_function_reference", func(t *testing.T) {
		fld := migrations.FieldState{
			Type:     "FileField",
			UploadTo: migrations.FunctionRef{Module: "migrations.test_writer", Qualname: "TestModel2.<locals>.upload_to", IsLocal: true, FuncName: "upload_to"},
		}
		_, _, err := (migrations.MigrationWriter{}).Serialize(fld)
		if err == nil || !strings.Contains(err.Error(), "Could not find function upload_to in migrations.test_writer") {
			t.Fatalf("expected local function error, got %v", err)
		}
	})

	run("test_serialize_managers", func(t *testing.T) {
		assertWriterResult(t, migrations.ModelManagerValue{AsManager: true, QSPath: "migrations.models.FoodQuerySet"},
			"migrations.models.FoodQuerySet.as_manager()", "import migrations.models")
		assertWriterResult(t, migrations.ModelManagerValue{ManagerPath: "migrations.models.FoodManager", Args: []any{"a", "b"}},
			"migrations.models.FoodManager('a', 'b')", "import migrations.models")
		assertWriterResult(t, migrations.ModelManagerValue{ManagerPath: "migrations.models.FoodManager", Args: []any{"x", "y"}, Kwargs: map[string]any{"c": 3, "d": 4}},
			"migrations.models.FoodManager('x', 'y', c=3, d=4)", "import migrations.models")
	})

	run("test_serialize_frozensets", func(t *testing.T) {
		assertWriterResult(t, migrations.FrozensetValue{}, "frozenset([])")
		assertWriterResult(t, migrations.FrozensetValue{"c", "b", "a"}, "frozenset(['a', 'b', 'c'])")
	})

	run("test_serialize_set", func(t *testing.T) {
		assertWriterResult(t, migrations.SetValue{}, "set()")
		assertWriterResult(t, migrations.SetValue{"a"}, "{'a'}")
		assertWriterResult(t, migrations.SetValue{"c", "b", "a"}, "{'a', 'b', 'c'}")
	})

	run("test_serialize_timedelta", func(t *testing.T) {
		assertWriterResult(t, 0*time.Second, "datetime.timedelta(0)", "import datetime")
		assertWriterResult(t, 42*time.Minute, "datetime.timedelta(seconds=2520)", "import datetime")
	})

	run("test_serialize_functools_partial", func(t *testing.T) {
		pf := migrations.NewPartialFunc("datetime.timedelta", []any{1}, map[string]any{"seconds": 2})
		assertWriterResult(t, pf,
			"functools.partial(datetime.timedelta, *(1,), **{'seconds': 2})",
			"import datetime", "import functools",
		)
	})

	run("test_serialize_functools_partialmethod", func(t *testing.T) {
		pm := migrations.PartialMethodFunc{
			Func:   migrations.FunctionRef{Module: "datetime", Qualname: "timedelta"},
			Args:   []any{1},
			Kwargs: map[string]any{"seconds": 2},
		}
		assertWriterResult(t, pm,
			"functools.partialmethod(datetime.timedelta, *(1,), **{'seconds': 2})",
			"import datetime", "import functools",
		)
	})

	run("test_serialize_type_none", func(t *testing.T) {
		assertWriterResult(t, migrations.BuiltinRef{Code: "types.NoneType", Imports: []string{"import types"}},
			"types.NoneType", "import types")
	})

	run("test_serialize_type_model", func(t *testing.T) {
		assertWriterResult(t, migrations.BuiltinRef{Code: "models.Model", Imports: []string{"from django.db import models"}},
			"models.Model", "from django.db import models")
	})

	run("test_simple_migration", func(t *testing.T) {
		dtNow := migrations.FunctionRef{Module: "datetime", Qualname: "datetime.now"}
		fields := []migrations.FieldState{
			{Name: "charfield", Type: "DateTimeField", HasDefault: true, Default: dtNow},
			{Name: "datetimefield", Type: "DateTimeField", HasDefault: true, Default: dtNow},
		}
		m := migrations.NewMigration("testapp", "0001_initial",
			&migrations.CreateModel{Name: "MyModel", Fields: fields, Options: migrations.ModelOptions{VerboseName: "My model", VerboseNamePlural: "My models"}, Bases: []string{"models.Model"}},
			&migrations.CreateModel{Name: "MyModel2", Fields: fields, Bases: []string{"models.Model"}},
			&migrations.DeleteModel{Name: "MyModel"},
			&migrations.AddField{ModelName: "OtherModel", Name: "datetimefield", Field: fields[1]},
		)
		m.Dependencies = []migrations.MigrationKey{{App: "testapp", Name: "some_other_one"}}
		out, err := migrations.NewMigrationWriter(m, true).AsString()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "class Migration(migrations.Migration):") {
			t.Fatalf("unexpected migration output:\n%s", out)
		}
	})

	run("test_migration_path", func(t *testing.T) {
		baseDir := t.TempDir()
		for _, app := range []string{"normal", "with_package_model", "without_init_file"} {
			m := migrations.NewMigration(app, "0001_initial")
			w := migrations.NewMigrationWriter(m, true)
			w.AppBaseDirs = map[string]string{app: filepath.Join(baseDir, app)}
			p, err := w.Path()
			if err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(baseDir, app, "migrations", "0001_initial.py")
			assertStrEq(t, "path", p, want)
		}
	})

	run("test_migration_path_distributed_namespace", func(t *testing.T) {
		m := migrations.NewMigration("namespace_app", "0001_initial")
		w := migrations.NewMigrationWriter(m, true)
		w.MigrationModules = map[string]migrations.MigrationModuleSpec{
			"namespace_app": {Module: "namespace_app.migrations"},
		}
		_, err := w.Path()
		want := "Could not locate an appropriate location to create migrations package namespace_app.migrations. Make sure the toplevel package exists and can be imported."
		if err == nil || err.Error() != want {
			t.Fatalf("expected error %q, got %v", want, err)
		}
	})

	run("test_custom_operation", func(t *testing.T) {
		m := migrations.NewMigration("app", "0001_initial",
			&customWriterOp{mod: "custom_migration_operations.operations", name: "TestOperation"},
			&customWriterOp{mod: "custom_migration_operations.more_operations", name: "TestOperation"},
			&migrations.CreateModel{Name: "MyModel"},
		)
		out, err := migrations.NewMigrationWriter(m, true).AsString()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "import custom_migration_operations.operations") || !strings.Contains(out, "import custom_migration_operations.more_operations") {
			t.Fatalf("missing custom imports in:\n%s", out)
		}
	})

	run("test_sorted_dependencies", func(t *testing.T) {
		m := migrations.NewMigration("app", "0001_initial", &migrations.AddField{ModelName: "mymodel", Name: "myfield", Field: migrations.FieldState{Type: "IntegerField"}})
		m.Dependencies = []migrations.MigrationKey{
			{App: "testapp10", Name: "0005_fifth"},
			{App: "testapp02", Name: "0005_third"},
			{App: "testapp02", Name: "0004_sixth"},
			{App: "testapp01", Name: "0001_initial"},
		}
		out, err := migrations.NewMigrationWriter(m, false).AsString()
		if err != nil {
			t.Fatal(err)
		}
		want := "    dependencies = [\n        ('testapp01', '0001_initial'),\n        ('testapp02', '0004_sixth'),\n        ('testapp02', '0005_third'),\n        ('testapp10', '0005_fifth'),\n    ]"
		if !strings.Contains(out, want) {
			t.Fatalf("expected sorted dependencies:\n%s\ngot:\n%s", want, out)
		}
	})

	run("test_sorted_imports", func(t *testing.T) {
		m := migrations.NewMigration("app", "0001_initial",
			&migrations.AddField{ModelName: "mymodel", Name: "myfield", Field: migrations.FieldState{
				Type: "DateTimeField", HasDefault: true, Default: time.Date(2012, 1, 1, 1, 1, 0, 0, time.UTC),
			}},
			&migrations.AddField{ModelName: "mymodel", Name: "myfield2", Field: migrations.FieldState{
				Type: "FloatField", HasDefault: true, Default: migrations.FunctionRef{Module: "time", Qualname: "time"},
			}},
		)
		out, err := migrations.NewMigrationWriter(m, true).AsString()
		if err != nil {
			t.Fatal(err)
		}
		want := "import datetime\nimport time\nfrom django.db import migrations, models\n"
		if !strings.Contains(out, want) {
			t.Fatalf("expected sorted imports %q in:\n%s", want, out)
		}
	})

	run("test_migration_file_header_comments", func(t *testing.T) {
		m := migrations.NewMigration("app", "0001_initial")
		dt := time.Date(2015, 7, 31, 4, 40, 0, 0, time.UTC)
		for _, includeHeader := range []bool{true, false} {
			w := migrations.NewMigrationWriter(m, includeHeader)
			w.NowFn = func() time.Time { return dt }
			w.DjangoVersion = "5.2"
			out, err := w.AsString()
			if err != nil {
				t.Fatal(err)
			}
			prefix := "# Generated by Django 5.2 on 2015-07-31 04:40\n\n"
			if includeHeader && !strings.HasPrefix(out, prefix) {
				t.Fatalf("expected header %q in:\n%s", prefix, out)
			}
			if !includeHeader && (strings.HasPrefix(out, "#") || strings.HasPrefix(out, "\n") || strings.HasPrefix(out, " ")) {
				t.Fatalf("expected no header comment/leading blank line in:\n%s", out)
			}
		}
	})

	run("test_models_import_omitted", func(t *testing.T) {
		m := migrations.NewMigration("app", "0001_initial", &migrations.AlterModelOptions{
			Name: "model", Options: map[string]any{"verbose_name": "model", "verbose_name_plural": "models"},
		})
		out, err := migrations.NewMigrationWriter(m, true).AsString()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "from django.db import migrations\n") {
			t.Fatalf("expected models omitted in:\n%s", out)
		}
	})

	run("test_deconstruct_class_arguments", func(t *testing.T) {
		fld := migrations.FieldState{
			Type:       "CharField",
			HasDefault: true,
			Default:    migrations.BuiltinRef{Code: "migrations.test_writer.DeconstructibleInstances", Imports: []string{"import migrations.test_writer"}},
		}
		assertWriterResult(t, fld,
			"models.CharField(default=migrations.test_writer.DeconstructibleInstances)",
			"from django.db import models", "import migrations.test_writer",
		)
	})

	run("test_register_serializer", func(t *testing.T) {
		typ := reflect.TypeOf(customComplex{})
		_ = migrations.RegisterSerializerChecked(typ, reflect.TypeOf(customComplexSerializer{}))
		assertWriterResult(t, customComplex{Real: 1, Imag: 2}, "complex(1, 2)")
		migrations.UnregisterSerializer(typ)
		_, _, err := (migrations.MigrationWriter{}).Serialize(customComplex{Real: 1, Imag: 2})
		if err == nil || !strings.Contains(err.Error(), "Cannot serialize") {
			t.Fatalf("expected Cannot serialize error, got %v", err)
		}
	})

	run("test_register_non_serializer", func(t *testing.T) {
		err := migrations.RegisterSerializerChecked(reflect.TypeOf(customComplex{}), reflect.TypeOf(nonSerializerModel{}))
		want := "'nonSerializerModel' must inherit from 'BaseSerializer'."
		if err == nil || err.Error() != want {
			t.Fatalf("expected %q, got %v", want, err)
		}
	})

	run("test_composite_pk_import", func(t *testing.T) {
		m := migrations.NewMigration("app", "0001_initial", &migrations.AddField{
			ModelName: "foo",
			Name:      "bar",
			Field:     migrations.FieldState{Type: "CompositePrimaryKey", CompositeFields: []string{"foo_id", "bar_id"}},
		})
		out, err := migrations.NewMigrationWriter(m, true).AsString()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(out, "import") != 1 || !strings.Contains(out, "from django.db import migrations, models") {
			t.Fatalf("unexpected import lines:\n%s", out)
		}
	})
}
