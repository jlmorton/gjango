package m2m_and_m2o

import (
	"context"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

// TestRelatedObjectTests ports Django's RelatedObjectTests (2 tests).
func TestRelatedObjectTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("RelatedObjectTests/test_related_objects_have_name_attribute", func(t *testing.T, ctx context.Context, db *conn.DB) {
		for _, fieldName := range []string{"test_issue_client", "test_issue_cc"} {
			obj, err := UserMeta.GetAnyField(fieldName)
			ormtest.AssertNoError(t, err)
			rel, ok := obj.(orm.ReverseRelation)
			if !ok {
				t.Fatalf("expected ReverseRelation for %s, got %T", fieldName, obj)
			}
			if rel.QueryName() != fieldName {
				t.Fatalf("expected related_query_name %q, got %q", fieldName, rel.QueryName())
			}
		}
	})

	tc.RunCtx("RelatedObjectTests/test_m2m_and_m2o", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r, err := UserObjects(db).Create(ctx, orm.KV{"username": "russell"})
		ormtest.AssertNoError(t, err)
		g, err := UserObjects(db).Create(ctx, orm.KV{"username": "gustav"})
		ormtest.AssertNoError(t, err)

		i1 := NewIssue()
		i1.Num = 1
		i1.SetClient(r)
		ormtest.AssertNoError(t, i1.Save(ctx, db))

		i2 := NewIssue()
		i2.Num = 2
		i2.SetClient(r)
		ormtest.AssertNoError(t, i2.Save(ctx, db))
		i2CC, err := i2.Cc(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, i2CC.Add(ctx, r))

		i3 := NewIssue()
		i3.Num = 3
		i3.SetClient(g)
		ormtest.AssertNoError(t, i3.Save(ctx, db))
		i3CC, err := i3.Cc(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, i3CC.Add(ctx, r))

		issueNum := func(i *Issue) int64 { return i.Num }

		ormtest.AssertQuerySetEqualTransform(t, ctx, IssueObjects(db).Filter(orm.KV{"client": r.ID}), []int64{1, 2}, issueNum)
		ormtest.AssertQuerySetEqualTransform(t, ctx, IssueObjects(db).Filter(orm.KV{"client": g.ID}), []int64{3}, issueNum)
		ormtest.AssertQuerySetEqual(t, ctx, IssueObjects(db).Filter(orm.KV{"cc__id__exact": g.ID}), []any{})
		ormtest.AssertQuerySetEqualTransform(t, ctx, IssueObjects(db).Filter(orm.KV{"cc__id__exact": r.ID}), []int64{2, 3}, issueNum)

		// These queries combine results from the m2m and the m2o relationships.
		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			IssueObjects(db).Filter(orm.Or(orm.Q(orm.KV{"cc__id__exact": r.ID}), orm.Q(orm.KV{"client": r.ID}))),
			[]int64{1, 2, 3},
			issueNum,
		)
		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			IssueObjects(db).Filter(orm.KV{"cc__id__exact": r.ID}).Or(IssueObjects(db).Filter(orm.KV{"client": r.ID})),
			[]int64{1, 2, 3},
			issueNum,
		)
		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			IssueObjects(db).Filter(orm.Or(orm.Q(orm.KV{"client": r.ID}), orm.Q(orm.KV{"cc__id__exact": r.ID}))),
			[]int64{1, 2, 3},
			issueNum,
		)
	})
}

// TestRelatedObjectUnicodeTests ports Django's RelatedObjectUnicodeTests (1 test).
func TestRelatedObjectUnicodeTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("RelatedObjectUnicodeTests/test_m2m_with_unicode_reference", func(t *testing.T, ctx context.Context, db *conn.DB) {
		m1, err := StringReferenceModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		m2, err := StringReferenceModelObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		m2Others, err := m2.Others(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, m2Others.Add(ctx, m1))
		ormtest.AssertNoError(t, m2.Save(ctx, db))
		_, err = m2Others.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
	})
}
