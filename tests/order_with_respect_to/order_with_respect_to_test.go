package order_with_respect_to

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestOrderWithRespectToBaseTests ports Django's OrderWithRespectToBaseTests (8 tests).
func TestOrderWithRespectToBaseTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			QuestionMeta,
			AnswerMeta,
			PostMeta,
			EntityMeta,
			DimensionMeta,
			ComponentMeta,
		},
	})

	ctx := context.Background()
	db := suite.DB()

	q1, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "Which Beatle starts with the letter 'R'?"})
	ormtest.AssertNoError(t, err)
	_, err = AnswerObjects(db).Create(ctx, orm.KV{"text": "John", "question": q1})
	ormtest.AssertNoError(t, err)
	_, err = AnswerObjects(db).Create(ctx, orm.KV{"text": "Paul", "question": q1})
	ormtest.AssertNoError(t, err)
	_, err = AnswerObjects(db).Create(ctx, orm.KV{"text": "George", "question": q1})
	ormtest.AssertNoError(t, err)
	_, err = AnswerObjects(db).Create(ctx, orm.KV{"text": "Ringo", "question": q1})
	ormtest.AssertNoError(t, err)

	answerText := func(m orm.Model) string { return m.(*Answer).Text }

	suite.RunTestCase("OrderWithRespectToBaseTests/test_default_to_insertion_order", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		ansSet, err := q1.AnswerSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ansSet.All(), []string{"John", "Paul", "George", "Ringo"}, answerText)
	})

	suite.RunTestCase("OrderWithRespectToBaseTests/test_previous_and_next_in_order", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		ansSet, err := q1.AnswerSet(db)
		ormtest.AssertNoError(t, err)
		answers, err := ansSet.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)

		a1 := answers[0].(*Answer)
		if a1.Text != "John" {
			t.Fatalf("expected John, got %q", a1.Text)
		}
		next, err := a1.GetNextInOrder(ctx, db)
		ormtest.AssertNoError(t, err)
		if next.Text != "Paul" {
			t.Fatalf("expected Paul, got %q", next.Text)
		}

		a2 := answers[len(answers)-1].(*Answer)
		if a2.Text != "Ringo" {
			t.Fatalf("expected Ringo, got %q", a2.Text)
		}
		prev, err := a2.GetPreviousInOrder(ctx, db)
		ormtest.AssertNoError(t, err)
		if prev.Text != "George" {
			t.Fatalf("expected George, got %q", prev.Text)
		}
	})

	suite.RunTestCase("OrderWithRespectToBaseTests/test_item_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		ansSet, err := q1.AnswerSet(db)
		ormtest.AssertNoError(t, err)
		answers, err := ansSet.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		a1 := answers[1].(*Answer)

		idList := make([]any, len(answers))
		for i, ans := range answers {
			idList[i] = ans.PK()
		}
		a1Q, err := a1.Question(ctx, db)
		ormtest.AssertNoError(t, err)
		gotOrder, err := a1Q.GetAnswerOrder(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotOrder, idList)

		a2, err := AnswerObjects(db).Create(ctx, orm.KV{"text": "Number five", "question": q1})
		ormtest.AssertNoError(t, err)
		a2Q, err := a2.Question(ctx, db)
		ormtest.AssertNoError(t, err)
		gotOrder1, err := a1Q.GetAnswerOrder(ctx, db)
		ormtest.AssertNoError(t, err)
		gotOrder2, err := a2Q.GetAnswerOrder(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotOrder1, gotOrder2)
	})

	suite.RunTestCase("OrderWithRespectToBaseTests/test_set_order_unrelated_object", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		q, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "other"})
		ormtest.AssertNoError(t, err)
		a, err := AnswerObjects(db).Create(ctx, orm.KV{"text": "Number five", "question": q})
		ormtest.AssertNoError(t, err)

		ansSet, err := q1.AnswerSet(db)
		ormtest.AssertNoError(t, err)
		answers, err := ansSet.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		idList := make([]any, 0, len(answers)+1)
		for _, ans := range answers {
			idList = append(idList, ans.PK())
		}
		idList = append(idList, a.PK())

		ormtest.AssertNoError(t, q1.SetAnswerOrder(ctx, db, idList))
		gotA, err := AnswerObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if gotA.Order != 0 {
			t.Fatalf("expected unrelated answer _order == 0, got %d", gotA.Order)
		}
	})

	suite.RunTestCase("OrderWithRespectToBaseTests/test_change_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		a, err := AnswerObjects(db).Create(ctx, orm.KV{"text": "Number five", "question": q1})
		ormtest.AssertNoError(t, err)

		ansSet, err := q1.AnswerSet(db)
		ormtest.AssertNoError(t, err)
		answers, err := ansSet.All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		idList := make([]any, len(answers))
		for i, ans := range answers {
			idList[i] = ans.PK()
		}
		// Swap the last two items
		last := idList[len(idList)-1]
		idList = append(idList[:len(idList)-1], idList[len(idList)-2])
		idList[len(idList)-2] = last

		aQ, err := a.Question(ctx, db)
		ormtest.AssertNoError(t, err)
		curOrder, err := aQ.GetAnswerOrder(ctx, db)
		ormtest.AssertNoError(t, err)
		if len(curOrder) == len(idList) && curOrder[len(curOrder)-1] == idList[len(idList)-1] {
			t.Fatalf("expected current order to differ from swapped order")
		}

		ormtest.AssertNoError(t, aQ.SetAnswerOrder(ctx, db, idList))
		ormtest.AssertQuerySetEqualTransform(t, ctx, ansSet.All(), []string{"John", "Paul", "George", "Number five", "Ringo"}, answerText)
	})

	suite.RunTestCase("OrderWithRespectToBaseTests/test_recursive_ordering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		p1, err := PostObjects(db).Create(ctx, orm.KV{"title": "1"})
		ormtest.AssertNoError(t, err)
		p2, err := PostObjects(db).Create(ctx, orm.KV{"title": "2"})
		ormtest.AssertNoError(t, err)
		p1_1, err := PostObjects(db).Create(ctx, orm.KV{"title": "1.1", "parent": p1})
		ormtest.AssertNoError(t, err)
		p1_2, err := PostObjects(db).Create(ctx, orm.KV{"title": "1.2", "parent": p1})
		ormtest.AssertNoError(t, err)
		_, err = PostObjects(db).Create(ctx, orm.KV{"title": "2.1", "parent": p2})
		ormtest.AssertNoError(t, err)
		p1_3, err := PostObjects(db).Create(ctx, orm.KV{"title": "1.3", "parent": p1})
		ormtest.AssertNoError(t, err)

		gotOrder, err := p1.GetPostOrder(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, gotOrder, []any{p1_1.PK(), p1_2.PK(), p1_3.PK()})
	})

	suite.RunTestCase("OrderWithRespectToBaseTests/test_delete_and_insert", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		q1Local, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "What is your favorite color?"})
		ormtest.AssertNoError(t, err)
		q2Local, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "What color is it?"})
		ormtest.AssertNoError(t, err)
		a1, err := AnswerObjects(db).Create(ctx, orm.KV{"text": "Blue", "question": q1Local})
		ormtest.AssertNoError(t, err)
		a2, err := AnswerObjects(db).Create(ctx, orm.KV{"text": "Red", "question": q1Local})
		ormtest.AssertNoError(t, err)
		a3, err := AnswerObjects(db).Create(ctx, orm.KV{"text": "Green", "question": q1Local})
		ormtest.AssertNoError(t, err)
		a4, err := AnswerObjects(db).Create(ctx, orm.KV{"text": "Yellow", "question": q1Local})
		ormtest.AssertNoError(t, err)

		q1Set, err := q1Local.AnswerSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, q1Set.All(), []any{a1, a2, a3, a4})

		a3.SetQuestion(q2Local)
		ormtest.AssertNoError(t, a3.Save(ctx, db))
		_, _, err = a1.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		newAnswer, err := AnswerObjects(db).Create(ctx, orm.KV{"text": "Black", "question": q1Local})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, q1Set.All(), []any{a2, a4, newAnswer})
	})

	suite.RunTestCase("OrderWithRespectToBaseTests/test_database_routing", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		var otherDB *conn.DB
		if db.Backend().Vendor() == "sqlite" {
			var err error
			otherDB, err = ormtest.OpenTestDB(ormtest.Config{Alias: "other"})
			ormtest.AssertNoError(t, err)
			t.Cleanup(func() { _ = otherDB.Close() })
			ormtest.AssertNoError(t, orm.CreateSchema(ctx, otherDB, suite.Registry()))
		} else {
			var err error
			otherDB, err = ormtest.OpenTestDB(ormtest.Config{Alias: "other"})
			ormtest.AssertNoError(t, err)
			t.Cleanup(func() { _ = otherDB.Close() })
		}

		otherTxCtx, otherCleanup, err := otherDB.BeginTestTransaction(context.Background())
		ormtest.AssertNoError(t, err)
		t.Cleanup(func() { _ = otherCleanup() })

		var setErr error
		defaultQueries := ormtest.CaptureQueries(t, db, func() {
			otherQueries := ormtest.CaptureQueries(t, otherDB, func() {
				setErr = q1.SetAnswerOrder(otherTxCtx, otherDB, []any{int64(3), int64(1), int64(2), int64(4)})
			})
			ormtest.AssertNoError(t, setErr)
			if len(otherQueries) != 1 {
				t.Fatalf("expected 1 query on otherDB, got %d", len(otherQueries))
			}
		})
		if len(defaultQueries) != 0 {
			t.Fatalf("expected 0 queries on default db, got %d", len(defaultQueries))
		}
	})

	suite.RunTestCase("OrderWithRespectToTests/test_duplicate_order_field", func(t *testing.T, tc *ormtest.TestCase) {
		barMeta := &orm.ModelMeta{
			AppLabel:   "order_with_respect_to",
			ModelName:  "bar",
			ObjectName: "Bar",
			DBTable:    "order_with_respect_to_bar",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			},
		}
		fooMeta := &orm.ModelMeta{
			AppLabel:           "order_with_respect_to",
			ModelName:          "foo",
			ObjectName:         "Foo",
			DBTable:            "order_with_respect_to_foo",
			OrderWithRespectTo: "bar",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
				orm.NewForeignKey("bar", "order_with_respect_to.Bar", orm.WithOnDelete(types.CASCADE)),
				orm.NewIntegerField("_order", orm.WithEditable(false)),
			},
		}
		reg := orm.NewRegistry()
		ormtest.AssertNoError(t, reg.Register(barMeta, fooMeta))
		ormtest.AssertNoError(t, reg.Finalize())

		count := 0
		for _, f := range fooMeta.LocalFields {
			if f.Attname() == "_order" {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("expected 1 _order field, got %d", count)
		}
	})

	suite.RunTestCase("TestOrderWithRespectToOneToOnePK/test_set_order", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()

		e, err := EntityObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		d, err := DimensionObjects(db).Create(ctx, orm.KV{"entity": e})
		ormtest.AssertNoError(t, err)
		compSet, err := d.ComponentSet(db)
		ormtest.AssertNoError(t, err)
		c1Model, err := compSet.Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		c2Model, err := compSet.Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
		c1 := c1Model.(*Component)
		c2 := c2Model.(*Component)

		ormtest.AssertNoError(t, d.SetComponentOrder(ctx, db, []any{c1.ID, c2.ID}))
		ormtest.AssertQuerySetEqualTransform(t, ctx, compSet.All(), []any{c1.PK(), c2.PK()}, func(m orm.Model) any {
			return m.PK()
		})
	})
}
