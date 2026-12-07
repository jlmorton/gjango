package postgres_tests

import (
	"context"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

// TestIndexes ports postgres_tests/test_indexes.py (50 tests).
func TestIndexes(t *testing.T) {
	suite := setupPostgresSuite(t)
	tc := suite.TestCase(t)

	type pgIndexClassSpec struct {
		name      string
		suffix    string
		build     func(fields []string, opts ...orm.IndexOption) orm.IndexDef
		buildExpr func(name string, exprs []orm.Expression, opts ...orm.IndexOption) orm.IndexDef
	}
	pgIndexClasses := []pgIndexClassSpec{
		{"BloomIndex", "bloom", orm.BloomIndex, orm.BloomIndexExpr},
		{"BrinIndex", "brin", orm.BrinIndex, orm.BrinIndexExpr},
		{"BTreeIndex", "btree", orm.BTreeIndex, orm.BTreeIndexExpr},
		{"GinIndex", "gin", orm.GinIndex, orm.GinIndexExpr},
		{"GistIndex", "gist", orm.GistIndex, orm.GistIndexExpr},
		{"HashIndex", "hash", orm.HashIndex, orm.HashIndexExpr},
		{"SpGistIndex", "spgist", orm.SpGistIndex, orm.SpGistIndexExpr},
	}

	// =========================================================================
	// IndexTestMixin (3)
	// =========================================================================

	tc.RunCtx("IndexTestMixin/test_name_auto_generation", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, ic := range pgIndexClasses {
			idx := ic.build([]string{"field"})
			ormtest.AssertNoError(t, orm.SetIndexName(CharFieldModelMeta, &idx))
			re := regexp.MustCompile(`^postgres_te_field_[0-9a-f]{6}_` + ic.suffix + `$`)
			if !re.MatchString(idx.Name) {
				t.Fatalf("%s generated name %q does not match %s", ic.name, idx.Name, re)
			}
		}
	})

	tc.RunCtx("IndexTestMixin/test_deconstruction_no_customization", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, ic := range pgIndexClasses {
			name := "test_title_" + ic.suffix
			idx := ic.build([]string{"title"}, orm.WithIndexName(name))
			path, args, kwargs := idx.Deconstruct()
			if path != "django.contrib.postgres.indexes."+ic.name {
				t.Fatalf("path=%q", path)
			}
			if len(args) != 0 {
				t.Fatalf("args=%v", args)
			}
			wantKW := map[string]any{"fields": []string{"title"}, "name": name}
			if !reflect.DeepEqual(kwargs, wantKW) {
				t.Fatalf("%s kwargs=%v, want %v", ic.name, kwargs, wantKW)
			}
		}
	})

	tc.RunCtx("IndexTestMixin/test_deconstruction_with_expressions_no_customization", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, ic := range pgIndexClasses {
			name := "test_title_" + ic.suffix
			expr := orm.Lower("title")
			idx := ic.buildExpr(name, []orm.Expression{expr})
			path, args, kwargs := idx.Deconstruct()
			if path != "django.contrib.postgres.indexes."+ic.name {
				t.Fatalf("path=%q", path)
			}
			if len(args) != 1 {
				t.Fatalf("args=%v", args)
			}
			wantKW := map[string]any{"name": name}
			if !reflect.DeepEqual(kwargs, wantKW) {
				t.Fatalf("%s kwargs=%v, want %v", ic.name, kwargs, wantKW)
			}
		}
	})

	// =========================================================================
	// BloomIndexTests (6)
	// =========================================================================

	tc.RunCtx("BloomIndexTests/test_suffix", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.BloomIndex([]string{"title"}, orm.WithIndexName("x"))
		if idx.EffectiveSuffix() != "bloom" {
			t.Fatalf("got %q", idx.EffectiveSuffix())
		}
	})

	tc.RunCtx("BloomIndexTests/test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.BloomIndex([]string{"title"}, orm.WithIndexName("test_bloom"), orm.WithBloomLength(80), orm.WithBloomColumns(4))
		path, args, kwargs := idx.Deconstruct()
		if path != "django.contrib.postgres.indexes.BloomIndex" || len(args) != 0 {
			t.Fatalf("path=%q args=%v", path, args)
		}
		want := map[string]any{"fields": []string{"title"}, "name": "test_bloom", "length": 80, "columns": []int{4}}
		if !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("kwargs=%v, want %v", kwargs, want)
		}
	})

	tc.RunCtx("BloomIndexTests/test_invalid_fields", func(t *testing.T, _ context.Context, _ *conn.DB) {
		fields := make([]string, 33)
		for i := range fields {
			fields[i] = "title"
		}
		idx := orm.BloomIndex(fields, orm.WithIndexName("test_bloom"))
		err := orm.ValidatePostgresIndex(idx)
		if err == nil || !strings.Contains(err.Error(), "Bloom indexes support a maximum of 32 fields.") {
			t.Fatalf("expected error, got %v", err)
		}
	})

	tc.RunCtx("BloomIndexTests/test_invalid_columns", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.BloomIndex([]string{"title"}, orm.WithIndexName("test_bloom"), orm.WithBloomColumnsValue("x"))
		err := orm.ValidatePostgresIndex(idx)
		if err == nil || !strings.Contains(err.Error(), "BloomIndex.columns must be a list or tuple.") {
			t.Fatalf("expected error, got %v", err)
		}
		idx2 := orm.BloomIndex([]string{"title"}, orm.WithIndexName("test_bloom"), orm.WithBloomColumns(4, 3))
		err2 := orm.ValidatePostgresIndex(idx2)
		if err2 == nil || !strings.Contains(err2.Error(), "BloomIndex.columns cannot have more values than fields.") {
			t.Fatalf("expected error, got %v", err2)
		}
	})

	tc.RunCtx("BloomIndexTests/test_invalid_columns_value", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, length := range []int{0, 4096} {
			idx := orm.BloomIndex([]string{"title"}, orm.WithIndexName("test_bloom"), orm.WithBloomColumns(length))
			err := orm.ValidatePostgresIndex(idx)
			if err == nil || !strings.Contains(err.Error(), "BloomIndex.columns must contain integers from 1 to 4095.") {
				t.Fatalf("length=%d expected error, got %v", length, err)
			}
		}
	})

	tc.RunCtx("BloomIndexTests/test_invalid_length", func(t *testing.T, _ context.Context, _ *conn.DB) {
		for _, length := range []int{0, 4097} {
			idx := orm.BloomIndex([]string{"title"}, orm.WithIndexName("test_bloom"), orm.WithBloomLength(length))
			err := orm.ValidatePostgresIndex(idx)
			if err == nil || !strings.Contains(err.Error(), "BloomIndex.length must be None or an integer from 1 to 4096.") {
				t.Fatalf("length=%d expected error, got %v", length, err)
			}
		}
	})

	// =========================================================================
	// BrinIndexTests (3)
	// =========================================================================

	tc.RunCtx("BrinIndexTests/test_suffix", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.BrinIndex([]string{"title"}, orm.WithIndexName("x"))
		if idx.EffectiveSuffix() != "brin" {
			t.Fatalf("got %q", idx.EffectiveSuffix())
		}
	})

	tc.RunCtx("BrinIndexTests/test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.BrinIndex([]string{"title"}, orm.WithIndexName("test_title_brin"), orm.WithBrinAutosummarize(true), orm.WithBrinPagesPerRange(16))
		path, args, kwargs := idx.Deconstruct()
		want := map[string]any{"fields": []string{"title"}, "name": "test_title_brin", "autosummarize": true, "pages_per_range": 16}
		if path != "django.contrib.postgres.indexes.BrinIndex" || len(args) != 0 || !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("path=%q args=%v kwargs=%v", path, args, kwargs)
		}
	})

	tc.RunCtx("BrinIndexTests/test_invalid_pages_per_range", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.BrinIndex([]string{"title"}, orm.WithIndexName("test_title_brin"), orm.WithBrinPagesPerRange(0))
		err := orm.ValidatePostgresIndex(idx)
		if err == nil || !strings.Contains(err.Error(), "pages_per_range must be None or a positive integer") {
			t.Fatalf("expected error, got %v", err)
		}
	})

	// =========================================================================
	// BTreeIndexTests (2)
	// =========================================================================

	tc.RunCtx("BTreeIndexTests/test_suffix", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.BTreeIndex([]string{"title"}, orm.WithIndexName("x"))
		if idx.EffectiveSuffix() != "btree" {
			t.Fatalf("got %q", idx.EffectiveSuffix())
		}
	})

	tc.RunCtx("BTreeIndexTests/test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.BTreeIndex([]string{"title"}, orm.WithIndexName("test_title_btree"))
		path, args, kwargs := idx.Deconstruct()
		if path != "django.contrib.postgres.indexes.BTreeIndex" || len(args) != 0 || !reflect.DeepEqual(kwargs, map[string]any{"fields": []string{"title"}, "name": "test_title_btree"}) {
			t.Fatalf("path=%q args=%v kwargs=%v", path, args, kwargs)
		}
		idx2 := orm.BTreeIndex([]string{"title"}, orm.WithIndexName("test_title_btree"), orm.WithFillfactor(80), orm.WithDeduplicateItems(false))
		path, args, kwargs = idx2.Deconstruct()
		want := map[string]any{"fields": []string{"title"}, "name": "test_title_btree", "fillfactor": 80, "deduplicate_items": false}
		if path != "django.contrib.postgres.indexes.BTreeIndex" || len(args) != 0 || !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("path=%q args=%v kwargs=%v", path, args, kwargs)
		}
	})

	// =========================================================================
	// GinIndexTests (2)
	// =========================================================================

	tc.RunCtx("GinIndexTests/test_suffix", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.GinIndex([]string{"title"}, orm.WithIndexName("x"))
		if idx.EffectiveSuffix() != "gin" {
			t.Fatalf("got %q", idx.EffectiveSuffix())
		}
	})

	tc.RunCtx("GinIndexTests/test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.GinIndex([]string{"title"}, orm.WithIndexName("test_title_gin"), orm.WithGinFastupdate(true), orm.WithGinPendingListLimit(128))
		path, args, kwargs := idx.Deconstruct()
		want := map[string]any{"fields": []string{"title"}, "name": "test_title_gin", "fastupdate": true, "gin_pending_list_limit": 128}
		if path != "django.contrib.postgres.indexes.GinIndex" || len(args) != 0 || !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("path=%q args=%v kwargs=%v", path, args, kwargs)
		}
	})

	// =========================================================================
	// GistIndexTests (2)
	// =========================================================================

	tc.RunCtx("GistIndexTests/test_suffix", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.GistIndex([]string{"title"}, orm.WithIndexName("x"))
		if idx.EffectiveSuffix() != "gist" {
			t.Fatalf("got %q", idx.EffectiveSuffix())
		}
	})

	tc.RunCtx("GistIndexTests/test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.GistIndex([]string{"title"}, orm.WithIndexName("test_title_gist"), orm.WithGistBuffering(false), orm.WithFillfactor(80))
		path, args, kwargs := idx.Deconstruct()
		want := map[string]any{"fields": []string{"title"}, "name": "test_title_gist", "buffering": false, "fillfactor": 80}
		if path != "django.contrib.postgres.indexes.GistIndex" || len(args) != 0 || !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("path=%q args=%v kwargs=%v", path, args, kwargs)
		}
	})

	// =========================================================================
	// HashIndexTests (2)
	// =========================================================================

	tc.RunCtx("HashIndexTests/test_suffix", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.HashIndex([]string{"title"}, orm.WithIndexName("x"))
		if idx.EffectiveSuffix() != "hash" {
			t.Fatalf("got %q", idx.EffectiveSuffix())
		}
	})

	tc.RunCtx("HashIndexTests/test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.HashIndex([]string{"title"}, orm.WithIndexName("test_title_hash"), orm.WithFillfactor(80))
		path, args, kwargs := idx.Deconstruct()
		want := map[string]any{"fields": []string{"title"}, "name": "test_title_hash", "fillfactor": 80}
		if path != "django.contrib.postgres.indexes.HashIndex" || len(args) != 0 || !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("path=%q args=%v kwargs=%v", path, args, kwargs)
		}
	})

	// =========================================================================
	// SpGistIndexTests (2)
	// =========================================================================

	tc.RunCtx("SpGistIndexTests/test_suffix", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.SpGistIndex([]string{"title"}, orm.WithIndexName("x"))
		if idx.EffectiveSuffix() != "spgist" {
			t.Fatalf("got %q", idx.EffectiveSuffix())
		}
	})

	tc.RunCtx("SpGistIndexTests/test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.SpGistIndex([]string{"title"}, orm.WithIndexName("test_title_spgist"), orm.WithFillfactor(80))
		path, args, kwargs := idx.Deconstruct()
		want := map[string]any{"fields": []string{"title"}, "name": "test_title_spgist", "fillfactor": 80}
		if path != "django.contrib.postgres.indexes.SpGistIndex" || len(args) != 0 || !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("path=%q args=%v kwargs=%v", path, args, kwargs)
		}
	})

	// =========================================================================
	// SchemaTests (28)
	// =========================================================================

	getIndexes := func(t *testing.T, ctx context.Context, db *conn.DB, table string) map[string]backend.IndexInfo {
		t.Helper()
		idxs, err := db.Backend().Introspection(db).Indexes(ctx, table)
		ormtest.AssertNoError(t, err)
		return idxs
	}

	getIndexOpts := func(t *testing.T, ctx context.Context, db *conn.DB, table, idxName string) []string {
		t.Helper()
		pgIntr, ok := db.Backend().Introspection(db).(*postgresql.PostgresIntrospection)
		if !ok {
			t.Fatalf("expected *postgresql.PostgresIntrospection, got %T", db.Backend().Introspection(db))
		}
		optsMap, err := pgIntr.IndexOptions(ctx, table)
		ormtest.AssertNoError(t, err)
		return optsMap[idxName]
	}

	getOpClasses := func(t *testing.T, ctx context.Context, db *conn.DB, idxName string) []string {
		t.Helper()
		rows, err := db.QueryContext(ctx, `
			SELECT oc.opcname
			FROM pg_opclass AS oc
			JOIN pg_index AS i ON oc.oid = ANY(i.indclass)
			JOIN pg_class AS c ON c.oid = i.indexrelid
			WHERE c.relname = $1
		`, idxName)
		ormtest.AssertNoError(t, err)
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			ormtest.AssertNoError(t, rows.Scan(&s))
			out = append(out, s)
		}
		ormtest.AssertNoError(t, rows.Err())
		return out
	}

	addAndVerifyIndex := func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta, idx orm.IndexDef) (string, backend.IndexSpec) {
		t.Helper()
		spec, err := orm.IndexSpecFromDef(db.Backend(), meta, idx)
		ormtest.AssertNoError(t, err)
		se := db.Backend().SchemaEditor(db)
		ormtest.AssertNoError(t, se.CreateIndex(ctx, meta.DBTable, spec))
		var createSQL string
		if pse, ok := se.(*postgresql.PostgresSchemaEditor); ok {
			createSQL = pse.CreateIndexSQL(meta.DBTable, spec)
		}
		return createSQL, spec
	}

	dropAndVerifyGone := func(t *testing.T, ctx context.Context, db *conn.DB, meta *orm.ModelMeta, idxName string) {
		t.Helper()
		se := db.Backend().SchemaEditor(db)
		ormtest.AssertNoError(t, se.DropIndex(ctx, meta.DBTable, idxName))
		if _, ok := getIndexes(t, ctx, db, meta.DBTable)[idxName]; ok {
			t.Fatalf("expected index %q to be dropped", idxName)
		}
	}

	tc.RunCtx("SchemaTests/test_gin_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "integer_array_model_field_gin"
		idx := orm.GinIndex([]string{"field"}, orm.WithIndexName(idxName))
		addAndVerifyIndex(t, ctx, db, IntegerArrayModelMeta, idx)
		idxs := getIndexes(t, ctx, db, IntegerArrayModelMeta.DBTable)
		if idxs[idxName].Type != "gin" {
			t.Fatalf("type=%q, want gin", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, IntegerArrayModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_gin_fastupdate", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "integer_array_gin_fastupdate"
		idx := orm.GinIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithGinFastupdate(false))
		addAndVerifyIndex(t, ctx, db, IntegerArrayModelMeta, idx)
		idxs := getIndexes(t, ctx, db, IntegerArrayModelMeta.DBTable)
		if idxs[idxName].Type != "gin" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		opts := getIndexOpts(t, ctx, db, IntegerArrayModelMeta.DBTable, idxName)
		if !reflect.DeepEqual(opts, []string{"fastupdate=off"}) {
			t.Fatalf("options=%v", opts)
		}
		dropAndVerifyGone(t, ctx, db, IntegerArrayModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_partial_gin_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "char_field_gin_partial_idx"
		idx := orm.GinIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithIndexCondition(orm.Q(orm.KV{"field__length": 40})))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "gin" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_partial_gin_index_with_tablespace", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "char_field_gin_partial_idx"
		idx := orm.GinIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithIndexCondition(orm.Q(orm.KV{"field__length": 40})), orm.WithIndexTablespace("pg_default"))
		createSQL, _ := addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		if !strings.Contains(createSQL, `TABLESPACE "pg_default" `) {
			t.Fatalf("expected TABLESPACE in %q", createSQL)
		}
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "gin" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_gin_parameters", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "integer_array_gin_params"
		idx := orm.GinIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithGinFastupdate(true), orm.WithGinPendingListLimit(64), orm.WithIndexTablespace("pg_default"))
		createSQL, _ := addAndVerifyIndex(t, ctx, db, IntegerArrayModelMeta, idx)
		if !strings.Contains(createSQL, ") WITH (gin_pending_list_limit = 64, fastupdate = on) TABLESPACE") {
			t.Fatalf("unexpected createSQL: %q", createSQL)
		}
		idxs := getIndexes(t, ctx, db, IntegerArrayModelMeta.DBTable)
		if idxs[idxName].Type != "gin" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		opts := getIndexOpts(t, ctx, db, IntegerArrayModelMeta.DBTable, idxName)
		if !reflect.DeepEqual(opts, []string{"gin_pending_list_limit=64", "fastupdate=on"}) {
			t.Fatalf("options=%v", opts)
		}
		dropAndVerifyGone(t, ctx, db, IntegerArrayModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_trigram_op_class_gin_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "trigram_op_class_gin"
		idx := orm.GinIndexExpr(idxName, []orm.Expression{orm.OpClass(orm.F("scene"), "gin_trgm_ops")})
		addAndVerifyIndex(t, ctx, db, SceneMeta, idx)
		if ops := getOpClasses(t, ctx, db, idxName); !reflect.DeepEqual(ops, []string{"gin_trgm_ops"}) {
			t.Fatalf("opclasses=%v", ops)
		}
		idxs := getIndexes(t, ctx, db, SceneMeta.DBTable)
		if idxs[idxName].Type != "gin" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, SceneMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_cast_search_vector_gin_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "cast_search_vector_gin"
		idx := orm.GinIndexExpr(idxName, []orm.Expression{orm.Cast("field", orm.NewSearchVectorField(""))})
		createSQL, _ := addAndVerifyIndex(t, ctx, db, TextFieldModelMeta, idx)
		if !strings.Contains(createSQL, "::tsvector") {
			t.Fatalf("expected ::tsvector in %q", createSQL)
		}
		idxs := getIndexes(t, ctx, db, TextFieldModelMeta.DBTable)
		if idxs[idxName].Type != "gin" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, TextFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_bloom_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "char_field_model_field_bloom"
		idx := orm.BloomIndex([]string{"field"}, orm.WithIndexName(idxName))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "bloom" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_bloom_parameters", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "char_field_model_field_bloom_params"
		idx := orm.BloomIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithBloomLength(512), orm.WithBloomColumns(3))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "bloom" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		opts := getIndexOpts(t, ctx, db, CharFieldModelMeta.DBTable, idxName)
		if !reflect.DeepEqual(opts, []string{"length=512", "col1=3"}) {
			t.Fatalf("options=%v", opts)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_brin_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "char_field_model_field_brin"
		idx := orm.BrinIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithBrinPagesPerRange(4))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "brin" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		opts := getIndexOpts(t, ctx, db, CharFieldModelMeta.DBTable, idxName)
		if !reflect.DeepEqual(opts, []string{"pages_per_range=4"}) {
			t.Fatalf("options=%v", opts)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_brin_parameters", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "char_field_brin_params"
		idx := orm.BrinIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithBrinAutosummarize(true))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "brin" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		opts := getIndexOpts(t, ctx, db, CharFieldModelMeta.DBTable, idxName)
		if !reflect.DeepEqual(opts, []string{"autosummarize=on"}) {
			t.Fatalf("options=%v", opts)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_btree_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "char_field_model_field_btree"
		idx := orm.BTreeIndex([]string{"field"}, orm.WithIndexName(idxName))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "btree" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_btree_parameters", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "integer_array_btree_parameters"
		idx := orm.BTreeIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithFillfactor(80), orm.WithDeduplicateItems(false))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "btree" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		opts := getIndexOpts(t, ctx, db, CharFieldModelMeta.DBTable, idxName)
		if !reflect.DeepEqual(opts, []string{"fillfactor=80", "deduplicate_items=off"}) {
			t.Fatalf("options=%v", opts)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_gist_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "char_field_model_field_gist"
		idx := orm.GistIndex([]string{"field"}, orm.WithIndexName(idxName))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "gist" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_gist_parameters", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "integer_array_gist_buffering"
		idx := orm.GistIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithGistBuffering(true), orm.WithFillfactor(80))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "gist" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		opts := getIndexOpts(t, ctx, db, CharFieldModelMeta.DBTable, idxName)
		if !reflect.DeepEqual(opts, []string{"buffering=on", "fillfactor=80"}) {
			t.Fatalf("options=%v", opts)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_gist_include", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "scene_gist_include_setting"
		idx := orm.GistIndex([]string{"scene"}, orm.WithIndexName(idxName), orm.WithIndexInclude("setting"))
		addAndVerifyIndex(t, ctx, db, SceneMeta, idx)
		idxs := getIndexes(t, ctx, db, SceneMeta.DBTable)
		if idxs[idxName].Type != "gist" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		if !reflect.DeepEqual(idxs[idxName].Columns, []string{"scene", "setting"}) {
			t.Fatalf("columns=%v", idxs[idxName].Columns)
		}
		dropAndVerifyGone(t, ctx, db, SceneMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_tsvector_op_class_gist_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "tsvector_op_class_gist"
		sv := orm.SearchVector("scene", "setting", orm.WithSearchConfig("english"))
		idx := orm.GistIndexExpr(idxName, []orm.Expression{orm.OpClass(sv, "tsvector_ops")})
		createSQL, _ := addAndVerifyIndex(t, ctx, db, SceneMeta, idx)
		if !strings.Contains(createSQL, `"scene"`) || !strings.Contains(createSQL, `"setting"`) {
			t.Fatalf("unexpected createSQL: %q", createSQL)
		}
		idxs := getIndexes(t, ctx, db, SceneMeta.DBTable)
		if idxs[idxName].Type != "gist" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, SceneMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_search_vector", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "test_search_vector"
		sv := orm.SearchVector("id", "scene", orm.WithSearchConfig("english"))
		idx := orm.IndexExpr(idxName, []orm.Expression{sv})
		addAndVerifyIndex(t, ctx, db, SceneMeta, idx)
		idxs := getIndexes(t, ctx, db, SceneMeta.DBTable)
		if _, ok := idxs[idxName]; !ok {
			t.Fatalf("expected index %q in %v", idxName, idxs)
		}
		dropAndVerifyGone(t, ctx, db, SceneMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_hash_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "char_field_model_field_hash"
		idx := orm.HashIndex([]string{"field"}, orm.WithIndexName(idxName))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "hash" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_hash_parameters", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "integer_array_hash_fillfactor"
		idx := orm.HashIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithFillfactor(80))
		addAndVerifyIndex(t, ctx, db, CharFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, CharFieldModelMeta.DBTable)
		if idxs[idxName].Type != "hash" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		opts := getIndexOpts(t, ctx, db, CharFieldModelMeta.DBTable, idxName)
		if !reflect.DeepEqual(opts, []string{"fillfactor=80"}) {
			t.Fatalf("options=%v", opts)
		}
		dropAndVerifyGone(t, ctx, db, CharFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_spgist_index", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "text_field_model_field_spgist"
		idx := orm.SpGistIndex([]string{"field"}, orm.WithIndexName(idxName))
		addAndVerifyIndex(t, ctx, db, TextFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, TextFieldModelMeta.DBTable)
		if idxs[idxName].Type != "spgist" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		dropAndVerifyGone(t, ctx, db, TextFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_spgist_parameters", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "text_field_model_spgist_fillfactor"
		idx := orm.SpGistIndex([]string{"field"}, orm.WithIndexName(idxName), orm.WithFillfactor(80))
		addAndVerifyIndex(t, ctx, db, TextFieldModelMeta, idx)
		idxs := getIndexes(t, ctx, db, TextFieldModelMeta.DBTable)
		if idxs[idxName].Type != "spgist" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		opts := getIndexOpts(t, ctx, db, TextFieldModelMeta.DBTable, idxName)
		if !reflect.DeepEqual(opts, []string{"fillfactor=80"}) {
			t.Fatalf("options=%v", opts)
		}
		dropAndVerifyGone(t, ctx, db, TextFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_spgist_include", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "scene_spgist_include_setting"
		idx := orm.SpGistIndex([]string{"scene"}, orm.WithIndexName(idxName), orm.WithIndexInclude("setting"))
		addAndVerifyIndex(t, ctx, db, SceneMeta, idx)
		idxs := getIndexes(t, ctx, db, SceneMeta.DBTable)
		if idxs[idxName].Type != "spgist" {
			t.Fatalf("type=%q", idxs[idxName].Type)
		}
		if !reflect.DeepEqual(idxs[idxName].Columns, []string{"scene", "setting"}) {
			t.Fatalf("columns=%v", idxs[idxName].Columns)
		}
		dropAndVerifyGone(t, ctx, db, SceneMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_custom_suffix", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idx := orm.GinIndex([]string{"field"}, orm.WithIndexName("custom_suffix_idx"), orm.WithIndexSuffix("sfx"))
		if idx.EffectiveSuffix() != "sfx" {
			t.Fatalf("suffix=%q", idx.EffectiveSuffix())
		}
		spec, err := orm.IndexSpecFromDef(db.Backend(), CharFieldModelMeta, idx)
		ormtest.AssertNoError(t, err)
		se := db.Backend().SchemaEditor(db).(*postgresql.PostgresSchemaEditor)
		createSQL := se.CreateIndexSQL(CharFieldModelMeta.DBTable, spec)
		if !strings.Contains(createSQL, " USING gin ") {
			t.Fatalf("expected USING gin in %q", createSQL)
		}
	})

	tc.RunCtx("SchemaTests/test_op_class", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "test_op_class"
		idx := orm.IndexExpr(idxName, []orm.Expression{orm.OpClass(orm.Lower("field"), "text_pattern_ops")})
		addAndVerifyIndex(t, ctx, db, TextFieldModelMeta, idx)
		if ops := getOpClasses(t, ctx, db, idxName); !reflect.DeepEqual(ops, []string{"text_pattern_ops"}) {
			t.Fatalf("opclasses=%v", ops)
		}
		dropAndVerifyGone(t, ctx, db, TextFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_op_class_descending_collation", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		collation := "C"
		idxName := "test_op_class_descending_collation"
		expr := orm.Collate(
			orm.NewOrderBy(orm.OpClass(orm.Lower("field"), "text_pattern_ops"), true, orm.WithNullsLast()),
			collation,
		)
		idx := orm.IndexExpr(idxName, []orm.Expression{expr})
		createSQL, _ := addAndVerifyIndex(t, ctx, db, TextFieldModelMeta, idx)
		if !strings.Contains(createSQL, `COLLATE "C"`) {
			t.Fatalf("expected COLLATE \"C\" in %q", createSQL)
		}
		if ops := getOpClasses(t, ctx, db, idxName); !reflect.DeepEqual(ops, []string{"text_pattern_ops"}) {
			t.Fatalf("opclasses=%v", ops)
		}
		idxs := getIndexes(t, ctx, db, TextFieldModelMeta.DBTable)
		if !reflect.DeepEqual(idxs[idxName].Orders, []string{"DESC"}) {
			t.Fatalf("orders=%v", idxs[idxName].Orders)
		}
		dropAndVerifyGone(t, ctx, db, TextFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_op_class_descending_partial", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "test_op_class_descending_partial"
		expr := orm.NewOrderBy(orm.OpClass(orm.Lower("field"), "text_pattern_ops"), true)
		idx := orm.IndexExpr(idxName, []orm.Expression{expr}, orm.WithIndexCondition(orm.Q(orm.KV{"field__contains": "China"})))
		addAndVerifyIndex(t, ctx, db, TextFieldModelMeta, idx)
		if ops := getOpClasses(t, ctx, db, idxName); !reflect.DeepEqual(ops, []string{"text_pattern_ops"}) {
			t.Fatalf("opclasses=%v", ops)
		}
		idxs := getIndexes(t, ctx, db, TextFieldModelMeta.DBTable)
		if !reflect.DeepEqual(idxs[idxName].Orders, []string{"DESC"}) {
			t.Fatalf("orders=%v", idxs[idxName].Orders)
		}
		dropAndVerifyGone(t, ctx, db, TextFieldModelMeta, idxName)
	})

	tc.RunCtx("SchemaTests/test_op_class_descending_partial_tablespace", func(t *testing.T, ctx context.Context, db *conn.DB) {
		requirePostgres(t, db)
		idxName := "test_op_class_descending_partial_tablespace"
		expr := orm.OpClass(orm.NewOrderBy(orm.Lower("field"), true), "text_pattern_ops")
		idx := orm.IndexExpr(idxName, []orm.Expression{expr}, orm.WithIndexCondition(orm.Q(orm.KV{"field__contains": "China"})), orm.WithIndexTablespace("pg_default"))
		createSQL, _ := addAndVerifyIndex(t, ctx, db, TextFieldModelMeta, idx)
		if !strings.Contains(createSQL, `TABLESPACE "pg_default" `) {
			t.Fatalf("expected TABLESPACE in %q", createSQL)
		}
		if ops := getOpClasses(t, ctx, db, idxName); !reflect.DeepEqual(ops, []string{"text_pattern_ops"}) {
			t.Fatalf("opclasses=%v", ops)
		}
		idxs := getIndexes(t, ctx, db, TextFieldModelMeta.DBTable)
		if !reflect.DeepEqual(idxs[idxName].Orders, []string{"DESC"}) {
			t.Fatalf("orders=%v", idxs[idxName].Orders)
		}
		dropAndVerifyGone(t, ctx, db, TextFieldModelMeta, idxName)
	})
}
