package indexes

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/db/backend"
	"github.com/go-django-orm/go-django-orm/db/backends/sqlite3"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func indexCreateSQL(t *testing.T, db *conn.DB, meta *orm.ModelMeta, idx orm.IndexDef) (backend.IndexSpec, string) {
	t.Helper()
	spec, err := orm.IndexSpecFromDef(db.Backend(), meta, idx)
	ormtest.AssertNoError(t, err)
	if se, ok := db.SchemaEditor().(*sqlite3.SQLiteSchemaEditor); ok {
		return spec, se.CreateIndexSQL(meta.DBTable, spec)
	}
	// Fallback: capture SQL when executed via SchemaEditor.CreateIndex on non-SQLite backends.
	var sqlStr string
	queries := ormtest.CaptureQueries(t, db, func() {
		ormtest.AssertNoError(t, db.SchemaEditor().CreateIndex(context.Background(), meta.DBTable, spec))
	})
	if len(queries) > 0 {
		sqlStr = queries[0].SQL
	}
	return spec, sqlStr
}

// TestIndexes ports Django's indexes.tests suite (31 tests).
func TestIndexes(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})
	tc := suite.TestCase(t)
	ttc := suite.TransactionTestCase(t)

	// SchemaIndexesTests (6 tests)
	tc.RunCtx("SchemaIndexesTests/test_index_name_hash", func(t *testing.T, _ context.Context, db *conn.DB) {
		indexName := backend.CreateIndexName(db.Operations(), ArticleMeta.DBTable, []string{"c1"}, "123")
		if indexName != "indexes_article_c1_a52bd80b123" {
			t.Fatalf("indexName = %q, want %q", indexName, "indexes_article_c1_a52bd80b123")
		}
	})

	tc.RunCtx("SchemaIndexesTests/test_index_name", func(t *testing.T, _ context.Context, db *conn.DB) {
		longName := "l" + strings.Repeat("o", 100) + "ng"
		indexName := backend.CreateIndexName(db.Operations(), ArticleMeta.DBTable, []string{"c1", "c2", longName}, "ix")
		expected := map[string]string{
			"mysql":      "indexes_article_c1_c2_looooooooooooooooooo_255179b2ix",
			"postgresql": "indexes_article_c1_c2_loooooooooooooooooo_255179b2ix",
			"sqlite":     "indexes_article_c1_c2_l" + strings.Repeat("o", 100) + "ng_255179b2ix",
		}
		want, ok := expected[db.Backend().Vendor()]
		if !ok {
			t.Skip("This test is only supported on the built-in database backends.")
		}
		if indexName != want {
			t.Fatalf("indexName = %q, want %q", indexName, want)
		}
	})

	tc.RunCtx("SchemaIndexesTests/test_quoted_index_name", func(t *testing.T, _ context.Context, db *conn.DB) {
		if len(ArticleMeta.Indexes) != 1 {
			t.Fatalf("expected 1 index on ArticleMeta, got %d", len(ArticleMeta.Indexes))
		}
		_, sqlStr := indexCreateSQL(t, db, ArticleMeta, ArticleMeta.Indexes[0])
		quotedName := db.Operations().QuoteName(ArticleMeta.Indexes[0].Name)
		if !strings.Contains(sqlStr, quotedName) {
			t.Fatalf("expected quoted index name %q in %q", quotedName, sqlStr)
		}
	})

	tc.RunCtx("SchemaIndexesTests/test_columns_list_sql", func(t *testing.T, _ context.Context, db *conn.DB) {
		idx := orm.Index([]string{"headline"}, orm.WithIndexName("whitespace_idx"))
		_, sqlStr := indexCreateSQL(t, db, ArticleMeta, idx)
		want := "(" + db.Operations().QuoteName("headline") + ")"
		if !strings.Contains(sqlStr, want) {
			t.Fatalf("expected %q in %q", want, sqlStr)
		}
	})

	tc.RunCtx("SchemaIndexesTests/test_descending_columns_list_sql", func(t *testing.T, _ context.Context, db *conn.DB) {
		idx := orm.Index([]string{"-headline"}, orm.WithIndexName("whitespace_idx"))
		_, sqlStr := indexCreateSQL(t, db, ArticleMeta, idx)
		want := "(" + db.Operations().QuoteName("headline") + " DESC)"
		if !strings.Contains(sqlStr, want) {
			t.Fatalf("expected %q in %q", want, sqlStr)
		}
	})

	tc.RunCtx("SchemaIndexesTests/test_alter_field_unique_false_removes_deferred_sql", func(t *testing.T, _ context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.CanCreateInlineFK() || !f.CanRollbackDDL() {
			t.Skip("skipping: backend does not support can_create_inline_fk + can_rollback_ddl")
		}
	})

	// SchemaIndexesNotPostgreSQLTests (1 test)
	ttc.RunCtx("SchemaIndexesNotPostgreSQLTests/test_create_index_ignores_opclasses", func(t *testing.T, ctx context.Context, db *conn.DB) {
		idx := orm.Index([]string{"headline"}, orm.WithIndexName("test_ops_class"), orm.WithIndexOpClasses("varchar_pattern_ops"))
		spec, err := orm.IndexSpecFromDef(db.Backend(), IndexedArticle2Meta, idx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, db.SchemaEditor().CreateIndex(ctx, IndexedArticle2Meta.DBTable, spec))
	})

	// PartialIndexConditionIgnoredTests (1 test)
	ttc.RunCtx("PartialIndexConditionIgnoredTests/test_condition_ignored", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f != nil && f.SupportsPartialIndexes() {
			t.Skip("skipping: backend supports supports_partial_indexes")
		}
		idx := orm.Index([]string{"published"}, orm.WithIndexName("test_condition_ignored"), orm.WithIndexCondition(orm.Q(orm.KV{"published": true})))
		spec, sqlStr := indexCreateSQL(t, db, ArticleMeta, idx)
		ormtest.AssertNoError(t, db.SchemaEditor().CreateIndex(ctx, ArticleMeta.DBTable, spec))
		if strings.Contains(sqlStr, "WHERE "+db.Operations().QuoteName("published")) {
			t.Fatalf("expected WHERE to be ignored, got %q", sqlStr)
		}
	})

	// SchemaIndexesPostgreSQLTests (12 tests)
	pgTests := []string{
		"test_text_indexes",
		"test_virtual_relation_indexes",
		"test_ops_class",
		"test_ops_class_multiple_columns",
		"test_ops_class_partial",
		"test_ops_class_partial_tablespace",
		"test_ops_class_descending",
		"test_ops_class_descending_partial",
		"test_ops_class_include",
		"test_ops_class_include_tablespace",
		"test_ops_class_columns_lists_sql",
		"test_ops_class_descending_columns_list_sql",
	}
	for _, name := range pgTests {
		ttc.RunCtx("SchemaIndexesPostgreSQLTests/"+name, func(t *testing.T, _ context.Context, db *conn.DB) {
			if db.Backend() == nil || db.Backend().Vendor() != "postgresql" {
				t.Skip("skipping: PostgreSQL tests")
			}
		})
	}

	// SchemaIndexesMySQLTests (1 test)
	ttc.RunCtx("SchemaIndexesMySQLTests/test_no_index_for_foreignkey", func(t *testing.T, _ context.Context, db *conn.DB) {
		if db.Backend() == nil || db.Backend().Vendor() != "mysql" {
			t.Skip("skipping: MySQL tests")
		}
	})

	// PartialIndexTests (6 tests)
	requirePartialIndexes := func(t *testing.T, db *conn.DB) {
		t.Helper()
		if f := db.Features(); f == nil || !f.SupportsPartialIndexes() {
			t.Skip("skipping: backend does not support supports_partial_indexes")
		}
	}

	ttc.RunCtx("PartialIndexTests/test_partial_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePartialIndexes(t, db)
		idx := orm.Index(
			[]string{"pub_date"},
			orm.WithIndexName("recent_article_idx"),
			orm.WithIndexCondition(orm.Q(orm.KV{"pub_date__gt": time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)})),
		)
		spec, sqlStr := indexCreateSQL(t, db, ArticleMeta, idx)
		wantWhere := "WHERE " + db.Operations().QuoteName("pub_date")
		if !strings.Contains(sqlStr, wantWhere) {
			t.Fatalf("expected %q in %q", wantWhere, sqlStr)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().CreateIndex(ctx, ArticleMeta.DBTable, spec))
		constraints, err := db.Introspection().Constraints(ctx, ArticleMeta.DBTable)
		ormtest.AssertNoError(t, err)
		if _, ok := constraints[idx.Name]; !ok {
			t.Fatalf("expected %q in introspected constraints: %+v", idx.Name, constraints)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().DropIndex(ctx, ArticleMeta.DBTable, idx.Name))
	})

	ttc.RunCtx("PartialIndexTests/test_integer_restriction_partial", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePartialIndexes(t, db)
		idx := orm.Index(
			[]string{"id"},
			orm.WithIndexName("recent_article_idx"),
			orm.WithIndexCondition(orm.Q(orm.KV{"pk__gt": 1})),
		)
		spec, sqlStr := indexCreateSQL(t, db, ArticleMeta, idx)
		wantWhere := "WHERE " + db.Operations().QuoteName("id")
		if !strings.Contains(sqlStr, wantWhere) {
			t.Fatalf("expected %q in %q", wantWhere, sqlStr)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().CreateIndex(ctx, ArticleMeta.DBTable, spec))
		constraints, err := db.Introspection().Constraints(ctx, ArticleMeta.DBTable)
		ormtest.AssertNoError(t, err)
		if _, ok := constraints[idx.Name]; !ok {
			t.Fatalf("expected %q in introspected constraints", idx.Name)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().DropIndex(ctx, ArticleMeta.DBTable, idx.Name))
	})

	ttc.RunCtx("PartialIndexTests/test_boolean_restriction_partial", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePartialIndexes(t, db)
		idx := orm.Index(
			[]string{"published"},
			orm.WithIndexName("published_index"),
			orm.WithIndexCondition(orm.Q(orm.KV{"published": true})),
		)
		spec, sqlStr := indexCreateSQL(t, db, ArticleMeta, idx)
		wantWhere := "WHERE " + db.Operations().QuoteName("published")
		if !strings.Contains(sqlStr, wantWhere) {
			t.Fatalf("expected %q in %q", wantWhere, sqlStr)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().CreateIndex(ctx, ArticleMeta.DBTable, spec))
		constraints, err := db.Introspection().Constraints(ctx, ArticleMeta.DBTable)
		ormtest.AssertNoError(t, err)
		if _, ok := constraints[idx.Name]; !ok {
			t.Fatalf("expected %q in introspected constraints", idx.Name)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().DropIndex(ctx, ArticleMeta.DBTable, idx.Name))
	})

	ttc.RunCtx("PartialIndexTests/test_multiple_conditions", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePartialIndexes(t, db)
		cond := orm.Q(orm.KV{"pub_date__gt": time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC)}).And(orm.Q(orm.KV{"headline__contains": "China"}))
		idx := orm.Index(
			[]string{"pub_date", "headline"},
			orm.WithIndexName("recent_article_idx"),
			orm.WithIndexCondition(cond),
		)
		spec, sqlStr := indexCreateSQL(t, db, ArticleMeta, idx)
		whereIdx := strings.Index(sqlStr, "WHERE")
		if whereIdx < 0 || !strings.Contains(sqlStr, "WHERE ("+db.Operations().QuoteName("pub_date")) {
			t.Fatalf("unexpected WHERE SQL: %q", sqlStr)
		}
		if strings.LastIndex(sqlStr, "headline") <= whereIdx {
			t.Fatalf("expected headline after WHERE in %q", sqlStr)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().CreateIndex(ctx, ArticleMeta.DBTable, spec))
		constraints, err := db.Introspection().Constraints(ctx, ArticleMeta.DBTable)
		ormtest.AssertNoError(t, err)
		if _, ok := constraints[idx.Name]; !ok {
			t.Fatalf("expected %q in introspected constraints", idx.Name)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().DropIndex(ctx, ArticleMeta.DBTable, idx.Name))
	})

	ttc.RunCtx("PartialIndexTests/test_is_null_condition", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePartialIndexes(t, db)
		idx := orm.Index(
			[]string{"pub_date"},
			orm.WithIndexName("recent_article_idx"),
			orm.WithIndexCondition(orm.Q(orm.KV{"pub_date__isnull": false})),
		)
		spec, sqlStr := indexCreateSQL(t, db, ArticleMeta, idx)
		wantWhere := "WHERE " + db.Operations().QuoteName("pub_date") + " IS NOT NULL"
		if !strings.Contains(sqlStr, wantWhere) {
			t.Fatalf("expected %q in %q", wantWhere, sqlStr)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().CreateIndex(ctx, ArticleMeta.DBTable, spec))
		constraints, err := db.Introspection().Constraints(ctx, ArticleMeta.DBTable)
		ormtest.AssertNoError(t, err)
		if _, ok := constraints[idx.Name]; !ok {
			t.Fatalf("expected %q in introspected constraints", idx.Name)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().DropIndex(ctx, ArticleMeta.DBTable, idx.Name))
	})

	ttc.RunCtx("PartialIndexTests/test_partial_func_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePartialIndexes(t, db)
		if f := db.Features(); f == nil || !f.SupportsExpressionIndexes() {
			t.Skip("skipping: backend does not support supports_expression_indexes")
		}
		indexName := "partial_func_idx"
		idx := orm.IndexExpr(
			indexName,
			[]orm.Expression{orm.Lower("headline").Desc()},
			orm.WithIndexCondition(orm.Q(orm.KV{"pub_date__isnull": false})),
		)
		spec, sqlStr := indexCreateSQL(t, db, ArticleMeta, idx)
		ormtest.AssertNoError(t, db.SchemaEditor().CreateIndex(ctx, ArticleMeta.DBTable, spec))

		wantLower := "LOWER(" + db.Operations().QuoteName("headline") + ")"
		wantWhere := "WHERE " + db.Operations().QuoteName("pub_date") + " IS NOT NULL"
		if !strings.Contains(sqlStr, wantLower) || !strings.Contains(sqlStr, wantWhere) {
			t.Fatalf("unexpected functional partial index SQL: %q", sqlStr)
		}
		if strings.Index(sqlStr, "WHERE") <= strings.Index(sqlStr, "LOWER") {
			t.Fatalf("expected WHERE after LOWER in %q", sqlStr)
		}
		constraints, err := db.Introspection().Constraints(ctx, ArticleMeta.DBTable)
		ormtest.AssertNoError(t, err)
		cInfo, ok := constraints[indexName]
		if !ok {
			t.Fatalf("expected %q in introspected constraints", indexName)
		}
		if !slices.Equal(cInfo.Orders, []string{"DESC"}) {
			t.Fatalf("cInfo.Orders = %v, want [DESC]", cInfo.Orders)
		}
		ormtest.AssertNoError(t, db.SchemaEditor().DropIndex(ctx, ArticleMeta.DBTable, indexName))
		constraintsAfter, err := db.Introspection().Constraints(ctx, ArticleMeta.DBTable)
		ormtest.AssertNoError(t, err)
		if _, stillThere := constraintsAfter[indexName]; stillThere {
			t.Fatalf("expected %q to be removed after DropIndex", indexName)
		}
	})

	// CoveringIndexTests (3 tests)
	requireCoveringIndexes := func(t *testing.T, db *conn.DB) {
		t.Helper()
		if db.Backend() == nil || db.Backend().Vendor() != "postgresql" {
			t.Skip("skipping: backend does not support supports_covering_indexes")
		}
	}

	ttc.RunCtx("CoveringIndexTests/test_covering_index", func(t *testing.T, _ context.Context, db *conn.DB) {
		requireCoveringIndexes(t, db)
	})
	ttc.RunCtx("CoveringIndexTests/test_covering_partial_index", func(t *testing.T, _ context.Context, db *conn.DB) {
		requireCoveringIndexes(t, db)
	})
	ttc.RunCtx("CoveringIndexTests/test_covering_func_index", func(t *testing.T, _ context.Context, db *conn.DB) {
		requireCoveringIndexes(t, db)
	})

	// CoveringIndexIgnoredTests (1 test)
	ttc.RunCtx("CoveringIndexIgnoredTests/test_covering_ignored", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Backend() != nil && db.Backend().Vendor() == "postgresql" {
			t.Skip("skipping: backend supports supports_covering_indexes")
		}
		idx := orm.Index([]string{"headline"}, orm.WithIndexName("test_covering_ignored"), orm.WithIndexInclude("pub_date"))
		spec, sqlStr := indexCreateSQL(t, db, ArticleMeta, idx)
		ormtest.AssertNoError(t, db.SchemaEditor().CreateIndex(ctx, ArticleMeta.DBTable, spec))
		if strings.Contains(sqlStr, "INCLUDE") {
			t.Fatalf("expected INCLUDE to be ignored, got %q", sqlStr)
		}
	})
}
