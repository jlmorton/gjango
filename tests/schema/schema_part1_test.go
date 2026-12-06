package schema

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type customDBTypeField struct {
	*orm.CharField
	customType string
}

func (f *customDBTypeField) DBType(backend.Backend) string { return f.customType }
func (f *customDBTypeField) ColumnSpec(reg *orm.Registry, b backend.Backend) (backend.ColumnSpec, error) {
	spec, err := f.CharField.ColumnSpec(reg, b)
	spec.DBType = f.customType
	return spec, err
}
func (f *customDBTypeField) Clone() orm.Field {
	return &customDBTypeField{
		CharField:  f.CharField.Clone().(*orm.CharField),
		customType: f.customType,
	}
}

func addCICollationPG(t *testing.T, env *schemaTestEnv) string {
	t.Helper()
	ctx := context.Background()
	_, err := env.db.ExecContext(ctx, "CREATE COLLATION IF NOT EXISTS case_insensitive (provider = icu, locale = 'und-u-ks-level2', deterministic = false)")
	ormtest.AssertNoError(t, err)
	t.Cleanup(func() {
		_, _ = env.db.ExecContext(ctx, "DROP COLLATION IF EXISTS case_insensitive")
	})
	return "case_insensitive"
}

func TestSchemaTestsPart1(t *testing.T) {
	env := openSchemaTestDB(t)
	ctx := context.Background()

	run := func(name string, fn func(t *testing.T)) {
		t.Run("SchemaTests/"+name, func(t *testing.T) {
			t.Cleanup(func() {
				cleanupSchemaTables(t, env.db)
			})
			fn(t)
		})
	}

	// 1
	run("test_creation_deletion", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		_, err := orm.Objects[*orm.DynamicModel](env.db, author).Fetch(ctx)
		ormtest.AssertNoError(t, err)

		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.DeleteModel(ctx, author))
		})
		_, err = orm.Objects[*orm.DynamicModel](env.db, author).Fetch(ctx)
		if err == nil {
			t.Fatal("expected DatabaseError querying deleted table")
		}
	})

	// 2
	run("test_fk", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys(), "supports_foreign_keys")
		author := defaultAuthorMeta()
		tag := defaultTagMeta()
		book := defaultBookMeta()
		reg := makeReg(author, tag, book)

		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, tag))
		})
		_, err := orm.Objects[*orm.DynamicModel](env.db, author).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*orm.DynamicModel](env.db, book).Fetch(ctx)
		ormtest.AssertNoError(t, err)

		_, err = createDynamic(ctx, env.db, book, orm.KV{
			"author_id": 1,
			"title":     "Much Ado About Foreign Keys",
			"pub_date":  time.Now().UTC(),
		})
		ormtest.AssertIntegrityError(t, err)

		oldF, _ := book.GetField("author")
		newF := orm.NewForeignKey("author", "schema.Tag", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(tag))
		book2 := makeModel("Book", "schema_book", []orm.Field{
			book.LocalFields[0], newF, book.LocalFields[2], book.LocalFields[3],
		})
		reg2 := makeReg(author, tag, book2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, book2, oldF, newF, true))
		})
		env.assertForeignKeyExists(t, book.DBTable, "author_id", tag.DBTable)
	})

	// 3
	run("test_inline_fk", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().CanCreateInlineFK(), "can_create_inline_fk")
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		note := defaultNoteMeta()
		reg := makeReg(author, book, note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		env.assertForeignKeyNotExists(t, note.DBTable, "book_id", book.DBTable)

		newF := orm.NewForeignKey("book", "schema.Book", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(book))
		ed := env.newEditor(t, reg)
		ormtest.AssertNoError(t, ed.AddField(ctx, note, newF))
		for _, stmt := range ed.DeferredSQL {
			s := stmt.Render()
			if strings.HasPrefix(s, "ALTER TABLE") && strings.Contains(s, "ADD CONSTRAINT") {
				t.Fatalf("unexpected deferred ALTER TABLE ADD CONSTRAINT: %s", s)
			}
		}
		ormtest.AssertNoError(t, ed.Close(ctx))
		env.assertForeignKeyExists(t, note.DBTable, "book_id", book.DBTable)
	})

	// 4
	run("test_add_inline_fk_update_data", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().CanCreateInlineFK(), "can_create_inline_fk")
		node := defaultNodeMeta()
		reg := makeReg(node)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, node))
		})
		parent, err := createDynamic(ctx, env.db, node, orm.KV{})
		ormtest.AssertNoError(t, err)

		newF := orm.NewForeignKey("new_parent_fk", "schema.Node", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(node), orm.WithRelFieldOption(orm.WithNull()))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, node, newF))
			ormtest.AssertNoError(t, ed.Execute(ctx, "UPDATE schema_node SET new_parent_fk_id = %s;", parent.PK()))
		})
		idxs := env.getIndexes(t, node.DBTable)
		if env.db.Features().IndexesForeignKeys() {
			if !containsStr(idxs, "new_parent_fk_id") {
				t.Fatalf("expected new_parent_fk_id in indexes %v", idxs)
			}
		}
	})

	// 5
	run("test_add_inline_fk_index_update_data", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().CanCreateInlineFK() && env.db.Features().AllowsMultipleConstraintsOnSameFields(), "can_create_inline_fk+allows_multiple_constraints_on_same_fields")
		node := makeModel("Node", "schema_node", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		})
		reg := makeReg(node)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, node))
		})
		parent, err := createDynamic(ctx, env.db, node, orm.KV{})
		ormtest.AssertNoError(t, err)

		newF := orm.NewForeignKey("new_parent_fk", "schema.Node", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(node), orm.WithRelFieldOption(orm.WithNull()))
		node2 := makeModel("Node", "schema_node", append(append([]orm.Field(nil), node.LocalFields...), newF))
		reg2 := makeReg(node2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, node2, newF))
			ormtest.AssertNoError(t, ed.Execute(ctx, "UPDATE schema_node SET new_parent_fk_id = %s;", parent.PK()))
			ormtest.AssertNoError(t, ed.AddIndex(ctx, node2, orm.Index([]string{"new_parent_fk"}, orm.WithIndexName("new_parent_inline_fk_idx"))))
		})
		if !containsStr(env.getIndexes(t, node.DBTable), "new_parent_fk_id") {
			t.Fatal("expected new_parent_fk_id index")
		}
	})

	// 6
	run("test_char_field_with_db_index_to_fk", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys(), "supports_foreign_keys")
		author := defaultAuthorMeta()
		m := defaultAuthorCharFieldWithIndexMeta()
		reg := makeReg(author, m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		oldF, _ := m.GetField("char_field")
		newF := orm.NewForeignKey("char_field", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author), orm.WithRelFieldOption(orm.WithBlank()))
		m2 := makeModel("AuthorCharFieldWithIndex", m.DBTable, []orm.Field{m.LocalFields[0], newF})
		reg2 := makeReg(author, m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
		})
		env.assertForeignKeyExists(t, m.DBTable, "char_field_id", author.DBTable)
	})

	// 7
	run("test_text_field_with_db_index_to_fk", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys() && env.db.Features().SupportsIndexOnTextField(), "supports_foreign_keys+supports_index_on_text_field")
		author := defaultAuthorMeta()
		m := defaultAuthorTextFieldWithIndexMeta()
		reg := makeReg(author, m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		oldF, _ := m.GetField("text_field")
		newF := orm.NewForeignKey("text_field", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author), orm.WithRelFieldOption(orm.WithBlank()))
		m2 := makeModel("AuthorTextFieldWithIndex", m.DBTable, []orm.Field{m.LocalFields[0], newF})
		reg2 := makeReg(author, m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
		})
		env.assertForeignKeyExists(t, m.DBTable, "text_field_id", author.DBTable)
	})

	// 8
	run("test_char_field_pk_to_auto_field", func(t *testing.T) {
		foo := makeModel("Foo", "schema_foo", []orm.Field{
			orm.NewCharField("id", orm.WithMaxLength(255), orm.WithPrimaryKey()),
		})
		reg := makeReg(foo)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, foo))
		})
		oldF, _ := foo.GetField("id")
		newF := orm.NewAutoField("id", orm.WithPrimaryKey())
		foo2 := makeModel("Foo", "schema_foo", []orm.Field{newF})
		reg2 := makeReg(foo2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, foo2, oldF, newF, true))
		})
	})

	// 9
	run("test_fk_to_proxy", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys(), "supports_foreign_keys")
		author := defaultAuthorMeta()
		proxy := makeModel("AuthorProxy", author.DBTable, nil, func(m *orm.ModelMeta) {
			m.Proxy = true
			m.ProxyForModel = author
		})
		ref := makeModel("AuthorRef", "schema_authorref", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("author", "schema.AuthorProxy", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author)),
		})
		reg := makeReg(author, proxy, ref)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, ref))
		})
		env.assertForeignKeyExists(t, ref.DBTable, "author_id", author.DBTable)
	})

	// 10
	run("test_fk_db_constraint", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys() && env.db.Features().CanIntrospectForeignKeys(), "supports_foreign_keys+can_introspect_foreign_keys")
		tag := defaultTagMeta()
		author := defaultAuthorMeta()
		bookWeak := defaultBookWeakMeta()
		reg := makeReg(tag, author, bookWeak)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, tag))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bookWeak))
		})
		env.assertForeignKeyNotExists(t, bookWeak.DBTable, "author_id", author.DBTable)

		newF := orm.NewForeignKey("tag", "schema.Tag", orm.WithOnDelete(types.CASCADE), orm.WithDBConstraint(false), orm.WithTargetMeta(tag), orm.WithRelFieldOption(orm.WithNull()))
		author2 := makeModel("Author", author.DBTable, append(append([]orm.Field(nil), author.LocalFields...), newF))
		reg2 := makeReg(tag, author2, bookWeak)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author2, newF))
		})
		env.assertForeignKeyNotExists(t, author.DBTable, "tag_id", tag.DBTable)

		newF2 := orm.NewForeignKey("tag", "schema.Tag", orm.WithOnDelete(types.CASCADE), orm.WithDBConstraint(true), orm.WithTargetMeta(tag), orm.WithRelFieldOption(orm.WithNull()))
		author3 := makeModel("Author", author.DBTable, append(append([]orm.Field(nil), author.LocalFields...), newF2))
		reg3 := makeReg(tag, author3, bookWeak)
		env.withEditor(t, reg3, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author3, newF, newF2, true))
		})
		env.assertForeignKeyExists(t, author.DBTable, "tag_id", tag.DBTable)

		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, newF2, newF, true))
		})
		env.assertForeignKeyNotExists(t, author.DBTable, "tag_id", tag.DBTable)
	})

	// 11
	run("test_no_db_constraint_added_during_primary_key_change", func(t *testing.T) {
		author := makeModel("Author", "schema_author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		})
		bookWeak := makeModel("BookWeak", "schema_bookweak", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithDBConstraint(false), orm.WithTargetMeta(author)),
		})
		reg := makeReg(author, bookWeak)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bookWeak))
		})
		env.assertForeignKeyNotExists(t, bookWeak.DBTable, "author_id", author.DBTable)

		oldF, _ := author.GetField("id")
		newF := orm.NewBigAutoField("id", orm.WithPrimaryKey())
		author2 := makeModel("Author", "schema_author", []orm.Field{newF})
		reg2 := makeReg(author2, bookWeak)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		env.assertForeignKeyNotExists(t, bookWeak.DBTable, "author_id", author.DBTable)
	})

	// 12, 13, 14
	for _, m2mCase := range []string{"test_m2m_db_constraint", "test_m2m_db_constraint_custom", "test_m2m_db_constraint_inherited"} {
		run(m2mCase, func(t *testing.T) {
			env.requireFeature(t, env.db.Features().SupportsForeignKeys(), "supports_foreign_keys")
			tag := defaultTagMeta()
			localAuthor := makeModel("LocalAuthorWithM2M", "schema_localauthorwithm2m", []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
				orm.NewCharField("name", orm.WithMaxLength(255)),
			})
			reg := makeReg(tag, localAuthor)
			env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.CreateModel(ctx, tag))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, localAuthor))
			})
			m2m := orm.NewManyToManyField("tags", "schema.Tag", orm.WithRelatedName("authors"), orm.WithDBConstraint(false), orm.WithTargetMeta(tag))
			localAuthor.ManyToMany = []*orm.ManyToManyField{m2m}
			reg2 := makeReg(tag, localAuthor)
			env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.AddField(ctx, localAuthor, m2m))
			})
			env.assertForeignKeyNotExists(t, m2m.Through.DBTable, "tag_id", tag.DBTable)
		})
	}

	// 15
	run("test_add_field", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		if _, ok := env.columnClasses(t, author.DBTable)["age"]; ok {
			t.Fatal("unexpected age column")
		}
		newF := orm.NewIntegerField("age", orm.WithNull())
		queries := ormtest.CaptureQueries(t, env.db, func() {
			env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
			})
		})
		for _, q := range queries {
			if strings.Contains(q.SQL, "DROP DEFAULT") || strings.Contains(q.SQL, "CREATE TABLE") || strings.Contains(q.SQL, "DROP TABLE") {
				t.Fatalf("unexpected DDL query for nullable AddField: %s", q.SQL)
			}
		}
		cols := env.columnClasses(t, author.DBTable)
		if cols["age"].FieldType != "IntegerField" || !cols["age"].Nullable {
			t.Fatalf("unexpected age column info: %+v", cols["age"])
		}
	})

	// 16
	run("test_add_field_remove_field", func(t *testing.T) {
		tag := defaultTagMeta()
		reg := makeReg(tag)
		ed := env.newEditor(t, reg)
		ormtest.AssertNoError(t, ed.CreateModel(ctx, tag))
		slugF, _ := tag.GetField("slug")
		ormtest.AssertNoError(t, ed.RemoveField(ctx, tag, slugF))
		if len(ed.DeferredSQL) != 0 {
			t.Fatalf("expected empty DeferredSQL, got %v", ed.DeferredSQL)
		}
		ormtest.AssertNoError(t, ed.Close(ctx))
	})

	// 17
	run("test_add_field_temp_default", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Andrew", "height": 30})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Andrea"})
		ormtest.AssertNoError(t, err)

		newF := orm.NewCharField("surname", orm.WithMaxLength(30), orm.WithDefault("Godwin"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		cols := env.columnClasses(t, author.DBTable)
		if cols["surname"].FieldType != "CharField" || cols["surname"].Nullable {
			t.Fatalf("unexpected surname column: %+v", cols["surname"])
		}
	})

	// 18
	run("test_add_field_temp_default_boolean", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Andrew", "height": 30})
		ormtest.AssertNoError(t, err)
		newF := orm.NewBooleanField("awesome", orm.WithDefault(false))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		cols := env.columnClasses(t, author.DBTable)
		if cols["awesome"].FieldType != "BooleanField" {
			t.Fatalf("unexpected awesome column type: %+v", cols["awesome"])
		}
	})

	// 19
	run("test_add_field_default_transform", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Andrew", "height": 30})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Andrea"})
		ormtest.AssertNoError(t, err)
		newF := orm.NewIntegerField("thing", orm.WithDefault(1))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		var count int
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_author WHERE thing = 1").Scan(&count))
		if count != 2 {
			t.Fatalf("count = %d, want 2", count)
		}
	})

	// 20
	run("test_add_field_o2o_nullable", func(t *testing.T) {
		author := defaultAuthorMeta()
		note := defaultNoteMeta()
		reg := makeReg(author, note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		newF := orm.NewOneToOneField("note", "schema.Note", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(note), orm.WithRelFieldOption(orm.WithNull()))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		cols := env.columnClasses(t, author.DBTable)
		if c, ok := cols["note_id"]; !ok || !c.Nullable {
			t.Fatalf("expected nullable note_id column, got %+v (ok=%v)", c, ok)
		}
	})

	// 21
	run("test_add_field_binary", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		newF := orm.NewBinaryField("bits", orm.WithBlank())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		cols := env.columnClasses(t, author.DBTable)
		if cols["bits"].FieldType != "BinaryField" && cols["bits"].FieldType != "TextField" {
			t.Fatalf("unexpected bits FieldType = %q", cols["bits"].FieldType)
		}
	})

	// 22
	run("test_add_field_durationfield_with_default", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		newF := orm.NewDurationField("duration", orm.WithDefault(types.Duration(10*time.Minute)))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		cols := env.columnClasses(t, author.DBTable)
		if env.db.Backend().Vendor() == "postgresql" {
			if cols["duration"].FieldType != "DurationField" {
				t.Fatalf("expected DurationField on PG, got %q", cols["duration"].FieldType)
			}
		} else {
			if cols["duration"].FieldType != "BigIntegerField" && cols["duration"].FieldType != "IntegerField" {
				t.Fatalf("expected integer/bigint duration column on SQLite, got %q", cols["duration"].FieldType)
			}
		}
	})

	// 23
	run("test_add_binaryfield_mediumblob", func(t *testing.T) {
		env.requireVendor(t, "mysql", "MySQL specific")
	})

	// 24
	run("test_add_generated_field_with_kt_model", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsJSONField() && env.db.Features().SupportsStoredGeneratedColumns(), "supports_json_field+supports_stored_generated_columns")
		ktExpr := orm.NewRawSQL("json_extract(\"data\", '$.status')", nil)
		if env.db.Backend().Vendor() == "postgresql" {
			ktExpr = orm.NewRawSQL("\"data\"->>'status'", nil)
		}
		m := makeModel("GeneratedFieldKTModel", "schema_generatedfieldktmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewJSONField("data"),
			orm.NewGeneratedField("status", ktExpr, orm.NewTextField(""), true),
		})
		reg := makeReg(m)
		queries := ormtest.CaptureQueries(t, env.db, func() {
			env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
			})
		})
		for _, q := range queries {
			if strings.Contains(q.SQL, "None") {
				t.Fatalf("unexpected 'None' in generated field SQL: %s", q.SQL)
			}
		}
	})

	// 25
	run("test_add_generated_boolean_field", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsVirtualGeneratedColumns(), "supports_virtual_generated_columns")
		m := makeModel("GeneratedBooleanFieldModel", "schema_generatedbooleanfieldmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewIntegerField("value", orm.WithNull()),
			orm.NewGeneratedField("has_value", orm.NewRawSQL("(\"value\" IS NOT NULL)", nil), orm.NewBooleanField(""), false),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		obj, err := createDynamic(ctx, env.db, m, orm.KV{})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*orm.DynamicModel](env.db, m).Get(ctx, orm.KV{"pk": obj.PK()})
		ormtest.AssertNoError(t, err)
		v, _ := got.GetFieldValue("has_value")
		if v != false {
			t.Fatalf("has_value = %v, want false", v)
		}
		obj2, err := createDynamic(ctx, env.db, m, orm.KV{"value": 1})
		ormtest.AssertNoError(t, err)
		got2, err := orm.Objects[*orm.DynamicModel](env.db, m).Get(ctx, orm.KV{"pk": obj2.PK()})
		ormtest.AssertNoError(t, err)
		v2, _ := got2.GetFieldValue("has_value")
		if v2 != true {
			t.Fatalf("has_value = %v, want true", v2)
		}
	})

	// 26
	run("test_add_generated_field", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsStoredGeneratedColumns(), "supports_stored_generated_columns")
		m := makeModel("GeneratedFieldOutputFieldModel", "schema_generatedfieldoutputfieldmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewDecimalField("price", 7, 2),
			orm.NewGeneratedField("vat_price", orm.NewRawSQL("ROUND(\"price\" * 1.22, 2)", nil), orm.NewDecimalField("", 8, 2), true),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
	})

	// 27
	run("test_add_generated_field_contains", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsStoredGeneratedColumns(), "supports_stored_generated_columns")
		concatSQL := "(\"text\" || '%')"
		containsSQL := "(\"text\" LIKE '%foo%')"
		if env.db.Backend().Vendor() == "postgresql" {
			containsSQL = "(\"text\" LIKE '%foo%')"
		}
		m := makeModel("GeneratedFieldContainsModel", "schema_generatedfieldcontainsmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewTextField("text", orm.WithDefault("foo")),
			orm.NewGeneratedField("generated", orm.NewRawSQL(concatSQL, nil), orm.NewTextField(""), true),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		f := orm.NewGeneratedField("contains_foo", orm.NewRawSQL(containsSQL, nil), orm.NewBooleanField(""), true)
		m2 := makeModel("GeneratedFieldContainsModel", m.DBTable, append(append([]orm.Field(nil), m.LocalFields...), f))
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, m2, f))
		})
		obj, err := createDynamic(ctx, env.db, m2, orm.KV{})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*orm.DynamicModel](env.db, m2).Get(ctx, orm.KV{"pk": obj.PK()})
		ormtest.AssertNoError(t, err)
		if gVal, _ := got.GetFieldValue("generated"); gVal != "foo%" {
			t.Fatalf("generated = %v, want 'foo%%'", gVal)
		}
		if cVal, _ := got.GetFieldValue("contains_foo"); cVal != true {
			t.Fatalf("contains_foo = %v, want true", cVal)
		}
	})

	// 28
	run("test_alter_generated_field", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsStoredGeneratedColumns(), "supports_stored_generated_columns")
		m := makeModel("GeneratedFieldIndexedModel", "schema_generatedfieldindexedmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewIntegerField("number", orm.WithDefault(1)),
			orm.NewGeneratedField("generated", orm.NewRawSQL("\"number\"", nil), orm.NewIntegerField(""), true),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		oldF, _ := m.GetField("generated")
		newF := orm.NewGeneratedField("generated", orm.NewRawSQL("\"number\"", nil), orm.NewIntegerField(""), true, orm.WithDBIndex())
		m2 := makeModel("GeneratedFieldIndexedModel", m.DBTable, []orm.Field{m.LocalFields[0], m.LocalFields[1], newF})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, false))
		})
		if !containsStr(env.getIndexes(t, m.DBTable), "generated") {
			t.Fatal("expected index on generated field")
		}
	})

	// 29
	run("test_add_auto_field", func(t *testing.T) {
		m := makeModel("AddAutoFieldModel", "schema_addautofieldmodel", []orm.Field{
			orm.NewCharField("name", orm.WithMaxLength(255), orm.WithPrimaryKey()),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		oldF, _ := m.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255))
		newAuto := orm.NewAutoField("id", orm.WithPrimaryKey())
		m2 := makeModel("AddAutoFieldModel", m.DBTable, []orm.Field{newF})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, false))
		})
		m3 := makeModel("AddAutoFieldModel", m.DBTable, []orm.Field{newF, newAuto})
		reg3 := makeReg(m3)
		env.withEditor(t, reg3, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, m3, newAuto))
		})
		_, err := createDynamic(ctx, env.db, m3, orm.KV{"name": "test"})
		ormtest.AssertNoError(t, err)
	})

	// 30
	run("test_remove_field", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		nameF, _ := author.GetField("name")
		queries := ormtest.CaptureQueries(t, env.db, func() {
			env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.RemoveField(ctx, author, nameF))
			})
		})
		if _, ok := env.columnClasses(t, author.DBTable)["name"]; ok {
			t.Fatal("expected name column removed")
		}
		for _, q := range queries {
			if strings.Contains(q.SQL, "CREATE TABLE") || strings.Contains(q.SQL, "DROP TABLE") {
				t.Fatalf("unexpected table rebuild query: %s", q.SQL)
			}
		}
	})

	// 31
	run("test_remove_indexed_field", func(t *testing.T) {
		m := defaultAuthorCharFieldWithIndexMeta()
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		f, _ := m.GetField("char_field")
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveField(ctx, m, f))
		})
		if _, ok := env.columnClasses(t, m.DBTable)["char_field"]; ok {
			t.Fatal("expected char_field column removed")
		}
	})

	// 32
	run("test_alter", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		cols := env.columnClasses(t, author.DBTable)
		if cols["name"].FieldType != "CharField" || cols["name"].Nullable {
			t.Fatalf("unexpected initial name col: %+v", cols["name"])
		}
		oldF, _ := author.GetField("name")
		newF := orm.NewTextField("name", orm.WithNull())
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], newF, author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		cols = env.columnClasses(t, author.DBTable)
		if cols["name"].FieldType != "TextField" || !cols["name"].Nullable {
			t.Fatalf("unexpected altered name col: %+v", cols["name"])
		}
		newF2 := orm.NewTextField("name")
		author3 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], newF2, author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg3 := makeReg(author3)
		env.withEditor(t, reg3, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author3, newF, newF2, true))
		})
		cols = env.columnClasses(t, author.DBTable)
		if cols["name"].FieldType != "TextField" || cols["name"].Nullable {
			t.Fatalf("unexpected restored name col: %+v", cols["name"])
		}
	})

	// 33
	run("test_alter_auto_field_to_integer_field", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("id")
		newF := orm.NewIntegerField("id", orm.WithPrimaryKey())
		author2 := makeModel("Author", author.DBTable, []orm.Field{newF, author.LocalFields[1], author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		if env.db.Backend().Vendor() == "postgresql" {
			_, err := createDynamic(ctx, env.db, author2, orm.KV{"name": "no-id"})
			if err == nil {
				t.Fatal("expected error inserting without PK after AutoField->IntegerField")
			}
		}
	})

	// 34
	run("test_alter_auto_field_to_char_field", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("id")
		newF := orm.NewCharField("id", orm.WithPrimaryKey(), orm.WithMaxLength(50))
		author2 := makeModel("Author", author.DBTable, []orm.Field{newF, author.LocalFields[1], author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
	})

	// 35
	run("test_alter_auto_field_quoted_db_column", func(t *testing.T) {
		foo := makeModel("Foo", "schema_foo", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithColumn(`"quoted_id"`)),
		})
		reg := makeReg(foo)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, foo))
		})
		oldF, _ := foo.GetField("id")
		newF := orm.NewBigAutoField("id", orm.WithPrimaryKey(), orm.WithColumn(`"quoted_id"`))
		foo2 := makeModel("Foo", "schema_foo", []orm.Field{newF})
		reg2 := makeReg(foo2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, foo2, oldF, newF, true))
		})
		_, err := createDynamic(ctx, env.db, foo2, orm.KV{})
		ormtest.AssertNoError(t, err)
	})

	// 36
	run("test_alter_not_unique_field_to_primary_key", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idF, _ := author.GetField("id")
		oldUUID, _ := author.GetField("uuid")
		newUUID := orm.NewUUIDField("uuid", orm.WithPrimaryKey())
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[1], author.LocalFields[2], author.LocalFields[3], newUUID})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveField(ctx, author, idF))
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldUUID, newUUID, true))
		})
		counts := env.getConstraintsCount(t, author.DBTable, "uuid", "", "")
		if counts.uniques > 1 {
			t.Fatalf("redundant unique constraint added: %+v", counts)
		}
	})

	// 37
	run("test_alter_primary_key_quoted_db_table", func(t *testing.T) {
		foo := makeModel("Foo", `"foo"`, []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		})
		reg := makeReg(foo)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, foo))
		})
		oldF, _ := foo.GetField("id")
		newF := orm.NewBigAutoField("id", orm.WithPrimaryKey())
		foo2 := makeModel("Foo", `"foo"`, []orm.Field{newF})
		reg2 := makeReg(foo2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, foo2, oldF, newF, true))
		})
		_, err := createDynamic(ctx, env.db, foo2, orm.KV{})
		ormtest.AssertNoError(t, err)
	})

	// 38
	run("test_alter_text_field", func(t *testing.T) {
		note := defaultNoteMeta()
		reg := makeReg(note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		oldF, _ := note.GetField("info")
		newF := orm.NewTextField("info", orm.WithBlank())
		note2 := makeModel("Note", note.DBTable, []orm.Field{note.LocalFields[0], newF, note.LocalFields[2]})
		reg2 := makeReg(note2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note2, oldF, newF, true))
		})
	})

	// 39
	run("test_alter_text_field_to_not_null_with_default_value", func(t *testing.T) {
		note := defaultNoteMeta()
		reg := makeReg(note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		n, err := createDynamic(ctx, env.db, note, orm.KV{"info": "hello", "address": nil})
		ormtest.AssertNoError(t, err)

		oldF, _ := note.GetField("address")
		newF := orm.NewTextField("address", orm.WithBlank(), orm.WithDefault(""))
		note2 := makeModel("Note", note.DBTable, []orm.Field{note.LocalFields[0], note.LocalFields[1], newF})
		reg2 := makeReg(note2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note2, oldF, newF, true))
		})
		got, err := orm.Objects[*orm.DynamicModel](env.db, note2).Get(ctx, orm.KV{"pk": n.PK()})
		ormtest.AssertNoError(t, err)
		addr, _ := got.GetFieldValue("address")
		if addr != "" {
			t.Fatalf("address = %v, want empty string", addr)
		}
	})

	// 40
	run("test_alter_fk_checks_deferred_constraints", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().CanDeferConstraintChecks() && env.db.Features().CanRollbackDDL(), "can_defer_constraint_checks+can_rollback_ddl")
		node := defaultNodeMeta()
		reg := makeReg(node)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, node))
		})
		parent, err := createDynamic(ctx, env.db, node, orm.KV{})
		ormtest.AssertNoError(t, err)
		oldF, _ := node.GetField("parent")
		newF := orm.NewForeignKey("parent", "schema.Node", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(node))
		node2 := makeModel("Node", node.DBTable, []orm.Field{node.LocalFields[0], newF})
		reg2 := makeReg(node2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			_, err := orm.Objects[*orm.DynamicModel](env.db, node).Update(ctx, orm.KV{"parent_id": parent.PK()})
			ormtest.AssertNoError(t, err)
			ormtest.AssertNoError(t, ed.AlterField(ctx, node2, oldF, newF, true))
		})
	})

	// 41
	run("test_alter_null_with_default_value_deferred_constraints", func(t *testing.T) {
		pub := makeModel("Publisher", "schema_publisher", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		})
		art := makeModel("Article", "schema_article", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("publisher", "schema.Publisher", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(pub)),
			orm.NewCharField("title", orm.WithMaxLength(50), orm.WithNull()),
			orm.NewCharField("description", orm.WithMaxLength(100), orm.WithNull()),
		})
		reg := makeReg(pub, art)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, pub))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, art))
		})
		p, err := createDynamic(ctx, env.db, pub, orm.KV{})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, art, orm.KV{"publisher_id": p.PK()})
		ormtest.AssertNoError(t, err)

		oldT, _ := art.GetField("title")
		newT := orm.NewCharField("title", orm.WithMaxLength(50), orm.WithDefault(""))
		oldD, _ := art.GetField("description")
		newD := orm.NewCharField("description", orm.WithMaxLength(100), orm.WithDefault(""))
		artStep1 := makeModel("Article", art.DBTable, []orm.Field{art.LocalFields[0], art.LocalFields[1], newT, oldD})
		artStep2 := makeModel("Article", art.DBTable, []orm.Field{art.LocalFields[0], art.LocalFields[1], newT, newD})
		reg2 := makeReg(pub, artStep2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, artStep1, oldT, newT, true))
			ormtest.AssertNoError(t, ed.AlterField(ctx, artStep2, oldD, newD, true))
		})
	})

	// 42
	run("test_alter_text_field_to_date_field", func(t *testing.T) {
		note := defaultNoteMeta()
		reg := makeReg(note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		_, err := createDynamic(ctx, env.db, note, orm.KV{"info": "1988-05-05"})
		ormtest.AssertNoError(t, err)
		oldF, _ := note.GetField("info")
		newF := orm.NewDateField("info", orm.WithBlank())
		note2 := makeModel("Note", note.DBTable, []orm.Field{note.LocalFields[0], newF, note.LocalFields[2]})
		reg2 := makeReg(note2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note2, oldF, newF, true))
		})
		cols := env.columnClasses(t, note.DBTable)
		if cols["info"].Nullable {
			t.Fatal("expected info column not nullable")
		}
	})

	// 43
	run("test_alter_text_field_to_datetime_field", func(t *testing.T) {
		note := defaultNoteMeta()
		reg := makeReg(note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		_, err := createDynamic(ctx, env.db, note, orm.KV{"info": "1988-05-05 03:16:17.4567"})
		ormtest.AssertNoError(t, err)
		oldF, _ := note.GetField("info")
		newF := orm.NewDateTimeField("info", orm.WithBlank())
		note2 := makeModel("Note", note.DBTable, []orm.Field{note.LocalFields[0], newF, note.LocalFields[2]})
		reg2 := makeReg(note2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note2, oldF, newF, true))
		})
		cols := env.columnClasses(t, note.DBTable)
		if cols["info"].Nullable {
			t.Fatal("expected info column not nullable")
		}
	})

	// 44
	run("test_alter_text_field_to_time_field", func(t *testing.T) {
		note := defaultNoteMeta()
		reg := makeReg(note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		_, err := createDynamic(ctx, env.db, note, orm.KV{"info": "03:16:17.4567"})
		ormtest.AssertNoError(t, err)
		oldF, _ := note.GetField("info")
		newF := orm.NewTimeField("info", orm.WithBlank())
		note2 := makeModel("Note", note.DBTable, []orm.Field{note.LocalFields[0], newF, note.LocalFields[2]})
		reg2 := makeReg(note2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note2, oldF, newF, true))
		})
		cols := env.columnClasses(t, note.DBTable)
		if cols["info"].Nullable {
			t.Fatal("expected info column not nullable")
		}
	})

	// 45
	run("test_alter_textual_field_keep_null_status", func(t *testing.T) {
		env.skipIfFeature(t, env.db.Features().InterpretsEmptyStringsAsNulls(), "interprets_empty_strings_as_nulls")
		note := defaultNoteMeta()
		reg := makeReg(note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		_, err := env.db.ExecContext(ctx, "INSERT INTO schema_note (info) VALUES (NULL)")
		ormtest.AssertIntegrityError(t, err)

		oldF, _ := note.GetField("info")
		newF := orm.NewCharField("info", orm.WithMaxLength(50))
		note2 := makeModel("Note", note.DBTable, []orm.Field{note.LocalFields[0], newF, note.LocalFields[2]})
		reg2 := makeReg(note2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note2, oldF, newF, true))
		})
		_, err = env.db.ExecContext(ctx, "INSERT INTO schema_note (info) VALUES (NULL)")
		ormtest.AssertIntegrityError(t, err)
	})

	// 46
	run("test_alter_textual_field_not_null_to_null", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().InterpretsEmptyStringsAsNulls(), "interprets_empty_strings_as_nulls")
	})

	// 47
	run("test_alter_numeric_field_keep_null_status", func(t *testing.T) {
		ut := defaultUniqueTestMeta()
		reg := makeReg(ut)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, ut))
		})
		_, err := env.db.ExecContext(ctx, "INSERT INTO schema_uniquetest (year, slug) VALUES (NULL, 'aaa')")
		ormtest.AssertIntegrityError(t, err)

		oldF, _ := ut.GetField("year")
		newF := orm.NewBigIntegerField("year")
		ut2 := makeModel("UniqueTest", ut.DBTable, []orm.Field{ut.LocalFields[0], newF, ut.LocalFields[2]}, func(m *orm.ModelMeta) {
			m.UniqueTogether = ut.UniqueTogether
		})
		reg2 := makeReg(ut2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, ut2, oldF, newF, true))
		})
		_, err = env.db.ExecContext(ctx, "INSERT INTO schema_uniquetest (year, slug) VALUES (NULL, 'bbb')")
		ormtest.AssertIntegrityError(t, err)
	})

	// 48
	run("test_alter_null_to_not_null", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		if !env.columnClasses(t, author.DBTable)["height"].Nullable {
			t.Fatal("expected height initially nullable")
		}
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Not null author", "height": 12})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Null author"})
		ormtest.AssertNoError(t, err)

		oldF, _ := author.GetField("height")
		newF := orm.NewPositiveIntegerField("height", orm.WithDefault(42))
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], author.LocalFields[1], newF, author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		if env.columnClasses(t, author.DBTable)["height"].Nullable {
			t.Fatal("expected height NOT NULL")
		}
		r1, err := orm.Objects[*orm.DynamicModel](env.db, author2).Get(ctx, orm.KV{"name": "Not null author"})
		ormtest.AssertNoError(t, err)
		if v, _ := r1.GetFieldValue("height"); v != int64(12) {
			t.Fatalf("got %v, want 12", v)
		}
		r2, err := orm.Objects[*orm.DynamicModel](env.db, author2).Get(ctx, orm.KV{"name": "Null author"})
		ormtest.AssertNoError(t, err)
		if v, _ := r2.GetFieldValue("height"); v != int64(42) {
			t.Fatalf("got %v, want 42", v)
		}
	})

	// 49
	run("test_alter_charfield_to_null", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithNull())
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], newF, author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
	})

	// 50
	run("test_alter_char_field_decrease_length", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": strings.Repeat("x", 255)})
		ormtest.AssertNoError(t, err)
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(254))
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], newF, author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		ed := env.newEditor(t, reg2)
		err = ed.AlterField(ctx, author2, oldF, newF, true)
		_ = ed.Close(ctx)
		if err == nil {
			t.Fatal("expected DataError decreasing varchar length with long row")
		}
		if !errors.Is(err, dberr.ErrData) {
			t.Fatalf("expected DataError, got %T: %v", err, err)
		}
	})

	// 51
	run("test_alter_field_with_custom_db_type", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF := &customDBTypeField{CharField: orm.NewCharField("custom_field"), customType: "varchar(255)"}
		newF := &customDBTypeField{CharField: orm.NewCharField("custom_field"), customType: "varchar(50)"}
		m := makeModel("Author", author.DBTable, append(append([]orm.Field(nil), author.LocalFields...), oldF))
		reg2 := makeReg(m)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, m, oldF))
			ormtest.AssertNoError(t, ed.AlterField(ctx, m, oldF, newF, true))
		})
		cols := env.columnClasses(t, author.DBTable)
		if cols["custom_field"].DisplaySize != 50 {
			t.Fatalf("DisplaySize = %d, want 50", cols["custom_field"].DisplaySize)
		}
	})

	// 52
	run("test_alter_array_field_decrease_base_field_length", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		m := makeModel("ArrayModel", "schema_arraymodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("field", orm.NewCharField("", orm.WithMaxLength(16))),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		_, err := env.db.ExecContext(ctx, `INSERT INTO schema_arraymodel (field) VALUES ($1)`, []string{strings.Repeat("x", 16)})
		ormtest.AssertNoError(t, err)

		oldF, _ := m.GetField("field")
		newF := orm.NewArrayField("field", orm.NewCharField("", orm.WithMaxLength(15)))
		m2 := makeModel("ArrayModel", m.DBTable, []orm.Field{m.LocalFields[0], newF})
		reg2 := makeReg(m2)
		ed := env.newEditor(t, reg2)
		err = ed.AlterField(ctx, m2, oldF, newF, true)
		_ = ed.Close(ctx)
		if !errors.Is(err, dberr.ErrData) {
			t.Fatalf("expected DataError decreasing ArrayField base length, got %v", err)
		}
	})

	// 53
	run("test_alter_array_field_decrease_nested_base_field_length", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		m := makeModel("ArrayModel", "schema_arraymodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("field", orm.NewArrayField("", orm.NewCharField("", orm.WithMaxLength(16)))),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		_, err := env.db.ExecContext(ctx, `INSERT INTO schema_arraymodel (field) VALUES ('{{"xxxxxxxxxxxxxxxx"}}')`)
		ormtest.AssertNoError(t, err)

		oldF, _ := m.GetField("field")
		newF := orm.NewArrayField("field", orm.NewArrayField("", orm.NewCharField("", orm.WithMaxLength(15))))
		m2 := makeModel("ArrayModel", m.DBTable, []orm.Field{m.LocalFields[0], newF})
		reg2 := makeReg(m2)
		ed := env.newEditor(t, reg2)
		err = ed.AlterField(ctx, m2, oldF, newF, true)
		_ = ed.Close(ctx)
		if !errors.Is(err, dberr.ErrData) {
			t.Fatalf("expected DataError decreasing nested ArrayField base length, got %v", err)
		}
	})

	// 54
	run("test_db_collation_arrayfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField() && env.db.Features().SupportsNonDeterministicCollations(), "collation+non_det")
		ci := addCICollationPG(t, env)
		cs := "en-x-icu"
		m := makeModel("ArrayModel", "schema_arraymodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewArrayField("field", orm.NewCharField("", orm.WithMaxLength(16), orm.WithCollation(ci))),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		if got := env.getColumnCollation(t, m.DBTable, "field"); got != ci {
			t.Fatalf("collation = %q, want %q", got, ci)
		}
		oldF, _ := m.GetField("field")
		newF := orm.NewArrayField("field", orm.NewCharField("", orm.WithMaxLength(16), orm.WithCollation(cs)))
		m2 := makeModel("ArrayModel", m.DBTable, []orm.Field{m.LocalFields[0], newF})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
		})
		if got := env.getColumnCollation(t, m.DBTable, "field"); got != cs {
			t.Fatalf("collation = %q, want %q", got, cs)
		}
	})

	// 55
	run("test_unique_with_collation_charfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField() && env.db.Features().SupportsNonDeterministicCollations(), "collation+non_det")
		ci := addCICollationPG(t, env)
		m := makeModel("CiCharModel", "schema_cicharmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("field", orm.WithMaxLength(16), orm.WithCollation(ci), orm.WithUnique()),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		if got := env.getColumnCollation(t, m.DBTable, "field"); got != ci {
			t.Fatalf("collation = %q, want %q", got, ci)
		}
		if !containsStr(env.getUniques(t, m.DBTable), "field") {
			t.Fatal("expected field in uniques")
		}
	})

	// 56
	run("test_unique_with_deterministic_collation_charfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField(), "supports_collation_on_charfield")
		det := env.db.Features().TestCollations()["deterministic"]
		m := makeModel("CharModel", "schema_charmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("field", orm.WithMaxLength(255), orm.WithCollation(det), orm.WithUnique()),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		cons := env.getConstraintsForColumn(t, m.DBTable, "field")
		if !containsStr(cons, "schema_charmodel_field_8b338dea_like") {
			t.Fatalf("expected _like index in %v", cons)
		}
		if !containsStr(env.getConstraintOpclasses(t, "schema_charmodel_field_8b338dea_like"), "varchar_pattern_ops") {
			t.Fatal("expected varchar_pattern_ops")
		}
		if got := env.getColumnCollation(t, m.DBTable, "field"); got != det {
			t.Fatalf("collation = %q, want %q", got, det)
		}
		if !containsStr(env.getUniques(t, m.DBTable), "field") {
			t.Fatal("expected field in uniques")
		}
	})

	// 57
	run("test_relation_to_collation_charfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField() && env.db.Features().SupportsNonDeterministicCollations(), "collation+non_det")
		ci := addCICollationPG(t, env)
		cm := makeModel("CiCharModel", "schema_cicharmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("field", orm.WithMaxLength(16), orm.WithCollation(ci), orm.WithUnique()),
		})
		rm := makeModel("RelationModel", "schema_relationmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewOneToOneField("field", "schema.CiCharModel", orm.WithToField("field"), orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(cm)),
		})
		reg := makeReg(cm, rm)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, cm))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, rm))
		})
		if got := env.getColumnCollation(t, rm.DBTable, "field_id"); got != ci {
			t.Fatalf("RelationModel.field_id collation = %q, want %q", got, ci)
		}
		if got := env.getColumnCollation(t, cm.DBTable, "field"); got != ci {
			t.Fatalf("CiCharModel.field collation = %q, want %q", got, ci)
		}
		if !containsStr(env.getUniques(t, rm.DBTable), "field_id") {
			t.Fatal("expected field_id in uniques")
		}
	})

	// 58
	run("test_relation_to_deterministic_collation_charfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField(), "supports_collation_on_charfield")
		det := env.db.Features().TestCollations()["deterministic"]
		cm := makeModel("CharModel", "schema_charmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("field", orm.WithMaxLength(255), orm.WithCollation(det), orm.WithUnique()),
		})
		rm := makeModel("RelationModel", "schema_relationmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewOneToOneField("field", "schema.CharModel", orm.WithToField("field"), orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(cm)),
		})
		reg := makeReg(cm, rm)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, cm))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, rm))
		})
		if !containsStr(env.getConstraintsForColumn(t, cm.DBTable, "field"), "schema_charmodel_field_8b338dea_like") {
			t.Fatal("expected CharModel _like index")
		}
		if !containsStr(env.getConstraintsForColumn(t, rm.DBTable, "field_id"), "schema_relationmodel_field_id_395fbb08_like") {
			t.Fatal("expected RelationModel _like index")
		}
		if !containsStr(env.getConstraintOpclasses(t, "schema_relationmodel_field_id_395fbb08_like"), "varchar_pattern_ops") {
			t.Fatal("expected varchar_pattern_ops on relation _like index")
		}
		if got := env.getColumnCollation(t, rm.DBTable, "field_id"); got != det {
			t.Fatalf("RelationModel.field_id collation = %q, want %q", got, det)
		}
		if !containsStr(env.getUniques(t, rm.DBTable), "field_id") {
			t.Fatal("expected field_id in uniques")
		}
	})

	// 59
	run("test_alter_textfield_to_null", func(t *testing.T) {
		note := defaultNoteMeta()
		reg := makeReg(note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		oldF, _ := note.GetField("info")
		newF := orm.NewTextField("info", orm.WithNull())
		note2 := makeModel("Note", note.DBTable, []orm.Field{note.LocalFields[0], newF, note.LocalFields[2]})
		reg2 := makeReg(note2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note2, oldF, newF, true))
		})
	})

	// 60
	run("test_alter_null_to_not_null_keeping_default", func(t *testing.T) {
		m := defaultAuthorWithDefaultHeightMeta()
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		if !env.columnClasses(t, m.DBTable)["height"].Nullable {
			t.Fatal("expected height nullable")
		}
		oldF, _ := m.GetField("height")
		newF := orm.NewPositiveIntegerField("height", orm.WithDefault(int64(42)))
		m2 := makeModel("AuthorWithDefaultHeight", m.DBTable, []orm.Field{m.LocalFields[0], m.LocalFields[1], newF})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
		})
		if env.columnClasses(t, m.DBTable)["height"].Nullable {
			t.Fatal("expected height NOT NULL")
		}
	})

	// 61
	run("test_alter_fk", func(t *testing.T) {
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		env.assertForeignKeyExists(t, book.DBTable, "author_id", author.DBTable)
		oldF, _ := book.GetField("author")
		newF := orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author), orm.WithRelFieldOption(orm.WithEditable(false)))
		book2 := makeModel("Book", book.DBTable, []orm.Field{book.LocalFields[0], newF, book.LocalFields[2], book.LocalFields[3]})
		reg2 := makeReg(author, book2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, book2, oldF, newF, true))
		})
		env.assertForeignKeyExists(t, book.DBTable, "author_id", author.DBTable)
	})

	// 62
	run("test_alter_to_fk", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys(), "supports_foreign_keys")
		author := defaultAuthorMeta()
		lb := makeModel("LocalBook", "schema_localbook", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewIntegerField("author"),
			orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex()),
			orm.NewDateTimeField("pub_date"),
		})
		reg := makeReg(author, lb)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, lb))
		})
		for _, c := range env.getConstraints(t, lb.DBTable) {
			if c.ForeignKey != nil {
				t.Fatalf("unexpected FK: %+v", c)
			}
		}
		oldF, _ := lb.GetField("author")
		newF := orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author))
		lb2 := makeModel("LocalBook", lb.DBTable, []orm.Field{lb.LocalFields[0], newF, lb.LocalFields[2], lb.LocalFields[3]})
		reg2 := makeReg(author, lb2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, lb2, oldF, newF, true))
		})
		env.assertForeignKeyExists(t, lb.DBTable, "author_id", author.DBTable)
	})

	// 63
	run("test_alter_o2o_to_fk", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys() && env.db.Features().CanIntrospectForeignKeys(), "fk+introspect")
		author := defaultAuthorMeta()
		bookO2O := defaultBookWithO2OMeta()
		book := defaultBookMeta()
		reg := makeReg(author, bookO2O)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bookO2O))
		})
		a, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Joe"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, bookO2O, orm.KV{"author_id": a.PK(), "title": "Django 1", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, bookO2O, orm.KV{"author_id": a.PK(), "title": "Django 2", "pub_date": time.Now().UTC()})
		ormtest.AssertIntegrityError(t, err)
		_, _, err = orm.Objects[*orm.DynamicModel](env.db, bookO2O).Delete(ctx)
		ormtest.AssertNoError(t, err)

		oldF, _ := bookO2O.GetField("author")
		newF, _ := book.GetField("author")
		reg2 := makeReg(author, book)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, book, oldF, newF, true))
		})
		_, err = createDynamic(ctx, env.db, book, orm.KV{"author_id": a.PK(), "title": "Django 1", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, book, orm.KV{"author_id": a.PK(), "title": "Django 2", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		env.assertForeignKeyExists(t, book.DBTable, "author_id", author.DBTable)
	})

	// 64
	run("test_alter_fk_to_o2o", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys() && env.db.Features().CanIntrospectForeignKeys(), "fk+introspect")
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		bookO2O := defaultBookWithO2OMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		a, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Joe"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, book, orm.KV{"author_id": a.PK(), "title": "Django 1", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, book, orm.KV{"author_id": a.PK(), "title": "Django 2", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		_, _, err = orm.Objects[*orm.DynamicModel](env.db, book).Delete(ctx)
		ormtest.AssertNoError(t, err)

		oldF, _ := book.GetField("author")
		newF, _ := bookO2O.GetField("author")
		reg2 := makeReg(author, bookO2O)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, bookO2O, oldF, newF, true))
		})
		_, err = createDynamic(ctx, env.db, bookO2O, orm.KV{"author_id": a.PK(), "title": "Django 1", "pub_date": time.Now().UTC()})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, bookO2O, orm.KV{"author_id": a.PK(), "title": "Django 2", "pub_date": time.Now().UTC()})
		ormtest.AssertIntegrityError(t, err)
		env.assertForeignKeyExists(t, bookO2O.DBTable, "author_id", author.DBTable)
	})

	// 65
	run("test_alter_field_fk_to_o2o", func(t *testing.T) {
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		bookO2O := defaultBookWithO2OMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		oldF, _ := book.GetField("author")
		newF, _ := bookO2O.GetField("author")
		reg2 := makeReg(author, bookO2O)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, bookO2O, oldF, newF, false))
		})
		counts := env.getConstraintsCount(t, bookO2O.DBTable, "author_id", author.DBTable, "id")
		if counts.uniques != 1 || counts.indexes != 0 {
			t.Fatalf("expected 1 unique, 0 index, got %+v", counts)
		}
	})

	// 66
	run("test_autofield_to_o2o", func(t *testing.T) {
		author := defaultAuthorMeta()
		note := defaultNoteMeta()
		reg := makeReg(author, note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		oldF, _ := author.GetField("id")
		newF := orm.NewAutoField("note_ptr", orm.WithPrimaryKey())
		author2 := makeModel("Author", author.DBTable, []orm.Field{newF, author.LocalFields[1], author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2, note)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		newO2O := orm.NewOneToOneField("note_ptr", "schema.Note", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(note))
		author3 := makeModel("Author", author.DBTable, []orm.Field{newO2O, author.LocalFields[1], author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg3 := makeReg(author3, note)
		env.withEditor(t, reg3, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author3, newF, newO2O, true))
		})
		cols := env.columnClasses(t, author.DBTable)
		if cols["note_ptr_id"].FieldType != "IntegerField" {
			t.Fatalf("expected IntegerField, got %q", cols["note_ptr_id"].FieldType)
		}
	})

	// 67
	run("test_alter_field_fk_keeps_index", func(t *testing.T) {
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		oldF, _ := book.GetField("author")
		newF := orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.PROTECT), orm.WithTargetMeta(author))
		book2 := makeModel("Book", book.DBTable, []orm.Field{book.LocalFields[0], newF, book.LocalFields[2], book.LocalFields[3]})
		reg2 := makeReg(author, book2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, book2, oldF, newF, true))
		})
		counts := env.getConstraintsCount(t, book.DBTable, "author_id", author.DBTable, "id")
		if env.db.Features().IndexesForeignKeys() && counts.indexes != 1 {
			t.Fatalf("expected 1 index, got %+v", counts)
		}
	})

	// 68
	run("test_alter_field_o2o_to_fk", func(t *testing.T) {
		author := defaultAuthorMeta()
		bookO2O := defaultBookWithO2OMeta()
		book := defaultBookMeta()
		reg := makeReg(author, bookO2O)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bookO2O))
		})
		oldF, _ := bookO2O.GetField("author")
		newF, _ := book.GetField("author")
		reg2 := makeReg(author, book)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, book, oldF, newF, false))
		})
		counts := env.getConstraintsCount(t, book.DBTable, "author_id", author.DBTable, "id")
		if counts.uniques != 0 || counts.indexes != 1 {
			t.Fatalf("expected 0 unique, 1 index, got %+v", counts)
		}
	})

	// 69
	run("test_alter_field_o2o_keeps_unique", func(t *testing.T) {
		author := defaultAuthorMeta()
		bookO2O := defaultBookWithO2OMeta()
		reg := makeReg(author, bookO2O)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bookO2O))
		})
		oldF, _ := bookO2O.GetField("author")
		newF := orm.NewOneToOneField("author", "schema.Author", orm.WithOnDelete(types.PROTECT), orm.WithTargetMeta(author))
		book2 := makeModel("BookWithO2O", bookO2O.DBTable, []orm.Field{bookO2O.LocalFields[0], newF, bookO2O.LocalFields[2], bookO2O.LocalFields[3]})
		reg2 := makeReg(author, book2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, book2, oldF, newF, true))
		})
		counts := env.getConstraintsCount(t, book2.DBTable, "author_id", author.DBTable, "id")
		if counts.uniques != 1 || counts.indexes != 0 {
			t.Fatalf("expected 1 unique, 0 index, got %+v", counts)
		}
	})

	// 70
	run("test_alter_db_table_case", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().IgnoresTableNameCase(), "ignores_table_name_case")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.AlterDBTable(ctx, author, author.DBTable, strings.ToUpper(author.DBTable)))
		})
	})

	// 71
	run("test_alter_implicit_id_to_explicit", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("id")
		newF := orm.NewAutoField("id", orm.WithPrimaryKey())
		author2 := makeModel("Author", author.DBTable, []orm.Field{newF, author.LocalFields[1], author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		_, err := createDynamic(ctx, env.db, author2, orm.KV{"name": "Foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author2, orm.KV{"name": "Bar"})
		ormtest.AssertNoError(t, err)
	})

	// 72
	run("test_alter_autofield_pk_to_bigautofield_pk", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("id")
		newF := orm.NewBigAutoField("id", orm.WithPrimaryKey())
		author2 := makeModel("Author", author.DBTable, []orm.Field{newF, author.LocalFields[1], author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		_, err := createDynamic(ctx, env.db, author2, orm.KV{"name": "Foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author2, orm.KV{"name": "Bar"})
		ormtest.AssertNoError(t, err)
	})
}

func containsStr(slice []string, target string) bool {
	for _, s := range slice {
		if s == target {
			return true
		}
	}
	return false
}
