package composite_pk

import (
	"testing"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestCompositePKChecks(t *testing.T) {
	suite := newCompositeSuite(t)

	checkErrHas := func(t *testing.T, errs []orm.CheckError, id, msg string) {
		t.Helper()
		for _, e := range errs {
			if e.ID == id && (msg == "" || e.Msg == msg) {
				return
			}
		}
		t.Fatalf("expected CheckError{ID:%q, Msg:%q}, got %+v", id, msg, errs)
	}

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_must_be_unique_strings", func(t *testing.T, _ *ormtest.TestCase) {
		cases := [][]any{
			{},
			{1, 2},
			{"id", 2},
			{"id", "id"},
			{orm.F("id"), "tenant_id"},
		}
		for _, args := range cases {
			_, err := orm.NewCompositePrimaryKeyChecked(args...)
			assertErrContains(t, err, "CompositePrimaryKey args must be unique strings.")
		}
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_must_include_at_least_2_fields", func(t *testing.T, _ *ormtest.TestCase) {
		_, err := orm.NewCompositePrimaryKey([]string{"id"})
		assertErrContains(t, err, "CompositePrimaryKey must include at least two fields.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_cannot_have_a_default", func(t *testing.T, _ *ormtest.TestCase) {
		_, err := orm.NewCompositePrimaryKey([]string{"a", "b"}, orm.WithCompositePKDefault())
		assertErrContains(t, err, "CompositePrimaryKey cannot have a default.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_cannot_have_a_database_default", func(t *testing.T, _ *ormtest.TestCase) {
		_, err := orm.NewCompositePrimaryKey([]string{"a", "b"}, orm.WithCompositePKDBDefault())
		assertErrContains(t, err, "CompositePrimaryKey cannot have a database default.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_cannot_have_a_db_column", func(t *testing.T, _ *ormtest.TestCase) {
		_, err := orm.NewCompositePrimaryKey([]string{"a", "b"}, orm.WithCompositePKDBColumn())
		assertErrContains(t, err, "CompositePrimaryKey cannot have a db_column.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_cannot_be_editable", func(t *testing.T, _ *ormtest.TestCase) {
		_, err := orm.NewCompositePrimaryKey([]string{"a", "b"}, orm.WithCompositePKEditable(true))
		assertErrContains(t, err, "CompositePrimaryKey cannot be editable.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_must_be_a_primary_key", func(t *testing.T, _ *ormtest.TestCase) {
		_, err := orm.NewCompositePrimaryKey([]string{"a", "b"}, orm.WithCompositePKPrimaryKey(false))
		assertErrContains(t, err, "CompositePrimaryKey must be a primary key.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_must_be_blank", func(t *testing.T, _ *ormtest.TestCase) {
		_, err := orm.NewCompositePrimaryKey([]string{"a", "b"}, orm.WithCompositePKBlank(false))
		assertErrContains(t, err, "CompositePrimaryKey must be blank.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_must_not_have_other_pk_field", func(t *testing.T, _ *ormtest.TestCase) {
		cpk, err := orm.NewCompositePrimaryKey([]string{"a", "b"})
		assertNoErr(t, err)
		m := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "otherpk",
			ObjectName: "OtherPK",
			DBTable:    "composite_pk_otherpk",
			LocalFields: []orm.Field{
				cpk,
				orm.NewIntegerField("a", orm.WithPrimaryKey()),
				orm.NewIntegerField("b"),
			},
		}
		m.Normalize()
		checkErrHas(t, m.Check(), "models.E026", "The model cannot have more than one field with 'primary_key=True'.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_cannot_include_nullable_field", func(t *testing.T, _ *ormtest.TestCase) {
		cpk, err := orm.NewCompositePrimaryKey([]string{"a", "b"})
		assertNoErr(t, err)
		m := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "nullablepk",
			ObjectName: "NullablePK",
			DBTable:    "composite_pk_nullablepk",
			LocalFields: []orm.Field{
				cpk,
				orm.NewIntegerField("a"),
				orm.NewIntegerField("b", orm.WithNull()),
			},
		}
		m.Normalize()
		checkErrHas(t, m.Check(), "models.E042", "'b' cannot be included in the composite primary key.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_can_include_fk_name", func(t *testing.T, _ *ormtest.TestCase) {
		cpk, err := orm.NewCompositePrimaryKey([]string{"tenant", "id"})
		assertNoErr(t, err)
		m := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "fkname",
			ObjectName: "FKName",
			DBTable:    "composite_pk_fkname",
			LocalFields: []orm.Field{
				cpk,
				orm.NewForeignKey("tenant", "composite_pk.Tenant", orm.WithOnDelete(types.CASCADE)),
				orm.NewIntegerField("id"),
			},
		}
		m.Normalize()
		if errs := m.Check(); len(errs) != 0 {
			t.Fatalf("expected no check errors, got %+v", errs)
		}
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_cannot_include_same_field", func(t *testing.T, _ *ormtest.TestCase) {
		cpk, err := orm.NewCompositePrimaryKey([]string{"tenant", "tenant_id"})
		assertNoErr(t, err)
		m := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "samefield",
			ObjectName: "SameField",
			DBTable:    "composite_pk_samefield",
			LocalFields: []orm.Field{
				cpk,
				orm.NewForeignKey("tenant", "composite_pk.Tenant", orm.WithOnDelete(types.CASCADE)),
			},
		}
		m.Normalize()
		checkErrHas(t, m.Check(), "models.E042", "'tenant_id' cannot be included in the composite primary key.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_cannot_include_composite_pk_field", func(t *testing.T, _ *ormtest.TestCase) {
		cpk, err := orm.NewCompositePrimaryKey([]string{"id", "pk"})
		assertNoErr(t, err)
		m := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "selfpk",
			ObjectName: "SelfPK",
			DBTable:    "composite_pk_selfpk",
			LocalFields: []orm.Field{
				cpk,
				orm.NewIntegerField("id"),
			},
		}
		m.Normalize()
		checkErrHas(t, m.Check(), "models.E042", "'pk' cannot be included in the composite primary key.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_cannot_include_db_column", func(t *testing.T, _ *ormtest.TestCase) {
		cpk, err := orm.NewCompositePrimaryKey([]string{"a", "b_col"})
		assertNoErr(t, err)
		m := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "dbcol",
			ObjectName: "DBCol",
			DBTable:    "composite_pk_dbcol",
			LocalFields: []orm.Field{
				cpk,
				orm.NewIntegerField("a"),
				orm.NewIntegerField("b", orm.WithColumn("b_col")),
			},
		}
		m.Normalize()
		checkErrHas(t, m.Check(), "models.E042", "'b_col' cannot be included in the composite primary key.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_foreign_object_can_refer_composite_pk", func(t *testing.T, _ *ormtest.TestCase) {
		fo := orm.NewForeignObject("user", "composite_pk.User", []string{"tenant", "user_id"}, []string{"tenant", "id"}, orm.WithOnDelete(types.CASCADE))
		if fo == nil || CommentMeta.Check() != nil {
			t.Fatalf("unexpected check error on CommentMeta: %+v", CommentMeta.Check())
		}
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_must_be_named_pk", func(t *testing.T, _ *ormtest.TestCase) {
		cpk, err := orm.NewCompositePrimaryKey([]string{"a", "b"}, orm.WithCompositePKName("custom_pk"))
		assertNoErr(t, err)
		m := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "badname",
			ObjectName: "BadName",
			DBTable:    "composite_pk_badname",
			LocalFields: []orm.Field{
				cpk,
				orm.NewIntegerField("a"),
				orm.NewIntegerField("b"),
			},
		}
		m.Normalize()
		checkErrHas(t, m.Check(), "fields.E013", "'CompositePrimaryKey' must be named 'pk'.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_cannot_include_generated_field", func(t *testing.T, _ *ormtest.TestCase) {
		cpk, err := orm.NewCompositePrimaryKey([]string{"a", "gen"})
		assertNoErr(t, err)
		m := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "genpk",
			ObjectName: "GenPK",
			DBTable:    "composite_pk_genpk",
			LocalFields: []orm.Field{
				cpk,
				orm.NewIntegerField("a"),
				orm.NewGeneratedField("gen", orm.F("a"), orm.NewIntegerField("gen"), true),
			},
		}
		m.Normalize()
		checkErrHas(t, m.Check(), "models.E042", "'gen' cannot be included in the composite primary key.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_composite_pk_cannot_include_non_local_field", func(t *testing.T, _ *ormtest.TestCase) {
		parent := &orm.ModelMeta{
			AppLabel:    "composite_pk",
			ModelName:   "parent",
			ObjectName:  "Parent",
			DBTable:     "composite_pk_parent",
			LocalFields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey())},
		}
		parent.Normalize()
		cpk, err := orm.NewCompositePrimaryKey([]string{"parent_ptr", "local_id"})
		assertNoErr(t, err)
		child := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "child",
			ObjectName: "Child",
			DBTable:    "composite_pk_child",
			Parents:    map[*orm.ModelMeta]*orm.OneToOneField{parent: orm.NewOneToOneField("parent_ptr", "composite_pk.Parent", orm.WithParentLink())},
			LocalFields: []orm.Field{
				cpk,
				orm.NewIntegerField("local_id"),
			},
		}
		child.Normalize()
		checkErrHas(t, child.Check(), "models.E042", "'parent_ptr' cannot be included in the composite primary key.")
	})

	suite.RunTestCase("CompositePKChecksTests/test_proxy_model_can_subclass_model_with_composite_pk", func(t *testing.T, _ *ormtest.TestCase) {
		proxy := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "tokenproxy",
			ObjectName: "TokenProxy",
			Proxy:      true,
			Parents:    map[*orm.ModelMeta]*orm.OneToOneField{TokenMeta: nil},
		}
		proxy.Normalize()
		if !proxy.IsCompositePK() || len(proxy.PKFields()) != 2 {
			t.Fatalf("expected proxy to inherit composite PK fields, got %+v", proxy.PKFields())
		}
		if errs := proxy.Check(); len(errs) != 0 {
			t.Fatalf("expected no check errors on proxy, got %+v", errs)
		}
	})

	suite.RunTestCase("CompositePKChecksTests/test_proxy_model_does_not_check_superclass_composite_pk_errors", func(t *testing.T, _ *ormtest.TestCase) {
		cpk, err := orm.NewCompositePrimaryKey([]string{"a", "b"}, orm.WithCompositePKName("bad"))
		assertNoErr(t, err)
		super := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "badsuper",
			ObjectName: "BadSuper",
			DBTable:    "composite_pk_badsuper",
			LocalFields: []orm.Field{
				cpk,
				orm.NewIntegerField("a"),
				orm.NewIntegerField("b"),
			},
		}
		super.Normalize()
		proxy := &orm.ModelMeta{
			AppLabel:   "composite_pk",
			ModelName:  "badsuperproxy",
			ObjectName: "BadSuperProxy",
			Proxy:      true,
			Parents:    map[*orm.ModelMeta]*orm.OneToOneField{super: nil},
		}
		proxy.Normalize()
		if errs := proxy.Check(); len(errs) != 0 {
			t.Fatalf("expected proxy not to check superclass errors, got %+v", errs)
		}
	})
}
