package schema

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestSchemaTestsPart3(t *testing.T) {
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

	// 151
	run("test_func_index_f", func(t *testing.T) {
		tag := defaultTagMeta()
		reg := makeReg(tag)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, tag))
		})
		idx := orm.IndexExpr("func_f_idx", []orm.Expression{orm.F("slug"), orm.F("title").Desc()})
		var sqlOut string
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, tag, idx))
		})
		edCollect := env.newEditor(t, reg, migrations.WithCollectSQL(true))
		ormtest.AssertNoError(t, edCollect.AddIndex(ctx, tag, idx))
		ormtest.AssertNoError(t, edCollect.Close(ctx))
		sqlOut = strings.Join(edCollect.CollectedSQL, "\n")

		if _, ok := env.getConstraints(t, tag.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %s", idx.Name)
		}
		env.assertIndexOrder(t, tag.DBTable, idx.Name, []string{"ASC", "DESC"})
		if !strings.Contains(sqlOut, env.db.Operations().QuoteName("slug")) || !strings.Contains(sqlOut, env.db.Operations().QuoteName("title")) {
			t.Fatalf("expected slug and title in SQL: %s", sqlOut)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, tag, idx))
		})
		if _, ok := env.getConstraints(t, tag.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 152
	run("test_func_index_lookups", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idx := orm.IndexExpr("func_lower_abs_lookup_idx", []orm.Expression{orm.Lower(orm.F("name")), orm.Abs(orm.F("weight"))})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %s", idx.Name)
		}
		edCollect := env.newEditor(t, reg, migrations.WithCollectSQL(true))
		ormtest.AssertNoError(t, edCollect.AddIndex(ctx, author, idx))
		ormtest.AssertNoError(t, edCollect.Close(ctx))
		sqlOut := strings.Join(edCollect.CollectedSQL, "\n")
		if !strings.Contains(sqlOut, env.db.Operations().QuoteName("name")) || !strings.Contains(sqlOut, env.db.Operations().QuoteName("weight")) {
			t.Fatalf("expected name and weight in SQL: %s", sqlOut)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 153
	run("test_composite_func_index", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idx := orm.IndexExpr("func_lower_upper_idx", []orm.Expression{orm.Lower(orm.F("name")), orm.Upper(orm.F("name"))})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %s", idx.Name)
		}
		edCollect := env.newEditor(t, reg, migrations.WithCollectSQL(true))
		ormtest.AssertNoError(t, edCollect.AddIndex(ctx, author, idx))
		ormtest.AssertNoError(t, edCollect.Close(ctx))
		sqlOut := strings.Join(edCollect.CollectedSQL, "\n")
		qName := env.db.Operations().QuoteName("name")
		lowerIdx := strings.Index(sqlOut, fmt.Sprintf("LOWER(%s)", qName))
		upperIdx := strings.Index(sqlOut, fmt.Sprintf("UPPER(%s)", qName))
		if lowerIdx < 0 || upperIdx < 0 || lowerIdx >= upperIdx {
			t.Fatalf("expected LOWER before UPPER in %s", sqlOut)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 154
	run("test_composite_func_index_field_and_expression", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		idx := orm.IndexExpr("func_f_lower_field_idx", []orm.Expression{
			orm.F("author").Desc(),
			orm.Lower(orm.F("title")).Asc(),
			orm.F("pub_date"),
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, book, idx))
		})
		cons := env.getConstraints(t, book.DBTable)
		env.assertIndexOrder(t, book.DBTable, idx.Name, []string{"DESC", "ASC", "ASC"})
		ci, ok := cons[idx.Name]
		if !ok || len(ci.Columns) != 3 || ci.Columns[2] != "pub_date" {
			t.Fatalf("unexpected index columns for %s: %+v", idx.Name, ci)
		}
		edCollect := env.newEditor(t, reg, migrations.WithCollectSQL(true))
		ormtest.AssertNoError(t, edCollect.AddIndex(ctx, book, idx))
		ormtest.AssertNoError(t, edCollect.Close(ctx))
		sqlOut := strings.Join(edCollect.CollectedSQL, "\n")
		if !strings.Contains(sqlOut, fmt.Sprintf("LOWER(%s)", env.db.Operations().QuoteName("title"))) {
			t.Fatalf("expected LOWER(title) in SQL: %s", sqlOut)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, book, idx))
		})
		if _, ok := env.getConstraints(t, book.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 155
	run("test_func_index_f_decimalfield", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		node := makeModel("Node", "schema_node", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewDecimalField("value", 5, 2),
		})
		reg := makeReg(node)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, node))
		})
		idx := orm.IndexExpr("func_f_decimalfield_idx", []orm.Expression{orm.F("value")})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, node, idx))
		})
		if _, ok := env.getConstraints(t, node.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %s", idx.Name)
		}
		edCollect := env.newEditor(t, reg, migrations.WithCollectSQL(true))
		ormtest.AssertNoError(t, edCollect.AddIndex(ctx, node, idx))
		ormtest.AssertNoError(t, edCollect.Close(ctx))
		sqlOut := strings.Join(edCollect.CollectedSQL, "\n")
		if strings.Contains(strings.ToUpper(sqlOut), "CAST") {
			t.Fatalf("did not expect CAST in SQL: %s", sqlOut)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, node, idx))
		})
		if _, ok := env.getConstraints(t, node.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 156
	run("test_func_index_cast", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idx := orm.IndexExpr("func_cast_idx", []orm.Expression{orm.Cast(orm.F("weight"), orm.NewFloatField(""))})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %s", idx.Name)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 157
	run("test_func_index_collate", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		collation := env.db.Features().TestCollations()["non_default"]
		if collation == "" {
			t.Skip("This backend does not support non_default collations.")
		}
		author := defaultAuthorMeta()
		bws := defaultBookWithSlugMeta()
		reg := makeReg(author, bws)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bws))
		})
		idx := orm.IndexExpr("func_collate_idx", []orm.Expression{
			orm.Collate(orm.F("title"), collation).Desc(),
			orm.Collate(orm.F("slug"), collation),
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, bws, idx))
		})
		if _, ok := env.getConstraints(t, bws.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %s", idx.Name)
		}
		env.assertIndexOrder(t, bws.DBTable, idx.Name, []string{"DESC", "ASC"})
		edCollect := env.newEditor(t, reg, migrations.WithCollectSQL(true))
		ormtest.AssertNoError(t, edCollect.AddIndex(ctx, bws, idx))
		ormtest.AssertNoError(t, edCollect.Close(ctx))
		sqlOut := strings.Join(edCollect.CollectedSQL, "\n")
		if !strings.Contains(sqlOut, "COLLATE "+env.db.Operations().QuoteName(collation)) {
			t.Fatalf("expected COLLATE %q in SQL: %s", collation, sqlOut)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, bws, idx))
		})
		if _, ok := env.getConstraints(t, bws.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 158
	run("test_func_index_collate_f_ordered", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		env.skipIfFeature(t, env.db.Features().CollateAsIndexExpression(), "collate_as_index_expression")
		collation := env.db.Features().TestCollations()["non_default"]
		if collation == "" {
			t.Skip("This backend does not support non_default collations.")
		}
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idx := orm.IndexExpr("func_collate_f_desc_idx", []orm.Expression{
			orm.Collate(orm.F("name").Desc(), collation),
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %s", idx.Name)
		}
		env.assertIndexOrder(t, author.DBTable, idx.Name, []string{"DESC"})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 159
	run("test_func_index_calc", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idx := orm.IndexExpr("func_calc_idx", []orm.Expression{
			orm.F("height").Div(orm.F("weight").Add(5)),
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %s", idx.Name)
		}
		edCollect := env.newEditor(t, reg, migrations.WithCollectSQL(true))
		ormtest.AssertNoError(t, edCollect.AddIndex(ctx, author, idx))
		ormtest.AssertNoError(t, edCollect.Close(ctx))
		sqlOut := strings.Join(edCollect.CollectedSQL, "\n")
		p1 := strings.Index(sqlOut, env.db.Operations().QuoteName("height"))
		p2 := strings.Index(sqlOut, "/")
		p3 := strings.Index(sqlOut, env.db.Operations().QuoteName("weight"))
		p4 := strings.Index(sqlOut, "+")
		p5 := strings.Index(sqlOut, "5")
		if !(p1 >= 0 && p1 < p2 && p2 < p3 && p3 < p4 && p4 < p5) {
			t.Fatalf("unexpected calc SQL order: %s", sqlOut)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, author, idx))
		})
		if _, ok := env.getConstraints(t, author.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 160
	run("test_func_index_json_key_transform", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes() && env.db.Features().SupportsJSONField(), "expr+json")
		jm := makeModel("JSONModel", "schema_jsonmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewJSONField("field"),
		})
		reg := makeReg(jm)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, jm))
		})
		idx := orm.Index([]string{"field__some_key"}, orm.WithIndexName("func_json_key_idx"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, jm, idx))
		})
		if _, ok := env.getConstraints(t, jm.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %s", idx.Name)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, jm, idx))
		})
		if _, ok := env.getConstraints(t, jm.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 161
	run("test_func_index_json_key_transform_cast", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes() && env.db.Features().SupportsJSONField(), "expr+json")
		jm := makeModel("JSONModel", "schema_jsonmodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewJSONField("field"),
		})
		reg := makeReg(jm)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, jm))
		})
		idx := orm.IndexExpr("func_json_key_cast_idx", []orm.Expression{
			orm.Cast(orm.KeyTextTransform("some_key", "field"), orm.NewIntegerField("")),
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddIndex(ctx, jm, idx))
		})
		if _, ok := env.getConstraints(t, jm.DBTable)[idx.Name]; !ok {
			t.Fatalf("expected index %s", idx.Name)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveIndex(ctx, jm, idx))
		})
		if _, ok := env.getConstraints(t, jm.DBTable)[idx.Name]; ok {
			t.Fatalf("expected index %s removed", idx.Name)
		}
	})

	// 162
	run("test_func_index_unsupported", func(t *testing.T) {
		env.skipIfFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idx := orm.IndexExpr("random_idx", []orm.Expression{orm.F("name")})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNumQueries(t, env.db, 0, func() {
				ormtest.AssertNoError(t, ed.AddIndex(ctx, author, idx))
				ormtest.AssertNoError(t, ed.RemoveIndex(ctx, author, idx))
			})
		})
	})

	// 163
	run("test_func_index_nonexistent_field", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		idx := orm.IndexExpr("func_nonexistent_idx", []orm.Expression{orm.Lower(orm.F("nonexistent"))})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			err := ed.AddIndex(ctx, author, idx)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), "nonexistent") {
				t.Fatalf("expected FieldError mentioning nonexistent, got %v", err)
			}
		})
	})

	// 164
	run("test_func_index_nondeterministic", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsExpressionIndexes(), "supports_expression_indexes")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		idx := orm.IndexExpr("func_random_idx", []orm.Expression{orm.Random()})
		ed := env.newEditor(t, reg)
		defer ed.Close(ctx)
		if err := ed.AddIndex(ctx, author, idx); err == nil {
			t.Fatal("expected DatabaseError on nondeterministic expression index")
		}
	})

	// 165
	run("test_primary_key", func(t *testing.T) {
		tag := defaultTagMeta()
		reg := makeReg(tag)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, tag))
		})
		if got := env.getPrimaryKey(t, tag.DBTable); got != "id" {
			t.Fatalf("pk = %q, want id", got)
		}
		idF, _ := tag.GetField("id")
		oldF, _ := tag.GetField("slug")
		newF := orm.NewSlugField("slug", orm.WithPrimaryKey(), orm.WithMaxLength(50))
		tag2 := makeModel("Tag", tag.DBTable, []orm.Field{tag.LocalFields[1], newF})
		reg2 := makeReg(tag2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.RemoveField(ctx, tag2, idF))
			ormtest.AssertNoError(t, ed.AlterField(ctx, tag2, oldF, newF, false))
		})
		if containsStr(env.getIndexes(t, tag.DBTable), "id") {
			t.Fatal("did not expect id index")
		}
		if got := env.getPrimaryKey(t, tag.DBTable); got != "slug" {
			t.Fatalf("pk = %q, want slug", got)
		}
	})

	// 166
	run("test_alter_primary_key_the_same_name", func(t *testing.T) {
		thing := defaultThingMeta()
		reg := makeReg(thing)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, thing))
		})
		oldF, _ := thing.GetField("when")
		newF := orm.NewCharField("when", orm.WithMaxLength(2), orm.WithPrimaryKey())
		thing2 := makeModel("Thing", thing.DBTable, []orm.Field{newF})
		reg2 := makeReg(thing2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, thing2, oldF, newF, true))
		})
		if got := env.getPrimaryKey(t, thing.DBTable); got != "when" {
			t.Fatalf("pk = %q, want when", got)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, thing, newF, oldF, true))
		})
		if got := env.getPrimaryKey(t, thing.DBTable); got != "when" {
			t.Fatalf("pk = %q, want when", got)
		}
	})

	// 167
	run("test_context_manager_exit", func(t *testing.T) {
		someErr := errors.New("some error")
		func() {
			ed := env.newEditor(t, makeReg())
			defer func() {
				ormtest.AssertNoError(t, ed.Close(ctx))
			}()
			_ = someErr
		}()
		if conn.InAtomicBlock(ctx, env.db) {
			t.Fatal("expected not in atomic block after editor exit")
		}
	})

	// 168
	run("test_unsupported_transactional_ddl_disallowed", func(t *testing.T) {
		env.skipIfFeature(t, env.db.Features().CanRollbackDDL(), "can_rollback_ddl")
		err := conn.Atomic(ctx, env.db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			var execErr error
			env.withEditor(t, makeReg(), func(ed *migrations.DjangoSchemaEditor) {
				execErr = ed.Execute(txCtx, "CREATE TABLE foo ()")
			})
			return execErr
		})
		if err == nil {
			t.Fatal("expected TransactionManagementError")
		}
	})

	// 169
	run("test_foreign_key_index_long_names_regression", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys() && env.db.Features().IndexesForeignKeys(), "fk+index")
		author := defaultAuthorWithEvenLongerNameMeta()
		book := defaultBookWithLongNameMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		if !containsStr(env.getIndexes(t, book.DBTable), "author_foreign_key_with_really_long_field_name_id") {
			t.Fatalf("expected index on long FK column in %s", book.DBTable)
		}
	})

	// 170
	run("test_add_foreign_key_long_names", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys(), "supports_foreign_keys")
		author := defaultAuthorWithEvenLongerNameMeta()
		book := defaultBookWithLongNameMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		newF := orm.NewForeignKey("author_other_really_long_named_i_mean_so_long_fk", "schema.AuthorWithEvenLongerName", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, book, newF))
		})
	})

	// 171
	run("test_add_foreign_key_quoted_db_table", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys(), "supports_foreign_keys")
		author := makeModel("Author", `"table_author_double_quoted"`, []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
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
		env.assertForeignKeyExists(t, book.DBTable, "author_id", "table_author_double_quoted")
	})

	// 172
	run("test_add_foreign_object", func(t *testing.T) {
		author := defaultAuthorMeta()
		bfo := makeModel("BookForeignObj", "schema_bookforeignobj", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex()),
			orm.NewIntegerField("author_id"),
		})
		reg := makeReg(author, bfo)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bfo))
		})
		fo := orm.NewForeignObject("author", "schema.Author", []string{"author_id"}, []string{"id"}, orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, bfo, fo))
		})
	})

	// 173
	run("test_creation_deletion_reserved_names", func(t *testing.T) {
		thing := defaultThingMeta()
		reg := makeReg(thing)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, thing))
		})
		_, err := orm.Objects[*orm.DynamicModel](env.db, thing).All().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.DeleteModel(ctx, thing))
		})
		if _, err := orm.Objects[*orm.DynamicModel](env.db, thing).All().Fetch(ctx); err == nil {
			t.Fatal("expected DatabaseError after deleting reserved table")
		}
	})

	// 174
	run("test_remove_constraints_capital_letters", func(t *testing.T) {
		author := defaultAuthorMeta()
		field := orm.NewIntegerField("CamelCase", orm.WithColumn("CamelCase"))
		reg := makeReg(author)
		table := author.DBTable
		column := field.Column()
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.AddField(ctx, author, field))

			idxName := "CamelCaseIndex"
			ormtest.AssertNoError(t, ed.Execute(ctx, fmt.Sprintf("CREATE INDEX %s ON %s (%s)", ed.QuoteName(idxName), ed.QuoteName(table), ed.QuoteName(column))))
			if _, ok := env.getConstraints(t, table)[idxName]; !ok {
				t.Fatalf("expected %s in constraints", idxName)
			}
			fIdx := orm.NewIntegerField("CamelCase", orm.WithColumn("CamelCase"), orm.WithDBIndex())
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, fIdx, field, true))
			if _, ok := env.getConstraints(t, table)[idxName]; ok {
				t.Fatalf("expected %s removed", idxName)
			}

			uqName := "CamelCaseUniqConstraint"
			if env.db.Backend().Vendor() == "sqlite" {
				ormtest.AssertNoError(t, ed.Execute(ctx, fmt.Sprintf("CREATE UNIQUE INDEX %s ON %s (%s)", ed.QuoteName(uqName), ed.QuoteName(table), ed.QuoteName(column))))
			} else {
				ormtest.AssertNoError(t, ed.Execute(ctx, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s UNIQUE (%s)", ed.QuoteName(table), ed.QuoteName(uqName), ed.QuoteName(column))))
			}
			if _, ok := env.getConstraints(t, table)[uqName]; !ok {
				t.Fatalf("expected %s in constraints", uqName)
			}
			fUq := orm.NewIntegerField("CamelCase", orm.WithColumn("CamelCase"), orm.WithUnique())
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, fUq, field, true))
			if _, ok := env.getConstraints(t, table)[uqName]; ok {
				t.Fatalf("expected %s removed", uqName)
			}

			if env.db.Features().CanIntrospectForeignKeys() && env.db.Backend().Vendor() != "sqlite" {
				fkName := "CamelCaseFKConstraint"
				ormtest.AssertNoError(t, ed.Execute(ctx, fmt.Sprintf(
					"ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (%s)",
					ed.QuoteName(table), ed.QuoteName(fkName), ed.QuoteName(column), ed.QuoteName(table), ed.QuoteName("id"),
				)))
				if _, ok := env.getConstraints(t, table)[fkName]; !ok {
					t.Fatalf("expected %s in constraints", fkName)
				}
				fFK := orm.NewForeignKey("CamelCase", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author), orm.WithRelFieldOption(orm.WithColumn("CamelCase")))
				ormtest.AssertNoError(t, ed.AlterField(ctx, author, fFK, field, true))
				if _, ok := env.getConstraints(t, table)[fkName]; ok {
					t.Fatalf("expected %s removed", fkName)
				}
			}
		})
	})

	// 175
	run("test_add_field_use_effective_default", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		if _, ok := env.columnClasses(t, author.DBTable)["surname"]; ok {
			t.Fatal("unexpected initial surname column")
		}
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Anonymous1"})
		ormtest.AssertNoError(t, err)
		newF := orm.NewCharField("surname", orm.WithMaxLength(15), orm.WithBlank())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		var surname types.Null[string]
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT surname FROM schema_author").Scan(&surname))
		if !surname.Valid || surname.V != "" {
			t.Fatalf("expected empty string surname, got %+v", surname)
		}
	})

	// 176
	run("test_add_field_default_dropped", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Anonymous1"})
		ormtest.AssertNoError(t, err)
		newF := orm.NewCharField("surname", orm.WithMaxLength(15), orm.WithBlank(), orm.WithDefault("surname default"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		var surname string
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT surname FROM schema_author").Scan(&surname))
		if surname != "surname default" {
			t.Fatalf("got %q, want 'surname default'", surname)
		}
		if env.db.Features().CanIntrospectDefault() {
			col := env.columnClasses(t, author.DBTable)["surname"]
			if col.Default.Valid && col.Default.V != "" {
				t.Fatalf("expected default dropped, got %+v", col.Default)
			}
		}
	})

	// 177
	run("test_add_field_default_nullable", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		newF := orm.NewCharField("surname", orm.WithMaxLength(15), orm.WithBlank(), orm.WithNull(), orm.WithDefault("surname"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Anonymous1"})
		ormtest.AssertNoError(t, err)
		var surname types.Null[string]
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT surname FROM schema_author").Scan(&surname))
		if surname.Valid {
			t.Fatalf("expected NULL surname, got %+v", surname)
		}
		col := env.columnClasses(t, author.DBTable)["surname"]
		if !col.Nullable {
			t.Fatal("expected NullOK = true")
		}
		if env.db.Features().CanIntrospectDefault() && col.Default.Valid && col.Default.V != "NULL" {
			t.Fatalf("expected NULL/none default, got %+v", col.Default)
		}
	})

	// 178
	run("test_add_textfield_default_nullable", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		newF := orm.NewTextField("description", orm.WithBlank(), orm.WithNull(), orm.WithDefault("text"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Anonymous1"})
		ormtest.AssertNoError(t, err)
		var desc types.Null[string]
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT description FROM schema_author").Scan(&desc))
		if desc.Valid {
			t.Fatalf("expected NULL description, got %+v", desc)
		}
		col := env.columnClasses(t, author.DBTable)["description"]
		if !col.Nullable {
			t.Fatal("expected NullOK = true")
		}
		if env.db.Features().CanIntrospectDefault() && col.Default.Valid && col.Default.V != "NULL" {
			t.Fatalf("expected NULL/none default, got %+v", col.Default)
		}
	})

	// 179
	run("test_alter_field_default_dropped", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		obj, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Anonymous1"})
		ormtest.AssertNoError(t, err)
		got, err := orm.Objects[*orm.DynamicModel](env.db, author).Get(ctx, orm.KV{"pk": obj.PK()})
		ormtest.AssertNoError(t, err)
		if hv, _ := got.GetFieldValue("height"); hv != nil {
			t.Fatalf("expected initial nil height, got %#v", hv)
		}
		oldF, _ := author.GetField("height")
		newF := orm.NewIntegerField("height", orm.WithBlank(), orm.WithDefault(int64(42)))
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], author.LocalFields[1], newF, author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
		})
		got2, err := orm.Objects[*orm.DynamicModel](env.db, author2).Get(ctx, orm.KV{"pk": obj.PK()})
		ormtest.AssertNoError(t, err)
		if hv, _ := got2.GetFieldValue("height"); fmt.Sprintf("%v", hv) != "42" {
			t.Fatalf("expected height = 42, got %#v", hv)
		}
		if env.db.Features().CanIntrospectDefault() {
			col := env.columnClasses(t, author.DBTable)["height"]
			if col.Default.Valid && col.Default.V != "" {
				t.Fatalf("expected default dropped, got %+v", col.Default)
			}
		}
	})

	// 180
	run("test_alter_field_default_doesnt_perform_queries", func(t *testing.T) {
		m := defaultAuthorWithDefaultHeightMeta()
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		oldF, _ := m.GetField("height")
		newF := orm.NewPositiveIntegerField("height", orm.WithNull(), orm.WithBlank(), orm.WithDefault(int64(84)))
		m2 := makeModel("AuthorWithDefaultHeight", m.DBTable, []orm.Field{m.LocalFields[0], m.LocalFields[1], newF})
		reg2 := makeReg(m2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNumQueries(t, env.db, 0, func() {
				ormtest.AssertNoError(t, ed.AlterField(ctx, m2, oldF, newF, true))
			})
		})
	})

	// 181
	run("test_alter_field_fk_attributes_noop", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsForeignKeys(), "supports_foreign_keys")
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		oldF, _ := book.GetField("author")
		newF := orm.NewForeignKey(
			"author", "schema.Author",
			orm.WithOnDelete(types.PROTECT),
			orm.WithRelatedName("related_name"),
			orm.WithRelatedQueryName("related_query_name"),
			orm.WithTargetMeta(author),
			orm.WithRelFieldOption(orm.WithBlank()),
			orm.WithRelFieldOption(orm.WithEditable(false)),
			orm.WithRelFieldOption(orm.WithVerboseName("verbose name")),
		)
		book2 := makeModel("Book", book.DBTable, []orm.Field{book.LocalFields[0], newF, book.LocalFields[2], book.LocalFields[3]})
		reg2 := makeReg(author, book2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNumQueries(t, env.db, 0, func() {
				ormtest.AssertNoError(t, ed.AlterField(ctx, book2, oldF, newF, true))
			})
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNumQueries(t, env.db, 0, func() {
				ormtest.AssertNoError(t, ed.AlterField(ctx, book, newF, oldF, true))
			})
		})
	})

	// 182
	run("test_alter_field_choices_noop", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithChoices(orm.Choice{Value: "Jane", Label: "Jane"}, orm.Choice{Value: "Joe", Label: "Joe"}))
		author2 := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], newF, author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		reg2 := makeReg(author2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNumQueries(t, env.db, 0, func() {
				ormtest.AssertNoError(t, ed.AlterField(ctx, author2, oldF, newF, true))
			})
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNumQueries(t, env.db, 0, func() {
				ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF, oldF, true))
			})
		})
	})

	// 183
	run("test_add_textfield_unhashable_default", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Anonymous1"})
		ormtest.AssertNoError(t, err)
		newF := orm.NewTextField("info", orm.WithDefault(map[string]any{}))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
	})

	// 184
	run("test_add_indexed_charfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		f := orm.NewCharField("nom_de_plume", orm.WithMaxLength(255), orm.WithDBIndex())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.AddField(ctx, author, f))
		})
		got := env.getConstraintsForColumn(t, author.DBTable, "nom_de_plume")
		want := []string{"schema_author_nom_de_plume_7570a851", "schema_author_nom_de_plume_7570a851_like"}
		if !slices.Equal(got, want) {
			t.Fatalf("constraints = %v, want %v", got, want)
		}
	})

	// 185
	run("test_add_unique_charfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		f := orm.NewCharField("nom_de_plume", orm.WithMaxLength(255), orm.WithUnique())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.AddField(ctx, author, f))
		})
		got := env.getConstraintsForColumn(t, author.DBTable, "nom_de_plume")
		want := []string{"schema_author_nom_de_plume_7570a851_like", "schema_author_nom_de_plume_key"}
		if !slices.Equal(got, want) {
			t.Fatalf("constraints = %v, want %v", got, want)
		}
	})

	// 186
	run("test_add_db_comment_charfield", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsComments(), "supports_comments")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		comment := "Custom comment"
		f := orm.NewCharField("name_with_comment", orm.WithMaxLength(255), orm.WithComment(comment))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.AddField(ctx, author, f))
		})
		if got := env.getColumnComment(t, author.DBTable, "name_with_comment"); got != comment {
			t.Fatalf("comment = %q, want %q", got, comment)
		}
	})

	// 187
	run("test_add_db_comment_and_default_charfield", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsComments(), "supports_comments")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		comment := "Custom comment with default"
		f := orm.NewCharField("name_with_comment_default", orm.WithMaxLength(255), orm.WithDefault("Joe Doe"), orm.WithComment(comment))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Before adding a new field"})
		ormtest.AssertNoError(t, err)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, f))
		})
		if got := env.getColumnComment(t, author.DBTable, "name_with_comment_default"); got != comment {
			t.Fatalf("comment = %q, want %q", got, comment)
		}
		var val string
		ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, "SELECT name_with_comment_default FROM "+author.DBTable).Scan(&val))
		if val != "Joe Doe" {
			t.Fatalf("got %q, want 'Joe Doe'", val)
		}
	})

	// 188
	run("test_alter_db_comment", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsComments(), "supports_comments")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithComment("Custom comment"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, oldF, newF, true))
		})
		if got := env.getColumnComment(t, author.DBTable, "name"); got != "Custom comment" {
			t.Fatalf("comment = %q", got)
		}
		newF2 := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithComment("New custom comment"))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF, newF2, true))
		})
		if got := env.getColumnComment(t, author.DBTable, "name"); got != "New custom comment" {
			t.Fatalf("comment = %q", got)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF2, oldF, true))
		})
		if got := env.getColumnComment(t, author.DBTable, "name"); got != "" {
			t.Fatalf("expected empty comment, got %q", got)
		}
	})

	// 189
	run("test_alter_db_comment_foreign_key", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsComments() && env.db.Features().SupportsForeignKeys(), "comments+fk")
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		})
		comment := "FK custom comment"
		oldF, _ := book.GetField("author")
		newF := orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author), orm.WithRelFieldOption(orm.WithComment(comment)))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, book, oldF, newF, true))
		})
		if got := env.getColumnComment(t, book.DBTable, "author_id"); got != comment {
			t.Fatalf("comment = %q, want %q", got, comment)
		}
	})

	// 190
	run("test_alter_field_type_preserve_comment", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsComments(), "supports_comments")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		comment := "This is the name."
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithComment(comment))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, oldF, newF, true))
		})
		if got := env.getColumnComment(t, author.DBTable, "name"); got != comment {
			t.Fatalf("comment = %q, want %q", got, comment)
		}
		newF2 := orm.NewCharField("name", orm.WithMaxLength(511), orm.WithComment(comment))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF, newF2, true))
		})
		if got := env.getColumnComment(t, author.DBTable, "name"); got != comment {
			t.Fatalf("comment = %q, want %q", got, comment)
		}
	})

	// 191
	run("test_db_comment_table", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsComments(), "supports_comments")
		m := makeModel("ModelWithDbTableComment", "schema_modelwithdbtablecomment", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		}, func(mm *orm.ModelMeta) {
			mm.DBTableComment = "Custom table comment"
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		if got := env.getTableComment(t, m.DBTable); got != "Custom table comment" {
			t.Fatalf("table comment = %q", got)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterDBTableComment(ctx, m, "Custom table comment", "New table comment"))
		})
		if got := env.getTableComment(t, m.DBTable); got != "New table comment" {
			t.Fatalf("table comment = %q", got)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterDBTableComment(ctx, m, "New table comment", ""))
		})
		if got := env.getTableComment(t, m.DBTable); got != "" {
			t.Fatalf("expected empty table comment, got %q", got)
		}
	})

	// 192
	run("test_db_comment_table_unsupported", func(t *testing.T) {
		env.skipIfFeature(t, env.db.Features().SupportsComments(), "supports_comments")
		m := makeModel("ModelWithDbTableComment", "schema_modelwithdbtablecomment", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		}, func(mm *orm.ModelMeta) {
			mm.DBTableComment = "Custom table comment"
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNumQueries(t, env.db, 1, func() {
				ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
			})
		})
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNumQueries(t, env.db, 0, func() {
				ormtest.AssertNoError(t, ed.AlterDBTableComment(ctx, m, "Custom table comment", "New table comment"))
			})
		})
	})

	// 193
	run("test_db_comments_from_abstract_model", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsComments() && env.db.Features().SupportsForeignKeys(), "comments+fk")
		m := makeModel("ModelWithDbComments", "schema_modelwithdbcomments", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("name", orm.WithMaxLength(255), orm.WithComment("Custom comment"), orm.WithNull(), orm.WithBlank()),
		}, func(mm *orm.ModelMeta) {
			mm.DBTableComment = "Custom table comment"
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		if got := env.getColumnComment(t, m.DBTable, "name"); got != "Custom comment" {
			t.Fatalf("column comment = %q", got)
		}
		if got := env.getTableComment(t, m.DBTable); got != "Custom table comment" {
			t.Fatalf("table comment = %q", got)
		}
	})

	// 194
	run("test_alter_field_add_index_to_charfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		if got := env.getConstraintsForColumn(t, author.DBTable, "name"); len(got) != 0 {
			t.Fatalf("expected no initial constraints, got %v", got)
		}
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithDBIndex())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, oldF, newF, true))
		})
		want := []string{"schema_author_name_1fbc5617", "schema_author_name_1fbc5617_like"}
		if got := env.getConstraintsForColumn(t, author.DBTable, "name"); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF, oldF, true))
		})
		if got := env.getConstraintsForColumn(t, author.DBTable, "name"); len(got) != 0 {
			t.Fatalf("expected no constraints after removal, got %v", got)
		}
	})

	// 195
	run("test_alter_field_add_unique_to_charfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithUnique())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, oldF, newF, true))
		})
		want := []string{"schema_author_name_1fbc5617_like", "schema_author_name_1fbc5617_uniq"}
		if got := env.getConstraintsForColumn(t, author.DBTable, "name"); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF, oldF, true))
		})
		if got := env.getConstraintsForColumn(t, author.DBTable, "name"); len(got) != 0 {
			t.Fatalf("expected no constraints, got %v", got)
		}
	})

	// 196
	run("test_alter_field_add_index_to_textfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		note := defaultNoteMeta()
		reg := makeReg(note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		oldF, _ := note.GetField("info")
		newF := orm.NewTextField("info", orm.WithDBIndex())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note, oldF, newF, true))
		})
		want := []string{"schema_note_info_4b0ea695", "schema_note_info_4b0ea695_like"}
		if got := env.getConstraintsForColumn(t, note.DBTable, "info"); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note, newF, oldF, true))
		})
		if got := env.getConstraintsForColumn(t, note.DBTable, "info"); len(got) != 0 {
			t.Fatalf("expected no constraints, got %v", got)
		}
	})

	// 197
	run("test_alter_field_add_unique_to_charfield_with_db_index", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		bwa := defaultBookWithoutAuthorMeta()
		reg := makeReg(bwa)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bwa))
		})
		want1 := []string{"schema_book_title_2dfb2dff", "schema_book_title_2dfb2dff_like"}
		if got := env.getConstraintsForColumn(t, bwa.DBTable, "title"); !slices.Equal(got, want1) {
			t.Fatalf("got %v, want %v", got, want1)
		}
		oldF, _ := bwa.GetField("title")
		newF := orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex(), orm.WithUnique())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, bwa, oldF, newF, true))
		})
		want2 := []string{"schema_book_title_2dfb2dff_like", "schema_book_title_2dfb2dff_uniq"}
		if got := env.getConstraintsForColumn(t, bwa.DBTable, "title"); !slices.Equal(got, want2) {
			t.Fatalf("got %v, want %v", got, want2)
		}
		newF2 := orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, bwa, newF, newF2, true))
		})
		if got := env.getConstraintsForColumn(t, bwa.DBTable, "title"); !slices.Equal(got, want1) {
			t.Fatalf("got %v, want %v", got, want1)
		}
	})

	// 198
	run("test_alter_field_remove_unique_and_db_index_from_charfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		bwa := defaultBookWithoutAuthorMeta()
		reg := makeReg(bwa)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bwa))
		})
		oldF, _ := bwa.GetField("title")
		newF := orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex(), orm.WithUnique())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, bwa, oldF, newF, true))
		})
		newF2 := orm.NewCharField("title", orm.WithMaxLength(100))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, bwa, newF, newF2, true))
		})
		if got := env.getConstraintsForColumn(t, bwa.DBTable, "title"); len(got) != 0 {
			t.Fatalf("expected no constraints, got %v", got)
		}
	})

	// 199
	run("test_alter_field_swap_unique_and_db_index_with_charfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		bwa := defaultBookWithoutAuthorMeta()
		reg := makeReg(bwa)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bwa))
		})
		oldF, _ := bwa.GetField("title")
		newF := orm.NewCharField("title", orm.WithMaxLength(100), orm.WithUnique())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, bwa, oldF, newF, true))
		})
		want2 := []string{"schema_book_title_2dfb2dff_like", "schema_book_title_2dfb2dff_uniq"}
		if got := env.getConstraintsForColumn(t, bwa.DBTable, "title"); !slices.Equal(got, want2) {
			t.Fatalf("got %v, want %v", got, want2)
		}
		newF2 := orm.NewCharField("title", orm.WithMaxLength(100), orm.WithDBIndex())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, bwa, newF, newF2, true))
		})
		want1 := []string{"schema_book_title_2dfb2dff", "schema_book_title_2dfb2dff_like"}
		if got := env.getConstraintsForColumn(t, bwa.DBTable, "title"); !slices.Equal(got, want1) {
			t.Fatalf("got %v, want %v", got, want1)
		}
	})

	// 200
	run("test_alter_field_add_db_index_to_charfield_with_unique", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		tag := defaultTagMeta()
		reg := makeReg(tag)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, tag))
		})
		want := []string{"schema_tag_slug_2c418ba3_like", "schema_tag_slug_key"}
		if got := env.getConstraintsForColumn(t, tag.DBTable, "slug"); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		oldF, _ := tag.GetField("slug")
		newF := orm.NewSlugField("slug", orm.WithMaxLength(50), orm.WithDBIndex(), orm.WithUnique())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, tag, oldF, newF, true))
		})
		if got := env.getConstraintsForColumn(t, tag.DBTable, "slug"); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		newF2 := orm.NewSlugField("slug", orm.WithMaxLength(50), orm.WithUnique())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, tag, newF, newF2, true))
		})
		if got := env.getConstraintsForColumn(t, tag.DBTable, "slug"); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	// 201
	run("test_indexed_charfield_to_textfield", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific")
		m := makeModel("SimpleModel", "schema_simplemodel", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("field1", orm.WithMaxLength(10), orm.WithDBIndex()),
		})
		reg := makeReg(m)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, m))
		})
		want := []string{"schema_simplemodel_field1_f07a3d6a", "schema_simplemodel_field1_f07a3d6a_like"}
		if got := env.getConstraintsForColumn(t, m.DBTable, "field1"); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		f1, _ := m.GetField("field1")
		tf1 := orm.NewTextField("field1", orm.WithDBIndex())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m, f1, tf1, true))
		})
		if got := env.getConstraintsForColumn(t, m.DBTable, "field1"); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, m, tf1, f1, true))
		})
		if got := env.getConstraintsForColumn(t, m.DBTable, "field1"); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	// 202
	run("test_alter_field_add_index_to_integerfield", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		if got := env.getConstraintsForColumn(t, author.DBTable, "weight"); len(got) != 0 {
			t.Fatalf("expected no initial constraints, got %v", got)
		}
		oldF, _ := author.GetField("weight")
		newF := orm.NewIntegerField("weight", orm.WithNull(), orm.WithDBIndex())
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, oldF, newF, true))
		})
		want := []string{"schema_author_weight_587740f9"}
		if got := env.getConstraintsForColumn(t, author.DBTable, "weight"); !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF, oldF, true))
		})
		if got := env.getConstraintsForColumn(t, author.DBTable, "weight"); len(got) != 0 {
			t.Fatalf("expected no constraints, got %v", got)
		}
	})

	// 203
	run("test_alter_pk_with_self_referential_field", func(t *testing.T) {
		node := defaultNodeMeta()
		reg := makeReg(node)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, node))
		})
		oldF, _ := node.GetField("node_id")
		newF := orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique())
		node2 := makeModel("Node", node.DBTable, []orm.Field{newF, node.LocalFields[1]})
		reg2 := makeReg(node2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, node2, oldF, newF, true))
		})
		env.assertForeignKeyExists(t, node.DBTable, "parent_id", node.DBTable, "id")
	})

	// 204
	run("test_add_datefield_and_datetimefield_use_effective_default", func(t *testing.T) {
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		cols := env.columnClasses(t, author.DBTable)
		for _, cn := range []string{"dob_auto_now", "dob_auto_now_add", "dtob_auto_now", "dtob_auto_now_add", "tob_auto_now", "tob_auto_now_add"} {
			if _, ok := cols[cn]; ok {
				t.Fatalf("unexpected initial column %s", cn)
			}
		}
		_, err := createDynamic(ctx, env.db, author, orm.KV{"name": "Anonymous1"})
		ormtest.AssertNoError(t, err)
		fixedNow := time.Date(2000, 1, 1, 1, 1, 0, 0, time.UTC)

		addCheck := func(f orm.Field, checkFn func(string)) {
			ed := env.newEditor(t, reg, migrations.WithNowFunc(func() time.Time { return fixedNow }))
			ormtest.AssertNoError(t, ed.AddField(ctx, author, f))
			ormtest.AssertNoError(t, ed.Close(ctx))
			var got string
			ormtest.AssertNoError(t, env.db.QueryRowContext(ctx, fmt.Sprintf("SELECT %s FROM %s", ed.QuoteName(f.Column()), ed.QuoteName(author.DBTable))).Scan(&got))
			checkFn(got)
		}

		addCheck(orm.NewDateField("dob_auto_now", orm.WithAutoNow()), func(got string) {
			if !strings.HasPrefix(got, "2000-01-01") {
				t.Fatalf("dob_auto_now = %q", got)
			}
		})
		addCheck(orm.NewDateField("dob_auto_now_add", orm.WithAutoNowAdd()), func(got string) {
			if !strings.HasPrefix(got, "2000-01-01") {
				t.Fatalf("dob_auto_now_add = %q", got)
			}
		})
		addCheck(orm.NewDateTimeField("dtob_auto_now", orm.WithAutoNow()), func(got string) {
			if !strings.Contains(got, "2000-01-01") {
				t.Fatalf("dtob_auto_now = %q", got)
			}
		})
		addCheck(orm.NewDateTimeField("dtob_auto_now_add", orm.WithAutoNowAdd()), func(got string) {
			if !strings.Contains(got, "2000-01-01") {
				t.Fatalf("dtob_auto_now_add = %q", got)
			}
		})
		addCheck(orm.NewTimeField("tob_auto_now", orm.WithAutoNow()), func(got string) {
			if !strings.Contains(got, "01:01:00") {
				t.Fatalf("tob_auto_now = %q", got)
			}
		})
		addCheck(orm.NewTimeField("tob_auto_now_add", orm.WithAutoNowAdd()), func(got string) {
			if !strings.Contains(got, "01:01:00") {
				t.Fatalf("tob_auto_now_add = %q", got)
			}
		})
	})

	// 205
	run("test_namespaced_db_table_create_index_name", func(t *testing.T) {
		maxLen := env.db.Operations().MaxNameLength()
		if maxLen <= 0 {
			maxLen = 200
		}
		ns := strings.Repeat("n", maxLen)
		tbl := strings.Repeat("t", maxLen)
		namespaced := fmt.Sprintf(`"%s"."%s"`, ns, tbl)
		ed := env.newEditor(t, makeReg())
		defer ed.Close(ctx)
		if a, b := ed.CreateIndexName(tbl, nil, ""), ed.CreateIndexName(namespaced, nil, ""); a != b {
			t.Fatalf("CreateIndexName(%q) = %q != CreateIndexName(%q) = %q", tbl, a, namespaced, b)
		}
	})

	// 206
	run("test_creation_with_db_table_double_quotes", func(t *testing.T) {
		env.requireVendor(t, "oracle", "Oracle specific db_table syntax")
	})

	// 207
	run("test_namespaced_db_table_foreign_key_reference", func(t *testing.T) {
		env.requireVendor(t, "postgresql", "PostgreSQL specific db_table syntax")
		_, err := env.db.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS django_schema_tests")
		ormtest.AssertNoError(t, err)
		t.Cleanup(func() {
			_, _ = env.db.ExecContext(ctx, "DROP SCHEMA IF EXISTS django_schema_tests CASCADE")
		})
		author := makeModel("Author", "schema_author", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		})
		book := makeModel("Book", `"django_schema_tests"."schema_book"`, []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
		})
		reg := makeReg(author, book)
		fk := orm.NewForeignKey("author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
			ormtest.AssertNoError(t, ed.AddField(ctx, book, fk))
		})
	})

	// 208
	run("test_rename_table_renames_deferred_sql_references", func(t *testing.T) {
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		ed := env.newEditor(t, reg)
		ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		ormtest.AssertNoError(t, ed.AlterDBTable(ctx, author, "schema_author", "schema_renamed_author"))
		ormtest.AssertNoError(t, ed.AlterDBTable(ctx, author, "schema_book", "schema_renamed_book"))
		if env.db.Features().CanCreateInlineFK() == false {
			// Ensure deferred SQL updates work whenever deferred statements exist.
			for _, st := range ed.DeferredSQL {
				if st.ReferencesTable("schema_author") || st.ReferencesTable("schema_book") {
					t.Fatalf("deferred SQL still references old table: %+v", st)
				}
			}
		}
		ormtest.AssertNoError(t, ed.AlterDBTable(ctx, author, "schema_renamed_author", "schema_author"))
		ormtest.AssertNoError(t, ed.AlterDBTable(ctx, author, "schema_renamed_book", "schema_book"))
		ormtest.AssertNoError(t, ed.Close(ctx))
	})

	// 209
	run("test_rename_column_renames_deferred_sql_references", func(t *testing.T) {
		author := defaultAuthorMeta()
		book := defaultBookMeta()
		reg := makeReg(author, book)
		ed := env.newEditor(t, reg)
		ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		ormtest.AssertNoError(t, ed.CreateModel(ctx, book))
		oldTitle, _ := book.GetField("title")
		newTitle := orm.NewCharField("renamed_title", orm.WithMaxLength(100), orm.WithDBIndex())
		ormtest.AssertNoError(t, ed.AlterField(ctx, book, oldTitle, newTitle, false))
		oldAuthor, _ := book.GetField("author")
		newAuthor := orm.NewForeignKey("renamed_author", "schema.Author", orm.WithOnDelete(types.CASCADE), orm.WithTargetMeta(author))
		ormtest.AssertNoError(t, ed.AlterField(ctx, book, oldAuthor, newAuthor, false))
		for _, st := range ed.DeferredSQL {
			if st.ReferencesColumn(book.DBTable, "title") || st.ReferencesColumn(book.DBTable, "author_id") {
				t.Fatalf("deferred SQL still references old column: %+v", st)
			}
		}
		ormtest.AssertNoError(t, ed.Close(ctx))
	})

	// 210
	run("test_referenced_field_without_constraint_rename_inside_atomic_block", func(t *testing.T) {
		foo := makeModel("Foo", "schema_foo", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("field", orm.WithMaxLength(255), orm.WithUnique()),
		})
		bar := makeModel("Bar", "schema_bar", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("foo", "schema.Foo", orm.WithOnDelete(types.CASCADE), orm.WithToField("field"), orm.WithDBConstraint(false), orm.WithTargetMeta(foo)),
		})
		reg := makeReg(foo, bar)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, foo))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bar))
		})
		oldF, _ := foo.GetField("field")
		newF := orm.NewCharField("renamed", orm.WithMaxLength(255), orm.WithUnique())
		foo2 := makeModel("Foo", foo.DBTable, []orm.Field{foo.LocalFields[0], newF})
		reg2 := makeReg(foo2, bar)
		err := conn.Atomic(ctx, env.db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			ed := env.newEditorCtx(t, txCtx, reg2)
			if err := ed.AlterField(txCtx, foo2, oldF, newF, false); err != nil {
				_ = ed.Close(txCtx)
				return err
			}
			return ed.Close(txCtx)
		})
		ormtest.AssertNoError(t, err)
	})

	// 211
	run("test_referenced_table_without_constraint_rename_inside_atomic_block", func(t *testing.T) {
		foo := makeModel("Foo", "schema_foo", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("field", orm.WithMaxLength(255), orm.WithUnique()),
		})
		bar := makeModel("Bar", "schema_bar", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewForeignKey("foo", "schema.Foo", orm.WithOnDelete(types.CASCADE), orm.WithToField("field"), orm.WithDBConstraint(false), orm.WithTargetMeta(foo)),
		})
		reg := makeReg(foo, bar)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, foo))
			ormtest.AssertNoError(t, ed.CreateModel(ctx, bar))
		})
		err := conn.Atomic(ctx, env.db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			ed := env.newEditorCtx(t, txCtx, reg)
			if err := ed.AlterDBTable(txCtx, foo, foo.DBTable, "renamed_table"); err != nil {
				_ = ed.Close(txCtx)
				return err
			}
			return ed.Close(txCtx)
		})
		ormtest.AssertNoError(t, err)
	})

	// 212
	run("test_db_collation_charfield", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField(), "supports_collation_on_charfield")
		collation := env.db.Features().TestCollations()["non_default"]
		if collation == "" {
			t.Skip("Language collations are not supported.")
		}
		foo := makeModel("Foo", "schema_foo", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewCharField("field", orm.WithMaxLength(255), orm.WithCollation(collation)),
		})
		reg := makeReg(foo)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, foo))
		})
		if got := env.getColumnCollation(t, foo.DBTable, "field"); got != collation {
			t.Fatalf("collation = %q, want %q", got, collation)
		}
	})

	// 213
	run("test_db_collation_textfield", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsCollationOnTextField(), "supports_collation_on_textfield")
		collation := env.db.Features().TestCollations()["non_default"]
		if collation == "" {
			t.Skip("Language collations are not supported.")
		}
		foo := makeModel("Foo", "schema_foo", []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
			orm.NewTextField("field", orm.WithCollation(collation)),
		})
		reg := makeReg(foo)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, foo))
		})
		if got := env.getColumnCollation(t, foo.DBTable, "field"); got != collation {
			t.Fatalf("collation = %q, want %q", got, collation)
		}
	})

	// 214
	run("test_add_field_db_collation", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField(), "supports_collation_on_charfield")
		collation := env.db.Features().TestCollations()["non_default"]
		if collation == "" {
			t.Skip("Language collations are not supported.")
		}
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		newF := orm.NewCharField("alias", orm.WithMaxLength(255), orm.WithCollation(collation))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AddField(ctx, author, newF))
		})
		cols := env.columnClasses(t, author.DBTable)
		if cols["alias"].FieldType != "CharField" {
			t.Fatalf("type = %q, want CharField", cols["alias"].FieldType)
		}
		if cols["alias"].Collation != collation {
			t.Fatalf("collation = %q, want %q", cols["alias"].Collation, collation)
		}
	})

	// 215
	run("test_alter_field_db_collation", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField(), "supports_collation_on_charfield")
		collation := env.db.Features().TestCollations()["non_default"]
		if collation == "" {
			t.Skip("Language collations are not supported.")
		}
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithCollation(collation))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, oldF, newF, true))
		})
		if got := env.getColumnCollation(t, author.DBTable, "name"); got != collation {
			t.Fatalf("collation = %q, want %q", got, collation)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF, oldF, true))
		})
		if got := env.getColumnCollation(t, author.DBTable, "name"); got != "" {
			t.Fatalf("expected empty collation, got %q", got)
		}
	})

	// 216
	run("test_alter_field_type_preserve_db_collation", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField(), "supports_collation_on_charfield")
		collation := env.db.Features().TestCollations()["non_default"]
		if collation == "" {
			t.Skip("Language collations are not supported.")
		}
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("name")
		newF := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithCollation(collation))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, oldF, newF, true))
		})
		if got := env.getColumnCollation(t, author.DBTable, "name"); got != collation {
			t.Fatalf("collation = %q, want %q", got, collation)
		}
		newF2 := orm.NewCharField("name", orm.WithMaxLength(511), orm.WithCollation(collation))
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, author, newF, newF2, true))
		})
		if got := env.getColumnCollation(t, author.DBTable, "name"); got != collation {
			t.Fatalf("collation = %q, want %q", got, collation)
		}
	})

	// 217
	run("test_alter_primary_key_db_collation", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField(), "supports_collation_on_charfield")
		collation := env.db.Features().TestCollations()["non_default"]
		if collation == "" {
			t.Skip("Language collations are not supported.")
		}
		thing := defaultThingMeta()
		reg := makeReg(thing)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, thing))
		})
		oldF, _ := thing.GetField("when")
		newF := orm.NewCharField("when", orm.WithMaxLength(1), orm.WithCollation(collation), orm.WithPrimaryKey())
		thing2 := makeModel("Thing", thing.DBTable, []orm.Field{newF})
		reg2 := makeReg(thing2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, thing2, oldF, newF, true))
		})
		if got := env.getPrimaryKey(t, thing.DBTable); got != "when" {
			t.Fatalf("pk = %q, want when", got)
		}
		if got := env.getColumnCollation(t, thing.DBTable, "when"); got != collation {
			t.Fatalf("collation = %q, want %q", got, collation)
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, thing, newF, oldF, true))
		})
		if got := env.getPrimaryKey(t, thing.DBTable); got != "when" {
			t.Fatalf("pk = %q, want when", got)
		}
		if got := env.getColumnCollation(t, thing.DBTable, "when"); got != "" {
			t.Fatalf("expected empty collation, got %q", got)
		}
	})

	// 218
	run("test_alter_field_type_and_db_collation", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField() && env.db.Features().SupportsCollationOnTextField(), "char+text collation")
		collation := env.db.Features().TestCollations()["non_default"]
		if collation == "" {
			t.Skip("Language collations are not supported.")
		}
		note := defaultNoteMeta()
		reg := makeReg(note)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, note))
		})
		oldF, _ := note.GetField("info")
		newF := orm.NewCharField("info", orm.WithMaxLength(255), orm.WithCollation(collation))
		note2 := makeModel("Note", note.DBTable, []orm.Field{note.LocalFields[0], newF, note.LocalFields[2]})
		reg2 := makeReg(note2)
		env.withEditor(t, reg2, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note2, oldF, newF, true))
		})
		cols := env.columnClasses(t, note.DBTable)
		if cols["info"].FieldType != "CharField" || cols["info"].Collation != collation {
			t.Fatalf("got %+v", cols["info"])
		}
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, note, newF, oldF, true))
		})
		cols = env.columnClasses(t, note.DBTable)
		if cols["info"].FieldType != "TextField" || cols["info"].Collation != "" {
			t.Fatalf("got %+v", cols["info"])
		}
	})

	// 219
	run("test_ci_cs_db_collation", func(t *testing.T) {
		env.requireFeature(t, env.db.Features().SupportsCollationOnCharField() && env.db.Features().SupportsNonDeterministicCollations(), "char+nondeterministic")
		csCol := env.db.Features().TestCollations()["cs"]
		ciCol := env.db.Features().TestCollations()["ci"]
		if env.db.Backend().Vendor() == "postgresql" {
			csCol = "en-x-icu"
			_, err := env.db.ExecContext(ctx, "CREATE COLLATION IF NOT EXISTS case_insensitive (provider = icu, locale = 'und-u-ks-level2', deterministic = false)")
			ormtest.AssertNoError(t, err)
			ciCol = "case_insensitive"
			t.Cleanup(func() {
				_, _ = env.db.ExecContext(ctx, "DROP COLLATION IF EXISTS case_insensitive")
			})
		}
		author := defaultAuthorMeta()
		reg := makeReg(author)
		env.withEditor(t, reg, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.CreateModel(ctx, author))
		})
		oldF, _ := author.GetField("name")
		newCI := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithCollation(ciCol))
		authorCI := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], newCI, author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		regCI := makeReg(authorCI)
		env.withEditor(t, regCI, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, authorCI, oldF, newCI, true))
		})
		_, err := createDynamic(ctx, env.db, authorCI, orm.KV{"name": "ANDREW"})
		ormtest.AssertNoError(t, err)
		existsCI, err := orm.Objects[*orm.DynamicModel](env.db, authorCI).Filter(orm.KV{"name": "Andrew"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if !existsCI {
			t.Fatal("expected CI match for Andrew")
		}
		newCS := orm.NewCharField("name", orm.WithMaxLength(255), orm.WithCollation(csCol))
		authorCS := makeModel("Author", author.DBTable, []orm.Field{author.LocalFields[0], newCS, author.LocalFields[2], author.LocalFields[3], author.LocalFields[4]})
		regCS := makeReg(authorCS)
		env.withEditor(t, regCS, func(ed *migrations.DjangoSchemaEditor) {
			ormtest.AssertNoError(t, ed.AlterField(ctx, authorCS, newCI, newCS, true))
		})
		existsCS, err := orm.Objects[*orm.DynamicModel](env.db, authorCS).Filter(orm.KV{"name": "Andrew"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		if existsCS {
			t.Fatal("expected CS mismatch for Andrew")
		}
	})
}
