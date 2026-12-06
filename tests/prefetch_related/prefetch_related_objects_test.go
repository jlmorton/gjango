package prefetch_related

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestPrefetchRelatedObjectsTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	book1, err := BookObjects(db).Create(ctx, orm.KV{"title": "Poems"})
	ormtest.AssertNoError(t, err)
	book2, err := BookObjects(db).Create(ctx, orm.KV{"title": "Jane Eyre"})
	ormtest.AssertNoError(t, err)
	book3, err := BookObjects(db).Create(ctx, orm.KV{"title": "Wuthering Heights"})
	ormtest.AssertNoError(t, err)
	book4, err := BookObjects(db).Create(ctx, orm.KV{"title": "Sense and Sensibility"})
	ormtest.AssertNoError(t, err)

	author1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Charlotte", "first_book": book1})
	ormtest.AssertNoError(t, err)
	author2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Anne", "first_book": book1})
	ormtest.AssertNoError(t, err)
	author3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Emily", "first_book": book1})
	ormtest.AssertNoError(t, err)
	author4, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Jane", "first_book": book4})
	ormtest.AssertNoError(t, err)

	b1Authors, err := book1.Authors(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, b1Authors.Add(ctx, author1, author2, author3))
	b2Authors, err := book2.Authors(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, b2Authors.Add(ctx, author1))
	b3Authors, err := book3.Authors(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, b3Authors.Add(ctx, author3))
	b4Authors, err := book4.Authors(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, b4Authors.Add(ctx, author4))

	reader1, err := ReaderObjects(db).Create(ctx, orm.KV{"name": "Amy"})
	ormtest.AssertNoError(t, err)
	reader2, err := ReaderObjects(db).Create(ctx, orm.KV{"name": "Belinda"})
	ormtest.AssertNoError(t, err)
	r1Books, err := reader1.BooksRead(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, r1Books.Add(ctx, book1, book4))
	r2Books, err := reader2.BooksRead(db)
	ormtest.AssertNoError(t, err)
	ormtest.AssertNoError(t, r2Books.Add(ctx, book2, book4))

	house1, err := HouseObjects(db).Create(ctx, orm.KV{"name": "b1", "address": "1"})
	ormtest.AssertNoError(t, err)
	house2, err := HouseObjects(db).Create(ctx, orm.KV{"name": "b2", "address": "2"})
	ormtest.AssertNoError(t, err)

	room1, err := RoomObjects(db).Create(ctx, orm.KV{"name": "a1", "house": house1})
	ormtest.AssertNoError(t, err)
	room2, err := RoomObjects(db).Create(ctx, orm.KV{"name": "a2", "house": house2})
	ormtest.AssertNoError(t, err)

	house1.SetMainRoom(room1)
	ormtest.AssertNoError(t, house1.Save(ctx, db))
	house2.SetMainRoom(room2)
	ormtest.AssertNoError(t, house2.Save(ctx, db))

	tc.RunCtx("PrefetchRelatedObjectsTests/test_unknown", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b1, err := BookObjects(db).Get(ctx, orm.KV{"id": book1.ID})
		ormtest.AssertNoError(t, err)
		err = orm.PrefetchRelatedObjects(ctx, db, []orm.Model{b1}, "unknown_attribute")
		if err == nil || !strings.Contains(err.Error(), "Cannot find 'unknown_attribute' on Book object") {
			t.Fatalf("expected AttributeError/FieldError for unknown_attribute, got %v", err)
		}
	})

	tc.RunCtx("PrefetchRelatedObjectsTests/test_m2m_forward", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b1, err := BookObjects(db).Get(ctx, orm.KV{"id": book1.ID})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, []orm.Model{b1}, "authors")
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

	tc.RunCtx("PrefetchRelatedObjectsTests/test_m2m_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		a1, err := AuthorObjects(db).Get(ctx, orm.KV{"id": author1.ID})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, []orm.Model{a1}, "books")
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			mgr, err := a1.Books(db)
			if err != nil {
				return err
			}
			ormtest.AssertQuerySetEqual(t, ctx, mgr.All(), []any{book1, book2}, false)
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedObjectsTests/test_foreignkey_forward", func(t *testing.T, ctx context.Context, db *conn.DB) {
		authors, err := AuthorObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		models := make([]orm.Model, len(authors))
		for i, a := range authors {
			models[i] = a
		}
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, models, "first_book")
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		if strings.Contains(queries[0].SQL, "ORDER BY") {
			t.Fatalf("unexpected ORDER BY in SQL: %s", queries[0].SQL)
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			for _, a := range authors {
				if _, err := a.FirstBook(ctx, db); err != nil {
					return err
				}
			}
			return nil
		})

		authors, err = AuthorObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for i, a := range authors {
			models[i] = a
		}
		queries, err = ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, models, orm.Prefetch("first_book", BookObjects(db).OrderBy("-title")))
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 {
			t.Fatalf("expected 1 query, got %d", len(queries))
		}
		if strings.Contains(queries[0].SQL, "ORDER BY") {
			t.Fatalf("unexpected ORDER BY in SQL: %s", queries[0].SQL)
		}
	})

	tc.RunCtx("PrefetchRelatedObjectsTests/test_foreignkey_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		books, err := BookObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		models := make([]orm.Model, len(books))
		for i, b := range books {
			models[i] = b
		}
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, models, "first_time_authors")
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "ORDER BY") {
			t.Fatalf("expected 1 query with ORDER BY, got %+v", queries)
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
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

		books, err = BookObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for i, b := range books {
			models[i] = b
		}
		queries, err = ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, models, orm.Prefetch("first_time_authors", AuthorObjects(db).OrderBy("-name")))
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 || !strings.Contains(queries[0].SQL, "ORDER BY") {
			t.Fatalf("expected 1 query with ORDER BY, got %+v", queries)
		}
	})

	tc.RunCtx("PrefetchRelatedObjectsTests/test_one_to_one_forward", func(t *testing.T, ctx context.Context, db *conn.DB) {
		houses, err := HouseObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		models := make([]orm.Model, len(houses))
		for i, h := range houses {
			models[i] = h
		}
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, models, "main_room")
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 || strings.Contains(queries[0].SQL, "ORDER BY") {
			t.Fatalf("expected 1 query without ORDER BY, got %+v", queries)
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			for _, h := range houses {
				if _, err := h.MainRoom(ctx, db); err != nil {
					return err
				}
			}
			return nil
		})

		houses, err = HouseObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for i, h := range houses {
			models[i] = h
		}
		queries, err = ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, models, orm.Prefetch("main_room", RoomObjects(db).OrderBy("-name")))
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 || strings.Contains(queries[0].SQL, "ORDER BY") {
			t.Fatalf("expected 1 query without ORDER BY, got %+v", queries)
		}
	})

	tc.RunCtx("PrefetchRelatedObjectsTests/test_one_to_one_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rooms, err := RoomObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		models := make([]orm.Model, len(rooms))
		for i, r := range rooms {
			models[i] = r
		}
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, models, "main_room_of")
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 || strings.Contains(queries[0].SQL, "ORDER BY") {
			t.Fatalf("expected 1 query without ORDER BY, got %+v", queries)
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			for _, r := range rooms {
				if _, err := r.MainRoomOf(ctx, db); err != nil {
					return err
				}
			}
			return nil
		})

		rooms, err = RoomObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		for i, r := range rooms {
			models[i] = r
		}
		queries, err = ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, models, orm.Prefetch("main_room_of", HouseObjects(db).OrderBy("-name")))
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 1 || strings.Contains(queries[0].SQL, "ORDER BY") {
			t.Fatalf("expected 1 query without ORDER BY, got %+v", queries)
		}
	})

	tc.RunCtx("PrefetchRelatedObjectsTests/test_m2m_then_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		authors, err := AuthorObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		models := make([]orm.Model, len(authors))
		for i, a := range authors {
			models[i] = a
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, models, "books__read_by")
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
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
				var authorBooks [][]string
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
					authorBooks = append(authorBooks, names)
				}
				got = append(got, authorBooks)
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

	tc.RunCtx("PrefetchRelatedObjectsTests/test_prefetch_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b1, err := BookObjects(db).Get(ctx, orm.KV{"id": book1.ID})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, []orm.Model{b1}, orm.Prefetch("authors"))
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

	tc.RunCtx("PrefetchRelatedObjectsTests/test_prefetch_object_twice", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b1, err := BookObjects(db).Get(ctx, orm.KV{"id": book1.ID})
		ormtest.AssertNoError(t, err)
		b2, err := BookObjects(db).Get(ctx, orm.KV{"id": book2.ID})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, []orm.Model{b1}, orm.Prefetch("authors"))
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, []orm.Model{b1, b2}, orm.Prefetch("authors"))
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			mgr, err := b2.Authors(db)
			if err != nil {
				return err
			}
			ormtest.AssertQuerySetEqual(t, ctx, mgr.All(), []any{author1}, false)
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedObjectsTests/test_prefetch_object_to_attr", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b1, err := BookObjects(db).Get(ctx, orm.KV{"id": book1.ID})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, []orm.Model{b1}, orm.Prefetch("authors").WithToAttr("the_authors"))
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			got, ok := orm.PrefetchedAs[*Author](b1, "the_authors")
			if !ok {
				return fmt.Errorf("expected the_authors prefetched")
			}
			ormtest.AssertModelsEqual(t, got, []*Author{author1, author2, author3}, false)
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedObjectsTests/test_prefetch_object_to_attr_twice", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b1, err := BookObjects(db).Get(ctx, orm.KV{"id": book1.ID})
		ormtest.AssertNoError(t, err)
		b2, err := BookObjects(db).Get(ctx, orm.KV{"id": book2.ID})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, []orm.Model{b1}, orm.Prefetch("authors").WithToAttr("the_authors"))
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, []orm.Model{b1, b2}, orm.Prefetch("authors").WithToAttr("the_authors"))
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			got, ok := orm.PrefetchedAs[*Author](b2, "the_authors")
			if !ok {
				return fmt.Errorf("expected the_authors prefetched")
			}
			ormtest.AssertModelsEqual(t, got, []*Author{author1}, false)
			return nil
		})
	})

	tc.RunCtx("PrefetchRelatedObjectsTests/test_prefetch_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b1, err := BookObjects(db).Get(ctx, orm.KV{"id": book1.ID})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, []orm.Model{b1}, orm.Prefetch("authors", AuthorObjects(db).Filter(orm.KV{"id__in": []any{author1.ID, author2.ID}})))
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			mgr, err := b1.Authors(db)
			if err != nil {
				return err
			}
			ormtest.AssertQuerySetEqual(t, ctx, mgr.All(), []any{author1, author2}, false)
			return nil
		})
	})
}
