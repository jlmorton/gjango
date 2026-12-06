package model_fields

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type integerFieldCase struct {
	className        string
	meta             *orm.ModelMeta
	docMin           int64
	docMax           int64
	relDBTypeField   func(matchType bool) orm.Field
	newFieldWithVal  func(opts ...orm.FieldOption) orm.Field
}

func TestModelFieldsIntegerAndAuto(t *testing.T) {
	suite := newModelFieldsSuite(t)
	tc := suite.TestCase(t)

	cases := []integerFieldCase{
		{
			className:       "IntegerFieldTests",
			meta:            IntegerModelMeta,
			docMin:          -2147483648,
			docMax:          2147483647,
			relDBTypeField:  func(bool) orm.Field { return orm.NewIntegerField("") },
			newFieldWithVal: func(opts ...orm.FieldOption) orm.Field { return orm.NewIntegerField("value", opts...) },
		},
		{
			className:       "SmallIntegerFieldTests",
			meta:            SmallIntegerModelMeta,
			docMin:          -32768,
			docMax:          32767,
			relDBTypeField:  func(bool) orm.Field { return orm.NewSmallIntegerField("") },
			newFieldWithVal: func(opts ...orm.FieldOption) orm.Field { return orm.NewSmallIntegerField("value", opts...) },
		},
		{
			className:       "BigIntegerFieldTests",
			meta:            BigIntegerModelMeta,
			docMin:          math.MinInt64,
			docMax:          math.MaxInt64,
			relDBTypeField:  func(bool) orm.Field { return orm.NewBigIntegerField("") },
			newFieldWithVal: func(opts ...orm.FieldOption) orm.Field { return orm.NewBigIntegerField("value", opts...) },
		},
		{
			className: "PositiveSmallIntegerFieldTests",
			meta:      PositiveSmallIntegerModelMeta,
			docMin:    0,
			docMax:    32767,
			relDBTypeField: func(match bool) orm.Field {
				if match {
					return orm.NewPositiveSmallIntegerField("")
				}
				return orm.NewSmallIntegerField("")
			},
			newFieldWithVal: func(opts ...orm.FieldOption) orm.Field { return orm.NewPositiveSmallIntegerField("value", opts...) },
		},
		{
			className: "PositiveIntegerFieldTests",
			meta:      PositiveIntegerModelMeta,
			docMin:    0,
			docMax:    2147483647,
			relDBTypeField: func(match bool) orm.Field {
				if match {
					return orm.NewPositiveIntegerField("")
				}
				return orm.NewIntegerField("")
			},
			newFieldWithVal: func(opts ...orm.FieldOption) orm.Field { return orm.NewPositiveIntegerField("value", opts...) },
		},
		{
			className: "PositiveBigIntegerFieldTests",
			meta:      PositiveBigIntegerModelMeta,
			docMin:    0,
			docMax:    math.MaxInt64,
			relDBTypeField: func(match bool) orm.Field {
				if match {
					return orm.NewPositiveBigIntegerField("")
				}
				return orm.NewBigIntegerField("")
			},
			newFieldWithVal: func(opts ...orm.FieldOption) orm.Field { return orm.NewPositiveBigIntegerField("value", opts...) },
		},
		{
			className:       "AutoFieldTests",
			meta:            AutoModelMeta,
			docMin:          -2147483648,
			docMax:          2147483647,
			relDBTypeField:  func(bool) orm.Field { return orm.NewIntegerField("") },
			newFieldWithVal: func(opts ...orm.FieldOption) orm.Field { return orm.NewAutoField("value", opts...) },
		},
		{
			className:       "BigAutoFieldTests",
			meta:            BigAutoModelMeta,
			docMin:          math.MinInt64,
			docMax:          math.MaxInt64,
			relDBTypeField:  func(bool) orm.Field { return orm.NewBigIntegerField("") },
			newFieldWithVal: func(opts ...orm.FieldOption) orm.Field { return orm.NewBigAutoField("value", opts...) },
		},
		{
			className:       "SmallAutoFieldTests",
			meta:            SmallAutoModelMeta,
			docMin:          -32768,
			docMax:          32767,
			relDBTypeField:  func(bool) orm.Field { return orm.NewSmallIntegerField("") },
			newFieldWithVal: func(opts ...orm.FieldOption) orm.Field { return orm.NewSmallAutoField("value", opts...) },
		},
	}

	for _, c := range cases {
		c := c
		mgr := func(db *conn.DB) *orm.Manager[orm.Model] {
			return orm.NewManager[orm.Model](db, c.meta)
		}
		field := lookupField(c.meta, "value")
		backendRange := func(db *conn.DB) (*int64, *int64) {
			return orm.IntegerFieldRange(db.Backend(), field.InternalType())
		}

		tc.RunCtx(c.className+"/test_documented_range", func(t *testing.T, ctx context.Context, db *conn.DB) {
			instMin := c.meta.New()
			ormtest.AssertNoError(t, instMin.SetFieldValue("value", c.docMin))
			ormtest.AssertNoError(t, orm.FullClean(ctx, db, instMin))
			ormtest.AssertNoError(t, orm.Save(ctx, db, instMin))
			rows, err := mgr(db).Filter(orm.KV{"value__lte": c.docMin}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(rows) != 1 {
				t.Fatalf("expected 1 row for value__lte=%d, got %d", c.docMin, len(rows))
			}
			v, _ := rows[0].GetFieldValue("value")
			if v != c.docMin {
				t.Fatalf("got %v, want %d", v, c.docMin)
			}

			instMax := c.meta.New()
			ormtest.AssertNoError(t, instMax.SetFieldValue("value", c.docMax))
			ormtest.AssertNoError(t, orm.FullClean(ctx, db, instMax))
			ormtest.AssertNoError(t, orm.Save(ctx, db, instMax))
			rows, err = mgr(db).Filter(orm.KV{"value__gte": c.docMax}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			if len(rows) != 1 {
				t.Fatalf("expected 1 row for value__gte=%d, got %d", c.docMax, len(rows))
			}
			v, _ = rows[0].GetFieldValue("value")
			if v != c.docMax {
				t.Fatalf("got %v, want %d", v, c.docMax)
			}
		})

		tc.RunCtx(c.className+"/test_backend_range_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
			minP, maxP := backendRange(db)
			if minP != nil {
				inst := c.meta.New()
				ormtest.AssertNoError(t, inst.SetFieldValue("value", *minP))
				ormtest.AssertNoError(t, orm.FullClean(ctx, db, inst))
				ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
				rows, err := mgr(db).Filter(orm.KV{"value__lte": *minP}).Fetch(ctx)
				ormtest.AssertNoError(t, err)
				if len(rows) != 1 {
					t.Fatalf("expected 1 row, got %d", len(rows))
				}
				v, _ := rows[0].GetFieldValue("value")
				if v != *minP {
					t.Fatalf("got %v, want %d", v, *minP)
				}
			}
			if maxP != nil {
				inst := c.meta.New()
				ormtest.AssertNoError(t, inst.SetFieldValue("value", *maxP))
				ormtest.AssertNoError(t, orm.FullClean(ctx, db, inst))
				ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
				rows, err := mgr(db).Filter(orm.KV{"value__gte": *maxP}).Fetch(ctx)
				ormtest.AssertNoError(t, err)
				if len(rows) != 1 {
					t.Fatalf("expected 1 row, got %d", len(rows))
				}
				v, _ := rows[0].GetFieldValue("value")
				if v != *maxP {
					t.Fatalf("got %v, want %d", v, *maxP)
				}
			}
		})

		tc.RunCtx(c.className+"/test_backend_range_validation", func(t *testing.T, ctx context.Context, db *conn.DB) {
			minP, maxP := backendRange(db)
			if minP != nil {
				underflow := new(big.Int).Sub(big.NewInt(*minP), big.NewInt(1))
				err := orm.RunFieldValidators(field, underflow, db.Backend())
				wantMsg := fmt.Sprintf("Ensure this value is greater than or equal to %d.", *minP)
				if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), wantMsg) {
					t.Fatalf("underflow validator error = %v, want %q", err, wantMsg)
				}
				inst := c.meta.New()
				ormtest.AssertNoError(t, inst.SetFieldValue("value", *minP))
				ormtest.AssertNoError(t, orm.FullClean(ctx, db, inst))
			}
			if maxP != nil {
				overflow := new(big.Int).Add(big.NewInt(*maxP), big.NewInt(1))
				err := orm.RunFieldValidators(field, overflow, db.Backend())
				wantMsg := fmt.Sprintf("Ensure this value is less than or equal to %d.", *maxP)
				if err == nil || !errors.Is(err, dberr.ErrValidation) || !strings.Contains(err.Error(), wantMsg) {
					t.Fatalf("overflow validator error = %v, want %q", err, wantMsg)
				}
				inst := c.meta.New()
				ormtest.AssertNoError(t, inst.SetFieldValue("value", *maxP))
				ormtest.AssertNoError(t, orm.FullClean(ctx, db, inst))
			}
		})

		tc.RunCtx(c.className+"/test_backend_range_min_value_lookups", func(t *testing.T, ctx context.Context, db *conn.DB) {
			minP, _ := backendRange(db)
			if minP == nil {
				t.Skip("Backend doesn't define an integer min value.")
			}
			underflow := new(big.Int).Sub(big.NewInt(*minP), big.NewInt(1))
			_, err := mgr(db).Create(ctx, map[string]any{"value": *minP})
			ormtest.AssertNoError(t, err)
			obj, err := mgr(db).Get(ctx, orm.KV{"value": *minP})
			ormtest.AssertNoError(t, err)

			ormtest.AssertNumQueries(t, db, 0, func() {
				_, gerr := mgr(db).Get(ctx, orm.KV{"value": underflow})
				ormtest.AssertDoesNotExist(t, gerr)
			})
			ormtest.AssertNumQueries(t, db, 1, func() {
				got, gerr := mgr(db).Get(ctx, orm.KV{"value__gt": underflow})
				ormtest.AssertNoError(t, gerr)
				if got.PK() != obj.PK() {
					t.Fatalf("gt got PK %v, want %v", got.PK(), obj.PK())
				}
			})
			ormtest.AssertNumQueries(t, db, 1, func() {
				got, gerr := mgr(db).Get(ctx, orm.KV{"value__gte": underflow})
				ormtest.AssertNoError(t, gerr)
				if got.PK() != obj.PK() {
					t.Fatalf("gte got PK %v, want %v", got.PK(), obj.PK())
				}
			})
			ormtest.AssertNumQueries(t, db, 0, func() {
				_, gerr := mgr(db).Get(ctx, orm.KV{"value__lt": underflow})
				ormtest.AssertDoesNotExist(t, gerr)
			})
			ormtest.AssertNumQueries(t, db, 0, func() {
				_, gerr := mgr(db).Get(ctx, orm.KV{"value__lte": underflow})
				ormtest.AssertDoesNotExist(t, gerr)
			})
		})

		tc.RunCtx(c.className+"/test_backend_range_max_value_lookups", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, maxP := backendRange(db)
			if maxP == nil {
				t.Skip("Backend doesn't define an integer max value.")
			}
			overflow := new(big.Int).Add(big.NewInt(*maxP), big.NewInt(1))
			obj, err := mgr(db).Create(ctx, map[string]any{"value": *maxP})
			ormtest.AssertNoError(t, err)

			ormtest.AssertNumQueries(t, db, 0, func() {
				_, gerr := mgr(db).Get(ctx, orm.KV{"value": overflow})
				ormtest.AssertDoesNotExist(t, gerr)
			})
			ormtest.AssertNumQueries(t, db, 0, func() {
				_, gerr := mgr(db).Get(ctx, orm.KV{"value__gt": overflow})
				ormtest.AssertDoesNotExist(t, gerr)
			})
			ormtest.AssertNumQueries(t, db, 0, func() {
				_, gerr := mgr(db).Get(ctx, orm.KV{"value__gte": overflow})
				ormtest.AssertDoesNotExist(t, gerr)
			})
			ormtest.AssertNumQueries(t, db, 1, func() {
				got, gerr := mgr(db).Get(ctx, orm.KV{"value__lt": overflow})
				ormtest.AssertNoError(t, gerr)
				if got.PK() != obj.PK() {
					t.Fatalf("lt got PK %v, want %v", got.PK(), obj.PK())
				}
			})
			ormtest.AssertNumQueries(t, db, 1, func() {
				got, gerr := mgr(db).Get(ctx, orm.KV{"value__lte": overflow})
				ormtest.AssertNoError(t, gerr)
				if got.PK() != obj.PK() {
					t.Fatalf("lte got PK %v, want %v", got.PK(), obj.PK())
				}
			})
		})

		tc.RunCtx(c.className+"/test_redundant_backend_range_validators", func(t *testing.T, ctx context.Context, db *conn.DB) {
			minP, maxP := backendRange(db)
			for _, callableLimit := range []bool{true, false} {
				if minP != nil {
					minCustom := new(big.Int).Add(big.NewInt(*minP), big.NewInt(1))
					var limit any = minCustom
					if callableLimit {
						limit = func() any { return minCustom }
					}
					f := c.newFieldWithVal(orm.WithValidators(orm.NewMinValueValidator(limit)))
					testVal := new(big.Int).Sub(big.NewInt(*minP), big.NewInt(1))
					err := orm.RunFieldValidators(f, testVal, db.Backend())
					wantMsg := fmt.Sprintf("Ensure this value is greater than or equal to %s.", minCustom.String())
					if err == nil || !strings.Contains(err.Error(), wantMsg) {
						t.Fatalf("callable=%v min err = %v, want %q", callableLimit, err, wantMsg)
					}
				}
				if maxP != nil {
					maxCustom := new(big.Int).Sub(big.NewInt(*maxP), big.NewInt(1))
					var limit any = maxCustom
					if callableLimit {
						limit = func() any { return maxCustom }
					}
					f := c.newFieldWithVal(orm.WithValidators(orm.NewMaxValueValidator(limit)))
					testVal := new(big.Int).Add(big.NewInt(*maxP), big.NewInt(1))
					err := orm.RunFieldValidators(f, testVal, db.Backend())
					wantMsg := fmt.Sprintf("Ensure this value is less than or equal to %s.", maxCustom.String())
					if err == nil || !strings.Contains(err.Error(), wantMsg) {
						t.Fatalf("callable=%v max err = %v, want %q", callableLimit, err, wantMsg)
					}
				}
			}
		})

		tc.RunCtx(c.className+"/test_types", func(t *testing.T, ctx context.Context, db *conn.DB) {
			inst := c.meta.New()
			ormtest.AssertNoError(t, inst.SetFieldValue("value", 1))
			v, _ := inst.GetFieldValue("value")
			if _, ok := v.(int64); !ok {
				t.Fatalf("expected int64 before save, got %T", v)
			}
			ormtest.AssertNoError(t, orm.Save(ctx, db, inst))
			v, _ = inst.GetFieldValue("value")
			if _, ok := v.(int64); !ok {
				t.Fatalf("expected int64 after save, got %T", v)
			}
			got, err := mgr(db).Get(ctx)
			ormtest.AssertNoError(t, err)
			v, _ = got.GetFieldValue("value")
			if _, ok := v.(int64); !ok {
				t.Fatalf("expected int64 after fetch, got %T", v)
			}
		})

		tc.RunCtx(c.className+"/test_coercing", func(t *testing.T, ctx context.Context, db *conn.DB) {
			_, err := mgr(db).Create(ctx, map[string]any{"value": "10"})
			ormtest.AssertNoError(t, err)
			got, err := mgr(db).Get(ctx, orm.KV{"value": "10"})
			ormtest.AssertNoError(t, err)
			v, _ := got.GetFieldValue("value")
			if v != int64(10) {
				t.Fatalf("got %v, want 10", v)
			}
		})

		tc.RunCtx(c.className+"/test_invalid_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
			invalidVals := []any{
				[]int{},
				map[string]any{},
				struct{}{},
				complex(0, 0),
				"non-numeric string",
				[]byte("non-numeric byte-string"),
			}
			for _, val := range invalidVals {
				_, err := mgr(db).Create(ctx, map[string]any{"value": val})
				if err == nil {
					t.Fatalf("expected error for invalid value %#v", val)
				}
			}
		})

		tc.RunCtx(c.className+"/test_rel_db_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
			got := orm.RelDBType(field, db.Backend())
			want := c.relDBTypeField(db.Backend().Features().RelatedFieldsMatchType()).DBType(db.Backend())
			if got != want {
				t.Fatalf("RelDBType = %q, want %q", got, want)
			}
		})
	}

	tc.RunCtx("PositiveIntegerFieldTests/test_negative_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := PositiveIntegerModelObjects(db).Create(ctx, map[string]any{"value": 0})
		ormtest.AssertNoError(t, err)
		_, err = PositiveIntegerModelObjects(db).Filter(orm.KV{"id": p.ID}).Update(ctx, orm.KV{"value": orm.F("value").Sub(1)})
		if err == nil || !errors.Is(err, dberr.ErrIntegrity) {
			t.Fatalf("expected IntegrityError on negative update, got %v", err)
		}
	})
}

func TestModelFieldsIntegerValidation(t *testing.T) {
	suitChoices := func() []orm.Choice {
		return []orm.Choice{{Value: int64(1), Label: "A"}}
	}

	t.Run("ValidationTests/test_integerfield_cleans_valid_string", func(t *testing.T) {
		f := orm.NewIntegerField("value")
		got, err := orm.CleanField(f, "2", nil)
		ormtest.AssertNoError(t, err)
		if got != int64(2) {
			t.Fatalf("got %#v, want int64(2)", got)
		}
	})

	t.Run("ValidationTests/test_integerfield_raises_error_on_invalid_intput", func(t *testing.T) {
		f := orm.NewIntegerField("value")
		_, err := orm.CleanField(f, "a", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	t.Run("ValidationTests/test_choices_validation_supports_named_groups", func(t *testing.T) {
		f := orm.NewIntegerField("value", orm.WithChoices(
			orm.Choice{Value: int64(10), Label: "A", Group: "group"},
			orm.Choice{Value: int64(20), Label: "B", Group: "group"},
			orm.Choice{Value: int64(30), Label: "C"},
		))
		got, err := orm.CleanField(f, 10, nil)
		ormtest.AssertNoError(t, err)
		if got != int64(10) {
			t.Fatalf("got %#v, want 10", got)
		}
	})

	t.Run("ValidationTests/test_choices_validation_supports_named_groups_dicts", func(t *testing.T) {
		choices, err := orm.NormalizeChoices(map[string]any{
			"group": []orm.Choice{{Value: int64(10), Label: "A"}, {Value: int64(20), Label: "B"}},
		})
		ormtest.AssertNoError(t, err)
		choices = append(choices, orm.Choice{Value: int64(30), Label: "C"})
		f := orm.NewIntegerField("value", orm.WithChoices(choices...))
		got, err := orm.CleanField(f, 10, nil)
		ormtest.AssertNoError(t, err)
		if got != int64(10) {
			t.Fatalf("got %#v, want 10", got)
		}
	})

	t.Run("ValidationTests/test_choices_validation_supports_named_groups_nested_dicts", func(t *testing.T) {
		f := orm.NewIntegerField("value", orm.WithChoices(
			orm.Choice{Value: int64(10), Label: "A", Group: "group"},
			orm.Choice{Value: int64(20), Label: "B", Group: "group"},
			orm.Choice{Value: int64(30), Label: "C"},
		))
		got, err := orm.CleanField(f, 10, nil)
		ormtest.AssertNoError(t, err)
		if got != int64(10) {
			t.Fatalf("got %#v, want 10", got)
		}
	})

	t.Run("ValidationTests/test_nullable_integerfield_raises_error_with_blank_false", func(t *testing.T) {
		f := orm.NewIntegerField("value", orm.WithNull())
		_, err := orm.CleanField(f, nil, nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	t.Run("ValidationTests/test_nullable_integerfield_cleans_none_on_null_and_blank_true", func(t *testing.T) {
		f := orm.NewIntegerField("value", orm.WithNull(), orm.WithBlank())
		got, err := orm.CleanField(f, nil, nil)
		ormtest.AssertNoError(t, err)
		if got != nil {
			t.Fatalf("got %#v, want nil", got)
		}
	})

	t.Run("ValidationTests/test_integerfield_raises_error_on_empty_input", func(t *testing.T) {
		f := orm.NewIntegerField("value")
		_, err := orm.CleanField(f, nil, nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
		_, err = orm.CleanField(f, "", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	t.Run("ValidationTests/test_integerfield_validates_zero_against_choices", func(t *testing.T) {
		f := orm.NewIntegerField("value", orm.WithChoices(orm.Choice{Value: int64(1), Label: "1"}))
		_, err := orm.CleanField(f, "0", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	t.Run("ValidationTests/test_enum_choices_cleans_valid_string", func(t *testing.T) {
		f := orm.NewIntegerField("value", orm.WithChoicesFunc(suitChoices))
		got, err := orm.CleanField(f, "1", nil)
		ormtest.AssertNoError(t, err)
		if got != int64(1) {
			t.Fatalf("got %#v, want 1", got)
		}
	})

	t.Run("ValidationTests/test_enum_choices_invalid_input", func(t *testing.T) {
		f := orm.NewIntegerField("value", orm.WithChoicesFunc(suitChoices))
		_, err := orm.CleanField(f, "A", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
		_, err = orm.CleanField(f, "3", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})

	t.Run("ValidationTests/test_callable_choices", func(t *testing.T) {
		f := orm.NewIntegerField("value", orm.WithChoicesFunc(func() []orm.Choice {
			return []orm.Choice{
				{Value: int64(0), Label: "0"},
				{Value: int64(1), Label: "1"},
				{Value: int64(2), Label: "2"},
			}
		}))
		for i := 0; i < 3; i++ {
			got, err := orm.CleanField(f, i, nil)
			ormtest.AssertNoError(t, err)
			if got != int64(i) {
				t.Fatalf("got %#v, want %d", got, i)
			}
		}
		_, err := orm.CleanField(f, "A", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
		_, err = orm.CleanField(f, "3", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})
}

func TestModelFieldsAutoInheritance(t *testing.T) {
	t.Run("AutoFieldInheritanceTests/test_isinstance_of_autofield", func(t *testing.T) {
		for _, f := range []orm.Field{orm.NewBigAutoField(""), orm.NewSmallAutoField("")} {
			if !f.IsAutoField() {
				t.Fatalf("expected %s.IsAutoField() == true", f.InternalType())
			}
			if _, ok := f.(interface{ IsAutoField() bool }); !ok {
				t.Fatalf("%T missing IsAutoField", f)
			}
		}
	})

	t.Run("AutoFieldInheritanceTests/test_issubclass_of_autofield", func(t *testing.T) {
		type myBigAuto struct{ *orm.BigAutoField }
		type mySmallAuto struct{ *orm.SmallAutoField }
		fields := []orm.Field{
			&myBigAuto{orm.NewBigAutoField("")},
			&mySmallAuto{orm.NewSmallAutoField("")},
			orm.NewBigAutoField(""),
			orm.NewSmallAutoField(""),
		}
		for _, f := range fields {
			if !f.IsAutoField() {
				t.Fatalf("expected %T.IsAutoField() == true", f)
			}
		}
	})
}
