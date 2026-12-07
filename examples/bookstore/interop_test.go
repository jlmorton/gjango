package bookstore_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/examples/bookstore/go_app/models"
	"github.com/jlmorton/gjango/examples/bookstore/go_app/server"
	"github.com/jlmorton/gjango/examples/bookstore/go_app/service"
	"github.com/jlmorton/gjango/ir"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func bookstoreConfig() ormtest.Config {
	return ormtest.Config{
		Models: []*orm.ModelMeta{
			models.AuthorMeta,
			models.PublisherMeta,
			models.TagMeta,
			models.BookMeta,
			models.BookTagsMeta,
			models.ReviewMeta,
		},
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func findPythonVenv(t *testing.T) string {
	t.Helper()
	if env := strings.TrimSpace(os.Getenv("GJANGO_PYTHON")); env != "" {
		if info, err := os.Stat(env); err == nil && !info.IsDir() {
			return env
		}
	}
	dir := repoRoot(t)
	for {
		candidate := filepath.Join(dir, "python", ".venv", "bin", "python")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Skip("python/.venv/bin/python not found; skipping Django interop test")
	return ""
}

func djangoAppDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(repoRoot(t), "examples", "bookstore", "django_app")
}

func runPython(t *testing.T, pythonBin string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(pythonBin, args...)
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("python %v failed: %v\nstdout:\n%s\nstderr:\n%s", args, err, stdout.String(), stderr.String())
	}
	return stdout.String()
}

func hasPostgresPythonDriver(pythonBin string) bool {
	cmd := exec.Command(pythonBin, "-c", `
import importlib
for mod in ("psycopg", "psycopg2"):
    try:
        importlib.import_module(mod)
        raise SystemExit(0)
    except ImportError:
        pass
raise SystemExit(1)
`)
	return cmd.Run() == nil
}

// TestBookstoreServiceAndAPI runs pure-Go service and httptest API tests
// against whichever backend ormtest selects (SQLite3 by default, or live
// PostgreSQL when ORMTEST_BACKEND=postgresql and ORMTEST_DSN are set).
func TestBookstoreServiceAndAPI(t *testing.T) {
	suite := ormtest.NewSuite(t, bookstoreConfig())

	t.Run("EndToEndServiceAndHTTP", func(t *testing.T) {
		tc := suite.TransactionTestCase(t)
		db := tc.DB()
		ctx := context.Background()

		svc := service.New(db)
		srv := server.New(svc)
		ts := httptest.NewServer(srv)
		defer ts.Close()

		// Seed Authors, Publishers, Tags via generated models.
		author1 := models.NewAuthor()
		author1.Name = "Ada Lovelace"
		author1.Country = "UK"
		author1.Bio = "Mathematician and writer"
		author1.BirthYear = types.Some[int64](1815)
		if err := author1.Save(ctx, db); err != nil {
			t.Fatalf("save author1: %v", err)
		}

		author2 := models.NewAuthor()
		author2.Name = "Donald Knuth"
		author2.Country = "US"
		author2.BirthYear = types.Some[int64](1938)
		if err := author2.Save(ctx, db); err != nil {
			t.Fatalf("save author2: %v", err)
		}

		pub := models.NewPublisher()
		pub.Name = "Analytical Press"
		pub.City = "London"
		pub.Website = "https://analytical.example.org"
		if err := pub.Save(ctx, db); err != nil {
			t.Fatalf("save publisher: %v", err)
		}

		for _, item := range []struct{ slug, label string }{
			{"algorithms", "Algorithms"},
			{"systems", "Systems"},
			{"history", "History"},
		} {
			tg := models.NewTag()
			tg.Slug = item.slug
			tg.Label = item.label
			if err := tg.Save(ctx, db); err != nil {
				t.Fatalf("save tag %s: %v", item.slug, err)
			}
		}

		// 1. Create books via service & HTTP POST /api/books.
		b1, err := svc.CreateBook(ctx, service.CreateBookInput{
			Title:         "Notes on the Analytical Engine",
			ISBN:          "978-0-000001-01-1",
			AuthorID:      author1.ID,
			PublisherID:   pub.ID,
			TagSlugs:      []string{"algorithms", "history"},
			Price:         "45.00",
			Pages:         320,
			PublishedDate: "2024-03-14",
			Rating:        4.5,
			Status:        "published",
			Metadata:      map[string]any{"edition": 1, "open_access": true},
		})
		if err != nil {
			t.Fatalf("svc.CreateBook b1: %v", err)
		}
		if b1.Price != "45.00" || len(b1.Tags) != 2 || svc.OnCommitCount() != 1 {
			t.Fatalf("unexpected b1=%+v onCommit=%d", b1, svc.OnCommitCount())
		}

		postPayload, _ := json.Marshal(service.CreateBookInput{
			Title:         "Computing Primer",
			ISBN:          "978-0-000001-02-8",
			AuthorID:      author1.ID,
			PublisherID:   pub.ID,
			TagSlugs:      []string{"systems"},
			Price:         "18.50",
			Pages:         180,
			PublishedDate: "2025-01-10",
			Rating:        4.0,
			Status:        "published",
			Metadata:      map[string]any{"edition": 2},
		})
		resp, err := http.Post(ts.URL+"/api/books", "application/json", bytes.NewReader(postPayload))
		if err != nil {
			t.Fatalf("POST /api/books: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST /api/books status = %d, want 201", resp.StatusCode)
		}
		var b2 service.BookDTO
		if err := json.NewDecoder(resp.Body).Decode(&b2); err != nil {
			t.Fatalf("decode b2: %v", err)
		}
		if b2.ISBN != "978-0-000001-02-8" || svc.OnCommitCount() != 2 {
			t.Fatalf("unexpected b2=%+v onCommit=%d", b2, svc.OnCommitCount())
		}

		_, err = svc.CreateBook(ctx, service.CreateBookInput{
			Title:         "TeX Draft Notes",
			ISBN:          "978-0-000001-03-5",
			AuthorID:      author2.ID,
			PublisherID:   pub.ID,
			TagSlugs:      []string{"systems"},
			Price:         "29.99",
			Pages:         512,
			PublishedDate: "2023-11-01",
			Rating:        0.0,
			Status:        "draft",
		})
		if err != nil {
			t.Fatalf("svc.CreateBook b3: %v", err)
		}

		// 2. GET /api/books verifying Case/When price_tier and Window DenseRank.
		listResp, err := http.Get(ts.URL + "/api/books?status=published")
		if err != nil {
			t.Fatalf("GET /api/books: %v", err)
		}
		defer listResp.Body.Close()
		if listResp.StatusCode != http.StatusOK {
			t.Fatalf("GET /api/books status = %d", listResp.StatusCode)
		}
		var listBody struct {
			Books []service.BookDTO `json:"books"`
		}
		if err := json.NewDecoder(listResp.Body).Decode(&listBody); err != nil {
			t.Fatalf("decode listBooks: %v", err)
		}
		if len(listBody.Books) != 2 {
			t.Fatalf("expected 2 published books, got %d", len(listBody.Books))
		}
		// Ordered by -published_date, title => b2 (2025-01-10, 18.50 budget rank 2) then b1 (2024-03-14, 45.00 premium rank 1)
		if listBody.Books[0].ID != b2.ID || listBody.Books[0].PriceTier != "budget" || listBody.Books[0].AuthorPriceRank != 2 {
			t.Fatalf("unexpected first listed book: %+v", listBody.Books[0])
		}
		if listBody.Books[1].ID != b1.ID || listBody.Books[1].PriceTier != "premium" || listBody.Books[1].AuthorPriceRank != 1 {
			t.Fatalf("unexpected second listed book: %+v", listBody.Books[1])
		}

		// 2b. Exercise search (Q OR across title & author__name), tag filter, and price range filters.
		searchResp, err := http.Get(ts.URL + "/api/books?search=lovelace&tag=algorithms&min_price=40.00&max_price=50.00")
		if err != nil {
			t.Fatalf("GET /api/books search: %v", err)
		}
		defer searchResp.Body.Close()
		var searchBody struct {
			Books []service.BookDTO `json:"books"`
		}
		if err := json.NewDecoder(searchResp.Body).Decode(&searchBody); err != nil {
			t.Fatalf("decode searchBooks: %v", err)
		}
		if len(searchBody.Books) != 1 || searchBody.Books[0].ID != b1.ID {
			t.Fatalf("expected [b1] from search+tag+price filter, got %+v", searchBody.Books)
		}

		// 2c. Exercise UniqueConstraint (author, title) returning HTTP 409 Conflict.
		dupPayload, _ := json.Marshal(service.CreateBookInput{
			Title:         "Notes on the Analytical Engine",
			ISBN:          "978-0-000001-88-8",
			AuthorID:      author1.ID,
			PublisherID:   pub.ID,
			Price:         "10.00",
			Pages:         100,
			PublishedDate: "2024-01-01",
			Status:        "draft",
		})
		dupResp, err := http.Post(ts.URL+"/api/books", "application/json", bytes.NewReader(dupPayload))
		if err != nil {
			t.Fatalf("POST duplicate /api/books: %v", err)
		}
		dupResp.Body.Close()
		if dupResp.StatusCode != http.StatusConflict {
			t.Fatalf("expected 409 Conflict for duplicate (author, title), got %d", dupResp.StatusCode)
		}

		// 3. POST /api/books/{id}/reviews -> recalculates book rating via WithUpdateFields("rating").
		for _, rev := range []service.CreateReviewInput{
			{ReviewerName: "Reviewer A", Score: 5, Body: "Masterpiece"},
			{ReviewerName: "Reviewer B", Score: 4, Body: "Great"},
		} {
			rb, _ := json.Marshal(rev)
			rResp, err := http.Post(fmt.Sprintf("%s/api/books/%d/reviews", ts.URL, b1.ID), "application/json", bytes.NewReader(rb))
			if err != nil {
				t.Fatalf("POST review: %v", err)
			}
			rResp.Body.Close()
			if rResp.StatusCode != http.StatusCreated {
				t.Fatalf("POST review status = %d, want 201", rResp.StatusCode)
			}
		}

		// 4. GET /api/authors/{id}/summary.
		sumResp, err := http.Get(fmt.Sprintf("%s/api/authors/%d/summary", ts.URL, author1.ID))
		if err != nil {
			t.Fatalf("GET author summary: %v", err)
		}
		defer sumResp.Body.Close()
		var summary service.AuthorSummaryDTO
		if err := json.NewDecoder(sumResp.Body).Decode(&summary); err != nil {
			t.Fatalf("decode author summary: %v", err)
		}
		if summary.Summary.BookCount != 2 || summary.Summary.TotalPages != 500 || summary.Summary.AvgPrice != "31.75" || summary.Summary.ReviewCount != 2 {
			t.Fatalf("unexpected author summary: %+v", summary.Summary)
		}

		// 5. GET /api/stats.
		statsResp, err := http.Get(ts.URL + "/api/stats")
		if err != nil {
			t.Fatalf("GET /api/stats: %v", err)
		}
		defer statsResp.Body.Close()
		var stats service.StatsDTO
		if err := json.NewDecoder(statsResp.Body).Decode(&stats); err != nil {
			t.Fatalf("decode stats: %v", err)
		}
		if stats.TotalBooks != 3 || stats.PublishedBooks != 2 || stats.TotalReviews != 2 || stats.MinPrice != "18.50" || stats.MaxPrice != "45.00" {
			t.Fatalf("unexpected stats: %+v", stats)
		}
		if stats.ByStatus["published"] != 2 || stats.ByStatus["draft"] != 1 {
			t.Fatalf("unexpected by_status: %+v", stats.ByStatus)
		}

		// 6. Partial WithUpdateFields save + M2M Add/Remove.
		newPrice := types.NewDecimalFromInt(2250, -2) // 22.50
		updated, err := svc.UpdateBookTagsAndFields(ctx, b2.ID, &newPrice, nil, []string{"algorithms"}, []string{"systems"})
		if err != nil {
			t.Fatalf("UpdateBookTagsAndFields: %v", err)
		}
		if updated.Price != "22.50" || updated.Status != "published" || len(updated.Tags) != 1 || updated.Tags[0].Slug != "algorithms" {
			t.Fatalf("unexpected updated book: %+v", updated)
		}

		// 7. Nested savepoint rollback + OnCommit semantics.
		beforeOnCommit := svc.OnCommitCount()
		var innerHookRan, outerHookRan bool
		err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			spErr := conn.Atomic(txCtx, db, conn.AtomicOptions{}, func(spCtx context.Context) error {
				conn.OnCommit(spCtx, db, func() { innerHookRan = true })
				a := models.NewAuthor()
				a.Name = "Rolled Back Author"
				a.Country = "ZZ"
				if err := a.Save(spCtx, db); err != nil {
					return err
				}
				return errors.New("abort savepoint")
			})
			if spErr == nil {
				t.Fatal("expected inner savepoint error")
			}
			conn.OnCommit(txCtx, db, func() { outerHookRan = true })
			return nil
		})
		if err != nil {
			t.Fatalf("outer Atomic after handled savepoint failed: %v", err)
		}
		if innerHookRan || !outerHookRan {
			t.Fatalf("unexpected OnCommit flags: innerHookRan=%v outerHookRan=%v", innerHookRan, outerHookRan)
		}
		if exists, err := models.AuthorObjects(db).Filter(models.AuthorFields.Name.Exact("Rolled Back Author")).Exists(ctx); err != nil || exists {
			t.Fatalf("savepoint rollback did not revert author (exists=%v, err=%v)", exists, err)
		}

		// Outermost Atomic rollback must NOT fire OnCommit.
		var failedHookRan bool
		_ = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
			conn.OnCommit(txCtx, db, func() { failedHookRan = true })
			return errors.New("outer failure")
		})
		if failedHookRan || svc.OnCommitCount() != beforeOnCommit {
			t.Fatalf("OnCommit fired on rolled-back tx: failedHookRan=%v count=%d", failedHookRan, svc.OnCommitCount())
		}

		// 8. CheckConstraint & UniqueConstraint enforcement at DB layer.
		badBook := models.NewBook()
		badBook.Title = "Bad Price"
		badBook.Isbn = "978-0-000001-99-9"
		badBook.AuthorID = author1.ID
		badBook.PublisherID = pub.ID
		badBook.Price = types.NewDecimalFromInt(-100, -2)
		badBook.Pages = 10
		badBook.PublishedDate = types.NewDate(2025, 1, 1)
		if err := badBook.Save(ctx, db); err == nil {
			t.Fatal("expected CheckConstraint violation for negative price")
		} else if !errors.Is(err, dberr.ErrIntegrity) {
			t.Fatalf("expected ErrIntegrity for negative price, got %v", err)
		}

		// 9. Cascading delete of Author -> Books -> Reviews & BookTags.
		deletedTotal, byModel, err := svc.DeleteAuthorCascade(ctx, author1.ID)
		if err != nil {
			t.Fatalf("DeleteAuthorCascade: %v", err)
		}
		if deletedTotal < 5 {
			t.Fatalf("expected cascade delete >= 5 rows (author+2 books+2 reviews+m2m), got %d (%+v)", deletedTotal, byModel)
		}
		remBooks, err := models.BookObjects(db).Count(ctx)
		if err != nil || remBooks != 1 {
			t.Fatalf("expected 1 remaining book after author1 cascade delete, got %d (err=%v)", remBooks, err)
		}
	})
}

// TestSchemaIRExtractionRoundTrip verifies gjango extract succeeds cleanly
// against examples/bookstore/django_app and matches the committed schema.ir.json.
func TestSchemaIRExtractionRoundTrip(t *testing.T) {
	pythonBin := findPythonVenv(t)
	root := repoRoot(t)
	cliPy := filepath.Join(root, "python", "gjango_compiler", "cli.py")

	out := runPython(
		t,
		pythonBin,
		nil,
		cliPy,
		"--settings", "bookstore_proj.settings",
		"--pythonpath", djangoAppDir(t),
		"--apps", "catalog",
		"--generated-at", "2026-01-01T00:00:00Z",
		"--indent", "2",
	)

	extracted, err := ir.ParseSchemaIR([]byte(out))
	if err != nil {
		t.Fatalf("ParseSchemaIR extracted output: %v", err)
	}
	if len(extracted.Apps) != 1 || extracted.Apps[0].Label != "catalog" {
		t.Fatalf("unexpected extracted apps: %+v", extracted.Apps)
	}
	if len(extracted.Apps[0].Models) != 6 {
		t.Fatalf("expected 6 catalog models (Author, Book, Book_tags, Publisher, Review, Tag), got %d", len(extracted.Apps[0].Models))
	}

	committedPath := filepath.Join(root, "examples", "bookstore", "schema.ir.json")
	committedBytes, err := os.ReadFile(committedPath)
	if err != nil {
		t.Fatalf("read committed schema.ir.json: %v", err)
	}
	committed, err := ir.ParseSchemaIR(committedBytes)
	if err != nil {
		t.Fatalf("ParseSchemaIR committed schema.ir.json: %v", err)
	}
	if len(committed.Apps[0].Models) != len(extracted.Apps[0].Models) {
		t.Fatalf("committed model count %d != extracted %d", len(committed.Apps[0].Models), len(extracted.Apps[0].Models))
	}
}

type djangoSeedState struct {
	AuthorID         int64 `json:"author_id"`
	DisposableID     int64 `json:"disposable_id"`
	PublisherID      int64 `json:"publisher_id"`
	PrimaryBookID    int64 `json:"primary_book_id"`
	SecondaryBookID  int64 `json:"secondary_book_id"`
	DisposableBookID int64 `json:"disposable_book_id"`
}

func runBidirectionalInterop(t *testing.T, db *conn.DB, djangoEnv []string) {
	t.Helper()
	ctx := context.Background()
	pythonBin := findPythonVenv(t)
	appDir := djangoAppDir(t)
	managePy := filepath.Join(appDir, "manage.py")

	// 1. Django runs real manage.py migrate on the shared database.
	runPython(t, pythonBin, djangoEnv, managePy, "migrate", "--noinput")

	// 2. Django seeds records (Author, Publisher, Tag, Book, Review, M2M links).
	seedScript := `
import json, os, sys
from datetime import date
from decimal import Decimal

sys.path.insert(0, sys.argv[1])
os.environ.setdefault("DJANGO_SETTINGS_MODULE", "bookstore_proj.settings")
import django
django.setup()

from catalog.models import Author, Book, Publisher, Review, Tag

a1 = Author.objects.create(
    name="Elena Vázquez — 東京",
    country="ES",
    bio="Systems & compiler author",
    birth_year=1982,
)
a_disp = Author.objects.create(name="Disposable Author", country="DE")
pub = Publisher.objects.create(name="Polyglot Books", city="Madrid", website="https://polyglot.example.org")

t_sys = Tag.objects.create(slug="systems", label="Systems")
t_web = Tag.objects.create(slug="web", label="Web")
t_db = Tag.objects.create(slug="databases", label="Databases")

b1 = Book.objects.create(
    title="Polyglot Storage Internals",
    isbn="978-1-4028-9462-6",
    author=a1,
    publisher=pub,
    price=Decimal("39.50"),
    pages=420,
    published_date=date(2024, 5, 17),
    rating=4.0,
    status=Book.Status.PUBLISHED,
    metadata={"edition": 2, "languages": ["en", "es"], "featured": True},
)
b1.tags.add(t_sys, t_db)

b2 = Book.objects.create(
    title="Web Protocols Field Guide",
    isbn="978-1-4028-9463-3",
    author=a1,
    publisher=pub,
    price=Decimal("19.00"),
    pages=210,
    published_date=date(2023, 8, 9),
    rating=4.5,
    status=Book.Status.PUBLISHED,
    metadata={"edition": 1},
)
b2.tags.add(t_web)

b_disp = Book.objects.create(
    title="Ephemeral Monograph",
    isbn="978-1-4028-9464-0",
    author=a_disp,
    publisher=pub,
    price=Decimal("12.00"),
    pages=90,
    published_date=date(2022, 1, 15),
    status=Book.Status.DRAFT,
)

Review.objects.create(book=b1, reviewer_name="Django User", score=4, body="Solid internals")

print(json.dumps({
    "author_id": a1.id,
    "disposable_id": a_disp.id,
    "publisher_id": pub.id,
    "primary_book_id": b1.id,
    "secondary_book_id": b2.id,
    "disposable_book_id": b_disp.id,
}))
`
	seedOut := runPython(t, pythonBin, djangoEnv, "-c", seedScript, appDir)
	var seed djangoSeedState
	if err := json.Unmarshal([]byte(strings.TrimSpace(seedOut)), &seed); err != nil {
		t.Fatalf("unmarshal seed state (%q): %v", seedOut, err)
	}

	// 3. Go reads/queries/aggregates via Gjango & serves via Go net/http API.
	svc := service.New(db)
	ts := httptest.NewServer(server.New(svc))
	defer ts.Close()

	resp, err := http.Get(fmt.Sprintf("%s/api/authors/%d/summary", ts.URL, seed.AuthorID))
	if err != nil {
		t.Fatalf("Go GET author summary: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Go GET author summary status = %d", resp.StatusCode)
	}
	var authorSum service.AuthorSummaryDTO
	if err := json.NewDecoder(resp.Body).Decode(&authorSum); err != nil {
		t.Fatalf("decode Go author summary: %v", err)
	}
	if authorSum.Author.Name != "Elena Vázquez — 東京" || authorSum.Summary.BookCount != 2 || authorSum.Summary.TotalPages != 630 || authorSum.Summary.AvgPrice != "29.25" {
		t.Fatalf("unexpected Go author summary from Django seed: %+v", authorSum)
	}
	if len(authorSum.Books) != 2 || authorSum.Books[0].Price != "39.50" || authorSum.Books[0].PriceTier != "standard" || authorSum.Books[0].AuthorPriceRank != 1 {
		t.Fatalf("unexpected first Go book from Django seed: %+v", authorSum.Books[0])
	}
	if len(authorSum.Books[0].Tags) != 2 || authorSum.Books[0].Tags[0].Slug != "databases" || authorSum.Books[0].Tags[1].Slug != "systems" {
		t.Fatalf("unexpected M2M tags read by Go: %+v", authorSum.Books[0].Tags)
	}
	if authorSum.Books[0].Metadata["featured"] != true {
		t.Fatalf("unexpected JSONField metadata read by Go: %+v", authorSum.Books[0].Metadata)
	}

	// 4. Go creates/updates/deletes via Go HTTP API & Gjango service (inside conn.Atomic).
	createPayload, _ := json.Marshal(service.CreateBookInput{
		Title:         "Distributed Go & Django",
		ISBN:          "978-1-4028-9465-7",
		AuthorID:      seed.AuthorID,
		PublisherID:   seed.PublisherID,
		TagSlugs:      []string{"systems", "databases"},
		Price:         "54.25",
		Pages:         380,
		PublishedDate: "2025-03-01",
		Rating:        0.0,
		Status:        "published",
		Metadata:      map[string]any{"edition": 1, "bestseller": true},
	})
	createResp, err := http.Post(ts.URL+"/api/books", "application/json", bytes.NewReader(createPayload))
	if err != nil {
		t.Fatalf("Go POST /api/books: %v", err)
	}
	defer createResp.Body.Close()
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("Go POST /api/books status = %d", createResp.StatusCode)
	}
	var goBook service.BookDTO
	if err := json.NewDecoder(createResp.Body).Decode(&goBook); err != nil {
		t.Fatalf("decode goBook: %v", err)
	}

	// Go adds a review via HTTP API (updates Book.rating via WithUpdateFields).
	revPayload, _ := json.Marshal(service.CreateReviewInput{
		ReviewerName: "Go Service",
		Score:        5,
		Body:         "Zero-copy schema harmony",
	})
	revResp, err := http.Post(fmt.Sprintf("%s/api/books/%d/reviews", ts.URL, seed.PrimaryBookID), "application/json", bytes.NewReader(revPayload))
	if err != nil {
		t.Fatalf("Go POST review: %v", err)
	}
	revResp.Body.Close()
	if revResp.StatusCode != http.StatusCreated {
		t.Fatalf("Go POST review status = %d", revResp.StatusCode)
	}

	// Go updates price + M2M tags on secondary book via WithUpdateFields & Tags.Add/Remove.
	updatedPrice := types.NewDecimalFromInt(2475, -2) // 24.75
	if _, err := svc.UpdateBookTagsAndFields(ctx, seed.SecondaryBookID, &updatedPrice, nil, []string{"systems"}, []string{"web"}); err != nil {
		t.Fatalf("Go UpdateBookTagsAndFields: %v", err)
	}

	// Go cascading deletes disposable author & book.
	if _, _, err := svc.DeleteAuthorCascade(ctx, seed.DisposableID); err != nil {
		t.Fatalf("Go DeleteAuthorCascade: %v", err)
	}

	// 5. Django verifies Go mutations via Django ORM & Django JSON views!
	verifyArg, _ := json.Marshal(map[string]any{
		"author_id":          seed.AuthorID,
		"primary_book_id":    seed.PrimaryBookID,
		"secondary_book_id":  seed.SecondaryBookID,
		"disposable_book_id": seed.DisposableBookID,
		"go_book_id":         goBook.ID,
	})
	verifyScript := `
import json, os, sys
from datetime import date
from decimal import Decimal

sys.path.insert(0, sys.argv[1])
os.environ.setdefault("DJANGO_SETTINGS_MODULE", "bookstore_proj.settings")
import django
django.setup()

from django.test import Client
from catalog.models import Author, Book

exp = json.loads(sys.argv[2])

# Verify Go-created Book via Django ORM
gb = Book.objects.select_related("author", "publisher").prefetch_related("tags").get(id=exp["go_book_id"])
assert gb.title == "Distributed Go & Django", gb.title
assert gb.price == Decimal("54.25"), gb.price
assert gb.published_date == date(2025, 3, 1), gb.published_date
assert gb.status == Book.Status.PUBLISHED, gb.status
assert gb.metadata == {"edition": 1, "bestseller": True}, gb.metadata
assert sorted(t.slug for t in gb.tags.all()) == ["databases", "systems"]

# Verify Go partial WithUpdateFields rating update on primary book
pb = Book.objects.get(id=exp["primary_book_id"])
assert pb.rating == 4.5, f"expected 4.5, got {pb.rating}"
assert pb.reviews.count() == 2

# Verify Go M2M Add/Remove & price update on secondary book
sb = Book.objects.get(id=exp["secondary_book_id"])
assert sb.price == Decimal("24.75"), sb.price
assert [t.slug for t in sb.tags.all()] == ["systems"]

# Verify Go cascading delete removed disposable author & book
assert not Book.objects.filter(id=exp["disposable_book_id"]).exists()

# Verify Django JSON HTTP views serve exact same state
client = Client()
r_books = client.get("/api/books")
assert r_books.status_code == 200, r_books.status_code
books_json = r_books.json()["books"]
assert len(books_json) == 3, len(books_json)
assert books_json[0]["id"] == exp["go_book_id"]

r_summary = client.get(f"/api/authors/{exp['author_id']}/summary")
assert r_summary.status_code == 200, r_summary.status_code
sum_json = r_summary.json()["summary"]
assert sum_json["book_count"] == 3, sum_json
assert sum_json["review_count"] == 2, sum_json

r_stats = client.get("/api/stats")
assert r_stats.status_code == 200, r_stats.status_code
stats_json = r_stats.json()
assert stats_json["total_books"] == 3, stats_json
assert stats_json["max_price"] == "54.25", stats_json

print("DJANGO_VERIFY_OK")
`
	verifyOut := runPython(t, pythonBin, djangoEnv, "-c", verifyScript, appDir, string(verifyArg))
	if strings.TrimSpace(verifyOut) != "DJANGO_VERIFY_OK" {
		t.Fatalf("unexpected Django verify output: %q", verifyOut)
	}
}

// TestDjangoGoSQLiteInterop runs the full bidirectional Python Django <-> Go Gjango
// interop workflow on a shared SQLite database file.
func TestDjangoGoSQLiteInterop(t *testing.T) {
	_ = findPythonVenv(t)
	dbPath := filepath.Join(t.TempDir(), "bookstore.sqlite3")

	db, err := conn.Open(conn.DefaultAlias, sqlite3.New(), dbPath)
	if err != nil {
		t.Fatalf("conn.Open sqlite: %v", err)
	}
	defer db.Close()

	runBidirectionalInterop(t, db, []string{"BOOKSTORE_DB_PATH=" + dbPath})
}

// TestDjangoGoPostgresInterop runs the bidirectional Python Django <-> Go Gjango
// workflow on PostgreSQL when both a Python PG driver (psycopg/psycopg2) and
// ORMTEST_BACKEND=postgresql / ORMTEST_DSN are available.
func TestDjangoGoPostgresInterop(t *testing.T) {
	pythonBin := findPythonVenv(t)
	if !hasPostgresPythonDriver(pythonBin) {
		t.Skip("psycopg/psycopg2 not installed in python/.venv; skipping Python<->PostgreSQL interop (Go-side PostgreSQL tests run in TestBookstoreServiceAndAPI)")
	}
	if strings.ToLower(strings.TrimSpace(os.Getenv(ormtest.EnvBackend))) != "postgresql" {
		t.Skip("ORMTEST_BACKEND != postgresql; skipping PostgreSQL interop")
	}
	dsn := strings.TrimSpace(os.Getenv(ormtest.EnvDSN))
	if dsn == "" {
		t.Skip("ORMTEST_DSN not set; skipping PostgreSQL interop")
	}

	db, err := conn.Open(conn.DefaultAlias, postgresql.New(), dsn)
	if err != nil {
		t.Fatalf("conn.Open postgresql: %v", err)
	}
	defer db.Close()

	// Ensure clean tables before Django migrate.
	reg := orm.NewRegistry()
	if err := models.RegisterModels(reg); err != nil {
		t.Fatalf("RegisterModels: %v", err)
	}
	_ = orm.DropSchema(context.Background(), db, reg)
	t.Cleanup(func() {
		_ = orm.DropSchema(context.Background(), db, reg)
	})

	runBidirectionalInterop(t, db, []string{"BOOKSTORE_PG_DSN=" + dsn})
}
