package schema

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestSchemaTestsPart2(t *testing.T) {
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

	// 73
	run("test_alter_autofield_pk_to_smallautofield_pk", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("id")
		newF := orm.NewSmallAutoField("id", orm.WithPrimaryKey())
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

	// 74
	run("test_alter_int_pk_to_autofield_pk", func(t *testing.T) {
		ipk := defaultIntegerPKMeta()
		reg := makeReg(ipk)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, ipk))
		})
		oldF, _ := ipk.GetField("i")
		newF := orm.NewAutoField("i", orm.WithPrimaryKey())
		ipk2 := makeModel("IntegerPKToAutoField", ipk.DBTable, []orm.Field{newF, ipk.LocalFields[1]})
		reg2 := makeReg(ipk2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, ipk2, oldF, newF, true))
		})
		obj, err := createDynamic(ctx, env.db, ipk2, orm.KV{"j": 1})
		ormtest.AssertNoError(t, err)
		if obj.PK() == nil {
			t.Fatal("expected generated PK")
		}
	})

	// 75
	run("test_alter_int_pk_to_bigautofield_pk", func(t *testing.T) {
		ipk := defaultIntegerPKMeta()
		reg := makeReg(ipk)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, ipk))
		})
		oldF, _ := ipk.GetField("i")
		newF := orm.NewBigAutoField("i", orm.WithPrimaryKey())
		ipk2 := makeModel("IntegerPKToBigAutoField", ipk.DBTable, []orm.Field{newF, ipk.LocalFields[1]})
		reg2 := makeReg(ipk2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, ipk2, oldF, newF, true))
		})
		obj, err := createDynamic(ctx, env.db, ipk2, orm.KV{"j": 1})
		ormtest.AssertNoError(t, err)
		if obj.PK() == nil {
			t.Fatal("expected generated PK")
		}
	})

	// 76
	run("test_alter_smallint_pk_to_smallautofield_pk", func(t *testing.T) {
		m := makeModel("SmallIntegerPK", "schema_smallintegerpk", []orm.Field{
			orm.NewSmallIntegerField("i", orm.WithPrimaryKey()),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		oldF, _ := m.GetField("i")
		newF := orm.NewSmallAutoField("i", orm.WithPrimaryKey())
		m2 := makeModel("IntegerPKToSmallAutoField", m.DBTable, []orm.Field{newF})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
		})
		obj, err := createDynamic(ctx, env.db, m2, orm.KV{})
		ormtest.AssertNoError(t, err)
		if obj.PK() == nil {
			t.Fatal("expected generated PK")
		}
	})

	// 77
	run("test_alter_serial_auto_field_to_bigautofield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		m := makeModel("SerialAutoField", "schema_serialautofield", []orm.Field{
			orm.NewSmallAutoField("id", orm.WithPrimaryKey()),
		})
		reg := makeReg(m)
		_, err := env.db.ExecContext(ctx, `CREATE TABLE "schema_serialautofield" ("id" smallserial NOT NULL PRIMARY KEY)`)
		ormtest.AssertNoError(t, err)
		oldF, _ := m.GetField("id")
		newF := orm.NewBigAutoField("id", orm.WithPrimaryKey())
		m2 := makeModel("SerialAutoField", m.DBTable, []orm.Field{newF})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
		})
		var seqType string
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, `SELECT data_type FROM pg_sequences WHERE sequencename = 'schema_serialautofield_id_seq'`).Scan(&seqType))
		if seqType != "bigint" {
			t.Fatalf("sequence data_type = %q, want bigint", seqType)
		}
		newF2 := orm.NewAutoField("renamed_id", orm.WithPrimaryKey())
		m3 := makeModel("SerialAutoField", m.DBTable, []orm.Field{newF2})
		reg3 := makeReg(m3)
		env.withEditor(t, reg3, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m3, newF, newF2, true))
		})
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, `SELECT data_type FROM pg_sequences WHERE sequencename = 'schema_serialautofield_id_seq'`).Scan(&seqType))
		if seqType != "integer" {
			t.Fatalf("sequence data_type = %q, want integer", seqType)
		}
		_ = reg
	})

	// 78
	run("test_alter_int_pk_to_int_unique", func(t *testing.T) {
		ipk := defaultIntegerPKMeta()
		reg := makeReg(ipk)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, ipk))
		})
		oldI, _ := ipk.GetField("i")
		newI := orm.NewIntegerField("i", orm.WithUnique())
		trans := makeModel("Transitional", "INTEGERPK", []orm.Field{newI, ipk.LocalFields[1]})
		reg2 := makeReg(trans)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, trans, oldI, newI, true))
		})
		pk := env.getPrimaryKey(t, "INTEGERPK")
		if pk != "" && pk != "id" {
			t.Fatalf("expected PK gone (or 'id'), got %q", pk)
		}

		oldJ, _ := trans.GetField("j")
		newJ := orm.NewIntegerField("j", orm.WithPrimaryKey())
		iu := makeModel("IntegerUnique", "INTEGERPK", []orm.Field{newI, newJ})
		reg3 := makeReg(iu)
		env.withEditor(t, reg3, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, iu, oldJ, newJ, true))
		})
		_, err := createDynamic(ctx, env.db, iu, orm.KV{"i": 1, "j": 1})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, iu, orm.KV{"i": 1, "j": 2})
		ormtest.AssertIntegrityError(t, err)
	})

	// 79
	run("test_rename", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("display_name", orm.WithMaxLength(254))
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], newF, author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		cols := env.columnClasses(t, author.DBTable)
		if _, ok := cols["display_name"]; !ok {
			t.Fatal("expected display_name column")
		}
		if _, ok := cols["name"]; ok {
			t.Fatal("unexpected name column")
		}
	})

	// 80
	run("test_rename_referenced_field", func(t *testing.T) {
		author := makeModel("Author", "schema_author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("name", orm.WithMaxLength(255), orm.WithUnique()),
		})
		book := makeModel("Book", "schema_book", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("author", "schema.Author", orm.WithToField("name"), orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author)),
		})
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("renamed", orm.WithMaxLength(255), orm.WithUnique())
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], newF})
		reg2 := makeReg(author2, book)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, false))
		})
		env.assertForeignKeyExists(t, book.DBTable, "author_id", author.DBTable, "renamed")
	})

	// 81
	run("test_rename_keep_null_status", func(t *testing.T) {
		env.skipIfFeature(t, env.db.Features().InterpretsEmptyStringsAsNulls(), "interprets_empty_strings_as_nulls")
		note := defaultNoteMeta()
		reg := makeReg(note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		_, err := env.db.ExecContext(ctx, "INSERT INTO schema_note (info) VALUES (NULL)")
		ormtest.AssertIntegrityError(t, err)

		oldF, _ := note.GetField("info")
		newF := orm.NewTextField("detail_info")
		note2 := makeModel("Note", note.DBTable, []orm.Field{note.LocalFields[0], newF, note.LocalFields[2]})
		reg2 := makeReg(note2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note2, oldF, newF, true))
		})
		cols := env.columnClasses(t, note.DBTable)
		if cols["detail_info"].FieldType != "TextField" {
			t.Fatalf("expected TextField, got %q", cols["detail_info"].FieldType)
		}
		if _, ok := cols["info"]; ok {
			t.Fatal("unexpected info column")
		}
		_, err = env.db.ExecContext(ctx, "INSERT INTO schema_note (detail_info) VALUES (NULL)")
		ormtest.AssertIntegrityError(t, err)
	})

	// 82
	run("test_rename_keep_db_default", func(t *testing.T) {
		m := makeModel("AuthorDbDefault", "schema_authordbdefault", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewIntegerField("birth_year", orm.WithDBDefault("1985")),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		cols := env.columnClasses(t, m.DBTable)
		if !cols["birth_year"].Default.Valid || cols["birth_year"].Default.V != "1985" {
			t.Fatalf("default = %+v, want 1985", cols["birth_year"].Default)
		}
		oldF, _ := m.GetField("birth_year")
		newF := orm.NewIntegerField("renamed_year", orm.WithDBDefault("1985"))
		m2 := makeModel("AuthorDbDefault", m.DBTable, []orm.Field{m.LocalFields[0], newF})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
		})
		cols = env.columnClasses(t, m.DBTable)
		if !cols["renamed_year"].Default.Valid || cols["renamed_year"].Default.V != "1985" {
			t.Fatalf("default = %+v, want 1985", cols["renamed_year"].Default)
		}
	})

	// 83
	run("test_add_field_both_defaults_preserves_db_default", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		f := orm.NewIntegerField("birth_year", orm.WithDefault(1985), orm.WithDBDefault("1988"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, f))
		})
		cols := env.columnClasses(t, author.DBTable)
		if !cols["birth_year"].Default.Valid || cols["birth_year"].Default.V != "1988" {
			t.Fatalf("default = %+v, want 1988", cols["birth_year"].Default)
		}
	})

	// 84
	run("test_add_text_field_with_db_default", func(t *testing.T) {
		m := makeModel("Author", "schema_author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewTextField("description", orm.WithDBDefault("'(missing)'")),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		cols := env.columnClasses(t, m.DBTable)
		if !cols["description"].Default.Valid || !strings.Contains(cols["description"].Default.V, "(missing)") {
			t.Fatalf("expected (missing) in default, got %+v", cols["description"].Default)
		}
	})

	// 85
	run("test_db_default_equivalent_sql_noop", func(t *testing.T) {
		m := makeModel("Author", "schema_author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewTextField("name", orm.WithDBDefault("'foo'")),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		oldF, _ := m.GetField("name")
		newF := orm.NewTextField("name", orm.WithDBDefault("'foo'"))
		m2 := makeModel("Author", m.DBTable, []orm.Field{m.LocalFields[0], newF})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNumQueries(t, env.db, 0, func() {
				ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, false))
			})
		})
	})

	// 86
	run("test_db_default_output_field_resolving", func(t *testing.T) {
		m := makeModel("Author", "schema_author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewJSONField("data", orm.WithDBDefaultExpr(orm.NewValue(map[string]any{"epoch": "1970-01-01T00:00:00Z"}))),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		obj, err := createDynamic(ctx, env.db, m, orm.KV{})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*orm.DynamicModel](env.db, m).Get(ctx, orm.KV{"pk": obj.PK()})
		ormtest.AssertNoError(t, err)
		val, _ := got.GetFieldValue("data")
		mp, ok := val.(map[string]any)
		if !ok || mp["epoch"] != "1970-01-01T00:00:00Z" {
			t.Fatalf("unexpected data value: %#v", val)
		}
	})

	// 87
	run("test_rename_field_with_check_to_truncated_name", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsColumnCheckConstraints() && env.db.Features().CanIntrospectCheckConstraints(), "check+introspect")
		longOld := "field_with_very_looooooong_name"
		longNew := "renamed_field_with_very_long_name"
		m := makeModel("AuthorWithLongColumn", "schema_authorwithlongcolumn", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewPositiveIntegerField(longOld, orm.WithNull()),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		oldF, _ := m.GetField(longOld)
		newF := orm.NewPositiveIntegerField(longNew, orm.WithNull())
		m2 := makeModel("AuthorWithLongColumn", m.DBTable, []orm.Field{m.LocalFields[0], newF})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
		})
		truncCol := longNew
		if maxLen := env.db.Operations().MaxNameLength(); maxLen > 0 {
			truncCol = env.db.Operations().TruncateName(longNew, maxLen)
		}
		var checks []string
		for name, ci := range env.getConstraints(t, m.DBTable) {
			if ci.Check && len(ci.Columns) == 1 && ci.Columns[0] == truncCol {
				checks = append(checks, name)
			}
		}
		if len(checks) != 1 {
			t.Fatalf("expected 1 check constraint on %q, got %v", truncCol, checks)
		}
	})

	// 88, 89, 90
	for _, tcName := range []string{"test_m2m_create", "test_m2m_create_custom", "test_m2m_create_inherited"} {
		run(tcName, func(t *testing.T) {
			author := defaultAuthorMeta()
			tagM2M := defaultTagM2MTestMeta()
			m2m := orm.NewManyToManyField("tags", "schema.TagM2MTest", orm.WithRelatedName("books"), orm.WithTargetMeta(tagM2M))
			book := makeModel("LocalBookWithM2M", "schema_localbookwithm2m", []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
				orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author)),
				orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex()),
				orm.NewDateTimeField("pub_date"),
			}, func(m *orm.ModelMeta) {
				m.ManyToMany = []*orm.ManyToManyField{m2m}
			})
			reg := makeReg(author, tagM2M, book)
			env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, tagM2M))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
			})
			cols := env.columnClasses(t, m2m.Through.DBTable)
			if cols["tagm2mtest_id"].FieldType != "IntegerField" {
				t.Fatalf("expected IntegerField, got %q", cols["tagm2mtest_id"].FieldType)
			}
		})
	}

	// 91, 92, 93
	for _, tcName := range []string{"test_m2m_create_through", "test_m2m_create_through_custom", "test_m2m_create_through_inherited"} {
		run(tcName, func(t *testing.T) {
			tagM2M := defaultTagM2MTestMeta()
			book := makeModel("LocalBookWithM2MThrough", "schema_localbookwithm2mthrough", []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			})
			through := makeModel("LocalTagThrough", "schema_localtagthrough", []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
				orm.NewForeignKey("book", "schema.LocalBookWithM2MThrough", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(book)),
				orm.NewForeignKey("tag", "schema.TagM2MTest", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(tagM2M)),
			})
			m2m := orm.NewManyToManyField("tags", "schema.TagM2MTest", orm.WithRelatedName("books"), orm.WithThroughMeta(through), orm.WithTargetMeta(tagM2M))
			book.ManyToMany = []*orm.ManyToManyField{m2m}
			reg := makeReg(tagM2M, book, through)
			env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.CreateModel(ctx, tagM2M))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, through))
			})
			cols := env.columnClasses(t, through.DBTable)
			if cols["book_id"].FieldType != "IntegerField" || cols["tag_id"].FieldType != "IntegerField" {
				t.Fatalf("unexpected through cols: %+v", cols)
			}
		})
	}

	// 94
	run("test_m2m_through_remove", func(t *testing.T) {
		author := defaultAuthorMeta()
		through := makeModel("LocalAuthorNoteThrough", "schema_localauthornotethrough", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("book", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author)),
			orm.NewForeignKey("tag", "self", orm.WithOnDelete(types.CASCADE)),
		})
		oldM2M := orm.NewManyToManyField("authors", "schema.Author", orm.WithThroughMeta(through), orm.WithTargetMeta(author))
		noteM2M := makeModel("LocalNoteWithM2MThrough", "schema_localnotewithm2mthrough", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		}, func(m *orm.ModelMeta) {
			m.ManyToMany = []*orm.ManyToManyField{oldM2M}
		})
		reg := makeReg(author, through, noteM2M)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, through))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, noteM2M))
		})
		newM2M := orm.NewManyToManyField("authors", "schema.Author", orm.WithTargetMeta(author))
		newNote := makeModel("LocalNoteWithM2MThrough", noteM2M.DBTable, noteM2M.LocalFields, func(m *orm.ModelMeta) {
			m.ManyToMany = []*orm.ManyToManyField{newM2M}
		})
		reg2 := makeReg(author, newNote)
		ed := env.newEditor(t, reg2)
		err := ed.AlterField(ctx, newNote, oldM2M, newM2M, false)
		_ = ed.Close(ctx)
		if err == nil || !strings.Contains(err.Error(), "Cannot alter field") {
			t.Fatalf("expected Cannot alter field error, got %v", err)
		}
	})

	// 95, 96, 97
	for _, tcName := range []string{"test_m2m", "test_m2m_custom", "test_m2m_inherited"} {
		run(tcName, func(t *testing.T) {
			localAuthor := makeModel("LocalAuthorWithM2M", "schema_localauthorwithm2m", []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
				orm.NewCharField("name", orm.WithMaxLength(255)),
			})
			tagM2M := defaultTagM2MTestMeta()
			reg := makeReg(localAuthor, tagM2M)
			env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.CreateModel(ctx, localAuthor))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, tagM2M))
			})
			m2m := orm.NewManyToManyField("tags", "schema.TagM2MTest", orm.WithRelatedName("authors"), orm.WithTargetMeta(tagM2M))
			localAuthor2 := makeModel("LocalAuthorWithM2M", localAuthor.DBTable, localAuthor.LocalFields, func(m *orm.ModelMeta) {
				m.ManyToMany = []*orm.ManyToManyField{m2m}
			})
			reg2 := makeReg(localAuthor2, tagM2M)
			if _, err := env.db.Introspection().TableDescription(ctx, m2m.Through.DBTable); err == nil {
				t.Fatal("expected M2M table not to exist yet")
			}
			queries := ormtest.CaptureQueries(t, env.db, func() {
				env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
					ormtest.AssertNoError(t, ed.AddField(ctx, localAuthor2, m2m))
				})
			})
			createCount := 0
			for _, q := range queries {
				if strings.Contains(q.SQL, "CREATE TABLE") {
					createCount++
				}
				if strings.Contains(q.SQL, "DROP TABLE") {
					t.Fatalf("unexpected DROP TABLE: %s", q.SQL)
				}
			}
			if createCount != 1 {
				t.Fatalf("CREATE TABLE count = %d, want 1", createCount)
			}
			cols := env.columnClasses(t, m2m.Through.DBTable)
			if cols["tagm2mtest_id"].FieldType != "IntegerField" {
				t.Fatalf("expected IntegerField, got %q", cols["tagm2mtest_id"].FieldType)
			}
			env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.AlterField(ctx, localAuthor2, m2m, m2m, true))
			})
			env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.RemoveField(ctx, localAuthor2, m2m))
			})
			if _, err := env.db.Introspection().TableDescription(ctx, m2m.Through.DBTable); err == nil {
				t.Fatal("expected M2M table dropped")
			}
		})
	}

	// 98, 99, 100
	for _, tcName := range []string{"test_m2m_through_alter", "test_m2m_through_alter_custom", "test_m2m_through_alter_inherited"} {
		run(tcName, func(t *testing.T) {
			tagM2M := defaultTagM2MTestMeta()
			la := makeModel("LocalAuthorWithM2MThrough", "schema_localauthorwithm2mthrough", []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
				orm.NewCharField("name", orm.WithMaxLength(255)),
			})
			through := makeModel("LocalAuthorTag", "schema_localauthortag", []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
				orm.NewForeignKey("author", "schema.LocalAuthorWithM2MThrough", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(la)),
				orm.NewForeignKey("tag", "schema.TagM2MTest", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(tagM2M)),
			})
			m2m := orm.NewManyToManyField("tags", "schema.TagM2MTest", orm.WithRelatedName("authors"), orm.WithThroughMeta(through), orm.WithTargetMeta(tagM2M))
			la.ManyToMany = []*orm.ManyToManyField{m2m}
			reg := makeReg(tagM2M, la, through)
			env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.CreateModel(ctx, tagM2M))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, la))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, through))
			})
			if len(env.columnClasses(t, through.DBTable)) != 3 {
				t.Fatal("expected 3 columns")
			}
			newM2M := orm.NewManyToManyField("tags", "schema.TagM2MTest", orm.WithRelatedName("authors"), orm.WithThroughMeta(through), orm.WithTargetMeta(tagM2M))
			env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.AlterField(ctx, la, m2m, newM2M, true))
			})
			if len(env.columnClasses(t, through.DBTable)) != 3 {
				t.Fatal("expected 3 columns after noop alter")
			}
		})
	}

	// 101, 102, 103
	for _, tcName := range []string{"test_m2m_repoint", "test_m2m_repoint_custom", "test_m2m_repoint_inherited"} {
		run(tcName, func(t *testing.T) {
			author := defaultAuthorMeta()
			tagM2M := defaultTagM2MTestMeta()
			ut := defaultUniqueTestMeta()
			oldM2M := orm.NewManyToManyField("tags", "schema.TagM2MTest", orm.WithRelatedName("books"), orm.WithTargetMeta(tagM2M))
			book := makeModel("LocalBookWithM2M", "schema_localbookwithm2m", []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
				orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author)),
				orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex()),
				orm.NewDateTimeField("pub_date"),
			}, func(m *orm.ModelMeta) {
				m.ManyToMany = []*orm.ManyToManyField{oldM2M}
			})
			reg := makeReg(author, tagM2M, ut, book)
			env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, tagM2M))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, ut))
				ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
			})
			if env.db.Features().SupportsForeignKeys() {
				env.assertForeignKeyExists(t, oldM2M.Through.DBTable, "tagm2mtest_id", tagM2M.DBTable)
			}
			newM2M := orm.NewManyToManyField("uniques", "schema.UniqueTest", orm.WithTargetMeta(ut))
			book2 := makeModel("LocalBookWithM2M", book.DBTable, book.LocalFields, func(m *orm.ModelMeta) {
				m.ManyToMany = []*orm.ManyToManyField{newM2M}
			})
			reg2 := makeReg(author, tagM2M, ut, book2)
			env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
				ormtest.AssertNoError(t, ed.AlterField(ctx, book2, oldM2M, newM2M, true))
			})
			if _, err := env.db.Introspection().TableDescription(ctx, oldM2M.Through.DBTable); err == nil {
				t.Fatal("expected old M2M table gone")
			}
			if env.db.Features().SupportsForeignKeys() {
				env.assertForeignKeyExists(t, newM2M.Through.DBTable, "uniquetest_id", ut.DBTable)
			}
		})
	}

	// 104
	run("test_m2m_rename_field_in_target_model", func(t *testing.T) {
		lt := makeModel("LocalTagM2MTest", "schema_localtagm2mtest", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("title", orm.WithMaxLength(255)),
		})
		m2m := orm.NewManyToManyField("tags", "schema.LocalTagM2MTest", orm.WithTargetMeta(lt))
		lm := makeModel("LocalM2M", "schema_localm2m", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		}, func(m *orm.ModelMeta) {
			m.ManyToMany = []*orm.ManyToManyField{m2m}
		})
		reg := makeReg(lt, lm)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, lm))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, lt))
		})
		oldF, _ := lt.GetField("title")
		newF := orm.NewCharField("title1", orm.WithMaxLength(254))
		lt2 := makeModel("LocalTagM2MTest", lt.DBTable, []orm.Field{lt.LocalFields[0], newF})
		reg2 := makeReg(lt2, lm)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, lt2, oldF, newF, true))
		})
		if len(env.columnClasses(t, lm.DBTable)) != 1 {
			t.Fatal("expected 1 column on LocalM2M")
		}
	})

	// 105
	run("test_check_constraints", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsColumnCheckConstraints() && env.db.Features().CanIntrospectCheckConstraints(), "check+introspect")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		hasCheck := func() bool {
			for _, ci := range env.getConstraints(t, author.DBTable) {
				if ci.Check && len(ci.Columns) == 1 && ci.Columns[0] == "height" {
					return true
				}
			}
			return false
		}
		if !hasCheck() {
			t.Fatal("expected check constraint for height")
		}
		oldF, _ := author.GetField("height")
		newF := orm.NewIntegerField("height", orm.WithNull(), orm.WithBlank())
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], author.LocalFields[1], newF, author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		if hasCheck() {
			t.Fatal("expected check constraint for height removed")
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF, oldF, true))
		})
		if !hasCheck() {
			t.Fatal("expected check constraint for height re-added")
		}
	})

	// 106
	run("test_check_constraint_timedelta_param", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsColumnCheckConstraints() && env.db.Features().CanIntrospectCheckConstraints(), "check+introspect")
		m := makeModel("DurationModel", "schema_durationmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewDurationField("duration"),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		c := orm.CheckConstraint("duration_gte_5_minutes", orm.Q(orm.KV{"duration__gt": types.Duration(5 * time.Minute)}))
		m.Constraints = []orm.ConstraintDef{c}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, m, c))
		})
		if _, ok := env.getConstraints(t, m.DBTable)["duration_gte_5_minutes"]; !ok {
			t.Fatal("expected duration_gte_5_minutes constraint")
		}
		_, err := createDynamic(ctx, env.db, m, orm.KV{"duration": types.Duration(4 * time.Minute)})
		ormtest.AssertIntegrityError(t, err)
		_, err = createDynamic(ctx, env.db, m, orm.KV{"duration": types.Duration(10 * time.Minute)})
		ormtest.AssertNoError(t, err)
	})

	// 107
	run("test_check_constraint_exact_jsonfield", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsColumnCheckConstraints() && env.db.Features().CanIntrospectCheckConstraints() && env.db.Features().SupportsJSONField(), "check+json")
		m := makeModel("JSONConstraintModel", "schema_jsonconstraintmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewJSONField("data"),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		c := orm.CheckConstraint("check_only_stable_version", orm.Q(orm.KV{"data__version": "stable"}))
		m.Constraints = []orm.ConstraintDef{c}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, m, c))
		})
		if _, ok := env.getConstraints(t, m.DBTable)["check_only_stable_version"]; !ok {
			t.Fatal("expected check_only_stable_version constraint")
		}
		_, err := createDynamic(ctx, env.db, m, orm.KV{"data": map[string]any{"release": "5.0.2dev", "version": "dev"}})
		ormtest.AssertIntegrityError(t, err)
		_, err = createDynamic(ctx, env.db, m, orm.KV{"data": map[string]any{"release": "5.0.3", "version": "stable"}})
		ormtest.AssertNoError(t, err)
	})

	// 108
	run("test_remove_field_check_does_not_remove_meta_constraints", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsColumnCheckConstraints() && env.db.Features().CanIntrospectCheckConstraints(), "check+introspect")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.CheckConstraint("author_height_gte_0_check", orm.Q(orm.KV{"height__gte": 0}))
		author.Constraints = []orm.ConstraintDef{c}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c))
		})
		cons := env.getConstraints(t, author.DBTable)
		if _, ok := cons[c.Name]; !ok {
			t.Fatal("expected custom check constraint")
		}
		oldF, _ := author.GetField("height")
		newF := orm.NewIntegerField("height", orm.WithNull(), orm.WithBlank())
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], author.LocalFields[1], newF, author.LocalFields[3], author.LocalFields[4]}, func(m *orm.ModelMeta) {
			m.Constraints = author.Constraints
		})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		cons = env.getConstraints(t, author.DBTable)
		if _, ok := cons[c.Name]; !ok {
			t.Fatal("custom check constraint should be preserved")
		}
		for name, ci := range cons {
			if ci.Check && len(ci.Columns) == 1 && ci.Columns[0] == "height" && name != c.Name {
				t.Fatalf("expected field check removed, still found %s", name)
			}
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF, oldF, true))
		})
		cons = env.getConstraints(t, author.DBTable)
		if _, ok := cons[c.Name]; !ok {
			t.Fatal("custom check constraint should still be preserved")
		}
		author.Constraints = nil
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c))
		})
	})

	// 109
	run("test_unique", func(t *testing.T) {
		tag := defaultTagMeta()
		reg := makeReg(tag)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, tag))
		})
		_, err := createDynamic(ctx, env.db, tag, orm.KV{"title": "foo", "slug": "foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, tag, orm.KV{"title": "bar", "slug": "foo"})
		ormtest.AssertIntegrityError(t, err)
		_, _, err = orm.Objects[*orm.DynamicModel](env.db, tag).Delete(ctx)
		ormtest.AssertNoError(t, err)

		oldF, _ := tag.GetField("slug")
		newF := orm.NewSlugField("slug", orm.WithMaxLength(50))
		tag2 := makeModel("Tag", tag.DBTable, []orm.Field{tag.LocalFields[0], tag.LocalFields[1], newF})
		reg2 := makeReg(tag2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, tag2, oldF, newF, true))
		})
		_, err = createDynamic(ctx, env.db, tag2, orm.KV{"title": "foo", "slug": "foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, tag2, orm.KV{"title": "bar", "slug": "foo"})
		ormtest.AssertNoError(t, err)
		_, _, err = orm.Objects[*orm.DynamicModel](env.db, tag2).Delete(ctx)
		ormtest.AssertNoError(t, err)

		newF2 := orm.NewSlugField("slug", orm.WithMaxLength(50), orm.WithUnique())
		tag3 := makeModel("Tag", tag.DBTable, []orm.Field{tag.LocalFields[0], tag.LocalFields[1], newF2})
		reg3 := makeReg(tag3)
		env.withEditor(t, reg3, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, tag3, newF, newF2, true))
		})
		_, err = createDynamic(ctx, env.db, tag3, orm.KV{"title": "foo", "slug": "foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, tag3, orm.KV{"title": "bar", "slug": "foo"})
		ormtest.AssertIntegrityError(t, err)
		_, _, err = orm.Objects[*orm.DynamicModel](env.db, tag3).Delete(ctx)
		ormtest.AssertNoError(t, err)

		newF3 := orm.NewSlugField("slug2", orm.WithMaxLength(50), orm.WithUnique())
		tag4 := defaultTagUniqueRenameMeta()
		reg4 := makeReg(tag4)
		env.withEditor(t, reg4, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, tag4, newF2, newF3, true))
		})
		_, err = createDynamic(ctx, env.db, tag4, orm.KV{"title": "foo", "slug2": "foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, tag4, orm.KV{"title": "bar", "slug2": "foo"})
		ormtest.AssertIntegrityError(t, err)
	})

	// 110
	run("test_unique_name_quoting", func(t *testing.T) {
		m := defaultTagUniqueRenameMeta()
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
			ormtest.AssertNoError(t, ed.AlterDBTable(ctx, m, m.DBTable, "unique-table"))
			m.DBTable = "unique-table"
			ormtest.AssertNoError(t, ed.AlterUniqueTogether(ctx, m, nil, [][]string{{"title", "slug2"}}))
		})
	})

	// 111
	run("test_unique_no_unnecessary_fk_drops", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys(), "supports_foreign_keys")
		if env.db.Backend().Vendor() == "sqlite" {
			t.Skip("SQLite naively remakes the table on field alteration.")
		}
		author := makeModel("Author", "schema_author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("name", orm.WithMaxLength(254), orm.WithUnique()),
		})
		book := makeModel("Book", "schema_book", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author)),
		})
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithUnique())
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], newF})
		reg2 := makeReg(author2, book)
		ed := env.newEditor(t, reg2)
		ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, false))
		if len(ed.Logs) != 1 {
			t.Fatalf("expected 1 SQL statement, got %d: %+v", len(ed.Logs), ed.Logs)
		}
		ormtest.AssertNoError(t, ed.Close(ctx))
	})

	// 112
	run("test_unique_and_reverse_m2m", func(t *testing.T) {
		if env.db.Backend().Vendor() == "sqlite" {
			t.Skip("SQLite naively remakes the table on field alteration.")
		}
		tag := defaultTagMeta()
		m2m := orm.NewManyToManyField("tags", "schema.Tag", orm.WithRelatedName("books"), orm.WithTargetMeta(tag))
		book := makeModel("Book", "schema_book", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		}, func(m *orm.ModelMeta) {
			m.ManyToMany = []*orm.ManyToManyField{m2m}
		})
		reg := makeReg(tag, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, tag))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		oldF, _ := tag.GetField("slug")
		newF := orm.NewSlugField("slug", orm.WithMaxLength(75), orm.WithUnique())
		tag2 := makeModel("Tag", tag.DBTable, []orm.Field{tag.LocalFields[0], tag.LocalFields[1], newF})
		reg2 := makeReg(tag2, book)
		ed := env.newEditor(t, reg2)
		ormtest.AssertNoError(t, ed.AlterField(ctx, tag2, oldF, newF, false))
		if len(ed.Logs) != 1 {
			t.Fatalf("expected 1 SQL statement, got %d: %+v", len(ed.Logs), ed.Logs)
		}
		ormtest.AssertNoError(t, ed.Close(ctx))
		_, err := createDynamic(ctx, env.db, tag2, orm.KV{"title": "foo", "slug": "foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, tag2, orm.KV{"title": "bar", "slug": "foo"})
		ormtest.AssertIntegrityError(t, err)
	})

	// 113
	run("test_remove_ignored_unique_constraint_not_create_fk_index", func(t *testing.T) {
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		c := orm.UniqueConstraint("book_author_condition_uniq", []string{"author"}, orm.WithCondition(orm.Q(orm.KV{"title__in": []string{"tHGttG", "tRatEotU"}})))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, book, c))
		})
		oldCons := env.getConstraintsForColumn(t, book.DBTable, "author_id")
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, book, c))
		})
		newCons := env.getConstraintsForColumn(t, book.DBTable, "author_id")
		want := len(oldCons)
		if env.db.Features().SupportsPartialIndexes() {
			want--
		}
		if len(newCons) != want {
			t.Fatalf("constraints len = %d, want %d (old=%v, new=%v)", len(newCons), want, oldCons, newCons)
		}
	})

	// 114
	run("test_remove_field_unique_does_not_remove_meta_constraints", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().AllowsMultipleConstraintsOnSameFields(), "allows_multiple_constraints_on_same_fields")
		m := makeModel("AuthorWithUniqueName", "schema_authorwithuniquename", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("name", orm.WithMaxLength(255), orm.WithUnique()),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		c := orm.UniqueConstraint("author_name_uniq", []string{"name"})
		m.Constraints = []orm.ConstraintDef{c}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, m, c))
		})
		if _, ok := env.getConstraints(t, m.DBTable)[c.Name]; !ok {
			t.Fatal("expected custom unique constraint")
		}
		oldF, _ := m.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255))
		m2 := makeModel("AuthorWithUniqueName", m.DBTable, []orm.Field{m.LocalFields[0], newF}, func(mm *orm.ModelMeta) {
			mm.Constraints = m.Constraints
		})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
		})
		cons := env.getConstraints(t, m.DBTable)
		if _, ok := cons[c.Name]; !ok {
			t.Fatal("custom unique constraint should remain")
		}
		for name, ci := range cons {
			if ci.Unique && len(ci.Columns) == 1 && ci.Columns[0] == "name" && name != c.Name {
				t.Fatalf("unexpected field unique remaining: %s", name)
			}
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m, newF, oldF, true))
		})
		cons = env.getConstraints(t, m.DBTable)
		if _, ok := cons[c.Name]; !ok {
			t.Fatal("custom unique constraint should still remain")
		}
		m.Constraints = nil
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, m, c))
		})
	})

	// 115
	run("test_unique_together", func(t *testing.T) {
		ut := defaultUniqueTestMeta()
		reg := makeReg(ut)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, ut))
		})
		_, err := createDynamic(ctx, env.db, ut, orm.KV{"year": 2012, "slug": "foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, ut, orm.KV{"year": 2011, "slug": "foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, ut, orm.KV{"year": 2012, "slug": "foo"})
		ormtest.AssertIntegrityError(t, err)
		_, _, err = orm.Objects[*orm.DynamicModel](env.db, ut).Delete(ctx)
		ormtest.AssertNoError(t, err)

		utNo := makeModel("UniqueTest", ut.DBTable, ut.LocalFields)
		reg2 := makeReg(utNo)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterUniqueTogether(ctx, utNo, ut.UniqueTogether, nil))
		})
		_, err = createDynamic(ctx, env.db, utNo, orm.KV{"year": 2012, "slug": "foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, utNo, orm.KV{"year": 2012, "slug": "foo"})
		ormtest.AssertNoError(t, err)
		_, _, err = orm.Objects[*orm.DynamicModel](env.db, utNo).Delete(ctx)
		ormtest.AssertNoError(t, err)

		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterUniqueTogether(ctx, ut, nil, ut.UniqueTogether))
		})
		_, err = createDynamic(ctx, env.db, ut, orm.KV{"year": 2012, "slug": "foo"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, ut, orm.KV{"year": 2012, "slug": "foo"})
		ormtest.AssertIntegrityError(t, err)
	})

	// 116
	run("test_unique_together_with_fk", func(t *testing.T) {
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		bookUT := makeModel("Book", book.DBTable, book.LocalFields, func(m *orm.ModelMeta) {
			m.UniqueTogether = [][]string{{"author", "title"}}
		})
		reg2 := makeReg(author, bookUT)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterUniqueTogether(ctx, bookUT, nil, [][]string{{"author", "title"}}))
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterUniqueTogether(ctx, book, [][]string{{"author", "title"}}, nil))
		})
	})

	// 117
	run("test_unique_together_with_fk_with_existing_index", func(t *testing.T) {
		author := defaultAuthorMeta()
		bwa := defaultBookWithoutAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, bwa)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bwa))
			newF := orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author), orm.WithRelFieldOption(orm.WithNull()))
			ormtest.AssertNoError(t, ed.AddField(ctx, bwa, newF))
		})
		bookUT := makeModel("Book", book.DBTable, book.LocalFields, func(m *orm.ModelMeta) {
			m.UniqueTogether = [][]string{{"author", "title"}}
		})
		reg2 := makeReg(author, bookUT)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterUniqueTogether(ctx, bookUT, nil, [][]string{{"author", "title"}}))
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterUniqueTogether(ctx, book, [][]string{{"author", "title"}}, nil))
		})
	})

	composedIndexTest := func(t *testing.T, idx orm.IndexDef) {
		t.Helper()
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		book.Indexes = []orm.IndexDef{idx}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, book, idx))
		})
		if _, ok := env.getConstraints(t, book.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %q in constraints", idx.Name)
		}
		book.Indexes = nil
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, book, idx))
		})
		if _, ok := env.getConstraints(t, book.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %q removed", idx.Name)
		}
	}

	// 118
	run("test_composed_index_with_fk", func(t *testing.T) {
		composedIndexTest(t, orm.Index([]string{"author", "title"}, orm.WithIndexName("book_author_title_idx")))
	})
	// 119
	run("test_composed_desc_index_with_fk", func(t *testing.T) {
		composedIndexTest(t, orm.Index([]string{"-author", "title"}, orm.WithIndexName("book_author_title_idx")))
	})
	// 120
	run("test_composed_func_index_with_fk", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		composedIndexTest(t, orm.IndexExpr("book_author_title_idx", []orm.Expression{orm.F("author"), orm.F("title")}))
	})
	// 121
	run("test_composed_desc_func_index_with_fk", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		composedIndexTest(t, orm.IndexExpr("book_author_title_idx", []orm.Expression{orm.F("author").Desc(), orm.F("title")}))
	})
	// 122
	run("test_composed_func_transform_index_with_fk", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		composedIndexTest(t, orm.IndexExpr("book_title_lower_idx", []orm.Expression{orm.Lower(orm.F("title"))}))
	})

	composedConstraintTest := func(t *testing.T, con orm.ConstraintDef) {
		t.Helper()
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		book.Constraints = []orm.ConstraintDef{con}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, book, con))
		})
		if _, ok := env.getConstraints(t, book.DBTable)[con.Name]; !ok {
			t.Fatalf("expected constraint %q", con.Name)
		}
		book.Constraints = nil
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, book, con))
		})
		if _, ok := env.getConstraints(t, book.DBTable)[con.Name]; ok {
			t.Fatalf("expected constraint %q removed", con.Name)
		}
	}

	// 123
	run("test_composed_constraint_with_fk", func(t *testing.T) {
		composedConstraintTest(t, orm.UniqueConstraint("book_author_title_uniq", []string{"author", "title"}))
	})
	// 124
	run("test_composed_check_constraint_with_fk", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsColumnCheckConstraints() && env.db.Features().CanIntrospectCheckConstraints(), "check+introspect")
		composedConstraintTest(t, orm.CheckConstraint("book_author_check", orm.Q(orm.KV{"author__gt": 0})))
	})

	// 125
	run("test_remove_unique_together_does_not_remove_meta_constraints", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().AllowsMultipleConstraintsOnSameFields(), "allows_multiple_constraints_on_same_fields")
		m := makeModel("AuthorWithUniqueNameAndBirthday", "schema_authorwithuniquenameandbirthday", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("name", orm.WithMaxLength(255)),
			orm.NewDateField("birthday"),
		}, func(mm *orm.ModelMeta) {
			mm.UniqueTogether = [][]string{{"name", "birthday"}}
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		c := orm.UniqueConstraint("author_name_birthday_uniq", []string{"name", "birthday"})
		m.Constraints = []orm.ConstraintDef{c}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, m, c))
		})
		if _, ok := env.getConstraints(t, m.DBTable)[c.Name]; !ok {
			t.Fatal("expected custom unique constraint")
		}
		mNoUT := makeModel("AuthorWithUniqueNameAndBirthday", m.DBTable, m.LocalFields, func(mm *orm.ModelMeta) {
			mm.Constraints = m.Constraints
		})
		regNoUT := makeReg(mNoUT)
		env.withEditor(t, regNoUT, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterUniqueTogether(ctx, mNoUT, m.UniqueTogether, nil))
		})
		if _, ok := env.getConstraints(t, m.DBTable)[c.Name]; !ok {
			t.Fatal("expected custom unique constraint preserved")
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterUniqueTogether(ctx, m, nil, m.UniqueTogether))
		})
		if _, ok := env.getConstraints(t, m.DBTable)[c.Name]; !ok {
			t.Fatal("expected custom unique constraint still preserved")
		}
		m.Constraints = nil
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, m, c))
		})
	})

	// 126
	run("test_unique_constraint", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.UniqueConstraint("name_uq", []string{"name"})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[c.Name]; !ok {
			t.Fatal("expected name_uq")
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[c.Name]; ok {
			t.Fatal("expected name_uq removed")
		}
	})

	// 127
	run("test_func_unique_constraint", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.UniqueConstraintExpr("func_upper_uq", []orm.Expression{orm.Upper(orm.F("name")).Desc()})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c))
		})
		cons := env.getConstraints(t, author.DBTable)
		if ci, ok := cons[c.Name]; !ok || !ci.Unique {
			t.Fatalf("expected unique constraint %s, got %+v", c.Name, ci)
		}
		env.assertIndexOrder(t, author.DBTable, c.Name, []string{"DESC"})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[c.Name]; ok {
			t.Fatal("expected constraint removed")
		}
	})

	// 128
	run("test_composite_func_unique_constraint", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		bws := defaultBookWithSlugMeta()
		reg := makeReg(author, bws)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bws))
		})
		c := orm.UniqueConstraintExpr("func_upper_lower_unq", []orm.Expression{orm.Upper(orm.F("title")), orm.Lower(orm.F("slug"))})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, bws, c))
		})
		cons := env.getConstraints(t, bws.DBTable)
		if ci, ok := cons[c.Name]; !ok || !ci.Unique {
			t.Fatalf("expected unique %s, got %+v", c.Name, ci)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, bws, c))
		})
		if _, ok := env.getConstraints(t, bws.DBTable)[c.Name]; ok {
			t.Fatal("expected constraint removed")
		}
	})

	// 129
	run("test_unique_constraint_field_and_expression", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.UniqueConstraintExpr("func_f_lower_field_unq", []orm.Expression{orm.F("height").Desc(), orm.F("uuid"), orm.Lower(orm.F("name")).Asc()})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c))
		})
		cons := env.getConstraints(t, author.DBTable)
		if ci, ok := cons[c.Name]; !ok || !ci.Unique {
			t.Fatalf("expected unique %s, got %+v", c.Name, ci)
		}
		env.assertIndexOrder(t, author.DBTable, c.Name, []string{"DESC", "ASC", "ASC"})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[c.Name]; ok {
			t.Fatal("expected constraint removed")
		}
	})

	// 130
	run("test_func_unique_constraint_partial", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes() && env.db.Features().SupportsPartialIndexes(), "expr+partial")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.UniqueConstraintExpr("func_upper_cond_weight_uq", []orm.Expression{orm.Upper(orm.F("name"))}, orm.WithCondition(orm.Q(orm.KV{"weight__isnull": false})))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c))
		})
		if ci, ok := env.getConstraints(t, author.DBTable)[c.Name]; !ok || !ci.Unique {
			t.Fatalf("expected unique %s", c.Name)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[c.Name]; ok {
			t.Fatal("expected constraint removed")
		}
	})

	// 131
	run("test_func_unique_constraint_covering", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes() && env.db.Features().SupportsCoveringIndexes(), "expr+covering")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.UniqueConstraintExpr("func_upper_covering_uq", []orm.Expression{orm.Upper(orm.F("name"))}, orm.WithInclude("weight", "height"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c))
		})
		ci, ok := env.getConstraints(t, author.DBTable)[c.Name]
		if !ok || !ci.Unique {
			t.Fatalf("expected unique %s", c.Name)
		}
		if !containsStr(ci.Columns, "weight") || !containsStr(ci.Columns, "height") {
			t.Fatalf("expected weight, height in covering columns %v", ci.Columns)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[c.Name]; ok {
			t.Fatal("expected constraint removed")
		}
	})

	// 132
	run("test_func_unique_constraint_lookups", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.UniqueConstraintExpr("func_lower_abs_lookup_uq", []orm.Expression{orm.Lower(orm.F("name")), orm.Abs(orm.F("weight"))})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c))
		})
		if ci, ok := env.getConstraints(t, author.DBTable)[c.Name]; !ok || !ci.Unique {
			t.Fatalf("expected unique %s", c.Name)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[c.Name]; ok {
			t.Fatal("expected constraint removed")
		}
	})

	// 133
	run("test_func_unique_constraint_collate", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		collation := env.db.Features().TestCollations()["non_default"]
		if collation == "" {
			t.Skip("backend has no non_default test collation")
		}
		author := defaultAuthorMeta()
		bws := defaultBookWithSlugMeta()
		reg := makeReg(author, bws)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bws))
		})
		c := orm.UniqueConstraintExpr("func_collate_uq", []orm.Expression{orm.Collate(orm.F("title"), collation).Desc(), orm.Collate(orm.F("slug"), collation)})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, bws, c))
		})
		if ci, ok := env.getConstraints(t, bws.DBTable)[c.Name]; !ok || !ci.Unique {
			t.Fatalf("expected unique %s", c.Name)
		}
		env.assertIndexOrder(t, bws.DBTable, c.Name, []string{"DESC", "ASC"})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, bws, c))
		})
		if _, ok := env.getConstraints(t, bws.DBTable)[c.Name]; ok {
			t.Fatal("expected constraint removed")
		}
	})

	// 134
	run("test_func_unique_constraint_unsupported", func(t *testing.T) {
		env.skipIfFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
	})

	// 135
	run("test_func_unique_constraint_nonexistent_field", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		c := orm.UniqueConstraintExpr("func_nonexistent_uq", []orm.Expression{orm.Lower(orm.F("nonexistent"))})
		ed := env.newEditor(t, reg)
		err := ed.AddConstraint(ctx, author, c)
		_ = ed.Close(ctx)
		if err == nil {
			t.Fatal("expected error for nonexistent field in constraint")
		}
	})

	// 136
	run("test_func_unique_constraint_nondeterministic", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.UniqueConstraintExpr("func_random_uq", []orm.Expression{orm.Random()})
		ed := env.newEditor(t, reg)
		err := ed.AddConstraint(ctx, author, c)
		_ = ed.Close(ctx)
		if err == nil {
			t.Fatal("expected DatabaseError for nondeterministic Random() in unique index")
		}
	})

	// 137
	run("test_unique_constraint_index_nulls_distinct", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsNullsDistinctUniqueConstraints(), "supports_nulls_distinct_unique_constraints")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c1 := orm.UniqueConstraintExpr("distinct_height", []orm.Expression{orm.F("height")}, orm.WithNullsDistinct(true))
		c2 := orm.UniqueConstraintExpr("not_distinct_weight", []orm.Expression{orm.F("weight")}, orm.WithNullsDistinct(false))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c1))
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c2))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": ""})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "", "weight": 1})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "", "height": 1})
		ormtest.AssertIntegrityError(t, err)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c1))
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c2))
		})
	})

	// 138
	run("test_unique_constraint_nulls_distinct", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsNullsDistinctUniqueConstraints(), "supports_nulls_distinct_unique_constraints")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.UniqueConstraint("constraint", []string{"height", "weight"}, orm.WithNullsDistinct(false))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": ""})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "", "height": 1})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "", "weight": 1})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": ""})
		ormtest.AssertIntegrityError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "", "height": 1})
		ormtest.AssertIntegrityError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "", "weight": 1})
		ormtest.AssertIntegrityError(t, err)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[c.Name]; ok {
			t.Fatal("expected constraint removed")
		}
	})

	// 139
	run("test_unique_constraint_nulls_distinct_condition", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsNullsDistinctUniqueConstraints() && env.db.Features().SupportsPartialIndexes(), "nulls_distinct+partial")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.UniqueConstraint("un_height_weight_start_A", []string{"height", "weight"}, orm.WithCondition(orm.Q(orm.KV{"name__startswith": "A"})), orm.WithNullsDistinct(false))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Adam"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Avocado", "height": 1})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Adrian", "weight": 1})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Alex"})
		ormtest.AssertIntegrityError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Bob"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Alex", "height": 1})
		ormtest.AssertIntegrityError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Bill"})
		ormtest.AssertNoError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Alex", "weight": 1})
		ormtest.AssertIntegrityError(t, err)
		_, err = createDynamic(ctx, env.db, author, orm.KV{"name": "Celine", "weight": 1})
		ormtest.AssertNoError(t, err)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c))
		})
	})

	// 140
	run("test_unique_constraint_nulls_distinct_unsupported", func(t *testing.T) {
		env.skipIfFeature(t, env.db.Features().SupportsNullsDistinctUniqueConstraints(), "supports_nulls_distinct_unique_constraints")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		c := orm.UniqueConstraintExpr("func_name_uq", []orm.Expression{orm.F("name")}, orm.WithNullsDistinct(true))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNumQueries(t, env.db, 0, func() {
				ormtest.AssertNoError(t, ed.AddConstraint(ctx, author, c))
				ormtest.AssertNoError(t, ed.RemoveConstraint(ctx, author, c))
			})
		})
	})

	// 141
	run("test_index_together", func(t *testing.T) {
		tag := defaultTagMeta()
		reg := makeReg(tag)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, tag))
		})
		hasIdx := func() bool {
			for _, ci := range env.getConstraints(t, tag.DBTable) {
				if ci.Index && len(ci.Columns) == 2 && ci.Columns[0] == "slug" && ci.Columns[1] == "title" {
					return true
				}
			}
			return false
		}
		if hasIdx() {
			t.Fatal("unexpected initial index_together")
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterIndexTogether(ctx, tag, nil, [][]string{{"slug", "title"}}))
		})
		if !hasIdx() {
			t.Fatal("expected index_together created")
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterIndexTogether(ctx, tag, [][]string{{"slug", "title"}}, nil))
		})
		if hasIdx() {
			t.Fatal("expected index_together removed")
		}
	})

	// 142
	run("test_db_table", func(t *testing.T) {
		author := makeModel("Author", "schema_author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("name", orm.WithMaxLength(255)),
		})
		book := makeModel("Book", "schema_book", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author)),
		})
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterDBTable(ctx, author, "schema_author", "schema_otherauthor"))
		})
		author.DBTable = "schema_otherauthor"
		if cols := env.columnClasses(t, "schema_otherauthor"); cols["name"].FieldType != "CharField" {
			t.Fatalf("unexpected column info: %+v", cols["name"])
		}
		env.assertForeignKeyExists(t, book.DBTable, "author_id", "schema_otherauthor")
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterDBTable(ctx, author, "schema_otherauthor", "schema_author"))
		})
		author.DBTable = "schema_author"
		if cols := env.columnClasses(t, "schema_author"); cols["name"].FieldType != "CharField" {
			t.Fatalf("unexpected column info after rename back: %+v", cols["name"])
		}
	})

	// 143
	run("test_add_remove_index", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idx := orm.Index([]string{"name"}, orm.WithIndexName("author_title_idx"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, author, idx))
		})
		if !containsStr(env.getIndexes(t, author.DBTable), "name") {
			t.Fatal("expected name index")
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, author, idx))
		})
		if containsStr(env.getIndexes(t, author.DBTable), "name") {
			t.Fatal("expected name index removed")
		}
	})

	// 144
	run("test_remove_db_index_doesnt_remove_custom_indexes", func(t *testing.T) {
		m := makeModel("AuthorWithIndexedName", "schema_authorwithindexedname", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("name", orm.WithMaxLength(255), orm.WithDBIndex()),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		idx := orm.Index([]string{"-name"}, orm.WithIndexName("author_name_idx"))
		var dbIdxName string
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			dbIdxName = ed.CreateIndexName(m.DBTable, []string{"name"}, "")
			m.Indexes = []orm.IndexDef{idx}
			ormtest.AssertNoError(t, ed.AddIndex(ctx, m, idx))
		})
		oldF, _ := m.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255))
		m2 := makeModel("AuthorWithIndexedName", m.DBTable, []orm.Field{m.LocalFields[0], newF}, func(mm *orm.ModelMeta) {
			mm.Indexes = m.Indexes
		})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
		})
		cons := env.getConstraints(t, m.DBTable)
		if _, ok := cons[dbIdxName]; ok {
			t.Fatalf("expected db_index %s removed", dbIdxName)
		}
		if _, ok := cons[idx.Name]; !ok {
			t.Fatalf("expected Meta.Indexes %s preserved", idx.Name)
		}
	})

	// 145
	run("test_order_index", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idx := orm.Index([]string{"name", "-weight"}, orm.WithIndexName("author_name_idx"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, author, idx))
		})
		env.assertIndexOrder(t, author.DBTable, idx.Name, []string{"ASC", "DESC"})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, author, idx))
		})
	})

	// 146
	run("test_indexes", func(t *testing.T) {
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		bws := defaultBookWithSlugMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		if !containsStr(env.getIndexes(t, book.DBTable), "title") {
			t.Fatal("expected title index")
		}
		oldF, _ := book.GetField("title")
		newF := orm.NewCharField("title", orm.WithMaxLength(100))
		bookNoIdx := makeModel("Book", book.DBTable, []orm.Field{book.LocalFields[0], book.LocalFields[1], newF, book.LocalFields[3]})
		regNoIdx := makeReg(author, bookNoIdx)
		env.withEditor(t, regNoIdx, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, bookNoIdx, oldF, newF, true))
		})
		if containsStr(env.getIndexes(t, book.DBTable), "title") {
			t.Fatal("expected title index removed")
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, book, newF, oldF, true))
		})
		if !containsStr(env.getIndexes(t, book.DBTable), "title") {
			t.Fatal("expected title index re-added")
		}
		slugF, _ := bws.GetField("slug")
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, book, slugF))
		})
		if !containsStr(env.getUniques(t, book.DBTable), "slug") {
			t.Fatal("expected slug unique")
		}
		slugNonUniq := orm.NewCharField("slug", orm.WithMaxLength(20))
		bookSlugNonUniq := makeModel("BookWithSlug", bws.DBTable, []orm.Field{bws.LocalFields[0], bws.LocalFields[1], bws.LocalFields[2], bws.LocalFields[3], slugNonUniq})
		regSlug := makeReg(author, bookSlugNonUniq)
		env.withEditor(t, regSlug, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, bookSlugNonUniq, slugF, slugNonUniq, true))
		})
		if containsStr(env.getUniques(t, book.DBTable), "slug") {
			t.Fatal("expected slug unique removed")
		}
	})

	// 147
	run("test_text_field_with_db_index", func(t *testing.T) {
		m := defaultAuthorTextFieldWithIndexMeta()
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		has := containsStr(env.getIndexes(t, m.DBTable), "text_field")
		if env.db.Features().SupportsIndexOnTextField() != has {
			t.Fatalf("text_field index = %v, want %v", has, env.db.Features().SupportsIndexOnTextField())
		}
	})

	// 148
	run("test_func_index_multiple_wrapper_references", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		idx := orm.IndexExpr("name", []orm.Expression{orm.NewOrderBy(orm.F("name").Desc(), true)})
		ed := env.newEditor(t, reg)
		err := ed.AddIndex(ctx, author, idx)
		_ = ed.Close(ctx)
		if err == nil || !strings.Contains(err.Error(), "Multiple references to") {
			t.Fatalf("expected Multiple references error, got %v", err)
		}
	})

	// 149
	run("test_func_index_invalid_topmost_expressions", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		idx := orm.IndexExpr("name", []orm.Expression{orm.Upper(orm.F("name").Desc())})
		ed := env.newEditor(t, reg)
		err := ed.AddIndex(ctx, author, idx)
		_ = ed.Close(ctx)
		if err == nil || !strings.Contains(err.Error(), "must be topmost expressions") {
			t.Fatalf("expected topmost expressions error, got %v", err)
		}
	})

	// 150
	run("test_func_index", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idx := orm.IndexExpr("func_lower_idx", []orm.Expression{orm.Lower(orm.F("name")).Desc()})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, author, idx))
		})
		env.assertIndexOrder(t, author.DBTable, idx.Name, []string{"DESC"})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; ok {
			t.Fatal("expected func_lower_idx removed")
		}
	})
}

func stringValue(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return ""
	}
}
