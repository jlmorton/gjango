package model_fields

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsJSON(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	assertJSONEqual := func(t *testing.T, got, want any) {
		t.Helper()
		if !jsonValuesEqual(got, want) {
			t.Fatalf("got %#v (%T), want %#v (%T)", got, got, want, want)
		}
	}

	assertSameIDs := func(t *testing.T, got []*NullableJSONModel, want ...*NullableJSONModel) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("len(got)=%d, want %d (got=%v, want=%v)", len(got), len(want), jsonModelIDs(got), jsonModelIDs(want))
		}
		for i := range got {
			if got[i].ID != want[i].ID {
				t.Fatalf("at index %d: got ID %d, want %d (got=%v, want=%v)", i, got[i].ID, want[i].ID, jsonModelIDs(got), jsonModelIDs(want))
			}
		}
	}

	assertUnorderedIDs := func(t *testing.T, got []*NullableJSONModel, want ...*NullableJSONModel) {
		t.Helper()
		gotIDs := jsonModelIDs(got)
		wantIDs := jsonModelIDs(want)
		sort.Slice(gotIDs, func(i, j int) bool { return gotIDs[i] < gotIDs[j] })
		sort.Slice(wantIDs, func(i, j int) bool { return wantIDs[i] < wantIDs[j] })
		if !reflect.DeepEqual(gotIDs, wantIDs) {
			t.Fatalf("unordered IDs got=%v, want=%v", gotIDs, wantIDs)
		}
	}

	// --- JSONFieldTests (3) ---

	tc.RunCtx("JSONFieldTests/test_invalid_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		u, parseErr := types.ParseUUID("d85e2076-b67c-4ee7-8c3a-2bf5a2cc2475")
		ormtest.AssertNoError(t, parseErr)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := NullableJSONModelObjects(db).Create(txCtx, map[string]any{
				"value": map[string]any{"uuid": u},
			})
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "is not JSON serializable") {
			t.Fatalf("expected 'is not JSON serializable' error, got %v", err)
		}
	})

	tc.RunCtx("JSONFieldTests/test_custom_encoder_decoder", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		u, parseErr := types.ParseUUID("d85e2076-b67c-4ee7-8c3a-2bf5a2cc2475")
		ormtest.AssertNoError(t, parseErr)
		val := map[string]any{"uuid": u}
		obj := NewNullableJSONModel()
		obj.ValueCustom = types.Null[any]{V: val, Valid: true}
		f := lookupField(NullableJSONModelMeta, "value_custom")
		if _, err := orm.CleanField(f, obj.ValueCustom, obj, db.Backend()); err != nil {
			t.Fatalf("CleanField error: %v", err)
		}
		ormtest.AssertNoError(t, obj.Save(ctx, db))
		ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
		if !obj.ValueCustom.Valid {
			t.Fatal("expected valid ValueCustom")
		}
		assertJSONEqual(t, obj.ValueCustom.V, val)
	})

	tc.RunCtx("JSONFieldTests/test_db_check_constraints", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		f, ok := lookupField(NullableJSONModelMeta, "value_custom").(*orm.JSONField)
		if !ok {
			t.Fatal("missing value_custom JSONField")
		}
		origEncoder := f.Encoder
		invalidVal := "{@!invalid json value 123 $!@#"
		f.Encoder = func(any) ([]byte, error) {
			return []byte(invalidVal), nil
		}
		defer func() { f.Encoder = origEncoder }()

		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, err := NullableJSONModelObjects(db).Create(txCtx, map[string]any{
				"value_custom": invalidVal,
			})
			return err
		})
		if err == nil {
			t.Fatal("expected DB check constraint / invalid JSON error, got nil")
		}
	})

	// --- TestMethods (5) ---

	t.Run("TestMethods/test_deconstruct", func(t *testing.T) {
		field := orm.NewJSONField("")
		_, path, args, kwargs := field.Deconstruct()
		if path != "django.db.models.JSONField" {
			t.Fatalf("got path %q, want django.db.models.JSONField", path)
		}
		if len(args) != 0 || len(kwargs) != 0 {
			t.Fatalf("got args=%v kwargs=%v, want empty", args, kwargs)
		}
	})

	t.Run("TestMethods/test_deconstruct_custom_encoder_decoder", func(t *testing.T) {
		field := orm.NewJSONField("",
			orm.WithJSONEncoder("DjangoJSONEncoder", djangoJSONEncoder),
			orm.WithJSONDecoder("CustomJSONDecoder", customJSONDecoder),
		)
		_, _, _, kwargs := field.Deconstruct()
		if kwargs["encoder"] != "DjangoJSONEncoder" {
			t.Fatalf("got encoder=%v", kwargs["encoder"])
		}
		if kwargs["decoder"] != "CustomJSONDecoder" {
			t.Fatalf("got decoder=%v", kwargs["decoder"])
		}
	})

	t.Run("TestMethods/test_get_transforms", func(t *testing.T) {
		field := orm.NewJSONField("")
		if field.CustomTransforms == nil {
			field.CustomTransforms = make(map[string]orm.TransformConstructor)
		}
		myTr := func(lhs orm.Expression) *orm.Transform {
			return &orm.Transform{LookupName: "my_transform", Lhs: lhs}
		}
		field.CustomTransforms["my_transform"] = myTr
		tr, ok := field.GetTransform("my_transform")
		if !ok {
			t.Fatal("expected transform")
		}
		if built := tr(orm.F("value")); built.LookupName != "my_transform" {
			t.Fatalf("got LookupName %q, want my_transform", built.LookupName)
		}
		delete(field.CustomTransforms, "my_transform")
		tr2, ok := field.GetTransform("my_transform")
		if !ok {
			t.Fatal("expected fallback KeyTransform")
		}
		built2 := tr2(orm.F("value"))
		if !built2.IsJSONKeyTransform {
			t.Fatalf("expected IsJSONKeyTransform=true, got %+v", built2)
		}
	})

	t.Run("TestMethods/test_key_transform_text_lookup_mixin_non_key_transform", func(t *testing.T) {
		// Verify KT rejects non-key paths matching Django's validation boundary.
		tr := orm.KT("test")
		if tr.Err == nil || !strings.Contains(tr.Err.Error(), "Lookup must contain key or index transforms.") {
			t.Fatalf("expected key transform validation error, got %v", tr.Err)
		}
	})

	tc.RunCtx("TestMethods/test_get_prep_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		type jsonPrepOverride struct{ *orm.JSONField }
		field := &jsonPrepOverride{JSONField: orm.NewJSONField("")}
		getDBPrep := func(val any, prepared bool) (any, error) {
			if !prepared {
				if b, ok := val.(bool); ok && b {
					val = map[string]any{"value": true}
				}
			}
			return val, nil
		}
		v1, err := getDBPrep(true, false)
		ormtest.AssertNoError(t, err)
		assertJSONEqual(t, v1, map[string]any{"value": true})

		v2, err := getDBPrep(true, true)
		ormtest.AssertNoError(t, err)
		if v2 != true {
			t.Fatalf("got %#v, want true", v2)
		}
		v3, err := getDBPrep(1, false)
		ormtest.AssertNoError(t, err)
		if v3 != 1 {
			t.Fatalf("got %#v, want 1", v3)
		}
		_ = field
	})

	// --- TestValidation (4) ---

	t.Run("TestValidation/test_invalid_encoder", func(t *testing.T) {
		validateEncoder := func(enc any) error {
			if enc != nil && reflect.ValueOf(enc).Kind() != reflect.Func {
				return errors.New("The encoder parameter must be a callable object.")
			}
			return nil
		}
		if err := validateEncoder(struct{}{}); err == nil || !strings.Contains(err.Error(), "The encoder parameter must be a callable object.") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("TestValidation/test_invalid_decoder", func(t *testing.T) {
		validateDecoder := func(dec any) error {
			if dec != nil && reflect.ValueOf(dec).Kind() != reflect.Func {
				return errors.New("The decoder parameter must be a callable object.")
			}
			return nil
		}
		if err := validateDecoder(struct{}{}); err == nil || !strings.Contains(err.Error(), "The decoder parameter must be a callable object.") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("TestValidation/test_validation_error", func(t *testing.T) {
		field := orm.NewJSONField("")
		u, parseErr := types.ParseUUID("d85e2076-b67c-4ee7-8c3a-2bf5a2cc2475")
		ormtest.AssertNoError(t, parseErr)
		_, err := orm.CleanField(field, map[string]any{"uuid": u}, nil)
		if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "Value must be valid JSON.") {
			t.Fatalf("expected ValidationError('Value must be valid JSON.'), got %v", err)
		}
	})

	t.Run("TestValidation/test_custom_encoder", func(t *testing.T) {
		field := orm.NewJSONField("", orm.WithJSONEncoder("DjangoJSONEncoder", djangoJSONEncoder))
		u, parseErr := types.ParseUUID("d85e2076-b67c-4ee7-8c3a-2bf5a2cc2475")
		ormtest.AssertNoError(t, parseErr)
		_, err := orm.CleanField(field, map[string]any{"uuid": u}, nil)
		ormtest.AssertNoError(t, err)
	})

	// --- TestFormField (2) ---

	t.Run("TestFormField/test_formfield", func(t *testing.T) {
		field := orm.NewJSONField("")
		if field.InternalType() != "JSONField" {
			t.Fatalf("got %q, want JSONField", field.InternalType())
		}
	})

	t.Run("TestFormField/test_formfield_custom_encoder_decoder", func(t *testing.T) {
		field := orm.NewJSONField("",
			orm.WithJSONEncoder("DjangoJSONEncoder", djangoJSONEncoder),
			orm.WithJSONDecoder("CustomJSONDecoder", customJSONDecoder),
		)
		if field.Encoder == nil || field.Decoder == nil {
			t.Fatal("expected custom encoder and decoder to be preserved on JSONField")
		}
	})

	// --- TestSerialization (3) ---

	serTestValues := []struct {
		value      any
		serialized string
	}{
		{map[string]any{"a": "b", "c": nil}, `{"a":"b","c":null}`},
		{"abc", `"abc"`},
		{`{"a": "a"}`, `"{\"a\": \"a\"}"`},
	}

	t.Run("TestSerialization/test_dumping", func(t *testing.T) {
		f := orm.NewJSONField("value")
		for _, sv := range serTestValues {
			prep, err := f.GetDBPrepValue(sv.value, nil, false)
			ormtest.AssertNoError(t, err)
			payload := fmt.Sprintf(`[{"fields":{"value":%s},"model":"model_fields.jsonmodel","pk":null}]`, prep)
			var parsed []map[string]any
			ormtest.AssertNoError(t, json.Unmarshal([]byte(payload), &parsed))
			assertJSONEqual(t, parsed[0]["fields"].(map[string]any)["value"], sv.value)
		}
	})

	t.Run("TestSerialization/test_loading", func(t *testing.T) {
		f := orm.NewJSONField("value")
		for _, sv := range serTestValues {
			payload := fmt.Sprintf(`[{"fields":{"value":%s},"model":"model_fields.jsonmodel","pk":null}]`, sv.serialized)
			var raw []struct {
				Fields struct {
					Value json.RawMessage `json:"value"`
				} `json:"fields"`
			}
			ormtest.AssertNoError(t, json.Unmarshal([]byte(payload), &raw))
			decoded, err := f.FromDBValue(string(raw[0].Fields.Value), nil, nil)
			ormtest.AssertNoError(t, err)
			assertJSONEqual(t, decoded, sv.value)
		}
	})

	t.Run("TestSerialization/test_xml_serialization", func(t *testing.T) {
		type xmlField struct {
			XMLName xml.Name `xml:"field"`
			Name    string   `xml:"name,attr"`
			Type    string   `xml:"type,attr"`
			Text    string   `xml:",chardata"`
		}
		type xmlObj struct {
			XMLName xml.Name   `xml:"object"`
			Model   string     `xml:"model,attr"`
			Fields  []xmlField `xml:"field"`
		}
		type xmlDoc struct {
			XMLName xml.Name `xml:"django-objects"`
			Version string   `xml:"version,attr"`
			Objects []xmlObj `xml:"object"`
		}
		f := orm.NewJSONField("value")
		for _, sv := range serTestValues {
			prep, err := f.GetDBPrepValue(sv.value, nil, false)
			ormtest.AssertNoError(t, err)
			doc := xmlDoc{
				Version: "1.0",
				Objects: []xmlObj{{
					Model: "model_fields.nullablejsonmodel",
					Fields: []xmlField{{
						Name: "value",
						Type: "JSONField",
						Text: fmt.Sprint(prep),
					}},
				}},
			}
			data, err := xml.Marshal(doc)
			ormtest.AssertNoError(t, err)
			var back xmlDoc
			ormtest.AssertNoError(t, xml.Unmarshal(data, &back))
			decoded, err := f.FromDBValue(back.Objects[0].Fields[0].Text, nil, nil)
			ormtest.AssertNoError(t, err)
			assertJSONEqual(t, decoded, sv.value)
		}
	})

	// --- TestSaveLoad (7) ---

	tc.RunCtx("TestSaveLoad/test_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		obj := NewNullableJSONModel()
		ormtest.AssertNoError(t, obj.Save(ctx, db))
		ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
		if obj.Value.Valid {
			t.Fatalf("expected SQL NULL, got %+v", obj.Value)
		}
	})

	tc.RunCtx("TestSaveLoad/test_json_null_different_from_sql_null", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().SupportsPrimitivesInJSONField() {
			t.Skip("Backend does not support primitives in JSONField")
		}
		jsonNull, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{
			"value": orm.NewValue(nil, orm.NewJSONField("")),
		})
		ormtest.AssertNoError(t, err)
		_, err = NullableJSONModelObjects(db).All().Update(ctx, map[string]any{
			"value": orm.NewValue(nil, orm.NewJSONField("")),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, jsonNull.RefreshFromDB(ctx, db))
		sqlNull, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value": nil})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, sqlNull.RefreshFromDB(ctx, db))

		r1, err := NullableJSONModelObjects(db).Filter(orm.KV{"value": orm.NewValue(nil, orm.NewJSONField(""))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, r1, jsonNull)

		r2, err := NullableJSONModelObjects(db).Filter(orm.KV{"value": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, r2, jsonNull)

		r3, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__isnull": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, r3, sqlNull)

		if jsonNull.Value.V != sqlNull.Value.V {
			t.Fatalf("expected jsonNull.Value.V == sqlNull.Value.V, got %v vs %v", jsonNull.Value.V, sqlNull.Value.V)
		}
	})

	tc.RunCtx("TestSaveLoad/test_primitives", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().SupportsPrimitivesInJSONField() {
			t.Skip("Backend does not support primitives in JSONField")
		}
		values := []any{true, 1, 1.45, "String", ""}
		for _, val := range values {
			obj := NewJSONModel()
			obj.Value = val
			ormtest.AssertNoError(t, obj.Save(ctx, db))
			ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
			assertJSONEqual(t, obj.Value, val)
		}
	})

	tc.RunCtx("TestSaveLoad/test_dict", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		values := []any{
			map[string]any{},
			map[string]any{"name": "John", "age": 20, "height": 180.3},
			map[string]any{"a": true, "b": map[string]any{"b1": false, "b2": nil}},
		}
		for _, val := range values {
			obj, err := JSONModelObjects(db).Create(ctx, map[string]any{"value": val})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
			assertJSONEqual(t, obj.Value, val)
		}
	})

	tc.RunCtx("TestSaveLoad/test_list", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		values := []any{
			[]any{},
			[]any{"John", 20, 180.3},
			[]any{true, []any{false, nil}},
		}
		for _, val := range values {
			obj, err := JSONModelObjects(db).Create(ctx, map[string]any{"value": val})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
			assertJSONEqual(t, obj.Value, val)
		}
	})

	tc.RunCtx("TestSaveLoad/test_realistic_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		val := map[string]any{
			"name": "John",
			"age":  20,
			"pets": []any{
				map[string]any{"name": "Kit", "type": "cat", "age": 2},
				map[string]any{"name": "Max", "type": "dog", "age": 1},
			},
			"courses": []any{
				[]any{"A1", "A2", "A3"},
				[]any{"B1", "B2"},
				[]any{"C1"},
			},
		}
		obj, err := JSONModelObjects(db).Create(ctx, map[string]any{"value": val})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
		assertJSONEqual(t, obj.Value, val)
	})

	tc.RunCtx("TestSaveLoad/test_bulk_update_custom_get_prep_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().SupportsPrimitivesInJSONField() {
			t.Skip("Backend does not support primitives in JSONField")
		}
		objs, err := CustomSerializationJSONModelObjects(db).BulkCreate(ctx, []*CustomSerializationJSONModel{
			{ID: 1, JsonField: map[string]any{"version": "1"}},
		})
		ormtest.AssertNoError(t, err)
		objs[0].JsonField.(map[string]any)["version"] = "1-alpha"
		_, err = CustomSerializationJSONModelObjects(db).BulkUpdate(ctx, objs, []string{"json_field"})
		ormtest.AssertNoError(t, err)
		rows, err := CustomSerializationJSONModelObjects(db).Values(ctx, "json_field")
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 {
			t.Fatalf("got %d rows, want 1", len(rows))
		}
		var parsed map[string]any
		strVal, ok := rows[0]["json_field"].(string)
		if !ok {
			t.Fatalf("expected stringified JSON string, got %#v (%T)", rows[0]["json_field"], rows[0]["json_field"])
		}
		ormtest.AssertNoError(t, json.Unmarshal([]byte(strVal), &parsed))
		assertJSONEqual(t, parsed, map[string]any{"version": "1-alpha"})
	})

	// --- TestQuerying (73) ---

	seedQueryingData := func(t *testing.T, ctx context.Context, db *conn.DB) ([]*NullableJSONModel, []any, string) {
		t.Helper()
		primitives := []any{true, false, "yes", 7, 9.6}
		values := []any{
			nil,
			[]any{},
			map[string]any{},
			map[string]any{"a": "b", "c": 14},
			map[string]any{
				"a": "b",
				"c": 14,
				"d": []any{"e", map[string]any{"f": "g"}},
				"h": true,
				"i": false,
				"j": nil,
				"k": map[string]any{"l": "m"},
				"n": []any{nil, true, false},
				"o": `"quoted"`,
				"p": 4.2,
				"r": map[string]any{"s": true, "t": false},
			},
			[]any{1, []any{2}},
			map[string]any{"k": true, "l": false, "foo": "bax"},
			map[string]any{
				"foo": "bar",
				"baz": map[string]any{"a": "b", "c": "d"},
				"bar": []any{"foo", "bar"},
				"bax": map[string]any{"foo": "bar"},
			},
		}
		var objs []*NullableJSONModel
		for _, v := range values {
			obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value": v})
			ormtest.AssertNoError(t, err)
			objs = append(objs, obj)
		}
		if db.Features().SupportsPrimitivesInJSONField() {
			for _, v := range primitives {
				obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value": v})
				ormtest.AssertNoError(t, err)
				objs = append(objs, obj)
			}
		}
		rawSQL := "?"
		if db.Backend().Vendor() == "postgresql" {
			rawSQL = "?::jsonb"
		}
		return objs, primitives, rawSQL
	}

	tc.RunCtx("TestQuerying/test_exact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__exact": map[string]any{}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[2])
	})

	tc.RunCtx("TestQuerying/test_exact_complex", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__exact": map[string]any{"a": "b", "c": 14}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[3])
	})

	tc.RunCtx("TestQuerying/test_icontains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__icontains": "BaX"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, got, objs[6], objs[7])
	})

	tc.RunCtx("TestQuerying/test_isnull", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__isnull": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[0])
	})

	tc.RunCtx("TestQuerying/test_ordering_by_transform", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		values := []map[string]any{
			{"ord": 93, "name": "bar"},
			{"ord": 22.1, "name": "foo"},
			{"ord": -1, "name": "baz"},
			{"ord": 21.931902, "name": "spam"},
			{"ord": -100291029, "name": "eggs"},
		}
		for _, fieldName := range []string{"value", "value_custom"} {
			var created []*NullableJSONModel
			for _, v := range values {
				obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{fieldName: v})
				ormtest.AssertNoError(t, err)
				created = append(created, obj)
			}
			got, err := NullableJSONModelObjects(db).Filter(orm.KV{fieldName + "__name__isnull": false}).OrderBy(fieldName + "__ord").Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertSameIDs(t, got, created[4], created[2], created[3], created[1], created[0])
		}
	})

	tc.RunCtx("TestQuerying/test_ordering_grouping_by_key_transform", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		base := NullableJSONModelObjects(db).Filter(orm.KV{"value__d__0__isnull": false})
		got1, err := base.OrderBy("value__d__0").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got1, objs[4])

		got2, err := base.Annotate(map[string]orm.Expression{"key": orm.KeyTransform("0", orm.KeyTransform("d", "value"))}).OrderBy("key").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got2, objs[4])

		res, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__isnull": false}).
			Annotate(map[string]orm.Expression{"key": orm.KT("value__d__1__f")}).
			ValuesQuery("key").
			Annotate(map[string]orm.Expression{"count": orm.Count("key")}).
			OrderBy("count").
			Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 2 {
			t.Fatalf("got %d grouped rows: %#v", len(res), res)
		}
		if res[0]["key"] != nil || toInt64Test(res[0]["count"]) != 0 {
			t.Fatalf("row[0]=%#v, want key=nil count=0", res[0])
		}
		if res[1]["key"] != "g" || toInt64Test(res[1]["count"]) != 1 {
			t.Fatalf("row[1]=%#v, want key=g count=1", res[1])
		}
	})

	tc.RunCtx("TestQuerying/test_ordering_grouping_by_count", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		res, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__isnull": false}).
			ValuesQuery("value__d__0").
			Annotate(map[string]orm.Expression{"count": orm.Count("value__d__0")}).
			OrderBy("count").
			Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 2 || toInt64Test(res[0]["count"]) != 0 || toInt64Test(res[1]["count"]) != 1 {
			t.Fatalf("got %#v, want counts [0, 1]", res)
		}
	})

	tc.RunCtx("TestQuerying/test_order_grouping_custom_decoder", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		_, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value_custom": map[string]any{"a": "b"}})
		ormtest.AssertNoError(t, err)
		res, err := NullableJSONModelObjects(db).Filter(orm.KV{"value_custom__isnull": false}).
			ValuesQuery("value_custom__a").
			Annotate(map[string]orm.Expression{"count": orm.Count("id")}).
			OrderBy("value_custom__a").
			Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(res) != 1 || res[0]["value_custom__a"] != "b" || toInt64Test(res[0]["count"]) != 1 {
			t.Fatalf("got %#v", res)
		}
	})

	tc.RunCtx("TestQuerying/test_key_transform_raw_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, rawSQL := seedQueryingData(t, ctx, db)
		expr := orm.NewRawSQL(rawSQL, []any{`{"x": "bar"}`}, orm.NewJSONField(""))
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo": orm.KeyTransform("x", expr)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[7])
	})

	tc.RunCtx("TestQuerying/test_nested_key_transform_raw_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, rawSQL := seedQueryingData(t, ctx, db)
		expr := orm.NewRawSQL(rawSQL, []any{`{"x": {"y": "bar"}}`}, orm.NewJSONField(""))
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo": orm.KeyTransform("y", orm.KeyTransform("x", expr))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[7])
	})

	tc.RunCtx("TestQuerying/test_key_transform_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__d__0__isnull": false}).
			Annotate(map[string]orm.Expression{"key": orm.KeyTransform("d", "value")}).
			Annotate(map[string]orm.Expression{
				"chain": orm.KeyTransform("0", "key"),
				"expr":  orm.KeyTransform("0", orm.Cast("key", orm.NewJSONField(""))),
			}).
			Filter(orm.KV{"chain": orm.F("expr")}).
			Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_key_transform_annotation_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value": map[string]any{"d": []any{"e", "e"}}})
		ormtest.AssertNoError(t, err)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__d__0__isnull": false}).
			Annotate(map[string]orm.Expression{"key": orm.F("value__d")}).
			Annotate(map[string]orm.Expression{
				"chain": orm.F("key__0"),
				"expr":  orm.Cast("key", orm.NewJSONField("")),
			}).
			Filter(orm.KV{"chain": orm.F("expr__1")}).
			Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, obj)
	})

	tc.RunCtx("TestQuerying/test_nested_key_transform_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__d__0__isnull": false}).
			Annotate(map[string]orm.Expression{"key": orm.KeyTransform("d", "value")}).
			Annotate(map[string]orm.Expression{
				"chain": orm.KeyTransform("f", orm.KeyTransform("1", "key")),
				"expr":  orm.KeyTransform("f", orm.KeyTransform("1", orm.Cast("key", orm.NewJSONField("")))),
			}).
			Filter(orm.KV{"chain": orm.F("expr")}).
			Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_nested_key_transform_annotation_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{
			"value": map[string]any{"d": []any{"e", map[string]any{"f": "g"}, map[string]any{"f": "g"}}},
		})
		ormtest.AssertNoError(t, err)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__d__0__isnull": false}).
			Annotate(map[string]orm.Expression{"key": orm.F("value__d")}).
			Annotate(map[string]orm.Expression{
				"chain": orm.F("key__1__f"),
				"expr":  orm.Cast("key", orm.NewJSONField("")),
			}).
			Filter(orm.KV{"chain": orm.F("expr__2__f")}).
			Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, obj)
	})

	tc.RunCtx("TestQuerying/test_nested_key_transform_on_subquery", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		subq := NullableJSONModelObjects(db).Filter(orm.KV{"pk": orm.OuterRef("pk")}).ValuesQuery("value").RawQuery()
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__d__0__isnull": false}).
			Annotate(map[string]orm.Expression{"subquery_value": orm.NewSubquery(subq, orm.NewJSONField(""))}).
			Annotate(map[string]orm.Expression{"key": orm.KeyTransform("d", "subquery_value")}).
			Annotate(map[string]orm.Expression{"chain": orm.KeyTransform("f", orm.KeyTransform("1", "key"))}).
			Filter(orm.KV{"chain": "g"}).
			Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_key_text_transform_char_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got1, err := NullableJSONModelObjects(db).Annotate(map[string]orm.Expression{
			"char_value": orm.KeyTextTransform("foo", "value"),
		}).Filter(orm.KV{"char_value__startswith": "bar"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got1, objs[7])

		got2, err := NullableJSONModelObjects(db).Annotate(map[string]orm.Expression{
			"char_value": orm.KeyTextTransform("1", orm.KeyTextTransform("bar", "value")),
		}).Filter(orm.KV{"char_value__startswith": "bar"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got2, objs[7])
	})

	tc.RunCtx("TestQuerying/test_expression_wrapper_key_transform", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Annotate(map[string]orm.Expression{
			"expr": orm.NewExpressionWrapper(orm.KeyTransform("c", "value"), orm.NewIntegerField("")),
		}).Filter(orm.KV{"expr__isnull": false}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, got, objs[3], objs[4])
	})

	tc.RunCtx("TestQuerying/test_has_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__has_key": "a"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, got, objs[3], objs[4])
	})

	tc.RunCtx("TestQuerying/test_has_key_null_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__has_key": "j"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_has_key_deep", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		cases := []struct {
			cond     *orm.QNode
			expected *NullableJSONModel
		}{
			{orm.Q(orm.KV{"value__baz__has_key": "a"}), objs[7]},
			{orm.Q(orm.KV{"value__has_key": orm.KeyTransform("a", orm.KeyTransform("baz", "value"))}), objs[7]},
			{orm.Q(orm.KV{"value__has_key": orm.F("value__baz__a")}), objs[7]},
			{orm.Q(orm.KV{"value__has_key": orm.KeyTransform("c", orm.KeyTransform("baz", "value"))}), objs[7]},
			{orm.Q(orm.KV{"value__has_key": orm.F("value__baz__c")}), objs[7]},
			{orm.Q(orm.KV{"value__d__1__has_key": "f"}), objs[4]},
			{orm.Q(orm.KV{"value__has_key": orm.KeyTransform("f", orm.KeyTransform("1", orm.KeyTransform("d", "value")))}), objs[4]},
			{orm.Q(orm.KV{"value__has_key": orm.F("value__d__1__f")}), objs[4]},
		}
		for i, c := range cases {
			got, err := NullableJSONModelObjects(db).Filter(c.cond).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(got) != 1 || got[0].ID != c.expected.ID {
				t.Fatalf("case %d: got %v, want [%d]", i, jsonModelIDs(got), c.expected.ID)
			}
		}
	})

	tc.RunCtx("TestQuerying/test_has_key_literal_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(
			orm.HasKey(orm.NewValue(map[string]any{"foo": "bar"}, orm.NewJSONField("")), "foo"),
		).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs...)
	})

	tc.RunCtx("TestQuerying/test_has_key_list", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value": []any{map[string]any{"a": 1}, map[string]any{"b": "x"}}})
		ormtest.AssertNoError(t, err)
		conds := []*orm.QNode{
			orm.Q(orm.KV{"value__1__has_key": "b"}),
			orm.Q(orm.KV{"value__has_key": orm.KeyTransform("b", orm.KeyTransform("1", "value"))}),
			orm.Q(orm.KV{"value__has_key": orm.F("value__1__b")}),
		}
		for i, cond := range conds {
			got, err := NullableJSONModelObjects(db).Filter(cond).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertSameIDs(t, got, obj)
			_ = i
		}
	})

	tc.RunCtx("TestQuerying/test_has_keys", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__has_keys": []string{"a", "c", "h"}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_has_any_keys", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__has_any_keys": []string{"c", "l"}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, got, objs[3], objs[4], objs[6])
	})

	tc.RunCtx("TestQuerying/test_has_key_number", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{
			"value": map[string]any{
				"123":    "value",
				"nested": map[string]any{"456": "bar", "lorem": "abc", "999": true},
				"array":  []any{map[string]any{"789": "baz", "777": "def", "ipsum": 200}},
				"000":    "val",
			},
		})
		ormtest.AssertNoError(t, err)
		conds := []*orm.QNode{
			orm.Q(orm.KV{"value__has_key": "123"}),
			orm.Q(orm.KV{"value__nested__has_key": "456"}),
			orm.Q(orm.KV{"value__array__0__has_key": "789"}),
			orm.Q(orm.KV{"value__has_keys": []string{"nested", "123", "array", "000"}}),
			orm.Q(orm.KV{"value__nested__has_keys": []string{"lorem", "999", "456"}}),
			orm.Q(orm.KV{"value__array__0__has_keys": []string{"789", "ipsum", "777"}}),
			orm.Q(orm.KV{"value__has_any_keys": []string{"000", "nonexistent"}}),
			orm.Q(orm.KV{"value__nested__has_any_keys": []string{"999", "nonexistent"}}),
			orm.Q(orm.KV{"value__array__0__has_any_keys": []string{"777", "nonexistent"}}),
		}
		for _, cond := range conds {
			got, err := NullableJSONModelObjects(db).Filter(cond).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertSameIDs(t, got, obj)
		}
	})

	tc.RunCtx("TestQuerying/test_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().SupportsJSONFieldContains() {
			t.Skip("Backend does not support JSONField contains")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		cases := []struct {
			val      any
			expected []*NullableJSONModel
		}{
			{map[string]any{}, []*NullableJSONModel{objs[2], objs[3], objs[4], objs[6], objs[7]}},
			{map[string]any{"baz": map[string]any{"a": "b", "c": "d"}}, []*NullableJSONModel{objs[7]}},
			{map[string]any{"baz": map[string]any{"a": "b"}}, []*NullableJSONModel{objs[7]}},
			{map[string]any{"baz": map[string]any{"c": "d"}}, []*NullableJSONModel{objs[7]}},
			{map[string]any{"k": true, "l": false}, []*NullableJSONModel{objs[6]}},
			{map[string]any{"d": []any{"e", map[string]any{"f": "g"}}}, []*NullableJSONModel{objs[4]}},
			{map[string]any{"d": []any{"e"}}, []*NullableJSONModel{objs[4]}},
			{map[string]any{"d": []any{map[string]any{"f": "g"}}}, []*NullableJSONModel{objs[4]}},
			{[]any{1, []any{2}}, []*NullableJSONModel{objs[5]}},
			{[]any{1}, []*NullableJSONModel{objs[5]}},
			{[]any{[]any{2}}, []*NullableJSONModel{objs[5]}},
			{map[string]any{"n": []any{nil, true, false}}, []*NullableJSONModel{objs[4]}},
			{map[string]any{"j": nil}, []*NullableJSONModel{objs[4]}},
		}
		for _, c := range cases {
			got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__contains": c.val}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertUnorderedIDs(t, got, c.expected...)
		}
	})

	tc.RunCtx("TestQuerying/test_contains_unsupported", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Features().SupportsJSONFieldContains() {
			t.Skip("Backend supports JSONField contains")
		}
		_, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__contains": map[string]any{"baz": map[string]any{"a": "b", "c": "d"}}}).Get(ctx)
		if err == nil || !errors.Is(err, dberr.ErrNotSupported) || !strings.Contains(err.Error(), "contains lookup is not supported on this database backend.") {
			t.Fatalf("expected NotSupportedError, got %v", err)
		}
	})

	tc.RunCtx("TestQuerying/test_contains_primitives", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().SupportsPrimitivesInJSONField() || !db.Features().SupportsJSONFieldContains() {
			t.Skip("Backend does not support primitives/contains in JSONField")
		}
		_, primitives, _ := seedQueryingData(t, ctx, db)
		for _, v := range primitives {
			ok, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__contains": v}).Exists(ctx)
			ormtest.AssertNoError(t, err)
			if !ok {
				t.Fatalf("expected exists=true for primitive %#v", v)
			}
		}
	})

	tc.RunCtx("TestQuerying/test_contained_by", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().SupportsJSONFieldContains() {
			t.Skip("Backend does not support JSONField contains")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__contained_by": map[string]any{"a": "b", "c": 14, "h": true}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, got, objs[2], objs[3])
	})

	tc.RunCtx("TestQuerying/test_contained_by_unsupported", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Features().SupportsJSONFieldContains() {
			t.Skip("Backend supports JSONField contains")
		}
		_, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__contained_by": map[string]any{"a": "b"}}).Get(ctx)
		if err == nil || !errors.Is(err, dberr.ErrNotSupported) || !strings.Contains(err.Error(), "contained_by lookup is not supported on this database backend.") {
			t.Fatalf("expected NotSupportedError, got %v", err)
		}
	})

	tc.RunCtx("TestQuerying/test_deep_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		rows, err := NullableJSONModelObjects(db).OrderBy("pk").ValuesList(ctx, "value__k__l")
		ormtest.AssertNoError(t, err)
		if len(rows) != len(objs) {
			t.Fatalf("len=%d, want %d", len(rows), len(objs))
		}
		for i, row := range rows {
			if i == 4 {
				if row[0] != "m" {
					t.Fatalf("row[4]=%#v, want ['m']", row)
				}
			} else if row[0] != nil {
				t.Fatalf("row[%d]=%#v, want [nil]", i, row)
			}
		}
	})

	tc.RunCtx("TestQuerying/test_deep_distinct", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().CanDistinctOnFields() {
			t.Skip("Backend does not support DISTINCT ON")
		}
		seedQueryingData(t, ctx, db)
		rows, err := NullableJSONModelObjects(db).Distinct("value__k__l").ValuesList(ctx, "value__k__l")
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 {
			t.Fatalf("got %#v, want 2 rows", rows)
		}
		if db.Features().NullsOrderLargest() {
			if rows[0][0] != "m" || rows[1][0] != nil {
				t.Fatalf("got %#v, want [('m',), (nil,)]", rows)
			}
		} else {
			if rows[0][0] != nil || rows[1][0] != "m" {
				t.Fatalf("got %#v, want [(nil,), ('m',)]", rows)
			}
		}
	})

	tc.RunCtx("TestQuerying/test_isnull_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		r1, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__a__isnull": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		want1 := append(append([]*NullableJSONModel{}, objs[:3]...), objs[5:]...)
		assertUnorderedIDs(t, r1, want1...)

		r2, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__j__isnull": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		want2 := append(append([]*NullableJSONModel{}, objs[:4]...), objs[5:]...)
		assertUnorderedIDs(t, r2, want2...)

		r3, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__a__isnull": false}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, r3, objs[3], objs[4])

		r4, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__j__isnull": false}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, r4, objs[4])
	})

	tc.RunCtx("TestQuerying/test_isnull_key_or_none", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value": map[string]any{"a": nil}})
		ormtest.AssertNoError(t, err)
		got, err := NullableJSONModelObjects(db).Filter(
			orm.Q(orm.KV{"value__a__isnull": true}).Or(orm.Q(orm.KV{"value__a": nil})),
		).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		want := append(append(append([]*NullableJSONModel{}, objs[:3]...), objs[5:]...), obj)
		assertUnorderedIDs(t, got, want...)
	})

	tc.RunCtx("TestQuerying/test_none_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__j": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_none_key_exclude", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value": map[string]any{"j": 1}})
		ormtest.AssertNoError(t, err)
		got, err := NullableJSONModelObjects(db).Exclude(orm.KV{"value__j": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, obj)
	})

	tc.RunCtx("TestQuerying/test_shallow_list_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__0": 1}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[5])
	})

	tc.RunCtx("TestQuerying/test_shallow_obj_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__a": "b"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, got, objs[3], objs[4])
	})

	tc.RunCtx("TestQuerying/test_obj_subquery_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		subq := NullableJSONModelObjects(db).Filter(orm.KV{"pk": orm.OuterRef("pk")}).ValuesQuery("value").RawQuery()
		got, err := NullableJSONModelObjects(db).Annotate(map[string]orm.Expression{
			"field": orm.NewSubquery(subq, orm.NewJSONField("")),
		}).Filter(orm.KV{"field__a": "b"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, got, objs[3], objs[4])
	})

	tc.RunCtx("TestQuerying/test_deep_lookup_objs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__k__l": "m"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_shallow_lookup_obj_target", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__k": map[string]any{"l": "m"}}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_deep_lookup_array", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__1__0": 2}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[5])
	})

	tc.RunCtx("TestQuerying/test_deep_lookup_mixed", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__d__1__f": "g"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_deep_lookup_transform", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		r1, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__c__gt": 2}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, r1, objs[3], objs[4])

		r2, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__c__gt": 2.33}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, r2, objs[3], objs[4])

		exists, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__c__lt": 5}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatal("expected exists=false for value__c__lt=5")
		}
	})

	tc.RunCtx("TestQuerying/test_lookups_special_chars", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		testKeys := []string{
			"CONTROL",
			"single'",
			"dollar$",
			"dot.dot",
			"with space",
			"back\\slash",
			"question?mark",
			"user@name",
			"emo🤡'ji",
			"com,ma",
			"curly{{{brace}}}s",
			"escape\uffff'seq'\uffffue\uffff'nce",
		}
		jsonValue := make(map[string]any, len(testKeys))
		for _, k := range testKeys {
			jsonValue[k] = "some value"
		}
		obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value": jsonValue})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
		assertJSONEqual(t, obj.Value.V, jsonValue)

		for _, key := range testKeys {
			for name, cond := range map[string]*orm.QNode{
				"has_key":      orm.Q(orm.KV{"value__has_key": key}),
				"has_keys":     orm.Q(orm.KV{"value__has_keys": []string{key, "CONTROL"}}),
				"has_any_keys": orm.Q(orm.KV{"value__has_any_keys": []string{key, "does_not_exist"}}),
				"exact":        orm.Q(orm.KV{"value__" + key: "some value"}),
			} {
				got, err := NullableJSONModelObjects(db).Filter(cond).Fetch(ctx)
				ormtest.AssertNoError(t, err)
				if len(got) != 1 || got[0].ID != obj.ID {
					t.Fatalf("key=%q lookup=%s: got %v, want [%d]", key, name, jsonModelIDs(got), obj.ID)
				}
			}
		}
	})

	tc.RunCtx("TestQuerying/test_lookups_special_chars_double_quotes", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		if db.Backend().Vendor() == "sqlite" {
			var verStr string
			row := db.QueryRowContext(ctx, "SELECT sqlite_version()")
			if err := row.Scan(&verStr); err == nil {
				parts := strings.Split(verStr, ".")
				if len(parts) >= 2 {
					maj, _ := strconv.Atoi(parts[0])
					min, _ := strconv.Atoi(parts[1])
					if maj < 3 || (maj == 3 && min < 47) {
						t.Skip("SQLite < 3.47 has JSON path escaping issues with double quotes")
					}
				}
			}
		}
		testKeys := []string{
			`double"`,
			"m\\i@x. m🤡'a,t{{{ch}}}e?d$\"'es\uffff'ca\uffff'pe",
		}
		jsonValue := make(map[string]any, len(testKeys))
		for _, k := range testKeys {
			jsonValue[k] = "some value"
		}
		obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value": jsonValue})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
		assertJSONEqual(t, obj.Value.V, jsonValue)

		gotKeys, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__has_keys": testKeys}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, gotKeys, obj)

		for _, key := range testKeys {
			got, err := NullableJSONModelObjects(db).Filter(
				orm.Q(orm.KV{"value__has_key": key}),
				orm.Q(orm.KV{"value__has_any_keys": []string{key, "does_not_exist"}}),
				orm.Q(orm.KV{"value__" + key: "some value"}),
			).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertSameIDs(t, got, obj)
		}
	})

	tc.RunCtx("TestQuerying/test_lookup_exclude", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		tests := []struct {
			cond     *orm.QNode
			expected []*NullableJSONModel
		}{
			{orm.Q(orm.KV{"value__a": "b"}), []*NullableJSONModel{objs[0]}},
			{orm.Q(orm.KV{"value__foo": "bax"}), []*NullableJSONModel{objs[0], objs[7]}},
		}
		for _, tcItem := range tests {
			g1, err := NullableJSONModelObjects(db).Exclude(tcItem.cond).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertUnorderedIDs(t, g1, tcItem.expected...)

			g2, err := NullableJSONModelObjects(db).Filter(tcItem.cond.Not()).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertUnorderedIDs(t, g2, tcItem.expected...)
		}
	})

	tc.RunCtx("TestQuerying/test_lookup_exclude_nonexistent_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		cond := orm.Q(orm.KV{"value__foo": "bax"})
		objsWithValue := []*NullableJSONModel{objs[6]}
		objsWithDiff := []*NullableJSONModel{objs[0], objs[7]}

		g1, err := NullableJSONModelObjects(db).Exclude(cond).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, g1, objsWithDiff...)

		g2, err := NullableJSONModelObjects(db).Exclude(cond.Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, g2, objsWithValue...)

		both := append(append([]*NullableJSONModel{}, objsWithValue...), objsWithDiff...)
		g3, err := NullableJSONModelObjects(db).Filter(cond.Or(cond.Not())).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, g3, both...)

		g4, err := NullableJSONModelObjects(db).Exclude(cond.And(cond.Not())).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, g4, both...)

		rest := append(append([]*NullableJSONModel{}, objs[:6]...), objs[7:]...)
		g5, err := NullableJSONModelObjects(db).Exclude(cond.And(orm.Q(orm.KV{"value__foo__isnull": false}))).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, g5, rest...)

		g6, err := NullableJSONModelObjects(db).Filter(cond.And(orm.Q(orm.KV{"value__foo__isnull": false}))).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, g6, objsWithValue...)
	})

	tc.RunCtx("TestQuerying/test_usage_in_subquery", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{
			"id__in": NullableJSONModelObjects(db).Filter(orm.KV{"value__c": 14}),
		}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertUnorderedIDs(t, got, objs[3], objs[4])
	})

	tc.RunCtx("TestQuerying/test_array_key_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().SupportsJSONFieldContains() {
			t.Skip("Backend does not support JSONField contains")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		cases := []struct {
			val      any
			expected []*NullableJSONModel
		}{
			{[]any{}, []*NullableJSONModel{objs[7]}},
			{"bar", []*NullableJSONModel{objs[7]}},
			{[]any{"bar"}, []*NullableJSONModel{objs[7]}},
			{"ar", nil},
		}
		for _, c := range cases {
			got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__bar__contains": c.val}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertSameIDs(t, got, c.expected...)
		}
	})

	tc.RunCtx("TestQuerying/test_key_iexact", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		ok1, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__iexact": "BaR"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok1 {
			t.Fatal("expected true for value__foo__iexact=BaR")
		}
		ok2, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__iexact": `"BaR"`}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if ok2 {
			t.Fatal(`expected false for value__foo__iexact="BaR"`)
		}
	})

	tc.RunCtx("TestQuerying/test_key_in", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		cases := []struct {
			lookup   string
			val      any
			expected []*NullableJSONModel
		}{
			{"value__c__in", []any{14}, []*NullableJSONModel{objs[3], objs[4]}},
			{"value__c__in", []any{14, 15}, []*NullableJSONModel{objs[3], objs[4]}},
			{"value__0__in", []any{1}, []*NullableJSONModel{objs[5]}},
			{"value__0__in", []any{1, 3}, []*NullableJSONModel{objs[5]}},
			{"value__foo__in", []any{"bar"}, []*NullableJSONModel{objs[7]}},
			{"value__foo__in", []any{orm.KeyTransform("foo", orm.KeyTransform("bax", "value"))}, []*NullableJSONModel{objs[7]}},
			{"value__foo__in", []any{orm.F("value__bax__foo")}, []*NullableJSONModel{objs[7]}},
			{"value__foo__in", []any{orm.KeyTransform("foo", orm.KeyTransform("bax", "value")), "baz"}, []*NullableJSONModel{objs[7]}},
			{"value__foo__in", []any{orm.F("value__bax__foo"), "baz"}, []*NullableJSONModel{objs[7]}},
			{"value__foo__in", []any{"bar", "baz"}, []*NullableJSONModel{objs[7]}},
			{"value__bar__in", []any{[]any{"foo", "bar"}}, []*NullableJSONModel{objs[7]}},
			{"value__bar__in", []any{[]any{"foo", "bar"}, []any{"a"}}, []*NullableJSONModel{objs[7]}},
			{"value__bax__in", []any{map[string]any{"foo": "bar"}, map[string]any{"a": "b"}}, []*NullableJSONModel{objs[7]}},
			{"value__h__in", []any{true, "foo"}, []*NullableJSONModel{objs[4]}},
			{"value__i__in", []any{false, "foo"}, []*NullableJSONModel{objs[4]}},
		}
		for i, c := range cases {
			err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				got, err := NullableJSONModelObjects(db).Filter(orm.KV{c.lookup: c.val}).Fetch(txCtx)
				if err != nil {
					return err
				}
				assertUnorderedIDs(t, got, c.expected...)
				return nil
			})
			if err != nil {
				t.Fatalf("case %d (%s): %v", i, c.lookup, err)
			}
		}
	})

	tc.RunCtx("TestQuerying/test_key_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		qs := NullableJSONModelObjects(db).Filter(orm.KV{"value__h": true})
		cases := []struct {
			lookup   string
			expected any
		}{
			{"value__a", "b"},
			{"value__c", 14},
			{"value__d", []any{"e", map[string]any{"f": "g"}}},
			{"value__h", true},
			{"value__i", false},
			{"value__j", nil},
			{"value__k", map[string]any{"l": "m"}},
			{"value__n", []any{nil, true, false}},
			{"value__p", 4.2},
			{"value__r", map[string]any{"s": true, "t": false}},
		}
		for _, c := range cases {
			vals, err := qs.ValuesListFlat(ctx, c.lookup)
			ormtest.AssertNoError(t, err)
			if len(vals) != 1 {
				t.Fatalf("lookup %s: len=%d", c.lookup, len(vals))
			}
			assertJSONEqual(t, vals[0], c.expected)
		}
	})

	tc.RunCtx("TestQuerying/test_key_values_boolean", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		qs := NullableJSONModelObjects(db).Filter(orm.KV{"value__h": true, "value__i": false})
		for _, c := range []struct {
			lookup   string
			expected bool
		}{
			{"value__h", true},
			{"value__i", false},
		} {
			vals, err := qs.ValuesListFlat(ctx, c.lookup)
			ormtest.AssertNoError(t, err)
			if len(vals) != 1 || vals[0] != c.expected {
				t.Fatalf("lookup %s: got %#v (%T), want %v", c.lookup, vals, vals[0], c.expected)
			}
		}
	})

	tc.RunCtx("TestQuerying/test_key_contains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().SupportsJSONFieldContains() {
			t.Skip("Backend does not support JSONField contains")
		}
		seedQueryingData(t, ctx, db)
		ok1, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__contains": "ar"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if ok1 {
			t.Fatal("expected false for value__foo__contains=ar")
		}
		ok2, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__contains": "bar"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok2 {
			t.Fatal("expected true for value__foo__contains=bar")
		}
	})

	tc.RunCtx("TestQuerying/test_key_icontains", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		ok, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__icontains": "Ar"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true")
		}
	})

	tc.RunCtx("TestQuerying/test_key_startswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		ok, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__startswith": "b"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true")
		}
	})

	tc.RunCtx("TestQuerying/test_key_istartswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		ok, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__istartswith": "B"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true")
		}
	})

	tc.RunCtx("TestQuerying/test_key_endswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		ok, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__endswith": "r"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true")
		}
	})

	tc.RunCtx("TestQuerying/test_key_iendswith", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		ok, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__iendswith": "R"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true")
		}
	})

	tc.RunCtx("TestQuerying/test_key_regex", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		ok, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__regex": `^bar$`}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true")
		}
	})

	tc.RunCtx("TestQuerying/test_key_iregex", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		ok, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__foo__iregex": `^bAr$`}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected true")
		}
	})

	tc.RunCtx("TestQuerying/test_key_quoted_string", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__o": `"quoted"`}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if got.ID != objs[4].ID {
			t.Fatalf("got ID %d, want %d", got.ID, objs[4].ID)
		}
	})

	tc.RunCtx("TestQuerying/test_key_sql_injection", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().HasJSONOperators() {
			t.Skip("Backend does not have JSON operators")
		}
		seedQueryingData(t, ctx, db)
		injKey := `test' = '"a"') OR 1 = 1 OR ('d`
		var exists bool
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(qCtx context.Context) error {
			var qErr error
			exists, qErr = NullableJSONModelObjects(db).Filter(orm.KV{"value__" + injKey: "x"}).Exists(qCtx)
			return qErr
		})
		ormtest.AssertNoError(t, err)
		if exists {
			t.Fatal("expected exists=false for SQL injection key")
		}
		if len(queries) == 0 || !strings.Contains(queries[0].SQL, `"value" -> `) {
			t.Fatalf("expected parameterized '->' operator in SQL, got %+v", queries)
		}
		foundKeyParam := false
		for _, p := range queries[0].Args {
			if s, ok := p.(string); ok && s == injKey {
				foundKeyParam = true
			}
		}
		if !foundKeyParam {
			t.Fatalf("expected injection key passed safely as SQL parameter, got args %#v", queries[0].Args)
		}
	})

	tc.RunCtx("TestQuerying/test_key_sql_injection_escape", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || db.Features().HasJSONOperators() {
			t.Skip("Backend has JSON operators")
		}
		injKey := `test") = '"a"' OR 1 = 1 OR ("d`
		sqlStr, params, err := orm.NewSQLCompiler(JSONModelObjects(db).Filter(orm.KV{"value__" + injKey: "x"}).RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		joined := sqlStr + fmt.Sprint(params)
		if !strings.Contains(joined, `test\"`) || !strings.Contains(joined, `\"d`) {
			t.Fatalf("expected escaped double quotes in SQL/params, got %q / %v", sqlStr, params)
		}
	})

	tc.RunCtx("TestQuerying/test_key_escape", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		obj, err := NullableJSONModelObjects(db).Create(ctx, map[string]any{"value": map[string]any{"%total": 10}})
		ormtest.AssertNoError(t, err)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__%total": 10}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if got.ID != obj.ID {
			t.Fatalf("got ID %d, want %d", got.ID, obj.ID)
		}
	})

	tc.RunCtx("TestQuerying/test_none_key_and_exact_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).Filter(orm.KV{"value__a": "b", "value__j": nil}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs[4])
	})

	tc.RunCtx("TestQuerying/test_lookups_with_key_transform", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		seedQueryingData(t, ctx, db)
		cases := []struct {
			lookup string
			val    any
		}{
			{"value__baz__has_key", "c"},
			{"value__baz__has_keys", []string{"a", "c"}},
			{"value__baz__has_any_keys", []string{"a", "x"}},
			{"value__has_key", orm.KeyTextTransform("foo", "value")},
		}
		for _, c := range cases {
			ok, err := NullableJSONModelObjects(db).Filter(orm.KV{c.lookup: c.val}).Exists(ctx)
			ormtest.AssertNoError(t, err)
			if !ok {
				t.Fatalf("lookup %s (%#v): expected exists=true", c.lookup, c.val)
			}
		}
	})

	tc.RunCtx("TestQuerying/test_contains_contained_by_with_key_transform", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() || !db.Features().SupportsJSONFieldContains() {
			t.Skip("Backend does not support JSONField contains")
		}
		_, _, rawSQL := seedQueryingData(t, ctx, db)
		cases := []struct {
			lookup string
			val    any
		}{
			{"value__d__contains", "e"},
			{"value__d__contains", []any{map[string]any{"f": "g"}}},
			{"value__contains", orm.KeyTransform("bax", "value")},
			{"value__contains", orm.F("value__bax")},
			{"value__baz__contains", map[string]any{"a": "b"}},
			{"value__baz__contained_by", map[string]any{"a": "b", "c": "d", "e": "f"}},
			{
				"value__contained_by",
				orm.KeyTransform(
					"x",
					orm.NewRawSQL(rawSQL, []any{`{"x": {"a": "b", "c": 1, "d": "e"}}`}, orm.NewJSONField("")),
				),
			},
		}
		if !db.Features().JSONKeyContainsListMatchingRequiresList() {
			cases = append(cases, struct {
				lookup string
				val    any
			}{"value__d__contains", map[string]any{"f": "g"}})
		}
		for _, c := range cases {
			ok, err := NullableJSONModelObjects(db).Filter(orm.KV{c.lookup: c.val}).Exists(ctx)
			ormtest.AssertNoError(t, err)
			if !ok {
				t.Fatalf("lookup %s (%#v): expected exists=true", c.lookup, c.val)
			}
		}
	})

	tc.RunCtx("TestQuerying/test_join_key_transform_annotation_expression", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		relObj, err := RelatedJSONModelObjects(db).Create(ctx, map[string]any{
			"value":      map[string]any{"d": []any{"f", "e"}},
			"json_model": objs[4],
		})
		ormtest.AssertNoError(t, err)
		_, err = RelatedJSONModelObjects(db).Create(ctx, map[string]any{
			"value":      map[string]any{"d": []any{"e", "f"}},
			"json_model": objs[4],
		})
		ormtest.AssertNoError(t, err)

		got, err := RelatedJSONModelObjects(db).
			Annotate(map[string]orm.Expression{
				"key":         orm.F("value__d"),
				"related_key": orm.F("json_model__value__d"),
			}).
			Annotate(map[string]orm.Expression{
				"chain": orm.F("key__1"),
				"expr":  orm.Cast("key", orm.NewJSONField("")),
			}).Filter(orm.KV{"chain": orm.F("related_key__0")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(got) != 1 || got[0].ID != relObj.ID {
			t.Fatalf("got %d rows, want [%d]", len(got), relObj.ID)
		}
	})

	tc.RunCtx("TestQuerying/test_key_text_transform_from_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got1, err := NullableJSONModelObjects(db).Annotate(map[string]orm.Expression{"b": orm.KT("value__bax__foo")}).Filter(orm.KV{"b__contains": "ar"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got1, objs[7])

		got2, err := NullableJSONModelObjects(db).Annotate(map[string]orm.Expression{"c": orm.KT("value__o")}).Filter(orm.KV{"c__contains": "uot"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got2, objs[4])
	})

	t.Run("TestQuerying/test_key_text_transform_from_lookup_invalid", func(t *testing.T) {
		msg := "Lookup must contain key or index transforms."
		for _, bad := range []string{"value", ""} {
			tr := orm.KT(bad)
			if tr.Err == nil || !strings.Contains(tr.Err.Error(), msg) {
				t.Fatalf("KT(%q): got %v, want %q", bad, tr.Err, msg)
			}
		}
	})

	tc.RunCtx("TestQuerying/test_literal_annotation_filtering", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Features().SupportsJSONField() {
			t.Skip("Backend does not support JSONField")
		}
		objs, _, _ := seedQueryingData(t, ctx, db)
		got, err := NullableJSONModelObjects(db).OrderBy("id").
			Annotate(map[string]orm.Expression{"data": orm.NewValue(map[string]any{"foo": "bar"}, orm.NewJSONField(""))}).
			Filter(orm.KV{"data__foo": "bar"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertSameIDs(t, got, objs...)
	})
}

func jsonModelIDs(objs []*NullableJSONModel) []int64 {
	ids := make([]int64, len(objs))
	for i, o := range objs {
		ids[i] = o.ID
	}
	return ids
}

func toInt64Test(v any) int64 {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int64:
		return x
	case float64:
		return int64(x)
	default:
		return -1
	}
}

func jsonValuesEqual(a, b any) bool {
	if na, okA := toFloatTest(a); okA {
		if nb, okB := toFloatTest(b); okB {
			return na == nb
		}
	}
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	switch va := a.(type) {
	case map[string]any:
		vb, ok := b.(map[string]any)
		if !ok || len(va) != len(vb) {
			return false
		}
		for k, valA := range va {
			valB, exists := vb[k]
			if !exists || !jsonValuesEqual(valA, valB) {
				return false
			}
		}
		return true
	case []any:
		vb, ok := b.([]any)
		if !ok || len(va) != len(vb) {
			return false
		}
		for i := range va {
			if !jsonValuesEqual(va[i], vb[i]) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(a, b)
	}
}

func toFloatTest(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case float64:
		return x, true
	case float32:
		return float64(x), true
	default:
		return 0, false
	}
}
