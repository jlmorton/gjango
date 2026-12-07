package inspectdb

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/inspectdb"
	"github.com/jlmorton/gjango/ormtest"
)

func inspectdbTablesOnly(tableName string) bool {
	return strings.HasPrefix(tableName, "inspectdb_")
}

func inspectdbViewsOnly(tableName string) bool {
	return strings.HasPrefix(tableName, "inspectdb_") &&
		(strings.HasSuffix(tableName, "_materialized") || strings.HasSuffix(tableName, "_view"))
}

func specialTableOnly(tableName string) bool {
	return strings.HasPrefix(tableName, "inspectdb_special")
}

func TestInspectDBTestCase(t *testing.T) {
	probeDB, err := ormtest.OpenTestDB()
	ormtest.AssertNoError(t, err)
	testCollation := ""
	if probeDB.Features() != nil {
		testCollation = probeDB.Features().TestCollations()["non_default"]
	}
	_ = probeDB.Close()

	m := buildInspectModels(testCollation)
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry:    m.Registry,
		ModelFilter: inspectModelFilter,
	})

	uniqueRe := regexp.MustCompile(`.*unique_together = \((.+),\).*`)

	run := func(name string, fn func(t *testing.T, tc *ormtest.TestCase)) {
		suite.RunTestCase("InspectDBTestCase/"+name, fn)
	}

	// 1
	run("test_stealth_table_name_filter_option", func(t *testing.T, tc *ormtest.TestCase) {
		// Create an unrelated table that should be filtered out by TableNameFilter.
		_, err := tc.DB().ExecContext(tc.Ctx(), "CREATE TABLE IF NOT EXISTS django_content_type (id INTEGER PRIMARY KEY);")
		ormtest.AssertNoError(t, err)

		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			TableNameFilter: inspectdbTablesOnly,
		})
		ormtest.AssertNoError(t, err)
		if strings.Contains(output, "class DjangoContentType(models.Model):") {
			t.Fatalf("inspectdb has examined a table that should have been filtered out")
		}
	})

	// 2
	run("test_table_option", func(t *testing.T, tc *ormtest.TestCase) {
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_people"},
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "class InspectdbPeople(models.Model):") {
			t.Fatalf("expected InspectdbPeople in output:\n%s", output)
		}
		if strings.Contains(output, "InspectdbPeopledata") {
			t.Fatalf("did not expect InspectdbPeopledata in output:\n%s", output)
		}
	})

	makeFieldTypeAsserter := func(t *testing.T, tc *ormtest.TestCase) func(name, wantDef string) {
		t.Helper()
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_columntypes"},
		})
		ormtest.AssertNoError(t, err)
		return func(name, wantDef string) {
			t.Helper()
			re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(name) + ` = (models.*)$`)
			match := re.FindStringSubmatch(output)
			if len(match) < 2 {
				t.Fatalf("field %q not found in output:\n%s", name, output)
			}
			if match[1] != wantDef {
				t.Fatalf("field %q = %q, want %q", name, match[1], wantDef)
			}
		}
	}

	// 3
	run("test_field_types", func(t *testing.T, tc *ormtest.TestCase) {
		assertFieldType := makeFieldTypeAsserter(t, tc)
		f := tc.DB().Features()
		ft := f.IntrospectedFieldTypes()
		charType := ft["CharField"]

		if !f.InterpretsEmptyStringsAsNulls() && charType == "CharField" {
			assertFieldType("char_field", "models.CharField(max_length=10)")
			assertFieldType("null_char_field", "models.CharField(max_length=10, blank=True, null=True)")
			assertFieldType("email_field", "models.CharField(max_length=254)")
			assertFieldType("file_field", "models.CharField(max_length=100)")
			assertFieldType("file_path_field", "models.CharField(max_length=100)")
			assertFieldType("slug_field", "models.CharField(max_length=50)")
			assertFieldType("text_field", "models.TextField()")
			assertFieldType("url_field", "models.CharField(max_length=200)")
		}
		if charType == "TextField" {
			assertFieldType("char_field", "models.TextField()")
			assertFieldType("null_char_field", "models.TextField(blank=True, null=True)")
			assertFieldType("email_field", "models.TextField()")
			assertFieldType("file_field", "models.TextField()")
			assertFieldType("file_path_field", "models.TextField()")
			assertFieldType("slug_field", "models.TextField()")
			assertFieldType("text_field", "models.TextField()")
			assertFieldType("url_field", "models.TextField()")
		}
		assertFieldType("date_field", "models.DateField()")
		assertFieldType("date_time_field", "models.DateTimeField()")
		if ft["GenericIPAddressField"] == "GenericIPAddressField" {
			assertFieldType("gen_ip_address_field", "models.GenericIPAddressField()")
		} else if !f.InterpretsEmptyStringsAsNulls() {
			assertFieldType("gen_ip_address_field", "models.CharField(max_length=39)")
		}
		assertFieldType("time_field", "models."+ft["TimeField"]+"()")
		if f.HasNativeUUIDField() {
			assertFieldType("uuid_field", "models.UUIDField()")
		} else if !f.InterpretsEmptyStringsAsNulls() {
			assertFieldType("uuid_field", "models.CharField(max_length=32)")
		}
	})

	// 4
	run("test_json_field", func(t *testing.T, tc *ormtest.TestCase) {
		f := tc.DB().Features()
		if !f.CanIntrospectJSONField() || !f.SupportsJSONField() {
			t.Skip("requires can_introspect_json_field and supports_json_field")
		}
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_jsonfieldcolumntype"},
		})
		ormtest.AssertNoError(t, err)
		if !f.InterpretsEmptyStringsAsNulls() && !strings.Contains(output, "json_field = models.JSONField()") {
			t.Fatalf("expected json_field in:\n%s", output)
		}
		if !strings.Contains(output, "null_json_field = models.JSONField(blank=True, null=True)") {
			t.Fatalf("expected null_json_field in:\n%s", output)
		}
	})

	// 5
	run("test_db_comments", func(t *testing.T, tc *ormtest.TestCase) {
		f := tc.DB().Features()
		if !f.SupportsComments() {
			t.Skip("requires supports_comments")
		}
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_dbcomment"},
		})
		ormtest.AssertNoError(t, err)
		intType := f.IntrospectedFieldTypes()["IntegerField"]
		wantCol := "rank = models." + intType + "(db_comment=\"'Rank' column comment\")"
		if !strings.Contains(output, wantCol) {
			t.Fatalf("expected %q in:\n%s", wantCol, output)
		}
		if !strings.Contains(output, "        db_table_comment = 'Custom table comment'") {
			t.Fatalf("expected db_table_comment in:\n%s", output)
		}
	})

	// 6
	run("test_char_field_db_collation", func(t *testing.T, tc *ormtest.TestCase) {
		f := tc.DB().Features()
		if !f.SupportsCollationOnCharField() || m.TestCollation == "" {
			t.Skip("requires supports_collation_on_charfield and non_default collation")
		}
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_charfielddbcollation"},
		})
		ormtest.AssertNoError(t, err)
		want := "char_field = models.CharField(max_length=10, db_collation='" + m.TestCollation + "')"
		if f.InterpretsEmptyStringsAsNulls() {
			want = "char_field = models.CharField(max_length=10, db_collation='" + m.TestCollation + "', blank=True, null=True)"
		}
		if !strings.Contains(output, want) {
			t.Fatalf("expected %q in:\n%s", want, output)
		}
	})

	// 7
	run("test_text_field_db_collation", func(t *testing.T, tc *ormtest.TestCase) {
		f := tc.DB().Features()
		if !f.SupportsCollationOnTextField() || m.TestCollation == "" {
			t.Skip("requires supports_collation_on_textfield and non_default collation")
		}
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_textfielddbcollation"},
		})
		ormtest.AssertNoError(t, err)
		want := "text_field = models.TextField(db_collation='" + m.TestCollation + "')"
		if f.InterpretsEmptyStringsAsNulls() {
			want = "text_field = models.TextField(db_collation='" + m.TestCollation + "', blank=True, null=True)"
		}
		if !strings.Contains(output, want) {
			t.Fatalf("expected %q in:\n%s", want, output)
		}
	})

	// 8
	run("test_char_field_unlimited", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsUnlimitedCharField() {
			t.Skip("requires supports_unlimited_charfield")
		}
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_charfieldunlimited"},
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "char_field = models.CharField()") {
			t.Fatalf("expected char_field = models.CharField() in:\n%s", output)
		}
	})

	// 9
	run("test_number_field_types", func(t *testing.T, tc *ormtest.TestCase) {
		assertFieldType := makeFieldTypeAsserter(t, tc)
		ft := tc.DB().Features().IntrospectedFieldTypes()
		if ft["AutoField"] != "AutoField" {
			assertFieldType("id", "models."+ft["AutoField"]+"(primary_key=True)  # AutoField?")
		}
		assertFieldType("big_int_field", "models."+ft["BigIntegerField"]+"()")
		boolType := ft["BooleanField"]
		assertFieldType("bool_field", "models."+boolType+"()")
		assertFieldType("null_bool_field", "models."+boolType+"(blank=True, null=True)")

		if tc.DB().Backend().Vendor() != "sqlite" {
			assertFieldType("decimal_field", "models.DecimalField(max_digits=6, decimal_places=1)")
		} else {
			assertFieldType(
				"decimal_field",
				"models.DecimalField(max_digits=10, decimal_places=5)  "+
					"# max_digits and decimal_places have been guessed, "+
					"as this database handles decimal fields as float",
			)
		}

		assertFieldType("float_field", "models.FloatField()")
		assertFieldType("int_field", "models."+ft["IntegerField"]+"()")
		assertFieldType("pos_int_field", "models."+ft["PositiveIntegerField"]+"()")
		assertFieldType("pos_big_int_field", "models."+ft["PositiveBigIntegerField"]+"()")
		assertFieldType("pos_small_int_field", "models."+ft["PositiveSmallIntegerField"]+"()")
		assertFieldType("small_int_field", "models."+ft["SmallIntegerField"]+"()")
	})

	// 10
	run("test_attribute_name_not_python_keyword", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().CanIntrospectForeignKeys() {
			t.Skip("requires can_introspect_foreign_keys")
		}
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			TableNameFilter: inspectdbTablesOnly,
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "parent = models.ForeignKey('self', models.DO_NOTHING)") {
			t.Fatalf("missing self FK in:\n%s", output)
		}
		if strings.Contains(output, "from = models.ForeignKey(InspectdbPeople, models.DO_NOTHING)") {
			t.Fatalf("generated python keyword attribute name 'from':\n%s", output)
		}
		if !strings.Contains(output, "from_field = models.ForeignKey('InspectdbPeople', models.DO_NOTHING, db_column='from_id')") {
			t.Fatalf("missing from_field FK in:\n%s", output)
		}
		if !strings.Contains(output, "people_pk = models.OneToOneField(InspectdbPeople, models.DO_NOTHING, primary_key=True)") {
			t.Fatalf("missing people_pk OneToOneField in:\n%s", output)
		}
		if !strings.Contains(output, "people_unique = models.OneToOneField(InspectdbPeople, models.DO_NOTHING)") {
			t.Fatalf("missing people_unique OneToOneField in:\n%s", output)
		}
	})

	// 11
	run("test_foreign_key_to_field", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().CanIntrospectForeignKeys() {
			t.Skip("requires can_introspect_foreign_keys")
		}
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_foreignkeytofield"},
		})
		ormtest.AssertNoError(t, err)
		want := "to_field_fk = models.ForeignKey('InspectdbPeoplemoredata', models.DO_NOTHING, to_field='people_unique_id')"
		if !strings.Contains(output, want) {
			t.Fatalf("expected %q in:\n%s", want, output)
		}
	})

	// 12
	run("test_digits_column_name_introspection", func(t *testing.T, tc *ormtest.TestCase) {
		charType := tc.DB().Features().IntrospectedFieldTypes()["CharField"]
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_digitsincolumnname"},
		})
		ormtest.AssertNoError(t, err)
		if strings.Contains(output, "    123 = models."+charType) {
			t.Fatalf("generated field name which is a number:\n%s", output)
		}
		if !strings.Contains(output, "number_123 = models."+charType) {
			t.Fatalf("missing number_123 in:\n%s", output)
		}
		if strings.Contains(output, "    4extra = models."+charType) || strings.Contains(output, "    45extra = models."+charType) {
			t.Fatalf("generated field name starting with a digit:\n%s", output)
		}
		if !strings.Contains(output, "number_4extra = models."+charType) || !strings.Contains(output, "number_45extra = models."+charType) {
			t.Fatalf("missing number_4extra / number_45extra in:\n%s", output)
		}
	})

	// 13
	run("test_special_column_name_introspection", func(t *testing.T, tc *ormtest.TestCase) {
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			TableNameFilter: specialTableOnly,
		})
		ormtest.AssertNoError(t, err)
		baseName := backend.IdentifierConverter(tc.DB().Introspection(), "Field")
		intType := tc.DB().Features().IntrospectedFieldTypes()["IntegerField"]
		checks := []string{
			"field = models." + intType + "()",
			"field_field = models." + intType + "(db_column='" + baseName + "_')",
			"field_field_0 = models." + intType + "(db_column='" + baseName + "__')",
			"field_field_1 = models." + intType + "(db_column='__field')",
			"prc_x = models." + intType + "(db_column='prc(%) x')",
			"tamaño = models." + intType + "()",
		}
		for _, want := range checks {
			if !strings.Contains(output, want) {
				t.Fatalf("missing %q in:\n%s", want, output)
			}
		}
	})

	// 14
	run("test_table_name_introspection", func(t *testing.T, tc *ormtest.TestCase) {
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			TableNameFilter: specialTableOnly,
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "class InspectdbSpecialTableName(models.Model):") {
			t.Fatalf("expected InspectdbSpecialTableName in:\n%s", output)
		}
	})

	// 15
	run("test_custom_normalize_table_name", func(t *testing.T, tc *ormtest.TestCase) {
		pascalOnly := func(tableName string) bool {
			return strings.HasPrefix(tableName, "inspectdb_pascal")
		}
		ignoresCase := tc.DB().Features().IgnoresTableNameCase()
		customNorm := func(tableName string) string {
			parts := strings.SplitN(tableName, ".", 2)
			norm := parts[len(parts)-1]
			if ignoresCase {
				norm = strings.ToLower(norm)
			}
			return norm
		}
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			TableNameFilter:    pascalOnly,
			NormalizeTableName: customNorm,
		})
		ormtest.AssertNoError(t, err)
		expected := "PascalCase"
		if ignoresCase {
			expected = "pascalcase"
		}
		if !strings.Contains(output, "class "+expected+"(models.Model):") {
			t.Fatalf("expected class %s(models.Model) in:\n%s", expected, output)
		}
	})

	// 16
	run("test_table_with_func_unique_constraint", func(t *testing.T, tc *ormtest.TestCase) {
		if !tc.DB().Features().SupportsExpressionIndexes() {
			t.Skip("requires supports_expression_indexes")
		}
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_funcuniqueconstraint"},
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "class InspectdbFuncuniqueconstraint(models.Model):") {
			t.Fatalf("expected InspectdbFuncuniqueconstraint in:\n%s", output)
		}
	})

	// 17
	run("test_managed_models", func(t *testing.T, tc *ormtest.TestCase) {
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_columntypes"},
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "        managed = False") {
			t.Fatalf("expected managed = False in:\n%s", output)
		}
	})

	// 18
	run("test_unique_together_meta", func(t *testing.T, tc *ormtest.TestCase) {
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_uniquetogether"},
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "    unique_together = (('") {
			t.Fatalf("expected unique_together in:\n%s", output)
		}
		matches := uniqueRe.FindAllStringSubmatch(output, -1)
		if len(matches) != 1 {
			t.Fatalf("expected 1 unique_together line, got %d in:\n%s", len(matches), output)
		}
		fields := matches[0][1]
		for _, want := range []string{
			"('field1', 'field2')",
			"('from_field', 'field1')",
			"('non_unique_column', 'non_unique_column_0')",
		} {
			if !strings.Contains(fields, want) {
				t.Fatalf("missing %s in unique_together %q", want, fields)
			}
		}
	})

	// 19
	run("test_unsupported_unique_together", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL specific SQL")
		}
		_, err := tc.DB().ExecContext(
			tc.Ctx(),
			"CREATE UNIQUE INDEX Findex ON "+m.PeopleMoreData.DBTable+" (id, people_unique_id, COALESCE(message_id, -1))",
		)
		ormtest.AssertNoError(t, err)

		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			TableNameFilter: func(tn string) bool {
				return strings.HasPrefix(tn, m.PeopleMoreData.DBTable)
			},
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "# A unique constraint could not be introspected.") {
			t.Fatalf("expected unsupported constraint comment in:\n%s", output)
		}
		matches := uniqueRe.FindAllStringSubmatch(output, -1)
		if len(matches) != 1 || matches[0][1] != "('id', 'people_unique')" {
			t.Fatalf("unique_together matches = %v, want [('id', 'people_unique')]\n%s", matches, output)
		}
	})

	// 20
	run("test_custom_fields", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "sqlite" {
			t.Skip("Only patched sqlite's data_types_reverse for this test")
		}
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_columntypes"},
			FieldTypeOverrides: map[string]string{
				"text":   "myfields.TextField",
				"bigint": "BigIntegerField",
			},
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "text_field = myfields.TextField()") {
			t.Fatalf("expected custom text_field in:\n%s", output)
		}
		if !strings.Contains(output, "big_int_field = models.BigIntegerField()") {
			t.Fatalf("expected big_int_field in:\n%s", output)
		}
	})

	// 21
	run("test_introspection_errors", func(t *testing.T, tc *ormtest.TestCase) {
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			TableListOverride: func(context.Context) ([]backend.TableInfo, error) {
				return []backend.TableInfo{{Name: "nonexistent", Type: "t"}}, nil
			},
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "# Unable to inspect table 'nonexistent'") {
			t.Fatalf("expected unable to inspect comment in:\n%s", output)
		}
		if !strings.Contains(output, "# The error was:") {
			t.Fatalf("expected error comment in:\n%s", output)
		}
	})

	// 22
	run("test_same_relations", func(t *testing.T, tc *ormtest.TestCase) {
		output, err := inspectdb.Inspect(tc.Ctx(), tc.DB().Backend(), tc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_message"},
		})
		ormtest.AssertNoError(t, err)
		want := "author = models.ForeignKey('InspectdbPeople', models.DO_NOTHING, related_name='inspectdbmessage_author_set')"
		if !strings.Contains(output, want) {
			t.Fatalf("expected %q in:\n%s", want, output)
		}
	})
}

func TestInspectDBTransactionalTests(t *testing.T) {
	probeDB, err := ormtest.OpenTestDB()
	ormtest.AssertNoError(t, err)
	testCollation := ""
	if probeDB.Features() != nil {
		testCollation = probeDB.Features().TestCollations()["non_default"]
	}
	_ = probeDB.Close()

	m := buildInspectModels(testCollation)
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry:    m.Registry,
		ModelFilter: inspectModelFilter,
	})

	run := func(name string, fn func(t *testing.T, ttc *ormtest.TransactionTestCase)) {
		suite.RunTransactionTestCase("InspectDBTransactionalTests/"+name, fn)
	}

	// 23
	run("test_include_views", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		ctx := ttc.Ctx()
		_, err := ttc.DB().ExecContext(ctx, "CREATE VIEW inspectdb_people_view AS SELECT id, name FROM inspectdb_people")
		ormtest.AssertNoError(t, err)
		t.Cleanup(func() {
			_, _ = ttc.DB().ExecContext(context.Background(), "DROP VIEW IF EXISTS inspectdb_people_view")
		})

		viewModel := "class InspectdbPeopleView(models.Model):"
		viewManaged := "managed = False  # Created from a view."

		noViewsOut, err := inspectdb.Inspect(ctx, ttc.DB().Backend(), ttc.DB(), inspectdb.Options{
			TableNameFilter: inspectdbViewsOnly,
		})
		ormtest.AssertNoError(t, err)
		if strings.Contains(noViewsOut, viewModel) || strings.Contains(noViewsOut, viewManaged) {
			t.Fatalf("did not expect view in:\n%s", noViewsOut)
		}

		withViewsOut, err := inspectdb.Inspect(ctx, ttc.DB().Backend(), ttc.DB(), inspectdb.Options{
			TableNameFilter: inspectdbViewsOnly,
			IncludeViews:    true,
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(withViewsOut, viewModel) || !strings.Contains(withViewsOut, viewManaged) {
			t.Fatalf("expected view and managed comment in:\n%s", withViewsOut)
		}
	})

	// 24
	run("test_include_materialized_views", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if !ttc.DB().Features().CanIntrospectMaterializedViews() {
			t.Skip("requires can_introspect_materialized_views")
		}
		ctx := ttc.Ctx()
		_, err := ttc.DB().ExecContext(ctx, "CREATE MATERIALIZED VIEW inspectdb_people_materialized AS SELECT id, name FROM inspectdb_people")
		ormtest.AssertNoError(t, err)
		t.Cleanup(func() {
			_, _ = ttc.DB().ExecContext(context.Background(), "DROP MATERIALIZED VIEW IF EXISTS inspectdb_people_materialized")
		})

		viewModel := "class InspectdbPeopleMaterialized(models.Model):"
		viewManaged := "managed = False  # Created from a view."

		noViewsOut, err := inspectdb.Inspect(ctx, ttc.DB().Backend(), ttc.DB(), inspectdb.Options{
			TableNameFilter: inspectdbViewsOnly,
		})
		ormtest.AssertNoError(t, err)
		if strings.Contains(noViewsOut, viewModel) || strings.Contains(noViewsOut, viewManaged) {
			t.Fatalf("did not expect materialized view in:\n%s", noViewsOut)
		}

		withViewsOut, err := inspectdb.Inspect(ctx, ttc.DB().Backend(), ttc.DB(), inspectdb.Options{
			TableNameFilter: inspectdbViewsOnly,
			IncludeViews:    true,
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(withViewsOut, viewModel) || !strings.Contains(withViewsOut, viewManaged) {
			t.Fatalf("expected materialized view and managed comment in:\n%s", withViewsOut)
		}
	})

	// 25
	run("test_include_partitions", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if ttc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL specific SQL")
		}
		ctx := ttc.Ctx()
		_, err := ttc.DB().ExecContext(ctx, `
			CREATE TABLE inspectdb_partition_parent (name text not null)
			PARTITION BY LIST (left(upper(name), 1))
		`)
		ormtest.AssertNoError(t, err)
		_, err = ttc.DB().ExecContext(ctx, `
			CREATE TABLE inspectdb_partition_child
			PARTITION OF inspectdb_partition_parent
			FOR VALUES IN ('A', 'B', 'C')
		`)
		ormtest.AssertNoError(t, err)
		t.Cleanup(func() {
			_, _ = ttc.DB().ExecContext(context.Background(), "DROP TABLE IF EXISTS inspectdb_partition_child")
			_, _ = ttc.DB().ExecContext(context.Background(), "DROP TABLE IF EXISTS inspectdb_partition_parent")
		})

		parentModel := "class InspectdbPartitionParent(models.Model):"
		childModel := "class InspectdbPartitionChild(models.Model):"
		partManaged := "managed = False  # Created from a partition."

		noPartOut, err := inspectdb.Inspect(ctx, ttc.DB().Backend(), ttc.DB(), inspectdb.Options{
			TableNameFilter: inspectdbTablesOnly,
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(noPartOut, parentModel) || strings.Contains(noPartOut, childModel) || strings.Contains(noPartOut, partManaged) {
			t.Fatalf("unexpected partition output without flag:\n%s", noPartOut)
		}

		withPartOut, err := inspectdb.Inspect(ctx, ttc.DB().Backend(), ttc.DB(), inspectdb.Options{
			TableNameFilter:   inspectdbTablesOnly,
			IncludePartitions: true,
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(withPartOut, parentModel) || !strings.Contains(withPartOut, childModel) || !strings.Contains(withPartOut, partManaged) {
			t.Fatalf("expected partition models and managed comment in:\n%s", withPartOut)
		}
	})

	// 26
	run("test_foreign_data_wrapper", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		if ttc.DB().Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL specific SQL")
		}
		ctx := ttc.Ctx()
		if _, err := ttc.DB().ExecContext(ctx, "CREATE EXTENSION IF NOT EXISTS file_fdw"); err != nil {
			t.Skipf("file_fdw extension unavailable: %v", err)
		}
		_, err := ttc.DB().ExecContext(ctx, "CREATE SERVER IF NOT EXISTS inspectdb_server FOREIGN DATA WRAPPER file_fdw")
		ormtest.AssertNoError(t, err)
		_, err = ttc.DB().ExecContext(ctx, `
			CREATE FOREIGN TABLE inspectdb_iris_foreign_table (
				petal_length real,
				petal_width real,
				sepal_length real,
				sepal_width real
			) SERVER inspectdb_server OPTIONS (
				program 'echo 1,2,3,4',
				format 'csv'
			)
		`)
		ormtest.AssertNoError(t, err)
		t.Cleanup(func() {
			_, _ = ttc.DB().ExecContext(context.Background(), "DROP FOREIGN TABLE IF EXISTS inspectdb_iris_foreign_table")
			_, _ = ttc.DB().ExecContext(context.Background(), "DROP SERVER IF EXISTS inspectdb_server")
			_, _ = ttc.DB().ExecContext(context.Background(), "DROP EXTENSION IF EXISTS file_fdw")
		})

		output, err := inspectdb.Inspect(ctx, ttc.DB().Backend(), ttc.DB(), inspectdb.Options{
			TableNameFilter: inspectdbTablesOnly,
		})
		ormtest.AssertNoError(t, err)
		if !strings.Contains(output, "class InspectdbIrisForeignTable(models.Model):") || !strings.Contains(output, "managed = False") {
			t.Fatalf("expected foreign table model in:\n%s", output)
		}
	})

	// 27
	run("test_composite_primary_key", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		output, err := inspectdb.Inspect(ttc.Ctx(), ttc.DB().Backend(), ttc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_compositepkmodel"},
		})
		ormtest.AssertNoError(t, err)
		intType := ttc.DB().Features().IntrospectedFieldTypes()["IntegerField"]
		if !strings.Contains(output, "pk = models.CompositePrimaryKey('column_1', 'column_2')") {
			t.Fatalf("expected CompositePrimaryKey in:\n%s", output)
		}
		if !strings.Contains(output, "column_1 = models."+intType+"()") || !strings.Contains(output, "column_2 = models."+intType+"()") {
			t.Fatalf("expected column_1 and column_2 in:\n%s", output)
		}
	})

	// 28
	run("test_composite_primary_key_not_unique_together", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		output, err := inspectdb.Inspect(ttc.Ctx(), ttc.DB().Backend(), ttc.DB(), inspectdb.Options{
			Tables: []string{"inspectdb_compositepkmodel"},
		})
		ormtest.AssertNoError(t, err)
		if strings.Contains(output, "unique_together") {
			t.Fatalf("did not expect unique_together for composite PK:\n%s", output)
		}
	})
}
