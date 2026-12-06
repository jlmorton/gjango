package model_fields

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsBinary(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)
	binaryData := []byte{0x00, 0x46, 0xfe}

	tc.RunCtx("BinaryFieldTests/test_set_and_retrieve", func(t *testing.T, ctx context.Context, db *conn.DB) {
		dm := NewDataModel()
		dm.Data = append([]byte(nil), binaryData...)
		ormtest.AssertNoError(t, dm.Save(ctx, db))

		got, err := DataModelObjects(db).Get(ctx, orm.KV{"pk": dm.PK()})
		ormtest.AssertNoError(t, err)
		if !bytes.Equal(got.Data, binaryData) {
			t.Fatalf("got %x, want %x", got.Data, binaryData)
		}
		ormtest.AssertNoError(t, got.Save(ctx, db))
		got2, err := DataModelObjects(db).Get(ctx, orm.KV{"pk": got.PK()})
		ormtest.AssertNoError(t, err)
		if !bytes.Equal(got2.Data, binaryData) {
			t.Fatalf("after resave got %x, want %x", got2.Data, binaryData)
		}
		if !bytes.Equal(got2.ShortData, []byte{0x08}) {
			t.Fatalf("short_data default = %x, want 08", got2.ShortData)
		}
	})

	tc.RunCtx("BinaryFieldTests/test_max_length", func(t *testing.T, ctx context.Context, db *conn.DB) {
		dm := NewDataModel()
		dm.ShortData = bytes.Repeat(binaryData, 4)
		err := orm.FullClean(ctx, db, dm)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	t.Run("BinaryFieldTests/test_editable", func(t *testing.T) {
		f := orm.NewBinaryField("data")
		if f.IsEditable() {
			t.Fatal("expected BinaryField editable=false by default")
		}
		fTrue := orm.NewBinaryField("data", orm.WithEditable(true))
		if !fTrue.IsEditable() {
			t.Fatal("expected editable=true")
		}
		fFalse := orm.NewBinaryField("data", orm.WithEditable(false))
		if fFalse.IsEditable() {
			t.Fatal("expected editable=false")
		}
	})

	tc.RunCtx("BinaryFieldTests/test_filter", func(t *testing.T, ctx context.Context, db *conn.DB) {
		dm, err := DataModelObjects(db).Create(ctx, map[string]any{"data": binaryData})
		ormtest.AssertNoError(t, err)
		_, err = DataModelObjects(db).Create(ctx, map[string]any{"data": []byte{0xef, 0xbb, 0xbf}})
		ormtest.AssertNoError(t, err)
		rows, err := DataModelObjects(db).Filter(orm.KV{"data": binaryData}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].ID != dm.ID {
			t.Fatalf("got %+v, want [%d]", rows, dm.ID)
		}
	})

	tc.RunCtx("BinaryFieldTests/test_filter_bytearray", func(t *testing.T, ctx context.Context, db *conn.DB) {
		dm, err := DataModelObjects(db).Create(ctx, map[string]any{"data": binaryData})
		ormtest.AssertNoError(t, err)
		_, err = DataModelObjects(db).Create(ctx, map[string]any{"data": []byte{0xef, 0xbb, 0xbf}})
		ormtest.AssertNoError(t, err)
		buf := append([]byte(nil), binaryData...)
		rows, err := DataModelObjects(db).Filter(orm.KV{"data": buf}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].ID != dm.ID {
			t.Fatalf("got %+v", rows)
		}
	})

	tc.RunCtx("BinaryFieldTests/test_filter_memoryview", func(t *testing.T, ctx context.Context, db *conn.DB) {
		dm, err := DataModelObjects(db).Create(ctx, map[string]any{"data": binaryData})
		ormtest.AssertNoError(t, err)
		_, err = DataModelObjects(db).Create(ctx, map[string]any{"data": []byte{0xef, 0xbb, 0xbf}})
		ormtest.AssertNoError(t, err)
		view := binaryData[:]
		rows, err := DataModelObjects(db).Filter(orm.KV{"data": view}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].ID != dm.ID {
			t.Fatalf("got %+v", rows)
		}
	})
}

func TestModelFieldsBoolean(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	assertPrepBool := func(t *testing.T, f *orm.BooleanField) {
		t.Helper()
		for _, tc := range []struct {
			in   any
			want any
		}{
			{true, true},
			{"1", true},
			{1, true},
			{false, false},
			{"0", false},
			{0, false},
			{nil, nil},
		} {
			got, err := f.GetPrepValue(tc.in)
			ormtest.AssertNoError(t, err)
			if got != tc.want {
				t.Fatalf("GetPrepValue(%#v) = %#v, want %#v", tc.in, got, tc.want)
			}
		}
	}

	assertToPythonBool := func(t *testing.T, f *orm.BooleanField) {
		t.Helper()
		got1, err := orm.CleanField(f, 1, nil)
		ormtest.AssertNoError(t, err)
		if got1 != true {
			t.Fatalf("Clean(1) = %#v, want true", got1)
		}
		got0, err := orm.CleanField(f, 0, nil)
		ormtest.AssertNoError(t, err)
		if got0 != false {
			t.Fatalf("Clean(0) = %#v, want false", got0)
		}
	}

	t.Run("BooleanFieldTests/test_booleanfield_get_prep_value", func(t *testing.T) {
		assertPrepBool(t, orm.NewBooleanField("b"))
	})

	t.Run("BooleanFieldTests/test_nullbooleanfield_get_prep_value", func(t *testing.T) {
		assertPrepBool(t, orm.NewBooleanField("b", orm.WithNull()))
	})

	t.Run("BooleanFieldTests/test_booleanfield_to_python", func(t *testing.T) {
		assertToPythonBool(t, orm.NewBooleanField("b"))
	})

	t.Run("BooleanFieldTests/test_nullbooleanfield_to_python", func(t *testing.T) {
		assertToPythonBool(t, orm.NewBooleanField("b", orm.WithNull()))
	})

	t.Run("BooleanFieldTests/test_booleanfield_choices_blank", func(t *testing.T) {
		choices := []orm.Choice{{Value: int64(1), Label: "Si"}, {Value: int64(2), Label: "No"}}
		f := orm.NewBooleanField("b", orm.WithChoices(choices...), orm.WithDefault(int64(1)))
		if !f.HasDefault() {
			t.Fatal("expected default")
		}
		if got := orm.GetFieldChoices(f, false); !reflect.DeepEqual(got, choices) {
			t.Fatalf("got %+v, want %+v", got, choices)
		}
	})

	t.Run("BooleanFieldTests/test_booleanfield_choices_blank_desired", func(t *testing.T) {
		choices := []orm.Choice{{Value: int64(1), Label: "Si"}, {Value: int64(2), Label: "No"}}
		f := orm.NewBooleanField("b", orm.WithChoices(choices...))
		want := append([]orm.Choice{{Value: "", Label: "---------"}}, choices...)
		if got := orm.GetFieldChoices(f, true); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("BooleanFieldTests/test_nullbooleanfield_formfield", func(t *testing.T) {
		f := orm.NewBooleanField("b", orm.WithNull())
		if !f.IsNull() {
			t.Fatal("expected IsNull=true")
		}
	})

	tc.RunCtx("BooleanFieldTests/test_return_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b1, err := BooleanModelObjects(db).Create(ctx, map[string]any{"bfield": true})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, b1.RefreshFromDB(ctx, db))
		if b1.Bfield != true {
			t.Fatal("expected true")
		}
		b2, err := BooleanModelObjects(db).Create(ctx, map[string]any{"bfield": false})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, b2.RefreshFromDB(ctx, db))
		if b2.Bfield != false {
			t.Fatal("expected false")
		}
		b3, err := NullBooleanModelObjects(db).Create(ctx, map[string]any{"nbfield": true})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, b3.RefreshFromDB(ctx, db))
		if !b3.Nbfield.Valid || !b3.Nbfield.V {
			t.Fatalf("got %+v, want Some(true)", b3.Nbfield)
		}
		b4, err := NullBooleanModelObjects(db).Create(ctx, map[string]any{"nbfield": false})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, b4.RefreshFromDB(ctx, db))
		if !b4.Nbfield.Valid || b4.Nbfield.V {
			t.Fatalf("got %+v, want Some(false)", b4.Nbfield)
		}
	})

	tc.RunCtx("BooleanFieldTests/test_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bmt, err := BooleanModelObjects(db).Create(ctx, map[string]any{"bfield": true})
		ormtest.AssertNoError(t, err)
		bmf, err := BooleanModelObjects(db).Create(ctx, map[string]any{"bfield": false})
		ormtest.AssertNoError(t, err)
		nbmt, err := NullBooleanModelObjects(db).Create(ctx, map[string]any{"nbfield": true})
		ormtest.AssertNoError(t, err)
		nbmf, err := NullBooleanModelObjects(db).Create(ctx, map[string]any{"nbfield": false})
		ormtest.AssertNoError(t, err)

		m1, err := FksToBooleansObjects(db).Create(ctx, map[string]any{"bf_id": bmt.ID, "nbf_id": nbmt.ID})
		ormtest.AssertNoError(t, err)
		m2, err := FksToBooleansObjects(db).Create(ctx, map[string]any{"bf_id": bmf.ID, "nbf_id": nbmf.ID})
		ormtest.AssertNoError(t, err)

		ma, err := FksToBooleansObjects(db).SelectRelated("bf", "nbf").Get(ctx, orm.KV{"pk": m1.ID})
		ormtest.AssertNoError(t, err)
		if ma.CachedBf() == nil || !ma.CachedBf().Bfield {
			t.Fatalf("expected CachedBf().Bfield == true, got %+v", ma.CachedBf())
		}
		if ma.CachedNbf() == nil || !ma.CachedNbf().Nbfield.Valid || !ma.CachedNbf().Nbfield.V {
			t.Fatalf("expected CachedNbf().Nbfield == true, got %+v", ma.CachedNbf())
		}

		mb, err := FksToBooleansObjects(db).SelectRelated().Get(ctx, orm.KV{"pk": m1.ID})
		ormtest.AssertNoError(t, err)
		mc, err := FksToBooleansObjects(db).SelectRelated().Get(ctx, orm.KV{"pk": m2.ID})
		ormtest.AssertNoError(t, err)
		if !mb.CachedBf().Bfield || !mb.CachedNbf().Nbfield.V {
			t.Fatal("expected mb booleans true")
		}
		if mc.CachedBf().Bfield || !mc.CachedNbf().Nbfield.Valid || mc.CachedNbf().Nbfield.V {
			t.Fatal("expected mc booleans false")
		}
	})

	tc.RunCtx("BooleanFieldTests/test_null_default", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bfField := lookupField(BooleanModelMeta, "bfield")
		if bfField.HasDefault() {
			t.Fatal("expected BooleanModel.bfield HasDefault() == false")
		}
		if err := orm.ValidateField(bfField, nil, nil); err == nil || !errors.Is(err, dberr.ErrValidation) {
			t.Fatalf("expected ValidationError for nil bfield, got %v", err)
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, execErr := db.ExecContext(txCtx, "INSERT INTO model_fields_booleanmodel (bfield) VALUES (NULL)")
			return execErr
		})
		if err == nil || !errors.Is(err, dberr.ErrIntegrity) {
			t.Fatalf("expected IntegrityError inserting NULL to BooleanModel.bfield, got %v", err)
		}
		nb := NewNullBooleanModel()
		if nb.Nbfield.Valid {
			t.Fatal("expected NullBooleanModel.nbfield initially None")
		}
		ormtest.AssertNoError(t, nb.Save(ctx, db))
	})

	t.Run("ValidationTest/test_boolean_field_doesnt_accept_empty_input", func(t *testing.T) {
		f := orm.NewBooleanField("b")
		_, err := orm.CleanField(f, nil, nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	t.Run("ValidationTest/test_nullbooleanfield_blank", func(t *testing.T) {
		nb := NewNullBooleanModel()
		nb.Nbfield = types.None[bool]()
		ormtest.AssertNoError(t, orm.FullClean(context.Background(), nil, nb))
	})
}

func TestModelFieldsCharField(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	t.Run("TestCharField/test_max_length_passed_to_formfield", func(t *testing.T) {
		cf1 := orm.NewCharField("c")
		cf2 := orm.NewCharField("c", orm.WithMaxLength(1234))
		if orm.GetFieldBase(cf1).MaxLength != 0 {
			t.Fatalf("expected 0, got %d", orm.GetFieldBase(cf1).MaxLength)
		}
		if orm.GetFieldBase(cf2).MaxLength != 1234 {
			t.Fatalf("expected 1234, got %d", orm.GetFieldBase(cf2).MaxLength)
		}
	})

	tc.RunCtx("TestCharField/test_lookup_integer_in_charfield", func(t *testing.T, ctx context.Context, db *conn.DB) {
		n, err := PostObjects(db).Filter(orm.KV{"title": 9}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if n != 0 {
			t.Fatalf("expected 0, got %d", n)
		}
	})

	tc.RunCtx("TestCharField/test_emoji", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PostObjects(db).Create(ctx, map[string]any{"title": "Smile 😀", "body": "Whatever."})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, p.RefreshFromDB(ctx, db))
		if p.Title != "Smile 😀" {
			t.Fatalf("got %q", p.Title)
		}
	})

	tc.RunCtx("TestCharField/test_assignment_from_choice_enum", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ev, err := orm.NewChoicesEnum("Event", []orm.ChoiceSpec[string]{
			{Name: "C", Value: "Carnival!", Label: "Carnival!"},
			{Name: "F", Value: "Festival!", Label: "Festival!"},
		})
		ormtest.AssertNoError(t, err)
		cMem, _ := ev.ByName("C")
		fMem, _ := ev.ByName("F")
		cVal := cMem.Value
		fVal := fMem.Value
		p1, err := PostObjects(db).Create(ctx, map[string]any{"title": cVal, "body": fVal})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, p1.RefreshFromDB(ctx, db))
		if p1.Title != "Carnival!" || p1.Body != "Festival!" || p1.Title != cVal || p1.Body != fVal {
			t.Fatalf("unexpected post %+v", p1)
		}
		p2, err := PostObjects(db).Get(ctx, orm.KV{"title": "Carnival!"})
		ormtest.AssertNoError(t, err)
		if p1.ID != p2.ID || p2.Title != cVal {
			t.Fatalf("p1=%+v p2=%+v", p1, p2)
		}
	})

	t.Run("TestMethods/test_deconstruct", func(t *testing.T) {
		f1 := orm.NewCharField("c")
		_, _, _, kwargs1 := orm.DeconstructField(f1)
		if len(kwargs1) != 0 {
			t.Fatalf("expected empty kwargs, got %+v", kwargs1)
		}
		f2 := orm.NewCharField("c", orm.WithCollation("utf8_esperanto_ci"))
		_, _, _, kwargs2 := orm.DeconstructField(f2)
		if !reflect.DeepEqual(kwargs2, map[string]any{"db_collation": "utf8_esperanto_ci"}) {
			t.Fatalf("got %+v", kwargs2)
		}
	})

	t.Run("ValidationTests/test_charfield_raises_error_on_empty_string", func(t *testing.T) {
		f := orm.NewCharField("c")
		_, err := orm.CleanField(f, "", nil)
		if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "This field cannot be blank.") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("ValidationTests/test_charfield_cleans_empty_string_when_blank_true", func(t *testing.T) {
		f := orm.NewCharField("c", orm.WithBlank())
		got, err := orm.CleanField(f, "", nil)
		ormtest.AssertNoError(t, err)
		if got != "" {
			t.Fatalf("got %#v, want \"\"", got)
		}
	})

	t.Run("ValidationTests/test_charfield_with_choices_cleans_valid_choice", func(t *testing.T) {
		f := orm.NewCharField("c", orm.WithMaxLength(1), orm.WithChoices(
			orm.Choice{Value: "a", Label: "A"},
			orm.Choice{Value: "b", Label: "B"},
		))
		got, err := orm.CleanField(f, "a", nil)
		ormtest.AssertNoError(t, err)
		if got != "a" {
			t.Fatalf("got %#v", got)
		}
	})

	t.Run("ValidationTests/test_charfield_with_choices_raises_error_on_invalid_choice", func(t *testing.T) {
		f := orm.NewCharField("c", orm.WithChoices(
			orm.Choice{Value: "a", Label: "A"},
			orm.Choice{Value: "b", Label: "B"},
		))
		_, err := orm.CleanField(f, "not a", nil)
		if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "Value not a is not a valid choice.") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("ValidationTests/test_enum_choices_cleans_valid_string", func(t *testing.T) {
		f := orm.NewCharField("c", orm.WithMaxLength(1), orm.WithChoices(orm.Choice{Value: "c", Label: "C"}))
		got, err := orm.CleanField(f, "c", nil)
		ormtest.AssertNoError(t, err)
		if got != "c" {
			t.Fatalf("got %#v", got)
		}
	})

	t.Run("ValidationTests/test_enum_choices_invalid_input", func(t *testing.T) {
		f := orm.NewCharField("c", orm.WithMaxLength(1), orm.WithChoices(orm.Choice{Value: "c", Label: "C"}))
		_, err := orm.CleanField(f, "a", nil)
		if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "Value a is not a valid choice.") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("ValidationTests/test_charfield_raises_error_on_empty_input", func(t *testing.T) {
		f := orm.NewCharField("c")
		_, err := orm.CleanField(f, nil, nil)
		if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "This field cannot be null.") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("ValidationTests/test_callable_choices", func(t *testing.T) {
		f := orm.NewCharField("c", orm.WithMaxLength(1), orm.WithChoicesFunc(func() []orm.Choice {
			return []orm.Choice{
				{Value: "0", Label: "Option 0"},
				{Value: "1", Label: "Option 1"},
				{Value: "2", Label: "Option 2"},
			}
		}))
		for _, s := range []string{"0", "1", "2"} {
			got, err := orm.CleanField(f, s, nil)
			ormtest.AssertNoError(t, err)
			if got != s {
				t.Fatalf("got %#v, want %q", got, s)
			}
		}
		_, err := orm.CleanField(f, "A", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
		_, err = orm.CleanField(f, "3", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})
}

func TestModelFieldsFloatSlugText(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	tc.RunCtx("TestFloatField/test_float_validates_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		inst := NewFloatModel()
		_, err := FloatModelObjects(db).Create(ctx, map[string]any{"size": inst})
		if err == nil {
			t.Fatal("expected error creating FloatModel with model instance")
		}
		inst2, err := FloatModelObjects(db).Create(ctx, map[string]any{"size": 2.5})
		ormtest.AssertNoError(t, err)
		if inst2.ID == 0 {
			t.Fatal("expected non-zero ID")
		}
		sizeField := lookupField(FloatModelMeta, "size")
		_, err = sizeField.GetPrepValue(inst2)
		if err == nil || !strings.Contains(err.Error(), "Use a value compatible with FloatField.") {
			t.Fatalf("got %v", err)
		}
		obj, err := FloatModelObjects(db).Get(ctx, orm.KV{"pk": inst2.ID})
		ormtest.AssertNoError(t, err)
		_, err = sizeField.GetPrepValue(obj)
		if err == nil || !strings.Contains(err.Error(), "Use a value compatible with FloatField.") {
			t.Fatalf("got %v", err)
		}
	})

	tc.RunCtx("TestFloatField/test_invalid_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		invalidVals := []any{
			[]int{},
			map[string]any{},
			struct{}{},
			complex(0, 0),
			"non-numeric string",
			[]byte("non-numeric byte-string"),
		}
		for _, val := range invalidVals {
			_, err := FloatModelObjects(db).Create(ctx, map[string]any{"size": val})
			if err == nil {
				t.Fatalf("expected error for invalid float value %#v", val)
			}
		}
	})

	tc.RunCtx("SlugFieldTests/test_slugfield_max_length", func(t *testing.T, ctx context.Context, db *conn.DB) {
		longSlug := strings.Repeat("slug", 50)
		bs, err := BigSObjects(db).Create(ctx, map[string]any{"s": longSlug})
		ormtest.AssertNoError(t, err)
		got, err := BigSObjects(db).Get(ctx, orm.KV{"pk": bs.ID})
		ormtest.AssertNoError(t, err)
		if got.S != longSlug {
			t.Fatalf("got len %d, want %d", len(got.S), len(longSlug))
		}
	})

	tc.RunCtx("SlugFieldTests/test_slugfield_unicode_max_length", func(t *testing.T, ctx context.Context, db *conn.DB) {
		longUnicode := strings.Repeat("你好你好", 50)
		bs, err := UnicodeSlugFieldObjects(db).Create(ctx, map[string]any{"s": longUnicode})
		ormtest.AssertNoError(t, err)
		got, err := UnicodeSlugFieldObjects(db).Get(ctx, orm.KV{"pk": bs.ID})
		ormtest.AssertNoError(t, err)
		if got.S != longUnicode {
			t.Fatalf("got %q", got.S)
		}
	})

	t.Run("TextFieldTests/test_max_length_passed_to_formfield", func(t *testing.T) {
		tf1 := orm.NewTextField("t")
		tf2 := orm.NewTextField("t", orm.WithMaxLength(2345))
		if orm.GetFieldBase(tf1).MaxLength != 0 {
			t.Fatal("expected 0")
		}
		if orm.GetFieldBase(tf2).MaxLength != 2345 {
			t.Fatal("expected 2345")
		}
	})

	t.Run("TextFieldTests/test_choices_generates_select_widget", func(t *testing.T) {
		f := orm.NewTextField("t", orm.WithChoices(
			orm.Choice{Value: "A", Label: "A"},
			orm.Choice{Value: "B", Label: "B"},
		))
		if !orm.GetFieldBase(f).HasChoices {
			t.Fatal("expected HasChoices=true")
		}
	})

	t.Run("TextFieldTests/test_to_python", func(t *testing.T) {
		f := orm.NewTextField("t")
		got, err := orm.CleanField(f, 1, nil)
		ormtest.AssertNoError(t, err)
		if got != "1" {
			t.Fatalf("got %#v, want \"1\"", got)
		}
	})

	tc.RunCtx("TextFieldTests/test_lookup_integer_in_textfield", func(t *testing.T, ctx context.Context, db *conn.DB) {
		n, err := PostObjects(db).Filter(orm.KV{"body": 24}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if n != 0 {
			t.Fatalf("expected 0, got %d", n)
		}
	})

	tc.RunCtx("TextFieldTests/test_emoji", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PostObjects(db).Create(ctx, map[string]any{"title": "Whatever", "body": "Smile 😀."})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, p.RefreshFromDB(ctx, db))
		if p.Body != "Smile 😀." {
			t.Fatalf("got %q", p.Body)
		}
	})

	t.Run("TestMethods/test_deconstruct", func(t *testing.T) {
		f1 := orm.NewTextField("t")
		_, _, _, kwargs1 := orm.DeconstructField(f1)
		if len(kwargs1) != 0 {
			t.Fatalf("expected empty kwargs, got %+v", kwargs1)
		}
		f2 := orm.NewTextField("t", orm.WithCollation("utf8_esperanto_ci"))
		_, _, _, kwargs2 := orm.DeconstructField(f2)
		if !reflect.DeepEqual(kwargs2, map[string]any{"db_collation": "utf8_esperanto_ci"}) {
			t.Fatalf("got %+v", kwargs2)
		}
	})
}
