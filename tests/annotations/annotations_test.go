package annotations

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

type pair[A, B any] struct {
	A A
	B B
}

type quad[A, B, C, D any] struct {
	A A
	B B
	C C
	D D
}

type nonet[A, B, C, D, E, F, G, H, I any] struct {
	A A
	B B
	C C
	D D
	E E
	F F
	G G
	H H
	I I
}

func d(y int, m time.Month, day int) types.Date {
	return types.Date{Year: y, Month: m, Day: day}
}

func dt(y int, m time.Month, day, hr, min, sec int) time.Time {
	return time.Date(y, m, day, hr, min, sec, 0, time.UTC)
}

func mustDec(s string) types.Decimal {
	dec, err := types.ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return dec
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

func annFloat(m orm.Model, key string) float64 {
	v, ok := m.State().GetAnnotation(key)
	if !ok || v == nil {
		return 0
	}
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case types.Decimal:
		f, _ := x.Float64()
		return f
	default:
		return 0
	}
}

func annBool(m orm.Model, key string) (bool, bool) {
	v, ok := m.State().GetAnnotation(key)
	if !ok || v == nil {
		return false, false
	}
	switch x := v.(type) {
	case bool:
		return x, true
	case int64:
		return x != 0, true
	default:
		return false, true
	}
}

func mapInt(m map[string]any, key string) int64 {
	v := m[key]
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	default:
		return 0
	}
}

type annotationSeed struct {
	a1, a2, a3, a4, a5, a6, a7, a8, a9 *Author
	p1, p2, p3, p4, p5                 *Publisher
	b1, b2, b3, b4, b5, b6             *Book
	s1, s2, s3                         *Store
}

func seedNonAggregateData(t *testing.T, ctx context.Context, db *conn.DB) annotationSeed {
	t.Helper()
	var s annotationSeed
	var err error
	mkAuthor := func(name string, age int64) *Author {
		a, e := AuthorObjects(db).Create(ctx, orm.KV{"name": name, "age": age})
		ormtest.AssertNoError(t, e)
		return a
	}
	s.a1 = mkAuthor("Adrian Holovaty", 34)
	s.a2 = mkAuthor("Jacob Kaplan-Moss", 35)
	s.a3 = mkAuthor("Brad Dayley", 45)
	s.a4 = mkAuthor("James Bennett", 29)
	s.a5 = mkAuthor("Jeffrey Forcier", 37)
	s.a6 = mkAuthor("Paul Bissex", 29)
	s.a7 = mkAuthor("Wesley J. Chun", 25)
	s.a8 = mkAuthor("Peter Norvig", 57)
	s.a9 = mkAuthor("Stuart Russell", 46)

	addFriends := func(a *Author, fs ...*Author) {
		rel, e := a.Friends(db)
		ormtest.AssertNoError(t, e)
		args := make([]any, len(fs))
		for i, f := range fs {
			args[i] = f
		}
		ormtest.AssertNoError(t, rel.Add(ctx, args...))
	}
	addFriends(s.a1, s.a2, s.a4)
	addFriends(s.a2, s.a1, s.a7)
	addFriends(s.a4, s.a1)
	addFriends(s.a5, s.a6, s.a7)
	addFriends(s.a6, s.a5, s.a7)
	addFriends(s.a7, s.a2, s.a5, s.a6)
	addFriends(s.a8, s.a9)
	addFriends(s.a9, s.a8)

	mkPub := func(name string, awards int64) *Publisher {
		p, e := PublisherObjects(db).Create(ctx, orm.KV{"name": name, "num_awards": awards})
		ormtest.AssertNoError(t, e)
		return p
	}
	s.p1 = mkPub("Apress", 3)
	s.p2 = mkPub("Sams", 1)
	s.p3 = mkPub("Prentice Hall", 7)
	s.p4 = mkPub("Morgan Kaufmann", 9)
	s.p5 = mkPub("Jonno's House of Books", 0)

	mkBook := func(isbn, name string, pages int64, rating float64, price string, contact *Author, pub *Publisher, pubdate types.Date) *Book {
		b, e := BookObjects(db).Create(ctx, orm.KV{
			"isbn":      isbn,
			"name":      name,
			"pages":     pages,
			"rating":    rating,
			"price":     mustDec(price),
			"contact":   contact,
			"publisher": pub,
			"pubdate":   pubdate,
		})
		ormtest.AssertNoError(t, e)
		return b
	}
	s.b1 = mkBook("159059725", "The Definitive Guide to Django: Web Development Done Right", 447, 4.5, "30.00", s.a1, s.p1, d(2007, 12, 6))
	s.b2 = mkBook("067232959", "Sams Teach Yourself Django in 24 Hours", 528, 3.0, "23.09", s.a3, s.p2, d(2008, 3, 3))
	s.b3 = mkBook("159059996", "Practical Django Projects", 300, 4.0, "29.69", s.a4, s.p1, d(2008, 6, 23))
	s.b4 = mkBook("013235613", "Python Web Development with Django", 350, 4.0, "29.69", s.a5, s.p3, d(2008, 11, 3))
	s.b5 = mkBook("013790395", "Artificial Intelligence: A Modern Approach", 1132, 4.0, "82.80", s.a8, s.p3, d(1995, 1, 15))
	s.b6 = mkBook("155860191", "Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp", 946, 5.0, "75.00", s.a8, s.p4, d(1991, 10, 15))

	addBookAuthors := func(b *Book, as ...*Author) {
		rel, e := b.Authors(db)
		ormtest.AssertNoError(t, e)
		args := make([]any, len(as))
		for i, a := range as {
			args[i] = a
		}
		ormtest.AssertNoError(t, rel.Add(ctx, args...))
	}
	addBookAuthors(s.b1, s.a1, s.a2)
	addBookAuthors(s.b2, s.a3)
	addBookAuthors(s.b3, s.a4)
	addBookAuthors(s.b4, s.a5, s.a6, s.a7)
	addBookAuthors(s.b5, s.a8, s.a9)
	addBookAuthors(s.b6, s.a8)

	mkStore := func(name string, open time.Time, closeT types.Time) *Store {
		st, e := StoreObjects(db).Create(ctx, orm.KV{
			"name":                 name,
			"original_opening":     open,
			"friday_night_closing": closeT,
		})
		ormtest.AssertNoError(t, e)
		return st
	}
	s.s1 = mkStore("Amazon.com", dt(1994, 4, 23, 9, 17, 42), types.Time{Hour: 23, Minute: 59, Second: 59})
	s.s2 = mkStore("Books.com", dt(2001, 3, 15, 11, 23, 37), types.Time{Hour: 23, Minute: 59, Second: 59})
	s.s3 = mkStore("Mamma and Pappa's Books", dt(1945, 4, 25, 16, 24, 14), types.Time{Hour: 21, Minute: 30})

	addStoreBooks := func(st *Store, bs ...*Book) {
		rel, e := st.Books(db)
		ormtest.AssertNoError(t, e)
		args := make([]any, len(bs))
		for i, b := range bs {
			args[i] = b
		}
		ormtest.AssertNoError(t, rel.Add(ctx, args...))
	}
	addStoreBooks(s.s1, s.b1, s.b2, s.b3, s.b4, s.b5, s.b6)
	addStoreBooks(s.s2, s.b1, s.b3, s.b5, s.b6)
	addStoreBooks(s.s3, s.b3, s.b4, s.b6)
	_ = err
	return s
}

func seedAliasData(t *testing.T, ctx context.Context, db *conn.DB) annotationSeed {
	t.Helper()
	var s annotationSeed
	mkAuthor := func(name string, age int64) *Author {
		a, e := AuthorObjects(db).Create(ctx, orm.KV{"name": name, "age": age})
		ormtest.AssertNoError(t, e)
		return a
	}
	s.a1 = mkAuthor("Adrian Holovaty", 34)
	s.a2 = mkAuthor("Jacob Kaplan-Moss", 35)
	s.a3 = mkAuthor("James Bennett", 34)
	s.a4 = mkAuthor("Peter Norvig", 57)
	s.a5 = mkAuthor("Stuart Russell", 46)

	p1, err := PublisherObjects(db).Create(ctx, orm.KV{"name": "Apress", "num_awards": 3})
	ormtest.AssertNoError(t, err)
	s.p1 = p1

	mkBook := func(isbn, name string, pages int64, rating float64, price string, contact *Author, pubdate types.Date) *Book {
		b, e := BookObjects(db).Create(ctx, orm.KV{
			"isbn":      isbn,
			"name":      name,
			"pages":     pages,
			"rating":    rating,
			"price":     mustDec(price),
			"contact":   contact,
			"publisher": p1,
			"pubdate":   pubdate,
		})
		ormtest.AssertNoError(t, e)
		return b
	}
	s.b1 = mkBook("159059725", "The Definitive Guide to Django: Web Development Done Right", 447, 4.5, "30.00", s.a1, d(2007, 12, 6))
	s.b2 = mkBook("159059996", "Practical Django Projects", 300, 4.0, "29.69", s.a3, d(2008, 6, 23))
	s.b3 = mkBook("013790395", "Artificial Intelligence: A Modern Approach", 1132, 4.0, "82.80", s.a4, d(1995, 1, 15))
	s.b4 = mkBook("155860191", "Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp", 946, 5.0, "75.00", s.a4, d(1991, 10, 15))

	addBookAuthors := func(b *Book, as ...*Author) {
		rel, e := b.Authors(db)
		ormtest.AssertNoError(t, e)
		args := make([]any, len(as))
		for i, a := range as {
			args[i] = a
		}
		ormtest.AssertNoError(t, rel.Add(ctx, args...))
	}
	addBookAuthors(s.b1, s.a1, s.a2)
	addBookAuthors(s.b2, s.a3)
	addBookAuthors(s.b3, s.a4, s.a5)
	addBookAuthors(s.b4, s.a4)

	_, err = StoreObjects(db).Create(ctx, orm.KV{
		"name":                 "Amazon.com",
		"original_opening":     dt(1994, 4, 23, 9, 17, 42),
		"friday_night_closing": types.Time{Hour: 23, Minute: 59, Second: 59},
	})
	ormtest.AssertNoError(t, err)
	_, err = StoreObjects(db).Create(ctx, orm.KV{
		"name":                 "Books.com",
		"original_opening":     dt(2001, 3, 15, 11, 23, 37),
		"friday_night_closing": types.Time{Hour: 23, Minute: 59, Second: 59},
	})
	ormtest.AssertNoError(t, err)
	return s
}

func TestAnnotations(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	runNonAgg := func(name string, fn func(t *testing.T, tc *ormtest.TestCase, s annotationSeed)) {
		suite.RunTestCase("NonAggregateAnnotationTestCase/"+name, func(t *testing.T, tc *ormtest.TestCase) {
			s := seedNonAggregateData(t, tc.Ctx(), tc.DB())
			fn(t, tc, s)
		})
	}

	runNonAgg("test_basic_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"is_book": orm.NewValue(1)}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if annInt(b, "is_book") != int64(1) {
				t.Fatalf("got %v, want 1", annInt(b, "is_book"))
			}
		}
	})

	runNonAgg("test_basic_f_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"another_rating": orm.F("rating")}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if annFloat(b, "another_rating") != b.Rating {
				t.Fatalf("got %v, want %v", annFloat(b, "another_rating"), b.Rating)
			}
		}
	})

	runNonAgg("test_joined_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).SelectRelated("publisher").Annotate(map[string]orm.Expression{
			"num_awards": orm.F("publisher__num_awards"),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			pub, err := b.Publisher(tc.Ctx(), tc.DB())
			ormtest.AssertNoError(t, err)
			if annInt(b, "num_awards") != pub.NumAwards {
				t.Fatalf("got %v, want %d", annInt(b, "num_awards"), pub.NumAwards)
			}
		}
	})

	runNonAgg("test_joined_transformed_annotation", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		db := tc.DB()
		emps := []*Employee{
			NewEmployee(), NewEmployee(), NewEmployee(),
		}
		emps[0].FirstName, emps[0].LastName, emps[0].Age, emps[0].StoreID, emps[0].Salary = "John", "Doe", 18, s.s1.ID, mustDec("15000")
		emps[1].FirstName, emps[1].LastName, emps[1].Age, emps[1].StoreID, emps[1].Salary = "Jane", "Jones", 30, s.s2.ID, mustDec("30000")
		emps[2].FirstName, emps[2].LastName, emps[2].Age, emps[2].StoreID, emps[2].Salary = "Jo", "Smith", 55, s.s3.ID, mustDec("50000")
		_, err := EmployeeObjects(db).BulkCreate(tc.Ctx(), emps)
		ormtest.AssertNoError(t, err)

		got, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{
			"store_opened_year": orm.F("store__original_opening__year"),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, e := range got {
			st, err := e.Store(tc.Ctx(), db)
			ormtest.AssertNoError(t, err)
			if annInt(e, "store_opened_year") != int64(st.OriginalOpening.Year()) {
				t.Fatalf("got %v, want %d", annInt(e, "store_opened_year"), st.OriginalOpening.Year())
			}
		}
	})

	runNonAgg("test_custom_transform_annotation", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		orm.RegisterTransform("floor", func(lhs orm.Expression) *orm.Transform {
			tr := orm.NewTransform("floor", lhs)
			tr.Template = "FLOOR(%(expressions)s)"
			return tr
		})
		rows, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"floor_price": orm.F("price__floor"),
		}).ValuesList(tc.Ctx(), "pk", "floor_price")
		ormtest.AssertNoError(t, err)
		var got []pair[int64, int64]
		for _, r := range rows {
			var fv int64
			switch x := r[1].(type) {
			case int64:
				fv = x
			case float64:
				fv = int64(x)
			}
			got = append(got, pair[int64, int64]{r[0].(int64), fv})
		}
		ormtest.AssertValuesEqual(t, got, []pair[int64, int64]{
			{s.b1.ID, 30}, {s.b2.ID, 23}, {s.b3.ID, 29}, {s.b4.ID, 29}, {s.b5.ID, 82}, {s.b6.ID, 75},
		}, false)
	})

	runNonAgg("test_chaining_transforms", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		_, err := CompanyObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": " Django Software Foundation  "})
		ormtest.AssertNoError(t, err)
		_, err = CompanyObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"name": "Yahoo"})
		ormtest.AssertNoError(t, err)

		for _, expr := range []orm.Expression{orm.Length("name__trim"), orm.F("name__trim__length")} {
			maps, err := CompanyObjects(tc.DB()).Annotate(map[string]orm.Expression{"length": expr}).Values(tc.Ctx(), "name", "length")
			ormtest.AssertNoError(t, err)
			var got []pair[string, int64]
			for _, m := range maps {
				got = append(got, pair[string, int64]{m["name"].(string), mapInt(m, "length")})
			}
			ormtest.AssertValuesEqual(t, got, []pair[string, int64]{
				{" Django Software Foundation  ", 26},
				{"Yahoo", 5},
			}, false)
		}
	})

	runNonAgg("test_mixed_type_annotation_date_interval", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		active := dt(2015, 3, 20, 14, 0, 0)
		dur := types.Duration(time.Hour)
		expires := active.Add(time.Hour)
		_, err := TicketObjects(tc.DB()).Create(tc.Ctx(), orm.KV{"active_at": active, "duration": dur})
		ormtest.AssertNoError(t, err)
		tk, err := TicketObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"expires": orm.NewExpressionWrapper(orm.F("active_at").Add(orm.F("duration")), orm.NewDateTimeField("")),
		}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		v, ok := tk.State().GetAnnotation("expires")
		if !ok {
			t.Fatal("missing expires annotation")
		}
		gotTime, ok := v.(time.Time)
		if !ok || !gotTime.Equal(expires) {
			t.Fatalf("got %v (%T), want %v", v, v, expires)
		}
	})

	runNonAgg("test_mixed_type_annotation_numbers", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		b, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"combined": orm.NewExpressionWrapper(orm.F("pages").Add(orm.F("rating")), orm.NewIntegerField("")),
		}).Get(tc.Ctx(), orm.KV{"isbn": s.b1.Isbn})
		ormtest.AssertNoError(t, err)
		want := int64(float64(s.b1.Pages) + s.b1.Rating)
		if annInt(b, "combined") != want {
			t.Fatalf("got %v, want %d", annInt(b, "combined"), want)
		}
	})

	runNonAgg("test_empty_expression_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		cnt, err := BookObjects(tc.DB()).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)

		books1, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"selected": orm.NewExpressionWrapper(orm.Q(orm.KV{"pk__in": []int{}}), orm.NewBooleanField("")),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if int64(len(books1)) != cnt {
			t.Fatalf("len=%d, want %d", len(books1), cnt)
		}
		for _, b := range books1 {
			if bv, ok := annBool(b, "selected"); !ok || bv {
				t.Fatalf("expected selected=false, got %v (ok=%v)", bv, ok)
			}
		}

		books2, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"selected": orm.NewExpressionWrapper(orm.Q(orm.KV{"pk__in": BookObjects(tc.DB()).None()}), orm.NewBooleanField("")),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if int64(len(books2)) != cnt {
			t.Fatalf("len=%d, want %d", len(books2), cnt)
		}
		for _, b := range books2 {
			if bv, ok := annBool(b, "selected"); !ok || bv {
				t.Fatalf("expected selected=false, got %v (ok=%v)", bv, ok)
			}
		}
	})

	runNonAgg("test_full_expression_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		cnt, err := BookObjects(tc.DB()).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"selected": orm.NewExpressionWrapper(orm.Not(orm.KV{"pk__in": []int{}}), orm.NewBooleanField("")),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if int64(len(books)) != cnt {
			t.Fatalf("len=%d, want %d", len(books), cnt)
		}
		for _, b := range books {
			if bv, ok := annBool(b, "selected"); !ok || !bv {
				t.Fatalf("expected selected=true, got %v (ok=%v)", bv, ok)
			}
		}
	})

	runNonAgg("test_full_expression_wrapped_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		cnt, err := BookObjects(tc.DB()).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"selected": orm.Coalesce(orm.NewExpressionWrapper(orm.Not(orm.KV{"pk__in": []int{}}), orm.NewBooleanField("")), true),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if int64(len(books)) != cnt {
			t.Fatalf("len=%d, want %d", len(books), cnt)
		}
		for _, b := range books {
			if bv, ok := annBool(b, "selected"); !ok || !bv {
				t.Fatalf("expected selected=true, got %v (ok=%v)", bv, ok)
			}
		}
	})

	runNonAgg("test_full_expression_annotation_with_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Filter(orm.KV{"isbn": "159059725"}).Annotate(map[string]orm.Expression{
			"selected":     orm.NewExpressionWrapper(orm.Not(orm.KV{"pk__in": []int{}}), orm.NewBooleanField("")),
			"rating_count": orm.Count("rating"),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(books) != 1 || annInt(books[0], "rating_count") != int64(1) {
			t.Fatalf("unexpected result: %v", books)
		}
	})

	runNonAgg("test_aggregate_over_full_expression_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		cnt, err := BookObjects(tc.DB()).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		res, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"selected": orm.NewExpressionWrapper(orm.Not(orm.KV{"pk__in": []int{}}), orm.NewBooleanField("")),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"selected__sum": orm.Sum(orm.Cast("selected", orm.NewIntegerField(""))),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "selected__sum") != cnt {
			t.Fatalf("got %v, want %d", res["selected__sum"], cnt)
		}
	})

	runNonAgg("test_empty_queryset_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		sub := AuthorObjects(tc.DB()).ValuesQuery("id").None()
		a, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"empty": orm.NewSubquery(sub.RawQuery()),
		}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if v, ok := a.State().GetAnnotation("empty"); !ok || v != nil {
			t.Fatalf("got empty=%v (ok=%v), want nil", v, ok)
		}
	})

	runNonAgg("test_annotate_with_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"is_book":      orm.NewValue(1),
			"rating_count": orm.Count("rating"),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if annInt(b, "is_book") != int64(1) || annInt(b, "rating_count") != int64(1) {
				t.Fatalf("unexpected annotations on %s", b.Name)
			}
		}
	})

	runNonAgg("test_combined_expression_annotation_with_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		b, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"combined":     orm.NewExpressionWrapper(orm.NewValue(3).Mul(orm.NewValue(4)), orm.NewIntegerField("")),
			"rating_count": orm.Count("rating"),
		}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if annInt(b, "combined") != int64(12) || annInt(b, "rating_count") != int64(1) {
			t.Fatalf("got combined=%v, rating_count=%v", annInt(b, "combined"), annInt(b, "rating_count"))
		}
	})

	runNonAgg("test_combined_f_expression_annotation_with_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		b, err := BookObjects(tc.DB()).Filter(orm.KV{"isbn": "159059725"}).Annotate(map[string]orm.Expression{
			"combined":     orm.NewExpressionWrapper(orm.F("price").Mul(orm.F("pages")), orm.NewFloatField("")),
			"rating_count": orm.Count("rating"),
		}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if annFloat(b, "combined") != 13410.0 || annInt(b, "rating_count") != int64(1) {
			t.Fatalf("got combined=%v, rating_count=%v", annFloat(b, "combined"), annInt(b, "rating_count"))
		}
	})

	runNonAgg("test_q_expression_annotation_with_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		if !tc.DB().Backend().Features().SupportsBooleanExprInSelectClause() {
			t.Skip("Database doesn't support feature(s): supports_boolean_expr_in_select_clause")
		}
		b, err := BookObjects(tc.DB()).Filter(orm.KV{"isbn": "159059725"}).Annotate(map[string]orm.Expression{
			"isnull_pubdate": orm.NewExpressionWrapper(orm.Q(orm.KV{"pubdate__isnull": true}), orm.NewBooleanField("")),
			"rating_count":   orm.Count("rating"),
		}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if bv, ok := annBool(b, "isnull_pubdate"); !ok || bv {
			t.Fatalf("expected isnull_pubdate=false, got %v (ok=%v)", bv, ok)
		}
		if annInt(b, "rating_count") != int64(1) {
			t.Fatalf("got rating_count=%v", annInt(b, "rating_count"))
		}
	})

	runNonAgg("test_grouping_by_q_expression_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		if !tc.DB().Backend().Features().SupportsBooleanExprInSelectClause() {
			t.Skip("Database doesn't support feature(s): supports_boolean_expr_in_select_clause")
		}
		maps, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"under_40": orm.NewExpressionWrapper(orm.Q(orm.KV{"age__lt": 40}), orm.NewBooleanField("")),
		}).ValuesQuery("under_40").Annotate(map[string]orm.Expression{
			"count_id": orm.Count("id"),
		}).ValuesQuery("under_40", "count_id").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[bool, int64]
		for _, m := range maps {
			u40 := false
			switch x := m["under_40"].(type) {
			case bool:
				u40 = x
			case int64:
				u40 = x != 0
			}
			got = append(got, pair[bool, int64]{u40, mapInt(m, "count_id")})
		}
		ormtest.AssertValuesEqual(t, got, []pair[bool, int64]{
			{false, 3}, {true, 6},
		}, false)
	})

	runNonAgg("test_aggregate_over_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		agg, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"other_age": orm.F("age"),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{"otherage_sum": orm.Sum("other_age")})
		ormtest.AssertNoError(t, err)
		otherAgg, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"age_sum": orm.Sum("age")})
		ormtest.AssertNoError(t, err)
		if mapInt(agg, "otherage_sum") != mapInt(otherAgg, "age_sum") {
			t.Fatalf("got %v, want %v", agg["otherage_sum"], otherAgg["age_sum"])
		}
	})

	runNonAgg("test_distinct_on_with_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		if !tc.DB().Backend().Features().CanDistinctOnFields() {
			t.Skip("Database doesn't support feature(s): can_distinct_on_fields")
		}
		st, err := StoreObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"name": "test store", "original_opening": time.Now().UTC(), "friday_night_closing": types.Time{Hour: 21},
		})
		ormtest.AssertNoError(t, err)
		for _, n := range []string{"Theodore Roosevelt", "Eleanor Roosevelt", "Franklin Roosevelt", "Ned Stark", "Catelyn Stark"} {
			parts := strings.Split(n, " ")
			_, err := EmployeeObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
				"store": st, "first_name": parts[0], "last_name": parts[1], "age": 30, "salary": mustDec("2000"),
			})
			ormtest.AssertNoError(t, err)
		}
		people, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"name_lower": orm.Lower("last_name"),
		}).Distinct("name_lower").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(people) != 2 {
			t.Fatalf("len=%d, want 2", len(people))
		}
	})

	runNonAgg("test_filter_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"is_book": orm.NewValue(1)}).Filter(orm.KV{"is_book": 1}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if annInt(b, "is_book") != int64(1) {
				t.Fatalf("got %v, want 1", annInt(b, "is_book"))
			}
		}
	})

	runNonAgg("test_filter_annotation_with_f", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"other_rating": orm.F("rating")}).Filter(orm.KV{"other_rating": 3.5}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(books) != 0 {
			t.Fatalf("expected 0 books, got %d", len(books))
		}
	})

	runNonAgg("test_filter_annotation_with_double_f", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"other_rating": orm.F("rating")}).Filter(orm.KV{"other_rating": orm.F("rating")}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if annFloat(b, "other_rating") != b.Rating {
				t.Fatalf("got %v, want %v", annFloat(b, "other_rating"), b.Rating)
			}
		}
	})

	runNonAgg("test_filter_agg_with_double_f", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"sum_rating": orm.Sum("rating")}).Filter(orm.KV{"sum_rating": orm.F("sum_rating")}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if annFloat(b, "sum_rating") != b.Rating {
				t.Fatalf("got %v, want %v", annFloat(b, "sum_rating"), b.Rating)
			}
		}
	})

	runNonAgg("test_filter_wrong_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		_, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"sum_rating": orm.Sum("rating")}).Filter(orm.KV{"sum_rating": orm.F("nope")}).Fetch(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot resolve keyword 'nope' into field.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runNonAgg("test_values_wrong_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		_, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"annotation": orm.NewValue(1)}).ValuesList(tc.Ctx(), "annotation_typo")
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot resolve keyword 'annotation_typo' into field. Choices are:") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runNonAgg("test_decimal_annotation", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		salary := mustDec("0.01")
		_, err := EmployeeObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"first_name": "Max", "last_name": "Paine", "store": s.s1, "age": 23, "salary": salary,
		})
		ormtest.AssertNoError(t, err)
		e, err := EmployeeObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"new_salary": orm.F("salary").Div(10),
		}).Get(tc.Ctx())
		ormtest.AssertNoError(t, err)
		v, _ := e.State().GetAnnotation("new_salary")
		want := mustDec("0.001")
		if dec, ok := v.(types.Decimal); !ok || !dec.Equal(want) {
			if f, ok := v.(float64); !ok || fmt.Sprintf("%.3f", f) != "0.001" {
				t.Fatalf("got %v (%T), want 0.001", v, v)
			}
		}
	})

	runNonAgg("test_filter_decimal_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		rows, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"new_price": orm.F("price").Add(1),
		}).Filter(orm.KV{"new_price": mustDec("31")}).ValuesList(tc.Ctx(), "new_price")
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 {
			t.Fatalf("expected 1 row, got %v", rows)
		}
	})

	runNonAgg("test_combined_annotation_commutative", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		b1, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"adjusted_rating": orm.F("rating").Add(2)}).Get(tc.Ctx(), orm.KV{"pk": s.b1.ID})
		ormtest.AssertNoError(t, err)
		b2, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"adjusted_rating": orm.NewCombinedExpression(orm.NewValue(2), "+", orm.F("rating"))}).Get(tc.Ctx(), orm.KV{"pk": s.b1.ID})
		ormtest.AssertNoError(t, err)
		if annFloat(b1, "adjusted_rating") != annFloat(b2, "adjusted_rating") {
			t.Fatalf("%v != %v", annFloat(b1, "adjusted_rating"), annFloat(b2, "adjusted_rating"))
		}

		b3, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"adjusted_rating": orm.F("rating").Add(nil)}).Get(tc.Ctx(), orm.KV{"pk": s.b1.ID})
		ormtest.AssertNoError(t, err)
		b4, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"adjusted_rating": orm.NewCombinedExpression(orm.NewValue(nil), "+", orm.F("rating"))}).Get(tc.Ctx(), orm.KV{"pk": s.b1.ID})
		ormtest.AssertNoError(t, err)
		v3, _ := b3.State().GetAnnotation("adjusted_rating")
		v4, _ := b4.State().GetAnnotation("adjusted_rating")
		if v3 != nil || v4 != nil {
			t.Fatalf("expected nil, got %v and %v", v3, v4)
		}
	})

	runNonAgg("test_update_with_annotation", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		pre, err := BookObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"pk": s.b2.ID})
		ormtest.AssertNoError(t, err)
		_, err = BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"other_rating": orm.F("rating").Sub(1)}).Update(tc.Ctx(), orm.KV{
			"rating": orm.F("other_rating"),
		})
		ormtest.AssertNoError(t, err)
		post, err := BookObjects(tc.DB()).Get(tc.Ctx(), orm.KV{"pk": s.b2.ID})
		ormtest.AssertNoError(t, err)
		if pre.Rating-1 != post.Rating {
			t.Fatalf("got %v, want %v", post.Rating, pre.Rating-1)
		}
	})

	runNonAgg("test_annotation_with_m2m", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"author_age": orm.F("authors__age"),
		}).Filter(orm.KV{"pk": s.b1.ID}).OrderBy("author_age").Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(books) != 2 || annInt(books[0], "author_age") != int64(34) || annInt(books[1], "author_age") != int64(35) {
			t.Fatalf("unexpected books: %v", books)
		}
	})

	runNonAgg("test_annotation_reverse_m2m", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"store_name": orm.F("store__name"),
		}).Filter(orm.KV{"name": "Practical Django Projects"}).OrderBy("store_name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []string{
			"Amazon.com", "Books.com", "Mamma and Pappa's Books",
		}, func(b *Book) string {
			v, _ := b.State().GetAnnotation("store_name")
			return fmt.Sprint(v)
		})
	})

	runNonAgg("test_values_annotation", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		qs := BookObjects(tc.DB()).ValuesQuery("rating").Annotate(map[string]orm.Expression{
			"other_rating": orm.F("rating").Sub(1),
		})
		m, err := qs.Get(tc.Ctx(), orm.KV{"pk": s.b1.ID})
		ormtest.AssertNoError(t, err)
		if m["rating"].(float64)-1 != m["other_rating"].(float64) {
			t.Fatalf("got %v", m)
		}
		m, err = qs.Get(tc.Ctx(), orm.KV{"other_rating": 4})
		ormtest.AssertNoError(t, err)
		if m["other_rating"].(float64) != 4.0 {
			t.Fatalf("got %v", m)
		}
		m, err = qs.Annotate(map[string]orm.Expression{"other_isbn": orm.F("isbn")}).Get(tc.Ctx(), orm.KV{"other_rating": 4})
		ormtest.AssertNoError(t, err)
		if m["other_rating"].(float64) != 4.0 || m["other_isbn"] != "155860191" {
			t.Fatalf("got %v", m)
		}
	})

	runNonAgg("test_values_fields_annotations_order", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		qs := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"other_rating": orm.F("rating").Sub(1),
		}).ValuesQuery("other_rating", "rating").Filter(orm.KV{"pk": s.b1.ID})
		rows, err := qs.Rows(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0][0].(float64) != s.b1.Rating-1 || rows[0][1].(float64) != s.b1.Rating {
			t.Fatalf("got %v", rows)
		}
	})

	runNonAgg("test_values_with_pk_annotation", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		maps, err := PublisherObjects(tc.DB()).ValuesQuery("id", "book__rating").Annotate(map[string]orm.Expression{
			"total": orm.Sum("book__rating"),
		}).Filter(orm.KV{"pk": s.p1.ID}).Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(maps) == 0 {
			t.Fatal("expected rows")
		}
		for _, m := range maps {
			if m["book__rating"].(float64) != m["total"].(float64) {
				t.Fatalf("got %v", m)
			}
		}
	})

	runNonAgg("test_defer_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := BookObjects(tc.DB()).Defer("rating").Annotate(map[string]orm.Expression{
			"other_rating": orm.F("rating").Sub(1),
		})
		var b *Book
		ormtest.AssertNumQueries(t, tc.DB(), 2, func() {
			var err error
			b, err = qs.Get(tc.Ctx(), orm.KV{"other_rating": 4})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNoError(t, b.RefreshFromDB(tc.Ctx(), tc.DB(), orm.WithRefreshFields("rating")))
			if b.Rating != 5 {
				t.Fatalf("got rating=%v, want 5", b.Rating)
			}
			if annFloat(b, "other_rating") != 4 {
				t.Fatalf("got other_rating=%v, want 4", annFloat(b, "other_rating"))
			}
		})
		_, err := qs.Defer("other_rating").Get(tc.Ctx(), orm.KV{"other_rating": 4})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
	})

	runNonAgg("test_mti_annotations", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		ds, err := DepartmentStoreObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"name":                 "Angus & Robinson",
			"original_opening":     dt(2014, 3, 8, 0, 0, 0),
			"friday_night_closing": types.Time{Hour: 21},
			"chain":                "Westfield",
		})
		ormtest.AssertNoError(t, err)
		books, err := BookObjects(tc.DB()).Filter(orm.KV{"rating__gt": 4}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		rel, err := ds.Books(tc.DB())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			ormtest.AssertNoError(t, rel.Add(tc.Ctx(), b))
		}
		qs := DepartmentStoreObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"other_name":  orm.F("name"),
			"other_chain": orm.F("chain"),
			"is_open":     orm.NewValue(true, orm.NewBooleanField("")),
			"book_isbn":   orm.F("books__isbn"),
		}).OrderBy("book_isbn").Filter(orm.KV{"chain": "Westfield"})
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []quad[string, string, bool, string]{
			{"Angus & Robinson", "Westfield", true, "155860191"},
			{"Angus & Robinson", "Westfield", true, "159059725"},
		}, func(d *DepartmentStore) quad[string, string, bool, string] {
			n, _ := d.State().GetAnnotation("other_name")
			c, _ := d.State().GetAnnotation("other_chain")
			o, _ := annBool(d, "is_open")
			i, _ := d.State().GetAnnotation("book_isbn")
			return quad[string, string, bool, string]{fmt.Sprint(n), fmt.Sprint(c), o, fmt.Sprint(i)}
		})
	})

	runNonAgg("test_null_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		b, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"no_value": orm.NewValue(nil, orm.NewIntegerField("")),
		}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if v, ok := b.State().GetAnnotation("no_value"); !ok || v != nil {
			t.Fatalf("got %v (ok=%v), want nil", v, ok)
		}
	})

	runNonAgg("test_order_by_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"other_age": orm.F("age")}).OrderBy("other_age")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []any{
			int64(25), int64(29), int64(29), int64(34), int64(35), int64(37), int64(45), int64(46), int64(57),
		}, func(a *Author) any { return annInt(a, "other_age") })
	})

	runNonAgg("test_order_by_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		maps, err := AuthorObjects(tc.DB()).ValuesQuery("age").Annotate(map[string]orm.Expression{
			"age_count": orm.Count("age"),
		}).OrderBy("age_count", "age").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[int64, int64]
		for _, m := range maps {
			got = append(got, pair[int64, int64]{mapInt(m, "age"), mapInt(m, "age_count")})
		}
		ormtest.AssertValuesEqual(t, got, []pair[int64, int64]{
			{25, 1}, {34, 1}, {35, 1}, {37, 1}, {45, 1}, {46, 1}, {57, 1}, {29, 2},
		})
	})

	runNonAgg("test_raw_sql_with_inherited_field", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		_, err := DepartmentStoreObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"name":                 "Angus & Robinson",
			"original_opening":     dt(2014, 3, 8, 0, 0, 0),
			"friday_night_closing": types.Time{Hour: 21},
			"chain":                "Westfield",
			"area":                 123,
		})
		ormtest.AssertNoError(t, err)
		cases := []struct {
			sql  string
			want any
		}{
			{"name", "Angus & Robinson"},
			{"surface", int64(123)},
			{"case when name='Angus & Robinson' then chain else name end", "Westfield"},
		}
		for _, c := range cases {
			got, err := DepartmentStoreObjects(tc.DB()).Annotate(map[string]orm.Expression{
				"annotation": orm.NewRawSQL(c.sql, nil),
			}).ValuesListFlat(tc.Ctx(), "annotation")
			ormtest.AssertNoError(t, err)
			ormtest.AssertValuesEqual(t, got, []any{c.want})
		}
	})

	runNonAgg("test_annotate_exists", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		ex, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"c": orm.Count("id")}).Filter(orm.KV{"c__gt": 1}).Exists(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if ex {
			t.Fatal("expected exists=false")
		}
	})

	runNonAgg("test_column_field_ordering", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		_, err := EmployeeObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"id": 1, "first_name": "Max", "manager": true, "last_name": "Paine", "store": s.s1, "age": 23, "salary": mustDec("50000.00"),
		})
		ormtest.AssertNoError(t, err)
		_, err = EmployeeObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"id": 2, "first_name": "Buffy", "manager": false, "last_name": "Summers", "store": s.s1, "age": 18, "salary": mustDec("40000.00"),
		})
		ormtest.AssertNoError(t, err)

		qs := EmployeeObjects(tc.DB()).Extra(map[string]string{"random_value": "42"}).SelectRelated("store").Annotate(map[string]orm.Expression{
			"annotated_value": orm.NewValue(17),
		}).OrderBy("id")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []nonet[int64, string, bool, int64, string, int64, string, string, int64]{
			{1, "Max", true, 42, "Paine", 23, "50000.00", s.s1.Name, 17},
			{2, "Buffy", false, 42, "Summers", 18, "40000.00", s.s1.Name, 17},
		}, func(e *Employee) nonet[int64, string, bool, int64, string, int64, string, string, int64] {
			rv, _ := e.State().GetExtra("random_value")
			st, err := e.Store(tc.Ctx(), tc.DB())
			ormtest.AssertNoError(t, err)
			return nonet[int64, string, bool, int64, string, int64, string, string, int64]{
				e.ID, e.FirstName, e.Manager, rv.(int64), e.LastName, e.Age, e.Salary.StringFixed(2), st.Name, annInt(e, "annotated_value").(int64),
			}
		})
	})

	runNonAgg("test_column_field_ordering_with_deferred", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		_, err := EmployeeObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"id": 1, "first_name": "Max", "manager": true, "last_name": "Paine", "store": s.s1, "age": 23, "salary": mustDec("50000.00"),
		})
		ormtest.AssertNoError(t, err)
		_, err = EmployeeObjects(tc.DB()).Create(tc.Ctx(), orm.KV{
			"id": 2, "first_name": "Buffy", "manager": false, "last_name": "Summers", "store": s.s1, "age": 18, "salary": mustDec("40000.00"),
		})
		ormtest.AssertNoError(t, err)

		qs := EmployeeObjects(tc.DB()).Extra(map[string]string{"random_value": "42"}).SelectRelated("store").Annotate(map[string]orm.Expression{
			"annotated_value": orm.NewValue(17),
		}).Defer("age").OrderBy("id")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []nonet[int64, string, bool, int64, string, int64, string, string, int64]{
			{1, "Max", true, 42, "Paine", 23, "50000.00", s.s1.Name, 17},
			{2, "Buffy", false, 42, "Summers", 18, "40000.00", s.s1.Name, 17},
		}, func(e *Employee) nonet[int64, string, bool, int64, string, int64, string, string, int64] {
			rv, _ := e.State().GetExtra("random_value")
			ormtest.AssertNoError(t, e.RefreshFromDB(tc.Ctx(), tc.DB(), orm.WithRefreshFields("age")))
			st, err := e.Store(tc.Ctx(), tc.DB())
			ormtest.AssertNoError(t, err)
			return nonet[int64, string, bool, int64, string, int64, string, string, int64]{
				e.ID, e.FirstName, e.Manager, rv.(int64), e.LastName, e.Age, e.Salary.StringFixed(2), st.Name, annInt(e, "annotated_value").(int64),
			}
		})
	})

	runNonAgg("test_custom_functions", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		for _, c := range []orm.KV{
			{"name": "Apple", "ticker_name": "APPL", "description": "Beautiful Devices"},
			{"name": "Django Software Foundation"},
			{"name": "Google", "motto": "Do No Evil", "ticker_name": "GOOG", "description": "Internet Company"},
			{"name": "Yahoo", "description": "Internet Company"},
		} {
			_, err := CompanyObjects(tc.DB()).Create(tc.Ctx(), c)
			ormtest.AssertNoError(t, err)
		}
		qs := CompanyObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"tagline": orm.NewFunc("COALESCE", orm.F("motto"), orm.F("ticker_name"), orm.F("description"), orm.NewValue("No Tag")),
		}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[string, string]{
			{"Apple", "APPL"},
			{"Django Software Foundation", "No Tag"},
			{"Google", "Do No Evil"},
			{"Yahoo", "Internet Company"},
		}, func(c *Company) pair[string, string] {
			v, _ := c.State().GetAnnotation("tagline")
			return pair[string, string]{c.Name, fmt.Sprint(v)}
		})
	})

	runNonAgg("test_custom_functions_can_ref_other_functions", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		for _, c := range []orm.KV{
			{"name": "Apple", "ticker_name": "APPL", "description": "Beautiful Devices"},
			{"name": "Django Software Foundation"},
			{"name": "Google", "motto": "Do No Evil", "ticker_name": "GOOG", "description": "Internet Company"},
			{"name": "Yahoo", "description": "Internet Company"},
		} {
			_, err := CompanyObjects(tc.DB()).Create(tc.Ctx(), c)
			ormtest.AssertNoError(t, err)
		}
		qs := CompanyObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"tagline": orm.NewFunc("COALESCE", orm.F("motto"), orm.F("ticker_name"), orm.F("description"), orm.NewValue("No Tag")),
		}).Annotate(map[string]orm.Expression{
			"tagline_lower": orm.NewFunc("LOWER", orm.F("tagline")),
		}).OrderBy("name")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []pair[string, string]{
			{"Apple", "appl"},
			{"Django Software Foundation", "no tag"},
			{"Google", "do no evil"},
			{"Yahoo", "internet company"},
		}, func(c *Company) pair[string, string] {
			v, _ := c.State().GetAnnotation("tagline_lower")
			return pair[string, string]{c.Name, fmt.Sprint(v)}
		})
	})

	runNonAgg("test_boolean_value_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"is_book": orm.NewValue(true, orm.NewBooleanField("")),
			"is_pony": orm.NewValue(false, orm.NewBooleanField("")),
			"is_none": orm.NewValue(nil, orm.NewBooleanField("", orm.WithNull())),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(books) == 0 {
			t.Fatal("expected books")
		}
		for _, b := range books {
			if v, ok := annBool(b, "is_book"); !ok || !v {
				t.Fatalf("expected is_book=true")
			}
			if v, ok := annBool(b, "is_pony"); !ok || v {
				t.Fatalf("expected is_pony=false")
			}
			if v, ok := b.State().GetAnnotation("is_none"); !ok || v != nil {
				t.Fatalf("expected is_none=nil, got %v", v)
			}
		}
	})

	runNonAgg("test_annotation_in_f_grouped_by_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		maps, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"multiplier": orm.NewValue(3),
		}).ValuesQuery("name").Annotate(map[string]orm.Expression{
			"multiplied_value_sum": orm.Sum(orm.F("multiplier").Mul(orm.F("num_awards"))),
		}).OrderBy().Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var got []pair[string, int64]
		for _, m := range maps {
			got = append(got, pair[string, int64]{m["name"].(string), mapInt(m, "multiplied_value_sum")})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, int64]{
			{"Apress", 9},
			{"Jonno's House of Books", 0},
			{"Morgan Kaufmann", 27},
			{"Prentice Hall", 21},
			{"Sams", 3},
		}, false)
	})

	runNonAgg("test_arguments_must_be_expressions", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"is_book": nil})
		_, err := qs.Fetch(tc.Ctx())
		if err == nil {
			t.Fatal("expected error for nil annotation expression")
		}
	})

	runNonAgg("test_complex_annotations_must_have_an_alias", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"": orm.NewValue("title")})
		_, err := qs.Fetch(tc.Ctx())
		if err == nil {
			t.Fatal("expected error for empty annotation alias")
		}
	})

	runNonAgg("test_chaining_annotation_filter_with_m2m", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		maps, err := AuthorObjects(tc.DB()).Filter(orm.KV{
			"name": "Adrian Holovaty", "friends__age": 35,
		}).Annotate(map[string]orm.Expression{
			"jacob_name": orm.F("friends__name"),
		}).Filter(orm.KV{"friends__age": 29}).Annotate(map[string]orm.Expression{
			"james_name": orm.F("friends__name"),
		}).Values(tc.Ctx(), "jacob_name", "james_name")
		ormtest.AssertNoError(t, err)
		if len(maps) != 1 || maps[0]["jacob_name"] != "Jacob Kaplan-Moss" || maps[0]["james_name"] != "James Bennett" {
			t.Fatalf("unexpected maps: %v", maps)
		}
	})

	runNonAgg("test_annotation_filter_with_subquery", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		longBooks := BookObjects(tc.DB()).Filter(orm.KV{
			"publisher": orm.OuterRef("pk"),
			"pages__gt": 400,
		}).ValuesQuery("publisher").Annotate(map[string]orm.Expression{
			"count": orm.Count("pk"),
		}).ValuesQuery("count")
		maps, err := PublisherObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"total_books": orm.Count("book"),
		}).Filter(orm.KV{
			"total_books": orm.NewSubquery(longBooks.RawQuery(), orm.NewIntegerField("")),
		}).Values(tc.Ctx(), "name")
		ormtest.AssertNoError(t, err)
		var got []string
		for _, m := range maps {
			got = append(got, m["name"].(string))
		}
		ormtest.AssertValuesEqual(t, got, []string{"Sams", "Morgan Kaufmann"}, false)
	})

	runNonAgg("test_annotation_and_alias_filter_in_subquery", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		awarded := PublisherObjects(tc.DB()).Filter(orm.KV{"num_awards__gt": 4}).Annotate(map[string]orm.Expression{
			"publisher_annotate": orm.NewValue(1),
		}).Alias(map[string]orm.Expression{
			"publisher_alias": orm.NewValue(1),
		})
		qs := PublisherObjects(tc.DB()).Filter(orm.KV{"pk__in": awarded})
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s.p3, s.p4}, false)
	})

	runNonAgg("test_annotation_and_alias_filter_related_in_subquery", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		longBooks := BookObjects(tc.DB()).Filter(orm.KV{"pages__gt": 400}).Annotate(map[string]orm.Expression{
			"book_annotate": orm.NewValue(1),
		}).Alias(map[string]orm.Expression{
			"book_alias": orm.NewValue(1),
		})
		maps, err := PublisherObjects(tc.DB()).Filter(orm.KV{"book__in": longBooks}).Values(tc.Ctx(), "name")
		ormtest.AssertNoError(t, err)
		var got []string
		for _, m := range maps {
			got = append(got, m["name"].(string))
		}
		ormtest.AssertValuesEqual(t, got, []string{"Apress", "Sams", "Prentice Hall", "Morgan Kaufmann"}, false)
	})

	runNonAgg("test_annotation_exists_none_query", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		a, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"exists": orm.NewExists(CompanyObjects(tc.DB()).None().RawQuery()),
		}).Get(tc.Ctx(), orm.KV{"pk": s.a1.ID})
		ormtest.AssertNoError(t, err)
		if bv, ok := annBool(a, "exists"); !ok || bv {
			t.Fatalf("expected exists=false, got %v", bv)
		}
	})

	runNonAgg("test_annotation_exists_aggregate_values_chaining", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		got, err := BookObjects(tc.DB()).ValuesQuery("publisher").Annotate(map[string]orm.Expression{
			"has_authors": orm.NewExists(BookAuthorsObjects(tc.DB()).Filter(orm.KV{"book": orm.OuterRef("pk")}).RawQuery()),
			"max_pubdate": orm.Max("pubdate"),
		}).ValuesQuery("max_pubdate").OrderBy("max_pubdate").Flat(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{
			d(1991, 10, 15), d(2008, 3, 3), d(2008, 6, 23), d(2008, 11, 3),
		}, false)
	})

	runNonAgg("test_annotation_subquery_and_aggregate_values_chaining", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		sub := BookObjects(tc.DB()).Filter(orm.KV{"pubdate__year": orm.OuterRef("pub_year")}).OrderBy("-rating").ValuesQuery("rating").Slice(0, 1)
		maps, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"pub_year": orm.ExtractYear("pubdate"),
		}).ValuesQuery("pub_year").Annotate(map[string]orm.Expression{
			"top_rating":  orm.NewSubquery(sub.RawQuery()),
			"total_pages": orm.Sum("pages"),
		}).ValuesQuery("pub_year", "total_pages", "top_rating").Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		type rowT struct {
			yr    int64
			pages int64
			top   float64
		}
		var got []rowT
		for _, m := range maps {
			got = append(got, rowT{mapInt(m, "pub_year"), mapInt(m, "total_pages"), m["top_rating"].(float64)})
		}
		ormtest.AssertValuesEqual(t, got, []rowT{
			{1991, 946, 5.0}, {1995, 1132, 4.0}, {2007, 447, 4.5}, {2008, 1178, 4.0},
		}, false)
	})

	runNonAgg("test_annotation_subquery_outerref_transform", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		sub := BookObjects(tc.DB()).Filter(orm.KV{"pubdate__year": orm.OuterRef("pubdate__year")}).OrderBy("-rating").ValuesQuery("rating").Slice(0, 1)
		maps, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"top_rating_year": orm.NewSubquery(sub.RawQuery()),
		}).Values(tc.Ctx(), "pubdate__year", "top_rating_year")
		ormtest.AssertNoError(t, err)
		var got []pair[int64, float64]
		for _, m := range maps {
			got = append(got, pair[int64, float64]{mapInt(m, "pubdate__year"), m["top_rating_year"].(float64)})
		}
		ormtest.AssertValuesEqual(t, got, []pair[int64, float64]{
			{1991, 5.0}, {1995, 4.0}, {2007, 4.5}, {2008, 4.0}, {2008, 4.0}, {2008, 4.0},
		}, false)
	})

	runNonAgg("test_annotation_aggregate_with_m2o", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		maps, err := AuthorObjects(tc.DB()).Filter(orm.KV{"age__lt": 30}).Annotate(map[string]orm.Expression{
			"max_pages": orm.NewCase([]*orm.When{
				orm.NewWhen(orm.KV{"book_contact_set__isnull": true}, orm.NewValue(0)),
			}, orm.Max(orm.F("book__pages")), nil),
		}).Values(tc.Ctx(), "name", "max_pages")
		ormtest.AssertNoError(t, err)
		var got []pair[string, int64]
		for _, m := range maps {
			got = append(got, pair[string, int64]{m["name"].(string), mapInt(m, "max_pages")})
		}
		ormtest.AssertValuesEqual(t, got, []pair[string, int64]{
			{"James Bennett", 300},
			{"Paul Bissex", 0},
			{"Wesley J. Chun", 0},
		}, false)
	})

	runNonAgg("test_alias_sql_injection", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		crafted := []string{`injected_name" from "annotations_book"; --`}
		for c := 0; c < 32; c++ {
			crafted = append(crafted, fmt.Sprintf("name%c", c))
		}
		for c := 0x7F; c < 0xA0; c++ {
			crafted = append(crafted, fmt.Sprintf("name%c", rune(c)))
		}
		for _, al := range crafted {
			_, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{al: orm.NewValue(1)}).Fetch(tc.Ctx())
			if err == nil {
				t.Fatalf("expected error for crafted alias %q", al)
			}
		}
	})

	runNonAgg("test_alias_filtered_relation_sql_injection", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		crafted := []string{`injected_name" from "annotations_book"; --`}
		for c := 0; c < 32; c++ {
			crafted = append(crafted, fmt.Sprintf("name%c", c))
		}
		for _, al := range crafted {
			_, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{al: orm.NewFilteredRelation("authors")}).Fetch(tc.Ctx())
			if err == nil {
				t.Fatalf("expected error for crafted alias %q", al)
			}
		}
	})

	runNonAgg("test_alias_forbidden_chars", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		tests := []string{
			`al"ias`, "a'lias", "ali`as", "alia s", "alias\t", "ali\nas",
			"alias--", "ali/*as", "alias*/", "alias;", "alias[", "alias]", "ali#as", "ali\x00as",
		}
		for _, al := range tests {
			if _, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{al: orm.NewValue(1)}).Fetch(tc.Ctx()); err == nil {
				t.Fatalf("expected error for %q", al)
			}
			if _, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{al: orm.NewFilteredRelation("authors")}).Fetch(tc.Ctx()); err == nil {
				t.Fatalf("expected error for FilteredRelation %q", al)
			}
		}
	})

	runNonAgg("test_set_returning_functions", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL tests")
		}
	})

	// AliasTests
	runAlias := func(name string, fn func(t *testing.T, tc *ormtest.TestCase, s annotationSeed)) {
		suite.RunTestCase("AliasTests/"+name, func(t *testing.T, tc *ormtest.TestCase) {
			s := seedAliasData(t, tc.Ctx(), tc.DB())
			fn(t, tc, s)
		})
	}

	runAlias("test_basic_alias", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		b, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{"is_book": orm.NewValue(1)}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if _, ok := b.State().GetAnnotation("is_book"); ok {
			t.Fatal("expected is_book alias not to be selected")
		}
	})

	runAlias("test_basic_alias_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{
			"is_book_alias": orm.NewValue(1),
		}).Annotate(map[string]orm.Expression{"is_book": orm.F("is_book_alias")}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if _, ok := b.State().GetAnnotation("is_book_alias"); ok {
				t.Fatal("expected is_book_alias not selected")
			}
			if annInt(b, "is_book") != int64(1) {
				t.Fatalf("got %v, want 1", annInt(b, "is_book"))
			}
		}
	})

	runAlias("test_basic_alias_f_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{
			"another_rating_alias": orm.F("rating"),
		}).Annotate(map[string]orm.Expression{"another_rating": orm.F("another_rating_alias")}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if _, ok := b.State().GetAnnotation("another_rating_alias"); ok {
				t.Fatal("expected another_rating_alias not selected")
			}
			if annFloat(b, "another_rating") != b.Rating {
				t.Fatalf("got %v, want %v", annFloat(b, "another_rating"), b.Rating)
			}
		}
	})

	runAlias("test_basic_alias_f_transform_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{
			"pubdate_alias": orm.F("pubdate"),
		}).Annotate(map[string]orm.Expression{"pubdate_year": orm.F("pubdate_alias__year")}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if _, ok := b.State().GetAnnotation("pubdate_alias"); ok {
				t.Fatal("expected pubdate_alias not selected")
			}
			if annInt(b, "pubdate_year") != int64(b.Pubdate.Year) {
				t.Fatalf("got %v, want %d", annInt(b, "pubdate_year"), b.Pubdate.Year)
			}
		}
	})

	runAlias("test_alias_after_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		b, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"is_book": orm.NewValue(1),
		}).Alias(map[string]orm.Expression{"is_book_alias": orm.F("is_book")}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if _, ok := b.State().GetAnnotation("is_book"); !ok {
			t.Fatal("expected is_book to be selected")
		}
		if _, ok := b.State().GetAnnotation("is_book_alias"); ok {
			t.Fatal("expected is_book_alias not to be selected")
		}
	})

	runAlias("test_overwrite_annotation_with_alias", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		b, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"is_book": orm.NewValue(1)}).Alias(map[string]orm.Expression{
			"is_book": orm.F("is_book"),
		}).First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if _, ok := b.State().GetAnnotation("is_book"); ok {
			t.Fatal("expected is_book not selected after Alias overwrite")
		}
	})

	runAlias("test_overwrite_alias_with_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{"is_book": orm.NewValue(1)}).Annotate(map[string]orm.Expression{
			"is_book": orm.F("is_book"),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if annInt(b, "is_book") != int64(1) {
				t.Fatalf("got %v, want 1", annInt(b, "is_book"))
			}
		}
	})

	runAlias("test_alias_annotation_expression", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{
			"is_book_alias": orm.NewValue(1),
		}).Annotate(map[string]orm.Expression{"is_book": orm.Coalesce("is_book_alias", 0)}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if _, ok := b.State().GetAnnotation("is_book_alias"); ok {
				t.Fatal("expected is_book_alias not selected")
			}
			if annInt(b, "is_book") != int64(1) {
				t.Fatalf("got %v, want 1", annInt(b, "is_book"))
			}
		}
	})

	runAlias("test_alias_default_alias_expression", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		sumExpr := orm.Sum("book__pages")
		qs := AuthorObjects(tc.DB()).Alias(map[string]orm.Expression{
			sumExpr.DefaultAlias(): sumExpr,
		}).Filter(orm.KV{"book__pages__sum__gt": 2000})
		authors, err := qs.Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(authors) != 1 || authors[0].ID != s.a4.ID {
			t.Fatalf("got %v, want [%v]", authors, s.a4)
		}
		if _, ok := authors[0].State().GetAnnotation("book__pages__sum"); ok {
			t.Fatal("expected book__pages__sum not selected")
		}
	})

	runAlias("test_joined_alias_annotation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).SelectRelated("publisher").Alias(map[string]orm.Expression{
			"num_awards_alias": orm.F("publisher__num_awards"),
		}).Annotate(map[string]orm.Expression{"num_awards": orm.F("num_awards_alias")}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if _, ok := b.State().GetAnnotation("num_awards_alias"); ok {
				t.Fatal("expected num_awards_alias not selected")
			}
			pub, err := b.Publisher(tc.Ctx(), tc.DB())
			ormtest.AssertNoError(t, err)
			if annInt(b, "num_awards") != pub.NumAwards {
				t.Fatalf("got %v, want %d", annInt(b, "num_awards"), pub.NumAwards)
			}
		}
	})

	runAlias("test_alias_annotate_with_aggregation", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		books, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{
			"is_book_alias":      orm.NewValue(1),
			"rating_count_alias": orm.Count("rating"),
		}).Annotate(map[string]orm.Expression{
			"is_book":      orm.F("is_book_alias"),
			"rating_count": orm.F("rating_count_alias"),
		}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		for _, b := range books {
			if _, ok := b.State().GetAnnotation("is_book_alias"); ok {
				t.Fatal("expected is_book_alias not selected")
			}
			if _, ok := b.State().GetAnnotation("rating_count_alias"); ok {
				t.Fatal("expected rating_count_alias not selected")
			}
			if annInt(b, "is_book") != int64(1) || annInt(b, "rating_count") != int64(1) {
				t.Fatalf("unexpected annotations")
			}
		}
	})

	runAlias("test_filter_alias_with_f", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		qs := BookObjects(tc.DB()).Alias(map[string]orm.Expression{"other_rating": orm.F("rating")}).Filter(orm.KV{"other_rating": 4.5})
		b, err := qs.First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if _, ok := b.State().GetAnnotation("other_rating"); ok {
			t.Fatal("expected other_rating not selected")
		}
		ormtest.AssertQuerySetEqual(t, tc.Ctx(), qs, []any{s.b1})
	})

	runAlias("test_filter_alias_with_double_f", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := BookObjects(tc.DB()).Alias(map[string]orm.Expression{"other_rating": orm.F("rating")}).Filter(orm.KV{"other_rating": orm.F("rating")})
		b, err := qs.First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if _, ok := b.State().GetAnnotation("other_rating"); ok {
			t.Fatal("expected other_rating not selected")
		}
		gotCnt, err := qs.Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		wantCnt, err := BookObjects(tc.DB()).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if gotCnt != wantCnt {
			t.Fatalf("got %d, want %d", gotCnt, wantCnt)
		}
	})

	runAlias("test_filter_alias_agg_with_double_f", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := BookObjects(tc.DB()).Alias(map[string]orm.Expression{"sum_rating": orm.Sum("rating")}).Filter(orm.KV{"sum_rating": orm.F("sum_rating")})
		b, err := qs.First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if _, ok := b.State().GetAnnotation("sum_rating"); ok {
			t.Fatal("expected sum_rating not selected")
		}
		gotCnt, err := qs.Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		wantCnt, err := BookObjects(tc.DB()).Count(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if gotCnt != wantCnt {
			t.Fatalf("got %d, want %d", gotCnt, wantCnt)
		}
	})

	runAlias("test_update_with_alias", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		_, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{
			"other_rating": orm.F("rating").Sub(1),
		}).Update(tc.Ctx(), orm.KV{"rating": orm.F("other_rating")})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, s.b1.RefreshFromDB(tc.Ctx(), tc.DB()))
		if s.b1.Rating != 3.5 {
			t.Fatalf("got %v, want 3.5", s.b1.Rating)
		}
	})

	runAlias("test_order_by_alias", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := AuthorObjects(tc.DB()).Alias(map[string]orm.Expression{"other_age": orm.F("age")}).OrderBy("other_age")
		a, err := qs.First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if _, ok := a.State().GetAnnotation("other_age"); ok {
			t.Fatal("expected other_age not selected")
		}
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []int64{34, 34, 35, 46, 57}, func(a *Author) int64 { return a.Age })
	})

	runAlias("test_order_by_alias_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := AuthorObjects(tc.DB()).ValuesQuery("age").Alias(map[string]orm.Expression{
			"age_count": orm.Count("age"),
		}).OrderBy("age_count", "age")
		m, err := qs.First(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if _, ok := m["age_count"]; ok {
			t.Fatal("expected age_count not in values map")
		}
		maps, err := qs.Maps(tc.Ctx())
		ormtest.AssertNoError(t, err)
		var ages []int64
		for _, row := range maps {
			ages = append(ages, mapInt(row, "age"))
		}
		ormtest.AssertValuesEqual(t, ages, []int64{35, 46, 57, 34})
	})

	runAlias("test_dates_alias", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		got, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{
			"pubdate_alias": orm.F("pubdate"),
		}).Dates(tc.Ctx(), "pubdate_alias", "month", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []types.Date{
			d(1991, 10, 1), d(1995, 1, 1), d(2007, 12, 1), d(2008, 6, 1),
		}, false)
	})

	runAlias("test_datetimes_alias", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		got, err := StoreObjects(tc.DB()).Alias(map[string]orm.Expression{
			"original_opening_alias": orm.F("original_opening"),
		}).Datetimes(tc.Ctx(), "original_opening_alias", "year", "ASC", nil)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []time.Time{
			dt(1994, 1, 1, 0, 0, 0), dt(2001, 1, 1, 0, 0, 0),
		}, false)
	})

	runAlias("test_aggregate_alias", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		_, err := AuthorObjects(tc.DB()).Alias(map[string]orm.Expression{
			"other_age": orm.F("age"),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{"otherage_sum": orm.Sum("other_age")})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot aggregate over the 'other_age' alias. Use annotate() to promote it.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runAlias("test_defer_only_alias", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := BookObjects(tc.DB()).Alias(map[string]orm.Expression{"rating_alias": orm.F("rating").Sub(1)})
		for _, op := range []*orm.QuerySet[*Book]{qs.Defer("rating_alias"), qs.Only("rating_alias")} {
			_, err := op.First(tc.Ctx())
			ormtest.AssertErrorIs(t, err, dberr.ErrFieldDoesNotExist)
		}
	})

	runAlias("test_distinct_on_alias", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		if !tc.DB().Backend().Features().CanDistinctOnFields() {
			t.Skip("Database doesn't support feature(s): can_distinct_on_fields")
		}
		_, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{
			"rating_alias": orm.F("rating").Sub(1),
		}).Distinct("rating_alias").First(tc.Ctx())
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	runAlias("test_values_alias", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		qs := BookObjects(tc.DB()).Alias(map[string]orm.Expression{"rating_alias": orm.F("rating").Sub(1)})
		_, err := qs.Values(tc.Ctx(), "rating_alias")
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot select the 'rating_alias' alias. Use annotate() to promote it.") {
			t.Fatalf("unexpected error: %v", err)
		}
		_, err = qs.ValuesList(tc.Ctx(), "rating_alias")
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot select the 'rating_alias' alias. Use annotate() to promote it.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runAlias("test_alias_after_values", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		rows, err := BookObjects(tc.DB()).ValuesListQuery("pk").Alias(map[string]orm.Expression{
			"other_pk": orm.F("pk"),
		}).Filter(orm.KV{"pk": s.b1.ID}).Rows(tc.Ctx())
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || len(rows[0]) != 1 || rows[0][0].(int64) != s.b1.ID {
			t.Fatalf("unexpected rows: %v", rows)
		}
	})

	runAlias("test_alias_sql_injection", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		crafted := []string{`injected_name" from "annotations_book"; --`}
		for c := 0; c < 32; c++ {
			crafted = append(crafted, fmt.Sprintf("name%c", c))
		}
		for _, al := range crafted {
			_, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{al: orm.NewValue(1)}).Fetch(tc.Ctx())
			if err == nil {
				t.Fatalf("expected error for crafted alias %q", al)
			}
		}
	})

	runAlias("test_alias_filtered_relation_sql_injection", func(t *testing.T, tc *ormtest.TestCase, _ annotationSeed) {
		crafted := []string{`injected_name" from "annotations_book"; --`}
		for c := 0; c < 32; c++ {
			crafted = append(crafted, fmt.Sprintf("name%c", c))
		}
		for _, al := range crafted {
			_, err := BookObjects(tc.DB()).Alias(map[string]orm.Expression{al: orm.NewFilteredRelation("authors")}).Fetch(tc.Ctx())
			if err == nil {
				t.Fatalf("expected error for crafted alias %q", al)
			}
		}
	})

	runAlias("test_alias_filtered_relation_sql_injection_dollar_sign", func(t *testing.T, tc *ormtest.TestCase, s annotationSeed) {
		qs := BookObjects(tc.DB()).Alias(map[string]orm.Expression{
			"crafted_alia$": orm.NewFilteredRelation("authors"),
		}).ValuesQuery("name", "crafted_alia$")
		if tc.DB().Backend().Vendor() == "postgresql" {
			_, err := qs.Maps(tc.Ctx())
			if err == nil {
				t.Fatal("expected error for dollar sign alias on PostgreSQL")
			}
		} else {
			m, err := qs.OrderBy("id").First(tc.Ctx())
			ormtest.AssertNoError(t, err)
			if m["name"] != s.b1.Name {
				t.Fatalf("got %v, want %q", m["name"], s.b1.Name)
			}
		}
	})
}
