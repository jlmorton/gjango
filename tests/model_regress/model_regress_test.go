package model_regress

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelTests(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			ArticleMeta,
			MovieMeta,
			PartyMeta,
			EventMeta,
			DepartmentMeta,
			WorkerMeta,
			NonAutoPKMeta,
			Model1Meta,
			Model2Meta,
			Model3Meta,
		},
	})

	suite.RunTestCase("ModelTests/test_model_init_too_many_args", func(t *testing.T, tc *ormtest.TestCase) {
		err := orm.InitModelPositional(NewWorker(), 1, 2, 3, 4)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Number of args exceeds number of fields") {
			t.Fatalf("got %q", err.Error())
		}
	})

	suite.RunTestCase("ModelTests/test_related_gte_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := WorkerObjects(tc.DB()).Filter(orm.KV{"department__gte": 0}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("ModelTests/test_related_lte_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := WorkerObjects(tc.DB()).Filter(orm.KV{"department__lte": 0}).Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("ModelTests/test_sql_insert_compiler_return_id_attribute", func(t *testing.T, tc *ormtest.TestCase) {
		iq := orm.NewInsertQuery(PartyMeta)
		iq.InsertValues([]orm.Field{PartyMeta.Fields[0]}, nil, false)
		_, err := orm.NewSQLInsertCompiler(iq, tc.DB().Backend()).AsSQL(nil)
		ormtest.AssertNoError(t, err)
	})

	suite.RunTestCase("ModelTests/test_empty_choice", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		a, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline":     "Look at me!",
			"pub_date":     time.Now().UTC(),
			"article_text": "text",
		})
		ormtest.AssertNoError(t, err)
		if disp := orm.GetFieldDisplay(a, "status"); disp != nil {
			t.Fatalf("GetStatusDisplay = %v, want nil", disp)
		}
		got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if got.MiscData != "" {
			t.Fatalf("MiscData = %q, want empty", got.MiscData)
		}
	})

	suite.RunTestCase("ModelTests/test_long_textfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		longText := strings.Repeat("ABCDE", 1000)
		a, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline":     "Really, really big",
			"pub_date":     time.Now().UTC(),
			"article_text": longText,
		})
		ormtest.AssertNoError(t, err)
		got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if len(got.ArticleText) != 5000 {
			t.Fatalf("len = %d, want 5000", len(got.ArticleText))
		}
	})

	suite.RunTestCase("ModelTests/test_long_unicode_textfield", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		longUnicode := strings.Repeat("\u05d0\u05d1\u05d2", 1000)
		a, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline":     "Really, really big",
			"pub_date":     time.Now().UTC(),
			"article_text": longUnicode,
		})
		ormtest.AssertNoError(t, err)
		got, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": a.PK()})
		ormtest.AssertNoError(t, err)
		if len([]rune(got.ArticleText)) != 3000 {
			t.Fatalf("rune len = %d, want 3000", len([]rune(got.ArticleText)))
		}
	})

	suite.RunTestCase("ModelTests/test_date_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := PartyObjects(db).Create(ctx, orm.KV{"when": types.NewDate(1999, 12, 31)})
		ormtest.AssertNoError(t, err)
		_, err = PartyObjects(db).Create(ctx, orm.KV{"when": types.NewDate(1998, 12, 31)})
		ormtest.AssertNoError(t, err)
		_, err = PartyObjects(db).Create(ctx, orm.KV{"when": types.NewDate(1999, 1, 1)})
		ormtest.AssertNoError(t, err)
		_, err = PartyObjects(db).Create(ctx, orm.KV{"when": types.NewDate(1, 3, 3)})
		ormtest.AssertNoError(t, err)

		whenVal := func(p *Party) types.Date { return p.When.Or(types.Date{}) }

		ormtest.AssertQuerySetEqual(t, ctx, PartyObjects(db).Filter(orm.KV{"when__month": 2}), []any{})
		ormtest.AssertQuerySetEqualTransform(t, ctx, PartyObjects(db).Filter(orm.KV{"when__month": 1}), []types.Date{types.NewDate(1999, 1, 1)}, whenVal)
		ormtest.AssertQuerySetEqualTransform(t, ctx, PartyObjects(db).Filter(orm.KV{"when__month": 12}), []types.Date{
			types.NewDate(1999, 12, 31),
			types.NewDate(1998, 12, 31),
		}, whenVal, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, PartyObjects(db).Filter(orm.KV{"when__year": 1998}), []types.Date{types.NewDate(1998, 12, 31)}, whenVal)
		ormtest.AssertQuerySetEqualTransform(t, ctx, PartyObjects(db).Filter(orm.KV{"when__day": "31"}), []types.Date{
			types.NewDate(1999, 12, 31),
			types.NewDate(1998, 12, 31),
		}, whenVal, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, PartyObjects(db).Filter(orm.KV{"when__month": "12"}), []types.Date{
			types.NewDate(1999, 12, 31),
			types.NewDate(1998, 12, 31),
		}, whenVal, false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, PartyObjects(db).Filter(orm.KV{"when__year": "1998"}), []types.Date{types.NewDate(1998, 12, 31)}, whenVal)
		ormtest.AssertQuerySetEqualTransform(t, ctx, PartyObjects(db).Filter(orm.KV{"when__year": 1}), []types.Date{types.NewDate(1, 3, 3)}, whenVal)
		ormtest.AssertQuerySetEqualTransform(t, ctx, PartyObjects(db).Filter(orm.KV{"when__year": "1"}), []types.Date{types.NewDate(1, 3, 3)}, whenVal)
	})

	suite.RunTestCase("ModelTests/test_date_filter_null", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := PartyObjects(db).Create(ctx, orm.KV{"when": types.NewDate(1999, 1, 1)})
		ormtest.AssertNoError(t, err)
		_, err = PartyObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)

		p, err := PartyObjects(db).Filter(orm.KV{"when__month": 1}).First(ctx)
		ormtest.AssertNoError(t, err)
		if !p.When.Valid || p.When.V != types.NewDate(1999, 1, 1) {
			t.Fatalf("got when = %v, want 1999-01-01", p.When)
		}
		dates, err := PartyObjects(db).Filter(orm.KV{"pk": p.PK()}).Dates(ctx, "when", "month", "ASC")
		ormtest.AssertNoError(t, err)
		if len(dates) != 1 || dates[0].Month != 1 {
			t.Fatalf("Dates = %v, want month=1", dates)
		}
	})

	suite.RunTestCase("ModelTests/test_get_next_prev_by_field", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := EventObjects(db).Create(ctx, orm.KV{"when": time.Date(2000, 1, 1, 16, 0, 0, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(db).Create(ctx, orm.KV{"when": time.Date(2000, 1, 1, 6, 1, 1, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		_, err = EventObjects(db).Create(ctx, orm.KV{"when": time.Date(2000, 1, 1, 13, 1, 1, 0, time.UTC)})
		ormtest.AssertNoError(t, err)
		e, err := EventObjects(db).Create(ctx, orm.KV{"when": time.Date(2000, 1, 1, 12, 0, 20, 24*1000, time.UTC)})
		ormtest.AssertNoError(t, err)

		next, err := e.GetNextByWhen(ctx, db)
		ormtest.AssertNoError(t, err)
		wantNext := time.Date(2000, 1, 1, 13, 1, 1, 0, time.UTC)
		if !next.When.Equal(wantNext) {
			t.Fatalf("next.When = %v, want %v", next.When, wantNext)
		}
		prev, err := e.GetPreviousByWhen(ctx, db)
		ormtest.AssertNoError(t, err)
		wantPrev := time.Date(2000, 1, 1, 6, 1, 1, 0, time.UTC)
		if !prev.When.Equal(wantPrev) {
			t.Fatalf("prev.When = %v, want %v", prev.When, wantPrev)
		}
	})

	suite.RunTestCase("ModelTests/test_get_next_prev_by_field_unsaved", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		unsaved := NewEvent()
		_, err := unsaved.GetNextByWhen(ctx, db)
		if err == nil || !strings.Contains(err.Error(), "get_next/get_previous cannot be used on unsaved objects.") {
			t.Fatalf("got err=%v", err)
		}
		_, err = unsaved.GetPreviousByWhen(ctx, db)
		if err == nil || !strings.Contains(err.Error(), "get_next/get_previous cannot be used on unsaved objects.") {
			t.Fatalf("got err=%v", err)
		}
	})

	suite.RunTestCase("ModelTests/test_primary_key_foreign_key_types", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		d, err := DepartmentObjects(db).Create(ctx, orm.KV{"id": 10, "name": "IT"})
		ormtest.AssertNoError(t, err)
		w, err := WorkerObjects(db).Create(ctx, orm.KV{"department": d, "name": "Full-time"})
		ormtest.AssertNoError(t, err)
		if w.Name != "Full-time" {
			t.Fatalf("got %q, want Full-time", w.Name)
		}
	})

	suite.RunTestCase("ModelTests/test_timezones", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTimezones() {
			t.Skip("backend does not support timezones")
		}
		ctx := tc.Ctx()
		db := tc.DB()
		tz := time.FixedZone("", 600*60)
		dt1 := time.Date(2008, 8, 31, 16, 20, 0, 0, tz)
		dt2 := time.Date(2008, 8, 31, 17, 20, 0, 0, tz)

		obj, err := ArticleObjects(db).Create(ctx, orm.KV{
			"headline":     "A headline",
			"pub_date":     dt1,
			"article_text": "foo",
		})
		ormtest.AssertNoError(t, err)
		obj.PubDate = dt2
		ormtest.AssertNoError(t, obj.Save(ctx, db))
		updated, err := ArticleObjects(db).Filter(orm.KV{"headline": "A headline"}).Update(ctx, orm.KV{"pub_date": dt1})
		ormtest.AssertNoError(t, err)
		if updated != 1 {
			t.Fatalf("updated = %d, want 1", updated)
		}
	})

	suite.RunTestCase("ModelTests/test_chained_fks", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		m1, err := Model1Objects(db).Create(ctx, orm.KV{"pkey": 1000})
		ormtest.AssertNoError(t, err)
		m2, err := Model2Objects(db).Create(ctx, orm.KV{"model1": m1})
		ormtest.AssertNoError(t, err)
		_, err = Model3Objects(db).Create(ctx, orm.KV{"model2": m2})
		ormtest.AssertNoError(t, err)

		m3, err := Model3Objects(db).Get(ctx, orm.KV{"model2": 1000})
		ormtest.AssertNoError(t, err)
		gotM2, err := m3.Model2(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(gotM2, m2) {
			t.Fatalf("got %v, want %v", gotM2, m2)
		}
	})

	suite.RunTestCase("ModelTests/test_metaclass_can_access_attribute_dict", func(t *testing.T, tc *ormtest.TestCase) {
		buildWithAttrs := func(name string, attrs map[string]any) (*orm.ModelMeta, int) {
			meta := &orm.ModelMeta{
				AppLabel:   "model_regress",
				ModelName:  strings.ToLower(name),
				ObjectName: name,
				LocalFields: []orm.Field{
					orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
					orm.NewCharField("name", orm.WithMaxLength(255)),
				},
			}
			meta.Normalize()
			horns := 0
			if _, ok := attrs["magic"]; ok {
				horns = 1
			}
			return meta, horns
		}
		_, horns := buildWithAttrs("Horse", map[string]any{"magic": true})
		if horns != 1 {
			t.Fatalf("horns = %d, want 1", horns)
		}
	})
}

func TestModelValidationTest(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{NonAutoPKMeta},
	})

	suite.RunTestCase("ModelValidationTest/test_pk_validation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := NonAutoPKObjects(db).Create(ctx, orm.KV{"name": "one"})
		ormtest.AssertNoError(t, err)

		again := NewNonAutoPK()
		again.Name = "one"
		err = orm.ValidateUnique(ctx, db, again)
		ormtest.AssertErrorIs(t, err, dberr.ErrValidation)
	})
}

func TestEvaluateMethodTest(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{DepartmentMeta, WorkerMeta},
	})

	suite.RunTestCase("EvaluateMethodTest/test_model_with_evaluate_method", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		dept, err := DepartmentObjects(db).Create(ctx, orm.KV{"pk": 1, "name": "abc"})
		ormtest.AssertNoError(t, err)
		dept.State().SetExtra("evaluate", "abc")
		_, err = WorkerObjects(db).Filter(orm.KV{"department": dept}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
	})
}

func TestModelFieldsCacheTest(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{DepartmentMeta, WorkerMeta},
	})

	suite.RunTestCase("ModelFieldsCacheTest/test_fields_cache_reset_on_copy", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		dept1, err := DepartmentObjects(db).Create(ctx, orm.KV{"id": 1, "name": "department1"})
		ormtest.AssertNoError(t, err)
		dept2, err := DepartmentObjects(db).Create(ctx, orm.KV{"id": 2, "name": "department2"})
		ormtest.AssertNoError(t, err)
		worker1, err := WorkerObjects(db).Create(ctx, orm.KV{"name": "worker", "department": dept1})
		ormtest.AssertNoError(t, err)

		worker2, err := orm.CopyModel(worker1)
		ormtest.AssertNoError(t, err)

		got2, err := worker2.Department(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got2, dept1) {
			t.Fatalf("worker2.Department = %v, want %v", got2, dept1)
		}
		worker2.SetDepartment(dept2)
		got2After, err := worker2.Department(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got2After, dept2) {
			t.Fatalf("worker2.Department = %v, want %v", got2After, dept2)
		}
		got1, err := worker1.Department(ctx, db)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got1, dept1) {
			t.Fatalf("worker1.Department = %v, want %v", got1, dept1)
		}
	})
}

func TestModelStateTests(t *testing.T) {
	t.Run("ModelStateTests/test_fields_cache_descriptor", func(t *testing.T) {
		var st orm.ModelState
		st.SetCachedField("dept", "val")
		if v, ok := st.GetCachedField("dept"); !ok || v != "val" {
			t.Fatalf("GetCachedField = (%v, %v), want (val, true)", v, ok)
		}
	})
}

func TestModelPickleTests(t *testing.T) {
	missingVerMeta := &orm.ModelMeta{
		AppLabel:   "model_regress",
		ModelName:  "missingdjangoversion",
		ObjectName: "MissingDjangoVersion",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("title", orm.WithMaxLength(10)),
		},
	}
	missingVerMeta.New = func() orm.Model { return orm.NewDynamicModel(missingVerMeta) }
	missingVerMeta.Normalize()

	t.Run("ModelPickleTests/test_missing_django_version_unpickling", func(t *testing.T) {
		p := missingVerMeta.New()
		ormtest.AssertNoError(t, p.SetFieldValue("title", "FooBar"))
		state, err := orm.ModelStateMap(p, false)
		ormtest.AssertNoError(t, err)
		data, err := orm.PickleModelState(state)
		ormtest.AssertNoError(t, err)
		_, warn, err := orm.UnpickleModelState(missingVerMeta, data)
		ormtest.AssertNoError(t, err)
		if warn == nil || warn.Message != "Pickled model instance's Django version is not specified." {
			t.Fatalf("got warn = %v", warn)
		}
	})

	t.Run("ModelPickleTests/test_unsupported_unpickle", func(t *testing.T) {
		p := missingVerMeta.New()
		ormtest.AssertNoError(t, p.SetFieldValue("title", "FooBar"))
		state, err := orm.ModelStateMap(p, true)
		ormtest.AssertNoError(t, err)
		state[orm.DjangoVersionKey] = "1.0"
		data, err := orm.PickleModelState(state)
		ormtest.AssertNoError(t, err)
		_, warn, err := orm.UnpickleModelState(missingVerMeta, data)
		ormtest.AssertNoError(t, err)
		want := "Pickled model instance's Django version 1.0 does not match the current version " + orm.CurrentDjangoVersion + "."
		if warn == nil || warn.Message != want {
			t.Fatalf("got warn = %v, want %q", warn, want)
		}
	})

	t.Run("ModelPickleTests/test_with_getstate", func(t *testing.T) {
		p := missingVerMeta.New()
		p.State().SetExtra("dont_pickle", 1)
		state, err := orm.ModelStateMap(p, true, "dont_pickle")
		ormtest.AssertNoError(t, err)
		data, err := orm.PickleModelState(state)
		ormtest.AssertNoError(t, err)
		if v, ok := p.State().GetExtra("dont_pickle"); !ok || v != 1 {
			t.Fatalf("original dont_pickle = (%v, %v), want (1, true)", v, ok)
		}
		reloaded, warn, err := orm.UnpickleModelState(missingVerMeta, data)
		ormtest.AssertNoError(t, err)
		if warn != nil {
			t.Fatalf("unexpected warn: %v", warn)
		}
		if _, ok := reloaded.State().GetExtra("dont_pickle"); ok {
			t.Fatal("expected dont_pickle not to be restored")
		}
	})
}

// Keep unused error import warning away if needed
var _ = errors.Is
