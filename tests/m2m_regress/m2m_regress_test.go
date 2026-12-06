package m2m_regress

import (
	"context"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

// TestM2MRegressionTests ports Django's M2MRegressionTests (10 tests).
func TestM2MRegressionTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("M2MRegressionTests/test_multiple_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		s1, err := SelfReferObjects(db).Create(ctx, orm.KV{"name": "s1"})
		ormtest.AssertNoError(t, err)
		s2, err := SelfReferObjects(db).Create(ctx, orm.KV{"name": "s2"})
		ormtest.AssertNoError(t, err)
		s3, err := SelfReferObjects(db).Create(ctx, orm.KV{"name": "s3"})
		ormtest.AssertNoError(t, err)

		s1Refs, err := s1.References(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, s1Refs.Add(ctx, s2))

		s1Rel, err := s1.Related(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, s1Rel.Add(ctx, s3))

		e1, err := EntryObjects(db).Create(ctx, orm.KV{"name": "e1"})
		ormtest.AssertNoError(t, err)
		t1, err := TagObjects(db).Create(ctx, orm.KV{"name": "t1"})
		ormtest.AssertNoError(t, err)
		t2, err := TagObjects(db).Create(ctx, orm.KV{"name": "t2"})
		ormtest.AssertNoError(t, err)

		e1Topics, err := e1.Topics(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, e1Topics.Add(ctx, t1))

		e1Rel, err := e1.Related(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, e1Rel.Add(ctx, t2))

		ormtest.AssertQuerySetEqual(t, ctx, s1Refs.All(), []any{s2})
		ormtest.AssertQuerySetEqual(t, ctx, s1Rel.All(), []any{s3})
		ormtest.AssertQuerySetEqual(t, ctx, e1Topics.All(), []any{t1})
		ormtest.AssertQuerySetEqual(t, ctx, e1Rel.All(), []any{t2})
	})

	tc.RunCtx("M2MRegressionTests/test_internal_related_name_not_in_error_msg", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := SelfReferObjects(db).Filter(orm.KV{"porcupine": "fred"}).Fetch(ctx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		expected := "Choices are: id, name, references, related, selfreferchild, selfreferchildsibling"
		if !strings.Contains(err.Error(), expected) {
			t.Fatalf("expected error containing %q, got %q", expected, err.Error())
		}
	})

	tc.RunCtx("M2MRegressionTests/test_m2m_inheritance_symmetry", func(t *testing.T, ctx context.Context, db *conn.DB) {
		srChild := NewSelfReferChild()
		srChild.Name = "Hanna"
		ormtest.AssertNoError(t, srChild.Save(ctx, db))

		srSibling := NewSelfReferChildSibling()
		srSibling.Name = "Beth"
		ormtest.AssertNoError(t, srSibling.Save(ctx, db))

		srChildRel, err := srChild.Related(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, srChildRel.Add(ctx, srSibling))

		srSiblingPtr, err := srSibling.SelfreferPtr(ctx, db)
		ormtest.AssertNoError(t, err)
		srChildPtr, err := srChild.SelfreferPtr(ctx, db)
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(t, ctx, srChildRel.All(), []any{srSiblingPtr})
		srSiblingRel, err := srSibling.Related(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, srSiblingRel.All(), []any{srChildPtr})
	})

	tc.RunCtx("M2MRegressionTests/test_m2m_pk_field_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		w := NewWorksheet()
		w.ID = "abc"
		ormtest.AssertNoError(t, w.Save(ctx, db))
		_, _, err := w.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
	})

	tc.RunCtx("M2MRegressionTests/test_create_copy_with_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		t1, err := TagObjects(db).Create(ctx, orm.KV{"name": "t1"})
		ormtest.AssertNoError(t, err)
		_, err = EntryObjects(db).Create(ctx, orm.KV{"name": "e1"})
		ormtest.AssertNoError(t, err)

		entry, err := EntryObjects(db).First(ctx)
		ormtest.AssertNoError(t, err)
		entryTopics, err := entry.Topics(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, entryTopics.Set(ctx, []any{t1}))

		oldTopics, err := entryTopics.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		oldTopicsAny := make([]any, len(oldTopics))
		for i, topic := range oldTopics {
			oldTopicsAny[i] = topic
		}

		ormtest.AssertNoError(t, entry.SetPK(nil))
		entry.State().Adding = true
		ormtest.AssertNoError(t, entry.Save(ctx, db))

		newEntryTopics, err := entry.Topics(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, newEntryTopics.Set(ctx, oldTopicsAny))

		reloaded, err := EntryObjects(db).Get(ctx, orm.KV{"pk": entry.PK()})
		ormtest.AssertNoError(t, err)
		reloadedTopics, err := reloaded.Topics(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, reloadedTopics.All(), oldTopicsAny, false)
		ormtest.AssertQuerySetEqual(t, ctx, reloadedTopics.All(), []any{t1})
	})

	tc.RunCtx("M2MRegressionTests/test_add_m2m_with_base_class", func(t *testing.T, ctx context.Context, db *conn.DB) {
		t1, err := TagObjects(db).Create(ctx, orm.KV{"name": "t1"})
		ormtest.AssertNoError(t, err)
		t2, err := TagObjects(db).Create(ctx, orm.KV{"name": "t2"})
		ormtest.AssertNoError(t, err)

		c1, err := TagCollectionObjects(db).Create(ctx, orm.KV{"name": "c1"})
		ormtest.AssertNoError(t, err)
		c1Tags, err := c1.Tags(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c1Tags.Set(ctx, []any{t1, t2}))

		c1, err = TagCollectionObjects(db).Get(ctx, orm.KV{"name": "c1"})
		ormtest.AssertNoError(t, err)
		c1Tags, err = c1.Tags(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, c1Tags.All(), []any{t1, t2}, false)

		t1Collections, err := t1.TagCollections(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, t1Collections.All(), []any{c1})
	})

	tc.RunCtx("M2MRegressionTests/test_manager_class_caching", func(t *testing.T, ctx context.Context, db *conn.DB) {
		e1, err := EntryObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		e2, err := EntryObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		t1, err := TagObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		t2, err := TagObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		t1Entries1, err := t1.EntrySet(db)
		ormtest.AssertNoError(t, err)
		t1Entries2, err := t1.EntrySet(db)
		ormtest.AssertNoError(t, err)
		e1Topics1, err := e1.Topics(db)
		ormtest.AssertNoError(t, err)
		e1Topics2, err := e1.Topics(db)
		ormtest.AssertNoError(t, err)
		e2Topics, err := e2.Topics(db)
		ormtest.AssertNoError(t, err)
		t2Entries, err := t2.EntrySet(db)
		ormtest.AssertNoError(t, err)

		if t1Entries1 == nil || t1Entries2 == nil || e1Topics1 == nil || e1Topics2 == nil || e2Topics == nil || t2Entries == nil {
			t.Fatalf("expected non-nil M2M managers")
		}
	})

	tc.RunCtx("M2MRegressionTests/test_m2m_abstract_split", func(t *testing.T, ctx context.Context, db *conn.DB) {
		m1 := NewRegressionModelSplit()
		m1.Name = "1"
		ormtest.AssertNoError(t, m1.Save(ctx, db))
	})

	tc.RunCtx("M2MRegressionTests/test_assigning_invalid_data_to_m2m_doesnt_clear_existing_relations", func(t *testing.T, ctx context.Context, db *conn.DB) {
		t1, err := TagObjects(db).Create(ctx, orm.KV{"name": "t1"})
		ormtest.AssertNoError(t, err)
		t2, err := TagObjects(db).Create(ctx, orm.KV{"name": "t2"})
		ormtest.AssertNoError(t, err)
		c1, err := TagCollectionObjects(db).Create(ctx, orm.KV{"name": "c1"})
		ormtest.AssertNoError(t, err)
		c1Tags, err := c1.Tags(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, c1Tags.Set(ctx, []any{t1, t2}))

		bad := NewLine()
		bad.ID = 7
		err = c1Tags.Set(ctx, []any{bad})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)

		ormtest.AssertNoError(t, c1.RefreshFromDB(ctx, db))
		c1Tags, err = c1.Tags(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, c1Tags.OrderBy("name"), []any{t1, t2})
	})

	tc.RunCtx("M2MRegressionTests/test_multiple_forwards_only_m2m", func(t *testing.T, ctx context.Context, db *conn.DB) {
		foo, err := LineObjects(db).Create(ctx, orm.KV{"name": "foo"})
		ormtest.AssertNoError(t, err)
		bar, err := LineObjects(db).Create(ctx, orm.KV{"name": "bar"})
		ormtest.AssertNoError(t, err)
		post, err := PostObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		pPrim, err := post.PrimaryLines(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, pPrim.Add(ctx, foo))

		pSec, err := post.SecondaryLines(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, pSec.Add(ctx, bar))

		ormtest.AssertQuerySetEqual(t, ctx, pPrim.All(), []any{foo})
		ormtest.AssertQuerySetEqual(t, ctx, pSec.All(), []any{bar})
	})
}
