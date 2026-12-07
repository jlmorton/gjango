package conn

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jlmorton/gjango/db/dberr"
)

// AtomicOptions configures the behavior of Atomic.
type AtomicOptions struct {
	// Durable rejects nesting inside another non-TestCase Atomic block when true.
	Durable bool
	// Savepoint controls whether nested Atomic blocks create a SQL savepoint.
	// When nil, it defaults to true (matching Django 5.2's savepoint=True).
	Savepoint *bool
}

func (o AtomicOptions) useSavepoint() bool {
	if o.Savepoint == nil {
		return true
	}
	return *o.Savepoint
}

// Atomic guarantees atomic execution of fn against db, matching Django 5.2's
// transaction.atomic() semantics:
//   - Outermost block pins a *sql.Conn and issues explicit BEGIN / COMMIT / ROLLBACK.
//   - Nested block with Savepoint=true (default) creates a savepoint s_<id>_x<n>,
//     releasing it on success (if CanReleaseSavepoints()) and rolling back to it
//     on error (clearing NeedsRollback and discarding inner OnCommit hooks).
//   - Nested block with Savepoint=false sets NeedsRollback=true on error so the
//     enclosing savepoint/transaction rolls back.
//   - Durable=true rejects nesting inside another non-TestCase Atomic block.
//   - OnCommit hooks queued inside the transaction execute strictly after the
//     outermost COMMIT succeeds.
func Atomic(ctx context.Context, db *DB, opts AtomicOptions, fn func(txCtx context.Context) error) error {
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if fn == nil {
		return nil
	}

	if state := db.activeTxState(ctx); state != nil {
		return runNestedAtomic(ctx, db, state, opts, fn)
	}
	return runOutermostAtomic(ctx, db, opts, fn)
}

func runOutermostAtomic(ctx context.Context, db *DB, opts AtomicOptions, fn func(txCtx context.Context) error) (retErr error) {
	var sqlConn *sql.Conn
	var ownsConn bool
	var err error

	if db.supportsTransactions() {
		if pinned := db.pinnedConnFromContext(ctx); pinned != nil {
			sqlConn = pinned
		} else {
			db.mu.Lock()
			dbPinned := db.pinnedConn
			db.mu.Unlock()
			if dbPinned != nil {
				sqlConn = dbPinned
			}
		}
		if sqlConn == nil {
			if db.sqlDB == nil {
				return dberr.NewInterfaceError("database connection is not initialized", nil)
			}
			sqlConn, err = db.sqlDB.Conn(ctx)
			if err != nil {
				return db.TranslateError(err)
			}
			ownsConn = true
		}

		if _, err = db.execInternal(ctx, sqlConn, db.beginSQL()); err != nil {
			if ownsConn {
				_ = sqlConn.Close()
			}
			return err
		}
	}

	state := &txState{
		id:           globalTxID.Add(1),
		db:           db,
		conn:         sqlConn,
		ownsConn:     ownsConn,
		autocommit:   false,
		commitOnExit: true,
		blocks:       []atomicBlock{{savepointID: ""}},
	}
	db.registerActiveTx(state)
	txCtx := contextWithTxState(ctx, db, state)

	panicked := true
	var fnErr error

	defer func() {
		db.unregisterActiveTx(state)
		if panicked {
			state.mu.Lock()
			state.blocks = nil
			state.onCommit = nil
			state.needsRollback = false
			state.rollbackErr = nil
			state.finished = true
			c := state.conn
			state.conn = nil
			closedByDB := state.closedByDB
			state.mu.Unlock()

			if !closedByDB && db.supportsTransactions() && c != nil {
				_, _ = db.execInternal(context.WithoutCancel(ctx), c, "ROLLBACK")
			}
			if !closedByDB && ownsConn && c != nil {
				_ = c.Close()
			}
			return
		}

		state.mu.Lock()
		state.blocks = nil
		needsRB := state.needsRollback
		c := state.conn
		hooks := state.onCommit
		closedByDB := state.closedByDB
		state.onCommit = nil
		state.needsRollback = false
		state.rollbackErr = nil
		state.finished = true
		state.conn = nil
		state.mu.Unlock()

		if closedByDB {
			return
		}

		if fnErr == nil && !needsRB {
			if db.supportsTransactions() && c != nil {
				if _, commitErr := db.execInternal(ctx, c, "COMMIT"); commitErr != nil {
					_, _ = db.execInternal(context.WithoutCancel(ctx), c, "ROLLBACK")
					if ownsConn {
						_ = c.Close()
					}
					retErr = commitErr
					return
				}
			}
			if ownsConn && c != nil {
				_ = c.Close()
			}
			for _, h := range hooks {
				if err := h.fn(); err != nil {
					if h.robust {
						slog.Default().Error("Error calling on_commit() during transaction.", "error", err)
						continue
					}
					if retErr == nil {
						retErr = err
					}
					break
				}
			}
			return
		}

		if db.supportsTransactions() && c != nil {
			if _, rbErr := db.execInternal(context.WithoutCancel(ctx), c, "ROLLBACK"); rbErr != nil && fnErr == nil {
				retErr = rbErr
			}
		}
		if ownsConn && c != nil {
			_ = c.Close()
		}
	}()

	fnErr = fn(txCtx)
	panicked = false
	return fnErr
}

func runNestedAtomic(ctx context.Context, db *DB, state *txState, opts AtomicOptions, fn func(txCtx context.Context) error) (retErr error) {
	state.mu.Lock()
	if opts.Durable && len(state.blocks) > 0 && !state.blocks[len(state.blocks)-1].fromTestCase {
		state.mu.Unlock()
		return dberr.NewTransactionManagementError(durableNestingMsg, nil)
	}
	var sid string
	if opts.useSavepoint() && !state.needsRollback && db.usesSavepoints() && !state.autocommit && db.supportsTransactions() {
		state.savepointSeq++
		sid = fmt.Sprintf("s_%d_x%d", state.id, state.savepointSeq)
	}
	c := state.conn
	state.mu.Unlock()

	if sid != "" && c != nil {
		if _, err := db.execInternal(ctx, c, db.savepointCreateSQL(sid)); err != nil {
			return err
		}
	}

	state.mu.Lock()
	state.blocks = append(state.blocks, atomicBlock{savepointID: sid})
	state.mu.Unlock()

	txCtx := contextWithTxState(ctx, db, state)

	panicked := true
	var fnErr error

	defer func() {
		state.mu.Lock()
		var block atomicBlock
		if len(state.blocks) > 0 {
			block = state.blocks[len(state.blocks)-1]
			state.blocks = state.blocks[:len(state.blocks)-1]
		}
		needsRB := state.needsRollback
		prevRBErr := state.rollbackErr
		conn := state.conn
		closedByDB := state.closedByDB
		state.mu.Unlock()

		if closedByDB {
			return
		}

		if !panicked && fnErr == nil && !needsRB {
			if block.savepointID != "" && db.canReleaseSavepoints() && conn != nil {
				if _, relErr := db.execInternal(ctx, conn, db.savepointReleaseSQL(block.savepointID)); relErr != nil {
					discardOnCommitForSavepoint(state, block.savepointID)
					if _, rbErr := db.execInternal(context.WithoutCancel(ctx), conn, db.savepointRollbackSQL(block.savepointID)); rbErr != nil {
						state.mu.Lock()
						state.needsRollback = true
						state.rollbackErr = relErr
						state.mu.Unlock()
					} else {
						_, _ = db.execInternal(context.WithoutCancel(ctx), conn, db.savepointReleaseSQL(block.savepointID))
					}
					retErr = relErr
				}
			}
			return
		}

		// Clear needsRollback; it will be re-enabled if there is no savepoint at this
		// level or if rolling back to the savepoint fails.
		state.mu.Lock()
		state.needsRollback = false
		state.rollbackErr = nil
		state.mu.Unlock()

		if block.savepointID == "" {
			state.mu.Lock()
			state.needsRollback = true
			if fnErr != nil {
				state.rollbackErr = fnErr
			} else {
				state.rollbackErr = prevRBErr
			}
			state.mu.Unlock()
			return
		}

		discardOnCommitForSavepoint(state, block.savepointID)
		if conn != nil {
			noCancel := context.WithoutCancel(ctx)
			if _, rbErr := db.execInternal(noCancel, conn, db.savepointRollbackSQL(block.savepointID)); rbErr != nil {
				state.mu.Lock()
				state.needsRollback = true
				state.rollbackErr = rbErr
				state.mu.Unlock()
				return
			}
			if db.canReleaseSavepoints() {
				if _, relErr := db.execInternal(noCancel, conn, db.savepointReleaseSQL(block.savepointID)); relErr != nil {
					state.mu.Lock()
					state.needsRollback = true
					state.rollbackErr = relErr
					state.mu.Unlock()
				}
			}
		}
	}()

	fnErr = fn(txCtx)
	panicked = false
	return fnErr
}

func discardOnCommitForSavepoint(state *txState, sid string) {
	if sid == "" {
		return
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if len(state.onCommit) == 0 {
		return
	}
	kept := state.onCommit[:0]
	for _, h := range state.onCommit {
		if _, found := h.savepointIDs[sid]; !found {
			kept = append(kept, h)
		}
	}
	state.onCommit = kept
}

// InAtomicBlock reports whether ctx (or db's active test transaction) is
// currently inside an Atomic block for db.
func InAtomicBlock(ctx context.Context, db *DB) bool {
	if db == nil {
		return false
	}
	state := db.activeTxState(ctx)
	if state == nil {
		return false
	}
	state.mu.Lock()
	inAtomic := !state.finished && len(state.blocks) > 0
	state.mu.Unlock()
	return inAtomic
}

// SetRollback sets or clears the "needs rollback" flag on the active Atomic block.
// Returns a TransactionManagementError if called outside an Atomic block.
func SetRollback(ctx context.Context, db *DB, rollback bool) error {
	if !InAtomicBlock(ctx, db) {
		return dberr.NewTransactionManagementError(rollbackOutsideAtomicMsg, nil)
	}
	state := db.activeTxState(ctx)
	state.mu.Lock()
	state.needsRollback = rollback
	if !rollback {
		state.rollbackErr = nil
	}
	state.mu.Unlock()
	return nil
}

// GetRollback returns whether the active Atomic block is marked as needing rollback.
// Returns false if called outside an Atomic block.
func GetRollback(ctx context.Context, db *DB) bool {
	if !InAtomicBlock(ctx, db) {
		return false
	}
	state := db.activeTxState(ctx)
	state.mu.Lock()
	needsRB := state.needsRollback
	state.mu.Unlock()
	return needsRB
}

// OnCommitOption configures OnCommitErr behavior.
type OnCommitOption func(*onCommitConfig)

type onCommitConfig struct {
	robust bool
}

// WithRobust configures an OnCommitErr hook to log errors instead of returning them.
func WithRobust(robust bool) OnCommitOption {
	return func(c *onCommitConfig) {
		c.robust = robust
	}
}

// OnCommit registers fn to run after the outermost transaction commits.
// If not currently in an Atomic block (and autocommit is enabled), fn runs immediately.
// If the transaction or enclosing savepoint rolls back, fn is discarded.
// Panics with TransactionManagementError if called in manual non-autocommit mode.
func OnCommit(ctx context.Context, db *DB, fn func()) {
	if fn == nil {
		return
	}
	err := OnCommitErr(ctx, db, func() error {
		fn()
		return nil
	})
	if err != nil {
		panic(err)
	}
}

// OnCommitErr registers an error-returning fn to run after the outermost transaction commits.
// If not currently in an Atomic block (and autocommit is enabled), fn runs immediately.
// When WithRobust(true) is passed, errors returned by fn are logged via slog and suppressed.
func OnCommitErr(ctx context.Context, db *DB, fn func() error, opts ...OnCommitOption) error {
	if fn == nil {
		return errors.New("on_commit()'s callback must be a callable.")
	}
	var cfg onCommitConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if db == nil {
		if err := fn(); err != nil {
			if cfg.robust {
				slog.Default().Error("Error calling on_commit().", "error", err)
				return nil
			}
			return err
		}
		return nil
	}
	state := db.activeTxState(ctx)
	if state != nil {
		state.mu.Lock()
		inAtomic := !state.finished && len(state.blocks) > 0
		if inAtomic {
			sids := make(map[string]struct{})
			for _, b := range state.blocks {
				if b.savepointID != "" {
					sids[b.savepointID] = struct{}{}
				}
			}
			state.onCommit = append(state.onCommit, onCommitHook{
				savepointIDs: sids,
				fn:           fn,
				robust:       cfg.robust,
			})
			state.mu.Unlock()
			return nil
		}
		state.mu.Unlock()
	}
	if !GetAutocommit(ctx, db) {
		return dberr.NewTransactionManagementError("on_commit() cannot be used in manual transaction management", nil)
	}
	if err := fn(); err != nil {
		if cfg.robust {
			slog.Default().Error("Error calling on_commit().", "error", err)
			return nil
		}
		return err
	}
	return nil
}

// MarkForRollbackOnError runs fn and, if it returns a non-nil error while inside
// an Atomic block, marks the block as needing rollback with that error.
func MarkForRollbackOnError(ctx context.Context, db *DB, fn func() error) error {
	err := fn()
	if err != nil && InAtomicBlock(ctx, db) {
		state := db.activeTxState(ctx)
		if state != nil {
			state.mu.Lock()
			state.needsRollback = true
			state.rollbackErr = err
			state.mu.Unlock()
		}
	}
	return err
}

// GetAutocommit returns the current autocommit status for db in ctx.
func GetAutocommit(ctx context.Context, db *DB) bool {
	if db == nil {
		return true
	}
	if state := db.activeTxState(ctx); state != nil {
		state.mu.Lock()
		finished := state.finished
		ac := state.autocommit
		state.mu.Unlock()
		if !finished {
			return ac
		}
	}
	db.mu.Lock()
	ac := db.autocommit
	db.mu.Unlock()
	return ac
}

// SetAutocommit enables or disables autocommit mode for manual transaction management.
// Calling SetAutocommit while inside an Atomic block returns TransactionManagementError.
func SetAutocommit(ctx context.Context, db *DB, autocommit bool) error {
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if InAtomicBlock(ctx, db) {
		return dberr.NewTransactionManagementError(forbiddenInAtomicMsg, nil)
	}

	db.mu.Lock()
	if db.autocommit == autocommit {
		db.mu.Unlock()
		return nil
	}
	db.mu.Unlock()

	if !autocommit {
		if err := db.EnsureConnection(ctx); err != nil {
			return err
		}
		if db.sqlDB == nil {
			return dberr.NewInterfaceError("database connection is not initialized", nil)
		}
		sqlConn, err := db.sqlDB.Conn(ctx)
		if err != nil {
			return db.TranslateError(err)
		}
		if db.supportsTransactions() {
			if _, err := db.execInternal(ctx, sqlConn, db.beginSQL()); err != nil {
				_ = sqlConn.Close()
				return err
			}
		}
		ms := &txState{
			id:           globalTxID.Add(1),
			db:           db,
			conn:         sqlConn,
			ownsConn:     true,
			autocommit:   false,
			commitOnExit: false,
		}
		db.mu.Lock()
		if !db.autocommit {
			db.mu.Unlock()
			if db.supportsTransactions() {
				_, _ = db.execInternal(context.WithoutCancel(ctx), sqlConn, "ROLLBACK")
			}
			_ = sqlConn.Close()
			return nil
		}
		db.autocommit = false
		db.manualConn = sqlConn
		db.manualState = ms
		db.runCommitHooksOnAutocommit = false
		db.mu.Unlock()
		return nil
	}

	// Restoring autocommit = true
	db.mu.Lock()
	mc := db.manualConn
	ms := db.manualState
	runHooks := db.runCommitHooksOnAutocommit
	db.autocommit = true
	db.manualConn = nil
	db.manualState = nil
	db.runCommitHooksOnAutocommit = false
	db.mu.Unlock()

	var hooks []onCommitHook
	if ms != nil {
		ms.mu.Lock()
		hooks = ms.onCommit
		ms.onCommit = nil
		ms.blocks = nil
		ms.needsRollback = false
		ms.rollbackErr = nil
		ms.finished = true
		ms.conn = nil
		ms.mu.Unlock()
	}

	if mc != nil {
		if db.supportsTransactions() {
			_, _ = db.execInternal(context.WithoutCancel(ctx), mc, "ROLLBACK")
		}
		if err := mc.Close(); err != nil {
			return err
		}
	}

	if runHooks {
		for _, h := range hooks {
			if err := h.fn(); err != nil {
				if h.robust {
					slog.Default().Error("Error calling on_commit() during transaction.", "error", err)
					continue
				}
				return err
			}
		}
	}
	return nil
}

// Commit commits the current manual transaction when autocommit is disabled.
// Returns TransactionManagementError if called inside an Atomic block.
func Commit(ctx context.Context, db *DB) error {
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if InAtomicBlock(ctx, db) {
		return dberr.NewTransactionManagementError(forbiddenInAtomicMsg, nil)
	}

	db.mu.Lock()
	ac := db.autocommit
	mc := db.manualConn
	ms := db.manualState
	db.mu.Unlock()

	if ac || mc == nil {
		return nil
	}
	if db.supportsTransactions() {
		if _, err := db.execInternal(ctx, mc, "COMMIT"); err != nil {
			return err
		}
		if _, err := db.execInternal(ctx, mc, db.beginSQL()); err != nil {
			return err
		}
	}
	if ms != nil {
		ms.mu.Lock()
		ms.needsRollback = false
		ms.rollbackErr = nil
		ms.mu.Unlock()
	}
	db.mu.Lock()
	db.runCommitHooksOnAutocommit = true
	db.mu.Unlock()
	return nil
}

// Rollback rolls back the current manual transaction when autocommit is disabled.
// Returns TransactionManagementError if called inside an Atomic block.
func Rollback(ctx context.Context, db *DB) error {
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}
	if InAtomicBlock(ctx, db) {
		return dberr.NewTransactionManagementError(forbiddenInAtomicMsg, nil)
	}

	db.mu.Lock()
	ac := db.autocommit
	mc := db.manualConn
	ms := db.manualState
	db.mu.Unlock()

	if ac || mc == nil {
		return nil
	}
	if db.supportsTransactions() {
		if _, err := db.execInternal(context.WithoutCancel(ctx), mc, "ROLLBACK"); err != nil {
			return err
		}
		if _, err := db.execInternal(ctx, mc, db.beginSQL()); err != nil {
			return err
		}
	}
	if ms != nil {
		ms.mu.Lock()
		ms.needsRollback = false
		ms.rollbackErr = nil
		ms.onCommit = nil
		ms.mu.Unlock()
	}
	return nil
}

// Savepoint creates a savepoint inside the current transaction and returns its ID.
// Returns an empty string if savepoints are not allowed/supported.
func Savepoint(ctx context.Context, db *DB) (string, error) {
	if db == nil || !db.usesSavepoints() || !db.supportsTransactions() || GetAutocommit(ctx, db) {
		return "", nil
	}
	state := db.activeTxState(ctx)
	if state == nil {
		return "", nil
	}
	state.mu.Lock()
	c := state.conn
	if c == nil || state.finished {
		state.mu.Unlock()
		return "", nil
	}
	state.savepointSeq++
	sid := fmt.Sprintf("s_%d_x%d", state.id, state.savepointSeq)
	state.mu.Unlock()

	if _, err := db.execInternal(ctx, c, db.savepointCreateSQL(sid)); err != nil {
		return "", err
	}
	return sid, nil
}

// SavepointRollback rolls back to savepoint sid and discards any OnCommit hooks
// registered while sid was active.
func SavepointRollback(ctx context.Context, db *DB, sid string) error {
	if db == nil || sid == "" || !db.usesSavepoints() || !db.supportsTransactions() || GetAutocommit(ctx, db) {
		return nil
	}
	state := db.activeTxState(ctx)
	if state == nil {
		return nil
	}
	state.mu.Lock()
	c := state.conn
	finished := state.finished
	state.mu.Unlock()
	if c == nil || finished {
		return nil
	}
	if _, err := db.execInternal(context.WithoutCancel(ctx), c, db.savepointRollbackSQL(sid)); err != nil {
		return err
	}
	discardOnCommitForSavepoint(state, sid)
	return nil
}

// SavepointRelease releases savepoint sid if the backend supports releasing savepoints.
func SavepointRelease(ctx context.Context, db *DB, sid string) error {
	if db == nil || sid == "" || !db.usesSavepoints() || !db.canReleaseSavepoints() || !db.supportsTransactions() || GetAutocommit(ctx, db) {
		return nil
	}
	state := db.activeTxState(ctx)
	if state == nil {
		return nil
	}
	state.mu.Lock()
	c := state.conn
	finished := state.finished
	state.mu.Unlock()
	if c == nil || finished {
		return nil
	}
	_, err := db.execInternal(ctx, c, db.savepointReleaseSQL(sid))
	return err
}
