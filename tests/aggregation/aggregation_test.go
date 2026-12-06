package aggregation

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func newAggregationSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	return ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})
}

type aggSeed struct {
	a1, a2, a3, a4, a5, a6, a7, a8, a9 *Author
	p1, p2, p3, p4, p5                 *Publisher
	b1, b2, b3, b4, b5, b6             *Book
	s1, s2, s3                         *Store
}

func seedAggregationData(ctx context.Context, db *conn.DB) (aggSeed, error) {
	var s aggSeed
	var err error
	s.a1, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Adrian Holovaty", "age": 34})
	if err != nil {
		return s, err
	}
	s.a2, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Jacob Kaplan-Moss", "age": 35})
	if err != nil {
		return s, err
	}
	s.a3, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Brad Dayley", "age": 45})
	if err != nil {
		return s, err
	}
	s.a4, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "James Bennett", "age": 29})
	if err != nil {
		return s, err
	}
	s.a5, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Jeffrey Forcier", "age": 37})
	if err != nil {
		return s, err
	}
	s.a6, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Paul Bissex", "age": 29})
	if err != nil {
		return s, err
	}
	s.a7, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Wesley J. Chun", "age": 25})
	if err != nil {
		return s, err
	}
	s.a8, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Peter Norvig", "age": 57})
	if err != nil {
		return s, err
	}
	s.a9, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Stuart Russell", "age": 46})
	if err != nil {
		return s, err
	}
	linkFriends := func(a *Author, fs ...any) error {
		rel, err := a.Friends(db)
		if err != nil {
			return err
		}
		return rel.Add(ctx, fs...)
	}
	if err = linkFriends(s.a1, s.a2, s.a4); err != nil {
		return s, err
	}
	if err = linkFriends(s.a2, s.a1, s.a7); err != nil {
		return s, err
	}
	if err = linkFriends(s.a4, s.a1); err != nil {
		return s, err
	}
	if err = linkFriends(s.a5, s.a6, s.a7); err != nil {
		return s, err
	}
	if err = linkFriends(s.a6, s.a5, s.a7); err != nil {
		return s, err
	}
	if err = linkFriends(s.a7, s.a2, s.a5, s.a6); err != nil {
		return s, err
	}
	if err = linkFriends(s.a8, s.a9); err != nil {
		return s, err
	}
	if err = linkFriends(s.a9, s.a8); err != nil {
		return s, err
	}

	s.p1, err = PublisherObjects(db).Create(ctx, orm.KV{"name": "Apress", "num_awards": 3, "duration": types.Duration(24 * time.Hour)})
	if err != nil {
		return s, err
	}
	s.p2, err = PublisherObjects(db).Create(ctx, orm.KV{"name": "Sams", "num_awards": 1, "duration": types.Duration(48 * time.Hour)})
	if err != nil {
		return s, err
	}
	s.p3, err = PublisherObjects(db).Create(ctx, orm.KV{"name": "Prentice Hall", "num_awards": 7})
	if err != nil {
		return s, err
	}
	s.p4, err = PublisherObjects(db).Create(ctx, orm.KV{"name": "Morgan Kaufmann", "num_awards": 9})
	if err != nil {
		return s, err
	}
	s.p5, err = PublisherObjects(db).Create(ctx, orm.KV{"name": "Jonno's House of Books", "num_awards": 0})
	if err != nil {
		return s, err
	}

	s.b1, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "159059725", "name": "The Definitive Guide to Django: Web Development Done Right",
		"pages": 447, "rating": 4.5, "price": mustDec("30.00"), "contact": s.a1, "publisher": s.p1, "pubdate": d(2007, 12, 6),
	})
	if err != nil {
		return s, err
	}
	s.b2, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "067232959", "name": "Sams Teach Yourself Django in 24 Hours",
		"pages": 528, "rating": 3.0, "price": mustDec("23.09"), "contact": s.a3, "publisher": s.p2, "pubdate": d(2008, 3, 3),
	})
	if err != nil {
		return s, err
	}
	s.b3, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "159059996", "name": "Practical Django Projects",
		"pages": 300, "rating": 4.0, "price": mustDec("29.69"), "contact": s.a4, "publisher": s.p1, "pubdate": d(2008, 6, 23),
	})
	if err != nil {
		return s, err
	}
	s.b4, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "013235613", "name": "Python Web Development with Django",
		"pages": 350, "rating": 4.0, "price": mustDec("29.69"), "contact": s.a5, "publisher": s.p3, "pubdate": d(2008, 11, 3),
	})
	if err != nil {
		return s, err
	}
	s.b5, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "013790395", "name": "Artificial Intelligence: A Modern Approach",
		"pages": 1132, "rating": 4.0, "price": mustDec("82.80"), "contact": s.a8, "publisher": s.p3, "pubdate": d(1995, 1, 15),
	})
	if err != nil {
		return s, err
	}
	s.b6, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "155860191", "name": "Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp",
		"pages": 946, "rating": 5.0, "price": mustDec("75.00"), "contact": s.a8, "publisher": s.p4, "pubdate": d(1991, 10, 15),
	})
	if err != nil {
		return s, err
	}

	linkAuthors := func(b *Book, as ...any) error {
		rel, err := b.Authors(db)
		if err != nil {
			return err
		}
		return rel.Add(ctx, as...)
	}
	if err = linkAuthors(s.b1, s.a1, s.a2); err != nil {
		return s, err
	}
	if err = linkAuthors(s.b2, s.a3); err != nil {
		return s, err
	}
	if err = linkAuthors(s.b3, s.a4); err != nil {
		return s, err
	}
	if err = linkAuthors(s.b4, s.a5, s.a6, s.a7); err != nil {
		return s, err
	}
	if err = linkAuthors(s.b5, s.a8, s.a9); err != nil {
		return s, err
	}
	if err = linkAuthors(s.b6, s.a8); err != nil {
		return s, err
	}

	s.s1, err = StoreObjects(db).Create(ctx, orm.KV{
		"name": "Amazon.com", "original_opening": dt(1994, 4, 23, 9, 17, 42), "friday_night_closing": types.Time{Hour: 23, Minute: 59, Second: 59},
	})
	if err != nil {
		return s, err
	}
	s.s2, err = StoreObjects(db).Create(ctx, orm.KV{
		"name": "Books.com", "original_opening": dt(2001, 3, 15, 11, 23, 37), "friday_night_closing": types.Time{Hour: 23, Minute: 59, Second: 59},
	})
	if err != nil {
		return s, err
	}
	s.s3, err = StoreObjects(db).Create(ctx, orm.KV{
		"name": "Mamma and Pappa's Books", "original_opening": dt(1945, 4, 25, 16, 24, 14), "friday_night_closing": types.Time{Hour: 21, Minute: 30},
	})
	if err != nil {
		return s, err
	}
	linkBooks := func(st *Store, bs ...any) error {
		rel, err := st.Books(db)
		if err != nil {
			return err
		}
		return rel.Add(ctx, bs...)
	}
	if err = linkBooks(s.s1, s.b1, s.b2, s.b3, s.b4, s.b5, s.b6); err != nil {
		return s, err
	}
	if err = linkBooks(s.s2, s.b1, s.b3, s.b5, s.b6); err != nil {
		return s, err
	}
	if err = linkBooks(s.s3, s.b3, s.b4, s.b6); err != nil {
		return s, err
	}
	return s, nil
}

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

type quint[A, B, C, D, E any] struct {
	A A
	B B
	C C
	D D
	E E
}

func TestAggregation(t *testing.T) {
	suite := newAggregationSuite(t)

	runAgg := func(name string, fn func(*testing.T, *ormtest.TestCase, aggSeed)) {
		suite.RunTestCase("AggregateTestCase/"+name, func(t *testing.T, tc *ormtest.TestCase) {
			s, err := seedAggregationData(tc.Ctx(), tc.DB())
			ormtest.AssertNoError(t, err)
			fn(t, tc, s)
		})
	}

	runAgg("test_empty_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		res, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{})
		ormtest.AssertNoError(t, err)
		if len(res) != 0 {
			t.Fatalf("got %v, want empty", res)
		}
	})

	runAgg("test_aggregate_in_order_by", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		_, err := AuthorObjects(tc.DB()).ValuesQuery("age").OrderBy(orm.Avg("book__rating")).Maps(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Using an aggregate in order_by() without also including it in annotate() is not allowed") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runAgg("test_single_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e := orm.Avg("age")
		vals, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{e.DefaultAlias(): e})
		ormtest.AssertNoError(t, err)
		assertApprox(t, vals["age__avg"], 37.4, 1)
	})

	runAgg("test_multiple_aggregates", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e1, e2 := orm.Sum("age"), orm.Avg("age")
		vals, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			e1.DefaultAlias(): e1, e2.DefaultAlias(): e2,
		})
		ormtest.AssertNoError(t, err)
		if mapInt(vals, "age__sum") != 337 {
			t.Fatalf("got age__sum=%v", vals["age__sum"])
		}
		assertApprox(t, vals["age__avg"], 37.4, 1)
	})

	runAgg("test_filter_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e := orm.Sum("age")
		vals, err := AuthorObjects(tc.DB()).Filter(orm.KV{"age__gt": 29}).Aggregate(tc.Ctx(), map[string]orm.Expression{e.DefaultAlias(): e})
		ormtest.AssertNoError(t, err)
		if mapInt(vals, "age__sum") != 254 {
			t.Fatalf("got %v, want 254", vals["age__sum"])
		}
	})

	runAgg("test_related_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e1 := orm.Avg("friends__age")
		v1, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{e1.DefaultAlias(): e1})
		ormtest.AssertNoError(t, err)
		assertApprox(t, v1["friends__age__avg"], 34.07, 2)

		e2 := orm.Avg("authors__age")
		v2, err := BookObjects(tc.DB()).Filter(orm.KV{"rating__lt": 4.5}).Aggregate(tc.Ctx(), map[string]orm.Expression{e2.DefaultAlias(): e2})
		ormtest.AssertNoError(t, err)
		assertApprox(t, v2["authors__age__avg"], 38.2857, 2)

		e3 := orm.Avg("book__rating")
		v3, err := AuthorObjects(tc.DB()).Filter(orm.KV{"name__contains": "a"}).Aggregate(tc.Ctx(), map[string]orm.Expression{e3.DefaultAlias(): e3})
		ormtest.AssertNoError(t, err)
		if mapFloat(v3, "book__rating__avg") != 4.0 {
			t.Fatalf("got %v, want 4.0", v3["book__rating__avg"])
		}

		e4 := orm.Sum("publisher__num_awards")
		v4, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{e4.DefaultAlias(): e4})
		ormtest.AssertNoError(t, err)
		if mapInt(v4, "publisher__num_awards__sum") != 30 {
			t.Fatalf("got %v, want 30", v4["publisher__num_awards__sum"])
		}

		e5 := orm.Sum("book__price")
		v5, err := PublisherObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{e5.DefaultAlias(): e5})
		ormtest.AssertNoError(t, err)
		assertDecEqual(t, v5["book__price__sum"], "270.27")
	})

	runAgg("test_aggregate_multi_join", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e1 := orm.Max("books__authors__age")
		v1, err := StoreObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{e1.DefaultAlias(): e1})
		ormtest.AssertNoError(t, err)
		if mapInt(v1, "books__authors__age__max") != 57 {
			t.Fatalf("got %v, want 57", v1["books__authors__age__max"])
		}
		e2 := orm.Min("book__publisher__num_awards")
		v2, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{e2.DefaultAlias(): e2})
		ormtest.AssertNoError(t, err)
		if mapInt(v2, "book__publisher__num_awards__min") != 1 {
			t.Fatalf("got %v, want 1", v2["book__publisher__num_awards__min"])
		}
	})

	runAgg("test_aggregate_alias", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		vals, err := StoreObjects(tc.DB()).Filter(orm.KV{"name": "Amazon.com"}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"amazon_mean": orm.Avg("books__rating"),
		})
		ormtest.AssertNoError(t, err)
		assertApprox(t, vals["amazon_mean"], 4.08, 2)
	})

	runAgg("test_aggregate_transform", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		vals, err := StoreObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"min_month": orm.Min("original_opening__month"),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(vals, "min_month") != 3 {
			t.Fatalf("got %v, want 3", vals["min_month"])
		}
	})

	runAgg("test_aggregate_join_transform", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		vals, err := PublisherObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"min_year": orm.Min("book__pubdate__year"),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(vals, "min_year") != 1991 {
			t.Fatalf("got %v, want 1991", vals["min_year"])
		}
	})

	runAgg("test_annotate_basic", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		qs := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []string{
			"The Definitive Guide to Django: Web Development Done Right",
			"Sams Teach Yourself Django in 24 Hours",
			"Practical Django Projects",
			"Python Web Development with Django",
			"Artificial Intelligence: A Modern Approach",
			"Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp",
		}, func(b *Book) string { return b.Name })

		b, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"mean_age": orm.Avg("authors__age"),
		}).Get(tc.Ctx(), orm.KV{"pk": s.b1.ID})
		ormtest.AssertNoError(t, err)
		if b.Name != "The Definitive Guide to Django: Web Development Done Right" || annFloat(b, "mean_age") != 34.5 {
			t.Fatalf("got name=%q mean_age=%v", b.Name, annVal(b, "mean_age"))
		}
	})

	runAgg("test_annotate_defer", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		qs := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"page_sum": orm.Sum("pages"),
		}).Defer("name").Filter(orm.KV{"pk": s.b1.ID}).OrderBy("pk")
		books, err := qs.Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(books) != 1 || books[0].ID != s.b1.ID || books[0].Isbn != "159059725" || annInt(books[0], "page_sum") != 447 {
			t.Fatalf("unexpected result: %+v", books)
		}
		ormtest.AssertNoError(t, books[0].RefreshFromDB(tc.Ctx(), tc.DB(), orm.WithRefreshFields("name")))
		if books[0].Name != "The Definitive Guide to Django: Web Development Done Right" {
			t.Fatalf("got name=%q", books[0].Name)
		}
	})

	runAgg("test_annotate_defer_select_related", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		qs := BookObjects(tc.DB()).SelectRelated("contact").Annotate(map[string]orm.Expression{
			"page_sum": orm.Sum("pages"),
		}).Defer("name").Filter(orm.KV{"pk": s.b1.ID}).OrderBy("pk")
		books, err := qs.Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(books) != 1 || books[0].ID != s.b1.ID || books[0].Isbn != "159059725" || annInt(books[0], "page_sum") != 447 {
			t.Fatalf("unexpected result: %+v", books)
		}
		c, err := books[0].Contact(tc.Ctx(), tc.DB())
		ormtest.AssertNoError(t, err)
		if c.Name != "Adrian Holovaty" {
			t.Fatalf("got contact=%q", c.Name)
		}
		ormtest.AssertNoError(t, books[0].RefreshFromDB(tc.Ctx(), tc.DB(), orm.WithRefreshFields("name")))
		if books[0].Name != "The Definitive Guide to Django: Web Development Done Right" {
			t.Fatalf("got name=%q", books[0].Name)
		}
	})

	runAgg("test_annotate_m2m", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e := orm.Avg("authors__age")
		books, err := BookObjects(tc.DB()).Filter(orm.KV{"rating__lt": 4.5}).Annotate(map[string]orm.Expression{
			e.DefaultAlias(): e,
		}).OrderBy("name").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		wants := []pair[string, float64]{
			{"Artificial Intelligence: A Modern Approach", 51.5},
			{"Practical Django Projects", 29.0},
			{"Python Web Development with Django", 30.3},
			{"Sams Teach Yourself Django in 24 Hours", 45.0},
		}
		if len(books) != len(wants) {
			t.Fatalf("got %d books, want %d", len(books), len(wants))
		}
		for i, b := range books {
			if b.Name != wants[i].A {
				t.Fatalf("book[%d] name=%q want %q", i, b.Name, wants[i].A)
			}
			assertApprox(t, annVal(b, "authors__age__avg"), wants[i].B, 1)
		}

		books2 := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), books2, []pair[string, int64]{
			{"Artificial Intelligence: A Modern Approach", 2},
			{"Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp", 1},
			{"Practical Django Projects", 1},
			{"Python Web Development with Django", 3},
			{"Sams Teach Yourself Django in 24 Hours", 1},
			{"The Definitive Guide to Django: Web Development Done Right", 2},
		}, func(b *Book) pair[string, int64] {
			return pair[string, int64]{b.Name, annInt(b, "num_authors")}
		})
	})

	runAgg("test_backwards_m2m_annotate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e := orm.Avg("book__rating")
		authors := AuthorObjects(tc.DB()).Filter(orm.KV{"name__contains": "a"}).Annotate(map[string]orm.Expression{
			e.DefaultAlias(): e,
		}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), authors, []pair[string, float64]{
			{"Adrian Holovaty", 4.5},
			{"Brad Dayley", 3.0},
			{"Jacob Kaplan-Moss", 4.5},
			{"James Bennett", 4.0},
			{"Paul Bissex", 4.0},
			{"Stuart Russell", 4.0},
		}, func(a *Author) pair[string, float64] {
			return pair[string, float64]{a.Name, annFloat(a, "book__rating__avg")}
		})

		authors2 := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"num_books": orm.Count("book")}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), authors2, []pair[string, int64]{
			{"Adrian Holovaty", 1},
			{"Brad Dayley", 1},
			{"Jacob Kaplan-Moss", 1},
			{"James Bennett", 1},
			{"Jeffrey Forcier", 1},
			{"Paul Bissex", 1},
			{"Peter Norvig", 2},
			{"Stuart Russell", 1},
			{"Wesley J. Chun", 1},
		}, func(a *Author) pair[string, int64] {
			return pair[string, int64]{a.Name, annInt(a, "num_books")}
		})
	})

	runAgg("test_reverse_fkey_annotate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e1 := orm.Sum("publisher__num_awards")
		books := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{e1.DefaultAlias(): e1}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), books, []pair[string, int64]{
			{"Artificial Intelligence: A Modern Approach", 7},
			{"Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp", 9},
			{"Practical Django Projects", 3},
			{"Python Web Development with Django", 7},
			{"Sams Teach Yourself Django in 24 Hours", 1},
			{"The Definitive Guide to Django: Web Development Done Right", 3},
		}, func(b *Book) pair[string, int64] {
			return pair[string, int64]{b.Name, annInt(b, "publisher__num_awards__sum")}
		})

		e2 := orm.Sum("book__price")
		pubs, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{e2.DefaultAlias(): e2}).OrderBy("name").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		wants := []pair[string, any]{
			{"Apress", "59.69"},
			{"Jonno's House of Books", nil},
			{"Morgan Kaufmann", "75.00"},
			{"Prentice Hall", "112.49"},
			{"Sams", "23.09"},
		}
		if len(pubs) != len(wants) {
			t.Fatalf("got %d pubs", len(pubs))
		}
		for i, p := range pubs {
			if p.Name != wants[i].A {
				t.Fatalf("pub[%d] name=%q want %q", i, p.Name, wants[i].A)
			}
			v := annVal(p, "book__price__sum")
			if wants[i].B == nil {
				if v != nil {
					t.Fatalf("pub[%d] expected nil, got %v", i, v)
				}
			} else {
				assertDecEqual(t, v, wants[i].B.(string))
			}
		}
	})

	runAgg("test_annotate_values", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		m1, err := BookObjects(tc.DB()).Filter(orm.KV{"pk": s.b1.ID}).Annotate(map[string]orm.Expression{
			"mean_age": orm.Avg("authors__age"),
		}).Values(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(m1) != 1 || mapInt(m1[0], "id") != s.b1.ID || mapInt(m1[0], "contact_id") != s.a1.ID ||
			mapFloat(m1[0], "mean_age") != 34.5 || m1[0]["pubdate"] != d(2007, 12, 6) {
			t.Fatalf("unexpected m1: %v", m1)
		}
		assertDecEqual(t, m1[0]["price"], "30")

		m2, err := BookObjects(tc.DB()).Filter(orm.KV{"pk": s.b1.ID}).Annotate(map[string]orm.Expression{
			"mean_age": orm.Avg("authors__age"),
		}).Values(tc.Ctx(), "pk", "isbn", "mean_age")
		ormtest.AssertNoError(t, err)
		if len(m2) != 1 || mapInt(m2[0], "pk") != s.b1.ID || m2[0]["isbn"] != "159059725" || mapFloat(m2[0], "mean_age") != 34.5 {
			t.Fatalf("unexpected m2: %v", m2)
		}

		m3, err := BookObjects(tc.DB()).Filter(orm.KV{"pk": s.b1.ID}).Annotate(map[string]orm.Expression{
			"mean_age": orm.Avg("authors__age"),
		}).Values(tc.Ctx(), "name")
		ormtest.AssertNoError(t, err)
		if len(m3) != 1 || len(m3[0]) != 1 || m3[0]["name"] != "The Definitive Guide to Django: Web Development Done Right" {
			t.Fatalf("unexpected m3: %v", m3)
		}

		m4, err := BookObjects(tc.DB()).Filter(orm.KV{"pk": s.b1.ID}).ValuesQuery().Annotate(map[string]orm.Expression{
			"mean_age": orm.Avg("authors__age"),
		}).Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(m4) != 1 || mapInt(m4[0], "id") != s.b1.ID || mapFloat(m4[0], "mean_age") != 34.5 {
			t.Fatalf("unexpected m4: %v", m4)
		}

		m5, err := BookObjects(tc.DB()).ValuesQuery("rating").Annotate(map[string]orm.Expression{
			"n_authors": orm.Count("authors__id"),
			"mean_age":  orm.Avg("authors__age"),
		}).OrderBy("rating").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		wants5 := []triple[float64, int64, float64]{
			{3.0, 1, 45.0}, {4.0, 6, 37.16}, {4.5, 2, 34.5}, {5.0, 1, 57.0},
		}
		if len(m5) != len(wants5) {
			t.Fatalf("got %d rows, want 4: %v", len(m5), m5)
		}
		for i, row := range m5 {
			if mapFloat(row, "rating") != wants5[i].A || mapInt(row, "n_authors") != wants5[i].B {
				t.Fatalf("row[%d]=%v want %v", i, row, wants5[i])
			}
			assertApprox(t, row["mean_age"], wants5[i].C, 1)
		}

		ef := orm.Avg("friends__age")
		authors, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{ef.DefaultAlias(): ef}).OrderBy("name").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		wantsA := []pair[string, any]{
			{"Adrian Holovaty", 32.0},
			{"Brad Dayley", nil},
			{"Jacob Kaplan-Moss", 29.5},
			{"James Bennett", 34.0},
			{"Jeffrey Forcier", 27.0},
			{"Paul Bissex", 31.0},
			{"Peter Norvig", 46.0},
			{"Stuart Russell", 57.0},
			{"Wesley J. Chun", 33.66},
		}
		for i, a := range authors {
			if a.Name != wantsA[i].A {
				t.Fatalf("author[%d]=%q want %q", i, a.Name, wantsA[i].A)
			}
			v := annVal(a, "friends__age__avg")
			if wantsA[i].B == nil {
				if v != nil {
					t.Fatalf("expected nil for %s, got %v", a.Name, v)
				}
			} else {
				assertApprox(t, v, wantsA[i].B.(float64), 1)
			}
		}
	})

	runAgg("test_count", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e := orm.Count("rating")
		vals, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{e.DefaultAlias(): e})
		ormtest.AssertNoError(t, err)
		if mapInt(vals, "rating__count") != 6 {
			t.Fatalf("got %v, want 6", vals)
		}
	})

	runAgg("test_count_star", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			_, err := BookObjects(tc.DB()).Aggregate(ctx, map[string]orm.Expression{"n": orm.Count("*")})
			return err
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "SELECT COUNT(*)") {
			t.Fatalf("unexpected SQL: %v", queries)
		}
	})

	runAgg("test_count_distinct_expression", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		aggs, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"distinct_ratings": orm.Count(orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"pages__gt": 300}, orm.F("rating"))}, nil, nil), orm.WithDistinct()),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(aggs, "distinct_ratings") != 4 {
			t.Fatalf("got %v, want 4", aggs["distinct_ratings"])
		}
	})

	runAgg("test_distinct_on_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		cases := []struct {
			name string
			fn   func(any, ...orm.AggregateOption) *orm.Aggregate
			want float64
		}{
			{"Avg", orm.Avg, 4.125},
			{"Count", orm.Count, 4},
			{"Sum", orm.Sum, 16.5},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				res, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
					"ratings": c.fn("rating", orm.WithDistinct()),
				})
				ormtest.AssertNoError(t, err)
				if mapFloat(res, "ratings") != c.want {
					t.Fatalf("got %v, want %v", res["ratings"], c.want)
				}
			})
		}
	})

	runAgg("test_non_grouped_annotation_not_in_group_by", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		rows, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"xprice": orm.F("price"),
		}).Filter(orm.KV{"rating": 4.0}).ValuesQuery("rating").Annotate(map[string]orm.Expression{
			"count": orm.Count("publisher_id", orm.WithDistinct()),
		}).ValuesQuery("count", "rating").OrderBy("count").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || mapFloat(rows[0], "rating") != 4.0 || mapInt(rows[0], "count") != 2 {
			t.Fatalf("got %v", rows)
		}
	})

	runAgg("test_grouped_annotation_in_group_by", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		rows, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"xprice": orm.F("price"),
		}).Filter(orm.KV{"rating": 4.0}).ValuesQuery("rating", "xprice").Annotate(map[string]orm.Expression{
			"count": orm.Count("publisher_id", orm.WithDistinct()),
		}).ValuesQuery("count", "rating").OrderBy("count").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 || mapInt(rows[0], "count") != 1 || mapFloat(rows[0], "rating") != 4.0 ||
			mapInt(rows[1], "count") != 2 || mapFloat(rows[1], "rating") != 4.0 {
			t.Fatalf("got %v", rows)
		}
	})

	runAgg("test_fkey_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e1, e2 := orm.Count("book__id"), orm.Count("book")
		explicit, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{e1.DefaultAlias(): e1}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		implicit, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{e2.DefaultAlias(): e2}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var expAny, impAny []any
		for _, a := range explicit {
			expAny = append(expAny, a)
		}
		for _, a := range implicit {
			impAny = append(impAny, a)
		}
		ormtest.AssertValuesEqual(t, expAny, impAny, false)
	})

	runAgg("test_annotate_ordering", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		b1, err := BookObjects(tc.DB()).ValuesQuery("rating").Annotate(map[string]orm.Expression{
			"oldest": orm.Max("authors__age"),
		}).OrderBy("oldest", "rating").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var g1 []pair[float64, int64]
		for _, m := range b1 {
			g1 = append(g1, pair[float64, int64]{mapFloat(m, "rating"), mapInt(m, "oldest")})
		}
		ormtest.AssertValuesEqual(t, g1, []pair[float64, int64]{
			{4.5, 35}, {3.0, 45}, {4.0, 57}, {5.0, 57},
		})

		b2, err := BookObjects(tc.DB()).ValuesQuery("rating").Annotate(map[string]orm.Expression{
			"oldest": orm.Max("authors__age"),
		}).OrderBy("-oldest", "-rating").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var g2 []pair[float64, int64]
		for _, m := range b2 {
			g2 = append(g2, pair[float64, int64]{mapFloat(m, "rating"), mapInt(m, "oldest")})
		}
		ormtest.AssertValuesEqual(t, g2, []pair[float64, int64]{
			{5.0, 57}, {4.0, 57}, {3.0, 45}, {4.5, 35},
		})
	})

	runAgg("test_aggregate_annotation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e := orm.Avg("num_authors")
		vals, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"num_authors": orm.Count("authors__id"),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{e.DefaultAlias(): e})
		ormtest.AssertNoError(t, err)
		assertApprox(t, vals["num_authors__avg"], 1.66, 1)
	})

	runAgg("test_avg_duration_field", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e1 := orm.Avg("duration")
		e1.OutputField = orm.NewDurationField("")
		v1, err := PublisherObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"duration__avg": e1})
		ormtest.AssertNoError(t, err)
		if v1["duration__avg"] != types.Duration(36*time.Hour) {
			t.Fatalf("got %T %v, want 36h", v1["duration__avg"], v1["duration__avg"])
		}

		e2 := orm.Avg("duration")
		v2, err := PublisherObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{e2.DefaultAlias(): e2})
		ormtest.AssertNoError(t, err)
		if v2["duration__avg"] != types.Duration(36*time.Hour) {
			t.Fatalf("got %T %v, want 36h", v2["duration__avg"], v2["duration__avg"])
		}
	})

	runAgg("test_sum_duration_field", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e := orm.Sum("duration")
		e.OutputField = orm.NewDurationField("")
		v, err := PublisherObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"duration__sum": e})
		ormtest.AssertNoError(t, err)
		if v["duration__sum"] != types.Duration(72*time.Hour) {
			t.Fatalf("got %T %v, want 72h", v["duration__sum"], v["duration__sum"])
		}
	})

	runAgg("test_sum_distinct_aggregate", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		authors := AuthorObjects(tc.DB()).Filter(orm.KV{"book__in": []*Book{s.b5, s.b6}})
		c1, err := authors.Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if c1 != 3 {
			t.Fatalf("got %d, want 3", c1)
		}
		distinctAuthors := authors.Distinct()
		c2, err := distinctAuthors.Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if c2 != 2 {
			t.Fatalf("got %d, want 2", c2)
		}
		e := orm.Sum("age")
		ageSum, err := distinctAuthors.Aggregate(tc.Ctx(), map[string]orm.Expression{e.DefaultAlias(): e})
		ormtest.AssertNoError(t, err)
		if mapInt(ageSum, "age__sum") != 103 {
			t.Fatalf("got %v, want 103", ageSum["age__sum"])
		}
	})

	runAgg("test_filtering", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		p, err := PublisherObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "Expensive Publisher", "num_awards": 0})
		ormtest.AssertNoError(t, err)
		for idx, item := range []struct {
			isbn, name string
			price      string
			rating     float64
			day        int
		}{
			{"111", "ExpensiveBook1", "1000", 3.5, 1},
			{"222", "ExpensiveBook2", "1000", 4.0, 2},
			{"333", "ExpensiveBook3", "35", 4.5, 3},
		} {
			_ = idx
			_, err = BookObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
				"name": item.name, "pages": 1, "isbn": item.isbn, "rating": item.rating,
				"price": mustDec(item.price), "publisher": p, "contact_id": s.a1.ID, "pubdate": d(2008, 12, item.day),
			})
			ormtest.AssertNoError(t, err)
		}

		pubNames := func(qs *orm.QuerySet[*Publisher]) []string {
			list, err := qs.Fetch(tc.Ctx())
			ormtest.AssertNoError(t, err)
			out := make([]string, len(list))
			for i, pub := range list {
				out[i] = pub.Name
			}
			return out
		}

		ormtest.AssertValuesEqual(t, pubNames(PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"num_books": orm.Count("book__id"),
		}).Filter(orm.KV{"num_books__gt": 1}).OrderBy("pk")), []string{"Apress", "Prentice Hall", "Expensive Publisher"})

		ormtest.AssertValuesEqual(t, pubNames(PublisherObjects(tc.DB()).Filter(orm.KV{
			"book__price__lt": mustDec("40.0"),
		}).OrderBy("pk")), []string{"Apress", "Apress", "Sams", "Prentice Hall", "Expensive Publisher"})

		ormtest.AssertValuesEqual(t, pubNames(PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"num_books": orm.Count("book__id"),
		}).Filter(orm.KV{"num_books__gt": 1, "book__price__lt": mustDec("40.0")}).OrderBy("pk")), []string{"Apress", "Prentice Hall", "Expensive Publisher"})

		ormtest.AssertValuesEqual(t, pubNames(PublisherObjects(tc.DB()).Filter(orm.KV{
			"book__price__lt": mustDec("40.0"),
		}).Annotate(map[string]orm.Expression{
			"num_books": orm.Count("book__id"),
		}).Filter(orm.KV{"num_books__gt": 1}).OrderBy("pk")), []string{"Apress"})

		ormtest.AssertValuesEqual(t, pubNames(PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"num_books": orm.Count("book"),
		}).Filter(orm.KV{"num_books__range": []int{1, 3}}).OrderBy("pk")), []string{"Apress", "Sams", "Prentice Hall", "Morgan Kaufmann", "Expensive Publisher"})

		ormtest.AssertValuesEqual(t, pubNames(PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"num_books": orm.Count("book"),
		}).Filter(orm.KV{"num_books__range": []int{1, 2}}).OrderBy("pk")), []string{"Apress", "Sams", "Prentice Hall", "Morgan Kaufmann"})

		ormtest.AssertValuesEqual(t, pubNames(PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"num_books": orm.Count("book"),
		}).Filter(orm.KV{"num_books__in": []int{1, 3}}).OrderBy("pk")), []string{"Sams", "Morgan Kaufmann", "Expensive Publisher"})

		cnt, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"num_books": orm.Count("book"),
		}).Filter(orm.KV{"num_books__isnull": true}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("got %d, want 0", cnt)
		}
	})

	runAgg("test_annotation", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		ef := orm.Count("friends__id")
		vals, err := AuthorObjects(tc.DB()).Filter(orm.KV{"pk": s.a1.ID}).Aggregate(tc.Ctx(), map[string]orm.Expression{ef.DefaultAlias(): ef})
		ormtest.AssertNoError(t, err)
		if mapInt(vals, "friends__id__count") != 2 {
			t.Fatalf("got %v, want 2", vals)
		}

		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(),
			BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors__name")}).Filter(orm.KV{"num_authors__exact": 2}).OrderBy("pk"),
			[]string{"The Definitive Guide to Django: Web Development Done Right", "Artificial Intelligence: A Modern Approach"},
			func(b *Book) string { return b.Name },
		)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(),
			AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"num_friends": orm.Count("friends__id", orm.WithDistinct())}).Filter(orm.KV{"num_friends": 0}).OrderBy("pk"),
			[]string{"Brad Dayley"},
			func(a *Author) string { return a.Name },
		)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(),
			PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{"num_books": orm.Count("book__id")}).Filter(orm.KV{"num_books__gt": 1}).OrderBy("pk"),
			[]string{"Apress", "Prentice Hall"},
			func(p *Publisher) string { return p.Name },
		)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(),
			PublisherObjects(tc.DB()).Filter(orm.KV{"book__price__lt": mustDec("40.0")}).Annotate(map[string]orm.Expression{"num_books": orm.Count("book__id")}).Filter(orm.KV{"num_books__gt": 1}),
			[]string{"Apress"},
			func(p *Publisher) string { return p.Name },
		)
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(),
			BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors__id")}).Filter(orm.KV{"authors__name__contains": "Norvig", "num_authors__gt": 1}),
			[]string{"Artificial Intelligence: A Modern Approach"},
			func(b *Book) string { return b.Name },
		)
	})

	runAgg("test_more_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		a, err := AuthorObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"name__contains": "Norvig"})
		ormtest.AssertNoError(t, err)
		b, err := BookObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"name__contains": "Done Right"})
		ormtest.AssertNoError(t, err)
		rel, err := b.Authors(tc.DB())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rel.Add(tc.Ctx(), a))

		e := orm.Avg("rating")
		vals, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"num_authors": orm.Count("authors__id"),
		}).Filter(orm.KV{"authors__name__contains": "Norvig", "num_authors__gt": 1}).Aggregate(tc.Ctx(), map[string]orm.Expression{e.DefaultAlias(): e})
		ormtest.AssertNoError(t, err)
		if mapFloat(vals, "rating__avg") != 4.25 {
			t.Fatalf("got %v, want 4.25", vals["rating__avg"])
		}
	})

	runAgg("test_even_more_aggregate", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		pubs, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"earliest_book": orm.Min("book__pubdate"),
		}).Exclude(orm.KV{"earliest_book": nil}).OrderBy("earliest_book").Values(tc.Ctx(), "earliest_book", "num_awards", "id", "name")
		ormtest.AssertNoError(t, err)
		wants := []quad[types.Date, int64, int64, string]{
			{d(1991, 10, 15), 9, s.p4.ID, "Morgan Kaufmann"},
			{d(1995, 1, 15), 7, s.p3.ID, "Prentice Hall"},
			{d(2007, 12, 6), 3, s.p1.ID, "Apress"},
			{d(2008, 3, 3), 1, s.p2.ID, "Sams"},
		}
		var got []quad[types.Date, int64, int64, string]
		for _, row := range pubs {
			got = append(got, quad[types.Date, int64, int64, string]{
				row["earliest_book"].(types.Date), mapInt(row, "num_awards"), mapInt(row, "id"), row["name"].(string),
			})
		}
		ormtest.AssertValuesEqual(t, got, wants)

		e1, e2 := orm.Max("friday_night_closing"), orm.Min("original_opening")
		vals, err := StoreObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			e1.DefaultAlias(): e1, e2.DefaultAlias(): e2,
		})
		ormtest.AssertNoError(t, err)
		if vals["friday_night_closing__max"] != (types.Time{Hour: 23, Minute: 59, Second: 59}) {
			t.Fatalf("got friday_night_closing__max=%T %v", vals["friday_night_closing__max"], vals["friday_night_closing__max"])
		}
		if vals["original_opening__min"] != dt(1945, 4, 25, 16, 24, 14) {
			t.Fatalf("got original_opening__min=%T %v", vals["original_opening__min"], vals["original_opening__min"])
		}
	})

	runAgg("test_annotate_values_list", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		r1, err := BookObjects(tc.DB()).Filter(orm.KV{"pk": s.b1.ID}).Annotate(map[string]orm.Expression{
			"mean_age": orm.Avg("authors__age"),
		}).ValuesList(tc.Ctx(), "pk", "isbn", "mean_age")
		ormtest.AssertNoError(t, err)
		if len(r1) != 1 || r1[0][0].(int64) != s.b1.ID || r1[0][1].(string) != "159059725" || r1[0][2].(float64) != 34.5 {
			t.Fatalf("unexpected r1: %v", r1)
		}

		r2, err := BookObjects(tc.DB()).Filter(orm.KV{"pk": s.b1.ID}).Annotate(map[string]orm.Expression{
			"mean_age": orm.Avg("authors__age"),
		}).ValuesList(tc.Ctx(), "isbn")
		ormtest.AssertNoError(t, err)
		if len(r2) != 1 || r2[0][0].(string) != "159059725" {
			t.Fatalf("unexpected r2: %v", r2)
		}

		r3, err := BookObjects(tc.DB()).Filter(orm.KV{"pk": s.b1.ID}).Annotate(map[string]orm.Expression{
			"mean_age": orm.Avg("authors__age"),
		}).ValuesList(tc.Ctx(), "mean_age")
		ormtest.AssertNoError(t, err)
		if len(r3) != 1 || r3[0][0].(float64) != 34.5 {
			t.Fatalf("unexpected r3: %v", r3)
		}

		r4, err := BookObjects(tc.DB()).Filter(orm.KV{"pk": s.b1.ID}).Annotate(map[string]orm.Expression{
			"mean_age": orm.Avg("authors__age"),
		}).ValuesListFlat(tc.Ctx(), "mean_age")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, r4, []any{34.5})

		r5, err := BookObjects(tc.DB()).ValuesListQuery("price").Annotate(map[string]orm.Expression{
			"count": orm.Count("price"),
		}).OrderBy("-count", "price").Rows(tc.Ctx())
		ormtest.AssertNoError(t, err)
		wants5 := []pair[string, int64]{
			{"29.69", 2}, {"23.09", 1}, {"30", 1}, {"75", 1}, {"82.8", 1},
		}
		if len(r5) != len(wants5) {
			t.Fatalf("got %v", r5)
		}
		for i, row := range r5 {
			assertDecEqual(t, row[0], wants5[i].A)
			c, _ := toInt64(row[1])
			if c != wants5[i].B {
				t.Fatalf("row[%d] count=%v want %d", i, row[1], wants5[i].B)
			}
		}
	})

	runAgg("test_dates_with_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		got, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"num_authors": orm.Count("authors"),
		}).Dates(tc.Ctx(), "pubdate", "year", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []types.Date{
			d(1991, 1, 1), d(1995, 1, 1), d(2007, 1, 1), d(2008, 1, 1),
		})
	})

	runAgg("test_values_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		v1, err := BookObjects(tc.DB()).ValuesQuery("rating").Aggregate(tc.Ctx(), map[string]orm.Expression{
			"max_rating": orm.Max("rating"),
		})
		ormtest.AssertNoError(t, err)
		if mapFloat(v1, "max_rating") != 5 {
			t.Fatalf("got %v, want 5", v1["max_rating"])
		}
		e := orm.Max("books_per_rating")
		v2, err := BookObjects(tc.DB()).ValuesQuery("rating").Annotate(map[string]orm.Expression{
			"books_per_rating": orm.Count("id"),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{e.DefaultAlias(): e})
		ormtest.AssertNoError(t, err)
		if mapInt(v2, "books_per_rating__max") != 3 {
			t.Fatalf("got %v, want 3", v2["books_per_rating__max"])
		}
	})

	runAgg("test_ticket17424", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		allBooks, err := BookObjects(tc.DB()).OrderBy("pk").ValuesListFlat(tc.Ctx(), "pk")
		ormtest.AssertNoError(t, err)
		annotated := BookObjects(tc.DB()).OrderBy("pk").Annotate(map[string]orm.Expression{"one": orm.Count("id")})
		excluded := annotated.Exclude(orm.KV{"publisher__name": "__UNLIKELY_VALUE__"})
		gotPks, err := excluded.ValuesListFlat(tc.Ctx(), "pk")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotPks, allBooks)
	})

	runAgg("test_ticket12886", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		vals, err := BookObjects(tc.DB()).OrderBy("-rating").Slice(0, 3).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"average_top3_rating": orm.Avg("rating"),
		})
		ormtest.AssertNoError(t, err)
		assertApprox(t, vals["average_top3_rating"], 4.5, 2)
	})

	runAgg("test_ticket11881", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		qs := BookObjects(tc.DB()).SelectForUpdate().OrderBy("pk").SelectRelated("publisher").Annotate(map[string]orm.Expression{
			"max_pk": orm.Max("pk"),
		})
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			_, err := qs.Aggregate(ctx, map[string]orm.Expression{"avg_pk": orm.Avg("max_pk")})
			return err
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 {
			t.Fatalf("got %d queries, want 1", len(queries))
		}
		qstr := strings.ToLower(queries[0].SQL)
		if strings.Contains(qstr, "for update") || strings.Contains(qstr, "order by") || strings.Contains(qstr, " join ") {
			t.Fatalf("unexpected subquery leakage in SQL: %s", queries[0].SQL)
		}
	})

	runAgg("test_decimal_max_digits_has_no_effect", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		_, _, err := BookObjects(tc.DB()).All().Delete(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for i := 0; i < 10; i++ {
			_, err = BookObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
				"isbn": fmt.Sprintf("abcde%d", i), "name": "none", "pages": 10, "rating": 4.0,
				"price": mustDec("9999.98"), "contact": s.a1, "publisher": s.p1, "pubdate": d(2020, 1, 1),
			})
			ormtest.AssertNoError(t, err)
		}
		res, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"price_sum": orm.Sum("price")})
		ormtest.AssertNoError(t, err)
		assertDecEqual(t, res["price_sum"], "99999.80")
	})

	runAgg("test_nonaggregate_aggregation_throws", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		_, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"fail": orm.F("price")})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "fail is not an aggregate expression") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runAgg("test_nonfield_annotation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		b1, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"val": orm.Max(orm.NewValue(2))}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if annInt(b1, "val") != 2 {
			t.Fatalf("got %v, want 2", annVal(b1, "val"))
		}
		m2 := orm.Max(orm.NewValue(2))
		m2.OutputField = orm.NewIntegerField("")
		b2, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"val": m2}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if annInt(b2, "val") != 2 {
			t.Fatalf("got %v, want 2", annVal(b2, "val"))
		}
		m3 := orm.Max(2)
		m3.OutputField = orm.NewIntegerField("")
		b3, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"val": m3}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if annInt(b3, "val") != 2 {
			t.Fatalf("got %v, want 2", annVal(b3, "val"))
		}
	})

	runAgg("test_annotation_expressions", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		qs1 := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"combined_ages": orm.Sum(orm.F("age").Add(orm.F("friends__age"))),
		}).OrderBy("name")
		qs2 := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"combined_ages": orm.Sum("age").Add(orm.Sum("friends__age")),
		}).OrderBy("name")
		wants := []pair[string, any]{
			{"Adrian Holovaty", int64(132)},
			{"Brad Dayley", nil},
			{"Jacob Kaplan-Moss", int64(129)},
			{"James Bennett", int64(63)},
			{"Jeffrey Forcier", int64(128)},
			{"Paul Bissex", int64(120)},
			{"Peter Norvig", int64(103)},
			{"Stuart Russell", int64(103)},
			{"Wesley J. Chun", int64(176)},
		}
		for _, qs := range []*orm.QuerySet[*Author]{qs1, qs2} {
			ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, wants, func(a *Author) pair[string, any] {
				v := annVal(a, "combined_ages")
				if v == nil {
					return pair[string, any]{a.Name, nil}
				}
				i, _ := toInt64(v)
				return pair[string, any]{a.Name, i}
			})
		}
	})

	runAgg("test_aggregation_expressions", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		a1, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"av_age": orm.Sum("age").Div(orm.Count("*"))})
		ormtest.AssertNoError(t, err)
		a2, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"av_age": orm.Sum("age").Div(orm.Count("age"))})
		ormtest.AssertNoError(t, err)
		a3, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"av_age": orm.Avg("age")})
		ormtest.AssertNoError(t, err)
		if mapInt(a1, "av_age") != 37 || mapInt(a2, "av_age") != 37 {
			t.Fatalf("got a1=%v a2=%v, want 37", a1, a2)
		}
		assertApprox(t, a3["av_age"], 37.4, 1)
	})

	runAgg("test_avg_decimal_field", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		res, err := BookObjects(tc.DB()).Filter(orm.KV{"rating": 4}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"avg_price": orm.Avg("price"),
		})
		ormtest.AssertNoError(t, err)
		assertApproxDec(t, res["avg_price"], "47.39", 2)
	})

	runAgg("test_order_of_precedence", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		p1, err := BookObjects(tc.DB()).Filter(orm.KV{"rating": 4}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"avg_price": orm.Avg("price").Add(2).Mul(3),
		})
		ormtest.AssertNoError(t, err)
		assertApproxDec(t, p1["avg_price"], "148.18", 2)

		p2, err := BookObjects(tc.DB()).Filter(orm.KV{"rating": 4}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"avg_price": orm.Avg("price").Add(orm.NewValue(2).Mul(3)),
		})
		ormtest.AssertNoError(t, err)
		assertApproxDec(t, p2["avg_price"], "53.39", 2)
	})

	runAgg("test_combine_different_types", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		_, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sums": orm.Sum("rating").Add(orm.Sum("pages")).Add(orm.Sum("price")),
		}).First(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot infer type of '+' expression involving these types: FloatField, DecimalField. You must set output_field.") {
			t.Fatalf("unexpected error: %v", err)
		}

		s1 := orm.Sum(orm.F("rating").Add(orm.F("pages")).Add(orm.F("price")))
		s1.OutputField = orm.NewIntegerField("")
		b1, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"sums": s1}).Get(tc.Ctx(), orm.KV{"pk": s.b4.ID})
		ormtest.AssertNoError(t, err)
		if annInt(b1, "sums") != 383 {
			t.Fatalf("got %v, want 383", annVal(b1, "sums"))
		}

		s2 := orm.Sum(orm.F("rating").Add(orm.F("pages")).Add(orm.F("price")))
		s2.OutputField = orm.NewFloatField("")
		b2, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"sums": s2}).Get(tc.Ctx(), orm.KV{"pk": s.b4.ID})
		ormtest.AssertNoError(t, err)
		assertApprox(t, annVal(b2, "sums"), 383.69, 2)

		s3 := orm.Sum(orm.F("rating").Add(orm.F("pages")).Add(orm.F("price")))
		s3.OutputField = orm.NewDecimalField("", 10, 2)
		b3, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"sums": s3}).Get(tc.Ctx(), orm.KV{"pk": s.b4.ID})
		ormtest.AssertNoError(t, err)
		assertApproxDec(t, annVal(b3, "sums"), "383.69", 2)
	})

	runAgg("test_complex_aggregations_require_kwarg", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		_, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"": orm.Sum(orm.F("age").Add(orm.F("friends__age")))}).Fetch(tc.Ctx())
		if err == nil {
			t.Fatal("expected error for empty annotation alias")
		}
		_, err = AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"": orm.Sum("age").Div(orm.Count("age"))})
		if err == nil {
			t.Fatal("expected error for empty aggregate alias")
		}
		_, err = AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"": orm.Sum(1)})
		if err == nil {
			t.Fatal("expected error for empty aggregate alias")
		}
	})

	runAgg("test_aggregate_over_complex_annotation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		qs := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"combined_ages": orm.Sum(orm.F("age").Add(orm.F("friends__age"))),
		})
		a1, err := qs.Aggregate(tc.Ctx(), map[string]orm.Expression{"max_combined_age": orm.Max("combined_ages")})
		ormtest.AssertNoError(t, err)
		if mapInt(a1, "max_combined_age") != 176 {
			t.Fatalf("got %v, want 176", a1)
		}
		a2, err := qs.Aggregate(tc.Ctx(), map[string]orm.Expression{"max_combined_age_doubled": orm.Max("combined_ages").Mul(2)})
		ormtest.AssertNoError(t, err)
		if mapInt(a2, "max_combined_age_doubled") != 352 {
			t.Fatalf("got %v, want 352", a2)
		}
		a3, err := qs.Aggregate(tc.Ctx(), map[string]orm.Expression{"max_combined_age_doubled": orm.Max("combined_ages").Add(orm.Max("combined_ages"))})
		ormtest.AssertNoError(t, err)
		if mapInt(a3, "max_combined_age_doubled") != 352 {
			t.Fatalf("got %v, want 352", a3)
		}
		a4, err := qs.Aggregate(tc.Ctx(), map[string]orm.Expression{
			"max_combined_age_doubled": orm.Max("combined_ages").Add(orm.Max("combined_ages")),
			"sum_combined_age":         orm.Sum("combined_ages"),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(a4, "max_combined_age_doubled") != 352 || mapInt(a4, "sum_combined_age") != 954 {
			t.Fatalf("got %v", a4)
		}
		a5, err := qs.Aggregate(tc.Ctx(), map[string]orm.Expression{
			"max_combined_age_doubled": orm.Max("combined_ages").Add(orm.Max("combined_ages")),
			"sum_combined_age_doubled": orm.Sum("combined_ages").Add(orm.Sum("combined_ages")),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(a5, "max_combined_age_doubled") != 352 || mapInt(a5, "sum_combined_age_doubled") != 1908 {
			t.Fatalf("got %v", a5)
		}
	})

	runAgg("test_values_annotation_with_expression", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		qs := AuthorObjects(tc.DB()).ValuesQuery("name").Annotate(map[string]orm.Expression{
			"another_age": orm.Sum("age").Add(orm.F("age")),
		})
		m1, err := qs.Get(tc.Ctx(), orm.KV{"name": "Adrian Holovaty"})
		ormtest.AssertNoError(t, err)
		if mapInt(m1, "another_age") != 68 {
			t.Fatalf("got %v, want 68", m1["another_age"])
		}
		qs = qs.Annotate(map[string]orm.Expression{"friend_count": orm.Count("friends")})
		m2, err := qs.Get(tc.Ctx(), orm.KV{"name": "Adrian Holovaty"})
		ormtest.AssertNoError(t, err)
		if mapInt(m2, "friend_count") != 2 {
			t.Fatalf("got %v, want 2", m2["friend_count"])
		}

		qs3 := qs.Annotate(map[string]orm.Expression{
			"combined_age": orm.Sum("age").Add(orm.F("friends__age")),
		}).Filter(orm.KV{"name": "Adrian Holovaty"}).OrderBy("-combined_age")
		rows3, err := qs3.Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(rows3) != 2 || mapInt(rows3[0], "combined_age") != 69 || mapInt(rows3[1], "combined_age") != 63 ||
			mapInt(rows3[0], "another_age") != 68 || mapInt(rows3[0], "friend_count") != 1 {
			t.Fatalf("unexpected rows3: %v", rows3)
		}

		vals, err := qs3.ValuesQuery("name", "combined_age").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(vals) != 2 || mapInt(vals[0], "combined_age") != 69 || mapInt(vals[1], "combined_age") != 63 {
			t.Fatalf("unexpected vals: %v", vals)
		}
	})

	runAgg("test_annotate_values_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		aliasAge, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"age_alias": orm.F("age"),
		}).ValuesQuery("age_alias").Aggregate(tc.Ctx(), map[string]orm.Expression{
			"sum_age": orm.Sum("age_alias"),
		})
		ormtest.AssertNoError(t, err)
		age, err := AuthorObjects(tc.DB()).ValuesQuery("age").Aggregate(tc.Ctx(), map[string]orm.Expression{
			"sum_age": orm.Sum("age"),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(aliasAge, "sum_age") != mapInt(age, "sum_age") {
			t.Fatalf("got %v != %v", aliasAge, age)
		}
	})

	runAgg("test_annotate_over_annotate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		author, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"age_alias": orm.F("age"),
		}).Annotate(map[string]orm.Expression{
			"sum_age": orm.Sum("age_alias"),
		}).Get(tc.Ctx(), orm.KV{"name": "Adrian Holovaty"})
		ormtest.AssertNoError(t, err)
		other, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"sum_age": orm.Sum("age"),
		}).Get(tc.Ctx(), orm.KV{"name": "Adrian Holovaty"})
		ormtest.AssertNoError(t, err)
		if annInt(author, "sum_age") != annInt(other, "sum_age") {
			t.Fatalf("got %v != %v", annVal(author, "sum_age"), annVal(other, "sum_age"))
		}
	})

	runAgg("test_aggregate_over_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		_, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"age_agg": orm.Sum(orm.F("age")),
			"avg_age": orm.Avg(orm.F("age_agg")),
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot compute Avg('age_agg'): 'age_agg' is an aggregate") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runAgg("test_annotated_aggregate_over_annotated_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e := orm.Max("id")
		_, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			e.DefaultAlias(): e,
		}).Annotate(map[string]orm.Expression{
			"id__max__sum": orm.Sum("id__max"),
		}).Fetch(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot compute Sum('id__max'): 'id__max' is an aggregate") {
			t.Fatalf("unexpected error: %v", err)
		}

		myMax := orm.Max("id__max")
		myMax.Expressions = append(myMax.Expressions, orm.F("price"))
		myMax.CustomSQL = func(fn *orm.Func, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
			s, p, err := compiler.Compile(fn.Expressions[0])
			if err != nil {
				return "", nil, err
			}
			return "MAX(" + s + ")", p, nil
		}
		_, err = BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			e.DefaultAlias(): e,
		}).Annotate(map[string]orm.Expression{
			"my_max": myMax,
		}).Fetch(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot compute Max('id__max'): 'id__max' is an aggregate") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runAgg("test_multi_arg_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		makeMyMax := func() *orm.Aggregate {
			m := orm.Max("pages")
			m.OutputField = orm.NewDecimalField("", 10, 2)
			m.Expressions = []orm.Expression{orm.F("pages"), orm.F("price")}
			m.CustomSQL = func(fn *orm.Func, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
				s, p, err := compiler.Compile(fn.Expressions[0])
				if err != nil {
					return "", nil, err
				}
				return "MAX(" + s + ")", p, nil
			}
			return m
		}
		_, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"": makeMyMax()})
		if err == nil {
			t.Fatal("expected error for empty aggregate alias")
		}
		_, err = BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"": makeMyMax()}).Fetch(tc.Ctx())
		if err == nil {
			t.Fatal("expected error for empty annotation alias")
		}
		res, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"max_field": makeMyMax()})
		ormtest.AssertNoError(t, err)
		assertDecEqual(t, res["max_field"], "1132")
	})

	runAgg("test_add_implementation", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		sumExpr := func(custom func(*orm.Func, *orm.SQLCompiler, backend.Backend) (string, []any, error)) *orm.Aggregate {
			a := orm.Sum(orm.F("rating").Add(orm.F("pages")).Add(orm.F("price")))
			a.OutputField = orm.NewIntegerField("")
			a.CustomSQL = custom
			return a
		}

		// Override rendering completely
		a1 := sumExpr(func(fn *orm.Func, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
			sqlStr, params, err := compiler.Compile(fn.Expressions[0])
			if err != nil {
				return "", nil, err
			}
			return "sum(" + sqlStr + ")", params, nil
		})
		q1 := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"sums": a1})
		b1, err := q1.Get(tc.Ctx(), orm.KV{"pk": s.b4.ID})
		ormtest.AssertNoError(t, err)
		if annInt(b1, "sums") != 383 {
			t.Fatalf("got %v, want 383", annVal(b1, "sums"))
		}

		// Override function name only
		a2 := sumExpr(func(fn *orm.Func, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
			sqlStr, params, err := compiler.Compile(fn.Expressions[0])
			if err != nil {
				return "", nil, err
			}
			return strings.ToLower(fn.Function) + "(" + sqlStr + ")", params, nil
		})
		b2, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"sums": a2}).Get(tc.Ctx(), orm.KV{"pk": s.b4.ID})
		ormtest.AssertNoError(t, err)
		if annInt(b2, "sums") != 383 {
			t.Fatalf("got %v, want 383", annVal(b2, "sums"))
		}

		// Override everything (MAX(2))
		a3 := sumExpr(func(fn *orm.Func, compiler *orm.SQLCompiler, b backend.Backend) (string, []any, error) {
			return "MAX(2)", nil, nil
		})
		b3, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"sums": a3}).Get(tc.Ctx(), orm.KV{"pk": s.b4.ID})
		ormtest.AssertNoError(t, err)
		if annInt(b3, "sums") != 2 {
			t.Fatalf("got %v, want 2", annVal(b3, "sums"))
		}
	})

	runAgg("test_complex_values_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		r1, err := BookObjects(tc.DB()).ValuesQuery("rating").Aggregate(tc.Ctx(), map[string]orm.Expression{
			"double_max_rating": orm.Max("rating").Add(orm.Max("rating")),
		})
		ormtest.AssertNoError(t, err)
		if mapFloat(r1, "double_max_rating") != 10 {
			t.Fatalf("got %v, want 10", r1["double_max_rating"])
		}

		e := orm.Max("books_per_rating")
		r2, err := BookObjects(tc.DB()).ValuesQuery("rating").Annotate(map[string]orm.Expression{
			"books_per_rating": orm.Count("id").Add(5),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{e.DefaultAlias(): e})
		ormtest.AssertNoError(t, err)
		if mapInt(r2, "books_per_rating__max") != 8 {
			t.Fatalf("got %v, want 8", r2["books_per_rating__max"])
		}
	})

	runAgg("test_expression_on_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		avgRating := orm.Avg("book__rating")
		avgRating.OutputField = orm.NewDecimalField("", 10, 2)
		qs := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"price_or_median": orm.Greatest(avgRating, orm.Avg("book__price")),
		}).Filter(orm.KV{"price_or_median__gte": orm.F("num_awards")}).OrderBy("num_awards")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []int64{1, 3, 7, 9}, func(p *Publisher) int64 { return p.NumAwards })

		gr := orm.Greatest(orm.Avg("book__rating"), orm.F("num_awards"))
		gr.OutputField = orm.NewFloatField("")
		qs2 := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"rating_or_num_awards": gr,
		}).Filter(orm.KV{"rating_or_num_awards__gt": orm.F("num_awards")}).OrderBy("num_awards")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs2, []int64{1, 3}, func(p *Publisher) int64 { return p.NumAwards })
	})

	runAgg("test_arguments_must_be_expressions", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		_, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"is_book": nil})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	runAgg("test_aggregation_subquery_annotation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		latestPub := BookObjects(tc.DB()).Filter(orm.KV{"publisher": orm.OuterRef("pk")}).OrderBy("-pubdate").ValuesQuery("pubdate").Slice(0, 1)
		qs := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"latest_book_pubdate": orm.NewSubquery(latestPub.RawQuery()),
		}).Annotate(map[string]orm.Expression{"count": orm.Count("book")})
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			_, err := qs.Fetch(ctx)
			return err
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 {
			t.Fatalf("got %d queries, want 1", len(queries))
		}
		lowerSQL := strings.ToLower(queries[0].SQL)
		if strings.Count(lowerSQL, "select") != 2 {
			t.Fatalf("expected 2 SELECTs in %s", queries[0].SQL)
		}
		if strings.Count(lowerSQL, "latest_book_pubdate") != 1 {
			t.Fatalf("expected 1 latest_book_pubdate in %s", queries[0].SQL)
		}
	})

	runAgg("test_aggregation_subquery_annotation_exists", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		latestPub := BookObjects(tc.DB()).Filter(orm.KV{"publisher": orm.OuterRef("pk")}).OrderBy("-pubdate").ValuesQuery("pubdate").Slice(0, 1)
		qs := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"latest_book_pubdate": orm.NewSubquery(latestPub.RawQuery()),
			"count":               orm.Count("book"),
		})
		ex, err := qs.Exists(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if !ex {
			t.Fatal("expected exists=true")
		}
	})

	runAgg("test_aggregation_filter_exists", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		qs := BookObjects(tc.DB()).ValuesQuery("publisher").Annotate(map[string]orm.Expression{
			"cnt": orm.Count("isbn"),
		}).Filter(orm.KV{"cnt__gt": 1})
		ex, err := qs.Exists(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if !ex {
			t.Fatal("expected exists=true")
		}
	})

	runAgg("test_aggregation_exists_annotation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		published := BookObjects(tc.DB()).Filter(orm.KV{"publisher": orm.OuterRef("pk")})
		got, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"published_book": orm.NewExists(published.RawQuery()),
			"count":          orm.Count("book"),
		}).ValuesListFlat(tc.Ctx(), "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{
			"Apress", "Morgan Kaufmann", "Jonno's House of Books", "Prentice Hall", "Sams",
		}, false)
	})

	runAgg("test_aggregation_subquery_annotation_values", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		sub := AuthorObjects(tc.DB()).Filter(orm.KV{"age": orm.OuterRef("contact__friends__age")}).OrderBy("age").ValuesQuery("id").Slice(0, 1)
		rows, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"first_author_the_same_age": orm.NewSubquery(sub.RawQuery()),
		}).Filter(orm.KV{
			"publisher":                          s.p1,
			"first_author_the_same_age__isnull": false,
		}).Annotate(map[string]orm.Expression{
			"min_age": orm.Min("contact__friends__age"),
		}).ValuesQuery("name", "min_age").OrderBy("name").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[string, int64]
		for _, r := range rows {
			got = append(got, pair[string, int64]{r["name"].(string), mapInt(r, "min_age")})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, int64]{
			{"Practical Django Projects", 34},
			{"The Definitive Guide to Django: Web Development Done Right", 29},
		})
	})

	runAgg("test_aggregation_subquery_annotation_values_collision", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		sub := BookObjects(tc.DB()).Filter(orm.KV{"pk": orm.OuterRef("book")}).ValuesQuery("rating")
		rows, err := PublisherObjects(tc.DB()).Filter(orm.KV{"book__contact__age__gt": 20}).Annotate(map[string]orm.Expression{
			"rating": orm.NewSubquery(sub.RawQuery()),
		}).ValuesQuery("rating").Annotate(map[string]orm.Expression{
			"total_count": orm.Count("*"),
		}).OrderBy("rating").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[float64, int64]
		for _, r := range rows {
			got = append(got, pair[float64, int64]{mapFloat(r, "rating"), mapInt(r, "total_count")})
		}
		ormtest.AssertValuesEqual(t, got, []pair[float64, int64]{
			{3.0, 1}, {4.0, 3}, {4.5, 1}, {5.0, 1},
		})
	})

	runAgg("test_aggregation_subquery_annotation_multivalued", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		sub := AuthorObjects(tc.DB()).Filter(orm.KV{"pk": orm.OuterRef("pk"), "book__name": orm.OuterRef("book__name")}).ValuesQuery("pk")
		c1, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"subquery_id": orm.NewSubquery(sub.RawQuery()),
		}).Annotate(map[string]orm.Expression{"count": orm.Count("book")}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		c2, err := AuthorObjects(tc.DB()).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if c1 != c2 {
			t.Fatalf("got %d, want %d", c1, c2)
		}
	})

	runAgg("test_aggregation_order_by_not_selected_annotation_values", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		asc := []any{s.b4.ID, s.b3.ID, s.b1.ID, s.b2.ID, s.b5.ID, s.b6.ID}
		desc := []any{s.b6.ID, s.b5.ID, s.b2.ID, s.b1.ID, s.b3.ID, s.b4.ID}
		tests := []struct {
			ord  any
			want []any
		}{
			{"min_related_age", asc},
			{"-min_related_age", desc},
			{orm.F("min_related_age"), asc},
			{orm.F("min_related_age").Asc(), asc},
			{orm.F("min_related_age").Desc(), desc},
		}
		for _, tt := range tests {
			got, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
				"min_age": orm.Min("authors__age"),
			}).Annotate(map[string]orm.Expression{
				"min_related_age": orm.Coalesce("min_age", "contact__age"),
			}).OrderBy(tt.ord).ValuesListFlat(tc.Ctx(), "pk")
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, got, tt.want)
		}
	})

	runAgg("test_group_by_subquery_annotation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		longBooks := BookObjects(tc.DB()).Filter(orm.KV{
			"publisher": orm.OuterRef("pk"),
			"pages__gt": 400,
		}).ValuesQuery("publisher").Annotate(map[string]orm.Expression{
			"count": orm.Count("pk"),
		}).ValuesQuery("count")
		rows, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"g": orm.NewSubquery(longBooks.RawQuery()),
		}).ValuesListQuery("g").Annotate(map[string]orm.Expression{
			"total": orm.Count("*"),
		}).ValuesQuery("g", "total").Rows(tc.Ctx())
		ormtest.AssertNoError(t, err)
		got := map[int64]int64{}
		var nilCnt int64
		for _, r := range rows {
			tot, _ := toInt64(r[1])
			if r[0] == nil {
				nilCnt = tot
			} else {
				k, _ := toInt64(r[0])
				got[k] = tot
			}
		}
		if nilCnt != 1 || got[1] != 4 || len(got) != 1 {
			t.Fatalf("unexpected breakdown: nil=%d map=%v (rows=%v)", nilCnt, got, rows)
		}
	})

	runAgg("test_group_by_exists_annotation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		longBooks := BookObjects(tc.DB()).Filter(orm.KV{"publisher": orm.OuterRef("pk"), "pages__gt": 800})
		rows, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"g": orm.NewExists(longBooks.RawQuery()),
		}).ValuesListQuery("g").Annotate(map[string]orm.Expression{
			"total": orm.Count("*"),
		}).ValuesQuery("g", "total").Rows(tc.Ctx())
		ormtest.AssertNoError(t, err)
		got := map[bool]int64{}
		for _, r := range rows {
			tot, _ := toInt64(r[1])
			b := false
			switch v := r[0].(type) {
			case bool:
				b = v
			case int64:
				b = v != 0
			}
			got[b] = tot
		}
		if got[true] != 2 || got[false] != 3 {
			t.Fatalf("got %v, want {true:2, false:3}", got)
		}
	})

	runAgg("test_group_by_nested_expression_with_params", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		got, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"greatest_pages": orm.Greatest("pages", orm.NewValue(600)),
		}).ValuesQuery("greatest_pages").Annotate(map[string]orm.Expression{
			"min_pages": orm.Min("pages"),
		}).Annotate(map[string]orm.Expression{
			"least": orm.Least("min_pages", "greatest_pages"),
		}).ValuesQuery("least").Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(300), int64(946), int64(1132)}, false)
	})

	runAgg("test_aggregation_subquery_annotation_related_field", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		pub, err := PublisherObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": s.a9.Name, "num_awards": 2})
		ormtest.AssertNoError(t, err)
		book, err := BookObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"isbn": "159059999", "name": "Test book.", "pages": 819, "rating": 2.5,
			"price": mustDec("14.44"), "contact": s.a9, "publisher": pub, "pubdate": d(2019, 12, 6),
		})
		ormtest.AssertNoError(t, err)
		rel, err := book.Authors(tc.DB())
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rel.Add(tc.Ctx(), s.a5, s.a6, s.a7))

		sub := PublisherObjects(tc.DB()).Filter(orm.KV{
			"pk":   orm.OuterRef("publisher"),
			"name": orm.OuterRef("contact__name"),
		}).ValuesQuery("name").Slice(0, 1)
		qs := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"contact_publisher": orm.NewSubquery(sub.RawQuery()),
		}).Filter(orm.KV{"contact_publisher__isnull": false}).Annotate(map[string]orm.Expression{
			"count": orm.Count("authors"),
		})
		var res []*Book
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			var err error
			res, err = qs.Fetch(ctx)
			return err
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 {
			t.Fatalf("got %d queries, want 1", len(queries))
		}
		if len(res) != 1 || res[0].ID != book.ID {
			t.Fatalf("got %v, want [%v]", res, book)
		}
	})

	runAgg("test_aggregation_nested_subquery_outerref", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		inner := PublisherObjects(tc.DB()).Filter(orm.KV{"name": orm.OuterRef(orm.OuterRef("publisher__name"))}).ValuesQuery("id")
		pubSameName := PublisherObjects(tc.DB()).Filter(orm.KV{
			"id__in": orm.NewSubquery(inner.RawQuery()),
		}).Annotate(map[string]orm.Expression{
			"publisher_count": orm.Count("id"),
		}).ValuesQuery("publisher_count").Slice(0, 1)
		got, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"publisher_count": orm.NewSubquery(pubSameName.RawQuery()),
			"authors_count":   orm.Count("authors"),
		}).ValuesListFlat(tc.Ctx(), "publisher_count")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(1), int64(1), int64(1), int64(1), int64(1), int64(1)})
	})

	runAgg("test_aggregation_exists_multivalued_outeref", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		qs := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"books_exists": orm.NewExists(BookObjects(tc.DB()).Filter(orm.KV{"publisher": orm.OuterRef("book__publisher")}).RawQuery()),
			"books_count":  orm.Count("book"),
		})
		got, err := qs.Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		all, err := PublisherObjects(tc.DB()).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(got) != len(all) {
			t.Fatalf("got %d publishers, want %d", len(got), len(all))
		}
	})

	runAgg("test_filter_in_subquery_or_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e := orm.Count("book")
		authors, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			e.DefaultAlias(): e,
		}).Filter(orm.Q(orm.KV{"book__count__gt": 0}).Or(orm.Q(orm.KV{"pk__in": BookObjects(tc.DB()).ValuesQuery("authors")}))).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		all, err := AuthorObjects(tc.DB()).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(authors) != len(all) {
			t.Fatalf("got %d authors, want %d", len(authors), len(all))
		}
	})

	runAgg("test_aggregation_random_ordering", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		qs := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"contact_count": orm.Count("book")}).OrderBy("?")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[string, int64]{
			{"Adrian Holovaty", 1}, {"Jacob Kaplan-Moss", 1}, {"Brad Dayley", 1},
			{"James Bennett", 1}, {"Jeffrey Forcier", 1}, {"Paul Bissex", 1},
			{"Wesley J. Chun", 1}, {"Stuart Russell", 1}, {"Peter Norvig", 2},
		}, func(a *Author) pair[string, int64] {
			return pair[string, int64]{a.Name, annInt(a, "contact_count")}
		}, false)
	})

	runAgg("test_order_by_aggregate_transform", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		orm.RegisterTransform("mod100", func(lhs orm.Expression) *orm.Transform {
			tr := orm.NewTransform("mod100", lhs)
			tr.Template = "MOD(%(expressions)s, 100)"
			return tr
		})
		rows, err := BookObjects(tc.DB()).ValuesQuery("publisher").Annotate(map[string]orm.Expression{
			"sum_pages": orm.Sum("pages"),
		}).OrderBy("sum_pages__mod100").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[int64, int64]
		for _, r := range rows {
			got = append(got, pair[int64, int64]{mapInt(r, "publisher"), mapInt(r, "sum_pages")})
		}
		ormtest.AssertValuesEqual(t, got, []pair[int64, int64]{
			{s.p2.ID, 528}, {s.p4.ID, 946}, {s.p1.ID, 747}, {s.p3.ID, 1482},
		})
	})

	runAgg("test_order_by_aggregate_default_alias", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		e := orm.Count("book")
		got, err := PublisherObjects(tc.DB()).ValuesQuery("book").Annotate(map[string]orm.Expression{
			e.DefaultAlias(): e,
		}).OrderBy("book__count", "book__id").ValuesQuery("book").Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{
			nil, s.b1.ID, s.b2.ID, s.b3.ID, s.b4.ID, s.b5.ID, s.b6.ID,
		})
	})

	runAgg("test_empty_result_optimization", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		var res map[string]any
		var err error
		ormtest.AssertNumQueries(t, tc.DB(), 0, func() {
			res, err = PublisherObjects(tc.DB()).None().Aggregate(tc.Ctx(), map[string]orm.Expression{
				"sum_awards":  orm.Sum("num_awards"),
				"books_count": orm.Count("book"),
			})
		})
		ormtest.AssertNoError(t, err)
		if res["sum_awards"] != nil || mapInt(res, "books_count") != 0 {
			t.Fatalf("got %v, want {sum_awards:nil, books_count:0}", res)
		}

		rawBooksCount := orm.NewFunc("COUNT", orm.F("book"))
		rawBooksCount.ForceAggregate = true
		ormtest.AssertNumQueries(t, tc.DB(), 1, func() {
			res, err = PublisherObjects(tc.DB()).None().Aggregate(tc.Ctx(), map[string]orm.Expression{
				"sum_awards":  orm.Sum("num_awards"),
				"books_count": rawBooksCount,
			})
		})
		ormtest.AssertNoError(t, err)
		if res["sum_awards"] != nil || mapInt(res, "books_count") != 0 {
			t.Fatalf("got %v", res)
		}
	})

	runAgg("test_coalesced_empty_result_set", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		var res map[string]any
		var err error
		ormtest.AssertNumQueries(t, tc.DB(), 0, func() {
			res, err = PublisherObjects(tc.DB()).None().Aggregate(tc.Ctx(), map[string]orm.Expression{
				"sum_awards": orm.Coalesce(orm.Sum("num_awards"), 0),
			})
		})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "sum_awards") != 0 {
			t.Fatalf("got %v, want 0", res)
		}

		ormtest.AssertNumQueries(t, tc.DB(), 0, func() {
			res, err = PublisherObjects(tc.DB()).None().Aggregate(tc.Ctx(), map[string]orm.Expression{
				"sum_awards": orm.Coalesce(orm.Sum("num_awards"), nil, 0),
			})
		})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "sum_awards") != 0 {
			t.Fatalf("got %v, want 0", res)
		}

		ormtest.AssertNumQueries(t, tc.DB(), 0, func() {
			res, err = PublisherObjects(tc.DB()).None().Aggregate(tc.Ctx(), map[string]orm.Expression{
				"sum_awards": orm.Coalesce(orm.Coalesce(orm.Sum("num_awards"), nil), 0),
			})
		})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "sum_awards") != 0 {
			t.Fatalf("got %v, want 0", res)
		}

		ormtest.AssertNumQueries(t, tc.DB(), 1, func() {
			res, err = StoreObjects(tc.DB()).None().Aggregate(tc.Ctx(), map[string]orm.Expression{
				"latest_opening": orm.Coalesce(orm.Max("original_opening"), orm.NewRawSQL("CURRENT_TIMESTAMP", nil)),
			})
		})
		ormtest.AssertNoError(t, err)
		if res["latest_opening"] == nil {
			t.Fatalf("expected non-nil latest_opening, got nil")
		}
	})

	runAgg("test_aggregation_default_unsupported_by_count", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		_, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"c": orm.Count("age", orm.WithAggDefault(0)),
		})
		if err == nil || !strings.Contains(err.Error(), "Count does not allow default.") {
			t.Fatalf("got err=%v, want 'Count does not allow default.'", err)
		}
	})

	runAgg("test_aggregation_default_unset", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		aggs := []func(any, ...orm.AggregateOption) *orm.Aggregate{orm.Avg, orm.Max, orm.Min, orm.StdDev, orm.Sum, orm.Variance}
		for _, fn := range aggs {
			res, err := AuthorObjects(tc.DB()).Filter(orm.KV{"age__gt": 100}).Aggregate(tc.Ctx(), map[string]orm.Expression{
				"value": fn("age"),
			})
			ormtest.AssertNoError(t, err)
			if res["value"] != nil {
				t.Fatalf("got %v, want nil", res["value"])
			}
		}
	})

	runAgg("test_aggregation_default_zero", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		aggs := []func(any, ...orm.AggregateOption) *orm.Aggregate{orm.Avg, orm.Max, orm.Min, orm.StdDev, orm.Sum, orm.Variance}
		for _, fn := range aggs {
			res, err := AuthorObjects(tc.DB()).Filter(orm.KV{"age__gt": 100}).Aggregate(tc.Ctx(), map[string]orm.Expression{
				"value": fn("age", orm.WithAggDefault(0)),
			})
			ormtest.AssertNoError(t, err)
			if mapFloat(res, "value") != 0 {
				t.Fatalf("got %v, want 0", res["value"])
			}
		}
	})

	runAgg("test_aggregation_default_integer", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		aggs := []func(any, ...orm.AggregateOption) *orm.Aggregate{orm.Avg, orm.Max, orm.Min, orm.StdDev, orm.Sum, orm.Variance}
		for _, fn := range aggs {
			res, err := AuthorObjects(tc.DB()).Filter(orm.KV{"age__gt": 100}).Aggregate(tc.Ctx(), map[string]orm.Expression{
				"value": fn("age", orm.WithAggDefault(21)),
			})
			ormtest.AssertNoError(t, err)
			if mapFloat(res, "value") != 21 {
				t.Fatalf("got %v, want 21", res["value"])
			}
		}
	})

	runAgg("test_aggregation_default_expression", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		aggs := []func(any, ...orm.AggregateOption) *orm.Aggregate{orm.Avg, orm.Max, orm.Min, orm.StdDev, orm.Sum, orm.Variance}
		for _, fn := range aggs {
			res, err := AuthorObjects(tc.DB()).Filter(orm.KV{"age__gt": 100}).Aggregate(tc.Ctx(), map[string]orm.Expression{
				"value": fn("age", orm.WithAggDefault(orm.NewValue(5).Mul(orm.NewValue(7)))),
			})
			ormtest.AssertNoError(t, err)
			if mapFloat(res, "value") != 35 {
				t.Fatalf("got %v, want 35", res["value"])
			}
		}
	})

	runAgg("test_aggregation_default_group_by", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		rows, err := PublisherObjects(tc.DB()).ValuesQuery("name").Annotate(map[string]orm.Expression{
			"books": orm.Count("book"),
			"pages": orm.Sum("book__pages", orm.WithAggDefault(0)),
		}).Filter(orm.KV{"books": 0}).Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0]["name"] != "Jonno's House of Books" || mapInt(rows[0], "books") != 0 || mapInt(rows[0], "pages") != 0 {
			t.Fatalf("got %v", rows)
		}
	})

	runAgg("test_aggregation_default_compound_expression", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		formula := orm.Avg("book__rating", orm.WithAggDefault(2.5)).Mul(20.0)
		rows, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"rating": formula,
		}).OrderBy("name").ValuesQuery("name", "rating").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[string, float64]
		for _, r := range rows {
			got = append(got, pair[string, float64]{r["name"].(string), mapFloat(r, "rating")})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, float64]{
			{"Apress", 85.0}, {"Jonno's House of Books", 50.0}, {"Morgan Kaufmann", 100.0},
			{"Prentice Hall", 80.0}, {"Sams", 60.0},
		})
	})

	runAgg("test_aggregation_default_using_time_from_python", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		expr := orm.Min("store__friday_night_closing", orm.WithFilter(orm.Not(orm.KV{"store__name": "Amazon.com"})), orm.WithAggDefault(types.Time{Hour: 17}))
		rows, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"oldest_store_opening": expr}).OrderBy("isbn").ValuesQuery("isbn", "oldest_store_opening").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[string, types.Time]
		for _, r := range rows {
			got = append(got, pair[string, types.Time]{r["isbn"].(string), r["oldest_store_opening"].(types.Time)})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, types.Time]{
			{"013235613", types.Time{Hour: 21, Minute: 30}},
			{"013790395", types.Time{Hour: 23, Minute: 59, Second: 59}},
			{"067232959", types.Time{Hour: 17}},
			{"155860191", types.Time{Hour: 21, Minute: 30}},
			{"159059725", types.Time{Hour: 23, Minute: 59, Second: 59}},
			{"159059996", types.Time{Hour: 21, Minute: 30}},
		})
	})

	runAgg("test_aggregation_default_using_time_from_database", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		now := time.Now().UTC()
		defExpr := orm.TruncHour(orm.Now())
		defExpr.OutputField = orm.NewTimeField("")
		expr := orm.Min("store__friday_night_closing", orm.WithFilter(orm.Not(orm.KV{"store__name": "Amazon.com"})), orm.WithAggDefault(defExpr))
		rows, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"oldest_store_opening": expr}).OrderBy("isbn").ValuesQuery("isbn", "oldest_store_opening").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[string, types.Time]
		for _, r := range rows {
			got = append(got, pair[string, types.Time]{r["isbn"].(string), r["oldest_store_opening"].(types.Time)})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, types.Time]{
			{"013235613", types.Time{Hour: 21, Minute: 30}},
			{"013790395", types.Time{Hour: 23, Minute: 59, Second: 59}},
			{"067232959", types.Time{Hour: now.Hour()}},
			{"155860191", types.Time{Hour: 21, Minute: 30}},
			{"159059725", types.Time{Hour: 23, Minute: 59, Second: 59}},
			{"159059996", types.Time{Hour: 21, Minute: 30}},
		})
	})

	runAgg("test_aggregation_default_using_date_from_python", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		expr := orm.Min("book__pubdate", orm.WithAggDefault(d(1970, 1, 1)))
		rows, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{"earliest_pubdate": expr}).OrderBy("name").ValuesQuery("name", "earliest_pubdate").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[string, types.Date]
		for _, r := range rows {
			got = append(got, pair[string, types.Date]{r["name"].(string), r["earliest_pubdate"].(types.Date)})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, types.Date]{
			{"Apress", d(2007, 12, 6)},
			{"Jonno's House of Books", d(1970, 1, 1)},
			{"Morgan Kaufmann", d(1991, 10, 15)},
			{"Prentice Hall", d(1995, 1, 15)},
			{"Sams", d(2008, 3, 3)},
		})
	})

	runAgg("test_aggregation_default_using_date_from_database", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		now := time.Now().UTC()
		expr := orm.Min("book__pubdate", orm.WithAggDefault(orm.TruncDate(orm.Now())))
		rows, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{"earliest_pubdate": expr}).OrderBy("name").ValuesQuery("name", "earliest_pubdate").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[string, types.Date]
		for _, r := range rows {
			got = append(got, pair[string, types.Date]{r["name"].(string), r["earliest_pubdate"].(types.Date)})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, types.Date]{
			{"Apress", d(2007, 12, 6)},
			{"Jonno's House of Books", d(now.Year(), now.Month(), now.Day())},
			{"Morgan Kaufmann", d(1991, 10, 15)},
			{"Prentice Hall", d(1995, 1, 15)},
			{"Sams", d(2008, 3, 3)},
		})
	})

	runAgg("test_aggregation_default_using_datetime_from_python", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		expr := orm.Min("store__original_opening", orm.WithFilter(orm.Not(orm.KV{"store__name": "Amazon.com"})), orm.WithAggDefault(dt(1970, 1, 1, 0, 0, 0)))
		rows, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"oldest_store_opening": expr}).OrderBy("isbn").ValuesQuery("isbn", "oldest_store_opening").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[string, time.Time]
		for _, r := range rows {
			got = append(got, pair[string, time.Time]{r["isbn"].(string), r["oldest_store_opening"].(time.Time)})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, time.Time]{
			{"013235613", dt(1945, 4, 25, 16, 24, 14)},
			{"013790395", dt(2001, 3, 15, 11, 23, 37)},
			{"067232959", dt(1970, 1, 1, 0, 0, 0)},
			{"155860191", dt(1945, 4, 25, 16, 24, 14)},
			{"159059725", dt(2001, 3, 15, 11, 23, 37)},
			{"159059996", dt(1945, 4, 25, 16, 24, 14)},
		})
	})

	runAgg("test_aggregation_default_using_datetime_from_database", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		now := time.Now().UTC().Truncate(time.Hour)
		defExpr := orm.TruncHour(orm.Now())
		defExpr.OutputField = orm.NewDateTimeField("")
		expr := orm.Min("store__original_opening", orm.WithFilter(orm.Not(orm.KV{"store__name": "Amazon.com"})), orm.WithAggDefault(defExpr))
		rows, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"oldest_store_opening": expr}).OrderBy("isbn").ValuesQuery("isbn", "oldest_store_opening").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[string, time.Time]
		for _, r := range rows {
			got = append(got, pair[string, time.Time]{r["isbn"].(string), r["oldest_store_opening"].(time.Time)})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, time.Time]{
			{"013235613", dt(1945, 4, 25, 16, 24, 14)},
			{"013790395", dt(2001, 3, 15, 11, 23, 37)},
			{"067232959", now},
			{"155860191", dt(1945, 4, 25, 16, 24, 14)},
			{"159059725", dt(2001, 3, 15, 11, 23, 37)},
			{"159059996", dt(1945, 4, 25, 16, 24, 14)},
		})
	})

	runAgg("test_aggregation_default_using_duration_from_python", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		res, err := PublisherObjects(tc.DB()).Filter(orm.KV{"num_awards__gt": 3}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"value": orm.Sum("duration", orm.WithAggDefault(types.Duration(0))),
		})
		ormtest.AssertNoError(t, err)
		if res["value"] != types.Duration(0) {
			t.Fatalf("got %T %v, want Duration(0)", res["value"], res["value"])
		}
	})

	runAgg("test_aggregation_default_using_duration_from_database", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		res, err := PublisherObjects(tc.DB()).Filter(orm.KV{"num_awards__gt": 3}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"value": orm.Sum("duration", orm.WithAggDefault(orm.Now().Sub(orm.Now()))),
		})
		ormtest.AssertNoError(t, err)
		if res["value"] != types.Duration(0) {
			t.Fatalf("got %T %v, want Duration(0)", res["value"], res["value"])
		}
	})

	runAgg("test_aggregation_default_using_decimal_from_python", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		res, err := BookObjects(tc.DB()).Filter(orm.KV{"rating__lt": 3.0}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"value": orm.Sum("price", orm.WithAggDefault(mustDec("0.00"))),
		})
		ormtest.AssertNoError(t, err)
		assertDecEqual(t, res["value"], "0.00")
	})

	runAgg("test_aggregation_default_using_decimal_from_database", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		res, err := BookObjects(tc.DB()).Filter(orm.KV{"rating__lt": 3.0}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"value": orm.Sum("price", orm.WithAggDefault(orm.Pi())),
		})
		ormtest.AssertNoError(t, err)
		assertApproxDec(t, res["value"], fmt.Sprintf("%.10f", math.Pi), 6)
	})

	runAgg("test_aggregation_default_passed_another_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		res, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"value": orm.Sum("price", orm.WithFilter(orm.Q(orm.KV{"rating__lt": 3.0})), orm.WithAggDefault(orm.Avg("pages").Div(10.0))),
		})
		ormtest.AssertNoError(t, err)
		assertApproxDec(t, res["value"], "61.72", 2)
	})

	runAgg("test_aggregation_default_after_annotation", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		res, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"double_num_awards": orm.F("num_awards").Mul(2),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"value": orm.Sum("double_num_awards", orm.WithAggDefault(0)),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "value") != 40 {
			t.Fatalf("got %v, want 40", res["value"])
		}
	})

	runAgg("test_aggregation_default_not_in_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		e := orm.Sum("num_awards")
		res, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"avg_rating": orm.Avg("book__rating", orm.WithAggDefault(2.5)),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{e.DefaultAlias(): e})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "num_awards__sum") != 20 {
			t.Fatalf("got %v, want 20", res["num_awards__sum"])
		}
	})

	runAgg("test_exists_none_with_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		qs, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"count":  orm.Count("id"),
			"exists": orm.NewExists(AuthorObjects(tc.DB()).None().RawQuery()),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(qs) != 6 {
			t.Fatalf("got %d, want 6", len(qs))
		}
	})

	runAgg("test_alias_sql_injection", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		crafted := []string{`injected_name" from "aggregation_author"; --`}
		for c := 0; c < 32; c++ {
			crafted = append(crafted, fmt.Sprintf("name%c", c))
		}
		for c := 0x7F; c < 0xA0; c++ {
			crafted = append(crafted, fmt.Sprintf("name%c", rune(c)))
		}
		for _, al := range crafted {
			_, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{al: orm.Avg("age")})
			if err == nil {
				t.Fatalf("expected error for crafted alias %q", al)
			}
		}
	})

	runAgg("test_exists_extra_where_with_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		qs, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"count":  orm.Count("id"),
			"exists": orm.NewExists(AuthorObjects(tc.DB()).Filter(&orm.ExtraWhere{SQLs: []string{"1=0"}}).RawQuery()),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(qs) != 6 {
			t.Fatalf("got %d, want 6", len(qs))
		}
	})

	runAgg("test_multiple_aggregate_references", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		res, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"total_books":           orm.Count("book"),
			"coalesced_total_books": orm.Coalesce("total_books", 0),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "total_books") != 10 || mapInt(res, "coalesced_total_books") != 10 {
			t.Fatalf("got %v, want {total_books:10, coalesced_total_books:10}", res)
		}
	})

	runAgg("test_group_by_transform_column", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		rows, err := StoreObjects(tc.DB()).ValuesQuery("original_opening__date", "name").Annotate(map[string]orm.Expression{
			"books__count": orm.Count("books"),
		}).OrderBy("name").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []triple[types.Date, string, int64]
		for _, r := range rows {
			got = append(got, triple[types.Date, string, int64]{
				r["original_opening__date"].(types.Date), r["name"].(string), mapInt(r, "books__count"),
			})
		}
		ormtest.AssertValuesEqual(t, got, []triple[types.Date, string, int64]{
			{d(1994, 4, 23), "Amazon.com", 6},
			{d(2001, 3, 15), "Books.com", 4},
			{d(1945, 4, 25), "Mamma and Pappa's Books", 3},
		})
	})

	runAgg("test_group_by_reference_subquery", func(t *testing.T, tc *ormtest.TestCase, s aggSeed) {
		authorQS := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"publisher_id": orm.F("book__publisher"),
		}).ValuesQuery("publisher_id").Annotate(map[string]orm.Expression{
			"cnt": orm.Count("*"),
		}).ValuesQuery("publisher_id")
		qs := PublisherObjects(tc.DB()).Filter(orm.KV{"pk__in": authorQS})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s.p1, s.p2, s.p3, s.p4}, false)
	})

	runAgg("test_having_with_no_group_by", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		got, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"static_value": orm.NewValue("static-value"),
		}).ValuesQuery("static_value").Annotate(map[string]orm.Expression{
			"sum": orm.Sum("age"),
		}).Filter(orm.KV{"sum__gte": 0}).ValuesQuery("sum").Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(337)})
	})

	runAgg("test_aggregate_arity", func(t *testing.T, tc *ormtest.TestCase, _ aggSeed) {
		for _, aggFn := range []func(any, ...orm.AggregateOption) *orm.Aggregate{orm.Avg, orm.Max, orm.Min, orm.Sum, orm.Count, orm.StdDev, orm.Variance} {
			a := aggFn(orm.NewValue(1))
			a.Expressions = append(a.Expressions, orm.NewValue(2))
			_, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"x": a})
			if err == nil {
				t.Fatalf("expected arity error for multi-expression %s", a.Function)
			}
		}
	})
}

type pruningSeed struct {
	a1, a2 *Author
	p1, p2 *Publisher
	b1, b2 *Book
}

func seedPruningData(ctx context.Context, db *conn.DB) (pruningSeed, error) {
	var s pruningSeed
	var err error
	s.a1, err = AuthorObjects(db).Create(ctx, orm.KV{"age": 1})
	if err != nil {
		return s, err
	}
	s.a2, err = AuthorObjects(db).Create(ctx, orm.KV{"age": 2})
	if err != nil {
		return s, err
	}
	s.p1, err = PublisherObjects(db).Create(ctx, orm.KV{"num_awards": 1})
	if err != nil {
		return s, err
	}
	s.p2, err = PublisherObjects(db).Create(ctx, orm.KV{"num_awards": 0})
	if err != nil {
		return s, err
	}
	today := d(2024, 1, 1)
	s.b1, err = BookObjects(db).Create(ctx, orm.KV{
		"name": "b1", "publisher": s.p1, "pages": 100, "rating": 4.5, "price": mustDec("10"), "contact": s.a1, "pubdate": today,
	})
	if err != nil {
		return s, err
	}
	r1, _ := s.b1.Authors(db)
	if err = r1.Add(ctx, s.a1); err != nil {
		return s, err
	}
	s.b2, err = BookObjects(db).Create(ctx, orm.KV{
		"name": "b2", "publisher": s.p2, "pages": 1000, "rating": 3.2, "price": mustDec("50"), "contact": s.a2, "pubdate": today,
	})
	if err != nil {
		return s, err
	}
	r2, _ := s.b2.Authors(db)
	if err = r2.Add(ctx, s.a1, s.a2); err != nil {
		return s, err
	}
	return s, nil
}

func TestAggregateAnnotationPruning(t *testing.T) {
	suite := newAggregationSuite(t)

	runPrune := func(name string, fn func(*testing.T, *ormtest.TestCase, pruningSeed)) {
		suite.RunTestCase("AggregateAnnotationPruningTests/"+name, func(t *testing.T, tc *ormtest.TestCase) {
			s, err := seedPruningData(tc.Ctx(), tc.DB())
			ormtest.AssertNoError(t, err)
			fn(t, tc, s)
		})
	}

	runPrune("test_unused_aliased_aggregate_pruned", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		var cnt int64
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			var err error
			cnt, err = BookObjects(tc.DB()).Alias(map[string]orm.Expression{
				"authors_count": orm.Count("authors"),
			}).Count(ctx)
			return err
		})
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("got %d, want 2", cnt)
		}
		sqlStr := strings.ToLower(queries[0].SQL)
		if strings.Count(sqlStr, "select") != 2 || strings.Contains(sqlStr, "authors_count") {
			t.Fatalf("unexpected SQL: %s", queries[0].SQL)
		}
	})

	runPrune("test_unused_aliased_aggregate_and_annotation_reverse_fk", func(t *testing.T, tc *ormtest.TestCase, s pruningSeed) {
		_, err := BookObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"name": "b3", "publisher": s.p2, "pages": 1000, "rating": 4.2, "price": mustDec("50"), "contact": s.a2, "pubdate": d(2024, 1, 1),
		})
		ormtest.AssertNoError(t, err)
		cnt, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"total_pages": orm.Sum("book__pages"),
			"good_book":   orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"book__rating__gt": 4.0}, orm.NewValue(true))}, orm.NewValue(false), nil),
		}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("got %d, want 3", cnt)
		}
	})

	runPrune("test_unused_aliased_aggregate_and_annotation_reverse_fk_grouped", func(t *testing.T, tc *ormtest.TestCase, s pruningSeed) {
		_, err := BookObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"name": "b3", "publisher": s.p2, "pages": 1000, "rating": 4.2, "price": mustDec("50"), "contact": s.a2, "pubdate": d(2024, 1, 1),
		})
		ormtest.AssertNoError(t, err)
		cnt, err := PublisherObjects(tc.DB()).ValuesQuery("id", "name").Annotate(map[string]orm.Expression{
			"total_pages": orm.Sum("book__pages"),
		}).Annotate(map[string]orm.Expression{
			"good_book": orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"book__rating__gt": 4.0}, orm.NewValue(true))}, orm.NewValue(false), nil),
		}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("got %d, want 3", cnt)
		}
	})

	runPrune("test_non_aggregate_annotation_pruned", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			_, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
				"name_lower": orm.Lower("name"),
			}).Count(ctx)
			return err
		})
		ormtest.AssertNoError(t, err)
		sqlStr := strings.ToLower(queries[0].SQL)
		if strings.Count(sqlStr, "select") != 1 || strings.Contains(sqlStr, "name_lower") {
			t.Fatalf("unexpected SQL: %s", queries[0].SQL)
		}
	})

	runPrune("test_unreferenced_aggregate_annotation_pruned", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		var cnt int64
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			var err error
			cnt, err = BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
				"authors_count": orm.Count("authors"),
			}).Count(ctx)
			return err
		})
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("got %d, want 2", cnt)
		}
		sqlStr := strings.ToLower(queries[0].SQL)
		if strings.Count(sqlStr, "select") != 2 || strings.Contains(sqlStr, "authors_count") {
			t.Fatalf("unexpected SQL: %s", queries[0].SQL)
		}
	})

	runPrune("test_referenced_aggregate_annotation_kept", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			e := orm.Avg("authors_count")
			_, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
				"authors_count": orm.Count("authors"),
			}).Aggregate(ctx, map[string]orm.Expression{e.DefaultAlias(): e})
			return err
		})
		ormtest.AssertNoError(t, err)
		sqlStr := strings.ToLower(queries[0].SQL)
		if strings.Count(sqlStr, "select") != 2 || strings.Count(sqlStr, "authors_count") != 2 {
			t.Fatalf("unexpected SQL: %s", queries[0].SQL)
		}
	})

	runPrune("test_referenced_group_by_annotation_kept", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		cnt, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"pages_mod": orm.Mod("pages", 10),
		}).ValuesQuery("pages_mod").Annotate(map[string]orm.Expression{
			"mod_count": orm.Count("*"),
		}).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 1 {
			t.Fatalf("got %d, want 1", cnt)
		}
	})

	runPrune("test_referenced_subquery_requires_wrapping", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		totalBooks := BookAuthorsObjects(tc.DB()).ValuesQuery("author").Filter(orm.KV{
			"author": orm.OuterRef("pk"),
		}).Annotate(map[string]orm.Expression{
			"total": orm.Count("book"),
		}).ValuesQuery("total")
		var agg map[string]any
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			var err error
			agg, err = AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
				"total_books": orm.NewSubquery(totalBooks.RawQuery()),
			}).ValuesQuery("pk", "total_books").Aggregate(ctx, map[string]orm.Expression{
				"sum_total_books": orm.Sum("total_books"),
			})
			return err
		})
		ormtest.AssertNoError(t, err)
		sqlStr := strings.ToLower(queries[0].SQL)
		if strings.Count(sqlStr, "select") != 3 {
			t.Fatalf("expected 3 SELECTs, got %s", queries[0].SQL)
		}
		if mapInt(agg, "sum_total_books") != 3 {
			t.Fatalf("got %v, want 3", agg)
		}
	})

	runPrune("test_referenced_composed_subquery_requires_wrapping", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		totalBooks := BookAuthorsObjects(tc.DB()).ValuesQuery("author").Filter(orm.KV{
			"author": orm.OuterRef("pk"),
		}).Annotate(map[string]orm.Expression{
			"total": orm.Count("book"),
		}).ValuesQuery("total")
		var agg map[string]any
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			var err error
			agg, err = AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
				"total_books": orm.NewSubquery(totalBooks.RawQuery()),
			}).Annotate(map[string]orm.Expression{
				"total_books_ref": orm.F("total_books").Div(1),
			}).ValuesQuery("pk", "total_books_ref").Aggregate(ctx, map[string]orm.Expression{
				"sum_total_books": orm.Sum("total_books_ref"),
			})
			return err
		})
		ormtest.AssertNoError(t, err)
		sqlStr := strings.ToLower(queries[0].SQL)
		if strings.Count(sqlStr, "select") != 3 {
			t.Fatalf("expected 3 SELECTs, got %s", queries[0].SQL)
		}
		if mapInt(agg, "sum_total_books") != 3 {
			t.Fatalf("got %v, want 3", agg)
		}
	})

	runPrune("test_referenced_window_requires_wrapping", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		if !tc.DB().Backend().Features().SupportsOverClause() {
			t.Skip("Database doesn't support feature(s): supports_over_clause")
		}
		qs := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"avg_publisher_pages": orm.Coalesce(orm.NewWindow(orm.Avg("pages"), orm.WithPartitionBy(orm.F("publisher"))), 0.0),
		})
		var agg map[string]any
		queries, err := ormtest.CaptureQueriesCtx(t, tc.Ctx(), tc.DB(), func(ctx context.Context) error {
			var err error
			agg, err = qs.Aggregate(ctx, map[string]orm.Expression{
				"sum_avg_publisher_pages": orm.Sum("avg_publisher_pages"),
				"books_count":             orm.Count("id"),
			})
			return err
		})
		ormtest.AssertNoError(t, err)
		sqlStr := strings.ToLower(queries[0].SQL)
		if strings.Count(sqlStr, "select") != 2 {
			t.Fatalf("expected 2 SELECTs, got %s", queries[0].SQL)
		}
		if mapFloat(agg, "sum_avg_publisher_pages") != 1100.0 || mapInt(agg, "books_count") != 2 {
			t.Fatalf("got %v", agg)
		}
	})

	runPrune("test_aggregate_reference_lookup_rhs", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		res, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"max_book_author": orm.Max("book__authors"),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"count": orm.Count("id", orm.WithFilter(orm.Q(orm.KV{"id": orm.F("max_book_author")}))),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "count") != 1 {
			t.Fatalf("got %v, want 1", res)
		}
	})

	runPrune("test_aggregate_reference_lookup_rhs_iter", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		res, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"max_book_author": orm.Max("book__authors"),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"count": orm.Count("id", orm.WithFilter(orm.Q(orm.KV{"id__in": []any{orm.F("max_book_author"), 0}}))),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "count") != 1 {
			t.Fatalf("got %v, want 1", res)
		}
	})

	runPrune("test_aggregate_combined_queries", func(t *testing.T, tc *ormtest.TestCase, _ pruningSeed) {
		if !tc.DB().Backend().Features().SupportsSelectUnion() {
			t.Skip("Database doesn't support feature(s): supports_select_union")
		}
		qs1 := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"other": orm.NewValue(0),
		}).ValuesQuery("age", "other")
		qs2 := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"age":   orm.NewValue(0),
			"other": orm.NewValue(0),
		}).ValuesQuery("age", "other")
		cnt, err := qs1.Union(qs2).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("got %d, want 3", cnt)
		}
	})
}
