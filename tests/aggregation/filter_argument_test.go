package aggregation

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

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

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	case types.Decimal:
		f, _ := x.Float64()
		return f, true
	default:
		return 0, false
	}
}

func toInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	default:
		return 0, false
	}
}

func toDec(v any) (types.Decimal, bool) {
	switch x := v.(type) {
	case types.Decimal:
		return x, true
	case string:
		dec, err := types.ParseDecimal(x)
		return dec, err == nil
	case float64, int64, int:
		dec, err := types.ParseDecimal(fmt.Sprint(x))
		return dec, err == nil
	default:
		return types.Decimal{}, false
	}
}

func assertApprox(t *testing.T, gotAny any, want float64, places int) {
	t.Helper()
	got, ok := toFloat64(gotAny)
	if !ok {
		t.Fatalf("expected numeric value, got %T (%v)", gotAny, gotAny)
	}
	tol := 0.5 * math.Pow10(-places)
	if math.Abs(got-want) > tol+1e-9 {
		t.Fatalf("got %v, want %v (places=%d)", got, want, places)
	}
}

func assertApproxDec(t *testing.T, gotAny any, want string, places int) {
	t.Helper()
	dec, ok := toDec(gotAny)
	if !ok {
		t.Fatalf("expected Decimal, got %T (%v)", gotAny, gotAny)
	}
	got, _ := dec.Float64()
	wDec := mustDec(want)
	wFloat, _ := wDec.Float64()
	tol := 0.5 * math.Pow10(-places)
	if math.Abs(got-wFloat) > tol+1e-9 {
		t.Fatalf("got %s (%v), want %s (places=%d)", dec.String(), got, want, places)
	}
}

func assertDecEqual(t *testing.T, gotAny any, want string) {
	t.Helper()
	dec, ok := toDec(gotAny)
	if !ok {
		t.Fatalf("expected Decimal, got %T (%v)", gotAny, gotAny)
	}
	if !dec.Equal(mustDec(want)) {
		t.Fatalf("got %s, want %s", dec.String(), want)
	}
}

func annVal(m orm.Model, key string) any {
	v, _ := m.State().GetAnnotation(key)
	return v
}

func annInt(m orm.Model, key string) int64 {
	v, ok := toInt64(annVal(m, key))
	if !ok {
		return 0
	}
	return v
}

func annFloat(m orm.Model, key string) float64 {
	v, _ := toFloat64(annVal(m, key))
	return v
}

func mapInt(m map[string]any, key string) int64 {
	v, _ := toInt64(m[key])
	return v
}

func mapFloat(m map[string]any, key string) float64 {
	v, _ := toFloat64(m[key])
	return v
}

type filteredSeed struct {
	a1, a2, a3 *Author
	p1         *Publisher
	b1, b2, b3 *Book
}

func seedFilteredData(ctx context.Context, db *conn.DB) (filteredSeed, error) {
	var s filteredSeed
	var err error
	s.a1, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "test", "age": 40})
	if err != nil {
		return s, err
	}
	s.a2, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "test2", "age": 60})
	if err != nil {
		return s, err
	}
	s.a3, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "test3", "age": 100})
	if err != nil {
		return s, err
	}
	s.p1, err = PublisherObjects(db).Create(ctx, orm.KV{
		"name": "Apress", "num_awards": 3, "duration": types.Duration(24 * time.Hour),
	})
	if err != nil {
		return s, err
	}
	s.b1, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "159059725", "name": "The Definitive Guide to Django: Web Development Done Right",
		"pages": 447, "rating": 4.5, "price": mustDec("30.00"),
		"contact": s.a1, "publisher": s.p1, "pubdate": d(2007, 12, 6),
	})
	if err != nil {
		return s, err
	}
	s.b2, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "067232959", "name": "Sams Teach Yourself Django in 24 Hours",
		"pages": 528, "rating": 3.0, "price": mustDec("23.09"),
		"contact": s.a2, "publisher": s.p1, "pubdate": d(2008, 3, 3),
	})
	if err != nil {
		return s, err
	}
	s.b3, err = BookObjects(db).Create(ctx, orm.KV{
		"isbn": "159059996", "name": "Practical Django Projects",
		"pages": 600, "rating": 4.5, "price": mustDec("29.69"),
		"contact": s.a3, "publisher": s.p1, "pubdate": d(2008, 6, 23),
	})
	if err != nil {
		return s, err
	}
	a1F, _ := s.a1.Friends(db)
	if err = a1F.Add(ctx, s.a2, s.a3); err != nil {
		return s, err
	}
	b1A, _ := s.b1.Authors(db)
	if err = b1A.Add(ctx, s.a1, s.a3); err != nil {
		return s, err
	}
	b2A, _ := s.b2.Authors(db)
	if err = b2A.Add(ctx, s.a2); err != nil {
		return s, err
	}
	b3A, _ := s.b3.Authors(db)
	if err = b3A.Add(ctx, s.a3); err != nil {
		return s, err
	}
	return s, nil
}

func TestFilteredAggregate(t *testing.T) {
	suite := newAggregationSuite(t)

	runFilt := func(name string, fn func(*testing.T, *ormtest.TestCase, filteredSeed)) {
		suite.RunTestCase("FilteredAggregateTests/"+name, func(t *testing.T, tc *ormtest.TestCase) {
			s, err := seedFilteredData(tc.Ctx(), tc.DB())
			ormtest.AssertNoError(t, err)
			fn(t, tc, s)
		})
	}

	runFilt("test_filtered_aggregates", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		agg := orm.Sum("age", orm.WithFilter(orm.Q(orm.KV{"name__startswith": "test"})))
		res, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"age": agg})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "age") != 200 {
			t.Fatalf("got %v, want 200", res["age"])
		}
	})

	runFilt("test_filtered_numerical_aggregates", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		cases := []struct {
			name string
			fn   func(any, ...orm.AggregateOption) *orm.Aggregate
			want float64
		}{
			{"Avg", orm.Avg, 66.7},
			{"StdDev", orm.StdDev, 24.9},
			{"Variance", orm.Variance, 622.2},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				agg := c.fn("age", orm.WithFilter(orm.Q(orm.KV{"name__startswith": "test"})))
				res, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"age": agg})
				ormtest.AssertNoError(t, err)
				assertApprox(t, res["age"], c.want, 1)
			})
		}
	})

	runFilt("test_empty_filtered_aggregates", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		agg := orm.Count("pk", orm.WithFilter(orm.Q()))
		res, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"count": agg})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "count") != 3 {
			t.Fatalf("got %v, want 3", res["count"])
		}
	})

	runFilt("test_empty_filtered_aggregates_with_annotation", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		agg := orm.Count("pk", orm.WithFilter(orm.Q()))
		res, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"age_annotation": orm.F("age"),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{"count": agg})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "count") != 3 {
			t.Fatalf("got %v, want 3", res["count"])
		}
	})

	runFilt("test_double_filtered_aggregates", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		agg := orm.Sum("age", orm.WithFilter(orm.Q(orm.KV{"name": "test2"}).And(orm.Not(orm.KV{"name": "test"}))))
		res, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"age": agg})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "age") != 60 {
			t.Fatalf("got %v, want 60", res["age"])
		}
	})

	runFilt("test_excluded_aggregates", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		agg := orm.Sum("age", orm.WithFilter(orm.Not(orm.KV{"name": "test2"})))
		res, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"age": agg})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "age") != 140 {
			t.Fatalf("got %v, want 140", res["age"])
		}
	})

	runFilt("test_related_aggregates_m2m", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		agg := orm.Sum("friends__age", orm.WithFilter(orm.Not(orm.KV{"friends__name": "test"})))
		res, err := AuthorObjects(tc.DB()).Filter(orm.KV{"name": "test"}).Aggregate(tc.Ctx(), map[string]orm.Expression{"age": agg})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "age") != 160 {
			t.Fatalf("got %v, want 160", res["age"])
		}
	})

	runFilt("test_related_aggregates_m2m_and_fk", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		q := orm.Q(orm.KV{"friends__book__publisher__name": "Apress"}).And(orm.Not(orm.KV{"friends__name": "test3"}))
		agg := orm.Sum("friends__book__pages", orm.WithFilter(q))
		res, err := AuthorObjects(tc.DB()).Filter(orm.KV{"name": "test"}).Aggregate(tc.Ctx(), map[string]orm.Expression{"pages": agg})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "pages") != 528 {
			t.Fatalf("got %v, want 528", res["pages"])
		}
	})

	runFilt("test_plain_annotate", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		agg := orm.Sum("book__pages", orm.WithFilter(orm.Q(orm.KV{"book__rating__gt": 3})))
		qs := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{"pages": agg}).OrderBy("pk")
		ormtest.AssertQuerySetEqualTransform(t, tc.Ctx(), qs, []any{int64(447), nil, int64(1047)}, func(a *Author) any {
			v := annVal(a, "pages")
			if v == nil {
				return nil
			}
			i, _ := toInt64(v)
			return i
		})
	})

	runFilt("test_filtered_aggregate_on_annotate", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		pagesAnnotate := orm.Sum("book__pages", orm.WithFilter(orm.Q(orm.KV{"book__rating__gt": 3})))
		ageAgg := orm.Sum("age", orm.WithFilter(orm.Q(orm.KV{"total_pages__gte": 400})))
		res, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"total_pages": pagesAnnotate,
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{"summed_age": ageAgg})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "summed_age") != 140 {
			t.Fatalf("got %v, want 140", res["summed_age"])
		}
	})

	runFilt("test_case_aggregate", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		agg := orm.Sum(
			orm.NewCase([]*orm.When{orm.NewWhen(orm.KV{"friends__age": 40}, orm.F("friends__age"))}, nil, nil),
			orm.WithFilter(orm.Q(orm.KV{"friends__name__startswith": "test"})),
		)
		res, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"age": agg})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "age") != 80 {
			t.Fatalf("got %v, want 80", res["age"])
		}
	})

	runFilt("test_sum_star_exception", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		agg := orm.Count("*", orm.WithFilter(orm.Q(orm.KV{"age": 40})))
		_, err := AuthorObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{"c": agg})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Star cannot be used with filter. Please specify a field.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	runFilt("test_filtered_reused_subquery", func(t *testing.T, tc *ormtest.TestCase, s filteredSeed) {
		qs := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"older_friends_count": orm.Count("friends", orm.WithFilter(orm.Q(orm.KV{"friends__age__gt": orm.F("age")}))),
		}).Filter(orm.KV{"older_friends_count__gte": 2})
		got, err := qs.Get(tc.Ctx(), orm.KV{"pk__in": qs.ValuesQuery("pk")})
		ormtest.AssertNoError(t, err)
		if got.ID != s.a1.ID {
			t.Fatalf("got %v, want %v", got.ID, s.a1.ID)
		}
	})

	runFilt("test_filtered_aggregate_ref_annotation", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		res, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"double_age": orm.F("age").Mul(2),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"cnt": orm.Count("pk", orm.WithFilter(orm.Q(orm.KV{"double_age__gt": 100}))),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "cnt") != 2 {
			t.Fatalf("got %v, want 2", res["cnt"])
		}
	})

	runFilt("test_filtered_aggregate_ref_subquery_annotation", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		sub := BookObjects(tc.DB()).Filter(orm.KV{"contact__pk": orm.OuterRef("pk")}).OrderBy("pubdate").ValuesQuery("pubdate__year").Slice(0, 1)
		res, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"earliest_book_year": orm.NewSubquery(sub.RawQuery()),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"cnt": orm.Count("pk", orm.WithFilter(orm.Q(orm.KV{"earliest_book_year": 2008}))),
		})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "cnt") != 2 {
			t.Fatalf("got %v, want 2", res["cnt"])
		}
	})

	runFilt("test_filtered_aggregate_ref_multiple_subquery_annotation", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		res, err := BookObjects(tc.DB()).ValuesQuery("publisher").Annotate(map[string]orm.Expression{
			"has_authors": orm.NewExists(BookAuthorsObjects(tc.DB()).Filter(orm.KV{"book": orm.OuterRef("pk")}).RawQuery()),
			"authors_have_other_books": orm.NewExists(
				BookObjects(tc.DB()).Filter(orm.KV{
					"authors__in": AuthorObjects(tc.DB()).Filter(orm.KV{"book_contact_set": orm.OuterRef(orm.OuterRef("pk"))}),
				}).Exclude(orm.KV{"pk": orm.OuterRef("pk")}).RawQuery(),
			),
		}).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"max_rating": orm.Max("rating", orm.WithFilter(orm.Q(orm.KV{"has_authors": true, "authors_have_other_books": false}))),
		})
		ormtest.AssertNoError(t, err)
		if mapFloat(res, "max_rating") != 4.5 {
			t.Fatalf("got %v, want 4.5", res["max_rating"])
		}
	})

	runFilt("test_filtered_aggregrate_ref_in_subquery_annotation", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		sub := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"weird_count": orm.Count("pk", orm.WithFilter(orm.Q(orm.KV{"pages": orm.OuterRef("age")}))),
		}).ValuesQuery("weird_count").Slice(0, 1)
		res, err := AuthorObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"count": orm.NewSubquery(sub.RawQuery()),
		}).OrderBy("pk").Aggregate(tc.Ctx(), map[string]orm.Expression{"sum": orm.Sum("count")})
		ormtest.AssertNoError(t, err)
		if mapInt(res, "sum") != 0 {
			t.Fatalf("got %v, want 0", res["sum"])
		}
	})

	runFilt("test_filtered_aggregate_on_exists", func(t *testing.T, tc *ormtest.TestCase, _ filteredSeed) {
		res, err := BookObjects(tc.DB()).ValuesQuery("publisher").Aggregate(tc.Ctx(), map[string]orm.Expression{
			"max_rating": orm.Max("rating", orm.WithFilter(orm.Q(orm.NewExists(
				BookAuthorsObjects(tc.DB()).Filter(orm.KV{"book": orm.OuterRef("pk")}).RawQuery(),
			)))),
		})
		ormtest.AssertNoError(t, err)
		if mapFloat(res, "max_rating") != 4.5 {
			t.Fatalf("got %v, want 4.5", res["max_rating"])
		}
	})

	runFilt("test_filtered_aggregate_empty_condition", func(t *testing.T, tc *ormtest.TestCase, s filteredSeed) {
		b, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"authors_count": orm.Count("authors", orm.WithFilter(orm.Q(orm.KV{"authors__in": []int{}}))),
		}).Get(tc.Ctx(), orm.KV{"pk": s.b1.ID})
		ormtest.AssertNoError(t, err)
		if annInt(b, "authors_count") != 0 {
			t.Fatalf("got %v, want 0", annVal(b, "authors_count"))
		}
		res, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"max_rating": orm.Max("rating", orm.WithFilter(orm.Q(orm.KV{"rating__in": []float64{}}))),
		})
		ormtest.AssertNoError(t, err)
		if res["max_rating"] != nil {
			t.Fatalf("got %v, want nil", res["max_rating"])
		}
	})

	runFilt("test_filtered_aggregate_full_condition", func(t *testing.T, tc *ormtest.TestCase, s filteredSeed) {
		b, err := BookObjects(tc.DB()).Annotate(map[string]orm.Expression{
			"authors_count": orm.Count("authors", orm.WithFilter(orm.Not(orm.KV{"authors__in": []int{}}))),
		}).Get(tc.Ctx(), orm.KV{"pk": s.b1.ID})
		ormtest.AssertNoError(t, err)
		if annInt(b, "authors_count") != 2 {
			t.Fatalf("got %v, want 2", annVal(b, "authors_count"))
		}
		res, err := BookObjects(tc.DB()).Aggregate(tc.Ctx(), map[string]orm.Expression{
			"max_rating": orm.Max("rating", orm.WithFilter(orm.Not(orm.KV{"rating__in": []float64{}}))),
		})
		ormtest.AssertNoError(t, err)
		if mapFloat(res, "max_rating") != 4.5 {
			t.Fatalf("got %v, want 4.5", res["max_rating"])
		}
	})
}
