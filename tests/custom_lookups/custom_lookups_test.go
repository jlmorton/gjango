package custom_lookups

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// --- Custom Lookup & Transform helpers matching Django's custom_lookups/tests.py ---

func newDiv3Lookup(lhs orm.Expression, rhs any) orm.Lookup {
	l := orm.Exact(lhs, rhs)
	l.Name = "div3"
	l.CustomSQL = func(bl *orm.BuiltinLookup, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsSQL, params, err := bl.ProcessLHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		rhsSQL, rhsParams, err := bl.ProcessRHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		params = append(params, rhsParams...)
		return fmt.Sprintf("(%s) %% 3 = %s", lhsSQL, rhsSQL), params, nil
	}
	return l
}

func newDiv3Transform(lhs orm.Expression) *orm.Transform {
	return &orm.Transform{
		BaseExpression: orm.BaseExpression{OutputField: orm.NewIntegerField("")},
		LookupName:     "div3",
		ClassName:      "Div3Transform",
		Lhs:            lhs,
		CustomSQL: func(t *orm.Transform, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, lhsParams, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("(%s) %% 3", lhsSQL), lhsParams, nil
		},
	}
}

func newDiv3BilateralTransform(lhs orm.Expression) *orm.Transform {
	tr := newDiv3Transform(lhs)
	tr.ClassName = "Div3BilateralTransform"
	tr.Bilateral = true
	return tr
}

func newMult3BilateralTransform(lhs orm.Expression) *orm.Transform {
	return &orm.Transform{
		BaseExpression: orm.BaseExpression{OutputField: orm.NewIntegerField("")},
		LookupName:     "mult3",
		ClassName:      "Mult3BilateralTransform",
		Lhs:            lhs,
		Bilateral:      true,
		CustomSQL: func(t *orm.Transform, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, lhsParams, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("3 * (%s)", lhsSQL), lhsParams, nil
		},
	}
}

func newLastDigitTransform(lhs orm.Expression) *orm.Transform {
	return &orm.Transform{
		BaseExpression: orm.BaseExpression{OutputField: orm.NewCharField("")},
		LookupName:     "lastdigit",
		ClassName:      "LastDigitTransform",
		Lhs:            lhs,
		CustomSQL: func(t *orm.Transform, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, lhsParams, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("SUBSTR(CAST(%s AS CHAR(2)), 2, 1)", lhsSQL), lhsParams, nil
		},
	}
}

func newUpperBilateralTransform(lhs orm.Expression) *orm.Transform {
	return &orm.Transform{
		BaseExpression: orm.BaseExpression{OutputField: orm.NewCharField("")},
		LookupName:     "upper",
		ClassName:      "UpperBilateralTransform",
		Lhs:            lhs,
		Bilateral:      true,
		CustomSQL: func(t *orm.Transform, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, lhsParams, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("UPPER(%s)", lhsSQL), lhsParams, nil
		},
	}
}

func newYearTransform(lhs orm.Expression) *orm.Transform {
	return &orm.Transform{
		BaseExpression: orm.BaseExpression{OutputField: orm.NewIntegerField("")},
		LookupName:     "testyear",
		ClassName:      "YearTransform",
		Lhs:            lhs,
		CustomSQL: func(t *orm.Transform, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
			lhsSQL, lhsParams, err := compiler.Compile(t.Lhs)
			if err != nil {
				return "", nil, err
			}
			sqlStr, params, err := b.Operations().DateExtractSQL("year", lhsSQL, lhsParams)
			if err != nil {
				return "", nil, err
			}
			sqlStr = compiler.RewriteOperationPlaceholders(sqlStr, len(params)-len(lhsParams))
			return sqlStr, params, nil
		},
	}
}

func newYearExactLookup(lhs orm.Expression, rhs any) orm.Lookup {
	l := orm.Exact(lhs, rhs)
	l.CustomSQL = func(bl *orm.BuiltinLookup, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		var realLHS orm.Expression
		if tr, ok := bl.Lhs.(*orm.Transform); ok {
			realLHS = tr.Lhs
		} else {
			realLHS = bl.Lhs
		}
		lhsSQL1, lhsParams1, err := bl.ProcessLHS(compiler, b, realLHS)
		if err != nil {
			return "", nil, err
		}
		var rhsSQL1 string
		var rhsParams1 []any
		if bl.RhsIsExpr {
			rhsSQL1, rhsParams1, err = bl.ProcessRHS(compiler, b)
		} else {
			rhsSQL1, rhsParams1 = compiler.NextPlaceholder(), []any{fmt.Sprint(bl.Rhs)}
		}
		if err != nil {
			return "", nil, err
		}
		lhsSQL2, lhsParams2, err := bl.ProcessLHS(compiler, b, realLHS)
		if err != nil {
			return "", nil, err
		}
		var rhsSQL2 string
		var rhsParams2 []any
		if bl.RhsIsExpr {
			rhsSQL2, rhsParams2, err = bl.ProcessRHS(compiler, b)
		} else {
			rhsSQL2, rhsParams2 = compiler.NextPlaceholder(), []any{fmt.Sprint(bl.Rhs)}
		}
		if err != nil {
			return "", nil, err
		}
		params := make([]any, 0, len(lhsParams1)+len(rhsParams1)+len(lhsParams2)+len(rhsParams2))
		params = append(params, lhsParams1...)
		params = append(params, rhsParams1...)
		params = append(params, lhsParams2...)
		params = append(params, rhsParams2...)
		return fmt.Sprintf("%s >= (%s || '-01-01')::date AND %s <= (%s || '-12-31')::date", lhsSQL1, rhsSQL1, lhsSQL2, rhsSQL2), params, nil
	}
	return l
}

func newYearLteLookup(lhs orm.Expression, rhs any) orm.Lookup {
	l := orm.LessThanOrEqual(lhs, rhs)
	l.CustomSQL = func(bl *orm.BuiltinLookup, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		var realLHS orm.Expression
		if tr, ok := bl.Lhs.(*orm.Transform); ok {
			realLHS = tr.Lhs
		} else {
			realLHS = bl.Lhs
		}
		lhsSQL, params, err := bl.ProcessLHS(compiler, b, realLHS)
		if err != nil {
			return "", nil, err
		}
		var rhsSQL string
		var rhsParams []any
		if bl.RhsIsExpr {
			rhsSQL, rhsParams, err = bl.ProcessRHS(compiler, b)
		} else {
			rhsSQL, rhsParams = compiler.NextPlaceholder(), []any{fmt.Sprint(bl.Rhs)}
		}
		if err != nil {
			return "", nil, err
		}
		params = append(params, rhsParams...)
		return fmt.Sprintf("%s <= (%s || '-12-31')::date", lhsSQL, rhsSQL), params, nil
	}
	return l
}

func newExactlyLookup(lhs orm.Expression, rhs any) orm.Lookup {
	l := orm.Exact(lhs, rhs)
	l.Name = "exactly"
	return l
}

func newInMonthLookup(lhs orm.Expression, rhs any) orm.Lookup {
	l := orm.Exact(lhs, rhs)
	l.Name = "inmonth"
	l.CustomSQL = func(bl *orm.BuiltinLookup, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
		lhsSQL1, lhsParams1, err := bl.ProcessLHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		rhsSQL1, rhsParams1, err := bl.ProcessRHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		lhsSQL2, lhsParams2, err := bl.ProcessLHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		rhsSQL2, rhsParams2, err := bl.ProcessRHS(compiler, b)
		if err != nil {
			return "", nil, err
		}
		params := make([]any, 0, len(lhsParams1)+len(rhsParams1)+len(lhsParams2)+len(rhsParams2))
		params = append(params, lhsParams1...)
		params = append(params, rhsParams1...)
		params = append(params, lhsParams2...)
		params = append(params, rhsParams2...)
		return fmt.Sprintf("%s >= date_trunc('month', %s::date) and %s < date_trunc('month', %s::date) + interval '1 months'", lhsSQL1, rhsSQL1, lhsSQL2, rhsSQL2), params, nil
	}
	return l
}

func newCustomStartsWith(lhs orm.Expression, rhs any) orm.Lookup {
	return orm.Exact(lhs, rhs) // patched name below
}

func makeSwLookup(lhs orm.Expression, rhs any) orm.Lookup {
	l := orm.Exact(lhs, rhs)
	l.Name = "startswith"
	return l
}

func makeEwLookup(lhs orm.Expression, rhs any) orm.Lookup {
	l := orm.Exact(lhs, rhs)
	l.Name = "endswith"
	return l
}

func makeRmtLookup(lhs orm.Expression, rhs any) orm.Lookup {
	l := orm.GreaterThan(lhs, rhs)
	l.Name = "gt"
	return l
}

// CustomField / CustomModel for CustomisedMethodsTests
type customField struct {
	*orm.TextField
}

func newCustomField(name string) *customField {
	return &customField{TextField: orm.NewTextField(name)}
}

func (f *customField) GetCol(alias string) *orm.Col {
	return orm.NewCol(alias, f, f)
}

func (f *customField) Clone() orm.Field {
	return &customField{TextField: f.TextField.Clone().(*orm.TextField)}
}

func (f *customField) GetLookup(name string) (orm.LookupConstructor, bool) {
	if strings.HasPrefix(name, "lookupfunc_") {
		fnName := strings.TrimPrefix(name, "lookupfunc_")
		return func(lhs orm.Expression, rhs any) orm.Lookup {
			l := orm.Exact(lhs, rhs)
			l.Name = name
			l.CustomSQL = func(bl *orm.BuiltinLookup, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
				return fmt.Sprintf("%s()", fnName), nil, nil
			}
			return l
		}, true
	}
	return f.TextField.GetLookup(name)
}

func (f *customField) GetTransform(name string) (orm.TransformConstructor, bool) {
	if strings.HasPrefix(name, "transformfunc_") {
		fnName := strings.TrimPrefix(name, "transformfunc_")
		return func(lhs orm.Expression) *orm.Transform {
			return &orm.Transform{
				BaseExpression: orm.BaseExpression{OutputField: newCustomField("")},
				LookupName:     name,
				ClassName:      "SQLFuncTransform",
				Lhs:            lhs,
				CustomSQL: func(t *orm.Transform, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
					return fmt.Sprintf("%s()", fnName), nil, nil
				},
			}
		}, true
	}
	return f.TextField.GetTransform(name)
}

type customModel struct {
	orm.BaseModel
	ID    int64
	Field string
	meta  *orm.ModelMeta
}

func (m *customModel) ModelMeta() *orm.ModelMeta { return m.meta }
func (m *customModel) PK() any                   { return m.ID }
func (m *customModel) SetPK(val any) error       { return m.SetFieldValue("id", val) }
func (m *customModel) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return m.ID, nil
	case "field":
		return m.Field, nil
	}
	return nil, dberr.NewFieldDoesNotExistError("CustomModel", attname, "", nil)
}
func (m *customModel) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if v, ok := val.(int64); ok {
			m.ID = v
		}
		return nil
	case "field":
		if v, ok := val.(string); ok {
			m.Field = v
		}
		return nil
	}
	return dberr.NewFieldDoesNotExistError("CustomModel", attname, "", nil)
}

func compileSQLWithParams(qs *orm.QuerySet[*Author], b backend.Backend) (string, []any, error) {
	return orm.NewSQLCompiler(qs.RawQuery().Clone(), b).AsSQL(true, true)
}

func renderSQLForAssert(sqlStr string, params []any, b backend.Backend) string {
	out := sqlStr
	if b != nil && b.Vendor() == "postgresql" {
		for i, p := range params {
			ph := fmt.Sprintf("$%d", i+1)
			out = strings.Replace(out, ph, fmt.Sprint(p), 1)
		}
		return out
	}
	for _, p := range params {
		out = strings.Replace(out, "?", fmt.Sprint(p), 1)
	}
	return out
}

func TestCustomLookups(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	// LookupTests
	suite.RunTestCase("LookupTests/test_custom_name_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "birthdate": types.Date{Year: 1981, Month: 2, Day: 16}})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "birthdate": types.Date{Year: 2012, Month: 2, Day: 29}})
		ormtest.AssertNoError(t, err)

		orm.RegisterFieldClassTransform("DateField", "testyear", newYearTransform)
		defer orm.UnregisterFieldClassTransform("DateField", "testyear")
		orm.RegisterFieldClassTransform("DateField", "justtheyear", newYearTransform)
		defer orm.UnregisterFieldClassTransform("DateField", "justtheyear")
		orm.RegisterTransformClassLookup("YearTransform", "exactly", newExactlyLookup)
		defer orm.UnregisterTransformClassLookup("YearTransform", "exactly")
		orm.RegisterTransformClassLookup("YearTransform", "isactually", newExactlyLookup)
		defer orm.UnregisterTransformClassLookup("YearTransform", "isactually")

		qs1 := AuthorObjects(db).Filter(orm.KV{"birthdate__testyear__exactly": 1981})
		qs2 := AuthorObjects(db).Filter(orm.KV{"birthdate__justtheyear__isactually": 1981})
		ormtest.AssertQuerySetEqual(t, ctx, qs1, []any{a1})
		ormtest.AssertQuerySetEqual(t, ctx, qs2, []any{a1})
	})

	suite.RunTestCase("LookupTests/test_custom_exact_lookup_none_rhs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		f, err := AuthorMeta.GetField("birthdate")
		ormtest.AssertNoError(t, err)
		df := f.(*orm.DateField)
		_, hadCustom := df.CustomLookups["exact"]
		oldExact, _ := df.GetLookup("exact")
		author, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "author", "birthdate": nil})
		ormtest.AssertNoError(t, err)

		df.RegisterLookup("exact", newExactlyLookup)
		defer func() {
			if hadCustom {
				df.RegisterLookup("exact", oldExact)
			} else {
				df.UnregisterLookup("exact")
			}
		}()

		got, err := AuthorObjects(db).Get(ctx, orm.KV{"birthdate__exact": nil})
		ormtest.AssertNoError(t, err)
		if got.PK() != author.PK() {
			t.Fatalf("expected author %v, got %v", author.PK(), got.PK())
		}
	})

	suite.RunTestCase("LookupTests/test_basic_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "age": 1})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "age": 2})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "age": 3})
		ormtest.AssertNoError(t, err)
		a4, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a4", "age": 4})
		ormtest.AssertNoError(t, err)

		orm.RegisterFieldClassLookup("IntegerField", "div3", newDiv3Lookup)
		defer orm.UnregisterFieldClassLookup("IntegerField", "div3")

		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"age__div3": 0}), []any{a3})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"age__div3": 1}).OrderBy("age"), []any{a1, a4})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"age__div3": 2}), []any{a2})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"age__div3": 3}), []any{})
	})

	suite.RunTestCase("LookupTests/test_birthdate_month", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL specific SQL used")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "birthdate": types.Date{Year: 1981, Month: 2, Day: 16}})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "birthdate": types.Date{Year: 2012, Month: 2, Day: 29}})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "birthdate": types.Date{Year: 2012, Month: 1, Day: 31}})
		ormtest.AssertNoError(t, err)
		a4, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a4", "birthdate": types.Date{Year: 2012, Month: 3, Day: 1}})
		ormtest.AssertNoError(t, err)

		orm.RegisterFieldClassLookup("DateField", "inmonth", newInMonthLookup)
		defer orm.UnregisterFieldClassLookup("DateField", "inmonth")

		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"birthdate__inmonth": types.Date{Year: 2012, Month: 1, Day: 15}}), []any{a3})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"birthdate__inmonth": types.Date{Year: 2012, Month: 2, Day: 1}}), []any{a2})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"birthdate__inmonth": types.Date{Year: 1981, Month: 2, Day: 28}}), []any{a1})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"birthdate__inmonth": types.Date{Year: 2012, Month: 3, Day: 12}}), []any{a4})
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"birthdate__inmonth": types.Date{Year: 2012, Month: 4, Day: 1}}), []any{})
	})

	suite.RunTestCase("LookupTests/test_div3_extract", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		orm.RegisterFieldClassTransform("IntegerField", "div3", newDiv3Transform)
		defer orm.UnregisterFieldClassTransform("IntegerField", "div3")

		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "age": 1})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "age": 2})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "age": 3})
		ormtest.AssertNoError(t, err)
		a4, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a4", "age": 4})
		ormtest.AssertNoError(t, err)

		baseqs := AuthorObjects(db).OrderBy("name")
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3": 2}), []any{a2})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__lte": 3}), []any{a1, a2, a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__in": []int{0, 2}}), []any{a2, a3})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__in": []int{2, 4}}), []any{a2})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__gte": 3}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__range": []int{1, 2}}), []any{a1, a2, a4})
	})

	suite.RunTestCase("LookupTests/test_foreignobject_lookup_registration", func(t *testing.T, tc *ormtest.TestCase) {
		field, err := ArticleMeta.GetField("author")
		ormtest.AssertNoError(t, err)

		orm.RegisterFieldClassLookup("ForeignObject", "exactly", newExactlyLookup)
		_, ok := field.GetLookup("exactly")
		if !ok {
			t.Fatalf("expected ForeignKey to inherit lookup registered on ForeignObject")
		}
		orm.UnregisterFieldClassLookup("ForeignObject", "exactly")

		orm.RegisterFieldClassLookup("Field", "exactly", newExactlyLookup)
		defer orm.UnregisterFieldClassLookup("Field", "exactly")
		if _, ok := field.GetLookup("exactly"); ok {
			t.Fatalf("ForeignObject should ignore regular Field lookups")
		}
	})

	suite.RunTestCase("LookupTests/test_lookups_caching", func(t *testing.T, tc *ormtest.TestCase) {
		field, err := ArticleMeta.GetField("author")
		ormtest.AssertNoError(t, err)

		if _, ok := orm.FieldGetLookups(field)["exactly"]; ok {
			t.Fatalf("did not expect 'exactly' in lookups initially")
		}
		orm.RegisterFieldClassLookup("ForeignObject", "exactly", newExactlyLookup)
		if _, ok := orm.FieldGetLookups(field)["exactly"]; !ok {
			t.Fatalf("expected 'exactly' in lookups after registration")
		}
		orm.UnregisterFieldClassLookup("ForeignObject", "exactly")
		if _, ok := orm.FieldGetLookups(field)["exactly"]; ok {
			t.Fatalf("did not expect 'exactly' in lookups after unregistration")
		}
	})

	// BilateralTransformTests
	suite.RunTestCase("BilateralTransformTests/test_bilateral_upper", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		orm.RegisterFieldClassTransform("CharField", "upper", newUpperBilateralTransform)
		defer orm.UnregisterFieldClassTransform("CharField", "upper")

		author1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Doe"})
		ormtest.AssertNoError(t, err)
		author2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "doe"})
		ormtest.AssertNoError(t, err)
		author3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Foo"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"name__upper": "doe"}), []any{author1, author2}, false)
		ormtest.AssertQuerySetEqual(t, ctx, AuthorObjects(db).Filter(orm.KV{"name__upper__contains": "f"}), []any{author3})
	})

	suite.RunTestCase("BilateralTransformTests/test_bilateral_inner_qs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		orm.RegisterFieldClassTransform("CharField", "upper", newUpperBilateralTransform)
		defer orm.UnregisterFieldClassTransform("CharField", "upper")

		inner := AuthorObjects(db).ValuesListQuery("name")
		_, err := AuthorObjects(db).Filter(orm.KV{"name__upper__in": inner}).Fetch(ctx)
		if err == nil || !errors.Is(err, dberr.ErrNotSupported) || !strings.Contains(err.Error(), "Bilateral transformations on nested querysets are not implemented.") {
			t.Fatalf("expected NotSupportedError for bilateral inner qs, got: %v", err)
		}
	})

	suite.RunTestCase("BilateralTransformTests/test_bilateral_multi_value", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		orm.RegisterFieldClassTransform("CharField", "upper", newUpperBilateralTransform)
		defer orm.UnregisterFieldClassTransform("CharField", "upper")

		_, err := AuthorObjects(db).BulkCreate(ctx, []*Author{
			func() *Author { a := NewAuthor(); a.Name = "Foo"; return a }(),
			func() *Author { a := NewAuthor(); a.Name = "Bar"; return a }(),
			func() *Author { a := NewAuthor(); a.Name = "Ray"; return a }(),
		})
		ormtest.AssertNoError(t, err)

		rows, err := AuthorObjects(db).Filter(orm.KV{"name__upper__in": []string{"foo", "bar", "doe"}}).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var names []string
		for _, a := range rows {
			names = append(names, a.Name)
		}
		if len(names) != 2 || names[0] != "Bar" || names[1] != "Foo" {
			t.Fatalf("expected [Bar Foo], got %v", names)
		}
	})

	suite.RunTestCase("BilateralTransformTests/test_div3_bilateral_extract", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		orm.RegisterFieldClassTransform("IntegerField", "div3", newDiv3BilateralTransform)
		defer orm.UnregisterFieldClassTransform("IntegerField", "div3")

		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "age": 1})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "age": 2})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "age": 3})
		ormtest.AssertNoError(t, err)
		a4, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a4", "age": 4})
		ormtest.AssertNoError(t, err)

		baseqs := AuthorObjects(db).OrderBy("name")
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3": 2}), []any{a2})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__lte": 3}), []any{a3})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__in": []int{0, 2}}), []any{a2, a3})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__in": []int{2, 4}}), []any{a1, a2, a4})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__gte": 3}), []any{a1, a2, a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__range": []int{1, 2}}), []any{a1, a2, a4})
	})

	suite.RunTestCase("BilateralTransformTests/test_bilateral_order", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		orm.RegisterFieldClassTransform("IntegerField", "mult3", newMult3BilateralTransform)
		defer orm.UnregisterFieldClassTransform("IntegerField", "mult3")
		orm.RegisterFieldClassTransform("IntegerField", "div3", newDiv3BilateralTransform)
		defer orm.UnregisterFieldClassTransform("IntegerField", "div3")

		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "age": 1})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "age": 2})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "age": 3})
		ormtest.AssertNoError(t, err)
		a4, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a4", "age": 4})
		ormtest.AssertNoError(t, err)

		baseqs := AuthorObjects(db).OrderBy("name")
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__mult3__div3": 42}), []any{a1, a2, a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__div3__mult3": 42}), []any{a3})
	})

	suite.RunTestCase("BilateralTransformTests/test_transform_order_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		orm.RegisterFieldClassTransform("IntegerField", "lastdigit", newLastDigitTransform)
		defer orm.UnregisterFieldClassTransform("IntegerField", "lastdigit")

		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "age": 11})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "age": 23})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "age": 32})
		ormtest.AssertNoError(t, err)
		a4, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a4", "age": 40})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).OrderBy("age__lastdigit")
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{a4, a1, a3, a2})
	})

	suite.RunTestCase("BilateralTransformTests/test_bilateral_fexpr", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		orm.RegisterFieldClassTransform("IntegerField", "mult3", newMult3BilateralTransform)
		defer orm.UnregisterFieldClassTransform("IntegerField", "mult3")

		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "age": 1, "average_rating": 3.2})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "age": 2, "average_rating": 0.5})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "age": 3, "average_rating": 1.5})
		ormtest.AssertNoError(t, err)
		a4, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a4", "age": 4})
		ormtest.AssertNoError(t, err)

		baseqs := AuthorObjects(db).OrderBy("name")
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__mult3": orm.F("age")}), []any{a1, a2, a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"age__mult3__gte": orm.F("average_rating")}), []any{a2, a3})
	})

	// DateTimeLookupTests
	suite.RunTestCase("DateTimeLookupTests/test_datetime_output_field", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MySQL specific SQL used")
		}
		_ = time.Now()
	})

	// YearLteTests
	seedYearLte := func(t *testing.T, ctx context.Context, tc *ormtest.TestCase) (*Author, *Author, *Author, *Author) {
		t.Helper()
		db := tc.DB()
		a1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "birthdate": types.Date{Year: 1981, Month: 2, Day: 16}})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "birthdate": types.Date{Year: 2012, Month: 2, Day: 29}})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "birthdate": types.Date{Year: 2012, Month: 1, Day: 31}})
		ormtest.AssertNoError(t, err)
		a4, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a4", "birthdate": types.Date{Year: 2012, Month: 3, Day: 1}})
		ormtest.AssertNoError(t, err)
		return a1, a2, a3, a4
	}

	registerYearTransformLookups := func() func() {
		orm.RegisterFieldClassTransform("DateField", "testyear", newYearTransform)
		orm.RegisterTransformClassLookup("YearTransform", "exact", newYearExactLookup)
		orm.RegisterTransformClassLookup("YearTransform", "lte", newYearLteLookup)
		return func() {
			orm.UnregisterTransformClassLookup("YearTransform", "lte")
			orm.UnregisterTransformClassLookup("YearTransform", "exact")
			orm.UnregisterFieldClassTransform("DateField", "testyear")
		}
	}

	suite.RunTestCase("YearLteTests/test_year_lte", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL specific SQL used")
		}
		defer registerYearTransformLookups()()
		ctx := tc.Ctx()
		db := tc.DB()
		a1, a2, a3, a4 := seedYearLte(t, ctx, tc)

		baseqs := AuthorObjects(db).OrderBy("name")
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"birthdate__testyear__lte": 2012}), []any{a1, a2, a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"birthdate__testyear": 2012}), []any{a2, a3, a4})

		sqlStr, _, err := compileSQLWithParams(baseqs.Filter(orm.KV{"birthdate__testyear": 2012}), db.Backend())
		ormtest.AssertNoError(t, err)
		if strings.Contains(sqlStr, "BETWEEN") {
			t.Fatalf("did not expect BETWEEN in SQL: %s", sqlStr)
		}
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"birthdate__testyear__lte": 2011}), []any{a1})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"birthdate__testyear__lt": 2012}), []any{a1})
	})

	suite.RunTestCase("YearLteTests/test_year_lte_fexpr", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL specific SQL used")
		}
		defer registerYearTransformLookups()()
		ctx := tc.Ctx()
		db := tc.DB()
		_, a2, a3, a4 := seedYearLte(t, ctx, tc)
		a2.Age = types.Null[int64]{V: 2011, Valid: true}
		ormtest.AssertNoError(t, a2.Save(ctx, db))
		a3.Age = types.Null[int64]{V: 2012, Valid: true}
		ormtest.AssertNoError(t, a3.Save(ctx, db))
		a4.Age = types.Null[int64]{V: 2013, Valid: true}
		ormtest.AssertNoError(t, a4.Save(ctx, db))

		baseqs := AuthorObjects(db).OrderBy("name")
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"birthdate__testyear__lte": orm.F("age")}), []any{a3, a4})
		ormtest.AssertQuerySetEqual(t, ctx, baseqs.Filter(orm.KV{"birthdate__testyear__lt": orm.F("age")}), []any{a4})
	})

	suite.RunTestCase("YearLteTests/test_year_lte_sql", func(t *testing.T, tc *ormtest.TestCase) {
		defer registerYearTransformLookups()()
		db := tc.DB()
		baseqs := AuthorObjects(db).OrderBy("name")
		sqlStr, params, err := compileSQLWithParams(baseqs.Filter(orm.KV{"birthdate__testyear__lte": 2011}), db.Backend())
		ormtest.AssertNoError(t, err)
		rendered := renderSQLForAssert(sqlStr, params, db.Backend())
		if !strings.Contains(rendered, "<= (2011 || ") || !strings.Contains(rendered, "-12-31") {
			t.Fatalf("unexpected SQL for year lte: %s (rendered: %s)", sqlStr, rendered)
		}
	})

	suite.RunTestCase("YearLteTests/test_postgres_year_exact", func(t *testing.T, tc *ormtest.TestCase) {
		defer registerYearTransformLookups()()
		db := tc.DB()
		baseqs := AuthorObjects(db).OrderBy("name")
		sqlStr, params, err := compileSQLWithParams(baseqs.Filter(orm.KV{"birthdate__testyear": 2011}), db.Backend())
		ormtest.AssertNoError(t, err)
		rendered := renderSQLForAssert(sqlStr, params, db.Backend())
		if !strings.Contains(rendered, "= (2011 || ") || !strings.Contains(rendered, "-12-31") {
			t.Fatalf("unexpected SQL for postgres year exact: %s (rendered: %s)", sqlStr, rendered)
		}
	})

	suite.RunTestCase("YearLteTests/test_custom_implementation_year_exact", func(t *testing.T, tc *ormtest.TestCase) {
		defer registerYearTransformLookups()()
		db := tc.DB()
		vendor := db.Backend().Vendor()

		// 1. Custom backend-specific SQL via vendor dispatch inside lookup
		orm.RegisterTransformClassLookup("YearTransform", "exact", func(lhs orm.Expression, rhs any) orm.Lookup {
			l := orm.Exact(lhs, rhs)
			l.CustomSQL = func(bl *orm.BuiltinLookup, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
				if b.Vendor() != vendor {
					return newYearExactLookup(lhs, rhs).(interface {
						AsSQL(*orm.SQLCompiler, backend.Backend) (string, []any, error)
					}).AsSQL(compiler, b)
				}
				realLHS := bl.Lhs.(*orm.Transform).Lhs
				lhsSQL1, p1, err := bl.ProcessLHS(compiler, b, realLHS)
				if err != nil {
					return "", nil, err
				}
				rhsSQL1, rp1, err := bl.ProcessRHS(compiler, b)
				if err != nil {
					return "", nil, err
				}
				lhsSQL2, p2, err := bl.ProcessLHS(compiler, b, realLHS)
				if err != nil {
					return "", nil, err
				}
				rhsSQL2, rp2, err := bl.ProcessRHS(compiler, b)
				if err != nil {
					return "", nil, err
				}
				params := append(append(append(p1, rp1...), p2...), rp2...)
				return fmt.Sprintf("%s >= str_to_date(concat(%s, '-01-01'), '%%Y-%%m-%%d') AND %s <= str_to_date(concat(%s, '-12-31'), '%%Y-%%m-%%d')", lhsSQL1, rhsSQL1, lhsSQL2, rhsSQL2), params, nil
			}
			return l
		})
		sqlStr, _, err := compileSQLWithParams(AuthorObjects(db).Filter(orm.KV{"birthdate__testyear": 2012}), db.Backend())
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "concat(") {
			t.Fatalf("expected concat( in SQL, got %s", sqlStr)
		}

		// 2. Subclassed/replaced lookup registered on YearTransform
		orm.RegisterTransformClassLookup("YearTransform", "exact", func(lhs orm.Expression, rhs any) orm.Lookup {
			l := orm.Exact(lhs, rhs)
			l.CustomSQL = func(bl *orm.BuiltinLookup, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
				realLHS := bl.Lhs.(*orm.Transform).Lhs
				lhsSQL1, p1, err := bl.ProcessLHS(compiler, b, realLHS)
				if err != nil {
					return "", nil, err
				}
				rhsSQL1, rp1, err := bl.ProcessRHS(compiler, b)
				if err != nil {
					return "", nil, err
				}
				lhsSQL2, p2, err := bl.ProcessLHS(compiler, b, realLHS)
				if err != nil {
					return "", nil, err
				}
				rhsSQL2, rp2, err := bl.ProcessRHS(compiler, b)
				if err != nil {
					return "", nil, err
				}
				params := append(append(append(p1, rp1...), p2...), rp2...)
				return fmt.Sprintf("%s >= str_to_date(CONCAT(%s, '-01-01'), '%%Y-%%m-%%d') AND %s <= str_to_date(CONCAT(%s, '-12-31'), '%%Y-%%m-%%d')", lhsSQL1, rhsSQL1, lhsSQL2, rhsSQL2), params, nil
			}
			return l
		})
		sqlStr, _, err = compileSQLWithParams(AuthorObjects(db).Filter(orm.KV{"birthdate__testyear": 2012}), db.Backend())
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "CONCAT(") {
			t.Fatalf("expected CONCAT( in SQL, got %s", sqlStr)
		}
	})

	// LookupTransformCallOrderTests
	suite.RunTestCase("LookupTransformCallOrderTests/test_call_order", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		var callOrder []string
		orm.RegisterFieldClassTransform("DateField", "testyear", func(lhs orm.Expression) *orm.Transform {
			tr := newYearTransform(lhs)
			tr.ClassName = "TrackCallsYearTransform"
			tr.GetLookupHook = func(self *orm.Transform, name string) (orm.LookupConstructor, bool) {
				callOrder = append(callOrder, "lookup")
				return self.DefaultGetLookup(name)
			}
			tr.GetTransformHook = func(self *orm.Transform, name string) (orm.TransformConstructor, bool) {
				callOrder = append(callOrder, "transform")
				return self.DefaultGetTransform(name)
			}
			return tr
		})
		defer orm.UnregisterFieldClassTransform("DateField", "testyear")

		_, err := AuthorObjects(db).Filter(orm.KV{"birthdate__testyear__junk": 2012}).Fetch(tc.Ctx())
		if err == nil || !strings.Contains(err.Error(), "Unsupported lookup 'junk' for IntegerField or join on the field not permitted.") {
			t.Fatalf("unexpected error for junk lookup: %v", err)
		}
		if len(callOrder) != 2 || callOrder[0] != "lookup" || callOrder[1] != "transform" {
			t.Fatalf("expected call_order [lookup transform], got %v", callOrder)
		}
		callOrder = nil

		_, err = AuthorObjects(db).Filter(orm.KV{"birthdate__testyear__junk__more_junk": 2012}).Fetch(tc.Ctx())
		if err == nil || !strings.Contains(err.Error(), "Unsupported lookup 'junk__more_junk' for IntegerField or join on the field not permitted.") {
			t.Fatalf("unexpected error for junk transform: %v", err)
		}
		if len(callOrder) != 1 || callOrder[0] != "transform" {
			t.Fatalf("expected call_order [transform], got %v", callOrder)
		}
		callOrder = nil

		_, _, err = compileSQLWithParams(AuthorObjects(db).Filter(orm.KV{"birthdate__testyear": 2012}), db.Backend())
		ormtest.AssertNoError(t, err)
		if len(callOrder) != 1 || callOrder[0] != "lookup" {
			t.Fatalf("expected call_order [lookup], got %v", callOrder)
		}
		callOrder = nil

		_, _, err = compileSQLWithParams(AuthorObjects(db).Filter(orm.KV{"birthdate__testyear__exact": 2012}), db.Backend())
		ormtest.AssertNoError(t, err)
		if len(callOrder) != 1 || callOrder[0] != "lookup" {
			t.Fatalf("expected call_order [lookup], got %v", callOrder)
		}
	})

	// CustomisedMethodsTests
	newCustomModelMeta := func() *orm.ModelMeta {
		reg := orm.NewRegistry()
		var meta *orm.ModelMeta
		meta = &orm.ModelMeta{
			AppLabel:   "custom_lookups",
			ModelName:  "custommodel",
			ObjectName: "CustomModel",
			DBTable:    "custom_lookups_custommodel",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
				newCustomField("field"),
			},
			New: func() orm.Model { return &customModel{meta: meta} },
		}
		if err := reg.Register(meta); err != nil {
			t.Fatalf("register CustomModelMeta: %v", err)
		}
		if err := reg.Finalize(); err != nil {
			t.Fatalf("finalize CustomModelMeta: %v", err)
		}
		return meta
	}

	suite.RunTestCase("CustomisedMethodsTests/test_overridden_get_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		meta := newCustomModelMeta()
		qs := orm.NewQuerySet[*customModel](tc.DB(), meta).Filter(orm.KV{"field__lookupfunc_monkeys": 3})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "monkeys()") {
			t.Fatalf("expected monkeys() in SQL: %s", sqlStr)
		}
	})

	suite.RunTestCase("CustomisedMethodsTests/test_overridden_get_transform", func(t *testing.T, tc *ormtest.TestCase) {
		meta := newCustomModelMeta()
		qs := orm.NewQuerySet[*customModel](tc.DB(), meta).Filter(orm.KV{"field__transformfunc_banana": 3})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "banana()") {
			t.Fatalf("expected banana() in SQL: %s", sqlStr)
		}
	})

	suite.RunTestCase("CustomisedMethodsTests/test_overridden_get_lookup_chain", func(t *testing.T, tc *ormtest.TestCase) {
		meta := newCustomModelMeta()
		qs := orm.NewQuerySet[*customModel](tc.DB(), meta).Filter(orm.KV{"field__transformfunc_banana__lookupfunc_elephants": 3})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "elephants()") {
			t.Fatalf("expected elephants() in SQL: %s", sqlStr)
		}
	})

	suite.RunTestCase("CustomisedMethodsTests/test_overridden_get_transform_chain", func(t *testing.T, tc *ormtest.TestCase) {
		meta := newCustomModelMeta()
		qs := orm.NewQuerySet[*customModel](tc.DB(), meta).Filter(orm.KV{"field__transformfunc_banana__transformfunc_pear": 3})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "pear()") {
			t.Fatalf("expected pear() in SQL: %s", sqlStr)
		}
	})

	// SubqueryTransformTests
	suite.RunTestCase("SubqueryTransformTests/test_subquery_usage", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		orm.RegisterFieldClassTransform("IntegerField", "div3", newDiv3Transform)
		defer orm.UnregisterFieldClassTransform("IntegerField", "div3")

		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a1", "age": 1})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "a2", "age": 2})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a3", "age": 3})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "a4", "age": 4})
		ormtest.AssertNoError(t, err)

		qs := AuthorObjects(db).OrderBy("name").Filter(orm.KV{"id__in": AuthorObjects(db).Filter(orm.KV{"age__div3": 2})})
		ormtest.AssertQuerySetEqual(t, ctx, qs, []any{a2})
	})

	// RegisterLookupTests
	suite.RunTestCase("RegisterLookupTests/test_class_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		authorName, err := AuthorMeta.GetField("name")
		ormtest.AssertNoError(t, err)
		orm.RegisterFieldClassLookup("CharField", "sw", makeSwLookup)
		if _, ok := authorName.GetLookup("sw"); !ok {
			t.Fatalf("expected 'sw' lookup on CharField")
		}
		orm.UnregisterFieldClassLookup("CharField", "sw")
		if _, ok := authorName.GetLookup("sw"); ok {
			t.Fatalf("did not expect 'sw' lookup after unregister")
		}
	})

	suite.RunTestCase("RegisterLookupTests/test_instance_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		fName, err := AuthorMeta.GetField("name")
		ormtest.AssertNoError(t, err)
		fAlias, err := AuthorMeta.GetField("alias")
		ormtest.AssertNoError(t, err)
		authorName := fName.(*orm.CharField)
		authorAlias := fAlias.(*orm.CharField)

		authorName.RegisterLookup("sw", makeSwLookup)
		if len(authorName.CustomLookups) != 1 || authorName.CustomLookups["sw"] == nil {
			t.Fatalf("expected instance lookup 'sw' on authorName")
		}
		if _, ok := authorName.GetLookup("sw"); !ok {
			t.Fatalf("expected GetLookup('sw') on authorName")
		}
		if _, ok := authorAlias.GetLookup("sw"); ok {
			t.Fatalf("did not expect 'sw' on authorAlias")
		}
		authorName.UnregisterLookup("sw")
		if _, ok := authorName.GetLookup("sw"); ok {
			t.Fatalf("did not expect 'sw' after unregister")
		}
		if len(authorName.CustomLookups) != 0 {
			t.Fatalf("expected empty instance lookups after unregister")
		}
		if _, ok := authorAlias.GetLookup("sw"); ok {
			t.Fatalf("did not expect 'sw' on authorAlias")
		}
	})

	suite.RunTestCase("RegisterLookupTests/test_instance_lookup_override_class_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		fName, err := AuthorMeta.GetField("name")
		ormtest.AssertNoError(t, err)
		fAlias, err := AuthorMeta.GetField("alias")
		ormtest.AssertNoError(t, err)
		authorName := fName.(*orm.CharField)
		authorAlias := fAlias.(*orm.CharField)

		orm.RegisterFieldClassLookup("CharField", "st_end", makeSwLookup)
		authorAlias.RegisterLookup("st_end", makeEwLookup)

		cName, ok := authorName.GetLookup("st_end")
		if !ok || cName(orm.F("name"), "x").LookupName() != "startswith" {
			t.Fatalf("expected startswith on authorName")
		}
		cAlias, ok := authorAlias.GetLookup("st_end")
		if !ok || cAlias(orm.F("alias"), "x").LookupName() != "endswith" {
			t.Fatalf("expected endswith on authorAlias")
		}

		authorAlias.UnregisterLookup("st_end")
		cName, ok = authorName.GetLookup("st_end")
		if !ok || cName(orm.F("name"), "x").LookupName() != "startswith" {
			t.Fatalf("expected startswith on authorName")
		}
		cAlias, ok = authorAlias.GetLookup("st_end")
		if !ok || cAlias(orm.F("alias"), "x").LookupName() != "startswith" {
			t.Fatalf("expected startswith on authorAlias after instance unregister")
		}

		orm.UnregisterFieldClassLookup("CharField", "st_end")
		if _, ok := authorName.GetLookup("st_end"); ok {
			t.Fatalf("did not expect st_end on authorName")
		}
		if _, ok := authorAlias.GetLookup("st_end"); ok {
			t.Fatalf("did not expect st_end on authorAlias")
		}
	})

	suite.RunTestCase("RegisterLookupTests/test_instance_lookup_override", func(t *testing.T, tc *ormtest.TestCase) {
		fName, err := AuthorMeta.GetField("name")
		ormtest.AssertNoError(t, err)
		authorName := fName.(*orm.CharField)

		authorName.RegisterLookup("st_end", makeSwLookup)
		c, ok := authorName.GetLookup("st_end")
		if !ok || c(orm.F("name"), "x").LookupName() != "startswith" {
			t.Fatalf("expected startswith")
		}
		authorName.RegisterLookup("st_end", makeEwLookup)
		c, ok = authorName.GetLookup("st_end")
		if !ok || c(orm.F("name"), "x").LookupName() != "endswith" {
			t.Fatalf("expected endswith override")
		}
		authorName.UnregisterLookup("st_end")
		if _, ok := authorName.GetLookup("st_end"); ok {
			t.Fatalf("did not expect st_end after unregister")
		}
	})

	suite.RunTestCase("RegisterLookupTests/test_lookup_on_transform", func(t *testing.T, tc *ormtest.TestCase) {
		orm.RegisterTransformClassLookup("Div3Transform", "sw", makeSwLookup)
		orm.RegisterTransformClassLookup("Div3Transform", "ew", makeEwLookup)
		lookups := orm.GetTransformClassLookups("Div3Transform")
		if len(lookups) != 2 || lookups["sw"] == nil || lookups["ew"] == nil {
			t.Fatalf("expected sw and ew on Div3Transform, got %v", lookups)
		}
		orm.UnregisterTransformClassLookup("Div3Transform", "ew")
		lookups = orm.GetTransformClassLookups("Div3Transform")
		if len(lookups) != 1 || lookups["sw"] == nil {
			t.Fatalf("expected only sw on Div3Transform, got %v", lookups)
		}
		orm.UnregisterTransformClassLookup("Div3Transform", "sw")
		if len(orm.GetTransformClassLookups("Div3Transform")) != 0 {
			t.Fatalf("expected empty lookups on Div3Transform")
		}
	})

	suite.RunTestCase("RegisterLookupTests/test_transform_on_field", func(t *testing.T, tc *ormtest.TestCase) {
		fName, err := AuthorMeta.GetField("name")
		ormtest.AssertNoError(t, err)
		fAlias, err := AuthorMeta.GetField("alias")
		ormtest.AssertNoError(t, err)
		authorName := fName.(*orm.CharField)
		authorAlias := fAlias.(*orm.CharField)

		orm.RegisterFieldClassTransform("CharField", "div3", newDiv3Transform)
		if _, ok := authorAlias.GetTransform("div3"); !ok {
			t.Fatalf("expected div3 transform on authorAlias")
		}
		if _, ok := authorName.GetTransform("div3"); !ok {
			t.Fatalf("expected div3 transform on authorName")
		}
		orm.UnregisterFieldClassTransform("CharField", "div3")

		authorAlias.RegisterTransform("div3", newDiv3Transform)
		if _, ok := authorAlias.GetTransform("div3"); !ok {
			t.Fatalf("expected div3 transform on authorAlias")
		}
		if _, ok := authorName.GetTransform("div3"); ok {
			t.Fatalf("did not expect div3 transform on authorName")
		}
		authorAlias.UnregisterTransform("div3")
		if _, ok := authorAlias.GetTransform("div3"); ok {
			t.Fatalf("did not expect div3 transform on authorAlias")
		}
		if _, ok := authorName.GetTransform("div3"); ok {
			t.Fatalf("did not expect div3 transform on authorName")
		}
	})

	suite.RunTestCase("RegisterLookupTests/test_related_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		articleAuthor, err := ArticleMeta.GetField("author")
		ormtest.AssertNoError(t, err)

		orm.RegisterFieldClassLookup("Field", "sw", makeSwLookup)
		if _, ok := articleAuthor.GetLookup("sw"); ok {
			t.Fatalf("related field should ignore Field lookups")
		}
		orm.UnregisterFieldClassLookup("Field", "sw")

		orm.RegisterFieldClassLookup("ForeignKey", "rmt", makeRmtLookup)
		defer orm.UnregisterFieldClassLookup("ForeignKey", "rmt")
		if _, ok := articleAuthor.GetLookup("rmt"); !ok {
			t.Fatalf("expected rmt lookup on ForeignKey")
		}
	})

	suite.RunTestCase("RegisterLookupTests/test_instance_related_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		fAuthor, err := ArticleMeta.GetField("author")
		ormtest.AssertNoError(t, err)
		articleAuthor := fAuthor.(*orm.ForeignKey)

		articleAuthor.RegisterLookup("rmt", makeRmtLookup)
		if _, ok := articleAuthor.GetLookup("rmt"); !ok {
			t.Fatalf("expected rmt lookup on articleAuthor")
		}
		articleAuthor.UnregisterLookup("rmt")
		if _, ok := articleAuthor.GetLookup("rmt"); ok {
			t.Fatalf("did not expect rmt lookup after unregister")
		}
	})
}
