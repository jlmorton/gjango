package datetimes

import (
	"fmt"
	"iter"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func dt(year int, month time.Month, day, hour, min, sec int) time.Time {
	return time.Date(year, month, day, hour, min, sec, 0, time.UTC)
}

func d(year int, month time.Month, day int) types.Date {
	return types.Date{Year: year, Month: month, Day: day}
}

func TestDateTimes(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	suite.RunTestCase("DateTimesTests/test_related_model_traverse", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		a1, err := ArticleObjects(db).Create(ctx, orm.KV{
			"title":    "First one",
			"pub_date": dt(2005, 7, 28, 9, 0, 0),
		})
		ormtest.AssertNoError(t, err)
		a2, err := ArticleObjects(db).Create(ctx, orm.KV{
			"title":    "Another one",
			"pub_date": dt(2010, 7, 28, 10, 0, 0),
		})
		ormtest.AssertNoError(t, err)
		a3, err := ArticleObjects(db).Create(ctx, orm.KV{
			"title":    "Third one, in the first day",
			"pub_date": dt(2005, 7, 28, 17, 0, 0),
		})
		ormtest.AssertNoError(t, err)

		a1Comments, err := a1.Comments(db)
		ormtest.AssertNoError(t, err)
		_, err = a1Comments.Create(ctx, orm.KV{
			"text":     "Im the HULK!",
			"pub_date": dt(2005, 7, 28, 9, 30, 0),
		})
		ormtest.AssertNoError(t, err)
		_, err = a1Comments.Create(ctx, orm.KV{
			"text":     "HULK SMASH!",
			"pub_date": dt(2005, 7, 29, 1, 30, 0),
		})
		ormtest.AssertNoError(t, err)

		a2Comments, err := a2.Comments(db)
		ormtest.AssertNoError(t, err)
		_, err = a2Comments.Create(ctx, orm.KV{
			"text":     "LMAO",
			"pub_date": dt(2010, 7, 28, 10, 10, 10),
		})
		ormtest.AssertNoError(t, err)

		a3Comments, err := a3.Comments(db)
		ormtest.AssertNoError(t, err)
		_, err = a3Comments.Create(ctx, orm.KV{
			"text":     "+1",
			"pub_date": dt(2005, 8, 29, 10, 10, 10),
		})
		ormtest.AssertNoError(t, err)

		c, err := CategoryObjects(db).Create(ctx, orm.KV{"name": "serious-news"})
		ormtest.AssertNoError(t, err)
		cArticles, err := c.Articles(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, cArticles.Add(ctx, a1, a3))

		got, err := CommentObjects(db).Datetimes(ctx, "article__pub_date", "year", "ASC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{dt(2005, 1, 1, 0, 0, 0), dt(2010, 1, 1, 0, 0, 0)})

		got, err = CommentObjects(db).Datetimes(ctx, "article__pub_date", "month", "ASC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{dt(2005, 7, 1, 0, 0, 0), dt(2010, 7, 1, 0, 0, 0)})

		got, err = CommentObjects(db).Datetimes(ctx, "article__pub_date", "week", "ASC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{dt(2005, 7, 25, 0, 0, 0), dt(2010, 7, 26, 0, 0, 0)})

		got, err = CommentObjects(db).Datetimes(ctx, "article__pub_date", "day", "ASC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{dt(2005, 7, 28, 0, 0, 0), dt(2010, 7, 28, 0, 0, 0)})

		got, err = ArticleObjects(db).Datetimes(ctx, "comments__pub_date", "day", "ASC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{
			dt(2005, 7, 28, 0, 0, 0),
			dt(2005, 7, 29, 0, 0, 0),
			dt(2005, 8, 29, 0, 0, 0),
			dt(2010, 7, 28, 0, 0, 0),
		})

		got, err = ArticleObjects(db).Datetimes(ctx, "comments__approval_date", "day", "ASC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{})

		got, err = CategoryObjects(db).Datetimes(ctx, "articles__pub_date", "day", "ASC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{dt(2005, 7, 28, 0, 0, 0)})
	})

	suite.RunTestCase("DateTimesTests/test_21432", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		now := time.Now().UTC().Truncate(time.Second)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{"title": "First one", "pub_date": now})
		ormtest.AssertNoError(t, err)

		qs := ArticleObjects(db).All()
		qs.RawQuery().Config = &orm.Config{UseTZ: true, TimeZone: time.UTC}
		got, err := qs.Datetimes(ctx, "pub_date", "second", "ASC", time.UTC)
		ormtest.AssertNoError(t, err)
		if len(got) != 1 || !got[0].Equal(now) {
			t.Fatalf("got %v, want [%v]", got, now)
		}
	})

	suite.RunTestCase("DateTimesTests/test_datetimes_returns_available_dates_for_given_scope_and_given_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		pubDates := []time.Time{
			dt(2005, 7, 28, 12, 15, 0),
			dt(2005, 7, 29, 2, 15, 0),
			dt(2005, 7, 30, 5, 15, 0),
			dt(2005, 7, 31, 19, 15, 0),
		}
		for i, pubDate := range pubDates {
			a := NewArticle()
			a.PubDate = pubDate
			a.Title = fmt.Sprintf("title #%d", i)
			ormtest.AssertNoError(t, a.Save(ctx, db))
		}

		got, err := ArticleObjects(db).Datetimes(ctx, "pub_date", "year", "", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{dt(2005, 1, 1, 0, 0, 0)})

		got, err = ArticleObjects(db).Datetimes(ctx, "pub_date", "month", "", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{dt(2005, 7, 1, 0, 0, 0)})

		got, err = ArticleObjects(db).Datetimes(ctx, "pub_date", "week", "", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{dt(2005, 7, 25, 0, 0, 0)})

		expectedAsc := []time.Time{
			dt(2005, 7, 28, 0, 0, 0),
			dt(2005, 7, 29, 0, 0, 0),
			dt(2005, 7, 30, 0, 0, 0),
			dt(2005, 7, 31, 0, 0, 0),
		}
		got, err = ArticleObjects(db).Datetimes(ctx, "pub_date", "day", "", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, expectedAsc)

		got, err = ArticleObjects(db).Datetimes(ctx, "pub_date", "day", "ASC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, expectedAsc)

		expectedDesc := []time.Time{
			dt(2005, 7, 31, 0, 0, 0),
			dt(2005, 7, 30, 0, 0, 0),
			dt(2005, 7, 29, 0, 0, 0),
			dt(2005, 7, 28, 0, 0, 0),
		}
		got, err = ArticleObjects(db).Datetimes(ctx, "pub_date", "day", "DESC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, expectedDesc)
	})

	suite.RunTestCase("DateTimesTests/test_datetimes_has_lazy_iterator", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		pubDates := []time.Time{
			dt(2005, 7, 28, 12, 15, 0),
			dt(2005, 7, 29, 2, 15, 0),
			dt(2005, 7, 30, 5, 15, 0),
			dt(2005, 7, 31, 19, 15, 0),
		}
		for i, pubDate := range pubDates {
			a := NewArticle()
			a.PubDate = pubDate
			a.Title = fmt.Sprintf("title #%d", i)
			ormtest.AssertNoError(t, a.Save(ctx, db))
		}

		var it iter.Seq2[time.Time, error]
		ormtest.AssertNumQueries(t, db, 0, func() {
			it = ArticleObjects(db).DatetimesIterator(ctx, "pub_date", "day", "DESC", nil)
		})

		var dates []time.Time
		ormtest.AssertNumQueries(t, db, 1, func() {
			for item, err := range it {
				ormtest.AssertNoError(t, err)
				dates = append(dates, item)
			}
		})
		ormtest.AssertValuesEqual(t, dates, []time.Time{
			dt(2005, 7, 31, 0, 0, 0),
			dt(2005, 7, 30, 0, 0, 0),
			dt(2005, 7, 29, 0, 0, 0),
			dt(2005, 7, 28, 0, 0, 0),
		})
	})

	suite.RunTestCase("DateTimesTests/test_datetimes_disallows_date_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		pubDT := dt(2005, 7, 28, 12, 15, 0)
		_, err := ArticleObjects(db).Create(ctx, orm.KV{
			"pub_date":     pubDT,
			"published_on": d(2005, 7, 28),
			"title":        "Don't put dates into datetime functions!",
		})
		ormtest.AssertNoError(t, err)

		_, err = ArticleObjects(db).Datetimes(ctx, "published_on", "second", "ASC", nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot truncate DateField 'published_on' to DateTimeField") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	suite.RunTestCase("DateTimesTests/test_datetimes_fails_when_given_invalid_kind_argument", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := ArticleObjects(db).Datetimes(ctx, "pub_date", "bad_kind", "ASC", nil)
		want := "'kind' must be one of 'year', 'month', 'week', 'day', 'hour', 'minute', or 'second'."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	suite.RunTestCase("DateTimesTests/test_datetimes_fails_when_given_invalid_order_argument", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := ArticleObjects(db).Datetimes(ctx, "pub_date", "year", "bad order", nil)
		want := "'order' must be either 'ASC' or 'DESC'."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
