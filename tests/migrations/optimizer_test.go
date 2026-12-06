package migrations_test

import (
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/migrations"
)

func TestOptimizerTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("OptimizerTests/"+name, fn)
	}

	// 1
	run("test_none_app_label", func(t *testing.T) {
		opt := migrations.NewMigrationOptimizer()
		if _, err := opt.OptimizeChecked(nil, ""); err == nil || err.Error() != "app_label must be a str" {
			t.Fatalf("expected 'app_label must be a str', got %v", err)
		}
	})

	// 2
	run("test_single", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{&migrations.DeleteModel{Name: "Foo"}},
			[]migrations.Operation{&migrations.DeleteModel{Name: "Foo"}},
			"", 1, 0,
		)
	})

	// 3
	run("test_create_delete_model", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.DeleteModel{Name: "Foo"},
			},
			nil, "", 0, 0,
		)
	})

	// 4
	run("test_create_rename_model", func(t *testing.T) {
		managers := []string{"objects:EmptyManager"}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{
					Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)},
					Options: migrations.ModelOptions{VerboseName: "Foo"}, Bases: []string{"UnicodeModel"}, Managers: managers,
				},
				&migrations.RenameModel{OldName: "Foo", NewName: "Bar"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{
					Name: "Bar", Fields: []migrations.FieldState{charField("name", 255)},
					Options: migrations.ModelOptions{VerboseName: "Foo"}, Bases: []string{"UnicodeModel"}, Managers: managers,
				},
			}, "", 0, 0,
		)
	})

	// 5
	run("test_rename_model_self", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.RenameModel{OldName: "Foo", NewName: "Baa"},
				&migrations.RenameModel{OldName: "Baa", NewName: "Bar"},
			},
			[]migrations.Operation{&migrations.RenameModel{OldName: "Foo", NewName: "Bar"}},
			"", 0, 0,
		)
	})

	// 6
	run("test_create_alter_model_options", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo"},
				&migrations.AlterModelOptions{Name: "Foo", Options: map[string]any{"verbose_name_plural": "Foozes"}},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Options: migrations.ModelOptions{VerboseNamePlural: "Foozes"}},
			}, "", 0, 0,
		)
	})

	// 7
	run("test_create_alter_model_managers", func(t *testing.T) {
		mgrs := []string{"objects", "things"}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo"},
				&migrations.AlterModelManagers{Name: "Foo", Managers: mgrs},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Managers: mgrs},
			}, "", 0, 0,
		)
	})

	// 8
	run("test_create_alter_model_table", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo"},
				&migrations.AlterModelTable{Name: "foo", Table: "foo"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Options: migrations.ModelOptions{DBTable: "foo"}},
			}, "", 0, 0,
		)
	})

	// 9
	run("test_create_alter_model_table_comment", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo"},
				&migrations.AlterModelTableComment{Name: "foo", TableComment: "A lovely table."},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Options: migrations.ModelOptions{DBTableComment: "A lovely table."}},
			}, "", 0, 0,
		)
	})

	// 10
	run("test_create_model_and_remove_model_options", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "MyModel", Options: migrations.ModelOptions{VerboseName: "My Model"}},
				&migrations.AlterModelOptions{Name: "MyModel", Options: map[string]any{}},
			},
			[]migrations.Operation{&migrations.CreateModel{Name: "MyModel"}},
			"", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "MyModel", Options: migrations.ModelOptions{VerboseName: "My Model", VerboseNamePlural: "My Model plural"}},
				&migrations.AlterModelOptions{Name: "MyModel", Options: map[string]any{"verbose_name": "My Model"}},
			},
			[]migrations.Operation{&migrations.CreateModel{Name: "MyModel", Options: migrations.ModelOptions{VerboseName: "My Model"}}},
			"", 0, 0,
		)
	})

	testCreateAlterDelete := func(t *testing.T, alterFoo migrations.Operation) {
		t.Helper()
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.AlterModelTable{Name: "Foo", Table: "woohoo"},
				alterFoo,
				&migrations.DeleteModel{Name: "Foo"},
			},
			nil, "", 0, 0,
		)
	}

	// 11
	run("test_create_alter_unique_delete_model", func(t *testing.T) {
		testCreateAlterDelete(t, &migrations.AlterUniqueTogether{Name: "Foo", UniqueTogether: [][]string{{"a", "b"}}})
	})
	// 12
	run("test_create_alter_index_delete_model", func(t *testing.T) {
		testCreateAlterDelete(t, &migrations.AlterIndexTogether{Name: "Foo", IndexTogether: [][]string{{"a", "b"}}})
	})
	// 13
	run("test_create_alter_owrt_delete_model", func(t *testing.T) {
		testCreateAlterDelete(t, &migrations.AlterOrderWithRespectTo{Name: "Foo", OrderWithRespectTo: "a"})
	})

	// 14-18
	run("test_alter_alter_table_model", func(t *testing.T) {
		a := &migrations.AlterModelTable{Name: "Foo", Table: "a"}
		b := &migrations.AlterModelTable{Name: "Foo", Table: "b"}
		assertOptimizesTo(t, []migrations.Operation{a, b}, []migrations.Operation{b}, "", 0, 0)
	})
	run("test_alter_alter_unique_model", func(t *testing.T) {
		a := &migrations.AlterUniqueTogether{Name: "Foo", UniqueTogether: [][]string{{"a", "b"}}}
		b := &migrations.AlterUniqueTogether{Name: "Foo", UniqueTogether: [][]string{{"a", "c"}}}
		assertOptimizesTo(t, []migrations.Operation{a, b}, []migrations.Operation{b}, "", 0, 0)
	})
	run("test_alter_alter_index_model", func(t *testing.T) {
		a := &migrations.AlterIndexTogether{Name: "Foo", IndexTogether: [][]string{{"a", "b"}}}
		b := &migrations.AlterIndexTogether{Name: "Foo", IndexTogether: [][]string{{"a", "c"}}}
		assertOptimizesTo(t, []migrations.Operation{a, b}, []migrations.Operation{b}, "", 0, 0)
	})
	run("test_alter_alter_owrt_model", func(t *testing.T) {
		a := &migrations.AlterOrderWithRespectTo{Name: "Foo", OrderWithRespectTo: "a"}
		b := &migrations.AlterOrderWithRespectTo{Name: "Foo", OrderWithRespectTo: "b"}
		assertOptimizesTo(t, []migrations.Operation{a, b}, []migrations.Operation{b}, "", 0, 0)
	})
	run("test_alter_alter_field", func(t *testing.T) {
		a := &migrations.AlterField{ModelName: "Foo", Name: "name", Field: intField("name", false)}
		b := &migrations.AlterField{ModelName: "Foo", Name: "name", Field: migrations.FieldState{Name: "name", Column: "name", Type: "IntegerField", Null: true}}
		assertOptimizesTo(t, []migrations.Operation{a, b}, []migrations.Operation{b}, "", 0, 0)
	})

	// 19
	run("test_optimize_through_create", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("size", false)}},
				&migrations.DeleteModel{Name: "Foo"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("size", false)}},
			}, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("size", false)}},
				&migrations.DeleteModel{Name: "Bar"},
				&migrations.DeleteModel{Name: "Foo"},
			},
			nil, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("size", false)}},
				&migrations.DeleteModel{Name: "Foo"},
				&migrations.DeleteModel{Name: "Bar"},
			},
			nil, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{fkField("other", "testapp.Foo")}},
				&migrations.DeleteModel{Name: "Foo"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{fkField("other", "testapp.Foo")}},
			}, "otherapp", 0, 0,
		)
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
			&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{fkField("other", "Foo")}},
			&migrations.DeleteModel{Name: "Foo"},
		}, "")
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
			&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{fkField("other", "testapp.Foo")}},
			&migrations.DeleteModel{Name: "Foo"},
		}, "testapp")
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
			&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("size", false)}, Bases: []string{"Foo"}},
			&migrations.DeleteModel{Name: "Foo"},
		}, "")
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
			&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("size", false)}, Bases: []string{"testapp.Foo"}},
			&migrations.DeleteModel{Name: "Foo"},
		}, "testapp")
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("size", false)}, Bases: []string{"testapp.Foo"}},
				&migrations.DeleteModel{Name: "Foo"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("size", false)}, Bases: []string{"testapp.Foo"}},
			}, "otherapp", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Person", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.AddField{ModelName: "book", Name: "author", Field: fkField("author", "test_app.Person")},
				&migrations.CreateModel{Name: "Review", Fields: []migrations.FieldState{fkField("book", "test_app.Book")}},
				&migrations.CreateModel{Name: "Reviewer", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.AddField{ModelName: "review", Name: "reviewer", Field: fkField("reviewer", "test_app.Reviewer")},
				&migrations.RemoveField{ModelName: "book", Name: "author"},
				&migrations.DeleteModel{Name: "Person"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Book", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Reviewer", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Review", Fields: []migrations.FieldState{fkField("book", "test_app.Book"), fkField("reviewer", "test_app.Reviewer")}},
			}, "test_app", 0, 0,
		)
	})

	// 20
	run("test_create_model_add_field", func(t *testing.T) {
		mgrs := []string{"objects:EmptyManager"}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}, Options: migrations.ModelOptions{VerboseName: "Foo"}, Bases: []string{"UnicodeModel"}, Managers: mgrs},
				&migrations.AddField{ModelName: "Foo", Name: "age", Field: intField("age", false)},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255), intField("age", false)}, Options: migrations.ModelOptions{VerboseName: "Foo"}, Bases: []string{"UnicodeModel"}, Managers: mgrs},
			}, "", 0, 0,
		)
	})

	// 21
	run("test_create_model_reordering", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Link", Fields: []migrations.FieldState{{Name: "url", Column: "url", Type: "TextField"}}},
				&migrations.AddField{ModelName: "Foo", Name: "link", Field: fkField("link", "migrations.Link")},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Link", Fields: []migrations.FieldState{{Name: "url", Column: "url", Type: "TextField"}}},
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255), fkField("link", "migrations.Link")}},
			}, "", 0, 0,
		)
	})

	// 22
	run("test_create_model_reordering_circular_fk", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{{Name: "url", Column: "url", Type: "TextField"}}},
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.AddField{ModelName: "Bar", Name: "foo_fk", Field: fkField("foo_fk", "migrations.Foo")},
				&migrations.AddField{ModelName: "Foo", Name: "bar_fk", Field: fkField("bar_fk", "migrations.Bar")},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{{Name: "url", Column: "url", Type: "TextField"}, fkField("foo_fk", "migrations.Foo")}},
				&migrations.AddField{ModelName: "Foo", Name: "bar_fk", Field: fkField("bar_fk", "migrations.Bar")},
			}, "", 0, 0,
		)
	})

	// 23
	run("test_create_model_no_reordering_for_unrelated_fk", func(t *testing.T) {
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
			&migrations.CreateModel{Name: "Link", Fields: []migrations.FieldState{{Name: "url", Column: "url", Type: "TextField"}}},
			&migrations.AddField{ModelName: "Other", Name: "link", Field: fkField("link", "migrations.Link")},
		}, "")
	})

	// 24
	run("test_create_model_no_reordering_of_inherited_model", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Other", Fields: []migrations.FieldState{charField("foo", 255)}},
				&migrations.CreateModel{Name: "ParentModel", Fields: []migrations.FieldState{charField("bar", 255)}},
				&migrations.CreateModel{Name: "ChildModel", Fields: []migrations.FieldState{charField("baz", 255)}, Bases: []string{"migrations.parentmodel"}},
				&migrations.AddField{ModelName: "Other", Name: "fk", Field: fkField("fk", "migrations.ChildModel")},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "ParentModel", Fields: []migrations.FieldState{charField("bar", 255)}},
				&migrations.CreateModel{Name: "ChildModel", Fields: []migrations.FieldState{charField("baz", 255)}, Bases: []string{"migrations.parentmodel"}},
				&migrations.CreateModel{Name: "Other", Fields: []migrations.FieldState{charField("foo", 255), fkField("fk", "migrations.ChildModel")}},
			}, "", 0, 0,
		)
	})

	// 25
	run("test_create_model_add_field_not_through_m2m_through", func(t *testing.T) {
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.CreateModel{Name: "Employee"},
			&migrations.CreateModel{Name: "Employer"},
			&migrations.CreateModel{Name: "Employment", Fields: []migrations.FieldState{fkField("employee", "migrations.Employee"), fkField("employment", "migrations.Employer")}},
			&migrations.AddField{ModelName: "Employer", Name: "employees", Field: migrations.FieldState{
				Name: "employees", Type: "ManyToManyField",
				Relation: &migrations.RelationState{Kind: "m2m", TargetModel: "migrations.Employee", Through: "migrations.Employment"},
			}},
		}, "")
	})

	// 26
	run("test_create_model_alter_field", func(t *testing.T) {
		mgrs := []string{"objects:EmptyManager"}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}, Options: migrations.ModelOptions{VerboseName: "Foo"}, Bases: []string{"UnicodeModel"}, Managers: mgrs},
				&migrations.AlterField{ModelName: "Foo", Name: "name", Field: intField("name", false)},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("name", false)}, Options: migrations.ModelOptions{VerboseName: "Foo"}, Bases: []string{"UnicodeModel"}, Managers: mgrs},
			}, "", 0, 0,
		)
	})

	// 27
	run("test_create_model_rename_field", func(t *testing.T) {
		mgrs := []string{"objects:EmptyManager"}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}, Options: migrations.ModelOptions{VerboseName: "Foo"}, Bases: []string{"UnicodeModel"}, Managers: mgrs},
				&migrations.RenameField{ModelName: "Foo", OldName: "name", NewName: "title"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("title", 255)}, Options: migrations.ModelOptions{VerboseName: "Foo"}, Bases: []string{"UnicodeModel"}, Managers: mgrs},
			}, "", 0, 0,
		)
	})

	// 28
	run("test_add_field_rename_field", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.AddField{ModelName: "Foo", Name: "name", Field: charField("name", 255)},
				&migrations.RenameField{ModelName: "Foo", OldName: "name", NewName: "title"},
			},
			[]migrations.Operation{&migrations.AddField{ModelName: "Foo", Name: "title", Field: charField("title", 255)}},
			"", 0, 0,
		)
	})

	// 29
	run("test_alter_field_rename_field", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.AlterField{ModelName: "Foo", Name: "name", Field: charField("name", 255)},
				&migrations.RenameField{ModelName: "Foo", OldName: "name", NewName: "title"},
				&migrations.RenameField{ModelName: "Foo", OldName: "title", NewName: "nom"},
			},
			[]migrations.Operation{
				&migrations.RenameField{ModelName: "Foo", OldName: "name", NewName: "nom"},
				&migrations.AlterField{ModelName: "Foo", Name: "nom", Field: charField("nom", 255)},
			}, "", 0, 0,
		)
	})

	// 30
	run("test_swapping_fields_names", func(t *testing.T) {
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.CreateModel{Name: "MyModel", Fields: []migrations.FieldState{intField("field_a", false), intField("field_b", false)}},
			&migrations.RunSQL{SQL: "SELECT 1"},
			&migrations.RenameField{ModelName: "MyModel", OldName: "field_a", NewName: "field_c"},
			&migrations.RenameField{ModelName: "MyModel", OldName: "field_b", NewName: "field_a"},
			&migrations.RenameField{ModelName: "MyModel", OldName: "field_c", NewName: "field_b"},
		}, "")
	})

	// 31
	run("test_create_model_remove_field", func(t *testing.T) {
		mgrs := []string{"objects:EmptyManager"}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255), intField("age", false)}, Options: migrations.ModelOptions{VerboseName: "Foo"}, Bases: []string{"UnicodeModel"}, Managers: mgrs},
				&migrations.RemoveField{ModelName: "Foo", Name: "age"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}, Options: migrations.ModelOptions{VerboseName: "Foo"}, Bases: []string{"UnicodeModel"}, Managers: mgrs},
			}, "", 0, 0,
		)
	})

	// 32
	run("test_add_field_alter_field", func(t *testing.T) {
		f2 := migrations.FieldState{Name: "age", Column: "age", Type: "FloatField", HasDefault: true, Default: 2.4}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.AddField{ModelName: "Foo", Name: "age", Field: intField("age", false)},
				&migrations.AlterField{ModelName: "Foo", Name: "age", Field: f2},
			},
			[]migrations.Operation{&migrations.AddField{ModelName: "Foo", Name: "age", Field: f2}},
			"", 0, 0,
		)
	})

	// 33
	run("test_add_field_delete_field", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.AddField{ModelName: "Foo", Name: "age", Field: intField("age", false)},
				&migrations.RemoveField{ModelName: "Foo", Name: "age"},
			},
			nil, "", 0, 0,
		)
	})

	// 34
	run("test_alter_field_delete_field", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.AlterField{ModelName: "Foo", Name: "age", Field: intField("age", false)},
				&migrations.RemoveField{ModelName: "Foo", Name: "age"},
			},
			[]migrations.Operation{&migrations.RemoveField{ModelName: "Foo", Name: "age"}},
			"", 0, 0,
		)
	})

	testCreateAlterFooField := func(t *testing.T, alter migrations.Operation, applyOpts func(o *migrations.ModelOptions, renamed, removed bool)) {
		t.Helper()
		var optsOrig, optsRen, optsRem migrations.ModelOptions
		applyOpts(&optsOrig, false, false)
		applyOpts(&optsRen, true, false)
		applyOpts(&optsRem, false, true)

		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false)}},
				alter,
				&migrations.AddField{ModelName: "Foo", Name: "c", Field: intField("c", false)},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false), intField("c", false)}, Options: optsOrig},
			}, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false)}},
				alter,
				&migrations.AlterField{ModelName: "Foo", Name: "b", Field: charField("b", 255)},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), charField("b", 255)}, Options: optsOrig},
			}, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false), intField("c", false)}},
				alter,
				&migrations.AlterField{ModelName: "Foo", Name: "c", Field: charField("c", 255)},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false), charField("c", 255)}, Options: optsOrig},
			}, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false)}},
				alter,
				&migrations.RenameField{ModelName: "Foo", OldName: "b", NewName: "c"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("c", false)}, Options: optsRen},
			}, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false)}},
				alter,
				&migrations.RenameField{ModelName: "Foo", OldName: "b", NewName: "x"},
				&migrations.RenameField{ModelName: "Foo", OldName: "x", NewName: "c"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("c", false)}, Options: optsRen},
			}, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false), intField("c", false)}},
				alter,
				&migrations.RenameField{ModelName: "Foo", OldName: "c", NewName: "d"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false), intField("d", false)}, Options: optsOrig},
			}, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false)}},
				alter,
				&migrations.RemoveField{ModelName: "Foo", Name: "b"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false)}, Options: optsRem},
			}, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false), intField("c", false)}},
				alter,
				&migrations.RemoveField{ModelName: "Foo", Name: "c"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{intField("a", false), intField("b", false)}, Options: optsOrig},
			}, "", 0, 0,
		)
	}

	// 35
	run("test_create_alter_unique_field", func(t *testing.T) {
		testCreateAlterFooField(t, &migrations.AlterUniqueTogether{Name: "Foo", UniqueTogether: [][]string{{"a", "b"}}}, func(o *migrations.ModelOptions, ren, rem bool) {
			switch {
			case ren:
				o.UniqueTogether = [][]string{{"a", "c"}}
			case rem:
				o.UniqueTogether = [][]string{{"a"}}
			default:
				o.UniqueTogether = [][]string{{"a", "b"}}
			}
		})
	})
	// 36
	run("test_create_alter_index_field", func(t *testing.T) {
		testCreateAlterFooField(t, &migrations.AlterIndexTogether{Name: "Foo", IndexTogether: [][]string{{"a", "b"}}}, func(o *migrations.ModelOptions, ren, rem bool) {
			switch {
			case ren:
				o.IndexTogether = [][]string{{"a", "c"}}
			case rem:
				o.IndexTogether = [][]string{{"a"}}
			default:
				o.IndexTogether = [][]string{{"a", "b"}}
			}
		})
	})
	// 37
	run("test_create_alter_owrt_field", func(t *testing.T) {
		testCreateAlterFooField(t, &migrations.AlterOrderWithRespectTo{Name: "Foo", OrderWithRespectTo: "b"}, func(o *migrations.ModelOptions, ren, rem bool) {
			switch {
			case ren:
				o.OrderWithRespectTo = "c"
			case rem:
				o.OrderWithRespectTo = ""
			default:
				o.OrderWithRespectTo = "b"
			}
		})
	})

	// 38
	run("test_optimize_through_fields", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("size", false)}},
				&migrations.AddField{ModelName: "Foo", Name: "age", Field: intField("age", false)},
				&migrations.AddField{ModelName: "Bar", Name: "width", Field: intField("width", false)},
				&migrations.AlterField{ModelName: "Foo", Name: "age", Field: intField("age", false)},
				&migrations.RenameField{ModelName: "Bar", OldName: "size", NewName: "dimensions"},
				&migrations.RemoveField{ModelName: "Foo", Name: "age"},
				&migrations.RenameModel{OldName: "Foo", NewName: "Phou"},
				&migrations.RemoveField{ModelName: "Bar", Name: "dimensions"},
				&migrations.RenameModel{OldName: "Phou", NewName: "Fou"},
				&migrations.DeleteModel{Name: "Fou"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("width", false)}},
			}, "", 0, 0,
		)
	})

	// 39
	run("test_optimize_elidable_operation", func(t *testing.T) {
		elid := &migrations.RunSQL{SQL: "SELECT 1", IsElidable: true}
		assertOptimizesTo(t,
			[]migrations.Operation{
				elid,
				&migrations.CreateModel{Name: "Foo", Fields: []migrations.FieldState{charField("name", 255)}},
				elid,
				&migrations.CreateModel{Name: "Bar", Fields: []migrations.FieldState{intField("size", false)}},
				elid,
				&migrations.RenameModel{OldName: "Foo", NewName: "Phou"},
				&migrations.DeleteModel{Name: "Bar"},
				elid,
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Phou", Fields: []migrations.FieldState{charField("name", 255)}},
			}, "", 0, 0,
		)
	})

	// 40
	run("test_rename_index", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.RenameIndex{ModelName: "Pony", NewName: "mid_name", OldFields: []string{"weight", "pink"}},
				&migrations.RenameIndex{ModelName: "Pony", NewName: "new_name", OldName: "mid_name"},
			},
			[]migrations.Operation{
				&migrations.RenameIndex{ModelName: "Pony", NewName: "new_name", OldFields: []string{"weight", "pink"}},
			}, "", 0, 0,
		)
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.RenameIndex{ModelName: "Pony", NewName: "mid_name", OldName: "old_name"},
				&migrations.RenameIndex{ModelName: "Pony", NewName: "new_name", OldName: "mid_name"},
			},
			[]migrations.Operation{
				&migrations.RenameIndex{ModelName: "Pony", NewName: "new_name", OldName: "old_name"},
			}, "", 0, 0,
		)
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.RenameIndex{ModelName: "Pony", NewName: "mid_name", OldName: "old_name"},
			&migrations.RenameIndex{ModelName: "Pony", NewName: "new_name", OldFields: []string{"weight", "pink"}},
		}, "")
	})

	// 41
	run("test_add_rename_index", func(t *testing.T) {
		cases := []migrations.IndexState{
			{Name: "mid_name", Fields: []string{"weight", "pink"}},
			{Name: "mid_name", Expressions: []string{`ABS("weight")`}},
			{Name: "mid_name", Expressions: []string{`ABS("weight")`}, ConditionSQL: `"weight" > 0`},
		}
		for _, idx := range cases {
			renIdx := idx.Clone()
			renIdx.Name = "new_name"
			assertOptimizesTo(t,
				[]migrations.Operation{
					&migrations.AddIndex{ModelName: "Pony", Index: idx},
					&migrations.RenameIndex{ModelName: "Pony", NewName: "new_name", OldName: "mid_name"},
				},
				[]migrations.Operation{&migrations.AddIndex{ModelName: "Pony", Index: renIdx}},
				"", 0, 0,
			)
			assertDoesNotOptimize(t, []migrations.Operation{
				&migrations.AddIndex{ModelName: "Pony", Index: idx},
				&migrations.RenameIndex{ModelName: "Pony", NewName: "new_name", OldName: "other_name"},
			}, "")
		}
	})

	// 42
	run("test_add_remove_index", func(t *testing.T) {
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.AddIndex{ModelName: "Pony", Index: migrations.IndexState{Name: "idx_pony_weight_pink", Fields: []string{"weight", "pink"}}},
				&migrations.RemoveIndex{ModelName: "Pony", Name: "idx_pony_weight_pink"},
			},
			nil, "", 0, 0,
		)
	})

	// 43
	run("test_add_remove_constraint", func(t *testing.T) {
		c := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "constraint_pony_pink_gt_2", CheckSQL: `"pink" > 2`}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.AddConstraint{ModelName: "Pony", Constraint: c},
				&migrations.RemoveConstraint{ModelName: "Pony", Name: c.Name},
			},
			nil, "", 0, 0,
		)
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.AddConstraint{ModelName: "Pony", Constraint: c},
			&migrations.RemoveConstraint{ModelName: "Pony", Name: "other_name"},
		}, "")
	})

	// 44
	run("test_multiple_alter_constraints", func(t *testing.T) {
		c1 := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "pink_gt_2", CheckSQL: `"pink" > 2`, ViolationErrorMessage: "ERROR"}
		c2 := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "pink_gt_2", CheckSQL: `"pink" > 2`, ViolationErrorMessage: "error"}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.AlterConstraint{ModelName: "Pony", Name: "pink_gt_2", Constraint: c1},
				&migrations.AlterConstraint{ModelName: "Pony", Name: "pink_gt_2", Constraint: c2},
			},
			[]migrations.Operation{
				&migrations.AlterConstraint{ModelName: "Pony", Name: "pink_gt_2", Constraint: c2},
			}, "", 0, 0,
		)
		c3 := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "pink_gt_3", CheckSQL: `"weight" > 3`, ViolationErrorMessage: "error"}
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.AlterConstraint{ModelName: "Pony", Name: "pink_gt_2", Constraint: c1},
			&migrations.AlterConstraint{ModelName: "Pony", Name: "pink_gt_3", Constraint: c3},
		}, "")
	})

	// 45
	run("test_alter_remove_constraint", func(t *testing.T) {
		c := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "pink_gt_2", CheckSQL: `"pink" > 2`}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.AlterConstraint{ModelName: "Pony", Name: "pink_gt_2", Constraint: c},
				&migrations.RemoveConstraint{ModelName: "Pony", Name: "pink_gt_2"},
			},
			[]migrations.Operation{&migrations.RemoveConstraint{ModelName: "Pony", Name: "pink_gt_2"}},
			"", 0, 0,
		)
	})

	// 46
	run("test_add_alter_constraint", func(t *testing.T) {
		c := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "pink_gt_2", CheckSQL: `"pink" > 2`}
		cErr := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "pink_gt_2", CheckSQL: `"pink" > 2`, ViolationErrorMessage: "error"}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.AddConstraint{ModelName: "Pony", Constraint: c},
				&migrations.AlterConstraint{ModelName: "Pony", Name: "pink_gt_2", Constraint: cErr},
			},
			[]migrations.Operation{&migrations.AddConstraint{ModelName: "Pony", Constraint: cErr}},
			"", 0, 0,
		)
	})

	// 47
	run("test_create_model_add_index", func(t *testing.T) {
		idxAge := migrations.IndexState{Name: "idx_pony_age", Fields: []string{"age"}}
		idxWt := migrations.IndexState{Name: "idx_pony_weight", Fields: []string{"weight"}}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{intField("weight", false), intField("age", false)}, Options: migrations.ModelOptions{Indexes: []migrations.IndexState{idxAge}}},
				&migrations.AddIndex{ModelName: "Pony", Index: idxWt},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{intField("weight", false), intField("age", false)}, Options: migrations.ModelOptions{Indexes: []migrations.IndexState{idxAge, idxWt}}},
			}, "", 0, 0,
		)
	})

	// 48
	run("test_create_model_remove_index", func(t *testing.T) {
		idxAge := migrations.IndexState{Name: "idx_pony_age", Fields: []string{"age"}}
		idxWt := migrations.IndexState{Name: "idx_pony_weight", Fields: []string{"weight"}}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{intField("weight", false), intField("age", false)}, Options: migrations.ModelOptions{Indexes: []migrations.IndexState{idxAge, idxWt}}},
				&migrations.RemoveIndex{ModelName: "Pony", Name: "idx_pony_age"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{intField("weight", false), intField("age", false)}, Options: migrations.ModelOptions{Indexes: []migrations.IndexState{idxWt}}},
			}, "", 0, 0,
		)
	})

	// 49
	run("test_create_model_rename_index_no_old_fields", func(t *testing.T) {
		idxAge := migrations.IndexState{Name: "idx_pony_age", Fields: []string{"age"}}
		assertDoesNotOptimize(t, []migrations.Operation{
			&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{intField("weight", false), intField("age", false)}, Options: migrations.ModelOptions{Indexes: []migrations.IndexState{idxAge}}},
			&migrations.RenameIndex{ModelName: "Pony", NewName: "idx_pony_age_new", OldName: "idx_pony_age"},
		}, "")
	})

	// 50
	run("test_create_model_add_constraint", func(t *testing.T) {
		c := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "pony_weight_gt_0", CheckSQL: `"weight" > 0`}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{intField("weight", false)}},
				&migrations.AddConstraint{ModelName: "Pony", Constraint: c},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{intField("weight", false)}, Options: migrations.ModelOptions{Constraints: []migrations.ConstraintState{c}}},
			}, "", 0, 0,
		)
	})

	// 51
	run("test_create_model_remove_constraint", func(t *testing.T) {
		cChk := migrations.ConstraintState{Kind: backend.ConstraintCheck, Name: "pony_weight_gt_0", CheckSQL: `"weight" > 0`}
		cUq := migrations.ConstraintState{Kind: backend.ConstraintUnique, Name: "pony_weight_unique", Fields: []string{"weight"}}
		assertOptimizesTo(t,
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{intField("weight", false)}, Options: migrations.ModelOptions{Constraints: []migrations.ConstraintState{cChk, cUq}}},
				&migrations.RemoveConstraint{ModelName: "Pony", Name: "pony_weight_gt_0"},
			},
			[]migrations.Operation{
				&migrations.CreateModel{Name: "Pony", Fields: []migrations.FieldState{intField("weight", false)}, Options: migrations.ModelOptions{Constraints: []migrations.ConstraintState{cUq}}},
			}, "", 0, 0,
		)
	})
}
