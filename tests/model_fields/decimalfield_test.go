package model_fields

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type spyOpsBackend struct {
	backend.Backend
	ops backend.Operations
}

func (s spyOpsBackend) Operations() backend.Operations { return s.ops }

type spyAdaptOps struct {
	backend.Operations
	called     bool
	gotVal     types.Decimal
	gotDigits  int
	gotPlaces  int
}

func (s *spyAdaptOps) AdaptDecimalValue(v types.Decimal, maxDigits, decimalPlaces int) (any, error) {
	s.called = true
	s.gotVal = v
	s.gotDigits = maxDigits
	s.gotPlaces = decimalPlaces
	return s.Operations.AdaptDecimalValue(v, maxDigits, decimalPlaces)
}

func TestModelFieldsDecimal(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	t.Run("DecimalFieldTests/test_to_python", func(t *testing.T) {
		f := orm.NewDecimalField("d", 4, 2)
		v1, err := orm.CleanField(f, 3, nil)
		ormtest.AssertNoError(t, err)
		if v1.(types.Decimal).String() != "3" {
			t.Fatalf("got %s, want 3", v1.(types.Decimal).String())
		}
		v2, err := orm.CleanField(f, "3.14", nil)
		ormtest.AssertNoError(t, err)
		if v2.(types.Decimal).String() != "3.14" {
			t.Fatalf("got %s, want 3.14", v2.(types.Decimal).String())
		}
		// max_digits=4 float rounding / quantization in decimalToPython
		f4 := orm.NewDecimalField("d", 4, 3)
		v3, err := orm.CleanField(f4, 3.1415926535897, nil)
		ormtest.AssertNoError(t, err)
		if v3.(types.Decimal).String() != "3.142" {
			t.Fatalf("got %s, want 3.142", v3.(types.Decimal).String())
		}
		v4, err := orm.CleanField(f4, 2.0625, nil)
		ormtest.AssertNoError(t, err)
		if v4.(types.Decimal).String() != "2.062" {
			t.Fatalf("got %s, want 2.062", v4.(types.Decimal).String())
		}
		v5, err := orm.CleanField(f4, 2.1875, nil)
		ormtest.AssertNoError(t, err)
		if v5.(types.Decimal).String() != "2.188" {
			t.Fatalf("got %s, want 2.188", v5.(types.Decimal).String())
		}
	})

	t.Run("DecimalFieldTests/test_invalid_value", func(t *testing.T) {
		field := orm.NewDecimalField("d", 4, 2)
		invalidVals := []any{
			[]int{},
			map[string]any{},
			struct{}{},
			complex(0, 0),
			"non-numeric string",
			[]byte("non-numeric byte-string"),
		}
		for _, val := range invalidVals {
			_, err := orm.CleanField(field, val, nil)
			if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "value must be a decimal number.") {
				t.Fatalf("CleanField(%#v) err = %v", val, err)
			}
		}
	})

	t.Run("DecimalFieldTests/test_default", func(t *testing.T) {
		def, _ := types.ParseDecimal("0.00")
		f := orm.NewDecimalField("d", 4, 2, orm.WithDefault(def))
		if !f.HasDefault() {
			t.Fatal("expected HasDefault")
		}
		got := f.GetDefault().(types.Decimal)
		if types.FormatDecimal(got, -got.Exponent()) != "0.00" {
			t.Fatalf("got %q, want 0.00", types.FormatDecimal(got, -got.Exponent()))
		}
	})

	t.Run("DecimalFieldTests/test_get_prep_value", func(t *testing.T) {
		f := orm.NewDecimalField("d", 5, 1)
		pNil, err := f.GetPrepValue(nil)
		ormtest.AssertNoError(t, err)
		if pNil != nil {
			t.Fatalf("got %#v, want nil", pNil)
		}
		p24, err := f.GetPrepValue("2.4")
		ormtest.AssertNoError(t, err)
		if p24.(types.Decimal).String() != "2.4" {
			t.Fatalf("got %v, want 2.4", p24)
		}
	})

	tc.RunCtx("DecimalFieldTests/test_get_db_prep_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		f := orm.NewDecimalField("d", 5, 1)
		spy := &spyAdaptOps{Operations: db.Backend().Operations()}
		bSpy := spyOpsBackend{Backend: db.Backend(), ops: spy}
		_, err := f.GetDBPrepValue("2.4", bSpy, false)
		ormtest.AssertNoError(t, err)
		if !spy.called || spy.gotVal.String() != "2.4" || spy.gotDigits != 5 || spy.gotPlaces != 1 {
			t.Fatalf("AdaptDecimalValue spy got called=%v val=%s digits=%d places=%d", spy.called, spy.gotVal.String(), spy.gotDigits, spy.gotPlaces)
		}
	})

	tc.RunCtx("DecimalFieldTests/test_filter_with_strings", func(t *testing.T, ctx context.Context, db *conn.DB) {
		d, _ := types.ParseDecimal("12.34")
		foo, err := FooObjects(db).Create(ctx, map[string]any{"a": "abc", "d": d})
		ormtest.AssertNoError(t, err)
		rows, err := FooObjects(db).Filter(orm.KV{"d": "12.34"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].ID != foo.ID {
			t.Fatalf("got %+v", rows)
		}
	})

	tc.RunCtx("DecimalFieldTests/test_save_without_float_conversion", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bd := NewBigD()
		ormtest.AssertNoError(t, bd.SetFieldValue("d", "12.9"))
		ormtest.AssertNoError(t, bd.Save(ctx, db))
		got, err := BigDObjects(db).Get(ctx, orm.KV{"pk": bd.ID})
		ormtest.AssertNoError(t, err)
		want, _ := types.ParseDecimal("12.9")
		if !got.D.Equal(want) {
			t.Fatalf("got %s, want %s", got.D.String(), want.String())
		}
	})

	tc.RunCtx("DecimalFieldTests/test_save_nan_invalid", func(t *testing.T, ctx context.Context, db *conn.DB) {
		for _, v := range []any{math.NaN(), "nan"} {
			_, err := BigDObjects(db).Create(ctx, map[string]any{"d": v})
			if err == nil {
				t.Fatalf("expected error for %#v", v)
			}
			_, err = orm.CleanField(lookupField(BigDMeta, "d"), v, nil)
			if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "“nan” value must be a decimal number.") {
				t.Fatalf("CleanField(%#v) err = %v", v, err)
			}
		}
	})

	tc.RunCtx("DecimalFieldTests/test_save_inf_invalid", func(t *testing.T, ctx context.Context, db *conn.DB) {
		for _, v := range []any{math.Inf(1), "inf"} {
			_, err := BigDObjects(db).Create(ctx, map[string]any{"d": v})
			if err == nil {
				t.Fatalf("expected error for %#v", v)
			}
			_, err = orm.CleanField(lookupField(BigDMeta, "d"), v, nil)
			if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "“inf” value must be a decimal number.") {
				t.Fatalf("CleanField(%#v) err = %v", v, err)
			}
		}
		for _, v := range []any{math.Inf(-1), "-inf"} {
			_, err := BigDObjects(db).Create(ctx, map[string]any{"d": v})
			if err == nil {
				t.Fatalf("expected error for %#v", v)
			}
			_, err = orm.CleanField(lookupField(BigDMeta, "d"), v, nil)
			if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "“-inf” value must be a decimal number.") {
				t.Fatalf("CleanField(%#v) err = %v", v, err)
			}
		}
	})

	tc.RunCtx("DecimalFieldTests/test_fetch_from_db_without_float_rounding", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Backend().Vendor() == "sqlite" {
			t.Skip("SQLite stores values rounded to 15 significant digits.")
		}
		d, err := types.ParseDecimal(".100000000000000000000000000005")
		ormtest.AssertNoError(t, err)
		bd, err := BigDObjects(db).Create(ctx, map[string]any{"d": d})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bd.RefreshFromDB(ctx, db))
		if !bd.D.Equal(d) {
			t.Fatalf("got %s, want %s", bd.D.String(), d.String())
		}
	})

	tc.RunCtx("DecimalFieldTests/test_lookup_really_big_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rows, err := FooObjects(db).Filter(orm.KV{"d__gte": int64(100000000000)}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 0 {
			t.Fatalf("got %+v, want empty", rows)
		}
	})

	tc.RunCtx("DecimalFieldTests/test_lookup_decimal_larger_than_max_digits", func(t *testing.T, ctx context.Context, db *conn.DB) {
		d, _ := types.ParseDecimal("123456")
		rows, err := FooObjects(db).Filter(orm.KV{"d__lte": d}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 0 {
			t.Fatalf("got %+v, want empty", rows)
		}
	})

	t.Run("DecimalFieldTests/test_max_digits_validation", func(t *testing.T) {
		f := orm.NewDecimalField("d", 2, -1)
		_, err := orm.CleanField(f, 100, nil)
		if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "Ensure that there are no more than 2 digits in total.") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("DecimalFieldTests/test_max_decimal_places_validation", func(t *testing.T) {
		f := orm.NewDecimalField("d", 0, 1)
		d, _ := types.ParseDecimal("0.99")
		_, err := orm.CleanField(f, d, nil)
		if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "Ensure that there are no more than 1 decimal place.") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("DecimalFieldTests/test_max_whole_digits_validation", func(t *testing.T) {
		f := orm.NewDecimalField("d", 3, 1)
		d, _ := types.ParseDecimal("999")
		_, err := orm.CleanField(f, d, nil)
		if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), "Ensure that there are no more than 2 digits before the decimal point.") {
			t.Fatalf("got %v", err)
		}
	})

	tc.RunCtx("DecimalFieldTests/test_roundtrip_with_trailing_zeros", func(t *testing.T, ctx context.Context, db *conn.DB) {
		d, _ := types.ParseDecimal("8.320")
		obj, err := FooObjects(db).Create(ctx, map[string]any{"a": "bar", "d": d})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, obj.RefreshFromDB(ctx, db))
		gotStr := types.FormatDecimal(obj.D, -obj.D.Exponent())
		if gotStr != "8.320" {
			t.Fatalf("got %q, want \"8.320\"", gotStr)
		}
	})
}
