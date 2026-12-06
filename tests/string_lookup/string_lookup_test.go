package string_lookup

import (
	"testing"

	"github.com/go-django-orm/go-django-orm/db/types"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func TestStringLookupTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			FooMeta,
			BarMeta,
			WhizMeta,
			ChildMeta,
			BaseMeta,
			ArticleMeta,
		},
	})

	suite.RunTestCase("StringLookupTests/test_string_form_referencing", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		f1 := NewFoo()
		f1.Name = "Foo1"
		ormtest.AssertNoError(t, f1.Save(ctx, db))

		f2 := NewFoo()
		f2.Name = "Foo2"
		ormtest.AssertNoError(t, f2.Save(ctx, db))

		w1 := NewWhiz()
		w1.Name = "Whiz1"
		ormtest.AssertNoError(t, w1.Save(ctx, db))

		b1 := NewBar()
		b1.Name = "Bar1"
		b1.SetNormal(f1)
		b1.SetFwd(w1)
		b1.SetBack(f2)
		ormtest.AssertNoError(t, b1.Save(ctx, db))

		gotNormal, err := b1.Normal(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotNormal, f1) {
			t.Fatalf("expected b1.Normal == f1, got %v", gotNormal)
		}

		gotFwd, err := b1.Fwd(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotFwd, w1) {
			t.Fatalf("expected b1.Fwd == w1, got %v", gotFwd)
		}

		gotBack, err := b1.Back(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotBack, f2) {
			t.Fatalf("expected b1.Back == f2, got %v", gotBack)
		}

		base1 := NewBase()
		base1.Name = "Base1"
		ormtest.AssertNoError(t, base1.Save(ctx, db))

		child1 := NewChild()
		child1.Name = "Child1"
		child1.SetParent(base1)
		ormtest.AssertNoError(t, child1.Save(ctx, db))

		gotParent, err := child1.Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotParent, base1) {
			t.Fatalf("expected child1.Parent == base1, got %v", gotParent)
		}
	})

	suite.RunTestCase("StringLookupTests/test_unicode_chars_in_queries", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		fx := NewFoo()
		fx.Name = "Bjorn"
		fx.Friend = "François"
		ormtest.AssertNoError(t, fx.Save(ctx, db))

		got, err := FooObjects(db).Get(ctx, orm.KV{"friend__contains": "\u00e7"})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, fx) {
			t.Fatalf("expected %v, got %v", fx, got)
		}
	})

	suite.RunTestCase("StringLookupTests/test_queries_on_textfields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		a := NewArticle()
		a.Name = "Test"
		a.Text = "The quick brown fox jumps over the lazy dog."
		ormtest.AssertNoError(t, a.Save(ctx, db))

		gotExact, err := ArticleObjects(db).Get(ctx, orm.KV{"text__exact": "The quick brown fox jumps over the lazy dog."})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotExact, a) {
			t.Fatalf("expected %v, got %v", a, gotExact)
		}

		gotContains, err := ArticleObjects(db).Get(ctx, orm.KV{"text__contains": "quick brown fox"})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotContains, a) {
			t.Fatalf("expected %v, got %v", a, gotContains)
		}
	})

	suite.RunTestCase("StringLookupTests/test_ipaddress_on_postgresql", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		a := NewArticle()
		a.Name = "IP test"
		a.Text = "The body"
		a.SubmittedFrom = types.Some("192.0.2.100")
		ormtest.AssertNoError(t, a.Save(ctx, db))

		ormtest.AssertQuerySetEqual(t, ctx, ArticleObjects(db).Filter(orm.KV{"submitted_from__contains": "192.0.2"}), []any{a})

		count, err := ArticleObjects(db).Filter(orm.KV{"submitted_from__contains": "32"}).Count(ctx)
		ormtest.AssertNoError(t, err)
		if count != 0 {
			t.Fatalf("expected count 0, got %d", count)
		}
	})
}
