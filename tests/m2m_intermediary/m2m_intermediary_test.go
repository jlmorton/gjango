package m2m_intermediary

import (
	"context"
	"fmt"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

// TestM2MIntermediaryTests ports Django's M2MIntermediaryTests (1 test).
func TestM2MIntermediaryTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("M2MIntermediaryTests/test_intermediary", func(t *testing.T, ctx context.Context, db *conn.DB) {
		r1, err := ReporterObjects(db).Create(ctx, orm.KV{"first_name": "John", "last_name": "Smith"})
		ormtest.AssertNoError(t, err)
		r2, err := ReporterObjects(db).Create(ctx, orm.KV{"first_name": "Jane", "last_name": "Doe"})
		ormtest.AssertNoError(t, err)

		a, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline": "This is a test",
			"pub_date": types.NewDate(2005, 7, 27),
		})
		ormtest.AssertNoError(t, err)

		w1, err := WriterObjects(db).Create(ctx, orm.KV{"reporter": r1, "article": a, "position": "Main writer"})
		ormtest.AssertNoError(t, err)
		w2, err := WriterObjects(db).Create(ctx, orm.KV{"reporter": r2, "article": a, "position": "Contributor"})
		ormtest.AssertNoError(t, err)

		writerPair := func(m orm.Model) [2]string {
			w := m.(*Writer)
			rep, err := w.Reporter(ctx, db)
			ormtest.AssertNoError(t, err)
			return [2]string{fmt.Sprintf("%s %s", rep.FirstName, rep.LastName), w.Position}
		}

		aWriters, err := a.WriterSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			aWriters.All().SelectRelated().OrderBy("-position"),
			[][2]string{
				{"John Smith", "Main writer"},
				{"Jane Doe", "Contributor"},
			},
			writerPair,
		)

		w1Rep, err := w1.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(w1Rep, r1) {
			t.Fatalf("expected w1.Reporter == r1")
		}
		w2Rep, err := w2.Reporter(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(w2Rep, r2) {
			t.Fatalf("expected w2.Reporter == r2")
		}

		w1Art, err := w1.Article(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(w1Art, a) {
			t.Fatalf("expected w1.Article == a")
		}
		w2Art, err := w2.Article(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(w2Art, a) {
			t.Fatalf("expected w2.Article == a")
		}

		r1Writers, err := r1.WriterSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(
			t, ctx,
			r1Writers.All(),
			[][2]string{{"John Smith", "Main writer"}},
			writerPair,
		)
	})
}
