package backend

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jlmorton/gjango/db/dberr"
)

// TestDatabasePrefix is prepended to production database names when generating
// default test database names, matching django.db.backends.base.creation.TEST_DATABASE_PREFIX.
const TestDatabasePrefix = "test_"

// ErrImproperlyConfigured indicates invalid database configuration.
var ErrImproperlyConfigured = errors.New("ImproperlyConfigured")

// DBSettings models Django's connection.settings_dict subset used by Creation.
type DBSettings struct {
	Engine  string
	Name    string
	User    string
	Passwd  string
	Host    string
	Port    string
	Alias   string
	Options map[string]any
	Test    TestDBSettings
}

// TestDBSettings models settings_dict["TEST"].
type TestDBSettings struct {
	Name        string
	Charset     string
	Collation   string
	Template    string
	Migrate     *bool
	Dependencies []string
	CreateDB    *bool
	OracleOMF   bool
}

// CreationSQLExecutor executes creation/destruction statements and can inspect
// errors (used for test mocking just like Django's _execute_create_test_db).
type CreationSQLExecutor func(stmt string, keepDB bool) error

// PromptFunc prompts the user for confirmation when destroying an existing test DB.
type PromptFunc func(msg string) string

// BaseCreation implements Django's BaseDatabaseCreation helpers.
type BaseCreation struct {
	Settings    DBSettings
	Vendor      string
	QuoteNameFn func(string) string
	Prompt      PromptFunc
	LogFn       func(string)
}

// NewBaseCreation returns a BaseCreation configured for settings and vendor.
func NewBaseCreation(settings DBSettings, vendor string, quoteFn func(string) string) *BaseCreation {
	return &BaseCreation{
		Settings:    settings,
		Vendor:      vendor,
		QuoteNameFn: quoteFn,
	}
}

func (c *BaseCreation) quoteName(name string) string {
	if c.QuoteNameFn != nil {
		return c.QuoteNameFn(name)
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// GetTestDBName returns TEST.Name if non-empty, otherwise "test_" + Name.
func (c *BaseCreation) GetTestDBName() string {
	if c.Settings.Test.Name != "" {
		return c.Settings.Test.Name
	}
	return TestDatabasePrefix + c.Settings.Name
}

// TestDBSignature returns the (host, port, engine, testDBName) tuple matching
// BaseDatabaseCreation.test_db_signature.
func (c *BaseCreation) TestDBSignature() [4]string {
	return [4]string{
		c.Settings.Host,
		c.Settings.Port,
		c.Settings.Engine,
		c.GetTestDBName(),
	}
}

// SQLTableCreationSuffix returns any suffix needed on CREATE DATABASE / CREATE TABLE.
func (c *BaseCreation) SQLTableCreationSuffix() (string, error) {
	return "", nil
}

// PostgresCreation implements PostgreSQL-specific test database creation helpers.
type PostgresCreation struct {
	BaseCreation
}

// NewPostgresCreation creates a PostgresCreation helper.
func NewPostgresCreation(settings DBSettings) *PostgresCreation {
	return &PostgresCreation{
		BaseCreation: BaseCreation{
			Settings: settings,
			Vendor:   "postgresql",
			QuoteNameFn: func(name string) string {
				if strings.HasPrefix(name, `"`) && strings.HasSuffix(name, `"`) {
					return name
				}
				return `"` + name + `"`
			},
		},
	}
}

func (p *PostgresCreation) getDatabaseCreateSuffix(encoding, template string) string {
	var parts []string
	if encoding != "" {
		parts = append(parts, fmt.Sprintf("ENCODING '%s'", encoding))
	}
	if template != "" {
		parts = append(parts, fmt.Sprintf("TEMPLATE %s", p.quoteName(template)))
	}
	if len(parts) == 0 {
		return ""
	}
	return "WITH " + strings.Join(parts, " ")
}

// SQLTableCreationSuffix returns PostgreSQL CREATE DATABASE suffix, returning
// ErrImproperlyConfigured if TEST.Collation is set.
func (p *PostgresCreation) SQLTableCreationSuffix() (string, error) {
	if p.Settings.Test.Collation != "" {
		return "", fmt.Errorf("%w: PostgreSQL does not support collation setting at database creation time.", ErrImproperlyConfigured)
	}
	return p.getDatabaseCreateSuffix(p.Settings.Test.Charset, p.Settings.Test.Template), nil
}

// CreateTestDBStatement builds the CREATE DATABASE SQL and handles duplicate/permission errors.
func (p *PostgresCreation) CreateTestDBStatement(autoclobber, keepDB bool, exec CreationSQLExecutor) error {
	suffix, err := p.SQLTableCreationSuffix()
	if err != nil {
		return err
	}
	dbName := p.quoteName(p.GetTestDBName())
	stmt := "CREATE DATABASE " + dbName
	if suffix != "" {
		stmt += " " + suffix
	}
	err = exec(stmt, keepDB)
	if err == nil {
		return nil
	}
	var dbErr *dberr.DatabaseError
	isDup := errors.As(err, &dbErr) && strings.Contains(strings.ToLower(dbErr.Message), "already exists")
	if !isDup {
		isDup = strings.Contains(strings.ToLower(err.Error()), "already exists")
	}
	if !isDup {
		return fmt.Errorf("Got an error creating the test database: %w", err)
	}
	if keepDB {
		return nil
	}
	if !autoclobber {
		confirm := "no"
		if p.Prompt != nil {
			confirm = p.Prompt(fmt.Sprintf("Type 'yes' if you would like to try deleting the test database '%s', or 'no' to cancel: ", dbName))
		}
		if confirm != "yes" {
			return errors.New("Tests cancelled.")
		}
	}
	if dropErr := exec("DROP DATABASE "+dbName, keepDB); dropErr != nil {
		return fmt.Errorf("Got an error destroying the old test database: %w", dropErr)
	}
	return exec(stmt, keepDB)
}

// SQLiteCreation implements SQLite-specific test database creation & cloning helpers.
type SQLiteCreation struct {
	BaseCreation
	StartMethod string // "fork", "spawn", "forkserver", etc.
}

// NewSQLiteCreation creates a SQLiteCreation helper.
func NewSQLiteCreation(settings DBSettings) *SQLiteCreation {
	return &SQLiteCreation{
		BaseCreation: BaseCreation{
			Settings: settings,
			Vendor:   "sqlite",
		},
		StartMethod: "fork",
	}
}

// IsInMemoryDB reports whether databaseName designates an in-memory SQLite DB.
func IsInMemoryDB(databaseName string) bool {
	return databaseName == ":memory:" || strings.Contains(databaseName, "mode=memory")
}

// GetTestDBName returns SQLite's test DB name, turning ":memory:" into a shared memory URI.
func (s *SQLiteCreation) GetTestDBName() string {
	name := s.Settings.Test.Name
	if name == "" {
		name = ":memory:"
	}
	if name == ":memory:" {
		alias := s.Settings.Alias
		if alias == "" {
			alias = "default"
		}
		return fmt.Sprintf("file:memorydb_%s?mode=memory&cache=shared", alias)
	}
	return name
}

// TestDBSignature returns (Engine, GetTestDBName()) matching SQLite DatabaseCreation.test_db_signature.
func (s *SQLiteCreation) TestDBSignature() [2]string {
	return [2]string{s.Settings.Engine, s.GetTestDBName()}
}

// GetTestDBCloneSettings returns a copy of Settings adjusted for parallel worker suffix.
func (s *SQLiteCreation) GetTestDBCloneSettings(suffix string) (DBSettings, error) {
	clone := s.Settings
	sourceName := s.Settings.Name
	if sourceName == "" {
		sourceName = ":memory:"
	}
	if !IsInMemoryDB(sourceName) {
		ext := filepath.Ext(sourceName)
		root := strings.TrimSuffix(sourceName, ext)
		clone.Name = fmt.Sprintf("%s_%s%s", root, suffix, ext)
		return clone, nil
	}
	switch s.StartMethod {
	case "", "fork":
		return clone, nil
	case "spawn":
		alias := s.Settings.Alias
		if alias == "" {
			alias = "default"
		}
		clone.Name = fmt.Sprintf("%s_%s.sqlite3", alias, suffix)
		return clone, nil
	default:
		return clone, dberr.NewNotSupportedError(fmt.Sprintf("Cloning with start method '%s' is not supported.", s.StartMethod), nil)
	}
}

// CloneTestDBFile copies a file-based SQLite test DB unless in-memory or keepDB on existing file.
func (s *SQLiteCreation) CloneTestDBFile(suffix string, keepDB bool) error {
	sourceName := s.Settings.Name
	if IsInMemoryDB(sourceName) {
		return nil
	}
	cloneSettings, err := s.GetTestDBCloneSettings(suffix)
	if err != nil {
		return err
	}
	targetName := cloneSettings.Name
	if _, statErr := os.Stat(targetName); statErr == nil {
		if keepDB {
			return nil
		}
		if err := os.Remove(targetName); err != nil {
			return err
		}
	}
	data, err := os.ReadFile(sourceName)
	if err != nil {
		return err
	}
	return os.WriteFile(targetName, data, 0o600)
}

// MySQLCreation implements MySQL test database creation & dump command builders.
type MySQLCreation struct {
	BaseCreation
}

// NewMySQLCreation creates a MySQLCreation helper.
func NewMySQLCreation(settings DBSettings) *MySQLCreation {
	return &MySQLCreation{
		BaseCreation: BaseCreation{
			Settings: settings,
			Vendor:   "mysql",
			QuoteNameFn: func(name string) string {
				if strings.HasPrefix(name, "`") && strings.HasSuffix(name, "`") {
					return name
				}
				return "`" + name + "`"
			},
		},
	}
}

// CloneDBArgs builds the mysqldump argv list matching Django's MySQL _clone_db option ordering.
func (m *MySQLCreation) CloneDBArgs(sourceDB string) ([]string, map[string]string) {
	args := []string{"mysqldump"}
	if optFile, ok := m.Settings.Options["read_default_file"].(string); ok && optFile != "" {
		args = append(args, "--defaults-file="+optFile)
	}
	if m.Settings.User != "" {
		args = append(args, "--user="+m.Settings.User)
	}
	if m.Settings.Host != "" {
		args = append(args, "--host="+m.Settings.Host)
	}
	if m.Settings.Port != "" {
		args = append(args, "--port="+m.Settings.Port)
	}
	args = append(args, "--routines", "--events", sourceDB)
	var env map[string]string
	if m.Settings.Passwd != "" {
		env = map[string]string{"MYSQL_PWD": m.Settings.Passwd}
	}
	return args, env
}

// CreateTestDBStatement handles MySQL duplicate DB / unexpected error handling.
func (m *MySQLCreation) CreateTestDBStatement(autoclobber, keepDB bool, exec CreationSQLExecutor) error {
	dbName := m.quoteName(m.GetTestDBName())
	stmt := "CREATE DATABASE " + dbName
	err := exec(stmt, keepDB)
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	isExists := strings.Contains(msg, "database exists") || strings.Contains(msg, "1007")
	if !isExists {
		return fmt.Errorf("Got an error creating the test database: %w", err)
	}
	if keepDB {
		return nil
	}
	if !autoclobber {
		confirm := "no"
		if m.Prompt != nil {
			confirm = m.Prompt("Type 'yes' to delete, or 'no' to cancel: ")
		}
		if confirm != "yes" {
			return errors.New("Tests cancelled.")
		}
	}
	if dropErr := exec("DROP DATABASE "+dbName, keepDB); dropErr != nil {
		return dropErr
	}
	return exec(stmt, keepDB)
}

// CloneTestDB executes cloning unless the target database exists and keepDB is true.
func (m *MySQLCreation) CloneTestDB(suffix string, keepDB bool, exec CreationSQLExecutor, cloneFn func(src, dst string) error) error {
	sourceDB := m.Settings.Name
	targetDB := fmt.Sprintf("%s_%s", sourceDB, suffix)
	err := exec("CREATE DATABASE "+m.quoteName(targetDB), keepDB)
	if err != nil {
		msg := strings.ToLower(err.Error())
		if keepDB && (strings.Contains(msg, "database exists") || strings.Contains(msg, "1007")) {
			return nil
		}
		return err
	}
	if cloneFn != nil {
		return cloneFn(sourceDB, targetDB)
	}
	return nil
}

// OracleCreation implements Oracle pure Creation helpers for unit tests.
type OracleCreation struct {
	BaseCreation
}

// NewOracleCreation creates an OracleCreation helper.
func NewOracleCreation(settings DBSettings) *OracleCreation {
	return &OracleCreation{
		BaseCreation: BaseCreation{
			Settings: settings,
			Vendor:   "oracle",
		},
	}
}

// BuildTestDatabaseStatements returns the Oracle CREATE TABLESPACE / CREATE USER statements.
func (o *OracleCreation) BuildTestDatabaseStatements(tablespace, tmpTablespace, user, password string, managedFiles bool) []string {
	tblUpper := strings.ToUpper(tablespace)
	tmpUpper := strings.ToUpper(tmpTablespace)
	userUpper := strings.ToUpper(user)
	var stmts []string
	if managedFiles {
		stmts = append(stmts,
			fmt.Sprintf(`CREATE TABLESPACE "%s" DATAFILE SIZE 100M AUTOEXTEND ON NEXT 50M`, tblUpper),
			fmt.Sprintf(`CREATE TEMPORARY TABLESPACE "%s" TEMPFILE SIZE 100M AUTOEXTEND ON NEXT 50M`, tmpUpper),
		)
	} else {
		stmts = append(stmts,
			fmt.Sprintf(`CREATE TABLESPACE "%s" DATAFILE '%s.dbf' SIZE 20M REUSE AUTOEXTEND ON NEXT 10M`, tblUpper, tablespace),
			fmt.Sprintf(`CREATE TEMPORARY TABLESPACE "%s" TEMPFILE '%s.dbf' SIZE 20M REUSE AUTOEXTEND ON NEXT 10M`, tmpUpper, tmpTablespace),
		)
	}
	stmts = append(stmts,
		fmt.Sprintf(`CREATE USER "%s" IDENTIFIED BY "%s" DEFAULT TABLESPACE "%s" TEMPORARY TABLESPACE "%s"`, userUpper, password, tblUpper, tmpUpper),
	)
	return stmts
}

// OracleOperations provides pure Oracle SQL/naming helpers (no live Oracle driver needed).
type OracleOperations struct{}

// MaxNameLength returns 30 for Oracle 12.1 compatibility matching Django's OracleOperations.
func (OracleOperations) MaxNameLength() int { return 30 }

// MaxQueryParams returns 65535 (2^16 - 1) matching Django's OracleDatabaseFeatures.max_query_params.
func (OracleOperations) MaxQueryParams() int { return (1 << 16) - 1 }

// QuoteName formats an Oracle identifier: truncated to 30 chars, '%' escaped as '%%', uppercased.
func (o OracleOperations) QuoteName(name string) string {
	if !strings.HasPrefix(name, `"`) && !strings.HasSuffix(name, `"`) {
		name = `"` + TruncateNameHashLen(name, o.MaxNameLength(), 4) + `"`
	}
	name = strings.ReplaceAll(name, "%", "%%")
	return strings.ToUpper(name)
}

// NoAutofieldSequenceName computes Oracle's legacy sequence name (<truncated_upper>_SQ).
func (o OracleOperations) NoAutofieldSequenceName(table string) string {
	nameLen := o.MaxNameLength() - 3
	truncated := TruncateNameHashLen(StripQuotes(table), nameLen, 4)
	return strings.ToUpper(truncated) + "_SQ"
}

// BulkBatchSize returns max_query_params // numFields (or lenObjs when numFields == 0).
func (o OracleOperations) BulkBatchSize(numFields, numObjs int) int {
	if numFields == 0 {
		return numObjs
	}
	return o.MaxQueryParams() / numFields
}

// RegexLookup returns Oracle's REGEXP_LIKE expression.
func (OracleOperations) RegexLookup(lookupType string) string {
	opt := "'i'"
	if lookupType == "regex" {
		opt = "'c'"
	}
	return "REGEXP_LIKE(%s, %s, " + opt + ")"
}

// OracleFKConstraint represents a foreign key constraint on an Oracle table.
type OracleFKConstraint struct {
	Table      string
	Constraint string
}

// SQLFlush generates Oracle ALTER TABLE DISABLE CONSTRAINT / TRUNCATE / ENABLE CONSTRAINT
// and optional sequence reset statements.
func (o OracleOperations) SQLFlush(tables []string, fkConstraints []OracleFKConstraint, sequences []SequenceInfo, resetSequences, allowCascade bool) []string {
	if len(tables) == 0 {
		return nil
	}
	truncatedSet := make(map[string]struct{}, len(tables))
	for _, t := range tables {
		truncatedSet[strings.ToUpper(t)] = struct{}{}
	}
	constraintSet := make(map[OracleFKConstraint]struct{}, len(fkConstraints))
	for _, fk := range fkConstraints {
		if allowCascade {
			truncatedSet[strings.ToUpper(fk.Table)] = struct{}{}
		}
		constraintSet[OracleFKConstraint{
			Table:      strings.ToUpper(fk.Table),
			Constraint: strings.ToUpper(fk.Constraint),
		}] = struct{}{}
	}
	sortedConstraints := make([]OracleFKConstraint, 0, len(constraintSet))
	for fk := range constraintSet {
		sortedConstraints = append(sortedConstraints, fk)
	}
	sort.Slice(sortedConstraints, func(i, j int) bool {
		if sortedConstraints[i].Table != sortedConstraints[j].Table {
			return sortedConstraints[i].Table < sortedConstraints[j].Table
		}
		return sortedConstraints[i].Constraint < sortedConstraints[j].Constraint
	})
	sortedTables := make([]string, 0, len(truncatedSet))
	for t := range truncatedSet {
		sortedTables = append(sortedTables, t)
	}
	sort.Strings(sortedTables)

	var sql []string
	for _, fk := range sortedConstraints {
		sql = append(sql, fmt.Sprintf("ALTER TABLE %s DISABLE CONSTRAINT %s KEEP INDEX;", o.QuoteName(fk.Table), o.QuoteName(fk.Constraint)))
	}
	for _, t := range sortedTables {
		sql = append(sql, fmt.Sprintf("TRUNCATE TABLE %s;", o.QuoteName(t)))
	}
	for _, fk := range sortedConstraints {
		sql = append(sql, fmt.Sprintf("ALTER TABLE %s ENABLE CONSTRAINT %s;", o.QuoteName(fk.Table), o.QuoteName(fk.Constraint)))
	}
	if resetSequences {
		for _, seq := range sequences {
			if _, ok := truncatedSet[strings.ToUpper(seq.Table)]; !ok {
				continue
			}
			seqName := o.NoAutofieldSequenceName(seq.Table)
			tableQ := o.QuoteName(seq.Table)
			colQ := o.QuoteName(seq.Column)
			if seq.Column == "" {
				colQ = o.QuoteName("id")
			}
			sql = append(sql, fmt.Sprintf(
				`SELECT COALESCE(MAX(%s), 0) INTO :seq_val FROM %s; ALTER SEQUENCE "%s" RESTART START WITH ...;`,
				colQ, tableQ, seqName,
			))
		}
	}
	return sql
}

// CheckDatabaseVersionSupported validates Oracle >= 19.
func (OracleOperations) CheckDatabaseVersionSupported(major, minor int) error {
	if major < 19 {
		return dberr.NewNotSupportedError(fmt.Sprintf("Oracle 19 or later is required (found %d.%d).", major, minor), nil)
	}
	return nil
}

// Ensure no unused import errors for stdlib packages.
var _ = os.DevNull
