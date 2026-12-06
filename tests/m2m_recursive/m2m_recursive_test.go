package m2m_recursive

import (
	"context"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

// TestRecursiveM2MTests ports Django's RecursiveM2MTests (7 tests).
func TestRecursiveM2MTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	a, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Anne"})
	ormtest.AssertNoError(t, err)
	b, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bill"})
	ormtest.AssertNoError(t, err)
	c, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Chuck"})
	ormtest.AssertNoError(t, err)
	d, err := PersonObjects(db).Create(ctx, orm.KV{"name": "David"})
	ormtest.AssertNoError(t, err)

	aFriends, err := a.Friends(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, aFriends.Add(ctx, b, c))

	dFriends, err := d.Friends(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, dFriends.Add(ctx, a, c))

	tc.RunCtx("RecursiveM2MTests/test_recursive_m2m_all", func(t *testing.T, ctx context.Context, db *conn.DB) {
		cases := []struct {
			person  *Person
			friends []any
		}{
			{a, []any{b, c, d}},
			{b, []any{a}},
			{c, []any{a, d}},
			{d, []any{a, c}},
		}
		for _, tcCase := range cases {
			mgr, err := tcCase.person.Friends(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertQuerySetEqual(t, ctx, mgr.OrderBy("id"), tcCase.friends)
		}
	})

	tc.RunCtx("RecursiveM2MTests/test_recursive_m2m_reverse_add", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bF, err := b.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bF.Add(ctx, a))

		aF, err := a.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, aF.OrderBy("id"), []any{b, c, d})
		ormtest.AssertQuerySetEqual(t, ctx, bF.All(), []any{a})
	})

	tc.RunCtx("RecursiveM2MTests/test_recursive_m2m_remove", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bF, err := b.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bF.Remove(ctx, a))

		aF, err := a.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, aF.OrderBy("id"), []any{c, d})
		ormtest.AssertQuerySetEqual(t, ctx, bF.All(), []any{})
	})

	tc.RunCtx("RecursiveM2MTests/test_recursive_m2m_clear", func(t *testing.T, ctx context.Context, db *conn.DB) {
		aF, err := a.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, aF.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, aF.All(), []any{})

		cF, err := c.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, cF.All(), []any{d})

		dF, err := d.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, dF.All(), []any{c})
	})

	tc.RunCtx("RecursiveM2MTests/test_recursive_m2m_add_via_related_name", func(t *testing.T, ctx context.Context, db *conn.DB) {
		dStalkers, err := d.Stalkers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, dStalkers.Add(ctx, a))

		aIdols, err := a.Idols(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, aIdols.All(), []any{d})

		aStalkers, err := a.Stalkers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, aStalkers.All(), []any{})
	})

	tc.RunCtx("RecursiveM2MTests/test_recursive_m2m_add_in_both_directions", func(t *testing.T, ctx context.Context, db *conn.DB) {
		aIdols, err := a.Idols(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, aIdols.Add(ctx, d))

		dStalkers, err := d.Stalkers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, dStalkers.Add(ctx, a))

		ormtest.AssertQuerySetEqual(t, ctx, aIdols.All(), []any{d})
	})

	tc.RunCtx("RecursiveM2MTests/test_recursive_m2m_related_to_self", func(t *testing.T, ctx context.Context, db *conn.DB) {
		aIdols, err := a.Idols(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, aIdols.Add(ctx, a))
		ormtest.AssertQuerySetEqual(t, ctx, aIdols.All(), []any{a})

		aStalkers, err := a.Stalkers(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, aStalkers.All(), []any{a})
	})
}

// TestRecursiveSymmetricalM2MThroughTests ports Django's RecursiveSymmetricalM2MThroughTests (5 tests).
func TestRecursiveSymmetricalM2MThroughTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	a, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Anne"})
	ormtest.AssertNoError(t, err)
	b, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Bill"})
	ormtest.AssertNoError(t, err)
	c, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Chuck"})
	ormtest.AssertNoError(t, err)
	d, err := PersonObjects(db).Create(ctx, orm.KV{"name": "David"})
	ormtest.AssertNoError(t, err)

	aCols, err := a.Colleagues(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, aCols.Add(ctx, b, c, orm.WithThroughDefaults(orm.KV{
		"first_meet": types.NewDate(2013, 1, 5),
	})))

	dCols, err := d.Colleagues(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, dCols.Add(ctx, a, c, orm.WithThroughDefaults(orm.KV{
		"first_meet": types.NewDate(2015, 6, 15),
	})))

	tc.RunCtx("RecursiveSymmetricalM2MThroughTests/test_recursive_m2m_all", func(t *testing.T, ctx context.Context, db *conn.DB) {
		cases := []struct {
			person     *Person
			colleagues []any
		}{
			{a, []any{b, c, d}},
			{b, []any{a}},
			{c, []any{a, d}},
			{d, []any{a, c}},
		}
		for _, tcCase := range cases {
			mgr, err := tcCase.person.Colleagues(db)
			ormtest.AssertNoError(t, err)
			ormtest.AssertQuerySetEqual(t, ctx, mgr.OrderBy("id"), tcCase.colleagues)
		}
	})

	tc.RunCtx("RecursiveSymmetricalM2MThroughTests/test_recursive_m2m_reverse_add", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bC, err := b.Colleagues(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bC.Add(ctx, a, orm.WithThroughDefaults(orm.KV{
			"first_meet": types.NewDate(2013, 1, 5),
		})))

		aC, err := a.Colleagues(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, aC.All(), []any{b, c, d}, false)
		ormtest.AssertQuerySetEqual(t, ctx, bC.All(), []any{a})
	})

	tc.RunCtx("RecursiveSymmetricalM2MThroughTests/test_recursive_m2m_remove", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bC, err := b.Colleagues(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, bC.Remove(ctx, a))

		aC, err := a.Colleagues(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, aC.OrderBy("id"), []any{c, d})
		ormtest.AssertQuerySetEqual(t, ctx, bC.All(), []any{})
	})

	tc.RunCtx("RecursiveSymmetricalM2MThroughTests/test_recursive_m2m_clear", func(t *testing.T, ctx context.Context, db *conn.DB) {
		aC, err := a.Colleagues(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, aC.Clear(ctx))

		aF, err := a.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, aF.All(), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, aC.All(), []any{})

		cC, err := c.Colleagues(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, cC.All(), []any{d})

		dC, err := d.Colleagues(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, dC.All(), []any{c})
	})

	tc.RunCtx("RecursiveSymmetricalM2MThroughTests/test_recursive_m2m_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		cC, err := c.Colleagues(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, cC.Set(ctx, []any{b, d}, orm.WithSetThroughDefaults(orm.KV{
			"first_meet": types.NewDate(2013, 1, 5),
		})))
		ormtest.AssertQuerySetEqual(t, ctx, cC.OrderBy("name"), []any{b, d})

		aC, err := a.Colleagues(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, aC.OrderBy("name"), []any{b, d})
	})
}
