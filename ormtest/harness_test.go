package ormtest_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

type Author struct {
	orm.BaseModel
	ID   int64
	Name string
	Slug string
}

type Book struct {
	orm.BaseModel
	ID       int64
	Title    string
	AuthorID int64
}

func newTestModels() (*orm.Registry, *orm.ModelMeta, *orm.ModelMeta) {
	var authorMeta, bookMeta *orm.ModelMeta

	authorMeta = &orm.ModelMeta{
		AppLabel:   "library",
		ObjectName: "Author",
		ModelName:  "author",
		DBTable:    "library_author",
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("name", orm.WithMaxLength(100)),
			orm.NewCharField("slug", orm.WithMaxLength(100), orm.WithUnique()),
		},
		New: func() orm.Model { return &Author{} },
	}

	bookMeta = &orm.ModelMeta{
		AppLabel:   "library",
		ObjectName: "Book",
		ModelName:  "book",
		DBTable:    "library_book",
		Ordering:   []string{"id"},
		LocalFields: []orm.Field{
			orm.NewAutoField("id"),
			orm.NewCharField("title", orm.WithMaxLength(150)),
			orm.NewForeignKey("author", "library.Author", orm.WithOnDelete(types.CASCADE), orm.WithRelatedName("books")),
		},
		New: func() orm.Model { return &Book{} },
	}

	reg := orm.NewRegistry()
	if err := reg.Register(authorMeta, bookMeta); err != nil {
		panic(err)
	}
	return reg, authorMeta, bookMeta
}

func (a *Author) ModelMeta() *orm.ModelMeta { return globalAuthorMeta }

var globalAuthorMeta, globalBookMeta *orm.ModelMeta

func init() {
	_, globalAuthorMeta, globalBookMeta = newTestModels()
}
func (a *Author) PK() any                   { return a.ID }
func (a *Author) SetPK(val any) error       { return a.SetFieldValue("id", val) }
func (a *Author) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return a.ID, nil
	case "name":
		return a.Name, nil
	case "slug":
		return a.Slug, nil
	default:
		return nil, dberr.NewFieldDoesNotExistError("Author", attname, "", nil)
	}
}
func (a *Author) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if val == nil {
			a.ID = 0
		} else {
			a.ID = toInt64(val)
		}
		return nil
	case "name":
		if val == nil {
			a.Name = ""
		} else {
			a.Name = fmt.Sprint(val)
		}
		return nil
	case "slug":
		if val == nil {
			a.Slug = ""
		} else {
			a.Slug = fmt.Sprint(val)
		}
		return nil
	default:
		return dberr.NewFieldDoesNotExistError("Author", attname, "", nil)
	}
}

func (b *Book) ModelMeta() *orm.ModelMeta { return globalBookMeta }
func (b *Book) PK() any                   { return b.ID }
func (b *Book) SetPK(val any) error       { return b.SetFieldValue("id", val) }
func (b *Book) GetFieldValue(attname string) (any, error) {
	switch attname {
	case "id":
		return b.ID, nil
	case "title":
		return b.Title, nil
	case "author_id":
		return b.AuthorID, nil
	default:
		return nil, dberr.NewFieldDoesNotExistError("Book", attname, "", nil)
	}
}
func (b *Book) SetFieldValue(attname string, val any) error {
	switch attname {
	case "id":
		if val == nil {
			b.ID = 0
		} else {
			b.ID = toInt64(val)
		}
		return nil
	case "title":
		if val == nil {
			b.Title = ""
		} else {
			b.Title = fmt.Sprint(val)
		}
		return nil
	case "author_id":
		if val == nil {
			b.AuthorID = 0
		} else {
			b.AuthorID = toInt64(val)
		}
		return nil
	default:
		return dberr.NewFieldDoesNotExistError("Book", attname, "", nil)
	}
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case int32:
		return int64(x)
	default:
		return 0
	}
}

func newIsolatedRegistry(t *testing.T) (*orm.Registry, *orm.ModelMeta, *orm.ModelMeta) {
	t.Helper()
	reg := orm.NewRegistry()
	if err := reg.Register(globalAuthorMeta, globalBookMeta); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	return reg, globalAuthorMeta, globalBookMeta
}

// spyTB intercepts testing.TB failures in a goroutine so assertion failure messages
// can be tested without failing the enclosing test.
type spyTB struct {
	testing.TB
	failed bool
	msgs   []string
}

func (s *spyTB) Helper() {}
func (s *spyTB) Failed() bool {
	return s.failed
}
func (s *spyTB) Fail() {
	s.failed = true
}
func (s *spyTB) FailNow() {
	s.failed = true
	runtime.Goexit()
}
func (s *spyTB) Error(args ...any) {
	s.failed = true
	s.msgs = append(s.msgs, fmt.Sprint(args...))
}
func (s *spyTB) Errorf(format string, args ...any) {
	s.failed = true
	s.msgs = append(s.msgs, fmt.Sprintf(format, args...))
}
func (s *spyTB) Fatal(args ...any) {
	s.failed = true
	s.msgs = append(s.msgs, fmt.Sprint(args...))
	runtime.Goexit()
}
func (s *spyTB) Fatalf(format string, args ...any) {
	s.failed = true
	s.msgs = append(s.msgs, fmt.Sprintf(format, args...))
	runtime.Goexit()
}

func runWithSpy(t *testing.T, fn func(tb testing.TB)) *spyTB {
	t.Helper()
	spy := &spyTB{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(spy)
	}()
	<-done
	return spy
}

func TestTestCaseRollbackIsolationAndAtomicSavepoints(t *testing.T) {
	reg, authorMeta, bookMeta := newIsolatedRegistry(t)
	tc := ormtest.NewTestCase(t, reg)

	// Shared setup before tc.Run (analogous to Django's setUpTestData) persists across subtests.
	seedAuthor, err := orm.Objects[*Author](tc.DB(), authorMeta).Create(tc.Ctx(), orm.KV{
		"name": "Seed Author",
		"slug": "seed-author",
	})
	ormtest.AssertNoError(t, err)

	var onCommitRan bool

	tc.Run("subtest 1 mutates via savepoints and rolls back on exit", func(t *testing.T, db *conn.DB) {
		ctx := tc.Ctx()
		authors := orm.Objects[*Author](db, authorMeta)
		books := orm.Objects[*Book](db, bookMeta)

		if !conn.InAtomicBlock(ctx, db) {
			t.Fatal("expected TestCase subtest to run inside an active atomic block")
		}

		// First-level Durable: true Atomic block is permitted inside TestCase.
		err := conn.Atomic(ctx, db, conn.AtomicOptions{Durable: true}, func(txCtx context.Context) error {
			conn.OnCommit(txCtx, db, func() {
				onCommitRan = true
			})
			a, err := authors.Create(txCtx, orm.KV{"name": "Ada", "slug": "ada"})
			if err != nil {
				return err
			}
			_, err = books.Create(txCtx, orm.KV{"title": "Notes", "author": a})
			if err != nil {
				return err
			}
			// Nested Durable: true inside non-TestCase Atomic block must fail.
			nestedErr := conn.Atomic(txCtx, db, conn.AtomicOptions{Durable: true}, func(context.Context) error {
				return nil
			})
			ormtest.AssertErrorIs(t, nestedErr, dberr.ErrTransactionManagement)
			return nil
		})
		ormtest.AssertNoError(t, err)

		// Savepoint rollback on error preserves outer subtest transaction work.
		sentinel := errors.New("savepoint abort")
		spErr := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			if _, err := authors.Create(txCtx, orm.KV{"name": "Rolled Back", "slug": "rolled-back"}); err != nil {
				return err
			}
			return sentinel
		})
		ormtest.AssertErrorIs(t, spErr, sentinel)

		cnt, err := authors.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected 2 authors in subtest 1 (seed + Ada), got %d", cnt)
		}
	})

	if onCommitRan {
		t.Fatal("expected OnCommit callback queued inside TestCase to NOT run when test transaction rolls back")
	}

	tc.Run("subtest 2 sees only pre-subtest seed data", func(t *testing.T, db *conn.DB) {
		ctx := tc.Ctx()
		authors := orm.Objects[*Author](db, authorMeta)
		books := orm.Objects[*Book](db, bookMeta)

		ormtest.AssertQuerySetEqual(t, ctx, authors.OrderBy("id"), []any{seedAuthor})
		cntBooks, err := books.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cntBooks != 0 {
			t.Fatalf("expected 0 books after subtest 1 rollback, got %d", cntBooks)
		}
	})
}

func TestRunTestCaseHelper(t *testing.T) {
	reg, authorMeta, _ := newIsolatedRegistry(t)
	ormtest.RunTestCase(t, reg, func(t *testing.T, ctx context.Context, db *conn.DB) {
		if !conn.InAtomicBlock(ctx, db) {
			t.Fatal("expected active test transaction inside RunTestCase")
		}
		a, err := orm.Objects[*Author](db, authorMeta).Create(ctx, orm.KV{"name": "Grace", "slug": "grace"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertQuerySetEqual(t, ctx, orm.Objects[*Author](db, authorMeta).All(), []any{a})
	})
}

func TestTransactionTestCaseCleanupAndOnCommit(t *testing.T) {
	reg, authorMeta, bookMeta := newIsolatedRegistry(t)
	ttc := ormtest.NewTransactionTestCase(t, reg)

	ttc.Run("real autocommit, Atomic commit/rollback, OnCommit, and manual tx", func(t *testing.T, db *conn.DB) {
		ctx := ttc.Ctx()
		authors := orm.Objects[*Author](db, authorMeta)
		books := orm.Objects[*Book](db, bookMeta)

		if !conn.GetAutocommit(ctx, db) {
			t.Fatal("expected TransactionTestCase to start in autocommit mode")
		}
		if conn.InAtomicBlock(ctx, db) {
			t.Fatal("expected TransactionTestCase to NOT start inside an atomic block")
		}

		// Real Atomic commit triggers OnCommit.
		var committed []string
		err := conn.Atomic(ctx, db, conn.AtomicOptions{Durable: true}, func(txCtx context.Context) error {
			conn.OnCommit(txCtx, db, func() {
				committed = append(committed, "ok")
			})
			a, err := authors.Create(txCtx, orm.KV{"name": "Donald", "slug": "donald"})
			if err != nil {
				return err
			}
			_, err = books.Create(txCtx, orm.KV{"title": "TAOCP", "author": a})
			return err
		})
		ormtest.AssertNoError(t, err)
		ormtest.AssertValuesEqual(t, committed, []string{"ok"})

		// Rolled-back Atomic discards OnCommit.
		var rolledBackRan bool
		rbErr := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			conn.OnCommit(txCtx, db, func() {
				rolledBackRan = true
			})
			_, err := authors.Create(txCtx, orm.KV{"name": "Temp", "slug": "temp"})
			if err != nil {
				return err
			}
			return errors.New("abort")
		})
		if rbErr == nil {
			t.Fatal("expected error from aborted Atomic")
		}
		if rolledBackRan {
			t.Fatal("expected rolled-back OnCommit not to execute")
		}

		// Manual transaction commit + rollback.
		ormtest.AssertNoError(t, conn.SetAutocommit(ctx, db, false))
		_, err = authors.Create(ctx, orm.KV{"name": "Manual", "slug": "manual"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, conn.Commit(ctx, db))
		_, err = authors.Create(ctx, orm.KV{"name": "ManualUncommitted", "slug": "manual-uncommitted"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, conn.Rollback(ctx, db))
		ormtest.AssertNoError(t, conn.SetAutocommit(ctx, db, true))

		cnt, err := authors.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("expected 2 committed authors, got %d", cnt)
		}
	})

	ttc.Run("subtest 2 starts flushed with reset autoincrement and leaves dangling manual tx", func(t *testing.T, db *conn.DB) {
		ctx := ttc.Ctx()
		authors := orm.Objects[*Author](db, authorMeta)

		cnt, err := authors.Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected 0 authors after TransactionTestCase flush, got %d", cnt)
		}

		// Autoincrement PK should restart at 1 after table recreate.
		first, err := authors.Create(ctx, orm.KV{"name": "Fresh", "slug": "fresh"})
		ormtest.AssertNoError(t, err)
		if first.ID != 1 {
			t.Fatalf("expected reset autoincrement ID 1, got %d", first.ID)
		}

		// Leave a dangling manual transaction open to verify cleanup restores autocommit.
		ormtest.AssertNoError(t, conn.SetAutocommit(ctx, db, false))
		_, err = authors.Create(ctx, orm.KV{"name": "Dangling", "slug": "dangling"})
		ormtest.AssertNoError(t, err)
	})

	ttc.Run("subtest 3 sees clean autocommit mode after dangling manual tx cleanup", func(t *testing.T, db *conn.DB) {
		ctx := ttc.Ctx()
		if !conn.GetAutocommit(ctx, db) {
			t.Fatal("expected cleanup to restore autocommit mode")
		}
		cnt, err := orm.Objects[*Author](db, authorMeta).Count(ctx)
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected 0 authors after cleanup, got %d", cnt)
		}
	})
}

func TestSuiteSharingAndConfigOptions(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{globalAuthorMeta, globalBookMeta},
	})

	if suite.DB() == nil || suite.Connections() == nil || suite.Registry() == nil {
		t.Fatal("expected Suite DB, Connections, and Registry to be non-nil")
	}
	defDB, err := suite.Connections().Default()
	ormtest.AssertNoError(t, err)
	if defDB != suite.DB() {
		t.Fatal("expected Connections.Default() to return Suite.DB()")
	}

	suite.RunTestCase("suite TestCase 1", func(t *testing.T, tc *ormtest.TestCase) {
		_, err := orm.Objects[*Author](tc.DB(), globalAuthorMeta).Create(tc.Ctx(), orm.KV{
			"name": "SuiteAuthor",
			"slug": "suite-author",
		})
		ormtest.AssertNoError(t, err)
	})

	suite.RunTransactionTestCase("suite TransactionTestCase 1", func(t *testing.T, ttc *ormtest.TransactionTestCase) {
		cnt, err := orm.Objects[*Author](ttc.DB(), globalAuthorMeta).Count(ttc.Ctx())
		ormtest.AssertNoError(t, err)
		if cnt != 0 {
			t.Fatalf("expected 0 authors after suite TestCase rollback, got %d", cnt)
		}
	})
}

func TestQueryCaptureAndAssertNumQueries(t *testing.T) {
	reg, authorMeta, bookMeta := newIsolatedRegistry(t)
	ormtest.RunTestCase(t, reg, func(t *testing.T, ctx context.Context, db *conn.DB) {
		authors := orm.Objects[*Author](db, authorMeta)
		books := orm.Objects[*Book](db, bookMeta)

		a1, err := authors.Create(ctx, orm.KV{"name": "Author 1", "slug": "author-1"})
		ormtest.AssertNoError(t, err)
		_, err = books.Create(ctx, orm.KV{"title": "Book 1", "author": a1})
		ormtest.AssertNoError(t, err)

		// CaptureQueries
		queries := ormtest.CaptureQueries(t, db, func() {
			_, fetchErr := books.SelectRelated("author").Fetch(ctx)
			ormtest.AssertNoError(t, fetchErr)
		})
		if len(queries) != 1 {
			t.Fatalf("expected 1 captured query, got %d", len(queries))
		}
		if !strings.Contains(queries[0].SQL, "JOIN") {
			t.Fatalf("expected SelectRelated query to contain JOIN, got %s", queries[0].SQL)
		}

		// AssertNumQueries passing
		ormtest.AssertNumQueries(t, db, 1, func() {
			cnt, countErr := authors.Count(ctx)
			ormtest.AssertNoError(t, countErr)
			if cnt != 1 {
				t.Fatalf("expected 1 author, got %d", cnt)
			}
		})

		// AssertNumQueriesCtx passing
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(c context.Context) error {
			if _, err := authors.Fetch(c); err != nil {
				return err
			}
			_, err := books.Fetch(c)
			return err
		})

		// AssertNumQueries failure prints SQL query list clearly.
		spy := runWithSpy(t, func(tb testing.TB) {
			ormtest.AssertNumQueries(tb, db, 5, func() {
				_, _ = authors.Count(ctx)
			})
		})
		if !spy.failed {
			t.Fatal("expected AssertNumQueries mismatch to fail")
		}
		msg := strings.Join(spy.msgs, "\n")
		if !strings.Contains(msg, "got 1 queries, expected 5") || !strings.Contains(msg, "SELECT COUNT") {
			t.Fatalf("expected clear SQL query list in failure message, got:\n%s", msg)
		}

		// AssertNumQueriesCtx callback error fails with error & executed queries.
		boom := errors.New("query callback boom")
		spyErr := runWithSpy(t, func(tb testing.TB) {
			ormtest.AssertNumQueriesCtx(tb, ctx, db, 1, func(c context.Context) error {
				_, _ = authors.Count(c)
				return boom
			})
		})
		if !spyErr.failed || !strings.Contains(strings.Join(spyErr.msgs, "\n"), "query callback boom") {
			t.Fatalf("expected callback error in AssertNumQueriesCtx failure, got: %v", spyErr.msgs)
		}
	})
}

func TestAssertionHelpers(t *testing.T) {
	reg, authorMeta, _ := newIsolatedRegistry(t)
	ormtest.RunTestCase(t, reg, func(t *testing.T, ctx context.Context, db *conn.DB) {
		authors := orm.Objects[*Author](db, authorMeta)

		a1, err := authors.Create(ctx, orm.KV{"name": "Babbage", "slug": "babbage"})
		ormtest.AssertNoError(t, err)
		a2, err := authors.Create(ctx, orm.KV{"name": "Lovelace", "slug": "lovelace"})
		ormtest.AssertNoError(t, err)

		// AssertQuerySetEqual ordered & unordered
		ormtest.AssertQuerySetEqual(t, ctx, authors.OrderBy("id"), []any{a1, a2})
		ormtest.AssertQuerySetEqual(t, ctx, authors.All(), []any{a2, a1}, false)

		// AssertQuerySetEqualTransform
		ormtest.AssertQuerySetEqualTransform(t, ctx, authors.OrderBy("name"), []string{"Babbage", "Lovelace"}, func(a *Author) string {
			return a.Name
		})

		// AssertModelsEqual & AssertValuesEqual
		ormtest.AssertModelsEqual(t, []*Author{a1, a2}, []*Author{a2, a1}, false)
		ormtest.AssertValuesEqual(t, []string{"x", "y"}, []string{"x", "y"})

		// Unordered queryset with >1 expected value in ordered mode must fail.
		spyUnordered := runWithSpy(t, func(tb testing.TB) {
			ormtest.AssertQuerySetEqual(tb, ctx, authors.All(), []any{a1, a2})
		})
		if !spyUnordered.failed || !strings.Contains(strings.Join(spyUnordered.msgs, "\n"), "non-ordered queryset") {
			t.Fatalf("expected non-ordered queryset error, got: %v", spyUnordered.msgs)
		}

		// AssertDoesNotExist
		_, err = authors.Get(ctx, orm.KV{"slug": "missing"})
		ormtest.AssertDoesNotExist(t, err)

		// AssertMultipleObjectsReturned
		_, err = authors.Get(ctx)
		ormtest.AssertMultipleObjectsReturned(t, err)

		// AssertIntegrityError (duplicate unique slug)
		_, err = authors.Create(ctx, orm.KV{"name": "Dup", "slug": "babbage"})
		ormtest.AssertIntegrityError(t, err)

		// AssertErrorIs & AssertNoError failure checks
		spyNoErr := runWithSpy(t, func(tb testing.TB) {
			ormtest.AssertNoError(tb, errors.New("boom"))
		})
		if !spyNoErr.failed {
			t.Fatal("expected AssertNoError to fail on non-nil error")
		}

		spyErrIs := runWithSpy(t, func(tb testing.TB) {
			ormtest.AssertErrorIs(tb, errors.New("other"), dberr.ErrIntegrity)
		})
		if !spyErrIs.failed {
			t.Fatal("expected AssertErrorIs to fail on mismatched error")
		}
	})
}

func TestOpenTestDBUnknownBackendEnv(t *testing.T) {
	t.Setenv(ormtest.EnvBackend, "nonexistent_vendor")
	_, err := ormtest.OpenTestDB()
	if err == nil || !strings.Contains(err.Error(), "unknown backend") {
		t.Fatalf("expected unknown backend error, got %v", err)
	}
}

func TestMultiDBSuiteIsolation(t *testing.T) {
	reg, authorMeta, _ := newIsolatedRegistry(t)
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry:  reg,
		Databases: []string{"default", "other"},
	})
	if suite.OtherDB() == nil {
		t.Fatal("expected OtherDB to be initialized")
	}
	if !suite.Connections().Has("default") || !suite.Connections().Has("other") {
		t.Fatalf("expected both default and other in Connections, got %v", suite.Connections().Aliases())
	}

	suite.RunTestCase("create_on_other_isolated", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		_, err := orm.Objects[*Author](tc.DB(), authorMeta).Create(ctx, orm.KV{"name": "Def", "slug": "def"})
		ormtest.AssertNoError(t, err)
		_, err = orm.Objects[*Author](tc.OtherDB(), authorMeta).Create(ctx, orm.KV{"name": "Oth", "slug": "oth"})
		ormtest.AssertNoError(t, err)

		defCnt, err := orm.Objects[*Author](tc.DB(), authorMeta).Count(ctx)
		ormtest.AssertNoError(t, err)
		othCnt, err := orm.Objects[*Author](tc.OtherDB(), authorMeta).Count(ctx)
		ormtest.AssertNoError(t, err)
		if defCnt != 1 || othCnt != 1 {
			t.Fatalf("expected 1 on each DB, got default=%d other=%d", defCnt, othCnt)
		}
	})

	suite.RunTestCase("verify_rolled_back", func(t *testing.T, tc *ormtest.TestCase) {
		ctx := tc.Ctx()
		defCnt, err := orm.Objects[*Author](tc.DB(), authorMeta).Count(ctx)
		ormtest.AssertNoError(t, err)
		othCnt, err := orm.Objects[*Author](tc.OtherDB(), authorMeta).Count(ctx)
		ormtest.AssertNoError(t, err)
		if defCnt != 0 || othCnt != 0 {
			t.Fatalf("expected 0 on both DBs after rollback, got default=%d other=%d", defCnt, othCnt)
		}
	})
}
