package queries

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func assertQueriesErrContains(t testing.TB, err error, substr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", substr)
	}
	if !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error containing %q, got %q", substr, err.Error())
	}
}

func assertQueriesEqual[V comparable](t testing.TB, got, want V) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestQueriesIdiomsAndExclude(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	// 1. QuerySetSupportsPythonIdioms (13 tests)
	seedIdioms := func(t *testing.T, ctx context.Context, db *conn.DB) []*Article {
		t.Helper()
		someDate := time.Date(2014, 5, 16, 12, 1, 0, 0, time.UTC)
		articles := make([]*Article, 0, 7)
		for i := 1; i <= 7; i++ {
			a := &Article{Name: fmt.Sprintf("Article %d", i), Created: someDate}
			ormtest.AssertNoError(t, a.Save(ctx, db))
			articles = append(articles, a)
		}
		return articles
	}
	articleName := func(a *Article) string { return a.Name }

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_can_get_items_using_index_and_slice_notation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		articles := seedIdioms(t, ctx, db)
		first, err := ArticleObjects(db).OrderBy("name").Slice(0, 1).Get(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, first.Name, "Article 1")

		ormtest.AssertQuerySetEqualTransform(t, ctx, ArticleObjects(db).OrderBy("name").Slice(1, 3), []string{articles[1].Name, articles[2].Name}, articleName)
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_slicing_with_steps_can_be_used", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		articles := seedIdioms(t, ctx, db)
		rows, err := ArticleObjects(db).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var stepped []string
		for i := 0; i < len(rows); i += 2 {
			stepped = append(stepped, rows[i].Name)
		}
		assertQueriesEqual(t, len(stepped), 4)
		assertQueriesEqual(t, stepped[0], articles[0].Name)
		assertQueriesEqual(t, stepped[1], articles[2].Name)
		assertQueriesEqual(t, stepped[2], articles[4].Name)
		assertQueriesEqual(t, stepped[3], articles[6].Name)
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_slicing_without_step_is_lazy", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedIdioms(t, ctx, db)
		ormtest.AssertNumQueries(t, db, 0, func() {
			_ = ArticleObjects(db).OrderBy("name").Slice(0, 5)
		})
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_slicing_with_tests_is_not_lazy", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedIdioms(t, ctx, db)
		ormtest.AssertNumQueries(t, db, 1, func() {
			rows, err := ArticleObjects(db).OrderBy("name").Slice(0, 5).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			var stepped []*Article
			for i := 0; i < len(rows); i += 3 {
				stepped = append(stepped, rows[i])
			}
			assertQueriesEqual(t, len(stepped), 2)
		})
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_slicing_can_slice_again_after_slicing", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		articles := seedIdioms(t, ctx, db)
		ordered := func() *orm.QuerySet[*Article] { return ArticleObjects(db).OrderBy("name") }
		ormtest.AssertQuerySetEqualTransform(t, ctx, ordered().Slice(0, 5).Slice(0, 2), []string{articles[0].Name, articles[1].Name}, articleName)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ordered().Slice(0, 5).Slice(4, -1), []string{articles[4].Name}, articleName)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ordered().Slice(0, 5).Slice(5, -1), []string{}, articleName)

		ormtest.AssertQuerySetEqualTransform(t, ctx, ordered().Slice(2, -1).Slice(0, 2), []string{articles[2].Name, articles[3].Name}, articleName)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ordered().Slice(2, -1).Slice(0, 2), []string{articles[2].Name, articles[3].Name}, articleName)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ordered().Slice(2, -1).Slice(2, 3), []string{articles[4].Name}, articleName)

		ormtest.AssertQuerySetEqualTransform(t, ctx, ordered().Slice(5, -1), []string{articles[5].Name, articles[6].Name}, articleName)
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_slicing_cannot_filter_queryset_once_sliced", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		err := ArticleObjects(db).Slice(0, 5).Filter(orm.KV{"id": 1}).Err()
		assertQueriesErrContains(t, err, "Cannot filter a query once a slice has been taken.")
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_slicing_cannot_reorder_queryset_once_sliced", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		err := ArticleObjects(db).Slice(0, 5).OrderBy("id").Err()
		assertQueriesErrContains(t, err, "Cannot reorder a query once a slice has been taken.")
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_slicing_cannot_combine_queries_once_sliced", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		err := ArticleObjects(db).Slice(0, 1).And(ArticleObjects(db).Slice(4, 5)).Err()
		assertQueriesErrContains(t, err, "Cannot combine queries once a slice has been taken.")
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_slicing_negative_indexing_not_supported_for_single_element", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		err := ArticleObjects(db).Slice(-1, 0).Err()
		assertQueriesErrContains(t, err, "Negative indexing is not supported.")
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_slicing_negative_indexing_not_supported_for_range", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		assertQueriesErrContains(t, ArticleObjects(db).Limit(-5).Err(), "Limit cannot be negative.")
		assertQueriesErrContains(t, ArticleObjects(db).Slice(-1, -1).Err(), "Negative indexing is not supported.")
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_invalid_index", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		assertQueriesErrContains(t, ArticleObjects(db).Offset(-1).Err(), "Offset cannot be negative.")
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_can_get_number_of_items_in_queryset_using_standard_len", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedIdioms(t, ctx, db)
		rows, err := ArticleObjects(db).Filter(orm.KV{"name__exact": "Article 1"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(rows), 1)
	})

	suite.RunTestCase("QuerySetSupportsPythonIdioms/test_can_combine_queries_using_and_and_or_operators", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		articles := seedIdioms(t, ctx, db)
		s1 := ArticleObjects(db).Filter(orm.KV{"name__exact": "Article 1"})
		s2 := ArticleObjects(db).Filter(orm.KV{"name__exact": "Article 2"})
		ormtest.AssertQuerySetEqualTransform(t, ctx, s1.Or(s2).OrderBy("name"), []string{articles[0].Name, articles[1].Name}, articleName)
		ormtest.AssertQuerySetEqualTransform(t, ctx, s1.And(s2), []string{}, articleName)
	})

	// 2. WeirdQuerysetSlicingTests (5 tests)
	seedWeirdSlicing := func(t *testing.T, ctx context.Context, db *conn.DB) {
		t.Helper()
		ormtest.AssertNoError(t, (&Number{Num: 1}).Save(ctx, db))
		ormtest.AssertNoError(t, (&Number{Num: 2}).Save(ctx, db))
		now := time.Now().UTC()
		for _, n := range []string{"one", "two", "three", "four"} {
			ormtest.AssertNoError(t, (&Article{Name: n, Created: now}).Save(ctx, db))
		}
		food := &Food{Name: "spam"}
		ormtest.AssertNoError(t, food.Save(ctx, db))
		e := &Eaten{Meal: "spam with eggs"}
		e.SetFood(food)
		ormtest.AssertNoError(t, e.Save(ctx, db))
	}

	suite.RunTestCase("WeirdQuerysetSlicingTests/test_tickets_7698_10202", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedWeirdSlicing(t, ctx, db)
		rows1, err := ArticleObjects(db).Slice(0, 0).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(rows1), 0)

		rows2, err := ArticleObjects(db).Slice(0, 0).Slice(0, 10).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(rows2), 0)

		cnt, err := ArticleObjects(db).Slice(0, 0).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, cnt, int64(0))

		_, err = ArticleObjects(db).Slice(0, 0).Latest(ctx, "created")
		assertQueriesErrContains(t, err, "Cannot change a query once a slice has been taken.")
	})

	suite.RunTestCase("WeirdQuerysetSlicingTests/test_empty_resultset_sql", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedWeirdSlicing(t, ctx, db)
		ormtest.AssertNumQueries(t, db, 0, func() {
			rows, err := NumberObjects(db).Slice(1, 1).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertQueriesEqual(t, len(rows), 0)
		})
	})

	suite.RunTestCase("WeirdQuerysetSlicingTests/test_empty_sliced_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedWeirdSlicing(t, ctx, db)
		cnt, err := EatenObjects(db).Filter(orm.KV{"food__in": FoodObjects(db).Slice(0, 0)}).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, cnt, int64(0))
	})

	suite.RunTestCase("WeirdQuerysetSlicingTests/test_empty_sliced_subquery_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedWeirdSlicing(t, ctx, db)
		cnt, err := EatenObjects(db).Exclude(orm.KV{"food__in": FoodObjects(db).Slice(0, 0)}).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, cnt, int64(1))
	})

	suite.RunTestCase("WeirdQuerysetSlicingTests/test_zero_length_values_slicing", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedWeirdSlicing(t, ctx, db)
		n := int64(42)
		ormtest.AssertNumQueries(t, db, 0, func() {
			m, err := ArticleObjects(db).ValuesQuery().Slice(n, n).Maps(ctx)
			ormtest.AssertNoError(t, err)
			assertQueriesEqual(t, len(m), 0)

			r, err := ArticleObjects(db).ValuesListQuery().Slice(n, n).Rows(ctx)
			ormtest.AssertNoError(t, err)
			assertQueriesEqual(t, len(r), 0)
		})
	})

	// 3. EscapingTests (1 test)
	suite.RunTestCase("EscapingTests/test_ticket_7302", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ra := &ReservedName{Name: "a", Order: 42}
		rb := &ReservedName{Name: "b", Order: 37}
		ormtest.AssertNoError(t, ra.Save(ctx, db))
		ormtest.AssertNoError(t, rb.Save(ctx, db))

		rnID := func(r *ReservedName) int64 { return r.ID }
		ormtest.AssertQuerySetEqualTransform(t, ctx, ReservedNameObjects(db).OrderBy("order"), []int64{rb.ID, ra.ID}, rnID)
		ormtest.AssertQuerySetEqualTransform(
			t, ctx, ReservedNameObjects(db).ExtraOpts(orm.ExtraArgs{
				Select:  map[string]string{"stuff": "name"},
				OrderBy: []string{"order", "stuff"},
			}),
			[]int64{rb.ID, ra.ID}, rnID,
		)
	})

	// 4. ToFieldTests (8 tests)
	eatenID := func(e *Eaten) int64 { return e.ID }
	foodName := func(f *Food) string { return f.Name }

	suite.RunTestCase("ToFieldTests/test_in_query", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		apple := &Food{Name: "apple"}
		pear := &Food{Name: "pear"}
		ormtest.AssertNoError(t, apple.Save(ctx, db))
		ormtest.AssertNoError(t, pear.Save(ctx, db))
		lunch := &Eaten{Meal: "lunch"}
		lunch.SetFood(apple)
		dinner := &Eaten{Meal: "dinner"}
		dinner.SetFood(pear)
		ormtest.AssertNoError(t, lunch.Save(ctx, db))
		ormtest.AssertNoError(t, dinner.Save(ctx, db))

		ormtest.AssertQuerySetEqualTransform(t, ctx, EatenObjects(db).Filter(orm.KV{"food__in": []*Food{apple, pear}}), []int64{lunch.ID, dinner.ID}, eatenID, false)
	})

	suite.RunTestCase("ToFieldTests/test_in_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		apple := &Food{Name: "apple"}
		ormtest.AssertNoError(t, apple.Save(ctx, db))
		lunch := &Eaten{Meal: "lunch"}
		lunch.SetFood(apple)
		ormtest.AssertNoError(t, lunch.Save(ctx, db))

		ormtest.AssertQuerySetEqualTransform(t, ctx, EatenObjects(db).Filter(orm.KV{"food__in": FoodObjects(db).Filter(orm.KV{"name": "apple"})}), []int64{lunch.ID}, eatenID, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, EatenObjects(db).Filter(orm.KV{"food__in": FoodObjects(db).Filter(orm.KV{"name": "apple"}).ValuesQuery("eaten__meal")}), []int64{}, eatenID, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, FoodObjects(db).Filter(orm.KV{"eaten__in": EatenObjects(db).Filter(orm.KV{"meal": "lunch"})}), []string{apple.Name}, foodName, false)
	})

	suite.RunTestCase("ToFieldTests/test_nested_in_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		extra := &ExtraInfo{}
		ormtest.AssertNoError(t, extra.Save(ctx, db))
		author := &Author{Num: 42}
		author.SetExtra(extra)
		ormtest.AssertNoError(t, author.Save(ctx, db))
		report := &Report{}
		report.SetCreator(author)
		ormtest.AssertNoError(t, report.Save(ctx, db))
		comment := &ReportComment{}
		comment.SetReport(report)
		ormtest.AssertNoError(t, comment.Save(ctx, db))

		authorMgr, err := extra.AuthorSet(db)
		ormtest.AssertNoError(t, err)
		comments := ReportCommentObjects(db).Filter(orm.KV{
			"report__in": ReportObjects(db).Filter(orm.KV{
				"creator__in": authorMgr.All(),
			}),
		})
		ormtest.AssertQuerySetEqualTransform(t, ctx, comments, []int64{comment.ID}, func(rc *ReportComment) int64 { return rc.ID })
	})

	suite.RunTestCase("ToFieldTests/test_reverse_in", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		apple := &Food{Name: "apple"}
		pear := &Food{Name: "pear"}
		ormtest.AssertNoError(t, apple.Save(ctx, db))
		ormtest.AssertNoError(t, pear.Save(ctx, db))
		la := &Eaten{Meal: "lunch"}
		la.SetFood(apple)
		lp := &Eaten{Meal: "dinner"}
		lp.SetFood(pear)
		ormtest.AssertNoError(t, la.Save(ctx, db))
		ormtest.AssertNoError(t, lp.Save(ctx, db))

		ormtest.AssertQuerySetEqualTransform(t, ctx, FoodObjects(db).Filter(orm.KV{"eaten__in": []*Eaten{la, lp}}), []string{apple.Name, pear.Name}, foodName, false)
	})

	suite.RunTestCase("ToFieldTests/test_single_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		apple := &Food{Name: "apple"}
		ormtest.AssertNoError(t, apple.Save(ctx, db))
		lunch := &Eaten{Meal: "lunch"}
		lunch.SetFood(apple)
		dinner := &Eaten{Meal: "dinner"}
		dinner.SetFood(apple)
		ormtest.AssertNoError(t, lunch.Save(ctx, db))
		ormtest.AssertNoError(t, dinner.Save(ctx, db))

		ormtest.AssertQuerySetEqualTransform(t, ctx, EatenObjects(db).Filter(orm.KV{"food": apple}), []int64{lunch.ID, dinner.ID}, eatenID, false)
	})

	suite.RunTestCase("ToFieldTests/test_single_object_reverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		apple := &Food{Name: "apple"}
		ormtest.AssertNoError(t, apple.Save(ctx, db))
		lunch := &Eaten{Meal: "lunch"}
		lunch.SetFood(apple)
		ormtest.AssertNoError(t, lunch.Save(ctx, db))

		ormtest.AssertQuerySetEqualTransform(t, ctx, FoodObjects(db).Filter(orm.KV{"eaten": lunch}), []string{apple.Name}, foodName, false)
	})

	suite.RunTestCase("ToFieldTests/test_recursive_fk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n1 := &Node{Num: 42}
		ormtest.AssertNoError(t, n1.Save(ctx, db))
		n2 := &Node{Num: 1}
		n2.SetParent(n1)
		ormtest.AssertNoError(t, n2.Save(ctx, db))

		ormtest.AssertQuerySetEqualTransform(t, ctx, NodeObjects(db).Filter(orm.KV{"parent": n1}), []int64{n2.ID}, func(n *Node) int64 { return n.ID })
	})

	suite.RunTestCase("ToFieldTests/test_recursive_fk_reverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n1 := &Node{Num: 42}
		ormtest.AssertNoError(t, n1.Save(ctx, db))
		n2 := &Node{Num: 1}
		n2.SetParent(n1)
		ormtest.AssertNoError(t, n2.Save(ctx, db))

		ormtest.AssertQuerySetEqualTransform(t, ctx, NodeObjects(db).Filter(orm.KV{"node": n2}), []int64{n1.ID}, func(n *Node) int64 { return n.ID })
	})

	// 5. IsNullTests (2 tests)
	suite.RunTestCase("IsNullTests/test_primary_key", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		custom := &CustomPk{Name: "pk"}
		ormtest.AssertNoError(t, custom.Save(ctx, db))
		nullRel := &Related{}
		ormtest.AssertNoError(t, nullRel.Save(ctx, db))
		notnullRel := &Related{}
		notnullRel.SetCustom(custom)
		ormtest.AssertNoError(t, notnullRel.Save(ctx, db))

		idFn := func(r *Related) int64 { return r.ID }
		ormtest.AssertQuerySetEqualTransform(t, ctx, RelatedObjects(db).Filter(orm.KV{"custom__isnull": false}), []int64{notnullRel.ID}, idFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, RelatedObjects(db).Filter(orm.KV{"custom__isnull": true}), []int64{nullRel.ID}, idFn)
	})

	suite.RunTestCase("IsNullTests/test_to_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		apple := &Food{Name: "apple"}
		ormtest.AssertNoError(t, apple.Save(ctx, db))
		e1 := &Eaten{Meal: "lunch"}
		e1.SetFood(apple)
		ormtest.AssertNoError(t, e1.Save(ctx, db))
		e2 := &Eaten{Meal: "lunch"}
		ormtest.AssertNoError(t, e2.Save(ctx, db))

		idFn := func(e *Eaten) int64 { return e.ID }
		ormtest.AssertQuerySetEqualTransform(t, ctx, EatenObjects(db).Filter(orm.KV{"food__isnull": false}), []int64{e1.ID}, idFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, EatenObjects(db).Filter(orm.KV{"food__isnull": true}), []int64{e2.ID}, idFn)
	})

	// 6. ConditionalTests (3 tests)
	seedConditional := func(t *testing.T, ctx context.Context, db *conn.DB) {
		t.Helper()
		generic := &NamedCategory{Name: "Generic"}
		ormtest.AssertNoError(t, generic.Save(ctx, db))
		t1 := &Tag{Name: "t1"}
		t1.SetCategory(generic)
		ormtest.AssertNoError(t, t1.Save(ctx, db))
		t2 := &Tag{Name: "t2"}
		t2.SetParent(t1)
		t2.SetCategory(generic)
		ormtest.AssertNoError(t, t2.Save(ctx, db))
		t3 := &Tag{Name: "t3"}
		t3.SetParent(t1)
		ormtest.AssertNoError(t, t3.Save(ctx, db))
		t4 := &Tag{Name: "t4"}
		t4.SetParent(t3)
		ormtest.AssertNoError(t, t4.Save(ctx, db))
		t5 := &Tag{Name: "t5"}
		t5.SetParent(t3)
		ormtest.AssertNoError(t, t5.Save(ctx, db))
	}

	suite.RunTestCase("ConditionalTests/test_infinite_loop", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedConditional(t, ctx, db)
		_, err := LoopXObjects(db).All().Fetch(ctx)
		assertQueriesErrContains(t, err, "Infinite loop caused by ordering.")

		_, err = LoopZObjects(db).All().Fetch(ctx)
		assertQueriesErrContains(t, err, "Infinite loop caused by ordering.")

		tags, err := TagObjects(db).OrderBy("parent").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(tags), 5)

		lx, err := LoopXObjects(db).OrderBy("y__x__y__x__id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(lx), 0)
	})

	suite.RunTestCase("ConditionalTests/test_null_ordering_added", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().RequiresExplicitNullOrderingWhenGrouping() {
			t.Skip("backend does not have requires_explicit_null_ordering_when_grouping")
		}
		qs := TagObjects(db).ValuesListQuery("parent_id").OrderBy()
		q := qs.RawQuery().Clone()
		pf, _ := TagMeta.GetField("parent_id")
		q.GroupBy = []orm.Expression{pf.GetCol(q.GetInitialAlias())}
		sqlStr := compileQuerySQL(t, db, q)
		frag := "ORDER BY "
		pos := strings.Index(sqlStr, frag)
		assertQueriesEqual(t, pos >= 0, true)
		assertQueriesEqual(t, strings.Index(sqlStr[pos+len(frag):], frag), -1)
		assertQueriesEqual(t, strings.HasPrefix(sqlStr[pos+len(frag):], "NULL"), true)
	})

	suite.RunTestCase("ConditionalTests/test_in_list_limit", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		numbers := make([]int64, 2050)
		objs := make([]*Number, 0, 2050)
		for i := 0; i < 2050; i++ {
			numbers[i] = int64(i)
			objs = append(objs, &Number{Num: int64(i)})
		}
		maxParams := db.Backend().Features().MaxQueryParams()
		if maxParams <= 0 || maxParams >= len(numbers) {
			_, err := NumberObjects(db).BulkCreate(ctx, objs)
			ormtest.AssertNoError(t, err)
			for _, n := range []int{1000, 1001, 2000, len(numbers)} {
				cnt, err := NumberObjects(db).Filter(orm.KV{"num__in": numbers[:n]}).Count(ctx)
				ormtest.AssertNoError(t, err)
				assertQueriesEqual(t, cnt, int64(n))
			}
		}
	})

	// 7. UnionTests (6 tests)
	seedUnionTests := func(t *testing.T, ctx context.Context, db *conn.DB) {
		t.Helper()
		as := make([]*ObjectA, 0, 3)
		for _, name := range []string{"one", "two", "three"} {
			o := &ObjectA{Name: name}
			ormtest.AssertNoError(t, o.Save(ctx, db))
			as = append(as, o)
		}
		bs := make([]*ObjectB, 0, 3)
		for _, item := range []struct {
			name string
			num  int64
			oa   *ObjectA
		}{
			{"un", 1, as[0]},
			{"deux", 2, as[0]},
			{"trois", 3, as[2]},
		} {
			o := &ObjectB{Name: item.name, Num: item.num}
			o.SetObjecta(item.oa)
			ormtest.AssertNoError(t, o.Save(ctx, db))
			bs = append(bs, o)
		}
		for _, item := range []struct {
			name string
			oa   *ObjectA
			ob   *ObjectB
		}{
			{"ein", as[2], bs[2]},
			{"zwei", as[1], bs[1]},
		} {
			o := &ObjectC{Name: item.name}
			o.SetObjecta(item.oa)
			o.SetObjectb(item.ob)
			ormtest.AssertNoError(t, o.Save(ctx, db))
		}
	}

	checkUnionA := func(t *testing.T, ctx context.Context, db *conn.DB, q1, q2 *orm.QNode) {
		t.Helper()
		pk := func(o *ObjectA) int64 { return o.ID }
		expected, err := ObjectAObjects(db).Filter(q1.Or(q2)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		want := make([]int64, len(expected))
		for i, o := range expected {
			want[i] = o.ID
		}
		ormtest.AssertQuerySetEqualTransform(t, ctx, ObjectAObjects(db).Filter(q1).Or(ObjectAObjects(db).Filter(q2)), want, pk, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ObjectAObjects(db).Filter(q2).Or(ObjectAObjects(db).Filter(q1)), want, pk, false)
	}
	checkUnionB := func(t *testing.T, ctx context.Context, db *conn.DB, q1, q2 *orm.QNode) {
		t.Helper()
		pk := func(o *ObjectB) int64 { return o.ID }
		expected, err := ObjectBObjects(db).Filter(q1.Or(q2)).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		want := make([]int64, len(expected))
		for i, o := range expected {
			want[i] = o.ID
		}
		ormtest.AssertQuerySetEqualTransform(t, ctx, ObjectBObjects(db).Filter(q1).Or(ObjectBObjects(db).Filter(q2)), want, pk, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ObjectBObjects(db).Filter(q2).Or(ObjectBObjects(db).Filter(q1)), want, pk, false)
	}

	suite.RunTestCase("UnionTests/test_A_AB", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedUnionTests(t, ctx, db)
		checkUnionA(t, ctx, db, orm.Q(orm.KV{"name": "two"}), orm.Q(orm.KV{"objectb__name": "deux"}))
	})
	suite.RunTestCase("UnionTests/test_A_AB2", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedUnionTests(t, ctx, db)
		checkUnionA(t, ctx, db, orm.Q(orm.KV{"name": "two"}), orm.Q(orm.KV{"objectb__name": "deux", "objectb__num": 2}))
	})
	suite.RunTestCase("UnionTests/test_AB_ACB", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedUnionTests(t, ctx, db)
		checkUnionA(t, ctx, db, orm.Q(orm.KV{"objectb__name": "deux"}), orm.Q(orm.KV{"objectc__objectb__name": "deux"}))
	})
	suite.RunTestCase("UnionTests/test_BAB_BAC", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedUnionTests(t, ctx, db)
		checkUnionB(t, ctx, db, orm.Q(orm.KV{"objecta__objectb__name": "deux"}), orm.Q(orm.KV{"objecta__objectc__name": "ein"}))
	})
	suite.RunTestCase("UnionTests/test_BAB_BACB", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedUnionTests(t, ctx, db)
		checkUnionB(t, ctx, db, orm.Q(orm.KV{"objecta__objectb__name": "deux"}), orm.Q(orm.KV{"objecta__objectc__objectb__name": "trois"}))
	})
	suite.RunTestCase("UnionTests/test_BA_BCA__BAB_BAC_BCA", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedUnionTests(t, ctx, db)
		q1 := orm.Q(orm.KV{"objecta__name": "one", "objectc__objecta__name": "two"})
		q2 := orm.Q(orm.KV{
			"objecta__objectc__name": "ein",
			"objectc__objecta__name": "three",
			"objecta__objectb__name": "trois",
		})
		checkUnionB(t, ctx, db, q1, q2)
	})

	// 8. DefaultValuesInsertTest (1 test)
	suite.RunTestCase("DefaultValuesInsertTest/test_no_extra_params", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		dc, err := DumbCategoryObjects(db).Create(ctx, nil)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, dc.ID > 0, true)
	})

	// 9. ExcludeTests (9 tests)
	seedExclude := func(t *testing.T, ctx context.Context, db *conn.DB) (f2 *Food, j1, j2 *Job, r1, r2 *Responsibility) {
		t.Helper()
		f1 := &Food{Name: "apples"}
		f2 = &Food{Name: "oranges"}
		ormtest.AssertNoError(t, f1.Save(ctx, db))
		ormtest.AssertNoError(t, f2.Save(ctx, db))
		e := &Eaten{Meal: "dinner"}
		e.SetFood(f1)
		ormtest.AssertNoError(t, e.Save(ctx, db))
		j1 = &Job{Name: "Manager"}
		r1 = &Responsibility{Description: "Playing golf"}
		j2 = &Job{Name: "Programmer"}
		r2 = &Responsibility{Description: "Programming"}
		for _, m := range []interface {
			Save(context.Context, *conn.DB, ...orm.SaveOption) error
		}{j1, r1, j2, r2} {
			ormtest.AssertNoError(t, m.Save(ctx, db))
		}
		jr1 := &JobResponsibilities{}
		jr1.SetJob(j1)
		jr1.SetResponsibility(r1)
		jr2 := &JobResponsibilities{}
		jr2.SetJob(j2)
		jr2.SetResponsibility(r2)
		ormtest.AssertNoError(t, jr1.Save(ctx, db))
		ormtest.AssertNoError(t, jr2.Save(ctx, db))
		return
	}

	suite.RunTestCase("ExcludeTests/test_to_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		f2, _, j2, _, r2 := seedExclude(t, ctx, db)
		ormtest.AssertQuerySetEqualTransform(t, ctx, FoodObjects(db).Exclude(orm.KV{"eaten__meal": "dinner"}), []string{f2.Name}, func(f *Food) string { return f.Name })
		ormtest.AssertQuerySetEqualTransform(t, ctx, JobObjects(db).Exclude(orm.KV{"responsibilities__description": "Playing golf"}), []string{j2.Name}, func(j *Job) string { return j.Name })
		ormtest.AssertQuerySetEqualTransform(t, ctx, ResponsibilityObjects(db).Exclude(orm.KV{"jobs__name": "Manager"}), []string{r2.Description}, func(r *Responsibility) string { return r.Description })
	})

	suite.RunTestCase("ExcludeTests/test_exclude_m2m_through", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		alex, _, err := PersonObjects(db).GetOrCreate(ctx, orm.KV{"name": "Alex"})
		ormtest.AssertNoError(t, err)
		jane, _, err := PersonObjects(db).GetOrCreate(ctx, orm.KV{"name": "Jane"})
		ormtest.AssertNoError(t, err)

		oracle, _, _ := CompanyObjects(db).GetOrCreate(ctx, orm.KV{"name": "Oracle"})
		google, _, _ := CompanyObjects(db).GetOrCreate(ctx, orm.KV{"name": "Google"})
		microsoft, _, _ := CompanyObjects(db).GetOrCreate(ctx, orm.KV{"name": "Microsoft"})
		intel, _, _ := CompanyObjects(db).GetOrCreate(ctx, orm.KV{"name": "Intel"})

		employ := func(employer *Company, employee *Person, title string) {
			_, _, err := EmploymentObjects(db).GetOrCreate(ctx, orm.KV{
				"employee": employee, "employer": employer, "title": title,
			})
			ormtest.AssertNoError(t, err)
		}
		employ(oracle, alex, "Engineer")
		employ(oracle, alex, "Developer")
		employ(google, alex, "Engineer")
		employ(google, alex, "Manager")
		employ(microsoft, alex, "Manager")
		employ(intel, alex, "Manager")
		employ(microsoft, jane, "Developer")
		employ(intel, jane, "Manager")

		alexEmployers, err := alex.Employers(db)
		ormtest.AssertNoError(t, err)

		techRows, err := alexEmployers.All().Filter(orm.KV{"employment__title__in": []string{"Engineer", "Developer"}}).Distinct().OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(techRows), 2)
		assertQueriesEqual(t, techRows[0].(*Company).Name, google.Name)
		assertQueriesEqual(t, techRows[1].(*Company).Name, oracle.Name)

		alexNonTech := alexEmployers.All().Exclude(orm.KV{"employment__title__in": []string{"Engineer", "Developer"}}).Distinct().OrderBy("name")
		qsLogs := ormtest.CaptureQueries(t, db, func() {
			rows, err := alexNonTech.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertQueriesEqual(t, len(rows), 3)
			assertQueriesEqual(t, rows[0].(*Company).Name, google.Name)
			assertQueriesEqual(t, rows[1].(*Company).Name, intel.Name)
			assertQueriesEqual(t, rows[2].(*Company).Name, microsoft.Name)
		})
		assertQueriesEqual(t, len(qsLogs), 1)
		companyID := db.Backend().Operations().QuoteName(CompanyMeta.DBTable) + "." + db.Backend().Operations().QuoteName(CompanyMeta.PK.Column())
		assertQueriesEqual(t, strings.Count(qsLogs[0].SQL, companyID), 2)
	})

	suite.RunTestCase("ExcludeTests/test_exclude_reverse_fk_field_ref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		tag := &Tag{}
		ormtest.AssertNoError(t, tag.Save(ctx, db))
		note := &Note{Note: "note"}
		note.SetTag(tag)
		ormtest.AssertNoError(t, note.Save(ctx, db))
		ann := &Annotation{Name: "annotation"}
		ann.SetTag(tag)
		ormtest.AssertNoError(t, ann.Save(ctx, db))

		got, err := AnnotationObjects(db).Exclude(orm.KV{"tag__note__note": orm.F("name")}).Get(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, got.ID, ann.ID)
	})

	suite.RunTestCase("ExcludeTests/test_exclude_with_circular_fk_relation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cnt, err := ObjectBObjects(db).Exclude(orm.KV{"objecta__objectb__name": orm.F("name")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, cnt, int64(0))
	})

	suite.RunTestCase("ExcludeTests/test_subquery_exclude_outerref", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, r1, _ := seedExclude(t, ctx, db)
		qs := JobResponsibilitiesObjects(db).Filter(
			orm.NewExists(ResponsibilityObjects(db).Exclude(orm.KV{"jobs": orm.OuterRef("job")}).RawQuery()),
		)
		ex1, err := qs.Exists(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, ex1, true)
		_, _, err = r1.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ex2, err := qs.Exists(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, ex2, false)
	})

	suite.RunTestCase("ExcludeTests/test_exclude_nullable_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n1 := &Number{Num: 1, OtherNum: types.Some[int64](1)}
		n2 := &Number{Num: 2, OtherNum: types.Some[int64](2), AnotherNum: types.Some[int64](2)}
		ormtest.AssertNoError(t, n1.Save(ctx, db))
		ormtest.AssertNoError(t, n2.Save(ctx, db))

		idFn := func(n *Number) int64 { return n.ID }
		ormtest.AssertQuerySetEqualTransform(t, ctx, NumberObjects(db).Exclude(orm.KV{"other_num": orm.F("another_num")}), []int64{n1.ID}, idFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, NumberObjects(db).Exclude(orm.KV{"num": orm.F("another_num")}), []int64{n1.ID}, idFn)
	})

	suite.RunTestCase("ExcludeTests/test_exclude_multivalued_exists", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, j1, _, _, _ := seedExclude(t, ctx, db)
		logs := ormtest.CaptureQueries(t, db, func() {
			ormtest.AssertQuerySetEqualTransform(t, ctx, JobObjects(db).Exclude(orm.KV{"responsibilities__description": "Programming"}), []string{j1.Name}, func(j *Job) string { return j.Name })
		})
		assertQueriesEqual(t, len(logs) >= 1, true)
		assertQueriesEqual(t, strings.Contains(strings.ToLower(logs[0].SQL), "exists"), true)
	})

	suite.RunTestCase("ExcludeTests/test_exclude_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, j1, j2, _, _ := seedExclude(t, ctx, db)
		subquery := JobResponsibilitiesObjects(db).Filter(orm.KV{"responsibility__description": "bar"}).Or(
			JobResponsibilitiesObjects(db).Exclude(orm.KV{"job__responsibilities__description": "foo"}),
		)
		qs := JobObjects(db).Annotate(map[string]orm.Expression{
			"responsibility": orm.NewSubquery(subquery.Filter(orm.KV{"job": orm.OuterRef("name")}).ValuesQuery("id").Slice(0, 1).RawQuery()),
		})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []string{j1.Name, j2.Name}, func(j *Job) string { return j.Name }, false)
	})

	suite.RunTestCase("ExcludeTests/test_exclude_unsaved_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		company := &Company{Name: "Django"}
		ormtest.AssertNoError(t, company.Save(ctx, db))
		msg := "Model instances passed to related filters must be saved."

		assertQueriesErrContains(t, EmploymentObjects(db).Exclude(orm.KV{"employer": &Company{Name: "unsaved"}}).Err(), msg)
		assertQueriesErrContains(t, EmploymentObjects(db).Exclude(orm.KV{"employer__in": []*Company{company, {Name: "unsaved"}}}).Err(), msg)
		assertQueriesErrContains(t, StaffUserObjects(db).Exclude(orm.KV{"staff": &Staff{Name: "unsaved"}}).Err(), msg)
	})

	// 10. ExcludeTest17600 (7 tests)
	seed17600 := func(t *testing.T, ctx context.Context, db *conn.DB) (o1, o3 *Order) {
		t.Helper()
		o1 = &Order{ID: 1}
		o2 := &Order{ID: 2}
		o3 = &Order{ID: 3}
		for _, o := range []*Order{o1, o2, o3} {
			ormtest.AssertNoError(t, o.Save(ctx, db))
		}
		for _, pair := range []struct {
			order  *Order
			status int64
		}{
			{o1, 1}, {o1, 1}, {o1, 1},
			{o2, 1}, {o2, 2}, {o2, 3},
			{o3, 2}, {o3, 3}, {o3, 4},
		} {
			oi := &OrderItem{Status: pair.status}
			oi.SetOrder(pair.order)
			ormtest.AssertNoError(t, oi.Save(ctx, db))
		}
		return
	}
	orderID := func(o *Order) int64 { return o.ID }

	suite.RunTestCase("ExcludeTest17600/test_exclude_plain", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, o3 := seed17600(t, ctx, db)
		ormtest.AssertQuerySetEqualTransform(t, ctx, OrderObjects(db).Exclude(orm.KV{"items__status": 1}), []int64{o3.ID}, orderID)
	})
	suite.RunTestCase("ExcludeTest17600/test_exclude_plain_distinct", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, o3 := seed17600(t, ctx, db)
		ormtest.AssertQuerySetEqualTransform(t, ctx, OrderObjects(db).Exclude(orm.KV{"items__status": 1}).Distinct(), []int64{o3.ID}, orderID)
	})
	suite.RunTestCase("ExcludeTest17600/test_exclude_with_q_object_distinct", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, o3 := seed17600(t, ctx, db)
		ormtest.AssertQuerySetEqualTransform(t, ctx, OrderObjects(db).Exclude(orm.Q(orm.KV{"items__status": 1})).Distinct(), []int64{o3.ID}, orderID)
	})
	suite.RunTestCase("ExcludeTest17600/test_exclude_with_q_object_no_distinct", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, o3 := seed17600(t, ctx, db)
		ormtest.AssertQuerySetEqualTransform(t, ctx, OrderObjects(db).Exclude(orm.Q(orm.KV{"items__status": 1})), []int64{o3.ID}, orderID)
	})
	suite.RunTestCase("ExcludeTest17600/test_exclude_with_q_is_equal_to_plain_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seed17600(t, ctx, db)
		r1, err := OrderObjects(db).Exclude(orm.KV{"items__status": 1}).Distinct().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := OrderObjects(db).Exclude(orm.Q(orm.KV{"items__status": 1})).Distinct().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(r1), len(r2))
		assertQueriesEqual(t, r1[0].ID, r2[0].ID)
	})
	suite.RunTestCase("ExcludeTest17600/test_exclude_with_q_is_equal_to_plain_exclude_variation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seed17600(t, ctx, db)
		r1, err := OrderObjects(db).Exclude(orm.KV{"items__status": 1}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := OrderObjects(db).Exclude(orm.Q(orm.KV{"items__status": 1})).Distinct().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(r1), len(r2))
		assertQueriesEqual(t, r1[0].ID, r2[0].ID)
	})
	suite.RunTestCase("ExcludeTest17600/test_only_orders_with_all_items_having_status_1", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("Django @unittest.expectedFailure: exclude(~Q(items__status=1))")
	})

	// 11. Exclude15786 (1 test)
	suite.RunTestCase("Exclude15786/test_ticket15786", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		c1 := &SimpleCategory{Name: "c1"}
		c2 := &SimpleCategory{Name: "c2"}
		ormtest.AssertNoError(t, c1.Save(ctx, db))
		ormtest.AssertNoError(t, c2.Save(ctx, db))
		o1 := &OneToOneCategory{}
		o1.SetCategory(c1)
		o2 := &OneToOneCategory{}
		o2.SetCategory(c2)
		ormtest.AssertNoError(t, o1.Save(ctx, db))
		ormtest.AssertNoError(t, o2.Save(ctx, db))
		rel := &CategoryRelationship{}
		rel.SetFirst(c1)
		rel.SetSecond(c2)
		ormtest.AssertNoError(t, rel.Save(ctx, db))

		got, err := CategoryRelationshipObjects(db).Exclude(orm.KV{"first__onetoonecategory": orm.F("second__onetoonecategory")}).Get(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, got.ID, rel.ID)
	})

	// 12. NullInExcludeTest (3 tests)
	seedNullInExclude := func(t *testing.T, ctx context.Context, db *conn.DB) {
		t.Helper()
		ormtest.AssertNoError(t, (&NullableName{Name: types.Some("i1")}).Save(ctx, db))
		ormtest.AssertNoError(t, (&NullableName{}).Save(ctx, db))
	}

	suite.RunTestCase("NullInExcludeTest/test_null_in_exclude_qs", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedNullInExclude(t, ctx, db)
		nullName := func(n *NullableName) string {
			if !n.Name.Valid {
				return "<NULL>"
			}
			return n.Name.V
		}
		noneVal := "<NULL>"
		if db.Backend().Features().InterpretsEmptyStringsAsNulls() {
			noneVal = ""
		}
		ormtest.AssertQuerySetEqualTransform(t, ctx, NullableNameObjects(db).Exclude(orm.KV{"name__in": []string{}}), []string{"i1", noneVal}, nullName, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, NullableNameObjects(db).Exclude(orm.KV{"name__in": []string{"i1"}}), []string{noneVal}, nullName, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, NullableNameObjects(db).Exclude(orm.KV{"name__in": []string{"i3"}}), []string{"i1", noneVal}, nullName, false)

		inner := NullableNameObjects(db).Filter(orm.KV{"name": "i1"}).ValuesListQuery("name")
		ormtest.AssertQuerySetEqualTransform(t, ctx, NullableNameObjects(db).Exclude(orm.KV{"name__in": inner}), []string{noneVal}, nullName, false)
		assertQueriesEqual(t, inner.HasResultCache(), false)
	})

	suite.RunTestCase("NullInExcludeTest/test_col_not_in_list_containing_null", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("Django @unittest.expectedFailure: COL NOT IN (NULL)")
	})

	suite.RunTestCase("NullInExcludeTest/test_double_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedNullInExclude(t, ctx, db)
		r1, err := NullableNameObjects(db).Filter(orm.Q(orm.KV{"name": "i1"}).Not().Not()).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := NullableNameObjects(db).Filter(orm.Q(orm.KV{"name": "i1"})).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(r1), len(r2))
		assertQueriesEqual(t, r1[0].ID, r2[0].ID)

		sqlStr := compileQuerySQL(t, db, NullableNameObjects(db).Filter(orm.Q(orm.KV{"name": "i1"}).Not().Not()).RawQuery())
		assertQueriesEqual(t, strings.Contains(sqlStr, "IS NOT NULL"), false)
	})

	// 13. EmptyStringsAsNullTest (3 tests)
	suite.RunTestCase("EmptyStringsAsNullTest/test_direct_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		nc := &NamedCategory{Name: ""}
		ormtest.AssertNoError(t, nc.Save(ctx, db))
		ormtest.AssertQuerySetEqualTransform(t, ctx, NamedCategoryObjects(db).Exclude(orm.KV{"name__in": []string{"nonexistent"}}), []int64{nc.ID}, func(n *NamedCategory) int64 { return n.ID })
	})

	suite.RunTestCase("EmptyStringsAsNullTest/test_joined_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		nc := &NamedCategory{Name: ""}
		ormtest.AssertNoError(t, nc.Save(ctx, db))
		ormtest.AssertQuerySetEqualTransform(t, ctx, DumbCategoryObjects(db).Exclude(orm.KV{"namedcategory__name__in": []string{"nonexistent"}}), []int64{nc.ID}, func(d *DumbCategory) int64 { return d.ID })
	})

	suite.RunTestCase("EmptyStringsAsNullTest/test_21001", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		nc := &NamedCategory{Name: ""}
		ormtest.AssertNoError(t, nc.Save(ctx, db))
		foo := &NamedCategory{Name: "foo"}
		ormtest.AssertNoError(t, foo.Save(ctx, db))
		ormtest.AssertQuerySetEqualTransform(t, ctx, NamedCategoryObjects(db).Exclude(orm.KV{"name": ""}), []int64{foo.ID}, func(n *NamedCategory) int64 { return n.ID })
	})

	// 14. ProxyQueryCleanupTest (1 test)
	suite.RunTestCase("ProxyQueryCleanupTest/test_evaluated_proxy_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertNoError(t, (&ProxyCategory{}).Save(ctx, db))
		qs := ProxyCategoryObjects(db).All()
		c1, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, c1, int64(1))
		_ = compileQuerySQL(t, db, qs.RawQuery())
		c2, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, c2, int64(1))
	})

	// 15. WhereNodeTest (3 tests)
	newCompiler := func(b backend.Backend) *orm.SQLCompiler {
		return orm.NewSQLCompiler(orm.NewQuery(nil), b)
	}
	assertWhereSQL := func(t *testing.T, w *orm.WhereNode, c *orm.SQLCompiler, b backend.Backend, wantSQL string) {
		t.Helper()
		sqlStr, params, err := w.AsSQL(c, b)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, sqlStr, wantSQL)
		assertQueriesEqual(t, len(params), 0)
	}
	assertWhereErr := func(t *testing.T, w *orm.WhereNode, c *orm.SQLCompiler, b backend.Backend, target error) {
		t.Helper()
		_, _, err := w.AsSQL(c, b)
		if !errors.Is(err, target) {
			t.Fatalf("expected error %v, got %v", target, err)
		}
	}

	suite.RunTestCase("WhereNodeTest/test_empty_full_handling_conjunction", func(t *testing.T, tc *ormtest.TestCase) {
		b := tc.DB().Backend()
		c := newCompiler(b)
		w := orm.NewWhereNodeWith([]orm.Expression{&orm.NothingNode{}}, types.AND, false)
		assertWhereErr(t, w, c, b, dberr.ErrEmptyResultSet)
		w.Negated = !w.Negated
		assertWhereErr(t, w, c, b, dberr.ErrFullResultSet)

		w = orm.NewWhereNodeWith([]orm.Expression{&dummyWhereExpr{}, &dummyWhereExpr{}}, types.AND, false)
		assertWhereSQL(t, w, c, b, "(dummy AND dummy)")
		w.Negated = !w.Negated
		assertWhereSQL(t, w, c, b, "NOT (dummy AND dummy)")

		w = orm.NewWhereNodeWith([]orm.Expression{&orm.NothingNode{}, &dummyWhereExpr{}}, types.AND, false)
		assertWhereErr(t, w, c, b, dberr.ErrEmptyResultSet)
		w.Negated = !w.Negated
		assertWhereErr(t, w, c, b, dberr.ErrFullResultSet)
	})

	suite.RunTestCase("WhereNodeTest/test_empty_full_handling_disjunction", func(t *testing.T, tc *ormtest.TestCase) {
		b := tc.DB().Backend()
		c := newCompiler(b)
		w := orm.NewWhereNodeWith([]orm.Expression{&orm.NothingNode{}}, types.OR, false)
		assertWhereErr(t, w, c, b, dberr.ErrEmptyResultSet)
		w.Negated = !w.Negated
		assertWhereErr(t, w, c, b, dberr.ErrFullResultSet)

		w = orm.NewWhereNodeWith([]orm.Expression{&dummyWhereExpr{}, &dummyWhereExpr{}}, types.OR, false)
		assertWhereSQL(t, w, c, b, "(dummy OR dummy)")
		w.Negated = !w.Negated
		assertWhereSQL(t, w, c, b, "NOT (dummy OR dummy)")

		w = orm.NewWhereNodeWith([]orm.Expression{&orm.NothingNode{}, &dummyWhereExpr{}}, types.OR, false)
		assertWhereSQL(t, w, c, b, "dummy")
		w.Negated = !w.Negated
		assertWhereSQL(t, w, c, b, "NOT (dummy)")
	})

	suite.RunTestCase("WhereNodeTest/test_empty_nodes", func(t *testing.T, tc *ormtest.TestCase) {
		b := tc.DB().Backend()
		c := newCompiler(b)
		emptyW := orm.NewWhereNodeWith(nil, types.AND, false)
		w := orm.NewWhereNodeWith([]orm.Expression{emptyW, emptyW}, types.AND, false)
		assertWhereErr(t, w, c, b, dberr.ErrFullResultSet)
		w.Negated = !w.Negated
		assertWhereErr(t, w, c, b, dberr.ErrEmptyResultSet)
		w.Connector = types.OR
		assertWhereErr(t, w, c, b, dberr.ErrEmptyResultSet)
		w.Negated = !w.Negated
		assertWhereErr(t, w, c, b, dberr.ErrFullResultSet)

		w = orm.NewWhereNodeWith([]orm.Expression{emptyW, &orm.NothingNode{}}, types.OR, false)
		assertWhereErr(t, w, c, b, dberr.ErrFullResultSet)
		w = orm.NewWhereNodeWith([]orm.Expression{emptyW, &orm.NothingNode{}}, types.AND, false)
		assertWhereErr(t, w, c, b, dberr.ErrEmptyResultSet)
	})

	// 16. QuerySetExceptionTests (3 tests)
	suite.RunTestCase("QuerySetExceptionTests/test_invalid_order_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ArticleObjects(db).OrderBy("*").Fetch(ctx)
		assertQueriesErrContains(t, err, "Cannot resolve keyword '*' into field. Choices are: created, id, name")
	})

	suite.RunTestCase("QuerySetExceptionTests/test_invalid_order_by_raw_column_alias", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := ItemObjects(db).ValuesQuery("creator__name").OrderBy("queries_author.name").Maps(ctx)
		assertQueriesErrContains(t, err, "Cannot resolve keyword 'queries_author.name' into field. Choices are:")
	})

	suite.RunTestCase("QuerySetExceptionTests/test_invalid_queryset_model", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := AuthorObjects(db).Filter(orm.KV{"extra": ArticleObjects(db).All()}).Fetch(ctx)
		assertQueriesErrContains(t, err, `Cannot use QuerySet for "Article": Use a QuerySet for "ExtraInfo".`)
	})
}

type dummyWhereExpr struct {
	orm.BaseExpression
}

func (*dummyWhereExpr) ResolveExpression(*orm.Query, bool, map[string]struct{}, bool, bool) (orm.Expression, error) {
	return &dummyWhereExpr{}, nil
}
func (*dummyWhereExpr) AsSQL(*orm.SQLCompiler, backend.Backend) (string, []any, error) {
	return "dummy", nil, nil
}
func (*dummyWhereExpr) RelabeledClone(map[string]string) orm.Expression { return &dummyWhereExpr{} }
func (*dummyWhereExpr) Clone() orm.Expression                           { return &dummyWhereExpr{} }
