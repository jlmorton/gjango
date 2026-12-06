package expressions

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func seedValuesExpressionsData(t *testing.T, tc *ormtest.TestCase) (*Employee, *Employee, *Employee) {
	t.Helper()
	ctx := tc.Ctx()
	db := tc.DB()
	e1, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Joe", "lastname": "Smith", "salary": int64(10)})
	ormtest.AssertNoError(t, err)
	e2, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Frank", "lastname": "Meyer", "salary": int64(20)})
	ormtest.AssertNoError(t, err)
	e3, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Max", "lastname": "Mustermann", "salary": int64(30)})
	ormtest.AssertNoError(t, err)
	_, err = CompanyObjects(db).Create(ctx, orm.KV{"name": "Example Inc.", "num_employees": 2300, "num_chairs": 5, "ceo": e1})
	ormtest.AssertNoError(t, err)
	_, err = CompanyObjects(db).Create(ctx, orm.KV{"name": "Foobar Ltd.", "num_employees": 3, "num_chairs": 4, "ceo": e2})
	ormtest.AssertNoError(t, err)
	_, err = CompanyObjects(db).Create(ctx, orm.KV{"name": "Test GmbH", "num_employees": 32, "num_chairs": 1, "ceo": e3})
	ormtest.AssertNoError(t, err)
	return e1, e2, e3
}

func craftedAliases(includeDataPrefix bool) []string {
	var out []string
	prefix := ""
	if includeDataPrefix {
		prefix = "data__"
	}
	out = append(out, prefix+`injected_name" from "expressions_company"; --`)
	for c := 0; c < 32; c++ {
		if includeDataPrefix {
			out = append(out, prefix+string(rune(c)))
		} else {
			out = append(out, fmt.Sprintf("name%c", rune(c)))
		}
	}
	for c := 0x7f; c < 0xa0; c++ {
		if includeDataPrefix {
			out = append(out, prefix+string(rune(c)))
		} else {
			out = append(out, fmt.Sprintf("name%c", rune(c)))
		}
	}
	return out
}

func TestValuesExpressions(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	suite.RunTestCase("ValuesExpressionsTests/test_values_expression", func(t *testing.T, tc *ormtest.TestCase) {
		seedValuesExpressionsData(t, tc)
		rows, err := CompanyObjects(tc.DB()).ValuesQueryExpr(nil, map[string]orm.Expression{
			"salary": orm.F("ceo__salary"),
		}).OrderBy("ceo__salary").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"salary": int64(10)},
			{"salary": int64(20)},
			{"salary": int64(30)},
		})
	})

	suite.RunTestCase("ValuesExpressionsTests/test_values_expression_alias_sql_injection", func(t *testing.T, tc *ormtest.TestCase) {
		seedValuesExpressionsData(t, tc)
		msg := "Column aliases cannot contain whitespace characters, hashes, control characters, quotation marks, semicolons, or SQL comments."
		for _, crafted := range craftedAliases(false) {
			err := CompanyObjects(tc.DB()).ValuesQueryExpr(nil, map[string]orm.Expression{
				crafted: orm.F("ceo__salary"),
			}).Err()
			if err == nil || !strings.Contains(err.Error(), msg) {
				t.Fatalf("expected alias error for %q, got %v", crafted, err)
			}
		}
	})

	suite.RunTestCase("ValuesExpressionsTests/test_values_expression_alias_sql_injection_json_field", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsJSONField() {
			t.Skip("backend does not support JSONField")
		}
		msg := "Column aliases cannot contain whitespace characters, hashes, control characters, quotation marks, semicolons, or SQL comments."
		for _, crafted := range craftedAliases(true) {
			err := JSONFieldModelObjects(tc.DB()).ValuesQuery(crafted).Err()
			if err == nil || !strings.Contains(err.Error(), msg) {
				t.Fatalf("ValuesQuery(%q): expected alias error, got %v", crafted, err)
			}
			err2 := JSONFieldModelObjects(tc.DB()).ValuesListQuery(crafted).Err()
			if err2 == nil || !strings.Contains(err2.Error(), msg) {
				t.Fatalf("ValuesListQuery(%q): expected alias error, got %v", crafted, err2)
			}
		}
	})

	suite.RunTestCase("ValuesExpressionsTests/test_values_expression_alias_bilateral_transform_null", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsJSONField() {
			t.Skip("backend does not support JSONField")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		orm.RegisterFieldClassTransform("CharField", "bilat_lower", func(lhs orm.Expression) *orm.Transform {
			return &orm.Transform{
				BaseExpression: orm.BaseExpression{OutputField: orm.NewCharField("")},
				LookupName:     "bilat_lower",
				Lhs:            lhs,
				Bilateral:      true,
				CustomSQL: func(tr *orm.Transform, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
					s, p, err := compiler.Compile(tr.Lhs)
					if err != nil {
						return "", nil, err
					}
					return fmt.Sprintf("LOWER(%s)", s), p, nil
				},
			}
		})
		t.Cleanup(func() {
			orm.UnregisterFieldClassTransform("CharField", "bilat_lower")
		})
		_, err := JSONFieldModelObjects(db).Create(ctx, orm.KV{"data": map[string]any{}, "name": "this"})
		ormtest.AssertNoError(t, err)
		_, err = JSONFieldModelObjects(db).Create(ctx, orm.KV{"data": map[string]any{}, "name": "that"})
		ormtest.AssertNoError(t, err)

		rows, err := JSONFieldModelObjects(db).Filter(orm.KV{
			"name__bilat_lower__in": []any{nil, "this", "that"},
		}).ValuesQuery("data__missing", "name").Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"data__missing": nil, "name": "this"},
			{"data__missing": nil, "name": "that"},
		}, false)
	})

	suite.RunTestCase("ValuesExpressionsTests/test_values_expression_group_by", func(t *testing.T, tc *ormtest.TestCase) {
		seedValuesExpressionsData(t, tc)
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Joe", "lastname": "Jones", "salary": int64(2)})
		ormtest.AssertNoError(t, err)

		joes := EmployeeObjects(db).Filter(orm.KV{"firstname": "Joe"})
		rows1, err := joes.ValuesQueryExpr([]string{"firstname"}, map[string]orm.Expression{
			"sum_salary": orm.Sum("salary"),
		}).OrderBy("sum_salary").Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows1, []map[string]any{
			{"firstname": "Joe", "sum_salary": int64(2)},
			{"firstname": "Joe", "sum_salary": int64(10)},
		})

		rows2, err := joes.ValuesQuery("firstname").Annotate(map[string]orm.Expression{
			"sum_salary": orm.Sum("salary"),
		}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows2, []map[string]any{
			{"firstname": "Joe", "sum_salary": int64(12)},
		})
	})

	suite.RunTestCase("ValuesExpressionsTests/test_chained_values_with_expression", func(t *testing.T, tc *ormtest.TestCase) {
		seedValuesExpressionsData(t, tc)
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Joe", "lastname": "Jones", "salary": int64(2)})
		ormtest.AssertNoError(t, err)

		joes := EmployeeObjects(db).Filter(orm.KV{"firstname": "Joe"}).ValuesQuery("firstname")
		rows1, err := joes.ValuesQueryExpr([]string{"firstname"}, map[string]orm.Expression{
			"sum_salary": orm.Sum("salary"),
		}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows1, []map[string]any{
			{"firstname": "Joe", "sum_salary": int64(12)},
		})

		rows2, err := joes.ValuesQueryExpr(nil, map[string]orm.Expression{
			"sum_salary": orm.Sum("salary"),
		}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows2, []map[string]any{
			{"sum_salary": int64(12)},
		})
	})

	suite.RunTestCase("ValuesExpressionsTests/test_values_list_expression", func(t *testing.T, tc *ormtest.TestCase) {
		seedValuesExpressionsData(t, tc)
		rows, err := CompanyObjects(tc.DB()).ValuesListQueryExpr("name", orm.F("ceo__salary")).Rows(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, [][]any{
			{"Example Inc.", int64(10)},
			{"Foobar Ltd.", int64(20)},
			{"Test GmbH", int64(30)},
		}, false)
	})

	suite.RunTestCase("ValuesExpressionsTests/test_values_list_expression_flat", func(t *testing.T, tc *ormtest.TestCase) {
		seedValuesExpressionsData(t, tc)
		vals, err := CompanyObjects(tc.DB()).ValuesListQueryExpr(orm.F("ceo__salary")).Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vals, []any{int64(10), int64(20), int64(30)}, false)
	})
}
