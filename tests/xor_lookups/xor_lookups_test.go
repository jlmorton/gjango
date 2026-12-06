package xor_lookups

import (
	"context"
	"testing"

	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestXorLookupsTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{NumberMeta},
	})

	ctx := context.Background()
	numbers := make([]*Number, 10)
	for i := 0; i < 10; i++ {
		n, err := NumberObjects(suite.DB()).Create(ctx, orm.KV{"num": i})
		ormtest.AssertNoError(t, err)
		numbers[i] = n
	}

	toAny := func(items ...*Number) []any {
		out := make([]any, len(items))
		for i, item := range items {
			out[i] = item
		}
		return out
	}

	suite.RunTestCase("XorLookupsTests/test_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		expected := toAny(append(append([]*Number{}, numbers[:3]...), numbers[8:]...)...)

		ormtest.AssertQuerySetEqual(
			t, ctx,
			NumberObjects(db).Filter(orm.KV{"num__lte": 7}).Xor(NumberObjects(db).Filter(orm.KV{"num__gte": 3})),
			expected,
			false,
		)
		ormtest.AssertQuerySetEqual(
			t, ctx,
			NumberObjects(db).Filter(orm.Xor(orm.KV{"num__lte": 7}, orm.KV{"num__gte": 3})),
			expected,
			false,
		)
	})

	suite.RunTestCase("XorLookupsTests/test_filter_multiple", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		qs := NumberObjects(db).Filter(
			orm.Xor(
				orm.KV{"num__gte": 1},
				orm.KV{"num__gte": 3},
				orm.KV{"num__gte": 5},
				orm.KV{"num__gte": 7},
				orm.KV{"num__gte": 9},
			),
		)
		expectedModels := toAny(append(append(append([]*Number{}, numbers[1:3]...), numbers[5:7]...), numbers[9:]...)...)
		ormtest.AssertQuerySetEqual(t, ctx, qs, expectedModels, false)

		gotNums, err := qs.ValuesListFlat(ctx, "num")
		ormtest.AssertNoError(t, err)
		var expectedNums []any
		for i := 0; i < 10; i++ {
			c := 0
			for _, thresh := range []int{1, 3, 5, 7, 9} {
				if i >= thresh {
					c++
				}
			}
			if c%2 == 1 {
				expectedNums = append(expectedNums, int64(i))
			}
		}
		ormtest.AssertValuesEqual(t, gotNums, expectedNums, false)
	})

	suite.RunTestCase("XorLookupsTests/test_filter_negated", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		exp1 := toAny(append(append([]*Number{}, numbers[:3]...), numbers[8:]...)...)
		ormtest.AssertQuerySetEqual(
			t, ctx,
			NumberObjects(db).Filter(orm.Xor(orm.Q(orm.KV{"num__lte": 7}), orm.Not(orm.KV{"num__lt": 3}))),
			exp1,
			false,
		)
		ormtest.AssertQuerySetEqual(
			t, ctx,
			NumberObjects(db).Filter(orm.Xor(orm.Not(orm.KV{"num__gt": 7}), orm.Not(orm.KV{"num__lt": 3}))),
			exp1,
			false,
		)

		exp2 := toAny(append([]*Number{numbers[2]}, numbers[8:]...)...)
		ormtest.AssertQuerySetEqual(
			t, ctx,
			NumberObjects(db).Filter(orm.Xor(orm.Q(orm.KV{"num__lte": 7}), orm.Not(orm.KV{"num__lt": 3}), orm.Q(orm.KV{"num__lte": 1}))),
			exp2,
			false,
		)

		exp3 := toAny(append(append([]*Number{}, numbers[:2]...), numbers[3:8]...)...)
		ormtest.AssertQuerySetEqual(
			t, ctx,
			NumberObjects(db).Filter(orm.Not(orm.Xor(orm.Q(orm.KV{"num__lte": 7}), orm.Not(orm.KV{"num__lt": 3}), orm.Q(orm.KV{"num__lte": 1})))),
			exp3,
			false,
		)
	})

	suite.RunTestCase("XorLookupsTests/test_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		ormtest.AssertQuerySetEqual(
			t, ctx,
			NumberObjects(db).Exclude(orm.Xor(orm.KV{"num__lte": 7}, orm.KV{"num__gte": 3})),
			toAny(numbers[3:8]...),
			false,
		)
	})

	suite.RunTestCase("XorLookupsTests/test_stages", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		numsQS := NumberObjects(db).All()
		ormtest.AssertQuerySetEqual(
			t, ctx,
			numsQS.Filter(orm.KV{"num__gte": 0}).Xor(numsQS.Filter(orm.KV{"num__lte": 11})),
			[]any{},
		)
		ormtest.AssertQuerySetEqual(
			t, ctx,
			numsQS.Filter(orm.KV{"num__gt": 0}).Xor(numsQS.Filter(orm.KV{"num__lt": 11})),
			[]any{numbers[0]},
		)
	})

	suite.RunTestCase("XorLookupsTests/test_pk_q", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		ormtest.AssertQuerySetEqual(
			t, ctx,
			NumberObjects(db).Filter(orm.Xor(orm.KV{"pk": numbers[0].PK()}, orm.KV{"pk": numbers[1].PK()})),
			toAny(numbers[:2]...),
			false,
		)
	})

	suite.RunTestCase("XorLookupsTests/test_empty_in", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		ormtest.AssertQuerySetEqual(
			t, ctx,
			NumberObjects(db).Filter(orm.Xor(orm.KV{"pk__in": []any{}}, orm.KV{"num__gte": 5})),
			toAny(numbers[5:]...),
			false,
		)
	})
}
