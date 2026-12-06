package transaction_hooks

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

var errForced = errors.New("forced error")

type forcedError struct {
	msg string
}

func (e *forcedError) Error() string {
	if e.msg != "" {
		return e.msg
	}
	return "ForcedError"
}

func (e *forcedError) Unwrap() error { return errForced }

type logRecord struct {
	level slog.Level
	msg   string
	attrs map[string]any
}

type captureLogHandler struct {
	mu      sync.Mutex
	records []logRecord
}

func (h *captureLogHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }

func (h *captureLogHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	attrs := make(map[string]any)
	r.Attrs(func(a slog.Attr) bool {
		attrs[a.Key] = a.Value.Any()
		return true
	})
	h.records = append(h.records, logRecord{
		level: r.Level,
		msg:   r.Message,
		attrs: attrs,
	})
	return nil
}

func (h *captureLogHandler) WithAttrs(_ []slog.Attr) slog.Handler { return h }
func (h *captureLogHandler) WithGroup(_ string) slog.Handler      { return h }

func withCapturedLogs(t *testing.T, fn func(h *captureLogHandler)) {
	t.Helper()
	prev := slog.Default()
	h := &captureLogHandler{}
	slog.SetDefault(slog.New(h))
	defer slog.SetDefault(prev)
	fn(h)
}

func boolPtr(v bool) *bool { return &v }

// TestTransactionHooks ports Django's transaction_hooks.tests.TestConnectionOnCommit (21 tests).
func TestTransactionHooks(t *testing.T) {
	ttc := ormtest.NewTransactionTestCase(t, orm.DefaultRegistry)
	if f := ttc.DB().Features(); f != nil && !f.SupportsTransactions() {
		t.Skip("skipping: backend does not support supports_transactions")
	}

	run := func(name string, fn func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, notify func(int64), notifyErr func() error, assertDone func([]int64), assertNotified func([]int64))) {
		ttc.RunCtx(name, func(t *testing.T, ctx context.Context, db *conn.DB) {
			var notified []int64
			notify := func(id int64) {
				notified = append(notified, id)
			}
			notifyErr := func() error {
				return &forcedError{}
			}
			do := func(opCtx context.Context, num int64) error {
				if _, err := ThingObjects(db).Create(opCtx, orm.KV{"num": num}); err != nil {
					return err
				}
				conn.OnCommit(opCtx, db, func() {
					notify(num)
				})
				return nil
			}
			assertNotified := func(nums []int64) {
				t.Helper()
				if len(notified) == 0 && len(nums) == 0 {
					return
				}
				if !slices.Equal(notified, nums) {
					t.Fatalf("notified = %v, want %v", notified, nums)
				}
			}
			assertDone := func(nums []int64) {
				t.Helper()
				assertNotified(nums)
				all, err := ThingObjects(db).All().Fetch(ctx)
				ormtest.AssertNoError(t, err)
				got := make([]int64, len(all))
				for i, th := range all {
					got[i] = th.Num
				}
				want := append([]int64(nil), nums...)
				sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
				sort.Slice(want, func(i, j int) bool { return want[i] < want[j] })
				if !slices.Equal(got, want) {
					t.Fatalf("DB Thing nums = %v, want %v", got, want)
				}
			}
			fn(t, ctx, db, do, notify, notifyErr, assertDone, assertNotified)
		})
	}

	run("TestConnectionOnCommit/test_executes_immediately_if_no_transaction", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		ormtest.AssertNoError(t, do(ctx, 1))
		assertDone([]int64{1})
	})

	run("TestConnectionOnCommit/test_robust_if_no_transaction", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		robustCallback := func() error {
			return &forcedError{msg: "robust callback"}
		}
		withCapturedLogs(t, func(h *captureLogHandler) {
			err := conn.OnCommitErr(ctx, db, robustCallback, conn.WithRobust(true))
			ormtest.AssertNoError(t, err)
			ormtest.AssertNoError(t, do(ctx, 1))

			assertDone([]int64{1})
			if len(h.records) != 1 {
				t.Fatalf("expected 1 log record, got %d", len(h.records))
			}
			rec := h.records[0]
			if rec.level != slog.LevelError {
				t.Fatalf("expected ERROR log level, got %v", rec.level)
			}
			loggedErr, ok := rec.attrs["error"].(error)
			if !ok || !errors.Is(loggedErr, errForced) || loggedErr.Error() != "robust callback" {
				t.Fatalf("unexpected logged error: %#v", rec.attrs["error"])
			}
		})
	})

	run("TestConnectionOnCommit/test_robust_transaction", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		robustCallback := func() error {
			return &forcedError{msg: "robust callback"}
		}
		withCapturedLogs(t, func(h *captureLogHandler) {
			err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				if err := conn.OnCommitErr(txCtx, db, robustCallback, conn.WithRobust(true)); err != nil {
					return err
				}
				return do(txCtx, 1)
			})
			ormtest.AssertNoError(t, err)
			assertDone([]int64{1})
			if len(h.records) != 1 {
				t.Fatalf("expected 1 log record, got %d", len(h.records))
			}
			rec := h.records[0]
			if rec.level != slog.LevelError {
				t.Fatalf("expected ERROR log level, got %v", rec.level)
			}
			loggedErr, ok := rec.attrs["error"].(error)
			if !ok || !errors.Is(loggedErr, errForced) || loggedErr.Error() != "robust callback" {
				t.Fatalf("unexpected logged error: %#v", rec.attrs["error"])
			}
		})
	})

	run("TestConnectionOnCommit/test_delays_execution_until_after_transaction_commit", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), assertNotified func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if err := do(txCtx, 1); err != nil {
				return err
			}
			assertNotified(nil)
			return nil
		})
		ormtest.AssertNoError(t, err)
		assertDone([]int64{1})
	})

	run("TestConnectionOnCommit/test_does_not_execute_if_transaction_rolled_back", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if err := do(txCtx, 1); err != nil {
				return err
			}
			return &forcedError{}
		})
		ormtest.AssertErrorIs(t, err, errForced)
		assertDone(nil)
	})

	run("TestConnectionOnCommit/test_executes_only_after_final_transaction_committed", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), assertNotified func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			if err := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
				if err := do(innerCtx, 1); err != nil {
					return err
				}
				assertNotified(nil)
				return nil
			}); err != nil {
				return err
			}
			assertNotified(nil)
			return nil
		})
		ormtest.AssertNoError(t, err)
		assertDone([]int64{1})
	})

	run("TestConnectionOnCommit/test_discards_hooks_from_rolled_back_savepoint", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			// one successful savepoint
			if err := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(spCtx context.Context) error {
				return do(spCtx, 1)
			}); err != nil {
				return err
			}
			// one failed savepoint
			spErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(spCtx context.Context) error {
				if err := do(spCtx, 2); err != nil {
					return err
				}
				return &forcedError{}
			})
			ormtest.AssertErrorIs(t, spErr, errForced)
			// another successful savepoint
			return conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(spCtx context.Context) error {
				return do(spCtx, 3)
			})
		})
		ormtest.AssertNoError(t, err)
		assertDone([]int64{1, 3})
	})

	run("TestConnectionOnCommit/test_no_hooks_run_from_failed_transaction", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			if err := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
				return do(innerCtx, 1)
			}); err != nil {
				return err
			}
			return &forcedError{}
		})
		ormtest.AssertErrorIs(t, err, errForced)
		assertDone(nil)
	})

	run("TestConnectionOnCommit/test_inner_savepoint_rolled_back_with_outer", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			midErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(midCtx context.Context) error {
				if err := conn.Atomic(midCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
					return do(innerCtx, 1)
				}); err != nil {
					return err
				}
				return &forcedError{}
			})
			ormtest.AssertErrorIs(t, midErr, errForced)
			return do(outerCtx, 2)
		})
		ormtest.AssertNoError(t, err)
		assertDone([]int64{2})
	})

	run("TestConnectionOnCommit/test_no_savepoints_atomic_merged_with_outer", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			return conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(midCtx context.Context) error {
				if err := do(midCtx, 1); err != nil {
					return err
				}
				_ = conn.Atomic(midCtx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(innerCtx context.Context) error {
					return &forcedError{}
				})
				return nil
			})
		})
		ormtest.AssertNoError(t, err)
		assertDone(nil)
	})

	run("TestConnectionOnCommit/test_inner_savepoint_does_not_affect_outer", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			return conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(midCtx context.Context) error {
				if err := do(midCtx, 1); err != nil {
					return err
				}
				_ = conn.Atomic(midCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
					return &forcedError{}
				})
				return nil
			})
		})
		ormtest.AssertNoError(t, err)
		assertDone([]int64{1})
	})

	run("TestConnectionOnCommit/test_runs_hooks_in_order_registered", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			if err := do(outerCtx, 1); err != nil {
				return err
			}
			if err := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
				return do(innerCtx, 2)
			}); err != nil {
				return err
			}
			return do(outerCtx, 3)
		})
		ormtest.AssertNoError(t, err)
		assertDone([]int64{1, 2, 3})
	})

	run("TestConnectionOnCommit/test_hooks_cleared_after_successful_commit", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		ormtest.AssertNoError(t, conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return do(txCtx, 1)
		}))
		ormtest.AssertNoError(t, conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return do(txCtx, 2)
		}))
		assertDone([]int64{1, 2})
	})

	run("TestConnectionOnCommit/test_hooks_cleared_after_rollback", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if err := do(txCtx, 1); err != nil {
				return err
			}
			return &forcedError{}
		})
		ormtest.AssertErrorIs(t, err, errForced)

		ormtest.AssertNoError(t, conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return do(txCtx, 2)
		}))
		assertDone([]int64{2})
	})

	run("TestConnectionOnCommit/test_hooks_cleared_on_reconnect", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		if f := db.Features(); f == nil || !f.TestDBAllowsMultipleConnections() {
			t.Skip("skipping: backend does not support test_db_allows_multiple_connections")
		}
		t.Cleanup(func() {
			_ = db.Reconnect()
		})
		ormtest.AssertNoError(t, conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if err := do(txCtx, 1); err != nil {
				return err
			}
			return db.Close()
		}))
		ormtest.AssertNoError(t, db.Reconnect())
		ormtest.AssertNoError(t, conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return do(txCtx, 2)
		}))
		assertDone([]int64{2})
	})

	run("TestConnectionOnCommit/test_error_in_hook_doesnt_prevent_clearing_hooks", func(t *testing.T, ctx context.Context, db *conn.DB, do func(context.Context, int64) error, _ func(int64), notifyErr func() error, assertDone func([]int64), _ func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return conn.OnCommitErr(txCtx, db, notifyErr)
		})
		ormtest.AssertErrorIs(t, err, errForced)

		ormtest.AssertNoError(t, conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return do(txCtx, 1)
		}))
		assertDone([]int64{1})
	})

	run("TestConnectionOnCommit/test_db_query_in_hook", func(t *testing.T, ctx context.Context, db *conn.DB, _ func(context.Context, int64) error, notify func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if _, err := ThingObjects(db).Create(txCtx, orm.KV{"num": 1}); err != nil {
				return err
			}
			return conn.OnCommitErr(txCtx, db, func() error {
				items, err := ThingObjects(db).All().Fetch(ctx)
				if err != nil {
					return err
				}
				for _, th := range items {
					notify(th.Num)
				}
				return nil
			})
		})
		ormtest.AssertNoError(t, err)
		assertDone([]int64{1})
	})

	run("TestConnectionOnCommit/test_transaction_in_hook", func(t *testing.T, ctx context.Context, db *conn.DB, _ func(context.Context, int64) error, notify func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		onCommit := func() error {
			return conn.Atomic(ctx, db, conn.AtomicOptions{}, func(hookCtx context.Context) error {
				th, err := ThingObjects(db).Create(hookCtx, orm.KV{"num": 1})
				if err != nil {
					return err
				}
				notify(th.Num)
				return nil
			})
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			return conn.OnCommitErr(txCtx, db, onCommit)
		})
		ormtest.AssertNoError(t, err)
		assertDone([]int64{1})
	})

	run("TestConnectionOnCommit/test_hook_in_hook", func(t *testing.T, ctx context.Context, db *conn.DB, _ func(context.Context, int64) error, notify func(int64), _ func() error, assertDone func([]int64), _ func([]int64)) {
		var onCommit func(i int64, addHook bool) error
		onCommit = func(i int64, addHook bool) error {
			return conn.Atomic(ctx, db, conn.AtomicOptions{}, func(hookCtx context.Context) error {
				if addHook {
					next := i + 10
					if err := conn.OnCommitErr(hookCtx, db, func() error {
						return onCommit(next, false)
					}); err != nil {
						return err
					}
				}
				th, err := ThingObjects(db).Create(hookCtx, orm.KV{"num": i})
				if err != nil {
					return err
				}
				notify(th.Num)
				return nil
			})
		}

		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if err := conn.OnCommitErr(txCtx, db, func() error { return onCommit(1, true) }); err != nil {
				return err
			}
			return conn.OnCommitErr(txCtx, db, func() error { return onCommit(2, true) })
		})
		ormtest.AssertNoError(t, err)
		assertDone([]int64{1, 11, 2, 12})
	})

	run("TestConnectionOnCommit/test_raises_exception_non_autocommit_mode", func(t *testing.T, ctx context.Context, db *conn.DB, _ func(context.Context, int64) error, _ func(int64), _ func() error, _ func([]int64), _ func([]int64)) {
		shouldNeverBeCalled := func() error {
			return fmt.Errorf("this function should never be called")
		}
		ormtest.AssertNoError(t, conn.SetAutocommit(ctx, db, false))
		defer func() {
			_ = conn.SetAutocommit(ctx, db, true)
		}()

		err := conn.OnCommitErr(ctx, db, shouldNeverBeCalled)
		ormtest.AssertErrorIs(t, err, dberr.ErrTransactionManagement)
		if !strings.Contains(err.Error(), "on_commit() cannot be used in manual transaction management") {
			t.Fatalf("unexpected error message: %v", err)
		}
	})

	run("TestConnectionOnCommit/test_raises_exception_non_callable", func(t *testing.T, ctx context.Context, db *conn.DB, _ func(context.Context, int64) error, _ func(int64), _ func() error, _ func([]int64), _ func([]int64)) {
		err := conn.OnCommitErr(ctx, db, nil)
		if err == nil || !strings.Contains(err.Error(), "on_commit()'s callback must be a callable.") {
			t.Fatalf("expected non-callable error, got %v", err)
		}
	})
}
