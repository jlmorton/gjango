package migrations_test

import (
	"reflect"
	"testing"

	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

func TestAutodetectorTestsPart1(t *testing.T) {
	f := newADFixtures()
	run := func(name string, fn func(t *testing.T)) {
		t.Run("AutodetectorTests/"+name, fn)
	}

	run("test_arrange_for_graph", func(t *testing.T) {
		graph := migrations.NewMigrationGraph()
		k1 := migrations.MigrationKey{App: "testapp", Name: "0001_initial"}
		k2 := migrations.MigrationKey{App: "testapp", Name: "0002_foobar"}
		k3 := migrations.MigrationKey{App: "otherapp", Name: "0001_initial"}
		_ = graph.AddNode(k1, nil)
		_ = graph.AddNode(k2, nil)
		_ = graph.AddNode(k3, nil)
		_ = graph.AddDependency(&k2, k2, k1, false)
		_ = graph.AddDependency(&k2, k2, k3, false)

		before := makeProjectState(f.publisher, f.otherPony)
		after := makeProjectState(f.authorEmpty, f.publisher, f.otherPony, f.otherStable)
		ad := migrations.NewMigrationAutodetector(before, after, nil)
		changes, err := ad.DetectChanges(nil)
		if err != nil {
			t.Fatal(err)
		}
		changes = ad.ArrangeForGraph(changes, graph, "")
		assertStrEq(t, "testapp name", changes["testapp"][0].Name, "0003_author")
		assertMigrationDependencies(t, changes, "testapp", 0, migrations.MigrationKey{App: "testapp", Name: "0002_foobar"})
		assertStrEq(t, "otherapp name", changes["otherapp"][0].Name, "0002_stable")
		assertMigrationDependencies(t, changes, "otherapp", 0, migrations.MigrationKey{App: "otherapp", Name: "0001_initial"})
	})

	run("test_arrange_for_graph_with_multiple_initial", func(t *testing.T) {
		graph := migrations.NewMigrationGraph()
		before := makeProjectState()
		after := makeProjectState(f.authorWithBook, f.book, f.attribution)
		yesInitial := true
		ad := migrations.NewMigrationAutodetector(before, after, migrations.SilentQuestioner{AskInitialVal: &yesInitial})
		changes, err := ad.DetectChanges(nil)
		if err != nil {
			t.Fatal(err)
		}
		changes = ad.ArrangeForGraph(changes, graph, "")
		assertStrEq(t, "otherapp[0]", changes["otherapp"][0].Name, "0001_initial")
		assertMigrationDependencies(t, changes, "otherapp", 0)
		assertStrEq(t, "otherapp[1]", changes["otherapp"][1].Name, "0002_initial")
		assertMigrationDependencies(t, changes, "otherapp", 1,
			migrations.MigrationKey{App: "testapp", Name: "0001_initial"},
			migrations.MigrationKey{App: "otherapp", Name: "0001_initial"},
		)
		assertStrEq(t, "testapp[0]", changes["testapp"][0].Name, "0001_initial")
		assertMigrationDependencies(t, changes, "testapp", 0, migrations.MigrationKey{App: "otherapp", Name: "0001_initial"})
	})

	run("test_trim_apps", func(t *testing.T) {
		before := makeProjectState()
		after := makeProjectState(f.authorEmpty, f.otherPony, f.otherStable, f.thirdThing)
		yesInitial := true
		ad := migrations.NewMigrationAutodetector(before, after, migrations.SilentQuestioner{AskInitialVal: &yesInitial})
		changes, err := ad.DetectChanges(nil)
		if err != nil {
			t.Fatal(err)
		}
		graph := migrations.NewMigrationGraph()
		changes = ad.ArrangeForGraph(changes, graph, "")
		changes["testapp"][0].Dependencies = append(changes["testapp"][0].Dependencies, migrations.MigrationKey{App: "otherapp", Name: "0001_initial"})
		changes = ad.TrimToApps(changes, "testapp")
		assertStrEq(t, "testapp", changes["testapp"][0].Name, "0001_initial")
		assertStrEq(t, "otherapp", changes["otherapp"][0].Name, "0001_initial")
		if _, ok := changes["thirdapp"]; ok {
			t.Fatalf("expected thirdapp trimmed out, got %v", changes["thirdapp"])
		}
	})

	run("test_custom_migration_name", func(t *testing.T) {
		graph := migrations.NewMigrationGraph()
		k1 := migrations.MigrationKey{App: "testapp", Name: "0001_initial"}
		k2 := migrations.MigrationKey{App: "testapp", Name: "0002_foobar"}
		k3 := migrations.MigrationKey{App: "otherapp", Name: "0001_initial"}
		_ = graph.AddNode(k1, nil)
		_ = graph.AddNode(k2, nil)
		_ = graph.AddNode(k3, nil)
		_ = graph.AddDependency(&k2, k2, k1, false)

		before := makeProjectState()
		after := makeProjectState(f.authorEmpty, f.otherPony, f.otherStable)
		ad := migrations.NewMigrationAutodetector(before, after, nil)
		changes, err := ad.DetectChanges(nil)
		if err != nil {
			t.Fatal(err)
		}
		migrationName := "custom_name"
		changes = ad.ArrangeForGraph(changes, graph, migrationName)
		assertStrEq(t, "testapp", changes["testapp"][0].Name, "0003_"+migrationName)
		assertMigrationDependencies(t, changes, "testapp", 0, migrations.MigrationKey{App: "testapp", Name: "0002_foobar"})
		assertStrEq(t, "otherapp", changes["otherapp"][0].Name, "0002_"+migrationName)
		assertMigrationDependencies(t, changes, "otherapp", 0, migrations.MigrationKey{App: "otherapp", Name: "0001_initial"})
	})

	run("test_new_model", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.otherPonyFood}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel"})
		op := getADOp(t, changes, "otherapp", 0, 0).(*migrations.CreateModel)
		assertStrEq(t, "name", op.Name, "Pony")
		if !reflect.DeepEqual(op.Managers, []string{"food_qs", "food_mgr", "food_mgr_kwargs"}) {
			t.Fatalf("unexpected managers: %v", op.Managers)
		}
	})

	run("test_old_model", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, nil, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"DeleteModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.DeleteModel)
		assertStrEq(t, "name", op.Name, "Author")
	})

	run("test_add_field", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorName}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AddField)
		assertStrEq(t, "name", op.Name, "name")
	})

	run("test_add_not_null_field_with_db_default", func(t *testing.T) {
		q := migrations.CallbackQuestioner{
			OnNotNullAddition: func(fieldName, modelName string) (bool, any) {
				t.Fatalf("Should not have prompted for not null addition (%s.%s)", modelName, fieldName)
				return false, nil
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorNameDBDefault}, q)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AddField)
		assertStrEq(t, "name", op.Name, "name")
		if op.PreserveDefault != nil && !*op.PreserveDefault {
			t.Fatal("expected preserve_default=true")
		}
		if op.Field.DBDefaultSQL != "Ada Lovelace" {
			t.Fatalf("expected db_default='Ada Lovelace', got %q", op.Field.DBDefaultSQL)
		}
	})

	run("test_add_date_fields_with_auto_now_not_asking_for_default", func(t *testing.T) {
		q := migrations.CallbackQuestioner{
			OnNotNullAddition: func(fieldName, modelName string) (bool, any) {
				t.Fatalf("Should not have prompted for not null addition (%s.%s)", modelName, fieldName)
				return false, nil
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorDatesAutoNow}, q)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField", "AddField", "AddField"})
		for i := 0; i < 3; i++ {
			op := getADOp(t, changes, "testapp", 0, i).(*migrations.AddField)
			if !op.Field.AutoNow {
				t.Fatalf("expected auto_now=true on op %d", i)
			}
		}
	})

	run("test_add_date_fields_with_auto_now_add_not_asking_for_null_addition", func(t *testing.T) {
		q := migrations.CallbackQuestioner{
			OnNotNullAddition: func(fieldName, modelName string) (bool, any) {
				t.Fatalf("Should not have prompted for not null addition (%s.%s)", modelName, fieldName)
				return false, nil
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorDatesAutoNowAdd}, q)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField", "AddField", "AddField"})
		for i := 0; i < 3; i++ {
			op := getADOp(t, changes, "testapp", 0, i).(*migrations.AddField)
			if !op.Field.AutoNowAdd {
				t.Fatalf("expected auto_now_add=true on op %d", i)
			}
		}
	})

	run("test_add_date_fields_with_auto_now_add_asking_for_default", func(t *testing.T) {
		calls := 0
		q := migrations.CallbackQuestioner{
			OnAutoNowAddAddition: func(fieldName, modelName string) (bool, any) {
				calls++
				return true, "2020-01-01"
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorDatesAutoNowAdd}, q)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField", "AddField", "AddField"})
		for i := 0; i < 3; i++ {
			op := getADOp(t, changes, "testapp", 0, i).(*migrations.AddField)
			if !op.Field.AutoNowAdd {
				t.Fatalf("expected auto_now_add=true on op %d", i)
			}
		}
		if calls != 3 {
			t.Fatalf("expected 3 ask_auto_now_add_addition calls, got %d", calls)
		}
	})

	run("test_add_field_before_generated_field", func(t *testing.T) {
		initial := migrations.NewModelState("testapp", "Author", []migrations.FieldState{adChar("name", 20)}, migrations.ModelOptions{})
		updated := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adChar("name", 20),
			adChar("surname", 20),
			{
				Name:                "lower_full_name",
				Type:                "GeneratedField",
				Generated:           true,
				GeneratedSQL:        "LOWER(name) || LOWER(surname)",
				GeneratedPersist:    true,
				GeneratedExprFields: []string{"name", "surname"},
				BaseField:           &migrations.FieldState{Type: "CharField", MaxLength: 30},
			},
		}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{initial}, []*migrations.ModelState{updated}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField", "AddField"})
		op1 := getADOp(t, changes, "testapp", 0, 1).(*migrations.AddField)
		assertStrEq(t, "op1 name", op1.Name, "lower_full_name")
		assertStrEq(t, "generated sql", op1.Field.GeneratedSQL, "LOWER(name) || LOWER(surname)")
	})

	run("test_add_fk_before_generated_field", func(t *testing.T) {
		initial := migrations.NewModelState("testapp", "Author", []migrations.FieldState{adChar("name", 20)}, migrations.ModelOptions{})
		pub := migrations.NewModelState("testapp", "Publisher", []migrations.FieldState{adChar("name", 20)}, migrations.ModelOptions{})
		updatedAuthor := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adChar("name", 20),
			adFK("publisher", "testapp.Publisher"),
			{
				Name:                "lower_full_name",
				Type:                "GeneratedField",
				Generated:           true,
				GeneratedSQL:        "name || publisher_id",
				GeneratedPersist:    true,
				GeneratedExprFields: []string{"name", "publisher_id"},
				BaseField:           &migrations.FieldState{Type: "CharField", MaxLength: 20},
			},
		}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{initial}, []*migrations.ModelState{pub, updatedAuthor}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "AddField", "AddField"})
		op2 := getADOp(t, changes, "testapp", 0, 2).(*migrations.AddField)
		assertStrEq(t, "op2 name", op2.Name, "lower_full_name")
	})

	run("test_remove_field", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorName}, []*migrations.ModelState{f.authorEmpty}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RemoveField"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.RemoveField)
		assertStrEq(t, "name", op.Name, "name")
	})

	run("test_alter_field", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorName}, []*migrations.ModelState{f.authorNameLonger}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterField)
		assertStrEq(t, "name", op.Name, "name")
		if op.PreserveDefault != nil && !*op.PreserveDefault {
			t.Fatal("expected preserve_default=true")
		}
	})

	run("test_supports_functools_partial", func(t *testing.T) {
		contentFileName := func(key string, kw map[string]any) migrations.PartialFunc {
			return migrations.NewPartialFunc("_content_file_name", []any{key}, kw)
		}
		before := []*migrations.ModelState{
			migrations.NewModelState("testapp", "Author", []migrations.FieldState{
				adAutoPK("id"),
				{Name: "file", Type: "FileField", MaxLength: 200, UploadTo: contentFileName("file", nil)},
			}, migrations.ModelOptions{}),
		}
		afterSame := []*migrations.ModelState{
			migrations.NewModelState("testapp", "Author", []migrations.FieldState{
				adAutoPK("id"),
				{Name: "file", Type: "FileField", MaxLength: 200, UploadTo: contentFileName("file", nil)},
			}, migrations.ModelOptions{}),
		}
		changes := getADChanges(t, before, afterSame, nil)
		assertNumberMigrations(t, changes, "testapp", 0)

		afterArgsChanged := []*migrations.ModelState{
			migrations.NewModelState("testapp", "Author", []migrations.FieldState{
				adAutoPK("id"),
				{Name: "file", Type: "FileField", MaxLength: 200, UploadTo: contentFileName("other-file", nil)},
			}, migrations.ModelOptions{}),
		}
		changes = getADChanges(t, before, afterArgsChanged, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
		pf := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterField).Field.UploadTo.(migrations.PartialFunc)
		if pf.Func != "_content_file_name" || !reflect.DeepEqual(pf.Args, []any{"other-file"}) || len(pf.Kwargs) != 0 {
			t.Fatalf("unexpected partial upload_to: %+v", pf)
		}

		afterKwChanged := []*migrations.ModelState{
			migrations.NewModelState("testapp", "Author", []migrations.FieldState{
				adAutoPK("id"),
				{Name: "file", Type: "FileField", MaxLength: 200, UploadTo: contentFileName("file", map[string]any{"spam": "eggs"})},
			}, migrations.ModelOptions{}),
		}
		changes = getADChanges(t, before, afterKwChanged, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
		pf = getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterField).Field.UploadTo.(migrations.PartialFunc)
		if pf.Func != "_content_file_name" || !reflect.DeepEqual(pf.Args, []any{"file"}) || !reflect.DeepEqual(pf.Kwargs, map[string]any{"spam": "eggs"}) {
			t.Fatalf("unexpected partial upload_to: %+v", pf)
		}
	})

	run("test_alter_field_to_not_null_with_default", func(t *testing.T) {
		q := migrations.CallbackQuestioner{
			OnNotNullAlteration: func(fieldName, modelName string) (bool, any) {
				t.Fatalf("Should not have prompted for not null alteration (%s.%s)", modelName, fieldName)
				return false, nil
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameNull}, []*migrations.ModelState{f.authorNameDefault}, q)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterField)
		assertStrEq(t, "name", op.Name, "name")
		if op.PreserveDefault != nil && !*op.PreserveDefault {
			t.Fatal("expected preserve_default=true")
		}
		if op.Field.Default != "Ada Lovelace" {
			t.Fatalf("expected default='Ada Lovelace', got %v", op.Field.Default)
		}
	})

	run("test_alter_field_to_not_null_with_db_default", func(t *testing.T) {
		q := migrations.CallbackQuestioner{
			OnNotNullAlteration: func(fieldName, modelName string) (bool, any) {
				t.Fatalf("Should not have prompted for not null alteration (%s.%s)", modelName, fieldName)
				return false, nil
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameNull}, []*migrations.ModelState{f.authorNameDBDefault}, q)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterField)
		assertStrEq(t, "name", op.Name, "name")
		if op.Field.DBDefaultSQL != "Ada Lovelace" {
			t.Fatalf("expected db_default='Ada Lovelace', got %q", op.Field.DBDefaultSQL)
		}
	})

	run("test_add_auto_field_does_not_request_default", func(t *testing.T) {
		initial := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adInt("pkfield", func(fs *migrations.FieldState) { fs.PrimaryKey = true }),
		}, migrations.ModelOptions{})
		calls := 0
		q := migrations.CallbackQuestioner{
			OnNotNullAddition: func(fieldName, modelName string) (bool, any) {
				calls++
				return false, nil
			},
		}
		for _, ft := range []string{"AutoField", "BigAutoField", "SmallAutoField"} {
			updated := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
				{Name: "id", Type: ft, PrimaryKey: true},
				adInt("pkfield"),
			}, migrations.ModelOptions{})
			getADChanges(t, []*migrations.ModelState{initial}, []*migrations.ModelState{updated}, q)
			if calls != 0 {
				t.Fatalf("%s prompted ask_not_null_addition %d times", ft, calls)
			}
		}
	})

	run("test_alter_field_to_not_null_without_default", func(t *testing.T) {
		calls := 0
		q := migrations.CallbackQuestioner{
			OnNotNullAlteration: func(fieldName, modelName string) (bool, any) {
				calls++
				return false, nil
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameNull}, []*migrations.ModelState{f.authorName}, q)
		if calls != 1 {
			t.Fatalf("expected 1 ask_not_null_alteration call, got %d", calls)
		}
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterField)
		assertStrEq(t, "name", op.Name, "name")
		if op.Field.HasDefault {
			t.Fatal("expected HasDefault=false")
		}
	})

	run("test_alter_field_to_not_null_oneoff_default", func(t *testing.T) {
		calls := 0
		q := migrations.CallbackQuestioner{
			OnNotNullAlteration: func(fieldName, modelName string) (bool, any) {
				calls++
				return true, "Some Name"
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameNull}, []*migrations.ModelState{f.authorName}, q)
		if calls != 1 {
			t.Fatalf("expected 1 call, got %d", calls)
		}
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterField)
		assertStrEq(t, "name", op.Name, "name")
		if op.PreserveDefault == nil || *op.PreserveDefault {
			t.Fatal("expected preserve_default=false")
		}
		if op.Field.Default != "Some Name" {
			t.Fatalf("expected default='Some Name', got %v", op.Field.Default)
		}
	})

	run("test_rename_field", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorName}, []*migrations.ModelState{f.authorNameRenamed}, migrations.SilentQuestioner{AutoRename: true})
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RenameField"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.RenameField)
		assertStrEq(t, "old_name", op.OldName, "name")
		assertStrEq(t, "new_name", op.NewName, "names")
	})

	run("test_rename_field_foreign_key_to_field", func(t *testing.T) {
		before := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{
				adAutoPK("id"),
				adInt("field", func(fs *migrations.FieldState) { fs.Unique = true }),
			}, migrations.ModelOptions{}),
			migrations.NewModelState("app", "Bar", []migrations.FieldState{
				adAutoPK("id"),
				adFK("foo", "app.Foo", func(fs *migrations.FieldState) { fs.Relation.ToField = "field" }),
			}, migrations.ModelOptions{}),
		}
		after := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{
				adAutoPK("id"),
				adInt("renamed_field", func(fs *migrations.FieldState) { fs.Unique = true }),
			}, migrations.ModelOptions{}),
			migrations.NewModelState("app", "Bar", []migrations.FieldState{
				adAutoPK("id"),
				adFK("foo", "app.Foo", func(fs *migrations.FieldState) { fs.Relation.ToField = "renamed_field" }),
			}, migrations.ModelOptions{}),
		}
		changes := getADChanges(t, before, after, migrations.SilentQuestioner{AutoRename: true})
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"RenameField"})
		op := getADOp(t, changes, "app", 0, 0).(*migrations.RenameField)
		assertStrEq(t, "old_name", op.OldName, "field")
		assertStrEq(t, "new_name", op.NewName, "renamed_field")
	})

	run("test_foreign_object_from_to_fields_list", func(t *testing.T) {
		author := migrations.NewModelState("app", "Author", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{})
		book := migrations.NewModelState("app", "Book", []migrations.FieldState{
			adAutoPK("id"),
			{Name: "name", Type: "CharField"},
			adInt("author_id"),
			{
				Name: "author",
				Type: "ForeignObject",
				Relation: &migrations.RelationState{
					Kind:        "fk",
					TargetModel: "app.Author",
					OnDelete:    types.CASCADE,
					FromFields:  []string{"author_id"},
					ToFields:    []string{"id"},
				},
			},
		}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{author, book}, []*migrations.ModelState{author, book.Clone()}, nil)
		if len(changes) != 0 {
			t.Fatalf("expected no changes, got %s", reprADChanges(changes))
		}
	})

	run("test_rename_foreign_object_fields", func(t *testing.T) {
		fields := []string{"first", "second"}
		renamed := []string{"first_renamed", "second_renamed"}
		fo := func(fromF, toF []string) migrations.FieldState {
			return migrations.FieldState{
				Name: "foo",
				Type: "ForeignObject",
				Relation: &migrations.RelationState{
					Kind:        "fk",
					TargetModel: "app.Foo",
					OnDelete:    types.CASCADE,
					FromFields:  fromF,
					ToFields:    toF,
				},
			}
		}
		before := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{
				adAutoPK("id"), adInt("first"), adInt("second"),
			}, migrations.ModelOptions{UniqueTogether: [][]string{fields}}),
			migrations.NewModelState("app", "Bar", []migrations.FieldState{
				adAutoPK("id"), adInt("first"), adInt("second"), fo(fields, fields),
			}, migrations.ModelOptions{}),
		}
		afterTo := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{
				adAutoPK("id"), adInt("first_renamed"), adInt("second_renamed"),
			}, migrations.ModelOptions{UniqueTogether: [][]string{renamed}}),
			migrations.NewModelState("app", "Bar", []migrations.FieldState{
				adAutoPK("id"), adInt("first"), adInt("second"), fo(fields, renamed),
			}, migrations.ModelOptions{}),
		}
		changes := getADChanges(t, before, afterTo, migrations.SilentQuestioner{AutoRename: true})
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"RenameField", "RenameField", "AlterUniqueTogether"})
		op0 := getADOp(t, changes, "app", 0, 0).(*migrations.RenameField)
		op1 := getADOp(t, changes, "app", 0, 1).(*migrations.RenameField)
		assertStrEqCI(t, "op0.model", op0.ModelName, "foo")
		assertStrEq(t, "op0.old", op0.OldName, "first")
		assertStrEq(t, "op0.new", op0.NewName, "first_renamed")
		assertStrEqCI(t, "op1.model", op1.ModelName, "foo")
		assertStrEq(t, "op1.old", op1.OldName, "second")
		assertStrEq(t, "op1.new", op1.NewName, "second_renamed")

		afterFrom := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{
				adAutoPK("id"), adInt("first"), adInt("second"),
			}, migrations.ModelOptions{UniqueTogether: [][]string{fields}}),
			migrations.NewModelState("app", "Bar", []migrations.FieldState{
				adAutoPK("id"), adInt("first_renamed"), adInt("second_renamed"), fo(renamed, fields),
			}, migrations.ModelOptions{}),
		}
		changes = getADChanges(t, before, afterFrom, migrations.SilentQuestioner{AutoRename: true})
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"RenameField", "RenameField"})
		op0 = getADOp(t, changes, "app", 0, 0).(*migrations.RenameField)
		op1 = getADOp(t, changes, "app", 0, 1).(*migrations.RenameField)
		assertStrEqCI(t, "op0.model", op0.ModelName, "bar")
		assertStrEq(t, "op0.old", op0.OldName, "first")
		assertStrEq(t, "op0.new", op0.NewName, "first_renamed")
		assertStrEqCI(t, "op1.model", op1.ModelName, "bar")
		assertStrEq(t, "op1.old", op1.OldName, "second")
		assertStrEq(t, "op1.new", op1.NewName, "second_renamed")
	})

	run("test_rename_referenced_primary_key", func(t *testing.T) {
		before := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{
				{Name: "id", Type: "CharField", PrimaryKey: true},
			}, migrations.ModelOptions{}),
			migrations.NewModelState("app", "Bar", []migrations.FieldState{
				adAutoPK("id"), adFK("foo", "app.Foo"),
			}, migrations.ModelOptions{}),
		}
		after := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{
				{Name: "renamed_id", Type: "CharField", PrimaryKey: true},
			}, migrations.ModelOptions{}),
			migrations.NewModelState("app", "Bar", []migrations.FieldState{
				adAutoPK("id"), adFK("foo", "app.Foo"),
			}, migrations.ModelOptions{}),
		}
		changes := getADChanges(t, before, after, migrations.SilentQuestioner{AutoRename: true})
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"RenameField"})
		op := getADOp(t, changes, "app", 0, 0).(*migrations.RenameField)
		assertStrEq(t, "old_name", op.OldName, "id")
		assertStrEq(t, "new_name", op.NewName, "renamed_id")
	})

	run("test_rename_field_preserved_db_column", func(t *testing.T) {
		before := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{
				adAutoPK("id"), adInt("field"),
			}, migrations.ModelOptions{}),
		}
		after := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{
				adAutoPK("id"), adInt("renamed_field", func(fs *migrations.FieldState) { fs.Column = "field" }),
			}, migrations.ModelOptions{}),
		}
		changes := getADChanges(t, before, after, migrations.SilentQuestioner{AutoRename: true})
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"AlterField", "RenameField"})
		op0 := getADOp(t, changes, "app", 0, 0).(*migrations.AlterField)
		assertStrEqCI(t, "model_name", op0.ModelName, "foo")
		assertStrEq(t, "name", op0.Name, "field")
		assertStrEq(t, "db_column", op0.Field.Column, "field")
		op1 := getADOp(t, changes, "app", 0, 1).(*migrations.RenameField)
		assertStrEqCI(t, "model_name", op1.ModelName, "foo")
		assertStrEq(t, "old_name", op1.OldName, "field")
		assertStrEq(t, "new_name", op1.NewName, "renamed_field")
	})

	run("test_rename_related_field_preserved_db_column", func(t *testing.T) {
		before := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{}),
			migrations.NewModelState("app", "Bar", []migrations.FieldState{
				adAutoPK("id"), adFK("foo", "app.Foo"),
			}, migrations.ModelOptions{}),
		}
		after := []*migrations.ModelState{
			migrations.NewModelState("app", "Foo", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{}),
			migrations.NewModelState("app", "Bar", []migrations.FieldState{
				adAutoPK("id"), adFK("renamed_foo", "app.Foo", func(fs *migrations.FieldState) { fs.Column = "foo_id" }),
			}, migrations.ModelOptions{}),
		}
		changes := getADChanges(t, before, after, migrations.SilentQuestioner{AutoRename: true})
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"AlterField", "RenameField"})
		op0 := getADOp(t, changes, "app", 0, 0).(*migrations.AlterField)
		assertStrEqCI(t, "model_name", op0.ModelName, "bar")
		assertStrEq(t, "name", op0.Name, "foo")
		assertStrEq(t, "db_column", op0.Field.Column, "foo_id")
		op1 := getADOp(t, changes, "app", 0, 1).(*migrations.RenameField)
		assertStrEqCI(t, "model_name", op1.ModelName, "bar")
		assertStrEq(t, "old_name", op1.OldName, "foo")
		assertStrEq(t, "new_name", op1.NewName, "renamed_foo")
	})

	run("test_rename_field_with_renamed_model", func(t *testing.T) {
		after := migrations.NewModelState("testapp", "RenamedAuthor", []migrations.FieldState{
			adAutoPK("id"), adChar("renamed_name", 200),
		}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{f.authorName}, []*migrations.ModelState{after},
			migrations.SilentQuestioner{AutoRename: true, AutoRenameModel: true})
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RenameModel", "RenameField"})
		op0 := getADOp(t, changes, "testapp", 0, 0).(*migrations.RenameModel)
		assertStrEq(t, "old_name", op0.OldName, "Author")
		assertStrEq(t, "new_name", op0.NewName, "RenamedAuthor")
		op1 := getADOp(t, changes, "testapp", 0, 1).(*migrations.RenameField)
		assertStrEq(t, "old_name", op1.OldName, "name")
		assertStrEq(t, "new_name", op1.NewName, "renamed_name")
	})

	run("test_rename_model", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithBook, f.book}, []*migrations.ModelState{f.authorRenamedWithBook, f.bookWithAuthorRenamed},
			migrations.SilentQuestioner{AutoRenameModel: true})
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RenameModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.RenameModel)
		assertStrEq(t, "old_name", op.OldName, "Author")
		assertStrEq(t, "new_name", op.NewName, "Writer")
		assertNumberMigrations(t, changes, "otherapp", 0)
	})

	run("test_rename_model_case", func(t *testing.T) {
		authorLower := migrations.NewModelState("testapp", "author", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.book}, []*migrations.ModelState{authorLower, f.book},
			migrations.SilentQuestioner{AutoRenameModel: true})
		assertNumberMigrations(t, changes, "testapp", 0)
		assertNumberMigrations(t, changes, "otherapp", 0)
	})

	run("test_renamed_referenced_m2m_model_case", func(t *testing.T) {
		pubLower := migrations.NewModelState("testapp", "publisher", []migrations.FieldState{adAutoPK("id"), adChar("name", 100)}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{f.publisher, f.authorWithM2M}, []*migrations.ModelState{pubLower, f.authorWithM2M},
			migrations.SilentQuestioner{AutoRenameModel: true})
		assertNumberMigrations(t, changes, "testapp", 0)
		assertNumberMigrations(t, changes, "otherapp", 0)
	})

	run("test_rename_m2m_through_model", func(t *testing.T) {
		changes := getADChanges(t,
			[]*migrations.ModelState{f.authorWithM2MThrough, f.publisher, f.contract},
			[]*migrations.ModelState{f.authorWithRenamedM2MThrough, f.publisher, f.contractRenamed},
			migrations.SilentQuestioner{AutoRenameModel: true})
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RenameModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.RenameModel)
		assertStrEq(t, "old_name", op.OldName, "Contract")
		assertStrEq(t, "new_name", op.NewName, "Deal")
	})

	run("test_rename_model_with_renamed_rel_field", func(t *testing.T) {
		changes := getADChanges(t,
			[]*migrations.ModelState{f.authorWithBook, f.book},
			[]*migrations.ModelState{f.authorRenamedWithBook, f.bookWithFieldAndAuthorRenamed},
			migrations.SilentQuestioner{AutoRename: true, AutoRenameModel: true})
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RenameModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.RenameModel)
		assertStrEq(t, "old_name", op.OldName, "Author")
		assertStrEq(t, "new_name", op.NewName, "Writer")
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"RenameField"})
		rop := getADOp(t, changes, "otherapp", 0, 0).(*migrations.RenameField)
		assertStrEq(t, "old_name", rop.OldName, "author")
		assertStrEq(t, "new_name", rop.NewName, "writer")
	})

	run("test_rename_model_with_fks_in_different_position", func(t *testing.T) {
		before := []*migrations.ModelState{
			migrations.NewModelState("testapp", "EntityA", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{}),
			migrations.NewModelState("testapp", "EntityB", []migrations.FieldState{
				adAutoPK("id"), adChar("some_label", 255), adFK("entity_a", "testapp.EntityA"),
			}, migrations.ModelOptions{}),
		}
		after := []*migrations.ModelState{
			migrations.NewModelState("testapp", "EntityA", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{}),
			migrations.NewModelState("testapp", "RenamedEntityB", []migrations.FieldState{
				adAutoPK("id"), adFK("entity_a", "testapp.EntityA"), adChar("some_label", 255),
			}, migrations.ModelOptions{}),
		}
		changes := getADChanges(t, before, after, migrations.SilentQuestioner{AutoRenameModel: true})
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RenameModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.RenameModel)
		assertStrEq(t, "old_name", op.OldName, "EntityB")
		assertStrEq(t, "new_name", op.NewName, "RenamedEntityB")
	})

	run("test_rename_model_reverse_relation_dependencies", func(t *testing.T) {
		before := []*migrations.ModelState{
			migrations.NewModelState("testapp", "EntityA", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{}),
			migrations.NewModelState("otherapp", "EntityB", []migrations.FieldState{adAutoPK("id"), adFK("entity_a", "testapp.EntityA")}, migrations.ModelOptions{}),
		}
		after := []*migrations.ModelState{
			migrations.NewModelState("testapp", "RenamedEntityA", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{}),
			migrations.NewModelState("otherapp", "EntityB", []migrations.FieldState{adAutoPK("id"), adFK("entity_a", "testapp.RenamedEntityA")}, migrations.ModelOptions{}),
		}
		changes := getADChanges(t, before, after, migrations.SilentQuestioner{AutoRenameModel: true})
		assertNumberMigrations(t, changes, "testapp", 1)
		assertMigrationDependencies(t, changes, "testapp", 0, migrations.MigrationKey{App: "otherapp", Name: "__first__"})
		assertOperationTypes(t, changes, "testapp", 0, []string{"RenameModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.RenameModel)
		assertStrEq(t, "old_name", op.OldName, "EntityA")
		assertStrEq(t, "new_name", op.NewName, "RenamedEntityA")
	})

	run("test_fk_dependency", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.authorName, f.book, f.edition}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "testapp", 0)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "otherapp", 0, migrations.MigrationKey{App: "testapp", Name: "auto_1"})
		assertNumberMigrations(t, changes, "thirdapp", 1)
		assertOperationTypes(t, changes, "thirdapp", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "thirdapp", 0, migrations.MigrationKey{App: "otherapp", Name: "auto_1"})
	})

	run("test_proxy_fk_dependency", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.authorEmpty, f.authorProxyThird, f.bookProxyFK}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "testapp", 0)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "otherapp", 0, migrations.MigrationKey{App: "thirdapp", Name: "auto_1"})
		assertNumberMigrations(t, changes, "thirdapp", 1)
		assertOperationTypes(t, changes, "thirdapp", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "thirdapp", 0, migrations.MigrationKey{App: "testapp", Name: "auto_1"})
	})

	run("test_same_app_no_fk_dependency", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.authorWithPublisher, f.publisher}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "CreateModel"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Publisher")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.CreateModel).Name, "Author")
		assertMigrationDependencies(t, changes, "testapp", 0)
	})

	run("test_circular_fk_dependency", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.authorWithBook, f.book, f.publisherWithBook}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "CreateModel"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Author")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.CreateModel).Name, "Publisher")
		assertMigrationDependencies(t, changes, "testapp", 0, migrations.MigrationKey{App: "otherapp", Name: "auto_1"})

		assertNumberMigrations(t, changes, "otherapp", 2)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel"})
		assertOperationTypes(t, changes, "otherapp", 1, []string{"AddField"})
		assertMigrationDependencies(t, changes, "otherapp", 0)
		assertMigrationDependencies(t, changes, "otherapp", 1,
			migrations.MigrationKey{App: "otherapp", Name: "auto_1"},
			migrations.MigrationKey{App: "testapp", Name: "auto_1"},
		)
		if changes["otherapp"][0].Initial == nil || !*changes["otherapp"][0].Initial {
			t.Fatal("expected otherapp[0].Initial == true")
		}
		if changes["otherapp"][1].Initial == nil || !*changes["otherapp"][1].Initial {
			t.Fatal("expected otherapp[1].Initial == true")
		}
	})

	run("test_same_app_circular_fk_dependency", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.authorWithPublisher, f.publisherWithAuthor}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "CreateModel", "AddField"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Author")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.CreateModel).Name, "Publisher")
		assertStrEq(t, "op2", getADOp(t, changes, "testapp", 0, 2).(*migrations.AddField).Name, "publisher")
		assertMigrationDependencies(t, changes, "testapp", 0)
	})

	run("test_same_app_circular_fk_dependency_with_unique_together_and_indexes", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.knight, f.rabbit}, nil)
		assertNumberMigrations(t, changes, "eggs", 1)
		assertOperationTypes(t, changes, "eggs", 0, []string{"CreateModel", "CreateModel"})
		op0 := getADOp(t, changes, "eggs", 0, 0).(*migrations.CreateModel)
		if len(op0.Options.UniqueTogether) != 0 {
			t.Fatalf("expected empty UniqueTogether on Knight, got %v", op0.Options.UniqueTogether)
		}
		assertMigrationDependencies(t, changes, "eggs", 0)
	})

	run("test_alter_db_table_add", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorWithDBTableOptions}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelTable"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelTable)
		assertStrEqCI(t, "name", op.Name, "author")
		assertStrEq(t, "table", op.Table, "author_one")
	})

	run("test_alter_db_table_change", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithDBTableOptions}, []*migrations.ModelState{f.authorWithNewDBTableOptions}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelTable"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelTable)
		assertStrEqCI(t, "name", op.Name, "author")
		assertStrEq(t, "table", op.Table, "author_two")
	})

	run("test_alter_db_table_remove", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithDBTableOptions}, []*migrations.ModelState{f.authorEmpty}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelTable"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelTable)
		assertStrEqCI(t, "name", op.Name, "author")
		assertStrEq(t, "table", op.Table, "")
	})

	run("test_alter_db_table_no_changes", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithDBTableOptions}, []*migrations.ModelState{f.authorWithDBTableOptions}, nil)
		if len(changes) != 0 {
			t.Fatalf("expected 0 changes, got %s", reprADChanges(changes))
		}
	})

	run("test_keep_db_table_with_model_change", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithDBTableOptions}, []*migrations.ModelState{f.authorRenamedWithDBTableOptions},
			migrations.SilentQuestioner{AutoRenameModel: true})
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RenameModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.RenameModel)
		assertStrEq(t, "old_name", op.OldName, "Author")
		assertStrEq(t, "new_name", op.NewName, "NewAuthor")
	})

	run("test_alter_db_table_with_model_change", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithDBTableOptions}, []*migrations.ModelState{f.authorRenamedWithNewDBTableOptions},
			migrations.SilentQuestioner{AutoRenameModel: true})
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RenameModel", "AlterModelTable"})
		op0 := getADOp(t, changes, "testapp", 0, 0).(*migrations.RenameModel)
		assertStrEq(t, "old_name", op0.OldName, "Author")
		assertStrEq(t, "new_name", op0.NewName, "NewAuthor")
		op1 := getADOp(t, changes, "testapp", 0, 1).(*migrations.AlterModelTable)
		assertStrEqCI(t, "name", op1.Name, "newauthor")
		assertStrEq(t, "table", op1.Table, "author_three")
	})

	run("test_alter_db_table_comment_add", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorWithDBTableComment}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelTableComment"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelTableComment)
		assertStrEqCI(t, "name", op.Name, "author")
		assertStrEq(t, "comment", op.TableComment, "Table comment")
	})

	run("test_alter_db_table_comment_change", func(t *testing.T) {
		updated := migrations.NewModelState("testapp", "Author", []migrations.FieldState{adAutoPK("id")},
			migrations.ModelOptions{DBTableComment: "New table comment"})
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithDBTableComment}, []*migrations.ModelState{updated}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelTableComment"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelTableComment)
		assertStrEq(t, "comment", op.TableComment, "New table comment")
	})

	run("test_alter_db_table_comment_remove", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithDBTableComment}, []*migrations.ModelState{f.authorEmpty}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelTableComment"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelTableComment)
		assertStrEq(t, "comment", op.TableComment, "")
	})

	run("test_alter_db_table_comment_no_changes", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithDBTableComment}, []*migrations.ModelState{f.authorWithDBTableComment}, nil)
		assertNumberMigrations(t, changes, "testapp", 0)
	})

	run("test_identical_regex_doesnt_alter", func(t *testing.T) {
		slugRe := "^[-a-zA-Z0-9_]+\\Z"
		slugMsg := "Enter a valid “slug” consisting of letters, numbers, underscores or hyphens."
		from := migrations.NewModelState("testapp", "model", []migrations.FieldState{
			{Name: "id", Type: "AutoField", PrimaryKey: true, Validators: []any{
				adRegexValidator{Regex: migrations.RegexObject{Pattern: slugRe}, Message: slugMsg, Code: "invalid"},
			}},
		}, migrations.ModelOptions{})
		to := migrations.NewModelState("testapp", "model", []migrations.FieldState{
			{Name: "id", Type: "AutoField", PrimaryKey: true, Validators: []any{
				adRegexValidator{Regex: migrations.RegexObject{Pattern: slugRe}, Message: slugMsg, Code: "invalid"},
			}},
		}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{from}, []*migrations.ModelState{to}, nil)
		assertNumberMigrations(t, changes, "testapp", 0)
	})

	run("test_different_regex_does_alter", func(t *testing.T) {
		slugMsg := "Enter a valid “slug” consisting of letters, numbers, underscores or hyphens."
		from := migrations.NewModelState("testapp", "model", []migrations.FieldState{
			{Name: "id", Type: "AutoField", PrimaryKey: true, Validators: []any{
				adRegexValidator{Regex: migrations.RegexObject{Pattern: "^[a-z]+\\Z", Flags: 32}, Message: slugMsg, Code: "invalid"},
			}},
		}, migrations.ModelOptions{})
		to := migrations.NewModelState("testapp", "model", []migrations.FieldState{
			{Name: "id", Type: "AutoField", PrimaryKey: true, Validators: []any{
				adRegexValidator{Regex: migrations.RegexObject{Pattern: "^[-a-zA-Z0-9_]+\\Z"}, Message: slugMsg, Code: "invalid"},
			}},
		}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{from}, []*migrations.ModelState{to}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
	})

	run("test_alter_regex_string_to_compiled_regex", func(t *testing.T) {
		regexStr := "^[a-z]+$"
		from := migrations.NewModelState("testapp", "model", []migrations.FieldState{
			{Name: "id", Type: "AutoField", PrimaryKey: true, Validators: []any{
				adRegexValidator{Regex: regexStr},
			}},
		}, migrations.ModelOptions{})
		to := migrations.NewModelState("testapp", "model", []migrations.FieldState{
			{Name: "id", Type: "AutoField", PrimaryKey: true, Validators: []any{
				adRegexValidator{Regex: migrations.RegexObject{Pattern: regexStr}},
			}},
		}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{from}, []*migrations.ModelState{to}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
	})

	run("test_empty_unique_together", func(t *testing.T) {
		msUnset := migrations.NewModelState("a", "model", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{})
		msNil := migrations.NewModelState("a", "model", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{UniqueTogether: nil})
		msEmpty := migrations.NewModelState("a", "model", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{UniqueTogether: [][]string{}})
		variants := []*migrations.ModelState{msUnset, msNil, msEmpty}
		for i, from := range variants {
			for j, to := range variants {
				changes := getADChanges(t, []*migrations.ModelState{from}, []*migrations.ModelState{to}, nil)
				if len(changes) != 0 {
					t.Fatalf("expected no changes for variant (%d -> %d), got %s", i, j, reprADChanges(changes))
				}
			}
		}
	})

	run("test_create_model_with_indexes", func(t *testing.T) {
		idx := migrations.IndexState{Fields: []string{"name"}, Name: "create_model_with_indexes_idx"}
		author := migrations.NewModelState("otherapp", "Author", []migrations.FieldState{adAutoPK("id"), adChar("name", 200)},
			migrations.ModelOptions{Indexes: []migrations.IndexState{idx}})
		changes := getADChanges(t, nil, []*migrations.ModelState{author}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel"})
		op := getADOp(t, changes, "otherapp", 0, 0).(*migrations.CreateModel)
		assertStrEq(t, "name", op.Name, "Author")
		if len(op.Options.Indexes) != 1 || !op.Options.Indexes[0].Equal(idx) {
			t.Fatalf("unexpected indexes on CreateModel: %+v", op.Options.Indexes)
		}
	})

	run("test_add_indexes", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.book}, []*migrations.ModelState{f.authorEmpty, f.bookIndexes}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AddIndex"})
		op := getADOp(t, changes, "otherapp", 0, 0).(*migrations.AddIndex)
		assertStrEqCI(t, "model_name", op.ModelName, "book")
		assertStrEq(t, "index.name", op.Index.Name, "book_title_author_idx")
	})

	run("test_remove_indexes", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.bookIndexes}, []*migrations.ModelState{f.authorEmpty, f.book}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"RemoveIndex"})
		op := getADOp(t, changes, "otherapp", 0, 0).(*migrations.RemoveIndex)
		assertStrEqCI(t, "model_name", op.ModelName, "book")
		assertStrEq(t, "name", op.Name, "book_title_author_idx")
	})

	run("test_rename_indexes", func(t *testing.T) {
		renamed := migrations.NewModelState("otherapp", "Book", f.book.Fields, migrations.ModelOptions{
			Indexes: []migrations.IndexState{{Fields: []string{"author", "title"}, Name: "renamed_book_title_author_idx"}},
		})
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.bookIndexes}, []*migrations.ModelState{f.authorEmpty, renamed}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"RenameIndex"})
		op := getADOp(t, changes, "otherapp", 0, 0).(*migrations.RenameIndex)
		assertStrEqCI(t, "model_name", op.ModelName, "book")
		assertStrEq(t, "old_name", op.OldName, "book_title_author_idx")
		assertStrEq(t, "new_name", op.NewName, "renamed_book_title_author_idx")
	})

	run("test_order_fields_indexes", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.bookIndexes}, []*migrations.ModelState{f.authorEmpty, f.bookUnorderedIndexes}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"RemoveIndex", "AddIndex"})
		op0 := getADOp(t, changes, "otherapp", 0, 0).(*migrations.RemoveIndex)
		assertStrEq(t, "old_name", op0.Name, "book_title_author_idx")
		op1 := getADOp(t, changes, "otherapp", 0, 1).(*migrations.AddIndex)
		assertStrEq(t, "new_name", op1.Index.Name, "book_author_title_idx")
	})

	run("test_create_model_with_check_constraint", func(t *testing.T) {
		con := migrations.ConstraintState{Name: "name_contains_bob", Kind: "check", Check: orm.Q(orm.KV{"name__contains": "Bob"})}
		author := migrations.NewModelState("otherapp", "Author", []migrations.FieldState{adAutoPK("id"), adChar("name", 200)},
			migrations.ModelOptions{Constraints: []migrations.ConstraintState{con}})
		changes := getADChanges(t, nil, []*migrations.ModelState{author}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel"})
		op := getADOp(t, changes, "otherapp", 0, 0).(*migrations.CreateModel)
		if len(op.Options.Constraints) != 1 || !op.Options.Constraints[0].Equal(con) {
			t.Fatalf("unexpected constraints on CreateModel: %+v", op.Options.Constraints)
		}
	})

	run("test_add_constraints", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorName}, []*migrations.ModelState{f.authorNameCheckConstraint}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddConstraint"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AddConstraint)
		assertStrEqCI(t, "model_name", op.ModelName, "author")
		assertStrEq(t, "constraint.name", op.Constraint.Name, "name_contains_bob")
	})

	run("test_add_constraints_with_new_model", func(t *testing.T) {
		bookCon := migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
			adAutoPK("id"), adChar("title", 200), adFK("pony", "otherapp.Pony"),
		}, migrations.ModelOptions{
			Constraints: []migrations.ConstraintState{{Name: "unique_title_pony", Kind: "unique", Fields: []string{"title", "pony"}}},
		})
		changes := getADChanges(t, []*migrations.ModelState{f.bookWithNoAuthor}, []*migrations.ModelState{bookCon, f.otherPony}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel", "AddField", "AddConstraint"})
	})

	run("test_add_constraints_with_dict_keys", func(t *testing.T) {
		bookA := migrations.NewModelState("testapp", "Book", []migrations.FieldState{
			adAutoPK("id"), adChar("type", 1),
		}, migrations.ModelOptions{
			Constraints: []migrations.ConstraintState{{
				Name:  "book_type_check",
				Kind:  "check",
				Check: orm.Q(orm.KV{"type__in": migrations.DictKeysValue{"F", "M"}}),
			}},
		})
		bookB := migrations.NewModelState("testapp", "Book", []migrations.FieldState{
			adAutoPK("id"), adChar("type", 1),
		}, migrations.ModelOptions{
			Constraints: []migrations.ConstraintState{{
				Name:  "book_type_check",
				Kind:  "check",
				Check: orm.Q(orm.KV{"type__in": migrations.TupleValue{"F", "M"}}),
			}},
		})
		changes := getADChanges(t, []*migrations.ModelState{bookA}, []*migrations.ModelState{bookB}, nil)
		if len(changes) != 0 {
			t.Fatalf("expected 0 changes, got %s", reprADChanges(changes))
		}
	})

	run("test_add_index_with_new_model", func(t *testing.T) {
		bookIdx := migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
			adAutoPK("id"), adChar("title", 200), adFK("pony", "otherapp.Pony"),
		}, migrations.ModelOptions{
			Indexes: []migrations.IndexState{{Fields: []string{"title", "pony"}, Name: "index_title_pony"}},
		})
		changes := getADChanges(t, []*migrations.ModelState{f.bookWithNoAuthor}, []*migrations.ModelState{bookIdx, f.otherPony}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel", "AddField", "AddIndex"})
	})

	run("test_alter_constraint", func(t *testing.T) {
		bookCon := migrations.ConstraintState{Name: "title_contains_title", Kind: "check", Check: orm.Q(orm.KV{"title__contains": "title"})}
		bookAltCon := migrations.ConstraintState{Name: "title_contains_title", Kind: "check", Check: orm.Q(orm.KV{"title__contains": "title"}), ViolationErrorCode: "error_code"}
		authorAltCon := migrations.ConstraintState{Name: "name_contains_bob", Kind: "check", Check: orm.Q(orm.KV{"name__contains": "Bob"}), ViolationErrorMessage: "Name doesn't contain Bob"}

		b1 := f.book.Clone()
		b1.Options.Constraints = []migrations.ConstraintState{bookCon}
		b2 := f.book.Clone()
		b2.Options.Constraints = []migrations.ConstraintState{bookAltCon}
		a2 := f.authorNameCheckConstraint.Clone()
		a2.Options.Constraints = []migrations.ConstraintState{authorAltCon}

		changes := getADChanges(t, []*migrations.ModelState{f.authorNameCheckConstraint, b1}, []*migrations.ModelState{a2, b2}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterConstraint"})
		opA := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterConstraint)
		assertStrEq(t, "name", opA.Name, "name_contains_bob")
		assertStrEq(t, "msg", opA.Constraint.ViolationErrorMessage, "Name doesn't contain Bob")

		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterConstraint"})
		opB := getADOp(t, changes, "otherapp", 0, 0).(*migrations.AlterConstraint)
		assertStrEq(t, "name", opB.Name, "title_contains_title")
		assertStrEq(t, "code", opB.Constraint.ViolationErrorCode, "error_code")
		assertMigrationDependencies(t, changes, "otherapp", 0, migrations.MigrationKey{App: "testapp", Name: "auto_1"})
	})

	run("test_remove_constraints", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameCheckConstraint}, []*migrations.ModelState{f.authorName}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RemoveConstraint"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.RemoveConstraint)
		assertStrEqCI(t, "model_name", op.ModelName, "author")
		assertStrEq(t, "name", op.Name, "name_contains_bob")
	})

	run("test_constraint_dropped_and_recreated", func(t *testing.T) {
		lowerCon := migrations.ConstraintState{Name: "name_contains_bob", Kind: "check", Check: orm.Q(orm.KV{"name__contains": "bob"})}
		a2 := f.authorNameCheckConstraint.Clone()
		a2.Options.Constraints = []migrations.ConstraintState{lowerCon}
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameCheckConstraint}, []*migrations.ModelState{a2}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RemoveConstraint", "AddConstraint"})
		op0 := getADOp(t, changes, "testapp", 0, 0).(*migrations.RemoveConstraint)
		assertStrEq(t, "op0.name", op0.Name, "name_contains_bob")
		op1 := getADOp(t, changes, "testapp", 0, 1).(*migrations.AddConstraint)
		if !op1.Constraint.Equal(lowerCon) {
			t.Fatalf("unexpected constraint on op1: %+v", op1.Constraint)
		}
	})

	run("test_add_unique_together", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.book}, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterUniqueTogether"})
		op := getADOp(t, changes, "otherapp", 0, 0).(*migrations.AlterUniqueTogether)
		assertStrEqCI(t, "name", op.Name, "book")
		assertTogetherEq(t, op.UniqueTogether, [][]string{{"author", "title"}})
	})

	run("test_remove_unique_together", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether}, []*migrations.ModelState{f.authorEmpty, f.book}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterUniqueTogether"})
		op := getADOp(t, changes, "otherapp", 0, 0).(*migrations.AlterUniqueTogether)
		assertTogetherEq(t, op.UniqueTogether, nil)
	})

	run("test_unique_together_remove_fk", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether}, []*migrations.ModelState{f.authorEmpty, f.bookWithNoAuthor}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterUniqueTogether", "RemoveField"})
		op0 := getADOp(t, changes, "otherapp", 0, 0).(*migrations.AlterUniqueTogether)
		assertTogetherEq(t, op0.UniqueTogether, nil)
		op1 := getADOp(t, changes, "otherapp", 0, 1).(*migrations.RemoveField)
		assertStrEq(t, "op1.name", op1.Name, "author")
	})

	run("test_unique_together_no_changes", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether}, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether}, nil)
		if len(changes) != 0 {
			t.Fatalf("expected 0 changes, got %s", reprADChanges(changes))
		}
	})

	run("test_unique_together_ordering", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether}, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether2}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterUniqueTogether"})
		op := getADOp(t, changes, "otherapp", 0, 0).(*migrations.AlterUniqueTogether)
		assertTogetherEq(t, op.UniqueTogether, [][]string{{"title", "author"}})
	})

	run("test_add_field_and_unique_together", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.book}, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether3}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AddField", "AlterUniqueTogether"})
		op := getADOp(t, changes, "otherapp", 0, 1).(*migrations.AlterUniqueTogether)
		assertTogetherEq(t, op.UniqueTogether, [][]string{{"title", "newfield"}})
	})

	run("test_create_model_and_unique_together", func(t *testing.T) {
		author := migrations.NewModelState("otherapp", "Author", []migrations.FieldState{adAutoPK("id"), adChar("name", 200)}, migrations.ModelOptions{})
		book := migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
			adAutoPK("id"), adFK("author", "otherapp.Author"), adChar("title", 200),
		}, migrations.ModelOptions{UniqueTogether: [][]string{{"title", "author"}}})
		changes := getADChanges(t, []*migrations.ModelState{f.bookWithNoAuthor}, []*migrations.ModelState{author, book}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel", "AddField", "AlterUniqueTogether"})
	})

	run("test_remove_field_and_unique_together", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether3}, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterUniqueTogether", "RemoveField"})
		op0 := getADOp(t, changes, "otherapp", 0, 0).(*migrations.AlterUniqueTogether)
		assertTogetherEq(t, op0.UniqueTogether, [][]string{{"author", "title"}})
		op1 := getADOp(t, changes, "otherapp", 0, 1).(*migrations.RemoveField)
		assertStrEq(t, "op1.name", op1.Name, "newfield")
	})

	run("test_alter_field_and_unique_together", func(t *testing.T) {
		initA := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adAutoPK("id"),
			adChar("name", 200),
			adInt("age", func(fs *migrations.FieldState) { fs.DBIndex = true }),
		}, migrations.ModelOptions{UniqueTogether: [][]string{{"name"}}})
		revA := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adAutoPK("id"),
			adChar("name", 200, func(fs *migrations.FieldState) { fs.Unique = true }),
			adInt("age"),
		}, migrations.ModelOptions{UniqueTogether: [][]string{{"age"}}})
		changes := getADChanges(t, []*migrations.ModelState{initA}, []*migrations.ModelState{revA}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterUniqueTogether", "AlterField", "AlterField", "AlterUniqueTogether"})
		assertTogetherEq(t, getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterUniqueTogether).UniqueTogether, nil)
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.AlterField).Name, "age")
		assertStrEq(t, "op2", getADOp(t, changes, "testapp", 0, 2).(*migrations.AlterField).Name, "name")
		assertTogetherEq(t, getADOp(t, changes, "testapp", 0, 3).(*migrations.AlterUniqueTogether).UniqueTogether, [][]string{{"age"}})
	})

	run("test_partly_alter_unique_together_increase", func(t *testing.T) {
		initA := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adAutoPK("id"), adChar("name", 200), adInt("age"),
		}, migrations.ModelOptions{UniqueTogether: [][]string{{"name"}}})
		newA := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adAutoPK("id"), adChar("name", 200), adInt("age"),
		}, migrations.ModelOptions{UniqueTogether: [][]string{{"name"}, {"age"}}})
		changes := getADChanges(t, []*migrations.ModelState{initA}, []*migrations.ModelState{newA}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterUniqueTogether"})
		assertTogetherEq(t, getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterUniqueTogether).UniqueTogether, [][]string{{"name"}, {"age"}})
	})

	run("test_partly_alter_unique_together_decrease", func(t *testing.T) {
		initA := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adAutoPK("id"), adChar("name", 200), adInt("age"),
		}, migrations.ModelOptions{UniqueTogether: [][]string{{"name"}, {"age"}}})
		newA := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adAutoPK("id"), adChar("name", 200), adInt("age"),
		}, migrations.ModelOptions{UniqueTogether: [][]string{{"name"}}})
		changes := getADChanges(t, []*migrations.ModelState{initA}, []*migrations.ModelState{newA}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterUniqueTogether"})
		assertTogetherEq(t, getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterUniqueTogether).UniqueTogether, [][]string{{"name"}})
	})

	run("test_rename_field_and_unique_together", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether3}, []*migrations.ModelState{f.authorEmpty, f.bookUniqueTogether4},
			migrations.SilentQuestioner{AutoRename: true})
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"RenameField", "AlterUniqueTogether"})
		assertTogetherEq(t, getADOp(t, changes, "otherapp", 0, 1).(*migrations.AlterUniqueTogether).UniqueTogether, [][]string{{"title", "newfield2"}})
	})
}
