package prefetch_related

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func setupTestDataMixin(t *testing.T, ctx context.Context, db *conn.DB) (
	b1, b2, b3, b4 *Book,
	a1, a2, a3, a4 *Author,
	r1, r2 *Reader,
) {
	t.Helper()
	var err error
	b1, err = BookObjects(db).Create(ctx, orm.KV{"title": "Poems"})
	ormtest.AssertNoError(t, err)
	b2, err = BookObjects(db).Create(ctx, orm.KV{"title": "Jane Eyre"})
	ormtest.AssertNoError(t, err)
	b3, err = BookObjects(db).Create(ctx, orm.KV{"title": "Wuthering Heights"})
	ormtest.AssertNoError(t, err)
	b4, err = BookObjects(db).Create(ctx, orm.KV{"title": "Sense and Sensibility"})
	ormtest.AssertNoError(t, err)

	a1, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Charlotte", "first_book": b1})
	ormtest.AssertNoError(t, err)
	a2, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Anne", "first_book": b1})
	ormtest.AssertNoError(t, err)
	a3, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Emily", "first_book": b1})
	ormtest.AssertNoError(t, err)
	a4, err = AuthorObjects(db).Create(ctx, orm.KV{"name": "Jane", "first_book": b4})
	ormtest.AssertNoError(t, err)

	ba1, err := b1.Authors(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, ba1.Add(ctx, a1, a2, a3))
	ba2, err := b2.Authors(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, ba2.Add(ctx, a1))
	ba3, err := b3.Authors(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, ba3.Add(ctx, a3))
	ba4, err := b4.Authors(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, ba4.Add(ctx, a4))

	r1, err = ReaderObjects(db).Create(ctx, orm.KV{"name": "Amy"})
	ormtest.AssertNoError(t, err)
	r2, err = ReaderObjects(db).Create(ctx, orm.KV{"name": "Belinda"})
	ormtest.AssertNoError(t, err)
	rb1, err := r1.BooksRead(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, rb1.Add(ctx, b1, b4))
	rb2, err := r2.BooksRead(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, rb2.Add(ctx, b2, b4))
	return
}

func assertWhereContains(t *testing.T, sqlStr, needle string) {
	t.Helper()
	idx := strings.Index(sqlStr, "WHERE")
	if idx < 0 {
		t.Fatalf("expected WHERE in SQL: %s", sqlStr)
	}
	if cnt := strings.Count(sqlStr[idx:], needle); cnt != 1 {
		t.Fatalf("WHERE clause expected 1 occurrence of %q, got %d; SQL: %s", needle, cnt, sqlStr[idx:])
	}
}

func TestPrefetchRelatedTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	book1, book2, _, _, author1, author2, author3, author4, _, _ := setupTestDataMixin(t, ctx, db)

	tc.RunCtx("PrefetchRelatedTests/test_m2m_forward", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var lists [][]orm.Model
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			books, err := BookObjects(db).PrefetchRelated("authors").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, b := range books {
				mgr, err := b.Authors(db)
				if err != nil {
					return err
				}
				items, err := mgr.All().Fetch(ctx)
				if err != nil {
					return err
				}
				lists = append(lists, items)
			}
			return nil
		})
		booksAll, err := BookObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for i, b := range booksAll {
			mgr, err := b.Authors(db)
			ormtest.AssertNoError(t, err)
			normItems, err := mgr.All().Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertModelsEqual(t, lists[i], normItems)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_m2m_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var lists [][]orm.Model
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			authors, err := AuthorObjects(db).PrefetchRelated("books").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range authors {
				mgr, err := a.Books(db)
				if err != nil {
					return err
				}
				items, err := mgr.All().Fetch(ctx)
				if err != nil {
					return err
				}
				lists = append(lists, items)
			}
			return nil
		})
		authorsAll, err := AuthorObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for i, a := range authorsAll {
			mgr, err := a.Books(db)
			ormtest.AssertNoError(t, err)
			normItems, err := mgr.All().Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertModelsEqual(t, lists[i], normItems)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_foreignkey_forward", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var books []*Book
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			authors, err := AuthorObjects(db).PrefetchRelated("first_book").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range authors {
				fb, err := a.FirstBook(ctx, db)
				if err != nil {
					return err
				}
				books = append(books, fb)
			}
			return nil
		})
		authorsAll, err := AuthorObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var normBooks []*Book
		for _, a := range authorsAll {
			fb, err := a.FirstBook(ctx, db)
			ormtest.AssertNoError(t, err)
			normBooks = append(normBooks, fb)
		}
		ormtest.AssertModelsEqual(t, books, normBooks)
	})

	tc.RunCtx("PrefetchRelatedTests/test_foreignkey_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			books, err := BookObjects(db).PrefetchRelated("first_time_authors").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, b := range books {
				mgr, err := b.FirstTimeAuthors(db)
				if err != nil {
					return err
				}
				if _, err := mgr.All().Fetch(ctx); err != nil {
					return err
				}
			}
			return nil
		})
		b2Authors, err := book2.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, b2Authors.All(), []any{author1})
	})

	tc.RunCtx("PrefetchRelatedTests/test_onetoone_reverse_no_match", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var book *Book
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			books, err := BookObjects(db).PrefetchRelated("bookwithyear").Fetch(ctx)
			if err != nil {
				return err
			}
			book = books[0]
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			_, err := book.Bookwithyear(ctx, db)
			ormtest.AssertDoesNotExist(t, err)
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_onetoone_reverse_with_to_field_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := BioObjects(db).BulkCreate(ctx, []*Bio{
			{AuthorID: author1.Name},
			{AuthorID: author2.Name},
			{AuthorID: author3.Name},
		})
		ormtest.AssertNoError(t, err)
		authorsQS := AuthorObjects(db).Filter(orm.KV{"name__in": []any{author1.Name, author2.Name, author3.Name}}).PrefetchRelated("bio")
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			authors, err := authorsQS.Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range authors {
				bio, err := a.Bio(ctx, db)
				if err != nil {
					return err
				}
				ba, err := bio.Author(ctx, db)
				if err != nil {
					return err
				}
				if a.Name != ba.Name {
					return fmt.Errorf("expected %q, got %q", a.Name, ba.Name)
				}
			}
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_survives_clone", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			books, err := BookObjects(db).PrefetchRelated("first_time_authors").Exclude(orm.KV{"id": 1000}).Fetch(ctx)
			if err != nil {
				return err
			}
			for _, b := range books {
				mgr, err := b.FirstTimeAuthors(db)
				if err != nil {
					return err
				}
				if _, err := mgr.All().Fetch(ctx); err != nil {
					return err
				}
			}
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_len", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			books, err := BookObjects(db).PrefetchRelated("first_time_authors").Fetch(ctx)
			if err != nil {
				return err
			}
			_ = len(books)
			for _, b := range books {
				mgr, err := b.FirstTimeAuthors(db)
				if err != nil {
					return err
				}
				if _, err := mgr.All().Fetch(ctx); err != nil {
					return err
				}
			}
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_bool", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			books, err := BookObjects(db).PrefetchRelated("first_time_authors").Fetch(ctx)
			if err != nil {
				return err
			}
			_ = len(books) > 0
			for _, b := range books {
				mgr, err := b.FirstTimeAuthors(db)
				if err != nil {
					return err
				}
				if _, err := mgr.All().Fetch(ctx); err != nil {
					return err
				}
			}
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_count", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			books, err := BookObjects(db).PrefetchRelated("first_time_authors").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, b := range books {
				mgr, err := b.FirstTimeAuthors(db)
				if err != nil {
					return err
				}
				if _, err := mgr.Count(ctx); err != nil {
					return err
				}
			}
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_exists", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			books, err := BookObjects(db).PrefetchRelated("first_time_authors").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, b := range books {
				mgr, err := b.FirstTimeAuthors(db)
				if err != nil {
					return err
				}
				if _, err := mgr.Exists(ctx); err != nil {
					return err
				}
			}
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_in_and_prefetch_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		qs, err := BookObjects(db).PrefetchRelated("first_time_authors").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(qs[0], book1) {
			t.Fatalf("expected qs[0] == book1")
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_clear", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 5, func(ctx context.Context) error {
			withPrefetch := AuthorObjects(db).PrefetchRelated("books")
			withoutPrefetch := withPrefetch.PrefetchRelated(nil)
			authors, err := withoutPrefetch.Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range authors {
				mgr, err := a.Books(db)
				if err != nil {
					return err
				}
				if _, err := mgr.All().Fetch(ctx); err != nil {
					return err
				}
			}
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_m2m_then_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			authors, err := AuthorObjects(db).PrefetchRelated("books__read_by").Fetch(ctx)
			if err != nil {
				return err
			}
			var got [][][]string
			for _, a := range authors {
				bm, err := a.Books(db)
				if err != nil {
					return err
				}
				bs, err := bm.All().Fetch(ctx)
				if err != nil {
					return err
				}
				var ab [][]string
				for _, bRaw := range bs {
					b := bRaw.(*Book)
					rm, err := b.ReadBy(db)
					if err != nil {
						return err
					}
					rs, err := rm.All().Fetch(ctx)
					if err != nil {
						return err
					}
					var names []string
					for _, rRaw := range rs {
						names = append(names, rRaw.(*Reader).Name)
					}
					ab = append(ab, names)
				}
				got = append(got, ab)
			}
			want := [][][]string{
				{{"Amy"}, {"Belinda"}},
				{{"Amy"}},
				{{"Amy"}, nil},
				{{"Amy", "Belinda"}},
			}
			if fmt.Sprintf("%v", got) != fmt.Sprintf("%v", want) {
				return fmt.Errorf("got %v, want %v", got, want)
			}
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_overriding_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		for _, lookups := range [][]any{
			{"books", "books__read_by"},
			{"books__read_by", "books"},
		} {
			ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
				authors, err := AuthorObjects(db).PrefetchRelated(lookups...).Fetch(ctx)
				if err != nil {
					return err
				}
				var got [][][]string
				for _, a := range authors {
					bm, err := a.Books(db)
					if err != nil {
						return err
					}
					bs, err := bm.All().Fetch(ctx)
					if err != nil {
						return err
					}
					var ab [][]string
					for _, bRaw := range bs {
						b := bRaw.(*Book)
						rm, err := b.ReadBy(db)
						if err != nil {
							return err
						}
						rs, err := rm.All().Fetch(ctx)
						if err != nil {
							return err
						}
						var names []string
						for _, rRaw := range rs {
							names = append(names, rRaw.(*Reader).Name)
						}
						ab = append(ab, names)
					}
					got = append(got, ab)
				}
				want := [][][]string{
					{{"Amy"}, {"Belinda"}},
					{{"Amy"}},
					{{"Amy"}, nil},
					{{"Amy", "Belinda"}},
				}
				if fmt.Sprintf("%v", got) != fmt.Sprintf("%v", want) {
					return fmt.Errorf("got %v, want %v", got, want)
				}
				return nil
			})
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_get", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			author, err := AuthorObjects(db).PrefetchRelated("books__read_by").Get(ctx, orm.KV{"name": "Charlotte"})
			if err != nil {
				return err
			}
			bm, err := author.Books(db)
			if err != nil {
				return err
			}
			bs, err := bm.All().Fetch(ctx)
			if err != nil {
				return err
			}
			var got [][]string
			for _, bRaw := range bs {
				b := bRaw.(*Book)
				rm, err := b.ReadBy(db)
				if err != nil {
					return err
				}
				rs, err := rm.All().Fetch(ctx)
				if err != nil {
					return err
				}
				var names []string
				for _, rRaw := range rs {
					names = append(names, rRaw.(*Reader).Name)
				}
				got = append(got, names)
			}
			want := [][]string{{"Amy"}, {"Belinda"}}
			if fmt.Sprintf("%v", got) != fmt.Sprintf("%v", want) {
				return fmt.Errorf("got %v, want %v", got, want)
			}
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_foreign_key_then_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			authors, err := AuthorObjects(db).SelectRelated("first_book").PrefetchRelated("first_book__read_by").Fetch(ctx)
			if err != nil {
				return err
			}
			var got [][]string
			for _, a := range authors {
				fb, err := a.FirstBook(ctx, db)
				if err != nil {
					return err
				}
				rm, err := fb.ReadBy(db)
				if err != nil {
					return err
				}
				rs, err := rm.All().Fetch(ctx)
				if err != nil {
					return err
				}
				var names []string
				for _, rRaw := range rs {
					names = append(names, rRaw.(*Reader).Name)
				}
				got = append(got, names)
			}
			want := [][]string{{"Amy"}, {"Amy"}, {"Amy"}, {"Amy", "Belinda"}}
			if fmt.Sprintf("%v", got) != fmt.Sprintf("%v", want) {
				return fmt.Errorf("got %v, want %v", got, want)
			}
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_reverse_one_to_one_then_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		qs := AuthorObjects(db).PrefetchRelated("bio__books").SelectRelated("bio")
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			_, err := qs.All().Fetch(ctx)
			return err
		})
		_, err := BioObjects(db).Create(ctx, orm.KV{"author": author1})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			_, err := qs.All().Fetch(ctx)
			return err
		})
	})

	tc.RunCtx("PrefetchRelatedTests/test_attribute_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := ReaderObjects(db).PrefetchRelated("books_read__xyz").Fetch(ctx)
		want := "Cannot find 'xyz' on Book object, 'books_read__xyz' is an invalid parameter to prefetch_related()"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected error containing %q, got %v", want, err)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_invalid_final_lookup", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := BookObjects(db).PrefetchRelated("authors__name").Fetch(ctx)
		want := "'authors__name' does not resolve to an item that supports prefetching - this is an invalid parameter to prefetch_related()."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected error containing %q, got %v", want, err)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_prefetch_eq", func(t *testing.T, ctx context.Context, db *conn.DB) {
		p1 := orm.Prefetch("authors", AuthorObjects(db).All())
		p2 := orm.Prefetch("books", BookObjects(db).All())
		if !p1.Equal(p1) {
			t.Fatalf("expected p1.Equal(p1)")
		}
		if p1.Equal(p2) {
			t.Fatalf("expected !p1.Equal(p2)")
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_forward_m2m_to_attr_conflict", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := BookObjects(db).PrefetchRelated(orm.Prefetch("authors", AuthorObjects(db).All()).WithToAttr("authors")).Fetch(ctx)
		want := "to_attr=authors conflicts with a field on the Book model."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected error containing %q, got %v", want, err)
		}
		ba, err := book1.Authors(db)
		ormtest.AssertNoError(t, err)
		cnt, err := ba.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("expected 3 authors, got %d", cnt)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_reverse_m2m_to_attr_conflict", func(t *testing.T, ctx context.Context, db *conn.DB) {
		poems := BookObjects(db).Filter(orm.KV{"title": "Poems"})
		_, err := AuthorObjects(db).PrefetchRelated(orm.Prefetch("books", poems).WithToAttr("books")).Fetch(ctx)
		want := "to_attr=books conflicts with a field on the Author model."
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected error containing %q, got %v", want, err)
		}
		ab, err := author1.Books(db)
		ormtest.AssertNoError(t, err)
		cnt, err := ab.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected 2 books, got %d", cnt)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_m2m_then_reverse_fk_object_ids", func(t *testing.T, ctx context.Context, db *conn.DB) {
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			_, err := BookObjects(db).PrefetchRelated("authors__addresses").Fetch(ctx)
			return err
		})
		ormtest.AssertNoError(t, err)
		last := queries[len(queries)-1]
		assertWhereContains(t, last.SQL, "author_id")
		foundArg := false
		for _, a := range last.Args {
			if a == author1.Name {
				foundArg = true
			}
		}
		if !foundArg {
			t.Fatalf("expected author1.Name %q in args %v", author1.Name, last.Args)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_m2m_then_m2m_object_ids", func(t *testing.T, ctx context.Context, db *conn.DB) {
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			_, err := BookObjects(db).PrefetchRelated("authors__favorite_authors").Fetch(ctx)
			return err
		})
		ormtest.AssertNoError(t, err)
		last := queries[len(queries)-1]
		assertWhereContains(t, last.SQL, "author_id")
		foundArg := false
		for _, a := range last.Args {
			if a == author1.Name {
				foundArg = true
			}
		}
		if !foundArg {
			t.Fatalf("expected author1.Name %q in args %v", author1.Name, last.Args)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_m2m_then_reverse_one_to_one_object_ids", func(t *testing.T, ctx context.Context, db *conn.DB) {
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			_, err := BookObjects(db).PrefetchRelated("authors__authorwithage").Fetch(ctx)
			return err
		})
		ormtest.AssertNoError(t, err)
		last := queries[len(queries)-1]
		assertWhereContains(t, last.SQL, "author_id")
		foundArg := false
		for _, a := range last.Args {
			if fmt.Sprint(a) == fmt.Sprint(author1.ID) {
				foundArg = true
			}
		}
		if !foundArg {
			t.Fatalf("expected author1.ID %d in args %v", author1.ID, last.Args)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_filter_deferred", func(t *testing.T, ctx context.Context, db *conn.DB) {
		for _, rel := range []string{"authors", "first_time_authors"} {
			queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
				_, err := BookObjects(db).PrefetchRelated(rel).Fetch(ctx)
				return err
			})
			ormtest.AssertNoError(t, err)
			if len(queries) != 2 {
				t.Fatalf("%s: expected 2 queries, got %d", rel, len(queries))
			}
			if !strings.Contains(queries[1].SQL, " IN (") {
				t.Fatalf("%s: expected batched IN query, got %s", rel, queries[1].SQL)
			}
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_named_values_list", func(t *testing.T, ctx context.Context, db *conn.DB) {
		vals, err := AuthorObjects(db).PrefetchRelated("books").ValuesListFlat(ctx, "name")
		ormtest.AssertNoError(t, err)
		names := make([]string, len(vals))
		for i, v := range vals {
			names[i] = fmt.Sprint(v)
		}
		slices.Sort(names)
		want := []string{"Anne", "Charlotte", "Emily", "Jane"}
		if !slices.Equal(names, want) {
			t.Fatalf("got %v, want %v", names, want)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_m2m_prefetching_iterator_with_chunks", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var authors []*Author
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			for b, err := range BookObjects(db).PrefetchRelated("authors").Iterator(ctx, 2) {
				if err != nil {
					return err
				}
				mgr, err := b.Authors(db)
				if err != nil {
					return err
				}
				firstM, err := mgr.All().First(ctx)
				if err != nil {
					return err
				}
				authors = append(authors, firstM.(*Author))
			}
			return nil
		})
		ormtest.AssertModelsEqual(t, authors, []*Author{author1, author1, author3, author4})
	})

	tc.RunCtx("PrefetchRelatedTests/test_m2m_prefetching_iterator_without_chunks_error", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var gotErr error
		for _, err := range BookObjects(db).PrefetchRelated("authors").Iterator(ctx) {
			if err != nil {
				gotErr = err
				break
			}
		}
		if gotErr == nil || !strings.Contains(gotErr.Error(), "chunk_size must be provided") {
			t.Fatalf("expected chunk_size error, got %v", gotErr)
		}
	})

	tc.RunCtx("PrefetchRelatedTests/test_m2m_join_reuse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := FavoriteAuthorsObjects(db).BulkCreate(ctx, []*FavoriteAuthors{
			{AuthorID: author1.Name, LikesAuthorID: author3.Name, IsActive: true},
			{AuthorID: author1.Name, LikesAuthorID: author4.Name, IsActive: false},
			{AuthorID: author2.Name, LikesAuthorID: author3.Name, IsActive: true},
			{AuthorID: author2.Name, LikesAuthorID: author4.Name, IsActive: true},
		})
		ormtest.AssertNoError(t, err)

		var authors []*Author
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			authors, err = AuthorObjects(db).Filter(orm.KV{"pk__in": []any{author1.PK(), author2.PK()}}).PrefetchRelated(
				orm.Prefetch(
					"favorite_authors",
					AuthorObjects(db).Annotate(map[string]orm.Expression{
						"active_favorite": orm.F("likes_me__is_active"),
					}).Filter(orm.KV{"active_favorite": true}),
				).WithToAttr("active_favorite_authors"),
			).Fetch(ctx)
			return err
		})
		got0, _ := orm.PrefetchedAs[*Author](authors[0], "active_favorite_authors")
		ormtest.AssertModelsEqual(t, got0, []*Author{author3})
		got1, _ := orm.PrefetchedAs[*Author](authors[1], "active_favorite_authors")
		ormtest.AssertModelsEqual(t, got1, []*Author{author3, author4})
	})

	tc.RunCtx("PrefetchRelatedTests/test_prefetch_queryset_child_class", func(t *testing.T, ctx context.Context, db *conn.DB) {
		emp, err := SelfDirectedEmployeeObjects(db).Create(ctx, orm.KV{"name": "Foo"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, emp.SetFieldValue("boss_id", emp.ID))
		ormtest.AssertNoError(t, emp.Save(ctx, db))

		var retrieved *SelfDirectedEmployee
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			retrieved, err = SelfDirectedEmployeeObjects(db).PrefetchRelated(
				orm.Prefetch("boss", SelfDirectedEmployeeObjects(db).All()),
			).Get(ctx)
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			if !orm.Equal(retrieved, emp) {
				return fmt.Errorf("expected %v, got %v", emp, retrieved)
			}
			cachedBoss, ok := retrieved.State().GetCachedField("boss")
			if !ok {
				return fmt.Errorf("expected boss cached on SelfDirectedEmployee")
			}
			if _, isChild := cachedBoss.(*SelfDirectedEmployee); !isChild {
				return fmt.Errorf("expected cached boss to be *SelfDirectedEmployee, got %T", cachedBoss)
			}
			if !orm.Equal(cachedBoss.(orm.Model), retrieved) {
				return fmt.Errorf("expected boss==retrieved")
			}
			return nil
		})
	})
}


func TestRawQuerySetTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	book1, _, _, _, author1, author2, author3, _, _, _ := setupTestDataMixin(t, ctx, db)

	tc.RunCtx("RawQuerySetTests/test_basic", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var b1 *Book
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			q := fmt.Sprintf("SELECT * FROM prefetch_related_book WHERE id = %s", db.Operations().Placeholder(1))
			books, err := BookObjects(db).All().Raw(q, book1.ID).PrefetchRelated("authors").Fetch(ctx)
			if err != nil {
				return err
			}
			b1 = books[0]
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			mgr, err := b1.Authors(db)
			if err != nil {
				return err
			}
			ormtest.AssertQuerySetEqual(t, ctx, mgr.All(), []any{author1, author2, author3}, false)
			return nil
		})
	})

	tc.RunCtx("RawQuerySetTests/test_prefetch_before_raw", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var b1 *Book
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			q := fmt.Sprintf("SELECT * FROM prefetch_related_book WHERE id = %s", db.Operations().Placeholder(1))
			books, err := BookObjects(db).PrefetchRelated("authors").Raw(q, book1.ID).Fetch(ctx)
			if err != nil {
				return err
			}
			b1 = books[0]
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			mgr, err := b1.Authors(db)
			if err != nil {
				return err
			}
			ormtest.AssertQuerySetEqual(t, ctx, mgr.All(), []any{author1, author2, author3}, false)
			return nil
		})
	})

	tc.RunCtx("RawQuerySetTests/test_clear", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 5, func(ctx context.Context) error {
			withPrefetch := AuthorObjects(db).All().Raw("SELECT * FROM prefetch_related_author").PrefetchRelated("books")
			withoutPrefetch := withPrefetch.PrefetchRelated(nil)
			authors, err := withoutPrefetch.Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range authors {
				mgr, err := a.Books(db)
				if err != nil {
					return err
				}
				if _, err := mgr.All().Fetch(ctx); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

type traversedNode struct {
	obj      orm.Model
	children []traversedNode
}

func traverseQS(ctx context.Context, db *conn.DB, items any, paths [][]string) []traversedNode {
	var objs []orm.Model
	switch v := items.(type) {
	case []orm.Model:
		objs = v
	case []*Person:
		for _, x := range v {
			objs = append(objs, x)
		}
	case []*House:
		for _, x := range v {
			objs = append(objs, x)
		}
	case []*Room:
		for _, x := range v {
			objs = append(objs, x)
		}
	case []*TaggedItem:
		for _, x := range v {
			objs = append(objs, x)
		}
	case []*Bookmark:
		for _, x := range v {
			objs = append(objs, x)
		}
	case orm.Model:
		if v != nil {
			objs = []orm.Model{v}
		}
	}

	out := make([]traversedNode, 0, len(objs))
	for _, obj := range objs {
		var children []traversedNode
		for _, path := range paths {
			if len(path) == 0 {
				continue
			}
			attr := path[0]
			rest := path[1:]
			relItems := resolveTraverseAttr(ctx, db, obj, attr)
			if relItems != nil {
				children = append(children, traverseQS(ctx, db, relItems, [][]string{rest})...)
			}
		}
		out = append(out, traversedNode{obj: obj, children: children})
	}
	return out
}

func resolveTraverseAttr(ctx context.Context, db *conn.DB, obj orm.Model, attr string) any {
	if obj == nil {
		return nil
	}
	state := obj.State()
	if list, ok := state.Prefetched(attr); ok {
		return list
	}
	if single, ok := state.GetCachedField(attr); ok {
		if single == nil {
			return nil
		}
		return single
	}
	switch m := obj.(type) {
	case *Person:
		switch attr {
		case "houses":
			mgr, err := m.Houses(db)
			if err != nil {
				return nil
			}
			res, _ := mgr.All().Fetch(ctx)
			return res
		case "primary_house":
			h, _ := m.PrimaryHouse(ctx, db)
			if h == nil {
				return nil
			}
			return h
		case "all_houses":
			hs, _ := m.AllHouses(ctx, db)
			out := make([]orm.Model, len(hs))
			for i, h := range hs {
				out[i] = h
			}
			return out
		}
	case *House:
		switch attr {
		case "occupants":
			mgr, err := m.Occupants(db)
			if err != nil {
				return nil
			}
			res, _ := mgr.All().Fetch(ctx)
			return res
		case "rooms":
			mgr, err := m.Rooms(db)
			if err != nil {
				return nil
			}
			res, _ := mgr.All().Fetch(ctx)
			return res
		case "owner":
			o, _ := m.Owner(ctx, db)
			if o == nil {
				return nil
			}
			return o
		case "main_room":
			r, _ := m.MainRoom(ctx, db)
			if r == nil {
				return nil
			}
			return r
		}
	case *Room:
		switch attr {
		case "house":
			h, err := m.House(ctx, db)
			if err != nil || h == nil {
				return nil
			}
			return h
		case "main_room_of":
			h, err := m.MainRoomOf(ctx, db)
			if err != nil || h == nil {
				return nil
			}
			return h
		}
	case *TaggedItem:
		switch attr {
		case "content_object":
			co, err := m.ContentObject(ctx, db)
			if err != nil || co == nil {
				return nil
			}
			return co
		}
	case *Bookmark:
		switch attr {
		case "tags":
			tags, _ := m.Tags(ctx, db)
			out := make([]orm.Model, len(tags))
			for i, tg := range tags {
				out[i] = tg
			}
			return out
		case "favorite_tags":
			tags, _ := m.FavoriteTags(ctx, db)
			out := make([]orm.Model, len(tags))
			for i, tg := range tags {
				out[i] = tg
			}
			return out
		}
	}
	return nil
}

func assertTraversedEqual(t *testing.T, a, b []traversedNode) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("traversed len mismatch: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if !orm.Equal(a[i].obj, b[i].obj) {
			t.Fatalf("traversed node %d obj mismatch: %v vs %v", i, a[i].obj, b[i].obj)
		}
		assertTraversedEqual(t, a[i].children, b[i].children)
	}
}

func TestCustomPrefetchTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	person1, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Joe"})
	ormtest.AssertNoError(t, err)
	person2, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Mary"})
	ormtest.AssertNoError(t, err)

	house1, err := HouseObjects(db).Create(ctx, orm.KV{"name": "House 1", "address": "123 Main St", "owner": person1})
	ormtest.AssertNoError(t, err)
	room1_1, err := RoomObjects(db).Create(ctx, orm.KV{"name": "Dining room", "house": house1})
	ormtest.AssertNoError(t, err)
	room1_2, err := RoomObjects(db).Create(ctx, orm.KV{"name": "Lounge", "house": house1})
	ormtest.AssertNoError(t, err)
	_, err = RoomObjects(db).Create(ctx, orm.KV{"name": "Kitchen", "house": house1})
	ormtest.AssertNoError(t, err)
	house1.SetMainRoom(room1_1)
	ormtest.AssertNoError(t, house1.Save(ctx, db))
	p1h, err := person1.Houses(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, p1h.Add(ctx, house1))

	house2, err := HouseObjects(db).Create(ctx, orm.KV{"name": "House 2", "address": "45 Side St", "owner": person1})
	ormtest.AssertNoError(t, err)
	room2_1, err := RoomObjects(db).Create(ctx, orm.KV{"name": "Dining room", "house": house2})
	ormtest.AssertNoError(t, err)
	_, err = RoomObjects(db).Create(ctx, orm.KV{"name": "Lounge", "house": house2})
	ormtest.AssertNoError(t, err)
	_, err = RoomObjects(db).Create(ctx, orm.KV{"name": "Kitchen", "house": house2})
	ormtest.AssertNoError(t, err)
	house2.SetMainRoom(room2_1)
	ormtest.AssertNoError(t, house2.Save(ctx, db))
	ormtest.AssertNoError(t, p1h.Add(ctx, house2))

	house3, err := HouseObjects(db).Create(ctx, orm.KV{"name": "House 3", "address": "6 Downing St", "owner": person2})
	ormtest.AssertNoError(t, err)
	room3_1, err := RoomObjects(db).Create(ctx, orm.KV{"name": "Dining room", "house": house3})
	ormtest.AssertNoError(t, err)
	_, err = RoomObjects(db).Create(ctx, orm.KV{"name": "Lounge", "house": house3})
	ormtest.AssertNoError(t, err)
	_, err = RoomObjects(db).Create(ctx, orm.KV{"name": "Kitchen", "house": house3})
	ormtest.AssertNoError(t, err)
	house3.SetMainRoom(room3_1)
	ormtest.AssertNoError(t, house3.Save(ctx, db))
	p2h, err := person2.Houses(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, p2h.Add(ctx, house3))

	house4, err := HouseObjects(db).Create(ctx, orm.KV{"name": "house 4", "address": "7 Regents St", "owner": person2})
	ormtest.AssertNoError(t, err)
	room4_1, err := RoomObjects(db).Create(ctx, orm.KV{"name": "Dining room", "house": house4})
	ormtest.AssertNoError(t, err)
	_, err = RoomObjects(db).Create(ctx, orm.KV{"name": "Lounge", "house": house4})
	ormtest.AssertNoError(t, err)
	_, err = RoomObjects(db).Create(ctx, orm.KV{"name": "Kitchen", "house": house4})
	ormtest.AssertNoError(t, err)
	house4.SetMainRoom(room4_1)
	ormtest.AssertNoError(t, house4.Save(ctx, db))
	ormtest.AssertNoError(t, p2h.Add(ctx, house4))

	tc.RunCtx("CustomPrefetchTests/test_traverse_qs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ps, err := PersonObjects(db).PrefetchRelated("houses").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var normal [][]orm.Model
		for _, p := range ps {
			hm, err := p.Houses(db)
			ormtest.AssertNoError(t, err)
			hs, err := hm.All().Fetch(ctx)
			ormtest.AssertNoError(t, err)
			normal = append(normal, hs)
		}
		trav := traverseQS(ctx, db, ps, [][]string{{"houses"}})
		for i, node := range trav {
			var got []orm.Model
			for _, ch := range node.children {
				got = append(got, ch.obj)
			}
			ormtest.AssertModelsEqual(t, got, normal[i])
		}
	})

	tc.RunCtx("CustomPrefetchTests/test_ambiguous", func(t *testing.T, ctx context.Context, db *conn.DB) {
		want1 := "'houses' lookup was already seen with a different queryset. You may need to adjust the ordering of your lookups."
		_, err := PersonObjects(db).PrefetchRelated("houses__rooms", orm.Prefetch("houses", HouseObjects(db).All())).Fetch(ctx)
		if err == nil || !strings.Contains(err.Error(), want1) {
			t.Fatalf("expected error containing %q, got %v", want1, err)
		}

		want2 := "Cannot find 'houses_lst' on Person object, 'houses_lst__rooms' is an invalid parameter to prefetch_related()"
		_, err = PersonObjects(db).PrefetchRelated("houses_lst__rooms", orm.Prefetch("houses", HouseObjects(db).All()).WithToAttr("houses_lst")).Fetch(ctx)
		if err == nil || !strings.Contains(err.Error(), want2) {
			t.Fatalf("expected error containing %q, got %v", want2, err)
		}

		ps1, err := PersonObjects(db).PrefetchRelated("houses__rooms", "houses").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		_ = traverseQS(ctx, db, ps1, [][]string{{"houses", "rooms"}})

		ps2, err := PersonObjects(db).PrefetchRelated("houses__rooms", orm.Prefetch("houses", HouseObjects(db).All()).WithToAttr("houses_lst")).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		_ = traverseQS(ctx, db, ps2, [][]string{{"houses", "rooms"}})
	})

	tc.RunCtx("CustomPrefetchTests/test_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var lst1, lst2 []traversedNode
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated("houses").Fetch(ctx)
			if err != nil {
				return err
			}
			lst1 = traverseQS(ctx, db, ps, [][]string{{"houses"}})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated(orm.Prefetch("houses")).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, ps, [][]string{{"houses"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated(orm.Prefetch("houses").WithToAttr("houses_lst")).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, ps, [][]string{{"houses_lst"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
	})

	tc.RunCtx("CustomPrefetchTests/test_reverse_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var lst1, lst2 []traversedNode
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			hs, err := HouseObjects(db).PrefetchRelated("occupants").Fetch(ctx)
			if err != nil {
				return err
			}
			lst1 = traverseQS(ctx, db, hs, [][]string{{"occupants"}})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			hs, err := HouseObjects(db).PrefetchRelated(orm.Prefetch("occupants")).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, hs, [][]string{{"occupants"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			hs, err := HouseObjects(db).PrefetchRelated(orm.Prefetch("occupants").WithToAttr("occupants_lst")).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, hs, [][]string{{"occupants_lst"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
	})

	tc.RunCtx("CustomPrefetchTests/test_m2m_through_fk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var lst1, lst2 []traversedNode
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			rs, err := RoomObjects(db).PrefetchRelated("house__occupants").Fetch(ctx)
			if err != nil {
				return err
			}
			lst1 = traverseQS(ctx, db, rs, [][]string{{"house", "occupants"}})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			rs, err := RoomObjects(db).PrefetchRelated(orm.Prefetch("house__occupants")).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, rs, [][]string{{"house", "occupants"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			rs, err := RoomObjects(db).PrefetchRelated(orm.Prefetch("house__occupants").WithToAttr("occupants_lst")).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, rs, [][]string{{"house", "occupants_lst"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
	})

	tc.RunCtx("CustomPrefetchTests/test_m2m_through_gfk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ctHouse, err := orm.GetOrCreateContentTypeForModel(ctx, db, HouseMeta)
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "houses", "content_type": ctHouse, "object_id": house1.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "houses", "content_type": ctHouse, "object_id": house2.ID})
		ormtest.AssertNoError(t, err)

		var lst1, lst2 []traversedNode
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			tis, err := TaggedItemObjects(db).Filter(orm.KV{"tag": "houses"}).PrefetchRelated("content_object__rooms").Fetch(ctx)
			if err != nil {
				return err
			}
			lst1 = traverseQS(ctx, db, tis, [][]string{{"content_object", "rooms"}})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			tis, err := TaggedItemObjects(db).PrefetchRelated(
				orm.Prefetch("content_object"),
				orm.Prefetch("content_object__rooms").WithToAttr("rooms_lst"),
			).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, tis, [][]string{{"content_object", "rooms_lst"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
	})

	tc.RunCtx("CustomPrefetchTests/test_o2m_through_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var lst1, lst2 []traversedNode
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated("houses", "houses__rooms").Fetch(ctx)
			if err != nil {
				return err
			}
			lst1 = traverseQS(ctx, db, ps, [][]string{{"houses", "rooms"}})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated(orm.Prefetch("houses"), "houses__rooms").Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, ps, [][]string{{"houses", "rooms"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated(orm.Prefetch("houses"), orm.Prefetch("houses__rooms")).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, ps, [][]string{{"houses", "rooms"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated(orm.Prefetch("houses").WithToAttr("houses_lst"), "houses_lst__rooms").Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, ps, [][]string{{"houses_lst", "rooms"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated(
				orm.Prefetch("houses").WithToAttr("houses_lst"),
				orm.Prefetch("houses_lst__rooms").WithToAttr("rooms_lst"),
			).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, ps, [][]string{{"houses_lst", "rooms_lst"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
	})

	tc.RunCtx("CustomPrefetchTests/test_generic_rel", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ctBookmark, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookmarkMeta)
		ormtest.AssertNoError(t, err)
		bm, err := BookmarkObjects(db).Create(ctx, orm.KV{"url": "http://www.djangoproject.com/"})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"content_type": ctBookmark, "object_id": bm.ID, "tag": "django"})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"content_type": ctBookmark, "object_id": bm.ID, "favorite_ct": ctBookmark, "favorite_fkey": fmt.Sprint(bm.ID), "tag": "python"})
		ormtest.AssertNoError(t, err)

		var lst1, lst2 []traversedNode
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			bms, err := BookmarkObjects(db).PrefetchRelated("tags", "tags__content_object", "favorite_tags").Fetch(ctx)
			if err != nil {
				return err
			}
			lst1 = traverseQS(ctx, db, bms, [][]string{{"tags", "content_object"}, {"favorite_tags"}})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			bms, err := BookmarkObjects(db).PrefetchRelated(
				orm.Prefetch("tags").WithToAttr("tags_lst"),
				orm.Prefetch("tags_lst__content_object"),
				orm.Prefetch("favorite_tags"),
			).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, bms, [][]string{{"tags_lst", "content_object"}, {"favorite_tags"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
	})

	tc.RunCtx("CustomPrefetchTests/test_traverse_single_item_property", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var lst1, lst2 []traversedNode
		ormtest.AssertNumQueriesCtx(t, ctx, db, 5, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated("houses__rooms", "primary_house__occupants__houses").Fetch(ctx)
			if err != nil {
				return err
			}
			lst1 = traverseQS(ctx, db, ps, [][]string{{"primary_house", "occupants", "houses"}})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 5, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated(
				"houses__rooms",
				orm.Prefetch("primary_house__occupants").WithToAttr("occupants_lst"),
				"primary_house__occupants_lst__houses",
			).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, ps, [][]string{{"primary_house", "occupants_lst", "houses"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
	})

	tc.RunCtx("CustomPrefetchTests/test_traverse_multiple_items_property", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var lst1, lst2 []traversedNode
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated("houses", "all_houses__occupants__houses").Fetch(ctx)
			if err != nil {
				return err
			}
			lst1 = traverseQS(ctx, db, ps, [][]string{{"all_houses", "occupants", "houses"}})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated(
				"houses",
				orm.Prefetch("all_houses__occupants").WithToAttr("occupants_lst"),
				"all_houses__occupants_lst__houses",
			).Fetch(ctx)
			if err != nil {
				return err
			}
			lst2 = traverseQS(ctx, db, ps, [][]string{{"all_houses", "occupants_lst", "houses"}})
			return nil
		})
		assertTraversedEqual(t, lst1, lst2)
	})

	tc.RunCtx("CustomPrefetchTests/test_custom_qs", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var lst1, lst2 []*Person
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			lst1, err = PersonObjects(db).PrefetchRelated("houses").Fetch(ctx)
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			lst2, err = PersonObjects(db).PrefetchRelated(orm.Prefetch("houses", HouseObjects(db).All()).WithToAttr("houses_lst")).Fetch(ctx)
			return err
		})
		assertTraversedEqual(t, traverseQS(ctx, db, lst1, [][]string{{"houses"}}), traverseQS(ctx, db, lst2, [][]string{{"houses_lst"}}))

		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			lst2, err = PersonObjects(db).PrefetchRelated(orm.Prefetch("houses", HouseObjects(db).Filter(orm.KV{"pk__in": []any{house1.PK(), house3.PK()}})).WithToAttr("houses_lst")).Fetch(ctx)
			return err
		})
		got0, _ := orm.PrefetchedAs[*House](lst2[0], "houses_lst")
		ormtest.AssertModelsEqual(t, got0, []*House{house1})
		got1, _ := orm.PrefetchedAs[*House](lst2[1], "houses_lst")
		ormtest.AssertModelsEqual(t, got1, []*House{house3})

		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			lst1, err = PersonObjects(db).PrefetchRelated("houses__rooms").Fetch(ctx)
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			lst2, err = PersonObjects(db).PrefetchRelated(orm.Prefetch("houses__rooms", RoomObjects(db).All()).WithToAttr("rooms_lst")).Fetch(ctx)
			return err
		})
		assertTraversedEqual(t, traverseQS(ctx, db, lst1, [][]string{{"houses", "rooms"}}), traverseQS(ctx, db, lst2, [][]string{{"houses", "rooms_lst"}}))

		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			lst1, err = PersonObjects(db).PrefetchRelated("houses__owner").Fetch(ctx)
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			lst2, err = PersonObjects(db).PrefetchRelated(orm.Prefetch("houses", HouseObjects(db).SelectRelated("owner"))).Fetch(ctx)
			return err
		})
		assertTraversedEqual(t, traverseQS(ctx, db, lst1, [][]string{{"houses", "owner"}}), traverseQS(ctx, db, lst2, [][]string{{"houses", "owner"}}))

		innerRoomsQS := RoomObjects(db).Filter(orm.KV{"pk__in": []any{room1_1.PK(), room1_2.PK()}})
		housesQSPrf := HouseObjects(db).PrefetchRelated(orm.Prefetch("rooms", innerRoomsQS).WithToAttr("rooms_lst"))
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			var err error
			lst2, err = PersonObjects(db).PrefetchRelated(
				orm.Prefetch("houses", housesQSPrf.Filter(orm.KV{"pk": house1.PK()})).WithToAttr("houses_lst"),
				orm.Prefetch("houses_lst__rooms_lst__main_room_of"),
			).Fetch(ctx)
			return err
		})
		p0Houses, _ := orm.PrefetchedAs[*House](lst2[0], "houses_lst")
		p0Rooms, _ := orm.PrefetchedAs[*Room](p0Houses[0], "rooms_lst")
		ormtest.AssertModelsEqual(t, p0Rooms, []*Room{room1_1, room1_2})
		mro, err := p0Rooms[0].MainRoomOf(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(mro, house1) {
			t.Fatalf("expected house1, got %v", mro)
		}
		p1Houses, _ := orm.PrefetchedAs[*House](lst2[1], "houses_lst")
		if len(p1Houses) != 0 {
			t.Fatalf("expected 0 houses for person2, got %d", len(p1Houses))
		}

		// ForwardManyToOneDescriptor
		housesSR := HouseObjects(db).SelectRelated("owner")
		var t1Nodes, t2Nodes []traversedNode
		ormtest.AssertNumQueriesCtx(t, ctx, db, 6, func(ctx context.Context) error {
			rs, err := RoomObjects(db).PrefetchRelated("house").Fetch(ctx)
			if err != nil {
				return err
			}
			t1Nodes = traverseQS(ctx, db, rs, [][]string{{"house", "owner"}})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			rs, err := RoomObjects(db).PrefetchRelated(orm.Prefetch("house", housesSR)).Fetch(ctx)
			if err != nil {
				return err
			}
			t2Nodes = traverseQS(ctx, db, rs, [][]string{{"house", "owner"}})
			return nil
		})
		assertTraversedEqual(t, t1Nodes, t2Nodes)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			rs, err := RoomObjects(db).PrefetchRelated(orm.Prefetch("house", housesSR).WithToAttr("house_attr")).Fetch(ctx)
			if err != nil {
				return err
			}
			t2Nodes = traverseQS(ctx, db, rs, [][]string{{"house_attr", "owner"}})
			return nil
		})
		assertTraversedEqual(t, t1Nodes, t2Nodes)

		roomMiss, err := RoomObjects(db).PrefetchRelated(orm.Prefetch("house", housesSR.Filter(orm.KV{"address": "DoesNotExist"}))).First(ctx)
		ormtest.AssertNoError(t, err)
		if cachedH, ok := roomMiss.State().GetCachedField("house"); !ok || cachedH != nil {
			t.Fatalf("expected cached nil house, got (%v, %v)", cachedH, ok)
		}
		roomMissAttr, err := RoomObjects(db).PrefetchRelated(orm.Prefetch("house", housesSR.Filter(orm.KV{"address": "DoesNotExist"})).WithToAttr("house_attr")).First(ctx)
		ormtest.AssertNoError(t, err)
		if cachedHA, ok := roomMissAttr.State().GetCachedField("house_attr"); !ok || cachedHA != nil {
			t.Fatalf("expected nil house_attr, got (%v, %v)", cachedHA, ok)
		}

		roomsOnly := RoomObjects(db).PrefetchRelated(orm.Prefetch("house", HouseObjects(db).Only("name")))
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			rFirst, err := roomsOnly.First(ctx)
			if err != nil {
				return err
			}
			h, err := rFirst.House(ctx, db)
			if err != nil {
				return err
			}
			if h.State().IsDeferred("name") {
				return fmt.Errorf("expected name not deferred")
			}
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			rFirst, err := roomsOnly.First(ctx)
			if err != nil {
				return err
			}
			h, err := rFirst.House(ctx, db)
			if err != nil {
				return err
			}
			if !h.State().IsDeferred("address") {
				return fmt.Errorf("expected address deferred")
			}
			return h.RefreshFromDB(ctx, db, orm.WithRefreshFields("address"))
		})

		// ReverseOneToOneDescriptor
		ormtest.AssertNumQueriesCtx(t, ctx, db, 6, func(ctx context.Context) error {
			rs, err := RoomObjects(db).PrefetchRelated("main_room_of").Fetch(ctx)
			if err != nil {
				return err
			}
			t1Nodes = traverseQS(ctx, db, rs, [][]string{{"main_room_of", "owner"}})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			rs, err := RoomObjects(db).PrefetchRelated(orm.Prefetch("main_room_of", housesSR)).Fetch(ctx)
			if err != nil {
				return err
			}
			t2Nodes = traverseQS(ctx, db, rs, [][]string{{"main_room_of", "owner"}})
			return nil
		})
		assertTraversedEqual(t, t1Nodes, t2Nodes)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			rs, err := RoomObjects(db).PrefetchRelated(orm.Prefetch("main_room_of", housesSR).WithToAttr("main_room_of_attr")).Fetch(ctx)
			if err != nil {
				return err
			}
			t2Nodes = traverseQS(ctx, db, rs, [][]string{{"main_room_of_attr", "owner"}})
			return nil
		})
		assertTraversedEqual(t, t1Nodes, t2Nodes)

		roomO2O, err := RoomObjects(db).Filter(orm.KV{"main_room_of__isnull": false}).PrefetchRelated(orm.Prefetch("main_room_of", housesSR.Filter(orm.KV{"address": "DoesNotExist"}))).First(ctx)
		ormtest.AssertNoError(t, err)
		_, err = roomO2O.MainRoomOf(ctx, db)
		ormtest.AssertDoesNotExist(t, err)

		roomO2OAttr, err := RoomObjects(db).Filter(orm.KV{"main_room_of__isnull": false}).PrefetchRelated(orm.Prefetch("main_room_of", housesSR.Filter(orm.KV{"address": "DoesNotExist"})).WithToAttr("main_room_of_attr")).First(ctx)
		ormtest.AssertNoError(t, err)
		if cachedMRO, ok := roomO2OAttr.State().GetCachedField("main_room_of_attr"); !ok || cachedMRO != nil {
			t.Fatalf("expected nil main_room_of_attr, got (%v, %v)", cachedMRO, ok)
		}

		p1Custom, err := PersonObjects(db).PrefetchRelated(orm.Prefetch("houses", HouseObjects(db).Filter(orm.KV{"name": "House 1"}))).Get(ctx, orm.KV{"pk": person1.PK()})
		ormtest.AssertNoError(t, err)
		p1HM, err := p1Custom.Houses(db)
		ormtest.AssertNoError(t, err)
		l1, err := p1HM.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		l2, err := p1HM.All().All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, l1, l2)
	})

	tc.RunCtx("CustomPrefetchTests/test_nested_prefetch_related_are_not_overwritten", func(t *testing.T, ctx context.Context, db *conn.DB) {
		houses2 := HouseObjects(db).PrefetchRelated(orm.Prefetch("rooms"))
		persons := PersonObjects(db).PrefetchRelated(orm.Prefetch("houses", houses2))
		houses, err := HouseObjects(db).PrefetchRelated(orm.Prefetch("occupants", persons)).Fetch(ctx)
		ormtest.AssertNoError(t, err)

		occM, err := houses[0].Occupants(db)
		ormtest.AssertNoError(t, err)
		occs, err := occM.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		hm, err := occs[0].(*Person).Houses(db)
		ormtest.AssertNoError(t, err)
		hs, err := hm.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		rm, err := hs[1].(*House).Rooms(db)
		ormtest.AssertNoError(t, err)
		rs, err := rm.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(rs[0], room2_1) {
			t.Fatalf("expected room2_1, got %v", rs[0])
		}
	})

	tc.RunCtx("CustomPrefetchTests/test_nested_prefetch_related_with_duplicate_prefetcher", func(t *testing.T, ctx context.Context, db *conn.DB) {
		occupants := PersonObjects(db).PrefetchRelated(
			orm.Prefetch("houses").WithToAttr("some_attr_name"),
			orm.Prefetch("houses", HouseObjects(db).PrefetchRelated("main_room")),
		)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 5, func(ctx context.Context) error {
			hs, err := HouseObjects(db).PrefetchRelated(orm.Prefetch("occupants", occupants)).Fetch(ctx)
			if err != nil {
				return err
			}
			_ = traverseQS(ctx, db, hs, [][]string{{"occupants", "houses", "main_room"}})
			return nil
		})
	})

	tc.RunCtx("CustomPrefetchTests/test_nested_prefetch_related_with_duplicate_prefetch_and_depth", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var mainRoom *House
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated(
				orm.Prefetch("houses__main_room", RoomObjects(db).Filter(orm.KV{"name": "Dining room"})).WithToAttr("dining_room"),
				"houses__main_room",
			).Fetch(ctx)
			if err != nil {
				return err
			}
			hm, _ := ps[0].Houses(db)
			hs, _ := hm.All().Fetch(ctx)
			mainRoom = hs[0].(*House)
			return nil
		})

		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated(
				"houses__main_room",
				orm.Prefetch("houses__main_room", RoomObjects(db).Filter(orm.KV{"name": "Dining room"})).WithToAttr("dining_room"),
			).Fetch(ctx)
			if err != nil {
				return err
			}
			hm, _ := ps[0].Houses(db)
			hs, _ := hm.All().Fetch(ctx)
			mainRoom = hs[0].(*House)
			return nil
		})

		mr, err := mainRoom.MainRoom(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(mr, room1_1) {
			t.Fatalf("expected room1_1, got %v", mr)
		}
	})

	tc.RunCtx("CustomPrefetchTests/test_values_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		want := "Prefetch querysets cannot use raw(), values(), and values_list()."
		s1 := orm.Prefetch("houses", HouseObjects(db).ValuesQuery("pk"))
		if s1.Err == nil || !strings.Contains(s1.Err.Error(), want) {
			t.Fatalf("expected %q, got %v", want, s1.Err)
		}
		s2 := orm.Prefetch("houses", HouseObjects(db).ValuesListQuery("pk"))
		if s2.Err == nil || !strings.Contains(s2.Err.Error(), want) {
			t.Fatalf("expected %q, got %v", want, s2.Err)
		}
	})

	tc.RunCtx("CustomPrefetchTests/test_raw_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		want := "Prefetch querysets cannot use raw(), values(), and values_list()."
		s := orm.Prefetch("houses", HouseObjects(db).All().Raw("select pk from house"))
		if s.Err == nil || !strings.Contains(s.Err.Error(), want) {
			t.Fatalf("expected %q, got %v", want, s.Err)
		}
	})

	tc.RunCtx("CustomPrefetchTests/test_to_attr_doesnt_cache_through_attr_as_list", func(t *testing.T, ctx context.Context, db *conn.DB) {
		h, err := HouseObjects(db).PrefetchRelated(orm.Prefetch("rooms", RoomObjects(db).All()).WithToAttr("to_rooms")).Get(ctx, orm.KV{"pk": house3.PK()})
		ormtest.AssertNoError(t, err)
		rm, err := h.Rooms(db)
		ormtest.AssertNoError(t, err)
		if rm.All() == nil {
			t.Fatal("expected non-nil QuerySet")
		}
		if _, cached := h.State().Prefetched("rooms"); cached {
			t.Fatal("expected rooms not to be cached under 'rooms' when to_attr='to_rooms'")
		}
	})

	tc.RunCtx("CustomPrefetchTests/test_to_attr_cached_property", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ps, err := PersonObjects(db).PrefetchRelated(orm.Prefetch("houses", HouseObjects(db).All()).WithToAttr("cached_all_houses")).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for _, p := range ps {
			allHouses, err := HouseObjects(db).Filter(orm.KV{"occupants": p}).Fetch(ctx)
			ormtest.AssertNoError(t, err)
			ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
				got, ok := orm.PrefetchedAs[*House](p, "cached_all_houses")
				if !ok {
					return fmt.Errorf("expected cached_all_houses")
				}
				ormtest.AssertModelsEqual(t, got, allHouses)
				return nil
			})
		}
	})

	tc.RunCtx("CustomPrefetchTests/test_filter_deferred", func(t *testing.T, ctx context.Context, db *conn.DB) {
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			_, err := HouseObjects(db).PrefetchRelated(orm.Prefetch("occupants", PersonObjects(db).All())).Fetch(ctx)
			return err
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 2 || !strings.Contains(queries[1].SQL, " IN (") {
			t.Fatalf("expected 2 batched queries, got %+v", queries)
		}
	})
}
