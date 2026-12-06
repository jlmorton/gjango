package expressions_case

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

type pair[A, B any] struct {
	A A
	B B
}

type triple[A, B, C any] struct {
	A A
	B B
	C C
}

type quad[A, B, C, D any] struct {
	A A
	B B
	C C
	D D
}

func annInt(m orm.Model, key string) any {
	v, ok := m.State().GetAnnotation(key)
	if !ok || v == nil {
		return nil
	}
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	default:
		return v
	}
}

func annStr(m orm.Model, key string) string {
	v, ok := m.State().GetAnnotation(key)
	if !ok || v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func mapInt(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	default:
		return v
	}
}

func mapStr(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	return fmt.Sprint(v)
}

func mustDec(s string) types.Decimal {
	d, err := types.ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return d
}

func mustUUID(s string) types.UUID {
	u, err := types.ParseUUID(s)
	if err != nil {
		panic(err)
	}
	return u
}

func todayUTC() types.Date {
	now := time.Now().UTC()
	return types.Date{Year: now.Year(), Month: now.Month(), Day: now.Day()}
}

func dateAddDays(d types.Date, days int) types.Date {
	t := time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days)
	return types.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

func TestExpressionsCase(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	var groupByFields []string
	for _, f := range CaseTestModelMeta.LocalFields {
		groupByFields = append(groupByFields, f.Name())
	}

	seedCaseData := func(t *testing.T, ctx context.Context, tc *ormtest.TestCase) {
		t.Helper()
		db := tc.DB()
		rows := []struct {
			int1, int2 int64
			str        string
			o2oInt     int64
			fkInts     []int64
		}{
			{1, 1, "1", 1, []int64{1}},
			{2, 3, "2", 2, []int64{2, 3}},
			{3, 4, "3", 3, []int64{3, 4}},
			{2, 2, "2", 2, []int64{2, 3}},
			{3, 4, "3", 3, []int64{3, 4}},
			{3, 3, "3", 3, []int64{3, 4}},
			{4, 5, "4", 1, []int64{5}},
		}
		for _, r := range rows {
			o, err := CaseTestModelObjects(db).Create(ctx, orm.KV{
				"integer":  r.int1,
				"integer2": r.int2,
				"string":   r.str,
			})
			ormtest.AssertNoError(t, err)
			_, err = O2OCaseTestModelObjects(db).Create(ctx, orm.KV{
				"o2o":     o,
				"integer": r.o2oInt,
			})
			ormtest.AssertNoError(t, err)
			for _, fi := range r.fkInts {
				_, err = FKCaseTestModelObjects(db).Create(ctx, orm.KV{
					"fk":      o,
					"integer": fi,
				})
				ormtest.AssertNoError(t, err)
			}
		}
	}

	runCaseTest := func(name string, fn func(t *testing.T, tc *ormtest.TestCase)) {
		suite.RunTestCase("CaseExpressionTests/"+name, func(t *testing.T, tc *ormtest.TestCase) {
			seedCaseData(t, tc.Ctx(), tc)
			fn(t, tc)
		})
	}

	runCaseTest("test_annotate", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("one")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("two")),
			}, orm.NewValue("other"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, string]{
			{1, "one"}, {2, "two"}, {3, "other"}, {2, "two"}, {3, "other"}, {3, "other"}, {4, "other"},
		}, func(o *CaseTestModel) pair[int64, string] {
			return pair[int64, string]{o.Integer, annStr(o, "test")}
		})
	})

	runCaseTest("test_annotate_without_default", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 1),
				orm.NewWhen(orm.KV{"integer": 2}, 2),
			}, nil, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, any]{
			{1, int64(1)}, {2, int64(2)}, {3, nil}, {2, int64(2)}, {3, nil}, {3, nil}, {4, nil},
		}, func(o *CaseTestModel) pair[int64, any] {
			return pair[int64, any]{o.Integer, annInt(o, "test")}
		})
	})

	runCaseTest("test_annotate_with_expression_as_value", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"f_test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.F("integer").Add(1)),
				orm.NewWhen(orm.KV{"integer": 2}, orm.F("integer").Add(3)),
			}, orm.F("integer"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, any]{
			{1, int64(2)}, {2, int64(5)}, {3, int64(3)}, {2, int64(5)}, {3, int64(3)}, {3, int64(3)}, {4, int64(4)},
		}, func(o *CaseTestModel) pair[int64, any] {
			return pair[int64, any]{o.Integer, annInt(o, "f_test")}
		})
	})

	runCaseTest("test_annotate_with_expression_as_condition", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"f_test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer2": orm.F("integer")}, orm.NewValue("equal")),
				orm.NewWhen(orm.KV{"integer2": orm.F("integer").Add(1)}, orm.NewValue("+1")),
			}, nil, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, string]{
			{1, "equal"}, {2, "+1"}, {3, "+1"}, {2, "equal"}, {3, "+1"}, {3, "equal"}, {4, "+1"},
		}, func(o *CaseTestModel) pair[int64, string] {
			return pair[int64, string]{o.Integer, annStr(o, "f_test")}
		})
	})

	runCaseTest("test_annotate_with_join_in_value", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"join_test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.F("o2o_rel__integer").Add(1)),
				orm.NewWhen(orm.KV{"integer": 2}, orm.F("o2o_rel__integer").Add(3)),
			}, orm.F("o2o_rel__integer"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, any]{
			{1, int64(2)}, {2, int64(5)}, {3, int64(3)}, {2, int64(5)}, {3, int64(3)}, {3, int64(3)}, {4, int64(1)},
		}, func(o *CaseTestModel) pair[int64, any] {
			return pair[int64, any]{o.Integer, annInt(o, "join_test")}
		})
	})

	runCaseTest("test_annotate_with_in_clause", func(t *testing.T, tc *ormtest.TestCase) {
		fkRels := FKCaseTestModelObjects(tc.DB()).Filter(orm.KV{"integer__in": []int{5}})
		qs := CaseTestModelObjects(tc.DB()).Only("pk", "integer").Annotate(map[string]orm.Expression{
			"in_test": orm.Sum(
				orm.NewCase([]*orm.When{
					orm.NewWhen(orm.KV{"fk_rel__in": fkRels}, orm.F("fk_rel__integer")),
				}, orm.NewValue(0), nil),
			),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, any]{
			{1, int64(0)}, {2, int64(0)}, {3, int64(0)}, {2, int64(0)}, {3, int64(0)}, {3, int64(0)}, {4, int64(5)},
		}, func(o *CaseTestModel) pair[int64, any] {
			return pair[int64, any]{o.Integer, annInt(o, "in_test")}
		})
	})

	runCaseTest("test_annotate_with_join_in_condition", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"join_test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer2": orm.F("o2o_rel__integer")}, orm.NewValue("equal")),
				orm.NewWhen(orm.KV{"integer2": orm.F("o2o_rel__integer").Add(1)}, orm.NewValue("+1")),
			}, orm.NewValue("other"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, string]{
			{1, "equal"}, {2, "+1"}, {3, "+1"}, {2, "equal"}, {3, "+1"}, {3, "equal"}, {4, "other"},
		}, func(o *CaseTestModel) pair[int64, string] {
			return pair[int64, string]{o.Integer, annStr(o, "join_test")}
		})
	})

	runCaseTest("test_annotate_with_join_in_predicate", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"join_test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"o2o_rel__integer": 1}, orm.NewValue("one")),
				orm.NewWhen(orm.KV{"o2o_rel__integer": 2}, orm.NewValue("two")),
				orm.NewWhen(orm.KV{"o2o_rel__integer": 3}, orm.NewValue("three")),
			}, orm.NewValue("other"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, string]{
			{1, "one"}, {2, "two"}, {3, "three"}, {2, "two"}, {3, "three"}, {3, "three"}, {4, "one"},
		}, func(o *CaseTestModel) pair[int64, string] {
			return pair[int64, string]{o.Integer, annStr(o, "join_test")}
		})
	})

	runCaseTest("test_annotate_with_annotation_in_value", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"f_plus_1": orm.F("integer").Add(1),
			"f_plus_3": orm.F("integer").Add(3),
		}).Annotate(map[string]orm.Expression{
			"f_test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.F("f_plus_1")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.F("f_plus_3")),
			}, orm.F("integer"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, any]{
			{1, int64(2)}, {2, int64(5)}, {3, int64(3)}, {2, int64(5)}, {3, int64(3)}, {3, int64(3)}, {4, int64(4)},
		}, func(o *CaseTestModel) pair[int64, any] {
			return pair[int64, any]{o.Integer, annInt(o, "f_test")}
		})
	})

	runCaseTest("test_annotate_with_annotation_in_condition", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"f_plus_1": orm.F("integer").Add(1),
		}).Annotate(map[string]orm.Expression{
			"f_test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer2": orm.F("integer")}, orm.NewValue("equal")),
				orm.NewWhen(orm.KV{"integer2": orm.F("f_plus_1")}, orm.NewValue("+1")),
			}, nil, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, string]{
			{1, "equal"}, {2, "+1"}, {3, "+1"}, {2, "equal"}, {3, "+1"}, {3, "equal"}, {4, "+1"},
		}, func(o *CaseTestModel) pair[int64, string] {
			return pair[int64, string]{o.Integer, annStr(o, "f_test")}
		})
	})

	runCaseTest("test_annotate_with_annotation_in_predicate", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"f_minus_2": orm.F("integer").Sub(2),
		}).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"f_minus_2": -1}, orm.NewValue("negative one")),
				orm.NewWhen(orm.KV{"f_minus_2": 0}, orm.NewValue("zero")),
				orm.NewWhen(orm.KV{"f_minus_2": 1}, orm.NewValue("one")),
			}, orm.NewValue("other"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, string]{
			{1, "negative one"}, {2, "zero"}, {3, "one"}, {2, "zero"}, {3, "one"}, {3, "one"}, {4, "other"},
		}, func(o *CaseTestModel) pair[int64, string] {
			return pair[int64, string]{o.Integer, annStr(o, "test")}
		})
	})

	runCaseTest("test_annotate_with_aggregation_in_value", func(t *testing.T, tc *ormtest.TestCase) {
		maps, err := CaseTestModelObjects(tc.DB()).ValuesQuery(groupByFields...).Annotate(map[string]orm.Expression{
			"min": orm.Min("fk_rel__integer"),
			"max": orm.Max("fk_rel__integer"),
		}).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 2}, orm.F("min")),
				orm.NewWhen(orm.KV{"integer": 3}, orm.F("max")),
			}, nil, nil),
		}).OrderBy("pk").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []quad[any, any, any, any]
		for _, m := range maps {
			got = append(got, quad[any, any, any, any]{mapInt(m, "integer"), mapInt(m, "test"), mapInt(m, "min"), mapInt(m, "max")})
		}
		ormtest.AssertValuesEqual(t, got, []quad[any, any, any, any]{
			{int64(1), nil, int64(1), int64(1)},
			{int64(2), int64(2), int64(2), int64(3)},
			{int64(3), int64(4), int64(3), int64(4)},
			{int64(2), int64(2), int64(2), int64(3)},
			{int64(3), int64(4), int64(3), int64(4)},
			{int64(3), int64(4), int64(3), int64(4)},
			{int64(4), nil, int64(5), int64(5)},
		})
	})

	runCaseTest("test_annotate_with_aggregation_in_condition", func(t *testing.T, tc *ormtest.TestCase) {
		maps, err := CaseTestModelObjects(tc.DB()).ValuesQuery(groupByFields...).Annotate(map[string]orm.Expression{
			"min": orm.Min("fk_rel__integer"),
			"max": orm.Max("fk_rel__integer"),
		}).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer2": orm.F("min")}, orm.NewValue("min")),
				orm.NewWhen(orm.KV{"integer2": orm.F("max")}, orm.NewValue("max")),
			}, nil, nil),
		}).OrderBy("pk").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []triple[any, any, any]
		for _, m := range maps {
			got = append(got, triple[any, any, any]{mapInt(m, "integer"), mapInt(m, "integer2"), mapStr(m, "test")})
		}
		ormtest.AssertValuesEqual(t, got, []triple[any, any, any]{
			{int64(1), int64(1), "min"},
			{int64(2), int64(3), "max"},
			{int64(3), int64(4), "max"},
			{int64(2), int64(2), "min"},
			{int64(3), int64(4), "max"},
			{int64(3), int64(3), "min"},
			{int64(4), int64(5), "min"},
		})
	})

	runCaseTest("test_annotate_with_aggregation_in_predicate", func(t *testing.T, tc *ormtest.TestCase) {
		maps, err := CaseTestModelObjects(tc.DB()).ValuesQuery(groupByFields...).Annotate(map[string]orm.Expression{
			"max": orm.Max("fk_rel__integer"),
		}).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"max": 3}, orm.NewValue("max = 3")),
				orm.NewWhen(orm.KV{"max": 4}, orm.NewValue("max = 4")),
			}, orm.NewValue(""), nil),
		}).OrderBy("pk").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []triple[any, any, any]
		for _, m := range maps {
			got = append(got, triple[any, any, any]{mapInt(m, "integer"), mapInt(m, "max"), mapStr(m, "test")})
		}
		ormtest.AssertValuesEqual(t, got, []triple[any, any, any]{
			{int64(1), int64(1), ""},
			{int64(2), int64(3), "max = 3"},
			{int64(3), int64(4), "max = 4"},
			{int64(2), int64(3), "max = 3"},
			{int64(3), int64(4), "max = 4"},
			{int64(3), int64(4), "max = 4"},
			{int64(4), int64(5), ""},
		})
	})

	runCaseTest("test_annotate_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("one")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("two")),
			}, orm.NewValue("other"), nil),
		}).Exclude(orm.KV{"test": "other"}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, string]{
			{1, "one"}, {2, "two"}, {2, "two"},
		}, func(o *CaseTestModel) pair[int64, string] {
			return pair[int64, string]{o.Integer, annStr(o, "test")}
		})
	})

	runCaseTest("test_annotate_filter_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		obj, err := CaseTestModelObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"integer": 0,
			"decimal": mustDec("1"),
		})
		ormtest.AssertNoError(t, err)
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"x": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer": 0}, orm.F("decimal"))}, nil, nil),
			"y": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer": 0}, orm.NewValue(mustDec("1")))}, nil, nil),
		})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs.Filter(orm.And(orm.KV{"x": 1}, orm.KV{"x": mustDec("1")})), []any{obj})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs.Filter(orm.And(orm.KV{"y": 1}, orm.KV{"y": mustDec("1")})), []any{obj})
	})

	runCaseTest("test_annotate_values_not_in_order_by", func(t *testing.T, tc *ormtest.TestCase) {
		got, err := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("one")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("two")),
				orm.NewWhen(orm.KV{"integer": 3}, orm.NewValue("three")),
			}, orm.NewValue("other"), nil),
		}).OrderBy("test").ValuesListFlat(tc.Ctx(), "integer")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(1), int64(4), int64(3), int64(3), int64(3), int64(2), int64(2)})
	})

	runCaseTest("test_annotate_with_empty_when", func(t *testing.T, tc *ormtest.TestCase) {
		objs, err := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"selected": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"pk__in": []int{}}, orm.NewValue("selected")),
			}, orm.NewValue("not selected"), nil),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		cnt, err := CaseTestModelObjects(tc.DB()).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if int64(len(objs)) != cnt {
			t.Fatalf("len=%d, want %d", len(objs), cnt)
		}
		for _, o := range objs {
			if annStr(o, "selected") != "not selected" {
				t.Fatalf("got %q, want not selected", annStr(o, "selected"))
			}
		}
	})

	runCaseTest("test_annotate_with_full_when", func(t *testing.T, tc *ormtest.TestCase) {
		objs, err := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"selected": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.Not(orm.KV{"pk__in": []int{}}), orm.NewValue("selected")),
			}, orm.NewValue("not selected"), nil),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		cnt, err := CaseTestModelObjects(tc.DB()).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if int64(len(objs)) != cnt {
			t.Fatalf("len=%d, want %d", len(objs), cnt)
		}
		for _, o := range objs {
			if annStr(o, "selected") != "selected" {
				t.Fatalf("got %q, want selected", annStr(o, "selected"))
			}
		}
	})

	runCaseTest("test_combined_expression", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 2),
				orm.NewWhen(orm.KV{"integer": 2}, 1),
			}, 3, nil).Add(1),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, any]{
			{1, int64(3)}, {2, int64(2)}, {3, int64(4)}, {2, int64(2)}, {3, int64(4)}, {3, int64(4)}, {4, int64(4)},
		}, func(o *CaseTestModel) pair[int64, any] {
			return pair[int64, any]{o.Integer, annInt(o, "test")}
		})
	})

	runCaseTest("test_in_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		sub := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": orm.F("integer2")}, orm.F("pk")),
				orm.NewWhen(orm.KV{"integer": 4}, orm.F("pk")),
			}, nil, nil),
		}).ValuesQuery("test")
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{"pk__in": sub}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, int64]{
			{1, 1}, {2, 2}, {3, 3}, {4, 5},
		}, func(o *CaseTestModel) pair[int64, int64] {
			return pair[int64, int64]{o.Integer, o.Integer2.V}
		})
	})

	runCaseTest("test_condition_with_lookups", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.Q(orm.KV{"integer2": 1}, orm.KV{"string": "2"}), orm.NewValue(false)),
				orm.NewWhen(orm.Q(orm.KV{"integer2": 1}, orm.KV{"string": "1"}), orm.NewValue(true)),
			}, orm.NewValue(false), orm.NewBooleanField("")),
		})
		obj, err := qs.Get(tc.Ctx(), orm.KV{"integer": 1})
		ormtest.AssertNoError(t, err)
		v, ok := obj.State().GetAnnotation("test")
		if !ok || v != true {
			t.Fatalf("got test=%v (ok=%v), want true", v, ok)
		}
	})

	runCaseTest("test_case_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		someCase := orm.NewCase([]*orm.When{
			orm.NewWhen(orm.KV{"pk": 0}, orm.NewValue("0")),
		}, orm.NewValue("1"), nil)
		qs1 := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{"somecase": someCase}).OrderBy("pk")
		rows2, err := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{"somecase": someCase}).OrderBy("pk").ValuesList(tc.Ctx(), "pk", "somecase")
		ormtest.AssertNoError(t, err)
		var expected []pair[int64, string]
		for _, r := range rows2 {
			expected = append(expected, pair[int64, string]{r[0].(int64), fmt.Sprint(r[1])})
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs1, expected, func(o *CaseTestModel) pair[int64, string] {
			return pair[int64, string]{o.ID, annStr(o, "somecase")}
		})
	})

	runCaseTest("test_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		res, err := CaseTestModelObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"one":   orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer": 1}, 1)}, nil, nil)),
			"two":   orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer": 2}, 1)}, nil, nil)),
			"three": orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer": 3}, 1)}, nil, nil)),
			"four":  orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer": 4}, 1)}, nil, nil)),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t,
			[]any{mapInt(res, "one"), mapInt(res, "two"), mapInt(res, "three"), mapInt(res, "four")},
			[]any{int64(1), int64(2), int64(3), int64(1)},
		)
	})

	runCaseTest("test_aggregate_with_expression_as_value", func(t *testing.T, tc *ormtest.TestCase) {
		res, err := CaseTestModelObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"one":   orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer": 1}, orm.F("integer"))}, nil, nil)),
			"two":   orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer": 2}, orm.F("integer").Sub(1))}, nil, nil)),
			"three": orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer": 3}, orm.F("integer").Add(1))}, nil, nil)),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t,
			[]any{mapInt(res, "one"), mapInt(res, "two"), mapInt(res, "three")},
			[]any{int64(1), int64(2), int64(12)},
		)
	})

	runCaseTest("test_aggregate_with_expression_as_condition", func(t *testing.T, tc *ormtest.TestCase) {
		res, err := CaseTestModelObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"equal":    orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer2": orm.F("integer")}, 1)}, nil, nil)),
			"plus_one": orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"integer2": orm.F("integer").Add(1)}, 1)}, nil, nil)),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t,
			[]any{mapInt(res, "equal"), mapInt(res, "plus_one")},
			[]any{int64(3), int64(4)},
		)
	})

	runCaseTest("test_filter", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{
			"integer2": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 2}, 3),
				orm.NewWhen(orm.KV{"integer": 3}, 4),
			}, 1, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, int64]{
			{1, 1}, {2, 3}, {3, 4}, {3, 4},
		}, func(o *CaseTestModel) pair[int64, int64] { return pair[int64, int64]{o.Integer, o.Integer2.V} })
	})

	runCaseTest("test_filter_without_default", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{
			"integer2": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 2}, 3),
				orm.NewWhen(orm.KV{"integer": 3}, 4),
			}, nil, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, int64]{
			{2, 3}, {3, 4}, {3, 4},
		}, func(o *CaseTestModel) pair[int64, int64] { return pair[int64, int64]{o.Integer, o.Integer2.V} })
	})

	runCaseTest("test_filter_with_expression_as_value", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{
			"integer2": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 2}, orm.F("integer").Add(1)),
				orm.NewWhen(orm.KV{"integer": 3}, orm.F("integer")),
			}, orm.F("integer"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, int64]{
			{1, 1}, {2, 3}, {3, 3},
		}, func(o *CaseTestModel) pair[int64, int64] { return pair[int64, int64]{o.Integer, o.Integer2.V} })
	})

	runCaseTest("test_filter_with_expression_as_condition", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{
			"string": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer2": orm.F("integer")}, orm.NewValue("2")),
				orm.NewWhen(orm.KV{"integer2": orm.F("integer").Add(1)}, orm.NewValue("3")),
			}, nil, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []triple[int64, int64, string]{
			{3, 4, "3"}, {2, 2, "2"}, {3, 4, "3"},
		}, func(o *CaseTestModel) triple[int64, int64, string] {
			return triple[int64, int64, string]{o.Integer, o.Integer2.V, o.String}
		})
	})

	runCaseTest("test_filter_with_join_in_value", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{
			"integer2": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 2}, orm.F("o2o_rel__integer").Add(1)),
				orm.NewWhen(orm.KV{"integer": 3}, orm.F("o2o_rel__integer")),
			}, orm.F("o2o_rel__integer"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, int64]{
			{1, 1}, {2, 3}, {3, 3},
		}, func(o *CaseTestModel) pair[int64, int64] { return pair[int64, int64]{o.Integer, o.Integer2.V} })
	})

	runCaseTest("test_filter_with_join_in_condition", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{
			"integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer2": orm.F("o2o_rel__integer").Add(1)}, 2),
				orm.NewWhen(orm.KV{"integer2": orm.F("o2o_rel__integer")}, 3),
			}, nil, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, int64]{
			{2, 3}, {3, 3},
		}, func(o *CaseTestModel) pair[int64, int64] { return pair[int64, int64]{o.Integer, o.Integer2.V} })
	})

	runCaseTest("test_filter_with_join_in_predicate", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{
			"integer2": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"o2o_rel__integer": 1}, 1),
				orm.NewWhen(orm.KV{"o2o_rel__integer": 2}, 3),
				orm.NewWhen(orm.KV{"o2o_rel__integer": 3}, 4),
			}, nil, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, int64]{
			{1, 1}, {2, 3}, {3, 4}, {3, 4},
		}, func(o *CaseTestModel) pair[int64, int64] { return pair[int64, int64]{o.Integer, o.Integer2.V} })
	})

	runCaseTest("test_filter_with_annotation_in_value", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"f":        orm.F("integer"),
			"f_plus_1": orm.F("integer").Add(1),
		}).Filter(orm.KV{
			"integer2": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 2}, orm.F("f_plus_1")),
				orm.NewWhen(orm.KV{"integer": 3}, orm.F("f")),
			}, nil, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, int64]{
			{2, 3}, {3, 3},
		}, func(o *CaseTestModel) pair[int64, int64] { return pair[int64, int64]{o.Integer, o.Integer2.V} })
	})

	runCaseTest("test_filter_with_annotation_in_condition", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"f_plus_1": orm.F("integer").Add(1),
		}).Filter(orm.KV{
			"integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer2": orm.F("integer")}, 2),
				orm.NewWhen(orm.KV{"integer2": orm.F("f_plus_1")}, 3),
			}, nil, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, int64]{
			{3, 4}, {2, 2}, {3, 4},
		}, func(o *CaseTestModel) pair[int64, int64] { return pair[int64, int64]{o.Integer, o.Integer2.V} })
	})

	runCaseTest("test_filter_with_annotation_in_predicate", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"f_plus_1": orm.F("integer").Add(1),
		}).Filter(orm.KV{
			"integer2": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"f_plus_1": 3}, 3),
				orm.NewWhen(orm.KV{"f_plus_1": 4}, 4),
			}, 1, nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, int64]{
			{1, 1}, {2, 3}, {3, 4}, {3, 4},
		}, func(o *CaseTestModel) pair[int64, int64] { return pair[int64, int64]{o.Integer, o.Integer2.V} })
	})

	runCaseTest("test_filter_with_aggregation_in_value", func(t *testing.T, tc *ormtest.TestCase) {
		maps, err := CaseTestModelObjects(tc.DB()).ValuesQuery(groupByFields...).Annotate(map[string]orm.Expression{
			"min": orm.Min("fk_rel__integer"),
			"max": orm.Max("fk_rel__integer"),
		}).Filter(orm.KV{
			"integer2": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 2}, orm.F("min")),
				orm.NewWhen(orm.KV{"integer": 3}, orm.F("max")),
			}, nil, nil),
		}).OrderBy("pk").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []quad[any, any, any, any]
		for _, m := range maps {
			got = append(got, quad[any, any, any, any]{mapInt(m, "integer"), mapInt(m, "integer2"), mapInt(m, "min"), mapInt(m, "max")})
		}
		ormtest.AssertValuesEqual(t, got, []quad[any, any, any, any]{
			{int64(3), int64(4), int64(3), int64(4)},
			{int64(2), int64(2), int64(2), int64(3)},
			{int64(3), int64(4), int64(3), int64(4)},
		})
	})

	runCaseTest("test_filter_with_aggregation_in_condition", func(t *testing.T, tc *ormtest.TestCase) {
		maps, err := CaseTestModelObjects(tc.DB()).ValuesQuery(groupByFields...).Annotate(map[string]orm.Expression{
			"min": orm.Min("fk_rel__integer"),
			"max": orm.Max("fk_rel__integer"),
		}).Filter(orm.KV{
			"integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer2": orm.F("min")}, 2),
				orm.NewWhen(orm.KV{"integer2": orm.F("max")}, 3),
			}, nil, nil),
		}).OrderBy("pk").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []quad[any, any, any, any]
		for _, m := range maps {
			got = append(got, quad[any, any, any, any]{mapInt(m, "integer"), mapInt(m, "integer2"), mapInt(m, "min"), mapInt(m, "max")})
		}
		ormtest.AssertValuesEqual(t, got, []quad[any, any, any, any]{
			{int64(3), int64(4), int64(3), int64(4)},
			{int64(2), int64(2), int64(2), int64(3)},
			{int64(3), int64(4), int64(3), int64(4)},
		})
	})

	runCaseTest("test_filter_with_aggregation_in_predicate", func(t *testing.T, tc *ormtest.TestCase) {
		maps, err := CaseTestModelObjects(tc.DB()).ValuesQuery(groupByFields...).Annotate(map[string]orm.Expression{
			"max": orm.Max("fk_rel__integer"),
		}).Filter(orm.KV{
			"integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"max": 3}, 2),
				orm.NewWhen(orm.KV{"max": 4}, 3),
			}, nil, nil),
		}).OrderBy("pk").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []triple[any, any, any]
		for _, m := range maps {
			got = append(got, triple[any, any, any]{mapInt(m, "integer"), mapInt(m, "integer2"), mapInt(m, "max")})
		}
		ormtest.AssertValuesEqual(t, got, []triple[any, any, any]{
			{int64(2), int64(3), int64(3)},
			{int64(3), int64(4), int64(4)},
			{int64(2), int64(2), int64(3)},
			{int64(3), int64(4), int64(4)},
			{int64(3), int64(3), int64(4)},
		})
	})

	runCaseTest("test_update", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"string": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("one")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("two")),
			}, orm.NewValue("other"), nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, string]{
			{1, "one"}, {2, "two"}, {3, "other"}, {2, "two"}, {3, "other"}, {3, "other"}, {4, "other"},
		}, func(o *CaseTestModel) pair[int64, string] { return pair[int64, string]{o.Integer, o.String} })
	})

	runCaseTest("test_update_without_default", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"integer2": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 1),
				orm.NewWhen(orm.KV{"integer": 2}, 2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[int64]]{
			{1, types.Null[int64]{V: 1, Valid: true}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{3, types.Null[int64]{}},
			{4, types.Null[int64]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[int64]] { return pair[int64, types.Null[int64]]{o.Integer, o.Integer2} })
	})

	runCaseTest("test_update_with_expression_as_value", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.F("integer").Add(1)),
				orm.NewWhen(orm.KV{"integer": 2}, orm.F("integer").Add(3)),
			}, orm.F("integer"), nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[string, int64]{
			{"1", 2}, {"2", 5}, {"3", 3}, {"2", 5}, {"3", 3}, {"3", 3}, {"4", 4},
		}, func(o *CaseTestModel) pair[string, int64] { return pair[string, int64]{o.String, o.Integer} })
	})

	runCaseTest("test_update_with_expression_as_condition", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"string": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer2": orm.F("integer")}, orm.NewValue("equal")),
				orm.NewWhen(orm.KV{"integer2": orm.F("integer").Add(1)}, orm.NewValue("+1")),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, string]{
			{1, "equal"}, {2, "+1"}, {3, "+1"}, {2, "equal"}, {3, "+1"}, {3, "equal"}, {4, "+1"},
		}, func(o *CaseTestModel) pair[int64, string] { return pair[int64, string]{o.Integer, o.String} })
	})

	runCaseTest("test_update_with_join_in_condition_raise_field_error", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer2": orm.F("o2o_rel__integer").Add(1)}, 2),
				orm.NewWhen(orm.KV{"integer2": orm.F("o2o_rel__integer")}, 3),
			}, nil, nil),
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Joined field references are not permitted in this query") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runCaseTest("test_update_with_join_in_predicate_raise_field_error", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"string": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"o2o_rel__integer": 1}, orm.NewValue("one")),
				orm.NewWhen(orm.KV{"o2o_rel__integer": 2}, orm.NewValue("two")),
				orm.NewWhen(orm.KV{"o2o_rel__integer": 3}, orm.NewValue("three")),
			}, orm.NewValue("other"), nil),
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Joined field references are not permitted in this query") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runCaseTest("test_update_big_integer", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"big_integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 1),
				orm.NewWhen(orm.KV{"integer": 2}, 2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[int64]]{
			{1, types.Null[int64]{V: 1, Valid: true}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{3, types.Null[int64]{}},
			{4, types.Null[int64]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[int64]] {
			return pair[int64, types.Null[int64]]{o.Integer, o.BigInteger}
		})
	})

	runCaseTest("test_update_binary", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"binary": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, []byte("one")),
				orm.NewWhen(orm.KV{"integer": 2}, []byte("two")),
			}, []byte(""), nil),
		})
		ormtest.AssertNoError(t, err)
		objs, err := CaseTestModelObjects(tc.DB()).OrderBy("pk").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		want := []pair[int64, []byte]{
			{1, []byte("one")}, {2, []byte("two")}, {3, []byte("")}, {2, []byte("two")},
			{3, []byte("")}, {3, []byte("")}, {4, []byte("")},
		}
		if len(objs) != len(want) {
			t.Fatalf("len=%d, want %d", len(objs), len(want))
		}
		for i, o := range objs {
			if o.Integer != want[i].A || !bytes.Equal(o.Binary, want[i].B) {
				t.Fatalf("row %d: got (%d, %q), want (%d, %q)", i, o.Integer, o.Binary, want[i].A, want[i].B)
			}
		}
	})

	runCaseTest("test_update_boolean", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"boolean": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, true),
				orm.NewWhen(orm.KV{"integer": 2}, true),
			}, false, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, bool]{
			{1, true}, {2, true}, {3, false}, {2, true}, {3, false}, {3, false}, {4, false},
		}, func(o *CaseTestModel) pair[int64, bool] { return pair[int64, bool]{o.Integer, o.Boolean} })
	})

	runCaseTest("test_update_date", func(t *testing.T, tc *ormtest.TestCase) {
		d1 := types.Date{Year: 2015, Month: 1, Day: 1}
		d2 := types.Date{Year: 2015, Month: 1, Day: 2}
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"date": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, d1),
				orm.NewWhen(orm.KV{"integer": 2}, d2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[types.Date]]{
			{1, types.Null[types.Date]{V: d1, Valid: true}},
			{2, types.Null[types.Date]{V: d2, Valid: true}},
			{3, types.Null[types.Date]{}},
			{2, types.Null[types.Date]{V: d2, Valid: true}},
			{3, types.Null[types.Date]{}},
			{3, types.Null[types.Date]{}},
			{4, types.Null[types.Date]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[types.Date]] {
			return pair[int64, types.Null[types.Date]]{o.Integer, o.Date}
		})
	})

	runCaseTest("test_update_date_time", func(t *testing.T, tc *ormtest.TestCase) {
		dt1 := time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)
		dt2 := time.Date(2015, 1, 2, 0, 0, 0, 0, time.UTC)
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"date_time": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, dt1),
				orm.NewWhen(orm.KV{"integer": 2}, dt2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[time.Time]]{
			{1, types.Null[time.Time]{V: dt1, Valid: true}},
			{2, types.Null[time.Time]{V: dt2, Valid: true}},
			{3, types.Null[time.Time]{}},
			{2, types.Null[time.Time]{V: dt2, Valid: true}},
			{3, types.Null[time.Time]{}},
			{3, types.Null[time.Time]{}},
			{4, types.Null[time.Time]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[time.Time]] {
			return pair[int64, types.Null[time.Time]]{o.Integer, o.DateTime}
		})
	})

	runCaseTest("test_update_decimal", func(t *testing.T, tc *ormtest.TestCase) {
		dec1 := mustDec("1.1")
		dec2 := mustDec("2.2")
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"decimal": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, dec1),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue(dec2, orm.NewDecimalField("", 2, 1))),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, string]{
			{1, "1.1"}, {2, "2.2"}, {3, "<nil>"}, {2, "2.2"}, {3, "<nil>"}, {3, "<nil>"}, {4, "<nil>"},
		}, func(o *CaseTestModel) pair[int64, string] {
			if !o.Decimal.Valid {
				return pair[int64, string]{o.Integer, "<nil>"}
			}
			return pair[int64, string]{o.Integer, o.Decimal.V.String()}
		})
	})

	runCaseTest("test_update_duration", func(t *testing.T, tc *ormtest.TestCase) {
		dur1 := types.Duration(24 * time.Hour)
		dur2 := types.Duration(48 * time.Hour)
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"duration": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, dur1),
				orm.NewWhen(orm.KV{"integer": 2}, dur2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[types.Duration]]{
			{1, types.Null[types.Duration]{V: dur1, Valid: true}},
			{2, types.Null[types.Duration]{V: dur2, Valid: true}},
			{3, types.Null[types.Duration]{}},
			{2, types.Null[types.Duration]{V: dur2, Valid: true}},
			{3, types.Null[types.Duration]{}},
			{3, types.Null[types.Duration]{}},
			{4, types.Null[types.Duration]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[types.Duration]] {
			return pair[int64, types.Null[types.Duration]]{o.Integer, o.Duration}
		})
	})

	runCaseTest("test_update_email", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"email": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("1@example.com")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("2@example.com")),
			}, orm.NewValue(""), nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, string]{
			{1, "1@example.com"}, {2, "2@example.com"}, {3, ""}, {2, "2@example.com"}, {3, ""}, {3, ""}, {4, ""},
		}, func(o *CaseTestModel) pair[int64, string] { return pair[int64, string]{o.Integer, o.Email} })
	})

	runCaseTest("test_update_file", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"file": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("~/1")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("~/2")),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, string]{
			{1, "~/1"}, {2, "~/2"}, {3, ""}, {2, "~/2"}, {3, ""}, {3, ""}, {4, ""},
		}, func(o *CaseTestModel) pair[int64, string] { return pair[int64, string]{o.Integer, o.File.V} })
	})

	runCaseTest("test_update_file_path", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"file_path": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("~/1")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("~/2")),
			}, orm.NewValue(""), nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, string]{
			{1, "~/1"}, {2, "~/2"}, {3, ""}, {2, "~/2"}, {3, ""}, {3, ""}, {4, ""},
		}, func(o *CaseTestModel) pair[int64, string] { return pair[int64, string]{o.Integer, o.FilePath.V} })
	})

	runCaseTest("test_update_float", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"float": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 1.1),
				orm.NewWhen(orm.KV{"integer": 2}, 2.2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[float64]]{
			{1, types.Null[float64]{V: 1.1, Valid: true}},
			{2, types.Null[float64]{V: 2.2, Valid: true}},
			{3, types.Null[float64]{}},
			{2, types.Null[float64]{V: 2.2, Valid: true}},
			{3, types.Null[float64]{}},
			{3, types.Null[float64]{}},
			{4, types.Null[float64]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[float64]] {
			return pair[int64, types.Null[float64]]{o.Integer, o.Float}
		})
	})

	runCaseTest("test_update_image", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("Pillow not installed")
	})

	runCaseTest("test_update_generic_ip_address", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"generic_ip_address": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("1.1.1.1")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("2.2.2.2")),
			}, nil, orm.NewGenericIPAddressField("")),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[string]]{
			{1, types.Null[string]{V: "1.1.1.1", Valid: true}},
			{2, types.Null[string]{V: "2.2.2.2", Valid: true}},
			{3, types.Null[string]{}},
			{2, types.Null[string]{V: "2.2.2.2", Valid: true}},
			{3, types.Null[string]{}},
			{3, types.Null[string]{}},
			{4, types.Null[string]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[string]] {
			return pair[int64, types.Null[string]]{o.Integer, o.GenericIPAddress}
		})
	})

	runCaseTest("test_update_null_boolean", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"null_boolean": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, true),
				orm.NewWhen(orm.KV{"integer": 2}, false),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[bool]]{
			{1, types.Null[bool]{V: true, Valid: true}},
			{2, types.Null[bool]{V: false, Valid: true}},
			{3, types.Null[bool]{}},
			{2, types.Null[bool]{V: false, Valid: true}},
			{3, types.Null[bool]{}},
			{3, types.Null[bool]{}},
			{4, types.Null[bool]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[bool]] {
			return pair[int64, types.Null[bool]]{o.Integer, o.NullBoolean}
		})
	})

	runCaseTest("test_update_positive_big_integer", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"positive_big_integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 1),
				orm.NewWhen(orm.KV{"integer": 2}, 2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[int64]]{
			{1, types.Null[int64]{V: 1, Valid: true}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{3, types.Null[int64]{}},
			{4, types.Null[int64]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[int64]] {
			return pair[int64, types.Null[int64]]{o.Integer, o.PositiveBigInteger}
		})
	})

	runCaseTest("test_update_positive_integer", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"positive_integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 1),
				orm.NewWhen(orm.KV{"integer": 2}, 2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[int64]]{
			{1, types.Null[int64]{V: 1, Valid: true}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{3, types.Null[int64]{}},
			{4, types.Null[int64]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[int64]] {
			return pair[int64, types.Null[int64]]{o.Integer, o.PositiveInteger}
		})
	})

	runCaseTest("test_update_positive_small_integer", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"positive_small_integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 1),
				orm.NewWhen(orm.KV{"integer": 2}, 2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[int64]]{
			{1, types.Null[int64]{V: 1, Valid: true}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{3, types.Null[int64]{}},
			{4, types.Null[int64]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[int64]] {
			return pair[int64, types.Null[int64]]{o.Integer, o.PositiveSmallInteger}
		})
	})

	runCaseTest("test_update_slug", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"slug": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("1")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("2")),
			}, orm.NewValue(""), nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, string]{
			{1, "1"}, {2, "2"}, {3, ""}, {2, "2"}, {3, ""}, {3, ""}, {4, ""},
		}, func(o *CaseTestModel) pair[int64, string] { return pair[int64, string]{o.Integer, o.Slug} })
	})

	runCaseTest("test_update_small_integer", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"small_integer": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 1),
				orm.NewWhen(orm.KV{"integer": 2}, 2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[int64]]{
			{1, types.Null[int64]{V: 1, Valid: true}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{2, types.Null[int64]{V: 2, Valid: true}},
			{3, types.Null[int64]{}},
			{3, types.Null[int64]{}},
			{4, types.Null[int64]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[int64]] {
			return pair[int64, types.Null[int64]]{o.Integer, o.SmallInteger}
		})
	})

	runCaseTest("test_update_string", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Filter(orm.KV{"string__in": []string{"1", "2"}}).Update(tc.Ctx(), orm.KV{
			"string": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("1")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("2")),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).Filter(orm.KV{"string__in": []string{"1", "2"}}).OrderBy("pk"), []pair[int64, string]{
			{1, "1"}, {2, "2"}, {2, "2"},
		}, func(o *CaseTestModel) pair[int64, string] { return pair[int64, string]{o.Integer, o.String} })
	})

	runCaseTest("test_update_text", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"text": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("1")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("2")),
			}, orm.NewValue(""), nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, string]{
			{1, "1"}, {2, "2"}, {3, ""}, {2, "2"}, {3, ""}, {3, ""}, {4, ""},
		}, func(o *CaseTestModel) pair[int64, string] { return pair[int64, string]{o.Integer, o.Text} })
	})

	runCaseTest("test_update_time", func(t *testing.T, tc *ormtest.TestCase) {
		t1 := types.Time{Hour: 1}
		t2 := types.Time{Hour: 2}
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"time": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, t1),
				orm.NewWhen(orm.KV{"integer": 2}, t2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[types.Time]]{
			{1, types.Null[types.Time]{V: t1, Valid: true}},
			{2, types.Null[types.Time]{V: t2, Valid: true}},
			{3, types.Null[types.Time]{}},
			{2, types.Null[types.Time]{V: t2, Valid: true}},
			{3, types.Null[types.Time]{}},
			{3, types.Null[types.Time]{}},
			{4, types.Null[types.Time]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[types.Time]] {
			return pair[int64, types.Null[types.Time]]{o.Integer, o.Time}
		})
	})

	runCaseTest("test_update_url", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"url": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("http://1.example.com/")),
				orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("http://2.example.com/")),
			}, orm.NewValue(""), nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, string]{
			{1, "http://1.example.com/"}, {2, "http://2.example.com/"}, {3, ""}, {2, "http://2.example.com/"},
			{3, ""}, {3, ""}, {4, ""},
		}, func(o *CaseTestModel) pair[int64, string] { return pair[int64, string]{o.Integer, o.URL} })
	})

	runCaseTest("test_update_uuid", func(t *testing.T, tc *ormtest.TestCase) {
		u1 := mustUUID("11111111111111111111111111111111")
		u2 := mustUUID("22222222222222222222222222222222")
		_, err := CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"uuid": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, u1),
				orm.NewWhen(orm.KV{"integer": 2}, u2),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[types.UUID]]{
			{1, types.Null[types.UUID]{V: u1, Valid: true}},
			{2, types.Null[types.UUID]{V: u2, Valid: true}},
			{3, types.Null[types.UUID]{}},
			{2, types.Null[types.UUID]{V: u2, Valid: true}},
			{3, types.Null[types.UUID]{}},
			{3, types.Null[types.UUID]{}},
			{4, types.Null[types.UUID]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[types.UUID]] {
			return pair[int64, types.Null[types.UUID]]{o.Integer, o.UUID}
		})
	})

	runCaseTest("test_update_fk", func(t *testing.T, tc *ormtest.TestCase) {
		first2, err := CaseTestModelObjects(tc.DB()).OrderBy("pk").Slice(0, 2).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		obj1, obj2 := first2[0], first2[1]
		_, err = CaseTestModelObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"fk": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, obj1.PK()),
				orm.NewWhen(orm.KV{"integer": 2}, obj2.PK()),
			}, nil, nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), CaseTestModelObjects(tc.DB()).OrderBy("pk"), []pair[int64, types.Null[int64]]{
			{1, types.Null[int64]{V: obj1.ID, Valid: true}},
			{2, types.Null[int64]{V: obj2.ID, Valid: true}},
			{3, types.Null[int64]{}},
			{2, types.Null[int64]{V: obj2.ID, Valid: true}},
			{3, types.Null[int64]{}},
			{3, types.Null[int64]{}},
			{4, types.Null[int64]{}},
		}, func(o *CaseTestModel) pair[int64, types.Null[int64]] {
			return pair[int64, types.Null[int64]]{o.Integer, o.FkID}
		})
	})

	runCaseTest("test_lookup_in_condition", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer__lt": 2}, orm.NewValue("less than 2")),
				orm.NewWhen(orm.KV{"integer__gt": 2}, orm.NewValue("greater than 2")),
			}, orm.NewValue("equal to 2"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, string]{
			{1, "less than 2"}, {2, "equal to 2"}, {3, "greater than 2"}, {2, "equal to 2"},
			{3, "greater than 2"}, {3, "greater than 2"}, {4, "greater than 2"},
		}, func(o *CaseTestModel) pair[int64, string] { return pair[int64, string]{o.Integer, annStr(o, "test")} })
	})

	runCaseTest("test_lookup_different_fields", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 2, "integer2": 3}, orm.NewValue("when")),
			}, orm.NewValue("default"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []triple[int64, int64, string]{
			{1, 1, "default"}, {2, 3, "when"}, {3, 4, "default"}, {2, 2, "default"},
			{3, 4, "default"}, {3, 3, "default"}, {4, 5, "default"},
		}, func(o *CaseTestModel) triple[int64, int64, string] {
			return triple[int64, int64, string]{o.Integer, o.Integer2.V, annStr(o, "test")}
		})
	})

	runCaseTest("test_combined_q_object", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.Or(orm.KV{"integer": 2}, orm.KV{"integer2": 3}), orm.NewValue("when")),
			}, orm.NewValue("default"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []triple[int64, int64, string]{
			{1, 1, "default"}, {2, 3, "when"}, {3, 4, "default"}, {2, 2, "when"},
			{3, 4, "default"}, {3, 3, "when"}, {4, 5, "default"},
		}, func(o *CaseTestModel) triple[int64, int64, string] {
			return triple[int64, int64, string]{o.Integer, o.Integer2.V, annStr(o, "test")}
		})
	})

	runCaseTest("test_order_by_conditional_implicit", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{"integer__lte": 2}).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 2),
				orm.NewWhen(orm.KV{"integer": 2}, 1),
			}, 3, nil),
		}).OrderBy("test", "pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, any]{
			{2, int64(1)}, {2, int64(1)}, {1, int64(2)},
		}, func(o *CaseTestModel) pair[int64, any] { return pair[int64, any]{o.Integer, annInt(o, "test")} })
	})

	runCaseTest("test_order_by_conditional_explicit", func(t *testing.T, tc *ormtest.TestCase) {
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{"integer__lte": 2}).Annotate(map[string]orm.Expression{
			"test": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"integer": 1}, 2),
				orm.NewWhen(orm.KV{"integer": 2}, 1),
			}, 3, nil),
		}).OrderBy(orm.F("test").Asc(), "pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, any]{
			{2, int64(1)}, {2, int64(1)}, {1, int64(2)},
		}, func(o *CaseTestModel) pair[int64, any] { return pair[int64, any]{o.Integer, annInt(o, "test")} })
	})

	runCaseTest("test_join_promotion", func(t *testing.T, tc *ormtest.TestCase) {
		o, err := CaseTestModelObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"integer": 1, "integer2": 1, "string": "1"})
		ormtest.AssertNoError(t, err)
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{"pk": o.PK()}).Annotate(map[string]orm.Expression{
			"foo": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"fk_rel__pk": 1}, 2)}, 3, nil),
		})
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[int64, any]{
			{o.ID, int64(3)},
		}, func(m *CaseTestModel) pair[int64, any] { return pair[int64, any]{m.ID, annInt(m, "foo")} })

		qs2 := CaseTestModelObjects(tc.DB()).Filter(orm.KV{"pk": o.PK()}).Annotate(map[string]orm.Expression{
			"foo": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"fk_rel__isnull": true}, 2)}, 3, nil),
		})
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs2, []pair[int64, any]{
			{o.ID, int64(2)},
		}, func(m *CaseTestModel) pair[int64, any] { return pair[int64, any]{m.ID, annInt(m, "foo")} })
	})

	runCaseTest("test_join_promotion_multiple_annotations", func(t *testing.T, tc *ormtest.TestCase) {
		o, err := CaseTestModelObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"integer": 1, "integer2": 1, "string": "1"})
		ormtest.AssertNoError(t, err)
		qs := CaseTestModelObjects(tc.DB()).Filter(orm.KV{"pk": o.PK()}).Annotate(map[string]orm.Expression{
			"foo": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"fk_rel__pk": 1}, 2)}, 3, nil),
			"bar": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"fk_rel__pk": 1}, 4)}, 5, nil),
		})
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []triple[int64, any, any]{
			{o.ID, int64(3), int64(5)},
		}, func(m *CaseTestModel) triple[int64, any, any] {
			return triple[int64, any, any]{m.ID, annInt(m, "foo"), annInt(m, "bar")}
		})

		qs2 := CaseTestModelObjects(tc.DB()).Filter(orm.KV{"pk": o.PK()}).Annotate(map[string]orm.Expression{
			"foo": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"fk_rel__isnull": true}, 2)}, 3, nil),
			"bar": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"fk_rel__isnull": true}, 4)}, 5, nil),
		})
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs2, []triple[int64, any, any]{
			{o.ID, int64(2), int64(4)},
		}, func(m *CaseTestModel) triple[int64, any, any] {
			return triple[int64, any, any]{m.ID, annInt(m, "foo"), annInt(m, "bar")}
		})
	})

	runCaseTest("test_m2m_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"integer": 10, "integer2": 1, "string": "1"})
		ormtest.AssertNoError(t, err)
		rows, err := CaseTestModelObjects(tc.DB()).ValuesListQuery("id", "integer").Annotate(map[string]orm.Expression{
			"cnt": orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.Not(orm.KV{"fk_rel__integer": 1}), 1)}, 2, nil)),
		}).OrderBy("integer").Rows(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[int64, int64]
		for _, r := range rows {
			got = append(got, pair[int64, int64]{r[1].(int64), r[2].(int64)})
		}
		ormtest.AssertValuesEqual(t, got, []pair[int64, int64]{
			{1, 2}, {2, 2}, {2, 2}, {3, 2}, {3, 2}, {3, 2}, {4, 1}, {10, 1},
		})
	})

	runCaseTest("test_m2m_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := CaseTestModelObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"integer": 10, "integer2": 1, "string": "1"})
		ormtest.AssertNoError(t, err)
		qs := CaseTestModelObjects(tc.DB()).ValuesListQuery("id", "integer").Annotate(map[string]orm.Expression{
			"cnt": orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.Not(orm.KV{"fk_rel__integer": 1}), 1)}, 2, nil)),
		}).Annotate(map[string]orm.Expression{
			"cnt2": orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.Not(orm.KV{"fk_rel__integer": 1}), 1)}, 2, nil)),
		}).OrderBy("integer")
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if joins := strings.Count(sqlStr, " JOIN "); joins != 1 {
			t.Fatalf("expected 1 JOIN in %q, got %d", sqlStr, joins)
		}
		rows, err := qs.Rows(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []triple[int64, int64, int64]
		for _, r := range rows {
			got = append(got, triple[int64, int64, int64]{r[1].(int64), r[2].(int64), r[3].(int64)})
		}
		ormtest.AssertValuesEqual(t, got, []triple[int64, int64, int64]{
			{1, 2, 2}, {2, 2, 2}, {2, 2, 2}, {3, 2, 2}, {3, 2, 2}, {3, 2, 2}, {4, 1, 1}, {10, 1, 1},
		})
	})

	runCaseTest("test_aggregation_empty_cases", func(t *testing.T, tc *ormtest.TestCase) {
		tests := []struct {
			caseExpr *orm.Case
			want     any
		}{
			{orm.NewCase(nil, nil, orm.NewIntegerField("")), nil},
			{orm.NewCase(nil, orm.NewValue("empty"), nil), "empty"},
			{orm.NewCase(nil, orm.F("url"), nil), ""},
		}
		for _, tt := range tests {
			maps, err := CaseTestModelObjects(tc.DB()).ValuesQuery("string").Annotate(map[string]orm.Expression{
				"case":        tt.caseExpr,
				"integer_sum": orm.Sum("integer"),
			}).OrderBy("string").Maps(tc.Ctx())
			ormtest.AssertNoError(t, err)
			var got []triple[any, any, any]
			for _, m := range maps {
				got = append(got, triple[any, any, any]{m["string"], m["case"], mapInt(m, "integer_sum")})
			}
			ormtest.AssertValuesEqual(t, got, []triple[any, any, any]{
				{"1", tt.want, int64(1)},
				{"2", tt.want, int64(4)},
				{"3", tt.want, int64(9)},
				{"4", tt.want, int64(4)},
			})
		}
	})

	// CaseDocumentationExamples
	seedDocData := func(t *testing.T, ctx context.Context, tc *ormtest.TestCase) {
		t.Helper()
		today := todayUTC()
		_, err := ClientObjects(tc.DB()).Create(ctx, orm.KV{
			"name":          "Jane Doe",
			"account_type":  "R",
			"registered_on": dateAddDays(today, -36),
		})
		ormtest.AssertNoError(t, err)
		_, err = ClientObjects(tc.DB()).Create(ctx, orm.KV{
			"name":          "James Smith",
			"account_type":  "G",
			"registered_on": dateAddDays(today, -5),
		})
		ormtest.AssertNoError(t, err)
		_, err = ClientObjects(tc.DB()).Create(ctx, orm.KV{
			"name":          "Jack Black",
			"account_type":  "P",
			"registered_on": dateAddDays(today, -10*365),
		})
		ormtest.AssertNoError(t, err)
	}

	runDocTest := func(name string, fn func(t *testing.T, tc *ormtest.TestCase)) {
		suite.RunTestCase("CaseDocumentationExamples/"+name, func(t *testing.T, tc *ormtest.TestCase) {
			seedDocData(t, tc.Ctx(), tc)
			fn(t, tc)
		})
	}

	runDocTest("test_simple_example", func(t *testing.T, tc *ormtest.TestCase) {
		qs := ClientObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"discount": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"account_type": "G"}, orm.NewValue("5%")),
				orm.NewWhen(orm.KV{"account_type": "P"}, orm.NewValue("10%")),
			}, orm.NewValue("0%"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[string, string]{
			{"Jane Doe", "0%"}, {"James Smith", "5%"}, {"Jack Black", "10%"},
		}, func(c *Client) pair[string, string] { return pair[string, string]{c.Name, annStr(c, "discount")} })
	})

	runDocTest("test_lookup_example", func(t *testing.T, tc *ormtest.TestCase) {
		today := todayUTC()
		aMonthAgo := dateAddDays(today, -30)
		aYearAgo := dateAddDays(today, -365)
		qs := ClientObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"discount": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"registered_on__lte": aYearAgo}, orm.NewValue("10%")),
				orm.NewWhen(orm.KV{"registered_on__lte": aMonthAgo}, orm.NewValue("5%")),
			}, orm.NewValue("0%"), nil),
		}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[string, string]{
			{"Jane Doe", "5%"}, {"James Smith", "0%"}, {"Jack Black", "10%"},
		}, func(c *Client) pair[string, string] { return pair[string, string]{c.Name, annStr(c, "discount")} })
	})

	runDocTest("test_conditional_update_example", func(t *testing.T, tc *ormtest.TestCase) {
		today := todayUTC()
		aMonthAgo := dateAddDays(today, -30)
		aYearAgo := dateAddDays(today, -365)
		_, err := ClientObjects(tc.DB()).Update(tc.Ctx(), orm.KV{
			"account_type": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"registered_on__lte": aYearAgo}, orm.NewValue("P")),
				orm.NewWhen(orm.KV{"registered_on__lte": aMonthAgo}, orm.NewValue("G")),
			}, orm.NewValue("R"), nil),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), ClientObjects(tc.DB()).OrderBy("pk"), []pair[string, string]{
			{"Jane Doe", "G"}, {"James Smith", "R"}, {"Jack Black", "P"},
		}, func(c *Client) pair[string, string] { return pair[string, string]{c.Name, c.AccountType} })
	})

	runDocTest("test_conditional_aggregation_example", func(t *testing.T, tc *ormtest.TestCase) {
		today := todayUTC()
		for _, item := range []struct {
			name, acct string
		}{
			{"Jean Grey", "R"},
			{"James Bond", "P"},
			{"Jane Porter", "P"},
		} {
			_, err := ClientObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
				"name":          item.name,
				"account_type":  item.acct,
				"registered_on": today,
			})
			ormtest.AssertNoError(t, err)
		}

		res, err := ClientObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"regular":  orm.Count("pk", orm.WithFilter(orm.Q(orm.KV{"account_type": "R"}))),
			"gold":     orm.Count("pk", orm.WithFilter(orm.Q(orm.KV{"account_type": "G"}))),
			"platinum": orm.Count("pk", orm.WithFilter(orm.Q(orm.KV{"account_type": "P"}))),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t,
			[]any{mapInt(res, "regular"), mapInt(res, "gold"), mapInt(res, "platinum")},
			[]any{int64(2), int64(1), int64(3)},
		)

		res2, err := ClientObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"regular":  orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"account_type": "R"}, 1)}, nil, nil)),
			"gold":     orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"account_type": "G"}, 1)}, nil, nil)),
			"platinum": orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"account_type": "P"}, 1)}, nil, nil)),
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t,
			[]any{mapInt(res2, "regular"), mapInt(res2, "gold"), mapInt(res2, "platinum")},
			[]any{int64(2), int64(1), int64(3)},
		)
	})

	runDocTest("test_filter_example", func(t *testing.T, tc *ormtest.TestCase) {
		today := todayUTC()
		aMonthAgo := dateAddDays(today, -30)
		aYearAgo := dateAddDays(today, -365)
		qs := ClientObjects(tc.DB()).Filter(orm.KV{
			"registered_on__lte": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"account_type": "G"}, aMonthAgo),
				orm.NewWhen(orm.KV{"account_type": "P"}, aYearAgo),
			}, nil, nil),
		})
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[string, string]{
			{"Jack Black", "P"},
		}, func(c *Client) pair[string, string] { return pair[string, string]{c.Name, c.AccountType} })
	})

	suite.RunTestCase("CaseDocumentationExamples/test_hash", func(t *testing.T, _ *ormtest.TestCase) {
		e1 := orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"account_type__in": []string{"R", "G"}}, 1)}, 2, orm.NewIntegerField(""))
		e2 := orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"account_type__in": []any{"R", "G"}}, 1)}, 2, orm.NewIntegerField(""))
		e3 := orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"account_type__in": []string{"R", "G"}}, 1)}, 2, nil)
		e4 := orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"account_type__in": []string{"P", "G"}}, 2)}, 1, nil)
		if e1.Hash() != e2.Hash() {
			t.Fatalf("expected e1.Hash() == e2.Hash(), got %d vs %d", e1.Hash(), e2.Hash())
		}
		if e2.Hash() == e3.Hash() {
			t.Fatalf("expected e2.Hash() != e3.Hash()")
		}
		if e1.Hash() == e4.Hash() {
			t.Fatalf("expected e1.Hash() != e4.Hash()")
		}
		if e3.Hash() == e4.Hash() {
			t.Fatalf("expected e3.Hash() != e4.Hash()")
		}
	})

	// CaseWhenTests
	t.Run("CaseWhenTests/test_only_when_arguments", func(t *testing.T) {
		// In Go, NewCase takes []*When so non-When arguments are rejected at compile time.
		c := orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"pk__in": []int{}}, nil)}, nil, nil)
		if len(c.Cases) != 1 {
			t.Fatalf("expected 1 case, got %d", len(c.Cases))
		}
	})

	t.Run("CaseWhenTests/test_invalid_when_constructor_args", func(t *testing.T) {
		for _, w := range []*orm.When{
			orm.NewWhen(nil, nil),
			orm.NewWhen(orm.NewValue(1), nil),
		} {
			if w.Err == nil || !strings.Contains(w.Err.Error(), "When() supports a Q object, a boolean expression, or lookups as a condition.") {
				t.Fatalf("expected invalid condition error, got %v", w.Err)
			}
		}
	})

	t.Run("CaseWhenTests/test_empty_q_object", func(t *testing.T) {
		w := orm.NewWhen(orm.Q(), orm.NewValue(true))
		if w.Err == nil || !strings.Contains(w.Err.Error(), "An empty Q() can't be used as a When() condition.") {
			t.Fatalf("expected empty Q error, got %v", w.Err)
		}
	})
}
