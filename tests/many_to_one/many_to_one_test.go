package many_to_one

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

type lazyText string

func (l lazyText) String() string { return string(l) }

func assertFieldErrorContains(t *testing.T, err error, substr string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	if !strings.Contains(err.Error(), substr) {
		t.Fatalf("expected error containing %q, got %q", substr, err.Error())
	}
}

func reporterStr(r *Reporter) string {
	return fmt.Sprintf("<Reporter: %s %s>", r.FirstName, r.LastName)
}

func articleStr(a *Article) string {
	return fmt.Sprintf("<Article: %s>", a.Headline)
}

// TestManyToOneTests ports Django's ManyToOneTests (43 tests).
func TestManyToOneTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	r := NewReporter()
	r.FirstName = "John"
	r.LastName = "Smith"
	r.Email = "john@example.com"
	ormtest.AssertNoError(t, r.Save(ctx, db))

	r2 := NewReporter()
	r2.FirstName = "Paul"
	r2.LastName = "Jones"
	r2.Email = "paul@example.com"
	ormtest.AssertNoError(t, r2.Save(ctx, db))

	a := NewArticle()
	a.Headline = "This is a test"
	a.PubDate = types.NewDate(2005, 7, 27)
	a.SetReporter(r)
	ormtest.AssertNoError(t, a.Save(ctx, db))

	tc.RunCtx("ManyToOneTests/test_get", func(t *testing.T, ctx context.Context, db *conn.DB) {
		got, err := a.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if got.ID != r.ID {
			t.Fatalf("expected reporter id %d, got %d", r.ID, got.ID)
		}
		if got.FirstName != "John" || got.LastName != "Smith" {
			t.Fatalf("expected (John, Smith), got (%q, %q)", got.FirstName, got.LastName)
		}
	})

	tc.RunCtx("ManyToOneTests/test_create", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a3 := NewArticle()
		a3.Headline = "Third article"
		a3.PubDate = types.NewDate(2005, 7, 27)
		a3.ReporterID = r.ID
		ormtest.AssertNoError(t, a3.Save(ctx, db))
		rep3, err := a3.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if rep3.ID != r.ID {
			t.Fatalf("expected reporter id %d, got %d", r.ID, rep3.ID)
		}

		// Similarly, the reporter ID can be a string.
		a4 := NewArticle()
		a4.Headline = "Fourth article"
		a4.PubDate = types.NewDate(2005, 7, 27)
		ormtest.AssertNoError(t, a4.SetFieldValue("reporter_id", fmt.Sprintf("%d", r.ID)))
		ormtest.AssertNoError(t, a4.Save(ctx, db))
		rep4, err := a4.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if reporterStr(rep4) != "<Reporter: John Smith>" {
			t.Fatalf("expected <Reporter: John Smith>, got %q", reporterStr(rep4))
		}
	})

	tc.RunCtx("ManyToOneTests/test_add", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rArticles, err := r.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		newArticleRaw, err := rArticles.Create(ctx, orm.KV{
			"headline": "John's second story",
			"pub_date": types.NewDate(2005, 7, 29),
		})
		ormtest.AssertNoError(t, err)
		newArticle := newArticleRaw.(*Article)
		if articleStr(newArticle) != "<Article: John's second story>" {
			t.Fatalf("unexpected article str: %s", articleStr(newArticle))
		}
		rep, err := newArticle.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if rep.ID != r.ID {
			t.Fatalf("expected reporter id %d, got %d", r.ID, rep.ID)
		}

		newArticle2 := NewArticle()
		newArticle2.Headline = "Paul's story"
		newArticle2.PubDate = types.NewDate(2006, 1, 17)

		err = rArticles.Add(ctx, newArticle2)
		assertFieldErrorContains(t, err, "instance isn't saved. Use bulk=false or save the object first.")

		ormtest.AssertNoError(t, rArticles.AddWithOptions(ctx, []orm.Model{newArticle2}, false))
		rep2, err := newArticle2.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if rep2.ID != r.ID {
			t.Fatalf("expected reporter id %d, got %d", r.ID, rep2.ID)
		}
		ormtest.AssertQuerySetEqual(t, ctx, rArticles.All(), []any{newArticle, newArticle2, a})

		// Move newArticle2 to r2.
		r2Articles, err := r2.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, r2Articles.Add(ctx, newArticle2))
		rep2b, err := newArticle2.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if rep2b.ID != r2.ID {
			t.Fatalf("expected reporter id %d, got %d", r2.ID, rep2b.ID)
		}
		ormtest.AssertQuerySetEqual(t, ctx, r2Articles.All(), []any{newArticle2})

		// Adding an object of the wrong type raises FieldError.
		err = rArticles.Add(ctx, r2)
		assertFieldErrorContains(t, err, `"Article" instance expected`)
		ormtest.AssertQuerySetEqual(t, ctx, rArticles.All(), []any{newArticle, a})
	})

	tc.RunCtx("ManyToOneTests/test_set", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rArticles, err := r.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		r2Articles, err := r2.ArticleSet(db)
		ormtest.AssertNoError(t, err)

		newArticleRaw, err := rArticles.Create(ctx, orm.KV{
			"headline": "John's second story",
			"pub_date": types.NewDate(2005, 7, 29),
		})
		ormtest.AssertNoError(t, err)
		newArticle := newArticleRaw.(*Article)

		newArticle2Raw, err := r2Articles.Create(ctx, orm.KV{
			"headline": "Paul's story",
			"pub_date": types.NewDate(2006, 1, 17),
		})
		ormtest.AssertNoError(t, err)
		newArticle2 := newArticle2Raw.(*Article)

		newArticle2.SetReporter(r)
		ormtest.AssertNoError(t, newArticle2.Save(ctx, db))
		rep2, err := newArticle2.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if reporterStr(rep2) != "<Reporter: John Smith>" || rep2.ID != r.ID {
			t.Fatalf("expected John Smith, got %v", rep2)
		}
		ormtest.AssertQuerySetEqual(t, ctx, rArticles.All(), []any{newArticle, newArticle2, a})
		ormtest.AssertQuerySetEqual(t, ctx, r2Articles.All(), []any{})

		ormtest.AssertNoError(t, r2Articles.Set(ctx, []orm.Model{newArticle, newArticle2}))
		ormtest.AssertQuerySetEqual(t, ctx, rArticles.All(), []any{a})
		ormtest.AssertQuerySetEqual(t, ctx, r2Articles.All(), []any{newArticle, newArticle2})

		// Non-nullable FK: existing members remain.
		ormtest.AssertNoError(t, rArticles.Set(ctx, []orm.Model{newArticle}))
		ormtest.AssertQuerySetEqual(t, ctx, rArticles.All(), []any{newArticle, a})
		ormtest.AssertQuerySetEqual(t, ctx, r2Articles.All(), []any{newArticle2})
	})

	tc.RunCtx("ManyToOneTests/test_reverse_assignment_deprecation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ReporterObjects(db).Create(ctx, orm.KV{"article_set": []orm.Model{}})
		assertFieldErrorContains(t, err, "Direct assignment to the reverse side of a related set is prohibited. Use article_set.Set() instead.")
	})

	tc.RunCtx("ManyToOneTests/test_assign", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rArticles, err := r.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		r2Articles, err := r2.ArticleSet(db)
		ormtest.AssertNoError(t, err)

		newArticleRaw, err := rArticles.Create(ctx, orm.KV{
			"headline": "John's second story",
			"pub_date": types.NewDate(2005, 7, 29),
		})
		ormtest.AssertNoError(t, err)
		newArticle := newArticleRaw.(*Article)

		newArticle2Raw, err := r2Articles.Create(ctx, orm.KV{
			"headline": "Paul's story",
			"pub_date": types.NewDate(2006, 1, 17),
		})
		ormtest.AssertNoError(t, err)
		newArticle2 := newArticle2Raw.(*Article)

		newArticle2.SetReporter(r)
		ormtest.AssertNoError(t, newArticle2.Save(ctx, db))
		rep2, err := newArticle2.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if reporterStr(rep2) != "<Reporter: John Smith>" || rep2.ID != r.ID {
			t.Fatalf("expected John Smith, got %v", rep2)
		}
		ormtest.AssertQuerySetEqual(t, ctx, rArticles.All(), []any{newArticle, newArticle2, a})
		ormtest.AssertQuerySetEqual(t, ctx, r2Articles.All(), []any{})

		ormtest.AssertNoError(t, r2Articles.Set(ctx, []orm.Model{newArticle, newArticle2}))
		ormtest.AssertQuerySetEqual(t, ctx, rArticles.All(), []any{a})
		ormtest.AssertQuerySetEqual(t, ctx, r2Articles.All(), []any{newArticle, newArticle2})

		ormtest.AssertNoError(t, rArticles.Set(ctx, []orm.Model{newArticle}))
		ormtest.AssertQuerySetEqual(t, ctx, rArticles.All(), []any{newArticle, a})
		ormtest.AssertQuerySetEqual(t, ctx, r2Articles.All(), []any{newArticle2})

		// Non-nullable FK prohibits remove and clear.
		assertFieldErrorContains(t, r2Articles.Remove(ctx, newArticle2), "Cannot remove from non-nullable ForeignKey")
		assertFieldErrorContains(t, r2Articles.Clear(ctx), "Cannot clear non-nullable ForeignKey")
	})

	tc.RunCtx("ManyToOneTests/test_assign_fk_id_value", func(t *testing.T, ctx context.Context, db *conn.DB) {
		parent, err := ParentObjects(db).Create(ctx, orm.KV{"name": "jeff"})
		ormtest.AssertNoError(t, err)
		child1, err := ChildObjects(db).Create(ctx, orm.KV{"name": "frank", "parent": parent})
		ormtest.AssertNoError(t, err)
		child2, err := ChildObjects(db).Create(ctx, orm.KV{"name": "randy", "parent": parent})
		ormtest.AssertNoError(t, err)

		parent.SetBestchild(child1)
		ormtest.AssertNoError(t, parent.Save(ctx, db))
		parent.BestchildID = types.Some(child2.ID)
		ormtest.AssertNoError(t, parent.Save(ctx, db))

		if !parent.BestchildID.Valid || parent.BestchildID.V != child2.ID {
			t.Fatalf("expected bestchild_id=%d, got %v", child2.ID, parent.BestchildID)
		}
		if _, cached := parent.State().GetCachedField("bestchild"); cached {
			t.Fatal("expected bestchild cache to be cleared after save")
		}
		gotChild, err := parent.Bestchild(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotChild, child2) {
			t.Fatalf("expected %v, got %v", child2, gotChild)
		}
		if _, cached := parent.State().GetCachedField("bestchild"); !cached {
			t.Fatal("expected bestchild to be cached after access")
		}
		// Reassigning the same value doesn't clear cached instance.
		parent.BestchildID = types.Some(child2.ID)
		if _, cached := parent.State().GetCachedField("bestchild"); !cached {
			t.Fatal("expected bestchild cache to remain when reassigning same pk")
		}
	})

	tc.RunCtx("ManyToOneTests/test_assign_fk_id_none", func(t *testing.T, ctx context.Context, db *conn.DB) {
		parent, err := ParentObjects(db).Create(ctx, orm.KV{"name": "jeff"})
		ormtest.AssertNoError(t, err)
		child, err := ChildObjects(db).Create(ctx, orm.KV{"name": "frank", "parent": parent})
		ormtest.AssertNoError(t, err)

		parent.SetBestchild(child)
		ormtest.AssertNoError(t, parent.Save(ctx, db))
		parent.BestchildID = types.None[int64]()
		ormtest.AssertNoError(t, parent.Save(ctx, db))

		if parent.BestchildID.Valid {
			t.Fatalf("expected bestchild_id to be None, got %v", parent.BestchildID)
		}
		if _, cached := parent.State().GetCachedField("bestchild"); cached {
			t.Fatal("expected bestchild cache to be cleared after save")
		}
		gotChild, err := parent.Bestchild(ctx, db)
		ormtest.AssertNoError(t, err)
		if gotChild != nil {
			t.Fatalf("expected nil bestchild, got %v", gotChild)
		}
		if _, cached := parent.State().GetCachedField("bestchild"); !cached {
			t.Fatal("expected bestchild=nil to be cached after access")
		}
	})

	tc.RunCtx("ManyToOneTests/test_selects", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rArticles, err := r.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		r2Articles, err := r2.ArticleSet(db)
		ormtest.AssertNoError(t, err)

		newArticle1Raw, err := rArticles.Create(ctx, orm.KV{
			"headline": "John's second story",
			"pub_date": types.NewDate(2005, 7, 29),
		})
		ormtest.AssertNoError(t, err)
		newArticle1 := newArticle1Raw.(*Article)

		newArticle2Raw, err := r2Articles.Create(ctx, orm.KV{
			"headline": "Paul's story",
			"pub_date": types.NewDate(2006, 1, 17),
		})
		ormtest.AssertNoError(t, err)
		newArticle2 := newArticle2Raw.(*Article)

		ormtest.AssertQuerySetEqual(t, ctx, rArticles.All(), []any{newArticle1, a})
		ormtest.AssertQuerySetEqual(t, ctx, rArticles.Filter(orm.KV{"headline__startswith": "This"}), []any{a})
		cnt1, err := rArticles.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt1 != 2 {
			t.Fatalf("expected count=2, got %d", cnt1)
		}
		cnt2, err := r2Articles.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt2 != 1 {
			t.Fatalf("expected count=1, got %d", cnt2)
		}

		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"id__exact": a.ID}), []any{a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"pk": a.ID}), []any{a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"headline__startswith": "This"}), []any{a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__first_name__exact": "John"}), []any{newArticle1, a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__first_name": "John"}), []any{newArticle1, a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__first_name__exact": "John", "reporter__last_name__exact": "Smith"}), []any{newArticle1, a})

		// Only 1 join when a related table is referenced twice.
		queryset := ArticleObjects(db).Filter(orm.KV{"reporter__first_name__exact": "John", "reporter__last_name__exact": "Smith"})
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, err := queryset.Fetch(ctx)
			ormtest.AssertNoError(t, err)
		})
		sqlStr, _, err := orm.NewSQLCompiler(queryset.RawQuery(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if strings.Count(sqlStr, "INNER JOIN") != 1 {
			t.Fatalf("expected 1 INNER JOIN in SQL, got %d: %s", strings.Count(sqlStr, "INNER JOIN"), sqlStr)
		}

		// Predictable joined table name for ExtraWhere.
		ormtest.AssertQuerySetEqual(t, ctx,
			ArticleObjects(db).Filter(orm.KV{"reporter__first_name__exact": "John"}).Filter(&orm.ExtraWhere{
				SQLs: []string{"many_to_one_reporter.last_name='Smith'"},
			}),
			[]any{newArticle1, a},
		)

		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__id__exact": r.ID}), []any{newArticle1, a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__pk": r.ID}), []any{newArticle1, a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter": r.ID}), []any{newArticle1, a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter": r}), []any{newArticle1, a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__in": []int64{r.ID, r2.ID}}).Distinct(), []any{newArticle1, newArticle2, a})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter__in": []orm.Model{r, r2}}).Distinct(), []any{newArticle1, newArticle2, a})
		ormtest.AssertQuerySetEqual(t, ctx,
			ArticleObjects(db).Filter(orm.KV{
				"reporter__in": ReporterObjects(db).Filter(orm.KV{"first_name": "John"}).ValuesQuery("pk"),
			}).Distinct(),
			[]any{newArticle1, a},
		)
	})

	tc.RunCtx("ManyToOneTests/test_reverse_selects", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a3, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline":    "Third article",
			"pub_date":    types.NewDate(2005, 7, 27),
			"reporter_id": r.ID,
		})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{
			"headline":    "Fourth article",
			"pub_date":    types.NewDate(2005, 7, 27),
			"reporter_id": r.ID,
		})
		ormtest.AssertNoError(t, err)

		johnSmith := []any{r}
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"id__exact": r.ID}), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"pk": r.ID}), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"first_name__startswith": "John"}), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__id__exact": a.ID}), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__pk": a.ID}), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article": a.ID}), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article": a}), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__in": []int64{a.ID, a3.ID}}).Distinct(), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__in": []any{a.ID, a3}}).Distinct(), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__in": []orm.Model{a, a3}}).Distinct(), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__headline__startswith": "T"}), []any{r, r}, false)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__headline__startswith": "T"}).Distinct(), johnSmith)

		cntDup, err := ReporterObjects(db).Filter(orm.KV{"article__headline__startswith": "T"}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cntDup != 2 {
			t.Fatalf("expected count=2, got %d", cntDup)
		}
		cntDist, err := ReporterObjects(db).Filter(orm.KV{"article__headline__startswith": "T"}).Distinct().Count(ctx)
		ormtest.AssertNoError(t, err)
		if cntDist != 1 {
			t.Fatalf("expected distinct count=1, got %d", cntDist)
		}

		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__reporter__first_name__startswith": "John"}), []any{r, r, r}, false)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__reporter__first_name__startswith": "John"}).Distinct(), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__reporter__exact": r}).Distinct(), johnSmith)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).Filter(orm.KV{"article__reporter": r}).Distinct(), johnSmith)

		vals, err := ArticleObjects(db).Filter(orm.KV{"reporter": r}).Distinct().OrderBy().Values(ctx, "reporter__first_name", "reporter__last_name")
		ormtest.AssertNoError(t, err)
		expectedVals := []map[string]any{{"reporter__first_name": "John", "reporter__last_name": "Smith"}}
		ormtest.AssertValuesEqual(t, vals, expectedVals)
	})

	tc.RunCtx("ManyToOneTests/test_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r1, err := ReporterObjects(db).Create(ctx, orm.KV{"first_name": "Mike", "last_name": "Royko", "email": "royko@suntimes.com"})
		ormtest.AssertNoError(t, err)
		r2New, err := ReporterObjects(db).Create(ctx, orm.KV{"first_name": "John", "last_name": "Kass", "email": "jkass@tribune.com"})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"headline": "First", "pub_date": types.NewDate(1980, 4, 23), "reporter": r1})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"headline": "Second", "pub_date": types.NewDate(1980, 4, 23), "reporter": r2New})
		ormtest.AssertNoError(t, err)

		days, err := ArticleObjects(db).SelectRelated().Dates(ctx, "pub_date", "day", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, days, []types.Date{types.NewDate(1980, 4, 23), types.NewDate(2005, 7, 27)})

		months, err := ArticleObjects(db).SelectRelated().Dates(ctx, "pub_date", "month", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, months, []types.Date{types.NewDate(1980, 4, 1), types.NewDate(2005, 7, 1)})

		years, err := ArticleObjects(db).SelectRelated().Dates(ctx, "pub_date", "year", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, years, []types.Date{types.NewDate(1980, 1, 1), types.NewDate(2005, 1, 1)})
	})

	tc.RunCtx("ManyToOneTests/test_delete", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rLocal, err := ReporterObjects(db).Get(ctx, orm.KV{"pk": r.PK()})
		ormtest.AssertNoError(t, err)
		r2Local, err := ReporterObjects(db).Get(ctx, orm.KV{"pk": r2.PK()})
		ormtest.AssertNoError(t, err)
		rArticles, err := rLocal.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		r2Articles, err := r2Local.ArticleSet(db)
		ormtest.AssertNoError(t, err)

		newArticle1, err := rArticles.Create(ctx, orm.KV{"headline": "John's second story", "pub_date": types.NewDate(2005, 7, 29)})
		ormtest.AssertNoError(t, err)
		newArticle2, err := r2Articles.Create(ctx, orm.KV{"headline": "Paul's story", "pub_date": types.NewDate(2006, 1, 17)})
		ormtest.AssertNoError(t, err)
		newArticle3, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Third article", "pub_date": types.NewDate(2005, 7, 27), "reporter_id": rLocal.ID})
		ormtest.AssertNoError(t, err)
		newArticle4, err := ArticleObjects(db).Create(ctx, orm.KV{"headline": "Fourth article", "pub_date": types.NewDate(2005, 7, 27), "reporter_id": fmt.Sprintf("%d", rLocal.ID)})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).All(), []any{newArticle4, newArticle1, newArticle2, newArticle3, a})
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).OrderBy("first_name"), []any{rLocal, r2Local})

		_, _, err = r2Local.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).All(), []any{newArticle4, newArticle1, newArticle3, a})
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).OrderBy("first_name"), []any{rLocal})

		_, _, err = ReporterObjects(db).Filter(orm.KV{"article__headline__startswith": "This"}).Delete(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, ReporterObjects(db).All(), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).All(), []any{})
	})

	tc.RunCtx("ManyToOneTests/test_explicit_fk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a2, created, err := ArticleObjects(db).GetOrCreate(ctx, orm.KV{
			"headline":    "John's second test",
			"pub_date":    types.NewDate(2011, 5, 7),
			"reporter_id": r.ID,
		})
		ormtest.AssertNoError(t, err)
		if !created {
			t.Fatal("expected created=true")
		}
		rep2, err := a2.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if rep2.ID != r.ID {
			t.Fatalf("expected reporter id %d, got %d", r.ID, rep2.ID)
		}

		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"reporter_id__exact": r.ID}), []any{a2, a})

		a3, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline":    "Paul's commentary",
			"pub_date":    types.NewDate(2011, 5, 7),
			"reporter_id": r2.ID,
		})
		ormtest.AssertNoError(t, err)
		rep3, err := a3.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if rep3.ID != r2.ID {
			t.Fatalf("expected reporter id %d, got %d", r2.ID, rep3.ID)
		}

		_, err = ArticleObjects(db).Get(ctx, orm.KV{"reporter_id": r.ID})
		ormtest.AssertMultipleObjectsReturned(t, err)

		got3, err := ArticleObjects(db).Get(ctx, orm.KV{"reporter_id": r2.ID, "pub_date": types.NewDate(2011, 5, 7)})
		ormtest.AssertNoError(t, err)
		if articleStr(got3) != articleStr(a3) {
			t.Fatalf("expected %s, got %s", articleStr(a3), articleStr(got3))
		}
	})

	tc.RunCtx("ManyToOneTests/test_deepcopy_and_circular_references", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// In Go, QuerySet cloning avoids circular reference recursion; verify QuerySet referencing r clones and evaluates cleanly.
		qs := ArticleObjects(db).Filter(orm.KV{"reporter": r})
		cloned := qs.All()
		ormtest.AssertQuerySetEqual(t, ctx, cloned, []any{a})
		if reporterStr(r) != "<Reporter: John Smith>" {
			t.Fatalf("unexpected reporter str: %s", reporterStr(r))
		}
	})

	tc.RunCtx("ManyToOneTests/test_manager_class_caching", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r1, err := ReporterObjects(db).Create(ctx, orm.KV{"first_name": "Mike"})
		ormtest.AssertNoError(t, err)
		r2New, err := ReporterObjects(db).Create(ctx, orm.KV{"first_name": "John"})
		ormtest.AssertNoError(t, err)

		m1a, err := r1.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		m1b, err := r1.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		m2, err := r2New.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		if fmt.Sprintf("%T", m1a) != fmt.Sprintf("%T", m1b) || fmt.Sprintf("%T", m1a) != fmt.Sprintf("%T", m2) {
			t.Fatalf("expected identical RelatedManager types, got %T, %T, %T", m1a, m1b, m2)
		}
	})

	tc.RunCtx("ManyToOneTests/test_create_relation_with_gettext_lazy", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rep, err := ReporterObjects(db).Create(ctx, orm.KV{
			"first_name": "John",
			"last_name":  "Smith",
			"email":      "john.smith@example.com",
		})
		ormtest.AssertNoError(t, err)
		lazy := lazyText("test")
		repSet, err := rep.ArticleSet(db)
		ormtest.AssertNoError(t, err)
		_, err = repSet.Create(ctx, orm.KV{"headline": lazy, "pub_date": types.NewDate(2011, 6, 10)})
		ormtest.AssertNoError(t, err)
		artRaw, err := repSet.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		art := artRaw.(*Article)
		if art.Headline != string(lazy) {
			t.Fatalf("expected headline %q, got %q", string(lazy), art.Headline)
		}
	})

	tc.RunCtx("ManyToOneTests/test_values_list_exception", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ArticleObjects(db).ValuesList(ctx, "reporter__notafield")
		assertFieldErrorContains(t, err, "Cannot resolve keyword 'notafield' into field")

		_, err = ArticleObjects(db).Extra(map[string]string{"EXTRA": "EXTRA_SELECT"}).ValuesList(ctx, "notafield")
		assertFieldErrorContains(t, err, "Cannot resolve keyword 'notafield' into field")
	})

	tc.RunCtx("ManyToOneTests/test_fk_assignment_and_related_object_cache", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p, err := ParentObjects(db).Create(ctx, orm.KV{"name": "Parent"})
		ormtest.AssertNoError(t, err)
		_, err = ChildObjects(db).Create(ctx, orm.KV{"name": "Child", "parent": p})
		ormtest.AssertNoError(t, err)

		c, err := ChildObjects(db).Get(ctx, orm.KV{"name": "Child"})
		ormtest.AssertNoError(t, err)
		pLoaded, err := c.Parent(ctx, db)
		ormtest.AssertNoError(t, err)

		// Accessing again returns exact same pointer.
		pAgain, err := c.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if pAgain != pLoaded {
			t.Fatal("expected cached pointer identity for c.Parent")
		}

		// Clearing cache yields a new instance.
		c.State().DeleteCachedField("parent")
		pNew, err := c.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if pNew == pLoaded {
			t.Fatal("expected new pointer after clearing FieldsCache")
		}

		// Assigning new object caches immediately.
		p2, err := ParentObjects(db).Create(ctx, orm.KV{"name": "Parent 2"})
		ormtest.AssertNoError(t, err)
		c.SetParent(p2)
		gotP2, err := c.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if gotP2 != p2 {
			t.Fatal("expected c.Parent to return p2 immediately")
		}

		// Assigning nil succeeds on nullable bestchild.
		pLoaded.SetBestchild(nil)
		bc, err := pLoaded.Bestchild(ctx, db)
		ormtest.AssertNoError(t, err)
		if bc != nil {
			t.Fatalf("expected nil bestchild, got %v", bc)
		}
		ormtest.AssertNoError(t, pLoaded.Save(ctx, db))
		bc, err = pLoaded.Bestchild(ctx, db)
		ormtest.AssertNoError(t, err)
		if bc != nil {
			t.Fatalf("expected nil bestchild after save, got %v", bc)
		}
		pFetched, err := ParentObjects(db).Get(ctx, orm.KV{"name": "Parent"})
		ormtest.AssertNoError(t, err)
		bc, err = pFetched.Bestchild(ctx, db)
		ormtest.AssertNoError(t, err)
		if bc != nil {
			t.Fatalf("expected nil bestchild after refetch, got %v", bc)
		}

		// Assigning nil on non-nullable FK does not fail until save.
		c.SetParent(nil)

		// Assigning wrong model type fails.
		_, err = ChildObjects(db).Create(ctx, orm.KV{"name": "Wrong", "parent": &First{ID: 1, Second: 1}})
		assertFieldErrorContains(t, err, `"Child.parent" must be a "Parent" instance.`)

		// Creating Child with parent=nil in memory is allowed; saving raises IntegrityError.
		cNil := NewChild()
		cNil.Name = "xyzzy"
		cNil.SetParent(nil)
		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, cErr := ChildObjects(db).Create(txCtx, orm.KV{"name": "xyzzy", "parent": nil})
			return cErr
		})
		ormtest.AssertIntegrityError(t, err)

		// Creation with parent caches the related object.
		pFresh, err := ParentObjects(db).Get(ctx, orm.KV{"name": "Parent"})
		ormtest.AssertNoError(t, err)
		cWithP := NewChild()
		cWithP.SetParent(pFresh)
		gotPFresh, err := cWithP.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if gotPFresh != pFresh {
			t.Fatal("expected cached parent pointer")
		}

		// Creation with unsaved related instance raises FieldError.
		unsavedP := NewParent()
		_, err = ChildObjects(db).Create(ctx, orm.KV{"parent": unsavedP})
		assertFieldErrorContains(t, err, "save() prohibited to prevent data loss due to unsaved related object 'parent'.")

		_, err = ToFieldChildObjects(db).Create(ctx, orm.KV{"parent": unsavedP})
		assertFieldErrorContains(t, err, "save() prohibited to prevent data loss due to unsaved related object 'parent'.")

		// Creation using attname fetches a new instance equal to pFresh.
		cByID := NewChild()
		cByID.ParentID = pFresh.ID
		fetchedFromByID, err := cByID.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if fetchedFromByID == pFresh {
			t.Fatal("expected distinct pointer when loaded from parent_id")
		}
		if !orm.Equal(fetchedFromByID, pFresh) {
			t.Fatalf("expected %v == %v", fetchedFromByID, pFresh)
		}
	})

	tc.RunCtx("ManyToOneTests/test_save_parent_after_assign", func(t *testing.T, ctx context.Context, db *conn.DB) {
		category := NewCategory()
		category.Name = "cats"
		record := NewRecord()
		record.SetCategory(category)
		ormtest.AssertNoError(t, category.Save(ctx, db))
		ormtest.AssertNoError(t, record.Save(ctx, db))
		category.Name = "dogs"
		ormtest.AssertNumQueries(t, db, 0, func() {
			if category.ID != record.CategoryID {
				t.Fatalf("expected category.ID=%d == record.CategoryID=%d", category.ID, record.CategoryID)
			}
			gotCat, err := record.Category(ctx, db)
			ormtest.AssertNoError(t, err)
			if gotCat.Name != category.Name {
				t.Fatalf("expected %q, got %q", category.Name, gotCat.Name)
			}
		})
	})

	tc.RunCtx("ManyToOneTests/test_save_nullable_fk_after_parent", func(t *testing.T, ctx context.Context, db *conn.DB) {
		parent := NewParent()
		child := NewChildNullableParent()
		child.SetParent(parent)
		ormtest.AssertNoError(t, parent.Save(ctx, db))
		ormtest.AssertNoError(t, child.Save(ctx, db))
		ormtest.AssertNoError(t, child.RefreshFromDB(ctx, db))
		gotParent, err := child.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotParent, parent) {
			t.Fatalf("expected %v, got %v", parent, gotParent)
		}
	})

	tc.RunCtx("ManyToOneTests/test_save_nullable_fk_after_parent_with_to_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		parent := NewParent()
		parent.Name = "jeff"
		child := NewToFieldChild()
		child.SetParent(parent)
		ormtest.AssertNoError(t, parent.Save(ctx, db))
		ormtest.AssertNoError(t, child.Save(ctx, db))
		ormtest.AssertNoError(t, child.RefreshFromDB(ctx, db))
		gotParent, err := child.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotParent, parent) {
			t.Fatalf("expected %v, got %v", parent, gotParent)
		}
		if child.ParentID != parent.Name {
			t.Fatalf("expected child.ParentID=%q, got %q", parent.Name, child.ParentID)
		}
	})

	tc.RunCtx("ManyToOneTests/test_save_fk_after_parent_with_non_numeric_pk_set_on_child", func(t *testing.T, ctx context.Context, db *conn.DB) {
		parent := NewParentStringPrimaryKey()
		child := NewChildStringPrimaryKeyParent()
		child.SetParent(parent)
		child.CachedParent().Name = "jeff"
		ormtest.AssertNoError(t, parent.Save(ctx, db))
		ormtest.AssertNoError(t, child.Save(ctx, db))
		ormtest.AssertNoError(t, child.RefreshFromDB(ctx, db))
		gotParent, err := child.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotParent, parent) {
			t.Fatalf("expected %v, got %v", parent, gotParent)
		}
		if child.ParentID != parent.Name {
			t.Fatalf("expected child.ParentID=%q, got %q", parent.Name, child.ParentID)
		}
	})

	tc.RunCtx("ManyToOneTests/test_fk_to_bigautofield", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ch, err := CityObjects(db).Create(ctx, orm.KV{"name": "Chicago"})
		ormtest.AssertNoError(t, err)
		_, err = DistrictObjects(db).Create(ctx, orm.KV{"city": ch, "name": "Far South"})
		ormtest.AssertNoError(t, err)
		_, err = DistrictObjects(db).Create(ctx, orm.KV{"city": ch, "name": "North"})
		ormtest.AssertNoError(t, err)

		ny, err := CityObjects(db).Create(ctx, orm.KV{"name": "New York", "id": int64(1) << 33})
		ormtest.AssertNoError(t, err)
		_, err = DistrictObjects(db).Create(ctx, orm.KV{"city": ny, "name": "Brooklyn"})
		ormtest.AssertNoError(t, err)
		_, err = DistrictObjects(db).Create(ctx, orm.KV{"city": ny, "name": "Manhattan"})
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("ManyToOneTests/test_fk_to_smallautofield", func(t *testing.T, ctx context.Context, db *conn.DB) {
		us, err := CountryObjects(db).Create(ctx, orm.KV{"name": "United States"})
		ormtest.AssertNoError(t, err)
		_, err = CityObjects(db).Create(ctx, orm.KV{"country": us, "name": "Chicago"})
		ormtest.AssertNoError(t, err)
		_, err = CityObjects(db).Create(ctx, orm.KV{"country": us, "name": "New York"})
		ormtest.AssertNoError(t, err)

		uk, err := CountryObjects(db).Create(ctx, orm.KV{"name": "United Kingdom", "id": int64(1) << 11})
		ormtest.AssertNoError(t, err)
		_, err = CityObjects(db).Create(ctx, orm.KV{"country": uk, "name": "London"})
		ormtest.AssertNoError(t, err)
		_, err = CityObjects(db).Create(ctx, orm.KV{"country": uk, "name": "Edinburgh"})
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("ManyToOneTests/test_multiple_foreignkeys", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c1, err := CategoryObjects(db).Create(ctx, orm.KV{"name": "First"})
		ormtest.AssertNoError(t, err)
		c2, err := CategoryObjects(db).Create(ctx, orm.KV{"name": "Second"})
		ormtest.AssertNoError(t, err)
		c3, err := CategoryObjects(db).Create(ctx, orm.KV{"name": "Third"})
		ormtest.AssertNoError(t, err)
		r1, err := RecordObjects(db).Create(ctx, orm.KV{"category": c1})
		ormtest.AssertNoError(t, err)
		r2Rec, err := RecordObjects(db).Create(ctx, orm.KV{"category": c1})
		ormtest.AssertNoError(t, err)
		r3, err := RecordObjects(db).Create(ctx, orm.KV{"category": c2})
		ormtest.AssertNoError(t, err)
		r4, err := RecordObjects(db).Create(ctx, orm.KV{"category": c2})
		ormtest.AssertNoError(t, err)
		r5, err := RecordObjects(db).Create(ctx, orm.KV{"category": c3})
		ormtest.AssertNoError(t, err)

		_, err = RelationObjects(db).Create(ctx, orm.KV{"left": r1, "right": r2Rec})
		ormtest.AssertNoError(t, err)
		_, err = RelationObjects(db).Create(ctx, orm.KV{"left": r3, "right": r4})
		ormtest.AssertNoError(t, err)
		rel, err := RelationObjects(db).Create(ctx, orm.KV{"left": r1, "right": r3})
		ormtest.AssertNoError(t, err)
		_, err = RelationObjects(db).Create(ctx, orm.KV{"left": r5, "right": r2Rec})
		ormtest.AssertNoError(t, err)
		_, err = RelationObjects(db).Create(ctx, orm.KV{"left": r3, "right": r2Rec})
		ormtest.AssertNoError(t, err)

		q1 := RelationObjects(db).Filter(orm.KV{
			"left__category__name__in":  []string{"First"},
			"right__category__name__in": []string{"Second"},
		})
		ormtest.AssertQuerySetEqual(t, ctx, q1, []any{rel})

		q2 := CategoryObjects(db).Filter(orm.KV{
			"record__left_set__right__category__name": "Second",
		}).OrderBy("name")
		ormtest.AssertQuerySetEqual(t, ctx, q2, []any{c1, c2})

		p, err := ParentObjects(db).Create(ctx, orm.KV{"name": "Parent"})
		ormtest.AssertNoError(t, err)
		c, err := ChildObjects(db).Create(ctx, orm.KV{"name": "Child", "parent": p})
		ormtest.AssertNoError(t, err)
		_, err = ChildObjects(db).Create(ctx, orm.KV{"name": "Grandchild", "parent": c})
		assertFieldErrorContains(t, err, `"Child.parent" must be a "Parent" instance.`)
	})

	tc.RunCtx("ManyToOneTests/test_fk_instantiation_outside_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		cat := orm.NewForeignKey("cat", "many_to_one.Category", orm.WithTargetMeta(CategoryMeta))
		relFields := cat.ForeignRelatedFields()
		if len(relFields) != 1 || relFields[0].Name() != "id" {
			t.Fatalf("expected [id], got %v", relFields)
		}
	})

	tc.RunCtx("ManyToOneTests/test_relation_unsaved", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ThirdObjects(db).Create(ctx, orm.KV{"name": "Third 1"})
		ormtest.AssertNoError(t, err)
		_, err = ThirdObjects(db).Create(ctx, orm.KV{"name": "Third 2"})
		ormtest.AssertNoError(t, err)
		th := NewThird()
		th.Name = "testing"
		_, err = th.ChildSet(db)
		assertFieldErrorContains(t, err, "'Third' instance needs to have a primary key value before this relationship can be used.")

		ormtest.AssertNoError(t, th.Save(ctx, db))
		thChildren, err := th.ChildSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 1, func() {
			cnt, err := thChildren.Count(ctx)
			ormtest.AssertNoError(t, err)
			if cnt != 0 {
				t.Fatalf("expected count=0, got %d", cnt)
			}
		})
	})

	tc.RunCtx("ManyToOneTests/test_related_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		publicSchool, err := SchoolObjects(db).Create(ctx, orm.KV{"is_public": true})
		ormtest.AssertNoError(t, err)
		publicStudent, err := StudentObjects(db).Create(ctx, orm.KV{"school": publicSchool})
		ormtest.AssertNoError(t, err)

		privateSchool, err := SchoolObjects(db).Create(ctx, orm.KV{"is_public": false})
		ormtest.AssertNoError(t, err)
		privateStudent, err := StudentObjects(db).Create(ctx, orm.KV{"school": privateSchool})
		ormtest.AssertNoError(t, err)

		// Only one school is available via default manager due to custom SchoolManager.
		ormtest.AssertQuerySetEqual(t, ctx, SchoolObjects(db).All(), []any{publicSchool})

		gotPub, err := publicStudent.School(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotPub, publicSchool) {
			t.Fatalf("expected %v, got %v", publicSchool, gotPub)
		}

		// Base manager is used so student can still access private school.
		gotPriv, err := privateStudent.School(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotPriv, privateSchool) {
			t.Fatalf("expected %v, got %v", privateSchool, gotPriv)
		}

		SchoolMeta.BaseManagerUsesDefault = true
		defer func() { SchoolMeta.BaseManagerUsesDefault = false }()

		freshPrivStudent, err := StudentObjects(db).Get(ctx, orm.KV{"pk": privateStudent.PK()})
		ormtest.AssertNoError(t, err)
		_, err = freshPrivStudent.School(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
	})

	tc.RunCtx("ManyToOneTests/test_hasattr_related_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		unsavedArt := NewArticle()
		_, err := unsavedArt.Reporter(ctx, db)
		ormtest.AssertDoesNotExist(t, err)
	})

	tc.RunCtx("ManyToOneTests/test_create_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := CityObjects(db).Create(ctx, orm.KV{"name": "Musical City"})
		ormtest.AssertNoError(t, err)
		d1, err := DistrictObjects(db).Create(ctx, orm.KV{"name": "Ladida", "city": c})
		ormtest.AssertNoError(t, err)
		city, err := CityObjects(db).PrefetchRelated("districts").Get(ctx, orm.KV{"id": c.ID})
		ormtest.AssertNoError(t, err)
		cityDistricts, err := city.Districts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, cityDistricts.All(), []any{d1})
		d2, err := cityDistricts.Create(ctx, orm.KV{"name": "Goa"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, cityDistricts.All(), []any{d1, d2}, false)
	})

	tc.RunCtx("ManyToOneTests/test_clear_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := CityObjects(db).Create(ctx, orm.KV{"name": "Musical City"})
		ormtest.AssertNoError(t, err)
		d, err := DistrictObjects(db).Create(ctx, orm.KV{"name": "Ladida", "city": c})
		ormtest.AssertNoError(t, err)
		city, err := CityObjects(db).PrefetchRelated("districts").Get(ctx, orm.KV{"id": c.ID})
		ormtest.AssertNoError(t, err)
		cityDistricts, err := city.Districts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, cityDistricts.All(), []any{d})
		ormtest.AssertNoError(t, cityDistricts.Clear(ctx))
		ormtest.AssertQuerySetEqual(t, ctx, cityDistricts.All(), []any{})
	})

	tc.RunCtx("ManyToOneTests/test_remove_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := CityObjects(db).Create(ctx, orm.KV{"name": "Musical City"})
		ormtest.AssertNoError(t, err)
		d, err := DistrictObjects(db).Create(ctx, orm.KV{"name": "Ladida", "city": c})
		ormtest.AssertNoError(t, err)
		city, err := CityObjects(db).PrefetchRelated("districts").Get(ctx, orm.KV{"id": c.ID})
		ormtest.AssertNoError(t, err)
		cityDistricts, err := city.Districts(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, cityDistricts.All(), []any{d})
		ormtest.AssertNoError(t, cityDistricts.Remove(ctx, d))
		ormtest.AssertQuerySetEqual(t, ctx, cityDistricts.All(), []any{})
	})

	tc.RunCtx("ManyToOneTests/test_add_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := CityObjects(db).Create(ctx, orm.KV{"name": "Musical City"})
		ormtest.AssertNoError(t, err)
		_, err = DistrictObjects(db).Create(ctx, orm.KV{"name": "Ladida", "city": c})
		ormtest.AssertNoError(t, err)
		d2, err := DistrictObjects(db).Create(ctx, orm.KV{"name": "Ladidu"})
		ormtest.AssertNoError(t, err)
		city, err := CityObjects(db).PrefetchRelated("districts").Get(ctx, orm.KV{"id": c.ID})
		ormtest.AssertNoError(t, err)
		cityDistricts, err := city.Districts(db)
		ormtest.AssertNoError(t, err)
		cnt, err := cityDistricts.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		ormtest.AssertNoError(t, cityDistricts.Add(ctx, d2))
		cnt, err = cityDistricts.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count=2, got %d", cnt)
		}
	})

	tc.RunCtx("ManyToOneTests/test_set_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := CityObjects(db).Create(ctx, orm.KV{"name": "Musical City"})
		ormtest.AssertNoError(t, err)
		_, err = DistrictObjects(db).Create(ctx, orm.KV{"name": "Ladida", "city": c})
		ormtest.AssertNoError(t, err)
		d2, err := DistrictObjects(db).Create(ctx, orm.KV{"name": "Ladidu"})
		ormtest.AssertNoError(t, err)
		city, err := CityObjects(db).PrefetchRelated("districts").Get(ctx, orm.KV{"id": c.ID})
		ormtest.AssertNoError(t, err)
		cityDistricts, err := city.Districts(db)
		ormtest.AssertNoError(t, err)
		cnt, err := cityDistricts.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		ormtest.AssertNoError(t, cityDistricts.Set(ctx, []orm.Model{d2}))
		ormtest.AssertQuerySetEqual(t, ctx, cityDistricts.All(), []any{d2})
	})

	tc.RunCtx("ManyToOneTests/test_add_then_remove_after_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		c, err := CityObjects(db).Create(ctx, orm.KV{"name": "Musical City"})
		ormtest.AssertNoError(t, err)
		_, err = DistrictObjects(db).Create(ctx, orm.KV{"name": "Ladida", "city": c})
		ormtest.AssertNoError(t, err)
		d2, err := DistrictObjects(db).Create(ctx, orm.KV{"name": "Ladidu"})
		ormtest.AssertNoError(t, err)
		city, err := CityObjects(db).PrefetchRelated("districts").Get(ctx, orm.KV{"id": c.ID})
		ormtest.AssertNoError(t, err)
		cityDistricts, err := city.Districts(db)
		ormtest.AssertNoError(t, err)
		cnt, err := cityDistricts.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
		ormtest.AssertNoError(t, cityDistricts.Add(ctx, d2))
		cnt, err = cityDistricts.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected count=2, got %d", cnt)
		}
		ormtest.AssertNoError(t, cityDistricts.Remove(ctx, d2))
		cnt, err = cityDistricts.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("expected count=1, got %d", cnt)
		}
	})

	tc.RunCtx("ManyToOneTests/test_cached_relation_invalidated_on_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
		aLocal, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		rep1, err := aLocal.Reporter(ctx, db) // caches aLocal.reporter
		ormtest.AssertNoError(t, err)
		if !orm.Equal(rep1, r) {
			t.Fatalf("expected %v, got %v", r, rep1)
		}
		aLocal.ReporterID = r2.ID
		ormtest.AssertNoError(t, aLocal.Save(ctx, db))
		rep2, err := aLocal.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(rep2, r2) {
			t.Fatalf("expected %v, got %v", r2, rep2)
		}
	})

	tc.RunCtx("ManyToOneTests/test_cached_foreign_key_with_to_field_not_cleared_by_save", func(t *testing.T, ctx context.Context, db *conn.DB) {
		parent, err := ParentObjects(db).Create(ctx, orm.KV{"name": "a"})
		ormtest.AssertNoError(t, err)
		child, err := ToFieldChildObjects(db).Create(ctx, orm.KV{"parent": parent})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 0, func() {
			gotParent, err := child.Parent(ctx, db)
			ormtest.AssertNoError(t, err)
			if gotParent != parent {
				t.Fatalf("expected exact same parent pointer")
			}
		})
	})

	tc.RunCtx("ManyToOneTests/test_reverse_foreign_key_instance_to_field_caching", func(t *testing.T, ctx context.Context, db *conn.DB) {
		parent, err := ParentObjects(db).Create(ctx, orm.KV{"name": "a"})
		ormtest.AssertNoError(t, err)
		_, err = ToFieldChildObjects(db).Create(ctx, orm.KV{"parent": parent})
		ormtest.AssertNoError(t, err)
		children, err := parent.ToFieldChildren(db)
		ormtest.AssertNoError(t, err)
		childRaw, err := children.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		child := childRaw.(*ToFieldChild)
		ormtest.AssertNumQueries(t, db, 0, func() {
			gotParent, err := child.Parent(ctx, db)
			ormtest.AssertNoError(t, err)
			if gotParent != parent {
				t.Fatalf("expected exact same parent pointer")
			}
		})
	})

	tc.RunCtx("ManyToOneTests/test_add_remove_set_by_pk_raises", func(t *testing.T, ctx context.Context, db *conn.DB) {
		usa, err := CountryObjects(db).Create(ctx, orm.KV{"name": "United States"})
		ormtest.AssertNoError(t, err)
		chicago, err := CityObjects(db).Create(ctx, orm.KV{"name": "Chicago"})
		ormtest.AssertNoError(t, err)
		_ = chicago
		usaCities, err := usa.Cities(db)
		ormtest.AssertNoError(t, err)
		// Go RelatedManager is statically typed to orm.Model; wrong/nil model values raise FieldError.
		assertFieldErrorContains(t, usaCities.Add(ctx, usa), `"City" instance expected`)
		assertFieldErrorContains(t, usaCities.Remove(ctx, usa), `"City" instance expected`)
		assertFieldErrorContains(t, usaCities.Set(ctx, []orm.Model{usa}), `"City" instance expected`)
	})

	tc.RunCtx("ManyToOneTests/test_get_prefetch_queryset_warning", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := CityObjects(db).Create(ctx, orm.KV{"name": "Chicago"})
		ormtest.AssertNoError(t, err)
		cities, err := CityObjects(db).All().FetchModels(ctx)
		ormtest.AssertNoError(t, err)
		countryField, err := CityMeta.GetField("country")
		ormtest.AssertNoError(t, err)
		fk := countryField.(*orm.ForeignKey)
		res, err := fk.GetPrefetchQueryset(db, cities)
		ormtest.AssertNoError(t, err)
		if res.QuerySet == nil {
			t.Fatal("expected non-nil prefetch QuerySet")
		}
	})

	tc.RunCtx("ManyToOneTests/test_get_prefetch_queryset_reverse_warning", func(t *testing.T, ctx context.Context, db *conn.DB) {
		usa, err := CountryObjects(db).Create(ctx, orm.KV{"name": "United States"})
		ormtest.AssertNoError(t, err)
		_, err = CityObjects(db).Create(ctx, orm.KV{"name": "Chicago"})
		ormtest.AssertNoError(t, err)
		countries, err := CountryObjects(db).All().FetchModels(ctx)
		ormtest.AssertNoError(t, err)
		usaCities, err := usa.Cities(db)
		ormtest.AssertNoError(t, err)
		res, err := usaCities.GetPrefetchQueryset(countries)
		ormtest.AssertNoError(t, err)
		if res.QuerySet == nil {
			t.Fatal("expected non-nil prefetch QuerySet")
		}
	})

	tc.RunCtx("ManyToOneTests/test_get_prefetch_querysets_invalid_querysets_length", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := CityObjects(db).Create(ctx, orm.KV{"name": "Chicago"})
		ormtest.AssertNoError(t, err)
		cities, err := CityObjects(db).All().FetchModels(ctx)
		ormtest.AssertNoError(t, err)
		countryField, err := CityMeta.GetField("country")
		ormtest.AssertNoError(t, err)
		fk := countryField.(*orm.ForeignKey)
		_, err = fk.GetPrefetchQuerysets(db, cities, CountryObjects(db).All(), CountryObjects(db).All())
		assertFieldErrorContains(t, err, "querysets argument of get_prefetch_querysets() should have a length of 1.")
	})

	tc.RunCtx("ManyToOneTests/test_get_prefetch_querysets_reverse_invalid_querysets_length", func(t *testing.T, ctx context.Context, db *conn.DB) {
		usa, err := CountryObjects(db).Create(ctx, orm.KV{"name": "United States"})
		ormtest.AssertNoError(t, err)
		_, err = CityObjects(db).Create(ctx, orm.KV{"name": "Chicago"})
		ormtest.AssertNoError(t, err)
		countries, err := CountryObjects(db).All().FetchModels(ctx)
		ormtest.AssertNoError(t, err)
		usaCities, err := usa.Cities(db)
		ormtest.AssertNoError(t, err)
		_, err = usaCities.GetPrefetchQuerysets(countries, CityObjects(db).All(), CityObjects(db).All())
		assertFieldErrorContains(t, err, "querysets argument of get_prefetch_querysets() should have a length of 1.")
	})
}
