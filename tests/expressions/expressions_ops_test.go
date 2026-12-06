package expressions

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func addDateDays(d types.Date, days int) types.Date {
	t := time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days)
	return types.NewDate(t.Year(), t.Month(), t.Day())
}

func dateMidnightUTC(d types.Date) time.Time {
	return time.Date(d.Year, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.UTC)
}

func mustDecExpr(s string) types.Decimal {
	d, err := types.ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return d
}

func assertApproxFloat(t *testing.T, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("expected %v +/- %v, got %v", want, tol, got)
	}
}

func TestExpressionsOps(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	// ExpressionsTests
	suite.RunTestCase("ExpressionsTests/test_F_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f := orm.F("id")
		n, err := NumberObjects(db).Create(ctx, orm.KV{"integer": -1})
		ormtest.AssertNoError(t, err)
		ceo, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Joe", "lastname": "Smith"})
		ormtest.AssertNoError(t, err)
		c, err := CompanyObjects(db).Create(ctx, orm.KV{"name": "Example Inc.", "num_employees": 2300, "num_chairs": 5, "ceo": ceo})
		ormtest.AssertNoError(t, err)
		cQS := CompanyObjects(db).Filter(orm.KV{"id": f})
		gotC, err := cQS.Get(ctx)
		ormtest.AssertNoError(t, err)
		if gotC.ID != c.ID {
			t.Fatalf("expected company %d, got %d", c.ID, gotC.ID)
		}
		gotN, err := NumberObjects(db).Filter(orm.KV{"id": f}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if gotN.ID != n.ID {
			t.Fatalf("expected number %d, got %d", n.ID, gotN.ID)
		}
		gotC2, err := cQS.Get(ctx)
		ormtest.AssertNoError(t, err)
		if gotC2.ID != c.ID {
			t.Fatalf("expected company %d, got %d", c.ID, gotC2.ID)
		}
	})

	suite.RunTestCase("ExpressionsTests/test_patterns_escape", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := EmployeeObjects(db).BulkCreate(ctx, []*Employee{
			{Firstname: "Johnny", Lastname: "%John"},
			{Firstname: "Jean-Claude", Lastname: "Claud_"},
			{Firstname: "Jean-Claude", Lastname: "Claude%"},
			{Firstname: "Johnny", Lastname: `Joh\n`},
			{Firstname: "Johnny", Lastname: "_ohn"},
		})
		ormtest.AssertNoError(t, err)
		claude, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Jean-Claude", "lastname": "Claude"})
		ormtest.AssertNoError(t, err)
		john, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Johnny", "lastname": "John"})
		ormtest.AssertNoError(t, err)
		johnSign, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": `%Joh\nny`, "lastname": `%Joh\n`})
		ormtest.AssertNoError(t, err)

		r1, err := EmployeeObjects(db).Filter(orm.KV{"firstname__contains": orm.F("lastname")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, []*Employee{johnSign, john, claude}, false)

		r2, err := EmployeeObjects(db).Filter(orm.KV{"firstname__startswith": orm.F("lastname")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r2, []*Employee{johnSign, john}, false)

		r3, err := EmployeeObjects(db).Filter(orm.KV{"firstname__endswith": orm.F("lastname")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r3, []*Employee{claude})
	})

	suite.RunTestCase("ExpressionsTests/test_insensitive_patterns_escape", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := EmployeeObjects(db).BulkCreate(ctx, []*Employee{
			{Firstname: "Johnny", Lastname: "%john"},
			{Firstname: "Jean-Claude", Lastname: "claud_"},
			{Firstname: "Jean-Claude", Lastname: "claude%"},
			{Firstname: "Johnny", Lastname: `joh\n`},
			{Firstname: "Johnny", Lastname: "_ohn"},
		})
		ormtest.AssertNoError(t, err)
		claude, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Jean-Claude", "lastname": "claude"})
		ormtest.AssertNoError(t, err)
		john, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Johnny", "lastname": "john"})
		ormtest.AssertNoError(t, err)
		johnSign, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": `%Joh\nny`, "lastname": `%joh\n`})
		ormtest.AssertNoError(t, err)

		r1, err := EmployeeObjects(db).Filter(orm.KV{"firstname__icontains": orm.F("lastname")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, []*Employee{johnSign, john, claude}, false)

		r2, err := EmployeeObjects(db).Filter(orm.KV{"firstname__istartswith": orm.F("lastname")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r2, []*Employee{johnSign, john}, false)

		r3, err := EmployeeObjects(db).Filter(orm.KV{"firstname__iendswith": orm.F("lastname")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r3, []*Employee{claude})
	})

	// ExpressionsNumericTests
	seedNumeric := func(ctx context.Context, db *conn.DB) {
		for _, v := range []int64{-1, 42, 1337} {
			_, err := NumberObjects(db).Create(ctx, orm.KV{"integer": v})
			if err != nil {
				panic(err)
			}
		}
		_, err := NumberObjects(db).Update(ctx, orm.KV{"float": orm.F("integer")})
		if err != nil {
			panic(err)
		}
	}

	suite.RunTestCase("ExpressionsNumericTests/test_fill_with_value_from_same_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedNumeric(ctx, db)
		all, err := NumberObjects(db).OrderBy("integer").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		got := make([][2]int64, len(all))
		for i, n := range all {
			got[i] = [2]int64{n.Integer, int64(math.Round(n.Float.V))}
		}
		want := [][2]int64{{-1, -1}, {42, 42}, {1337, 1337}}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("mismatch at %d: got %v, want %v", i, got, want)
			}
		}
	})

	suite.RunTestCase("ExpressionsNumericTests/test_increment_value", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedNumeric(ctx, db)
		cnt, err := NumberObjects(db).Filter(orm.KV{"integer__gt": 0}).Update(ctx, orm.KV{"integer": orm.F("integer").Add(1)})
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected 2, got %d", cnt)
		}
		all, err := NumberObjects(db).OrderBy("integer").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		want := [][2]int64{{-1, -1}, {43, 42}, {1338, 1337}}
		for i, n := range all {
			if [2]int64{n.Integer, int64(math.Round(n.Float.V))} != want[i] {
				t.Fatalf("mismatch at %d: got %d/%v, want %v", i, n.Integer, n.Float.V, want[i])
			}
		}
	})

	suite.RunTestCase("ExpressionsNumericTests/test_filter_not_equals_other_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedNumeric(ctx, db)
		cnt, err := NumberObjects(db).Filter(orm.KV{"integer__gt": 0}).Update(ctx, orm.KV{"integer": orm.F("integer").Add(1)})
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected 2, got %d", cnt)
		}
		all, err := NumberObjects(db).Exclude(orm.KV{"float": orm.F("integer")}).OrderBy("integer").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		want := [][2]int64{{43, 42}, {1338, 1337}}
		if len(all) != len(want) {
			t.Fatalf("expected %d rows, got %d", len(want), len(all))
		}
		for i, n := range all {
			if [2]int64{n.Integer, int64(math.Round(n.Float.V))} != want[i] {
				t.Fatalf("mismatch at %d", i)
			}
		}
	})

	suite.RunTestCase("ExpressionsNumericTests/test_filter_decimal_expression", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		obj, err := NumberObjects(db).Create(ctx, orm.KV{"integer": 0, "float": 1.0, "decimal_value": mustDecExpr("1")})
		ormtest.AssertNoError(t, err)
		got, err := NumberObjects(db).Annotate(map[string]orm.Expression{
			"x": orm.NewExpressionWrapper(orm.NewValue(1), orm.NewDecimalField("", 10, 4)),
		}).Filter(orm.Q(orm.KV{"x": 1, "integer": 0}).And(orm.KV{"x": mustDecExpr("1")})).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Number{obj})
	})

	suite.RunTestCase("ExpressionsNumericTests/test_complex_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, err := NumberObjects(db).Create(ctx, orm.KV{"integer": 10, "float": 123.45})
		ormtest.AssertNoError(t, err)
		upd, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{"float": orm.F("integer").Add(orm.F("float").Mul(2))})
		ormtest.AssertNoError(t, err)
		if upd != 1 {
			t.Fatalf("expected 1, got %d", upd)
		}
		got, err := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		ormtest.AssertNoError(t, err)
		if got.Integer != 10 {
			t.Fatalf("expected 10, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, 256.900, 0.001)
	})

	suite.RunTestCase("ExpressionsNumericTests/test_decimal_expression", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, err := NumberObjects(db).Create(ctx, orm.KV{"integer": 1, "decimal_value": mustDecExpr("0.5")})
		ormtest.AssertNoError(t, err)
		n.State().SetPendingExpr("decimal_value", orm.F("decimal_value").Sub(mustDecExpr("0.4")))
		ormtest.AssertNoError(t, orm.Save(ctx, db, n))
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, n))
		if n.DecimalValue.V.Cmp(mustDecExpr("0.1")) != 0 {
			t.Fatalf("expected 0.1, got %s", n.DecimalValue.V.String())
		}
	})

	// ExpressionOperatorTests
	seedOpNumbers := func(ctx context.Context, db *conn.DB) (*Number, *Number) {
		n, err := NumberObjects(db).Create(ctx, orm.KV{"integer": 42, "float": 15.5})
		if err != nil {
			panic(err)
		}
		n1, err := NumberObjects(db).Create(ctx, orm.KV{"integer": -42, "float": -15.5})
		if err != nil {
			panic(err)
		}
		return n, n1
	}

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_addition", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{
			"integer": orm.F("integer").Add(15), "float": orm.F("float").Add(42.7),
		})
		ormtest.AssertNoError(t, err)
		got, err := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		ormtest.AssertNoError(t, err)
		if got.Integer != 57 {
			t.Fatalf("expected 57, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, 58.200, 0.001)
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_subtraction", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{
			"integer": orm.F("integer").Sub(15), "float": orm.F("float").Sub(42.7),
		})
		ormtest.AssertNoError(t, err)
		got, err := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		ormtest.AssertNoError(t, err)
		if got.Integer != 27 {
			t.Fatalf("expected 27, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, -27.200, 0.001)
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_multiplication", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{
			"integer": orm.F("integer").Mul(15), "float": orm.F("float").Mul(42.7),
		})
		ormtest.AssertNoError(t, err)
		got, err := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		ormtest.AssertNoError(t, err)
		if got.Integer != 630 {
			t.Fatalf("expected 630, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, 661.850, 0.001)
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_division", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{
			"integer": orm.F("integer").Div(2), "float": orm.F("float").Div(42.7),
		})
		ormtest.AssertNoError(t, err)
		got, err := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		ormtest.AssertNoError(t, err)
		if got.Integer != 21 {
			t.Fatalf("expected 21, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, 0.363, 0.001)
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_modulo", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{"integer": orm.F("integer").Mod(20)})
		ormtest.AssertNoError(t, err)
		got, err := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		ormtest.AssertNoError(t, err)
		if got.Integer != 2 {
			t.Fatalf("expected 2, got %d", got.Integer)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_modulo_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "John", "lastname": "Doe", "salary": nil})
		ormtest.AssertNoError(t, err)
		got, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{"modsalary": orm.F("salary").Mod(20)}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if got.Salary.Valid {
			t.Fatalf("expected null salary, got %+v", got.Salary)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_bitwise_and", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, n1 := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{"integer": orm.F("integer").BitAnd(56)})
		ormtest.AssertNoError(t, err)
		_, err = NumberObjects(db).Filter(orm.KV{"pk": n1.ID}).Update(ctx, orm.KV{"integer": orm.F("integer").BitAnd(-56)})
		ormtest.AssertNoError(t, err)
		g, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		g1, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n1.ID})
		if g.Integer != 40 || g1.Integer != -64 {
			t.Fatalf("expected 40 and -64, got %d and %d", g.Integer, g1.Integer)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_bitwise_left_shift_operator", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, n1 := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Update(ctx, orm.KV{"integer": orm.F("integer").BitLeftShift(2)})
		ormtest.AssertNoError(t, err)
		g, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		g1, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n1.ID})
		if g.Integer != 168 || g1.Integer != -168 {
			t.Fatalf("expected 168 and -168, got %d and %d", g.Integer, g1.Integer)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_bitwise_right_shift_operator", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, n1 := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Update(ctx, orm.KV{"integer": orm.F("integer").BitRightShift(2)})
		ormtest.AssertNoError(t, err)
		g, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		g1, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n1.ID})
		if g.Integer != 10 || g1.Integer != -11 {
			t.Fatalf("expected 10 and -11, got %d and %d", g.Integer, g1.Integer)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_bitwise_or", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, n1 := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Update(ctx, orm.KV{"integer": orm.F("integer").BitOr(48)})
		ormtest.AssertNoError(t, err)
		g, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		g1, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n1.ID})
		if g.Integer != 58 || g1.Integer != -10 {
			t.Fatalf("expected 58 and -10, got %d and %d", g.Integer, g1.Integer)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_transformed_field_bitwise_or", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		orm.RegisterFieldClassTransform("CharField", "length", func(lhs orm.Expression) *orm.Transform {
			return &orm.Transform{
				BaseExpression: orm.BaseExpression{OutputField: orm.NewIntegerField("")},
				LookupName:     "length",
				Lhs:            lhs,
				CustomSQL: func(tr *orm.Transform, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
					s, p, err := compiler.Compile(tr.Lhs)
					if err != nil {
						return "", nil, err
					}
					return fmt.Sprintf("LENGTH(%s)", s), p, nil
				},
			}
		})
		t.Cleanup(func() {
			orm.UnregisterFieldClassTransform("CharField", "length")
		})
		_, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "Max", "lastname": "Mustermann"})
		ormtest.AssertNoError(t, err)
		got, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{"bitor": orm.F("lastname__length").BitOr(48)}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := got.State().GetAnnotation("bitor"); v != int64(58) {
			t.Fatalf("expected 58, got %v", v)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_power", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{
			"integer": orm.F("integer").Pow(2), "float": orm.F("float").Pow(1.5),
		})
		ormtest.AssertNoError(t, err)
		got, err := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		ormtest.AssertNoError(t, err)
		if got.Integer != 1764 {
			t.Fatalf("expected 1764, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, 61.02, 0.01)
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_bitwise_xor", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, n1 := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Update(ctx, orm.KV{"integer": orm.F("integer").BitXor(48)})
		ormtest.AssertNoError(t, err)
		g, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		g1, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n1.ID})
		if g.Integer != 26 || g1.Integer != -26 {
			t.Fatalf("expected 26 and -26, got %d and %d", g.Integer, g1.Integer)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_bitwise_xor_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		emp, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "John", "lastname": "Doe"})
		ormtest.AssertNoError(t, err)
		_, err = EmployeeObjects(db).Update(ctx, orm.KV{"salary": orm.F("salary").BitXor(48)})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, emp))
		if emp.Salary.Valid {
			t.Fatalf("expected nil salary, got %+v", emp.Salary)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_bitwise_xor_right_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		emp, err := EmployeeObjects(db).Create(ctx, orm.KV{"firstname": "John", "lastname": "Doe", "salary": int64(48)})
		ormtest.AssertNoError(t, err)
		_, err = EmployeeObjects(db).Update(ctx, orm.KV{"salary": orm.F("salary").BitXor(nil)})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, orm.RefreshFromDB(ctx, db, emp))
		if emp.Salary.Valid {
			t.Fatalf("expected nil salary, got %+v", emp.Salary)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_lefthand_bitwise_xor_not_supported", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "oracle" {
			t.Skip("Oracle-only Bitwise XOR NotSupported test")
		}
		_, err := NumberObjects(tc.DB()).Update(tc.Ctx(), orm.KV{"integer": orm.F("integer").BitXor(48)})
		if err == nil {
			t.Fatalf("expected error")
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_right_hand_addition", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{
			"integer": orm.NewValue(15).Add(orm.F("integer")), "float": orm.NewValue(42.7).Add(orm.F("float")),
		})
		ormtest.AssertNoError(t, err)
		got, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		if got.Integer != 57 {
			t.Fatalf("expected 57, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, 58.200, 0.001)
	})

	suite.RunTestCase("ExpressionOperatorTests/test_right_hand_subtraction", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{
			"integer": orm.NewValue(15).Sub(orm.F("integer")), "float": orm.NewValue(42.7).Sub(orm.F("float")),
		})
		ormtest.AssertNoError(t, err)
		got, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		if got.Integer != -27 {
			t.Fatalf("expected -27, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, 27.200, 0.001)
	})

	suite.RunTestCase("ExpressionOperatorTests/test_right_hand_multiplication", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{
			"integer": orm.NewValue(15).Mul(orm.F("integer")), "float": orm.NewValue(42.7).Mul(orm.F("float")),
		})
		ormtest.AssertNoError(t, err)
		got, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		if got.Integer != 630 {
			t.Fatalf("expected 630, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, 661.850, 0.001)
	})

	suite.RunTestCase("ExpressionOperatorTests/test_right_hand_division", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{
			"integer": orm.NewValue(640).Div(orm.F("integer")), "float": orm.NewValue(42.7).Div(orm.F("float")),
		})
		ormtest.AssertNoError(t, err)
		got, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		if got.Integer != 15 {
			t.Fatalf("expected 15, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, 2.755, 0.001)
	})

	suite.RunTestCase("ExpressionOperatorTests/test_right_hand_modulo", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{"integer": orm.NewValue(69).Mod(orm.F("integer"))})
		ormtest.AssertNoError(t, err)
		got, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		if got.Integer != 27 {
			t.Fatalf("expected 27, got %d", got.Integer)
		}
	})

	suite.RunTestCase("ExpressionOperatorTests/test_righthand_power", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n, _ := seedOpNumbers(ctx, db)
		_, err := NumberObjects(db).Filter(orm.KV{"pk": n.ID}).Update(ctx, orm.KV{
			"integer": orm.NewValue(2).Pow(orm.F("integer")), "float": orm.NewValue(1.5).Pow(orm.F("float")),
		})
		ormtest.AssertNoError(t, err)
		got, _ := NumberObjects(db).Get(ctx, orm.KV{"pk": n.ID})
		if got.Integer != 4398046511104 {
			t.Fatalf("expected 4398046511104, got %d", got.Integer)
		}
		assertApproxFloat(t, got.Float.V, 536.308, 0.001)
	})

	// FTimeDeltaTests
	type tdSeed struct {
		sday     types.Date
		stime    time.Time
		deltas   []types.Duration
		delays   []types.Duration
		daysLong []types.Duration
		e0       *Experiment
		expnames []string
	}
	seedTimeDelta := func(ctx context.Context, db *conn.DB) tdSeed {
		sday := types.NewDate(2010, 6, 25)
		stime := time.Date(2010, 6, 25, 12, 15, 30, 747000000, time.UTC)
		delta0 := types.Duration(0)
		delta1 := types.Duration(253 * time.Microsecond * 1000)
		delta2 := types.Duration(44 * time.Second)
		delta3 := types.Duration(21*time.Hour + 8*time.Minute)
		delta4 := types.Duration(10 * 24 * time.Hour)
		delta5 := types.Duration(90 * 24 * time.Hour)

		var out tdSeed
		out.sday = sday
		out.stime = stime
		out.deltas = []types.Duration{delta0, delta1, delta2, delta3, delta4, delta5}

		mkExp := func(name string, assigned types.Date, start time.Time, end time.Time, est types.Duration) *Experiment {
			e, err := ExperimentObjects(db).Create(ctx, orm.KV{
				"name": name, "assigned": assigned, "start": start, "end": end,
				"completed": types.DateFromTime(end), "estimated_time": est,
			})
			if err != nil {
				panic(err)
			}
			out.delays = append(out.delays, types.Duration(e.Start.Sub(dateMidnightUTC(e.Assigned))))
			out.daysLong = append(out.daysLong, types.Duration(dateMidnightUTC(e.Completed).Sub(dateMidnightUTC(e.Assigned))))
			out.expnames = append(out.expnames, e.Name)
			return e
		}

		out.e0 = mkExp("e0", sday, stime, stime.Add(time.Duration(delta0)), delta0)
		delay1 := 24 * time.Hour
		mkExp("e1", sday, stime.Add(delay1), stime.Add(delay1).Add(time.Duration(delta1)), delta1)
		mkExp("e2", addDateDays(sday, -3), stime, stime.Add(time.Duration(delta2)), types.Duration(time.Hour))
		delay3 := 4 * 24 * time.Hour
		mkExp("e3", sday, stime.Add(delay3), stime.Add(delay3).Add(time.Duration(delta3)), delta3)
		mkExp("e4", addDateDays(sday, -10), stime, stime.Add(time.Duration(delta4)), delta4-types.Duration(24*time.Hour))
		delay5 := 30 * 24 * time.Hour
		mkExp("e5", sday, stime.Add(delay5), stime.Add(delay5).Add(time.Duration(delta5)), delta5)
		return out
	}

	expNamesOf := func(exps []*Experiment) []string {
		names := make([]string, len(exps))
		for i, e := range exps {
			names[i] = e.Name
		}
		return names
	}
	assertStrSlice := func(t *testing.T, got, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("expected %v, got %v", want, got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("expected %v, got %v", want, got)
			}
		}
	}

	suite.RunTestCase("FTimeDeltaTests/test_multiple_query_compilation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		qs := ExperimentObjects(db).Filter(orm.KV{"end__lt": orm.F("start").Add(types.Duration(time.Hour))})
		s1, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		s2, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if s1 != s2 {
			t.Fatalf("SQL mismatch:\n%s\nvs\n%s", s1, s2)
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_query_clone", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		qs := ExperimentObjects(db).Filter(orm.KV{"end__lt": orm.F("start").Add(types.Duration(time.Hour))})
		qs2 := qs.All()
		_, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		_, err = qs2.Fetch(ctx)
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("FTimeDeltaTests/test_delta_add", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sd := seedTimeDelta(ctx, db)
		for i, delta := range sd.deltas {
			r1, err := ExperimentObjects(db).Filter(orm.KV{"end__lt": orm.F("start").Add(delta)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r1), sd.expnames[:i])

			r2, err := ExperimentObjects(db).Filter(orm.KV{"end__lt": orm.NewValue(delta).Add(orm.F("start"))}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r2), sd.expnames[:i])

			r3, err := ExperimentObjects(db).Filter(orm.KV{"end__lte": orm.F("start").Add(delta)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r3), sd.expnames[:i+1])
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_delta_subtract", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sd := seedTimeDelta(ctx, db)
		for i, delta := range sd.deltas {
			r1, err := ExperimentObjects(db).Filter(orm.KV{"start__gt": orm.F("end").Sub(delta)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r1), sd.expnames[:i])

			r2, err := ExperimentObjects(db).Filter(orm.KV{"start__gte": orm.F("end").Sub(delta)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r2), sd.expnames[:i+1])
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sd := seedTimeDelta(ctx, db)
		for i, delta := range sd.deltas {
			r1, err := ExperimentObjects(db).Exclude(orm.KV{"end__lt": orm.F("start").Add(delta)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r1), sd.expnames[i:])

			r2, err := ExperimentObjects(db).Exclude(orm.KV{"end__lte": orm.F("start").Add(delta)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r2), sd.expnames[i+1:])
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_date_comparison", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sd := seedTimeDelta(ctx, db)
		for i, days := range sd.daysLong {
			r1, err := ExperimentObjects(db).Filter(orm.KV{"completed__lt": orm.F("assigned").Add(days)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r1), sd.expnames[:i])

			r2, err := ExperimentObjects(db).Filter(orm.KV{"completed__lte": orm.F("assigned").Add(days)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r2), sd.expnames[:i+1])
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_datetime_and_durationfield_addition_with_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		rows, err := ExperimentObjects(db).Filter(orm.KV{"end": orm.F("start").Add(orm.F("estimated_time"))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) == 0 {
			t.Fatalf("expected non-empty")
		}
		all, _ := ExperimentObjects(db).Fetch(ctx)
		var want []string
		for _, e := range all {
			if e.End.Equal(e.Start.Add(time.Duration(e.EstimatedTime))) {
				want = append(want, e.Name)
			}
		}
		assertStrSlice(t, expNamesOf(rows), want)
	})

	suite.RunTestCase("FTimeDeltaTests/test_datetime_and_duration_field_addition_with_annotate_and_no_output_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		rows, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"estimated_end": orm.F("start").Add(orm.F("estimated_time")),
		}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, e := range rows {
			v, _ := e.State().GetAnnotation("estimated_end")
			dt, ok := v.(time.Time)
			if !ok || !dt.Equal(e.Start.Add(time.Duration(e.EstimatedTime))) {
				t.Fatalf("expected %v, got %#v", e.Start.Add(time.Duration(e.EstimatedTime)), v)
			}
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_datetime_subtraction_with_annotate_and_no_output_field", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsTemporalSubtraction() {
			t.Skip("backend does not support temporal subtraction")
		}
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		rows, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"calculated_duration": orm.F("end").Sub(orm.F("start")),
		}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, e := range rows {
			v, _ := e.State().GetAnnotation("calculated_duration")
			dur, ok := v.(types.Duration)
			if !ok || time.Duration(dur) != e.End.Sub(e.Start) {
				t.Fatalf("expected %v, got %#v", e.End.Sub(e.Start), v)
			}
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_mixed_comparisons1", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() == "sqlite" {
			// Matches Django sqlite3/features.py django_test_expected_failures:
			// "The django_format_dtdelta() function doesn't properly handle mixed Date/DateTime fields and timedeltas."
			t.Skip("expectedFailure on SQLite (django_format_dtdelta mixed Date/DateTime comparison)")
		}
		sd := seedTimeDelta(ctx, db)
		for i, delay := range sd.delays {
			r1, err := ExperimentObjects(db).Filter(orm.KV{"assigned__gt": orm.F("start").Sub(delay)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r1), sd.expnames[:i])

			r2, err := ExperimentObjects(db).Filter(orm.KV{"assigned__gte": orm.F("start").Sub(delay)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r2), sd.expnames[:i+1])
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_mixed_comparisons2", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sd := seedTimeDelta(ctx, db)
		for i, delay := range sd.delays {
			days := types.Duration(time.Duration(delay/types.Duration(24*time.Hour)) * 24 * time.Hour)
			r1, err := ExperimentObjects(db).Filter(orm.KV{"start__lt": orm.F("assigned").Add(days)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r1), sd.expnames[:i])

			r2, err := ExperimentObjects(db).Filter(orm.KV{"start__lte": orm.F("assigned").Add(days).Add(types.Duration(24 * time.Hour))}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertStrSlice(t, expNamesOf(r2), sd.expnames[:i+1])
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_delta_update", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sd := seedTimeDelta(ctx, db)
		for _, delta := range sd.deltas {
			exps, err := ExperimentObjects(db).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			expDur := make([]time.Duration, len(exps))
			expStarts := make([]time.Time, len(exps))
			expEnds := make([]time.Time, len(exps))
			for i, e := range exps {
				expDur[i] = e.End.Sub(e.Start)
				expStarts[i] = e.Start.Add(time.Duration(delta))
				expEnds[i] = e.End.Add(time.Duration(delta))
			}
			_, err = ExperimentObjects(db).Update(ctx, orm.KV{
				"start": orm.F("start").Add(delta), "end": orm.F("end").Add(delta),
			})
			ormtest.AssertNoError(t, err)
			exps2, err := ExperimentObjects(db).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			for i, e := range exps2 {
				if !e.Start.Equal(expStarts[i]) || !e.End.Equal(expEnds[i]) || e.End.Sub(e.Start) != expDur[i] {
					t.Fatalf("mismatch at %d: start=%v want %v, end=%v want %v", i, e.Start, expStarts[i], e.End, expEnds[i])
				}
			}
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_invalid_operator", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		_, err := ExperimentObjects(db).Filter(orm.KV{"start": orm.F("start").Mul(types.Duration(0))}).Fetch(ctx)
		if err == nil {
			t.Fatalf("expected DatabaseError for invalid temporal operator")
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_durationfield_add", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		z, err := ExperimentObjects(db).Filter(orm.KV{"start": orm.F("start").Add(orm.F("estimated_time"))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertStrSlice(t, expNamesOf(z), []string{"e0"})

		lt, err := ExperimentObjects(db).Filter(orm.KV{"end__lt": orm.F("start").Add(orm.F("estimated_time"))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertStrSlice(t, expNamesOf(lt), []string{"e2"})

		dm, err := ExperimentObjects(db).Filter(orm.KV{"end__gte": orm.F("start").Add(orm.F("estimated_time")).Add(types.Duration(time.Hour))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertStrSlice(t, expNamesOf(dm), []string{"e4"})

		first, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"shifted": orm.NewExpressionWrapper(orm.F("start").Add(orm.NewValue(nil, orm.NewDurationField(""))), orm.NewDateTimeField("")),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := first.State().GetAnnotation("shifted"); v != nil {
			t.Fatalf("expected nil, got %#v", v)
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_durationfield_multiply_divide", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		_, err := ExperimentObjects(db).Update(ctx, orm.KV{"scalar": int64(2)})
		ormtest.AssertNoError(t, err)
		tests := []struct {
			expr   any
			scalar float64
		}{
			{mustDecExpr("2"), 2},
			{orm.F("scalar"), 2},
			{int64(2), 2},
			{3.2, 3.2},
		}
		for _, tcItem := range tests {
			qs, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
				"multiplied": orm.NewExpressionWrapper(orm.NewCombinedExpression(asExprAny(tcItem.expr), "*", orm.F("estimated_time")), orm.NewDurationField("")),
				"divided":    orm.NewExpressionWrapper(orm.F("estimated_time").Div(tcItem.expr), orm.NewDurationField("")),
			}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			for _, exp := range qs {
				mVal, _ := exp.State().GetAnnotation("multiplied")
				dVal, _ := exp.State().GetAnnotation("divided")
				mDur := mVal.(types.Duration)
				dDur := dVal.(types.Duration)
				wantMul := time.Duration(float64(exp.EstimatedTime) * tcItem.scalar)
				wantDiv := time.Duration(float64(exp.EstimatedTime) / tcItem.scalar)
				if diff := time.Duration(mDur) - wantMul; diff < -time.Millisecond || diff > time.Millisecond {
					t.Fatalf("multiplied mismatch: got %v, want %v", mDur, wantMul)
				}
				if diff := time.Duration(dDur) - wantDiv; diff < -time.Millisecond || diff > time.Millisecond {
					t.Fatalf("divided mismatch: got %v, want %v", dDur, wantDiv)
				}
			}
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_duration_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sd := seedTimeDelta(ctx, db)
		for _, delta := range sd.deltas {
			rows, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{"duration": orm.F("estimated_time").Add(delta)}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			for _, obj := range rows {
				v, _ := obj.State().GetAnnotation("duration")
				if v.(types.Duration) != obj.EstimatedTime+delta {
					t.Fatalf("expected %v, got %v", obj.EstimatedTime+delta, v)
				}
			}
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_date_subtraction", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsTemporalSubtraction() {
			t.Skip("backend does not support temporal subtraction")
		}
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		qs := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"completion_duration": orm.F("completed").Sub(orm.F("assigned")),
		})
		r1, err := qs.Filter(orm.KV{"completion_duration__gte": types.Duration(5 * 24 * time.Hour)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertStrSlice(t, expNamesOf(r1), []string{"e3", "e4", "e5"})

		r2, err := qs.Filter(orm.KV{"completion_duration__gte": types.Duration(120 * 24 * time.Hour)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertStrSlice(t, expNamesOf(r2), []string{"e5"})

		r3, err := qs.Filter(orm.KV{"completion_duration__lt": types.Duration(5 * 24 * time.Hour)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertStrSlice(t, expNamesOf(r3), []string{"e0", "e1", "e2"})

		f1, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"difference": orm.F("completed").Sub(orm.NewValue(nil, orm.NewDateField(""))),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := f1.State().GetAnnotation("difference"); v != nil {
			t.Fatalf("expected nil, got %#v", v)
		}

		f2, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"shifted": orm.NewExpressionWrapper(orm.F("completed").Sub(orm.NewValue(nil, orm.NewDurationField(""))), orm.NewDateField("")),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := f2.State().GetAnnotation("shifted"); v != nil {
			t.Fatalf("expected nil, got %#v", v)
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_date_subquery_subtraction", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsTemporalSubtraction() {
			t.Skip("backend does not support temporal subtraction")
		}
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		sub := orm.NewSubquery(ExperimentObjects(db).Filter(orm.KV{"pk": orm.OuterRef("pk")}).ValuesQuery("completed").RawQuery())
		ex, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"difference": sub.Sub(orm.F("completed")),
		}).Filter(orm.KV{"difference": types.Duration(0)}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ex {
			t.Fatalf("expected true")
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_date_case_subtraction", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsTemporalSubtraction() {
			t.Skip("backend does not support temporal subtraction")
		}
		ctx, db := tc.Ctx(), tc.DB()
		sd := seedTimeDelta(ctx, db)
		got, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"date_case": orm.NewCase([]*orm.When{orm.NewWhen(orm.Q(orm.KV{"name": "e0"}), orm.F("completed"))}, nil, orm.NewDateField("")),
			"completed_value": orm.NewValue(sd.e0.Completed, orm.NewDateField("")),
			"difference":      orm.F("date_case").Sub(orm.F("completed_value")),
		}).Filter(orm.KV{"difference": types.Duration(0)}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if got.ID != sd.e0.ID {
			t.Fatalf("expected e0 (%d), got %d", sd.e0.ID, got.ID)
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_time_subtraction", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsTemporalSubtraction() {
			t.Skip("backend does not support temporal subtraction")
		}
		ctx, db := tc.Ctx(), tc.DB()
		_, err := TimeObjects(db).Create(ctx, orm.KV{"time": types.NewTime(12, 30, 15, 2345)})
		ormtest.AssertNoError(t, err)
		got, err := TimeObjects(db).Annotate(map[string]orm.Expression{
			"difference": orm.F("time").Sub(orm.NewValue(types.NewTime(11, 15, 0, 0))),
		}).Get(ctx)
		ormtest.AssertNoError(t, err)
		wantDur := types.Duration(1*time.Hour + 15*time.Minute + 15*time.Second + 2345*time.Microsecond)
		if v, _ := got.State().GetAnnotation("difference"); v != wantDur {
			t.Fatalf("expected %v, got %#v", wantDur, v)
		}

		f1, err := TimeObjects(db).Annotate(map[string]orm.Expression{
			"difference": orm.F("time").Sub(orm.NewValue(nil, orm.NewTimeField(""))),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := f1.State().GetAnnotation("difference"); v != nil {
			t.Fatalf("expected nil, got %#v", v)
		}

		f2, err := TimeObjects(db).Annotate(map[string]orm.Expression{
			"shifted": orm.NewExpressionWrapper(orm.F("time").Sub(orm.NewValue(nil, orm.NewDurationField(""))), orm.NewTimeField("")),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := f2.State().GetAnnotation("shifted"); v != nil {
			t.Fatalf("expected nil, got %#v", v)
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_time_subquery_subtraction", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsTemporalSubtraction() {
			t.Skip("backend does not support temporal subtraction")
		}
		ctx, db := tc.Ctx(), tc.DB()
		_, err := TimeObjects(db).Create(ctx, orm.KV{"time": types.NewTime(12, 30, 15, 2345)})
		ormtest.AssertNoError(t, err)
		sub := orm.NewSubquery(TimeObjects(db).Filter(orm.KV{"pk": orm.OuterRef("pk")}).ValuesQuery("time").RawQuery())
		ex, err := TimeObjects(db).Annotate(map[string]orm.Expression{
			"difference": sub.Sub(orm.F("time")),
		}).Filter(orm.KV{"difference": types.Duration(0)}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ex {
			t.Fatalf("expected true")
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_datetime_subtraction", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsTemporalSubtraction() {
			t.Skip("backend does not support temporal subtraction")
		}
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		under, err := ExperimentObjects(db).Filter(orm.KV{"estimated_time__gt": orm.F("end").Sub(orm.F("start"))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertStrSlice(t, expNamesOf(under), []string{"e2"})

		over, err := ExperimentObjects(db).Filter(orm.KV{"estimated_time__lt": orm.F("end").Sub(orm.F("start"))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertStrSlice(t, expNamesOf(over), []string{"e4"})

		f1, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"difference": orm.F("start").Sub(orm.NewValue(nil, orm.NewDateTimeField(""))),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := f1.State().GetAnnotation("difference"); v != nil {
			t.Fatalf("expected nil, got %#v", v)
		}

		f2, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"shifted": orm.NewExpressionWrapper(orm.F("start").Sub(orm.NewValue(nil, orm.NewDurationField(""))), orm.NewDateTimeField("")),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v, _ := f2.State().GetAnnotation("shifted"); v != nil {
			t.Fatalf("expected nil, got %#v", v)
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_datetime_subquery_subtraction", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsTemporalSubtraction() {
			t.Skip("backend does not support temporal subtraction")
		}
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		sub := orm.NewSubquery(ExperimentObjects(db).Filter(orm.KV{"pk": orm.OuterRef("pk")}).ValuesQuery("start").RawQuery())
		ex, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"difference": sub.Sub(orm.F("start")),
		}).Filter(orm.KV{"difference": types.Duration(0)}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !ex {
			t.Fatalf("expected true")
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_datetime_subtraction_microseconds", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsTemporalSubtraction() {
			t.Skip("backend does not support temporal subtraction")
		}
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		delta := types.DurationFromMicroseconds(8999999999999999)
		_, err := ExperimentObjects(db).Update(ctx, orm.KV{"end": orm.F("start").Add(delta)})
		ormtest.AssertNoError(t, err)
		rows, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{"delta": orm.F("end").Sub(orm.F("start"))}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, e := range rows {
			v, _ := e.State().GetAnnotation("delta")
			if v.(types.Duration) != delta {
				t.Fatalf("expected %v, got %v", delta, v)
			}
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_duration_with_datetime", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sd := seedTimeDelta(ctx, db)
		rows, err := ExperimentObjects(db).Exclude(orm.KV{"name": "e1"}).
			Filter(orm.KV{"completed__gt": orm.NewValue(sd.stime).Add(orm.F("estimated_time"))}).
			OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertStrSlice(t, expNamesOf(rows), []string{"e3", "e4", "e5"})
	})

	suite.RunTestCase("FTimeDeltaTests/test_duration_with_datetime_microseconds", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		delta := types.DurationFromMicroseconds(8999999999999999)
		rows, err := ExperimentObjects(db).Annotate(map[string]orm.Expression{
			"dt": orm.NewExpressionWrapper(orm.F("start").Add(delta), orm.NewDateTimeField("")),
		}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, e := range rows {
			v, _ := e.State().GetAnnotation("dt")
			if !v.(time.Time).Equal(e.Start.Add(time.Duration(delta))) {
				t.Fatalf("expected %v, got %v", e.Start.Add(time.Duration(delta)), v)
			}
		}
	})

	suite.RunTestCase("FTimeDeltaTests/test_date_minus_duration", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		rows, err := ExperimentObjects(db).Filter(orm.KV{
			"assigned__lt": orm.F("completed").Sub(orm.NewValue(types.Duration(4 * 24 * time.Hour))),
		}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertStrSlice(t, expNamesOf(rows), []string{"e3", "e4", "e5"})
	})

	suite.RunTestCase("FTimeDeltaTests/test_negative_timedelta_update", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedTimeDelta(ctx, db)
		exps := ExperimentObjects(db).Filter(orm.KV{"name": "e0"}).
			Annotate(map[string]orm.Expression{"start_sub_seconds": orm.F("start").Add(types.Duration(-30 * time.Second))}).
			Annotate(map[string]orm.Expression{"start_sub_minutes": orm.F("start_sub_seconds").Add(types.Duration(-30 * time.Minute))}).
			Annotate(map[string]orm.Expression{"start_sub_hours": orm.F("start_sub_minutes").Add(types.Duration(-2 * time.Hour))}).
			Annotate(map[string]orm.Expression{"new_start": orm.F("start_sub_hours").Add(types.Duration(-48 * time.Hour))}).
			Annotate(map[string]orm.Expression{"new_start": orm.F("new_start").Add(types.Duration(-30 * time.Microsecond))})
		_, err := exps.Update(ctx, orm.KV{"start": orm.F("new_start")})
		ormtest.AssertNoError(t, err)
		expected := time.Date(2010, 6, 23, 9, 45, 0, 746970000, time.UTC)
		e0, err := ExperimentObjects(db).Get(ctx, orm.KV{"name": "e0"})
		ormtest.AssertNoError(t, err)
		if !e0.Start.Equal(expected) {
			t.Fatalf("expected %v, got %v", expected, e0.Start)
		}
	})
}

func asExprAny(v any) orm.Expression {
	if e, ok := v.(orm.Expression); ok {
		return e
	}
	return orm.NewValue(v)
}

var _ = strings.Contains
