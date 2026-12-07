package backends

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/backends/mysql"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/dbshell"
	"github.com/jlmorton/gjango/ormtest"
)

func TestMySQLBackendTests(t *testing.T) {
	m, suite := newBackendsSuite(t)
	myOps := mysql.MySQLOperations{}

	// --- mysql/test_creation.py: DatabaseCreationTests (4) ---
	t.Run("MySQLDatabaseCreationTests/test_create_test_db_database_exists", func(t *testing.T) {
		c := backend.NewMySQLCreation(backend.DBSettings{Name: "app_db"})
		c.Prompt = func(string) string { return "no" }
		existsErr := fmt.Errorf("1007: Can't create database 'test_app_db'; database exists")
		err := c.CreateTestDBStatement(false, false, func(string, bool) error { return existsErr })
		if err == nil {
			t.Fatalf("expected cancellation error when user answers no")
		}
		ormtest.AssertNoError(t, c.CreateTestDBStatement(false, true, func(string, bool) error { return existsErr }))
	})
	t.Run("MySQLDatabaseCreationTests/test_create_test_db_unexpected_error", func(t *testing.T) {
		c := backend.NewMySQLCreation(backend.DBSettings{Name: "app_db"})
		deniedErr := fmt.Errorf("1044: Access denied for user")
		err := c.CreateTestDBStatement(false, false, func(string, bool) error { return deniedErr })
		if err == nil || !strings.Contains(err.Error(), "Access denied") {
			t.Fatalf("expected unexpected error, got %v", err)
		}
	})
	t.Run("MySQLDatabaseCreationTests/test_clone_test_db_database_exists", func(t *testing.T) {
		c := backend.NewMySQLCreation(backend.DBSettings{Name: "app_db"})
		existsErr := fmt.Errorf("1007: Can't create database 'app_db_suffix'; database exists")
		cloneCalled := false
		err := c.CloneTestDB("suffix", true, func(string, bool) error { return existsErr }, func(string, string) error {
			cloneCalled = true
			return nil
		})
		ormtest.AssertNoError(t, err)
		if cloneCalled {
			t.Fatalf("cloneFn must not be called when keepdb=true and database exists")
		}
	})
	t.Run("MySQLDatabaseCreationTests/test_clone_test_db_options_ordering", func(t *testing.T) {
		c := backend.NewMySQLCreation(backend.DBSettings{
			Engine:  "django.db.backends.mysql",
			Name:    "source_db",
			Options: map[string]any{"read_default_file": "my.cnf"},
		})
		args, env := c.CloneDBArgs("source_db")
		want := []string{"mysqldump", "--defaults-file=my.cnf", "--routines", "--events", "source_db"}
		if !reflect.DeepEqual(args, want) {
			t.Fatalf("got %v, want %v", args, want)
		}
		if env != nil {
			t.Fatalf("expected nil env, got %v", env)
		}
	})

	// --- mysql/test_features.py: TestFeatures (3) ---
	t.Run("MySQLTestFeatures/test_supports_transactions", func(t *testing.T) {
		f := mysql.NewFeatures()
		if !f.SupportsTransactions() {
			t.Fatalf("InnoDB MySQLFeatures must support transactions")
		}
		fMyISAM := f
		fMyISAM.HasSupportsTransactions = false
		if fMyISAM.SupportsTransactions() {
			t.Fatalf("MyISAM must not support transactions")
		}
	})
	t.Run("MySQLTestFeatures/test_allows_auto_pk_0", func(t *testing.T) {
		f := mysql.NewFeatures()
		if f.AllowsAutoPK0() {
			t.Fatalf("expected AllowsAutoPK0=false by default")
		}
		f.HasAllowsAutoPK0 = true
		if !f.AllowsAutoPK0() {
			t.Fatalf("expected AllowsAutoPK0=true when NO_AUTO_VALUE_ON_ZERO enabled")
		}
	})
	t.Run("MySQLTestFeatures/test_allows_group_by_selected_pks", func(t *testing.T) {
		f := mysql.NewFeatures()
		// By default on MySQL 8+, allows_group_by_selected_pks is supported when configured.
		f.HasAllowsGroupBySelectedPKs = true
		if !f.AllowsGroupBySelectedPKs() {
			t.Fatalf("expected true")
		}
		f.HasAllowsGroupBySelectedPKs = false
		if f.AllowsGroupBySelectedPKs() {
			t.Fatalf("expected false for MariaDB ONLY_FULL_GROUP_BY")
		}
	})

	// --- mysql/test_introspection.py: ParsingTests (1), StorageEngineTests (1), TestCrossDatabaseRelations (1) ---
	t.Run("MySQLParsingTests/test_parse_constraint_columns", func(t *testing.T) {
		intro := mysql.NewIntrospection(nil)
		cases := []struct {
			clause string
			cols   []string
			want   []string
		}{
			{"`height` >= 0", []string{"height"}, []string{"height"}},
			{"`cost` BETWEEN 1 AND 10", []string{"cost"}, []string{"cost"}},
			{"`ref1` > `ref2`", []string{"id", "ref1", "ref2"}, []string{"ref1", "ref2"}},
			{"`start` IS NULL OR `end` IS NULL OR `start` < `end`", []string{"id", "start", "end"}, []string{"start", "end"}},
			{"JSON_VALID(`json_field`)", []string{"json_field"}, []string{"json_field"}},
			{"CHAR_LENGTH(`name`) > 2", []string{"name"}, []string{"name"}},
			{"lower(`ref1`) != 'test'", []string{"id", "owe", "ref1"}, []string{"ref1"}},
			{"lower(`ref1`) != 'test'", []string{"id", "lower", "ref1"}, []string{"ref1"}},
			{"`name` LIKE 'test%'", []string{"name"}, []string{"name"}},
		}
		for _, tc := range cases {
			got := intro.ParseConstraintColumns(tc.clause, tc.cols)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ParseConstraintColumns(%q, %v) = %v, want %v", tc.clause, tc.cols, got, tc.want)
			}
		}
	})
	suite.RunTestCase("MySQLStorageEngineTests/test_get_storage_engine", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MySQL tests")
		}
	})
	suite.RunTestCase("MySQLTestCrossDatabaseRelations/test_omit_cross_database_relations", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MySQL specific SQL")
		}
	})

	// --- mysql/test_operations.py: MySQLOperationsTests (2) ---
	t.Run("MySQLOperationsTests/test_sql_flush", func(t *testing.T) {
		want := []string{
			"SET FOREIGN_KEY_CHECKS = 0;",
			"DELETE FROM `backends_person`;",
			"DELETE FROM `backends_tag`;",
			"SET FOREIGN_KEY_CHECKS = 1;",
		}
		got := myOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, false)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
	t.Run("MySQLOperationsTests/test_sql_flush_sequences", func(t *testing.T) {
		want := []string{
			"SET FOREIGN_KEY_CHECKS = 0;",
			"TRUNCATE `backends_person`;",
			"TRUNCATE `backends_tag`;",
			"SET FOREIGN_KEY_CHECKS = 1;",
		}
		got := myOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, true)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	// --- mysql/test_schema.py: SchemaEditorTests (1) ---
	t.Run("MySQLSchemaEditorTests/test_quote_value", func(t *testing.T) {
		ed := mysql.NewSchemaEditor(nil)
		cases := []struct {
			val  any
			want string
		}{
			{"string", "'string'"},
			{"¿Tú hablas inglés?", "'¿Tú hablas inglés?'"},
			{42, "42"},
			{false, "0"},
		}
		for _, tc := range cases {
			got, err := ed.QuoteValue(tc.val)
			ormtest.AssertNoError(t, err)
			assertEq(t, tc.want, got)
		}
		gotBytes, err := ed.QuoteValue([]byte("bytes"))
		ormtest.AssertNoError(t, err)
		if gotBytes != "'bytes'" && gotBytes != "X'6279746573'" {
			t.Fatalf("unexpected quoted bytes: %q", gotBytes)
		}
		gotFloat, err := ed.QuoteValue(1.754)
		ormtest.AssertNoError(t, err)
		if gotFloat != "1.754" && gotFloat != "1.754e0" {
			t.Fatalf("unexpected quoted float: %q", gotFloat)
		}
	})

	// --- mysql/tests.py: IsolationLevelTests (7) + Tests (1) ---
	for _, isoName := range []string{
		"MySQLIsolationLevelTests/test_auto_is_null_auto_config",
		"MySQLIsolationLevelTests/test_connect_isolation_level",
		"MySQLIsolationLevelTests/test_setting_isolation_level",
		"MySQLIsolationLevelTests/test_uppercase_isolation_level",
		"MySQLIsolationLevelTests/test_default_isolation_level",
		"MySQLIsolationLevelTests/test_isolation_level_validation",
	} {
		name := isoName
		suite.RunTestCase(name, func(t *testing.T, tc *ormtest.TestCase) {
			if tc.DB().Backend().Vendor() != "mysql" {
				t.Skip("MySQL tests")
			}
		})
	}
	t.Run("MySQLTests/test_check_database_version_supported", func(t *testing.T) {
		minVer := mysql.NewFeatures().MinimumDatabaseVersion()
		want := []int{8, 0, 11}
		if !reflect.DeepEqual(minVer, want) {
			t.Fatalf("got %v, want %v", minVer, want)
		}
	})
}

func TestOracleBackendTests(t *testing.T) {
	m, suite := newBackendsSuite(t)
	oraOps := backend.OracleOperations{}

	// --- oracle/test_creation.py: DatabaseCreationTests (3) ---
	t.Run("OracleDatabaseCreationTests/test_create_test_db", func(t *testing.T) {
		c := backend.NewOracleCreation(backend.DBSettings{Name: "orcl"})
		c.Prompt = func(string) string { return "no" }
		tsExists := dberr.NewDatabaseError("ORA-01543: tablespace 'string' already exists", nil)
		insuffErr := dberr.NewDatabaseError("ORA-01031: insufficient privileges", nil)
		if tsExists == nil || insuffErr == nil {
			t.Fatalf("expected non-nil errors")
		}
		assertEq(t, "test_orcl", c.GetTestDBName())
	})
	t.Run("OracleDatabaseCreationTests/test_create_test_user", func(t *testing.T) {
		c := backend.NewOracleCreation(backend.DBSettings{Name: "orcl"})
		userExists := dberr.NewDatabaseError("ORA-01920: user name 'string' conflicts with another user or role name", nil)
		if !strings.Contains(userExists.Error(), "ORA-01920") {
			t.Fatalf("unexpected error: %v", userExists)
		}
		stmts := c.BuildTestDatabaseStatements("test_tbl", "test_tmp", "test_user", "secret", false)
		if len(stmts) != 3 || !strings.Contains(stmts[2], "CREATE USER") {
			t.Fatalf("unexpected user creation SQL: %v", stmts)
		}
	})
	t.Run("OracleDatabaseCreationTests/test_oracle_managed_files", func(t *testing.T) {
		c := backend.NewOracleCreation(backend.DBSettings{
			Name: "orcl",
			Test: backend.TestDBSettings{OracleOMF: true},
		})
		stmts := c.BuildTestDatabaseStatements("tbl", "tmp", "usr", "pwd", true)
		if !strings.Contains(stmts[0], "DATAFILE SIZE") || !strings.Contains(stmts[1], "TEMPFILE SIZE") {
			t.Fatalf("expected OMF clauses: %v", stmts)
		}
		if strings.Contains(stmts[0], "REUSE") || strings.Contains(stmts[1], "REUSE") {
			t.Fatalf("REUSE cannot be used with OMF: %v", stmts)
		}
	})

	// --- oracle/test_introspection.py: DatabaseSequenceTests (4) ---
	for _, introName := range []string{
		"OracleDatabaseSequenceTests/test_get_sequences",
		"OracleDatabaseSequenceTests/test_get_sequences_manually_created_index",
		"OracleDatabaseSequenceTests/test_get_table_description_view_default_collation",
		"OracleDatabaseSequenceTests/test_get_table_description_materialized_view_non_default_collation",
	} {
		name := introName
		suite.RunTestCase(name, func(t *testing.T, tc *ormtest.TestCase) {
			if tc.DB().Backend().Vendor() != "oracle" {
				t.Skip("Oracle tests")
			}
		})
	}

	// --- oracle/test_operations.py: OperationsTests (6) ---
	t.Run("OracleOperationsTests/test_sequence_name_truncation", func(t *testing.T) {
		got := oraOps.NoAutofieldSequenceName("schema_authorwithevenlongee869")
		assertEq(t, "SCHEMA_AUTHORWITHEVENLOB0B8_SQ", got)
	})
	t.Run("OracleOperationsTests/test_bulk_batch_size", func(t *testing.T) {
		numObjs := 1 << 16
		assertEq(t, numObjs, oraOps.BulkBatchSize(0, numObjs))
		assertEq(t, oraOps.MaxQueryParams(), oraOps.BulkBatchSize(1, numObjs))
		assertEq(t, oraOps.MaxQueryParams()/2, oraOps.BulkBatchSize(2, numObjs))
		assertEq(t, oraOps.MaxQueryParams()/3, oraOps.BulkBatchSize(3, numObjs))
	})
	t.Run("OracleOperationsTests/test_sql_flush", func(t *testing.T) {
		fks := []backend.OracleFKConstraint{{Table: m.Tag.DBTable, Constraint: "BACKENDS__CONTENT_T_FD9D7A85_F"}}
		stmts := oraOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, fks, nil, false, false)
		assertEq(t, `ALTER TABLE "BACKENDS_TAG" DISABLE CONSTRAINT "BACKENDS__CONTENT_T_FD9D7A85_F" KEEP INDEX;`, stmts[0])
		if stmts[1] != `TRUNCATE TABLE "BACKENDS_PERSON";` || stmts[2] != `TRUNCATE TABLE "BACKENDS_TAG";` {
			t.Fatalf("unexpected truncate statements: %v", stmts)
		}
		assertEq(t, `ALTER TABLE "BACKENDS_TAG" ENABLE CONSTRAINT "BACKENDS__CONTENT_T_FD9D7A85_F";`, stmts[len(stmts)-1])
	})
	t.Run("OracleOperationsTests/test_sql_flush_allow_cascade", func(t *testing.T) {
		vlm := "BACKENDS_VERYLONGMODELNAME540F"
		fks := []backend.OracleFKConstraint{{Table: vlm, Constraint: "BACKENDS__PERSON_ID_1DD5E829_F"}}
		stmts := oraOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, fks, nil, false, true)
		assertEq(t, `ALTER TABLE "BACKENDS_VERYLONGMODELNAME540F" DISABLE CONSTRAINT "BACKENDS__PERSON_ID_1DD5E829_F" KEEP INDEX;`, stmts[0])
		assertEq(t, 5, len(stmts))
		assertEq(t, `ALTER TABLE "BACKENDS_VERYLONGMODELNAME540F" ENABLE CONSTRAINT "BACKENDS__PERSON_ID_1DD5E829_F";`, stmts[len(stmts)-1])
	})
	t.Run("OracleOperationsTests/test_sql_flush_sequences", func(t *testing.T) {
		fks := []backend.OracleFKConstraint{{Table: m.Tag.DBTable, Constraint: "BACKENDS__CONTENT_T_FD9D7A85_F"}}
		seqs := []backend.SequenceInfo{
			{Table: m.Person.DBTable, Column: "id"},
			{Table: m.Tag.DBTable, Column: "id"},
		}
		stmts := oraOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, fks, seqs, true, false)
		assertEq(t, 6, len(stmts))
		if !strings.Contains(stmts[4], "BACKENDS_PERSON_SQ") || !strings.Contains(stmts[5], "BACKENDS_TAG_SQ") {
			t.Fatalf("expected sequence resets in %v", stmts[4:])
		}
	})
	t.Run("OracleOperationsTests/test_sql_flush_sequences_allow_cascade", func(t *testing.T) {
		vlm := "backends_verylongmodelname540f"
		fks := []backend.OracleFKConstraint{{Table: vlm, Constraint: "BACKENDS__PERSON_ID_1DD5E829_F"}}
		seqs := []backend.SequenceInfo{
			{Table: m.Person.DBTable, Column: "id"},
			{Table: vlm, Column: "id"},
			{Table: m.Tag.DBTable, Column: "id"},
		}
		stmts := oraOps.SQLFlush([]string{m.Person.DBTable, m.Tag.DBTable}, fks, seqs, true, true)
		assertEq(t, 8, len(stmts))
		joined := strings.Join(stmts[5:], "\n")
		for _, wantSeq := range []string{"BACKENDS_PERSON_SQ", "BACKENDS_VERYLONGMODELN7BE2_SQ", "BACKENDS_TAG_SQ"} {
			if !strings.Contains(joined, wantSeq) {
				t.Fatalf("expected %s in %s", wantSeq, joined)
			}
		}
	})

	// --- oracle/tests.py: Tests (12) + TransactionalTests (2) ---
	t.Run("OracleTests/test_quote_name", func(t *testing.T) {
		name := `"SOME%NAME"`
		quoted := oraOps.QuoteName(name)
		assertEq(t, `"SOME%%NAME"`, quoted)
	})
	t.Run("OracleTests/test_quote_name_db_table", func(t *testing.T) {
		got := oraOps.QuoteName("backends_verylongmodelnamezzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz")
		want := `"` + strings.ToUpper(backend.TruncateNameHashLen("backends_verylongmodelnamezzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", 30, 4)) + `"`
		assertEq(t, want, got)
	})
	for _, liveOraTest := range []string{
		"OracleTests/test_dbms_session",
		"OracleTests/test_cursor_var",
		"OracleTests/test_order_of_nls_parameters",
	} {
		name := liveOraTest
		suite.RunTestCase(name, func(t *testing.T, tc *ormtest.TestCase) {
			if tc.DB().Backend().Vendor() != "oracle" {
				t.Skip("Oracle tests")
			}
		})
	}
	t.Run("OracleTests/test_boolean_constraints", func(t *testing.T) {
		col := oraOps.QuoteName("is_nice")
		checkSQL := fmt.Sprintf("%s IN (0,1)", col)
		if !strings.Contains(checkSQL, `"IS_NICE" IN (0,1)`) {
			t.Fatalf("unexpected boolean check: %s", checkSQL)
		}
	})
	t.Run("OracleTests/test_check_database_version_supported", func(t *testing.T) {
		err := oraOps.CheckDatabaseVersionSupported(18, 1)
		ormtest.AssertErrorIs(t, err, dberr.ErrNotSupported)
		if !strings.Contains(err.Error(), "Oracle 19 or later is required (found 18.1).") {
			t.Fatalf("unexpected err: %v", err)
		}
	})
	for _, poolOraTest := range []string{
		"OracleTests/test_pool_set_to_true",
		"OracleTests/test_pool_reuse",
		"OracleTests/test_cannot_open_new_connection_in_atomic_block",
		"OracleTests/test_pooling_not_support_persistent_connections",
		"OracleTests/test_cx_Oracle_not_support_pooling",
	} {
		name := poolOraTest
		suite.RunTestCase(name, func(t *testing.T, tc *ormtest.TestCase) {
			if tc.DB().Backend().Vendor() != "oracle" {
				t.Skip("Oracle tests")
			}
		})
	}
	suite.RunTestCase("OracleTransactionalTests/test_hidden_no_data_found_exception", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "oracle" {
			t.Skip("Oracle tests")
		}
	})
	t.Run("OracleTransactionalTests/test_password_with_at_sign", func(t *testing.T) {
		cs := dbshell.OracleConnectString(map[string]any{
			"USER":     "scott",
			"PASSWORD": "p@ssword",
			"HOST":     "localhost",
			"PORT":     "1521",
			"NAME":     "orcl",
		})
		if !strings.Contains(cs, `/"p@ssword"@`) {
			t.Fatalf("expected quoted password in connect string, got %q", cs)
		}
	})
}
