package field_deconstruction

import (
	"reflect"
	"testing"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

func assertDeconstruct(t *testing.T, f orm.Field, wantPath string, wantKwargs map[string]any, opts ...orm.DeconstructOption) (string, map[string]any) {
	t.Helper()
	name, path, args, kwargs := orm.DeconstructField(f, opts...)
	if path != wantPath {
		t.Fatalf("path = %q, want %q", path, wantPath)
	}
	if len(args) != 0 {
		t.Fatalf("args = %v, want empty", args)
	}
	if wantKwargs != nil && !reflect.DeepEqual(kwargs, wantKwargs) {
		t.Fatalf("kwargs = %#v, want %#v", kwargs, wantKwargs)
	}
	return name, kwargs
}

// TestFieldDeconstruction ports Django's field_deconstruction.tests suite (38 tests).
func TestFieldDeconstruction(t *testing.T) {
	t.Run("FieldDeconstructionTests/test_name", func(t *testing.T) {
		cf := orm.NewCharField("", orm.WithMaxLength(65))
		name, _, _, _ := orm.DeconstructField(cf)
		if name != "" {
			t.Fatalf("initial name = %q, want empty", name)
		}
		cf.SetAttributesFromName("is_awesome_test")
		name, _, _, _ = orm.DeconstructField(cf)
		if name != "is_awesome_test" {
			t.Fatalf("name = %q, want is_awesome_test", name)
		}

		fk := orm.NewForeignKey("", "some_fake.ModelName", orm.WithOnDelete(types.CASCADE))
		name, _, _, _ = orm.DeconstructField(fk)
		if name != "" {
			t.Fatalf("initial fk name = %q, want empty", name)
		}
		fk.SetAttributesFromName("author")
		name, _, _, _ = orm.DeconstructField(fk)
		if name != "author" {
			t.Fatalf("fk name = %q, want author", name)
		}
	})

	t.Run("FieldDeconstructionTests/test_db_tablespace", func(t *testing.T) {
		f := orm.NewCharField("")
		_, _, args, kwargs := orm.DeconstructField(f)
		if len(args) != 0 || len(kwargs) != 0 {
			t.Fatalf("got args=%v kwargs=%v, want empty", args, kwargs)
		}

		f = orm.NewCharField("", orm.WithDBTablespace("foo"))
		_, _, args, kwargs = orm.DeconstructField(f)
		if len(args) != 0 || !reflect.DeepEqual(kwargs, map[string]any{"db_tablespace": "foo"}) {
			t.Fatalf("got args=%v kwargs=%v, want db_tablespace=foo", args, kwargs)
		}
	})

	t.Run("FieldDeconstructionTests/test_auto_field", func(t *testing.T) {
		f := orm.NewAutoField("", orm.WithPrimaryKey())
		f.SetAttributesFromName("id")
		assertDeconstruct(t, f, "django.db.models.AutoField", map[string]any{"primary_key": true})
	})

	t.Run("FieldDeconstructionTests/test_big_integer_field", func(t *testing.T) {
		f := orm.NewBigIntegerField("")
		assertDeconstruct(t, f, "django.db.models.BigIntegerField", map[string]any{})
	})

	t.Run("FieldDeconstructionTests/test_boolean_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewBooleanField(""), "django.db.models.BooleanField", map[string]any{})
		assertDeconstruct(t, orm.NewBooleanField("", orm.WithDefault(true)), "django.db.models.BooleanField", map[string]any{"default": true})
	})

	t.Run("FieldDeconstructionTests/test_char_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewCharField("", orm.WithMaxLength(65)), "django.db.models.CharField", map[string]any{"max_length": 65})
		assertDeconstruct(t, orm.NewCharField("", orm.WithMaxLength(65), orm.WithNull(), orm.WithBlank()), "django.db.models.CharField", map[string]any{"max_length": 65, "null": true, "blank": true})
	})

	t.Run("FieldDeconstructionTests/test_char_field_choices", func(t *testing.T) {
		choices := []orm.Choice{{Value: "A", Label: "One"}, {Value: "B", Label: "Two"}}
		f := orm.NewCharField("", orm.WithMaxLength(1), orm.WithChoices(choices...))
		assertDeconstruct(t, f, "django.db.models.CharField", map[string]any{"choices": choices, "max_length": 1})
	})

	t.Run("FieldDeconstructionTests/test_choices_iterator", func(t *testing.T) {
		genChoices := []orm.Choice{{Value: 0, Label: "0"}, {Value: 1, Label: "1"}, {Value: 2, Label: "2"}}
		f := orm.NewIntegerField("", orm.WithChoices(genChoices...))
		assertDeconstruct(t, f, "django.db.models.IntegerField", map[string]any{"choices": genChoices})
	})

	t.Run("FieldDeconstructionTests/test_choices_iterable", func(t *testing.T) {
		norm, err := orm.NormalizeChoices("012345")
		if err != nil {
			t.Fatal(err)
		}
		f := orm.NewIntegerField("", orm.WithChoices(norm...))
		assertDeconstruct(t, f, "django.db.models.IntegerField", map[string]any{"choices": norm})
	})

	t.Run("FieldDeconstructionTests/test_choices_callable", func(t *testing.T) {
		getChoices := func() []orm.Choice {
			return []orm.Choice{{Value: 0, Label: "0"}, {Value: 1, Label: "1"}, {Value: 2, Label: "2"}}
		}
		f := orm.NewIntegerField("", orm.WithChoicesFunc(getChoices))
		_, kwargs := assertDeconstruct(t, f, "django.db.models.IntegerField", nil)
		fn, ok := kwargs["choices"].(func() []orm.Choice)
		if !ok || !reflect.DeepEqual(fn(), getChoices()) {
			t.Fatalf("expected callable choices, got %#v", kwargs["choices"])
		}
	})

	t.Run("FieldDeconstructionTests/test_csi_field", func(t *testing.T) {
		f := orm.NewCommaSeparatedIntegerField("", orm.WithMaxLength(100))
		assertDeconstruct(t, f, "django.db.models.CommaSeparatedIntegerField", map[string]any{"max_length": 100})
	})

	t.Run("FieldDeconstructionTests/test_date_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewDateField(""), "django.db.models.DateField", map[string]any{})
		assertDeconstruct(t, orm.NewDateField("", orm.WithAutoNow()), "django.db.models.DateField", map[string]any{"auto_now": true})
	})

	t.Run("FieldDeconstructionTests/test_datetime_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewDateTimeField(""), "django.db.models.DateTimeField", map[string]any{})
		assertDeconstruct(t, orm.NewDateTimeField("", orm.WithAutoNowAdd()), "django.db.models.DateTimeField", map[string]any{"auto_now_add": true})
		assertDeconstruct(t, orm.NewDateTimeField("", orm.WithAutoNow(), orm.WithAutoNowAdd()), "django.db.models.DateTimeField", map[string]any{"auto_now_add": true, "auto_now": true})
	})

	t.Run("FieldDeconstructionTests/test_decimal_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewDecimalField("", 5, 2), "django.db.models.DecimalField", map[string]any{"max_digits": 5, "decimal_places": 2})
	})

	t.Run("FieldDeconstructionTests/test_decimal_field_0_decimal_places", func(t *testing.T) {
		assertDeconstruct(t, orm.NewDecimalField("", 5, 0), "django.db.models.DecimalField", map[string]any{"max_digits": 5, "decimal_places": 0})
	})

	t.Run("FieldDeconstructionTests/test_email_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewEmailField(""), "django.db.models.EmailField", map[string]any{"max_length": 254})
		assertDeconstruct(t, orm.NewEmailField("", orm.WithMaxLength(255)), "django.db.models.EmailField", map[string]any{"max_length": 255})
	})

	t.Run("FieldDeconstructionTests/test_file_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewFileField("", orm.WithUploadTo("foo/bar")), "django.db.models.FileField", map[string]any{"upload_to": "foo/bar"})
		assertDeconstruct(t, orm.NewFileField("", orm.WithUploadTo("foo/bar"), orm.WithMaxLength(200)), "django.db.models.FileField", map[string]any{"upload_to": "foo/bar", "max_length": 200})
	})

	t.Run("FieldDeconstructionTests/test_file_path_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewFilePathField("", orm.WithFileMatch(`.*\.txt$`)), "django.db.models.FilePathField", map[string]any{"match": `.*\.txt$`})
		assertDeconstruct(t, orm.NewFilePathField("", orm.WithRecursive(true), orm.WithAllowFolders(true), orm.WithMaxLength(123)), "django.db.models.FilePathField", map[string]any{"recursive": true, "allow_folders": true, "max_length": 123})
	})

	t.Run("FieldDeconstructionTests/test_float_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewFloatField(""), "django.db.models.FloatField", map[string]any{})
	})

	t.Run("FieldDeconstructionTests/test_foreign_key", func(t *testing.T) {
		permMeta := &orm.ModelMeta{
			AppLabel:   "auth",
			ModelName:  "permission",
			ObjectName: "Permission",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		permMeta.Normalize()

		f1 := orm.NewForeignKey("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(permMeta), orm.WithToField("id"))
		_, kw1 := assertDeconstruct(t, f1, "django.db.models.ForeignKey", map[string]any{"to": "auth.permission", "on_delete": types.CASCADE})
		if _, isSwappable := kw1["to"].(orm.SwappableModelRef); isSwappable {
			t.Fatal("did not expect SwappableModelRef for Permission")
		}

		f2 := orm.NewForeignKey("", "auth.User", orm.WithOnDelete(types.CASCADE))
		_, kw2 := assertDeconstruct(t, f2, "django.db.models.ForeignKey", nil)
		ref2, ok := kw2["to"].(orm.SwappableModelRef)
		if !ok || ref2.Target != "auth.user" || ref2.SettingName != "AUTH_USER_MODEL" {
			t.Fatalf("expected SwappableModelRef(auth.user, AUTH_USER_MODEL), got %#v", kw2["to"])
		}

		f2Lower := orm.NewForeignKey("", "auth.user", orm.WithOnDelete(types.CASCADE))
		_, kw2L := assertDeconstruct(t, f2Lower, "django.db.models.ForeignKey", nil)
		ref2L, ok := kw2L["to"].(orm.SwappableModelRef)
		if !ok || ref2L.Target != "auth.user" || ref2L.SettingName != "AUTH_USER_MODEL" {
			t.Fatalf("expected SwappableModelRef for lowercase auth.user, got %#v", kw2L["to"])
		}

		f3 := orm.NewForeignKey("", "something.Else", orm.WithOnDelete(types.CASCADE))
		assertDeconstruct(t, f3, "django.db.models.ForeignKey", map[string]any{"to": "something.else", "on_delete": types.CASCADE})

		f4 := orm.NewForeignKey("", "auth.User", orm.WithOnDelete(types.SET_NULL))
		_, kw4 := assertDeconstruct(t, f4, "django.db.models.ForeignKey", nil)
		if kw4["on_delete"] != types.SET_NULL {
			t.Fatalf("on_delete = %v, want SET_NULL", kw4["on_delete"])
		}

		f5 := orm.NewForeignKey("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithToField("foobar"))
		assertDeconstruct(t, f5, "django.db.models.ForeignKey", map[string]any{"to": "auth.permission", "to_field": "foobar", "on_delete": types.CASCADE})

		f6 := orm.NewForeignKey("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("foobar"))
		assertDeconstruct(t, f6, "django.db.models.ForeignKey", map[string]any{"to": "auth.permission", "related_name": "foobar", "on_delete": types.CASCADE})

		f7 := orm.NewForeignKey("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithRelatedQueryName("foobar"))
		assertDeconstruct(t, f7, "django.db.models.ForeignKey", map[string]any{"to": "auth.permission", "related_query_name": "foobar", "on_delete": types.CASCADE})

		lct := orm.Q(orm.KV{"foo": "bar"})
		f8 := orm.NewForeignKey("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithLimitChoicesTo(lct))
		assertDeconstruct(t, f8, "django.db.models.ForeignKey", map[string]any{"to": "auth.permission", "limit_choices_to": lct, "on_delete": types.CASCADE})

		f9 := orm.NewForeignKey("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithUnique()))
		assertDeconstruct(t, f9, "django.db.models.ForeignKey", map[string]any{"to": "auth.permission", "unique": true, "on_delete": types.CASCADE})
	})

	t.Run("FieldDeconstructionTests/test_foreign_key_swapped", func(t *testing.T) {
		f1 := orm.NewForeignKey("", "auth.Permission", orm.WithOnDelete(types.CASCADE))
		_, kw1 := assertDeconstruct(t, f1, "django.db.models.ForeignKey", nil, orm.WithAuthUserModel("auth.Permission"))
		ref1, ok := kw1["to"].(orm.SwappableModelRef)
		if !ok || ref1.Target != "auth.permission" || ref1.SettingName != "AUTH_USER_MODEL" {
			t.Fatalf("got %#v", kw1["to"])
		}

		f2 := orm.NewForeignKey("", "auth.permission", orm.WithOnDelete(types.CASCADE))
		_, kw2 := assertDeconstruct(t, f2, "django.db.models.ForeignKey", nil, orm.WithAuthUserModel("auth.Permission"))
		ref2, ok := kw2["to"].(orm.SwappableModelRef)
		if !ok || ref2.Target != "auth.permission" || ref2.SettingName != "AUTH_USER_MODEL" {
			t.Fatalf("got %#v", kw2["to"])
		}
	})

	t.Run("FieldDeconstructionTests/test_one_to_one", func(t *testing.T) {
		permMeta := &orm.ModelMeta{
			AppLabel:   "auth",
			ModelName:  "permission",
			ObjectName: "Permission",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		permMeta.Normalize()

		f1 := orm.NewOneToOneField("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(permMeta), orm.WithToField("id"))
		assertDeconstruct(t, f1, "django.db.models.OneToOneField", map[string]any{"to": "auth.permission", "on_delete": types.CASCADE})

		f2 := orm.NewOneToOneField("", "auth.User", orm.WithOnDelete(types.CASCADE))
		_, kw2 := assertDeconstruct(t, f2, "django.db.models.OneToOneField", nil)
		if ref, ok := kw2["to"].(orm.SwappableModelRef); !ok || ref.SettingName != "AUTH_USER_MODEL" {
			t.Fatalf("expected SwappableModelRef, got %#v", kw2["to"])
		}

		f3 := orm.NewOneToOneField("", "something.Else", orm.WithOnDelete(types.CASCADE))
		assertDeconstruct(t, f3, "django.db.models.OneToOneField", map[string]any{"to": "something.else", "on_delete": types.CASCADE})

		f4 := orm.NewOneToOneField("", "auth.User", orm.WithOnDelete(types.SET_NULL))
		_, kw4 := assertDeconstruct(t, f4, "django.db.models.OneToOneField", nil)
		if kw4["on_delete"] != types.SET_NULL {
			t.Fatalf("on_delete = %v, want SET_NULL", kw4["on_delete"])
		}

		f5 := orm.NewOneToOneField("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithToField("foobar"))
		assertDeconstruct(t, f5, "django.db.models.OneToOneField", map[string]any{"to": "auth.permission", "to_field": "foobar", "on_delete": types.CASCADE})

		f6 := orm.NewOneToOneField("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("foobar"))
		assertDeconstruct(t, f6, "django.db.models.OneToOneField", map[string]any{"to": "auth.permission", "related_name": "foobar", "on_delete": types.CASCADE})

		f7 := orm.NewOneToOneField("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithRelatedQueryName("foobar"))
		assertDeconstruct(t, f7, "django.db.models.OneToOneField", map[string]any{"to": "auth.permission", "related_query_name": "foobar", "on_delete": types.CASCADE})

		lct := orm.Q(orm.KV{"foo": "bar"})
		f8 := orm.NewOneToOneField("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithLimitChoicesTo(lct))
		assertDeconstruct(t, f8, "django.db.models.OneToOneField", map[string]any{"to": "auth.permission", "limit_choices_to": lct, "on_delete": types.CASCADE})

		f9 := orm.NewOneToOneField("", "auth.Permission", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithUnique()))
		assertDeconstruct(t, f9, "django.db.models.OneToOneField", map[string]any{"to": "auth.permission", "on_delete": types.CASCADE})
	})

	t.Run("FieldDeconstructionTests/test_image_field", func(t *testing.T) {
		f := orm.NewImageField("", orm.WithUploadTo("foo/barness"), orm.WithWidthField("width"), orm.WithHeightField("height"))
		assertDeconstruct(t, f, "django.db.models.ImageField", map[string]any{
			"upload_to":    "foo/barness",
			"width_field":  "width",
			"height_field": "height",
		})
	})

	t.Run("FieldDeconstructionTests/test_integer_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewIntegerField(""), "django.db.models.IntegerField", map[string]any{})
	})

	t.Run("FieldDeconstructionTests/test_ip_address_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewIPAddressField(""), "django.db.models.IPAddressField", map[string]any{})
	})

	t.Run("FieldDeconstructionTests/test_generic_ip_address_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewGenericIPAddressField(""), "django.db.models.GenericIPAddressField", map[string]any{})
		assertDeconstruct(t, orm.NewGenericIPAddressField("", orm.WithProtocol("IPv6")), "django.db.models.GenericIPAddressField", map[string]any{"protocol": "IPv6"})
	})

	t.Run("FieldDeconstructionTests/test_many_to_many_field", func(t *testing.T) {
		f1 := orm.NewManyToManyField("", "auth.Permission")
		assertDeconstruct(t, f1, "django.db.models.ManyToManyField", map[string]any{"to": "auth.permission"})

		f2 := orm.NewManyToManyField("", "auth.User")
		_, kw2 := assertDeconstruct(t, f2, "django.db.models.ManyToManyField", nil)
		if ref, ok := kw2["to"].(orm.SwappableModelRef); !ok || ref.SettingName != "AUTH_USER_MODEL" {
			t.Fatalf("expected SwappableModelRef, got %#v", kw2["to"])
		}

		f3 := orm.NewManyToManyField("", "auth.Permission", orm.WithThrough("auth.Group"))
		assertDeconstruct(t, f3, "django.db.models.ManyToManyField", map[string]any{"to": "auth.permission", "through": "auth.Group"})

		f4 := orm.NewManyToManyField("", "auth.Permission", orm.WithThrough("auth.Group"), orm.WithThroughFields("foo", "permissions"))
		assertDeconstruct(t, f4, "django.db.models.ManyToManyField", map[string]any{
			"to":             "auth.permission",
			"through":        "auth.Group",
			"through_fields": [2]string{"foo", "permissions"},
		})

		f5 := orm.NewManyToManyField("", "auth.Permission", orm.WithM2MDBTable("custom_table"))
		assertDeconstruct(t, f5, "django.db.models.ManyToManyField", map[string]any{"to": "auth.permission", "db_table": "custom_table"})

		f6 := orm.NewManyToManyField("", "auth.Permission", orm.WithRelatedName("custom_table"))
		assertDeconstruct(t, f6, "django.db.models.ManyToManyField", map[string]any{"to": "auth.permission", "related_name": "custom_table"})

		f7 := orm.NewManyToManyField("", "auth.Permission", orm.WithRelatedQueryName("foobar"))
		assertDeconstruct(t, f7, "django.db.models.ManyToManyField", map[string]any{"to": "auth.permission", "related_query_name": "foobar"})

		lct := orm.Q(orm.KV{"foo": "bar"})
		f8 := orm.NewManyToManyField("", "auth.Permission", orm.WithLimitChoicesTo(lct))
		assertDeconstruct(t, f8, "django.db.models.ManyToManyField", map[string]any{"to": "auth.permission", "limit_choices_to": lct})
	})

	t.Run("FieldDeconstructionTests/test_many_to_many_field_swapped", func(t *testing.T) {
		f := orm.NewManyToManyField("", "auth.Permission")
		_, kw := assertDeconstruct(t, f, "django.db.models.ManyToManyField", nil, orm.WithAuthUserModel("auth.Permission"))
		if ref, ok := kw["to"].(orm.SwappableModelRef); !ok || ref.Target != "auth.permission" || ref.SettingName != "AUTH_USER_MODEL" {
			t.Fatalf("got %#v", kw["to"])
		}
	})

	t.Run("FieldDeconstructionTests/test_many_to_many_field_related_name", func(t *testing.T) {
		lct := orm.Q(orm.KV{"flag": true})
		m2m := orm.NewManyToManyField("m2m", "self")
		m2mRelName := orm.NewManyToManyField("m2m_related_name", "self", orm.WithRelatedQueryName("custom_query_name"), orm.WithLimitChoicesTo(lct))
		meta := &orm.ModelMeta{
			AppLabel:   "field_deconstruction",
			ModelName:  "mymodel",
			ObjectName: "MyModel",
			DBTable:    "field_deconstruction_mymodel",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewBooleanField("flag", orm.WithDefault(true)),
				m2m,
				m2mRelName,
			},
		}
		reg := orm.NewRegistry()
		if err := reg.Register(meta); err != nil {
			t.Fatal(err)
		}
		if err := reg.Finalize(); err != nil {
			t.Fatal(err)
		}

		assertDeconstruct(t, m2m, "django.db.models.ManyToManyField", map[string]any{"to": "field_deconstruction.mymodel"})
		assertDeconstruct(t, m2mRelName, "django.db.models.ManyToManyField", map[string]any{
			"to":                 "field_deconstruction.mymodel",
			"related_query_name": "custom_query_name",
			"limit_choices_to":   lct,
		})
	})

	t.Run("FieldDeconstructionTests/test_positive_integer_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewPositiveIntegerField(""), "django.db.models.PositiveIntegerField", map[string]any{})
	})

	t.Run("FieldDeconstructionTests/test_positive_small_integer_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewPositiveSmallIntegerField(""), "django.db.models.PositiveSmallIntegerField", map[string]any{})
	})

	t.Run("FieldDeconstructionTests/test_positive_big_integer_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewPositiveBigIntegerField(""), "django.db.models.PositiveBigIntegerField", map[string]any{})
	})

	t.Run("FieldDeconstructionTests/test_slug_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewSlugField(""), "django.db.models.SlugField", map[string]any{})
		assertDeconstruct(t, orm.NewSlugField("", orm.WithDBIndexBool(false), orm.WithMaxLength(231)), "django.db.models.SlugField", map[string]any{"db_index": false, "max_length": 231})
	})

	t.Run("FieldDeconstructionTests/test_small_integer_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewSmallIntegerField(""), "django.db.models.SmallIntegerField", map[string]any{})
	})

	t.Run("FieldDeconstructionTests/test_text_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewTextField(""), "django.db.models.TextField", map[string]any{})
	})

	t.Run("FieldDeconstructionTests/test_time_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewTimeField(""), "django.db.models.TimeField", map[string]any{})
		assertDeconstruct(t, orm.NewTimeField("", orm.WithAutoNow()), "django.db.models.TimeField", map[string]any{"auto_now": true})
		assertDeconstruct(t, orm.NewTimeField("", orm.WithAutoNowAdd()), "django.db.models.TimeField", map[string]any{"auto_now_add": true})
	})

	t.Run("FieldDeconstructionTests/test_url_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewURLField(""), "django.db.models.URLField", map[string]any{})
		assertDeconstruct(t, orm.NewURLField("", orm.WithMaxLength(231)), "django.db.models.URLField", map[string]any{"max_length": 231})
	})

	t.Run("FieldDeconstructionTests/test_binary_field", func(t *testing.T) {
		assertDeconstruct(t, orm.NewBinaryField(""), "django.db.models.BinaryField", map[string]any{})
		assertDeconstruct(t, orm.NewBinaryField("", orm.WithEditable(true)), "django.db.models.BinaryField", map[string]any{"editable": true})
	})
}
