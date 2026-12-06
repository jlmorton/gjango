package null_fk

import (
	"fmt"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestNullFkTests ports Django's NullFkTests (2 tests).
func TestNullFkTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			SystemDetailsMeta,
			SystemInfoMeta,
			ForumMeta,
			PostMeta,
			CommentMeta,
			ItemMeta,
			PropertyValueMeta,
			PropertyMeta,
		},
	})

	suite.RunTestCase("NullFkTests/test_null_fk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		d, err := SystemDetailsObjects(db).Create(ctx, orm.KV{"details": "First details"})
		ormtest.AssertNoError(t, err)
		s, err := SystemInfoObjects(db).Create(ctx, orm.KV{"system_name": "First forum", "system_details": d})
		ormtest.AssertNoError(t, err)
		f, err := ForumObjects(db).Create(ctx, orm.KV{"system_info": s, "forum_name": "First forum"})
		ormtest.AssertNoError(t, err)
		p, err := PostObjects(db).Create(ctx, orm.KV{"forum": f, "title": "First Post"})
		ormtest.AssertNoError(t, err)
		c1, err := CommentObjects(db).Create(ctx, orm.KV{"post": p, "comment_text": "My first comment"})
		ormtest.AssertNoError(t, err)
		c2, err := CommentObjects(db).Create(ctx, orm.KV{"comment_text": "My second comment"})
		ormtest.AssertNoError(t, err)

		c, err := CommentObjects(db).SelectRelated().Get(ctx, orm.KV{"id": c1.ID})
		ormtest.AssertNoError(t, err)
		cPost, err := c.Post(ctx, db)
		ormtest.AssertNoError(t, err)
		if cPost == nil || cPost.ID != p.ID {
			t.Fatalf("expected post %d, got %v", p.ID, cPost)
		}
		c2Got, err := CommentObjects(db).SelectRelated().Get(ctx, orm.KV{"id": c2.ID})
		ormtest.AssertNoError(t, err)
		c2Post, err := c2Got.Post(ctx, db)
		ormtest.AssertNoError(t, err)
		if c2Post != nil {
			t.Fatalf("expected nil post for c2, got %v", c2Post)
		}

		type row struct {
			id   int64
			text string
			post string
		}
		transform := func(cm *Comment) row {
			postStr := "None"
			if cp := cm.CachedPost(); cp != nil {
				postStr = fmt.Sprintf("<Post: %s>", cp.Title)
			}
			return row{id: cm.ID, text: cm.CommentText, post: postStr}
		}

		ormtest.AssertQuerySetEqualTransform(t, ctx,
			CommentObjects(db).SelectRelated("post__forum__system_info").All(),
			[]row{
				{c1.ID, "My first comment", "<Post: First Post>"},
				{c2.ID, "My second comment", "None"},
			},
			transform,
		)

		nullPostComments, err := CommentObjects(db).SelectRelated("post").Filter(orm.KV{"post__isnull": true}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(nullPostComments) == 0 || nullPostComments[0].CachedPost() != nil {
			t.Fatalf("expected nil cached post for post__isnull=True, got %v", nullPostComments)
		}

		ormtest.AssertQuerySetEqualTransform(t, ctx,
			CommentObjects(db).SelectRelated("post__forum__system_info__system_details"),
			[]row{
				{c1.ID, "My first comment", "<Post: First Post>"},
				{c2.ID, "My second comment", "None"},
			},
			transform,
		)
	})

	suite.RunTestCase("NullFkTests/test_combine_isnull", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		item, err := ItemObjects(db).Create(ctx, orm.KV{"title": "Some Item"})
		ormtest.AssertNoError(t, err)
		pv, err := PropertyValueObjects(db).Create(ctx, orm.KV{"label": "Some Value"})
		ormtest.AssertNoError(t, err)
		props, err := item.Props(db)
		ormtest.AssertNoError(t, err)
		_, err = props.Create(ctx, orm.KV{"key": "a", "value": pv})
		ormtest.AssertNoError(t, err)
		_, err = props.Create(ctx, orm.KV{"key": "b"})
		ormtest.AssertNoError(t, err)

		q1 := orm.Q(orm.KV{"props__key": "a", "props__value": pv})
		q2 := orm.Q(orm.KV{"props__key": "b", "props__value__isnull": true})

		got1, err := ItemObjects(db).Get(ctx, q1)
		ormtest.AssertNoError(t, err)
		if got1.ID != item.ID {
			t.Fatalf("expected item %d, got %d", item.ID, got1.ID)
		}
		got2, err := ItemObjects(db).Get(ctx, q2)
		ormtest.AssertNoError(t, err)
		if got2.ID != item.ID {
			t.Fatalf("expected item %d, got %d", item.ID, got2.ID)
		}

		qs1 := ItemObjects(db).Filter(q1).And(ItemObjects(db).Filter(q2))
		qs2 := ItemObjects(db).Filter(q2).And(ItemObjects(db).Filter(q1))
		qs3 := ItemObjects(db).Filter(q1).Or(ItemObjects(db).Filter(q2))
		qs4 := ItemObjects(db).Filter(q2).Or(ItemObjects(db).Filter(q1))

		res1, err := qs1.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		res2, err := qs2.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res1, res2)

		res3, err := qs3.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		res4, err := qs4.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, res3, res4)
	})
}
