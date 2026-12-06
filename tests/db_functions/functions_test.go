package db_functions

import (
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestFunctions(t *testing.T) {
	suite := newDBFunctionsSuite(t)

	suite.RunTestCase("FunctionTests/test_nested_function_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda Simpson", "alias": "ronny"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).OrderBy(orm.Length(orm.Coalesce("alias", "name")))
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors, []string{"Rhonda Simpson", "John Smith"}, func(a *Author) string { return a.Name })

		authorsDesc := AuthorObjects(db).OrderBy(orm.Length(orm.Coalesce("alias", "name")).Desc())
		ormtest.AssertQuerySetEqualTransform(t, ctx, authorsDesc, []string{"John Smith", "Rhonda Simpson"}, func(a *Author) string { return a.Name })
	})

	suite.RunTestCase("FunctionTests/test_func_transform_bilateral", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		registerMetaTransform(t, AuthorMeta, map[string]bool{"CharField": true}, "upper", func(lhs orm.Expression) *orm.Transform {
			return orm.NewFuncTransform("upper", lhs, true, func(e any) *orm.Func { return orm.Upper(e) })
		})

		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Filter(orm.KV{"name__upper__exact": "john smith"}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors, []string{"John Smith"}, func(a *Author) string { return a.Name })
	})

	suite.RunTestCase("FunctionTests/test_func_transform_bilateral_multivalue", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		registerMetaTransform(t, AuthorMeta, map[string]bool{"CharField": true}, "upper", func(lhs orm.Expression) *orm.Transform {
			return orm.NewFuncTransform("upper", lhs, true, func(e any) *orm.Func { return orm.Upper(e) })
		})

		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "smithj"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		authors := AuthorObjects(db).Filter(orm.KV{"name__upper__in": []string{"john smith", "rhonda"}}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors, []string{"John Smith", "Rhonda"}, func(a *Author) string { return a.Name })
	})

	suite.RunTestCase("FunctionTests/test_function_as_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		_, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "John Smith", "alias": "SMITHJ"})
		ormtest.AssertNoError(t, err)
		_, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Rhonda"})
		ormtest.AssertNoError(t, err)

		matched := AuthorObjects(db).Filter(orm.KV{"alias": orm.Upper(orm.NewValue("smithj"))})
		ormtest.AssertQuerySetEqualTransform(t, ctx, matched, []string{"John Smith"}, func(a *Author) string { return a.Name })

		excluded := AuthorObjects(db).Exclude(orm.KV{"alias": orm.Upper(orm.NewValue("smithj"))})
		ormtest.AssertQuerySetEqualTransform(t, ctx, excluded, []string{"Rhonda"}, func(a *Author) string { return a.Name })
	})
}

func TestWindowValidation(t *testing.T) {
	t.Run("ValidationTests/test_nth_negative_nth_value", func(t *testing.T) {
		f := orm.NthValue("salary", -1)
		ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
		assertErrorContains(t, f.Err, "NthValue requires a positive integer as for nth")
	})

	t.Run("ValidationTests/test_nth_null_expression", func(t *testing.T) {
		f := orm.NthValue(nil)
		ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
		assertErrorContains(t, f.Err, "NthValue requires a non-null source expression")
	})

	t.Run("ValidationTests/test_lag_negative_offset", func(t *testing.T) {
		f := orm.Lag("salary", -1)
		ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
		assertErrorContains(t, f.Err, "Lag requires a positive integer for the offset")
	})

	t.Run("ValidationTests/test_lead_negative_offset", func(t *testing.T) {
		f := orm.Lead("salary", -1)
		ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
		assertErrorContains(t, f.Err, "Lead requires a positive integer for the offset")
	})

	t.Run("ValidationTests/test_null_source_lead", func(t *testing.T) {
		f := orm.Lead(nil)
		ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
		assertErrorContains(t, f.Err, "Lead requires a non-null source expression")
	})

	t.Run("ValidationTests/test_null_source_lag", func(t *testing.T) {
		f := orm.Lag(nil)
		ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
		assertErrorContains(t, f.Err, "Lag requires a non-null source expression")
	})

	t.Run("ValidationTests/test_negative_num_buckets_ntile", func(t *testing.T) {
		f := orm.Ntile(-1)
		ormtest.AssertErrorIs(t, f.Err, dberr.ErrFieldError)
		assertErrorContains(t, f.Err, "num_buckets must be greater than 0")
	})
}
