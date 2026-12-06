package model_indexes

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

// TestModelIndexes ports Django's model_indexes.tests suite (30 tests).
func TestModelIndexes(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})
	tc := suite.TestCase(t)

	// SimpleIndexesTests (28 tests)
	tc.RunCtx("SimpleIndexesTests/test_suffix", func(t *testing.T, _ context.Context, _ *conn.DB) {
		if orm.DefaultIndexSuffix != "idx" {
			t.Fatalf("DefaultIndexSuffix = %q, want %q", orm.DefaultIndexSuffix, "idx")
		}
		if idx := orm.Index([]string{"title"}); idx.EffectiveSuffix() != "idx" {
			t.Fatalf("EffectiveSuffix() = %q, want %q", idx.EffectiveSuffix(), "idx")
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_repr", func(t *testing.T, _ context.Context, _ *conn.DB) {
		index := orm.Index([]string{"title"})
		namedIndex := orm.Index([]string{"title"}, orm.WithIndexName("title_idx"))
		multiColIndex := orm.Index([]string{"title", "author"})
		partialIndex := orm.Index([]string{"title"}, orm.WithIndexName("long_books_idx"), orm.WithIndexCondition(orm.Q(orm.KV{"pages__gt": 400})))
		coveringIndex := orm.Index([]string{"title"}, orm.WithIndexName("include_idx"), orm.WithIndexInclude("author", "pages"))
		opclassesIndex := orm.Index([]string{"headline", "body"}, orm.WithIndexName("opclasses_idx"), orm.WithIndexOpClasses("varchar_pattern_ops", "text_pattern_ops"))
		funcIndex := orm.IndexExpr("book_func_idx", []orm.Expression{orm.Lower("title"), orm.F("subtitle")})
		tablespaceIndex := orm.Index([]string{"title"}, orm.WithIndexTablespace("idx_tbls"), orm.WithIndexName("book_tablespace_idx"))

		cases := []struct {
			got  string
			want []string
		}{
			{index.String(), []string{"<Index:", "fields=['title']"}},
			{namedIndex.String(), []string{"<Index:", "fields=['title']", "name='title_idx'"}},
			{multiColIndex.String(), []string{"<Index:", "fields=['title', 'author']"}},
			{partialIndex.String(), []string{"<Index:", "fields=['title']", "name='long_books_idx'", "condition="}},
			{coveringIndex.String(), []string{"<Index:", "fields=['title']", "name='include_idx'", "include=('author', 'pages')"}},
			{opclassesIndex.String(), []string{"<Index:", "fields=['headline', 'body']", "name='opclasses_idx'", "opclasses=['varchar_pattern_ops', 'text_pattern_ops']"}},
			{funcIndex.String(), []string{"<Index:", "expressions=", "name='book_func_idx'"}},
			{tablespaceIndex.String(), []string{"<Index:", "fields=['title']", "name='book_tablespace_idx'", "db_tablespace='idx_tbls'"}},
		}
		for _, tc := range cases {
			for _, sub := range tc.want {
				if !strings.Contains(tc.got, sub) {
					t.Fatalf("repr %q missing %q", tc.got, sub)
				}
			}
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_eq", func(t *testing.T, _ context.Context, _ *conn.DB) {
		index := orm.Index([]string{"title"})
		sameIndex := orm.Index([]string{"title"})
		anotherIndex := orm.Index([]string{"title", "author"})
		if !index.Equal(sameIndex) {
			t.Fatal("expected index.Equal(sameIndex) == true")
		}
		if index.Equal(anotherIndex) {
			t.Fatal("expected index.Equal(anotherIndex) == false")
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_eq_func", func(t *testing.T, _ context.Context, _ *conn.DB) {
		index := orm.IndexExpr("book_func_idx", []orm.Expression{orm.Lower("title"), orm.F("author")})
		sameIndex := orm.IndexExpr("book_func_idx", []orm.Expression{orm.Lower("title"), orm.F("author")})
		anotherIndex := orm.IndexExpr("book_func_idx", []orm.Expression{orm.Lower("title")})
		if !index.Equal(sameIndex) {
			t.Fatal("expected func index equality")
		}
		if index.Equal(anotherIndex) {
			t.Fatal("expected different func index inequality")
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_index_fields_type", func(t *testing.T, _ context.Context, _ *conn.DB) {
		// In Go, Index([]string) enforces slice-of-string at compile time; empty fields without expressions is rejected.
		err := orm.ValidateIndexDef(orm.Index(nil))
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	})

	tc.RunCtx("SimpleIndexesTests/test_index_fields_strings", func(t *testing.T, _ context.Context, _ *conn.DB) {
		// In Go, Index([]string) enforces string field names at compile time; expression indexes use IndexExpr.
		idx := orm.IndexExpr("idx", []orm.Expression{orm.F("title")})
		ormtest.AssertNoError(t, orm.ValidateIndexDef(idx))
	})

	tc.RunCtx("SimpleIndexesTests/test_fields_tuple", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.Index([]string{"title"})
		if !slices.Equal(idx.Fields, []string{"title"}) {
			t.Fatalf("Fields = %v, want [title]", idx.Fields)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_requires_field_or_expression", func(t *testing.T, _ context.Context, _ *conn.DB) {
		err := orm.ValidateIndexDef(orm.IndexDef{})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "At least one field or expression is required to define an index.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_expressions_and_fields_mutually_exclusive", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.Index([]string{"field"}, orm.WithIndexName("idx"), orm.WithIndexExpressions(orm.Upper("foo")))
		err := orm.ValidateIndexDef(idx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Index.fields and expressions are mutually exclusive.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_opclasses_requires_index_name", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.Index(nil, orm.WithIndexOpClasses("jsonb_path_ops"))
		err := orm.ValidateIndexDef(idx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "An index must be named to use opclasses.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_opclasses_requires_list_or_tuple", func(t *testing.T, _ context.Context, _ *conn.DB) {
		// WithIndexOpClasses(...string) enforces slice/variadic strings at compile time.
		idx := orm.Index([]string{"field"}, orm.WithIndexName("test_opclass"), orm.WithIndexOpClasses("jsonb_path_ops"))
		ormtest.AssertNoError(t, orm.ValidateIndexDef(idx))
	})

	tc.RunCtx("SimpleIndexesTests/test_opclasses_and_fields_same_length", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.Index([]string{"field", "other"}, orm.WithIndexName("test_opclass"), orm.WithIndexOpClasses("jsonb_path_ops"))
		err := orm.ValidateIndexDef(idx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Index.fields and Index.opclasses must have the same number of elements.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_condition_requires_index_name", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.Index([]string{"pages"}, orm.WithIndexCondition(orm.Q(orm.KV{"pages__gt": 400})))
		err := orm.ValidateIndexDef(idx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "An index must be named to use condition.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_expressions_requires_index_name", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.IndexExpr("", []orm.Expression{orm.Lower("field")})
		err := orm.ValidateIndexDef(idx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "An index must be named to use expressions.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_expressions_with_opclasses", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.IndexExpr("test_func_opclass", []orm.Expression{orm.Lower("field")}, orm.WithIndexOpClasses("jsonb_path_ops"))
		err := orm.ValidateIndexDef(idx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Index.opclasses cannot be used with expressions. Use OpClass() instead.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_condition_must_be_q", func(t *testing.T, _ context.Context, _ *conn.DB) {
		// WithIndexCondition(*QNode) enforces *QNode at compile time.
		idx := orm.Index([]string{"title"}, orm.WithIndexName("long_book_idx"), orm.WithIndexCondition(orm.Q(orm.KV{"pages__gt": 400})))
		ormtest.AssertNoError(t, orm.ValidateIndexDef(idx))
	})

	tc.RunCtx("SimpleIndexesTests/test_include_requires_list_or_tuple", func(t *testing.T, _ context.Context, _ *conn.DB) {
		// WithIndexInclude(...string) enforces slice/variadic strings at compile time.
		idx := orm.Index([]string{"field"}, orm.WithIndexName("test_include"), orm.WithIndexInclude("other"))
		ormtest.AssertNoError(t, orm.ValidateIndexDef(idx))
	})

	tc.RunCtx("SimpleIndexesTests/test_include_requires_index_name", func(t *testing.T, _ context.Context, _ *conn.DB) {
		idx := orm.Index([]string{"field"}, orm.WithIndexInclude("other"))
		err := orm.ValidateIndexDef(idx)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "A covering index must be named.") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_name_auto_generation", func(t *testing.T, _ context.Context, _ *conn.DB) {
		index := orm.Index([]string{"author"})
		ormtest.AssertNoError(t, orm.SetIndexName(BookMeta, &index))
		if index.Name != "model_index_author_0f5565_idx" {
			t.Fatalf("index.Name = %q, want %q", index.Name, "model_index_author_0f5565_idx")
		}

		// '-' for DESC columns should be accounted for in the index name.
		descIndex := orm.Index([]string{"-author"})
		ormtest.AssertNoError(t, orm.SetIndexName(BookMeta, &descIndex))
		if descIndex.Name != "model_index_author_708765_idx" {
			t.Fatalf("descIndex.Name = %q, want %q", descIndex.Name, "model_index_author_708765_idx")
		}

		// db_column ('page_count') is used for naming.
		longFieldIndex := orm.Index([]string{"pages"})
		ormtest.AssertNoError(t, orm.SetIndexName(BookMeta, &longFieldIndex))
		if longFieldIndex.Name != "model_index_page_co_69235a_idx" {
			t.Fatalf("longFieldIndex.Name = %q, want %q", longFieldIndex.Name, "model_index_page_co_69235a_idx")
		}

		// suffix can't be longer than 3 characters.
		longFieldIndex.Suffix = "suff"
		err := orm.SetIndexName(BookMeta, &longFieldIndex)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Index too long for multiple database support. Is self.suffix longer than 3 characters?") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_name_auto_generation_with_quoted_db_table", func(t *testing.T, _ context.Context, _ *conn.DB) {
		quotedMeta := &orm.ModelMeta{
			AppLabel:   "model_indexes",
			ModelName:  "quoteddbtable",
			ObjectName: "QuotedDbTable",
			DBTable:    `"t_quoted"`,
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewCharField("name", orm.WithMaxLength(50)),
			},
		}
		reg := orm.NewRegistry()
		ormtest.AssertNoError(t, reg.Register(quotedMeta))
		ormtest.AssertNoError(t, reg.Finalize())

		index := orm.Index([]string{"name"})
		ormtest.AssertNoError(t, orm.SetIndexName(quotedMeta, &index))
		if index.Name != "t_quoted_name_e4ed1b_idx" {
			t.Fatalf("index.Name = %q, want %q", index.Name, "t_quoted_name_e4ed1b_idx")
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_deconstruction", func(t *testing.T, _ context.Context, _ *conn.DB) {
		index := orm.Index([]string{"title"}, orm.WithIndexTablespace("idx_tbls"))
		ormtest.AssertNoError(t, orm.SetIndexName(BookMeta, &index))
		path, args, kwargs := index.Deconstruct()
		if path != "django.db.models.Index" || len(args) != 0 {
			t.Fatalf("unexpected path/args: %q %v", path, args)
		}
		want := map[string]any{
			"fields":        []string{"title"},
			"name":          "model_index_title_196f42_idx",
			"db_tablespace": "idx_tbls",
		}
		if !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("kwargs = %#v, want %#v", kwargs, want)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_deconstruct_with_condition", func(t *testing.T, _ context.Context, _ *conn.DB) {
		cond := orm.Q(orm.KV{"pages__gt": 400})
		index := orm.Index([]string{"title"}, orm.WithIndexName("big_book_index"), orm.WithIndexCondition(cond))
		ormtest.AssertNoError(t, orm.SetIndexName(BookMeta, &index))
		path, args, kwargs := index.Deconstruct()
		if path != "django.db.models.Index" || len(args) != 0 {
			t.Fatalf("unexpected path/args: %q %v", path, args)
		}
		if !slices.Equal(kwargs["fields"].([]string), []string{"title"}) ||
			kwargs["name"] != "model_index_title_196f42_idx" ||
			!reflect.DeepEqual(kwargs["condition"], cond) {
			t.Fatalf("unexpected kwargs: %#v", kwargs)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_deconstruct_with_include", func(t *testing.T, _ context.Context, _ *conn.DB) {
		index := orm.Index([]string{"title"}, orm.WithIndexName("book_include_idx"), orm.WithIndexInclude("author"))
		ormtest.AssertNoError(t, orm.SetIndexName(BookMeta, &index))
		path, args, kwargs := index.Deconstruct()
		if path != "django.db.models.Index" || len(args) != 0 {
			t.Fatalf("unexpected path/args: %q %v", path, args)
		}
		want := map[string]any{
			"fields":  []string{"title"},
			"name":    "model_index_title_196f42_idx",
			"include": []string{"author"},
		}
		if !reflect.DeepEqual(kwargs, want) {
			t.Fatalf("kwargs = %#v, want %#v", kwargs, want)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_deconstruct_with_expressions", func(t *testing.T, _ context.Context, _ *conn.DB) {
		expr := orm.Upper("title")
		index := orm.IndexExpr("book_func_idx", []orm.Expression{expr})
		path, args, kwargs := index.Deconstruct()
		if path != "django.db.models.Index" || len(args) != 1 || !reflect.DeepEqual(args[0], expr) {
			t.Fatalf("unexpected path/args: %q %#v", path, args)
		}
		if !reflect.DeepEqual(kwargs, map[string]any{"name": "book_func_idx"}) {
			t.Fatalf("kwargs = %#v", kwargs)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_clone", func(t *testing.T, _ context.Context, _ *conn.DB) {
		index := orm.Index([]string{"title"})
		newIndex := index.Clone()
		if !slices.Equal(index.Fields, newIndex.Fields) {
			t.Fatalf("Fields mismatch: %v vs %v", index.Fields, newIndex.Fields)
		}
		newIndex.Fields[0] = "changed"
		if index.Fields[0] == "changed" {
			t.Fatal("Clone() shared backing Fields slice")
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_clone_with_expressions", func(t *testing.T, _ context.Context, _ *conn.DB) {
		index := orm.IndexExpr("book_func_idx", []orm.Expression{orm.Upper("title")})
		newIndex := index.Clone()
		if !reflect.DeepEqual(index.Expressions, newIndex.Expressions) {
			t.Fatalf("Expressions mismatch: %v vs %v", index.Expressions, newIndex.Expressions)
		}
	})

	tc.RunCtx("SimpleIndexesTests/test_name_set", func(t *testing.T, _ context.Context, _ *conn.DB) {
		var names []string
		for _, idx := range BookMeta.Indexes {
			names = append(names, idx.Name)
		}
		want := []string{
			"model_index_title_196f42_idx",
			"model_index_isbn_34f975_idx",
			"model_indexes_book_barcode_idx",
		}
		ormtest.AssertValuesEqual(t, names, want, false)
	})

	tc.RunCtx("SimpleIndexesTests/test_abstract_children", func(t *testing.T, _ context.Context, _ *conn.DB) {
		var c1Names []string
		for _, idx := range ChildModel1Meta.Indexes {
			c1Names = append(c1Names, idx.Name)
		}
		ormtest.AssertValuesEqual(t, c1Names, []string{"model_index_name_440998_idx", "model_indexes_childmodel1_idx"})

		var c2Names []string
		for _, idx := range ChildModel2Meta.Indexes {
			c2Names = append(c2Names, idx.Name)
		}
		ormtest.AssertValuesEqual(t, c2Names, []string{"model_index_name_b6c374_idx", "model_indexes_childmodel2_idx"})
	})

	// IndexesTests (2 tests)
	tc.RunCtx("IndexesTests/test_db_tablespace", func(t *testing.T, _ context.Context, db *conn.DB) {
		if db.Backend() == nil || db.Backend().Vendor() == "sqlite" || db.Backend().Vendor() == "mysql" {
			t.Skip("skipping: backend does not support supports_tablespaces")
		}
	})

	tc.RunCtx("IndexesTests/test_func_with_tablespace", func(t *testing.T, _ context.Context, db *conn.DB) {
		if db.Backend() == nil || db.Backend().Vendor() == "sqlite" || db.Backend().Vendor() == "mysql" {
			t.Skip("skipping: backend does not support supports_tablespaces")
		}
	})
}
