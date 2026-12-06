package db_functions

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestJSON(t *testing.T) {
	suite := newDBFunctionsSuite(t)

	// --- JSONArrayTests (9) ---

	suite.RunTestCase("JSONArrayTests/test_empty", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_array": orm.JSONArray(),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := []any{}
		if v := annRaw(got, "json_array"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_array = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONArrayTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_array": orm.JSONArray(orm.NewValue("name"), orm.F("name")),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := []any{"name", "Ivan Ivanov"}
		if v := annRaw(got, "json_array"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_array = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONArrayTests/test_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_array": orm.JSONArray(
				orm.Lower("name"),
				orm.F("alias"),
				orm.F("goes_by"),
				orm.NewValue(30000.15),
				orm.F("age").Mul(2),
			),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := []any{"ivan ivanov", "iivanov", nil, 30000.15, float64(60)}
		if v := annRaw(got, "json_array"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_array = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONArrayTests/test_nested_json_array", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_array": orm.JSONArray(orm.F("name"), orm.JSONArray(orm.F("alias"), orm.F("age"))),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := []any{"Ivan Ivanov", []any{"iivanov", float64(30)}}
		if v := annRaw(got, "json_array"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_array = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONArrayTests/test_nested_empty_json_array", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_array": orm.JSONArray(orm.F("name"), orm.JSONArray()),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := []any{"Ivan Ivanov", []any{}}
		if v := annRaw(got, "json_array"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_array = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONArrayTests/test_textfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		longText := strings.Repeat("x", 4000)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "The Title", "text": longText, "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"json_array": orm.JSONArray(orm.F("text")),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := []any{longText}
		if v := annRaw(got, "json_array"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_array mismatch")
		}
	})

	suite.RunTestCase("JSONArrayTests/test_explicit_cast", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL specific tests")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		var rows []map[string]any
		var qErr error
		queries := ormtest.CaptureQueries(t, db, func() {
			rows, qErr = AuthorObjects(db).Annotate(map[string]orm.Expression{
				"json_array": orm.JSONArray(orm.Cast("age", orm.NewCharField(""))),
			}).Values(ctx, "json_array")
		})
		ormtest.AssertNoError(t, qErr)
		if len(rows) != 1 || !reflect.DeepEqual(rows[0]["json_array"], []any{"30"}) {
			t.Fatalf("rows = %#v, want [{json_array: [30]}]", rows)
		}
		if len(queries) != 1 {
			t.Fatalf("num queries = %d, want 1", len(queries))
		}
		sql := queries[0].SQL
		if !strings.Contains(sql, "::varchar") || strings.Contains(sql, "::varchar)::varchar") {
			t.Fatalf("unexpected SQL: %s", sql)
		}
	})

	suite.RunTestCase("JSONArrayTests/test_order_by_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Bertha Berthy", "alias": "bberthy"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"arr": orm.JSONArray(orm.F("alias")),
		}).OrderBy("arr__0")
		expected, err := AuthorObjects(db).OrderBy("alias").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		wantIDs := []int64{expected[0].ID, expected[1].ID}
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, wantIDs, func(a *Author) int64 { return a.ID })
	})

	suite.RunTestCase("JSONArrayTests/test_order_by_nested_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Bertha Berthy", "alias": "bberthy"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"arr": orm.JSONArray(orm.JSONArray(orm.F("alias"))),
		}).OrderBy("-arr__0__0")
		expected, err := AuthorObjects(db).OrderBy("-alias").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		wantIDs := []int64{expected[0].ID, expected[1].ID}
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, wantIDs, func(a *Author) int64 { return a.ID })
	})

	// --- JSONArrayNotSupportedTests (1) ---

	suite.RunTestCase("JSONArrayNotSupportedTests/test_not_supported", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is true")
		}
	})

	// --- JSONArrayObjectTests (3) ---

	suite.RunTestCase("JSONArrayObjectTests/test_nested_json_array_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_array": orm.JSONArray(
				orm.JSONObject(map[string]any{
					"name1":               "name",
					"nested_json_object1": orm.JSONObject(map[string]any{"alias1": "alias", "age1": "age"}),
				}),
				orm.JSONObject(map[string]any{
					"name2":               "name",
					"nested_json_object2": orm.JSONObject(map[string]any{"alias2": "alias", "age2": "age"}),
				}),
			),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := []any{
			map[string]any{
				"name1":               "Ivan Ivanov",
				"nested_json_object1": map[string]any{"alias1": "iivanov", "age1": float64(30)},
			},
			map[string]any{
				"name2":               "Ivan Ivanov",
				"nested_json_object2": map[string]any{"alias2": "iivanov", "age2": float64(30)},
			},
		}
		if v := annRaw(got, "json_array"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_array = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONArrayObjectTests/test_nested_json_object_array", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_object": orm.JSONObject(map[string]any{
				"name": "name",
				"nested_json_array": orm.JSONArray(
					orm.JSONObject(map[string]any{"alias1": "alias", "age1": "age"}),
					orm.JSONObject(map[string]any{"alias2": "alias", "age2": "age"}),
				),
			}),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := map[string]any{
			"name": "Ivan Ivanov",
			"nested_json_array": []any{
				map[string]any{"alias1": "iivanov", "age1": float64(30)},
				map[string]any{"alias2": "iivanov", "age2": float64(30)},
			},
		}
		if v := annRaw(got, "json_object"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_object = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONArrayObjectTests/test_order_by_nested_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsJSONField() {
			t.Skip("supports_json_field is false")
		}
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Bertha Berthy", "alias": "bberthy"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"arr": orm.JSONArray(orm.JSONObject(map[string]any{"alias": orm.F("alias")})),
		}).OrderBy("-arr__0__alias")
		expected, err := AuthorObjects(db).OrderBy("-alias").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		wantIDs := []int64{expected[0].ID, expected[1].ID}
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, wantIDs, func(a *Author) int64 { return a.ID })
	})

	// --- JSONObjectTests (8) ---

	suite.RunTestCase("JSONObjectTests/test_empty", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_object": orm.JSONObject(map[string]any{}),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := map[string]any{}
		if v := annRaw(got, "json_object"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_object = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONObjectTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_object": orm.JSONObject(map[string]any{"name": "name"}),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := map[string]any{"name": "Ivan Ivanov"}
		if v := annRaw(got, "json_object"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_object = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONObjectTests/test_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_object": orm.JSONObject(map[string]any{
				"name":    orm.Lower("name"),
				"alias":   "alias",
				"goes_by": "goes_by",
				"salary":  orm.NewValue(30000.15),
				"age":     orm.F("age").Mul(2),
			}),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := map[string]any{
			"name":    "ivan ivanov",
			"alias":   "iivanov",
			"goes_by": nil,
			"salary":  30000.15,
			"age":     float64(60),
		}
		if v := annRaw(got, "json_object"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_object = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONObjectTests/test_nested_json_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_object": orm.JSONObject(map[string]any{
				"name": "name",
				"nested_json_object": orm.JSONObject(map[string]any{
					"alias": "alias",
					"age":   "age",
				}),
			}),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := map[string]any{
			"name": "Ivan Ivanov",
			"nested_json_object": map[string]any{
				"alias": "iivanov",
				"age":   float64(30),
			},
		}
		if v := annRaw(got, "json_object"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_object = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONObjectTests/test_nested_empty_json_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)

		got, err := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"json_object": orm.JSONObject(map[string]any{
				"name":               "name",
				"nested_json_object": orm.JSONObject(map[string]any{}),
			}),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := map[string]any{
			"name":               "Ivan Ivanov",
			"nested_json_object": map[string]any{},
		}
		if v := annRaw(got, "json_object"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_object = %#v, want %#v", v, want)
		}
	})

	suite.RunTestCase("JSONObjectTests/test_textfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		longText := strings.Repeat("x", 4000)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "The Title", "text": longText, "written": time.Now().UTC()})
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Annotate(map[string]orm.Expression{
			"json_object": orm.JSONObject(map[string]any{"text": orm.F("text")}),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		want := map[string]any{"text": longText}
		if v := annRaw(got, "json_object"); !reflect.DeepEqual(v, want) {
			t.Fatalf("json_object mismatch")
		}
	})

	suite.RunTestCase("JSONObjectTests/test_order_by_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Bertha Berthy", "alias": "bberthy"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"attrs": orm.JSONObject(map[string]any{"alias": orm.F("alias")}),
		}).OrderBy("attrs__alias")
		expected, err := AuthorObjects(db).OrderBy("alias").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		wantIDs := []int64{expected[0].ID, expected[1].ID}
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, wantIDs, func(a *Author) int64 { return a.ID })
	})

	suite.RunTestCase("JSONObjectTests/test_order_by_nested_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Ivan Ivanov", "alias": "iivanov"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Bertha Berthy", "alias": "bberthy"})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).Annotate(map[string]orm.Expression{
			"attrs": orm.JSONObject(map[string]any{
				"nested": orm.JSONObject(map[string]any{"alias": orm.F("alias")}),
			}),
		}).OrderBy("-attrs__nested__alias")
		expected, err := AuthorObjects(db).OrderBy("-alias").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		wantIDs := []int64{expected[0].ID, expected[1].ID}
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, wantIDs, func(a *Author) int64 { return a.ID })
	})

	// --- JSONObjectNotSupportedTests (1) ---

	suite.RunTestCase("JSONObjectNotSupportedTests/test_not_supported", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Features().SupportsJSONField() {
			t.Skip("has_json_object_function is true")
		}
	})
}
