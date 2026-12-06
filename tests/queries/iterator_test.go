package queries

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func seedIteratorData(t *testing.T, ctx context.Context, db *conn.DB) (*Article, *Article) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	a1, err := ArticleObjects(db).Create(ctx, orm.KV{"name": "Article 1", "created": now})
	ormtest.AssertNoError(t, err)
	a2, err := ArticleObjects(db).Create(ctx, orm.KV{"name": "Article 2", "created": now})
	ormtest.AssertNoError(t, err)
	return a1, a2
}

func TestQuerySetIterator(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	suite.RunTestCase("QuerySetIteratorTests/test_iterator_invalid_chunk_size", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		seedIteratorData(t, ctx, db)

		for _, size := range []int{0, -1} {
			var gotErr error
			for _, err := range ArticleObjects(db).All().Iterator(ctx, size) {
				if err != nil {
					gotErr = err
					break
				}
			}
			if gotErr == nil || !strings.Contains(gotErr.Error(), "Chunk size must be strictly positive.") {
				t.Fatalf("size=%d: expected 'Chunk size must be strictly positive.', got %v", size, gotErr)
			}
		}
	})

	suite.RunTestCase("QuerySetIteratorTests/test_default_iterator_chunk_size", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		a1, a2 := seedIteratorData(t, ctx, db)

		var got []*Article
		for item, err := range ArticleObjects(db).All().Iterator(ctx) {
			ormtest.AssertNoError(t, err)
			got = append(got, item)
		}
		ormtest.AssertModelsEqual(t, got, []*Article{a1, a2}, false)
	})

	suite.RunTestCase("QuerySetIteratorTests/test_iterator_chunk_size", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		a1, a2 := seedIteratorData(t, ctx, db)

		var got []*Article
		for item, err := range ArticleObjects(db).All().Iterator(ctx, 3) {
			ormtest.AssertNoError(t, err)
			got = append(got, item)
		}
		ormtest.AssertModelsEqual(t, got, []*Article{a1, a2}, false)
	})

	suite.RunTestCase("QuerySetIteratorTests/test_no_chunked_reads", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		a1, a2 := seedIteratorData(t, ctx, db)

		got, err := ArticleObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []*Article{a1, a2}, false)
	})
}
