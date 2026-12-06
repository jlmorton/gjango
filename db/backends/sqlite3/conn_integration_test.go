package sqlite3_test

import (
	"context"
	"errors"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/backends/sqlite3"
	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
)

func TestConnSQLiteAtomicSavepointsOnCommitAndCapture(t *testing.T) {
	ctx := context.Background()
	db, err := conn.Open(conn.DefaultAlias, sqlite3.New(), ":memory:")
	if err != nil {
		t.Fatalf("conn.Open failed: %v", err)
	}
	defer db.Close()

	if _, err := db.ExecContext(ctx, `CREATE TABLE items (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT UNIQUE NOT NULL)`); err != nil {
		t.Fatalf("create table failed: %v", err)
	}

	var committedEvents []string
	queries, err := conn.CaptureQueries(ctx, db, func(capCtx context.Context) error {
		return conn.Atomic(capCtx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			conn.OnCommit(txCtx, db, func() {
				committedEvents = append(committedEvents, "outer")
			})
			if _, err := db.ExecContext(txCtx, `INSERT INTO items (name) VALUES (?)`, "alpha"); err != nil {
				return err
			}

			// Inner savepoint rolls back on duplicate constraint violation.
			innerErr := conn.Atomic(txCtx, db, conn.AtomicOptions{}, func(spCtx context.Context) error {
				conn.OnCommit(spCtx, db, func() {
					committedEvents = append(committedEvents, "rolled_back_sp")
				})
				if _, err := db.ExecContext(spCtx, `INSERT INTO items (name) VALUES (?)`, "beta"); err != nil {
					return err
				}
				_, err := db.ExecContext(spCtx, `INSERT INTO items (name) VALUES (?)`, "alpha")
				return err
			})
			if !errors.Is(innerErr, dberr.ErrIntegrity) {
				t.Fatalf("expected IntegrityError on duplicate insert, got %v", innerErr)
			}

			// Outer atomic block continues and registers another OnCommit hook.
			conn.OnCommit(txCtx, db, func() {
				committedEvents = append(committedEvents, "outer_after_sp")
			})
			_, err := db.ExecContext(txCtx, `INSERT INTO items (name) VALUES (?)`, "gamma")
			return err
		})
	})
	if err != nil {
		t.Fatalf("outer Atomic failed: %v", err)
	}

	if len(committedEvents) != 2 || committedEvents[0] != "outer" || committedEvents[1] != "outer_after_sp" {
		t.Fatalf("unexpected OnCommit events: %v", committedEvents)
	}

	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items`).Scan(&count); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 committed rows (alpha, gamma), got %d", count)
	}

	if len(queries) < 6 {
		t.Fatalf("expected captured BEGIN/INSERT/SAVEPOINT/ROLLBACK/COMMIT queries, got %d", len(queries))
	}
}
