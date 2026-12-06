package aggregation_regress

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type aggRegressSeed struct {
	a1, a2, a3, a4, a5, a6, a7, a8, a9 *Author
	p1, p2, p3, p4, p5                 *Publisher
	b1, b2, b3, b4                     *Book
	b5, b6                             *HardbackBook
	s1, s2, s3                         *Store
}

func mustDec(s string) types.Decimal {
	d, err := types.ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return d
}

func assertDecEq(t *testing.T, got any, wantStr string) {
	t.Helper()
	if got == nil {
		t.Fatalf("expected decimal %s, got nil", wantStr)
	}
	d, err := types.ParseDecimal(fmt.Sprint(got))
	if err != nil {
		t.Fatalf("parse decimal %v: %v", got, err)
	}
	want := mustDec(wantStr)
	if d.Cmp(want) != 0 {
		t.Fatalf("expected decimal %s, got %s", want.String(), d.String())
	}
}

func assertApprox(t *testing.T, got any, want float64, tol float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("expected approx %v, got nil", want)
	}
	var f float64
	switch v := got.(type) {
	case float64:
		f = v
	case float32:
		f = float64(v)
	case int64:
		f = float64(v)
	case int:
		f = float64(v)
	case types.Decimal:
		f, _ = v.Float64()
	default:
		d, err := types.ParseDecimal(fmt.Sprint(got))
		if err != nil {
			t.Fatalf("expected numeric ~%v, got %T (%v)", want, got, got)
		}
		f, _ = d.Float64()
	}
	if math.Abs(f-want) > tol {
		t.Fatalf("expected %v +/- %v, got %v", want, tol, f)
	}
}

func annInt(m orm.Model, key string) int64 {
	v, ok := m.State().GetAnnotation(key)
	if !ok || v == nil {
		return 0
	}
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	default:
		panic(fmt.Sprintf("unexpected int annotation %T (%v)", v, v))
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
	case float32:
		return float64(x)
	case int64:
		return float64(x)
	case types.Decimal:
		f, _ := x.Float64()
		return f
	default:
		d, _ := types.ParseDecimal(fmt.Sprint(v))
		f, _ := d.Float64()
		return f
	}
}

func annStr(m orm.Model, key string) string {
	v, ok := m.State().GetAnnotation(key)
	if !ok || v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func seedAggRegressData(t *testing.T, ctx context.Context, db *conn.DB) aggRegressSeed {
	t.Helper()
	var s aggRegressSeed
	var err error
	s.a1, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Adrian Holovaty", "age": 34})
	ormtest.AssertNoError(t, err)
	s.a2, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Jacob Kaplan-Moss", "age": 35})
	ormtest.AssertNoError(t, err)
	s.a3, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Brad Dayley", "age": 45})
	ormtest.AssertNoError(t, err)
	s.a4, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "James Bennett", "age": 29})
	ormtest.AssertNoError(t, err)
	s.a5, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Jeffrey Forcier", "age": 37})
	ormtest.AssertNoError(t, err)
	s.a6, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Paul Bissex", "age": 29})
	ormtest.AssertNoError(t, err)
	s.a7, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Wesley J. Chun", "age": 25})
	ormtest.AssertNoError(t, err)
	s.a8, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Peter Norvig", "age": 57})
	ormtest.AssertNoError(t, err)
	s.a9, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Stuart Russell", "age": 46})
	ormtest.AssertNoError(t, err)

	addFriends := func(a *Author, fs ...any) {
		rel, err := a.Friends(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rel.Add(ctx, fs...))
	}
	addFriends(s.a1, s.a2, s.a4)
	addFriends(s.a2, s.a1, s.a7)
	addFriends(s.a4, s.a1)
	addFriends(s.a5, s.a6, s.a7)
	addFriends(s.a6, s.a5, s.a7)
	addFriends(s.a7, s.a2, s.a5, s.a6)
	addFriends(s.a8, s.a9)
	addFriends(s.a9, s.a8)

	s.p1, err = PublisherObjects(db).Create(ctx, orm.KV{"name": "Apress", "num_awards": 3})
	ormtest.AssertNoError(t, err)
	s.p2, err = PublisherObjects(db).Create(ctx, orm.KV{"name": "Sams", "num_awards": 1})
	ormtest.AssertNoError(t, err)
	s.p3, err = PublisherObjects(db).Create(ctx, orm.KV{"name": "Prentice Hall", "num_awards": 7})
	ormtest.AssertNoError(t, err)
	s.p4, err = PublisherObjects(db).Create(ctx, orm.KV{"name": "Morgan Kaufmann", "num_awards": 9})
	ormtest.AssertNoError(t, err)
	s.p5, err = PublisherObjects(db).Create(ctx, orm.KV{"name": "Jonno's House of Books", "num_awards": 0})
	ormtest.AssertNoError(t, err)

	s.b1, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "159059725", "name": "The Definitive Guide to Django: Web Development Done Right",
		"pages": 447, "rating": 4.5, "price": mustDec("30.00"),
		"contact": s.a1, "publisher": s.p1, "pubdate": types.Date{Year: 2007, Month: 12, Day: 6},
	})
	ormtest.AssertNoError(t, err)
	s.b2, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "067232959", "name": "Sams Teach Yourself Django in 24 Hours",
		"pages": 528, "rating": 3.0, "price": mustDec("23.09"),
		"contact": s.a3, "publisher": s.p2, "pubdate": types.Date{Year: 2008, Month: 3, Day: 3},
	})
	ormtest.AssertNoError(t, err)
	s.b3, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "159059996", "name": "Practical Django Projects",
		"pages": 300, "rating": 4.0, "price": mustDec("29.69"),
		"contact": s.a4, "publisher": s.p1, "pubdate": types.Date{Year: 2008, Month: 6, Day: 23},
	})
	ormtest.AssertNoError(t, err)
	s.b4, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "013235613", "name": "Python Web Development with Django",
		"pages": 350, "rating": 4.0, "price": mustDec("29.69"),
		"contact": s.a5, "publisher": s.p3, "pubdate": types.Date{Year: 2008, Month: 11, Day: 3},
	})
	ormtest.AssertNoError(t, err)
	s.b5, err = HardbackBookObjects(db).Create(ctx, orm.KV{
		"isbn": "013790395", "name": "Artificial Intelligence: A Modern Approach",
		"pages": 1132, "rating": 4.0, "price": mustDec("82.80"),
		"contact": s.a8, "publisher": s.p3, "pubdate": types.Date{Year: 1995, Month: 1, Day: 15}, "weight": 4.5,
	})
	ormtest.AssertNoError(t, err)
	s.b6, err = HardbackBookObjects(db).Create(ctx, orm.KV{
		"isbn": "155860191", "name": "Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp",
		"pages": 946, "rating": 5.0, "price": mustDec("75.00"),
		"contact": s.a8, "publisher": s.p4, "pubdate": types.Date{Year: 1991, Month: 10, Day: 15}, "weight": 3.7,
	})
	ormtest.AssertNoError(t, err)

	addBookAuthors := func(b *Book, as ...any) {
		rel, err := b.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rel.Add(ctx, as...))
	}
	addBookAuthors(s.b1, s.a1, s.a2)
	addBookAuthors(s.b2, s.a3)
	addBookAuthors(s.b3, s.a4)
	addBookAuthors(s.b4, s.a5, s.a6, s.a7)
	rel5, err := s.b5.Authors(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, rel5.Add(ctx, s.a8, s.a9))
	rel6, err := s.b6.Authors(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, rel6.Add(ctx, s.a8))

	s.s1, err = StoreObjects(db).Create(ctx, orm.KV{
		"name":                 "Amazon.com",
		"original_opening":     time.Date(1994, 4, 23, 9, 17, 42, 0, time.UTC),
		"friday_night_closing": types.NewTime(23, 59, 59, 0),
	})
	ormtest.AssertNoError(t, err)
	s.s2, err = StoreObjects(db).Create(ctx, orm.KV{
		"name":                 "Books.com",
		"original_opening":     time.Date(2001, 3, 15, 11, 23, 37, 0, time.UTC),
		"friday_night_closing": types.NewTime(23, 59, 59, 0),
	})
	ormtest.AssertNoError(t, err)
	s.s3, err = StoreObjects(db).Create(ctx, orm.KV{
		"name":                 "Mamma and Pappa's Books",
		"original_opening":     time.Date(1945, 4, 25, 16, 24, 14, 0, time.UTC),
		"friday_night_closing": types.NewTime(21, 30, 0, 0),
	})
	ormtest.AssertNoError(t, err)
	b5Book, err := s.b5.BookPtr(ctx, db)
	ormtest.AssertNoError(t, err)
	b6Book, err := s.b6.BookPtr(ctx, db)
	ormtest.AssertNoError(t, err)
	addStoreBooks := func(st *Store, bs ...any) {
		rel, err := st.Books(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rel.Add(ctx, bs...))
	}
	addStoreBooks(s.s1, s.b1, s.b2, s.b3, s.b4, b5Book, b6Book)
	addStoreBooks(s.s2, s.b1, s.b3, b5Book, b6Book)
	addStoreBooks(s.s3, s.b3, s.b4, b6Book)
	return s
}

func TestAggregationRegress(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})

	suite.RunTestCase("AggregationTests/test_annotation_with_value", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		qs := BookObjects(db).Filter(orm.KV{"name": "Practical Django Projects"}).
			Annotate(map[string]orm.Expression{"discount_price": orm.F("price").Mul(2)}).
			ValuesQuery("discount_price").
			Annotate(map[string]orm.Expression{"sum_discount": orm.Sum("discount_price")})
		var rows []map[string]any
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			var err error
			rows, err = qs.Maps(ctx)
			return err
		})
		if len(rows) != 1 {
			t.Fatalf("expected 1 row, got %+v", rows)
		}
		assertDecEq(t, rows[0]["discount_price"], "59.38")
		assertDecEq(t, rows[0]["sum_discount"], "59.38")
	})

	suite.RunTestCase("AggregationTests/test_aggregates_in_where_clause", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		qs := BookObjects(db).ValuesQuery("contact").Annotate(map[string]orm.Expression{"id__max": orm.Max("id")}).OrderBy("contact")
		subQ := qs.ValuesListQuery("id__max")
		books := BookObjects(db).OrderBy("id")
		qs1, err := books.Filter(orm.KV{"id__in": subQ}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		flat, err := subQ.Flat(ctx)
		ormtest.AssertNoError(t, err)
		qs2, err := books.Filter(orm.KV{"id__in": flat}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, qs1, qs2)
	})

	suite.RunTestCase("AggregationTests/test_aggregates_in_where_clause_pre_eval", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		qs := BookObjects(db).ValuesQuery("contact").Annotate(map[string]orm.Expression{"id__max": orm.Max("id")}).OrderBy("contact")
		subQ := qs.ValuesListQuery("id__max")
		flat, err := subQ.Flat(ctx)
		ormtest.AssertNoError(t, err)
		books := BookObjects(db).OrderBy("id")
		qs1, err := books.Filter(orm.KV{"id__in": subQ}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		qs2, err := books.Filter(orm.KV{"id__in": flat}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, qs1, qs2)
	})

	suite.RunTestCase("AggregationTests/test_annotate_with_extra", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsSubqueriesInGroupBy() {
			t.Skip("backend does not support subqueries in GROUP BY")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		shortestBookSQL := `SELECT name FROM aggregation_regress_book b WHERE b.publisher_id = aggregation_regress_publisher.id ORDER BY b.pages LIMIT 1`
		qs := PublisherObjects(db).Extra(map[string]string{
			"name_of_shortest_book": shortestBookSQL,
		}).Annotate(map[string]orm.Expression{"total_books": orm.Count("book")})
		_, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("AggregationTests/test_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)

		res, err := AuthorObjects(db).OrderBy("name").Aggregate(ctx, map[string]orm.Expression{"age__avg": orm.Avg("age")})
		ormtest.AssertNoError(t, err)
		assertApprox(t, res["age__avg"], 37.444, 0.1)

		res, err = BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"pages__sum": orm.Sum("pages")})
		ormtest.AssertNoError(t, err)
		if res["pages__sum"] != int64(3703) {
			t.Fatalf("expected 3703, got %v", res["pages__sum"])
		}

		res, err = BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"pages__sum": orm.Sum("pages"), "pages__avg": orm.Avg("pages")})
		ormtest.AssertNoError(t, err)
		if res["pages__sum"] != int64(3703) {
			t.Fatalf("expected 3703, got %v", res["pages__sum"])
		}
		assertApprox(t, res["pages__avg"], 617.166, 0.01)

		res, err = BookObjects(db).ValuesQuery().Aggregate(ctx, map[string]orm.Expression{"pages__sum": orm.Sum("pages"), "pages__avg": orm.Avg("pages")})
		ormtest.AssertNoError(t, err)
		if res["pages__sum"] != int64(3703) {
			t.Fatalf("expected 3703, got %v", res["pages__sum"])
		}
		assertApprox(t, res["pages__avg"], 617.166, 0.01)

		res, err = BookObjects(db).Extra(map[string]string{"price_per_page": "price / pages"}).Aggregate(ctx, map[string]orm.Expression{"pages__sum": orm.Sum("pages")})
		ormtest.AssertNoError(t, err)
		if res["pages__sum"] != int64(3703) {
			t.Fatalf("expected 3703, got %v", res["pages__sum"])
		}
	})

	suite.RunTestCase("AggregationTests/test_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedAggRegressData(t, ctx, db)

		obj, err := BookObjects(db).Annotate(map[string]orm.Expression{"mean_auth_age": orm.Avg("authors__age")}).
			Extra(map[string]string{"manufacture_cost": "price * .5"}).Get(ctx, orm.KV{"pk": s.b2.ID})
		ormtest.AssertNoError(t, err)
		if obj.ContactID != s.a3.ID || obj.Isbn != "067232959" || annFloat(obj, "mean_auth_age") != 45.0 || obj.Pages != 528 {
			t.Fatalf("unexpected obj: %+v", obj)
		}
		assertApprox(t, obj.State().Extra["manufacture_cost"], 11.545, 0.001)

		obj2, err := BookObjects(db).Extra(map[string]string{"manufacture_cost": "price * .5"}).
			Annotate(map[string]orm.Expression{"mean_auth_age": orm.Avg("authors__age")}).Get(ctx, orm.KV{"pk": s.b2.ID})
		ormtest.AssertNoError(t, err)
		if annFloat(obj2, "mean_auth_age") != 45.0 {
			t.Fatalf("expected 45.0, got %v", annFloat(obj2, "mean_auth_age"))
		}
		assertApprox(t, obj2.State().Extra["manufacture_cost"], 11.545, 0.001)

		vrows, err := BookObjects(db).Annotate(map[string]orm.Expression{"mean_auth_age": orm.Avg("authors__age")}).
			Extra(map[string]string{"manufacture_cost": "price * .5"}).ValuesQuery().Filter(orm.KV{"pk": s.b2.ID}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(vrows) != 1 || vrows[0]["mean_auth_age"] != 45.0 || vrows[0]["name"] != "Sams Teach Yourself Django in 24 Hours" {
			t.Fatalf("unexpected vrows: %+v", vrows)
		}
		assertApprox(t, vrows[0]["manufacture_cost"], 11.545, 0.001)

		vrows2, err := BookObjects(db).ValuesQuery().Annotate(map[string]orm.Expression{"mean_auth_age": orm.Avg("authors__age")}).
			Extra(map[string]string{"manufacture_cost": "price * .5"}).Filter(orm.KV{"pk": s.b2.ID}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(vrows2) != 1 || vrows2[0]["mean_auth_age"] != 45.0 {
			t.Fatalf("unexpected vrows2: %+v", vrows2)
		}
		assertApprox(t, vrows2[0]["manufacture_cost"], 11.545, 0.001)

		vrows3, err := BookObjects(db).Annotate(map[string]orm.Expression{"mean_auth_age": orm.Avg("authors__age")}).
			Extra(map[string]string{"price_per_page": "price / pages"}).ValuesQuery("name").Filter(orm.KV{"pk": s.b1.ID}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vrows3, []map[string]any{{"name": "The Definitive Guide to Django: Web Development Done Right"}})

		vrows4, err := BookObjects(db).Annotate(map[string]orm.Expression{"mean_auth_age": orm.Avg("authors__age")}).
			Extra(map[string]string{"price_per_page": "price / pages"}).ValuesQuery("name", "mean_auth_age").Filter(orm.KV{"pk": s.b1.ID}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vrows4, []map[string]any{{"name": "The Definitive Guide to Django: Web Development Done Right", "mean_auth_age": 34.5}})

		vrows5, err := BookObjects(db).Annotate(map[string]orm.Expression{"n_authors": orm.Count("authors")}).
			ValuesQuery("name").Filter(orm.KV{"n_authors__gt": 2}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vrows5, []map[string]any{{"name": "Python Web Development with Django"}})

		vrows6, err := BookObjects(db).ValuesQuery("name").Annotate(map[string]orm.Expression{"mean_auth_age": orm.Avg("authors__age")}).
			Extra(map[string]string{"price_per_page": "price / pages"}).Filter(orm.KV{"pk": s.b1.ID}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, vrows6, []map[string]any{{"name": "The Definitive Guide to Django: Web Development Done Right", "mean_auth_age": 34.5}})

		allA, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"friends__age__avg": orm.Avg("friends__age")}).Values(ctx)
		ormtest.AssertNoError(t, err)
		if len(allA) != 9 {
			t.Fatalf("expected 9, got %d", len(allA))
		}

		qsAccum, err := BookObjects(db).ValuesQuery("price").
			Annotate(map[string]orm.Expression{"oldest": orm.Max("authors__age")}).
			OrderBy("oldest", "price").
			Annotate(map[string]orm.Expression{"publisher__num_awards__max": orm.Max("publisher__num_awards")}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(qsAccum) != 5 {
			t.Fatalf("expected 5 rows, got %+v", qsAccum)
		}
		assertDecEq(t, qsAccum[0]["price"], "30")
		if qsAccum[0]["oldest"] != int64(35) || qsAccum[0]["publisher__num_awards__max"] != int64(3) {
			t.Fatalf("unexpected row 0: %+v", qsAccum[0])
		}
		assertDecEq(t, qsAccum[4]["price"], "82.8")
		if qsAccum[4]["oldest"] != int64(57) || qsAccum[4]["publisher__num_awards__max"] != int64(7) {
			t.Fatalf("unexpected row 4: %+v", qsAccum[4])
		}
	})

	suite.RunTestCase("AggregationTests/test_aggregate_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)

		vals, err := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors__id")}).
			Aggregate(ctx, map[string]orm.Expression{
				"pages__max":       orm.Max("pages"),
				"price__max":       orm.Max("price"),
				"num_authors__sum": orm.Sum("num_authors"),
				"num_authors__avg": orm.Avg("num_authors"),
			})
		ormtest.AssertNoError(t, err)
		if vals["num_authors__sum"] != int64(10) || vals["pages__max"] != int64(1132) {
			t.Fatalf("unexpected vals: %+v", vals)
		}
		assertApprox(t, vals["num_authors__avg"], 1.666, 0.01)
		assertDecEq(t, vals["price__max"], "82.80")

		vals2, err := BookObjects(db).Annotate(map[string]orm.Expression{"c": orm.Count("authors")}).
			ValuesQuery("c").Aggregate(ctx, map[string]orm.Expression{"c__max": orm.Max("c")})
		ormtest.AssertNoError(t, err)
		if vals2["c__max"] != int64(3) {
			t.Fatalf("expected c__max=3, got %v", vals2["c__max"])
		}
	})

	suite.RunTestCase("AggregationTests/test_conditional_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		vals, err := BookObjects(db).Annotate(map[string]orm.Expression{"c": orm.Count("authors")}).
			ValuesQuery("pk").Aggregate(ctx, map[string]orm.Expression{
			"test": orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.Q(orm.KV{"c__gt": 1}), orm.NewValue(1))}, nil, nil)),
		})
		ormtest.AssertNoError(t, err)
		if vals["test"] != int64(3) {
			t.Fatalf("expected 3, got %v", vals["test"])
		}
	})

	suite.RunTestCase("AggregationTests/test_sliced_conditional_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		vals, err := AuthorObjects(db).OrderBy("pk").Slice(0, 5).Aggregate(ctx, map[string]orm.Expression{
			"test": orm.Sum(orm.NewCase([]*orm.When{orm.NewWhen(orm.Q(orm.KV{"age__lte": 35}), orm.NewValue(1))}, nil, nil)),
		})
		ormtest.AssertNoError(t, err)
		if vals["test"] != int64(3) {
			t.Fatalf("expected 3, got %v", vals["test"])
		}
	})

	suite.RunTestCase("AggregationTests/test_annotated_conditional_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		annotated := BookObjects(db).Annotate(map[string]orm.Expression{
			"discount_price": orm.F("price").Mul(mustDec("0.75")),
		})
		vals, err := annotated.Aggregate(ctx, map[string]orm.Expression{
			"test": orm.Avg(orm.NewCase([]*orm.When{orm.NewWhen(orm.Q(orm.KV{"pages__lt": 400}), orm.F("discount_price"))}, nil, orm.NewDecimalField("", 10, 4))),
		})
		ormtest.AssertNoError(t, err)
		assertApprox(t, vals["test"], 22.27, 0.01)
	})

	suite.RunTestCase("AggregationTests/test_distinct_conditional_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		vals, err := BookObjects(db).Distinct().Aggregate(ctx, map[string]orm.Expression{
			"test": orm.Avg(orm.NewCase([]*orm.When{orm.NewWhen(orm.Q(orm.KV{"price": mustDec("29.69")}), orm.F("pages"))}, nil, orm.NewIntegerField(""))),
		})
		ormtest.AssertNoError(t, err)
		assertApprox(t, vals["test"], 325.0, 0.001)
	})

	suite.RunTestCase("AggregationTests/test_conditional_aggregate_on_complex_condition", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		vals, err := BookObjects(db).Distinct().Aggregate(ctx, map[string]orm.Expression{
			"test": orm.Avg(orm.NewCase([]*orm.When{orm.NewWhen(orm.Q(orm.KV{"price__gte": mustDec("29")}).And(orm.Q(orm.KV{"price__lt": mustDec("30")})), orm.F("pages"))}, nil, orm.NewIntegerField(""))),
		})
		ormtest.AssertNoError(t, err)
		assertApprox(t, vals["test"], 325.0, 0.001)
	})

	suite.RunTestCase("AggregationTests/test_q_annotation_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		cnt, err := BookObjects(db).Annotate(map[string]orm.Expression{
			"has_pk": orm.NewExpressionWrapper(orm.Q(orm.KV{"pk__isnull": false}), orm.NewBooleanField("")),
		}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 6 {
			t.Fatalf("expected 6, got %d", cnt)
		}
	})

	suite.RunTestCase("AggregationTests/test_decimal_aggregate_annotation_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		r1, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"sum": orm.Sum("book_contact_set__price")}).
			Filter(orm.KV{"sum__gt": mustDec("40")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r1) != 1 {
			t.Fatalf("expected 1, got %d", len(r1))
		}
		r2, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"sum": orm.Sum("book_contact_set__price")}).
			Filter(orm.KV{"sum__lte": mustDec("40")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r2) != 4 {
			t.Fatalf("expected 4, got %d", len(r2))
		}
	})

	suite.RunTestCase("AggregationTests/test_field_error", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"num_authors": orm.Count("foo")})
		if err == nil || !strings.Contains(err.Error(), "Cannot resolve keyword 'foo' into field.") {
			t.Fatalf("expected field error, got %v", err)
		}
		err = BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("foo")}).Err()
		if err == nil || !strings.Contains(err.Error(), "Cannot resolve keyword 'foo' into field.") {
			t.Fatalf("expected field error, got %v", err)
		}
		_, err = BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors__id")}).
			Aggregate(ctx, map[string]orm.Expression{"foo__max": orm.Max("foo")})
		if err == nil || !strings.Contains(err.Error(), "Cannot resolve keyword 'foo' into field.") || !strings.Contains(err.Error(), "num_authors") {
			t.Fatalf("expected field error with num_authors choice, got %v", err)
		}
	})

	suite.RunTestCase("AggregationTests/test_more", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedAggRegressData(t, ctx, db)

		cnt, err := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 6 {
			t.Fatalf("expected 6, got %d", cnt)
		}
		v1, err := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).
			Aggregate(ctx, map[string]orm.Expression{"num_authors__max": orm.Max("num_authors")})
		ormtest.AssertNoError(t, err)
		if v1["num_authors__max"] != int64(3) {
			t.Fatalf("expected 3, got %v", v1["num_authors__max"])
		}
		v2, err := PublisherObjects(db).Annotate(map[string]orm.Expression{"avg_price": orm.Avg("book__price")}).
			Aggregate(ctx, map[string]orm.Expression{"avg_price__max": orm.Max("avg_price")})
		ormtest.AssertNoError(t, err)
		assertApprox(t, v2["avg_price__max"], 75.0, 0.001)

		v3, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"number": orm.Max("pages"), "select": orm.Max("pages")})
		ormtest.AssertNoError(t, err)
		if v3["number"] != int64(1132) || v3["select"] != int64(1132) {
			t.Fatalf("unexpected v3: %+v", v3)
		}

		v4, err := BookObjects(db).SelectRelated("publisher").Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).
			ValuesQuery().Filter(orm.KV{"isbn": "013790395"}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(v4) != 1 || v4[0]["num_authors"] != int64(2) || v4[0]["pages"] != int64(1132) || v4[0]["publisher_id"] != s.p3.ID {
			t.Fatalf("unexpected v4: %+v", v4)
		}

		allB, err := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(allB) != 6 {
			t.Fatalf("expected 6, got %d", len(allB))
		}
		f1, err := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).Filter(orm.KV{"num_authors__gt": 2}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(f1) != 1 {
			t.Fatalf("expected 1, got %d", len(f1))
		}
		e1, err := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).Exclude(orm.KV{"num_authors__gt": 2}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(e1) != 5 {
			t.Fatalf("expected 5, got %d", len(e1))
		}
		fe1, err := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).
			Filter(orm.KV{"num_authors__lt": 3}).Exclude(orm.KV{"num_authors__lt": 2}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(fe1) != 2 {
			t.Fatalf("expected 2, got %d", len(fe1))
		}
		ef1, err := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).
			Exclude(orm.KV{"num_authors__lt": 2}).Filter(orm.KV{"num_authors__lt": 3}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(ef1) != 2 {
			t.Fatalf("expected 2, got %d", len(ef1))
		}
	})

	suite.RunTestCase("AggregationTests/test_aggregate_fexpr", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)

		r1, err := PublisherObjects(db).Annotate(map[string]orm.Expression{"num_books": orm.Count("book")}).
			Filter(orm.KV{"num_books__lt": orm.F("num_awards").Div(2)}).OrderBy("name").
			Values(ctx, "name", "num_books", "num_awards")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, r1, []map[string]any{
			{"num_books": int64(1), "name": "Morgan Kaufmann", "num_awards": int64(9)},
			{"num_books": int64(2), "name": "Prentice Hall", "num_awards": int64(7)},
		})

		r2, err := PublisherObjects(db).Annotate(map[string]orm.Expression{"num_books": orm.Count("book")}).
			Exclude(orm.KV{"num_books__lt": orm.F("num_awards").Div(2)}).OrderBy("name").
			Values(ctx, "name", "num_books", "num_awards")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, r2, []map[string]any{
			{"num_books": int64(2), "name": "Apress", "num_awards": int64(3)},
			{"num_books": int64(0), "name": "Jonno's House of Books", "num_awards": int64(0)},
			{"num_books": int64(1), "name": "Sams", "num_awards": int64(1)},
		})

		r3, err := PublisherObjects(db).Annotate(map[string]orm.Expression{"num_books": orm.Count("book")}).
			Filter(orm.KV{"num_awards__gt": orm.NewValue(2).Mul(orm.F("num_books"))}).OrderBy("name").
			Values(ctx, "name", "num_books", "num_awards")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, r3, []map[string]any{
			{"num_books": int64(1), "name": "Morgan Kaufmann", "num_awards": int64(9)},
			{"num_books": int64(2), "name": "Prentice Hall", "num_awards": int64(7)},
		})
	})

	suite.RunTestCase("AggregationTests/test_db_col_table", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		r1, err := CluesObjects(db).ValuesQuery("EntryID__Entry").Annotate(map[string]orm.Expression{
			"Appearances":    orm.Count("EntryID"),
			"Distinct_Clues": orm.Count("Clue", orm.WithDistinct()),
		}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(r1) != 0 {
			t.Fatalf("expected empty, got %+v", r1)
		}
		r2, err := EntriesObjects(db).Annotate(map[string]orm.Expression{"clue_count": orm.Count("clues__ID")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r2) != 0 {
			t.Fatalf("expected empty, got %+v", r2)
		}
	})

	suite.RunTestCase("AggregationTests/test_boolean_conversion", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		e, err := EntriesObjects(db).Create(ctx, orm.KV{"Entry": "foo"})
		ormtest.AssertNoError(t, err)
		c, err := CluesObjects(db).Create(ctx, orm.KV{"EntryID": e, "Clue": "bar"})
		ormtest.AssertNoError(t, err)
		rows, err := CluesObjects(db).SelectRelated("EntryID").Annotate(map[string]orm.Expression{"ID__count": orm.Count("ID")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].ID != c.ID {
			t.Fatalf("unexpected rows: %+v", rows)
		}
		ent, err := rows[0].EntryID(ctx, db)
		ormtest.AssertNoError(t, err)
		if ent.EntryID != e.EntryID || ent.Exclude != false {
			t.Fatalf("unexpected entry: %+v", ent)
		}
	})

	suite.RunTestCase("AggregationTests/test_empty", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedAggRegressData(t, ctx, db)

		cnt, err := BookObjects(db).Filter(orm.KV{"id__in": []int64{}}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected 0, got %d", cnt)
		}
		vals, err := BookObjects(db).Filter(orm.KV{"id__in": []int64{}}).Aggregate(ctx, map[string]orm.Expression{
			"num_authors": orm.Count("authors"),
			"avg_authors": orm.Avg("authors"),
			"max_authors": orm.Max("authors"),
			"max_price":   orm.Max("price"),
			"max_rating":  orm.Max("rating"),
		})
		ormtest.AssertNoError(t, err)
		want := map[string]any{"num_authors": int64(0), "avg_authors": nil, "max_authors": nil, "max_price": nil, "max_rating": nil}
		ormtest.AssertValuesEqual(t, []map[string]any{vals}, []map[string]any{want})

		pRows, err := PublisherObjects(db).Filter(orm.KV{"name": "Jonno's House of Books"}).Annotate(map[string]orm.Expression{
			"num_authors": orm.Count("book__authors"),
			"avg_authors": orm.Avg("book__authors"),
			"max_authors": orm.Max("book__authors"),
			"max_price":   orm.Max("book__price"),
			"max_rating":  orm.Max("book__rating"),
		}).Values(ctx)
		ormtest.AssertNoError(t, err)
		wantP := map[string]any{
			"id": s.p5.ID, "name": "Jonno's House of Books", "num_awards": int64(0),
			"num_authors": int64(0), "avg_authors": nil, "max_authors": nil, "max_price": nil, "max_rating": nil,
		}
		ormtest.AssertValuesEqual(t, pRows, []map[string]any{wantP})
	})

	suite.RunTestCase("AggregationTests/test_more_more", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedAggRegressData(t, ctx, db)

		rows, err := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).OrderBy("publisher__name", "name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var names []string
		for _, b := range rows {
			names = append(names, b.Name)
		}
		ormtest.AssertValuesEqual(t, names, []string{
			"Practical Django Projects",
			"The Definitive Guide to Django: Web Development Done Right",
			"Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp",
			"Artificial Intelligence: A Modern Approach",
			"Python Web Development with Django",
			"Sams Teach Yourself Django in 24 Hours",
		})

		rows2, err := BookObjects(db).Filter(orm.KV{"rating__lt": 4.5}).SelectRelated().Annotate(map[string]orm.Expression{"authors__age__avg": orm.Avg("authors__age")}).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows2) != 4 {
			t.Fatalf("expected 4, got %d", len(rows2))
		}
		pub0, _ := rows2[0].Publisher(ctx, db)
		con0, _ := rows2[0].Contact(ctx, db)
		if rows2[0].Name != "Artificial Intelligence: A Modern Approach" || annFloat(rows2[0], "authors__age__avg") != 51.5 || pub0.Name != "Prentice Hall" || con0.Name != "Peter Norvig" {
			t.Fatalf("unexpected row 0")
		}
		assertApprox(t, annFloat(rows2[2], "authors__age__avg"), 30.333, 0.01)

		e1, err := BookObjects(db).Extra(map[string]string{"pub": "publisher_id"}).ValuesQuery("pub").Annotate(map[string]orm.Expression{"id__count": orm.Count("id")}).OrderBy("pub").Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, e1, []map[string]any{
			{"pub": s.p1.ID, "id__count": int64(2)},
			{"pub": s.p2.ID, "id__count": int64(1)},
			{"pub": s.p3.ID, "id__count": int64(2)},
			{"pub": s.p4.ID, "id__count": int64(1)},
		})

		e2, err := BookObjects(db).Extra(map[string]string{"pub": "publisher_id", "foo": "pages"}).ValuesQuery("pub").Annotate(map[string]orm.Expression{"id__count": orm.Count("id")}).OrderBy("pub").Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, e2, e1)

		ids := BookObjects(db).Filter(orm.KV{"pages__gt": 100}).Annotate(map[string]orm.Expression{"n_authors": orm.Count("authors")}).Filter(orm.KV{"n_authors__gt": 2}).OrderBy("n_authors")
		subRes, err := BookObjects(db).Filter(orm.KV{"id__in": ids}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(subRes) != 1 || subRes[0].Name != "Python Web Development with Django" {
			t.Fatalf("unexpected subRes: %+v", subRes)
		}

		gbQS := BookObjects(db).ValuesQuery("publisher").Annotate(map[string]orm.Expression{"max_pages": orm.Max("pages")}).OrderBy()
		qStr, _, err := orm.NewSQLCompiler(gbQS.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		idx := strings.Index(qStr, "GROUP BY")
		if idx < 0 || strings.Count(qStr[idx:], ", ") != 0 {
			t.Fatalf("expected single GROUP BY column, got SQL: %s", qStr)
		}
	})

	suite.RunTestCase("AggregationTests/test_duplicate_alias", func(t *testing.T, tc *ormtest.TestCase) {
		qs := BookObjects(tc.DB()).All().AnnotateWithPositional(
			[]orm.Expression{orm.Avg("authors__age")},
			map[string]orm.Expression{"authors__age__avg": orm.Avg("authors__age")},
		)
		if err := qs.Err(); err == nil || !strings.Contains(err.Error(), "conflicts with the default name for another annotation") {
			t.Fatalf("expected duplicate alias error, got %v", err)
		}
	})

	suite.RunTestCase("AggregationTests/test_field_name_conflict", func(t *testing.T, tc *ormtest.TestCase) {
		err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"age": orm.Avg("friends__age")}).Err()
		if err == nil || !strings.Contains(err.Error(), "The annotation \"age\" conflicts with a field on the model.") {
			t.Fatalf("expected conflict error, got %v", err)
		}
	})

	suite.RunTestCase("AggregationTests/test_m2m_name_conflict", func(t *testing.T, tc *ormtest.TestCase) {
		err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"friends": orm.Count("friends")}).Err()
		if err == nil || !strings.Contains(err.Error(), "The annotation \"friends\" conflicts with a field on the model.") {
			t.Fatalf("expected conflict error, got %v", err)
		}
	})

	suite.RunTestCase("AggregationTests/test_fk_attname_conflict", func(t *testing.T, tc *ormtest.TestCase) {
		err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"contact_id": orm.F("publisher_id")}).Err()
		if err == nil || !strings.Contains(err.Error(), "The annotation \"contact_id\" conflicts with a field on the model.") {
			t.Fatalf("expected conflict error, got %v", err)
		}
	})

	suite.RunTestCase("AggregationTests/test_values_queryset_non_conflict", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)

		r1, err := AuthorObjects(db).ValuesQuery("name").Annotate(map[string]orm.Expression{"age": orm.Count("book_contact_set")}).OrderBy("name").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(r1) != 9 || r1[0]["name"] != "Adrian Holovaty" || r1[0]["age"] != int64(1) {
			t.Fatalf("unexpected r1: %+v", r1)
		}

		r2, err := AuthorObjects(db).ValuesQuery("name").Annotate(map[string]orm.Expression{"age": orm.Avg("friends__age")}).OrderBy("name").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(r2) != 9 || r2[0]["name"] != "Adrian Holovaty" || r2[0]["age"] != 32.0 {
			t.Fatalf("unexpected r2: %+v", r2)
		}

		r3, err := AuthorObjects(db).ValuesQuery("name").Annotate(map[string]orm.Expression{"friends": orm.Count("friends")}).OrderBy("name").Maps(ctx)
		ormtest.AssertNoError(t, err)
		if len(r3) != 9 || r3[0]["name"] != "Adrian Holovaty" || r3[0]["friends"] != int64(2) {
			t.Fatalf("unexpected r3: %+v", r3)
		}
	})

	suite.RunTestCase("AggregationTests/test_reverse_relation_name_conflict", func(t *testing.T, tc *ormtest.TestCase) {
		err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"book_contact_set": orm.Avg("friends__age")}).Err()
		if err == nil || !strings.Contains(err.Error(), "The annotation \"book_contact_set\" conflicts with a field on the model.") {
			t.Fatalf("expected conflict error, got %v", err)
		}
	})

	suite.RunTestCase("AggregationTests/test_pickle", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")})
		sql1, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		clonedQ := qs.RawQuery().Clone()
		sql2, _, err := orm.NewSQLCompiler(clonedQ, db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if sql1 != sql2 {
			t.Fatalf("cloned query SQL mismatch:\n%s\nvs\n%s", sql1, sql2)
		}
	})

	suite.RunTestCase("AggregationTests/test_more_more_more", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)

		books := BookObjects(db).All()
		_, err := books.Aggregate(ctx, map[string]orm.Expression{"authors__age__avg": orm.Avg("authors__age")})
		ormtest.AssertNoError(t, err)
		fetched, err := books.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(fetched) != 6 {
			t.Fatalf("expected 6, got %d", len(fetched))
		}

		datesRes, err := BookObjects(db).Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")}).
			Filter(orm.KV{"num_authors": 2}).Dates(ctx, "pubdate", "day", "ASC")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, datesRes, []types.Date{
			{Year: 1995, Month: 1, Day: 15},
			{Year: 2007, Month: 12, Day: 6},
		})

		sheetsRows, err := BookObjects(db).Annotate(map[string]orm.Expression{"mean_auth_age": orm.Avg("authors__age")}).
			Extra(map[string]string{"sheets": "(pages + ?) / ?"}, 1, 2).OrderBy("sheets").Values(ctx, "sheets")
		ormtest.AssertNoError(t, err)
		var sheets []int64
		for _, r := range sheetsRows {
			switch v := r["sheets"].(type) {
			case int64:
				sheets = append(sheets, v)
			case float64:
				sheets = append(sheets, int64(v))
			}
		}
		ormtest.AssertValuesEqual(t, sheets, []int64{150, 175, 224, 264, 473, 566})

		c1, err := BookObjects(db).ValuesQuery("publisher").Annotate(map[string]orm.Expression{"publisher__count": orm.Count("publisher")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if c1 != 4 {
			t.Fatalf("expected 4, got %d", c1)
		}
		c2, err := BookObjects(db).Annotate(map[string]orm.Expression{"publisher__count": orm.Count("publisher")}).ValuesQuery("publisher").Count(ctx)
		ormtest.AssertNoError(t, err)
		if c2 != 6 {
			t.Fatalf("expected 6, got %d", c2)
		}

		pubs := PublisherObjects(db).Filter(orm.KV{"id__in": []int64{1, 2}}) // test with s.p1, s.p2 below
		_ = pubs
		allP, err := PublisherObjects(db).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		pIDs := []int64{allP[0].ID, allP[4].ID} // Apress, Sams
		pubsQS := PublisherObjects(db).Filter(orm.KV{"id__in": pIDs}).Annotate(map[string]orm.Expression{"n_books": orm.Count("book")})
		pList, err := pubsQS.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		sort.Slice(pList, func(i, j int) bool { return pList[i].Name < pList[j].Name })
		if annInt(pList[0], "n_books") != 2 || annInt(pList[1], "n_books") != 1 {
			t.Fatalf("unexpected n_books: %d, %d", annInt(pList[0], "n_books"), annInt(pList[1], "n_books"))
		}
		pubBooks, err := BookObjects(db).Filter(orm.KV{"publisher__in": pubsQS}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(pubBooks) != 3 {
			t.Fatalf("expected 3, got %d", len(pubBooks))
		}

		hbSum1, err := HardbackBookObjects(db).Aggregate(ctx, map[string]orm.Expression{"n_pages": orm.Sum("book_ptr__pages")})
		ormtest.AssertNoError(t, err)
		if hbSum1["n_pages"] != int64(2078) {
			t.Fatalf("expected 2078, got %v", hbSum1["n_pages"])
		}
		hbSum2, err := HardbackBookObjects(db).Aggregate(ctx, map[string]orm.Expression{"n_pages": orm.Sum("pages")})
		ormtest.AssertNoError(t, err)
		if hbSum2["n_pages"] != int64(2078) {
			t.Fatalf("expected 2078, got %v", hbSum2["n_pages"])
		}

		hbRows1, err := HardbackBookObjects(db).Annotate(map[string]orm.Expression{"n_authors": orm.Count("book_ptr__authors")}).
			ValuesQuery("name", "n_authors").OrderBy("name").Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, hbRows1, []map[string]any{
			{"n_authors": int64(2), "name": "Artificial Intelligence: A Modern Approach"},
			{"n_authors": int64(1), "name": "Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp"},
		})

		hbRows2, err := HardbackBookObjects(db).Annotate(map[string]orm.Expression{"n_authors": orm.Count("authors")}).
			ValuesQuery("name", "n_authors").OrderBy("name").Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, hbRows2, hbRows1)

		_, err = BookObjects(db).Annotate(map[string]orm.Expression{"mean_age": orm.Avg("authors__age")}).
			Annotate(map[string]orm.Expression{"mean_age__avg": orm.Avg("mean_age")}).Fetch(ctx)
		if err == nil || !strings.Contains(err.Error(), "Cannot compute Avg('mean_age'): 'mean_age' is an aggregate") {
			t.Fatalf("expected aggregate-over-aggregate error, got %v", err)
		}
	})

	suite.RunTestCase("AggregationTests/test_empty_filter_count", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		cnt, err := AuthorObjects(db).Filter(orm.KV{"id__in": []int64{}}).Annotate(map[string]orm.Expression{"friends__count": orm.Count("friends")}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected 0, got %d", cnt)
		}
	})

	suite.RunTestCase("AggregationTests/test_empty_filter_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		vals, err := AuthorObjects(db).Filter(orm.KV{"id__in": []int64{}}).Annotate(map[string]orm.Expression{"friends__count": orm.Count("friends")}).
			Aggregate(ctx, map[string]orm.Expression{"pk__count": orm.Count("pk")})
		ormtest.AssertNoError(t, err)
		if vals["pk__count"] != int64(0) {
			t.Fatalf("expected 0, got %v", vals["pk__count"])
		}
	})

	suite.RunTestCase("AggregationTests/test_none_call_before_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		vals, err := AuthorObjects(db).None().Aggregate(ctx, map[string]orm.Expression{"age__avg": orm.Avg("age")})
		ormtest.AssertNoError(t, err)
		if vals["age__avg"] != nil {
			t.Fatalf("expected nil, got %v", vals["age__avg"])
		}
	})

	suite.RunTestCase("AggregationTests/test_annotate_and_join", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		c1, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"c": orm.Count("friends__name")}).Exclude(orm.KV{"friends__name": "Joe"}).Count(ctx)
		ormtest.AssertNoError(t, err)
		c2, err := AuthorObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if c1 != c2 {
			t.Fatalf("expected %d == %d", c1, c2)
		}
	})

	suite.RunTestCase("AggregationTests/test_f_expression_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		sub := BookObjects(db).ValuesQuery("name").Annotate(map[string]orm.Expression{"n_authors": orm.Count("authors")}).
			Filter(orm.KV{"pages__lt": orm.F("n_authors").Mul(200)}).ValuesListQuery("pk")
		rows, err := BookObjects(db).Filter(orm.KV{"pk__in": sub}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].Name != "Python Web Development with Django" {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})

	suite.RunTestCase("AggregationTests/test_values_annotate_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		got, err := BookObjects(db).ValuesQuery("name").Annotate(map[string]orm.Expression{"n_authors": orm.Count("authors")}).
			ValuesListQuery("pk").OrderBy("name").Flat(ctx)
		ormtest.AssertNoError(t, err)
		want, err := BookObjects(db).ValuesListFlat(ctx, "pk")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("AggregationTests/test_having_group_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		got, err := BookObjects(db).ValuesListQuery("name").Annotate(map[string]orm.Expression{"n_authors": orm.Count("authors")}).
			Filter(orm.KV{"pages__gt": orm.F("n_authors")}).ValuesListQuery("name").OrderBy("name").Flat(ctx)
		ormtest.AssertNoError(t, err)
		want, err := BookObjects(db).ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("AggregationTests/test_values_list_annotation_args_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		rows, err := BookObjects(db).ValuesListQuery("publisher__name").
			Annotate(map[string]orm.Expression{"id__count": orm.Count("id")}).
			Annotate(map[string]orm.Expression{"price__avg": orm.Avg("price")}).
			Annotate(map[string]orm.Expression{"authors__age__avg": orm.Avg("authors__age")}).
			Annotate(map[string]orm.Expression{"avg_pgs": orm.Avg("pages")}).
			OrderBy("-publisher__name").Rows(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) == 0 || rows[0][0] != "Sams" || rows[0][1] != int64(1) || rows[0][3] != 45.0 || rows[0][4] != 528.0 {
			t.Fatalf("unexpected row 0: %+v", rows[0])
		}
		assertDecEq(t, rows[0][2], "23.09")
	})

	suite.RunTestCase("AggregationTests/test_annotation_disjunction", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)

		r1, err := BookObjects(db).Annotate(map[string]orm.Expression{"n_authors": orm.Count("authors")}).
			Filter(orm.Q(orm.KV{"n_authors": 2}).Or(orm.Q(orm.KV{"name": "Python Web Development with Django"}))).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r1) != 3 || r1[0].Name != "Artificial Intelligence: A Modern Approach" || r1[1].Name != "Python Web Development with Django" || r1[2].Name != "The Definitive Guide to Django: Web Development Done Right" {
			t.Fatalf("unexpected r1: %+v", r1)
		}

		r2, err := BookObjects(db).Annotate(map[string]orm.Expression{"n_authors": orm.Count("authors")}).
			Filter(orm.Q(orm.KV{"name": "The Definitive Guide to Django: Web Development Done Right"}).Or(
				orm.Q(orm.KV{"name": "Artificial Intelligence: A Modern Approach"}).And(orm.Q(orm.KV{"n_authors": 3})),
			)).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r2) != 1 || r2[0].Name != "The Definitive Guide to Django: Web Development Done Right" {
			t.Fatalf("unexpected r2: %+v", r2)
		}

		r3, err := PublisherObjects(db).Annotate(map[string]orm.Expression{"rating_sum": orm.Sum("book__rating"), "book_count": orm.Count("book")}).
			Filter(orm.Q(orm.KV{"rating_sum__gt": 5.5}).Or(orm.Q(orm.KV{"rating_sum__isnull": true}))).OrderBy("pk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r3) != 3 || r3[0].Name != "Apress" || r3[1].Name != "Prentice Hall" || r3[2].Name != "Jonno's House of Books" {
			t.Fatalf("unexpected r3: %+v", r3)
		}

		r4, err := PublisherObjects(db).Annotate(map[string]orm.Expression{"rating_sum": orm.Sum("book__rating"), "book_count": orm.Count("book")}).
			Filter(orm.Q(orm.KV{"rating_sum__gt": orm.F("book_count")}).Or(orm.Q(orm.KV{"rating_sum": nil}))).OrderBy("num_awards").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r4) != 5 || r4[0].Name != "Jonno's House of Books" || r4[4].Name != "Morgan Kaufmann" {
			t.Fatalf("unexpected r4: %+v", r4)
		}
	})

	suite.RunTestCase("AggregationTests/test_quoting_aggregate_order_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		rows, err := BookObjects(db).Filter(orm.KV{"name": "Python Web Development with Django"}).
			Annotate(map[string]orm.Expression{"authorCount": orm.Count("authors")}).OrderBy("authorCount").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].Name != "Python Web Development with Django" || annInt(rows[0], "authorCount") != 3 {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})

	suite.RunTestCase("AggregationTests/test_stddev", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)

		r1, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"pages__stddev": orm.StdDev("pages")})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r1["pages__stddev"], 311.46, 0.1)

		r2, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"rating__stddev": orm.StdDev("rating")})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r2["rating__stddev"], 0.60, 0.1)

		r3, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"price__stddev": orm.StdDev("price")})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r3["price__stddev"], 24.16, 0.05)

		r4, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"pages__stddev": orm.StdDev("pages", orm.WithSample())})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r4["pages__stddev"], 341.19, 0.05)

		r5, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"rating__stddev": orm.StdDev("rating", orm.WithSample())})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r5["rating__stddev"], 0.66, 0.05)

		r6, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"price__stddev": orm.StdDev("price", orm.WithSample())})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r6["price__stddev"], 26.46, 0.1)

		r7, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"pages__variance": orm.Variance("pages")})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r7["pages__variance"], 97010.80, 0.5)

		r8, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"rating__variance": orm.Variance("rating")})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r8["rating__variance"], 0.36, 0.1)

		r9, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"price__variance": orm.Variance("price")})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r9["price__variance"], 583.77, 0.5)

		r10, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"pages__variance": orm.Variance("pages", orm.WithSample())})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r10["pages__variance"], 116412.96, 0.5)

		r11, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"rating__variance": orm.Variance("rating", orm.WithSample())})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r11["rating__variance"], 0.44, 0.05)

		r12, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"price__variance": orm.Variance("price", orm.WithSample())})
		ormtest.AssertNoError(t, err)
		assertApprox(t, r12["price__variance"], 700.53, 0.05)
	})

	suite.RunTestCase("AggregationTests/test_filtering_by_annotation_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)

		r1, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"book_cnt": orm.Count("book")}).Filter(orm.KV{"book_cnt": 2}).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r1) != 1 || r1[0].Name != "Peter Norvig" {
			t.Fatalf("unexpected r1: %+v", r1)
		}
		r2, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"book_count": orm.Count("book")}).Filter(orm.KV{"book_count": 2}).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r2) != 1 || r2[0].Name != "Peter Norvig" {
			t.Fatalf("unexpected r2: %+v", r2)
		}
		r3, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"book__count": orm.Count("book")}).Filter(orm.KV{"book__count": 2}).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(r3) != 1 || r3[0].Name != "Peter Norvig" {
			t.Fatalf("unexpected r3: %+v", r3)
		}
		agg, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"book__count": orm.Count("book")}).Aggregate(ctx, map[string]orm.Expression{"book__count__max": orm.Max("book__count")})
		ormtest.AssertNoError(t, err)
		if agg["book__count__max"] != int64(2) {
			t.Fatalf("expected 2, got %v", agg["book__count__max"])
		}
	})

	suite.RunTestCase("AggregationTests/test_annotate_joins", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		qs := BookObjects(db).Annotate(map[string]orm.Expression{"n": orm.Count("pk")})
		q := qs.RawQuery()
		if entry, ok := q.AliasMap["aggregation_regress_book"]; !ok || entry.GetJoinType() != "" {
			t.Fatalf("expected base table join_type to be empty, got %v", entry)
		}
		rows, err := qs.Exclude(orm.KV{"publisher": -1}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 6 {
			t.Fatalf("expected 6, got %d", len(rows))
		}
	})

	suite.RunTestCase("AggregationTests/test_aggregate_duplicate_columns", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().AllowsGroupBySelectedPKs() {
			t.Skip("backend does not support allows_group_by_selected_pks")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		results := AuthorObjects(db).Annotate(map[string]orm.Expression{"num_contacts": orm.Count("book_contact_set")})
		comp := orm.NewSQLCompiler(results.RawQuery().Clone(), db.Backend())
		_, _, groupBy, err := comp.PreSQLSetup(true)
		ormtest.AssertNoError(t, err)
		if len(groupBy) != 1 || !strings.Contains(groupBy[0].SQL, "id") || strings.Contains(groupBy[0].SQL, "name") || strings.Contains(groupBy[0].SQL, "age") {
			t.Fatalf("unexpected groupBy: %+v", groupBy)
		}
		rows, err := results.OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 9 || annInt(rows[0], "num_contacts") != 1 || annInt(rows[6], "num_contacts") != 2 {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})

	suite.RunTestCase("AggregationTests/test_aggregate_duplicate_columns_only", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().AllowsGroupBySelectedPKs() {
			t.Skip("backend does not support allows_group_by_selected_pks")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		results := AuthorObjects(db).Only("id", "name").Annotate(map[string]orm.Expression{"num_contacts": orm.Count("book_contact_set")})
		comp := orm.NewSQLCompiler(results.RawQuery().Clone(), db.Backend())
		_, _, groupBy, err := comp.PreSQLSetup(true)
		ormtest.AssertNoError(t, err)
		if len(groupBy) != 1 || !strings.Contains(groupBy[0].SQL, "id") || strings.Contains(groupBy[0].SQL, "name") {
			t.Fatalf("unexpected groupBy: %+v", groupBy)
		}
		rows, err := results.OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 9 || annInt(rows[6], "num_contacts") != 2 {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})

	suite.RunTestCase("AggregationTests/test_aggregate_duplicate_columns_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().AllowsGroupBySelectedPKs() {
			t.Skip("backend does not support allows_group_by_selected_pks")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		results := BookObjects(db).SelectRelated("contact").Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")})
		comp := orm.NewSQLCompiler(results.RawQuery().Clone(), db.Backend())
		_, _, groupBy, err := comp.PreSQLSetup(true)
		ormtest.AssertNoError(t, err)
		if len(groupBy) != 2 || !strings.Contains(groupBy[0].SQL, "id") || strings.Contains(groupBy[0].SQL, "name") {
			t.Fatalf("unexpected groupBy: %+v", groupBy)
		}
		rows, err := results.OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 6 || annInt(rows[0], "num_authors") != 2 || annInt(rows[3], "num_authors") != 3 {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})

	suite.RunTestCase("AggregationTests/test_aggregate_unmanaged_model_columns", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().AllowsGroupBySelectedPKs() {
			t.Skip("backend does not support allows_group_by_selected_pks")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		qs := BookObjects(db).SelectRelated("contact").Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")})

		BookMeta.Managed = false
		comp1 := orm.NewSQLCompiler(qs.RawQuery().Clone(), db.Backend())
		_, _, gb1, err := comp1.PreSQLSetup(true)
		BookMeta.Managed = true
		ormtest.AssertNoError(t, err)
		if len(gb1) != len(BookMeta.LocalFields)+1 {
			t.Fatalf("expected %d groupBy cols, got %d", len(BookMeta.LocalFields)+1, len(gb1))
		}
		rows, err := qs.OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 6 || annInt(rows[3], "num_authors") != 3 {
			t.Fatalf("unexpected rows: %+v", rows)
		}

		AuthorMeta.Managed = false
		comp2 := orm.NewSQLCompiler(qs.RawQuery().Clone(), db.Backend())
		_, _, gb2, err := comp2.PreSQLSetup(true)
		AuthorMeta.Managed = true
		ormtest.AssertNoError(t, err)
		if len(gb2) != len(AuthorMeta.LocalFields)+1 {
			t.Fatalf("expected %d groupBy cols, got %d", len(AuthorMeta.LocalFields)+1, len(gb2))
		}
	})

	suite.RunTestCase("AggregationTests/test_aggregate_unmanaged_model_as_tables", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().AllowsGroupBySelectedPKs() {
			t.Skip("backend does not support allows_group_by_selected_pks")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		qs := BookObjects(db).SelectRelated("contact").Annotate(map[string]orm.Expression{"num_authors": orm.Count("authors")})
		BookMeta.Managed = false
		AuthorMeta.Managed = false
		defer func() {
			BookMeta.Managed = true
			AuthorMeta.Managed = true
		}()
		q := qs.RawQuery().Clone()
		q.AllowsGroupBySelectedPKsUnmanaged = true
		comp := orm.NewSQLCompiler(q, db.Backend())
		_, _, gb, err := comp.PreSQLSetup(true)
		ormtest.AssertNoError(t, err)
		if len(gb) != 2 || !strings.Contains(gb[0].SQL, "id") || !strings.Contains(gb[1].SQL, "id") {
			t.Fatalf("unexpected groupBy: %+v", gb)
		}
		rows, err := qs.OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 6 || annInt(rows[3], "num_authors") != 3 {
			t.Fatalf("unexpected rows")
		}
	})

	suite.RunTestCase("AggregationTests/test_reverse_join_trimming", func(t *testing.T, tc *ormtest.TestCase) {
		qs := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"book_contact_set__contact__count": orm.Count("book_contact_set__contact")})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), tc.DB().Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, " JOIN ") {
			t.Fatalf("expected JOIN in SQL: %s", sqlStr)
		}
	})

	suite.RunTestCase("AggregationTests/test_aggregation_with_generic_reverse_relation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)

		djangoBook, err := BookObjects(db).Get(ctx, orm.KV{"name": "Practical Django Projects"})
		ormtest.AssertNoError(t, err)
		bookCT, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookMeta)
		ormtest.AssertNoError(t, err)
		_, err = ItemTagObjects(db).Create(ctx, orm.KV{"object_id": djangoBook.ID, "tag": "intermediate", "content_type": bookCT})
		ormtest.AssertNoError(t, err)
		_, err = ItemTagObjects(db).Create(ctx, orm.KV{"object_id": djangoBook.ID, "tag": "django", "content_type": bookCT})
		ormtest.AssertNoError(t, err)

		wmpk, err := WithManualPKObjects(db).Create(ctx, orm.KV{"id": djangoBook.ID})
		ormtest.AssertNoError(t, err)
		wmpkCT, err := orm.GetOrCreateContentTypeForModel(ctx, db, WithManualPKMeta)
		ormtest.AssertNoError(t, err)
		_, err = ItemTagObjects(db).Create(ctx, orm.KV{"object_id": wmpk.ID, "tag": "hi mom", "content_type": wmpkCT})
		ormtest.AssertNoError(t, err)

		aiBook, err := BookObjects(db).Get(ctx, orm.KV{"name__startswith": "Paradigms of Artificial Intelligence"})
		ormtest.AssertNoError(t, err)
		_, err = ItemTagObjects(db).Create(ctx, orm.KV{"object_id": aiBook.ID, "tag": "intermediate", "content_type": bookCT})
		ormtest.AssertNoError(t, err)

		agg, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"tags__count": orm.Count("tags")})
		ormtest.AssertNoError(t, err)
		if agg["tags__count"] != int64(3) {
			t.Fatalf("expected tags__count=3, got %v", agg["tags__count"])
		}

		res, err := BookObjects(db).Annotate(map[string]orm.Expression{"tags__count": orm.Count("tags")}).OrderBy("-tags__count", "name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		type pair struct {
			name string
			cnt  int64
		}
		var got []pair
		for _, b := range res {
			got = append(got, pair{b.Name, annInt(b, "tags__count")})
		}
		want := []pair{
			{"Practical Django Projects", 2},
			{"Paradigms of Artificial Intelligence Programming: Case Studies in Common Lisp", 1},
			{"Artificial Intelligence: A Modern Approach", 0},
			{"Python Web Development with Django", 0},
			{"Sams Teach Yourself Django in 24 Hours", 0},
			{"The Definitive Guide to Django: Web Development Done Right", 0},
		}
		ormtest.AssertValuesEqual(t, got, want)
	})

	suite.RunTestCase("AggregationTests/test_negated_aggregation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		sub := AuthorObjects(db).Annotate(map[string]orm.Expression{"book_cnt": orm.Count("book")}).Filter(orm.KV{"book_cnt": 2})
		exp, err := AuthorObjects(db).Exclude(orm.KV{"pk__in": sub}).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)

		r1, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"book_cnt": orm.Count("book")}).
			Exclude(orm.Q(orm.KV{"book_cnt": 2}), orm.Q(orm.KV{"book_cnt": 2})).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r1, exp)

		r2, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"book_cnt": orm.Count("book")}).
			Exclude(orm.Q(orm.KV{"book_cnt": 2}).Or(orm.Q(orm.KV{"book_cnt": 2}))).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, r2, exp)
	})

	suite.RunTestCase("AggregationTests/test_name_filters", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		rows, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"book__count": orm.Count("book")}).
			Filter(orm.Q(orm.KV{"book__count__exact": 2}).Or(orm.Q(orm.KV{"name": "Adrian Holovaty"}))).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 || rows[0].Name != "Adrian Holovaty" || rows[1].Name != "Peter Norvig" {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})

	suite.RunTestCase("AggregationTests/test_name_expressions", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		rows, err := AuthorObjects(db).Annotate(map[string]orm.Expression{"book__count": orm.Count("book")}).
			Filter(orm.Q(orm.KV{"name": "Peter Norvig"}).Or(orm.Q(orm.KV{"age": orm.F("book__count").Add(33)}))).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 2 || rows[0].Name != "Adrian Holovaty" || rows[1].Name != "Peter Norvig" {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})

	suite.RunTestCase("AggregationTests/test_filter_aggregates_or_connector", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedAggRegressData(t, ctx, db)
		q1 := orm.Q(orm.KV{"price__gt": 50})
		q2 := orm.Q(orm.KV{"authors__count__gt": 1})
		rows, err := BookObjects(db).Annotate(map[string]orm.Expression{"authors__count": orm.Count("authors")}).Filter(q1.Or(q2)).OrderBy("pk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var pks []int64
		for _, b := range rows {
			pks = append(pks, b.ID)
		}
		ormtest.AssertValuesEqual(t, pks, []int64{s.b1.ID, s.b4.ID, s.b5.ID, s.b6.ID})
	})

	suite.RunTestCase("AggregationTests/test_filter_aggregates_negated_and_connector", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedAggRegressData(t, ctx, db)
		q1 := orm.Q(orm.KV{"price__gt": 50})
		q2 := orm.Q(orm.KV{"authors__count__gt": 1})
		rows, err := BookObjects(db).Annotate(map[string]orm.Expression{"authors__count": orm.Count("authors")}).Filter(orm.Not(q1.And(q2))).OrderBy("pk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var pks []int64
		for _, b := range rows {
			pks = append(pks, b.ID)
		}
		ormtest.AssertValuesEqual(t, pks, []int64{s.b1.ID, s.b2.ID, s.b3.ID, s.b4.ID, s.b6.ID})
	})

	suite.RunTestCase("AggregationTests/test_filter_aggregates_xor_connector", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedAggRegressData(t, ctx, db)
		q1 := orm.Q(orm.KV{"price__gt": 50})
		q2 := orm.Q(orm.KV{"authors__count__gt": 1})
		rows, err := BookObjects(db).Annotate(map[string]orm.Expression{"authors__count": orm.Count("authors")}).Filter(q1.Xor(q2)).OrderBy("pk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var pks []int64
		for _, b := range rows {
			pks = append(pks, b.ID)
		}
		ormtest.AssertValuesEqual(t, pks, []int64{s.b1.ID, s.b4.ID, s.b6.ID})
	})

	suite.RunTestCase("AggregationTests/test_filter_aggregates_negated_xor_connector", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedAggRegressData(t, ctx, db)
		q1 := orm.Q(orm.KV{"price__gt": 50})
		q2 := orm.Q(orm.KV{"authors__count__gt": 1})
		rows, err := BookObjects(db).Annotate(map[string]orm.Expression{"authors__count": orm.Count("authors")}).Filter(orm.Not(q1.Xor(q2))).OrderBy("pk").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var pks []int64
		for _, b := range rows {
			pks = append(pks, b.ID)
		}
		ormtest.AssertValuesEqual(t, pks, []int64{s.b2.ID, s.b3.ID, s.b5.ID})
	})

	suite.RunTestCase("AggregationTests/test_ticket_11293_q_immutable", func(t *testing.T, tc *ormtest.TestCase) {
		q1 := orm.Q(orm.KV{"isbn": ""})
		q2 := orm.Q(orm.KV{"authors__count__gt": 1})
		_ = BookObjects(tc.DB()).Annotate(map[string]orm.Expression{"authors__count": orm.Count("authors")}).Filter(q1.Or(q2))
		if len(q2.Children) != 1 {
			t.Fatalf("expected q2.Children to stay 1, got %d", len(q2.Children))
		}
	})

	suite.RunTestCase("AggregationTests/test_fobj_group_by", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		rows, err := BookObjects(db).Annotate(map[string]orm.Expression{"account": orm.Count("authors")}).Filter(orm.KV{"account": orm.F("publisher__num_awards")}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(rows) != 1 || rows[0].Name != "Sams Teach Yourself Django in 24 Hours" {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})

	suite.RunTestCase("AggregationTests/test_annotate_reserved_word", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		vals, err := BookObjects(db).Annotate(map[string]orm.Expression{"select": orm.Count("authors__id")}).
			Aggregate(ctx, map[string]orm.Expression{"select__sum": orm.Sum("select"), "select__avg": orm.Avg("select")})
		ormtest.AssertNoError(t, err)
		if vals["select__sum"] != int64(10) {
			t.Fatalf("expected 10, got %v", vals["select__sum"])
		}
		assertApprox(t, vals["select__avg"], 1.666, 0.01)
	})

	suite.RunTestCase("AggregationTests/test_annotate_on_relation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedAggRegressData(t, ctx, db)
		book, err := BookObjects(db).Annotate(map[string]orm.Expression{
			"avg_price":      orm.Avg("price"),
			"publisher_name": orm.F("publisher__name"),
		}).Get(ctx, orm.KV{"pk": s.b1.ID})
		ormtest.AssertNoError(t, err)
		if annFloat(book, "avg_price") != 30.00 || annStr(book, "publisher_name") != "Apress" {
			t.Fatalf("unexpected annotations: avg=%v pub=%v", annFloat(book, "avg_price"), annStr(book, "publisher_name"))
		}
	})

	suite.RunTestCase("AggregationTests/test_aggregate_on_relation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		vals, err := BookObjects(db).Annotate(map[string]orm.Expression{"avg_price": orm.Avg("price")}).
			Aggregate(ctx, map[string]orm.Expression{"publisher_awards": orm.Sum("publisher__num_awards")})
		ormtest.AssertNoError(t, err)
		if vals["publisher_awards"] != int64(30) {
			t.Fatalf("expected 30, got %v", vals["publisher_awards"])
		}
	})

	suite.RunTestCase("AggregationTests/test_annotate_distinct_aggregate", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		vals1, err := BookObjects(db).ValuesQuery("rating", "price").Distinct().Aggregate(ctx, map[string]orm.Expression{"result": orm.Sum("rating")})
		ormtest.AssertNoError(t, err)
		vals2, err := BookObjects(db).Aggregate(ctx, map[string]orm.Expression{"result": orm.Sum("rating").Sub(orm.NewValue(4.0))})
		ormtest.AssertNoError(t, err)
		assertApprox(t, vals1["result"], annFloatFromAny(vals2["result"]), 0.001)
	})

	suite.RunTestCase("AggregationTests/test_annotate_values_list_flat", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		got, err := AuthorObjects(db).ValuesListQuery("age").Annotate(map[string]orm.Expression{"age_count": orm.Count("age")}).
			Filter(orm.KV{"age_count__gt": 1}).Flat(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, got, []any{int64(29)})
	})

	suite.RunTestCase("AggregationTests/test_allow_distinct", func(t *testing.T, tc *ormtest.TestCase) {
		myAgg := &orm.Aggregate{
			Func: orm.Func{
				Function:    "MYAGG",
				Expressions: []orm.Expression{orm.F("foo")},
			},
			Distinct: true,
		}
		_, _, err := orm.NewSQLCompiler(orm.NewQuery(BookMeta), tc.DB().Backend()).Compile(myAgg)
		if err == nil || !strings.Contains(err.Error(), "does not support distinct=True") {
			t.Fatalf("expected distinct error, got %v", err)
		}

		distAgg := &orm.Aggregate{
			Func: orm.Func{
				Function:    "MYAGG",
				Expressions: []orm.Expression{orm.F("foo")},
			},
			Distinct:      true,
			AllowDistinct: true,
		}
		if !distAgg.AllowDistinct {
			t.Fatalf("expected AllowDistinct=true")
		}
	})

	suite.RunTestCase("AggregationTests/test_having_subquery_select", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Backend().Features().SupportsSubqueriesInGroupBy() {
			t.Skip("backend does not support subqueries in GROUP BY")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		s := seedAggRegressData(t, ctx, db)
		authors := AuthorObjects(db).Filter(orm.KV{"pk": s.a1.ID})
		books, err := BookObjects(db).Annotate(map[string]orm.Expression{"authors__count": orm.Count("authors")}).
			Filter(orm.Q(orm.KV{"authors__in": authors}).Or(orm.Q(orm.KV{"authors__count__gt": 2}))).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		gotIDs := make(map[int64]bool)
		for _, b := range books {
			gotIDs[b.ID] = true
		}
		if len(gotIDs) != 2 || !gotIDs[s.b1.ID] || !gotIDs[s.b4.ID] {
			t.Fatalf("expected set {%d, %d}, got %+v", s.b1.ID, s.b4.ID, gotIDs)
		}
	})

	suite.RunTestCase("AggregationTests/test_aggregate_and_annotate_duplicate_columns", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		rows, err := BookObjects(db).ValuesQuery("isbn").Annotate(map[string]orm.Expression{
			"name":        orm.F("publisher__name"),
			"num_authors": orm.Count("authors"),
		}).OrderBy("isbn").Maps(ctx)
		ormtest.AssertNoError(t, err)
		want := []map[string]any{
			{"isbn": "013235613", "name": "Prentice Hall", "num_authors": int64(3)},
			{"isbn": "013790395", "name": "Prentice Hall", "num_authors": int64(2)},
			{"isbn": "067232959", "name": "Sams", "num_authors": int64(1)},
			{"isbn": "155860191", "name": "Morgan Kaufmann", "num_authors": int64(1)},
			{"isbn": "159059725", "name": "Apress", "num_authors": int64(2)},
			{"isbn": "159059996", "name": "Apress", "num_authors": int64(1)},
		}
		ormtest.AssertValuesEqual(t, rows, want)
	})

	suite.RunTestCase("AggregationTests/test_aggregate_and_annotate_duplicate_columns_proxy", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		author, err := AuthorProxyObjects(db).Latest(ctx, "pk")
		ormtest.AssertNoError(t, err)
		recipe, err := RecipeProxyObjects(db).Create(ctx, orm.KV{"name": "Dahl", "author": author})
		ormtest.AssertNoError(t, err)
		tRel, err := recipe.Tasters(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, tRel.Add(ctx, author))

		rows, err := RecipeProxyObjects(db).ValuesQuery("pk").Annotate(map[string]orm.Expression{
			"name":        orm.F("author__name"),
			"num_tasters": orm.Count("tasters"),
		}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"pk": recipe.ID, "name": "Stuart Russell", "num_tasters": int64(1)},
		})
	})

	suite.RunTestCase("AggregationTests/test_aggregate_and_annotate_duplicate_columns_unmanaged", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		author, err := AuthorProxyObjects(db).Latest(ctx, "pk")
		ormtest.AssertNoError(t, err)
		recipe, err := RecipeProxyObjects(db).Create(ctx, orm.KV{"name": "Dahl", "author": author})
		ormtest.AssertNoError(t, err)
		tRel, err := recipe.Tasters(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, tRel.Add(ctx, author))

		rows, err := RecipeUnmanagedObjects(db).ValuesQuery("pk").Annotate(map[string]orm.Expression{
			"name":        orm.F("author__age"),
			"num_tasters": orm.Count("tasters"),
		}).Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"pk": recipe.ID, "name": int64(46), "num_tasters": int64(1)},
		})
	})

	suite.RunTestCase("AggregationTests/test_aggregate_group_by_unseen_columns_unmanaged", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_ = seedAggRegressData(t, ctx, db)
		author, err := AuthorProxyObjects(db).Latest(ctx, "pk")
		ormtest.AssertNoError(t, err)
		shadowAuthor, err := AuthorProxyObjects(db).Create(ctx, orm.KV{"name": author.Name, "age": author.Age - 2})
		ormtest.AssertNoError(t, err)
		recipe, err := RecipeProxyObjects(db).Create(ctx, orm.KV{"name": "Dahl", "author": author})
		ormtest.AssertNoError(t, err)
		shadowRecipe, err := RecipeProxyObjects(db).Create(ctx, orm.KV{"name": "Shadow Dahl", "author": shadowAuthor})
		ormtest.AssertNoError(t, err)
		r1, _ := recipe.Tasters(db)
		ormtest.AssertNoError(t, r1.Add(ctx, shadowAuthor))
		r2, _ := shadowRecipe.Tasters(db)
		ormtest.AssertNoError(t, r2.Add(ctx, author))

		rows, err := AuthorUnmanagedObjects(db).Annotate(map[string]orm.Expression{
			"name": orm.Concat(orm.NewValue("Writer at "), orm.Cast(orm.F("age"), orm.NewCharField(""))),
		}).ValuesQuery("name").Annotate(map[string]orm.Expression{
			"num_recipes": orm.Count("recipeunmanaged"),
		}).Filter(orm.KV{"num_recipes__gt": 0}).ValuesQuery("num_recipes").Maps(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, rows, []map[string]any{
			{"num_recipes": int64(1)},
			{"num_recipes": int64(1)},
		})
	})

	// JoinPromotionTests (3 tests)
	suite.RunTestCase("JoinPromotionTests/test_ticket_21150", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		b, err := BravoObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		c, err := CharlieObjects(db).Create(ctx, orm.KV{"bravo": b})
		ormtest.AssertNoError(t, err)
		qs := CharlieObjects(db).SelectRelated("alfa").Annotate(map[string]orm.Expression{"bravo__charlie__count": orm.Count("bravo__charlie")})
		rows, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, rows, []*Charlie{c})
		alfaObj, err := rows[0].Alfa(ctx, db)
		ormtest.AssertNoError(t, err)
		if alfaObj != nil {
			t.Fatalf("expected nil alfa, got %+v", alfaObj)
		}
		a, err := AlfaObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		c.SetAlfa(a)
		ormtest.AssertNoError(t, c.Save(ctx, db))
		rows2, err := qs.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, rows2, []*Charlie{c})
		alfaObj2, err := rows2[0].Alfa(ctx, db)
		ormtest.AssertNoError(t, err)
		if alfaObj2 == nil || alfaObj2.ID != a.ID {
			t.Fatalf("expected alfa %d, got %+v", a.ID, alfaObj2)
		}
	})

	suite.RunTestCase("JoinPromotionTests/test_existing_join_not_promoted", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs1 := CharlieObjects(db).Filter(orm.KV{"alfa__name__isnull": false}).Annotate(map[string]orm.Expression{"alfa__name__count": orm.Count("alfa__name")})
		sql1, _, err := orm.NewSQLCompiler(qs1.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sql1, " INNER JOIN ") {
			t.Fatalf("expected INNER JOIN in %s", sql1)
		}

		qs2 := CharlieObjects(db).Annotate(map[string]orm.Expression{"alfa__name__count": orm.Count("alfa__name")}).Filter(orm.KV{"alfa__name__isnull": false})
		sql2, _, err := orm.NewSQLCompiler(qs2.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sql2, " INNER JOIN ") {
			t.Fatalf("expected INNER JOIN in %s", sql2)
		}

		qs3 := CharlieObjects(db).Annotate(map[string]orm.Expression{"alfa__name__count": orm.Count("alfa__name")})
		sql3, _, err := orm.NewSQLCompiler(qs3.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sql3, " LEFT OUTER JOIN ") {
			t.Fatalf("expected LEFT OUTER JOIN in %s", sql3)
		}
	})

	suite.RunTestCase("JoinPromotionTests/test_non_nullable_fk_not_promoted", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		qs := BookObjects(db).Annotate(map[string]orm.Expression{"contact__name__count": orm.Count("contact__name")})
		sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if !strings.Contains(sqlStr, " INNER JOIN ") {
			t.Fatalf("expected INNER JOIN in %s", sqlStr)
		}
	})

	// SelfReferentialFKTests (1 test)
	suite.RunTestCase("SelfReferentialFKTests/test_ticket_24748", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		t1, err := SelfRefFKObjects(db).Create(ctx, orm.KV{"name": "t1"})
		ormtest.AssertNoError(t, err)
		_, err = SelfRefFKObjects(db).Create(ctx, orm.KV{"name": "t2", "parent": t1})
		ormtest.AssertNoError(t, err)
		_, err = SelfRefFKObjects(db).Create(ctx, orm.KV{"name": "t3", "parent": t1})
		ormtest.AssertNoError(t, err)

		rows, err := SelfRefFKObjects(db).Annotate(map[string]orm.Expression{"num_children": orm.Count("children")}).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		type pair struct {
			name string
			cnt  int64
		}
		var got []pair
		for _, x := range rows {
			got = append(got, pair{x.Name, annInt(x, "num_children")})
		}
		ormtest.AssertValuesEqual(t, got, []pair{{"t1", 2}, {"t2", 0}, {"t3", 0}})
	})
}

func annFloatFromAny(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int64:
		return float64(x)
	case types.Decimal:
		f, _ := x.Float64()
		return f
	default:
		d, _ := types.ParseDecimal(fmt.Sprint(v))
		f, _ := d.Float64()
		return f
	}
}
