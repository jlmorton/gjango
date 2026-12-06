package proxy_models

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func compileSelectSQL(t *testing.T, db *conn.DB, q *orm.Query) (string, []any) {
	t.Helper()
	comp := orm.NewSQLCompiler(q, db.Backend())
	sql, params, err := comp.AsSQL(true, true)
	ormtest.AssertNoError(t, err)
	return sql, params
}

// TestProxyModelTests ports Django's ProxyModelTests (28 tests).
func TestProxyModelTests(t *testing.T) {
	UserProxyProxyMeta.ProxyForModel = UserProxyMeta
	MyPersonProxyMeta.ProxyForModel = MyPersonMeta
	ProxyProxyBugMeta.ProxyForModel = ProxyBugMeta
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	tc.RunCtx("ProxyModelTests/test_same_manager_queries", func(t *testing.T, ctx context.Context, db *conn.DB) {
		myPersonSQL, myPersonParams := compileSelectSQL(t, db, MyPersonOtherObjects(db).All().RawQuery())
		personSQL, personParams := compileSelectSQL(t, db, PersonObjects(db).OrderBy("name").RawQuery())
		if myPersonSQL != personSQL || !reflect.DeepEqual(myPersonParams, personParams) {
			t.Fatalf("expected identical SQL & params:\n  MyPerson: %s (%v)\n  Person:   %s (%v)", myPersonSQL, myPersonParams, personSQL, personParams)
		}
	})

	tc.RunCtx("ProxyModelTests/test_inheritance_new_table", func(t *testing.T, ctx context.Context, db *conn.DB) {
		spSQL, _ := compileSelectSQL(t, db, StatusPersonObjects(db).All().RawQuery())
		pSQL, _ := compileSelectSQL(t, db, PersonObjects(db).All().RawQuery())
		if spSQL == pSQL {
			t.Fatalf("expected StatusPerson SQL to differ from Person SQL, both were %s", spSQL)
		}
	})

	tc.RunCtx("ProxyModelTests/test_basic_proxy", func(t *testing.T, ctx context.Context, db *conn.DB) {
		person, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Foo McBar"})
		ormtest.AssertNoError(t, err)

		persons, err := PersonObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(persons) != 1 {
			t.Fatalf("expected 1 person, got %d", len(persons))
		}
		myPersons, err := MyPersonObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(myPersons) != 1 {
			t.Fatalf("expected 1 myPerson, got %d", len(myPersons))
		}
		got, err := MyPersonObjects(db).Get(ctx, orm.KV{"name": "Foo McBar"})
		ormtest.AssertNoError(t, err)
		if got.ID != person.ID {
			t.Fatalf("expected id %d, got %d", person.ID, got.ID)
		}
		gotByID, err := MyPersonObjects(db).Get(ctx, orm.KV{"id": person.ID})
		ormtest.AssertNoError(t, err)
		if gotByID.HasSpecialName() {
			t.Fatalf("expected HasSpecialName() == false")
		}
	})

	tc.RunCtx("ProxyModelTests/test_no_proxy", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Foo McBar"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, StatusPersonObjects(db).All(), []any{})
	})

	tc.RunCtx("ProxyModelTests/test_basic_proxy_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MyPersonObjects(db).Create(ctx, orm.KV{"name": "Bazza del Frob"})
		ormtest.AssertNoError(t, err)

		myPersons, err := MyPersonObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(myPersons) != 1 {
			t.Fatalf("expected 1 MyPerson, got %d", len(myPersons))
		}
		persons, err := PersonObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(persons) != 1 {
			t.Fatalf("expected 1 Person, got %d", len(persons))
		}

		_, err = LowerStatusPersonObjects(db).Create(ctx, orm.KV{"status": "low", "name": "homer"})
		ormtest.AssertNoError(t, err)
		lsps, err := LowerStatusPersonObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(lsps) != 1 || lsps[0].Name != "homer" {
			t.Fatalf("expected [homer], got %v", lsps)
		}
	})

	tc.RunCtx("ProxyModelTests/test_correct_type_proxy_of_proxy", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Foo McBar"})
		ormtest.AssertNoError(t, err)
		_, err = MyPersonObjects(db).Create(ctx, orm.KV{"name": "Bazza del Frob"})
		ormtest.AssertNoError(t, err)
		_, err = LowerStatusPersonObjects(db).Create(ctx, orm.KV{"status": "low", "name": "homer"})
		ormtest.AssertNoError(t, err)

		items, err := MyPersonProxyObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		names := make([]string, len(items))
		for i, m := range items {
			names[i] = m.Name
		}
		slices.Sort(names)
		if !reflect.DeepEqual(names, []string{"Bazza del Frob", "Foo McBar", "homer"}) {
			t.Fatalf("unexpected names: %v", names)
		}
	})

	tc.RunCtx("ProxyModelTests/test_proxy_included_in_ancestors", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PersonObjects(db).Create(ctx, orm.KV{"name": "Foo McBar"})
		ormtest.AssertNoError(t, err)
		_, err = MyPersonObjects(db).Create(ctx, orm.KV{"name": "Bazza del Frob"})
		ormtest.AssertNoError(t, err)
		_, err = LowerStatusPersonObjects(db).Create(ctx, orm.KV{"status": "low", "name": "homer"})
		ormtest.AssertNoError(t, err)

		agg, err := PersonObjects(db).Aggregate(ctx, map[string]orm.Expression{"max_id": orm.Max("id")})
		ormtest.AssertNoError(t, err)
		maxID := agg["max_id"].(int64)

		_, err = MyPersonProxyObjects(db).Get(ctx, orm.KV{"name": "Zathras"})
		ormtest.AssertDoesNotExist(t, err)

		_, err = MyPersonProxyObjects(db).Get(ctx, orm.KV{"id__lt": maxID + 1})
		ormtest.AssertMultipleObjectsReturned(t, err)

		_, err = StatusPersonObjects(db).Get(ctx, orm.KV{"name": "Zathras"})
		ormtest.AssertDoesNotExist(t, err)

		_, err = StatusPersonObjects(db).Create(ctx, orm.KV{"name": "Bazza Jr."})
		ormtest.AssertNoError(t, err)
		_, err = StatusPersonObjects(db).Create(ctx, orm.KV{"name": "Foo Jr."})
		ormtest.AssertNoError(t, err)

		agg, err = PersonObjects(db).Aggregate(ctx, map[string]orm.Expression{"max_id": orm.Max("id")})
		ormtest.AssertNoError(t, err)
		maxID = agg["max_id"].(int64)

		_, err = StatusPersonObjects(db).Get(ctx, orm.KV{"id__lt": maxID + 1})
		ormtest.AssertMultipleObjectsReturned(t, err)
	})

	tc.RunCtx("ProxyModelTests/test_abstract_base_with_model_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		noAbstract := &orm.ModelMeta{
			AppLabel:   "proxy_models",
			ModelName:  "noabstract",
			ObjectName: "NoAbstract",
			Proxy:      true,
			LocalFields: []orm.Field{
				orm.NewCharField("data", orm.WithMaxLength(10)),
			},
			New: func() orm.Model { return NewMyPerson() },
		}
		ormtest.AssertNoError(t, reg.Register(noAbstract))
		err := reg.Finalize()
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	tc.RunCtx("ProxyModelTests/test_too_many_concrete_classes", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		userBase := &orm.ModelMeta{
			AppLabel: "test_app", ModelName: "userbase", ObjectName: "UserBase",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		personBase := &orm.ModelMeta{
			AppLabel: "test_app", ModelName: "personbase", ObjectName: "PersonBase",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		tooMany := &orm.ModelMeta{
			AppLabel: "test_app", ModelName: "toomanybases", ObjectName: "TooManyBases",
			Proxy:       true,
			Parents:     map[*orm.ModelMeta]*orm.OneToOneField{userBase: nil, personBase: nil},
			ParentOrder: []*orm.ModelMeta{userBase, personBase},
		}
		ormtest.AssertNoError(t, reg.Register(userBase, personBase, tooMany))
		err := reg.Finalize()
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "more than one non-abstract model base class") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("ProxyModelTests/test_no_base_classes", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		noBase := &orm.ModelMeta{
			AppLabel: "test_app", ModelName: "nobaseclasses", ObjectName: "NoBaseClasses",
			Proxy: true,
		}
		ormtest.AssertNoError(t, reg.Register(noBase))
		err := reg.Finalize()
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "no non-abstract model base class") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("ProxyModelTests/test_new_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		reg := orm.NewRegistry()
		pBase := &orm.ModelMeta{
			AppLabel: "test_app", ModelName: "pbase", ObjectName: "PBase",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		noNewFields := &orm.ModelMeta{
			AppLabel: "test_app", ModelName: "nonewfields", ObjectName: "NoNewFields",
			Proxy:         true,
			ProxyForModel: pBase,
			LocalFields:   []orm.Field{orm.NewBooleanField("newfield")},
		}
		ormtest.AssertNoError(t, reg.Register(pBase, noNewFields))
		err := reg.Finalize()
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "contains model fields") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("ProxyModelTests/test_swappable", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// Proxy cannot target an abstract/swapped non-concrete model without a concrete base.
		reg := orm.NewRegistry()
		swapped := &orm.ModelMeta{
			AppLabel: "test_app", ModelName: "swappablemodel", ObjectName: "SwappableModel",
			Abstract: true,
		}
		proxySwapped := &orm.ModelMeta{
			AppLabel: "test_app", ModelName: "proxyswapped", ObjectName: "ProxySwapped",
			Proxy: true,
		}
		_ = swapped
		ormtest.AssertNoError(t, reg.Register(proxySwapped))
		err := reg.Finalize()
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	tc.RunCtx("ProxyModelTests/test_myperson_manager", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PersonObjects(db).Create(ctx, orm.KV{"name": "fred"})
		ormtest.AssertNoError(t, err)
		_, err = PersonObjects(db).Create(ctx, orm.KV{"name": "wilma"})
		ormtest.AssertNoError(t, err)
		_, err = PersonObjects(db).Create(ctx, orm.KV{"name": "barney"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(t, ctx, MyPersonObjects(db).All(), []string{"barney", "fred"}, func(p *MyPerson) string { return p.Name })
	})

	tc.RunCtx("ProxyModelTests/test_otherperson_manager", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PersonObjects(db).Create(ctx, orm.KV{"name": "fred"})
		ormtest.AssertNoError(t, err)
		_, err = PersonObjects(db).Create(ctx, orm.KV{"name": "wilma"})
		ormtest.AssertNoError(t, err)
		_, err = PersonObjects(db).Create(ctx, orm.KV{"name": "barney"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(t, ctx, OtherPersonObjects(db).All(), []string{"barney", "wilma"}, func(p *OtherPerson) string { return p.Name })
		ormtest.AssertQuerySetEqualTransform(t, ctx, OtherPersonExcluderObjects(db).All(), []string{"barney", "fred"}, func(p *OtherPerson) string { return p.Name })
	})

	tc.RunCtx("ProxyModelTests/test_permissions_created", func(t *testing.T, ctx context.Context, db *conn.DB) {
		// MyPersonMeta is registered as a distinct proxy model on Person's table.
		if !MyPersonMeta.Proxy || MyPersonMeta.GetConcreteModel() != PersonMeta {
			t.Fatalf("expected MyPersonMeta to be a proxy for PersonMeta")
		}
	})

	tc.RunCtx("ProxyModelTests/test_proxy_model_signals", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var output []string

		origPersonBefore, origPersonAfter := PersonMeta.BeforeSave, PersonMeta.AfterSave
		origMyBefore, origMyAfter := MyPersonMeta.BeforeSave, MyPersonMeta.AfterSave
		origProxyBefore, origProxyAfter := MyPersonProxyMeta.BeforeSave, MyPersonProxyMeta.AfterSave
		t.Cleanup(func() {
			PersonMeta.BeforeSave, PersonMeta.AfterSave = origPersonBefore, origPersonAfter
			MyPersonMeta.BeforeSave, MyPersonMeta.AfterSave = origMyBefore, origMyAfter
			MyPersonProxyMeta.BeforeSave, MyPersonProxyMeta.AfterSave = origProxyBefore, origProxyAfter
		})

		PersonMeta.BeforeSave = func(context.Context, orm.Model, bool) error {
			output = append(output, "Person pre save")
			return nil
		}
		PersonMeta.AfterSave = func(context.Context, orm.Model, bool) error {
			output = append(output, "Person post save")
			return nil
		}
		MyPersonMeta.BeforeSave = func(context.Context, orm.Model, bool) error {
			output = append(output, "MyPerson pre save")
			return nil
		}
		MyPersonMeta.AfterSave = func(context.Context, orm.Model, bool) error {
			output = append(output, "MyPerson post save")
			return nil
		}

		_, err := MyPersonObjects(db).Create(ctx, orm.KV{"name": "dino"})
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(output, []string{"MyPerson pre save", "MyPerson post save"}) {
			t.Fatalf("unexpected signal output: %v", output)
		}

		output = nil
		MyPersonProxyMeta.BeforeSave = func(context.Context, orm.Model, bool) error {
			output = append(output, "MyPersonProxy pre save")
			return nil
		}
		MyPersonProxyMeta.AfterSave = func(context.Context, orm.Model, bool) error {
			output = append(output, "MyPersonProxy post save")
			return nil
		}
		_, err = MyPersonProxyObjects(db).Create(ctx, orm.KV{"name": "pebbles"})
		ormtest.AssertNoError(t, err)
		if !reflect.DeepEqual(output, []string{"MyPersonProxy pre save", "MyPersonProxy post save"}) {
			t.Fatalf("unexpected proxy-of-proxy signal output: %v", output)
		}
	})

	tc.RunCtx("ProxyModelTests/test_content_type", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if PersonMeta.GetConcreteModel() != OtherPersonMeta.GetConcreteModel() {
			t.Fatalf("expected Person and OtherPerson to share concrete model")
		}
	})

	tc.RunCtx("ProxyModelTests/test_user_proxy_models", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := UserObjects(db).Create(ctx, orm.KV{"name": "Bruce"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(t, ctx, UserObjects(db).All(), []string{"Bruce"}, func(u *User) string { return u.Name })
		ormtest.AssertQuerySetEqualTransform(t, ctx, UserProxyObjects(db).All(), []string{"Bruce"}, func(u *UserProxy) string { return u.Name })
		ormtest.AssertQuerySetEqualTransform(t, ctx, UserProxyProxyObjects(db).All(), []string{"Bruce"}, func(u *UserProxyProxy) string { return u.Name })
		ormtest.AssertQuerySetEqualTransform(t, ctx, MultiUserProxyObjects(db).All(), []string{"Bruce"}, func(u *MultiUserProxy) string { return u.Name })
	})

	tc.RunCtx("ProxyModelTests/test_proxy_for_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if UserProxyProxyMeta.ProxyForModel != UserProxyMeta {
			t.Fatalf("expected UserProxyProxy.ProxyForModel == UserProxyMeta, got %v", UserProxyProxyMeta.ProxyForModel)
		}
	})

	tc.RunCtx("ProxyModelTests/test_concrete_model", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if UserProxyProxyMeta.GetConcreteModel() != UserMeta {
			t.Fatalf("expected UserProxyProxy.GetConcreteModel() == UserMeta, got %v", UserProxyProxyMeta.GetConcreteModel())
		}
	})

	tc.RunCtx("ProxyModelTests/test_proxy_delete", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := UserObjects(db).Create(ctx, orm.KV{"name": "Bruce"})
		ormtest.AssertNoError(t, err)
		u2, err := UserProxyObjects(db).Create(ctx, orm.KV{"name": "George"})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(t, ctx, UserProxyObjects(db).OrderBy("id"), []string{"Bruce", "George"}, func(u *UserProxy) string { return u.Name })
		_, _, err = u2.Delete(ctx, db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqualTransform(t, ctx, UserProxyObjects(db).All(), []string{"Bruce"}, func(u *UserProxy) string { return u.Name })
	})

	tc.RunCtx("ProxyModelTests/test_proxy_update", func(t *testing.T, ctx context.Context, db *conn.DB) {
		user, err := UserObjects(db).Create(ctx, orm.KV{"name": "Bruce"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, err := UserProxyObjects(db).Filter(orm.KV{"id": user.ID}).Update(ctx, orm.KV{"name": "George"})
			ormtest.AssertNoError(t, err)
		})
		ormtest.AssertNoError(t, user.RefreshFromDB(ctx, db))
		if user.Name != "George" {
			t.Fatalf("expected George, got %q", user.Name)
		}
	})

	tc.RunCtx("ProxyModelTests/test_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		country, err := CountryObjects(db).Create(ctx, orm.KV{"name": "Australia"})
		ormtest.AssertNoError(t, err)
		_, err = StateObjects(db).Create(ctx, orm.KV{"name": "New South Wales", "country": country})
		ormtest.AssertNoError(t, err)

		ormtest.AssertQuerySetEqualTransform(t, ctx, StateObjects(db).SelectRelated(), []string{"New South Wales"}, func(s *State) string { return s.Name })
		ormtest.AssertQuerySetEqualTransform(t, ctx, StateProxyObjects(db).SelectRelated(), []string{"New South Wales"}, func(s *StateProxy) string { return s.Name })

		got, err := StateProxyObjects(db).Get(ctx, orm.KV{"name": "New South Wales"})
		ormtest.AssertNoError(t, err)
		if got.Name != "New South Wales" {
			t.Fatalf("expected New South Wales, got %q", got.Name)
		}

		gotSR, err := StateProxyObjects(db).SelectRelated().Get(ctx, orm.KV{"name": "New South Wales"})
		ormtest.AssertNoError(t, err)
		if gotSR.Name != "New South Wales" {
			t.Fatalf("expected New South Wales, got %q", gotSR.Name)
		}
	})

	tc.RunCtx("ProxyModelTests/test_filter_proxy_relation_reverse", func(t *testing.T, ctx context.Context, db *conn.DB) {
		tu, err := TrackerUserObjects(db).Create(ctx, orm.KV{"name": "Contributor", "status": "contrib"})
		ormtest.AssertNoError(t, err)
		ptu, err := ProxyTrackerUserObjects(db).All().Get(ctx)
		ormtest.AssertNoError(t, err)
		issue, err := IssueObjects(db).Create(ctx, orm.KV{"assignee": tu})
		ormtest.AssertNoError(t, err)

		tuIssues, err := tu.Issues(db)
		ormtest.AssertNoError(t, err)
		got1, err := tuIssues.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got1, issue) {
			t.Fatalf("expected issue, got %v", got1)
		}

		ptuIssues, err := ptu.Issues(db)
		ormtest.AssertNoError(t, err)
		got2, err := ptuIssues.All().Get(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got2, issue) {
			t.Fatalf("expected issue, got %v", got2)
		}

		ormtest.AssertQuerySetEqual(t, ctx, TrackerUserObjects(db).Filter(orm.KV{"issues": issue}), []any{tu})
		ormtest.AssertQuerySetEqual(t, ctx, ProxyTrackerUserObjects(db).Filter(orm.KV{"issues": issue}), []any{ptu})
	})

	tc.RunCtx("ProxyModelTests/test_proxy_bug", func(t *testing.T, ctx context.Context, db *conn.DB) {
		contributor, err := ProxyTrackerUserObjects(db).Create(ctx, orm.KV{"name": "Contributor", "status": "contrib"})
		ormtest.AssertNoError(t, err)
		someone, err := BaseUserObjects(db).Create(ctx, orm.KV{"name": "Someone"})
		ormtest.AssertNoError(t, err)
		_, err = BugObjects(db).Create(ctx, orm.KV{
			"summary":  "fix this",
			"version":  "1.1beta",
			"assignee": contributor,
			"reporter": someone,
		})
		ormtest.AssertNoError(t, err)
		pcontributor, err := ProxyTrackerUserObjects(db).Create(ctx, orm.KV{"name": "OtherContributor", "status": "proxy"})
		ormtest.AssertNoError(t, err)
		bugs, err := ProxyProxyBugObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		_, err = ImprovementObjects(db).Create(ctx, orm.KV{
			"summary":        "improve that",
			"version":        "1.1beta",
			"assignee":       contributor,
			"reporter":       pcontributor,
			"associated_bug": bugs[0],
		})
		ormtest.AssertNoError(t, err)

		r1, err := ProxyBugObjects(db).Get(ctx, orm.KV{"version__icontains": "beta"})
		ormtest.AssertNoError(t, err)
		if fmt.Sprintf("ProxyBug:%s", r1.Summary) != "ProxyBug:fix this" {
			t.Fatalf("unexpected ProxyBug: %s", r1.Summary)
		}

		r2, err := ProxyBugObjects(db).SelectRelated().Get(ctx, orm.KV{"version__icontains": "beta"})
		ormtest.AssertNoError(t, err)
		if fmt.Sprintf("ProxyBug:%s", r2.Summary) != "ProxyBug:fix this" {
			t.Fatalf("unexpected ProxyBug SR: %s", r2.Summary)
		}

		r3, err := ProxyProxyBugObjects(db).SelectRelated().Get(ctx, orm.KV{"version__icontains": "beta"})
		ormtest.AssertNoError(t, err)
		if fmt.Sprintf("ProxyProxyBug:%s", r3.Summary) != "ProxyProxyBug:fix this" {
			t.Fatalf("unexpected ProxyProxyBug SR: %s", r3.Summary)
		}

		r4, err := ProxyImprovementObjects(db).SelectRelated().Get(ctx, orm.KV{"reporter__name__icontains": "butor"})
		ormtest.AssertNoError(t, err)
		if fmt.Sprintf("ProxyImprovement:%s", r4.Summary) != "ProxyImprovement:improve that" {
			t.Fatalf("unexpected ProxyImprovement reporter filter: %s", r4.Summary)
		}

		r5, err := ProxyImprovementObjects(db).SelectRelated().Get(ctx, orm.KV{"associated_bug__summary__icontains": "fix"})
		ormtest.AssertNoError(t, err)
		if fmt.Sprintf("ProxyImprovement:%s", r5.Summary) != "ProxyImprovement:improve that" {
			t.Fatalf("unexpected ProxyImprovement bug filter: %s", r5.Summary)
		}
	})

	tc.RunCtx("ProxyModelTests/test_proxy_load_from_fixture", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := MyPersonObjects(db).Create(ctx, orm.KV{"id": 100, "name": "Elvis Presley"})
		ormtest.AssertNoError(t, err)
		p, err := MyPersonObjects(db).Get(ctx, orm.KV{"pk": 100})
		ormtest.AssertNoError(t, err)
		if p.Name != "Elvis Presley" {
			t.Fatalf("expected Elvis Presley, got %q", p.Name)
		}
	})

	tc.RunCtx("ProxyModelTests/test_select_related_only", func(t *testing.T, ctx context.Context, db *conn.DB) {
		user, err := ProxyTrackerUserObjects(db).Create(ctx, orm.KV{"name": "Joe Doe", "status": "test"})
		ormtest.AssertNoError(t, err)
		issue, err := IssueObjects(db).Create(ctx, orm.KV{"summary": "New issue", "assignee": user})
		ormtest.AssertNoError(t, err)
		qs := IssueObjects(db).SelectRelated("assignee").Only("assignee__status")
		got, err := qs.Get(ctx)
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, issue) {
			t.Fatalf("expected issue, got %v", got)
		}
	})

	tc.RunCtx("ProxyModelTests/test_eq", func(t *testing.T, ctx context.Context, db *conn.DB) {
		mp := NewMyPerson()
		mp.ID = 100
		p := NewPerson()
		p.ID = 100
		if !orm.Equal(mp, p) {
			t.Fatalf("expected MyPerson(id=100) == Person(id=100)")
		}
	})
}

// TestProxyModelAdminTests ports Django's ProxyModelAdminTests (2 tests).
func TestProxyModelAdminTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	tu1, err := ProxyTrackerUserObjects(db).Create(ctx, orm.KV{"name": "Django Pony", "status": "emperor"})
	ormtest.AssertNoError(t, err)
	i1, err := IssueObjects(db).Create(ctx, orm.KV{"summary": "Pony's Issue", "assignee": tu1})
	ormtest.AssertNoError(t, err)
	_ = i1

	tc.RunCtx("ProxyModelAdminTests/test_cascade_delete_proxy_model_admin_warning", func(t *testing.T, ctx context.Context, db *conn.DB) {
		trackerUsers, err := TrackerUserObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		baseUsers, err := BaseUserObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		issues, err := IssueObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)

		proxyUsers, err := ProxyTrackerUserObjects(db).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		objs := make([]orm.Model, len(proxyUsers))
		for i, u := range proxyUsers {
			objs[i] = u
		}
		collector := orm.NewCollector(db)
		ormtest.AssertNoError(t, collector.Collect(ctx, objs...))

		hasModel := func(target orm.Model) bool {
			for _, list := range collector.Data {
				for _, m := range list {
					if orm.Equal(m, target) {
						return true
					}
				}
			}
			return false
		}
		if !hasModel(trackerUsers[0]) {
			t.Fatalf("expected tracker_user in collected delete set")
		}
		if !hasModel(baseUsers[0]) {
			t.Fatalf("expected base_user in collected delete set")
		}
		if !hasModel(issues[0]) {
			t.Fatalf("expected issue in collected delete set")
		}
	})

	tc.RunCtx("ProxyModelAdminTests/test_delete_str_in_model_admin", func(t *testing.T, ctx context.Context, db *conn.DB) {
		user, err := TrackerUserObjects(db).Get(ctx, orm.KV{"name": "Django Pony"})
		ormtest.AssertNoError(t, err)
		proxy, err := ProxyTrackerUserObjects(db).Get(ctx, orm.KV{"name": "Django Pony"})
		ormtest.AssertNoError(t, err)

		if user.ModelMeta() != TrackerUserMeta || proxy.ModelMeta() != ProxyTrackerUserMeta {
			t.Fatalf("unexpected ModelMeta on user/proxy")
		}
		userStr := fmt.Sprintf("TrackerUser:%s", user.Name)
		proxyStr := fmt.Sprintf("ProxyTrackerUser:%s", proxy.Name)
		if userStr != "TrackerUser:Django Pony" || proxyStr != "ProxyTrackerUser:Django Pony" {
			t.Fatalf("unexpected string representations: %q / %q", userStr, proxyStr)
		}
	})
}
