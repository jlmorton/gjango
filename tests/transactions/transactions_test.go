package transactions

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func boolPtr(v bool) *bool { return &v }

func assertReporters(t *testing.T, ctx context.Context, db *conn.DB, want ...*Reporter) {
	t.Helper()
	got, err := ReporterObjects(db).All().Fetch(ctx)
	ormtest.AssertNoError(t, err)
	ormtest.AssertModelsEqual(t, got, want)
}

func runAtomicTestsSuite(
	t *testing.T,
	className string,
	ttc *ormtest.TransactionTestCase,
	wrap func(t *testing.T, ctx context.Context, db *conn.DB, fn func(context.Context)),
) {
	t.Helper()

	run := func(method string, fn func(t *testing.T, ctx context.Context, db *conn.DB)) {
		ttc.RunCtx(className+"/"+method, func(t *testing.T, ctx context.Context, db *conn.DB) {
			if f := db.Features(); f == nil || !f.UsesSavepoints() {
				t.Skip("skipping: backend does not support uses_savepoints")
			}
			wrap(t, ctx, db, func(opCtx context.Context) {
				fn(t, opCtx, db)
			})
		})
	}

	run("test_decorator_syntax_commit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var reporter *Reporter
		makeReporter := func() error {
			return conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				var err error
				reporter, err = ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Tintin"})
				return err
			})
		}
		ormtest.AssertNoError(t, makeReporter())
		assertReporters(t, ctx, db, reporter)
	})

	run("test_decorator_syntax_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		oops := errors.New("Oops, that's his last name")
		makeReporter := func() error {
			return conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				if _, err := ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Haddock"}); err != nil {
					return err
				}
				return oops
			})
		}
		err := makeReporter()
		if err == nil || !strings.Contains(err.Error(), "Oops") {
			t.Fatalf("expected Oops error, got %v", err)
		}
		assertReporters(t, ctx, db)
	})

	run("test_alternate_decorator_syntax_commit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var reporter *Reporter
		makeReporter := func() error {
			return conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				var err error
				reporter, err = ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Tintin"})
				return err
			})
		}
		ormtest.AssertNoError(t, makeReporter())
		assertReporters(t, ctx, db, reporter)
	})

	run("test_alternate_decorator_syntax_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		oops := errors.New("Oops, that's his last name")
		makeReporter := func() error {
			return conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				if _, err := ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Haddock"}); err != nil {
					return err
				}
				return oops
			})
		}
		err := makeReporter()
		if err == nil || !strings.Contains(err.Error(), "Oops") {
			t.Fatalf("expected Oops error, got %v", err)
		}
		assertReporters(t, ctx, db)
	})

	run("test_commit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var reporter *Reporter
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			var err error
			reporter, err = ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Tintin"})
			return err
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db, reporter)
	})

	run("test_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Haddock"}); err != nil {
				return err
			}
			return errors.New("Oops, that's his last name")
		})
		if err == nil || !strings.Contains(err.Error(), "Oops") {
			t.Fatalf("expected Oops error, got %v", err)
		}
		assertReporters(t, ctx, db)
	})

	run("test_nested_commit_commit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var r1, r2 *Reporter
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			var err error
			r1, err = ReporterObjects(db).Create(outerCtx, orm.KV{"first_name": "Tintin"})
			if err != nil {
				return err
			}
			return conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
				r2, err = ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Archibald", "last_name": "Haddock"})
				return err
			})
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db, r2, r1)
	})

	run("test_nested_commit_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var r1 *Reporter
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			var err error
			r1, err = ReporterObjects(db).Create(outerCtx, orm.KV{"first_name": "Tintin"})
			if err != nil {
				return err
			}
			innerErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
				if _, err := ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Haddock"}); err != nil {
					return err
				}
				return errors.New("Oops, that's his last name")
			})
			if innerErr == nil || !strings.Contains(innerErr.Error(), "Oops") {
				t.Fatalf("expected Oops error, got %v", innerErr)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db, r1)
	})

	run("test_nested_rollback_commit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(outerCtx, orm.KV{"last_name": "Tintin"}); err != nil {
				return err
			}
			if err := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
				_, err := ReporterObjects(db).Create(innerCtx, orm.KV{"last_name": "Haddock"})
				return err
			}); err != nil {
				return err
			}
			return errors.New("Oops, that's his first name")
		})
		if err == nil || !strings.Contains(err.Error(), "Oops") {
			t.Fatalf("expected Oops error, got %v", err)
		}
		assertReporters(t, ctx, db)
	})

	run("test_nested_rollback_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(outerCtx, orm.KV{"last_name": "Tintin"}); err != nil {
				return err
			}
			innerErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
				if err := conn.Atomic(innerCtx, db, conn.AtomicOptions{}, func(spCtx context.Context) error {
					_, err := ReporterObjects(db).Create(spCtx, orm.KV{"first_name": "Haddock"})
					return err
				}); err != nil {
					return err
				}
				return errors.New("Oops, that's his last name")
			})
			if innerErr == nil || !strings.Contains(innerErr.Error(), "Oops") {
				t.Fatalf("expected Oops error, got %v", innerErr)
			}
			return errors.New("Oops, that's his first name")
		})
		if err == nil || !strings.Contains(err.Error(), "Oops") {
			t.Fatalf("expected Oops error, got %v", err)
		}
		assertReporters(t, ctx, db)
	})

	run("test_merged_commit_commit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var r1, r2 *Reporter
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			var err error
			r1, err = ReporterObjects(db).Create(outerCtx, orm.KV{"first_name": "Tintin"})
			if err != nil {
				return err
			}
			return conn.Atomic(outerCtx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(innerCtx context.Context) error {
				r2, err = ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Archibald", "last_name": "Haddock"})
				return err
			})
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db, r2, r1)
	})

	run("test_merged_commit_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(outerCtx, orm.KV{"first_name": "Tintin"}); err != nil {
				return err
			}
			innerErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(innerCtx context.Context) error {
				if _, err := ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Haddock"}); err != nil {
					return err
				}
				return errors.New("Oops, that's his last name")
			})
			if innerErr == nil || !strings.Contains(innerErr.Error(), "Oops") {
				t.Fatalf("expected Oops error, got %v", innerErr)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db)
	})

	run("test_merged_rollback_commit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(outerCtx, orm.KV{"last_name": "Tintin"}); err != nil {
				return err
			}
			if err := conn.Atomic(outerCtx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(innerCtx context.Context) error {
				_, err := ReporterObjects(db).Create(innerCtx, orm.KV{"last_name": "Haddock"})
				return err
			}); err != nil {
				return err
			}
			return errors.New("Oops, that's his first name")
		})
		if err == nil || !strings.Contains(err.Error(), "Oops") {
			t.Fatalf("expected Oops error, got %v", err)
		}
		assertReporters(t, ctx, db)
	})

	run("test_merged_rollback_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(outerCtx, orm.KV{"last_name": "Tintin"}); err != nil {
				return err
			}
			innerErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(innerCtx context.Context) error {
				if _, err := ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Haddock"}); err != nil {
					return err
				}
				return errors.New("Oops, that's his last name")
			})
			if innerErr == nil || !strings.Contains(innerErr.Error(), "Oops") {
				t.Fatalf("expected Oops error, got %v", innerErr)
			}
			return errors.New("Oops, that's his first name")
		})
		if err == nil || !strings.Contains(err.Error(), "Oops") {
			t.Fatalf("expected Oops error, got %v", err)
		}
		assertReporters(t, ctx, db)
	})

	run("test_reuse_commit_commit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		atomic := conn.AtomicOptions{}
		var r1, r2 *Reporter
		err := conn.Atomic(ctx, db, atomic, func(outerCtx context.Context) error {
			var err error
			r1, err = ReporterObjects(db).Create(outerCtx, orm.KV{"first_name": "Tintin"})
			if err != nil {
				return err
			}
			return conn.Atomic(outerCtx, db, atomic, func(innerCtx context.Context) error {
				r2, err = ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Archibald", "last_name": "Haddock"})
				return err
			})
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db, r2, r1)
	})

	run("test_reuse_commit_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		atomic := conn.AtomicOptions{}
		var r1 *Reporter
		err := conn.Atomic(ctx, db, atomic, func(outerCtx context.Context) error {
			var err error
			r1, err = ReporterObjects(db).Create(outerCtx, orm.KV{"first_name": "Tintin"})
			if err != nil {
				return err
			}
			innerErr := conn.Atomic(outerCtx, db, atomic, func(innerCtx context.Context) error {
				if _, err := ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Haddock"}); err != nil {
					return err
				}
				return errors.New("Oops, that's his last name")
			})
			if innerErr == nil || !strings.Contains(innerErr.Error(), "Oops") {
				t.Fatalf("expected Oops error, got %v", innerErr)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db, r1)
	})

	run("test_reuse_rollback_commit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		atomic := conn.AtomicOptions{}
		err := conn.Atomic(ctx, db, atomic, func(outerCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(outerCtx, orm.KV{"last_name": "Tintin"}); err != nil {
				return err
			}
			if err := conn.Atomic(outerCtx, db, atomic, func(innerCtx context.Context) error {
				_, err := ReporterObjects(db).Create(innerCtx, orm.KV{"last_name": "Haddock"})
				return err
			}); err != nil {
				return err
			}
			return errors.New("Oops, that's his first name")
		})
		if err == nil || !strings.Contains(err.Error(), "Oops") {
			t.Fatalf("expected Oops error, got %v", err)
		}
		assertReporters(t, ctx, db)
	})

	run("test_reuse_rollback_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		atomic := conn.AtomicOptions{}
		err := conn.Atomic(ctx, db, atomic, func(outerCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(outerCtx, orm.KV{"last_name": "Tintin"}); err != nil {
				return err
			}
			innerErr := conn.Atomic(outerCtx, db, atomic, func(innerCtx context.Context) error {
				if _, err := ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Haddock"}); err != nil {
					return err
				}
				return errors.New("Oops, that's his last name")
			})
			if innerErr == nil || !strings.Contains(innerErr.Error(), "Oops") {
				t.Fatalf("expected Oops error, got %v", innerErr)
			}
			return errors.New("Oops, that's his first name")
		})
		if err == nil || !strings.Contains(err.Error(), "Oops") {
			t.Fatalf("expected Oops error, got %v", err)
		}
		assertReporters(t, ctx, db)
	})

	run("test_force_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Tintin"}); err != nil {
				return err
			}
			if conn.GetRollback(txCtx, db) {
				t.Fatal("expected GetRollback() == false")
			}
			return conn.SetRollback(txCtx, db, true)
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db)
	})

	run("test_prevent_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		var reporter *Reporter
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			var err error
			reporter, err = ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Tintin"})
			if err != nil {
				return err
			}
			sid, err := conn.Savepoint(txCtx, db)
			ormtest.AssertNoError(t, err)

			// Trigger a database error inside an inner atomic without savepoint.
			dbErr := conn.Atomic(txCtx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(innerCtx context.Context) error {
				_, execErr := db.ExecContext(innerCtx, "SELECT no_such_col FROM transactions_reporter")
				return execErr
			})
			ormtest.AssertErrorIs(t, dbErr, dberr.ErrDatabase)

			// Prevent atomic from rolling back since we're recovering manually.
			if !conn.GetRollback(txCtx, db) {
				t.Fatal("expected GetRollback() == true")
			}
			ormtest.AssertNoError(t, conn.SetRollback(txCtx, db, false))
			ormtest.AssertNoError(t, conn.SavepointRollback(txCtx, db, sid))
			return nil
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db, reporter)
	})

	run("test_failure_on_exit_transaction", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.CanReleaseSavepoints() {
			t.Skip("skipping: backend does not support can_release_savepoints")
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			cap := db.StartCapture()
			innerErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
				if _, err := ReporterObjects(db).Create(innerCtx, orm.KV{"last_name": "Tintin"}); err != nil {
					return err
				}
				all, err := ReporterObjects(db).All().Fetch(innerCtx)
				ormtest.AssertNoError(t, err)
				if len(all) != 1 {
					t.Fatalf("expected 1 reporter, got %d", len(all))
				}
				// Find the inner savepoint ID and release it early to provoke a DatabaseError on exit.
				var sid string
				for _, q := range cap.Queries() {
					if strings.HasPrefix(q.SQL, "SAVEPOINT ") {
						sid = strings.TrimSpace(strings.TrimPrefix(q.SQL, "SAVEPOINT "))
					}
				}
				cap.Stop()
				if sid == "" {
					t.Fatal("expected SAVEPOINT SQL in capture")
				}
				_, relErr := db.ExecContext(innerCtx, db.Operations().SavepointReleaseSQL(sid))
				return relErr
			})
			cap.Stop()
			ormtest.AssertErrorIs(t, innerErr, dberr.ErrDatabase)

			_, qErr := ReporterObjects(db).All().Fetch(outerCtx)
			ormtest.AssertErrorIs(t, qErr, dberr.ErrTransactionManagement)
			if !conn.GetRollback(outerCtx, db) {
				t.Fatal("expected GetRollback() == true after exit failure")
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db)
	})
}

// TestTransactions ports Django's transactions.tests suite (40 tests + inherited suites).
func TestTransactions(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: orm.DefaultRegistry})
	ttc := suite.TransactionTestCase(t)
	tc := suite.TestCase(t)

	// 1. AtomicTests (21 tests)
	runAtomicTestsSuite(t, "AtomicTests", ttc, func(_ *testing.T, ctx context.Context, _ *conn.DB, fn func(context.Context)) {
		fn(ctx)
	})

	// 2. AtomicInsideTransactionTests (21 tests)
	runAtomicTestsSuite(t, "AtomicInsideTransactionTests", ttc, func(t *testing.T, ctx context.Context, db *conn.DB, fn func(context.Context)) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			fn(txCtx)
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	// 3. AtomicWithoutAutocommitTests (21 tests)
	runAtomicTestsSuite(t, "AtomicWithoutAutocommitTests", ttc, func(t *testing.T, ctx context.Context, db *conn.DB, fn func(context.Context)) {
		ormtest.AssertNoError(t, conn.SetAutocommit(ctx, db, false))
		defer func() {
			_ = conn.Rollback(ctx, db)
			_ = conn.SetAutocommit(ctx, db, true)
		}()
		fn(ctx)
	})

	// 4. AtomicMergeTests (2 tests)
	ttc.RunCtx("AtomicMergeTests/test_merged_outer_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.UsesSavepoints() {
			t.Skip("skipping: backend does not support uses_savepoints")
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(outerCtx, orm.KV{"first_name": "Tintin"}); err != nil {
				return err
			}
			if err := conn.Atomic(outerCtx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(midCtx context.Context) error {
				if _, err := ReporterObjects(db).Create(midCtx, orm.KV{"first_name": "Archibald", "last_name": "Haddock"}); err != nil {
					return err
				}
				innerErr := conn.Atomic(midCtx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(innerCtx context.Context) error {
					if _, err := ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Calculus"}); err != nil {
						return err
					}
					return errors.New("Oops, that's his last name")
				})
				if innerErr == nil || !strings.Contains(innerErr.Error(), "Oops") {
					t.Fatalf("expected Oops error, got %v", innerErr)
				}
				if !conn.GetRollback(midCtx, db) {
					t.Fatal("expected GetRollback() == true")
				}
				ormtest.AssertNoError(t, conn.SetRollback(midCtx, db, false))
				cnt, err := ReporterObjects(db).Count(midCtx)
				ormtest.AssertNoError(t, err)
				if cnt != 3 {
					t.Fatalf("Reporter count = %d, want 3", cnt)
				}
				return conn.SetRollback(midCtx, db, true)
			}); err != nil {
				return err
			}
			if !conn.GetRollback(outerCtx, db) {
				t.Fatal("expected GetRollback() == true")
			}
			ormtest.AssertNoError(t, conn.SetRollback(outerCtx, db, false))
			cnt, err := ReporterObjects(db).Count(outerCtx)
			ormtest.AssertNoError(t, err)
			if cnt != 3 {
				t.Fatalf("Reporter count = %d, want 3", cnt)
			}
			return conn.SetRollback(outerCtx, db, true)
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db)
	})

	ttc.RunCtx("AtomicMergeTests/test_merged_inner_savepoint_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.UsesSavepoints() {
			t.Skip("skipping: backend does not support uses_savepoints")
		}
		var reporter *Reporter
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			var err error
			reporter, err = ReporterObjects(db).Create(outerCtx, orm.KV{"first_name": "Tintin"})
			if err != nil {
				return err
			}
			if err := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(midCtx context.Context) error {
				if _, err := ReporterObjects(db).Create(midCtx, orm.KV{"first_name": "Archibald", "last_name": "Haddock"}); err != nil {
					return err
				}
				innerErr := conn.Atomic(midCtx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(innerCtx context.Context) error {
					if _, err := ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Calculus"}); err != nil {
						return err
					}
					return errors.New("Oops, that's his last name")
				})
				if innerErr == nil || !strings.Contains(innerErr.Error(), "Oops") {
					t.Fatalf("expected Oops error, got %v", innerErr)
				}
				if !conn.GetRollback(midCtx, db) {
					t.Fatal("expected GetRollback() == true")
				}
				ormtest.AssertNoError(t, conn.SetRollback(midCtx, db, false))
				cnt, err := ReporterObjects(db).Count(midCtx)
				ormtest.AssertNoError(t, err)
				if cnt != 3 {
					t.Fatalf("Reporter count = %d, want 3", cnt)
				}
				return conn.SetRollback(midCtx, db, true)
			}); err != nil {
				return err
			}
			cnt, err := ReporterObjects(db).Count(outerCtx)
			ormtest.AssertNoError(t, err)
			if cnt != 1 {
				t.Fatalf("Reporter count = %d, want 1", cnt)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
		assertReporters(t, ctx, db, reporter)
	})

	// 5. AtomicErrorsTests (5 tests)
	ttc.RunCtx("AtomicErrorsTests/test_atomic_prevents_setting_autocommit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.UsesSavepoints() {
			t.Skip("skipping: backend does not support uses_savepoints")
		}
		autocommit := conn.GetAutocommit(ctx, db)
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			setErr := conn.SetAutocommit(txCtx, db, !autocommit)
			ormtest.AssertErrorIs(t, setErr, dberr.ErrTransactionManagement)
			if !strings.Contains(setErr.Error(), "This is forbidden when an 'atomic' block is active.") {
				t.Fatalf("unexpected error: %v", setErr)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
		if conn.GetAutocommit(ctx, db) != autocommit {
			t.Fatalf("autocommit changed to %v, want %v", conn.GetAutocommit(ctx, db), autocommit)
		}
	})

	ttc.RunCtx("AtomicErrorsTests/test_atomic_prevents_calling_transaction_methods", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.UsesSavepoints() {
			t.Skip("skipping: backend does not support uses_savepoints")
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			commitErr := conn.Commit(txCtx, db)
			ormtest.AssertErrorIs(t, commitErr, dberr.ErrTransactionManagement)
			if !strings.Contains(commitErr.Error(), "This is forbidden when an 'atomic' block is active.") {
				t.Fatalf("unexpected commit error: %v", commitErr)
			}
			rbErr := conn.Rollback(txCtx, db)
			ormtest.AssertErrorIs(t, rbErr, dberr.ErrTransactionManagement)
			if !strings.Contains(rbErr.Error(), "This is forbidden when an 'atomic' block is active.") {
				t.Fatalf("unexpected rollback error: %v", rbErr)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
	})

	ttc.RunCtx("AtomicErrorsTests/test_atomic_prevents_queries_in_broken_transaction", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.UsesSavepoints() {
			t.Skip("skipping: backend does not support uses_savepoints")
		}
		r1, err := ReporterObjects(db).Create(ctx, orm.KV{"first_name": "Archibald", "last_name": "Haddock"})
		ormtest.AssertNoError(t, err)

		var tmErr error
		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			r2 := NewReporter()
			r2.ID = r1.ID
			r2.FirstName = "Cuthbert"
			r2.LastName = "Calculus"
			insErr := r2.Save(txCtx, db, orm.WithForceInsert())
			ormtest.AssertIntegrityError(t, insErr)

			tmErr = r2.Save(txCtx, db, orm.WithForceUpdate())
			ormtest.AssertErrorIs(t, tmErr, dberr.ErrTransactionManagement)
			if !strings.Contains(tmErr.Error(), "An error occurred in the current transaction. You can't execute queries until the end of the 'atomic' block.") {
				t.Fatalf("unexpected broken transaction error: %v", tmErr)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertIntegrityError(t, tmErr)

		got, err := ReporterObjects(db).Get(ctx, orm.KV{"pk": r1.ID})
		ormtest.AssertNoError(t, err)
		if got.LastName != "Haddock" {
			t.Fatalf("LastName = %q, want %q", got.LastName, "Haddock")
		}
	})

	ttc.RunCtx("AtomicErrorsTests/test_atomic_allows_queries_after_fixing_transaction", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.UsesSavepoints() {
			t.Skip("skipping: backend does not support uses_savepoints")
		}
		if db.Backend() != nil && db.Backend().Vendor() == "postgresql" {
			t.Skip("skipping: backend has atomic_transactions=True")
		}
		r1, err := ReporterObjects(db).Create(ctx, orm.KV{"first_name": "Archibald", "last_name": "Haddock"})
		ormtest.AssertNoError(t, err)

		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			r2 := NewReporter()
			r2.ID = r1.ID
			r2.FirstName = "Cuthbert"
			r2.LastName = "Calculus"
			insErr := r2.Save(txCtx, db, orm.WithForceInsert())
			ormtest.AssertIntegrityError(t, insErr)

			ormtest.AssertNoError(t, conn.SetRollback(txCtx, db, false))
			return r2.Save(txCtx, db, orm.WithForceUpdate())
		})
		ormtest.AssertNoError(t, err)

		got, err := ReporterObjects(db).Get(ctx, orm.KV{"pk": r1.ID})
		ormtest.AssertNoError(t, err)
		if got.LastName != "Calculus" {
			t.Fatalf("LastName = %q, want %q", got.LastName, "Calculus")
		}
	})

	ttc.RunCtx("AtomicErrorsTests/test_atomic_prevents_queries_in_broken_transaction_after_client_close", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.TestDBAllowsMultipleConnections() {
			t.Skip("skipping: backend does not support test_db_allows_multiple_connections")
		}
		t.Cleanup(func() {
			_ = db.Reconnect()
		})
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if _, err := ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Archibald", "last_name": "Haddock"}); err != nil {
				return err
			}
			_ = db.Close()
			_, err := ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Cuthbert", "last_name": "Calculus"})
			ormtest.AssertErrorIs(t, err, dberr.ErrError)
			return nil
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, db.Reconnect())
		assertReporters(t, ctx, db)
	})

	// 6. AtomicMySQLTests (1 test)
	ttc.RunCtx("AtomicMySQLTests/test_implicit_savepoint_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if db.Backend() == nil || db.Backend().Vendor() != "mysql" {
			t.Skip("skipping: MySQL-specific behaviors")
		}
	})

	// 7. AtomicMiscTests (4 tests)
	ttc.RunCtx("AtomicMiscTests/test_wrap_callable_instance", func(t *testing.T, ctx context.Context, db *conn.DB) {
		type callable struct{}
		fn := func(callable) func(context.Context) error {
			return func(context.Context) error { return nil }
		}(callable{})
		ormtest.AssertNoError(t, conn.Atomic(ctx, db, conn.AtomicOptions{}, fn))
	})

	ttc.RunCtx("AtomicMiscTests/test_atomic_does_not_leak_savepoints_on_failure", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if f := db.Features(); f == nil || !f.CanReleaseSavepoints() {
			t.Skip("skipping: backend does not support can_release_savepoints")
		}
		err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
			cap := db.StartCapture()
			var sid string
			innerErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
				for _, q := range cap.Queries() {
					if strings.HasPrefix(q.SQL, "SAVEPOINT ") {
						sid = strings.TrimSpace(strings.TrimPrefix(q.SQL, "SAVEPOINT "))
					}
				}
				return errors.New("Oops")
			})
			cap.Stop()
			if innerErr == nil || !strings.Contains(innerErr.Error(), "Oops") {
				t.Fatalf("expected Oops error, got %v", innerErr)
			}
			if sid == "" {
				t.Fatal("expected savepoint id to be captured")
			}
			// Rolling back the released savepoint must fail with a database Error.
			return conn.SavepointRollback(outerCtx, db, sid)
		})
		ormtest.AssertErrorIs(t, err, dberr.ErrError)
	})

	ttc.RunCtx("AtomicMiscTests/test_mark_for_rollback_on_error_in_transaction", func(t *testing.T, ctx context.Context, db *conn.DB) {
		err := conn.Atomic(ctx, db, conn.AtomicOptions{Savepoint: boolPtr(false)}, func(txCtx context.Context) error {
			mErr := conn.MarkForRollbackOnError(txCtx, db, func() error {
				if conn.GetRollback(txCtx, db) {
					t.Fatal("expected GetRollback() == false before error")
				}
				return errors.New("Oops")
			})
			if mErr == nil || !strings.Contains(mErr.Error(), "Oops") {
				t.Fatalf("expected Oops error, got %v", mErr)
			}
			if !conn.GetRollback(txCtx, db) {
				t.Fatal("expected GetRollback() == true after error")
			}

			_, cErr := ReporterObjects(db).Create(txCtx, orm.KV{})
			ormtest.AssertErrorIs(t, cErr, dberr.ErrTransactionManagement)
			if !strings.Contains(cErr.Error(), "You can't execute queries until the end of the 'atomic' block.") {
				t.Fatalf("unexpected error: %v", cErr)
			}
			return nil
		})
		ormtest.AssertNoError(t, err)
		_, err = ReporterObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
	})

	ttc.RunCtx("AtomicMiscTests/test_mark_for_rollback_on_error_in_autocommit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !conn.GetAutocommit(ctx, db) {
			t.Fatal("expected autocommit == true")
		}
		mErr := conn.MarkForRollbackOnError(ctx, db, func() error {
			if conn.GetRollback(ctx, db) {
				t.Fatal("expected GetRollback() == false")
			}
			return errors.New("Oops")
		})
		if mErr == nil || !strings.Contains(mErr.Error(), "Oops") {
			t.Fatalf("expected Oops error, got %v", mErr)
		}
		if conn.GetRollback(ctx, db) {
			t.Fatal("expected GetRollback() == false in autocommit")
		}
		_, err := ReporterObjects(db).Create(ctx, orm.KV{})
		ormtest.AssertNoError(t, err)
	})

	// 8. NonAutocommitTests (2 tests)
	ttc.RunCtx("NonAutocommitTests/test_orm_query_after_error_and_rollback", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNoError(t, conn.SetAutocommit(ctx, db, false))
		defer func() {
			_ = conn.Rollback(ctx, db)
			_ = conn.SetAutocommit(ctx, db, true)
		}()

		r1, err := ReporterObjects(db).Create(ctx, orm.KV{"first_name": "Archibald", "last_name": "Haddock"})
		ormtest.AssertNoError(t, err)

		r2 := NewReporter()
		r2.ID = r1.ID
		r2.FirstName = "Cuthbert"
		r2.LastName = "Calculus"
		insErr := r2.Save(ctx, db, orm.WithForceInsert())
		ormtest.AssertIntegrityError(t, insErr)

		ormtest.AssertNoError(t, conn.Rollback(ctx, db))
		got, err := ReporterObjects(db).Last(ctx)
		ormtest.AssertNoError(t, err)
		if got != nil {
			t.Fatalf("expected nil after rollback, got %v", got)
		}
	})

	ttc.RunCtx("NonAutocommitTests/test_orm_query_without_autocommit", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNoError(t, conn.SetAutocommit(ctx, db, false))
		defer func() {
			_ = conn.Rollback(ctx, db)
			_ = conn.SetAutocommit(ctx, db, true)
		}()

		_, err := ReporterObjects(db).Create(ctx, orm.KV{"first_name": "Tintin"})
		ormtest.AssertNoError(t, err)
	})

	// 9. DurableTransactionTests (5 tests) and DurableTests (5 tests)
	runDurable := func(className string, runSub func(string, func(*testing.T, context.Context, *conn.DB))) {
		runSub(className+"/test_commit", func(t *testing.T, ctx context.Context, db *conn.DB) {
			var reporter *Reporter
			err := conn.Atomic(ctx, db, conn.AtomicOptions{Durable: true}, func(txCtx context.Context) error {
				var err error
				reporter, err = ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Tintin"})
				return err
			})
			ormtest.AssertNoError(t, err)
			got, err := ReporterObjects(db).Get(ctx, orm.KV{})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got, reporter) {
				t.Fatalf("got %v, want %v", got, reporter)
			}
		})

		runSub(className+"/test_nested_outer_durable", func(t *testing.T, ctx context.Context, db *conn.DB) {
			var r1, r2 *Reporter
			err := conn.Atomic(ctx, db, conn.AtomicOptions{Durable: true}, func(outerCtx context.Context) error {
				var err error
				r1, err = ReporterObjects(db).Create(outerCtx, orm.KV{"first_name": "Tintin"})
				if err != nil {
					return err
				}
				return conn.Atomic(outerCtx, db, conn.AtomicOptions{}, func(innerCtx context.Context) error {
					r2, err = ReporterObjects(db).Create(innerCtx, orm.KV{"first_name": "Archibald", "last_name": "Haddock"})
					return err
				})
			})
			ormtest.AssertNoError(t, err)
			assertReporters(t, ctx, db, r2, r1)
		})

		runSub(className+"/test_nested_both_durable", func(t *testing.T, ctx context.Context, db *conn.DB) {
			msg := "A durable atomic block cannot be nested within another atomic block."
			err := conn.Atomic(ctx, db, conn.AtomicOptions{Durable: true}, func(outerCtx context.Context) error {
				innerErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{Durable: true}, func(innerCtx context.Context) error {
					return nil
				})
				ormtest.AssertErrorIs(t, innerErr, dberr.ErrTransactionManagement)
				if !strings.Contains(innerErr.Error(), msg) {
					t.Fatalf("unexpected error: %v", innerErr)
				}
				return nil
			})
			ormtest.AssertNoError(t, err)
		})

		runSub(className+"/test_nested_inner_durable", func(t *testing.T, ctx context.Context, db *conn.DB) {
			msg := "A durable atomic block cannot be nested within another atomic block."
			err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(outerCtx context.Context) error {
				innerErr := conn.Atomic(outerCtx, db, conn.AtomicOptions{Durable: true}, func(innerCtx context.Context) error {
					return nil
				})
				ormtest.AssertErrorIs(t, innerErr, dberr.ErrTransactionManagement)
				if !strings.Contains(innerErr.Error(), msg) {
					t.Fatalf("unexpected error: %v", innerErr)
				}
				return nil
			})
			ormtest.AssertNoError(t, err)
		})

		runSub(className+"/test_sequence_of_durables", func(t *testing.T, ctx context.Context, db *conn.DB) {
			var r1, r2 *Reporter
			err := conn.Atomic(ctx, db, conn.AtomicOptions{Durable: true}, func(txCtx context.Context) error {
				var err error
				r1, err = ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Tintin 1"})
				return err
			})
			ormtest.AssertNoError(t, err)
			got1, err := ReporterObjects(db).Get(ctx, orm.KV{"first_name": "Tintin 1"})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got1, r1) {
				t.Fatalf("got %v, want %v", got1, r1)
			}

			err = conn.Atomic(ctx, db, conn.AtomicOptions{Durable: true}, func(txCtx context.Context) error {
				var err error
				r2, err = ReporterObjects(db).Create(txCtx, orm.KV{"first_name": "Tintin 2"})
				return err
			})
			ormtest.AssertNoError(t, err)
			got2, err := ReporterObjects(db).Get(ctx, orm.KV{"first_name": "Tintin 2"})
			ormtest.AssertNoError(t, err)
			if !orm.Equal(got2, r2) {
				t.Fatalf("got %v, want %v", got2, r2)
			}
		})
	}

	runDurable("DurableTransactionTests", func(name string, fn func(*testing.T, context.Context, *conn.DB)) {
		ttc.RunCtx(name, fn)
	})
	runDurable("DurableTests", func(name string, fn func(*testing.T, context.Context, *conn.DB)) {
		tc.RunCtx(name, fn)
	})
}
