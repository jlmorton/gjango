// Package conn manages database connections, connection registries,
// query capture, and Django-compatible transaction/savepoint management.
//
// This package depends only on the Go standard library, db/dberr, and db/backend.
// It must never import orm or driver-specific packages.
package conn

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/dberr"
)

// DefaultAlias is the default database connection alias, matching Django's DEFAULT_DB_ALIAS.
const DefaultAlias = "default"

const (
	brokenTransactionMsg     = "An error occurred in the current transaction. You can't execute queries until the end of the 'atomic' block."
	forbiddenInAtomicMsg     = "This is forbidden when an 'atomic' block is active."
	durableNestingMsg        = "A durable atomic block cannot be nested within another atomic block."
	rollbackOutsideAtomicMsg = "The rollback flag doesn't work outside of an 'atomic' block."
)

var globalTxID atomic.Uint64

// LoggedQuery records a single SQL statement execution observed by QueryCapture.
type LoggedQuery struct {
	SQL      string
	Args     []any
	Duration time.Duration
	Err      error
}

// QueryCapture collects SQL queries executed while the capture is active.
type QueryCapture struct {
	db      *DB
	mu      sync.Mutex
	queries []LoggedQuery
	stopped bool
}

// Stop stops capturing queries and detaches this capture from its DB if attached.
func (c *QueryCapture) Stop() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	c.stopped = true
	db := c.db
	c.mu.Unlock()

	if db != nil {
		db.removeCapture(c)
	}
}

// Queries returns a copy of all captured queries.
func (c *QueryCapture) Queries() []LoggedQuery {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]LoggedQuery, len(c.queries))
	copy(out, c.queries)
	return out
}

// Len returns the number of captured queries.
func (c *QueryCapture) Len() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.queries)
}

// Reset clears all queries recorded so far in this capture.
func (c *QueryCapture) Reset() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.queries = nil
}

func (c *QueryCapture) append(q LoggedQuery) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return
	}
	c.queries = append(c.queries, q)
}

type captureContextKey struct{}

// WithQueryCapture attaches a new QueryCapture to ctx so any queries executed
// with the returned context are recorded in addition to DB-level captures.
func WithQueryCapture(ctx context.Context) (context.Context, *QueryCapture) {
	c := &QueryCapture{}
	existing, _ := ctx.Value(captureContextKey{}).([]*QueryCapture)
	next := make([]*QueryCapture, len(existing)+1)
	copy(next, existing)
	next[len(existing)] = c
	return context.WithValue(ctx, captureContextKey{}, next), c
}

// CaptureQueries runs fn while capturing all queries executed against db (and via ctx).
func CaptureQueries(ctx context.Context, db *DB, fn func(ctx context.Context) error) ([]LoggedQuery, error) {
	if db != nil {
		c := db.StartCapture()
		defer c.Stop()
		err := fn(ctx)
		return c.Queries(), err
	}
	capCtx, c := WithQueryCapture(ctx)
	defer c.Stop()
	err := fn(capCtx)
	return c.Queries(), err
}

// sqlExecutor is the subset of *sql.DB and *sql.Conn used by DB.
type sqlExecutor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// DB wraps a backend.Backend and *sql.DB, implementing backend.Executor with
// context-aware transaction/connection pinning, broken-transaction checks,
// query capture, and error translation.
type DB struct {
	alias   string
	backend backend.Backend
	sqlDB   *sql.DB
	dsn     string

	mu                         sync.Mutex
	conns                      *Connections
	autocommit                 bool
	manualConn                 *sql.Conn
	manualState                *txState
	testState                  *txState
	activeTxs                  map[*txState]struct{}
	pinnedConn                 *sql.Conn
	runCommitHooksOnAutocommit bool
	captures                   []*QueryCapture
	closed                     bool

	// Wave 13: Django wrapper, debug logging, health checks, thread sharing, and cursor controls.
	executeWrappers          []ExecuteWrapperFunc
	debug                    bool
	queriesLimit             int
	queriesLog               []DebugQueryEntry
	debugLogger              func(DebugLogRecord)
	warningHandler           func(string)
	ownerGoroutineID         uint64
	threadSharingCount       int
	strictThreadSharing      bool
	connHealthChecks         bool
	needsHealthCheck         bool
	errorsOccurred           bool
	usableCheck              func() bool
	initConnStateCalls       int
	beginSQLOverride         string
	disableServerSideCursors bool
	connCreatedHooks         []func(*DB)
}

// Open opens a database connection pool using b.Open(dsn) and wraps it in a *DB.
func Open(alias string, b backend.Backend, dsn string) (*DB, error) {
	if b == nil {
		return nil, dberr.NewInterfaceError("backend must not be nil", nil)
	}
	sqlDB, err := b.Open(dsn)
	if err != nil {
		if translated := b.TranslateError(err); translated != nil {
			return nil, translated
		}
		return nil, err
	}
	db := New(alias, b, sqlDB)
	db.dsn = dsn
	return db, nil
}

// New wraps an existing backend.Backend and *sql.DB in a *DB.
// If alias is empty, DefaultAlias ("default") is used.
func New(alias string, b backend.Backend, sqlDB *sql.DB) *DB {
	if alias == "" {
		alias = DefaultAlias
	}
	return &DB{
		alias:            alias,
		backend:          b,
		sqlDB:            sqlDB,
		autocommit:       true,
		queriesLimit:     defaultQueriesLimit,
		ownerGoroutineID: currentGoroutineID(),
	}
}

// Alias returns the connection alias (e.g. "default").
func (d *DB) Alias() string {
	return d.alias
}

// DSN returns the data source name used to open this DB (if opened via Open).
func (d *DB) DSN() string {
	return d.dsn
}

// Connections returns the parent *Connections registry if this DB is registered in one.
func (d *DB) Connections() *Connections {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	c := d.conns
	d.mu.Unlock()
	return c
}

// SetConnections associates this DB with a *Connections registry.
func (d *DB) SetConnections(c *Connections) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.conns = c
	d.mu.Unlock()
}

// Backend returns the underlying backend.Backend.
func (d *DB) Backend() backend.Backend {
	return d.backend
}

// SQLDB returns the underlying *sql.DB pool.
func (d *DB) SQLDB() *sql.DB {
	return d.sqlDB
}

// Operations returns the backend's SQL Operations, or nil if no backend is attached.
func (d *DB) Operations() backend.Operations {
	if d.backend == nil {
		return nil
	}
	return d.backend.Operations()
}

// Features returns the backend's Features, or nil if no backend is attached.
func (d *DB) Features() backend.Features {
	if d.backend == nil {
		return nil
	}
	return d.backend.Features()
}

// SchemaEditor returns a SchemaEditor bound to this DB as its Executor.
func (d *DB) SchemaEditor() backend.SchemaEditor {
	if d.backend == nil {
		return nil
	}
	return d.backend.SchemaEditor(d)
}

// Introspection returns an Introspection helper bound to this DB as its Executor.
func (d *DB) Introspection() backend.Introspection {
	if d.backend == nil {
		return nil
	}
	return d.backend.Introspection(d)
}

// TranslateError maps a driver-level error into the dberr exception hierarchy.
func (d *DB) TranslateError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if d.backend != nil {
		return d.backend.TranslateError(err)
	}
	return err
}

// Close closes any pinned/manual/test/active-tx connections and the underlying *sql.DB pool.
func (d *DB) Close() error {
	d.mu.Lock()
	strict := d.strictThreadSharing
	d.mu.Unlock()
	if strict {
		if err := d.ValidateThreadSharing(); err != nil {
			return err
		}
	}
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	testState := d.testState
	d.testState = nil
	manualState := d.manualState
	d.manualState = nil
	manualConn := d.manualConn
	d.manualConn = nil
	pinnedConn := d.pinnedConn
	d.pinnedConn = nil
	var activeTxs []*txState
	for st := range d.activeTxs {
		activeTxs = append(activeTxs, st)
	}
	d.activeTxs = nil
	sqlDB := d.sqlDB
	d.autocommit = true
	d.mu.Unlock()

	var errs []error
	for _, st := range activeTxs {
		if st == nil {
			continue
		}
		st.mu.Lock()
		c := st.conn
		owns := st.ownsConn
		st.conn = nil
		st.onCommit = nil
		st.needsRollback = true
		st.closedByDB = true
		st.mu.Unlock()
		if owns && c != nil {
			if err := c.Close(); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if testState != nil {
		testState.mu.Lock()
		tc := testState.conn
		testState.conn = nil
		testState.onCommit = nil
		testState.blocks = nil
		testState.finished = true
		testState.closedByDB = true
		testState.mu.Unlock()
		if tc != nil {
			if err := tc.Close(); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if manualState != nil {
		manualState.mu.Lock()
		mc := manualState.conn
		manualState.conn = nil
		manualState.onCommit = nil
		manualState.blocks = nil
		manualState.finished = true
		manualState.closedByDB = true
		manualState.mu.Unlock()
		if mc != nil && mc != manualConn {
			if err := mc.Close(); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if manualConn != nil {
		if err := manualConn.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if pinnedConn != nil && pinnedConn != manualConn {
		if err := pinnedConn.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if sqlDB != nil {
		if err := sqlDB.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Reconnect reopens the underlying *sql.DB pool using the DSN provided to Open.
// If the connection is already open, Reconnect is a no-op.
func (d *DB) Reconnect() error {
	if d == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	d.mu.Lock()
	if !d.closed {
		d.mu.Unlock()
		return nil
	}
	if d.backend == nil {
		d.mu.Unlock()
		return dberr.NewInterfaceError("cannot reconnect without backend", nil)
	}
	if d.dsn == "" {
		d.mu.Unlock()
		return dberr.NewInterfaceError("cannot reconnect without DSN", nil)
	}
	b := d.backend
	dsn := d.dsn
	d.mu.Unlock()

	sqlDB, err := b.Open(dsn)
	if err != nil {
		if translated := b.TranslateError(err); translated != nil {
			return translated
		}
		return err
	}

	d.mu.Lock()
	if !d.closed {
		d.mu.Unlock()
		_ = sqlDB.Close()
		return nil
	}
	d.sqlDB = sqlDB
	d.closed = false
	d.autocommit = true
	d.needsHealthCheck = false
	d.errorsOccurred = false
	d.mu.Unlock()
	d.fireConnectionCreated()
	return nil
}

func (d *DB) isClosed() bool {
	if d == nil {
		return true
	}
	d.mu.Lock()
	closed := d.closed
	d.mu.Unlock()
	return closed
}

func (d *DB) registerActiveTx(st *txState) {
	if d == nil || st == nil {
		return
	}
	d.mu.Lock()
	if d.activeTxs == nil {
		d.activeTxs = make(map[*txState]struct{})
	}
	d.activeTxs[st] = struct{}{}
	d.mu.Unlock()
}

func (d *DB) unregisterActiveTx(st *txState) {
	if d == nil || st == nil {
		return
	}
	d.mu.Lock()
	delete(d.activeTxs, st)
	d.mu.Unlock()
}

// StartCapture begins recording all queries executed on this DB until Stop is called.
func (d *DB) StartCapture() *QueryCapture {
	c := &QueryCapture{db: d}
	d.mu.Lock()
	d.captures = append(d.captures, c)
	d.mu.Unlock()
	return c
}

// StopCapture stops the given QueryCapture and detaches it from this DB.
func (d *DB) StopCapture(c *QueryCapture) {
	if c != nil {
		c.Stop()
	}
}

func (d *DB) removeCapture(target *QueryCapture) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, c := range d.captures {
		if c == target {
			d.captures = append(d.captures[:i], d.captures[i+1:]...)
			return
		}
	}
}

func (d *DB) recordQuery(ctx context.Context, query string, args []any, dur time.Duration, err error) {
	var argsCopy []any
	if len(args) > 0 {
		argsCopy = make([]any, len(args))
		copy(argsCopy, args)
	}
	entry := LoggedQuery{
		SQL:      query,
		Args:     argsCopy,
		Duration: dur,
		Err:      err,
	}

	d.mu.Lock()
	var dbCaptures []*QueryCapture
	if len(d.captures) > 0 {
		dbCaptures = make([]*QueryCapture, len(d.captures))
		copy(dbCaptures, d.captures)
	}
	d.mu.Unlock()

	var ctxCaptures []*QueryCapture
	if ctx != nil {
		ctxCaptures, _ = ctx.Value(captureContextKey{}).([]*QueryCapture)
	}

	for _, c := range dbCaptures {
		c.append(entry)
	}
	for _, c := range ctxCaptures {
		seen := false
		for _, dc := range dbCaptures {
			if dc == c {
				seen = true
				break
			}
		}
		if !seen {
			c.append(entry)
		}
	}
	d.recordDebugEntry(query, argsCopy, dur, false, 0)
}

// PinConn pins an explicit *sql.Conn at the DB level so queries without a
// context-level pinned connection route through c.
func (d *DB) PinConn(c *sql.Conn) {
	d.mu.Lock()
	d.pinnedConn = c
	d.mu.Unlock()
}

// UnpinConn clears any DB-level pinned connection without closing it.
func (d *DB) UnpinConn() {
	d.mu.Lock()
	d.pinnedConn = nil
	d.mu.Unlock()
}

type pinnedConnKey struct{}

// WithPinnedConn returns a context carrying a pinned *sql.Conn for db.
func WithPinnedConn(ctx context.Context, db *DB, c *sql.Conn) context.Context {
	if db == nil {
		return ctx
	}
	existing, _ := ctx.Value(pinnedConnKey{}).(map[*DB]*sql.Conn)
	next := make(map[*DB]*sql.Conn, len(existing)+1)
	for k, v := range existing {
		next[k] = v
	}
	if c == nil {
		delete(next, db)
	} else {
		next[db] = c
	}
	return context.WithValue(ctx, pinnedConnKey{}, next)
}

func (d *DB) pinnedConnFromContext(ctx context.Context) *sql.Conn {
	if ctx == nil {
		return nil
	}
	m, _ := ctx.Value(pinnedConnKey{}).(map[*DB]*sql.Conn)
	if len(m) == 0 {
		return nil
	}
	return m[d]
}

// BeginTestTransaction opens a pinned connection and starts an outer transaction
// marked as originating from a TestCase (allowing a single level of Durable: true
// Atomic blocks inside the test). The returned cleanup function rolls back the
// outer transaction, discards any queued OnCommit hooks, and releases the connection.
func (d *DB) BeginTestTransaction(ctx context.Context) (context.Context, func() error, error) {
	if d == nil || d.sqlDB == nil {
		return ctx, nil, dberr.NewInterfaceError("database connection is not initialized", nil)
	}
	d.mu.Lock()
	if d.testState != nil {
		d.mu.Unlock()
		return ctx, nil, dberr.NewTransactionManagementError("test transaction already active", nil)
	}
	d.mu.Unlock()

	sqlConn, err := d.sqlDB.Conn(ctx)
	if err != nil {
		return ctx, nil, d.TranslateError(err)
	}

	if d.supportsTransactions() {
		if _, err := d.execInternal(ctx, sqlConn, d.beginSQL()); err != nil {
			_ = sqlConn.Close()
			return ctx, nil, err
		}
	}

	state := &txState{
		id:           globalTxID.Add(1),
		db:           d,
		conn:         sqlConn,
		ownsConn:     true,
		autocommit:   false,
		commitOnExit: true,
		blocks:       []atomicBlock{{fromTestCase: true}},
	}

	d.mu.Lock()
	if d.testState != nil {
		d.mu.Unlock()
		if d.supportsTransactions() {
			_, _ = d.execInternal(context.WithoutCancel(ctx), sqlConn, "ROLLBACK")
		}
		_ = sqlConn.Close()
		return ctx, nil, dberr.NewTransactionManagementError("test transaction already active", nil)
	}
	d.testState = state
	d.mu.Unlock()

	txCtx := contextWithTxState(ctx, d, state)

	var once sync.Once
	var rollbackErr error
	cleanup := func() error {
		once.Do(func() {
			d.mu.Lock()
			if d.testState == state {
				d.testState = nil
			}
			d.mu.Unlock()

			state.mu.Lock()
			conn := state.conn
			state.conn = nil
			state.onCommit = nil
			state.blocks = nil
			state.needsRollback = false
			state.rollbackErr = nil
			state.finished = true
			state.mu.Unlock()

			if conn != nil {
				if d.supportsTransactions() {
					_, rbErr := d.execInternal(context.WithoutCancel(ctx), conn, "ROLLBACK")
					if rbErr != nil {
						rollbackErr = rbErr
					}
				}
				if closeErr := conn.Close(); closeErr != nil && rollbackErr == nil {
					rollbackErr = closeErr
				}
			}
		})
		return rollbackErr
	}

	return txCtx, cleanup, nil
}

// ExecContext executes a query that does not return rows, routing through any
// active pinned connection in ctx or DB and enforcing NeedsRollback checks.
func (d *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if d.isClosed() {
		err := dberr.NewInterfaceError("sql: database is closed", nil)
		d.recordQuery(ctx, query, args, 0, err)
		return nil, err
	}
	if err := d.ValidateNoBrokenTransaction(ctx); err != nil {
		d.recordQuery(ctx, query, args, 0, err)
		return nil, err
	}
	target := d.executorForContext(ctx)
	if target == nil {
		err := dberr.NewInterfaceError("database connection is not initialized", nil)
		d.recordQuery(ctx, query, args, 0, err)
		return nil, err
	}
	start := time.Now()
	var res sql.Result
	var err error
	if wrappers := d.ExecuteWrappers(); len(wrappers) > 0 {
		err = d.runWithWrappers(query, args, false, nil, func(wSQL string, wParams []any, _ bool, _ ExecuteWrapperContext) error {
			var execErr error
			res, execErr = target.ExecContext(ctx, wSQL, wParams...)
			query = wSQL
			args = wParams
			return execErr
		})
	} else {
		res, err = target.ExecContext(ctx, query, args...)
	}
	dur := time.Since(start)
	if err != nil {
		err = d.TranslateError(err)
		d.markErrorOccurred()
	}
	d.recordQuery(ctx, query, args, dur, err)
	return res, err
}

// QueryContext executes a query that returns rows, routing through any active
// pinned connection in ctx or DB and enforcing NeedsRollback checks.
func (d *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if d.isClosed() {
		err := dberr.NewInterfaceError("sql: database is closed", nil)
		d.recordQuery(ctx, query, args, 0, err)
		return nil, err
	}
	if err := d.ValidateNoBrokenTransaction(ctx); err != nil {
		d.recordQuery(ctx, query, args, 0, err)
		return nil, err
	}
	target := d.executorForContext(ctx)
	if target == nil {
		err := dberr.NewInterfaceError("database connection is not initialized", nil)
		d.recordQuery(ctx, query, args, 0, err)
		return nil, err
	}
	start := time.Now()
	var rows *sql.Rows
	var err error
	if wrappers := d.ExecuteWrappers(); len(wrappers) > 0 {
		err = d.runWithWrappers(query, args, false, nil, func(wSQL string, wParams []any, _ bool, _ ExecuteWrapperContext) error {
			var qErr error
			rows, qErr = target.QueryContext(ctx, wSQL, wParams...)
			query = wSQL
			args = wParams
			return qErr
		})
	} else {
		rows, err = target.QueryContext(ctx, query, args...)
	}
	dur := time.Since(start)
	if err != nil {
		err = d.TranslateError(err)
		d.markErrorOccurred()
	}
	d.recordQuery(ctx, query, args, dur, err)
	return rows, err
}

// QueryRowContext executes a query expected to return at most one row, routing
// through any active pinned connection in ctx or DB and enforcing NeedsRollback checks.
func (d *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	if d.isClosed() {
		err := dberr.NewInterfaceError("sql: database is closed", nil)
		d.recordQuery(ctx, query, args, 0, err)
		return errorRow(err)
	}
	if err := d.ValidateNoBrokenTransaction(ctx); err != nil {
		d.recordQuery(ctx, query, args, 0, err)
		return errorRow(err)
	}
	target := d.executorForContext(ctx)
	if target == nil {
		err := dberr.NewInterfaceError("database connection is not initialized", nil)
		d.recordQuery(ctx, query, args, 0, err)
		return errorRow(err)
	}
	start := time.Now()
	row := target.QueryRowContext(ctx, query, args...)
	dur := time.Since(start)
	d.recordQuery(ctx, query, args, dur, nil)
	return row
}

type failingConnector struct {
	err error
}

func (c failingConnector) Connect(context.Context) (driver.Conn, error) {
	return nil, c.err
}

func (c failingConnector) Driver() driver.Driver {
	return failingDriver(c)
}

type failingDriver struct {
	err error
}

func (d failingDriver) Open(string) (driver.Conn, error) {
	return nil, d.err
}

// errorRow constructs a *sql.Row whose Err() and Scan() return err without
// executing any SQL against the underlying database.
func errorRow(err error) *sql.Row {
	tmp := sql.OpenDB(failingConnector{err: err})
	row := tmp.QueryRowContext(context.Background(), "")
	_ = tmp.Close()
	return row
}

// ValidateNoBrokenTransaction returns a TransactionManagementError if the active
// atomic block for this DB is marked as needing rollback.
func (d *DB) ValidateNoBrokenTransaction(ctx context.Context) error {
	state := d.activeTxState(ctx)
	if state == nil {
		return nil
	}
	state.mu.Lock()
	needsRB := state.needsRollback && !state.finished
	rbErr := state.rollbackErr
	state.mu.Unlock()
	if needsRB {
		return dberr.NewTransactionManagementError(brokenTransactionMsg, rbErr)
	}
	return nil
}

func (d *DB) execInternal(ctx context.Context, target sqlExecutor, query string, args ...any) (sql.Result, error) {
	if target == nil {
		return nil, dberr.NewInterfaceError("database connection is not initialized", nil)
	}
	start := time.Now()
	res, err := target.ExecContext(ctx, query, args...)
	dur := time.Since(start)
	if err != nil {
		err = d.TranslateError(err)
	}
	d.recordQuery(ctx, query, args, dur, err)
	return res, err
}

func (d *DB) executorForContext(ctx context.Context) sqlExecutor {
	if d.isClosed() {
		return nil
	}
	if state := d.activeTxState(ctx); state != nil {
		state.mu.Lock()
		c := state.conn
		finished := state.finished
		state.mu.Unlock()
		if !finished && c != nil {
			return c
		}
	}
	if c := d.pinnedConnFromContext(ctx); c != nil {
		return c
	}
	d.mu.Lock()
	mc := d.manualConn
	pc := d.pinnedConn
	sqlDB := d.sqlDB
	d.mu.Unlock()
	if mc != nil {
		return mc
	}
	if pc != nil {
		return pc
	}
	if sqlDB != nil {
		return sqlDB
	}
	return nil
}

func (d *DB) supportsTransactions() bool {
	if f := d.Features(); f != nil {
		return f.SupportsTransactions()
	}
	return true
}

func (d *DB) usesSavepoints() bool {
	if f := d.Features(); f != nil {
		return f.UsesSavepoints()
	}
	return true
}

func (d *DB) canReleaseSavepoints() bool {
	if f := d.Features(); f != nil {
		return f.CanReleaseSavepoints()
	}
	return true
}

func (d *DB) beginSQL() string {
	d.mu.Lock()
	ov := d.beginSQLOverride
	d.mu.Unlock()
	if ov != "" {
		return ov
	}
	return "BEGIN"
}

func (d *DB) savepointCreateSQL(sid string) string {
	if ops := d.Operations(); ops != nil {
		return ops.SavepointCreateSQL(sid)
	}
	return "SAVEPOINT " + sid
}

func (d *DB) savepointReleaseSQL(sid string) string {
	if ops := d.Operations(); ops != nil {
		return ops.SavepointReleaseSQL(sid)
	}
	return "RELEASE SAVEPOINT " + sid
}

func (d *DB) savepointRollbackSQL(sid string) string {
	if ops := d.Operations(); ops != nil {
		return ops.SavepointRollbackSQL(sid)
	}
	return "ROLLBACK TO SAVEPOINT " + sid
}

// Transaction state types and context helpers shared with transaction.go.

type onCommitHook struct {
	savepointIDs map[string]struct{}
	fn           func() error
	robust       bool
}

type atomicBlock struct {
	savepointID  string
	fromTestCase bool
}

type txState struct {
	mu            sync.Mutex
	id            uint64
	db            *DB
	conn          *sql.Conn
	ownsConn      bool
	autocommit    bool
	commitOnExit  bool
	needsRollback bool
	rollbackErr   error
	savepointSeq  uint64
	blocks        []atomicBlock
	onCommit      []onCommitHook
	finished      bool
	closedByDB    bool
}

type txStateKey struct{}

func contextWithTxState(ctx context.Context, db *DB, state *txState) context.Context {
	existing, _ := ctx.Value(txStateKey{}).(map[*DB]*txState)
	next := make(map[*DB]*txState, len(existing)+1)
	for k, v := range existing {
		next[k] = v
	}
	if state == nil {
		delete(next, db)
	} else {
		next[db] = state
	}
	return context.WithValue(ctx, txStateKey{}, next)
}

func txStateFromContext(ctx context.Context, db *DB) *txState {
	if ctx == nil || db == nil {
		return nil
	}
	m, _ := ctx.Value(txStateKey{}).(map[*DB]*txState)
	if len(m) == 0 {
		return nil
	}
	state := m[db]
	if state == nil {
		return nil
	}
	state.mu.Lock()
	finished := state.finished
	state.mu.Unlock()
	if finished {
		return nil
	}
	return state
}

// ActiveTxID returns the ID of the active transaction for ctx (0 if outside a transaction).
func (d *DB) ActiveTxID(ctx context.Context) uint64 {
	if d == nil {
		return 0
	}
	if state := d.activeTxState(ctx); state != nil {
		return state.id
	}
	return 0
}

func (d *DB) activeTxState(ctx context.Context) *txState {
	if state := txStateFromContext(ctx, d); state != nil {
		return state
	}
	d.mu.Lock()
	ts := d.testState
	ms := d.manualState
	d.mu.Unlock()
	if ts != nil {
		ts.mu.Lock()
		finished := ts.finished
		ts.mu.Unlock()
		if !finished {
			return ts
		}
	}
	if ms != nil {
		ms.mu.Lock()
		finished := ms.finished
		ms.mu.Unlock()
		if !finished {
			return ms
		}
	}
	return nil
}

// Connections is a thread-safe registry of named *DB instances, matching Django's ConnectionHandler.
type Connections struct {
	mu    sync.RWMutex
	conns map[string]*DB
}

// NewConnections constructs an empty Connections registry.
func NewConnections() *Connections {
	return &Connections{
		conns: make(map[string]*DB),
	}
}

// Add registers db under alias (or DefaultAlias if alias is empty).
func (c *Connections) Add(alias string, db *DB) {
	if db == nil {
		return
	}
	if alias == "" {
		alias = db.Alias()
		if alias == "" {
			alias = DefaultAlias
		}
	}
	c.mu.Lock()
	c.conns[alias] = db
	c.mu.Unlock()
	db.SetConnections(c)
}

// Has reports whether alias is registered.
func (c *Connections) Has(alias string) bool {
	if c == nil {
		return false
	}
	if alias == "" {
		alias = DefaultAlias
	}
	c.mu.RLock()
	_, ok := c.conns[alias]
	c.mu.RUnlock()
	return ok
}

// Aliases returns all registered connection aliases in sorted order (with DefaultAlias first if present).
func (c *Connections) Aliases() []string {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	aliases := make([]string, 0, len(c.conns))
	hasDefault := false
	for a := range c.conns {
		if a == DefaultAlias {
			hasDefault = true
			continue
		}
		aliases = append(aliases, a)
	}
	c.mu.RUnlock()
	sort.Strings(aliases)
	if hasDefault {
		return append([]string{DefaultAlias}, aliases...)
	}
	return aliases
}

// Get retrieves the *DB registered under alias (or DefaultAlias if alias is empty).
func (c *Connections) Get(alias string) (*DB, error) {
	if alias == "" {
		alias = DefaultAlias
	}
	c.mu.RLock()
	db := c.conns[alias]
	c.mu.RUnlock()
	if db == nil {
		return nil, dberr.NewInterfaceError(fmt.Sprintf("The connection %q doesn't exist.", alias), nil)
	}
	return db, nil
}

// Default retrieves the *DB registered under DefaultAlias ("default").
func (c *Connections) Default() (*DB, error) {
	return c.Get(DefaultAlias)
}

// CloseAll closes every registered *DB connection and returns any joined errors.
func (c *Connections) CloseAll() error {
	c.mu.Lock()
	dbs := make([]*DB, 0, len(c.conns))
	for _, db := range c.conns {
		dbs = append(dbs, db)
	}
	c.mu.Unlock()

	var errs []error
	for _, db := range dbs {
		if err := db.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
