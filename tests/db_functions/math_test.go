package db_functions

import (
	"math"
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestMath(t *testing.T) {
	suite := newDBFunctionsSuite(t)

	// --- Unary NumericOutputFieldMixin tests (12 classes x 5 = 60 tests) ---
	type unaryNumericSpec struct {
		className string
		fn        func(any) *orm.Func
		lookup    string
		mathFn    func(float64) float64
		dec1, dec2 string
		flt1, flt2 float64
		int1, int2, int3 int64
		trA, trB  string
		trFilter  string
		trVal     any
		trWant    string
	}

	unaryNumericSpecs := []unaryNumericSpec{
		{
			"ACosTests", orm.ACos, "acos", math.Acos,
			"-0.9", "0.6", -0.5, 0.33, 0, 1, -1,
			"0.5", "-0.9", "n1__acos__lt", 2, "0.5",
		},
		{
			"ASinTests", orm.ASin, "asin", math.Asin,
			"0.9", "0.6", -0.5, 0.87, 0, 1, -1,
			"0.1", "1.0", "n1__asin__gt", 1, "1.0",
		},
		{
			"ATanTests", orm.ATan, "atan", math.Atan,
			"-12.9", "0.6", -27.5, 0.33, -20, 15, -1,
			"3.12", "-5", "n1__atan__gt", 0, "3.12",
		},
		{
			"CosTests", orm.Cos, "cos", math.Cos,
			"-12.9", "0.6", -27.5, 0.33, -20, 15, -1,
			"-8.0", "3.14", "n1__cos__gt", -0.2, "-8.0",
		},
		{
			"CotTests", orm.Cot, "cot", func(x float64) float64 { return 1.0 / math.Tan(x) },
			"-12.9", "0.6", -27.5, 0.33, -5, 15, -1,
			"12.0", "1.0", "n1__cot__gt", 0, "1.0",
		},
		{
			"DegreesTests", orm.Degrees, "degrees", func(x float64) float64 { return x * 180.0 / math.Pi },
			"-12.9", "0.6", -27.5, 0.33, -20, 15, -1,
			"5.4", "-30", "n1__degrees__gt", 0, "5.4",
		},
		{
			"ExpTests", orm.Exp, "exp", math.Exp,
			"-12.9", "0.6", -27.5, 0.33, -20, 15, -1,
			"12.0", "-1.0", "n1__exp__gt", 10, "12.0",
		},
		{
			"LnTests", orm.Ln, "ln", math.Log,
			"12.9", "0.6", 27.5, 0.33, 20, 15, 1,
			"12.0", "1.0", "n1__ln__gt", 0, "12.0",
		},
		{
			"RadiansTests", orm.Radians, "radians", func(x float64) float64 { return x * math.Pi / 180.0 },
			"-12.9", "0.6", -27.5, 0.33, -20, 15, -1,
			"2.0", "-1.0", "n1__radians__gt", 0, "2.0",
		},
		{
			"SinTests", orm.Sin, "sin", math.Sin,
			"-12.9", "0.6", -27.5, 0.33, -20, 15, -1,
			"5.4", "0.1", "n1__sin__lt", 0, "5.4",
		},
		{
			"SqrtTests", orm.Sqrt, "sqrt", math.Sqrt,
			"12.9", "0.6", 27.5, 0.33, 20, 15, 1,
			"6.0", "1.0", "n1__sqrt__gt", 2, "6.0",
		},
		{
			"TanTests", orm.Tan, "tan", math.Tan,
			"-12.9", "0.6", -27.5, 0.33, -20, 15, -1,
			"0.0", "12.0", "n1__tan__lt", 0, "12.0",
		},
	}

	for _, s := range unaryNumericSpecs {
		spec := s
		suite.RunTestCase(spec.className+"/test_null", func(t *testing.T, tc *ormtest.TestCase) {
			ctx, db := tc.Ctx(), tc.DB()
			_, err := IntegerModelObjects(db).Create(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
			obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{"val": spec.fn("normal")}).First(ctx)
			ormtest.AssertNoError(t, err)
			if v := annRaw(obj, "val"); v != nil {
				t.Fatalf("val = %v, want nil", v)
			}
		})

		suite.RunTestCase(spec.className+"/test_decimal", func(t *testing.T, tc *ormtest.TestCase) {
			ctx, db := tc.Ctx(), tc.DB()
			_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec(spec.dec1), "n2": dec(spec.dec2)})
			ormtest.AssertNoError(t, err)
			obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{
				"n1_v": spec.fn("n1"),
				"n2_v": spec.fn("n2"),
			}).First(ctx)
			ormtest.AssertNoError(t, err)
			n1f, _ := obj.N1.Float64()
			n2f, _ := obj.N2.V.Float64()
			assertAlmostEqualDecimal(t, annDecimal(t, obj, "n1_v"), spec.mathFn(n1f), 6)
			assertAlmostEqualDecimal(t, annDecimal(t, obj, "n2_v"), spec.mathFn(n2f), 6)
		})

		suite.RunTestCase(spec.className+"/test_float", func(t *testing.T, tc *ormtest.TestCase) {
			ctx, db := tc.Ctx(), tc.DB()
			_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": spec.flt1, "f2": spec.flt2})
			ormtest.AssertNoError(t, err)
			obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{
				"f1_v": spec.fn("f1"),
				"f2_v": spec.fn("f2"),
			}).First(ctx)
			ormtest.AssertNoError(t, err)
			assertAlmostEqualFloat(t, annFloat(t, obj, "f1_v"), spec.mathFn(obj.F1.V), 6)
			assertAlmostEqualFloat(t, annFloat(t, obj, "f2_v"), spec.mathFn(obj.F2.V), 6)
		})

		suite.RunTestCase(spec.className+"/test_integer", func(t *testing.T, tc *ormtest.TestCase) {
			ctx, db := tc.Ctx(), tc.DB()
			_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": spec.int1, "normal": spec.int2, "big": spec.int3})
			ormtest.AssertNoError(t, err)
			obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
				"small_v":  spec.fn("small"),
				"normal_v": spec.fn("normal"),
				"big_v":    spec.fn("big"),
			}).First(ctx)
			ormtest.AssertNoError(t, err)
			assertAlmostEqualFloat(t, annFloat(t, obj, "small_v"), spec.mathFn(float64(obj.Small.V)), 6)
			assertAlmostEqualFloat(t, annFloat(t, obj, "normal_v"), spec.mathFn(float64(obj.Normal.V)), 6)
			assertAlmostEqualFloat(t, annFloat(t, obj, "big_v"), spec.mathFn(float64(obj.Big.V)), 6)
		})

		suite.RunTestCase(spec.className+"/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
			ctx, db := tc.Ctx(), tc.DB()
			_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec(spec.trA), "n2": dec("0")})
			ormtest.AssertNoError(t, err)
			_, err = DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec(spec.trB), "n2": dec("0")})
			ormtest.AssertNoError(t, err)
			obj, err := DecimalModelObjects(db).Filter(orm.KV{spec.trFilter: spec.trVal}).Get(ctx)
			ormtest.AssertNoError(t, err)
			if !obj.N1.Equal(dec(spec.trWant)) {
				t.Fatalf("got N1=%s, want %s", obj.N1.String(), spec.trWant)
			}
		})
	}

	// --- AbsTests (5) ---

	suite.RunTestCase("AbsTests/test_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{"null_abs": orm.Abs("normal")}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(obj, "null_abs"); v != nil {
			t.Fatalf("null_abs = %v, want nil", v)
		}
	})

	suite.RunTestCase("AbsTests/test_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-0.8"), "n2": dec("1.2")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{
			"n1_abs": orm.Abs("n1"),
			"n2_abs": orm.Abs("n2"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annDecimal(t, obj, "n1_abs"); !v.Equal(dec("0.8")) {
			t.Fatalf("n1_abs = %s, want 0.8", v.String())
		}
		if v := annDecimal(t, obj, "n2_abs"); !v.Equal(dec("1.2")) {
			t.Fatalf("n2_abs = %s, want 1.2", v.String())
		}
	})

	suite.RunTestCase("AbsTests/test_float", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": -0.5, "f2": 12.0})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{
			"f1_abs": orm.Abs("f1"),
			"f2_abs": orm.Abs("f2"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annFloat(t, obj, "f1_abs"); v != 0.5 {
			t.Fatalf("f1_abs = %v, want 0.5", v)
		}
		if v := annFloat(t, obj, "f2_abs"); v != 12.0 {
			t.Fatalf("f2_abs = %v, want 12.0", v)
		}
	})

	suite.RunTestCase("AbsTests/test_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": 12, "normal": 0, "big": -45})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"small_abs":  orm.Abs("small"),
			"normal_abs": orm.Abs("normal"),
			"big_abs":    orm.Abs("big"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annInt(t, obj, "small_abs"); v != 12 {
			t.Fatalf("small_abs = %d, want 12", v)
		}
		if v := annInt(t, obj, "normal_abs"); v != 0 {
			t.Fatalf("normal_abs = %d, want 0", v)
		}
		if v := annInt(t, obj, "big_abs"); v != 45 {
			t.Fatalf("big_abs = %d, want 45", v)
		}
	})

	suite.RunTestCase("AbsTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-1.5"), "n2": dec("0")})
		ormtest.AssertNoError(t, err)
		_, err = DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-0.5"), "n2": dec("0")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Filter(orm.KV{"n1__abs__gt": 1}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !obj.N1.Equal(dec("-1.5")) {
			t.Fatalf("n1 = %s, want -1.5", obj.N1.String())
		}
	})

	// --- CeilTests (5) ---

	suite.RunTestCase("CeilTests/test_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{"null_ceil": orm.Ceil("normal")}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(obj, "null_ceil"); v != nil {
			t.Fatalf("null_ceil = %v, want nil", v)
		}
	})

	suite.RunTestCase("CeilTests/test_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("12.9"), "n2": dec("0.6")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{
			"n1_ceil": orm.Ceil("n1"),
			"n2_ceil": orm.Ceil("n2"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annDecimal(t, obj, "n1_ceil"); !v.Equal(dec("13")) {
			t.Fatalf("n1_ceil = %s, want 13", v.String())
		}
		if v := annDecimal(t, obj, "n2_ceil"); !v.Equal(dec("1")) {
			t.Fatalf("n2_ceil = %s, want 1", v.String())
		}
	})

	suite.RunTestCase("CeilTests/test_float", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": -12.5, "f2": 21.33})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{
			"f1_ceil": orm.Ceil("f1"),
			"f2_ceil": orm.Ceil("f2"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annFloat(t, obj, "f1_ceil"); v != math.Ceil(obj.F1.V) {
			t.Fatalf("f1_ceil = %v, want %v", v, math.Ceil(obj.F1.V))
		}
		if v := annFloat(t, obj, "f2_ceil"); v != math.Ceil(obj.F2.V) {
			t.Fatalf("f2_ceil = %v, want %v", v, math.Ceil(obj.F2.V))
		}
	})

	suite.RunTestCase("CeilTests/test_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": -11, "normal": 0, "big": -100})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"small_ceil":  orm.Ceil("small"),
			"normal_ceil": orm.Ceil("normal"),
			"big_ceil":    orm.Ceil("big"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annInt(t, obj, "small_ceil"); v != -11 {
			t.Fatalf("small_ceil = %d, want -11", v)
		}
		if v := annInt(t, obj, "normal_ceil"); v != 0 {
			t.Fatalf("normal_ceil = %d, want 0", v)
		}
		if v := annInt(t, obj, "big_ceil"); v != -100 {
			t.Fatalf("big_ceil = %d, want -100", v)
		}
	})

	suite.RunTestCase("CeilTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("3.12"), "n2": dec("0")})
		ormtest.AssertNoError(t, err)
		_, err = DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("1.25"), "n2": dec("0")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Filter(orm.KV{"n1__ceil__gt": 3}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !obj.N1.Equal(dec("3.12")) {
			t.Fatalf("n1 = %s, want 3.12", obj.N1.String())
		}
	})

	// --- FloorTests (5) ---

	suite.RunTestCase("FloorTests/test_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{"null_floor": orm.Floor("normal")}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(obj, "null_floor"); v != nil {
			t.Fatalf("null_floor = %v, want nil", v)
		}
	})

	suite.RunTestCase("FloorTests/test_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-12.9"), "n2": dec("0.6")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{
			"n1_floor": orm.Floor("n1"),
			"n2_floor": orm.Floor("n2"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annDecimal(t, obj, "n1_floor"); !v.Equal(dec("-13")) {
			t.Fatalf("n1_floor = %s, want -13", v.String())
		}
		if v := annDecimal(t, obj, "n2_floor"); !v.Equal(dec("0")) {
			t.Fatalf("n2_floor = %s, want 0", v.String())
		}
	})

	suite.RunTestCase("FloorTests/test_float", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": -27.5, "f2": 0.33})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{
			"f1_floor": orm.Floor("f1"),
			"f2_floor": orm.Floor("f2"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annFloat(t, obj, "f1_floor"); v != math.Floor(obj.F1.V) {
			t.Fatalf("f1_floor = %v, want %v", v, math.Floor(obj.F1.V))
		}
		if v := annFloat(t, obj, "f2_floor"); v != math.Floor(obj.F2.V) {
			t.Fatalf("f2_floor = %v, want %v", v, math.Floor(obj.F2.V))
		}
	})

	suite.RunTestCase("FloorTests/test_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": -20, "normal": 15, "big": -1})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"small_floor":  orm.Floor("small"),
			"normal_floor": orm.Floor("normal"),
			"big_floor":    orm.Floor("big"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annInt(t, obj, "small_floor"); v != -20 {
			t.Fatalf("small_floor = %d, want -20", v)
		}
		if v := annInt(t, obj, "normal_floor"); v != 15 {
			t.Fatalf("normal_floor = %d, want 15", v)
		}
		if v := annInt(t, obj, "big_floor"); v != -1 {
			t.Fatalf("big_floor = %d, want -1", v)
		}
	})

	suite.RunTestCase("FloorTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("5.4"), "n2": dec("0")})
		ormtest.AssertNoError(t, err)
		_, err = DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("3.4"), "n2": dec("0")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Filter(orm.KV{"n1__floor__gt": 4}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !obj.N1.Equal(dec("5.4")) {
			t.Fatalf("n1 = %s, want 5.4", obj.N1.String())
		}
	})

	// --- SignTests (5) ---

	suite.RunTestCase("SignTests/test_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{"null_sign": orm.Sign("normal")}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(obj, "null_sign"); v != nil {
			t.Fatalf("null_sign = %v, want nil", v)
		}
	})

	suite.RunTestCase("SignTests/test_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-12.9"), "n2": dec("0.6")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{
			"n1_sign": orm.Sign("n1"),
			"n2_sign": orm.Sign("n2"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annDecimal(t, obj, "n1_sign"); !v.Equal(dec("-1")) {
			t.Fatalf("n1_sign = %s, want -1", v.String())
		}
		if v := annDecimal(t, obj, "n2_sign"); !v.Equal(dec("1")) {
			t.Fatalf("n2_sign = %s, want 1", v.String())
		}
	})

	suite.RunTestCase("SignTests/test_float", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": -27.5, "f2": 0.33})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{
			"f1_sign": orm.Sign("f1"),
			"f2_sign": orm.Sign("f2"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annFloat(t, obj, "f1_sign"); v != -1.0 {
			t.Fatalf("f1_sign = %v, want -1.0", v)
		}
		if v := annFloat(t, obj, "f2_sign"); v != 1.0 {
			t.Fatalf("f2_sign = %v, want 1.0", v)
		}
	})

	suite.RunTestCase("SignTests/test_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": -20, "normal": 0, "big": 20})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"small_sign":  orm.Sign("small"),
			"normal_sign": orm.Sign("normal"),
			"big_sign":    orm.Sign("big"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annInt(t, obj, "small_sign"); v != -1 {
			t.Fatalf("small_sign = %d, want -1", v)
		}
		if v := annInt(t, obj, "normal_sign"); v != 0 {
			t.Fatalf("normal_sign = %d, want 0", v)
		}
		if v := annInt(t, obj, "big_sign"); v != 1 {
			t.Fatalf("big_sign = %d, want 1", v)
		}
	})

	suite.RunTestCase("SignTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("5.4"), "n2": dec("0")})
		ormtest.AssertNoError(t, err)
		_, err = DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-0.1"), "n2": dec("0")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Filter(orm.KV{"n1__sign__lt": 0, "n2__sign": 0}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !obj.N1.Equal(dec("-0.1")) {
			t.Fatalf("n1 = %s, want -0.1", obj.N1.String())
		}
	})

	// --- ATan2Tests (4) ---

	suite.RunTestCase("ATan2Tests/test_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"big": 100})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"sn": orm.ATan2("small", "normal"),
			"nb": orm.ATan2("normal", "big"),
			"bn": orm.ATan2("big", "normal"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		for _, k := range []string{"sn", "nb", "bn"} {
			if v := annRaw(obj, k); v != nil {
				t.Fatalf("%s = %v, want nil", k, v)
			}
		}
	})

	suite.RunTestCase("ATan2Tests/test_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-9.9"), "n2": dec("4.6")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{"n_atan2": orm.ATan2("n1", "n2")}).First(ctx)
		ormtest.AssertNoError(t, err)
		n1f, _ := obj.N1.Float64()
		n2f, _ := obj.N2.V.Float64()
		assertAlmostEqualDecimal(t, annDecimal(t, obj, "n_atan2"), math.Atan2(n1f, n2f), 6)
	})

	suite.RunTestCase("ATan2Tests/test_float", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": -25.0, "f2": 0.33})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{"f_atan2": orm.ATan2("f1", "f2")}).First(ctx)
		ormtest.AssertNoError(t, err)
		assertAlmostEqualFloat(t, annFloat(t, obj, "f_atan2"), math.Atan2(obj.F1.V, obj.F2.V), 6)
	})

	suite.RunTestCase("ATan2Tests/test_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": 0, "normal": 1, "big": 10})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"sn": orm.ATan2("small", "normal"),
			"nb": orm.ATan2("normal", "big"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		assertAlmostEqualFloat(t, annFloat(t, obj, "sn"), math.Atan2(float64(obj.Small.V), float64(obj.Normal.V)), 6)
		assertAlmostEqualFloat(t, annFloat(t, obj, "nb"), math.Atan2(float64(obj.Normal.V), float64(obj.Big.V)), 6)
	})

	// --- LogTests (4) ---

	suite.RunTestCase("LogTests/test_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"big": 100})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"sn": orm.Log("small", "normal"),
			"nb": orm.Log("normal", "big"),
			"bn": orm.Log("big", "normal"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		for _, k := range []string{"sn", "nb", "bn"} {
			if v := annRaw(obj, k); v != nil {
				t.Fatalf("%s = %v, want nil", k, v)
			}
		}
	})

	suite.RunTestCase("LogTests/test_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("12.9"), "n2": dec("3.6")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{"n_log": orm.Log("n1", "n2")}).First(ctx)
		ormtest.AssertNoError(t, err)
		n1f, _ := obj.N1.Float64()
		n2f, _ := obj.N2.V.Float64()
		assertAlmostEqualDecimal(t, annDecimal(t, obj, "n_log"), math.Log(n2f)/math.Log(n1f), 6)
	})

	suite.RunTestCase("LogTests/test_float", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": 2.0, "f2": 4.0})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{"f_log": orm.Log("f1", "f2")}).First(ctx)
		ormtest.AssertNoError(t, err)
		assertAlmostEqualFloat(t, annFloat(t, obj, "f_log"), math.Log(obj.F2.V)/math.Log(obj.F1.V), 6)
	})

	suite.RunTestCase("LogTests/test_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": 4, "normal": 8, "big": 2})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"sb": orm.Log("small", "big"),
			"nb": orm.Log("normal", "big"),
			"bb": orm.Log("big", "big"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		assertAlmostEqualFloat(t, annFloat(t, obj, "sb"), math.Log(float64(obj.Big.V))/math.Log(float64(obj.Small.V)), 6)
		assertAlmostEqualFloat(t, annFloat(t, obj, "nb"), math.Log(float64(obj.Big.V))/math.Log(float64(obj.Normal.V)), 6)
		assertAlmostEqualFloat(t, annFloat(t, obj, "bb"), math.Log(float64(obj.Big.V))/math.Log(float64(obj.Big.V)), 6)
	})

	// --- ModTests (4) ---

	suite.RunTestCase("ModTests/test_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"big": 100})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"sn": orm.Mod("small", "normal"),
			"nb": orm.Mod("normal", "big"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		for _, k := range []string{"sn", "nb"} {
			if v := annRaw(obj, k); v != nil {
				t.Fatalf("%s = %v, want nil", k, v)
			}
		}
	})

	suite.RunTestCase("ModTests/test_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-9.9"), "n2": dec("4.6")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{"n_mod": orm.Mod("n1", "n2")}).First(ctx)
		ormtest.AssertNoError(t, err)
		n1f, _ := obj.N1.Float64()
		n2f, _ := obj.N2.V.Float64()
		assertAlmostEqualDecimal(t, annDecimal(t, obj, "n_mod"), math.Mod(n1f, n2f), 6)
	})

	suite.RunTestCase("ModTests/test_float", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": -25.0, "f2": 0.33})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{"f_mod": orm.Mod("f1", "f2")}).First(ctx)
		ormtest.AssertNoError(t, err)
		assertAlmostEqualFloat(t, annFloat(t, obj, "f_mod"), math.Mod(obj.F1.V, obj.F2.V), 6)
	})

	suite.RunTestCase("ModTests/test_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": 20, "normal": 15, "big": 1})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"small_mod":  orm.Mod("small", "normal"),
			"normal_mod": orm.Mod("normal", "big"),
			"big_mod":    orm.Mod("big", "small"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annFloat(t, obj, "small_mod"); v != math.Mod(20, 15) {
			t.Fatalf("small_mod = %v, want 5", v)
		}
		if v := annFloat(t, obj, "normal_mod"); v != math.Mod(15, 1) {
			t.Fatalf("normal_mod = %v, want 0", v)
		}
		if v := annFloat(t, obj, "big_mod"); v != math.Mod(1, 20) {
			t.Fatalf("big_mod = %v, want 1", v)
		}
	})

	// --- PowerTests (4) ---

	suite.RunTestCase("PowerTests/test_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"big": 100})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"sn": orm.Power("small", "normal"),
			"nb": orm.Power("normal", "big"),
			"bn": orm.Power("big", "normal"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		for _, k := range []string{"sn", "nb", "bn"} {
			if v := annRaw(obj, k); v != nil {
				t.Fatalf("%s = %v, want nil", k, v)
			}
		}
	})

	suite.RunTestCase("PowerTests/test_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("1.0"), "n2": dec("-0.6")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{"n_power": orm.Power("n1", "n2")}).First(ctx)
		ormtest.AssertNoError(t, err)
		n1f, _ := obj.N1.Float64()
		n2f, _ := obj.N2.V.Float64()
		assertAlmostEqualDecimal(t, annDecimal(t, obj, "n_power"), math.Pow(n1f, n2f), 6)
	})

	suite.RunTestCase("PowerTests/test_float", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": 2.3, "f2": 1.1})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{"f_power": orm.Power("f1", "f2")}).First(ctx)
		ormtest.AssertNoError(t, err)
		assertAlmostEqualFloat(t, annFloat(t, obj, "f_power"), math.Pow(obj.F1.V, obj.F2.V), 6)
	})

	suite.RunTestCase("PowerTests/test_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": -1, "normal": 20, "big": 3})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"small_power":  orm.Power("small", "normal"),
			"normal_power": orm.Power("normal", "big"),
			"big_power":    orm.Power("big", "small"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		assertAlmostEqualFloat(t, annFloat(t, obj, "small_power"), math.Pow(-1, 20), 6)
		assertAlmostEqualFloat(t, annFloat(t, obj, "normal_power"), math.Pow(20, 3), 6)
		assertAlmostEqualFloat(t, annFloat(t, obj, "big_power"), math.Pow(3, -1), 6)
	})

	// --- PiTests (1) & RandomTests (1) ---

	suite.RunTestCase("PiTests/test", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": 2.5, "f2": 15.9})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{"pi": orm.Pi()}).First(ctx)
		ormtest.AssertNoError(t, err)
		assertAlmostEqualFloat(t, annFloat(t, obj, "pi"), math.Pi, 5)
	})

	suite.RunTestCase("RandomTests/test", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{"random": orm.Random()}).First(ctx)
		ormtest.AssertNoError(t, err)
		r := annFloat(t, obj, "random")
		if r < 0 || r >= 1 {
			t.Fatalf("random = %v, want [0, 1)", r)
		}
	})

	// --- RoundTests (14) ---

	suite.RunTestCase("RoundTests/test_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{"null_round": orm.Round("normal")}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(obj, "null_round"); v != nil {
			t.Fatalf("null_round = %v, want nil", v)
		}
	})

	suite.RunTestCase("RoundTests/test_null_with_precision", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{"null_round": orm.Round("normal", 5)}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(obj, "null_round"); v != nil {
			t.Fatalf("null_round = %v, want nil", v)
		}
	})

	suite.RunTestCase("RoundTests/test_null_with_negative_precision", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() == "sqlite" {
			t.Skip("SQLite does not support negative precision.")
		}
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{"null_round": orm.Round("normal", -1)}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annRaw(obj, "null_round"); v != nil {
			t.Fatalf("null_round = %v, want nil", v)
		}
	})

	suite.RunTestCase("RoundTests/test_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-12.9"), "n2": dec("0.6")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{
			"n1_round": orm.Round("n1"),
			"n2_round": orm.Round("n2"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		n1f, _ := obj.N1.Float64()
		n2f, _ := obj.N2.V.Float64()
		assertAlmostEqualDecimal(t, annDecimal(t, obj, "n1_round"), n1f, 0)
		assertAlmostEqualDecimal(t, annDecimal(t, obj, "n2_round"), n2f, 0)
	})

	suite.RunTestCase("RoundTests/test_decimal_with_precision", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-5.75"), "n2": orm.Pi()})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{
			"n1_round": orm.Round("n1", 1),
			"n2_round": orm.Round("n2", 5),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		n1f, _ := obj.N1.Float64()
		n2f, _ := obj.N2.V.Float64()
		assertAlmostEqualDecimal(t, annDecimal(t, obj, "n1_round"), n1f, 1)
		assertAlmostEqualDecimal(t, annDecimal(t, obj, "n2_round"), n2f, 5)
	})

	suite.RunTestCase("RoundTests/test_decimal_with_negative_precision", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() == "sqlite" {
			t.Skip("SQLite does not support negative precision.")
		}
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("365.25")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Annotate(map[string]orm.Expression{"n1_round": orm.Round("n1", -1)}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annDecimal(t, obj, "n1_round"); !v.Equal(dec("370")) {
			t.Fatalf("n1_round = %s, want 370", v.String())
		}
	})

	suite.RunTestCase("RoundTests/test_float", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": -27.55, "f2": 0.55})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{
			"f1_round": orm.Round("f1"),
			"f2_round": orm.Round("f2"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		assertAlmostEqualFloat(t, annFloat(t, obj, "f1_round"), obj.F1.V, 0)
		assertAlmostEqualFloat(t, annFloat(t, obj, "f2_round"), obj.F2.V, 0)
	})

	suite.RunTestCase("RoundTests/test_float_with_precision", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": -5.75, "f2": orm.Pi()})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{
			"f1_round": orm.Round("f1", 1),
			"f2_round": orm.Round("f2", 5),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		assertAlmostEqualFloat(t, annFloat(t, obj, "f1_round"), obj.F1.V, 1)
		assertAlmostEqualFloat(t, annFloat(t, obj, "f2_round"), obj.F2.V, 5)
	})

	suite.RunTestCase("RoundTests/test_float_with_negative_precision", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() == "sqlite" {
			t.Skip("SQLite does not support negative precision.")
		}
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": 365.25})
		ormtest.AssertNoError(t, err)
		obj, err := FloatModelObjects(db).Annotate(map[string]orm.Expression{"f1_round": orm.Round("f1", -1)}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annFloat(t, obj, "f1_round"); v != 370 {
			t.Fatalf("f1_round = %v, want 370", v)
		}
	})

	suite.RunTestCase("RoundTests/test_integer", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": -20, "normal": 15, "big": -1})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"small_round":  orm.Round("small"),
			"normal_round": orm.Round("normal"),
			"big_round":    orm.Round("big"),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annInt(t, obj, "small_round"); v != -20 {
			t.Fatalf("small_round = %d, want -20", v)
		}
		if v := annInt(t, obj, "normal_round"); v != 15 {
			t.Fatalf("normal_round = %d, want 15", v)
		}
		if v := annInt(t, obj, "big_round"); v != -1 {
			t.Fatalf("big_round = %d, want -1", v)
		}
	})

	suite.RunTestCase("RoundTests/test_integer_with_precision", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"small": -5, "normal": 3, "big": -100})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{
			"small_round":  orm.Round("small", 1),
			"normal_round": orm.Round("normal", 5),
			"big_round":    orm.Round("big", 2),
		}).First(ctx)
		ormtest.AssertNoError(t, err)
		if v := annInt(t, obj, "small_round"); v != -5 {
			t.Fatalf("small_round = %d, want -5", v)
		}
		if v := annInt(t, obj, "normal_round"); v != 3 {
			t.Fatalf("normal_round = %d, want 3", v)
		}
		if v := annInt(t, obj, "big_round"); v != -100 {
			t.Fatalf("big_round = %d, want -100", v)
		}
	})

	suite.RunTestCase("RoundTests/test_integer_with_negative_precision", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() == "sqlite" {
			t.Skip("SQLite does not support negative precision.")
		}
		_, err := IntegerModelObjects(db).Create(ctx, orm.KV{"normal": 365})
		ormtest.AssertNoError(t, err)
		obj, err := IntegerModelObjects(db).Annotate(map[string]orm.Expression{"normal_round": orm.Round("normal", -1)}).First(ctx)
		ormtest.AssertNoError(t, err)
		expected := int64(370)
		if roundsToEven(db.Backend()) {
			expected = 360
		}
		if v := annInt(t, obj, "normal_round"); v != expected {
			t.Fatalf("normal_round = %d, want %d", v, expected)
		}
	})

	suite.RunTestCase("RoundTests/test_transform", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("2.0"), "n2": dec("0")})
		ormtest.AssertNoError(t, err)
		_, err = DecimalModelObjects(db).Create(ctx, orm.KV{"n1": dec("-1.0"), "n2": dec("0")})
		ormtest.AssertNoError(t, err)
		obj, err := DecimalModelObjects(db).Filter(orm.KV{"n1__round__gt": 0}).Get(ctx)
		ormtest.AssertNoError(t, err)
		if !obj.N1.Equal(dec("2.0")) {
			t.Fatalf("n1 = %s, want 2.0", obj.N1.String())
		}
	})

	suite.RunTestCase("RoundTests/test_unsupported_negative_precision", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() != "sqlite" {
			t.Skip("SQLite doesn't support negative precision.")
		}
		_, err := FloatModelObjects(db).Create(ctx, orm.KV{"f1": 123.45})
		ormtest.AssertNoError(t, err)
		_, err = FloatModelObjects(db).Annotate(map[string]orm.Expression{"value": orm.Round("f1", -1)}).First(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		assertErrorContains(t, err, "SQLite does not support negative precision.")
	})
}
