package migrations_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/orm"
)

func TestAutodetectorTestsPart2(t *testing.T) {
	f := newADFixtures()
	run := func(name string, fn func(t *testing.T)) {
		t.Run("AutodetectorTests/"+name, fn)
	}

	run("test_proxy", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorEmpty, f.authorProxy}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel)
		assertStrEq(t, "name", op.Name, "AuthorProxy")
		if !op.Options.Proxy || len(op.Options.Indexes) != 0 || len(op.Options.Constraints) != 0 {
			t.Fatalf("unexpected proxy options: %+v", op.Options)
		}

		changes = getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.authorProxy}, []*migrations.ModelState{f.authorEmpty, f.authorProxyNotProxy}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"DeleteModel", "CreateModel"})
		assertStrEq(t, "op0.name", getADOp(t, changes, "testapp", 0, 0).(*migrations.DeleteModel).Name, "AuthorProxy")
		op1 := getADOp(t, changes, "testapp", 0, 1).(*migrations.CreateModel)
		assertStrEq(t, "op1.name", op1.Name, "AuthorProxy")
		if op1.Options.Proxy {
			t.Fatal("expected Proxy=false on converted model")
		}
	})

	run("test_proxy_non_model_parent", func(t *testing.T) {
		proxyMS := migrations.NewModelState("testapp", "AuthorProxy", nil, migrations.ModelOptions{Proxy: true}, "Mixin", "testapp.author")
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorEmpty, proxyMS}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel)
		assertStrEq(t, "name", op.Name, "AuthorProxy")
		if !op.Options.Proxy || !reflect.DeepEqual(op.Bases, []string{"Mixin", "testapp.author"}) {
			t.Fatalf("unexpected CreateModel: opts=%+v bases=%v", op.Options, op.Bases)
		}
	})

	run("test_proxy_custom_pk", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.authorEmpty, f.authorProxyThird, f.bookProxyFK}, nil)
		fk := getADOp(t, changes, "otherapp", 0, 0).(*migrations.CreateModel).Fields[2]
		assertStrEq(t, "target", fk.Relation.TargetModel, "thirdapp.AuthorProxy")

		changes = getADChanges(t, nil, []*migrations.ModelState{f.authorCustomPK, f.authorProxyThird, f.bookProxyFK}, nil)
		fk = getADOp(t, changes, "otherapp", 0, 0).(*migrations.CreateModel).Fields[2]
		assertStrEq(t, "target", fk.Relation.TargetModel, "thirdapp.AuthorProxy")
	})

	run("test_proxy_to_mti_with_fk_to_proxy", func(t *testing.T) {
		toState := makeProjectState(f.authorEmpty, f.authorProxyThird, f.bookProxyFK)
		changes := getADChangesStates(t, makeProjectState(), toState, nil)
		fk := getADOp(t, changes, "otherapp", 0, 0).(*migrations.CreateModel).Fields[2]
		ck, ok := toState.GetConcreteModelKey("otherapp", fk.Relation.TargetModel)
		if !ok || ck != migrations.NewModelKey("testapp", "author") {
			t.Fatalf("expected concrete model testapp.author, got %v (ok=%v)", ck, ok)
		}
		assertStrEq(t, "target", fk.Relation.TargetModel, "thirdapp.AuthorProxy")

		fromState := toState.Clone()
		toState2 := makeProjectState(f.authorEmpty, f.authorProxyThirdNotProxy, f.bookProxyFK)
		changes = getADChangesStates(t, fromState, toState2, nil)
		assertNumberMigrations(t, changes, "thirdapp", 1)
		assertOperationTypes(t, changes, "thirdapp", 0, []string{"DeleteModel", "CreateModel"})
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterField"})
		assertMigrationDependencies(t, changes, "otherapp", 0, migrations.MigrationKey{App: "thirdapp", Name: "auto_1"})
		fkAlt := getADOp(t, changes, "otherapp", 0, 0).(*migrations.AlterField).Field
		ck2, ok2 := toState2.GetConcreteModelKey("otherapp", fkAlt.Relation.TargetModel)
		if !ok2 || ck2 != migrations.NewModelKey("thirdapp", "authorproxy") {
			t.Fatalf("expected concrete model thirdapp.authorproxy, got %v (ok=%v)", ck2, ok2)
		}
	})

	run("test_proxy_to_mti_with_fk_to_proxy_proxy", func(t *testing.T) {
		toState := makeProjectState(f.authorEmpty, f.authorProxy, f.authorProxyProxy, f.bookProxyProxyFK)
		changes := getADChangesStates(t, makeProjectState(), toState, nil)
		fk := getADOp(t, changes, "otherapp", 0, 0).(*migrations.CreateModel).Fields[1]
		ck, ok := toState.GetConcreteModelKey("otherapp", fk.Relation.TargetModel)
		if !ok || ck != migrations.NewModelKey("testapp", "author") {
			t.Fatalf("expected concrete testapp.author, got %v", ck)
		}

		fromState := toState.Clone()
		toState2 := makeProjectState(f.authorEmpty, f.authorProxyNotProxy, f.authorProxyProxy, f.bookProxyProxyFK)
		changes = getADChangesStates(t, fromState, toState2, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"DeleteModel", "CreateModel"})
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterField"})
		assertMigrationDependencies(t, changes, "otherapp", 0, migrations.MigrationKey{App: "testapp", Name: "auto_1"})
		fkAlt := getADOp(t, changes, "otherapp", 0, 0).(*migrations.AlterField).Field
		ck2, ok2 := toState2.GetConcreteModelKey("otherapp", fkAlt.Relation.TargetModel)
		if !ok2 || ck2 != migrations.NewModelKey("testapp", "authorproxy") {
			t.Fatalf("expected concrete testapp.authorproxy, got %v", ck2)
		}
	})

	run("test_unmanaged_create", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorEmpty, f.authorUnmanaged}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel)
		assertStrEq(t, "name", op.Name, "AuthorUnmanaged")
		if op.Options.IsManaged() {
			t.Fatal("expected managed=false")
		}
	})

	run("test_unmanaged_delete", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.authorUnmanaged}, []*migrations.ModelState{f.authorEmpty}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"DeleteModel"})
	})

	run("test_unmanaged_to_managed", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.authorUnmanaged}, []*migrations.ModelState{f.authorEmpty, f.authorUnmanagedManaged}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelOptions"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelOptions)
		assertStrEqCI(t, "name", op.Name, "authorunmanaged")
		if len(op.Options) != 0 {
			t.Fatalf("expected empty options, got %v", op.Options)
		}
	})

	run("test_managed_to_unmanaged", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.authorUnmanagedManaged}, []*migrations.ModelState{f.authorEmpty, f.authorUnmanaged}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelOptions"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelOptions)
		assertStrEqCI(t, "name", op.Name, "authorunmanaged")
		if !reflect.DeepEqual(op.Options, map[string]any{"managed": false}) {
			t.Fatalf("expected {managed: false}, got %v", op.Options)
		}
	})

	run("test_unmanaged_custom_pk", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.authorUnmanagedDefaultPK, f.book}, nil)
		fk := getADOp(t, changes, "otherapp", 0, 0).(*migrations.CreateModel).Fields[2]
		assertStrEq(t, "target", fk.Relation.TargetModel, "testapp.Author")

		changes = getADChanges(t, nil, []*migrations.ModelState{f.authorUnmanagedCustomPK, f.book}, nil)
		fk = getADOp(t, changes, "otherapp", 0, 0).(*migrations.CreateModel).Fields[2]
		assertStrEq(t, "target", fk.Relation.TargetModel, "testapp.Author")
	})

	run("test_swappable", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.customUser}, []*migrations.ModelState{f.customUser, f.authorWithCustomUser}, nil,
			migrations.WithAuthUserModel("thirdapp.CustomUser"))
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "testapp", 0, migrations.MigrationKey{App: "__setting__", Name: "AUTH_USER_MODEL"})
	})

	run("test_swappable_lowercase", func(t *testing.T) {
		doc := migrations.NewModelState("testapp", "Document", []migrations.FieldState{
			adAutoPK("id"), adFK("owner", "auth.user"),
		}, migrations.ModelOptions{})
		changes := getADChanges(t, nil, []*migrations.ModelState{doc}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "testapp", 0, migrations.MigrationKey{App: "__setting__", Name: "AUTH_USER_MODEL"})
	})

	run("test_swappable_many_to_many_model_case", func(t *testing.T) {
		docLower := migrations.NewModelState("testapp", "Document", []migrations.FieldState{
			adAutoPK("id"), adM2M("owners", "thirdapp.customuser"),
		}, migrations.ModelOptions{})
		docUpper := migrations.NewModelState("testapp", "Document", []migrations.FieldState{
			adAutoPK("id"), adM2M("owners", "thirdapp.CustomUser"),
		}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{f.customUser, docLower}, []*migrations.ModelState{f.customUser, docUpper}, nil,
			migrations.WithAuthUserModel("thirdapp.CustomUser"))
		if len(changes) != 0 {
			t.Fatalf("expected 0 changes, got %s", reprADChanges(changes))
		}
	})

	run("test_swappable_changed", func(t *testing.T) {
		before := makeProjectState(f.customUser, f.authorWithUser)
		after := makeProjectState(f.customUser, f.authorWithCustomUser)
		ad := migrations.NewMigrationAutodetector(before, after, nil)
		ad.SetAuthUserModel("thirdapp.CustomUser")
		changes, err := ad.DetectChanges(nil)
		if err != nil {
			t.Fatal(err)
		}
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterField)
		assertStrEq(t, "target", op.Field.Relation.TargetModel, "thirdapp.CustomUser")
	})

	run("test_add_field_with_default", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorNameDefault}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField"})
		assertStrEq(t, "name", getADOp(t, changes, "testapp", 0, 0).(*migrations.AddField).Name, "name")
	})

	run("test_custom_deconstructible", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameDeconstructible1}, []*migrations.ModelState{f.authorNameDeconstructible2}, nil)
		if len(changes) != 0 {
			t.Fatalf("expected 0 changes, got %s", reprADChanges(changes))
		}
	})

	run("test_deconstruct_field_kwarg", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameDeconstructible3}, []*migrations.ModelState{f.authorNameDeconstructible4}, nil)
		if len(changes) != 0 {
			t.Fatalf("expected 0 changes, got %s", reprADChanges(changes))
		}
	})

	run("test_deconstructible_list", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameDeconstructibleList1}, []*migrations.ModelState{f.authorNameDeconstructibleList2}, nil)
		if len(changes) != 0 {
			t.Fatalf("expected 0 changes")
		}
		changes = getADChanges(t, []*migrations.ModelState{f.authorNameDeconstructibleList1}, []*migrations.ModelState{f.authorNameDeconstructibleList3}, nil)
		if len(changes) != 1 {
			t.Fatalf("expected 1 app changed, got %d", len(changes))
		}
	})

	run("test_deconstructible_tuple", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameDeconstructibleTuple1}, []*migrations.ModelState{f.authorNameDeconstructibleTuple2}, nil)
		if len(changes) != 0 {
			t.Fatalf("expected 0 changes")
		}
		changes = getADChanges(t, []*migrations.ModelState{f.authorNameDeconstructibleTuple1}, []*migrations.ModelState{f.authorNameDeconstructibleTuple3}, nil)
		if len(changes) != 1 {
			t.Fatalf("expected 1 app changed, got %d", len(changes))
		}
	})

	run("test_deconstructible_dict", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameDeconstructibleDict1}, []*migrations.ModelState{f.authorNameDeconstructibleDict2}, nil)
		if len(changes) != 0 {
			t.Fatalf("expected 0 changes")
		}
		changes = getADChanges(t, []*migrations.ModelState{f.authorNameDeconstructibleDict1}, []*migrations.ModelState{f.authorNameDeconstructibleDict3}, nil)
		if len(changes) != 1 {
			t.Fatalf("expected 1 app changed, got %d", len(changes))
		}
	})

	run("test_nested_deconstructible_objects", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorNameNestedDeconstructible1}, []*migrations.ModelState{f.authorNameNestedDeconstructible2}, nil)
		if len(changes) != 0 {
			t.Fatalf("expected 0 changes")
		}
		for _, changed := range []*migrations.ModelState{
			f.authorNameNestedDeconstructibleChangedArg,
			f.authorNameNestedDeconstructibleExtraArg,
			f.authorNameNestedDeconstructibleChangedKw,
			f.authorNameNestedDeconstructibleExtraKw,
		} {
			c := getADChanges(t, []*migrations.ModelState{f.authorNameNestedDeconstructible1}, []*migrations.ModelState{changed}, nil)
			if len(c) != 1 {
				t.Fatalf("expected 1 app changed, got %d", len(c))
			}
		}
	})

	run("test_deconstruct_type", func(t *testing.T) {
		author := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adAutoPK("id"),
			adChar("name", 200, func(fs *migrations.FieldState) {
				fs.HasDefault = true
				fs.Default = reflect.TypeOf(migrations.FieldState{})
			}),
		}, migrations.ModelOptions{})
		changes := getADChanges(t, nil, []*migrations.ModelState{author}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
	})

	run("test_replace_string_with_foreignkey", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithPublisherString}, []*migrations.ModelState{f.authorWithPublisher, f.publisher}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "RemoveField", "AddField"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Publisher")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.RemoveField).Name, "publisher_name")
		assertStrEq(t, "op2", getADOp(t, changes, "testapp", 0, 2).(*migrations.AddField).Name, "publisher")
	})

	run("test_foreign_key_removed_before_target_model", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithPublisher, f.publisher}, []*migrations.ModelState{f.authorName}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RemoveField", "DeleteModel"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.RemoveField).Name, "publisher")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.DeleteModel).Name, "Publisher")
	})

	run("test_add_many_to_many", func(t *testing.T) {
		q := migrations.CallbackQuestioner{
			OnNotNullAddition: func(fieldName, modelName string) (bool, any) {
				t.Fatalf("Should not have prompted for not null addition (%s.%s)", modelName, fieldName)
				return false, nil
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.publisher}, []*migrations.ModelState{f.authorWithM2M, f.publisher}, q)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField"})
		assertStrEq(t, "name", getADOp(t, changes, "testapp", 0, 0).(*migrations.AddField).Name, "publishers")
	})

	run("test_alter_many_to_many", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithM2M, f.publisher}, []*migrations.ModelState{f.authorWithM2MBlank, f.publisher}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterField"})
		assertStrEq(t, "name", getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterField).Name, "publishers")
	})

	run("test_create_with_through_model", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.authorWithM2MThrough, f.publisher, f.contract}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "CreateModel", "CreateModel", "AddField"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Author")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.CreateModel).Name, "Publisher")
		assertStrEq(t, "op2", getADOp(t, changes, "testapp", 0, 2).(*migrations.CreateModel).Name, "Contract")
		op3 := getADOp(t, changes, "testapp", 0, 3).(*migrations.AddField)
		assertStrEqCI(t, "op3.model", op3.ModelName, "author")
		assertStrEq(t, "op3.name", op3.Name, "publishers")
	})

	run("test_create_with_through_model_separate_apps", func(t *testing.T) {
		authorSep := migrations.NewModelState("authors", "Author", []migrations.FieldState{
			adAutoPK("id"),
			adM2M("publishers", "testapp.Publisher", func(fs *migrations.FieldState) { fs.Relation.Through = "contract.Contract" }),
		}, migrations.ModelOptions{})
		contractSep := migrations.NewModelState("contract", "Contract", []migrations.FieldState{
			adAutoPK("id"), adFK("author", "authors.Author"), adFK("publisher", "testapp.Publisher"),
		}, migrations.ModelOptions{})
		changes := getADChanges(t, nil, []*migrations.ModelState{authorSep, f.publisher, contractSep}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertNumberMigrations(t, changes, "contract", 1)
		assertNumberMigrations(t, changes, "authors", 2)
		assertMigrationDependencies(t, changes, "authors", 1,
			migrations.MigrationKey{App: "authors", Name: "auto_1"},
			migrations.MigrationKey{App: "contract", Name: "auto_1"},
			migrations.MigrationKey{App: "testapp", Name: "auto_1"},
		)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		assertOperationTypes(t, changes, "contract", 0, []string{"CreateModel"})
		assertOperationTypes(t, changes, "authors", 0, []string{"CreateModel"})
		assertOperationTypes(t, changes, "authors", 1, []string{"AddField"})
	})

	run("test_many_to_many_removed_before_through_model", func(t *testing.T) {
		changes := getADChanges(t,
			[]*migrations.ModelState{f.bookWithMultipleAuthorsThroughAttribution, f.authorName, f.attribution},
			[]*migrations.ModelState{f.bookWithNoAuthor, f.authorName}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"RemoveField", "DeleteModel"})
		op0 := getADOp(t, changes, "otherapp", 0, 0).(*migrations.RemoveField)
		assertStrEq(t, "op0.name", op0.Name, "authors")
		assertStrEqCI(t, "op0.model", op0.ModelName, "book")
		assertStrEq(t, "op1", getADOp(t, changes, "otherapp", 0, 1).(*migrations.DeleteModel).Name, "Attribution")
	})

	run("test_many_to_many_removed_before_through_model_2", func(t *testing.T) {
		changes := getADChanges(t,
			[]*migrations.ModelState{f.bookWithMultipleAuthorsThroughAttribution, f.authorName, f.attribution},
			[]*migrations.ModelState{f.authorName}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"RemoveField", "DeleteModel", "DeleteModel"})
		op0 := getADOp(t, changes, "otherapp", 0, 0).(*migrations.RemoveField)
		assertStrEq(t, "op0.name", op0.Name, "authors")
		assertStrEqCI(t, "op0.model", op0.ModelName, "book")
		assertStrEq(t, "op1", getADOp(t, changes, "otherapp", 0, 1).(*migrations.DeleteModel).Name, "Attribution")
		assertStrEq(t, "op2", getADOp(t, changes, "otherapp", 0, 2).(*migrations.DeleteModel).Name, "Book")
	})

	run("test_m2m_w_through_multistep_remove", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithM2MThrough, f.publisher, f.contract}, []*migrations.ModelState{f.publisher}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RemoveField", "RemoveField", "DeleteModel", "DeleteModel"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.RemoveField).Name, "author")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.RemoveField).Name, "publisher")
		assertStrEq(t, "op2", getADOp(t, changes, "testapp", 0, 2).(*migrations.DeleteModel).Name, "Author")
		assertStrEq(t, "op3", getADOp(t, changes, "testapp", 0, 3).(*migrations.DeleteModel).Name, "Contract")
	})

	run("test_concrete_field_changed_to_many_to_many", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithFormerM2M}, []*migrations.ModelState{f.authorWithM2M, f.publisher}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "RemoveField", "AddField"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Publisher")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.RemoveField).Name, "publishers")
		assertStrEq(t, "op2", getADOp(t, changes, "testapp", 0, 2).(*migrations.AddField).Name, "publishers")
	})

	run("test_many_to_many_changed_to_concrete_field", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithM2M, f.publisher}, []*migrations.ModelState{f.authorWithFormerM2M}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RemoveField", "DeleteModel", "AddField"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.RemoveField).Name, "publishers")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.DeleteModel).Name, "Publisher")
		op2 := getADOp(t, changes, "testapp", 0, 2).(*migrations.AddField)
		assertStrEq(t, "op2", op2.Name, "publishers")
		if op2.Field.MaxLength != 100 {
			t.Fatalf("expected max_length=100, got %d", op2.Field.MaxLength)
		}
	})

	run("test_non_circular_foreignkey_dependency_removal", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorWithPublisher, f.publisherWithAuthor}, nil, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"RemoveField", "DeleteModel", "DeleteModel"})
		op0 := getADOp(t, changes, "testapp", 0, 0).(*migrations.RemoveField)
		assertStrEq(t, "op0.name", op0.Name, "author")
		assertStrEqCI(t, "op0.model", op0.ModelName, "publisher")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.DeleteModel).Name, "Author")
		assertStrEq(t, "op2", getADOp(t, changes, "testapp", 0, 2).(*migrations.DeleteModel).Name, "Publisher")
	})

	run("test_alter_model_options", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorWithOptions}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelOptions"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelOptions)
		if op.Options["verbose_name"] != "Authi" {
			t.Fatalf("expected verbose_name=Authi, got %v", op.Options)
		}

		changes = getADChanges(t, []*migrations.ModelState{f.authorWithOptions}, []*migrations.ModelState{f.authorEmpty}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelOptions"})
		op = getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelOptions)
		if len(op.Options) != 0 {
			t.Fatalf("expected empty options, got %v", op.Options)
		}
	})

	run("test_alter_model_options_proxy", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorProxy, f.authorEmpty}, []*migrations.ModelState{f.authorProxyOptions, f.authorEmpty}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterModelOptions"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterModelOptions)
		assertStrEqCI(t, "name", op.Name, "authorproxy")
		if !reflect.DeepEqual(op.Options, map[string]any{"verbose_name": "Super Author"}) {
			t.Fatalf("unexpected options: %v", op.Options)
		}
	})

	run("test_set_alter_order_with_respect_to", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.book, f.authorWithBook}, []*migrations.ModelState{f.book, f.authorWithBookOrderWRT}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterOrderWithRespectTo"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterOrderWithRespectTo)
		assertStrEq(t, "order_with_respect_to", op.OrderWithRespectTo, "book")
	})

	run("test_add_alter_order_with_respect_to", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorName}, []*migrations.ModelState{f.book, f.authorWithBookOrderWRT}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField", "AlterOrderWithRespectTo"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.AddField).Name, "book")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.AlterOrderWithRespectTo).OrderWithRespectTo, "book")
	})

	run("test_remove_alter_order_with_respect_to", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.book, f.authorWithBookOrderWRT}, []*migrations.ModelState{f.authorName}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AlterOrderWithRespectTo", "RemoveField"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.AlterOrderWithRespectTo).OrderWithRespectTo, "")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.RemoveField).Name, "book")
	})

	run("test_add_model_order_with_respect_to", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.book, f.authorWithBookOrderWRT}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel)
		assertStrEq(t, "order_with_respect_to", op.Options.OrderWithRespectTo, "book")
		for _, fld := range op.Fields {
			if fld.Name == "_order" {
				t.Fatal("_order should not appear in CreateModel fields")
			}
		}
	})

	run("test_add_model_order_with_respect_to_unique_together", func(t *testing.T) {
		after := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adAutoPK("id"), adChar("name", 200), adFK("book", "otherapp.Book"),
		}, migrations.ModelOptions{OrderWithRespectTo: "book", UniqueTogether: [][]string{{"id", "_order"}}})
		changes := getADChanges(t, nil, []*migrations.ModelState{f.book, after}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel)
		assertStrEq(t, "order_with_respect_to", op.Options.OrderWithRespectTo, "book")
		assertTogetherEq(t, op.Options.UniqueTogether, [][]string{{"id", "_order"}})
	})

	run("test_add_model_order_with_respect_to_constraint", func(t *testing.T) {
		con := migrations.ConstraintState{Name: "book_order_gt_1", Kind: "check", Check: orm.Q(orm.KV{"_order__gt": 1})}
		after := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adAutoPK("id"), adChar("name", 200), adFK("book", "otherapp.Book"),
		}, migrations.ModelOptions{OrderWithRespectTo: "book", Constraints: []migrations.ConstraintState{con}})
		changes := getADChanges(t, nil, []*migrations.ModelState{f.book, after}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel)
		if len(op.Options.Constraints) != 1 || !op.Options.Constraints[0].Equal(con) {
			t.Fatalf("unexpected constraints: %+v", op.Options.Constraints)
		}
	})

	run("test_add_model_order_with_respect_to_index", func(t *testing.T) {
		idx := migrations.IndexState{Fields: []string{"_order"}, Name: "book_order_idx"}
		after := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
			adAutoPK("id"), adChar("name", 200), adFK("book", "otherapp.Book"),
		}, migrations.ModelOptions{OrderWithRespectTo: "book", Indexes: []migrations.IndexState{idx}})
		changes := getADChanges(t, nil, []*migrations.ModelState{f.book, after}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		op := getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel)
		if len(op.Options.Indexes) != 1 || !op.Options.Indexes[0].Equal(idx) {
			t.Fatalf("unexpected indexes: %+v", op.Options.Indexes)
		}
	})

	run("test_set_alter_order_with_respect_to_index_constraint_unique_together", func(t *testing.T) {
		cases := []struct {
			op   string
			opts migrations.ModelOptions
		}{
			{"AddIndex", migrations.ModelOptions{OrderWithRespectTo: "book", Indexes: []migrations.IndexState{{Fields: []string{"_order"}, Name: "book_order_idx"}}}},
			{"AddConstraint", migrations.ModelOptions{OrderWithRespectTo: "book", Constraints: []migrations.ConstraintState{{Name: "book_order_gt_1", Kind: "check", Check: orm.Q(orm.KV{"_order__gt": 1})}}}},
			{"AlterUniqueTogether", migrations.ModelOptions{OrderWithRespectTo: "book", UniqueTogether: [][]string{{"id", "_order"}}}},
		}
		for _, tc := range cases {
			after := migrations.NewModelState("testapp", "Author", []migrations.FieldState{
				adAutoPK("id"), adChar("name", 200), adFK("book", "otherapp.Book"),
			}, tc.opts)
			changes := getADChanges(t, []*migrations.ModelState{f.book, f.authorWithBook}, []*migrations.ModelState{f.book, after}, nil)
			assertNumberMigrations(t, changes, "testapp", 1)
			assertOperationTypes(t, changes, "testapp", 0, []string{"AlterOrderWithRespectTo", tc.op})
		}
	})

	run("test_alter_model_managers", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.otherPony}, []*migrations.ModelState{f.otherPonyFood}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterModelManagers"})
		op := getADOp(t, changes, "otherapp", 0, 0).(*migrations.AlterModelManagers)
		assertStrEqCI(t, "name", op.Name, "pony")
		if !reflect.DeepEqual(op.Managers, []string{"food_qs", "food_mgr", "food_mgr_kwargs"}) {
			t.Fatalf("unexpected managers: %v", op.Managers)
		}
	})

	run("test_swappable_first_inheritance", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.customUser, f.aardvark}, nil)
		assertNumberMigrations(t, changes, "thirdapp", 1)
		assertOperationTypes(t, changes, "thirdapp", 0, []string{"CreateModel", "CreateModel"})
		assertStrEq(t, "op0", getADOp(t, changes, "thirdapp", 0, 0).(*migrations.CreateModel).Name, "CustomUser")
		assertStrEq(t, "op1", getADOp(t, changes, "thirdapp", 0, 1).(*migrations.CreateModel).Name, "Aardvark")
	})

	run("test_default_related_name_option", func(t *testing.T) {
		ms1 := migrations.NewModelState("app", "model", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{DefaultRelatedName: "related_name"})
		changes := getADChanges(t, nil, []*migrations.ModelState{ms1}, nil)
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"CreateModel"})
		assertStrEq(t, "default_related_name", getADOp(t, changes, "app", 0, 0).(*migrations.CreateModel).Options.DefaultRelatedName, "related_name")

		ms2 := migrations.NewModelState("app", "Model", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{})
		changes = getADChanges(t, []*migrations.ModelState{ms1}, []*migrations.ModelState{ms2}, nil)
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"AlterModelOptions"})
		op := getADOp(t, changes, "app", 0, 0).(*migrations.AlterModelOptions)
		if len(op.Options) != 0 {
			t.Fatalf("expected empty options, got %v", op.Options)
		}
	})

	run("test_swappable_first_setting", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.customUserNoInherit, f.aardvark}, nil,
			migrations.WithAuthUserModel("thirdapp.CustomUser"))
		assertNumberMigrations(t, changes, "thirdapp", 1)
		assertOperationTypes(t, changes, "thirdapp", 0, []string{"CreateModel", "CreateModel"})
		assertStrEq(t, "op0", getADOp(t, changes, "thirdapp", 0, 0).(*migrations.CreateModel).Name, "CustomUser")
		assertStrEq(t, "op1", getADOp(t, changes, "thirdapp", 0, 1).(*migrations.CreateModel).Name, "Aardvark")
	})

	run("test_bases_first", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.aardvarkBasedOnAuthor, f.authorName}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "CreateModel"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Author")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.CreateModel).Name, "Aardvark")
	})

	run("test_bases_first_mixed_case_app_label", func(t *testing.T) {
		appLabel := "MiXedCaseApp"
		owner := migrations.NewModelState(appLabel, "owner", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{})
		place := migrations.NewModelState(appLabel, "place", []migrations.FieldState{adAutoPK("id"), adFK("owner", "MiXedCaseApp.owner")}, migrations.ModelOptions{})
		restaurant := migrations.NewModelState(appLabel, "restaurant", nil, migrations.ModelOptions{}, "MiXedCaseApp.place")
		changes := getADChanges(t, nil, []*migrations.ModelState{owner, place, restaurant}, nil)
		assertNumberMigrations(t, changes, appLabel, 1)
		assertOperationTypes(t, changes, appLabel, 0, []string{"CreateModel", "CreateModel", "CreateModel"})
		assertStrEq(t, "op0", getADOp(t, changes, appLabel, 0, 0).(*migrations.CreateModel).Name, "owner")
		assertStrEq(t, "op1", getADOp(t, changes, appLabel, 0, 1).(*migrations.CreateModel).Name, "place")
		assertStrEq(t, "op2", getADOp(t, changes, appLabel, 0, 2).(*migrations.CreateModel).Name, "restaurant")
	})

	run("test_multiple_bases", func(t *testing.T) {
		A := migrations.NewModelState("app", "A", []migrations.FieldState{adAutoPK("a_id")}, migrations.ModelOptions{})
		B := migrations.NewModelState("app", "B", []migrations.FieldState{adAutoPK("b_id")}, migrations.ModelOptions{})
		C := migrations.NewModelState("app", "C", nil, migrations.ModelOptions{}, "app.A", "app.B")
		D := migrations.NewModelState("app", "D", nil, migrations.ModelOptions{}, "app.A", "app.B")
		E := migrations.NewModelState("app", "E", nil, migrations.ModelOptions{}, "app.A", "app.B")
		changes := getADChanges(t, nil, []*migrations.ModelState{A, B, C, D, E}, nil)
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"CreateModel", "CreateModel", "CreateModel", "CreateModel", "CreateModel"})
		for i, want := range []string{"A", "B", "C", "D", "E"} {
			assertStrEq(t, want, getADOp(t, changes, "app", 0, i).(*migrations.CreateModel).Name, want)
		}
	})

	run("test_proxy_bases_first", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.authorEmpty, f.authorProxy, f.authorProxyProxy}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "CreateModel", "CreateModel"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Author")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.CreateModel).Name, "AuthorProxy")
		assertStrEq(t, "op2", getADOp(t, changes, "testapp", 0, 2).(*migrations.CreateModel).Name, "AAuthorProxyProxy")
	})

	run("test_pk_fk_included", func(t *testing.T) {
		changes := getADChanges(t, nil, []*migrations.ModelState{f.aardvarkPKFKAuthor, f.authorName}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "CreateModel"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Author")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.CreateModel).Name, "Aardvark")
	})

	run("test_first_dependency", func(t *testing.T) {
		graph := migrations.NewMigrationGraph()
		before := makeProjectState()
		after := makeProjectState(f.bookMigrationsFK)
		after.RealApps["migrations"] = struct{}{}
		ad := migrations.NewMigrationAutodetector(before, after, nil)
		changes, err := ad.DetectChanges(graph)
		if err != nil {
			t.Fatal(err)
		}
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "otherapp", 0, migrations.MigrationKey{App: "migrations", Name: "__first__"})
	})

	run("test_last_dependency", func(t *testing.T) {
		graph := migrations.NewMigrationGraph()
		k1 := migrations.MigrationKey{App: "migrations", Name: "0001_initial"}
		k2 := migrations.MigrationKey{App: "migrations", Name: "0002_second"}
		_ = graph.AddNode(k1, nil)
		_ = graph.AddNode(k2, nil)
		_ = graph.AddDependency(&k2, k2, k1, false)
		before := makeProjectState()
		after := makeProjectState(f.bookMigrationsFK)
		after.RealApps["migrations"] = struct{}{}
		ad := migrations.NewMigrationAutodetector(before, after, nil)
		changes, err := ad.DetectChanges(graph)
		if err != nil {
			t.Fatal(err)
		}
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "otherapp", 0, migrations.MigrationKey{App: "migrations", Name: "0002_second"})
	})

	run("test_alter_fk_before_model_deletion", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorName, f.publisherWithAuthor}, []*migrations.ModelState{f.aardvarkTestapp, f.publisherWithAardvarkAuthor}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel", "AlterField", "DeleteModel"})
		assertStrEq(t, "op0", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Aardvark")
		assertStrEq(t, "op1", getADOp(t, changes, "testapp", 0, 1).(*migrations.AlterField).Name, "author")
		assertStrEq(t, "op2", getADOp(t, changes, "testapp", 0, 2).(*migrations.DeleteModel).Name, "Author")
	})

	run("test_fk_dependency_other_app", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorName, f.book}, []*migrations.ModelState{f.authorWithBook, f.book}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField"})
		assertStrEq(t, "name", getADOp(t, changes, "testapp", 0, 0).(*migrations.AddField).Name, "book")
		assertMigrationDependencies(t, changes, "testapp", 0, migrations.MigrationKey{App: "otherapp", Name: "__first__"})
	})

	run("test_alter_unique_together_fk_to_m2m", func(t *testing.T) {
		bookM2M := migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
			adAutoPK("id"), adM2M("author", "testapp.Author"), adChar("title", 200),
		}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{f.authorName, f.bookUniqueTogether}, []*migrations.ModelState{f.authorName, bookM2M}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterUniqueTogether", "RemoveField", "AddField"})
		assertTogetherEq(t, getADOp(t, changes, "otherapp", 0, 0).(*migrations.AlterUniqueTogether).UniqueTogether, nil)
		assertStrEq(t, "op1", getADOp(t, changes, "otherapp", 0, 1).(*migrations.RemoveField).Name, "author")
		assertStrEq(t, "op2", getADOp(t, changes, "otherapp", 0, 2).(*migrations.AddField).Name, "author")
	})

	run("test_alter_field_to_fk_dependency_other_app", func(t *testing.T) {
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty, f.bookWithNoAuthorFK}, []*migrations.ModelState{f.authorEmpty, f.book}, nil)
		assertNumberMigrations(t, changes, "otherapp", 1)
		assertOperationTypes(t, changes, "otherapp", 0, []string{"AlterField"})
		assertMigrationDependencies(t, changes, "otherapp", 0, migrations.MigrationKey{App: "testapp", Name: "__first__"})
	})

	run("test_circular_dependency_mixed_addcreate", func(t *testing.T) {
		address := migrations.NewModelState("a", "Address", []migrations.FieldState{adAutoPK("id"), adFK("country", "b.DeliveryCountry")}, migrations.ModelOptions{})
		person := migrations.NewModelState("a", "Person", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{})
		apackage := migrations.NewModelState("b", "APackage", []migrations.FieldState{adAutoPK("id"), adFK("person", "a.Person")}, migrations.ModelOptions{})
		country := migrations.NewModelState("b", "DeliveryCountry", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{})
		changes := getADChanges(t, nil, []*migrations.ModelState{address, person, apackage, country}, nil)
		assertNumberMigrations(t, changes, "a", 2)
		assertNumberMigrations(t, changes, "b", 1)
		assertOperationTypes(t, changes, "a", 0, []string{"CreateModel", "CreateModel"})
		assertOperationTypes(t, changes, "a", 1, []string{"AddField"})
		assertOperationTypes(t, changes, "b", 0, []string{"CreateModel", "CreateModel"})
	})

	run("test_circular_dependency_swappable", func(t *testing.T) {
		tenant := migrations.NewModelState("a", "Tenant", []migrations.FieldState{adAutoPK("id"), adFK("primary_address", "b.Address")}, migrations.ModelOptions{}, "AbstractBaseUser")
		address := migrations.NewModelState("b", "Address", []migrations.FieldState{adAutoPK("id"), adFK("tenant", "a.Tenant")}, migrations.ModelOptions{})
		changes := getADChanges(t, nil, []*migrations.ModelState{address, tenant}, nil, migrations.WithAuthUserModel("a.Tenant"))
		assertNumberMigrations(t, changes, "a", 2)
		assertOperationTypes(t, changes, "a", 0, []string{"CreateModel"})
		assertOperationTypes(t, changes, "a", 1, []string{"AddField"})
		assertMigrationDependencies(t, changes, "a", 0)
		assertMigrationDependencies(t, changes, "a", 1, migrations.MigrationKey{App: "a", Name: "auto_1"}, migrations.MigrationKey{App: "b", Name: "auto_1"})
		assertNumberMigrations(t, changes, "b", 1)
		assertOperationTypes(t, changes, "b", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "b", 0, migrations.MigrationKey{App: "__setting__", Name: "AUTH_USER_MODEL"})
	})

	run("test_circular_dependency_swappable2", func(t *testing.T) {
		address := migrations.NewModelState("a", "Address", []migrations.FieldState{adAutoPK("id"), adFK("tenant", "b.Tenant")}, migrations.ModelOptions{})
		tenant := migrations.NewModelState("b", "Tenant", []migrations.FieldState{adAutoPK("id"), adFK("primary_address", "a.Address")}, migrations.ModelOptions{}, "AbstractBaseUser")
		changes := getADChanges(t, nil, []*migrations.ModelState{address, tenant}, nil, migrations.WithAuthUserModel("b.Tenant"))
		assertNumberMigrations(t, changes, "a", 2)
		assertOperationTypes(t, changes, "a", 0, []string{"CreateModel"})
		assertOperationTypes(t, changes, "a", 1, []string{"AddField"})
		assertMigrationDependencies(t, changes, "a", 0)
		assertMigrationDependencies(t, changes, "a", 1, migrations.MigrationKey{App: "__setting__", Name: "AUTH_USER_MODEL"}, migrations.MigrationKey{App: "a", Name: "auto_1"})
		assertNumberMigrations(t, changes, "b", 1)
		assertOperationTypes(t, changes, "b", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "b", 0, migrations.MigrationKey{App: "a", Name: "auto_1"})
	})

	run("test_circular_dependency_swappable_self", func(t *testing.T) {
		person := migrations.NewModelState("a", "Person", []migrations.FieldState{
			adAutoPK("id"),
			adFK("parent1", "a.Person", func(fs *migrations.FieldState) { fs.Relation.RelatedName = "children" }),
		}, migrations.ModelOptions{})
		changes := getADChanges(t, nil, []*migrations.ModelState{person}, nil, migrations.WithAuthUserModel("a.Person"))
		assertNumberMigrations(t, changes, "a", 1)
		assertOperationTypes(t, changes, "a", 0, []string{"CreateModel"})
		assertMigrationDependencies(t, changes, "a", 0)
	})

	run("test_swappable_circular_multi_mti", func(t *testing.T) {
		parent := migrations.NewModelState("a", "Parent", []migrations.FieldState{adFK("user", "a.User")}, migrations.ModelOptions{})
		child := migrations.NewModelState("a", "Child", nil, migrations.ModelOptions{}, "a.Parent")
		user := migrations.NewModelState("a", "User", nil, migrations.ModelOptions{}, "AbstractBaseUser", "a.Child")
		changes := getADChanges(t, nil, []*migrations.ModelState{parent, child, user}, nil, migrations.WithAuthUserModel("a.User"))
		assertNumberMigrations(t, changes, "a", 1)
		assertOperationTypes(t, changes, "a", 0, []string{"CreateModel", "CreateModel", "CreateModel", "AddField"})
	})

	run("test_add_blank_textfield_and_charfield", func(t *testing.T) {
		q := migrations.CallbackQuestioner{
			OnNotNullAddition: func(fieldName, modelName string) (bool, any) {
				t.Fatalf("Should not have prompted for not null addition (%s.%s)", modelName, fieldName)
				return false, nil
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorWithBiographyBlank}, q)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField", "AddField"})
	})

	run("test_add_non_blank_textfield_and_charfield", func(t *testing.T) {
		calls := 0
		q := migrations.CallbackQuestioner{
			OnNotNullAddition: func(fieldName, modelName string) (bool, any) {
				calls++
				return false, nil
			},
		}
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorWithBiographyNonBlank}, q)
		if calls != 2 {
			t.Fatalf("expected 2 prompts, got %d", calls)
		}
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"AddField", "AddField"})
	})

	run("test_mti_inheritance_model_removal", func(t *testing.T) {
		animal := migrations.NewModelState("app", "Animal", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{})
		dog := migrations.NewModelState("app", "Dog", nil, migrations.ModelOptions{}, "app.Animal")
		changes := getADChanges(t, []*migrations.ModelState{animal, dog}, []*migrations.ModelState{animal}, nil)
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"DeleteModel"})
		assertStrEq(t, "name", getADOp(t, changes, "app", 0, 0).(*migrations.DeleteModel).Name, "Dog")
	})

	run("test_add_model_with_field_removed_from_base_model", func(t *testing.T) {
		before := []*migrations.ModelState{
			migrations.NewModelState("app", "readable", []migrations.FieldState{adAutoPK("id"), adChar("title", 200)}, migrations.ModelOptions{}),
		}
		after := []*migrations.ModelState{
			migrations.NewModelState("app", "readable", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{}),
			migrations.NewModelState("app", "book", []migrations.FieldState{adChar("title", 200)}, migrations.ModelOptions{}, "app.readable"),
		}
		changes := getADChanges(t, before, after, nil)
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"RemoveField", "CreateModel"})
		op0 := getADOp(t, changes, "app", 0, 0).(*migrations.RemoveField)
		assertStrEq(t, "op0.name", op0.Name, "title")
		assertStrEqCI(t, "op0.model", op0.ModelName, "readable")
		assertStrEq(t, "op1.name", getADOp(t, changes, "app", 0, 1).(*migrations.CreateModel).Name, "book")
	})

	run("test_parse_number", func(t *testing.T) {
		cases := []struct {
			name string
			want int
			ok   bool
		}{
			{"no_number", 0, false},
			{"0001_initial", 1, true},
			{"0002_model3", 2, true},
			{"0002_auto_20380101_1112", 2, true},
			{"0002_squashed_0003", 3, true},
			{"0002_model2_squashed_0003_other4", 3, true},
			{"0002_squashed_0003_squashed_0004", 4, true},
			{"0002_model2_squashed_0003_other4_squashed_0005_other6", 5, true},
			{"0002_custom_name_20380101_1112_squashed_0003_model", 3, true},
			{"2_squashed_4", 4, true},
		}
		for _, tc := range cases {
			got, ok := migrations.ParseMigrationNumber(tc.name)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("ParseMigrationNumber(%q) = (%d, %v), want (%d, %v)", tc.name, got, ok, tc.want, tc.ok)
			}
		}
	})

	run("test_add_custom_fk_with_hardcoded_to", func(t *testing.T) {
		bookHardcoded := migrations.NewModelState("testapp", "Book", []migrations.FieldState{
			adFK("author", "testapp.Author"),
		}, migrations.ModelOptions{})
		changes := getADChanges(t, []*migrations.ModelState{f.authorEmpty}, []*migrations.ModelState{f.authorEmpty, bookHardcoded}, nil)
		assertNumberMigrations(t, changes, "testapp", 1)
		assertOperationTypes(t, changes, "testapp", 0, []string{"CreateModel"})
		assertStrEq(t, "name", getADOp(t, changes, "testapp", 0, 0).(*migrations.CreateModel).Name, "Book")
	})

	run("test_add_composite_pk", func(t *testing.T) {
		calls := 0
		q := migrations.CallbackQuestioner{
			OnNotNullAddition: func(fieldName, modelName string) (bool, any) {
				calls++
				return false, nil
			},
		}
		before := []*migrations.ModelState{
			migrations.NewModelState("app", "foo", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{}),
		}
		after := []*migrations.ModelState{
			migrations.NewModelState("app", "foo", []migrations.FieldState{
				{Name: "pk", Type: "CompositePrimaryKey", PrimaryKey: true, CompositeFields: []string{"foo_id", "bar_id"}},
				adInt("id"),
			}, migrations.ModelOptions{}),
		}
		changes := getADChanges(t, before, after, q)
		if calls != 0 {
			t.Fatalf("expected 0 ask_not_null_addition calls, got %d", calls)
		}
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"AddField", "AlterField"})
		op0 := getADOp(t, changes, "app", 0, 0).(*migrations.AddField)
		assertStrEq(t, "op0.name", op0.Name, "pk")
		if op0.PreserveDefault != nil && !*op0.PreserveDefault {
			t.Fatal("expected preserve_default=true on AddField(pk)")
		}
		op1 := getADOp(t, changes, "app", 0, 1).(*migrations.AlterField)
		assertStrEq(t, "op1.name", op1.Name, "id")
	})

	run("test_remove_composite_pk", func(t *testing.T) {
		before := []*migrations.ModelState{
			migrations.NewModelState("app", "foo", []migrations.FieldState{
				{Name: "pk", Type: "CompositePrimaryKey", PrimaryKey: true, CompositeFields: []string{"foo_id", "bar_id"}},
				adInt("id"),
			}, migrations.ModelOptions{}),
		}
		after := []*migrations.ModelState{
			migrations.NewModelState("app", "foo", []migrations.FieldState{adAutoPK("id")}, migrations.ModelOptions{}),
		}
		changes := getADChanges(t, before, after, nil)
		assertNumberMigrations(t, changes, "app", 1)
		assertOperationTypes(t, changes, "app", 0, []string{"RemoveField", "AlterField"})
		assertStrEq(t, "op0", getADOp(t, changes, "app", 0, 0).(*migrations.RemoveField).Name, "pk")
		assertStrEq(t, "op1", getADOp(t, changes, "app", 0, 1).(*migrations.AlterField).Name, "id")
	})
}

func TestMigrationSuggestNameTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("MigrationSuggestNameTests/"+name, fn)
	}

	run("test_no_operations", func(t *testing.T) {
		m := &migrations.Migration{Name: "some_migration", AppLabel: "test_app"}
		if !strings.HasPrefix(m.SuggestName(), "auto_") {
			t.Fatalf("expected auto_ prefix, got %q", m.SuggestName())
		}
	})

	run("test_no_operations_initial", func(t *testing.T) {
		m := &migrations.Migration{Name: "some_migration", AppLabel: "test_app", Initial: migrations.Bool(true)}
		assertStrEq(t, "suggest_name", m.SuggestName(), "initial")
	})

	run("test_single_operation", func(t *testing.T) {
		m1 := migrations.NewMigration("test_app", "0001_initial", &migrations.CreateModel{Name: "Person"})
		assertStrEq(t, "m1", m1.SuggestName(), "person")
		m2 := migrations.NewMigration("test_app", "0002_initial", &migrations.DeleteModel{Name: "Person"})
		assertStrEq(t, "m2", m2.SuggestName(), "delete_person")
	})

	run("test_single_operation_long_name", func(t *testing.T) {
		longName := strings.Repeat("A", 53)
		m := migrations.NewMigration("test_app", "some_migration", &migrations.CreateModel{Name: longName})
		assertStrEq(t, "suggest_name", m.SuggestName(), strings.Repeat("a", 53))
	})

	run("test_two_operations", func(t *testing.T) {
		m := migrations.NewMigration("test_app", "some_migration", &migrations.CreateModel{Name: "Person"}, &migrations.DeleteModel{Name: "Animal"})
		assertStrEq(t, "suggest_name", m.SuggestName(), "person_delete_animal")
	})

	run("test_two_create_models", func(t *testing.T) {
		m := migrations.NewMigration("test_app", "0001_initial", &migrations.CreateModel{Name: "Person"}, &migrations.CreateModel{Name: "Animal"})
		assertStrEq(t, "suggest_name", m.SuggestName(), "person_animal")
	})

	run("test_two_create_models_with_initial_true", func(t *testing.T) {
		m := migrations.NewMigration("test_app", "0001_initial", &migrations.CreateModel{Name: "Person"}, &migrations.CreateModel{Name: "Animal"})
		m.Initial = migrations.Bool(true)
		assertStrEq(t, "suggest_name", m.SuggestName(), "initial")
	})

	run("test_many_operations_suffix", func(t *testing.T) {
		m := migrations.NewMigration("test_app", "some_migration",
			&migrations.CreateModel{Name: "Person1"},
			&migrations.CreateModel{Name: "Person2"},
			&migrations.CreateModel{Name: "Person3"},
			&migrations.DeleteModel{Name: "Person4"},
			&migrations.DeleteModel{Name: "Person5"},
		)
		assertStrEq(t, "suggest_name", m.SuggestName(), "person1_person2_person3_delete_person4_and_more")
	})

	run("test_operation_with_no_suggested_name", func(t *testing.T) {
		m := migrations.NewMigration("test_app", "some_migration",
			&migrations.CreateModel{Name: "Person"},
			&migrations.RunSQL{SQL: "SELECT 1 FROM person;"},
		)
		if !strings.HasPrefix(m.SuggestName(), "auto_") {
			t.Fatalf("expected auto_ prefix, got %q", m.SuggestName())
		}
	})

	run("test_operation_with_invalid_chars_in_suggested_name", func(t *testing.T) {
		m := migrations.NewMigration("test_app", "some_migration",
			&migrations.AddConstraint{
				ModelName:  "Person",
				Constraint: migrations.ConstraintState{Name: "person.name-*~unique!", Kind: "unique", Fields: []string{"name"}},
			},
		)
		assertStrEq(t, "suggest_name", m.SuggestName(), "person_person_name_unique_")
	})

	run("test_none_name", func(t *testing.T) {
		m := migrations.NewMigration("test_app", "0001_initial", &migrations.RunSQL{SQL: "SELECT 1 FROM person;"})
		if !strings.HasPrefix(m.SuggestName(), "auto_") {
			t.Fatalf("expected auto_ prefix, got %q", m.SuggestName())
		}
	})

	run("test_none_name_with_initial_true", func(t *testing.T) {
		m := migrations.NewMigration("test_app", "0001_initial", &migrations.RunSQL{SQL: "SELECT 1 FROM person;"})
		m.Initial = migrations.Bool(true)
		assertStrEq(t, "suggest_name", m.SuggestName(), "initial")
	})

	run("test_auto", func(t *testing.T) {
		m := migrations.NewMigration("test_app", "0001_initial")
		if !strings.HasPrefix(m.SuggestName(), "auto_") {
			t.Fatalf("expected auto_ prefix, got %q", m.SuggestName())
		}
	})
}
