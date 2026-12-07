package conn

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jlmorton/gjango/db/dberr"
)

const defaultQueriesLimit = 9000

var globalCursorSeq atomic.Uint64

// ExecuteWrapperContext provides the DB and Cursor to execute_wrapper callbacks.
type ExecuteWrapperContext struct {
	Connection *DB
	Cursor     *Cursor
}

// ExecuteFunc executes a SQL statement inside an ExecuteWrapper chain.
type ExecuteFunc func(sql string, params []any, many bool, ctx ExecuteWrapperContext) error

// ExecuteWrapperFunc intercepts SQL execution on a DB or Cursor.
type ExecuteWrapperFunc func(execute ExecuteFunc, sql string, params []any, many bool, ctx ExecuteWrapperContext) error

// DebugQueryEntry mirrors Django's connection.queries entries: {"sql": ..., "time": "0.001"}.
type DebugQueryEntry struct {
	SQL  string
	Time string
}

// DebugLogRecord mirrors Django's django.db.backends debug logger arguments and extra fields.
type DebugLogRecord struct {
	Duration float64
	SQL      string
	Params   any
	Alias    string
	Message  string
}

func currentGoroutineID() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	s := strings.TrimPrefix(string(buf[:n]), "goroutine ")
	idx := strings.IndexByte(s, ' ')
	if idx <= 0 {
		return 0
	}
	id, _ := strconv.ParseUint(s[:idx], 10, 64)
	return id
}

// --- Debug / Query Logging ---

// SetDebug enables or disables Django-style DEBUG query logging on this DB.
func (d *DB) SetDebug(enabled bool) {
	d.mu.Lock()
	d.debug = enabled
	d.mu.Unlock()
}

// DebugEnabled reports whether DEBUG query logging is enabled.
func (d *DB) DebugEnabled() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.debug
}

// SetQueriesLimit configures the maximum number of debug queries retained in QueriesLog.
func (d *DB) SetQueriesLimit(limit int) {
	d.mu.Lock()
	d.queriesLimit = limit
	d.mu.Unlock()
}

// QueriesLimit returns the configured debug queries limit.
func (d *DB) QueriesLimit() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.queriesLimit <= 0 {
		return defaultQueriesLimit
	}
	return d.queriesLimit
}

// SetDebugLogger registers a callback invoked whenever a query is logged in debug mode.
func (d *DB) SetDebugLogger(fn func(DebugLogRecord)) {
	d.mu.Lock()
	d.debugLogger = fn
	d.mu.Unlock()
}

// SetWarningHandler registers a callback invoked when the queries log limit is exceeded.
func (d *DB) SetWarningHandler(fn func(string)) {
	d.mu.Lock()
	d.warningHandler = fn
	d.mu.Unlock()
}

// ResetQueries clears the recorded debug queries log.
func (d *DB) ResetQueries() {
	d.mu.Lock()
	d.queriesLog = nil
	d.mu.Unlock()
}

// Queries returns a copy of the debug queries log (emitting a warning if truncated).
func (d *DB) Queries() []DebugQueryEntry {
	d.mu.Lock()
	limit := d.queriesLimit
	if limit <= 0 {
		limit = defaultQueriesLimit
	}
	exceeded := len(d.queriesLog) > limit
	warn := d.warningHandler
	var out []DebugQueryEntry
	if exceeded {
		start := len(d.queriesLog) - limit
		out = append([]DebugQueryEntry(nil), d.queriesLog[start:]...)
	} else {
		out = append([]DebugQueryEntry(nil), d.queriesLog...)
	}
	d.mu.Unlock()

	if exceeded && warn != nil {
		warn(fmt.Sprintf("Limit for query logging exceeded, only the last %d queries will be returned.", limit))
	}
	return out
}

// QueriesLogLen returns the raw number of entries currently stored in queries_log.
func (d *DB) QueriesLogLen() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.queriesLog)
}

func (d *DB) recordDebugEntry(sqlStr string, params any, dur time.Duration, many bool, manyCount int) {
	d.mu.Lock()
	if !d.debug {
		d.mu.Unlock()
		return
	}
	loggedSQL := sqlStr
	if many {
		loggedSQL = fmt.Sprintf("%d times: %s", manyCount, sqlStr)
	}
	secs := dur.Seconds()
	entry := DebugQueryEntry{
		SQL:  loggedSQL,
		Time: fmt.Sprintf("%.3f", secs),
	}
	d.queriesLog = append(d.queriesLog, entry)
	logger := d.debugLogger
	alias := d.alias
	d.mu.Unlock()

	if logger != nil {
		var argsVal any = params
		if params == nil {
			argsVal = "None"
		} else if s, ok := params.([]any); ok && len(s) == 0 {
			argsVal = "None"
		}
		msg := fmt.Sprintf("(%.3f) %s; args=%v; alias=%s", secs, sqlStr, argsVal, alias)
		logger(DebugLogRecord{
			Duration: secs,
			SQL:      sqlStr,
			Params:   params,
			Alias:    alias,
			Message:  msg,
		})
	}
}

// --- Execute Wrappers ---

// PushExecuteWrapper registers wrapper on d and returns a pop function to remove it.
func (d *DB) PushExecuteWrapper(wrapper ExecuteWrapperFunc) func() {
	if d == nil || wrapper == nil {
		return func() {}
	}
	d.mu.Lock()
	d.executeWrappers = append(d.executeWrappers, wrapper)
	idx := len(d.executeWrappers) - 1
	d.mu.Unlock()
	return func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if idx >= 0 && idx < len(d.executeWrappers) {
			d.executeWrappers = append(d.executeWrappers[:idx], d.executeWrappers[idx+1:]...)
		}
	}
}

// WithExecuteWrapper runs fn with wrapper active on d, removing wrapper on return.
func (d *DB) WithExecuteWrapper(wrapper ExecuteWrapperFunc, fn func() error) error {
	pop := d.PushExecuteWrapper(wrapper)
	defer pop()
	return fn()
}

// ExecuteWrappers returns a snapshot of the registered ExecuteWrapperFuncs.
func (d *DB) ExecuteWrappers() []ExecuteWrapperFunc {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.executeWrappers) == 0 {
		return nil
	}
	out := make([]ExecuteWrapperFunc, len(d.executeWrappers))
	copy(out, d.executeWrappers)
	return out
}

func (d *DB) runWithWrappers(sqlStr string, params []any, many bool, cursor *Cursor, base ExecuteFunc) error {
	wrappers := d.ExecuteWrappers()
	execFn := base
	for i := len(wrappers) - 1; i >= 0; i-- {
		w := wrappers[i]
		next := execFn
		execFn = func(s string, p []any, m bool, c ExecuteWrapperContext) error {
			return w(next, s, p, m, c)
		}
	}
	return execFn(sqlStr, params, many, ExecuteWrapperContext{
		Connection: d,
		Cursor:     cursor,
	})
}

// --- Thread Sharing ---

// SetStrictThreadSharing enables or disables cross-goroutine validation on Close/queries.
func (d *DB) SetStrictThreadSharing(strict bool) {
	d.mu.Lock()
	d.strictThreadSharing = strict
	d.mu.Unlock()
}

// AllowThreadSharing reports whether thread sharing is currently enabled (count > 0).
func (d *DB) AllowThreadSharing() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.threadSharingCount > 0
}

// IncThreadSharing increments the thread sharing reference count.
func (d *DB) IncThreadSharing() {
	d.mu.Lock()
	d.threadSharingCount++
	d.mu.Unlock()
}

// DecThreadSharing decrements the thread sharing reference count.
func (d *DB) DecThreadSharing() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.threadSharingCount == 0 {
		return errors.New("Cannot decrement the thread sharing count below zero.")
	}
	d.threadSharingCount--
	return nil
}

// ValidateThreadSharing verifies the caller goroutine matches the creator goroutine
// unless AllowThreadSharing is true.
func (d *DB) ValidateThreadSharing() error {
	d.mu.Lock()
	allow := d.threadSharingCount > 0
	owner := d.ownerGoroutineID
	d.mu.Unlock()
	if !allow && owner != 0 && currentGoroutineID() != owner {
		return dberr.NewDatabaseError(
			"DatabaseWrapper objects created in a thread can only be used in that same thread.",
			nil,
		)
	}
	return nil
}

// --- Health Checks, ConnectionCreated, InitConnectionState, Transaction Mode ---

// SetBeginSQL overrides the SQL emitted to begin transactions (e.g. "BEGIN IMMEDIATE").
func (d *DB) SetBeginSQL(sqlStr string) {
	d.mu.Lock()
	d.beginSQLOverride = sqlStr
	d.mu.Unlock()
}

// SetConnHealthChecks enables or disables connection health checks.
func (d *DB) SetConnHealthChecks(enabled bool) {
	d.mu.Lock()
	d.connHealthChecks = enabled
	d.mu.Unlock()
}

// SetUsableCheck overrides IsUsable() for testing connection failure recovery.
func (d *DB) SetUsableCheck(fn func() bool) {
	d.mu.Lock()
	d.usableCheck = fn
	d.mu.Unlock()
}

// IsUsable reports whether the underlying database connection is alive.
func (d *DB) IsUsable() bool {
	d.mu.Lock()
	closed := d.closed
	sqlDB := d.sqlDB
	custom := d.usableCheck
	d.mu.Unlock()
	if closed || sqlDB == nil {
		return false
	}
	if custom != nil {
		return custom()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return sqlDB.PingContext(ctx) == nil
}

func (d *DB) markErrorOccurred() {
	d.mu.Lock()
	d.errorsOccurred = true
	d.mu.Unlock()
}

// SetErrorsOccurred marks whether database errors occurred on this connection.
func (d *DB) SetErrorsOccurred(v bool) {
	d.mu.Lock()
	d.errorsOccurred = v
	d.mu.Unlock()
}

// CloseIfUnusableOrObsolete closes the connection if errors occurred (or health check fails)
// or marks health check pending.
func (d *DB) CloseIfUnusableOrObsolete() {
	d.mu.Lock()
	closed := d.closed
	hc := d.connHealthChecks
	errOcc := d.errorsOccurred
	if hc {
		d.needsHealthCheck = true
	}
	d.mu.Unlock()
	if !closed && errOcc {
		if hc && d.IsUsable() {
			d.mu.Lock()
			d.errorsOccurred = false
			d.needsHealthCheck = false
			d.mu.Unlock()
			return
		}
		_ = d.Close()
	}
}

// EnsureConnection ensures the connection is open and healthy, reconnecting if needed.
func (d *DB) EnsureConnection(ctx context.Context) error {
	d.mu.Lock()
	closed := d.closed
	hc := d.connHealthChecks
	needsHC := d.needsHealthCheck
	d.mu.Unlock()

	if !closed && hc && needsHC {
		if !d.IsUsable() {
			_ = d.Close()
			closed = true
		} else {
			d.mu.Lock()
			d.needsHealthCheck = false
			d.mu.Unlock()
		}
	}
	if closed {
		if err := d.Reconnect(); err != nil {
			return err
		}
	}
	return nil
}

// OnConnectionCreated registers a hook invoked when a connection opens/reconnects.
func (d *DB) OnConnectionCreated(fn func(*DB)) func() {
	if d == nil || fn == nil {
		return func() {}
	}
	d.mu.Lock()
	d.connCreatedHooks = append(d.connCreatedHooks, fn)
	idx := len(d.connCreatedHooks) - 1
	d.mu.Unlock()
	return func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if idx >= 0 && idx < len(d.connCreatedHooks) {
			d.connCreatedHooks[idx] = nil
		}
	}
}

func (d *DB) fireConnectionCreated() {
	d.mu.Lock()
	hooks := make([]func(*DB), len(d.connCreatedHooks))
	copy(hooks, d.connCreatedHooks)
	d.mu.Unlock()
	for _, h := range hooks {
		if h != nil {
			h(d)
		}
	}
}

// InitConnectionState tracks per-connection initialization calls (matching Django's init_connection_state).
func (d *DB) InitConnectionState(onFirstInit func() error) error {
	d.mu.Lock()
	already := d.initConnStateCalls > 0
	if !already {
		d.initConnStateCalls++
	}
	d.mu.Unlock()
	if !already && onFirstInit != nil {
		return onFirstInit()
	}
	return nil
}

// SetDisableServerSideCursors controls whether PostgreSQL server-side cursors are disabled.
func (d *DB) SetDisableServerSideCursors(disabled bool) {
	d.mu.Lock()
	d.disableServerSideCursors = disabled
	d.mu.Unlock()
}

// DisableServerSideCursors reports whether server-side cursors are disabled.
func (d *DB) DisableServerSideCursors() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.disableServerSideCursors
}

// --- Constraint Checking ---

// DisableConstraintChecking disables foreign key constraint checking where supported.
// Returns true if checks were previously enabled (or deferred on PG).
func (d *DB) DisableConstraintChecking(ctx context.Context) (bool, error) {
	if d == nil || d.Backend() == nil {
		return false, nil
	}
	vendor := d.Backend().Vendor()
	switch vendor {
	case "sqlite":
		// Pin a connection on DB if none is active so PRAGMA persists across calls.
		var enabled int
		if err := d.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&enabled); err != nil {
			return false, err
		}
		if _, err := d.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
			return false, err
		}
		return enabled != 0, nil
	case "postgresql":
		if _, err := d.ExecContext(ctx, "SET CONSTRAINTS ALL DEFERRED"); err != nil {
			return false, err
		}
		return true, nil
	default:
		return false, nil
	}
}

// EnableConstraintChecking re-enables foreign key constraint checking where supported.
func (d *DB) EnableConstraintChecking(ctx context.Context) error {
	if d == nil || d.Backend() == nil {
		return nil
	}
	switch d.Backend().Vendor() {
	case "sqlite":
		_, err := d.ExecContext(ctx, "PRAGMA foreign_keys = ON")
		return err
	case "postgresql":
		_, err := d.ExecContext(ctx, "SET CONSTRAINTS ALL IMMEDIATE")
		return err
	default:
		return nil
	}
}

// ConstraintChecksDisabled runs fn with foreign key constraint checks disabled,
// restoring constraint checking on return.
func (d *DB) ConstraintChecksDisabled(ctx context.Context, fn func(context.Context) error) error {
	if d == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	// On SQLite inside autocommit, pin a *sql.Conn so PRAGMA foreign_keys applies consistently.
	var pinned *sql.Conn
	if d.Backend() != nil && d.Backend().Vendor() == "sqlite" && d.activeTxState(ctx) == nil && d.pinnedConnFromContext(ctx) == nil {
		if sqlDB := d.SQLDB(); sqlDB != nil {
			c, err := sqlDB.Conn(ctx)
			if err != nil {
				return d.TranslateError(err)
			}
			defer c.Close()
			pinned = c
			ctx = WithPinnedConn(ctx, d, pinned)
		}
	}

	wasEnabled, err := d.DisableConstraintChecking(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if wasEnabled {
			_ = d.EnableConstraintChecking(context.WithoutCancel(ctx))
		}
	}()
	return fn(ctx)
}

// CheckConstraints checks foreign key integrity for tableNames (or all tables if empty),
// returning IntegrityError if any constraint violation is found.
func (d *DB) CheckConstraints(ctx context.Context, tableNames ...string) error {
	if d == nil || d.Backend() == nil {
		return nil
	}
	ops := d.Operations()
	switch d.Backend().Vendor() {
	case "sqlite":
		if len(tableNames) == 0 && d.Introspection() != nil {
			var err error
			tableNames, err = d.Introspection().TableNames(ctx, false)
			if err != nil {
				return err
			}
		}
		for _, tableName := range tableNames {
			qTable := tableName
			if ops != nil {
				qTable = ops.QuoteName(tableName)
			}
			rows, err := d.QueryContext(ctx, fmt.Sprintf("PRAGMA foreign_key_check(%s)", qTable))
			if err != nil {
				return err
			}
			hasViolation := rows.Next()
			var badTable, refTable string
			var rowid, fkid sql.NullInt64
			if hasViolation {
				_ = rows.Scan(&badTable, &rowid, &refTable, &fkid)
			}
			_ = rows.Close()
			if hasViolation {
				return dberr.NewIntegrityError(
					fmt.Sprintf("The row in table '%s' with primary key '%d' has an invalid foreign key: %s contains a value that does not have a corresponding value in %s.",
						tableName, rowid.Int64, tableName, refTable),
					nil,
				)
			}
		}
		return nil
	case "postgresql":
		_, err := d.ExecContext(ctx, "SET CONSTRAINTS ALL IMMEDIATE")
		return err
	default:
		return nil
	}
}

// --- Cursor & ServerSideCursor ---

// Cursor provides a Django-style stateful database cursor over *DB.
type Cursor struct {
	db                *DB
	mu                sync.Mutex
	closed            bool
	cols              []string
	rows              [][]any
	pos               int
	lastSQL           string
	lastParams        []any
	lastExecutedQuery string
}

// Cursor opens a new stateful Cursor bound to d.
func (d *DB) Cursor(ctx context.Context) (*Cursor, error) {
	if d == nil {
		return nil, dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if err := d.EnsureConnection(ctx); err != nil {
		return nil, err
	}
	d.mu.Lock()
	strict := d.strictThreadSharing
	d.mu.Unlock()
	if strict {
		if err := d.ValidateThreadSharing(); err != nil {
			return nil, err
		}
	}
	return &Cursor{db: d}, nil
}

// Closed reports whether Close() has been called on the cursor.
func (c *Cursor) Closed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// Close closes the cursor and releases buffered rows.
func (c *Cursor) Close() error {
	c.mu.Lock()
	c.closed = true
	c.rows = nil
	c.cols = nil
	c.mu.Unlock()
	return nil
}

func (c *Cursor) closedError() error {
	if f := c.db.Features(); f != nil && f.ClosedCursorErrorKind() != nil {
		if errors.Is(f.ClosedCursorErrorKind(), dberr.ErrInterface) {
			return dberr.NewInterfaceError("cursor already closed", nil)
		}
	}
	return dberr.NewProgrammingError("Cannot operate on a closed cursor.", nil)
}

// LastExecutedQuery returns the formatted SQL string for the most recent query on this cursor.
func (c *Cursor) LastExecutedQuery() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastExecutedQuery
}

// Execute runs a SQL statement with optional parameters (converting Python `%s` / `%(k)s`
// placeholders when appropriate) and buffers any result rows for FetchOne/FetchMany/FetchAll.
func (c *Cursor) Execute(ctx context.Context, query string, params ...any) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return c.closedError()
	}
	c.mu.Unlock()

	if err := c.db.ValidateNoBrokenTransaction(ctx); err != nil {
		return err
	}

	start := time.Now()
	var execSQL string
	var execArgs []any
	var cols []string
	var resultRows [][]any

	err := c.db.runWithWrappers(query, params, false, c, func(wSQL string, wParams []any, _ bool, _ ExecuteWrapperContext) error {
		translatedSQL, translatedArgs, prepErr := c.prepareSQLAndParams(wSQL, wParams)
		if prepErr != nil {
			return prepErr
		}
		execSQL = wSQL
		execArgs = wParams

		target := c.db.executorForContext(ctx)
		if target == nil {
			return dberr.NewInterfaceError("database connection is not initialized", nil)
		}
		if isSelectLike(translatedSQL) {
			rows, qErr := target.QueryContext(ctx, translatedSQL, translatedArgs...)
			if qErr != nil {
				return c.db.TranslateError(qErr)
			}
			defer rows.Close()
			colNames, cErr := rows.Columns()
			if cErr != nil {
				return c.db.TranslateError(cErr)
			}
			cols = colNames
			for rows.Next() {
				dest := make([]any, len(colNames))
				ptrs := make([]any, len(colNames))
				for i := range dest {
					ptrs[i] = &dest[i]
				}
				if sErr := rows.Scan(ptrs...); sErr != nil {
					return c.db.TranslateError(sErr)
				}
				for i, v := range dest {
					if b, ok := v.([]byte); ok {
						dest[i] = string(b)
					}
				}
				resultRows = append(resultRows, dest)
			}
			if rErr := rows.Err(); rErr != nil {
				return c.db.TranslateError(rErr)
			}
		} else {
			if _, eErr := target.ExecContext(ctx, translatedSQL, translatedArgs...); eErr != nil {
				return c.db.TranslateError(eErr)
			}
		}
		return nil
	})

	dur := time.Since(start)
	formatted := FormatLastExecutedQuery(query, params)

	c.mu.Lock()
	c.cols = cols
	c.rows = resultRows
	c.pos = 0
	c.lastSQL = execSQL
	c.lastParams = execArgs
	c.lastExecutedQuery = formatted
	c.mu.Unlock()

	if err != nil {
		c.db.markErrorOccurred()
		c.db.recordQuery(ctx, query, params, dur, err)
		return err
	}
	c.db.recordQuery(ctx, formatted, params, dur, nil)
	return nil
}

// ExecuteNamed runs a SQL statement with Python pyformat `%(name)s` named parameters.
func (c *Cursor) ExecuteNamed(ctx context.Context, query string, namedParams map[string]any) error {
	sqlStr, args, err := interpolatePyformatNamed(query, namedParams)
	if err != nil {
		return err
	}
	return c.ExecuteWithRawSQL(ctx, query, sqlStr, args, namedParams)
}

// ExecuteWithRawSQL executes translatedSQL with args while recording originalSQL/origParams for last_executed_query.
func (c *Cursor) ExecuteWithRawSQL(ctx context.Context, originalSQL, translatedSQL string, args []any, origParams any) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return c.closedError()
	}
	c.mu.Unlock()

	if err := c.db.ValidateNoBrokenTransaction(ctx); err != nil {
		return err
	}
	target := c.db.executorForContext(ctx)
	if target == nil {
		return dberr.NewInterfaceError("database connection is not initialized", nil)
	}
	start := time.Now()
	rebound := c.rebindQuery(translatedSQL)
	_, err := target.ExecContext(ctx, rebound, args...)
	dur := time.Since(start)
	if err != nil {
		err = c.db.TranslateError(err)
		c.db.markErrorOccurred()
		c.db.recordQuery(ctx, originalSQL, args, dur, err)
		return err
	}
	formatted := FormatLastExecutedQueryNamed(originalSQL, origParams)
	c.mu.Lock()
	c.lastExecutedQuery = formatted
	c.mu.Unlock()
	c.db.recordQuery(ctx, formatted, args, dur, nil)
	return nil
}

// ExecuteMany executes query for each parameter slice in paramList.
func (c *Cursor) ExecuteMany(ctx context.Context, query string, paramList [][]any) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return c.closedError()
	}
	c.mu.Unlock()

	if err := c.db.ValidateNoBrokenTransaction(ctx); err != nil {
		return err
	}

	start := time.Now()
	var err error
	err = c.db.runWithWrappers(query, []any{paramList}, true, c, func(wSQL string, _ []any, _ bool, _ ExecuteWrapperContext) error {
		if len(paramList) == 0 {
			return nil
		}
		target := c.db.executorForContext(ctx)
		if target == nil {
			return dberr.NewInterfaceError("database connection is not initialized", nil)
		}
		for _, pRow := range paramList {
			translatedSQL, translatedArgs, prepErr := c.prepareSQLAndParams(wSQL, pRow)
			if prepErr != nil {
				return prepErr
			}
			if _, eErr := target.ExecContext(ctx, translatedSQL, translatedArgs...); eErr != nil {
				return c.db.TranslateError(eErr)
			}
		}
		return nil
	})

	dur := time.Since(start)
	if err != nil {
		c.db.markErrorOccurred()
		return err
	}
	c.db.recordDebugEntry(query, paramList, dur, true, len(paramList))
	return nil
}

// ExecuteManyNamed executes a pyformat SQL statement for each map in paramList.
func (c *Cursor) ExecuteManyNamed(ctx context.Context, query string, paramList []map[string]any) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return c.closedError()
	}
	c.mu.Unlock()
	if err := c.db.ValidateNoBrokenTransaction(ctx); err != nil {
		return err
	}
	start := time.Now()
	target := c.db.executorForContext(ctx)
	if target == nil {
		return dberr.NewInterfaceError("database connection is not initialized", nil)
	}
	for _, pMap := range paramList {
		tSQL, args, err := interpolatePyformatNamed(query, pMap)
		if err != nil {
			return err
		}
		if _, err := target.ExecContext(ctx, c.rebindQuery(tSQL), args...); err != nil {
			return c.db.TranslateError(err)
		}
	}
	c.db.recordDebugEntry(query, paramList, time.Since(start), true, len(paramList))
	return nil
}

// CallProc invokes a stored procedure or function, rejecting kparams when unsupported.
func (c *Cursor) CallProc(ctx context.Context, procName string, params []any, kparams map[string]any) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return c.closedError()
	}
	c.mu.Unlock()

	if kparams != nil && (c.db.Features() == nil || !c.db.Features().SupportsCallprocKwargs()) {
		return dberr.NewNotSupportedError(
			"Keyword parameters for callproc are not supported on this database backend.",
			nil,
		)
	}
	if err := c.db.ValidateNoBrokenTransaction(ctx); err != nil {
		return err
	}
	target := c.db.executorForContext(ctx)
	if target == nil {
		return dberr.NewInterfaceError("database connection is not initialized", nil)
	}
	ops := c.db.Operations()
	phs := make([]string, len(params))
	for i := range params {
		if ops != nil {
			phs[i] = ops.Placeholder(i + 1)
		} else {
			phs[i] = "?"
		}
	}
	qName := procName
	if ops != nil {
		qName = ops.QuoteName(procName)
	}
	callSQL := fmt.Sprintf("SELECT * FROM %s(%s)", qName, strings.Join(phs, ", "))
	_, err := target.ExecContext(ctx, callSQL, params...)
	if err != nil {
		return c.db.TranslateError(err)
	}
	return nil
}

// FetchOne returns the next buffered row, or (nil, false, nil) if exhausted.
func (c *Cursor) FetchOne() ([]any, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, false, c.closedError()
	}
	if c.pos >= len(c.rows) {
		return nil, false, nil
	}
	row := c.rows[c.pos]
	c.pos++
	return row, true, nil
}

// FetchMany returns up to n buffered rows.
func (c *Cursor) FetchMany(n int) ([][]any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, c.closedError()
	}
	if n <= 0 || c.pos >= len(c.rows) {
		return nil, nil
	}
	end := c.pos + n
	if end > len(c.rows) {
		end = len(c.rows)
	}
	out := c.rows[c.pos:end]
	c.pos = end
	return out, nil
}

// FetchAll returns all remaining buffered rows.
func (c *Cursor) FetchAll() ([][]any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, c.closedError()
	}
	if c.pos >= len(c.rows) {
		return nil, nil
	}
	out := c.rows[c.pos:]
	c.pos = len(c.rows)
	return out, nil
}

// Columns returns column names from the last Execute result.
func (c *Cursor) Columns() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.cols...)
}

func (c *Cursor) prepareSQLAndParams(query string, params []any) (string, []any, error) {
	// Support Django '%s' format placeholders and '%%' literal percent escapes when params != nil.
	if params == nil {
		return query, nil, nil
	}
	var out strings.Builder
	paramIdx := 0
	for i := 0; i < len(query); i++ {
		if query[i] == '%' && i+1 < len(query) {
			if query[i+1] == '%' {
				out.WriteByte('%')
				i++
				continue
			}
			if query[i+1] == 's' {
				if paramIdx >= len(params) {
					return "", nil, dberr.NewProgrammingError("not enough arguments for format string", nil)
				}
				ph := "?"
				if c.db.Operations() != nil {
					ph = c.db.Operations().Placeholder(paramIdx + 1)
				}
				out.WriteString(ph)
				paramIdx++
				i++
				continue
			}
		}
		out.WriteByte(query[i])
	}
	// Also count native '?' placeholders if no '%s' were used.
	if paramIdx == 0 && len(params) > 0 {
		qCount := strings.Count(query, "?")
		if qCount > 0 {
			if qCount != len(params) {
				return "", nil, dberr.NewProgrammingError(
					fmt.Sprintf("incorrect number of bindings supplied: got %d, want %d", len(params), qCount),
					nil,
				)
			}
			return c.rebindQuery(query), params, nil
		}
	}
	if paramIdx != len(params) {
		return "", nil, dberr.NewProgrammingError(
			fmt.Sprintf("not all arguments converted during string formatting: %d != %d", paramIdx, len(params)),
			nil,
		)
	}
	return out.String(), params, nil
}

func (c *Cursor) rebindQuery(query string) string {
	ops := c.db.Operations()
	if ops == nil || ops.Placeholder(1) == "?" {
		return query
	}
	var out strings.Builder
	idx := 1
	inSingle := false
	for i := 0; i < len(query); i++ {
		ch := query[i]
		if ch == '\'' {
			inSingle = !inSingle
			out.WriteByte(ch)
			continue
		}
		if ch == '?' && !inSingle {
			out.WriteString(ops.Placeholder(idx))
			idx++
			continue
		}
		out.WriteByte(ch)
	}
	return out.String()
}

func isSelectLike(sqlStr string) bool {
	trimmed := strings.TrimSpace(sqlStr)
	upper := strings.ToUpper(trimmed)
	return strings.HasPrefix(upper, "SELECT") ||
		strings.HasPrefix(upper, "WITH") ||
		strings.HasPrefix(upper, "PRAGMA") ||
		strings.HasPrefix(upper, "SHOW") ||
		strings.HasPrefix(upper, "EXPLAIN") ||
		strings.Contains(upper, " RETURNING ")
}

var pyformatKeyRe = regexp.MustCompile(`%\(([^)]+)\)s`)

func interpolatePyformatNamed(query string, params map[string]any) (string, []any, error) {
	var args []any
	var missing string
	replaced := pyformatKeyRe.ReplaceAllStringFunc(query, func(match string) string {
		key := match[2 : len(match)-2]
		val, ok := params[key]
		if !ok {
			missing = key
			return match
		}
		args = append(args, val)
		return "?"
	})
	if missing != "" {
		return "", nil, dberr.NewProgrammingError(fmt.Sprintf("missing parameter %q", missing), nil)
	}
	replaced = strings.ReplaceAll(replaced, "%%", "%")
	return replaced, args, nil
}

// FormatLastExecutedQuery renders sqlStr with positional params substituted as SQL literals.
func FormatLastExecutedQuery(sqlStr string, params []any) string {
	if sqlStr == "" || len(params) == 0 {
		return sqlStr
	}
	var out strings.Builder
	idx := 0
	for i := 0; i < len(sqlStr); i++ {
		if sqlStr[i] == '%' && i+1 < len(sqlStr) {
			if sqlStr[i+1] == '%' {
				out.WriteByte('%')
				i++
				continue
			}
			if sqlStr[i+1] == 's' && idx < len(params) {
				out.WriteString(formatSQLLiteral(params[idx]))
				idx++
				i++
				continue
			}
		}
		if sqlStr[i] == '?' && idx < len(params) {
			out.WriteString(formatSQLLiteral(params[idx]))
			idx++
			continue
		}
		out.WriteByte(sqlStr[i])
	}
	return out.String()
}

// FormatLastExecutedQueryNamed renders sqlStr with named pyformat params substituted directly.
func FormatLastExecutedQueryNamed(sqlStr string, params any) string {
	m, ok := params.(map[string]any)
	if !ok || len(m) == 0 {
		return sqlStr
	}
	return pyformatKeyRe.ReplaceAllStringFunc(sqlStr, func(match string) string {
		key := match[2 : len(match)-2]
		if v, exists := m[key]; exists {
			return fmt.Sprint(v)
		}
		return match
	})
}

func formatSQLLiteral(v any) string {
	if v == nil {
		return "NULL"
	}
	switch x := v.(type) {
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	case []byte:
		if bytes.IndexByte(x, 0) >= 0 {
			return fmt.Sprintf("E'\\\\x%x'", x)
		}
		return "'" + strings.ReplaceAll(string(x), "'", "''") + "'"
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return fmt.Sprint(x)
	default:
		return "'" + strings.ReplaceAll(fmt.Sprint(x), "'", "''") + "'"
	}
}

// --- PostgreSQL Server-Side Cursor ---

// ServerSideCursor manages a PostgreSQL server-side named cursor (`_django_curs_...`).
type ServerSideCursor struct {
	db       *DB
	name     string
	sql      string
	args     []any
	chunkSz  int
	conn     *sql.Conn
	ownsConn bool
	inTx     bool
	opened   bool
	closed   bool
	buf      [][]any
	bufPos   int
	exhausted bool
}

// OpenServerSideCursor opens a PostgreSQL server-side cursor (or buffered client cursor
// when DisableServerSideCursors is true or vendor != "postgresql").
func (d *DB) OpenServerSideCursor(ctx context.Context, query string, chunkSize int, args ...any) (*ServerSideCursor, error) {
	if chunkSize <= 0 {
		chunkSize = 2000
	}
	sc := &ServerSideCursor{
		db:      d,
		sql:     query,
		args:    args,
		chunkSz: chunkSize,
	}
	if d.Backend() == nil || d.Backend().Vendor() != "postgresql" || d.DisableServerSideCursors() {
		// Client-side execution: no entry in pg_cursors.
		rows, err := d.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			return nil, d.TranslateError(err)
		}
		for rows.Next() {
			dest := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range dest {
				ptrs[i] = &dest[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				return nil, d.TranslateError(err)
			}
			sc.buf = append(sc.buf, dest)
		}
		if err := rows.Err(); err != nil {
			return nil, d.TranslateError(err)
		}
		sc.exhausted = true
		sc.opened = true
		return sc, nil
	}

	// Open named PostgreSQL cursor on pinned connection / active transaction.
	execTarget := d.executorForContext(ctx)
	d.mu.Lock()
	isRawPool := d.sqlDB != nil && execTarget == sqlExecutor(d.sqlDB)
	d.mu.Unlock()
	if isRawPool {
		if sqlDB := d.SQLDB(); sqlDB != nil {
			c, err := sqlDB.Conn(ctx)
			if err != nil {
				return nil, d.TranslateError(err)
			}
			if _, err := c.ExecContext(ctx, "BEGIN"); err != nil {
				_ = c.Close()
				return nil, d.TranslateError(err)
			}
			sc.conn = c
			sc.ownsConn = true
			sc.inTx = true
			execTarget = c
		}
	}
	seq := globalCursorSeq.Add(1)
	sc.name = fmt.Sprintf("_django_curs_%d_%d", currentGoroutineID(), seq)
	qName := d.Operations().QuoteName(sc.name)
	declareSQL := fmt.Sprintf("DECLARE %s NO SCROLL CURSOR WITHOUT HOLD FOR %s", qName, query)
	if _, err := execTarget.ExecContext(ctx, declareSQL, args...); err != nil {
		if sc.ownsConn && sc.conn != nil {
			_, _ = sc.conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK")
			_ = sc.conn.Close()
		}
		return nil, d.TranslateError(err)
	}
	sc.opened = true
	return sc, nil
}

// Name returns the PostgreSQL cursor name (or "" for client-side fallback).
func (sc *ServerSideCursor) Name() string {
	return sc.name
}

// Next returns the next row from the cursor, fetching a new chunk from PostgreSQL if needed.
func (sc *ServerSideCursor) Next(ctx context.Context) ([]any, bool, error) {
	if sc.closed {
		return nil, false, dberr.NewInterfaceError("cursor already closed", nil)
	}
	if sc.bufPos < len(sc.buf) {
		row := sc.buf[sc.bufPos]
		sc.bufPos++
		return row, true, nil
	}
	if sc.exhausted {
		return nil, false, nil
	}
	var execTarget sqlExecutor
	if sc.conn != nil {
		execTarget = sc.conn
	} else {
		execTarget = sc.db.executorForContext(ctx)
	}
	qName := sc.db.Operations().QuoteName(sc.name)
	fetchSQL := fmt.Sprintf("FETCH %d FROM %s", sc.chunkSz, qName)
	rows, err := execTarget.QueryContext(ctx, fetchSQL)
	if err != nil {
		return nil, false, sc.db.TranslateError(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, false, sc.db.TranslateError(err)
	}
	sc.buf = nil
	sc.bufPos = 0
	for rows.Next() {
		dest := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range dest {
			ptrs[i] = &dest[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, false, sc.db.TranslateError(err)
		}
		sc.buf = append(sc.buf, dest)
	}
	if err := rows.Err(); err != nil {
		return nil, false, sc.db.TranslateError(err)
	}
	if len(sc.buf) == 0 {
		sc.exhausted = true
		return nil, false, nil
	}
	row := sc.buf[0]
	sc.bufPos = 1
	return row, true, nil
}

// Close closes the server-side PostgreSQL cursor and any owned connection.
func (sc *ServerSideCursor) Close(ctx context.Context) error {
	if sc.closed {
		return nil
	}
	sc.closed = true
	var closeErr error
	if sc.opened && sc.name != "" {
		var execTarget sqlExecutor
		if sc.conn != nil {
			execTarget = sc.conn
		} else {
			execTarget = sc.db.executorForContext(ctx)
		}
		if execTarget != nil {
			qName := sc.db.Operations().QuoteName(sc.name)
			_, closeErr = execTarget.ExecContext(context.WithoutCancel(ctx), "CLOSE "+qName)
		}
	}
	if sc.ownsConn && sc.conn != nil {
		if sc.inTx {
			_, _ = sc.conn.ExecContext(context.WithoutCancel(ctx), "COMMIT")
		}
		if err := sc.conn.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
	}
	return closeErr
}

// BaseDisplayName matches Django's BaseDatabaseWrapper.display_name.
const BaseDisplayName = "unknown"

// BaseGetDatabaseVersion matches Django's BaseDatabaseWrapper.get_database_version().
func BaseGetDatabaseVersion() ([]int, error) {
	return nil, dberr.NewNotSupportedError(
		"subclasses of BaseDatabaseWrapper may require a get_database_version() method.",
		nil,
	)
}

// Repr returns Django-style DatabaseWrapper representation.
func (d *DB) Repr() string {
	vendor := "unknown"
	alias := ""
	if d != nil {
		alias = d.alias
		if d.backend != nil {
			vendor = d.backend.Vendor()
		}
	}
	return fmt.Sprintf("<DatabaseWrapper vendor='%s' alias='%s'>", vendor, alias)
}

// CheckDatabaseVersionSupported validates minimum_database_version if configured on features.
func (d *DB) CheckDatabaseVersionSupported(ctx context.Context) error {
	if d == nil || d.backend == nil {
		return nil
	}
	if fp, ok := d.backend.Features().(interface{ MinimumDatabaseVersion() []int }); ok {
		if len(fp.MinimumDatabaseVersion()) == 0 {
			return nil
		}
	}
	if checker, ok := d.backend.(interface{ CheckDatabaseVersionSupported(context.Context, any) error }); ok {
		return checker.CheckDatabaseVersionSupported(ctx, d)
	}
	return nil
}
