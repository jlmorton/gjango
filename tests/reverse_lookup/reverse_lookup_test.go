package reverse_lookup

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestReverseLookupTests ports Django's ReverseLookupTests (3 tests).
func TestReverseLookupTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{UserMeta, PollMeta, ChoiceMeta},
	})

	ctx := context.Background()
	db := suite.DB()

	john, err := UserObjects(db).Create(ctx, orm.KV{"name": "John Doe"})
	ormtest.AssertNoError(t, err)
	jim, err := UserObjects(db).Create(ctx, orm.KV{"name": "Jim Bo"})
	ormtest.AssertNoError(t, err)
	firstPoll, err := PollObjects(db).Create(ctx, orm.KV{"question": "What's the first question?", "creator": john})
	ormtest.AssertNoError(t, err)
	secondPoll, err := PollObjects(db).Create(ctx, orm.KV{"question": "What's the second question?", "creator": jim})
	ormtest.AssertNoError(t, err)
	_, err = ChoiceObjects(db).Create(ctx, orm.KV{"poll": firstPoll, "related_poll": secondPoll, "name": "This is the answer."})
	ormtest.AssertNoError(t, err)

	suite.RunTestCase("ReverseLookupTests/test_reverse_by_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		u1, err := UserObjects(db).Get(ctx, orm.KV{"poll__question__exact": "What's the first question?"})
		ormtest.AssertNoError(t, err)
		if u1.Name != "John Doe" {
			t.Fatalf("expected John Doe, got %q", u1.Name)
		}

		u2, err := UserObjects(db).Get(ctx, orm.KV{"poll__question__exact": "What's the second question?"})
		ormtest.AssertNoError(t, err)
		if u2.Name != "Jim Bo" {
			t.Fatalf("expected Jim Bo, got %q", u2.Name)
		}
	})

	suite.RunTestCase("ReverseLookupTests/test_reverse_by_related_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		p1, err := PollObjects(db).Get(ctx, orm.KV{"poll_choice__name__exact": "This is the answer."})
		ormtest.AssertNoError(t, err)
		if p1.Question != "What's the first question?" {
			t.Fatalf("expected first question, got %q", p1.Question)
		}

		p2, err := PollObjects(db).Get(ctx, orm.KV{"related_choice__name__exact": "This is the answer."})
		ormtest.AssertNoError(t, err)
		if p2.Question != "What's the second question?" {
			t.Fatalf("expected second question, got %q", p2.Question)
		}
	})

	suite.RunTestCase("ReverseLookupTests/test_reverse_field_name_disallowed", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		_, err := PollObjects(db).Get(ctx, orm.KV{"choice__name__exact": "This is the answer"})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		expected := "Cannot resolve keyword 'choice' into field. Choices are: creator, creator_id, id, poll_choice, question, related_choice"
		if !strings.Contains(err.Error(), expected) {
			t.Fatalf("expected error containing %q, got %q", expected, err.Error())
		}
	})
}
