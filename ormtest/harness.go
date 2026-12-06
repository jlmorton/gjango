// Package ormtest provides Django-inspired test suite, transaction isolation,
// query capture, and assertion helpers for gjango tests.
//
// TestCase creates the schema once and isolates each subtest inside an outer
// database transaction via db.BeginTestTransaction, rolling back automatically
// via t.Cleanup. TransactionTestCase runs in real autocommit mode and flushes
// tables between subtests so real commit/rollback and OnCommit hooks can be
// verified.
package ormtest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/backends/mysql"
	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
)

const (
	// EnvBackend selects the test database backend vendor when Config.Backend is nil.
	EnvBackend = "ORMTEST_BACKEND"
	// EnvDSN selects the test database DSN when Config.DSN is empty.
	EnvDSN = "ORMTEST_DSN"
)

// BackendFactory constructs a backend.Backend instance.
type BackendFactory func() backend.Backend

var (
	backendMu        sync.RWMutex
	backendFactories = map[string]BackendFactory{
		"sqlite":     func() backend.Backend { return sqlite3.New() },
		"sqlite3":    func() backend.Backend { return sqlite3.New() },
		"postgresql": func() backend.Backend { return postgresql.New() },
		"postgres":   func() backend.Backend { return postgresql.New() },
		"mysql":      func() backend.Backend { return mysql.New() },
	}
)

// RegisterBackend registers a named BackendFactory for ORMTEST_BACKEND selection.
func RegisterBackend(name string, factory BackendFactory) {
	if name == "" || factory == nil {
		return
	}
	backendMu.Lock()
	backendFactories[strings.ToLower(strings.TrimSpace(name))] = factory
	backendMu.Unlock()
}

func resolveBackend(name string) (backend.Backend, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		key = "sqlite"
	}
	backendMu.RLock()
	factory := backendFactories[key]
	backendMu.RUnlock()
	if factory == nil {
		return nil, fmt.Errorf("ormtest: unknown backend %q (register via ormtest.RegisterBackend)", name)
	}
	return factory(), nil
}

// Config configures a test database connection and model registry.
type Config struct {
	// Alias is the connection alias registered in Connections (defaults to conn.DefaultAlias).
	Alias string
	// Backend is the database backend (defaults to ORMTEST_BACKEND or sqlite3.New()).
	Backend backend.Backend
	// DSN is the data source name (defaults to ORMTEST_DSN, or ":memory:" for SQLite).
	DSN string
	// Registry holds registered models. When nil, an isolated orm.NewRegistry() is created.
	Registry *orm.Registry
	// Models are additional ModelMeta definitions registered into Registry.
	Models []*orm.ModelMeta
	// ModelFilter optionally filters which models are included in schema creation/drop/flush.
	ModelFilter func(b backend.Backend, m *orm.ModelMeta) bool
}

// Option customizes Config for NewTestCase, NewTransactionTestCase, and RunTestCase.
type Option func(*Config)

// WithConfig applies an existing Config as the base configuration.
func WithConfig(cfg Config) Option {
	return func(c *Config) {
		*c = cfg
	}
}

// WithBackend sets Config.Backend.
func WithBackend(b backend.Backend) Option {
	return func(c *Config) {
		c.Backend = b
	}
}

// WithDSN sets Config.DSN.
func WithDSN(dsn string) Option {
	return func(c *Config) {
		c.DSN = dsn
	}
}

// WithAlias sets Config.Alias.
func WithAlias(alias string) Option {
	return func(c *Config) {
		c.Alias = alias
	}
}

// WithModels appends ModelMeta definitions to register into Config.Registry.
func WithModels(models ...*orm.ModelMeta) Option {
	return func(c *Config) {
		c.Models = append(c.Models, models...)
	}
}

// WithModelFilter sets Config.ModelFilter.
func WithModelFilter(fn func(b backend.Backend, m *orm.ModelMeta) bool) Option {
	return func(c *Config) {
		c.ModelFilter = fn
	}
}

func resolveRegistry(cfg Config) (*orm.Registry, error) {
	reg := cfg.Registry
	if reg == nil {
		reg = orm.NewRegistry()
	}
	if len(cfg.Models) > 0 {
		if err := reg.Register(cfg.Models...); err != nil {
			return nil, fmt.Errorf("ormtest: register models: %w", err)
		}
	}
	if err := reg.Finalize(); err != nil {
		return nil, fmt.Errorf("ormtest: finalize registry: %w", err)
	}
	return reg, nil
}

// OpenTestDB opens a test *conn.DB using cfg (defaulting to SQLite3 :memory:),
// falling back to ORMTEST_BACKEND / ORMTEST_DSN environment variables when unset.
func OpenTestDB(cfg ...Config) (*conn.DB, error) {
	var c Config
	if len(cfg) > 0 {
		c = cfg[0]
	}
	alias := c.Alias
	if alias == "" {
		alias = conn.DefaultAlias
	}
	b := c.Backend
	if b == nil {
		var err error
		b, err = resolveBackend(os.Getenv(EnvBackend))
		if err != nil {
			return nil, err
		}
	}
	dsn := c.DSN
	if dsn == "" {
		dsn = os.Getenv(EnvDSN)
	}
	if dsn == "" && b.Vendor() == "sqlite" {
		dsn = ":memory:"
	}
	db, err := conn.Open(alias, b, dsn)
	if err != nil {
		return nil, fmt.Errorf("ormtest: open %s (%s): %w", b.Vendor(), alias, err)
	}
	return db, nil
}

// Suite manages a shared test database, connection registry, and schema lifecycle
// across multiple TestCase and TransactionTestCase runs.
type Suite struct {
	t     *testing.T
	db    *conn.DB
	conns *conn.Connections
	reg   *orm.Registry
	cfg   Config
}

// NewSuite opens a test database according to cfg, finalizes the model registry,
// creates the database schema once, and closes the database on t.Cleanup.
func NewSuite(t *testing.T, cfg ...Config) *Suite {
	t.Helper()
	var c Config
	if len(cfg) > 0 {
		c = cfg[0]
	}
	reg, err := resolveRegistry(c)
	if err != nil {
		t.Fatal(err)
	}
	db, err := OpenTestDB(c)
	if err != nil {
		t.Fatal(err)
	}
	include := bindModelFilter(db, c.ModelFilter)
	t.Cleanup(func() {
		if b := db.Backend(); b != nil && b.Vendor() != "sqlite" {
			_ = dropExistingManagedTablesFiltered(context.Background(), db, reg, include)
		}
		if closeErr := db.Close(); closeErr != nil {
			t.Errorf("ormtest: close test db: %v", closeErr)
		}
	})

	conns := conn.NewConnections()
	conns.Add(db.Alias(), db)

	if err := flushSchemaFiltered(context.Background(), db, reg, include); err != nil {
		t.Fatalf("ormtest: CreateSchema failed: %v", err)
	}

	return &Suite{
		t:     t,
		db:    db,
		conns: conns,
		reg:   reg,
		cfg:   c,
	}
}

// DB returns the suite's *conn.DB connection.
func (s *Suite) DB() *conn.DB { return s.db }

// Connections returns the suite's *conn.Connections registry.
func (s *Suite) Connections() *conn.Connections { return s.conns }

// Registry returns the suite's finalized *orm.Registry.
func (s *Suite) Registry() *orm.Registry { return s.reg }

// CreateSchema creates all managed tables in the suite's registry.
func (s *Suite) CreateSchema(ctx context.Context) error {
	return orm.CreateSchemaFiltered(ctx, s.db, s.reg, bindModelFilter(s.db, s.cfg.ModelFilter))
}

// DropSchema drops all managed tables in the suite's registry.
func (s *Suite) DropSchema(ctx context.Context) error {
	return orm.DropSchemaFiltered(ctx, s.db, s.reg, bindModelFilter(s.db, s.cfg.ModelFilter))
}

// Flush drops and recreates all managed tables in the suite's registry.
func (s *Suite) Flush(ctx context.Context) error {
	return flushSchemaFiltered(ctx, s.db, s.reg, bindModelFilter(s.db, s.cfg.ModelFilter))
}

// TestCase returns a TestCase bound to t sharing the suite's DB and schema.
func (s *Suite) TestCase(t *testing.T) *TestCase {
	t.Helper()
	return &TestCase{
		t:     t,
		db:    s.db,
		conns: s.conns,
		reg:   s.reg,
		ctx:   context.Background(),
	}
}

// TransactionTestCase returns a TransactionTestCase bound to t sharing the suite's DB and schema.
func (s *Suite) TransactionTestCase(t *testing.T) *TransactionTestCase {
	t.Helper()
	return &TransactionTestCase{
		t:           t,
		db:          s.db,
		conns:       s.conns,
		reg:         s.reg,
		ctx:         context.Background(),
		modelFilter: s.cfg.ModelFilter,
	}
}

// RunTestCase runs a named subtest inside an isolated TestCase transaction that rolls back on cleanup.
func (s *Suite) RunTestCase(name string, fn func(t *testing.T, tc *TestCase)) bool {
	s.t.Helper()
	return s.t.Run(name, func(subT *testing.T) {
		subT.Helper()
		tc := s.TestCase(subT)
		tc.StartTx(subT)
		fn(subT, tc)
	})
}

// RunTransactionTestCase runs a named subtest in autocommit mode and flushes tables on cleanup.
func (s *Suite) RunTransactionTestCase(name string, fn func(t *testing.T, ttc *TransactionTestCase)) bool {
	s.t.Helper()
	return s.t.Run(name, func(subT *testing.T) {
		subT.Helper()
		ttc := s.TransactionTestCase(subT)
		subT.Cleanup(func() {
			ttc.cleanupSubtest(subT)
		})
		fn(subT, ttc)
	})
}

// TestCase provides Django TestCase semantics: schema is created once and each
// subtest executed via Run/RunCtx/StartTx runs inside an outer transaction
// started with db.BeginTestTransaction and automatically rolled back on cleanup.
// Nested conn.Atomic blocks inside subtests transparently use SQL savepoints.
type TestCase struct {
	t     *testing.T
	db    *conn.DB
	conns *conn.Connections
	reg   *orm.Registry
	ctx   context.Context
}

// NewTestCase opens a test DB, creates schema for reg once, and returns a TestCase.
// When reg is nil, a fresh isolated orm.NewRegistry() is used unless overridden by opts.
func NewTestCase(t *testing.T, reg *orm.Registry, opts ...Option) *TestCase {
	t.Helper()
	cfg := Config{Registry: reg}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	s := NewSuite(t, cfg)
	return s.TestCase(t)
}

// RunTestCase opens a test DB, creates schema once, wraps fn in an outer
// BeginTestTransaction rolled back via t.Cleanup, and invokes fn.
func RunTestCase(t *testing.T, reg *orm.Registry, fn func(t *testing.T, ctx context.Context, db *conn.DB), opts ...Option) {
	t.Helper()
	tc := NewTestCase(t, reg, opts...)
	txCtx := tc.StartTx(t)
	fn(t, txCtx, tc.db)
}

// DB returns the underlying *conn.DB.
func (tc *TestCase) DB() *conn.DB { return tc.db }

// Connections returns the *conn.Connections registry containing DB.
func (tc *TestCase) Connections() *conn.Connections { return tc.conns }

// Registry returns the finalized *orm.Registry.
func (tc *TestCase) Registry() *orm.Registry { return tc.reg }

// Ctx returns the active test transaction context when inside Run/StartTx,
// or context.Background() otherwise.
func (tc *TestCase) Ctx() context.Context {
	if tc.ctx == nil {
		return context.Background()
	}
	return tc.ctx
}

// StartTx starts an outer test transaction via db.BeginTestTransaction, updates
// tc.Ctx() to the transaction context, and registers rollback on t.Cleanup.
func (tc *TestCase) StartTx(t *testing.T) context.Context {
	t.Helper()
	prevCtx := tc.ctx
	baseCtx := prevCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	txCtx, cleanup, err := tc.db.BeginTestTransaction(baseCtx)
	if err != nil {
		t.Fatalf("ormtest: BeginTestTransaction failed: %v", err)
	}
	tc.ctx = txCtx
	t.Cleanup(func() {
		tc.ctx = prevCtx
		if rbErr := cleanup(); rbErr != nil {
			t.Errorf("ormtest: rollback test transaction failed: %v", rbErr)
		}
	})
	return txCtx
}

// Run executes fn as a subtest wrapped in an outer test transaction that is
// rolled back automatically when the subtest finishes.
func (tc *TestCase) Run(name string, fn func(t *testing.T, db *conn.DB)) bool {
	tc.t.Helper()
	return tc.RunCtx(name, func(subT *testing.T, _ context.Context, db *conn.DB) {
		fn(subT, db)
	})
}

// RunCtx executes fn as a subtest wrapped in an outer test transaction, passing
// both the transaction context and *conn.DB to fn.
func (tc *TestCase) RunCtx(name string, fn func(t *testing.T, ctx context.Context, db *conn.DB)) bool {
	tc.t.Helper()
	return tc.t.Run(name, func(subT *testing.T) {
		subT.Helper()
		txCtx := tc.StartTx(subT)
		fn(subT, txCtx, tc.db)
	})
}

// TransactionTestCase provides Django TransactionTestCase semantics: tests run
// in real autocommit mode without an outer transaction, and tables are flushed
// and recreated after each subtest so real commits, rollbacks, manual
// transactions, and OnCommit hooks can be tested in isolation.
type TransactionTestCase struct {
	t           *testing.T
	db          *conn.DB
	conns       *conn.Connections
	reg         *orm.Registry
	ctx         context.Context
	modelFilter func(backend.Backend, *orm.ModelMeta) bool
}

// NewTransactionTestCase opens a test DB, creates schema for reg once, and
// returns a TransactionTestCase running in autocommit mode.
func NewTransactionTestCase(t *testing.T, reg *orm.Registry, opts ...Option) *TransactionTestCase {
	t.Helper()
	cfg := Config{Registry: reg}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	s := NewSuite(t, cfg)
	return s.TransactionTestCase(t)
}

// DB returns the underlying *conn.DB.
func (ttc *TransactionTestCase) DB() *conn.DB { return ttc.db }

// Connections returns the *conn.Connections registry containing DB.
func (ttc *TransactionTestCase) Connections() *conn.Connections { return ttc.conns }

// Registry returns the finalized *orm.Registry.
func (ttc *TransactionTestCase) Registry() *orm.Registry { return ttc.reg }

// Ctx returns the base context (context.Background() by default).
func (ttc *TransactionTestCase) Ctx() context.Context {
	if ttc.ctx == nil {
		return context.Background()
	}
	return ttc.ctx
}

// Flush drops and recreates all managed tables for ttc.Registry().
func (ttc *TransactionTestCase) Flush(t *testing.T) {
	t.Helper()
	if err := flushSchemaFiltered(ttc.Ctx(), ttc.db, ttc.reg, bindModelFilter(ttc.db, ttc.modelFilter)); err != nil {
		t.Fatalf("ormtest: Flush failed: %v", err)
	}
}

// Run executes fn as a subtest in autocommit mode and flushes/recreates tables
// (and restores autocommit if a manual transaction was left open) on cleanup.
func (ttc *TransactionTestCase) Run(name string, fn func(t *testing.T, db *conn.DB)) bool {
	ttc.t.Helper()
	return ttc.RunCtx(name, func(subT *testing.T, _ context.Context, db *conn.DB) {
		fn(subT, db)
	})
}

// RunCtx executes fn as a subtest in autocommit mode, passing ctx and *conn.DB.
func (ttc *TransactionTestCase) RunCtx(name string, fn func(t *testing.T, ctx context.Context, db *conn.DB)) bool {
	ttc.t.Helper()
	return ttc.t.Run(name, func(subT *testing.T) {
		subT.Helper()
		subT.Cleanup(func() {
			ttc.cleanupSubtest(subT)
		})
		fn(subT, ttc.Ctx(), ttc.db)
	})
}

func (ttc *TransactionTestCase) cleanupSubtest(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if !conn.GetAutocommit(ctx, ttc.db) {
		if err := conn.SetAutocommit(ctx, ttc.db, true); err != nil {
			t.Errorf("ormtest: restore autocommit failed: %v", err)
		}
	}
	if err := flushSchemaFiltered(ctx, ttc.db, ttc.reg, bindModelFilter(ttc.db, ttc.modelFilter)); err != nil {
		t.Errorf("ormtest: flush schema failed: %v", err)
	}
}

func bindModelFilter(db *conn.DB, fn func(backend.Backend, *orm.ModelMeta) bool) func(*orm.ModelMeta) bool {
	if fn == nil || db == nil {
		return nil
	}
	b := db.Backend()
	return func(m *orm.ModelMeta) bool {
		return fn(b, m)
	}
}

func flushSchema(ctx context.Context, db *conn.DB, reg *orm.Registry) error {
	return flushSchemaFiltered(ctx, db, reg, nil)
}

func flushSchemaFiltered(ctx context.Context, db *conn.DB, reg *orm.Registry, include func(*orm.ModelMeta) bool) error {
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if reg == nil {
		reg = orm.DefaultRegistry
	}
	if err := reg.Finalize(); err != nil {
		return err
	}

	b := db.Backend()
	if b != nil && b.Vendor() == "sqlite" {
		sqlConn, err := db.SQLDB().Conn(ctx)
		if err != nil {
			return db.TranslateError(err)
		}
		defer sqlConn.Close()

		pinnedCtx := conn.WithPinnedConn(ctx, db, sqlConn)
		if _, err := db.ExecContext(pinnedCtx, "PRAGMA foreign_keys = OFF"); err != nil {
			return err
		}
		defer func() {
			_, _ = db.ExecContext(context.WithoutCancel(pinnedCtx), "PRAGMA foreign_keys = ON")
		}()

		if err := dropExistingManagedTablesFiltered(pinnedCtx, db, reg, include); err != nil {
			return err
		}
		if _, err := db.ExecContext(pinnedCtx, "PRAGMA foreign_keys = ON"); err != nil {
			return err
		}
		return orm.CreateSchemaFiltered(pinnedCtx, db, reg, include)
	}

	if err := dropExistingManagedTablesFiltered(ctx, db, reg, include); err != nil {
		return err
	}
	return orm.CreateSchemaFiltered(ctx, db, reg, include)
}

func dropExistingManagedTables(ctx context.Context, db *conn.DB, reg *orm.Registry) error {
	return dropExistingManagedTablesFiltered(ctx, db, reg, nil)
}

func dropExistingManagedTablesFiltered(ctx context.Context, db *conn.DB, reg *orm.Registry, include func(*orm.ModelMeta) bool) error {
	var existing map[string]bool
	if intro := db.Introspection(); intro != nil {
		names, err := intro.TableNames(ctx, false)
		if err != nil {
			return err
		}
		existing = make(map[string]bool, len(names))
		for _, n := range names {
			existing[n] = true
		}
	}

	allExist := existing != nil
	var managedTables []string
	for _, m := range reg.AllModels() {
		if m.Abstract || m.Proxy || !m.Managed || m.DBTable == "" {
			continue
		}
		if include != nil && !include(m) {
			continue
		}
		if existing != nil && !existing[m.DBTable] {
			allExist = false
		}
		if existing == nil || existing[m.DBTable] {
			if !slices.Contains(managedTables, m.DBTable) {
				managedTables = append(managedTables, m.DBTable)
			}
		}
	}
	if len(managedTables) == 0 {
		return nil
	}
	if allExist {
		return orm.DropSchemaFiltered(ctx, db, reg, include)
	}
	editor := db.SchemaEditor()
	if editor == nil {
		return dberr.NewInterfaceError("backend SchemaEditor is nil", nil)
	}
	cascade := db.Backend() != nil && db.Backend().Vendor() == "postgresql"
	for i := len(managedTables) - 1; i >= 0; i-- {
		if err := editor.DropTable(ctx, managedTables[i], cascade); err != nil {
			return err
		}
	}
	return nil
}

// --- Query Capture & Assertion Helpers ---

// CaptureQueries executes fn while capturing all SQL queries executed on db.
func CaptureQueries(t testing.TB, db *conn.DB, fn func()) []conn.LoggedQuery {
	t.Helper()
	if db == nil {
		t.Fatal("ormtest.CaptureQueries: db must not be nil")
	}
	c := db.StartCapture()
	defer c.Stop()
	if fn != nil {
		fn()
	}
	return c.Queries()
}

// CaptureQueriesCtx executes fn(ctx) while capturing all SQL queries executed on db (or via ctx).
func CaptureQueriesCtx(t testing.TB, ctx context.Context, db *conn.DB, fn func(context.Context) error) ([]conn.LoggedQuery, error) {
	t.Helper()
	if ctx == nil {
		ctx = context.Background()
	}
	if fn == nil {
		return nil, nil
	}
	return conn.CaptureQueries(ctx, db, fn)
}

// AssertNumQueries asserts that executing fn executes exactly expected SQL queries on db.
// On mismatch, it fails the test with the full list of executed SQL statements.
func AssertNumQueries(t testing.TB, db *conn.DB, expected int, fn func()) {
	t.Helper()
	queries := CaptureQueries(t, db, fn)
	if len(queries) != expected {
		t.Fatalf("ormtest.AssertNumQueries: %s", formatQueryMismatch(expected, queries))
	}
}

// AssertNumQueriesCtx asserts that fn(ctx) returns nil and executes exactly expected
// SQL queries on db. On error or count mismatch, it fails with the executed SQL statements.
func AssertNumQueriesCtx(t testing.TB, ctx context.Context, db *conn.DB, expected int, fn func(context.Context) error) {
	t.Helper()
	if db == nil {
		t.Fatal("ormtest.AssertNumQueriesCtx: db must not be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var fnErr error
	queries := CaptureQueries(t, db, func() {
		if fn != nil {
			fnErr = fn(ctx)
		}
	})
	if fnErr != nil {
		t.Fatalf("ormtest.AssertNumQueriesCtx: callback returned error: %v\nExecuted queries (%d):\n%s",
			fnErr, len(queries), formatQueries(queries))
	}
	if len(queries) != expected {
		t.Fatalf("ormtest.AssertNumQueriesCtx: %s", formatQueryMismatch(expected, queries))
	}
}

func formatQueryMismatch(expected int, queries []conn.LoggedQuery) string {
	return fmt.Sprintf("got %d queries, expected %d:\n%s", len(queries), expected, formatQueries(queries))
}

func formatQueries(queries []conn.LoggedQuery) string {
	if len(queries) == 0 {
		return "  (none)"
	}
	var sb strings.Builder
	for i, q := range queries {
		if i > 0 {
			sb.WriteByte('\n')
		}
		fmt.Fprintf(&sb, "  %d. %s", i+1, q.SQL)
		if len(q.Args) > 0 {
			fmt.Fprintf(&sb, " (args=%v)", q.Args)
		}
		if q.Err != nil {
			fmt.Fprintf(&sb, " [err=%v]", q.Err)
		}
	}
	return sb.String()
}

// AssertQuerySetEqual evaluates qs and asserts its results match expected.
// By default (ordered=true), element order must match and comparing more than
// one element against an unordered QuerySet fails, matching Django's
// assertQuerySetEqual behavior. Pass ordered=false for order-independent comparison.
func AssertQuerySetEqual[T orm.Model](t testing.TB, ctx context.Context, qs *orm.QuerySet[T], expected []any, ordered ...bool) {
	t.Helper()
	if qs == nil {
		t.Fatal("ormtest.AssertQuerySetEqual: queryset must not be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	isOrdered := true
	if len(ordered) > 0 {
		isOrdered = ordered[0]
	}
	if isOrdered && len(expected) > 1 && qs.RawQuery() != nil && !qs.RawQuery().HasOrdering() {
		t.Fatal("ormtest.AssertQuerySetEqual: trying to compare non-ordered queryset against more than one ordered value (add OrderBy or pass ordered=false)")
	}
	got, err := qs.Fetch(ctx)
	if err != nil {
		t.Fatalf("ormtest.AssertQuerySetEqual: Fetch failed: %v", err)
	}
	assertSlicesEqual(t, "ormtest.AssertQuerySetEqual", got, expected, isOrdered, matchModelAny[T], formatModel[T], formatAny)
}

// AssertQuerySetEqualTransform evaluates qs, maps each model with transform, and
// asserts the transformed values match expected.
func AssertQuerySetEqualTransform[T orm.Model, V any](t testing.TB, ctx context.Context, qs *orm.QuerySet[T], expected []V, transform func(T) V, ordered ...bool) {
	t.Helper()
	if qs == nil {
		t.Fatal("ormtest.AssertQuerySetEqualTransform: queryset must not be nil")
	}
	if transform == nil {
		t.Fatal("ormtest.AssertQuerySetEqualTransform: transform must not be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	isOrdered := true
	if len(ordered) > 0 {
		isOrdered = ordered[0]
	}
	if isOrdered && len(expected) > 1 && qs.RawQuery() != nil && !qs.RawQuery().HasOrdering() {
		t.Fatal("ormtest.AssertQuerySetEqualTransform: trying to compare non-ordered queryset against more than one ordered value (add OrderBy or pass ordered=false)")
	}
	items, err := qs.Fetch(ctx)
	if err != nil {
		t.Fatalf("ormtest.AssertQuerySetEqualTransform: Fetch failed: %v", err)
	}
	got := make([]V, len(items))
	for i, item := range items {
		got[i] = transform(item)
	}
	assertSlicesEqual(t, "ormtest.AssertQuerySetEqualTransform", got, expected, isOrdered, valuesEqual[V], formatAnyValue[V], formatAnyValue[V])
}

// AssertModelsEqual asserts two model slices match using orm.Equal.
func AssertModelsEqual[T orm.Model](t testing.TB, got, expected []T, ordered ...bool) {
	t.Helper()
	isOrdered := true
	if len(ordered) > 0 {
		isOrdered = ordered[0]
	}
	eq := func(a, b T) bool {
		return orm.Equal(a, b)
	}
	assertSlicesEqual(t, "ormtest.AssertModelsEqual", got, expected, isOrdered, eq, formatModel[T], formatModel[T])
}

// AssertValuesEqual asserts two value slices match using orm.Equal (for models) or reflect.DeepEqual.
func AssertValuesEqual[V any](t testing.TB, got, expected []V, ordered ...bool) {
	t.Helper()
	isOrdered := true
	if len(ordered) > 0 {
		isOrdered = ordered[0]
	}
	assertSlicesEqual(t, "ormtest.AssertValuesEqual", got, expected, isOrdered, valuesEqual[V], formatAnyValue[V], formatAnyValue[V])
}

func assertSlicesEqual[A, B any](
	t testing.TB,
	label string,
	got []A,
	expected []B,
	ordered bool,
	eq func(A, B) bool,
	formatA func(A) string,
	formatB func(B) string,
) {
	t.Helper()
	if len(got) != len(expected) {
		t.Fatalf("%s: count mismatch: got %d %s, expected %d %s",
			label, len(got), formatSlice(got, formatA), len(expected), formatSlice(expected, formatB))
	}
	if ordered {
		for i := range got {
			if !eq(got[i], expected[i]) {
				t.Fatalf("%s: mismatch at index %d:\n  got:      %s\n  expected: %s\n  all got:      %s\n  all expected: %s",
					label, i, formatA(got[i]), formatB(expected[i]), formatSlice(got, formatA), formatSlice(expected, formatB))
			}
		}
		return
	}

	used := make([]bool, len(expected))
	for _, g := range got {
		matched := false
		for j, exp := range expected {
			if !used[j] && eq(g, exp) {
				used[j] = true
				matched = true
				break
			}
		}
		if !matched {
			t.Fatalf("%s: unordered mismatch: unexpected element %s\n  got:      %s\n  expected: %s",
				label, formatA(g), formatSlice(got, formatA), formatSlice(expected, formatB))
		}
	}
}

func matchModelAny[T orm.Model](got T, exp any) bool {
	if isNilValue(exp) {
		return isNilValue(got)
	}
	if expModel, ok := exp.(orm.Model); ok {
		return orm.Equal(got, expModel)
	}
	return reflect.DeepEqual(any(got), exp)
}

func valuesEqual[V any](a, b V) bool {
	if am, ok := any(a).(orm.Model); ok {
		if bm, ok := any(b).(orm.Model); ok {
			return orm.Equal(am, bm)
		}
	}
	return reflect.DeepEqual(a, b)
}

func isNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		return rv.IsNil()
	default:
		return false
	}
}

func formatModel[T orm.Model](m T) string {
	if isNilValue(m) {
		return "<nil>"
	}
	if meta := m.ModelMeta(); meta != nil {
		return fmt.Sprintf("%s(pk=%v)", meta.ObjectName, m.PK())
	}
	return fmt.Sprintf("%T(pk=%v)", m, m.PK())
}

func formatAny(v any) string {
	if m, ok := v.(orm.Model); ok {
		return formatModel(m)
	}
	return fmt.Sprintf("%#v", v)
}

func formatAnyValue[V any](v V) string {
	return formatAny(v)
}

func formatSlice[T any](items []T, fn func(T) string) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = fn(item)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// AssertErrorIs asserts that errors.Is(err, target) is true.
func AssertErrorIs(t testing.TB, err error, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("ormtest.AssertErrorIs: expected error matching %v, got %v", target, err)
	}
}

// AssertNoError asserts that err is nil.
func AssertNoError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("ormtest.AssertNoError: unexpected error: %v", err)
	}
}

// AssertDoesNotExist asserts that err matches dberr.ErrObjectDoesNotExist.
func AssertDoesNotExist(t testing.TB, err error) {
	t.Helper()
	if !errors.Is(err, dberr.ErrObjectDoesNotExist) {
		t.Fatalf("ormtest.AssertDoesNotExist: expected DoesNotExistError, got %v", err)
	}
}

// AssertMultipleObjectsReturned asserts that err matches dberr.ErrMultipleObjectsReturned.
func AssertMultipleObjectsReturned(t testing.TB, err error) {
	t.Helper()
	if !errors.Is(err, dberr.ErrMultipleObjectsReturned) {
		t.Fatalf("ormtest.AssertMultipleObjectsReturned: expected MultipleObjectsReturnedError, got %v", err)
	}
}

// AssertIntegrityError asserts that err matches dberr.ErrIntegrity.
func AssertIntegrityError(t testing.TB, err error) {
	t.Helper()
	if !errors.Is(err, dberr.ErrIntegrity) {
		t.Fatalf("ormtest.AssertIntegrityError: expected IntegrityError, got %v", err)
	}
}
