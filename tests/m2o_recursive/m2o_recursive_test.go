package m2o_recursive

import (
	"context"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

// TestManyToOneRecursiveTests ports Django's ManyToOneRecursiveTests (1 test).
func TestManyToOneRecursiveTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	r, err := CategoryObjects(db).Create(ctx, orm.KV{"name": "Root category", "parent": nil})
	ormtest.AssertNoError(t, err)
	c, err := CategoryObjects(db).Create(ctx, orm.KV{"name": "Child category", "parent": r})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("ManyToOneRecursiveTests/test_m2o_recursive", func(t *testing.T, ctx context.Context, db *conn.DB) {
		rChildren, err := r.ChildSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, rChildren.All(), []any{c})

		gotModel, err := rChildren.All().Get(ctx, orm.KV{"name__startswith": "Child"})
		ormtest.AssertNoError(t, err)
		got := gotModel.(*Category)
		if got.ID != c.ID {
			t.Fatalf("expected id %d, got %d", c.ID, got.ID)
		}

		rParent, err := r.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if rParent != nil {
			t.Fatalf("expected nil parent for root, got %v", rParent)
		}

		cChildren, err := c.ChildSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, cChildren.All(), []any{})

		cParent, err := c.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if cParent == nil || cParent.ID != r.ID {
			t.Fatalf("expected parent id %d, got %v", r.ID, cParent)
		}
	})
}

// TestMultipleManyToOneRecursiveTests ports Django's MultipleManyToOneRecursiveTests (1 test).
func TestMultipleManyToOneRecursiveTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	// setUpTestData
	dad, err := PersonObjects(db).Create(ctx, orm.KV{"full_name": "John Smith Senior", "mother": nil, "father": nil})
	ormtest.AssertNoError(t, err)
	mom, err := PersonObjects(db).Create(ctx, orm.KV{"full_name": "Jane Smith", "mother": nil, "father": nil})
	ormtest.AssertNoError(t, err)
	kid, err := PersonObjects(db).Create(ctx, orm.KV{"full_name": "John Smith Junior", "mother": mom, "father": dad})
	ormtest.AssertNoError(t, err)

	tc.RunCtx("MultipleManyToOneRecursiveTests/test_m2o_recursive2", func(t *testing.T, ctx context.Context, db *conn.DB) {
		kidMother, err := kid.Mother(ctx, db)
		ormtest.AssertNoError(t, err)
		if kidMother == nil || kidMother.ID != mom.ID {
			t.Fatalf("expected mother id %d, got %v", mom.ID, kidMother)
		}

		kidFather, err := kid.Father(ctx, db)
		ormtest.AssertNoError(t, err)
		if kidFather == nil || kidFather.ID != dad.ID {
			t.Fatalf("expected father id %d, got %v", dad.ID, kidFather)
		}

		dadChildren, err := dad.FathersChildSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, dadChildren.All(), []any{kid})

		momChildren, err := mom.MothersChildSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, momChildren.All(), []any{kid})

		kidMothersChildren, err := kid.MothersChildSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, kidMothersChildren.All(), []any{})

		kidFathersChildren, err := kid.FathersChildSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, kidFathersChildren.All(), []any{})
	})
}
