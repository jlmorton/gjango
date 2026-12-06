package null_queries

import (
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func assertFieldErrorContains(t *testing.T, err error, expected string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	if !strings.Contains(err.Error(), expected) {
		t.Fatalf("expected error containing %q, got %q", expected, err.Error())
	}
}

func TestNullQueriesTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			PollMeta,
			ChoiceMeta,
			OuterAMeta,
			OuterBMeta,
			InnerMeta,
		},
	})

	suite.RunTestCase("NullQueriesTests/test_none_as_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		p1 := NewPoll()
		p1.Question = "Why?"
		ormtest.AssertNoError(t, p1.Save(ctx, db))

		c1 := NewChoice()
		c1.SetPoll(p1)
		c1.Choice = "Because."
		ormtest.AssertNoError(t, c1.Save(ctx, db))

		c2 := NewChoice()
		c2.SetPoll(p1)
		c2.Choice = "Why Not?"
		ormtest.AssertNoError(t, c2.Save(ctx, db))

		ormtest.AssertQuerySetEqual(t, ctx, ChoiceObjects(db).Filter(orm.KV{"choice__exact": nil}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, ChoiceObjects(db).Filter(orm.KV{"choice__iexact": nil}), []any{})
		ormtest.AssertQuerySetEqual(t, ctx, ChoiceObjects(db).Exclude(orm.KV{"choice": nil}).OrderBy("id"), []any{c1, c2})

		_, err := ChoiceObjects(db).Filter(orm.KV{"foo__exact": nil}).Fetch(ctx)
		assertFieldErrorContains(t, err, "Cannot resolve keyword 'foo' into field. Choices are: choice, id, poll, poll_id")

		_, err = ChoiceObjects(db).Filter(orm.KV{"id__gt": nil}).Fetch(ctx)
		if err == nil || !strings.Contains(err.Error(), "Cannot use None as a query value") {
			t.Fatalf("expected error containing %q, got %v", "Cannot use None as a query value", err)
		}
	})

	suite.RunTestCase("NullQueriesTests/test_unsaved", func(t *testing.T, tc *ormtest.TestCase) {
		poll := NewPoll()
		poll.Question = "How?"
		_, err := poll.ChoiceSet(tc.DB())
		if err == nil || !strings.Contains(err.Error(), "'Poll' instance needs to have a primary key value before this relationship can be used.") {
			t.Fatalf("expected unsaved Poll relationship error, got %v", err)
		}
	})

	suite.RunTestCase("NullQueriesTests/test_reverse_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		obj, err := OuterAObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqual(t, ctx, OuterAObjects(db).Filter(orm.KV{"inner__third": nil}), []any{obj})
		ormtest.AssertQuerySetEqual(t, ctx, OuterAObjects(db).Filter(orm.KV{"inner__third__data": nil}), []any{obj})

		inner, err := InnerObjects(db).Create(ctx, orm.KV{"first": obj})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, InnerObjects(db).Filter(orm.KV{"first__inner__third": nil}), []any{inner})

		outerb, err := OuterBObjects(db).Create(ctx, orm.KV{"data": "reverse"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, OuterBObjects(db).Filter(orm.KV{"inner__isnull": false}), []any{})

		_, err = InnerObjects(db).Create(ctx, orm.KV{"first": obj})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, OuterBObjects(db).Exclude(orm.KV{"inner__isnull": false}), []any{outerb})
	})
}
