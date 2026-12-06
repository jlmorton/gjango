package dates

import (
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func d(year int, month time.Month, day int) types.Date {
	return types.Date{Year: year, Month: month, Day: day}
}

func dt(year int, month time.Month, day, hour, min, sec int) time.Time {
	return time.Date(year, month, day, hour, min, sec, 0, time.UTC)
}

func TestDates(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	suite.RunTestCase("DatesTests/test_related_model_traverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		a1, err := ArticleObjects(db).Create(ctx, orm.KV{
			"title":    "First one",
			"pub_date": d(2005, 7, 28),
		})
		ormtest.AssertNoError(t, err)
		a2, err := ArticleObjects(db).Create(ctx, orm.KV{
			"title":    "Another one",
			"pub_date": d(2010, 7, 28),
		})
		ormtest.AssertNoError(t, err)
		a3, err := ArticleObjects(db).Create(ctx, orm.KV{
			"title":    "Third one, in the first day",
			"pub_date": d(2005, 7, 28),
		})
		ormtest.AssertNoError(t, err)

		a1Comments, err := a1.Comments(db)
		ormtest.AssertNoError(t, err)
		_, err = a1Comments.Create(ctx, orm.KV{
			"text":     "Im the HULK!",
			"pub_date": d(2005, 7, 28),
		})
		ormtest.AssertNoError(t, err)
		_, err = a1Comments.Create(ctx, orm.KV{
			"text":     "HULK SMASH!",
			"pub_date": d(2005, 7, 29),
		})
		ormtest.AssertNoError(t, err)

		a2Comments, err := a2.Comments(db)
		ormtest.AssertNoError(t, err)
		_, err = a2Comments.Create(ctx, orm.KV{
			"text":     "LMAO",
			"pub_date": d(2010, 7, 28),
		})
		ormtest.AssertNoError(t, err)

		a3Comments, err := a3.Comments(db)
		ormtest.AssertNoError(t, err)
		_, err = a3Comments.Create(ctx, orm.KV{
			"text":     "+1",
			"pub_date": d(2005, 8, 29),
		})
		ormtest.AssertNoError(t, err)

		c, err := CategoryObjects(db).Create(ctx, orm.KV{"name": "serious-news"})
		ormtest.AssertNoError(t, err)
		cArticles, err := c.Articles(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, cArticles.Add(ctx, a1, a3))

		got, err := CommentObjects(db).Dates(ctx, "article__pub_date", "year", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []types.Date{d(2005, 1, 1), d(2010, 1, 1)})

		got, err = CommentObjects(db).Dates(ctx, "article__pub_date", "month", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []types.Date{d(2005, 7, 1), d(2010, 7, 1)})

		got, err = CommentObjects(db).Dates(ctx, "article__pub_date", "week", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []types.Date{d(2005, 7, 25), d(2010, 7, 26)})

		got, err = CommentObjects(db).Dates(ctx, "article__pub_date", "day", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []types.Date{d(2005, 7, 28), d(2010, 7, 28)})

		got, err = ArticleObjects(db).Dates(ctx, "comments__pub_date", "day", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []types.Date{
			d(2005, 7, 28),
			d(2005, 7, 29),
			d(2005, 8, 29),
			d(2010, 7, 28),
		})

		got, err = ArticleObjects(db).Dates(ctx, "comments__approval_date", "day", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []types.Date{})

		got, err = CategoryObjects(db).Dates(ctx, "articles__pub_date", "day", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []types.Date{d(2005, 7, 28)})
	})

	suite.RunTestCase("DatesTests/test_dates_fails_when_no_arguments_are_provided", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		// In Python: Article.objects.dates() raises TypeError.
		// In Go, Dates(ctx, field, kind, order) enforces arguments at compile time;
		// passing empty arguments also returns an error.
		_, err := ArticleObjects(db).Dates(ctx, "", "", "")
		if err == nil {
			t.Fatal("expected error when empty arguments are provided to Dates")
		}
	})

	suite.RunTestCase("DatesTests/test_dates_fails_when_given_invalid_field_argument", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := ArticleObjects(db).Dates(ctx, "invalid_field", "year", "ASC")
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		want := "Cannot resolve keyword 'invalid_field' into field. Choices are: categories, comments, id, pub_date, pub_datetime, title"
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("expected error containing %q, got %q", want, err.Error())
		}
	})

	suite.RunTestCase("DatesTests/test_dates_fails_when_given_invalid_kind_argument", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := ArticleObjects(db).Dates(ctx, "pub_date", "bad_kind", "ASC")
		if err == nil || !strings.Contains(err.Error(), "'kind' must be one of 'year', 'month', 'week', or 'day'.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	suite.RunTestCase("DatesTests/test_dates_fails_when_given_invalid_order_argument", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := ArticleObjects(db).Dates(ctx, "pub_date", "year", "bad order")
		if err == nil || !strings.Contains(err.Error(), "'order' must be either 'ASC' or 'DESC'.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	suite.RunTestCase("DatesTests/test_dates_trunc_datetime_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		dts := []time.Time{
			dt(2015, 10, 21, 18, 1, 0),
			dt(2015, 10, 21, 18, 2, 0),
			dt(2015, 10, 22, 18, 1, 0),
			dt(2015, 10, 22, 18, 2, 0),
		}
		articles := make([]*Article, len(dts))
		for i, pubDT := range dts {
			a := NewArticle()
			a.PubDate = d(pubDT.Year(), pubDT.Month(), pubDT.Day())
			a.PubDatetime = pubDT
			articles[i] = a
		}
		_, err := ArticleObjects(db).BulkCreate(ctx, articles)
		ormtest.AssertNoError(t, err)

		got, err := ArticleObjects(db).Dates(ctx, "pub_datetime", "day", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []types.Date{
			d(2015, 10, 21),
			d(2015, 10, 22),
		})
	})

	suite.RunTestCase("DatesTests/test_dates_avoid_datetime_cast", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("Test checks MySQL query syntax")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"pub_date": d(2015, 10, 21)})
		ormtest.AssertNoError(t, err)
		for _, kind := range []string{"day", "month", "year"} {
			q, err := ArticleObjects(db).All().RawQuery().Dates("pub_date", kind, "ASC")
			ormtest.AssertNoError(t, err)
			sqlStr, _, err := orm.NewSQLCompiler(q, db.Backend()).AsSQL(true, true)
			ormtest.AssertNoError(t, err)
			if kind == "day" {
				if !strings.Contains(sqlStr, "DATE(") {
					t.Fatalf("expected DATE( in %q", sqlStr)
				}
			} else if !strings.Contains(sqlStr, " AS DATE)") {
				t.Fatalf("expected AS DATE) in %q", sqlStr)
			}
		}
	})
}
