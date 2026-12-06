package model_options

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type MyBigAutoField struct {
	*orm.BigAutoField
}

func newMyBigAutoField(name string) orm.Field {
	return &MyBigAutoField{
		BigAutoField: orm.NewBigAutoField(name, orm.WithPrimaryKey(), orm.WithAutoCreated(), orm.WithBlank(), orm.WithUnique()),
	}
}

func strPtr(s string) *string { return &s }

func TestDefaultPK(t *testing.T) {
	t.Run("TestDefaultPK/test_default_auto_field_setting_nonexistent", func(t *testing.T) {
		_, err := orm.ResolveDefaultAutoField("", nil, strPtr("django.db.models.NonexistentAutoField"), nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		want := "DEFAULT_AUTO_FIELD refers to the module 'django.db.models.NonexistentAutoField' that could not be imported."
		if err.Error() != want {
			t.Fatalf("got %q, want %q", err.Error(), want)
		}
	})

	t.Run("TestDefaultPK/test_app_default_auto_field_nonexistent", func(t *testing.T) {
		_, err := orm.ResolveDefaultAutoField("model_options.apps.ModelPKNonexistentConfig", strPtr("django.db.models.NonexistentAutoField"), nil, nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		want := "model_options.apps.ModelPKNonexistentConfig.default_auto_field refers to the module 'django.db.models.NonexistentAutoField' that could not be imported."
		if err.Error() != want {
			t.Fatalf("got %q, want %q", err.Error(), want)
		}
	})

	t.Run("TestDefaultPK/test_default_auto_field_setting_non_auto", func(t *testing.T) {
		_, err := orm.ResolveDefaultAutoField("", nil, strPtr("django.db.models.TextField"), nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		want := "Primary key 'django.db.models.TextField' referred by DEFAULT_AUTO_FIELD must subclass AutoField."
		if err.Error() != want {
			t.Fatalf("got %q, want %q", err.Error(), want)
		}
	})

	t.Run("TestDefaultPK/test_app_default_auto_field_non_auto", func(t *testing.T) {
		_, err := orm.ResolveDefaultAutoField("model_options.apps.ModelPKNonAutoConfig", strPtr("django.db.models.TextField"), nil, nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		want := "Primary key 'django.db.models.TextField' referred by model_options.apps.ModelPKNonAutoConfig.default_auto_field must subclass AutoField."
		if err.Error() != want {
			t.Fatalf("got %q, want %q", err.Error(), want)
		}
	})

	t.Run("TestDefaultPK/test_default_auto_field_setting_none", func(t *testing.T) {
		_, err := orm.ResolveDefaultAutoField("", nil, strPtr(""), nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		want := "DEFAULT_AUTO_FIELD must not be empty."
		if err.Error() != want {
			t.Fatalf("got %q, want %q", err.Error(), want)
		}
	})

	t.Run("TestDefaultPK/test_app_default_auto_field_none", func(t *testing.T) {
		_, err := orm.ResolveDefaultAutoField("model_options.apps.ModelPKNoneConfig", strPtr(""), nil, nil)
		ormtest.AssertErrorIs(t, err, dberr.ErrImproperlyConfigured)
		want := "model_options.apps.ModelPKNoneConfig.default_auto_field must not be empty."
		if err.Error() != want {
			t.Fatalf("got %q, want %q", err.Error(), want)
		}
	})

	t.Run("TestDefaultPK/test_default_auto_field_setting", func(t *testing.T) {
		fn, err := orm.ResolveDefaultAutoField("model_options.apps.ModelDefaultPKConfig", nil, strPtr("django.db.models.SmallAutoField"), nil)
		ormtest.AssertNoError(t, err)
		pk := fn("id")
		if _, ok := pk.(*orm.SmallAutoField); !ok {
			t.Fatalf("got %T, want *orm.SmallAutoField", pk)
		}
	})

	t.Run("TestDefaultPK/test_default_auto_field_setting_bigautofield_subclass", func(t *testing.T) {
		fn, err := orm.ResolveDefaultAutoField("", nil, strPtr("model_options.test_default_pk.MyBigAutoField"), map[string]func(string) orm.Field{
			"model_options.test_default_pk.MyBigAutoField": newMyBigAutoField,
		})
		ormtest.AssertNoError(t, err)
		pk := fn("id")
		if _, ok := pk.(*MyBigAutoField); !ok {
			t.Fatalf("got %T, want *MyBigAutoField", pk)
		}
	})

	t.Run("TestDefaultPK/test_app_default_auto_field", func(t *testing.T) {
		fn, err := orm.ResolveDefaultAutoField("model_options.apps.ModelPKConfig", strPtr("django.db.models.SmallAutoField"), strPtr("django.db.models.AutoField"), nil)
		ormtest.AssertNoError(t, err)
		pk := fn("id")
		if _, ok := pk.(*orm.SmallAutoField); !ok {
			t.Fatalf("got %T, want *orm.SmallAutoField", pk)
		}
	})

	t.Run("TestDefaultPK/test_m2m_default_auto_field_setting", func(t *testing.T) {
		fn, err := orm.ResolveDefaultAutoField("model_options.apps.ModelDefaultPKConfig", nil, strPtr("django.db.models.SmallAutoField"), nil)
		ormtest.AssertNoError(t, err)
		reg := orm.NewRegistry()
		reg.Config = &orm.Config{DefaultAutoFieldFactory: fn}
		m := &orm.ModelMeta{
			AppLabel:    "model_options",
			ModelName:   "m2mmodel",
			ObjectName:  "M2MModel",
			LocalFields: []orm.Field{fn("id")},
			ManyToMany:  []*orm.ManyToManyField{orm.NewManyToManyField("m2m", "model_options.M2MModel")},
		}
		ormtest.AssertNoError(t, reg.Register(m))
		ormtest.AssertNoError(t, reg.Finalize())
		m2mPK := m.ManyToMany[0].Through.PK
		if _, ok := m2mPK.(*orm.SmallAutoField); !ok {
			t.Fatalf("got %T, want *orm.SmallAutoField", m2mPK)
		}
	})

	t.Run("TestDefaultPK/test_m2m_app_default_auto_field", func(t *testing.T) {
		fn, err := orm.ResolveDefaultAutoField("model_options.apps.ModelPKConfig", strPtr("django.db.models.SmallAutoField"), strPtr("django.db.models.AutoField"), nil)
		ormtest.AssertNoError(t, err)
		reg := orm.NewRegistry()
		reg.Config = &orm.Config{DefaultAutoFieldFactory: fn}
		m := &orm.ModelMeta{
			AppLabel:    "model_options",
			ModelName:   "m2mmodel",
			ObjectName:  "M2MModel",
			LocalFields: []orm.Field{fn("id")},
			ManyToMany:  []*orm.ManyToManyField{orm.NewManyToManyField("m2m", "model_options.M2MModel")},
		}
		ormtest.AssertNoError(t, reg.Register(m))
		ormtest.AssertNoError(t, reg.Finalize())
		m2mPK := m.ManyToMany[0].Through.PK
		if _, ok := m2mPK.(*orm.SmallAutoField); !ok {
			t.Fatalf("got %T, want *orm.SmallAutoField", m2mPK)
		}
	})
}

func TestDefaultRelatedNameTests(t *testing.T) {
	authorMeta := &orm.ModelMeta{
		AppLabel:   "model_options",
		ModelName:  "author",
		ObjectName: "Author",
		DBTable:    "model_options_author",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("first_name", orm.WithMaxLength(128)),
			orm.NewCharField("last_name", orm.WithMaxLength(128)),
		},
	}
	authorMeta.New = func() orm.Model { return orm.NewDynamicModel(authorMeta) }

	editorMeta := &orm.ModelMeta{
		AppLabel:   "model_options",
		ModelName:  "editor",
		ObjectName: "Editor",
		DBTable:    "model_options_editor",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("name", orm.WithMaxLength(128)),
			orm.NewForeignKey("bestselling_author", "model_options.Author", orm.WithOnDelete(types.CASCADE)),
		},
	}
	editorMeta.New = func() orm.Model { return orm.NewDynamicModel(editorMeta) }

	bookMeta := &orm.ModelMeta{
		AppLabel:           "model_options",
		ModelName:          "book",
		ObjectName:         "Book",
		DBTable:            "model_options_book",
		Managed:            true,
		ManagedSet:         true,
		DefaultRelatedName: "books",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("title", orm.WithMaxLength(128)),
			orm.NewForeignKey("editor", "model_options.Editor", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("edited_books")),
		},
		ManyToMany: []*orm.ManyToManyField{
			orm.NewManyToManyField("authors", "model_options.Author", orm.WithSymmetrical(false)),
		},
	}
	bookMeta.New = func() orm.Model { return orm.NewDynamicModel(bookMeta) }

	bookStoreMeta := &orm.ModelMeta{
		AppLabel:           "model_options",
		ModelName:          "bookstore",
		ObjectName:         "BookStore",
		DBTable:            "model_options_bookstore",
		Managed:            true,
		ManagedSet:         true,
		DefaultRelatedName: "%(app_label)s_%(model_name)ss",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("name", orm.WithMaxLength(128)),
			orm.NewCharField("address", orm.WithMaxLength(128)),
		},
		ManyToMany: []*orm.ManyToManyField{
			orm.NewManyToManyField("available_books", "model_options.Book", orm.WithSymmetrical(false)),
		},
	}
	bookStoreMeta.New = func() orm.Model { return orm.NewDynamicModel(bookStoreMeta) }

	editorStoreMeta := &orm.ModelMeta{
		AppLabel:           "model_options",
		ModelName:          "editorstore",
		ObjectName:         "EditorStore",
		DBTable:            "model_options_editorstore",
		Managed:            true,
		ManagedSet:         true,
		DefaultRelatedName: "editor_stores",
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("name", orm.WithMaxLength(128)),
			orm.NewCharField("address", orm.WithMaxLength(128)),
			orm.NewForeignKey("editor", "model_options.Editor", orm.WithOnDelete(types.CASCADE)),
		},
		ManyToMany: []*orm.ManyToManyField{
			orm.NewManyToManyField("available_books", "model_options.Book", orm.WithSymmetrical(false)),
		},
	}
	editorStoreMeta.New = func() orm.Model { return orm.NewDynamicModel(editorStoreMeta) }

	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{authorMeta, editorMeta, bookMeta, bookStoreMeta, editorStoreMeta},
	})

	setupData := func(t *testing.T, tc *ormtest.TestCase) (orm.Model, orm.Model, orm.Model) {
		t.Helper()
		ctx := tc.Ctx()
		db := tc.DB()
		author, err := orm.NewManager[orm.Model](db, authorMeta).Create(ctx, orm.KV{"first_name": "Dave", "last_name": "Loper"})
		ormtest.AssertNoError(t, err)
		editor, err := orm.NewManager[orm.Model](db, editorMeta).Create(ctx, orm.KV{"name": "Test Editions", "bestselling_author": author})
		ormtest.AssertNoError(t, err)
		book, err := orm.NewManager[orm.Model](db, bookMeta).Create(ctx, orm.KV{"title": "Test Book", "editor": editor})
		ormtest.AssertNoError(t, err)
		m2m := bookMeta.ManyToMany[0]
		rel, err := orm.NewManyRelatedManager(db, book, m2m)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, rel.Add(ctx, author))
		return author, editor, book
	}

	suite.RunTestCase("DefaultRelatedNameTests/test_no_default_related_name", func(t *testing.T, tc *ormtest.TestCase) {
		author, editor, _ := setupData(t, tc)
		rel, err := orm.NewRelatedManagerByName(tc.DB(), author, "editor_set")
		ormtest.AssertNoError(t, err)
		got, err := rel.All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []orm.Model{editor})
	})

	suite.RunTestCase("DefaultRelatedNameTests/test_default_related_name", func(t *testing.T, tc *ormtest.TestCase) {
		author, _, book := setupData(t, tc)
		rel, err := orm.NewM2MManager(tc.DB(), author, "books")
		ormtest.AssertNoError(t, err)
		got, err := rel.All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []orm.Model{book})
	})

	suite.RunTestCase("DefaultRelatedNameTests/test_default_related_name_in_queryset_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		author, _, book := setupData(t, tc)
		got, err := orm.NewManager[orm.Model](tc.DB(), authorMeta).Get(tc.Ctx(), orm.KV{"books": book})
		ormtest.AssertNoError(t, err)
		if !orm.Equal(got, author) {
			t.Fatalf("got %v, want %v", got, author)
		}
	})

	suite.RunTestCase("DefaultRelatedNameTests/test_model_name_not_available_in_queryset_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		_, _, book := setupData(t, tc)
		_, err := orm.NewManager[orm.Model](tc.DB(), authorMeta).Get(tc.Ctx(), orm.KV{"book": book})
		ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
		if !strings.Contains(err.Error(), "Cannot resolve keyword 'book' into field.") {
			t.Fatalf("got %q", err.Error())
		}
	})

	suite.RunTestCase("DefaultRelatedNameTests/test_related_name_overrides_default_related_name", func(t *testing.T, tc *ormtest.TestCase) {
		_, editor, book := setupData(t, tc)
		rel, err := orm.NewRelatedManagerByName(tc.DB(), editor, "edited_books")
		ormtest.AssertNoError(t, err)
		got, err := rel.All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []orm.Model{book})
	})

	suite.RunTestCase("DefaultRelatedNameTests/test_inheritance", func(t *testing.T, tc *ormtest.TestCase) {
		_, _, book := setupData(t, tc)
		rel, err := orm.NewM2MManager(tc.DB(), book, "model_options_bookstores")
		ormtest.AssertNoError(t, err)
		got, err := rel.All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []orm.Model{})
	})

	suite.RunTestCase("DefaultRelatedNameTests/test_inheritance_with_overridden_default_related_name", func(t *testing.T, tc *ormtest.TestCase) {
		_, _, book := setupData(t, tc)
		rel, err := orm.NewM2MManager(tc.DB(), book, "editor_stores")
		ormtest.AssertNoError(t, err)
		got, err := rel.All().Fetch(tc.Ctx())
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, got, []orm.Model{})
	})
}

func TestTablespacesTests(t *testing.T) {
	scientistRefMeta := &orm.ModelMeta{
		AppLabel:   "model_options",
		ModelName:  "scientistref",
		ObjectName: "ScientistRef",
		DBTable:    "model_options_scientistref",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("name", orm.WithMaxLength(50)),
		},
	}
	articleRefMeta := &orm.ModelMeta{
		AppLabel:   "model_options",
		ModelName:  "articleref",
		ObjectName: "ArticleRef",
		DBTable:    "model_options_articleref",
		Managed:    true,
		ManagedSet: true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("title", orm.WithMaxLength(50), orm.WithUnique()),
			orm.NewCharField("code", orm.WithMaxLength(50), orm.WithUnique()),
		},
		ManyToMany: []*orm.ManyToManyField{
			orm.NewManyToManyField("authors", "model_options.ScientistRef", orm.WithRelatedName("articles_written_set")),
			orm.NewManyToManyField("reviewers", "model_options.ScientistRef", orm.WithRelatedName("articles_reviewed_set")),
		},
	}
	scientistMeta := &orm.ModelMeta{
		AppLabel:     "model_options",
		ModelName:    "scientist",
		ObjectName:   "Scientist",
		DBTable:      "model_options_scientistref",
		DBTablespace: "tbl_tbsp",
		Managed:      false,
		ManagedSet:   true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("name", orm.WithMaxLength(50)),
		},
	}
	articleMeta := &orm.ModelMeta{
		AppLabel:     "model_options",
		ModelName:    "article",
		ObjectName:   "Article",
		DBTable:      "model_options_articleref",
		DBTablespace: "tbl_tbsp",
		Managed:      false,
		ManagedSet:   true,
		LocalFields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			orm.NewCharField("title", orm.WithMaxLength(50), orm.WithUnique()),
			orm.NewCharField("code", orm.WithMaxLength(50), orm.WithUnique(), orm.WithDBTablespace("idx_tbsp")),
		},
		ManyToMany: []*orm.ManyToManyField{
			orm.NewManyToManyField("authors", "model_options.Scientist", orm.WithRelatedName("articles_written_set"), orm.WithM2MDBTable("model_options_articleref_authors")),
			orm.NewManyToManyField("reviewers", "model_options.Scientist", orm.WithRelatedName("articles_reviewed_set"), orm.WithM2MDBTable("model_options_articleref_reviewers"), orm.WithRelFieldOption(orm.WithDBTablespace("idx_tbsp"))),
		},
	}

	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{scientistRefMeta, articleRefMeta, scientistMeta, articleMeta},
	})

	sqlForTable := func(t *testing.T, tc *ormtest.TestCase, m *orm.ModelMeta) string {
		t.Helper()
		stmts, err := orm.CollectCreateTableSQL(context.Background(), tc.Registry(), tc.DB().Backend(), m)
		ormtest.AssertNoError(t, err)
		if len(stmts) == 0 {
			return ""
		}
		return stmts[0]
	}

	sqlForIndexes := func(t *testing.T, tc *ormtest.TestCase, m *orm.ModelMeta) string {
		t.Helper()
		stmts, err := orm.CollectCreateTableSQL(context.Background(), tc.Registry(), tc.DB().Backend(), m)
		ormtest.AssertNoError(t, err)
		if len(stmts) <= 1 {
			return ""
		}
		return strings.Join(stmts[1:], "\n")
	}

	assertNumContains := func(t *testing.T, haystack, needle string, want int) {
		t.Helper()
		got := strings.Count(haystack, needle)
		if got != want {
			t.Fatalf("Found %d instances of %q, expected %d in:\n%s", got, needle, want, haystack)
		}
	}

	suite.RunTestCase("TablespacesTests/test_tablespace_for_model", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTablespaces() {
			t.Skip("backend does not support tablespaces")
		}
		sql := strings.ToLower(sqlForTable(t, tc, scientistMeta))
		assertNumContains(t, sql, "tbl_tbsp", 2)
	})

	suite.RunTestCase("TablespacesTests/test_tablespace_ignored_for_model", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().SupportsTablespaces() {
			t.Skip("backend supports tablespaces")
		}
		s1 := sqlForTable(t, tc, scientistMeta)
		s2 := sqlForTable(t, tc, scientistRefMeta)
		if s1 != s2 {
			t.Fatalf("expected equal SQL when tablespaces unsupported:\n%s\n!=\n%s", s1, s2)
		}
	})

	suite.RunTestCase("TablespacesTests/test_tablespace_for_indexed_field", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTablespaces() {
			t.Skip("backend does not support tablespaces")
		}
		sql := strings.ToLower(sqlForTable(t, tc, articleMeta))
		assertNumContains(t, sql, "tbl_tbsp", 3)
		assertNumContains(t, sql, "idx_tbsp", 1)
	})

	suite.RunTestCase("TablespacesTests/test_tablespace_ignored_for_indexed_field", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Features().SupportsTablespaces() {
			t.Skip("backend supports tablespaces")
		}
		s1 := sqlForTable(t, tc, articleMeta)
		s2 := sqlForTable(t, tc, articleRefMeta)
		if s1 != s2 {
			t.Fatalf("expected equal SQL when tablespaces unsupported:\n%s\n!=\n%s", s1, s2)
		}
	})

	suite.RunTestCase("TablespacesTests/test_tablespace_for_many_to_many_field", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsTablespaces() {
			t.Skip("backend does not support tablespaces")
		}
		authorsThrough := articleMeta.ManyToMany[0].Through
		authorsTableSQL := strings.ToLower(sqlForTable(t, tc, authorsThrough))
		assertNumContains(t, authorsTableSQL, "tbl_tbsp", 2)
		assertNumContains(t, authorsTableSQL, "idx_tbsp", 0)

		authorsIdxSQL := strings.ToLower(sqlForIndexes(t, tc, authorsThrough))
		assertNumContains(t, authorsIdxSQL, "tbl_tbsp", 2)
		assertNumContains(t, authorsIdxSQL, "idx_tbsp", 0)

		reviewersThrough := articleMeta.ManyToMany[1].Through
		reviewersTableSQL := strings.ToLower(sqlForTable(t, tc, reviewersThrough))
		assertNumContains(t, reviewersTableSQL, "tbl_tbsp", 2)
		assertNumContains(t, reviewersTableSQL, "idx_tbsp", 0)

		reviewersIdxSQL := strings.ToLower(sqlForIndexes(t, tc, reviewersThrough))
		assertNumContains(t, reviewersIdxSQL, "tbl_tbsp", 0)
		assertNumContains(t, reviewersIdxSQL, "idx_tbsp", 2)
	})
}
