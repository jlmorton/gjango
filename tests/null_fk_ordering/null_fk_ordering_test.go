package null_fk_ordering

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestNullFkOrderingTests ports Django's NullFkOrderingTests (1 test).
func TestNullFkOrderingTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			AuthorMeta,
			ArticleMeta,
			SystemInfoMeta,
			ForumMeta,
			PostMeta,
			CommentMeta,
		},
	})

	suite.RunTestCase("NullFkOrderingTests/test_ordering_across_null_fk", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		author1, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Tom Jones"})
		ormtest.AssertNoError(t, err)
		author2, err := AuthorObjects(db).Create(ctx, orm.KV{"name": "Bob Smith"})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"title": "No author on this article"})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"author": author1, "title": "This article written by Tom Jones"})
		ormtest.AssertNoError(t, err)
		_, err = ArticleObjects(db).Create(ctx, orm.KV{"author": author2, "title": "This article written by Bob Smith"})
		ormtest.AssertNoError(t, err)

		articles, err := ArticleObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(articles) != 3 {
			t.Fatalf("expected 3 articles, got %d", len(articles))
		}

		s, err := SystemInfoObjects(db).Create(ctx, orm.KV{"system_name": "System Info"})
		ormtest.AssertNoError(t, err)
		f, err := ForumObjects(db).Create(ctx, orm.KV{"system_info": s, "forum_name": "First forum"})
		ormtest.AssertNoError(t, err)
		p, err := PostObjects(db).Create(ctx, orm.KV{"forum": f, "title": "First Post"})
		ormtest.AssertNoError(t, err)
		_, err = CommentObjects(db).Create(ctx, orm.KV{"post": p, "comment_text": "My first comment"})
		ormtest.AssertNoError(t, err)
		_, err = CommentObjects(db).Create(ctx, orm.KV{"comment_text": "My second comment"})
		ormtest.AssertNoError(t, err)

		s2, err := SystemInfoObjects(db).Create(ctx, orm.KV{"system_name": "More System Info"})
		ormtest.AssertNoError(t, err)
		f2, err := ForumObjects(db).Create(ctx, orm.KV{"system_info": s2, "forum_name": "Second forum"})
		ormtest.AssertNoError(t, err)
		p2, err := PostObjects(db).Create(ctx, orm.KV{"forum": f2, "title": "Second Post"})
		ormtest.AssertNoError(t, err)
		_, err = CommentObjects(db).Create(ctx, orm.KV{"comment_text": "Another first comment"})
		ormtest.AssertNoError(t, err)
		_, err = CommentObjects(db).Create(ctx, orm.KV{"post": p2, "comment_text": "Another second comment"})
		ormtest.AssertNoError(t, err)

		comments, err := CommentObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(comments) != 4 {
			t.Fatalf("expected 4 comments, got %d", len(comments))
		}
	})
}
