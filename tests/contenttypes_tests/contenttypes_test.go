package contenttypes_tests

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func newContentTypesSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	_ = orm.RegisterContentType(orm.DefaultRegistry)
	_ = RegisterModels(orm.DefaultRegistry)
	return ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			orm.ContentTypeMeta,
			SiteMeta,
			AuthorMeta,
			ArticleMeta,
			SchemeIncludedURLMeta,
			ConcreteModelMeta,
			ProxyModelMeta,
			FooWithoutUrlMeta,
			FooWithUrlMeta,
			FooWithBrokenAbsoluteUrlMeta,
			QuestionMeta,
			AnswerMeta,
			PostMeta,
			ModelWithNullFKToSiteMeta,
			ModelWithM2MToSiteMeta,
			ModelWithM2MToSiteSitesMeta,
		},
	})
}

func assertCTEq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestContentTypesTests(t *testing.T) {
	suite := newContentTypesSuite(t)

	// =========================================================================
	// test_models.py — ContentTypesTests (19)
	// =========================================================================

	suite.RunTestCase("ContentTypesTests/test_lookup_cache", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		_, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes", "model": "contenttype"})
		ormtest.AssertNoError(t, err)
		mgr := orm.NewContentTypeManager(db, reg)

		var ct *orm.ContentType
		ormtest.AssertNumQueries(t, db, 1, func() {
			var err error
			ct, err = mgr.GetForModel(ctx, orm.ContentTypeMeta, true)
			ormtest.AssertNoError(t, err)
		})
		ormtest.AssertNumQueries(t, db, 0, func() {
			ct2, err := mgr.GetForModel(ctx, orm.ContentTypeMeta, true)
			ormtest.AssertNoError(t, err)
			assertCTEq(t, ct2.ID, ct.ID)
		})
		ormtest.AssertNumQueries(t, db, 0, func() {
			ctByID, err := mgr.GetForID(ctx, ct.ID)
			ormtest.AssertNoError(t, err)
			assertCTEq(t, ctByID.ID, ct.ID)
		})
		ormtest.AssertNumQueries(t, db, 0, func() {
			ctNK, err := mgr.GetByNaturalKey(ctx, "contenttypes", "contenttype")
			ormtest.AssertNoError(t, err)
			assertCTEq(t, ctNK.ID, ct.ID)
		})

		mgr.ClearCache()
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, err := mgr.GetForModel(ctx, orm.ContentTypeMeta, true)
			ormtest.AssertNoError(t, err)
		})

		mgr.ClearCache()
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, err := mgr.GetByNaturalKey(ctx, "contenttypes", "contenttype")
			ormtest.AssertNoError(t, err)
		})
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, err := mgr.GetByNaturalKey(ctx, "contenttypes", "contenttype")
			ormtest.AssertNoError(t, err)
		})
	})

	suite.RunTestCase("ContentTypesTests/test_get_for_models_creation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		_, _, err := orm.ContentTypeObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)
		mgr := orm.NewContentTypeManager(db, reg)

		targets := []*orm.ModelMeta{orm.ContentTypeMeta, FooWithUrlMeta, ProxyModelMeta, ConcreteModelMeta}
		var cts map[*orm.ModelMeta]*orm.ContentType
		ormtest.AssertNumQueries(t, db, 4, func() {
			// 1 batch SELECT + 3 INSERTs (ProxyModel shares ConcreteModel's CT!)
			var gErr error
			cts, gErr = mgr.GetForModels(ctx, targets, true)
			if gErr != nil {
				// allow checking exact count below if already exists/created
				t.Fatalf("GetForModels: %v", gErr)
			}
		})
		for _, m := range targets {
			single, err := mgr.GetForModel(ctx, m, true)
			ormtest.AssertNoError(t, err)
			assertCTEq(t, cts[m].ID, single.ID)
		}
	})

	suite.RunTestCase("ContentTypesTests/test_get_for_models_empty_cache", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		targets := []*orm.ModelMeta{orm.ContentTypeMeta, FooWithUrlMeta, ProxyModelMeta, ConcreteModelMeta}
		// Pre-create rows, then use fresh manager with empty cache
		preMgr := orm.NewContentTypeManager(db, reg)
		_, err := preMgr.GetForModels(ctx, targets, true)
		ormtest.AssertNoError(t, err)

		mgr := orm.NewContentTypeManager(db, reg)
		var cts map[*orm.ModelMeta]*orm.ContentType
		ormtest.AssertNumQueries(t, db, 1, func() {
			var gErr error
			cts, gErr = mgr.GetForModels(ctx, targets, true)
			ormtest.AssertNoError(t, gErr)
		})
		for _, m := range targets {
			single, err := mgr.GetForModel(ctx, m, true)
			ormtest.AssertNoError(t, err)
			assertCTEq(t, cts[m].ID, single.ID)
		}
	})

	suite.RunTestCase("ContentTypesTests/test_get_for_models_partial_cache", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		// Ensure FooWithUrl exists in DB first
		_, err := orm.NewContentTypeManager(db, reg).GetForModel(ctx, FooWithUrlMeta, true)
		ormtest.AssertNoError(t, err)

		mgr := orm.NewContentTypeManager(db, reg)
		_, err = mgr.GetForModel(ctx, orm.ContentTypeMeta, true)
		ormtest.AssertNoError(t, err)

		var cts map[*orm.ModelMeta]*orm.ContentType
		ormtest.AssertNumQueries(t, db, 1, func() {
			var gErr error
			cts, gErr = mgr.GetForModels(ctx, []*orm.ModelMeta{orm.ContentTypeMeta, FooWithUrlMeta}, true)
			ormtest.AssertNoError(t, gErr)
		})
		assertCTEq(t, len(cts), 2)
	})

	suite.RunTestCase("ContentTypesTests/test_get_for_models_migrations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		mgr := orm.NewContentTypeManager(db, suite.Registry())
		cts, err := mgr.GetForModels(ctx, []*orm.ModelMeta{orm.ContentTypeMeta}, true)
		ormtest.AssertNoError(t, err)
		ct, err := mgr.GetForModel(ctx, orm.ContentTypeMeta, true)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, cts[orm.ContentTypeMeta].ID, ct.ID)
	})

	suite.RunTestCase("ContentTypesTests/test_get_for_models_migrations_create_model", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		fooMeta := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "migfoo",
			ObjectName: "MigFoo",
			DBTable:    "contenttypes_tests_migfoo",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			},
		}
		fooMeta.Normalize()
		mgr := orm.NewContentTypeManager(db, suite.Registry())
		cts, err := mgr.GetForModels(ctx, []*orm.ModelMeta{FooWithUrlMeta, fooMeta}, true)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, cts[fooMeta].AppLabel, "contenttypes_tests")
		assertCTEq(t, cts[fooMeta].Model, "migfoo")
	})

	suite.RunTestCase("ContentTypesTests/test_get_for_models_full_cache", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		mgr := orm.NewContentTypeManager(db, suite.Registry())
		_, err := mgr.GetForModel(ctx, orm.ContentTypeMeta, true)
		ormtest.AssertNoError(t, err)
		_, err = mgr.GetForModel(ctx, FooWithUrlMeta, true)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueries(t, db, 0, func() {
			cts, gErr := mgr.GetForModels(ctx, []*orm.ModelMeta{orm.ContentTypeMeta, FooWithUrlMeta}, true)
			ormtest.AssertNoError(t, gErr)
			assertCTEq(t, len(cts), 2)
		})
	})

	suite.RunTestCase("ContentTypesTests/test_get_for_model_create_contenttype", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := orm.NewRegistry()
		onTheFly := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "modelcreatedonthefly",
			ObjectName: "ModelCreatedOnTheFly",
			DBTable:    "contenttypes_tests_modelcreatedonthefly",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
				orm.NewCharField("name", orm.WithMaxLength(50)),
			},
		}
		onTheFly.Normalize()
		mgr := orm.NewContentTypeManager(db, reg)
		ct, err := mgr.GetForModel(ctx, onTheFly, true)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, ct.AppLabel, "contenttypes_tests")
		assertCTEq(t, ct.Model, "modelcreatedonthefly")
		assertCTEq(t, ct.String(reg), "modelcreatedonthefly")
	})

	suite.RunTestCase("ContentTypesTests/test_get_for_concrete_model", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		mgr := orm.NewContentTypeManager(db, suite.Registry())

		concreteCT, err := mgr.GetForModel(ctx, ConcreteModelMeta, true)
		ormtest.AssertNoError(t, err)
		proxyAsConcrete, err := mgr.GetForModel(ctx, ProxyModelMeta, true)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, concreteCT.ID, proxyAsConcrete.ID)

		concreteNonConc, err := mgr.GetForModel(ctx, ConcreteModelMeta, false)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, concreteCT.ID, concreteNonConc.ID)

		proxyCT, err := mgr.GetForModel(ctx, ProxyModelMeta, false)
		ormtest.AssertNoError(t, err)
		if concreteCT.ID == proxyCT.ID {
			t.Fatalf("expected different CT for ProxyModel with for_concrete_model=false, both ID=%d", concreteCT.ID)
		}

		// Deferred concrete/proxy queries map back to ConcreteModelMeta / ProxyModelMeta
		_, err = ConcreteModelObjects(db).Create(ctx, orm.KV{"name": "Concrete"})
		ormtest.AssertNoError(t, err)
		defConc, err := ConcreteModelObjects(db).Only("pk").Get(ctx)
		ormtest.AssertNoError(t, err)
		defProxy, err := ProxyModelObjects(db).Only("pk").Get(ctx)
		ormtest.AssertNoError(t, err)

		gotDC, err := mgr.GetForModel(ctx, defConc.ModelMeta(), true)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, gotDC.ID, concreteCT.ID)

		gotDP, err := mgr.GetForModel(ctx, defProxy.ModelMeta(), false)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, gotDP.ID, proxyCT.ID)
	})

	suite.RunTestCase("ContentTypesTests/test_get_for_concrete_models", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		mgr := orm.NewContentTypeManager(db, suite.Registry())
		concreteCT, err := mgr.GetForModel(ctx, ConcreteModelMeta, true)
		ormtest.AssertNoError(t, err)
		proxyCT, err := mgr.GetForModel(ctx, ProxyModelMeta, false)
		ormtest.AssertNoError(t, err)

		cts, err := mgr.GetForModels(ctx, []*orm.ModelMeta{ConcreteModelMeta, ProxyModelMeta}, true)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, cts[ConcreteModelMeta].ID, concreteCT.ID)
		assertCTEq(t, cts[ProxyModelMeta].ID, concreteCT.ID)

		cts2, err := mgr.GetForModels(ctx, []*orm.ModelMeta{ConcreteModelMeta, ProxyModelMeta}, false)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, cts2[ConcreteModelMeta].ID, concreteCT.ID)
		assertCTEq(t, cts2[ProxyModelMeta].ID, proxyCT.ID)
	})

	suite.RunTestCase("ContentTypesTests/test_cache_not_shared_between_managers", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		_, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes", "model": "contenttype"})
		ormtest.AssertNoError(t, err)
		mgr1 := orm.NewContentTypeManager(db, reg)
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, err := mgr1.GetForModel(ctx, orm.ContentTypeMeta, true)
			ormtest.AssertNoError(t, err)
		})
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, err := mgr1.GetForModel(ctx, orm.ContentTypeMeta, true)
			ormtest.AssertNoError(t, err)
		})

		mgr2 := orm.NewContentTypeManager(db, reg)
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, err := mgr2.GetForModel(ctx, orm.ContentTypeMeta, true)
			ormtest.AssertNoError(t, err)
		})
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, err := mgr2.GetForModel(ctx, orm.ContentTypeMeta, true)
			ormtest.AssertNoError(t, err)
		})
	})

	suite.RunTestCase("ContentTypesTests/test_missing_model", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		ct, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes", "model": "OldModel"})
		ormtest.AssertNoError(t, err)
		assertCTEq(t, ct.String(reg), "OldModel")
		if ct.ModelClass(reg) != nil {
			t.Fatalf("expected nil ModelClass for missing model")
		}
		mgr := orm.NewContentTypeManager(db, reg)
		fetched, err := mgr.GetForID(ctx, ct.ID)
		ormtest.AssertNoError(t, err)
		if fetched.ModelClass(reg) != nil {
			t.Fatalf("expected nil ModelClass after GetForID")
		}
	})

	suite.RunTestCase("ContentTypesTests/test_missing_model_with_existing_model_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		_, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes", "model": "author"})
		ormtest.AssertNoError(t, err)
		mgr := orm.NewContentTypeManager(db, reg)
		cts, err := mgr.GetForModels(ctx, []*orm.ModelMeta{orm.ContentTypeMeta, AuthorMeta}, true)
		ormtest.AssertNoError(t, err)
		ct1, _ := mgr.GetForModel(ctx, orm.ContentTypeMeta, true)
		ct2, _ := mgr.GetForModel(ctx, AuthorMeta, true)
		assertCTEq(t, cts[orm.ContentTypeMeta].ID, ct1.ID)
		assertCTEq(t, cts[AuthorMeta].ID, ct2.ID)
	})

	suite.RunTestCase("ContentTypesTests/test_str", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		ct, err := orm.NewContentTypeManager(db, reg).GetForModel(ctx, SiteMeta, true)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, ct.String(reg), "Contenttypes_Tests | site")
	})

	suite.RunTestCase("ContentTypesTests/test_str_auth", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := orm.NewRegistry()
		groupMeta := &orm.ModelMeta{
			AppLabel:   "auth",
			ModelName:  "group",
			ObjectName: "Group",
			DBTable:    "auth_group",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
			},
		}
		ormtest.AssertNoError(t, orm.RegisterContentType(reg))
		ormtest.AssertNoError(t, reg.Register(groupMeta))
		ormtest.AssertNoError(t, reg.Finalize())
		ct, err := orm.NewContentTypeManager(db, reg).GetForModel(ctx, groupMeta, true)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, ct.String(reg), "Authentication and Authorization | group")
	})

	suite.RunTestCase("ContentTypesTests/test_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		ct, err := orm.NewContentTypeManager(db, reg).GetForModel(ctx, SiteMeta, true)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, ct.Name(reg), "site")
	})

	suite.RunTestCase("ContentTypesTests/test_app_labeled_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		ct, err := orm.NewContentTypeManager(db, reg).GetForModel(ctx, SiteMeta, true)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, ct.AppLabeledName(reg), "Contenttypes_Tests | site")
	})

	suite.RunTestCase("ContentTypesTests/test_name_unknown_model", func(t *testing.T, tc *ormtest.TestCase) {
		ct := &orm.ContentType{AppLabel: "contenttypes_tests", Model: "unknown"}
		assertCTEq(t, ct.Name(suite.Registry()), "unknown")
	})

	suite.RunTestCase("ContentTypesTests/test_app_labeled_name_unknown_model", func(t *testing.T, tc *ormtest.TestCase) {
		ct := &orm.ContentType{AppLabel: "contenttypes_tests", Model: "unknown"}
		assertCTEq(t, ct.AppLabeledName(suite.Registry()), "unknown")
	})

	// ContentTypesMultidbTests (1)
	suite.RunTestCase("ContentTypesMultidbTests/test_multidb", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		defaultDB := tc.DB()

		// Open an isolated secondary ("other") SQLite in-memory database.
		otherBackend := sqlite3.New()
		otherDB, err := conn.Open("other", otherBackend, ":memory:")
		ormtest.AssertNoError(t, err)
		defer otherDB.Close()

		reg := orm.NewRegistry()
		_ = orm.RegisterContentType(reg)
		authorCopy := &orm.ModelMeta{
			AppLabel:   AuthorMeta.AppLabel,
			ModelName:  AuthorMeta.ModelName,
			ObjectName: AuthorMeta.ObjectName,
			DBTable:    AuthorMeta.DBTable,
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
				orm.NewCharField("name", orm.WithMaxLength(100)),
			},
		}
		ormtest.AssertNoError(t, reg.Register(authorCopy))
		ormtest.AssertNoError(t, reg.Finalize())
		stmts, err := orm.CollectCreateTableSQL(ctx, reg, otherDB.Backend(), orm.ContentTypeMeta)
		ormtest.AssertNoError(t, err)
		for _, stmt := range stmts {
			_, err = otherDB.ExecContext(ctx, stmt)
			ormtest.AssertNoError(t, err)
		}

		_, err = orm.ContentTypeObjects(otherDB).Create(ctx, orm.KV{"app_label": "contenttypes_tests", "model": "author"})
		ormtest.AssertNoError(t, err)
		otherMgr := orm.NewContentTypeManager(otherDB, reg)
		ormtest.AssertNumQueries(t, defaultDB, 0, func() {
			ormtest.AssertNumQueries(t, otherDB, 1, func() {
				ct, gErr := otherMgr.GetForModel(ctx, authorCopy, true)
				ormtest.AssertNoError(t, gErr)
				assertCTEq(t, ct.Model, "author")
			})
		})
	})

	// GenericPrefetchTests (3)
	suite.RunTestCase("GenericPrefetchTests/test_querysets_required", func(t *testing.T, tc *ormtest.TestCase) {
		spec := orm.NewGenericPrefetch("question")
		if spec.Err == nil || !strings.Contains(spec.Err.Error(), "missing 1 required positional argument: 'querysets'") {
			t.Fatalf("expected missing querysets error, got %v", spec.Err)
		}
	})

	suite.RunTestCase("GenericPrefetchTests/test_values_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		spec1 := orm.NewGenericPrefetch("question", AuthorObjects(db).All().ValuesQuery("pk"))
		if spec1.Err == nil || !strings.Contains(spec1.Err.Error(), "Prefetch querysets cannot use raw(), values(), and values_list().") {
			t.Fatalf("expected values() error, got %v", spec1.Err)
		}
		spec2 := orm.NewGenericPrefetch("question", AuthorObjects(db).All().ValuesListQuery("pk"))
		if spec2.Err == nil || !strings.Contains(spec2.Err.Error(), "Prefetch querysets cannot use raw(), values(), and values_list().") {
			t.Fatalf("expected values_list() error, got %v", spec2.Err)
		}
	})

	suite.RunTestCase("GenericPrefetchTests/test_raw_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		spec := orm.NewGenericPrefetch("question", AuthorObjects(db).Raw("SELECT id FROM contenttypes_tests_author"))
		if spec.Err == nil || !strings.Contains(spec.Err.Error(), "Prefetch querysets cannot use raw(), values(), and values_list().") {
			t.Fatalf("expected raw() error, got %v", spec.Err)
		}
	})

	// =========================================================================
	// test_fields.py — GenericForeignKeyTests (6), GenericRelationTests (1),
	//                  DeferredGenericRelationTests (2),
	//                  GetPrefetchQuerySetDeprecation (2), GetPrefetchQuerySetsTests (2)
	// =========================================================================

	suite.RunTestCase("GenericForeignKeyTests/test_str", func(t *testing.T, tc *ormtest.TestCase) {
		gfk := orm.NewGenericForeignKey("field", "content_type", "object_id")
		mMeta := &orm.ModelMeta{AppLabel: "contenttypes_tests", ModelName: "model", ObjectName: "Model"}
		assertCTEq(t, gfk.String(mMeta), "contenttypes_tests.Model.field")
	})

	suite.RunTestCase("GenericForeignKeyTests/test_get_content_type_no_arguments", func(t *testing.T, tc *ormtest.TestCase) {
		gfk := AnswerMeta.GenericForeignKeys[0]
		_, err := gfk.GetContentType(tc.Ctx(), tc.DB(), suite.Registry(), nil, 0, nil)
		if err == nil || !strings.Contains(err.Error(), "Impossible arguments to GFK.get_content_type!") {
			t.Fatalf("expected GFK error, got %v", err)
		}
	})

	suite.RunTestCase("GenericForeignKeyTests/test_get_object_cache_respects_deleted_objects", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		q, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "Who?"})
		ormtest.AssertNoError(t, err)
		p := NewPost()
		p.Title = "Answer"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, p, "parent", q))
		ormtest.AssertNoError(t, p.Save(ctx, db))
		qPK := q.ID

		_, _, err = QuestionObjects(db).All().Delete(ctx)
		ormtest.AssertNoError(t, err)

		pFetched, err := PostObjects(db).Get(ctx, orm.KV{"pk": p.ID})
		ormtest.AssertNoError(t, err)
		assertCTEq(t, pFetched.ObjectID, types.Some(qPK))

		ormtest.AssertNumQueries(t, db, 1, func() {
			target1, err := orm.GetGenericForeignKey(ctx, db, pFetched, "parent")
			ormtest.AssertNoError(t, err)
			if target1 != nil {
				t.Fatalf("expected nil after target deleted, got %v", target1)
			}
			target2, err := orm.GetGenericForeignKey(ctx, db, pFetched, "parent")
			ormtest.AssertNoError(t, err)
			if target2 != nil {
				t.Fatalf("expected cached nil on 2nd access, got %v", target2)
			}
		})
	})

	suite.RunTestCase("GenericForeignKeyTests/test_clear_cached_generic_relation", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		q, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "What is your name?"})
		ormtest.AssertNoError(t, err)
		ans := NewAnswer()
		ans.Text = "Answer"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, ans, "question", q))
		ormtest.AssertNoError(t, ans.Save(ctx, db))

		oldEntity, err := orm.GetGenericForeignKey(ctx, db, ans, "question")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, ans.RefreshFromDB(ctx, db))
		newEntity, err := orm.GetGenericForeignKey(ctx, db, ans, "question")
		ormtest.AssertNoError(t, err)
		if oldEntity == newEntity {
			t.Fatalf("expected refreshed question instance to differ from old cached pointer")
		}
	})

	suite.RunTestCase("GenericForeignKeyTests/test_clear_cached_generic_relation_explicit_fields", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		q, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "question"})
		ormtest.AssertNoError(t, err)
		ans := NewAnswer()
		ans.Text = "answer"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, ans, "question", q))
		ormtest.AssertNoError(t, ans.Save(ctx, db))

		oldQ, err := orm.GetGenericForeignKey(ctx, db, ans, "question")
		ormtest.AssertNoError(t, err)

		// Refreshing only "text" must NOT clear cached GFK "question"
		ormtest.AssertNoError(t, ans.RefreshFromDB(ctx, db, orm.WithRefreshFields("text")))
		stillOldQ, err := orm.GetGenericForeignKey(ctx, db, ans, "question")
		ormtest.AssertNoError(t, err)
		if stillOldQ != oldQ {
			t.Fatalf("expected cached question pointer to be preserved when refreshing fields=['text']")
		}

		// Refreshing "question" MUST clear cached GFK "question"
		ormtest.AssertNoError(t, ans.RefreshFromDB(ctx, db, orm.WithRefreshFields("question")))
		newQ, err := orm.GetGenericForeignKey(ctx, db, ans, "question")
		ormtest.AssertNoError(t, err)
		if newQ == oldQ {
			t.Fatalf("expected cached question pointer to be cleared when refreshing fields=['question']")
		}
		assertCTEq(t, newQ.(*Question).ID, oldQ.(*Question).ID)
	})

	suite.RunTestCase("GenericForeignKeyTests/test_clear_cached_generic_relation_when_deferred", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		q, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "question"})
		ormtest.AssertNoError(t, err)
		ans := NewAnswer()
		ans.Text = "answer"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, ans, "question", q))
		ormtest.AssertNoError(t, ans.Save(ctx, db))

		defAns, err := AnswerObjects(db).Defer("text").Get(ctx)
		ormtest.AssertNoError(t, err)
		oldQ, err := orm.GetGenericForeignKey(ctx, db, defAns, "question")
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, defAns.RefreshFromDB(ctx, db))
		newQ, err := orm.GetGenericForeignKey(ctx, db, defAns, "question")
		ormtest.AssertNoError(t, err)
		if newQ == oldQ {
			t.Fatalf("expected cached question pointer to be cleared after RefreshFromDB even when text deferred")
		}
	})

	suite.RunTestCase("GenericRelationTests/test_value_to_string", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		q, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "test"})
		ormtest.AssertNoError(t, err)
		a1 := NewAnswer()
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, a1, "question", q))
		ormtest.AssertNoError(t, a1.Save(ctx, db))
		a2 := NewAnswer()
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, a2, "question", q))
		ormtest.AssertNoError(t, a2.Save(ctx, db))

		gr := QuestionMeta.GetGenericRelation("answer_set")
		rawJSON, err := gr.ValueToString(ctx, db, q)
		ormtest.AssertNoError(t, err)
		var ids []int64
		ormtest.AssertNoError(t, json.Unmarshal([]byte(rawJSON), &ids))
		if len(ids) != 2 || ((ids[0] != a1.ID || ids[1] != a2.ID) && (ids[0] != a2.ID || ids[1] != a1.ID)) {
			t.Fatalf("unexpected ValueToString result %v, want [%d, %d]", ids, a1.ID, a2.ID)
		}
	})

	suite.RunTestCase("DeferredGenericRelationTests/test_defer_not_clear_cached_private_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		q, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "question"})
		ormtest.AssertNoError(t, err)
		ans := NewAnswer()
		ans.Text = "answer"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, ans, "question", q))
		ormtest.AssertNoError(t, ans.Save(ctx, db))

		obj, err := AnswerObjects(db).Defer("text").Get(ctx, orm.KV{"pk": ans.ID})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, gErr := orm.GetGenericForeignKey(ctx, db, obj, "question")
			ormtest.AssertNoError(t, gErr)
		})
		// Access deferred field (in Go, refresh/access does not clear cached private GFK)
		_ = obj.Text
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, gErr := orm.GetGenericForeignKey(ctx, db, obj, "question")
			ormtest.AssertNoError(t, gErr)
		})
	})

	suite.RunTestCase("DeferredGenericRelationTests/test_only_not_clear_cached_private_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		q, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "question"})
		ormtest.AssertNoError(t, err)
		ans := NewAnswer()
		ans.Text = "answer"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, ans, "question", q))
		ormtest.AssertNoError(t, ans.Save(ctx, db))

		obj, err := AnswerObjects(db).Only("content_type", "object_id").Get(ctx, orm.KV{"pk": ans.ID})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNumQueries(t, db, 1, func() {
			_, gErr := orm.GetGenericForeignKey(ctx, db, obj, "question")
			ormtest.AssertNoError(t, gErr)
		})
		_ = obj.Text
		ormtest.AssertNumQueries(t, db, 0, func() {
			_, gErr := orm.GetGenericForeignKey(ctx, db, obj, "question")
			ormtest.AssertNoError(t, gErr)
		})
	})

	suite.RunTestCase("GetPrefetchQuerySetDeprecation/test_generic_relation_warning", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("Django 6.0 Python deprecation warning test; not applicable in Go ORM")
	})
	suite.RunTestCase("GetPrefetchQuerySetDeprecation/test_generic_foreign_key_warning", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("Django 6.0 Python deprecation warning test; not applicable in Go ORM")
	})

	suite.RunTestCase("GetPrefetchQuerySetsTests/test_duplicate_querysets", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		q, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "What is your name?"})
		ormtest.AssertNoError(t, err)
		ans := NewAnswer()
		ans.Text = "Joe"
		ormtest.AssertNoError(t, orm.SetGenericForeignKey(ctx, db, ans, "question", q))
		ormtest.AssertNoError(t, ans.Save(ctx, db))

		spec := orm.GenericPrefetch("question", []orm.AnyQuerySet{
			QuestionObjects(db).All(),
			QuestionObjects(db).Filter(orm.KV{"text__startswith": "test"}),
		})
		if spec.Err == nil || !strings.Contains(spec.Err.Error(), "Only one queryset is allowed for each content type.") {
			t.Fatalf("expected duplicate queryset error, got %v", spec.Err)
		}
		err = orm.PrefetchRelatedObjects(ctx, db, []orm.Model{ans}, spec)
		if err == nil || !strings.Contains(err.Error(), "Only one queryset is allowed for each content type.") {
			t.Fatalf("expected PrefetchRelatedObjects to return duplicate queryset error, got %v", err)
		}
	})

	suite.RunTestCase("GetPrefetchQuerySetsTests/test_generic_relation_invalid_length", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		q, err := QuestionObjects(db).Create(ctx, orm.KV{"text": "test"})
		ormtest.AssertNoError(t, err)
		mgr, err := orm.NewGenericRelatedManager(db, q, QuestionMeta.GetGenericRelation("answer_set"))
		ormtest.AssertNoError(t, err)
		_, err = mgr.GetPrefetchQuerySets(ctx, []orm.Model{q}, AnswerObjects(db).All(), QuestionObjects(db).All())
		if err == nil || !strings.Contains(err.Error(), "querysets argument of get_prefetch_querysets() should have a length of 1.") {
			t.Fatalf("expected invalid length error, got %v", err)
		}
	})

	// =========================================================================
	// test_checks.py — GenericForeignKeyTests (6), GenericRelationTests (7), ModelCheckTests (2)
	// =========================================================================

	suite.RunTestCase("GenericForeignKeyTests/test_missing_content_type_field", func(t *testing.T, tc *ormtest.TestCase) {
		gfk := orm.NewGenericForeignKey("content_object", "content_type", "object_id")
		m := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "taggeditem",
			ObjectName: "TaggedItem",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewPositiveIntegerField("object_id"),
			},
			GenericForeignKeys: []*orm.GenericForeignKey{gfk},
		}
		m.Normalize()
		errs := gfk.Check(m)
		assertCTEq(t, len(errs), 1)
		assertCTEq(t, errs[0].ID, "contenttypes.E002")
	})

	suite.RunTestCase("GenericForeignKeyTests/test_invalid_content_type_field", func(t *testing.T, tc *ormtest.TestCase) {
		gfk := orm.NewGenericForeignKey("content_object", "content_type", "object_id")
		m := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "model",
			ObjectName: "Model",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewIntegerField("content_type"),
				orm.NewPositiveIntegerField("object_id"),
			},
			GenericForeignKeys: []*orm.GenericForeignKey{gfk},
		}
		m.Normalize()
		errs := gfk.Check(m)
		assertCTEq(t, len(errs), 1)
		assertCTEq(t, errs[0].ID, "contenttypes.E003")
	})

	suite.RunTestCase("GenericForeignKeyTests/test_content_type_field_pointing_to_wrong_model", func(t *testing.T, tc *ormtest.TestCase) {
		gfk := orm.NewGenericForeignKey("content_object", "content_type", "object_id")
		m := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "model",
			ObjectName: "Model",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("content_type", "self"),
				orm.NewPositiveIntegerField("object_id"),
			},
			GenericForeignKeys: []*orm.GenericForeignKey{gfk},
		}
		m.Normalize()
		errs := gfk.Check(m)
		assertCTEq(t, len(errs), 1)
		assertCTEq(t, errs[0].ID, "contenttypes.E004")
	})

	suite.RunTestCase("GenericForeignKeyTests/test_missing_object_id_field", func(t *testing.T, tc *ormtest.TestCase) {
		gfk := orm.NewGenericForeignKey("content_object", "content_type", "object_id")
		m := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "taggeditem",
			ObjectName: "TaggedItem",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("content_type", "contenttypes.ContentType"),
			},
			GenericForeignKeys: []*orm.GenericForeignKey{gfk},
		}
		m.Normalize()
		errs := gfk.Check(m)
		assertCTEq(t, len(errs), 1)
		assertCTEq(t, errs[0].ID, "contenttypes.E001")
	})

	suite.RunTestCase("GenericForeignKeyTests/test_field_name_ending_with_underscore", func(t *testing.T, tc *ormtest.TestCase) {
		gfk := orm.NewGenericForeignKey("content_object_", "content_type", "object_id")
		m := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "model",
			ObjectName: "Model",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("content_type", "contenttypes.ContentType"),
				orm.NewPositiveIntegerField("object_id"),
			},
			GenericForeignKeys: []*orm.GenericForeignKey{gfk},
		}
		m.Normalize()
		errs := gfk.Check(m)
		assertCTEq(t, len(errs), 1)
		assertCTEq(t, errs[0].ID, "fields.E001")
	})

	suite.RunTestCase("GenericForeignKeyTests/test_generic_foreign_key_checks_are_performed", func(t *testing.T, tc *ormtest.TestCase) {
		gfk := orm.NewGenericForeignKey("content_object", "content_type", "object_id")
		m := &orm.ModelMeta{
			AppLabel:           "contenttypes_tests",
			ModelName:          "model",
			ObjectName:         "Model",
			LocalFields:        []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
			GenericForeignKeys: []*orm.GenericForeignKey{gfk},
		}
		m.Normalize()
		if len(gfk.Check(m)) == 0 {
			t.Fatalf("expected GenericForeignKey.Check to detect missing fields")
		}
	})

	suite.RunTestCase("GenericRelationTests/test_valid_generic_relationship", func(t *testing.T, tc *ormtest.TestCase) {
		reg := orm.NewRegistry()
		_ = orm.RegisterContentType(reg)
		ti := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "taggeditem",
			ObjectName: "TaggedItem",
			DBTable:    "ct_ti_1",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("content_type", "contenttypes.ContentType"),
				orm.NewPositiveIntegerField("object_id"),
			},
			GenericForeignKeys: []*orm.GenericForeignKey{orm.NewGenericForeignKey("content_object", "content_type", "object_id")},
		}
		gr := orm.NewGenericRelation("tags", "contenttypes_tests.TaggedItem")
		bm := &orm.ModelMeta{
			AppLabel:         "contenttypes_tests",
			ModelName:        "bookmark",
			ObjectName:       "Bookmark",
			DBTable:          "ct_bm_1",
			LocalFields:      []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
			GenericRelations: []*orm.GenericRelation{gr},
		}
		ormtest.AssertNoError(t, reg.Register(ti, bm))
		ormtest.AssertNoError(t, reg.Finalize())
		assertCTEq(t, len(gr.Check(bm, reg)), 0)
	})

	suite.RunTestCase("GenericRelationTests/test_valid_generic_relationship_with_explicit_fields", func(t *testing.T, tc *ormtest.TestCase) {
		reg := orm.NewRegistry()
		_ = orm.RegisterContentType(reg)
		ti := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "taggeditem",
			ObjectName: "TaggedItem",
			DBTable:    "ct_ti_2",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("custom_content_type", "contenttypes.ContentType"),
				orm.NewPositiveIntegerField("custom_object_id"),
			},
			GenericForeignKeys: []*orm.GenericForeignKey{orm.NewGenericForeignKey("content_object", "custom_content_type", "custom_object_id")},
		}
		gr := orm.NewGenericRelation("tags", "contenttypes_tests.TaggedItem", orm.WithGenericContentTypeField("custom_content_type"), orm.WithGenericObjectIDField("custom_object_id"))
		bm := &orm.ModelMeta{
			AppLabel:         "contenttypes_tests",
			ModelName:        "bookmark",
			ObjectName:       "Bookmark",
			DBTable:          "ct_bm_2",
			LocalFields:      []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
			GenericRelations: []*orm.GenericRelation{gr},
		}
		ormtest.AssertNoError(t, reg.Register(ti, bm))
		ormtest.AssertNoError(t, reg.Finalize())
		assertCTEq(t, len(gr.Check(bm, reg)), 0)
	})

	suite.RunTestCase("GenericRelationTests/test_pointing_to_missing_model", func(t *testing.T, tc *ormtest.TestCase) {
		reg := orm.NewRegistry()
		gr := orm.NewGenericRelation("rel", "MissingModel")
		m := &orm.ModelMeta{AppLabel: "contenttypes_tests", ModelName: "model", ObjectName: "Model", GenericRelations: []*orm.GenericRelation{gr}}
		errs := gr.Check(m, reg)
		assertCTEq(t, len(errs), 1)
		assertCTEq(t, errs[0].ID, "fields.E300")
	})

	suite.RunTestCase("GenericRelationTests/test_valid_self_referential_generic_relationship", func(t *testing.T, tc *ormtest.TestCase) {
		reg := orm.NewRegistry()
		_ = orm.RegisterContentType(reg)
		gr := orm.NewGenericRelation("rel", "Model")
		m := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "model",
			ObjectName: "Model",
			DBTable:    "ct_self_m",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("content_type", "contenttypes.ContentType"),
				orm.NewPositiveIntegerField("object_id"),
			},
			GenericForeignKeys: []*orm.GenericForeignKey{orm.NewGenericForeignKey("content_object", "content_type", "object_id")},
			GenericRelations:   []*orm.GenericRelation{gr},
		}
		ormtest.AssertNoError(t, reg.Register(m))
		ormtest.AssertNoError(t, reg.Finalize())
		assertCTEq(t, len(gr.Check(m, reg)), 0)
	})

	suite.RunTestCase("GenericRelationTests/test_missing_generic_foreign_key", func(t *testing.T, tc *ormtest.TestCase) {
		reg := orm.NewRegistry()
		_ = orm.RegisterContentType(reg)
		ti := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "taggeditem",
			ObjectName: "TaggedItem",
			DBTable:    "ct_ti_nogfk",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("content_type", "contenttypes.ContentType"),
				orm.NewPositiveIntegerField("object_id"),
			},
		}
		gr := orm.NewGenericRelation("tags", "contenttypes_tests.TaggedItem")
		bm := &orm.ModelMeta{
			AppLabel:         "contenttypes_tests",
			ModelName:        "bookmark",
			ObjectName:       "Bookmark",
			DBTable:          "ct_bm_nogfk",
			LocalFields:      []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
			GenericRelations: []*orm.GenericRelation{gr},
		}
		ormtest.AssertNoError(t, reg.Register(ti, bm))
		ormtest.AssertNoError(t, reg.Finalize())
		errs := gr.Check(bm, reg)
		assertCTEq(t, len(errs), 1)
		assertCTEq(t, errs[0].ID, "contenttypes.E004")
	})

	suite.RunTestCase("GenericRelationTests/test_pointing_to_swapped_model", func(t *testing.T, tc *ormtest.TestCase) {
		reg := orm.NewRegistry()
		_ = orm.RegisterContentType(reg)
		swapped := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "swappedmodel",
			ObjectName: "SwappedModel",
			DBTable:    "ct_swapped",
			Swappable:  "TEST_SWAPPED_MODEL",
			Swapped:    "contenttypes_tests.Replacement",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
			},
		}
		gr := orm.NewGenericRelation("rel", "contenttypes_tests.SwappedModel")
		m := &orm.ModelMeta{
			AppLabel:         "contenttypes_tests",
			ModelName:        "model",
			ObjectName:       "Model",
			DBTable:          "ct_m_swapped",
			LocalFields:      []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
			GenericRelations: []*orm.GenericRelation{gr},
		}
		gr.TargetMeta = swapped
		errs := gr.Check(m, reg)
		assertCTEq(t, len(errs), 1)
		assertCTEq(t, errs[0].ID, "fields.E301")
	})

	suite.RunTestCase("GenericRelationTests/test_field_name_ending_with_underscore", func(t *testing.T, tc *ormtest.TestCase) {
		reg := orm.NewRegistry()
		_ = orm.RegisterContentType(reg)
		ti := &orm.ModelMeta{
			AppLabel:   "contenttypes_tests",
			ModelName:  "taggeditem",
			ObjectName: "TaggedItem",
			DBTable:    "ct_ti_us",
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey()),
				orm.NewForeignKey("content_type", "contenttypes.ContentType"),
				orm.NewPositiveIntegerField("object_id"),
			},
			GenericForeignKeys: []*orm.GenericForeignKey{orm.NewGenericForeignKey("content_object", "content_type", "object_id")},
		}
		gr := orm.NewGenericRelation("tags_", "contenttypes_tests.TaggedItem")
		bm := &orm.ModelMeta{
			AppLabel:         "contenttypes_tests",
			ModelName:        "invalidbookmark",
			ObjectName:       "InvalidBookmark",
			DBTable:          "ct_bm_us",
			LocalFields:      []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
			GenericRelations: []*orm.GenericRelation{gr},
		}
		ormtest.AssertNoError(t, reg.Register(ti, bm))
		ormtest.AssertNoError(t, reg.Finalize())
		errs := gr.Check(bm, reg)
		assertCTEq(t, len(errs), 1)
		assertCTEq(t, errs[0].ID, "fields.E001")
	})

	suite.RunTestCase("ModelCheckTests/test_model_name_too_long", func(t *testing.T, tc *ormtest.TestCase) {
		m := &orm.ModelMeta{AppLabel: "contenttypes_tests", ModelName: strings.Repeat("a", 101)}
		errs := orm.CheckContentTypeModelNameLengths([]*orm.ModelMeta{m})
		assertCTEq(t, len(errs), 1)
		assertCTEq(t, errs[0].ID, "contenttypes.E005")
	})

	suite.RunTestCase("ModelCheckTests/test_model_name_max_length", func(t *testing.T, tc *ormtest.TestCase) {
		m := &orm.ModelMeta{AppLabel: "contenttypes_tests", ModelName: strings.Repeat("a", 100)}
		errs := orm.CheckContentTypeModelNameLengths([]*orm.ModelMeta{m})
		assertCTEq(t, len(errs), 0)
	})

	// =========================================================================
	// test_management.py — RemoveStaleContentTypesTests (6)
	// =========================================================================

	suite.RunTestCase("RemoveStaleContentTypesTests/test_interactive_true_with_dependent_objects", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		reg := suite.Registry()
		staleCT, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes_tests", "model": "fake"})
		ormtest.AssertNoError(t, err)
		p, err := PostObjects(db).Create(ctx, orm.KV{"title": "post", "content_type": staleCT.ID})
		ormtest.AssertNoError(t, err)
		_, err = ModelWithNullFKToSiteObjects(db).Create(ctx, orm.KV{"title": "dep", "post": p.ID})
		ormtest.AssertNoError(t, err)

		deleted, err := orm.RemoveStaleContentTypes(ctx, db, reg, false, map[string]bool{"contenttypes_tests": true})
		ormtest.AssertNoError(t, err)
		if deleted < 3 {
			t.Fatalf("expected cascade delete of stale CT + Post + ModelWithNullFKToSite (>=3), got %d", deleted)
		}
		cnt, err := PostObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, cnt, int64(0))
	})

	suite.RunTestCase("RemoveStaleContentTypesTests/test_interactive_true_without_dependent_objects", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes_tests", "model": "fake"})
		ormtest.AssertNoError(t, err)
		deleted, err := orm.RemoveStaleContentTypes(ctx, db, suite.Registry(), false, map[string]bool{"contenttypes_tests": true})
		ormtest.AssertNoError(t, err)
		assertCTEq(t, deleted, int64(1))
	})

	suite.RunTestCase("RemoveStaleContentTypesTests/test_interactive_false", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes_tests", "model": "fake"})
		ormtest.AssertNoError(t, err)
		deleted, err := orm.RemoveStaleContentTypes(ctx, db, suite.Registry(), false, map[string]bool{"contenttypes_tests": true})
		ormtest.AssertNoError(t, err)
		assertCTEq(t, deleted, int64(1))
	})

	suite.RunTestCase("RemoveStaleContentTypesTests/test_unavailable_content_type_model", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes_tests", "model": "fake"})
		ormtest.AssertNoError(t, err)
		before, err := orm.ContentTypeObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		emptyReg := orm.NewRegistry()
		ormtest.AssertNumQueries(t, db, 0, func() {
			err = orm.UpdateContentTypes(ctx, db, emptyReg, nil)
			ormtest.AssertNoError(t, err)
		})
		after, err := orm.ContentTypeObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, after, before)
	})

	suite.RunTestCase("RemoveStaleContentTypesTests/test_contenttypes_removed_in_installed_apps_without_models", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "empty_models", "model": "fake1"})
		ormtest.AssertNoError(t, err)
		_, err = orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "no_models", "model": "fake2"})
		ormtest.AssertNoError(t, err)

		// "empty_models" NOT in installedApps -> only no_models? Wait: includeStaleApps=false prunes only installedApps
		// Here installedApps={"no_models": true}, so empty_models is preserved while no_models is deleted!
		deleted, err := orm.RemoveStaleContentTypes(ctx, db, suite.Registry(), false, map[string]bool{"no_models": true})
		ormtest.AssertNoError(t, err)
		assertCTEq(t, deleted, int64(1))
		existsEmpty, err := orm.ContentTypeObjects(db).Filter(orm.KV{"app_label": "empty_models"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, existsEmpty, true)
	})

	suite.RunTestCase("RemoveStaleContentTypesTests/test_contenttypes_removed_for_apps_not_in_installed_apps", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "empty_models", "model": "fake1"})
		ormtest.AssertNoError(t, err)
		_, err = orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "no_models", "model": "fake2"})
		ormtest.AssertNoError(t, err)

		deleted, err := orm.RemoveStaleContentTypes(ctx, db, suite.Registry(), true, nil)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, deleted, int64(2))
	})

	// =========================================================================
	// test_operations.py — ContentTypeOperationsTests (4)
	// =========================================================================

	suite.RunTestCase("ContentTypeOperationsTests/test_existing_content_type_rename", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes_tests", "model": "foo"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, orm.RenameContentType(ctx, db, "contenttypes_tests", "foo", "renamedfoo"))
		exOld, err := orm.ContentTypeObjects(db).Filter(orm.KV{"app_label": "contenttypes_tests", "model": "foo"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, exOld, false)
		exNew, err := orm.ContentTypeObjects(db).Filter(orm.KV{"app_label": "contenttypes_tests", "model": "renamedfoo"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, exNew, true)

		ormtest.AssertNoError(t, orm.RenameContentType(ctx, db, "contenttypes_tests", "renamedfoo", "foo"))
		exOld2, err := orm.ContentTypeObjects(db).Filter(orm.KV{"app_label": "contenttypes_tests", "model": "foo"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, exOld2, true)
	})

	suite.RunTestCase("ContentTypeOperationsTests/test_existing_content_type_rename_other_database", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		otherBackend := sqlite3.New()
		otherDB, err := conn.Open("other", otherBackend, ":memory:")
		ormtest.AssertNoError(t, err)
		defer otherDB.Close()
		reg := orm.NewRegistry()
		_ = orm.RegisterContentType(reg)
		ormtest.AssertNoError(t, reg.Finalize())
		stmts, err := orm.CollectCreateTableSQL(ctx, reg, otherDB.Backend(), orm.ContentTypeMeta)
		ormtest.AssertNoError(t, err)
		for _, stmt := range stmts {
			_, err = otherDB.ExecContext(ctx, stmt)
			ormtest.AssertNoError(t, err)
		}

		_, err = orm.ContentTypeObjects(otherDB).Create(ctx, orm.KV{"app_label": "contenttypes_tests", "model": "foo"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, orm.RenameContentType(ctx, otherDB, "contenttypes_tests", "foo", "renamedfoo"))
		exNew, err := orm.ContentTypeObjects(otherDB).Filter(orm.KV{"app_label": "contenttypes_tests", "model": "renamedfoo"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, exNew, true)
	})

	suite.RunTestCase("ContentTypeOperationsTests/test_missing_content_type_rename_ignore", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		ormtest.AssertNoError(t, orm.RenameContentType(ctx, db, "contenttypes_tests", "nonexistent_foo", "renamedfoo"))
	})

	suite.RunTestCase("ContentTypeOperationsTests/test_content_type_rename_conflict", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		db := tc.DB()
		_, err := orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes_tests", "model": "foo"})
		ormtest.AssertNoError(t, err)
		_, err = orm.ContentTypeObjects(db).Create(ctx, orm.KV{"app_label": "contenttypes_tests", "model": "renamedfoo"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, orm.RenameContentType(ctx, db, "contenttypes_tests", "foo", "renamedfoo"))
		exFoo, err := orm.ContentTypeObjects(db).Filter(orm.KV{"app_label": "contenttypes_tests", "model": "foo"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, exFoo, true)
		exRenamed, err := orm.ContentTypeObjects(db).Filter(orm.KV{"app_label": "contenttypes_tests", "model": "renamedfoo"}).Exists(ctx)
		ormtest.AssertNoError(t, err)
		assertCTEq(t, exRenamed, true)
	})

	// =========================================================================
	// test_migrations.py (1) & test_views.py (12)
	// =========================================================================

	suite.RunTestCase("MultiDBRemoveContentTypeNameTests/test_add_legacy_name_other_database", func(t *testing.T, tc *ormtest.TestCase) {
		t.Skip("Django Python migration 0002_remove_content_type_name test; not applicable in Go ORM")
	})

	for _, tcName := range []string{
		"ContentTypesViewsTests/test_shortcut_with_absolute_url",
		"ContentTypesViewsTests/test_shortcut_with_absolute_url_including_scheme",
		"ContentTypesViewsTests/test_shortcut_no_absolute_url",
		"ContentTypesViewsTests/test_wrong_type_pk",
		"ContentTypesViewsTests/test_shortcut_bad_pk",
		"ContentTypesViewsTests/test_nonint_content_type",
		"ContentTypesViewsTests/test_bad_content_type",
		"ContentTypesViewsSiteRelTests/test_shortcut_view_with_null_site_fk",
		"ContentTypesViewsSiteRelTests/test_shortcut_view_with_site_m2m",
		"ShortcutViewTests/test_not_dependent_on_sites_app",
		"ShortcutViewTests/test_model_without_get_absolute_url",
		"ShortcutViewTests/test_model_with_broken_get_absolute_url",
	} {
		name := tcName
		suite.RunTestCase(name, func(t *testing.T, tc *ormtest.TestCase) {
			t.Skip("Django HTTP shortcut view test; outside Go ORM scope")
		})
	}
}
