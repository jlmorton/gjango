package prefetch_related

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/backends/sqlite3"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestDefaultManagerTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	qual1, err := QualificationObjects(db).Create(ctx, orm.KV{"name": "BA"})
	ormtest.AssertNoError(t, err)
	qual2, err := QualificationObjects(db).Create(ctx, orm.KV{"name": "BSci"})
	ormtest.AssertNoError(t, err)
	qual3, err := QualificationObjects(db).Create(ctx, orm.KV{"name": "MA"})
	ormtest.AssertNoError(t, err)
	qual4, err := QualificationObjects(db).Create(ctx, orm.KV{"name": "PhD"})
	ormtest.AssertNoError(t, err)

	teacher1, err := TeacherObjects(db).Create(ctx, orm.KV{"name": "Mr Cleese"})
	ormtest.AssertNoError(t, err)
	teacher2, err := TeacherObjects(db).Create(ctx, orm.KV{"name": "Mr Idle"})
	ormtest.AssertNoError(t, err)
	teacher3, err := TeacherObjects(db).Create(ctx, orm.KV{"name": "Mr Chapman"})
	ormtest.AssertNoError(t, err)

	tq1, _ := teacher1.Qualifications(db)
	ormtest.AssertNoError(t, tq1.Add(ctx, qual1, qual2, qual3, qual4))
	tq2, _ := teacher2.Qualifications(db)
	ormtest.AssertNoError(t, tq2.Add(ctx, qual1))
	tq3, _ := teacher3.Qualifications(db)
	ormtest.AssertNoError(t, tq3.Add(ctx, qual2))

	dept1, err := DepartmentObjects(db).Create(ctx, orm.KV{"name": "English"})
	ormtest.AssertNoError(t, err)
	dept2, err := DepartmentObjects(db).Create(ctx, orm.KV{"name": "Physics"})
	ormtest.AssertNoError(t, err)
	dt1, _ := dept1.Teachers(db)
	ormtest.AssertNoError(t, dt1.Add(ctx, teacher1, teacher2))
	dt2, _ := dept2.Teachers(db)
	ormtest.AssertNoError(t, dt2.Add(ctx, teacher1, teacher3))

	tc.RunCtx("DefaultManagerTests/test_m2m_then_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			depts, err := DepartmentObjects(db).PrefetchRelated("teachers").Fetch(ctx)
			if err != nil {
				return err
			}
			var sb strings.Builder
			for _, d := range depts {
				tm, err := d.Teachers(db)
				if err != nil {
					return err
				}
				ts, err := tm.All().Fetch(ctx)
				if err != nil {
					return err
				}
				var tStrs []string
				for _, tRaw := range ts {
					tr := tRaw.(*Teacher)
					qm, err := tr.Qualifications(db)
					if err != nil {
						return err
					}
					qs, err := qm.All().Fetch(ctx)
					if err != nil {
						return err
					}
					var qNames []string
					for _, qRaw := range qs {
						qNames = append(qNames, qRaw.(*Qualification).Name)
					}
					tStrs = append(tStrs, fmt.Sprintf("%s (%s)", tr.Name, strings.Join(qNames, ", ")))
				}
				fmt.Fprintf(&sb, "%s department: %s\n", d.Name, strings.Join(tStrs, ", "))
			}
			want := "English department: Mr Cleese (BA, BSci, MA, PhD), Mr Idle (BA)\n" +
				"Physics department: Mr Cleese (BA, BSci, MA, PhD), Mr Chapman (BSci)\n"
			if sb.String() != want {
				return fmt.Errorf("got:\n%s\nwant:\n%s", sb.String(), want)
			}
			return nil
		})
	})
}

func TestGenericRelationTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	book1, err := BookObjects(db).Create(ctx, orm.KV{"title": "Winnie the Pooh"})
	ormtest.AssertNoError(t, err)
	book2, err := BookObjects(db).Create(ctx, orm.KV{"title": "Do you like green eggs and spam?"})
	ormtest.AssertNoError(t, err)
	book3, err := BookObjects(db).Create(ctx, orm.KV{"title": "Three Men In A Boat"})
	ormtest.AssertNoError(t, err)

	reader1, err := ReaderObjects(db).Create(ctx, orm.KV{"name": "me"})
	ormtest.AssertNoError(t, err)
	reader2, err := ReaderObjects(db).Create(ctx, orm.KV{"name": "you"})
	ormtest.AssertNoError(t, err)
	reader3, err := ReaderObjects(db).Create(ctx, orm.KV{"name": "someone"})
	ormtest.AssertNoError(t, err)

	rb1, _ := book1.ReadBy(db)
	ormtest.AssertNoError(t, rb1.Add(ctx, reader1, reader2))
	rb2, _ := book2.ReadBy(db)
	ormtest.AssertNoError(t, rb2.Add(ctx, reader2))
	rb3, _ := book3.ReadBy(db)
	ormtest.AssertNoError(t, rb3.Add(ctx, reader3))

	ctBook, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookMeta)
	ormtest.AssertNoError(t, err)
	ctReader, err := orm.GetOrCreateContentTypeForModel(ctx, db, ReaderMeta)
	ormtest.AssertNoError(t, err)

	tc.RunCtx("GenericRelationTests/test_prefetch_GFK", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "awesome", "content_type": ctBook, "object_id": book1.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "great", "content_type": ctReader, "object_id": reader1.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "outstanding", "content_type": ctBook, "object_id": book2.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "amazing", "content_type": ctReader, "object_id": reader3.ID})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			_, err := TaggedItemObjects(db).PrefetchRelated("content_object").Fetch(ctx)
			return err
		})
	})

	tc.RunCtx("GenericRelationTests/test_prefetch_GFK_nonint_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := CommentObjects(db).Create(ctx, orm.KV{"comment": "awesome", "content_type": ctBook, "object_pk": fmt.Sprint(book1.ID)})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			cs, err := CommentObjects(db).PrefetchRelated("content_object").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, c := range cs {
				if _, err := c.ContentObject(ctx, db); err != nil {
					return err
				}
			}
			return nil
		})
	})

	tc.RunCtx("GenericRelationTests/test_prefetch_GFK_uuid_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ctArt, err := orm.GetOrCreateContentTypeForModel(ctx, db, ArticleMeta)
		ormtest.AssertNoError(t, err)
		art, err := ArticleObjects(db).Create(ctx, orm.KV{"name": "Django"})
		ormtest.AssertNoError(t, err)
		_, err = CommentObjects(db).Create(ctx, orm.KV{"comment": "awesome", "content_type_uuid": ctArt, "object_pk_uuid": art.ID.String()})
		ormtest.AssertNoError(t, err)

		cs, err := CommentObjects(db).PrefetchRelated("content_object_uuid").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		co, err := cs[0].ContentObjectUUID(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(co, art) {
			t.Fatalf("expected %v, got %v", art, co)
		}
	})

	tc.RunCtx("GenericRelationTests/test_prefetch_GFK_fk_pk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ctBWY, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookWithYearMeta)
		ormtest.AssertNoError(t, err)
		b, err := BookObjects(db).Create(ctx, orm.KV{"title": "Poems"})
		ormtest.AssertNoError(t, err)
		bwy, err := BookWithYearObjects(db).Create(ctx, orm.KV{"book": b, "published_year": 2019})
		ormtest.AssertNoError(t, err)
		_, err = CommentObjects(db).Create(ctx, orm.KV{"comment": "awesome", "content_type": ctBWY, "object_pk": fmt.Sprint(bwy.PK())})
		ormtest.AssertNoError(t, err)

		cs, err := CommentObjects(db).PrefetchRelated("content_object").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		co, err := cs[0].ContentObject(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(co, bwy) {
			t.Fatalf("expected %v, got %v", bwy, co)
		}
	})

	tc.RunCtx("GenericRelationTests/test_traverse_GFK", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "awesome", "content_type": ctBook, "object_id": book1.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "awesome", "content_type": ctBook, "object_id": book2.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "awesome", "content_type": ctBook, "object_id": book3.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "awesome", "content_type": ctReader, "object_id": reader1.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "awesome", "content_type": ctReader, "object_id": reader2.ID})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			qs, err := TaggedItemObjects(db).Filter(orm.KV{"content_type": ctBook, "tag": "awesome"}).PrefetchRelated("content_object__read_by").Fetch(ctx)
			if err != nil {
				return err
			}
			got := make(map[string]bool)
			for _, tag := range qs {
				co, err := tag.ContentObject(ctx, db)
				if err != nil {
					return err
				}
				rb, err := co.(*Book).ReadBy(db)
				if err != nil {
					return err
				}
				rs, err := rb.All().Fetch(ctx)
				if err != nil {
					return err
				}
				for _, r := range rs {
					got[r.(*Reader).Name] = true
				}
			}
			if len(got) != 3 || !got["me"] || !got["you"] || !got["someone"] {
				return fmt.Errorf("unexpected readers: %v", got)
			}
			return nil
		})
	})

	tc.RunCtx("GenericRelationTests/test_nullable_GFK", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "awesome", "content_type": ctBook, "object_id": book1.ID, "created_by_ct": ctReader, "created_by_fkey": reader1.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "great", "content_type": ctBook, "object_id": book2.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "rubbish", "content_type": ctBook, "object_id": book3.ID})
		ormtest.AssertNoError(t, err)

		var result []orm.Model
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			tis, err := TaggedItemObjects(db).PrefetchRelated("created_by").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, ti := range tis {
				cb, err := ti.CreatedBy(ctx, db)
				if err != nil {
					return err
				}
				result = append(result, cb)
			}
			return nil
		})
		allTIs, err := TaggedItemObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var norm []orm.Model
		for _, ti := range allTIs {
			cb, err := ti.CreatedBy(ctx, db)
			ormtest.AssertNoError(t, err)
			norm = append(norm, cb)
		}
		ormtest.AssertModelsEqual(t, result, norm)
	})

	tc.RunCtx("GenericRelationTests/test_generic_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ctBookmark, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookmarkMeta)
		ormtest.AssertNoError(t, err)
		bm, err := BookmarkObjects(db).Create(ctx, orm.KV{"url": "http://www.djangoproject.com/"})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"content_type": ctBookmark, "object_id": bm.ID, "tag": "django"})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"content_type": ctBookmark, "object_id": bm.ID, "tag": "python"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			bms, err := BookmarkObjects(db).PrefetchRelated("tags").Fetch(ctx)
			if err != nil {
				return err
			}
			var tags []string
			for _, b := range bms {
				tgs, err := b.Tags(ctx, db)
				if err != nil {
					return err
				}
				for _, tg := range tgs {
					tags = append(tags, tg.Tag)
				}
			}
			slices.Sort(tags)
			if !slices.Equal(tags, []string{"django", "python"}) {
				return fmt.Errorf("got %v", tags)
			}
			return nil
		})
	})

	tc.RunCtx("GenericRelationTests/test_charfield_GFK", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ctBookmark, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookmarkMeta)
		ormtest.AssertNoError(t, err)
		bm, err := BookmarkObjects(db).Create(ctx, orm.KV{"url": "http://www.djangoproject.com/"})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"content_type": ctBookmark, "object_id": bm.ID, "tag": "django"})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"content_type": ctBookmark, "object_id": bm.ID, "favorite_ct": ctBookmark, "favorite_fkey": fmt.Sprint(bm.ID), "tag": "python"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			bms, err := BookmarkObjects(db).Filter(orm.KV{"pk": bm.PK()}).PrefetchRelated("tags", "favorite_tags").Fetch(ctx)
			if err != nil {
				return err
			}
			tgs, err := bms[0].Tags(ctx, db)
			if err != nil {
				return err
			}
			var tagNames []string
			for _, tg := range tgs {
				tagNames = append(tagNames, tg.Tag)
			}
			slices.Sort(tagNames)
			if !slices.Equal(tagNames, []string{"django", "python"}) {
				return fmt.Errorf("tags=%v", tagNames)
			}
			ftgs, err := bms[0].FavoriteTags(ctx, db)
			if err != nil {
				return err
			}
			if len(ftgs) != 1 || ftgs[0].Tag != "python" {
				return fmt.Errorf("favorite_tags=%+v", ftgs)
			}
			return nil
		})
	})

	tc.RunCtx("GenericRelationTests/test_custom_queryset", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ctBookmark, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookmarkMeta)
		ormtest.AssertNoError(t, err)
		bm, err := BookmarkObjects(db).Create(ctx, orm.KV{"url": "http://www.djangoproject.com/"})
		ormtest.AssertNoError(t, err)
		djangoTag, err := TaggedItemObjects(db).Create(ctx, orm.KV{"content_type": ctBookmark, "object_id": bm.ID, "tag": "django"})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"content_type": ctBookmark, "object_id": bm.ID, "tag": "python"})
		ormtest.AssertNoError(t, err)

		var gotBM *Bookmark
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			gotBM, err = BookmarkObjects(db).PrefetchRelated(
				orm.Prefetch("tags", TaggedItemObjects(db).Filter(orm.KV{"tag": "django"})),
			).Get(ctx)
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			tgs, err := gotBM.Tags(ctx, db)
			if err != nil {
				return err
			}
			ormtest.AssertModelsEqual(t, tgs, []*TaggedItem{djangoTag})
			return nil
		})
	})

	tc.RunCtx("GenericRelationTests/test_deleted_GFK", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "awesome", "content_type": ctBook, "object_id": book1.ID})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{"tag": "awesome", "content_type": ctBook, "object_id": book2.ID})
		ormtest.AssertNoError(t, err)

		b1PK := book1.ID
		_, _, err = book1.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			qs, err := TaggedItemObjects(db).Filter(orm.KV{"tag": "awesome"}).PrefetchRelated("content_object").Fetch(ctx)
			if err != nil {
				return err
			}
			if len(qs) != 2 {
				return fmt.Errorf("expected 2, got %d", len(qs))
			}
			co0, err := qs[0].ContentObject(ctx, db)
			if err != nil {
				return err
			}
			co1, err := qs[1].ContentObject(ctx, db)
			if err != nil {
				return err
			}
			if qs[0].ObjectID != b1PK || qs[0].ContentTypeID != ctBook.ID || co0 != nil {
				return fmt.Errorf("unexpected row 0: %+v co=%v", qs[0], co0)
			}
			if qs[1].ObjectID != book2.ID || qs[1].ContentTypeID != ctBook.ID || !orm.Equal(co1, book2) {
				return fmt.Errorf("unexpected row 1: %+v co=%v", qs[1], co1)
			}
			return nil
		})
	})

	tc.RunCtx("GenericRelationTests/test_reverse_generic_relation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ctBookmark, err := orm.GetOrCreateContentTypeForModel(ctx, db, BookmarkMeta)
		ormtest.AssertNoError(t, err)
		firstBM, err := BookmarkObjects(db).Create(ctx, orm.KV{"url": "http://first"})
		ormtest.AssertNoError(t, err)
		secondBM, err := BookmarkObjects(db).Create(ctx, orm.KV{"url": "http://second"})
		ormtest.AssertNoError(t, err)
		_, err = TaggedItemObjects(db).Create(ctx, orm.KV{
			"tag":           "t",
			"content_type":  ctBookmark,
			"object_id":     firstBM.ID,
			"favorite_ct":   ctBookmark,
			"favorite_fkey": fmt.Sprint(secondBM.ID),
		})
		ormtest.AssertNoError(t, err)

		var obj *TaggedItem
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			var err error
			obj, err = TaggedItemObjects(db).PrefetchRelated("favorite_bookmarks").Get(ctx)
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			bms, err := obj.FavoriteBookmarks(ctx, db)
			if err != nil {
				return err
			}
			ormtest.AssertModelsEqual(t, bms, []*Bookmark{secondBM})
			return nil
		})
	})
}

func TestMultiTableInheritanceTest(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	book1, err := BookWithYearObjects(db).Create(ctx, orm.KV{"title": "Poems", "published_year": 2010})
	ormtest.AssertNoError(t, err)
	book2, err := BookWithYearObjects(db).Create(ctx, orm.KV{"title": "More poems", "published_year": 2011})
	ormtest.AssertNoError(t, err)
	author1, err := AuthorWithAgeObjects(db).Create(ctx, orm.KV{"name": "Jane", "first_book": book1.BookID, "age": 50})
	ormtest.AssertNoError(t, err)
	author2, err := AuthorWithAgeObjects(db).Create(ctx, orm.KV{"name": "Tom", "first_book": book1.BookID, "age": 49})
	ormtest.AssertNoError(t, err)
	author3, err := AuthorWithAgeObjects(db).Create(ctx, orm.KV{"name": "Robert", "first_book": book2.BookID, "age": 48})
	ormtest.AssertNoError(t, err)
	authorAddr, err := AuthorAddressObjects(db).Create(ctx, orm.KV{"author": author1.Name, "address": "SomeStreet 1"})
	ormtest.AssertNoError(t, err)
	b2a, _ := book2.AgedAuthors(db)
	ormtest.AssertNoError(t, b2a.Add(ctx, author2, author3))
	_, err = BookReviewObjects(db).Create(ctx, orm.KV{"book": book1, "notes": "review book1"})
	ormtest.AssertNoError(t, err)
	_, err = BookReviewObjects(db).Create(ctx, orm.KV{"book": book2, "notes": "review book2"})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("MultiTableInheritanceTest/test_foreignkey", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var addresses [][]string
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			qs, err := AuthorWithAgeObjects(db).PrefetchRelated("addresses").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, obj := range qs {
				mgr, err := orm.NewRelatedManagerByName(db, obj, "addresses")
				if err != nil {
					return err
				}
				items, err := mgr.All().Fetch(ctx)
				if err != nil {
					return err
				}
				var addrs []string
				for _, it := range items {
					addrs = append(addrs, it.(*AuthorAddress).Address)
				}
				addresses = append(addresses, addrs)
			}
			return nil
		})
		want := [][]string{{authorAddr.Address}, nil, nil}
		if fmt.Sprintf("%v", addresses) != fmt.Sprintf("%v", want) {
			t.Fatalf("got %v, want %v", addresses, want)
		}
	})

	tc.RunCtx("MultiTableInheritanceTest/test_foreignkey_to_inherited", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var titles []string
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			qs, err := BookReviewObjects(db).PrefetchRelated("book").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, obj := range qs {
				bk, err := obj.Book(ctx, db)
				if err != nil {
					return err
				}
				titles = append(titles, bk.Title)
			}
			return nil
		})
		slices.Sort(titles)
		if !slices.Equal(titles, []string{"More poems", "Poems"}) {
			t.Fatalf("got %v", titles)
		}
	})

	tc.RunCtx("MultiTableInheritanceTest/test_m2m_to_inheriting_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var lst1, lst2 [][]string
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			as, err := AuthorWithAgeObjects(db).PrefetchRelated("books_with_year").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range as {
				mgr, _ := a.BooksWithYear(db)
				bs, _ := mgr.All().Fetch(ctx)
				var ts []string
				for _, b := range bs {
					ts = append(ts, b.(*BookWithYear).Title)
				}
				lst1 = append(lst1, ts)
			}
			return nil
		})
		asAll, _ := AuthorWithAgeObjects(db).All().Fetch(ctx)
		for _, a := range asAll {
			mgr, _ := a.BooksWithYear(db)
			bs, _ := mgr.All().Fetch(ctx)
			var ts []string
			for _, b := range bs {
				ts = append(ts, b.(*BookWithYear).Title)
			}
			lst2 = append(lst2, ts)
		}
		if fmt.Sprintf("%v", lst1) != fmt.Sprintf("%v", lst2) {
			t.Fatalf("got %v vs %v", lst1, lst2)
		}

		var blst1, blst2 [][]string
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			bs, err := BookWithYearObjects(db).PrefetchRelated("aged_authors").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, b := range bs {
				mgr, _ := b.AgedAuthors(db)
				as, _ := mgr.All().Fetch(ctx)
				var ns []string
				for _, a := range as {
					ns = append(ns, a.(*AuthorWithAge).Name)
				}
				blst1 = append(blst1, ns)
			}
			return nil
		})
		bsAll, _ := BookWithYearObjects(db).All().Fetch(ctx)
		for _, b := range bsAll {
			mgr, _ := b.AgedAuthors(db)
			as, _ := mgr.All().Fetch(ctx)
			var ns []string
			for _, a := range as {
				ns = append(ns, a.(*AuthorWithAge).Name)
			}
			blst2 = append(blst2, ns)
		}
		if fmt.Sprintf("%v", blst1) != fmt.Sprintf("%v", blst2) {
			t.Fatalf("got %v vs %v", blst1, blst2)
		}
	})

	tc.RunCtx("MultiTableInheritanceTest/test_parent_link_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			as, err := AuthorWithAgeObjects(db).PrefetchRelated("author").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range as {
				if _, err := a.Author(ctx, db); err != nil {
					return err
				}
			}
			return nil
		})
	})

	tc.RunCtx("MultiTableInheritanceTest/test_child_link_prefetch", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var authors []*AuthorWithAge
		queries, err := ormtest.CaptureQueriesCtx(t, ctx, db, func(ctx context.Context) error {
			as, err := AuthorObjects(db).PrefetchRelated("authorwithage").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range as {
				awa, err := a.Authorwithage(ctx, db)
				if err != nil {
					return err
				}
				authors = append(authors, awa)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
		if len(queries) != 2 {
			t.Fatalf("expected 2 queries, got %d", len(queries))
		}
		lastSQL := queries[len(queries)-1].SQL
		if !strings.Contains(strings.ToLower(lastSQL), "authorwithage") || !strings.Contains(lastSQL, " IN ") {
			t.Fatalf("unexpected prefetch SQL: %s", lastSQL)
		}
		asAll, err := AuthorObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var norm []*AuthorWithAge
		for _, a := range asAll {
			awa, err := a.Authorwithage(ctx, db)
			ormtest.AssertNoError(t, err)
			norm = append(norm, awa)
		}
		ormtest.AssertModelsEqual(t, authors, norm)
	})
}

func TestForeignKeyToFieldTest(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	book, err := BookObjects(db).Create(ctx, orm.KV{"title": "Poems"})
	ormtest.AssertNoError(t, err)
	author1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Jane", "first_book": book})
	ormtest.AssertNoError(t, err)
	author2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Tom", "first_book": book})
	ormtest.AssertNoError(t, err)
	author3, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Robert", "first_book": book})
	ormtest.AssertNoError(t, err)
	addr, err := AuthorAddressObjects(db).Create(ctx, orm.KV{"author": author1.Name, "address": "SomeStreet 1"})
	ormtest.AssertNoError(t, err)
	_, err = FavoriteAuthorsObjects(db).Create(ctx, orm.KV{"author": author1.Name, "likes_author": author2.Name})
	ormtest.AssertNoError(t, err)
	_, err = FavoriteAuthorsObjects(db).Create(ctx, orm.KV{"author": author2.Name, "likes_author": author3.Name})
	ormtest.AssertNoError(t, err)
	_, err = FavoriteAuthorsObjects(db).Create(ctx, orm.KV{"author": author3.Name, "likes_author": author1.Name})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("ForeignKeyToFieldTest/test_foreignkey", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var addresses [][]string
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			as, err := AuthorObjects(db).PrefetchRelated("addresses").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, a := range as {
				mgr, _ := a.Addresses(db)
				items, _ := mgr.All().Fetch(ctx)
				var xs []string
				for _, it := range items {
					xs = append(xs, it.(*AuthorAddress).Address)
				}
				addresses = append(addresses, xs)
			}
			return nil
		})
		want := [][]string{{addr.Address}, nil, nil}
		if fmt.Sprintf("%v", addresses) != fmt.Sprintf("%v", want) {
			t.Fatalf("got %v, want %v", addresses, want)
		}
	})

	tc.RunCtx("ForeignKeyToFieldTest/test_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			as, err := AuthorObjects(db).PrefetchRelated("favorite_authors", "favors_me").Fetch(ctx)
			if err != nil {
				return err
			}
			var got [][2][]string
			for _, a := range as {
				fm, _ := a.FavoriteAuthors(db)
				fs, _ := fm.All().Fetch(ctx)
				mm, _ := a.FavorsMe(db)
				ms, _ := mm.All().Fetch(ctx)
				var s1, s2 []string
				for _, x := range fs {
					s1 = append(s1, x.(*Author).Name)
				}
				for _, x := range ms {
					s2 = append(s2, x.(*Author).Name)
				}
				got = append(got, [2][]string{s1, s2})
			}
			want := [][2][]string{
				{{author2.Name}, {author3.Name}},
				{{author3.Name}, {author1.Name}},
				{{author1.Name}, {author2.Name}},
			}
			if fmt.Sprintf("%v", got) != fmt.Sprintf("%v", want) {
				return fmt.Errorf("got %v, want %v", got, want)
			}
			return nil
		})
	})
}

func TestLookupOrderingTest(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	person1, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Joe"})
	ormtest.AssertNoError(t, err)
	person2, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Mary"})
	ormtest.AssertNoError(t, err)

	h1, _ := HouseObjects(db).Create(ctx, orm.KV{"address": "123 Main St"})
	r1_1, _ := RoomObjects(db).Create(ctx, orm.KV{"name": "Dining room", "house": h1})
	_, _ = RoomObjects(db).Create(ctx, orm.KV{"name": "Lounge", "house": h1})
	_, _ = RoomObjects(db).Create(ctx, orm.KV{"name": "Kitchen", "house": h1})
	h1.SetMainRoom(r1_1)
	_ = h1.Save(ctx, db)
	p1h, _ := person1.Houses(db)
	_ = p1h.Add(ctx, h1)

	h2, _ := HouseObjects(db).Create(ctx, orm.KV{"address": "45 Side St"})
	r2_1, _ := RoomObjects(db).Create(ctx, orm.KV{"name": "Dining room", "house": h2})
	_, _ = RoomObjects(db).Create(ctx, orm.KV{"name": "Lounge", "house": h2})
	h2.SetMainRoom(r2_1)
	_ = h2.Save(ctx, db)
	_ = p1h.Add(ctx, h2)

	h3, _ := HouseObjects(db).Create(ctx, orm.KV{"address": "6 Downing St"})
	r3_1, _ := RoomObjects(db).Create(ctx, orm.KV{"name": "Dining room", "house": h3})
	_, _ = RoomObjects(db).Create(ctx, orm.KV{"name": "Lounge", "house": h3})
	_, _ = RoomObjects(db).Create(ctx, orm.KV{"name": "Kitchen", "house": h3})
	h3.SetMainRoom(r3_1)
	_ = h3.Save(ctx, db)
	p2h, _ := person2.Houses(db)
	_ = p2h.Add(ctx, h3)

	h4, _ := HouseObjects(db).Create(ctx, orm.KV{"address": "7 Regents St"})
	r4_1, _ := RoomObjects(db).Create(ctx, orm.KV{"name": "Dining room", "house": h4})
	_, _ = RoomObjects(db).Create(ctx, orm.KV{"name": "Lounge", "house": h4})
	h4.SetMainRoom(r4_1)
	_ = h4.Save(ctx, db)
	_ = p2h.Add(ctx, h4)

	tc.RunCtx("LookupOrderingTest/test_order", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			ps, err := PersonObjects(db).PrefetchRelated("houses__rooms", "primary_house__occupants").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, p := range ps {
				ph, err := p.PrimaryHouse(ctx, db)
				if err != nil {
					return err
				}
				om, err := ph.Occupants(db)
				if err != nil {
					return err
				}
				if _, err := om.All().Fetch(ctx); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

func TestNullableTest(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	boss, err := EmployeeObjects(db).Create(ctx, orm.KV{"name": "Peter"})
	ormtest.AssertNoError(t, err)
	_, err = EmployeeObjects(db).Create(ctx, orm.KV{"name": "Joe", "boss": boss})
	ormtest.AssertNoError(t, err)
	_, err = EmployeeObjects(db).Create(ctx, orm.KV{"name": "Angela", "boss": boss})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("NullableTest/test_traverse_nullable", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var coSerfs [][]orm.Model
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			es, err := EmployeeObjects(db).SelectRelated("boss").PrefetchRelated("boss__serfs").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, e := range es {
				b, err := e.Boss(ctx, db)
				if err != nil {
					return err
				}
				if b != nil {
					sm, _ := b.Serfs(db)
					items, _ := sm.All().Fetch(ctx)
					coSerfs = append(coSerfs, items)
				} else {
					coSerfs = append(coSerfs, nil)
				}
			}
			return nil
		})

		es2, err := EmployeeObjects(db).SelectRelated("boss").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var coSerfs2 [][]orm.Model
		for _, e := range es2 {
			b, _ := e.Boss(ctx, db)
			if b != nil {
				sm, _ := b.Serfs(db)
				items, _ := sm.All().Fetch(ctx)
				coSerfs2 = append(coSerfs2, items)
			} else {
				coSerfs2 = append(coSerfs2, nil)
			}
		}
		for i := range coSerfs {
			ormtest.AssertModelsEqual(t, coSerfs[i], coSerfs2[i])
		}
	})

	tc.RunCtx("NullableTest/test_prefetch_nullable", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var coSerfs [][]orm.Model
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			es, err := EmployeeObjects(db).PrefetchRelated("boss__serfs").Fetch(ctx)
			if err != nil {
				return err
			}
			for _, e := range es {
				b, err := e.Boss(ctx, db)
				if err != nil {
					return err
				}
				if b != nil {
					sm, _ := b.Serfs(db)
					items, _ := sm.All().Fetch(ctx)
					coSerfs = append(coSerfs, items)
				} else {
					coSerfs = append(coSerfs, nil)
				}
			}
			return nil
		})
		es2, err := EmployeeObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		var coSerfs2 [][]orm.Model
		for _, e := range es2 {
			b, _ := e.Boss(ctx, db)
			if b != nil {
				sm, _ := b.Serfs(db)
				items, _ := sm.All().Fetch(ctx)
				coSerfs2 = append(coSerfs2, items)
			} else {
				coSerfs2 = append(coSerfs2, nil)
			}
		}
		for i := range coSerfs {
			ormtest.AssertModelsEqual(t, coSerfs[i], coSerfs2[i])
		}
	})

	tc.RunCtx("NullableTest/test_in_bulk", func(t *testing.T, ctx context.Context, db *conn.DB) {
		b1, err := EmployeeObjects(db).Create(ctx, orm.KV{"name": "Peter"})
		ormtest.AssertNoError(t, err)
		b2, err := EmployeeObjects(db).Create(ctx, orm.KV{"name": "Jack"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			bulk, err := EmployeeObjects(db).PrefetchRelated("serfs").InBulk(ctx, []any{b1.PK(), b2.PK()})
			if err != nil {
				return err
			}
			for _, b := range bulk {
				sm, _ := b.Serfs(db)
				if _, err := sm.All().Fetch(ctx); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

func TestMultiDbTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	otherDB, err := conn.Open("other", sqlite3.New(), ":memory:")
	ormtest.AssertNoError(t, err)
	t.Cleanup(func() { _ = otherDB.Close() })
	ormtest.AssertNoError(t, orm.CreateSchema(context.Background(), otherDB, orm.DefaultRegistry))

	conns := conn.NewConnections()
	conns.Add("default", tc.DB())
	conns.Add("other", otherDB)

	runSub := func(name string, fn func(t *testing.T, ctx context.Context, defDB, othDB *conn.DB)) {
		t.Run(name, func(t *testing.T) {
			ctx1, cleanup1, err := tc.DB().BeginTestTransaction(context.Background())
			ormtest.AssertNoError(t, err)
			t.Cleanup(func() { _ = cleanup1() })

			ctx2, cleanup2, err := otherDB.BeginTestTransaction(ctx1)
			ormtest.AssertNoError(t, err)
			t.Cleanup(func() { _ = cleanup2() })

			fn(t, ctx2, tc.DB(), otherDB)
		})
	}

	runSub("MultiDbTests/test_using_is_honored_m2m", func(t *testing.T, ctx context.Context, defDB, othDB *conn.DB) {
		B := BookObjects(nil, orm.WithQuerySetConnections[*Book](conns)).Using("other")
		A := AuthorObjects(nil, orm.WithQuerySetConnections[*Author](conns)).Using("other")
		book1, err := B.Create(ctx, orm.KV{"title": "Poems"})
		ormtest.AssertNoError(t, err)
		book2, err := B.Create(ctx, orm.KV{"title": "Jane Eyre"})
		ormtest.AssertNoError(t, err)
		book3, err := B.Create(ctx, orm.KV{"title": "Wuthering Heights"})
		ormtest.AssertNoError(t, err)
		book4, err := B.Create(ctx, orm.KV{"title": "Sense and Sensibility"})
		ormtest.AssertNoError(t, err)

		author1, err := A.Create(ctx, orm.KV{"name": "Charlotte", "first_book": book1})
		ormtest.AssertNoError(t, err)
		author2, err := A.Create(ctx, orm.KV{"name": "Anne", "first_book": book1})
		ormtest.AssertNoError(t, err)
		author3, err := A.Create(ctx, orm.KV{"name": "Emily", "first_book": book1})
		ormtest.AssertNoError(t, err)
		author4, err := A.Create(ctx, orm.KV{"name": "Jane", "first_book": book4})
		ormtest.AssertNoError(t, err)

		ba1, _ := book1.Authors(othDB)
		_ = ba1.Add(ctx, author1, author2, author3)
		ba2, _ := book2.Authors(othDB)
		_ = ba2.Add(ctx, author1)
		ba3, _ := book3.Authors(othDB)
		_ = ba3.Add(ctx, author3)
		ba4, _ := book4.Authors(othDB)
		_ = ba4.Add(ctx, author4)

		ormtest.AssertNumQueriesCtx(t, ctx, othDB, 2, func(ctx context.Context) error {
			bs, err := B.PrefetchRelated("authors").Fetch(ctx)
			if err != nil {
				return err
			}
			var sb strings.Builder
			for _, b := range bs {
				am, _ := b.Authors(othDB)
				as, _ := am.All().Fetch(ctx)
				var ns []string
				for _, a := range as {
					ns = append(ns, a.(*Author).Name)
				}
				fmt.Fprintf(&sb, "%s (%s)\n", b.Title, strings.Join(ns, ", "))
			}
			want := "Poems (Charlotte, Anne, Emily)\nJane Eyre (Charlotte)\nWuthering Heights (Emily)\nSense and Sensibility (Jane)\n"
			if sb.String() != want {
				return fmt.Errorf("got:\n%s\nwant:\n%s", sb.String(), want)
			}
			return nil
		})

		ormtest.AssertNumQueriesCtx(t, ctx, othDB, 2, func(ctx context.Context) error {
			as, err := A.PrefetchRelated("books").Fetch(ctx)
			if err != nil {
				return err
			}
			var sb strings.Builder
			for _, a := range as {
				bm, _ := a.Books(othDB)
				bs, _ := bm.All().Fetch(ctx)
				var ts []string
				for _, b := range bs {
					ts = append(ts, b.(*Book).Title)
				}
				fmt.Fprintf(&sb, "%s: %s\n", a.Name, strings.Join(ts, ", "))
			}
			want := "Charlotte: Poems, Jane Eyre\nAnne: Poems\nEmily: Poems, Wuthering Heights\nJane: Sense and Sensibility\n"
			if sb.String() != want {
				return fmt.Errorf("got:\n%s\nwant:\n%s", sb.String(), want)
			}
			return nil
		})
	})

	runSub("MultiDbTests/test_using_is_honored_fkey", func(t *testing.T, ctx context.Context, defDB, othDB *conn.DB) {
		B := BookObjects(nil, orm.WithQuerySetConnections[*Book](conns)).Using("other")
		A := AuthorObjects(nil, orm.WithQuerySetConnections[*Author](conns)).Using("other")
		book1, _ := B.Create(ctx, orm.KV{"title": "Poems"})
		book2, _ := B.Create(ctx, orm.KV{"title": "Sense and Sensibility"})
		_, _ = A.Create(ctx, orm.KV{"name": "Charlotte Bronte", "first_book": book1})
		_, _ = A.Create(ctx, orm.KV{"name": "Jane Austen", "first_book": book2})

		ormtest.AssertNumQueriesCtx(t, ctx, othDB, 2, func(ctx context.Context) error {
			as, err := A.PrefetchRelated("first_book").Fetch(ctx)
			if err != nil {
				return err
			}
			var ts []string
			for _, a := range as {
				fb, err := a.FirstBook(ctx, othDB)
				if err != nil {
					return err
				}
				ts = append(ts, fb.Title)
			}
			if strings.Join(ts, ", ") != "Poems, Sense and Sensibility" {
				return fmt.Errorf("got %v", ts)
			}
			return nil
		})

		ormtest.AssertNumQueriesCtx(t, ctx, othDB, 2, func(ctx context.Context) error {
			bs, err := B.PrefetchRelated("first_time_authors").Fetch(ctx)
			if err != nil {
				return err
			}
			var sb strings.Builder
			for _, b := range bs {
				am, _ := b.FirstTimeAuthors(othDB)
				as, _ := am.All().Fetch(ctx)
				var ns []string
				for _, a := range as {
					ns = append(ns, a.(*Author).Name)
				}
				fmt.Fprintf(&sb, "%s (%s)\n", b.Title, strings.Join(ns, ", "))
			}
			want := "Poems (Charlotte Bronte)\nSense and Sensibility (Jane Austen)\n"
			if sb.String() != want {
				return fmt.Errorf("got:\n%s\nwant:\n%s", sb.String(), want)
			}
			return nil
		})
	})

	runSub("MultiDbTests/test_using_is_honored_inheritance", func(t *testing.T, ctx context.Context, defDB, othDB *conn.DB) {
		B := BookWithYearObjects(nil, orm.WithQuerySetConnections[*BookWithYear](conns)).Using("other")
		A := AuthorWithAgeObjects(nil, orm.WithQuerySetConnections[*AuthorWithAge](conns)).Using("other")
		book1, _ := B.Create(ctx, orm.KV{"title": "Poems", "published_year": 2010})
		_, _ = B.Create(ctx, orm.KV{"title": "More poems", "published_year": 2011})
		_, _ = A.Create(ctx, orm.KV{"name": "Jane", "first_book": book1.BookID, "age": 50})
		_, _ = A.Create(ctx, orm.KV{"name": "Tom", "first_book": book1.BookID, "age": 49})

		ormtest.AssertNumQueriesCtx(t, ctx, othDB, 2, func(ctx context.Context) error {
			as, err := A.PrefetchRelated("author").Fetch(ctx)
			if err != nil {
				return err
			}
			var ns []string
			for _, a := range as {
				au, err := a.Author(ctx, othDB)
				if err != nil {
					return err
				}
				ns = append(ns, au.Name)
			}
			if strings.Join(ns, ", ") != "Jane, Tom" {
				return fmt.Errorf("got %v", ns)
			}
			return nil
		})

		ormtest.AssertNumQueriesCtx(t, ctx, othDB, 2, func(ctx context.Context) error {
			as, err := A.PrefetchRelated("authorwithage").Fetch(ctx)
			if err != nil {
				return err
			}
			var ages []string
			for _, a := range as {
				ages = append(ages, fmt.Sprint(a.Age))
			}
			if strings.Join(ages, ", ") != "50, 49" {
				return fmt.Errorf("got %v", ages)
			}
			return nil
		})
	})

	runSub("MultiDbTests/test_using_is_honored_custom_qs", func(t *testing.T, ctx context.Context, defDB, othDB *conn.DB) {
		B := BookObjects(nil, orm.WithQuerySetConnections[*Book](conns)).Using("other")
		A := AuthorObjects(nil, orm.WithQuerySetConnections[*Author](conns)).Using("other")
		book1, _ := B.Create(ctx, orm.KV{"title": "Poems"})
		book2, _ := B.Create(ctx, orm.KV{"title": "Sense and Sensibility"})
		_, _ = A.Create(ctx, orm.KV{"name": "Charlotte Bronte", "first_book": book1})
		_, _ = A.Create(ctx, orm.KV{"name": "Jane Austen", "first_book": book2})

		// Implicit hinting (nil DB on customQS)
		ormtest.AssertNumQueriesCtx(t, ctx, othDB, 2, func(ctx context.Context) error {
			prefetch := orm.Prefetch("first_time_authors", AuthorObjects(nil).All())
			bs, err := B.PrefetchRelated(prefetch).Fetch(ctx)
			if err != nil {
				return err
			}
			var sb strings.Builder
			for _, b := range bs {
				am, _ := b.FirstTimeAuthors(othDB)
				as, _ := am.All().Fetch(ctx)
				var ns []string
				for _, a := range as {
					ns = append(ns, a.(*Author).Name)
				}
				fmt.Fprintf(&sb, "%s (%s)\n", b.Title, strings.Join(ns, ", "))
			}
			want := "Poems (Charlotte Bronte)\nSense and Sensibility (Jane Austen)\n"
			if sb.String() != want {
				return fmt.Errorf("got:\n%s\nwant:\n%s", sb.String(), want)
			}
			return nil
		})

		// Explicit using on same db
		ormtest.AssertNumQueriesCtx(t, ctx, othDB, 2, func(ctx context.Context) error {
			prefetch := orm.Prefetch("first_time_authors", AuthorObjects(nil, orm.WithQuerySetConnections[*Author](conns)).Using("other"))
			_, err := B.PrefetchRelated(prefetch).Fetch(ctx)
			return err
		})

		// Explicit using on different db
		qDef := defDB.StartCapture()
		defer qDef.Stop()
		qOth := othDB.StartCapture()
		defer qOth.Stop()
		prefetch := orm.Prefetch("first_time_authors", AuthorObjects(nil, orm.WithQuerySetConnections[*Author](conns)).Using("default"))
		bs, err := B.PrefetchRelated(prefetch).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(qDef.Queries()) != 1 || len(qOth.Queries()) != 1 {
			t.Fatalf("expected 1 query on default and 1 on other, got def=%d oth=%d", len(qDef.Queries()), len(qOth.Queries()))
		}
		var sb strings.Builder
		for _, b := range bs {
			am, _ := b.FirstTimeAuthors(othDB)
			as, _ := am.All().Fetch(ctx)
			var ns []string
			for _, a := range as {
				ns = append(ns, a.(*Author).Name)
			}
			fmt.Fprintf(&sb, "%s (%s)\n", b.Title, strings.Join(ns, ", "))
		}
		want := "Poems ()\nSense and Sensibility ()\n"
		if sb.String() != want {
			t.Fatalf("got:\n%s\nwant:\n%s", sb.String(), want)
		}
	})
}

func TestTicket19607Tests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	_, err := LessonEntryObjects(db).BulkCreate(ctx, []*LessonEntry{
		{ID: 1, Name1: "einfach", Name2: "simple"},
		{ID: 2, Name1: "schwierig", Name2: "difficult"},
	})
	ormtest.AssertNoError(t, err)
	_, err = WordEntryObjects(db).BulkCreate(ctx, []*WordEntry{
		{ID: 1, LessonEntryID: 1, Name: "einfach"},
		{ID: 2, LessonEntryID: 1, Name: "simple"},
		{ID: 3, LessonEntryID: 2, Name: "schwierig"},
		{ID: 4, LessonEntryID: 2, Name: "difficult"},
	})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("Ticket19607Tests/test_bug", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := WordEntryObjects(db).PrefetchRelated("lesson_entry", "lesson_entry__wordentry_set").Fetch(ctx)
		ormtest.AssertNoError(t, err)
	})
}

func TestTicket21410Tests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	b1, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Poems"})
	b2, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Jane Eyre"})
	b3, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Wuthering Heights"})
	b4, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Sense and Sensibility"})

	a1, _ := Author2Objects(db).Create(ctx, orm.KV{"name": "Charlotte", "first_book": b1})
	a2, _ := Author2Objects(db).Create(ctx, orm.KV{"name": "Anne", "first_book": b1})
	a3, _ := Author2Objects(db).Create(ctx, orm.KV{"name": "Emily", "first_book": b1})
	a4, _ := Author2Objects(db).Create(ctx, orm.KV{"name": "Jane", "first_book": b4})

	f1, _ := a1.FavoriteBooks(db)
	_ = f1.Add(ctx, b1, b2, b3)
	f2, _ := a2.FavoriteBooks(db)
	_ = f2.Add(ctx, b1)
	f3, _ := a3.FavoriteBooks(db)
	_ = f3.Add(ctx, b2)
	f4, _ := a4.FavoriteBooks(db)
	_ = f4.Add(ctx, b3)

	tc.RunCtx("Ticket21410Tests/test_bug", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := Author2Objects(db).PrefetchRelated("first_book", "favorite_books").Fetch(ctx)
		ormtest.AssertNoError(t, err)
	})
}

func TestTicket21760Tests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	var rooms []*Room
	for i := 0; i < 3; i++ {
		h, err := HouseObjects(db).Create(ctx, orm.KV{"name": fmt.Sprintf("H%d", i), "address": "A"})
		ormtest.AssertNoError(t, err)
		for j := 0; j < 3; j++ {
			r, err := RoomObjects(db).Create(ctx, orm.KV{"name": fmt.Sprintf("R%d", j), "house": h})
			ormtest.AssertNoError(t, err)
			rooms = append(rooms, r)
		}
		h.SetMainRoom(rooms[len(rooms)-3])
		ormtest.AssertNoError(t, h.Save(ctx, db))
	}

	tc.RunCtx("Ticket21760Tests/test_bug", func(t *testing.T, ctx context.Context, db *conn.DB) {
		fkAny, err := RoomMeta.GetField("house")
		ormtest.AssertNoError(t, err)
		fk := fkAny.(*orm.ForeignKey)
		allRooms, err := RoomObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		models := make([]orm.Model, len(allRooms))
		for i, r := range allRooms {
			models[i] = r
		}
		res, err := fk.GetPrefetchQuerysets(db, models)
		ormtest.AssertNoError(t, err)
		sqlStr, _, err := orm.NewSQLCompiler(res.QuerySet.RawQuery().Clone(), db.Backend()).AsSQL(true, true)
		ormtest.AssertNoError(t, err)
		if strings.Contains(sqlStr, " JOIN ") {
			t.Fatalf("unexpected JOIN in SQL: %s", sqlStr)
		}
	})
}

func TestDirectPrefetchedObjectCacheReuseTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	book1, _ := BookObjects(db).Create(ctx, orm.KV{"title": "book1"})
	book2, _ := BookObjects(db).Create(ctx, orm.KV{"title": "book2"})
	author11, _ := AuthorObjects(db).Create(ctx, orm.KV{"first_book": book1, "name": "Author11"})
	author12, _ := AuthorObjects(db).Create(ctx, orm.KV{"first_book": book1, "name": "Author12"})
	author21, _ := AuthorObjects(db).Create(ctx, orm.KV{"first_book": book2, "name": "Author21"})
	addr11, _ := AuthorAddressObjects(db).Create(ctx, orm.KV{"author": author11.Name, "address": "Happy place"})
	_, _ = AuthorAddressObjects(db).Create(ctx, orm.KV{"author": author12.Name, "address": "Haunted house"})
	addr21, _ := AuthorAddressObjects(db).Create(ctx, orm.KV{"author": author21.Name, "address": "Happy place"})
	bwy1, _ := BookWithYearObjects(db).Create(ctx, orm.KV{"title": "Poems", "published_year": 2010})
	br1, _ := BookReviewObjects(db).Create(ctx, orm.KV{"book": bwy1})

	tc.RunCtx("DirectPrefetchedObjectCacheReuseTests/test_detect_is_fetched", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var b1, b2 *Book
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			books, err := BookObjects(db).Filter(orm.KV{"title__in": []any{"book1", "book2"}}).PrefetchRelated(
				orm.Prefetch(
					"first_time_authors",
					AuthorObjects(db).PrefetchRelated(
						orm.Prefetch("addresses", AuthorAddressObjects(db).Filter(orm.KV{"address": "Happy place"})),
					),
				),
			).Fetch(ctx)
			if err != nil {
				return err
			}
			b1, b2 = books[0], books[1]
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			fta1, _ := b1.FirstTimeAuthors(db)
			as1, _ := fta1.All().Fetch(ctx)
			ormtest.AssertModelsEqual(t, as1, []orm.Model{author11, author12})
			fta2, _ := b2.FirstTimeAuthors(db)
			as2, _ := fta2.All().Fetch(ctx)
			ormtest.AssertModelsEqual(t, as2, []orm.Model{author21})

			am0, _ := as1[0].(*Author).Addresses(db)
			a0s, _ := am0.All().Fetch(ctx)
			ormtest.AssertModelsEqual(t, a0s, []orm.Model{addr11})

			am1, _ := as1[1].(*Author).Addresses(db)
			a1s, _ := am1.All().Fetch(ctx)
			ormtest.AssertModelsEqual(t, a1s, []orm.Model{})

			am2, _ := as2[0].(*Author).Addresses(db)
			a2s, _ := am2.All().Fetch(ctx)
			ormtest.AssertModelsEqual(t, a2s, []orm.Model{addr21})
			return nil
		})
	})

	tc.RunCtx("DirectPrefetchedObjectCacheReuseTests/test_detect_is_fetched_with_to_attr", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var b1, b2 *Book
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			books, err := BookObjects(db).Filter(orm.KV{"title__in": []any{"book1", "book2"}}).PrefetchRelated(
				orm.Prefetch(
					"first_time_authors",
					AuthorObjects(db).PrefetchRelated(
						orm.Prefetch("addresses", AuthorAddressObjects(db).Filter(orm.KV{"address": "Happy place"})).WithToAttr("happy_place"),
					),
				).WithToAttr("first_authors"),
			).Fetch(ctx)
			if err != nil {
				return err
			}
			b1, b2 = books[0], books[1]
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			fa1, _ := orm.PrefetchedAs[*Author](b1, "first_authors")
			ormtest.AssertModelsEqual(t, fa1, []*Author{author11, author12})
			fa2, _ := orm.PrefetchedAs[*Author](b2, "first_authors")
			ormtest.AssertModelsEqual(t, fa2, []*Author{author21})

			hp0, _ := orm.PrefetchedAs[*AuthorAddress](fa1[0], "happy_place")
			ormtest.AssertModelsEqual(t, hp0, []*AuthorAddress{addr11})
			hp1, _ := orm.PrefetchedAs[*AuthorAddress](fa1[1], "happy_place")
			ormtest.AssertModelsEqual(t, hp1, []*AuthorAddress{})
			hp2, _ := orm.PrefetchedAs[*AuthorAddress](fa2[0], "happy_place")
			ormtest.AssertModelsEqual(t, hp2, []*AuthorAddress{addr21})
			return nil
		})
	})

	tc.RunCtx("DirectPrefetchedObjectCacheReuseTests/test_prefetch_reverse_foreign_key", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var bwy *BookWithYear
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			items, err := BookWithYearObjects(db).PrefetchRelated("bookreview_set").Fetch(ctx)
			if err != nil {
				return err
			}
			bwy = items[0]
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			mgr, _ := bwy.BookreviewSet(db)
			rs, _ := mgr.All().Fetch(ctx)
			ormtest.AssertModelsEqual(t, rs, []orm.Model{br1})
			return nil
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			return orm.PrefetchRelatedObjects(ctx, db, []orm.Model{bwy}, "bookreview_set")
		})
	})

	tc.RunCtx("DirectPrefetchedObjectCacheReuseTests/test_add_clears_prefetched_objects", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bwy, err := BookWithYearObjects(db).Get(ctx, orm.KV{"pk": bwy1.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, orm.PrefetchRelatedObjects(ctx, db, []orm.Model{bwy}, "bookreview_set"))
		mgr, _ := bwy.BookreviewSet(db)
		rs, _ := mgr.All().Fetch(ctx)
		ormtest.AssertModelsEqual(t, rs, []orm.Model{br1})

		newReview, err := BookReviewObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, mgr.Add(ctx, newReview))
		rsAfter, _ := mgr.All().Fetch(ctx)
		ormtest.AssertModelsEqual(t, rsAfter, []orm.Model{br1, newReview}, false)
	})

	tc.RunCtx("DirectPrefetchedObjectCacheReuseTests/test_remove_clears_prefetched_objects", func(t *testing.T, ctx context.Context, db *conn.DB) {
		bwy, err := BookWithYearObjects(db).Get(ctx, orm.KV{"pk": bwy1.PK()})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, orm.PrefetchRelatedObjects(ctx, db, []orm.Model{bwy}, "bookreview_set"))
		mgr, _ := bwy.BookreviewSet(db)
		rs, _ := mgr.All().Fetch(ctx)
		ormtest.AssertModelsEqual(t, rs, []orm.Model{br1})

		ormtest.AssertNoError(t, mgr.Remove(ctx, br1))
		rsAfter, _ := mgr.All().Fetch(ctx)
		ormtest.AssertModelsEqual(t, rsAfter, []orm.Model{})
	})
}

func TestReadPrefetchedObjectsCacheTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	book1, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Les confessions Volume I"})
	book2, _ := BookObjects(db).Create(ctx, orm.KV{"title": "Candide"})
	author1, _ := AuthorWithAgeObjects(db).Create(ctx, orm.KV{"name": "Rousseau", "first_book": book1, "age": 70})
	author2, _ := AuthorWithAgeObjects(db).Create(ctx, orm.KV{"name": "Voltaire", "first_book": book2, "age": 65})
	ba1, _ := book1.Authors(db)
	_ = ba1.Add(ctx, author1)
	ba2, _ := book2.Authors(db)
	_ = ba2.Add(ctx, author2)
	_, _ = FavoriteAuthorsObjects(db).Create(ctx, orm.KV{"author": author1.Name, "likes_author": author2.Name})

	tc.RunCtx("ReadPrefetchedObjectsCacheTests/test_retrieves_results_from_prefetched_objects_cache", func(t *testing.T, ctx context.Context, db *conn.DB) {
		qs := AuthorWithAgeObjects(db).PrefetchRelated(
			orm.Prefetch(
				"author",
				AuthorObjects(db).PrefetchRelated(orm.Prefetch("favorite_authors__first_book")),
			),
		)
		ormtest.AssertNumQueriesCtx(t, ctx, db, 4, func(ctx context.Context) error {
			got, err := qs.Fetch(ctx)
			if err != nil {
				return err
			}
			ormtest.AssertModelsEqual(t, got, []*AuthorWithAge{author1, author2})
			return nil
		})
	})
}

func TestNestedPrefetchTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	house, err := HouseObjects(db).Create(ctx, orm.KV{"name": "Big house", "address": "123 Main St"})
	ormtest.AssertNoError(t, err)
	_, err = RoomObjects(db).Create(ctx, orm.KV{"name": "Kitchen", "house": house})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("NestedPrefetchTests/test_nested_prefetch_is_not_overwritten_by_related_object", func(t *testing.T, ctx context.Context, db *conn.DB) {
		qs := HouseObjects(db).Only("name").PrefetchRelated(
			orm.Prefetch(
				"rooms",
				RoomObjects(db).PrefetchRelated(
					orm.Prefetch("house", HouseObjects(db).Only("address")),
				),
			),
		)
		var h *House
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			h, err = qs.First(ctx)
			return err
		})
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			rm, _ := h.Rooms(db)
			r0M, err := rm.All().First(ctx)
			if err != nil {
				return err
			}
			r0 := r0M.(*Room)
			if _, cached := r0.State().GetCachedField("house"); !cached {
				return fmt.Errorf("expected Room.house cached")
			}
			nestedH, err := r0.House(ctx, db)
			if err != nil {
				return err
			}
			if nestedH.Address != "123 Main St" || nestedH.State().IsDeferred("address") {
				return fmt.Errorf("expected address loaded, got %q deferred=%v", nestedH.Address, nestedH.State().IsDeferred("address"))
			}
			return nil
		})
	})
}

func TestPrefetchLimitTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	setupTestDataMixin(t, ctx, db)

	tc.RunCtx("PrefetchLimitTests/test_m2m_forward", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Backend().Features().SupportsOverClause() {
			t.Skip("skipUnlessDBFeature(supports_over_clause)")
		}
		authors := AuthorObjects(db).All()
		var books []*Book
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			books, err = BookObjects(db).PrefetchRelated(
				orm.Prefetch("authors", authors),
				orm.Prefetch("authors", authors.Offset(1)).WithToAttr("authors_sliced"),
			).Fetch(ctx)
			return err
		})
		for _, book := range books {
			sliced, _ := orm.PrefetchedAs[*Author](book, "authors_sliced")
			am, _ := book.Authors(db)
			all, _ := am.All().Fetch(ctx)
			var expected []orm.Model
			if len(all) > 1 {
				expected = all[1:]
			}
			ormtest.AssertModelsEqual(t, sliced, toAuthors(expected))
		}
	})

	tc.RunCtx("PrefetchLimitTests/test_m2m_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Backend().Features().SupportsOverClause() {
			t.Skip("skipUnlessDBFeature(supports_over_clause)")
		}
		books := BookObjects(db).OrderBy("title")
		var authors []*Author
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			authors, err = AuthorObjects(db).PrefetchRelated(
				orm.Prefetch("books", books),
				orm.Prefetch("books", books.Slice(1, 2)).WithToAttr("books_sliced"),
			).Fetch(ctx)
			return err
		})
		for _, author := range authors {
			sliced, _ := orm.PrefetchedAs[*Book](author, "books_sliced")
			bm, _ := author.Books(db)
			all, _ := bm.All().Fetch(ctx)
			var expected []orm.Model
			if len(all) > 1 {
				end := 2
				if len(all) < end {
					end = len(all)
				}
				expected = all[1:end]
			}
			ormtest.AssertModelsEqual(t, sliced, toBooks(expected))
		}
	})

	tc.RunCtx("PrefetchLimitTests/test_foreignkey_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Backend().Features().SupportsOverClause() {
			t.Skip("skipUnlessDBFeature(supports_over_clause)")
		}
		authors := AuthorObjects(db).OrderBy("-name")
		var books []*Book
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			books, err = BookObjects(db).PrefetchRelated(
				orm.Prefetch("first_time_authors", authors),
				orm.Prefetch("first_time_authors", authors.Offset(1)).WithToAttr("first_time_authors_sliced"),
			).Fetch(ctx)
			return err
		})
		for _, book := range books {
			sliced, _ := orm.PrefetchedAs[*Author](book, "first_time_authors_sliced")
			ftam, _ := book.FirstTimeAuthors(db)
			all, _ := ftam.All().Fetch(ctx)
			var expected []orm.Model
			if len(all) > 1 {
				expected = all[1:]
			}
			ormtest.AssertModelsEqual(t, sliced, toAuthors(expected))
		}
	})

	tc.RunCtx("PrefetchLimitTests/test_reverse_ordering", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Backend().Features().SupportsOverClause() {
			t.Skip("skipUnlessDBFeature(supports_over_clause)")
		}
		authors := AuthorObjects(db).Reverse()
		var books []*Book
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			books, err = BookObjects(db).PrefetchRelated(
				orm.Prefetch("authors", authors),
				orm.Prefetch("authors", authors.Offset(1)).WithToAttr("authors_sliced"),
			).Fetch(ctx)
			return err
		})
		for _, book := range books {
			sliced, _ := orm.PrefetchedAs[*Author](book, "authors_sliced")
			am, _ := book.Authors(db)
			all, _ := am.All().Fetch(ctx)
			var expected []orm.Model
			if len(all) > 1 {
				expected = all[1:]
			}
			ormtest.AssertModelsEqual(t, sliced, toAuthors(expected))
		}
	})

	tc.RunCtx("PrefetchLimitTests/test_window_not_supported", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Backend().Features().SupportsOverClause() {
			t.Skip("skipIfDBFeature(supports_over_clause)")
		}
		authors := AuthorObjects(db).All()
		_, err := BookObjects(db).PrefetchRelated(orm.Prefetch("authors", authors.Offset(1))).Fetch(ctx)
		if err == nil || !strings.Contains(err.Error(), "Prefetching from a limited queryset is only supported on backends that support window functions.") {
			t.Fatalf("expected NotSupportedError, got %v", err)
		}
	})

	tc.RunCtx("PrefetchLimitTests/test_empty_order", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !db.Backend().Features().SupportsOverClause() {
			t.Skip("skipUnlessDBFeature(supports_over_clause)")
		}
		authors := AuthorObjects(db).OrderBy()
		var books []*Book
		ormtest.AssertNumQueriesCtx(t, ctx, db, 3, func(ctx context.Context) error {
			var err error
			books, err = BookObjects(db).PrefetchRelated(
				orm.Prefetch("authors", authors),
				orm.Prefetch("authors", authors.Slice(0, 1)).WithToAttr("authors_sliced"),
			).Fetch(ctx)
			return err
		})
		for _, book := range books {
			sliced, _ := orm.PrefetchedAs[*Author](book, "authors_sliced")
			if len(sliced) != 1 {
				t.Fatalf("expected 1 author, got %d", len(sliced))
			}
			am, _ := book.Authors(db)
			all, _ := am.All().Fetch(ctx)
			found := false
			for _, a := range all {
				if orm.Equal(a, sliced[0]) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("sliced[0] %v not in book.authors %v", sliced[0], all)
			}
		}
	})
}

func toAuthors(ms []orm.Model) []*Author {
	out := make([]*Author, len(ms))
	for i, m := range ms {
		out[i] = m.(*Author)
	}
	return out
}

func toBooks(ms []orm.Model) []*Book {
	out := make([]*Book, len(ms))
	for i, m := range ms {
		out[i] = m.(*Book)
	}
	return out
}

func TestDeprecationTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("DeprecationTests/test_get_current_queryset_warning", func(t *testing.T, ctx context.Context, db *conn.DB) {
		authors := AuthorObjects(db).All()
		p1 := orm.Prefetch("authors", authors)
		if p1.Queryset == nil {
			t.Fatal("expected non-nil Queryset")
		}
		p2 := orm.Prefetch("authors")
		if p2.Queryset != nil {
			t.Fatal("expected nil Queryset")
		}
	})

	tc.RunCtx("DeprecationTests/test_prefetch_one_level_fallback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		house, err := HouseObjects(db).Create(ctx, orm.KV{"name": "H", "address": "A"})
		ormtest.AssertNoError(t, err)
		room, err := RoomObjects(db).Create(ctx, orm.KV{"name": "R", "house": house})
		ormtest.AssertNoError(t, err)
		house.SetMainRoom(room)
		ormtest.AssertNoError(t, house.Save(ctx, db))

		fkAny, err := RoomMeta.GetField("house")
		ormtest.AssertNoError(t, err)
		fk := fkAny.(*orm.ForeignKey)
		res, err := fk.GetPrefetchQueryset(db, []orm.Model{room}, HouseObjects(db).All())
		ormtest.AssertNoError(t, err)
		got, err := res.QuerySet.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []orm.Model{house})

		res2, err := fk.GetPrefetchQueryset(db, []orm.Model{room})
		ormtest.AssertNoError(t, err)
		got2, err := res2.QuerySet.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got2, []orm.Model{house})
	})
}
