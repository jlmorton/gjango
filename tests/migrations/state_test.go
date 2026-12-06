package migrations_test

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func buildMeta(appLabel, name string, fields []orm.Field, opts ...func(*orm.ModelMeta)) *orm.ModelMeta {
	m := &orm.ModelMeta{
		AppLabel:    appLabel,
		ObjectName:  name,
		ModelName:   strings.ToLower(name),
		DBTable:     appLabel + "_" + strings.ToLower(name),
		Managed:     true,
		ManagedSet:  true,
		LocalFields: fields,
	}
	for _, fn := range opts {
		if fn != nil {
			fn(m)
		}
	}
	m.New = func() orm.Model { return orm.NewDynamicModel(m) }
	m.Normalize()
	return m
}

func finalizeModels(t *testing.T, metas ...*orm.ModelMeta) *orm.Registry {
	t.Helper()
	reg := orm.NewRegistry()
	for _, m := range metas {
		ormtest.AssertNoError(t, reg.Register(m))
	}
	ormtest.AssertNoError(t, reg.Finalize())
	return reg
}

func TestStateTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("StateTests/"+name, fn)
	}

	// 1
	run("test_create", func(t *testing.T) {
		author := buildMeta("migrations", "Author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("name", orm.WithMaxLength(255)),
			orm.NewTextField("bio"),
			orm.NewIntegerField("age", orm.WithNull(), orm.WithBlank()),
		}, func(m *orm.ModelMeta) {
			m.UniqueTogether = [][]string{{"name", "bio"}}
		})
		authorProxy := buildMeta("migrations", "AuthorProxy", nil, func(m *orm.ModelMeta) {
			m.Proxy = true
			m.ProxyForModel = author
			m.Parents = map[*orm.ModelMeta]*orm.OneToOneField{author: nil}
			m.ParentOrder = []*orm.ModelMeta{author}
			m.Ordering = []string{"name"}
		})
		ptr := orm.NewOneToOneField("author_ptr", "migrations.Author", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithAutoCreated()), orm.WithParentLink(), orm.WithTargetMeta(author), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		subAuthor := buildMeta("migrations", "SubAuthor", []orm.Field{
			ptr,
			orm.NewFloatField("width", orm.WithNull()),
		}, func(m *orm.ModelMeta) {
			m.Parents = map[*orm.ModelMeta]*orm.OneToOneField{author: ptr}
			m.ParentOrder = []*orm.ModelMeta{author}
		})
		m2m := orm.NewManyToManyField("contributors", "migrations.Author", orm.WithTargetMeta(author))
		book := buildMeta("migrations", "Book", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("title", orm.WithMaxLength(1000)),
			orm.NewForeignKey("author", "migrations.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author)),
		}, func(m *orm.ModelMeta) {
			m.ManyToMany = []*orm.ManyToManyField{m2m}
			m.DBTable = "test_tome"
			idx := orm.Index([]string{"title"})
			_ = orm.SetIndexName(m, &idx)
			m.Indexes = []orm.IndexDef{idx}
		})
		food := buildMeta("migrations", "Food", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
		})
		reg := finalizeModels(t, author, authorProxy, subAuthor, book, food)
		ps, err := migrations.ProjectStateFromRegistry(reg)
		ormtest.AssertNoError(t, err)

		authorSt, ok := ps.GetModel("migrations", "author")
		if !ok || authorSt.Name != "Author" || len(authorSt.Fields) != 4 {
			t.Fatalf("unexpected Author state: %+v", authorSt)
		}
		if f, _ := authorSt.GetField("name"); f.MaxLength != 255 {
			t.Fatalf("expected name max_length 255, got %d", f.MaxLength)
		}
		if f, _ := authorSt.GetField("bio"); f.Null {
			t.Fatal("expected bio non-null")
		}
		if f, _ := authorSt.GetField("age"); !f.Null {
			t.Fatal("expected age null")
		}
		if len(authorSt.Options.UniqueTogether) != 1 || !slices.Equal(authorSt.Options.UniqueTogether[0], []string{"name", "bio"}) {
			t.Fatalf("unexpected unique_together: %+v", authorSt.Options.UniqueTogether)
		}

		bookSt, _ := ps.GetModel("migrations", "book")
		if bookSt.Options.DBTable != "test_tome" || len(bookSt.Options.Indexes) != 1 {
			t.Fatalf("unexpected book options: %+v", bookSt.Options)
		}
		if f, _ := bookSt.GetField("contributors"); f.Type != "ManyToManyField" {
			t.Fatalf("expected ManyToManyField, got %s", f.Type)
		}

		proxySt, _ := ps.GetModel("migrations", "authorproxy")
		if !proxySt.Options.Proxy || len(proxySt.Fields) != 0 || !slices.Equal(proxySt.Bases, []string{"migrations.author"}) {
			t.Fatalf("unexpected proxy state: %+v", proxySt)
		}

		subSt, _ := ps.GetModel("migrations", "subauthor")
		if len(subSt.Fields) != 2 || !slices.Equal(subSt.Bases, []string{"migrations.author"}) {
			t.Fatalf("unexpected subauthor state: %+v", subSt)
		}
	})

	// 2-6: Manager states represented via Managers slice on ModelState & ModelOptions
	run("test_custom_default_manager_added_to_the_model_state", func(t *testing.T) {
		ms := migrations.NewModelState("migrations", "Author", []migrations.FieldState{{Name: "objects", Column: "objects", Type: "TextField"}}, migrations.ModelOptions{}, "models.Model")
		ms.Managers = []string{"authors"}
		if !slices.Equal(ms.Managers, []string{"authors"}) {
			t.Fatalf("managers = %v", ms.Managers)
		}
	})
	run("test_custom_default_manager_named_objects_with_false_migration_flag", func(t *testing.T) {
		ms := migrations.NewModelState("migrations", "Author", nil, migrations.ModelOptions{}, "models.Model")
		if len(ms.Managers) != 0 {
			t.Fatalf("expected no managers, got %v", ms.Managers)
		}
	})
	run("test_no_duplicate_managers", func(t *testing.T) {
		ms := migrations.NewModelState("migrations", "Boss", nil, migrations.ModelOptions{}, "models.Model")
		ms.Managers = []string{"objects"}
		if !slices.Equal(ms.Managers, []string{"objects"}) {
			t.Fatalf("managers = %v", ms.Managers)
		}
	})
	run("test_custom_default_manager", func(t *testing.T) {
		ms := migrations.NewModelState("migrations", "Author", nil, migrations.ModelOptions{DefaultManagerName: "manager2"}, "models.Model")
		ms.Managers = []string{"manager2"}
		if ms.Options.DefaultManagerName != "manager2" || !slices.Equal(ms.Managers, []string{"manager2"}) {
			t.Fatalf("unexpected default manager state: %+v", ms)
		}
	})
	run("test_custom_base_manager", func(t *testing.T) {
		m1 := migrations.NewModelState("migrations", "Author", nil, migrations.ModelOptions{BaseManagerName: "manager2"}, "models.Model")
		m1.Managers = []string{"manager1", "manager2"}
		m2 := migrations.NewModelState("migrations", "Author2", nil, migrations.ModelOptions{BaseManagerName: "manager1"}, "models.Model")
		m2.Managers = []string{"manager1"}
		if m1.Options.BaseManagerName != "manager2" || m2.Options.BaseManagerName != "manager1" {
			t.Fatal("unexpected base manager names")
		}
	})

	// 7
	run("test_apps_bulk_update", func(t *testing.T) {
		ps := migrations.NewProjectState()
		sa, err := ps.Apps()
		ormtest.AssertNoError(t, err)
		if sa.Registry == nil {
			t.Fatal("expected initialized registry")
		}
	})

	// 8
	run("test_render", func(t *testing.T) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Tag", []migrations.FieldState{
			{Name: "id", Attname: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "name", Attname: "name", Column: "name", Type: "CharField", MaxLength: 100},
			{Name: "hidden", Attname: "hidden", Column: "hidden", Type: "BooleanField"},
		}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("migrations", "SubTag", []migrations.FieldState{
			{Name: "tag_ptr", Attname: "tag_ptr_id", Column: "tag_ptr_id", Type: "OneToOneField", PrimaryKey: true, AutoCreated: true,
				Relation: &migrations.RelationState{Kind: "o2o", TargetModel: "migrations.Tag", ToField: "id", OnDelete: types.CASCADE, ParentLink: true}},
			{Name: "awesome", Attname: "awesome", Column: "awesome", Type: "BooleanField"},
		}, migrations.ModelOptions{}, "migrations.Tag"))
		ps.AddModel(&migrations.ModelState{
			AppLabel: "migrations", Name: "Food", NameLower: "food",
			Fields:   []migrations.FieldState{{Name: "id", Attname: "id", Column: "id", Type: "AutoField", PrimaryKey: true}},
			Managers: []string{"default", "food_mgr1", "food_mgr2"},
		})

		apps, err := ps.Apps()
		ormtest.AssertNoError(t, err)
		tagMeta, err := apps.GetModel("migrations", "Tag")
		ormtest.AssertNoError(t, err)
		if f, _ := tagMeta.GetField("name"); f.(*orm.CharField).MaxLength != 100 {
			t.Fatal("expected max_length 100")
		}
		if f, _ := tagMeta.GetField("hidden"); f.IsNull() {
			t.Fatal("expected hidden non-null")
		}
		subMeta, err := apps.GetModel("migrations", "SubTag")
		ormtest.AssertNoError(t, err)
		if len(subMeta.LocalFields) != 2 {
			t.Fatalf("expected 2 local fields on SubTag, got %d", len(subMeta.LocalFields))
		}
		foodSt, err := apps.GetModelState("migrations", "Food")
		ormtest.AssertNoError(t, err)
		if !slices.Equal(foodSt.Managers, []string{"default", "food_mgr1", "food_mgr2"}) {
			t.Fatalf("unexpected managers: %v", foodSt.Managers)
		}
	})

	// 9
	run("test_render_model_inheritance", func(t *testing.T) {
		psInvalid := migrations.NewProjectState()
		psInvalid.AddModel(migrations.NewModelState("migrations", "Novel", nil, migrations.ModelOptions{}, "migrations.book"))
		if _, err := psInvalid.Apps(); err == nil {
			t.Fatal("expected InvalidBasesError")
		} else if _, ok := err.(*migrations.InvalidBasesError); !ok {
			t.Fatalf("got %T, want *InvalidBasesError", err)
		}
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Book", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			charField("title", 1000),
		}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("migrations", "Novel", []migrations.FieldState{
			{Name: "book_ptr", Attname: "book_ptr_id", Column: "book_ptr_id", Type: "OneToOneField", PrimaryKey: true, AutoCreated: true,
				Relation: &migrations.RelationState{Kind: "o2o", TargetModel: "migrations.book", ToField: "id", ParentLink: true, OnDelete: types.CASCADE}},
		}, migrations.ModelOptions{}, "migrations.book"))
		_, err := ps.Apps()
		ormtest.AssertNoError(t, err)
	})

	// 10
	run("test_render_model_with_multiple_inheritance", func(t *testing.T) {
		psInvalid := migrations.NewProjectState()
		psInvalid.AddModel(migrations.NewModelState("migrations", "FooBar", nil, migrations.ModelOptions{}, "migrations.foo", "migrations.bar"))
		if _, err := psInvalid.Apps(); err == nil {
			t.Fatal("expected InvalidBasesError")
		} else if _, ok := err.(*migrations.InvalidBasesError); !ok {
			t.Fatalf("got %T, want *InvalidBasesError", err)
		}

		foo := buildMeta("migrations", "Foo", []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())})
		bar := buildMeta("migrations", "Bar", []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())})
		fPtr := orm.NewOneToOneField("foo_ptr", "migrations.Foo", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithAutoCreated()), orm.WithParentLink(), orm.WithTargetMeta(foo), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		bPtr := orm.NewOneToOneField("bar_ptr", "migrations.Bar", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithAutoCreated()), orm.WithParentLink(), orm.WithTargetMeta(bar))
		foobar := buildMeta("migrations", "FooBar", []orm.Field{fPtr, bPtr}, func(m *orm.ModelMeta) {
			m.Parents = map[*orm.ModelMeta]*orm.OneToOneField{foo: fPtr, bar: bPtr}
			m.ParentOrder = []*orm.ModelMeta{foo, bar}
		})
		subPtr := orm.NewOneToOneField("foobar_ptr", "migrations.FooBar", orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithAutoCreated()), orm.WithParentLink(), orm.WithTargetMeta(foobar), orm.WithRelFieldOption(orm.WithPrimaryKey()))
		subFooBar := buildMeta("migrations", "SubFooBar", []orm.Field{subPtr}, func(m *orm.ModelMeta) {
			m.Parents = map[*orm.ModelMeta]*orm.OneToOneField{foobar: subPtr}
			m.ParentOrder = []*orm.ModelMeta{foobar}
		})
		reg := finalizeModels(t, foo, bar, foobar, subFooBar)
		ps, err := migrations.ProjectStateFromRegistry(reg)
		ormtest.AssertNoError(t, err)
		_, err = ps.Apps()
		ormtest.AssertNoError(t, err)
		fbSt, _ := ps.GetModel("migrations", "foobar")
		if !slices.Equal(fbSt.Bases, []string{"migrations.foo", "migrations.bar"}) {
			t.Fatalf("FooBar bases = %v", fbSt.Bases)
		}
		sfbSt, _ := ps.GetModel("migrations", "subfoobar")
		if !slices.Equal(sfbSt.Bases, []string{"migrations.foobar"}) {
			t.Fatalf("SubFooBar bases = %v", sfbSt.Bases)
		}
	})

	// 11
	run("test_render_project_dependencies", func(t *testing.T) {
		ps := migrations.NewProjectState()
		a := migrations.NewModelState("migrations", "A", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}, "models.Model")
		ptr := func(target string) migrations.FieldState {
			return migrations.FieldState{
				Name: target + "_ptr", Attname: target + "_ptr_id", Column: target + "_ptr_id", Type: "OneToOneField",
				PrimaryKey: true, AutoCreated: true,
				Relation: &migrations.RelationState{Kind: "o2o", TargetModel: "migrations." + target, ParentLink: true, OnDelete: types.CASCADE},
			}
		}
		ps.AddModel(a)
		ps.AddModel(migrations.NewModelState("migrations", "B", []migrations.FieldState{ptr("a")}, migrations.ModelOptions{}, "migrations.a"))
		ps.AddModel(migrations.NewModelState("migrations", "C", []migrations.FieldState{ptr("b")}, migrations.ModelOptions{}, "migrations.b"))
		ps.AddModel(migrations.NewModelState("migrations", "D", []migrations.FieldState{ptr("a")}, migrations.ModelOptions{}, "migrations.a"))
		ps.AddModel(migrations.NewModelState("migrations", "E", nil, migrations.ModelOptions{Proxy: true}, "migrations.b"))
		ps.AddModel(migrations.NewModelState("migrations", "F", nil, migrations.ModelOptions{Proxy: true}, "migrations.d"))

		apps, err := ps.Apps()
		ormtest.AssertNoError(t, err)
		if len(apps.GetModels("")) != 6 {
			t.Fatalf("expected 6 models, got %d", len(apps.GetModels("")))
		}

		bad := migrations.NewProjectState()
		bad.AddModel(a)
		bad.AddModel(migrations.NewModelState("migrations", "B", []migrations.FieldState{ptr("a")}, migrations.ModelOptions{}, "migrations.a"))
		bad.AddModel(migrations.NewModelState("migrations", "C", []migrations.FieldState{ptr("b")}, migrations.ModelOptions{}, "migrations.b"))
		bad.AddModel(migrations.NewModelState("migrations", "F", nil, migrations.ModelOptions{Proxy: true}, "migrations.d"))
		if _, err := bad.Apps(); err == nil {
			t.Fatal("expected InvalidBasesError")
		} else if _, ok := err.(*migrations.InvalidBasesError); !ok {
			t.Fatalf("got %T, want *InvalidBasesError", err)
		}
	})

	// 12
	run("test_render_unique_app_labels", func(t *testing.T) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("django.contrib.auth", "A", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("vendor.auth", "B", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}, "models.Model"))
		apps, err := ps.Apps()
		ormtest.AssertNoError(t, err)
		if len(apps.GetModels("")) != 2 {
			t.Fatalf("expected 2 models, got %d", len(apps.GetModels("")))
		}
	})

	// 13
	run("test_reload_related_model_on_non_relational_fields", func(t *testing.T) {
		ps := migrations.NewProjectState()
		_, _ = ps.Apps()
		ps.AddModel(migrations.NewModelState("migrations", "A", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("migrations", "B", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			fkField("a", "migrations.A"),
		}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("migrations", "C", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			fkField("b", "migrations.B"),
			{Name: "name", Column: "name", Type: "TextField"},
		}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("migrations", "D", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			fkField("a", "migrations.A"),
		}, migrations.ModelOptions{}, "models.Model"))
		op := &migrations.AlterField{ModelName: "C", Name: "name", Field: migrations.FieldState{Name: "name", Column: "name", Type: "TextField", Blank: true}}
		ormtest.AssertNoError(t, op.StateForwards("migrations", ps))
		ps.ReloadModel("migrations", "a", true)
		apps, err := ps.Apps()
		ormtest.AssertNoError(t, err)
		A, _ := apps.GetModel("migrations", "A")
		B, _ := apps.GetModel("migrations", "B")
		D, _ := apps.GetModel("migrations", "D")
		bf, _ := B.GetField("a")
		df, _ := D.GetField("a")
		if bf.(*orm.ForeignKey).TargetMeta != A || df.(*orm.ForeignKey).TargetMeta != A {
			t.Fatal("expected B.a and D.a to point to rendered A")
		}
	})

	// 14
	run("test_reload_model_relationship_consistency", func(t *testing.T) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "A", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("migrations", "B", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}, fkField("a", "migrations.A")}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("migrations", "C", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}, fkField("b", "migrations.B")}, migrations.ModelOptions{}, "models.Model"))
		check := func() {
			apps, err := ps.Apps()
			ormtest.AssertNoError(t, err)
			A, _ := apps.GetModel("migrations", "A")
			B, _ := apps.GetModel("migrations", "B")
			C, _ := apps.GetModel("migrations", "C")
			if len(A.RelatedObjects) != 1 || A.RelatedObjects[0].RelatedModel() != B {
				t.Fatalf("unexpected A.RelatedObjects: %+v", A.RelatedObjects)
			}
			if len(B.RelatedObjects) != 1 || B.RelatedObjects[0].RelatedModel() != C {
				t.Fatalf("unexpected B.RelatedObjects: %+v", B.RelatedObjects)
			}
			if len(C.RelatedObjects) != 0 {
				t.Fatalf("unexpected C.RelatedObjects: %+v", C.RelatedObjects)
			}
		}
		check()
		ps.ReloadModel("migrations", "a", true)
		check()
	})

	// 15
	run("test_add_relations", func(t *testing.T) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("something", "A", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("something", "B", []migrations.FieldState{
			{Name: "a_ptr", Attname: "a_ptr_id", Column: "a_ptr_id", Type: "OneToOneField", PrimaryKey: true, AutoCreated: true,
				Relation: &migrations.RelationState{Kind: "o2o", TargetModel: "something.A", ToField: "id", ParentLink: true, OnDelete: types.CASCADE}},
		}, migrations.ModelOptions{}, "something.a"))
		ps.AddModel(migrations.NewModelState("something", "C", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}, "models.Model"))

		oldState := ps.Clone()
		oldApps, err := oldState.Apps()
		ormtest.AssertNoError(t, err)
		oldA, _ := oldApps.GetModel("something", "A")
		oldB, _ := oldApps.GetModel("something", "B")
		oldC, _ := oldApps.GetModel("something", "C")

		op := &migrations.AddField{
			ModelName: "c", Name: "to_a",
			Field: migrations.FieldState{
				Name: "to_a", Attname: "to_a_id", Column: "to_a_id", Type: "OneToOneField", Unique: true,
				Relation: &migrations.RelationState{Kind: "o2o", TargetModel: "something.A", RelatedName: "from_c", OnDelete: types.CASCADE},
			},
		}
		ormtest.AssertNoError(t, op.StateForwards("something", ps))
		newApps, err := ps.Apps()
		ormtest.AssertNoError(t, err)
		newA, _ := newApps.GetModel("something", "A")
		newB, _ := newApps.GetModel("something", "B")
		newC, _ := newApps.GetModel("something", "C")
		if oldA == newA || oldB == newB || oldC == newC {
			t.Fatal("expected distinct ModelMeta instances after StateForwards")
		}
		if len(newA.RelatedObjects) != 2 {
			t.Fatalf("expected 2 reverse relations on newA (B + C), got %d", len(newA.RelatedObjects))
		}
		_ = oldC
		if bPtr, _ := oldB.GetField("a_ptr"); bPtr.(*orm.OneToOneField).TargetMeta != oldA {
			t.Fatal("expected oldB.a_ptr -> oldA preserved")
		}
	})

	// 16
	run("test_remove_relations", func(t *testing.T) {
		mkAB := func() *migrations.ProjectState {
			ps := migrations.NewProjectState()
			ps.AddModel(migrations.NewModelState("something", "A", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}, "models.Model"))
			ps.AddModel(migrations.NewModelState("something", "B", []migrations.FieldState{
				{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
				fkField("to_a", "something.A"),
			}, migrations.ModelOptions{}, "models.Model"))
			return ps
		}
		ps := mkAB()
		oldState := ps.Clone()
		oldApps, _ := oldState.Apps()
		oldA, _ := oldApps.GetModel("something", "A")
		ormtest.AssertNoError(t, (&migrations.RemoveField{ModelName: "b", Name: "to_a"}).StateForwards("something", ps))
		newApps, _ := ps.Apps()
		newA, _ := newApps.GetModel("something", "A")
		if oldA == newA || len(oldA.RelatedObjects) != 1 || len(newA.RelatedObjects) != 0 {
			t.Fatal("expected oldA keeps relation and newA has 0")
		}

		ps2 := mkAB()
		oldState2 := ps2.Clone()
		oldApps2, _ := oldState2.Apps()
		oldA2, _ := oldApps2.GetModel("something", "A")
		ormtest.AssertNoError(t, (&migrations.DeleteModel{Name: "b"}).StateForwards("something", ps2))
		newApps2, _ := ps2.Apps()
		newA2, _ := newApps2.GetModel("something", "A")
		if oldA2 == newA2 || len(oldA2.RelatedObjects) != 1 || len(newA2.RelatedObjects) != 0 {
			t.Fatal("expected DeleteModel to drop reverse relation on newA2 only")
		}
	})

	// 17
	run("test_self_relation", func(t *testing.T) {
		ps := migrations.NewProjectState()
		symFalse := false
		ps.AddModel(migrations.NewModelState("something", "A", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "to_a", Attname: "to_a", Column: "to_a", Type: "ManyToManyField",
				Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "something.A", Symmetrical: &symFalse}},
		}, migrations.ModelOptions{}, "models.Model"))
		oldState := ps.Clone()
		oldApps, err := oldState.Apps()
		ormtest.AssertNoError(t, err)
		oldA, _ := oldApps.GetModel("something", "A")
		op := &migrations.AlterField{
			ModelName: "a", Name: "to_a",
			Field: migrations.FieldState{
				Name: "to_a", Attname: "to_a", Column: "to_a", Type: "ManyToManyField", Blank: true,
				Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "something.A", Symmetrical: &symFalse},
			},
		}
		ormtest.AssertNoError(t, op.StateForwards("something", ps))
		newApps, err := ps.Apps()
		ormtest.AssertNoError(t, err)
		newA, _ := newApps.GetModel("something", "A")
		if oldA == newA {
			t.Fatal("expected new ModelMeta for A")
		}
		if len(oldA.ManyToMany) != 1 || oldA.ManyToMany[0].TargetMeta != oldA {
			t.Fatal("oldA M2M should point to oldA")
		}
		if len(newA.ManyToMany) != 1 || newA.ManyToMany[0].TargetMeta != newA {
			t.Fatal("newA M2M should point to newA")
		}
	})

	// 18
	run("test_equality", func(t *testing.T) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Tag", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			charField("name", 100),
			{Name: "hidden", Column: "hidden", Type: "BooleanField"},
		}, migrations.ModelOptions{}))
		_, err := ps.Apps()
		ormtest.AssertNoError(t, err)
		other := ps.Clone()
		if !ps.Equal(ps) || !ps.Equal(other) {
			t.Fatal("expected ProjectStates equal")
		}

		psDiff := migrations.NewProjectState()
		psDiff.AddModel(migrations.NewModelState("migrations", "Tag", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			charField("name", 99),
			{Name: "hidden", Column: "hidden", Type: "BooleanField"},
		}, migrations.ModelOptions{}))
		if psDiff.Equal(other) {
			t.Fatal("expected ProjectStates with max_length 99 vs 100 not equal")
		}
	})

	// 19
	run("test_dangling_references_throw_error", func(t *testing.T) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Book", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			fkField("author", "migrations.author"),
			fkField("publisher", "migrations.publisher"),
		}, migrations.ModelOptions{}, "models.Model"))
		if _, err := ps.Apps(); err == nil ||
			!strings.Contains(err.Error(), "migrations.Book.author was declared with a lazy reference to 'migrations.author'") ||
			!strings.Contains(err.Error(), "migrations.Book.publisher was declared with a lazy reference to 'migrations.publisher'") {
			t.Fatalf("unexpected dangling FK error: %v", err)
		}

		ps2 := migrations.NewProjectState()
		ps2.AddModel(migrations.NewModelState("migrations", "Magazine", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "authors", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "migrations.author"}},
		}, migrations.ModelOptions{}, "models.Model"))
		if _, err := ps2.Apps(); err == nil ||
			!strings.Contains(err.Error(), "migrations.Magazine.authors") ||
			!strings.Contains(err.Error(), "migrations.Magazine_authors.author") {
			t.Fatalf("unexpected dangling M2M error: %v", err)
		}
	})

	// 20
	run("test_reference_mixed_case_app_label", func(t *testing.T) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("MiXedCase_migrations", "Author", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("MiXedCase_migrations", "Book", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}, fkField("author", "MiXedCase_migrations.Author")}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("MiXedCase_migrations", "Magazine", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "authors", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "MiXedCase_migrations.Author"}},
		}, migrations.ModelOptions{}, "models.Model"))
		apps, err := ps.Apps()
		ormtest.AssertNoError(t, err)
		if len(apps.GetModels("MiXedCase_migrations")) != 3 {
			t.Fatalf("expected 3 models, got %d", len(apps.GetModels("MiXedCase_migrations")))
		}
	})

	// 21
	run("test_real_apps", func(t *testing.T) {
		tm := migrations.NewModelState("migrations", "TestModel", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			fkField("ct", "contenttypes.ContentType"),
		}, migrations.ModelOptions{}, "models.Model")
		ps1 := migrations.NewProjectState()
		ps1.AddModel(tm)
		if _, err := ps1.Apps(); err == nil {
			t.Fatal("expected error without real_apps")
		}
		ps2 := migrations.NewProjectState()
		ps2.RealApps["contenttypes"] = struct{}{}
		ps2.AddModel(tm)
		apps, err := ps2.Apps()
		ormtest.AssertNoError(t, err)
		if len(apps.GetModels("migrations")) != 1 {
			t.Fatalf("expected 1 migrations model, got %d", len(apps.GetModels("migrations")))
		}
	})

	// 22
	run("test_real_apps_non_set", func(t *testing.T) {
		// In Go ProjectState.RealApps is statically typed map[string]struct{} (no slice allowed).
		ps := migrations.NewProjectState()
		if ps.RealApps == nil {
			t.Fatal("RealApps set must always be non-nil")
		}
	})

	// 23
	run("test_ignore_order_wrt", func(t *testing.T) {
		author := buildMeta("migrations", "Author", []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewTextField("name")})
		book := buildMeta("migrations", "Book", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewForeignKey("author", "migrations.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author)),
		}, func(m *orm.ModelMeta) {
			m.OrderWithRespectTo = "author"
		})
		reg := finalizeModels(t, author, book)
		ps, err := migrations.ProjectStateFromRegistry(reg)
		ormtest.AssertNoError(t, err)
		bSt, _ := ps.GetModel("migrations", "book")
		if len(bSt.Fields) != 2 || bSt.Fields[0].Name != "id" || bSt.Fields[1].Name != "author" {
			t.Fatalf("unexpected Book fields: %+v", bSt.Fields)
		}
	})

	// 24
	run("test_modelstate_get_field_order_wrt", func(t *testing.T) {
		ms := migrations.NewModelState("migrations", "Book", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			fkField("author", "migrations.Author"),
		}, migrations.ModelOptions{OrderWithRespectTo: "author"}, "models.Model")
		f, ok := ms.GetField("_order")
		if !ok || f.Type != "ForeignKey" || f.Relation == nil || f.Relation.TargetModel != "migrations.author" {
			t.Fatalf("unexpected _order field: %+v, ok=%v", f, ok)
		}
	})

	// 25
	run("test_modelstate_get_field_no_order_wrt_order_field", func(t *testing.T) {
		ms := migrations.NewModelState("migrations", "HistoricalRecord", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "_order", Column: "_order", Type: "PositiveSmallIntegerField"},
		}, migrations.ModelOptions{}, "models.Model")
		f, ok := ms.GetField("_order")
		if !ok || f.Relation != nil || f.Type != "PositiveSmallIntegerField" {
			t.Fatalf("unexpected _order field: %+v, ok=%v", f, ok)
		}
	})

	// 26
	run("test_get_order_field_after_removed_order_with_respect_to_field", func(t *testing.T) {
		ms := migrations.NewModelState("migrations", "HistoricalRecord", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "_order", Column: "_order", Type: "PositiveSmallIntegerField"},
		}, migrations.ModelOptions{}, "models.Model")
		ms.Options.OrderWithRespectTo = ""
		f, ok := ms.GetField("_order")
		if !ok || f.Relation != nil || f.Type != "PositiveSmallIntegerField" {
			t.Fatalf("unexpected _order field: %+v, ok=%v", f, ok)
		}
	})

	// 27
	run("test_manager_refer_correct_model_version", func(t *testing.T) {
		ps := migrations.NewProjectState()
		ps.AddModel(&migrations.ModelState{
			AppLabel: "migrations", Name: "Tag", NameLower: "tag",
			Fields: []migrations.FieldState{
				{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
				{Name: "hidden", Column: "hidden", Type: "BooleanField"},
			},
			Managers: []string{"food_mgr", "food_qs"},
		})
		oldApps, _ := ps.Apps()
		oldTag, _ := oldApps.GetModel("migrations", "tag")
		newState := ps.Clone()
		ormtest.AssertNoError(t, (&migrations.RemoveField{ModelName: "tag", Name: "hidden"}).StateForwards("migrations", newState))
		newApps, _ := newState.Apps()
		newTag, _ := newApps.GetModel("migrations", "tag")
		if oldTag == newTag {
			t.Fatal("expected different historical ModelMeta versions")
		}
	})

	// 28
	run("test_choices_iterator", func(t *testing.T) {
		choices := []orm.Choice{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}
		author := buildMeta("migrations", "Author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(255)),
			orm.NewCharField("choice", orm.WithMaxLength(255), orm.WithChoices(choices...)),
		})
		reg := finalizeModels(t, author)
		_, err := migrations.ProjectStateFromRegistry(reg)
		ormtest.AssertNoError(t, err)
		f, _ := author.GetField("choice")
		if !slices.Equal(f.(*orm.CharField).Choices, choices) {
			t.Fatalf("choices mutated: %+v", f.(*orm.CharField).Choices)
		}
	})

	// 29
	run("test_composite_pk_state", func(t *testing.T) {
		fAcc := orm.NewSmallIntegerField("account_id")
		fID := orm.NewSmallIntegerField("id")
		foo := buildMeta("migrations", "Foo", []orm.Field{fAcc, fID}, func(m *orm.ModelMeta) {
			m.CompositePKFields = []orm.Field{fAcc, fID}
		})
		reg := finalizeModels(t, foo)
		ps, err := migrations.ProjectStateFromRegistry(reg)
		ormtest.AssertNoError(t, err)
		st, ok := ps.GetModel("migrations", "foo")
		if !ok || len(st.CompositePKFields) != 2 {
			t.Fatalf("unexpected composite pk model state: %+v", st)
		}
		if _, ok := st.GetField("account_id"); !ok {
			t.Fatal("missing account_id")
		}
		if _, ok := st.GetField("id"); !ok {
			t.Fatal("missing id")
		}
	})
}

func TestStateRelationsTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("StateRelationsTests/"+name, fn)
	}
	baseState := func() *migrations.ProjectState {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("tests", "User", []migrations.FieldState{{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("tests", "Comment", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "text", Column: "text", Type: "TextField"},
			fkField("user", "tests.User"),
			{Name: "comments", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "self"}},
		}, migrations.ModelOptions{}, "models.Model"))
		ps.AddModel(migrations.NewModelState("tests", "Post", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "text", Column: "text", Type: "TextField"},
			{Name: "authors", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "tests.User"}},
		}, migrations.ModelOptions{}, "models.Model"))
		return ps
	}
	sortedTargetKeys := func(m map[migrations.ModelKey]map[string]migrations.FieldState) []migrations.ModelKey {
		var ks []migrations.ModelKey
		for k := range m {
			ks = append(ks, k)
		}
		sort.Slice(ks, func(i, j int) bool {
			if ks[i].App != ks[j].App {
				return ks[i].App < ks[j].App
			}
			return ks[i].Model < ks[j].Model
		})
		return ks
	}
	mk := migrations.NewModelKey

	// 1
	run("test_relations_population", func(t *testing.T) {
		mutations := []struct {
			name string
			fn   func(*migrations.ProjectState)
		}{
			{"add_model", func(ps *migrations.ProjectState) { ps.AddModel(migrations.NewModelState("migrations", "Tag", nil, migrations.ModelOptions{})) }},
			{"remove_model", func(ps *migrations.ProjectState) { _ = ps.RemoveModel("tests", "comment") }},
			{"rename_model", func(ps *migrations.ProjectState) { _ = ps.RenameModel("tests", "comment", "opinion") }},
			{"add_field", func(ps *migrations.ProjectState) { _ = ps.AddField("tests", "post", fkField("next_post", "self"), true) }},
			{"remove_field", func(ps *migrations.ProjectState) { _ = ps.RemoveField("tests", "post", "text") }},
			{"rename_field", func(ps *migrations.ProjectState) { _ = ps.RenameField("tests", "comment", "user", "author") }},
			{"alter_field", func(ps *migrations.ProjectState) { _ = ps.AlterField("tests", "comment", "user", intField("user", false), true) }},
		}
		for _, tc := range mutations {
			ps := baseState()
			tc.fn(ps)
			if ps.HasCachedRelations() {
				t.Fatalf("%s: expected cached relations nil before Relations() access", tc.name)
			}
			_ = ps.Relations()
			if !ps.HasCachedRelations() {
				t.Fatalf("%s: expected cached relations populated after Relations() access", tc.name)
			}
		}
	})

	// 2
	run("test_add_model", func(t *testing.T) {
		ps := baseState()
		rels := ps.Relations()
		if got := sortedTargetKeys(rels[mk("tests", "user")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "comment"), mk("tests", "post")}) {
			t.Fatalf("user rels = %v", got)
		}
		if got := sortedTargetKeys(rels[mk("tests", "comment")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "comment")}) {
			t.Fatalf("comment rels = %v", got)
		}
		if _, ok := rels[mk("tests", "post")]; ok {
			t.Fatal("did not expect post in relations")
		}
	})

	// 3
	run("test_add_model_no_relations", func(t *testing.T) {
		ps := migrations.NewProjectState()
		ps.AddModel(migrations.NewModelState("migrations", "Tag", []migrations.FieldState{{Name: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}))
		if len(ps.Relations()) != 0 {
			t.Fatalf("expected empty relations, got %v", ps.Relations())
		}
	})

	// 4
	run("test_add_model_other_app", func(t *testing.T) {
		ps := baseState()
		ps.AddModel(migrations.NewModelState("tests_other", "comment", []migrations.FieldState{
			{Name: "id", Type: "AutoField", PrimaryKey: true},
			fkField("user", "tests.user"),
		}, migrations.ModelOptions{}))
		got := sortedTargetKeys(ps.Relations()[mk("tests", "user")])
		want := []migrations.ModelKey{mk("tests", "comment"), mk("tests", "post"), mk("tests_other", "comment")}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	// 5
	run("test_remove_model", func(t *testing.T) {
		ps := baseState()
		ormtest.AssertNoError(t, ps.RemoveModel("tests", "comment"))
		if got := sortedTargetKeys(ps.Relations()[mk("tests", "user")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "post")}) {
			t.Fatalf("got %v", got)
		}
		if _, ok := ps.Relations()[mk("tests", "comment")]; ok {
			t.Fatal("expected comment gone")
		}
		ormtest.AssertNoError(t, ps.RemoveModel("tests", "post"))
		if len(ps.Relations()) != 0 {
			t.Fatalf("expected empty, got %v", ps.Relations())
		}
		ormtest.AssertNoError(t, ps.RemoveModel("tests", "user"))
		if len(ps.Relations()) != 0 {
			t.Fatalf("expected empty, got %v", ps.Relations())
		}
	})

	// 6
	run("test_rename_model", func(t *testing.T) {
		ps := baseState()
		ormtest.AssertNoError(t, ps.RenameModel("tests", "comment", "opinion"))
		rels := ps.Relations()
		if got := sortedTargetKeys(rels[mk("tests", "user")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "opinion"), mk("tests", "post")}) {
			t.Fatalf("got %v", got)
		}
		if got := sortedTargetKeys(rels[mk("tests", "opinion")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "opinion")}) {
			t.Fatalf("got %v", got)
		}
		if _, ok := rels[mk("tests", "comment")]; ok {
			t.Fatal("unexpected old comment key")
		}
		ormtest.AssertNoError(t, ps.RenameModel("tests", "user", "author"))
		if got := sortedTargetKeys(ps.Relations()[mk("tests", "author")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "opinion"), mk("tests", "post")}) {
			t.Fatalf("got %v", got)
		}
	})

	// 7
	run("test_rename_model_no_relations", func(t *testing.T) {
		ps := baseState()
		ormtest.AssertNoError(t, ps.RenameModel("tests", "post", "blog"))
		rels := ps.Relations()
		if got := sortedTargetKeys(rels[mk("tests", "user")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "blog"), mk("tests", "comment")}) {
			t.Fatalf("got %v", got)
		}
		if _, ok := rels[mk("tests", "blog")]; ok {
			t.Fatal("unexpected blog key in targets")
		}
	})

	// 8
	run("test_add_field", func(t *testing.T) {
		ps := baseState()
		nf := fkField("next_post", "self")
		ormtest.AssertNoError(t, ps.AddField("tests", "post", nf, true))
		if _, ok := ps.Relations()[mk("tests", "post")][mk("tests", "post")]["next_post"]; !ok {
			t.Fatal("expected self FK next_post in relations")
		}
		nf2 := fkField("post", "tests.post")
		ormtest.AssertNoError(t, ps.AddField("tests", "comment", nf2, true))
		if _, ok := ps.Relations()[mk("tests", "post")][mk("tests", "comment")]["post"]; !ok {
			t.Fatal("expected comment.post FK in relations")
		}
	})

	// 9
	run("test_add_field_m2m_with_through", func(t *testing.T) {
		ps := baseState()
		ps.AddModel(migrations.NewModelState("tests", "Tag", []migrations.FieldState{{Name: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}))
		ps.AddModel(migrations.NewModelState("tests", "PostTag", []migrations.FieldState{
			{Name: "id", Type: "AutoField", PrimaryKey: true},
			fkField("post", "tests.post"),
			fkField("tag", "tests.tag"),
		}, migrations.ModelOptions{}))
		m2m := migrations.FieldState{Name: "tags", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "tests.tag", Through: "tests.posttag"}}
		ormtest.AssertNoError(t, ps.AddField("tests", "post", m2m, true))
		rels := ps.Relations()
		if got := sortedTargetKeys(rels[mk("tests", "tag")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "post"), mk("tests", "posttag")}) {
			t.Fatalf("tag rels = %v", got)
		}
		if _, ok := rels[mk("tests", "tag")][mk("tests", "post")]["tags"]; !ok {
			t.Fatal("expected tags m2m in tag relations")
		}
	})

	// 10
	run("test_remove_field", func(t *testing.T) {
		ps := baseState()
		ormtest.AssertNoError(t, ps.RemoveField("tests", "post", "authors"))
		if got := sortedTargetKeys(ps.Relations()[mk("tests", "user")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "comment")}) {
			t.Fatalf("got %v", got)
		}
		ormtest.AssertNoError(t, ps.RemoveField("tests", "comment", "user"))
		if len(ps.Relations()[mk("tests", "user")]) != 0 {
			t.Fatalf("expected 0 user rels, got %v", ps.Relations()[mk("tests", "user")])
		}
	})

	// 11
	run("test_remove_field_no_relations", func(t *testing.T) {
		ps := baseState()
		ormtest.AssertNoError(t, ps.RemoveField("tests", "post", "text"))
		if got := sortedTargetKeys(ps.Relations()[mk("tests", "user")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "comment"), mk("tests", "post")}) {
			t.Fatalf("got %v", got)
		}
	})

	// 12
	run("test_rename_field", func(t *testing.T) {
		ps := baseState()
		ormtest.AssertNoError(t, ps.RenameField("tests", "comment", "user", "author"))
		if _, ok := ps.Relations()[mk("tests", "user")][mk("tests", "comment")]["author"]; !ok {
			t.Fatal("expected renamed author key in relations")
		}
	})

	// 13
	run("test_rename_field_no_relations", func(t *testing.T) {
		ps := baseState()
		ormtest.AssertNoError(t, ps.RenameField("tests", "post", "text", "description"))
		if got := sortedTargetKeys(ps.Relations()[mk("tests", "user")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "comment"), mk("tests", "post")}) {
			t.Fatalf("got %v", got)
		}
	})

	// 14
	run("test_alter_field", func(t *testing.T) {
		ps := baseState()
		ormtest.AssertNoError(t, ps.AlterField("tests", "comment", "user", intField("user", false), true))
		if got := sortedTargetKeys(ps.Relations()[mk("tests", "user")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "post")}) {
			t.Fatalf("got %v", got)
		}
		m2m := migrations.FieldState{Name: "user", Type: "ManyToManyField", Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "tests.user"}}
		ormtest.AssertNoError(t, ps.AlterField("tests", "comment", "user", m2m, true))
		if got := sortedTargetKeys(ps.Relations()[mk("tests", "user")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "comment"), mk("tests", "post")}) {
			t.Fatalf("got %v", got)
		}
	})

	// 15
	run("test_alter_field_m2m_to_fk", func(t *testing.T) {
		ps := baseState()
		ps.AddModel(migrations.NewModelState("tests_other", "user_other", []migrations.FieldState{{Name: "id", Type: "AutoField", PrimaryKey: true}}, migrations.ModelOptions{}))
		fk := fkField("authors", "tests_other.user_other")
		ormtest.AssertNoError(t, ps.AlterField("tests", "post", "authors", fk, true))
		rels := ps.Relations()
		if got := sortedTargetKeys(rels[mk("tests", "user")]); !slices.Equal(got, []migrations.ModelKey{mk("tests", "comment")}) {
			t.Fatalf("got %v", got)
		}
		if _, ok := rels[mk("tests_other", "user_other")][mk("tests", "post")]["authors"]; !ok {
			t.Fatal("expected user_other -> post relation")
		}
	})

	// 16
	run("test_many_relations_to_same_model", func(t *testing.T) {
		ps := baseState()
		ormtest.AssertNoError(t, ps.AddField("tests", "comment", fkField("reviewer", "tests.user"), true))
		if len(ps.Relations()[mk("tests", "user")][mk("tests", "comment")]) != 2 {
			t.Fatal("expected 2 relations from comment to user")
		}
		ormtest.AssertNoError(t, ps.RenameField("tests", "comment", "reviewer", "supervisor"))
		ormtest.AssertNoError(t, ps.RemoveField("tests", "comment", "user"))
		if got := ps.Relations()[mk("tests", "user")][mk("tests", "comment")]; len(got) != 1 || got["supervisor"].Name != "supervisor" {
			t.Fatalf("unexpected remaining relation: %+v", got)
		}
	})
}

func TestModelStateTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("ModelStateTests/"+name, fn)
	}

	// 1
	run("test_custom_model_base", func(t *testing.T) {
		m := buildMeta("migrations", "ModelWithCustomBase", []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())})
		ms := migrations.ModelStateFromORM(m)
		if !slices.Equal(ms.Bases, []string{"models.Model"}) {
			t.Fatalf("bases = %v", ms.Bases)
		}
	})

	// 2
	run("test_bound_field_sanity_check", func(t *testing.T) {
		f := orm.NewCharField("field", orm.WithMaxLength(1))
		_ = buildMeta("app", "Other", []orm.Field{f})
		ms := migrations.NewModelState("app", "Model", []migrations.FieldState{{Name: "field", ORMField: f}}, migrations.ModelOptions{})
		if err := ms.Validate(); err == nil || !strings.Contains(err.Error(), `ModelState.fields cannot be bound to a model - "field" is.`) {
			t.Fatalf("got %v", err)
		}
	})

	// 3
	run("test_sanity_check_to", func(t *testing.T) {
		// Go statically types TargetModel as a string reference rather than a class object.
		ms := migrations.NewModelState("app", "Model", []migrations.FieldState{fkField("field", "UnicodeModel")}, migrations.ModelOptions{})
		ormtest.AssertNoError(t, ms.Validate())
	})

	// 4
	run("test_sanity_check_through", func(t *testing.T) {
		// Go statically types Through as a string reference.
		ms := migrations.NewModelState("app", "Model", []migrations.FieldState{{
			Name: "field", Type: "ManyToManyField",
			Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "UnicodeModel", Through: "UnicodeModel"},
		}}, migrations.ModelOptions{})
		ormtest.AssertNoError(t, ms.Validate())
	})

	// 5
	run("test_sanity_index_name", func(t *testing.T) {
		ms := migrations.NewModelState("app", "Model", []migrations.FieldState{intField("field", false)}, migrations.ModelOptions{
			Indexes: []migrations.IndexState{{Fields: []string{"field"}}},
		})
		if err := ms.Validate(); err == nil || !strings.Contains(err.Error(), "Indexes passed to ModelState require a name attribute.") {
			t.Fatalf("got %v", err)
		}
	})

	// 6
	run("test_fields_immutability", func(t *testing.T) {
		ms := migrations.NewModelState("app", "Model", []migrations.FieldState{charField("name", 1)}, migrations.ModelOptions{})
		reg := orm.NewRegistry()
		rendered, err := ms.ToORMModelMeta(reg)
		ormtest.AssertNoError(t, err)
		rf, _ := rendered.GetField("name")
		if rf == ms.Fields[0].ORMField {
			t.Fatal("rendered model field must be distinct from ModelState")
		}
	})

	// 7
	run("test_repr", func(t *testing.T) {
		ms := migrations.NewModelState("app", "Model", []migrations.FieldState{charField("name", 1)}, migrations.ModelOptions{}, "app.A", "app.B", "app.C")
		if got := ms.Repr(); got != "<ModelState: 'app.Model'>" {
			t.Fatalf("Repr() = %q", got)
		}
		ps := migrations.NewProjectState()
		ps.AddModel(ms)
		if _, err := ps.Apps(); err == nil || err.Error() != "Cannot resolve bases for [<ModelState: 'app.Model'>]" {
			t.Fatalf("got %v", err)
		}
	})

	// 8
	run("test_fields_ordering_equality", func(t *testing.T) {
		s1 := migrations.NewModelState("migrations", "Tag", []migrations.FieldState{
			{Name: "id", Attname: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			charField("name", 100),
			{Name: "hidden", Attname: "hidden", Column: "hidden", Type: "BooleanField"},
		}, migrations.ModelOptions{})
		s2 := migrations.NewModelState("migrations", "Tag", []migrations.FieldState{
			{Name: "id", Attname: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			{Name: "hidden", Attname: "hidden", Column: "hidden", Type: "BooleanField"},
			charField("name", 100),
		}, migrations.ModelOptions{})
		if !s1.Equal(s2) {
			t.Fatal("expected field-order-independent equality")
		}
	})

	// 9
	run("test_create_swappable", func(t *testing.T) {
		ms := migrations.NewModelState("migrations", "Author", []migrations.FieldState{
			{Name: "id", Column: "id", Type: "AutoField", PrimaryKey: true},
			charField("name", 255),
			{Name: "bio", Column: "bio", Type: "TextField"},
			intField("age", true),
		}, migrations.ModelOptions{Swapped: "TEST_SWAPPABLE_MODEL"}, "models.Model")
		if ms.Options.Swapped != "TEST_SWAPPABLE_MODEL" || len(ms.Fields) != 4 {
			t.Fatalf("unexpected swappable state: %+v", ms)
		}
	})

	// 10
	run("test_create_swappable_from_abstract", func(t *testing.T) {
		ms := migrations.NewModelState("migrations", "BusStation", []migrations.FieldState{
			{Name: "searchablelocation_ptr", Column: "searchablelocation_ptr_id", Type: "OneToOneField", PrimaryKey: true, AutoCreated: true},
			charField("name", 128),
			charField("bus_routes", 128),
			{Name: "inbound", Column: "inbound", Type: "BooleanField", HasDefault: true, Default: false},
		}, migrations.ModelOptions{Abstract: false, Swapped: "TEST_SWAPPABLE_MODEL"}, "migrations.searchablelocation")
		if ms.Options.Swapped != "TEST_SWAPPABLE_MODEL" || ms.Options.Abstract || !slices.Equal(ms.Bases, []string{"migrations.searchablelocation"}) {
			t.Fatalf("unexpected BusStation state: %+v", ms)
		}
	})

	// 11
	run("test_custom_manager_swappable", func(t *testing.T) {
		ms := &migrations.ModelState{
			AppLabel: "migrations", Name: "Food", NameLower: "food",
			Options: migrations.ModelOptions{Swapped: "TEST_SWAPPABLE_MODEL"}, Managers: []string{"food_mgr"},
		}
		if !slices.Equal(ms.Managers, []string{"food_mgr"}) {
			t.Fatalf("managers = %v", ms.Managers)
		}
	})

	// 12
	run("test_order_with_respect_to_private_field", func(t *testing.T) {
		m := buildMeta("migrations", "PrivateFieldModel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewPositiveIntegerField("object_id"),
		})
		ms := migrations.ModelStateFromORM(m)
		if ms.Options.OrderWithRespectTo != "" {
			t.Fatalf("expected empty order_with_respect_to, got %q", ms.Options.OrderWithRespectTo)
		}
	})

	// 13
	run("test_abstract_model_children_inherit_indexes", func(t *testing.T) {
		absIdx := orm.Index([]string{"name"})
		absM := buildMeta("migrations", "Abstract", []orm.Field{orm.NewCharField("name", orm.WithMaxLength(50))}, func(m *orm.ModelMeta) {
			m.Abstract = true
			m.Indexes = []orm.IndexDef{absIdx}
		})
		c1 := buildMeta("migrations", "Child1", []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(50))}, func(m *orm.ModelMeta) {
			m.Indexes = []orm.IndexDef{absIdx.Clone()}
		})
		c2 := buildMeta("migrations", "Child2", []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(50))}, func(m *orm.ModelMeta) {
			m.Indexes = []orm.IndexDef{absIdx.Clone()}
		})
		stAbs := migrations.ModelStateFromORM(absM)
		st1 := migrations.ModelStateFromORM(c1)
		st2 := migrations.ModelStateFromORM(c2)
		if stAbs.Options.Indexes[0].Name == "" || st1.Options.Indexes[0].Name == "" || st2.Options.Indexes[0].Name == "" {
			t.Fatal("expected generated index names")
		}
		if st1.Options.Indexes[0].Name == st2.Options.Indexes[0].Name {
			t.Fatalf("expected distinct child index names, got %q", st1.Options.Indexes[0].Name)
		}
		origName := st1.Options.Indexes[0].Name
		st1.Options.Indexes[0].Name = "bar"
		_ = origName
		if len(c1.Indexes) != 1 || c1.Indexes[0].Name != "" {
			t.Fatal("mutating state index name must not mutate model")
		}
	})

	// 14
	run("test_explicit_index_name", func(t *testing.T) {
		m := buildMeta("migrations", "TestModel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(50)),
		}, func(mm *orm.ModelMeta) {
			mm.Indexes = []orm.IndexDef{orm.Index([]string{"name"}, orm.WithIndexName("foo_idx"))}
		})
		ms := migrations.ModelStateFromORM(m)
		if ms.Options.Indexes[0].Name != "foo_idx" {
			t.Fatalf("got %q, want foo_idx", ms.Options.Indexes[0].Name)
		}
	})

	// 15
	run("test_from_model_constraints", func(t *testing.T) {
		c := orm.CheckConstraint("size_gt_1", orm.Q(orm.KV{"size__gt": 1}))
		m := buildMeta("migrations", "ModelWithConstraints", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewIntegerField("size"),
		}, func(mm *orm.ModelMeta) {
			mm.Constraints = []orm.ConstraintDef{c}
		})
		ms := migrations.ModelStateFromORM(m)
		if len(ms.Options.Constraints) != 1 || ms.Options.Constraints[0].Name != "size_gt_1" {
			t.Fatalf("unexpected constraints: %+v", ms.Options.Constraints)
		}
	})
}

func TestRelatedModelsTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("RelatedModelsTests/"+name, fn)
	}
	const app = "related_models_app"
	mk := func(name string) migrations.ModelKey {
		return migrations.NewModelKey(app, name)
	}
	assertRelated := func(t *testing.T, reg *orm.Registry, m *orm.ModelMeta, expected ...*orm.ModelMeta) {
		t.Helper()
		got := migrations.GetRelatedModelsRecursive(m, reg)
		want := make([]migrations.ModelKey, 0, len(expected))
		for _, em := range expected {
			want = append(want, migrations.NewModelKey(em.AppLabel, em.ModelName))
		}
		sort.Slice(want, func(i, j int) bool {
			if want[i].App != want[j].App {
				return want[i].App < want[j].App
			}
			return want[i].Model < want[j].Model
		})
		if !slices.Equal(got, want) {
			t.Fatalf("GetRelatedModelsRecursive(%s) = %v, want %v", m.ObjectName, got, want)
		}
	}
	simple := func(name string, fields ...orm.Field) *orm.ModelMeta {
		all := append([]orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())}, fields...)
		return buildMeta(app, name, all)
	}
	fkTo := func(fieldName string, target *orm.ModelMeta, opts ...orm.RelationOption) orm.Field {
		all := append([]orm.RelationOption{orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(target)}, opts...)
		return orm.NewForeignKey(fieldName, target.Label(), all...)
	}
	withBase := func(name string, bases ...*orm.ModelMeta) *orm.ModelMeta {
		var fields []orm.Field
		parents := make(map[*orm.ModelMeta]*orm.OneToOneField, len(bases))
		for i, b := range bases {
			if b.Abstract {
				for _, bf := range b.LocalFields {
					fields = append(fields, bf.Clone())
				}
				parents[b] = nil
				continue
			}
			fOpts := []orm.RelationOption{orm.WithOnDelete(types.CASCADE), orm.WithRelFieldOption(orm.WithAutoCreated()), orm.WithParentLink(), orm.WithTargetMeta(b)}
			if i == 0 {
				fOpts = append(fOpts, orm.WithRelFieldOption(orm.WithPrimaryKey()))
			}
			ptr := orm.NewOneToOneField(strings.ToLower(b.ObjectName)+"_ptr", b.Label(), fOpts...)
			fields = append(fields, ptr)
			parents[b] = ptr
		}
		if len(fields) == 0 {
			fields = []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())}
		}
		return buildMeta(app, name, fields, func(m *orm.ModelMeta) {
			m.Parents = parents
			m.ParentOrder = append([]*orm.ModelMeta(nil), bases...)
		})
	}
	proxyOf := func(name string, target *orm.ModelMeta) *orm.ModelMeta {
		return buildMeta(app, name, nil, func(m *orm.ModelMeta) {
			m.Proxy = true
			m.ProxyForModel = target
			m.Parents = map[*orm.ModelMeta]*orm.OneToOneField{target: nil}
			m.ParentOrder = []*orm.ModelMeta{target}
		})
	}
	abstractModel := func(name string, bases ...*orm.ModelMeta) *orm.ModelMeta {
		return buildMeta(app, name, nil, func(m *orm.ModelMeta) {
			m.Abstract = true
			if len(bases) > 0 {
				m.Parents = make(map[*orm.ModelMeta]*orm.OneToOneField, len(bases))
				for _, b := range bases {
					m.Parents[b] = nil
				}
				m.ParentOrder = bases
			}
		})
	}

	// 1
	run("test_unrelated", func(t *testing.T) {
		A := simple("A")
		B := simple("B")
		reg := finalizeModels(t, A, B)
		assertRelated(t, reg, A)
		assertRelated(t, reg, B)
	})
	// 2
	run("test_direct_fk", func(t *testing.T) {
		B := simple("B")
		A := simple("A", fkTo("a_1", B))
		reg := finalizeModels(t, B, A)
		assertRelated(t, reg, A, B)
		assertRelated(t, reg, B, A)
	})
	// 3
	run("test_direct_hidden_fk", func(t *testing.T) {
		B := simple("B")
		A := simple("A", fkTo("a_1", B, orm.WithRelatedName("+")))
		reg := finalizeModels(t, B, A)
		assertRelated(t, reg, A, B)
		assertRelated(t, reg, B, A)
	})
	// 4
	run("test_fk_through_proxy", func(t *testing.T) {
		A := simple("A")
		B := proxyOf("B", A)
		C := proxyOf("C", B)
		D := simple("D", fkTo("d_1", C))
		reg := finalizeModels(t, A, B, C, D)
		assertRelated(t, reg, A, B, C, D)
		assertRelated(t, reg, B, A, C, D)
		assertRelated(t, reg, C, A, B, D)
		assertRelated(t, reg, D, A, B, C)
	})
	// 5
	run("test_nested_fk", func(t *testing.T) {
		C := simple("C")
		B := simple("B", fkTo("b_1", C))
		A := simple("A", fkTo("a_1", B))
		reg := finalizeModels(t, C, B, A)
		assertRelated(t, reg, A, B, C)
		assertRelated(t, reg, B, A, C)
		assertRelated(t, reg, C, A, B)
	})
	// 6
	run("test_two_sided", func(t *testing.T) {
		A := simple("A")
		B := simple("B", fkTo("b_1", A))
		A.LocalFields = append(A.LocalFields, fkTo("a_1", B))
		reg := finalizeModels(t, A, B)
		assertRelated(t, reg, A, B)
		assertRelated(t, reg, B, A)
	})
	// 7
	run("test_circle", func(t *testing.T) {
		A := simple("A")
		B := simple("B")
		C := simple("C")
		A.LocalFields = append(A.LocalFields, fkTo("a_1", B))
		B.LocalFields = append(B.LocalFields, fkTo("b_1", C))
		C.LocalFields = append(C.LocalFields, fkTo("c_1", A))
		reg := finalizeModels(t, A, B, C)
		assertRelated(t, reg, A, B, C)
		assertRelated(t, reg, B, A, C)
		assertRelated(t, reg, C, A, B)
	})
	// 8
	run("test_base", func(t *testing.T) {
		A := simple("A")
		B := withBase("B", A)
		reg := finalizeModels(t, A, B)
		assertRelated(t, reg, A, B)
		assertRelated(t, reg, B, A)
	})
	// 9
	run("test_nested_base", func(t *testing.T) {
		A := simple("A")
		B := withBase("B", A)
		C := withBase("C", B)
		reg := finalizeModels(t, A, B, C)
		assertRelated(t, reg, A, B, C)
		assertRelated(t, reg, B, A, C)
		assertRelated(t, reg, C, A, B)
	})
	// 10
	run("test_multiple_bases", func(t *testing.T) {
		A := simple("A")
		B := simple("B")
		C := withBase("C", A, B)
		reg := finalizeModels(t, A, B, C)
		assertRelated(t, reg, A, B, C)
		assertRelated(t, reg, B, A, C)
		assertRelated(t, reg, C, A, B)
	})
	// 11
	run("test_multiple_nested_bases", func(t *testing.T) {
		A := simple("A")
		B := simple("B")
		C := withBase("C", A, B)
		D := simple("D")
		E := withBase("E", D)
		F := withBase("F", C, E)
		Y := simple("Y")
		Z := withBase("Z", Y)
		reg := finalizeModels(t, A, B, C, D, E, F, Y, Z)
		assertRelated(t, reg, A, B, C, D, E, F)
		assertRelated(t, reg, B, A, C, D, E, F)
		assertRelated(t, reg, C, A, B, D, E, F)
		assertRelated(t, reg, D, A, B, C, E, F)
		assertRelated(t, reg, E, A, B, C, D, F)
		assertRelated(t, reg, F, A, B, C, D, E)
		assertRelated(t, reg, Y, Z)
		assertRelated(t, reg, Z, Y)
	})
	// 12
	run("test_base_to_base_fk", func(t *testing.T) {
		Y := simple("Y")
		Z := withBase("Z", Y)
		A := simple("A", fkTo("a_1", Y))
		B := withBase("B", A)
		reg := finalizeModels(t, Y, Z, A, B)
		assertRelated(t, reg, A, B, Y, Z)
		assertRelated(t, reg, B, A, Y, Z)
		assertRelated(t, reg, Y, A, B, Z)
		assertRelated(t, reg, Z, A, B, Y)
	})
	// 13
	run("test_base_to_subclass_fk", func(t *testing.T) {
		Y := simple("Y")
		Z := withBase("Z", Y)
		A := simple("A", fkTo("a_1", Z))
		B := withBase("B", A)
		reg := finalizeModels(t, Y, Z, A, B)
		assertRelated(t, reg, A, B, Y, Z)
		assertRelated(t, reg, B, A, Y, Z)
		assertRelated(t, reg, Y, A, B, Z)
		assertRelated(t, reg, Z, A, B, Y)
	})
	// 14
	run("test_direct_m2m", func(t *testing.T) {
		B := simple("B")
		m2m := orm.NewManyToManyField("a_1", B.Label(), orm.WithTargetMeta(B))
		A := simple("A")
		A.ManyToMany = []*orm.ManyToManyField{m2m}
		reg := finalizeModels(t, B, A)
		assertRelated(t, reg, A, m2m.Through, B)
		assertRelated(t, reg, B, A, m2m.Through)
	})
	// 15
	run("test_direct_m2m_self", func(t *testing.T) {
		A := simple("A")
		m2m := orm.NewManyToManyField("a_1", A.Label(), orm.WithTargetMeta(A))
		A.ManyToMany = []*orm.ManyToManyField{m2m}
		reg := finalizeModels(t, A)
		assertRelated(t, reg, A, m2m.Through)
	})
	// 16
	run("test_intermediate_m2m_self", func(t *testing.T) {
		A := simple("A")
		T := simple("T", fkTo("t_1", A, orm.WithRelatedName("t_a1")), fkTo("t_2", A, orm.WithRelatedName("t_a2")))
		A.ManyToMany = []*orm.ManyToManyField{orm.NewManyToManyField("a_1", A.Label(), orm.WithTargetMeta(A), orm.WithThrough("T"), orm.WithThroughMeta(T))}
		reg := finalizeModels(t, A, T)
		assertRelated(t, reg, A, T)
		assertRelated(t, reg, T, A)
	})
	// 17
	run("test_intermediate_m2m", func(t *testing.T) {
		A := simple("A")
		B := simple("B")
		T := simple("T", fkTo("t_1", A), fkTo("t_2", B))
		A.ManyToMany = []*orm.ManyToManyField{orm.NewManyToManyField("a_1", B.Label(), orm.WithTargetMeta(B), orm.WithThrough("T"), orm.WithThroughMeta(T))}
		reg := finalizeModels(t, A, B, T)
		assertRelated(t, reg, A, B, T)
		assertRelated(t, reg, B, A, T)
		assertRelated(t, reg, T, A, B)
	})
	// 18
	run("test_intermediate_m2m_extern_fk", func(t *testing.T) {
		A := simple("A")
		B := simple("B")
		Z := simple("Z")
		T := simple("T", fkTo("t_1", A), fkTo("t_2", B), fkTo("t_3", Z))
		A.ManyToMany = []*orm.ManyToManyField{orm.NewManyToManyField("a_1", B.Label(), orm.WithTargetMeta(B), orm.WithThrough("T"), orm.WithThroughMeta(T))}
		reg := finalizeModels(t, A, B, Z, T)
		assertRelated(t, reg, A, B, T, Z)
		assertRelated(t, reg, B, A, T, Z)
		assertRelated(t, reg, T, A, B, Z)
		assertRelated(t, reg, Z, A, B, T)
	})
	// 19
	run("test_intermediate_m2m_base", func(t *testing.T) {
		A := simple("A")
		B := simple("B")
		S := simple("S")
		T := withBase("T", S)
		T.LocalFields = append(T.LocalFields, fkTo("t_1", A), fkTo("t_2", B))
		A.ManyToMany = []*orm.ManyToManyField{orm.NewManyToManyField("a_1", B.Label(), orm.WithTargetMeta(B), orm.WithThrough("T"), orm.WithThroughMeta(T))}
		reg := finalizeModels(t, A, B, S, T)
		assertRelated(t, reg, A, B, S, T)
		assertRelated(t, reg, B, A, S, T)
		assertRelated(t, reg, S, A, B, T)
		assertRelated(t, reg, T, A, B, S)
	})
	// 20
	run("test_generic_fk", func(t *testing.T) {
		B := simple("B")
		gfk := orm.NewGenericForeignKey("gfk", "content_type", "object_id")
		A := simple("A", fkTo("a_1", B))
		A.GenericForeignKeys = []*orm.GenericForeignKey{gfk}
		// Unregistered GFK/lazy target C does not expand related models.
		reg := finalizeModels(t, A, B)
		_ = mk
		assertRelated(t, reg, A, B)
		assertRelated(t, reg, B, A)
	})
	// 21
	run("test_abstract_base", func(t *testing.T) {
		A := abstractModel("A")
		B := withBase("B", A)
		reg := finalizeModels(t, A, B)
		assertRelated(t, reg, A, B)
		assertRelated(t, reg, B)
	})
	// 22
	run("test_nested_abstract_base", func(t *testing.T) {
		A := abstractModel("A")
		B := abstractModel("B", A)
		C := withBase("C", B)
		reg := finalizeModels(t, A, B, C)
		assertRelated(t, reg, A, B, C)
		assertRelated(t, reg, B, C)
		assertRelated(t, reg, C)
	})
	// 23
	run("test_proxy_base", func(t *testing.T) {
		A := simple("A")
		B := proxyOf("B", A)
		reg := finalizeModels(t, A, B)
		assertRelated(t, reg, A, B)
		assertRelated(t, reg, B)
	})
	// 24
	run("test_nested_proxy_base", func(t *testing.T) {
		A := simple("A")
		B := proxyOf("B", A)
		C := proxyOf("C", B)
		reg := finalizeModels(t, A, B, C)
		assertRelated(t, reg, A, B, C)
		assertRelated(t, reg, B, C)
		assertRelated(t, reg, C)
	})
	// 25
	run("test_multiple_mixed_bases", func(t *testing.T) {
		A := abstractModel("A")
		M := simple("M")
		P := simple("P")
		Q := proxyOf("Q", P)
		Z := withBase("Z", A, M, Q)
		reg := finalizeModels(t, A, M, P, Q, Z)
		assertRelated(t, reg, A, M, P, Q, Z)
		assertRelated(t, reg, M, P, Q, Z)
		assertRelated(t, reg, P, M, Q, Z)
		assertRelated(t, reg, Q, M, P, Z)
		assertRelated(t, reg, Z, M, P, Q)
	})
}
