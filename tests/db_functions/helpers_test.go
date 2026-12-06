package db_functions

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func init() {
	transforms := []struct {
		name string
		ctor func(any) *orm.Func
	}{
		{"ltrim", func(e any) *orm.Func { return orm.LTrim(e) }},
		{"rtrim", func(e any) *orm.Func { return orm.RTrim(e) }},
		{"reverse", orm.Reverse},
		{"chr", orm.Chr},
		{"ord", orm.Ord},
		{"md5", orm.MD5},
		{"sha1", orm.SHA1},
		{"sha224", orm.SHA224},
		{"sha256", orm.SHA256},
		{"sha384", orm.SHA384},
		{"sha512", orm.SHA512},
		{"acos", orm.ACos},
		{"asin", orm.ASin},
		{"atan", orm.ATan},
		{"ceil", orm.Ceil},
		{"cos", orm.Cos},
		{"cot", orm.Cot},
		{"degrees", orm.Degrees},
		{"exp", orm.Exp},
		{"floor", orm.Floor},
		{"ln", orm.Ln},
		{"radians", orm.Radians},
		{"round", func(e any) *orm.Func { return orm.Round(e) }},
		{"sign", orm.Sign},
		{"sin", orm.Sin},
		{"sqrt", orm.Sqrt},
		{"tan", orm.Tan},
	}
	for _, tr := range transforms {
		name := tr.name
		ctor := tr.ctor
		orm.RegisterTransform(name, func(lhs orm.Expression) *orm.Transform {
			return orm.NewFuncTransform(name, lhs, false, ctor)
		})
	}
}

func newDBFunctionsSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})
	if suite.DB().Backend().Vendor() == "postgresql" {
		if _, err := suite.DB().ExecContext(context.Background(), "CREATE EXTENSION IF NOT EXISTS pgcrypto"); err != nil {
			t.Fatalf("enable pgcrypto extension: %v", err)
		}
	}
	return suite
}

func registerMetaTransform(t *testing.T, meta *orm.ModelMeta, internalTypes map[string]bool, name string, ctor orm.TransformConstructor) {
	t.Helper()
	var registered []*orm.BaseField
	for _, f := range meta.LocalFields {
		if internalTypes != nil && !internalTypes[f.InternalType()] {
			continue
		}
		if bf, ok := fieldBase(f); ok {
			bf.RegisterTransform(name, ctor)
			registered = append(registered, bf)
		}
	}
	t.Cleanup(func() {
		for _, bf := range registered {
			bf.UnregisterTransform(name)
		}
	})
}

func fieldBase(f orm.Field) (*orm.BaseField, bool) {
	switch x := f.(type) {
	case *orm.CharField:
		return &x.BaseField, true
	case *orm.TextField:
		return &x.BaseField, true
	case *orm.DecimalField:
		return &x.BaseField, true
	case *orm.IntegerField:
		return &x.BaseField, true
	case *orm.FloatField:
		return &x.BaseField, true
	default:
		return nil, false
	}
}

func dt(y int, m time.Month, d, h, min, s int, us ...int) time.Time {
	nsec := 0
	if len(us) > 0 {
		nsec = us[0] * 1000
	}
	return time.Date(y, m, d, h, min, s, nsec, time.UTC)
}

func d(y int, m time.Month, day int) types.Date {
	return types.Date{Year: y, Month: m, Day: day}
}

func tm(h, m, s int, us ...int) types.Time {
	micro := 0
	if len(us) > 0 {
		micro = us[0]
	}
	return types.NewTime(h, m, s, micro)
}

func dec(s string) types.Decimal {
	v, err := types.ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return v
}

func annRaw(m orm.Model, key string) any {
	v, ok := m.State().GetAnnotation(key)
	if !ok {
		return nil
	}
	return v
}

func annInt(t *testing.T, m orm.Model, key string) int64 {
	t.Helper()
	v := annRaw(m, key)
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	default:
		t.Fatalf("annotation %q = %T (%v), want int64", key, v, v)
		return 0
	}
}

func annFloat(t *testing.T, m orm.Model, key string) float64 {
	t.Helper()
	v := annRaw(m, key)
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	default:
		t.Fatalf("annotation %q = %T (%v), want float64", key, v, v)
		return 0
	}
}

func annDecimal(t *testing.T, m orm.Model, key string) types.Decimal {
	t.Helper()
	v := annRaw(m, key)
	x, ok := v.(types.Decimal)
	if !ok {
		t.Fatalf("annotation %q = %T (%v), want types.Decimal", key, v, v)
	}
	return x
}

func annStr(t *testing.T, m orm.Model, key string) string {
	t.Helper()
	v := annRaw(m, key)
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		t.Fatalf("annotation %q = %T (%v), want string", key, v, v)
		return ""
	}
}

func annTime(t *testing.T, m orm.Model, key string) time.Time {
	t.Helper()
	v := annRaw(m, key)
	x, ok := v.(time.Time)
	if !ok {
		t.Fatalf("annotation %q = %T (%v), want time.Time", key, v, v)
	}
	return x
}

func annDate(t *testing.T, m orm.Model, key string) types.Date {
	t.Helper()
	v := annRaw(m, key)
	x, ok := v.(types.Date)
	if !ok {
		t.Fatalf("annotation %q = %T (%v), want types.Date", key, v, v)
	}
	return x
}

func annClockTime(t *testing.T, m orm.Model, key string) types.Time {
	t.Helper()
	v := annRaw(m, key)
	x, ok := v.(types.Time)
	if !ok {
		t.Fatalf("annotation %q = %T (%v), want types.Time", key, v, v)
	}
	return x
}

func assertAlmostEqualFloat(t *testing.T, got, want float64, places int) {
	t.Helper()
	tol := 0.5 * math.Pow10(-places)
	if math.IsNaN(got) || math.Abs(got-want) > tol {
		t.Fatalf("got %v, want %v (places=%d)", got, want, places)
	}
}

func assertAlmostEqualDecimal(t *testing.T, got types.Decimal, want float64, places int) {
	t.Helper()
	gf, _ := got.Float64()
	tol := 0.5 * math.Pow10(-places)
	if math.Abs(gf-want) > tol {
		t.Fatalf("got %s (%v), want %v (places=%d)", got.String(), gf, want, places)
	}
}

func assertErrorContains(t *testing.T, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error containing %q, got %q", substr, err.Error())
	}
}

func timeCastPrecision(b backend.Backend) int {
	if b != nil && b.Vendor() == "sqlite" {
		return 3
	}
	return 6
}

func roundsToEven(b backend.Backend) bool {
	return b != nil && b.Vendor() == "sqlite"
}

func supportsCastWithPrecision(b backend.Backend) bool {
	return b != nil && b.Vendor() != "sqlite"
}
