package or_lookups

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func dt(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func headline(a *Article) string {
	return a.Headline
}

func TestOrLookupsTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{ArticleMeta},
	})

	ctx := context.Background()
	a1Obj, err := ArticleObjects(suite.DB()).Create(ctx, orm.KV{
		"headline": "Hello",
		"pub_date": dt(2005, 11, 27),
	})
	ormtest.AssertNoError(t, err)
	a1 := a1Obj.PK()

	a2Obj, err := ArticleObjects(suite.DB()).Create(ctx, orm.KV{
		"headline": "Goodbye",
		"pub_date": dt(2005, 11, 28),
	})
	ormtest.AssertNoError(t, err)
	a2 := a2Obj.PK()

	a3Obj, err := ArticleObjects(suite.DB()).Create(ctx, orm.KV{
		"headline": "Hello and goodbye",
		"pub_date": dt(2005, 11, 29),
	})
	ormtest.AssertNoError(t, err)
	a3 := a3Obj.PK()

	suite.RunTestCase("OrLookupsTests/test_filter_or", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		expected := []string{"Hello", "Goodbye", "Hello and goodbye"}

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.KV{"headline__startswith": "Hello"}).Or(
				ArticleObjects(db).Filter(orm.KV{"headline__startswith": "Goodbye"}),
			),
			expected, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.KV{"headline__contains": "Hello"}).Or(
				ArticleObjects(db).Filter(orm.KV{"headline__contains": "bye"}),
			),
			expected, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.KV{"headline__iexact": "Hello"}).Or(
				ArticleObjects(db).Filter(orm.KV{"headline__contains": "ood"}),
			),
			expected, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(
				orm.Or(orm.KV{"headline__startswith": "Hello"}, orm.KV{"headline__startswith": "Goodbye"}),
			),
			expected, headline,
		)
	})

	suite.RunTestCase("OrLookupsTests/test_stages", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		articles := ArticleObjects(db).All()

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			articles.Filter(orm.KV{"headline__startswith": "Hello"}).And(
				articles.Filter(orm.KV{"headline__startswith": "Goodbye"}),
			),
			[]string{}, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			articles.Filter(orm.KV{"headline__startswith": "Hello"}).And(
				articles.Filter(orm.KV{"headline__contains": "bye"}),
			),
			[]string{"Hello and goodbye"}, headline,
		)
	})

	suite.RunTestCase("OrLookupsTests/test_pk_q", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.Or(orm.KV{"pk": a1}, orm.KV{"pk": a2})),
			[]string{"Hello", "Goodbye"}, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.Or(orm.KV{"pk": a1}, orm.KV{"pk": a2}, orm.KV{"pk": a3})),
			[]string{"Hello", "Goodbye", "Hello and goodbye"}, headline,
		)
	})

	suite.RunTestCase("OrLookupsTests/test_pk_in", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		expected := []string{"Hello", "Goodbye", "Hello and goodbye"}

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.KV{"pk__in": []any{a1, a2, a3}}),
			expected, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.KV{"pk__in": [3]any{a1, a2, a3}}),
			expected, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.KV{"pk__in": []any{a1, a2, a3, 40000}}),
			expected, headline,
		)
	})

	suite.RunTestCase("OrLookupsTests/test_q_repr", func(t *testing.T, tc *ormtest.TestCase) {
		art := NewArticle()
		art.Headline = "Foö"

		orExpr := orm.Q(orm.KV{"baz": art})
		if got := orExpr.String(); got != "<Q: (AND: ('baz', <Article: Foö>))>" {
			t.Fatalf("got %q, want %q", got, "<Q: (AND: ('baz', <Article: Foö>))>")
		}

		negatedOr := orm.Not(orm.KV{"baz": art})
		if got := negatedOr.String(); got != "<Q: (NOT (AND: ('baz', <Article: Foö>)))>" {
			t.Fatalf("got %q, want %q", got, "<Q: (NOT (AND: ('baz', <Article: Foö>)))>")
		}
	})

	suite.RunTestCase("OrLookupsTests/test_q_negated", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.Or(orm.Q(orm.KV{"pk": a1}), orm.Not(orm.KV{"pk": a2}))),
			[]string{"Hello", "Hello and goodbye"}, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.And(orm.Not(orm.KV{"pk": a1}), orm.Not(orm.KV{"pk": a2}))),
			[]string{"Hello and goodbye"}, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(
				orm.And(
					orm.Q(orm.KV{"pk": a1}),
					orm.Or(orm.Not(orm.KV{"pk": a2}), orm.Q(orm.KV{"pk": a3})),
				),
			),
			[]string{"Hello"}, headline,
		)
	})

	suite.RunTestCase("OrLookupsTests/test_complex_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).ComplexFilter(orm.KV{"pk": a1}),
			[]string{"Hello"}, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).ComplexFilter(orm.Or(orm.KV{"pk": a1}, orm.KV{"pk": a2})),
			[]string{"Hello", "Goodbye"}, headline,
		)
	})

	suite.RunTestCase("OrLookupsTests/test_empty_in", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.KV{"pk__in": []any{}}),
			[]string{}, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.Or(orm.KV{"pk__in": []any{}}, orm.KV{"headline__icontains": "goodbye"})),
			[]string{"Goodbye", "Hello and goodbye"}, headline,
		)
	})

	suite.RunTestCase("OrLookupsTests/test_q_and", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.Q(orm.KV{"headline__startswith": "Hello"}), orm.Q(orm.KV{"headline__contains": "bye"})),
			[]string{"Hello and goodbye"}, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.Q(orm.KV{"headline__contains": "bye"}), orm.KV{"headline__startswith": "Hello"}),
			[]string{"Hello and goodbye"}, headline,
		)

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Filter(orm.And(orm.Q(orm.KV{"headline__startswith": "Hello"}), orm.Q(orm.KV{"headline__startswith": "Goodbye"}))),
			[]string{}, headline,
		)
	})

	suite.RunTestCase("OrLookupsTests/test_q_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			ArticleObjects(db).Exclude(orm.Q(orm.KV{"headline__startswith": "Hello"})),
			[]string{"Goodbye"}, headline,
		)
	})

	suite.RunTestCase("OrLookupsTests/test_other_arg_queries", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		got, err := ArticleObjects(db).Get(ctx, orm.Q(orm.KV{"headline__startswith": "Hello"}), orm.Q(orm.KV{"headline__contains": "bye"}))
		ormtest.AssertNoError(t, err)
		if got.Headline != "Hello and goodbye" {
			t.Fatalf("got %q, want %q", got.Headline, "Hello and goodbye")
		}

		cnt, err := ArticleObjects(db).Filter(orm.Or(orm.KV{"headline__startswith": "Hello"}, orm.KV{"headline__contains": "bye"})).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("got count %d, want 3", cnt)
		}

		vals, err := ArticleObjects(db).Filter(orm.Q(orm.KV{"headline__startswith": "Hello"}), orm.Q(orm.KV{"headline__contains": "bye"})).Values(ctx)
		ormtest.AssertNoError(t, err)
		expectedVals := []map[string]any{
			{
				"headline": "Hello and goodbye",
				"id":       a3,
				"pub_date": dt(2005, 11, 29),
			},
		}
		if !reflect.DeepEqual(vals, expectedVals) {
			t.Fatalf("values mismatch:\n got: %#v\nwant: %#v", vals, expectedVals)
		}

		bulk, err := ArticleObjects(db).Filter(orm.Q(orm.KV{"headline__startswith": "Hello"})).InBulk(ctx, []any{a1, a2})
		ormtest.AssertNoError(t, err)
		a1Got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a1})
		ormtest.AssertNoError(t, err)
		if len(bulk) != 1 || !orm.Equal(bulk[a1], a1Got) {
			t.Fatalf("in_bulk mismatch: got %#v, want {%v: %v}", bulk, a1, a1Got)
		}
	})
}
