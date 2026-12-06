package conn_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

func boolPtr(v bool) *bool { return &v }

// ---------------------------------------------------------------------------
// In-memory transactional fake SQL driver & backend
// ---------------------------------------------------------------------------

var errDriverIntegrity = errors.New("driver: UNIQUE constraint failed")
var errDriverGeneric = errors.New("driver: database execution error")

type recordedExec struct {
	ConnID uint64
	SQL    string
	Args   []any
}

type fakeDBStore struct {
	mu      sync.Mutex
	nextID  atomic.Uint64
	data    map[string]string
	history []recordedExec
}

func newFakeDBStore() *fakeDBStore {
	return &fakeDBStore{
		data: make(map[string]string),
	}
}

func (s *fakeDBStore) record(connID uint64, query string, args []driver.NamedValue) {
	copied := make([]any, len(args))
	for i, a := range args {
		copied[i] = a.Value
	}
	s.mu.Lock()
	s.history = append(s.history, recordedExec{
		ConnID: connID,
		SQL:    query,
		Args:   copied,
	})
	s.mu.Unlock()
}

func (s *fakeDBStore) sqlHistory() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.history))
	for i, h := range s.history {
		out[i] = h.SQL
	}
	return out
}

func (s *fakeDBStore) execHistory() []recordedExec {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]recordedExec, len(s.history))
	copy(out, s.history)
	return out
}

func (s *fakeDBStore) resetHistory() {
	s.mu.Lock()
	s.history = nil
	s.mu.Unlock()
}

func (s *fakeDBStore) snapshot() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.data)
}

type fakeConnector struct {
	store *fakeDBStore
}

func (c *fakeConnector) Connect(context.Context) (driver.Conn, error) {
	return &fakeConn{
		id:    c.store.nextID.Add(1),
		store: c.store,
	}, nil
}

func (c *fakeConnector) Driver() driver.Driver {
	return &fakeDriver{store: c.store}
}

type fakeDriver struct {
	store *fakeDBStore
}

func (d *fakeDriver) Open(string) (driver.Conn, error) {
	return &fakeConn{
		id:    d.store.nextID.Add(1),
		store: d.store,
	}, nil
}

type fakeConn struct {
	id         uint64
	store      *fakeDBStore
	inTx       bool
	txData     map[string]string
	savepoints []savepointSnapshot
}

type savepointSnapshot struct {
	name string
	data map[string]string
}

func (c *fakeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("Prepare not implemented")
}

func (c *fakeConn) Close() error {
	c.inTx = false
	c.txData = nil
	c.savepoints = nil
	return nil
}

func (c *fakeConn) Begin() (driver.Tx, error) {
	return nil, errors.New("sql.Tx Begin should not be used by db/conn")
}

func (c *fakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.store.record(c.id, query, args)

	upper := strings.TrimSpace(strings.ToUpper(query))
	switch {
	case upper == "FAIL_INTEGRITY":
		return nil, errDriverIntegrity
	case upper == "FAIL_DB":
		return nil, errDriverGeneric
	case upper == "BEGIN":
		c.inTx = true
		c.txData = c.store.snapshot()
		c.savepoints = nil
		return driver.RowsAffected(0), nil
	case upper == "COMMIT":
		if c.inTx {
			if c.txData["__fail_commit__"] != "" {
				return nil, errDriverIntegrity
			}
			c.store.mu.Lock()
			c.store.data = maps.Clone(c.txData)
			c.store.mu.Unlock()
			c.inTx = false
			c.txData = nil
			c.savepoints = nil
		}
		return driver.RowsAffected(0), nil
	case upper == "ROLLBACK":
		c.inTx = false
		c.txData = nil
		c.savepoints = nil
		return driver.RowsAffected(0), nil
	case strings.HasPrefix(upper, "SAVEPOINT "):
		name := strings.TrimSpace(query[len("SAVEPOINT "):])
		var snap map[string]string
		if c.inTx {
			snap = maps.Clone(c.txData)
		} else {
			snap = c.store.snapshot()
		}
		c.savepoints = append(c.savepoints, savepointSnapshot{name: name, data: snap})
		return driver.RowsAffected(0), nil
	case strings.HasPrefix(upper, "RELEASE SAVEPOINT "):
		name := strings.TrimSpace(query[len("RELEASE SAVEPOINT "):])
		idx := -1
		for i := len(c.savepoints) - 1; i >= 0; i-- {
			if c.savepoints[i].name == name {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, fmt.Errorf("unknown savepoint %q", name)
		}
		c.savepoints = c.savepoints[:idx]
		return driver.RowsAffected(0), nil
	case strings.HasPrefix(upper, "ROLLBACK TO SAVEPOINT "):
		name := strings.TrimSpace(query[len("ROLLBACK TO SAVEPOINT "):])
		idx := -1
		for i := len(c.savepoints) - 1; i >= 0; i-- {
			if c.savepoints[i].name == name {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, fmt.Errorf("unknown savepoint %q", name)
		}
		if c.inTx {
			c.txData = maps.Clone(c.savepoints[idx].data)
		}
		c.savepoints = c.savepoints[:idx+1]
		return driver.RowsAffected(0), nil
	case strings.HasPrefix(upper, "PUT "):
		if len(args) != 2 {
			return nil, fmt.Errorf("PUT requires 2 args, got %d", len(args))
		}
		k := fmt.Sprint(args[0].Value)
		v := fmt.Sprint(args[1].Value)
		if c.inTx {
			c.txData[k] = v
		} else {
			c.store.mu.Lock()
			c.store.data[k] = v
			c.store.mu.Unlock()
		}
		return driver.RowsAffected(1), nil
	default:
		return driver.RowsAffected(0), nil
	}
}

func (c *fakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.store.record(c.id, query, args)

	upper := strings.TrimSpace(strings.ToUpper(query))
	if upper == "FAIL_DB" {
		return nil, errDriverGeneric
	}
	if strings.HasPrefix(upper, "GET ") {
		if len(args) != 1 {
			return nil, fmt.Errorf("GET requires 1 arg, got %d", len(args))
		}
		k := fmt.Sprint(args[0].Value)
		var val string
		var ok bool
		if c.inTx {
			val, ok = c.txData[k]
		} else {
			c.store.mu.Lock()
			val, ok = c.store.data[k]
			c.store.mu.Unlock()
		}
		if !ok {
			return &fakeRows{cols: []string{"val"}}, nil
		}
		return &fakeRows{cols: []string{"val"}, rows: [][]driver.Value{{val}}}, nil
	}
	return &fakeRows{cols: []string{"val"}, rows: [][]driver.Value{{"ok"}}}, nil
}

type fakeRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

// fakeBackend implements backend.Backend for testing conn.DB.
type fakeBackend struct {
	ops      backend.Operations
	features backend.Features
	openErr  error
	openFn   func(string) (*sql.DB, error)
}

type fakeOperations struct {
	backend.BaseOperations
}

func (fakeOperations) QuoteName(name string) string { return `"` + name + `"` }
func (fakeOperations) Placeholder(index int) string { return "?" }
func (fakeOperations) LastInsertID(context.Context, backend.Executor, string, string) (int64, error) {
	return 0, nil
}
func (fakeOperations) DateExtractSQL(string, string, []any) (string, []any, error) {
	return "", nil, nil
}
func (fakeOperations) DatetimeExtractSQL(string, string, []any, string) (string, []any, error) {
	return "", nil, nil
}
func (fakeOperations) TimeExtractSQL(string, string, []any) (string, []any, error) {
	return "", nil, nil
}
func (fakeOperations) DateTruncSQL(string, string, []any, string) (string, []any, error) {
	return "", nil, nil
}
func (fakeOperations) DatetimeTruncSQL(string, string, []any, string) (string, []any, error) {
	return "", nil, nil
}
func (fakeOperations) TimeTruncSQL(string, string, []any, string) (string, []any, error) {
	return "", nil, nil
}
func (fakeOperations) DatetimeCastDateSQL(string, []any, string) (string, []any, error) {
	return "", nil, nil
}
func (fakeOperations) DatetimeCastTimeSQL(string, []any, string) (string, []any, error) {
	return "", nil, nil
}
func (fakeOperations) RegexLookupSQL(string, string, string) (string, error) { return "", nil }

func newFakeBackend(releaseSavepoints, usesSavepoints, supportsTx bool) *fakeBackend {
	f := backend.DefaultBaseFeatures()
	f.HasCanReleaseSavepoints = releaseSavepoints
	f.HasUsesSavepoints = usesSavepoints
	f.HasSupportsTransactions = supportsTx
	return &fakeBackend{
		ops:      fakeOperations{},
		features: f,
	}
}

func (b *fakeBackend) Vendor() string                      { return "fakesql" }
func (b *fakeBackend) DisplayName() string                 { return "FakeSQL" }
func (b *fakeBackend) Open(dsn string) (*sql.DB, error) {
	if b.openFn != nil {
		return b.openFn(dsn)
	}
	return nil, b.openErr
}
func (b *fakeBackend) Operations() backend.Operations      { return b.ops }
func (b *fakeBackend) Features() backend.Features          { return b.features }
func (b *fakeBackend) SchemaEditor(backend.Executor) backend.SchemaEditor {
	return nil
}
func (b *fakeBackend) Introspection(backend.Executor) backend.Introspection {
	return nil
}
func (b *fakeBackend) TranslateError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, errDriverIntegrity) {
		return dberr.NewIntegrityError("unique constraint failed", err)
	}
	if errors.Is(err, errDriverGeneric) {
		return dberr.NewDatabaseError("database error", err)
	}
	return err
}

func newTestDB(t *testing.T, alias string, releaseSavepoints bool) (*conn.DB, *fakeDBStore) {
	t.Helper()
	store := newFakeDBStore()
	sqlDB := sql.OpenDB(&fakeConnector{store: store})
	b := newFakeBackend(releaseSavepoints, true, true)
	db := conn.New(alias, b, sqlDB)
	t.Cleanup(func() { _ = db.Close() })
	return db, store
}

func getVal(t *testing.T, ctx context.Context, db *conn.DB, key string) (string, bool) {
	t.Helper()
	rows, err := db.QueryContext(ctx, "GET ?", key)
	if err != nil {
		t.Fatalf("GET %q failed: %v", key, err)
	}
	defer rows.Close()
	if !rows.Next() {
		return "", false
	}
	var val string
	if err := rows.Scan(&val); err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	return val, true
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestConnectionsRegistry(t *testing.T) {
	reg := conn.NewConnections()

	if _, err := reg.Default(); !errors.Is(err, dberr.ErrInterface) {
		t.Fatalf("expected InterfaceError from Default() when empty, got %v", err)
	}
	if _, err := reg.Get("missing"); !errors.Is(err, dberr.ErrInterface) {
		t.Fatalf("expected InterfaceError from Get(missing), got %v", err)
	}

	db1, _ := newTestDB(t, "", true)
	db2, _ := newTestDB(t, "replica", true)

	reg.Add("", db1)
	reg.Add("replica", db2)

	gotDefault, err := reg.Default()
	if err != nil || gotDefault != db1 {
		t.Fatalf("Default() = (%v, %v), want %v", gotDefault, err, db1)
	}
	if gotDefault.Alias() != conn.DefaultAlias {
		t.Fatalf("Alias() = %q, want %q", gotDefault.Alias(), conn.DefaultAlias)
	}

	gotReplica, err := reg.Get("replica")
	if err != nil || gotReplica != db2 {
		t.Fatalf("Get(replica) = (%v, %v), want %v", gotReplica, err, db2)
	}

	if err := reg.CloseAll(); err != nil {
		t.Fatalf("CloseAll() returned error: %v", err)
	}
}

func TestDBAccessorsAndOpenError(t *testing.T) {
	b := newFakeBackend(true, true, true)
	b.openErr = errDriverGeneric

	if _, err := conn.Open("default", nil, ""); !errors.Is(err, dberr.ErrInterface) {
		t.Fatalf("Open(nil backend) = %v, want InterfaceError", err)
	}
	if _, err := conn.Open("default", b, "dsn"); !errors.Is(err, dberr.ErrDatabase) {
		t.Fatalf("Open error should be translated to DatabaseError, got %v", err)
	}

	db, _ := newTestDB(t, "primary", true)
	if db.Alias() != "primary" {
		t.Fatalf("Alias() = %q, want primary", db.Alias())
	}
	if db.Backend() == nil || db.SQLDB() == nil || db.Operations() == nil || db.Features() == nil {
		t.Fatalf("expected non-nil Backend, SQLDB, Operations, Features")
	}
	if db.SchemaEditor() != nil || db.Introspection() != nil {
		t.Fatalf("expected nil SchemaEditor and Introspection for fakeBackend")
	}
	if db.TranslateError(nil) != nil {
		t.Fatalf("TranslateError(nil) should return nil")
	}
	if !errors.Is(db.TranslateError(errDriverIntegrity), dberr.ErrIntegrity) {
		t.Fatalf("expected IntegrityError translation")
	}
}

func TestAtomicOutermostCommitAndRollback(t *testing.T) {
	ctx := context.Background()
	db, store := newTestDB(t, "default", true)

	// 1. Outermost commit: pins a single connection, issues BEGIN/COMMIT, persists data.
	err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		if !conn.InAtomicBlock(txCtx, db) {
			t.Fatal("expected InAtomicBlock == true inside Atomic")
		}
		if _, err := db.ExecContext(txCtx, "PUT ?", "k1", "v1"); err != nil {
			return err
		}
		if v, ok := getVal(t, txCtx, db, "k1"); !ok || v != "v1" {
			t.Fatalf("expected k1=v1 inside tx, got (%q, %v)", v, ok)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Atomic commit failed: %v", err)
	}
	if conn.InAtomicBlock(ctx, db) {
		t.Fatal("expected InAtomicBlock == false outside Atomic")
	}
	if got := store.snapshot()["k1"]; got != "v1" {
		t.Fatalf("expected k1=v1 persisted, got %q", got)
	}

	// All statements in the atomic block must have run on the exact same driver.Conn.
	execs := store.execHistory()
	if len(execs) < 4 {
		t.Fatalf("expected at least 4 execs, got %d: %v", len(execs), execs)
	}
	pinnedID := execs[0].ConnID
	for _, ex := range execs {
		if ex.ConnID != pinnedID {
			t.Fatalf("expected all queries in Atomic to use pinned conn %d, saw %d (%s)", pinnedID, ex.ConnID, ex.SQL)
		}
	}
	wantSQL := []string{"BEGIN", "PUT ?", "GET ?", "COMMIT"}
	if gotSQL := store.sqlHistory(); !slices.Equal(gotSQL, wantSQL) {
		t.Fatalf("SQL history = %v, want %v", gotSQL, wantSQL)
	}

	// 2. Outermost rollback on returned error.
	store.resetHistory()
	sentinel := errors.New("boom")
	err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		if _, err := db.ExecContext(txCtx, "PUT ?", "k2", "v2"); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
	if _, exists := store.snapshot()["k2"]; exists {
		t.Fatal("k2 should have been rolled back")
	}
	if gotSQL := store.sqlHistory(); !slices.Equal(gotSQL, []string{"BEGIN", "PUT ?", "ROLLBACK"}) {
		t.Fatalf("SQL history on error = %v", gotSQL)
	}

	// 3. Outermost rollback via SetRollback(txCtx, db, true).
	store.resetHistory()
	err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		if _, err := db.ExecContext(txCtx, "PUT ?", "k3", "v3"); err != nil {
			return err
		}
		if conn.GetRollback(txCtx, db) {
			t.Fatal("expected GetRollback == false initially")
		}
		if err := conn.SetRollback(txCtx, db, true); err != nil {
			t.Fatalf("SetRollback failed: %v", err)
		}
		if !conn.GetRollback(txCtx, db) {
			t.Fatal("expected GetRollback == true after SetRollback(true)")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Atomic with SetRollback(true) should return nil, got %v", err)
	}
	if _, exists := store.snapshot()["k3"]; exists {
		t.Fatal("k3 should have been rolled back via SetRollback")
	}
	if gotSQL := store.sqlHistory(); !slices.Equal(gotSQL, []string{"BEGIN", "PUT ?", "ROLLBACK"}) {
		t.Fatalf("SQL history on SetRollback = %v", gotSQL)
	}

	// 4. SetRollback / GetRollback outside Atomic.
	if err := conn.SetRollback(ctx, db, true); !errors.Is(err, dberr.ErrTransactionManagement) {
		t.Fatalf("SetRollback outside atomic = %v, want TransactionManagementError", err)
	}
	if conn.GetRollback(ctx, db) {
		t.Fatal("GetRollback outside atomic should be false")
	}

	// 5. Panic inside Atomic triggers ROLLBACK and re-panics.
	store.resetHistory()
	func() {
		defer func() {
			r := recover()
			if r != "unexpected panic" {
				t.Fatalf("expected panic to propagate, got %v", r)
			}
		}()
		_ = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			_, _ = db.ExecContext(txCtx, "PUT ?", "k4", "v4")
			panic("unexpected panic")
		})
	}()
	if _, exists := store.snapshot()["k4"]; exists {
		t.Fatal("k4 should have been rolled back on panic")
	}
	if gotSQL := store.sqlHistory(); !slices.Equal(gotSQL, []string{"BEGIN", "PUT ?", "ROLLBACK"}) {
		t.Fatalf("SQL history on panic = %v", gotSQL)
	}
}

func TestAtomicNestedSavepoints(t *testing.T) {
	ctx := context.Background()
	db, store := newTestDB(t, "default", true)

	// Inner error rolled back to savepoint; outer continues and commits!
	err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
		if _, err := db.ExecContext(outerCtx, "PUT ?", "outer1", "yes"); err != nil {
			return err
		}

		innerErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
			if _, err := db.ExecContext(innerCtx, "PUT ?", "inner_fail", "no"); err != nil {
				return err
			}
			return errors.New("inner failed")
		})
		if innerErr == nil {
			t.Fatal("expected inner error")
		}
		if conn.GetRollback(outerCtx, db) {
			t.Fatal("NeedsRollback should be cleared after savepoint rollback")
		}

		// Subsequent queries in outer block MUST work and commit!
		if _, err := db.ExecContext(outerCtx, "PUT ?", "outer2", "yes"); err != nil {
			return err
		}
		// Nested successful savepoint.
		return conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
			_, err := db.ExecContext(innerCtx, "PUT ?", "inner_ok", "yes")
			return err
		})
	})
	if err != nil {
		t.Fatalf("outer Atomic failed: %v", err)
	}

	snap := store.snapshot()
	if snap["outer1"] != "yes" || snap["outer2"] != "yes" || snap["inner_ok"] != "yes" {
		t.Fatalf("expected outer1, outer2, inner_ok committed, got %v", snap)
	}
	if _, exists := snap["inner_fail"]; exists {
		t.Fatalf("inner_fail should have been rolled back to savepoint, got %v", snap)
	}

	hist := store.sqlHistory()
	if len(hist) != 11 {
		t.Fatalf("unexpected SQL count %d: %v", len(hist), hist)
	}
	if hist[0] != "BEGIN" ||
		!strings.HasPrefix(hist[2], "SAVEPOINT s_") ||
		!strings.HasPrefix(hist[4], "ROLLBACK TO SAVEPOINT s_") ||
		!strings.HasPrefix(hist[5], "RELEASE SAVEPOINT s_") ||
		!strings.HasPrefix(hist[7], "SAVEPOINT s_") ||
		!strings.HasPrefix(hist[9], "RELEASE SAVEPOINT s_") ||
		hist[10] != "COMMIT" {
		t.Fatalf("unexpected savepoint SQL sequence: %v", hist)
	}
}

func TestAtomicSavepointsWithoutRelease(t *testing.T) {
	ctx := context.Background()
	db, store := newTestDB(t, "oracle_like", false) // CanReleaseSavepoints() == false

	err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
		_ = conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
			_, _ = db.ExecContext(innerCtx, "PUT ?", "a", "1")
			return errors.New("fail")
		})
		return conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
			_, err := db.ExecContext(innerCtx, "PUT ?", "b", "2")
			return err
		})
	})
	if err != nil {
		t.Fatalf("Atomic failed: %v", err)
	}
	for _, s := range store.sqlHistory() {
		if strings.HasPrefix(s, "RELEASE SAVEPOINT") {
			t.Fatalf("did not expect RELEASE SAVEPOINT when CanReleaseSavepoints() == false; history=%v", store.sqlHistory())
		}
	}
	snap := store.snapshot()
	if snap["b"] != "2" || snap["a"] != "" {
		t.Fatalf("unexpected snapshot: %v", snap)
	}
}

func TestAtomicSavepointFalseAndNeedsRollback(t *testing.T) {
	ctx := context.Background()
	db, store := newTestDB(t, "default", true)

	err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
		_, _ = db.ExecContext(outerCtx, "PUT ?", "k1", "v1")

		// Nested block with Savepoint: false fails -> marks NeedsRollback = true!
		innerErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(innerCtx context.Context) error {
			_, _ = db.ExecContext(innerCtx, "PUT ?", "k2", "v2")
			_, execErr := db.ExecContext(innerCtx, "FAIL_INTEGRITY")
			return execErr
		})
		if !errors.Is(innerErr, dberr.ErrIntegrity) {
			t.Fatalf("expected IntegrityError, got %v", innerErr)
		}
		if !conn.GetRollback(outerCtx, db) {
			t.Fatal("expected GetRollback == true after Savepoint:false error")
		}

		// Subsequent queries must return TransactionManagementError and NOT touch driver!
		histBefore := len(store.sqlHistory())
		_, qErr := db.ExecContext(outerCtx, "PUT ?", "k3", "v3")
		if !errors.Is(qErr, dberr.ErrTransactionManagement) || !errors.Is(qErr, dberr.ErrProgramming) {
			t.Fatalf("expected TransactionManagementError (ProgrammingError), got %v", qErr)
		}
		if !strings.Contains(qErr.Error(), "An error occurred in the current transaction. You can't execute queries until the end of the 'atomic' block.") {
			t.Fatalf("unexpected error message: %q", qErr.Error())
		}
		if !errors.Is(qErr, dberr.ErrIntegrity) {
			t.Fatalf("expected broken transaction error to wrap original IntegrityError cause, got %v", qErr)
		}

		_, rowsErr := db.QueryContext(outerCtx, "GET ?", "k1")
		if !errors.Is(rowsErr, dberr.ErrTransactionManagement) {
			t.Fatalf("QueryContext expected TransactionManagementError, got %v", rowsErr)
		}

		row := db.QueryRowContext(outerCtx, "GET ?", "k1")
		if !errors.Is(row.Err(), dberr.ErrTransactionManagement) {
			t.Fatalf("QueryRowContext Err() expected TransactionManagementError, got %v", row.Err())
		}
		var dummy string
		if scanErr := row.Scan(&dummy); !errors.Is(scanErr, dberr.ErrTransactionManagement) {
			t.Fatalf("QueryRowContext Scan expected TransactionManagementError, got %v", scanErr)
		}

		if len(store.sqlHistory()) != histBefore {
			t.Fatalf("broken-transaction queries should not hit driver: before=%d after=%d", histBefore, len(store.sqlHistory()))
		}
		return nil // Even though outer returns nil, NeedsRollback forces ROLLBACK!
	})
	if err != nil {
		t.Fatalf("outer Atomic should return nil after rolling back: %v", err)
	}
	if len(store.snapshot()) != 0 {
		t.Fatalf("all writes should have been rolled back, got %v", store.snapshot())
	}
	hist := store.sqlHistory()
	if hist[len(hist)-1] != "ROLLBACK" {
		t.Fatalf("expected outer ROLLBACK, got %v", hist)
	}
}

func TestMarkForRollbackOnError(t *testing.T) {
	ctx := context.Background()
	db, _ := newTestDB(t, "default", true)

	// Outside Atomic: does not break anything.
	err := conn.MarkForRollbackOnError(ctx, db, func() error {
		return errors.New("oops")
	})
	if err == nil || err.Error() != "oops" {
		t.Fatalf("unexpected error: %v", err)
	}

	// Inside Atomic: marks needsRollback.
	_ = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		_ = conn.MarkForRollbackOnError(txCtx, db, func() error {
			_, err := db.ExecContext(txCtx, "FAIL_INTEGRITY")
			return err
		})
		if !conn.GetRollback(txCtx, db) {
			t.Fatal("expected GetRollback == true after MarkForRollbackOnError")
		}
		_, err := db.ExecContext(txCtx, "PUT ?", "k", "v")
		if !errors.Is(err, dberr.ErrTransactionManagement) {
			t.Fatalf("expected TransactionManagementError, got %v", err)
		}
		return nil
	})
}

func TestAtomicDurable(t *testing.T) {
	ctx := context.Background()
	db, store := newTestDB(t, "default", true)

	// Outermost Durable: true succeeds.
	err := conn.Atomic(ctx, db, conn.AtomicOptions{Durable: true}, func(txCtx context.Context) error {
		_, err := db.ExecContext(txCtx, "PUT ?", "durable", "1")
		return err
	})
	if err != nil {
		t.Fatalf("outermost Durable Atomic failed: %v", err)
	}
	if store.snapshot()["durable"] != "1" {
		t.Fatal("expected durable=1 committed")
	}

	// Nested Durable: true fails before executing fn.
	called := false
	err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
		return conn.Atomic(outerCtx, db, conn.AtomicOptions{Durable: true}, func(innerCtx context.Context) error {
			called = true
			return nil
		})
	})
	if !errors.Is(err, dberr.ErrTransactionManagement) {
		t.Fatalf("expected TransactionManagementError on nested durable, got %v", err)
	}
	if !strings.Contains(err.Error(), "A durable atomic block cannot be nested within another atomic block.") {
		t.Fatalf("unexpected error message: %q", err.Error())
	}
	if called {
		t.Fatal("nested durable fn should not have been called")
	}

	// Durable: true directly inside BeginTestTransaction is allowed, but nesting inside that is rejected.
	testCtx, cleanup, err := db.BeginTestTransaction(ctx)
	if err != nil {
		t.Fatalf("BeginTestTransaction failed: %v", err)
	}
	defer func() { _ = cleanup() }()

	err = conn.Atomic(testCtx, db, conn.AtomicOptions{Durable: true}, func(dCtx context.Context) error {
		if _, err := db.ExecContext(dCtx, "PUT ?", "in_test_durable", "1"); err != nil {
			return err
		}
		nestedErr := conn.Atomic(dCtx, db, conn.AtomicOptions{Durable: true}, func(context.Context) error {
			return nil
		})
		if !errors.Is(nestedErr, dberr.ErrTransactionManagement) {
			t.Fatalf("expected nested durable inside durable inside TestCase to fail, got %v", nestedErr)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Durable directly inside TestCase should succeed, got %v", err)
	}
}

func TestOnCommit(t *testing.T) {
	ctx := context.Background()
	db, store := newTestDB(t, "default", true)

	// 1. Outside Atomic: executes immediately.
	var log []string
	conn.OnCommit(ctx, db, func() { log = append(log, "immediate") })
	if !slices.Equal(log, []string{"immediate"}) {
		t.Fatalf("expected immediate execution outside atomic, got %v", log)
	}

	// 2. Inside Atomic commit: executes in FIFO order strictly AFTER COMMIT,
	// and discards hooks registered inside a rolled-back savepoint.
	log = nil
	err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
		_, _ = db.ExecContext(outerCtx, "PUT ?", "committed_key", "yes")
		conn.OnCommit(outerCtx, db, func() {
			if conn.InAtomicBlock(outerCtx, db) {
				t.Error("InAtomicBlock should be false inside OnCommit callback")
			}
			// Reusing outerCtx inside OnCommit must safely see committed data in autocommit mode.
			if v, ok := getVal(t, outerCtx, db, "committed_key"); !ok || v != "yes" {
				t.Errorf("expected committed_key visible in OnCommit, got (%q, %v)", v, ok)
			}
			log = append(log, "outer-1")
		})

		// Rolled-back savepoint: hook must be discarded.
		_ = conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(sp1Ctx context.Context) error {
			conn.OnCommit(sp1Ctx, db, func() { log = append(log, "discarded-sp1") })
			return errors.New("sp1 failed")
		})

		// Committed savepoint: hook must be retained and run on outermost commit.
		_ = conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(sp2Ctx context.Context) error {
			conn.OnCommit(sp2Ctx, db, func() { log = append(log, "kept-sp2") })
			return nil
		})

		conn.OnCommit(outerCtx, db, func() { log = append(log, "outer-2") })

		if len(log) != 0 {
			t.Fatalf("OnCommit callbacks must not run before outermost commit, got %v", log)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Atomic failed: %v", err)
	}
	if !slices.Equal(log, []string{"outer-1", "kept-sp2", "outer-2"}) {
		t.Fatalf("OnCommit order = %v, want [outer-1 kept-sp2 outer-2]", log)
	}

	// Verify COMMIT appeared before the GET from the OnCommit callback.
	hist := store.sqlHistory()
	commitIdx := slices.Index(hist, "COMMIT")
	if commitIdx < 0 {
		t.Fatalf("COMMIT missing from history: %v", hist)
	}
	if hist[len(hist)-1] != "GET ?" || len(hist)-1 <= commitIdx {
		t.Fatalf("expected OnCommit GET after COMMIT, history=%v", hist)
	}

	// 3. Outermost rollback discards all OnCommit hooks.
	log = nil
	_ = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		conn.OnCommit(txCtx, db, func() { log = append(log, "never") })
		return errors.New("rollback")
	})
	if len(log) != 0 {
		t.Fatalf("expected OnCommit hooks discarded on rollback, got %v", log)
	}
}

func TestCaptureQueries(t *testing.T) {
	ctx := context.Background()
	db, _ := newTestDB(t, "default", true)

	// DB-level StartCapture / StopCapture.
	cap1 := db.StartCapture()
	_, _ = db.ExecContext(ctx, "PUT ?", "c1", "1")
	_ = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		_, _ = db.ExecContext(txCtx, "PUT ?", "c2", "2")
		_, _ = getVal(t, txCtx, db, "c2")
		return nil
	})
	db.StopCapture(cap1)
	// Query after Stop should NOT be captured.
	_, _ = db.ExecContext(ctx, "PUT ?", "c3", "3")

	queries := cap1.Queries()
	// Expected: PUT ?, BEGIN, PUT ?, GET ?, COMMIT -> 5 queries.
	if cap1.Len() != 5 || len(queries) != 5 {
		t.Fatalf("captured %d queries, want 5: %+v", len(queries), queries)
	}
	if queries[0].SQL != "PUT ?" || !slices.Equal(queries[0].Args, []any{"c1", "1"}) {
		t.Fatalf("unexpected first captured query: %+v", queries[0])
	}
	if queries[1].SQL != "BEGIN" || queries[4].SQL != "COMMIT" {
		t.Fatalf("expected BEGIN and COMMIT in capture: %+v", queries)
	}

	// CaptureQueries helper & error recording.
	queries2, err := conn.CaptureQueries(ctx, db, func(cCtx context.Context) error {
		_, err := db.ExecContext(cCtx, "FAIL_INTEGRITY")
		return err
	})
	if !errors.Is(err, dberr.ErrIntegrity) {
		t.Fatalf("expected IntegrityError, got %v", err)
	}
	if len(queries2) != 1 || !errors.Is(queries2[0].Err, dberr.ErrIntegrity) {
		t.Fatalf("expected failed query recorded with IntegrityError, got %+v", queries2)
	}

	// Context-level WithQueryCapture without DB-level capture.
	capCtx, ctxCap := conn.WithQueryCapture(ctx)
	_, _ = db.ExecContext(capCtx, "PUT ?", "ctx_only", "1")
	_, _ = db.ExecContext(ctx, "PUT ?", "outside_ctx", "2")
	ctxCap.Stop()
	if ctxCap.Len() != 1 || ctxCap.Queries()[0].SQL != "PUT ?" {
		t.Fatalf("context capture unexpected: %+v", ctxCap.Queries())
	}
}

func TestBeginTestTransactionAndPinnedConn(t *testing.T) {
	ctx := context.Background()
	db, store := newTestDB(t, "default", true)

	testCtx, cleanup, err := db.BeginTestTransaction(ctx)
	if err != nil {
		t.Fatalf("BeginTestTransaction failed: %v", err)
	}

	var hookRan bool
	// Nested Atomic + Context without testCtx should both route through the test transaction!
	err = conn.Atomic(testCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
		conn.OnCommit(innerCtx, db, func() { hookRan = true })
		_, err := db.ExecContext(context.Background(), "PUT ?", "test_key", "test_val")
		return err
	})
	if err != nil {
		t.Fatalf("nested Atomic inside test transaction failed: %v", err)
	}
	if hookRan {
		t.Fatal("OnCommit hook should not fire until outer test transaction commits (which never happens)")
	}
	if v, ok := getVal(t, context.Background(), db, "test_key"); !ok || v != "test_val" {
		t.Fatalf("expected test_key visible inside test transaction, got (%q, %v)", v, ok)
	}

	if err := cleanup(); err != nil {
		t.Fatalf("cleanup failed: %v", err)
	}
	if hookRan {
		t.Fatal("OnCommit hook should be discarded on test transaction rollback")
	}
	if len(store.snapshot()) != 0 {
		t.Fatalf("expected store empty after test transaction rollback, got %v", store.snapshot())
	}

	// WithPinnedConn: caller owns connection lifecycle.
	rawConn, err := db.SQLDB().Conn(ctx)
	if err != nil {
		t.Fatalf("SQLDB.Conn failed: %v", err)
	}
	defer rawConn.Close()
	pinnedCtx := conn.WithPinnedConn(ctx, db, rawConn)
	if err := conn.Atomic(pinnedCtx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		_, err := db.ExecContext(txCtx, "PUT ?", "pinned", "ok")
		return err
	}); err != nil {
		t.Fatalf("Atomic with WithPinnedConn failed: %v", err)
	}
	// Caller's rawConn must still be usable after Atomic exits!
	if _, err := rawConn.ExecContext(ctx, "PUT ?", "after_atomic", "still_open"); err != nil {
		t.Fatalf("caller-owned pinned conn should remain open after Atomic exit: %v", err)
	}
	if store.snapshot()["pinned"] != "ok" || store.snapshot()["after_atomic"] != "still_open" {
		t.Fatalf("unexpected snapshot: %v", store.snapshot())
	}
}

func TestManualTransactionMode(t *testing.T) {
	ctx := context.Background()
	db, store := newTestDB(t, "default", true)

	if !conn.GetAutocommit(ctx, db) {
		t.Fatal("expected autocommit == true initially")
	}
	if err := conn.SetAutocommit(ctx, db, false); err != nil {
		t.Fatalf("SetAutocommit(false) failed: %v", err)
	}
	if conn.GetAutocommit(ctx, db) {
		t.Fatal("expected autocommit == false")
	}
	if conn.InAtomicBlock(ctx, db) {
		t.Fatal("manual transaction mode should not report InAtomicBlock == true")
	}

	_, _ = db.ExecContext(ctx, "PUT ?", "m1", "1")
	if len(store.snapshot()) != 0 {
		t.Fatal("m1 should not be committed yet in manual mode")
	}

	// Atomic inside manual transaction mode uses savepoints and does NOT commit outer tx.
	err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		// SetAutocommit / Commit / Rollback are forbidden inside Atomic.
		if err := conn.SetAutocommit(txCtx, db, true); !errors.Is(err, dberr.ErrTransactionManagement) {
			t.Fatalf("SetAutocommit inside Atomic = %v, want TransactionManagementError", err)
		}
		if err := conn.Commit(txCtx, db); !errors.Is(err, dberr.ErrTransactionManagement) {
			t.Fatalf("Commit inside Atomic = %v, want TransactionManagementError", err)
		}
		if err := conn.Rollback(txCtx, db); !errors.Is(err, dberr.ErrTransactionManagement) {
			t.Fatalf("Rollback inside Atomic = %v, want TransactionManagementError", err)
		}
		_, err := db.ExecContext(txCtx, "PUT ?", "m2", "2")
		return err
	})
	if err != nil {
		t.Fatalf("Atomic inside manual mode failed: %v", err)
	}
	if len(store.snapshot()) != 0 {
		t.Fatal("Atomic exit in manual mode must NOT commit outer manual transaction")
	}

	if err := conn.Commit(ctx, db); err != nil {
		t.Fatalf("Commit failed: %v", err)
	}
	if store.snapshot()["m1"] != "1" || store.snapshot()["m2"] != "2" {
		t.Fatalf("expected m1 and m2 committed after manual Commit, got %v", store.snapshot())
	}

	_, _ = db.ExecContext(ctx, "PUT ?", "m3", "3")
	if err := conn.Rollback(ctx, db); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if _, exists := store.snapshot()["m3"]; exists {
		t.Fatal("m3 should be rolled back")
	}

	if err := conn.SetAutocommit(ctx, db, true); err != nil {
		t.Fatalf("SetAutocommit(true) failed: %v", err)
	}
	if !conn.GetAutocommit(ctx, db) {
		t.Fatal("expected autocommit == true after restoring")
	}
}

func TestMultiDBIsolationInContext(t *testing.T) {
	ctx := context.Background()
	db1, store1 := newTestDB(t, "default", true)
	db2, store2 := newTestDB(t, "other", true)

	err := conn.Atomic(ctx, db1, conn.AtomicOptions{}, func(ctx1 context.Context) error {
		if !conn.InAtomicBlock(ctx1, db1) || conn.InAtomicBlock(ctx1, db2) {
			t.Fatal("db1 should be in atomic block and db2 should not")
		}
		_, _ = db1.ExecContext(ctx1, "PUT ?", "k1", "v1")

		// Separate atomic block on db2 rolls back independently without breaking db1.
		_ = conn.Atomic(ctx1, db2, conn.AtomicOptions{}, func(ctx2 context.Context) error {
			if !conn.InAtomicBlock(ctx2, db1) || !conn.InAtomicBlock(ctx2, db2) {
				t.Fatal("both db1 and db2 should be in atomic block")
			}
			_, _ = db2.ExecContext(ctx2, "PUT ?", "k2", "v2")
			return errors.New("db2 fail")
		})
		return nil
	})
	if err != nil {
		t.Fatalf("db1 Atomic failed: %v", err)
	}

	if store1.snapshot()["k1"] != "v1" {
		t.Fatalf("db1 should have committed k1=v1, got %v", store1.snapshot())
	}
	if len(store2.snapshot()) != 0 {
		t.Fatalf("db2 should have rolled back k2, got %v", store2.snapshot())
	}
}

func TestAtomicCommitErrorPropagates(t *testing.T) {
	ctx := context.Background()
	db, store := newTestDB(t, "default", true)

	err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		_, e := db.ExecContext(txCtx, "PUT ?", "__fail_commit__", "1")
		return e
	})
	if !errors.Is(err, dberr.ErrIntegrity) {
		t.Fatalf("expected IntegrityError from COMMIT failure, got %v", err)
	}
	if len(store.snapshot()) != 0 {
		t.Fatalf("expected rollback after COMMIT failure, got %v", store.snapshot())
	}
}

func TestOnCommitErrAndRobust(t *testing.T) {
	ctx := context.Background()
	db, _ := newTestDB(t, "default", true)

	if err := conn.OnCommitErr(ctx, db, nil); err == nil {
		t.Fatal("expected error for nil callback")
	}

	hookErr := errors.New("hook failed")
	// Robust outside atomic suppresses error.
	if err := conn.OnCommitErr(ctx, db, func() error { return hookErr }, conn.WithRobust(true)); err != nil {
		t.Fatalf("expected robust OnCommitErr outside atomic to suppress error, got %v", err)
	}
	// Non-robust outside atomic returns error.
	if err := conn.OnCommitErr(ctx, db, func() error { return hookErr }); !errors.Is(err, hookErr) {
		t.Fatalf("expected hookErr outside atomic, got %v", err)
	}

	// Robust inside atomic suppresses error and runs subsequent hooks.
	var secondRan bool
	err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		if err := conn.OnCommitErr(txCtx, db, func() error { return hookErr }, conn.WithRobust(true)); err != nil {
			return err
		}
		return conn.OnCommitErr(txCtx, db, func() error {
			secondRan = true
			return nil
		})
	})
	if err != nil {
		t.Fatalf("expected robust Atomic to succeed, got %v", err)
	}
	if !secondRan {
		t.Fatal("expected second hook to run after robust hook failed")
	}

	// Non-robust inside atomic returns error and clears hooks.
	secondRan = false
	err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		if err := conn.OnCommitErr(txCtx, db, func() error { return hookErr }); err != nil {
			return err
		}
		return conn.OnCommitErr(txCtx, db, func() error {
			secondRan = true
			return nil
		})
	})
	if !errors.Is(err, hookErr) {
		t.Fatalf("expected hookErr from Atomic, got %v", err)
	}
	if secondRan {
		t.Fatal("second hook should not run after non-robust hook error")
	}
	// Subsequent Atomic has no leftover hooks.
	if err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(context.Context) error { return nil }); err != nil {
		t.Fatalf("subsequent Atomic failed: %v", err)
	}
}

func TestCloseInsideAtomicAndReconnect(t *testing.T) {
	ctx := context.Background()
	store := newFakeDBStore()
	b := newFakeBackend(true, true, true)
	b.openFn = func(string) (*sql.DB, error) {
		return sql.OpenDB(&fakeConnector{store: store}), nil
	}
	db, err := conn.Open("default", b, "mem://test")
	if err != nil {
		t.Fatalf("conn.Open failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	var hookRan bool
	err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		if _, err := db.ExecContext(txCtx, "PUT ?", "k1", "v1"); err != nil {
			return err
		}
		conn.OnCommit(txCtx, db, func() {
			hookRan = true
		})
		if err := db.Close(); err != nil {
			return err
		}
		_, qErr := db.ExecContext(txCtx, "PUT ?", "k2", "v2")
		if !errors.Is(qErr, dberr.ErrError) {
			t.Fatalf("expected dberr.ErrError after db.Close(), got %v", qErr)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Atomic returned unexpected error: %v", err)
	}
	if hookRan {
		t.Fatal("OnCommit hook must be cleared when db.Close() is called in transaction")
	}
	if len(store.snapshot()) != 0 {
		t.Fatalf("expected uncommitted writes rolled back on close, got %v", store.snapshot())
	}

	if err := db.Reconnect(); err != nil {
		t.Fatalf("db.Reconnect() failed: %v", err)
	}
	err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		_, err := db.ExecContext(txCtx, "PUT ?", "k3", "v3")
		return err
	})
	if err != nil {
		t.Fatalf("Atomic after Reconnect failed: %v", err)
	}
	if store.snapshot()["k3"] != "v3" {
		t.Fatalf("expected k3=v3 after Reconnect, got %v", store.snapshot())
	}
}
