# gjango

**A Go re-implementation of the Django 5.2 ORM for polyglot Python + Go monorepos.**

`gjango` keeps your Python Django models as the single source of truth and compiles them via a Protobuf-like Schema IR precompile step into idiomatic, strongly-typed Go structs, QuerySets, field descriptors, and managers — sharing the exact same SQL schema, wire conventions, and `django_migrations` table across PostgreSQL, SQLite3, and MySQL.

---

## Architecture

```
  Python Django models (source of truth)
        │
        ▼   python/gjango_compiler  (--settings / --django-test)
  SchemaIR JSON (ir/)
        │
        ▼   cmd/gjango / codegen/
  Generated Go models, Meta, Managers, & FieldRef[T]
        │
        ▼   orm/  (QuerySet, SQLCompiler, Collector, Prefetch, Window/Aggregates)
  db/conn + db/backend + db/migrations
        │
        ├──▶ db/backends/postgresql  (jackc/pgx/v5/stdlib)
        ├──▶ db/backends/sqlite3     (mattn/go-sqlite3 + Django SQL functions)
        └──▶ db/backends/mysql       (go-sql-driver/mysql)
```

- **`ir/`**: Pure Go Intermediate Representation structs for Django apps, models, fields, relations, indexes, and constraints.
- **`python/gjango_compiler/`**: Python introspector that loads either an arbitrary Django project (`--settings`) or Django test apps (`--django-test`) and emits deterministic `SchemaIR` JSON.
- **`codegen/` & `cmd/gjango/`**: Generates `gofmt`-formatted Go model packages (per-app packages or `--single-package` when cross-app foreign keys form dependency cycles).
- **`orm/`**: Runtime ORM — `ModelMeta`/`Registry`, `QuerySet[T]`, `ValuesQuerySet`, `SQLCompiler`, `WhereNode`, `QNode`/`KV`/`FieldRef[T]`, joins & `FilteredRelation`, `SelectRelated`, `PrefetchRelated` (including `GenericForeignKey` / `GenericRelation`), `Window` functions, `Aggregate` modifiers (`Filter`, `Default`, `Distinct`, `OrderBy`), `Case`/`When`, `Collector` cascading deletes & `m2m_changed` signals, and constraint validation.
- **`db/conn` & `db/backends/*`**: Database connection registry, context-pinned `conn.Atomic` transactions & savepoints, `conn.OnCommit`, query capture, backend SPI, and vendor-specific SQL/SchemaEditor/Introspection.
- **`db/migrations`**: Migration graph, project state, optimizer, autodetector, executor, and `MigrationRecorder` targeting Django's `django_migrations` table.

---

## Building & Setup

### Prerequisites

- **Go**: `1.26+` (`go.mod` targets Go `1.26.5` with CGO enabled for SQLite3).
- **Python**: `3.11+` (for running `python/gjango_compiler` against Django 5.2 projects).
- **macOS CommandLineTools note**: If your default `xcrun` SDK produces TAPI `.tbd` linker errors with CGO (`go-sqlite3`), prefix Go commands with:
  ```sh
  export SDKROOT=/Library/Developer/CommandLineTools/SDKs/MacOSX.sdk
  ```

### Build the `gjango` CLI

```sh
go build -o bin/gjango ./cmd/gjango
```

Or run directly with `go run ./cmd/gjango`.

### Set Up the Python Introspector Environment

```sh
cd python
uv venv .venv
uv pip install --python .venv/bin/python django==5.2.20 python-dotenv
```

If you want to run the Django test-app extraction or Python/Go interop tests, shallow-clone Django `5.2.20` into `third_party/django`:

```sh
git clone --depth 1 --branch 5.2.20 https://github.com/django/django.git third_party/django
```

`cmd/gjango` automatically locates `python/.venv/bin/python` (override with `GJANGO_PYTHON=/path/to/python`) and `python/gjango_compiler/cli.py`.

---

## CLI Usage (`gjango`)

### 1. Extract SchemaIR from an existing Django project

```sh
# Extract schema from a Django project (supports --dotenv and --init-callable)
./bin/gjango extract \
  --settings myproject.settings \
  --pythonpath /path/to/myproject \
  --apps blog,users \
  --dotenv /path/to/myproject/.env \
  -o schema.ir.json
```

### 2. Generate Go ORM code from SchemaIR

```sh
# Generate per-app Go packages
./bin/gjango generate \
  --ir schema.ir.json \
  --out ./gen/models \
  --module github.com/myorg/myrepo/gen/models

# Or emit all apps into a single Go package (avoids circular Go imports on cross-app FKs)
./bin/gjango generate \
  --ir schema.ir.json \
  --out ./gen/models \
  --package models \
  --single-package
```

### 3. Extract & generate a Django test app in one command

```sh
./bin/gjango gen-test-app basic --out ./tests/basic
```

---

## Code Samples

### Opening a Database Connection

```go
package main

import (
	"context"
	"log"

	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/db/conn"
)

func openPostgres() *conn.DB {
	db, err := conn.Open(
		conn.DefaultAlias,
		postgresql.New(),
		"postgres://postgres:password@localhost:5432/mydb?sslmode=disable",
	)
	if err != nil {
		log.Fatal(err)
	}
	return db
}

func openSQLite() *conn.DB {
	db, err := conn.Open(conn.DefaultAlias, sqlite3.New(), ":memory:")
	if err != nil {
		log.Fatal(err)
	}
	return db
}
```

### CRUD, Partial Updates, Bulk Operations & Cascading Delete

Every generated model exposes `<Model>Objects(db)`, `New<Model>()`, `<Model>Fields`, `Save`, `RefreshFromDB`, and `Delete`:

```go
ctx := context.Background()

// Create via Manager.Create
article, err := ArticleObjects(db).Create(ctx, orm.KV{
	"headline": "Hello from Go",
	"pub_date": time.Now().UTC(),
})

// Construct, populate, and Save
draft := NewArticle()
draft.Headline = "Draft post"
draft.PubDate = time.Now().UTC()
err = draft.Save(ctx, db)

// Partial update (UPDATE ... SET headline = ... WHERE id = ...)
draft.Headline = "Published post"
err = draft.Save(ctx, db, orm.WithUpdateFields("headline"))

// Reload from DB
err = draft.RefreshFromDB(ctx, db)

// Bulk insert
_, err = ArticleObjects(db).BulkCreate(ctx, []*Article{a1, a2, a3})

// Delete (executes cascade collector, signals, or fast-delete)
deletedCount, perModelCounts, err := draft.Delete(ctx, db)
```

### Querying with Typed `FieldRef` and Django `KV` / `Q` Lookups

Both compile-time typed `<Model>Fields` predicates and dynamic Django `__` lookup paths (`orm.KV`, `orm.Q`, `orm.Or`, `orm.Not`) share the same query compiler:

```go
// Typed FieldRef handles + boolean Q trees
articles, err := ArticleObjects(db).
	Filter(
		orm.Or(
			ArticleFields.Headline.IContains("django"),
			ArticleFields.Headline.StartsWith("Go"),
		),
		orm.Not(ArticleFields.PubDate.Lt(cutoff)),
	).
	OrderBy("-pub_date", "headline").
	Fetch(ctx)

// Django-style KV lookups across related tables
books, err := BookObjects(db).
	Filter(orm.KV{
		"publisher__name__icontains": "press",
		"rating__gte":                4.0,
	}).
	Exclude(orm.KV{"pages__lt": 100}).
	Limit(20).
	Fetch(ctx)

// Single-row lookup (returns dberr.ErrObjectDoesNotExist / ErrMultipleObjectsReturned)
one, err := ArticleObjects(db).Get(ctx, orm.KV{"pk": article.ID})
if errors.Is(err, dberr.ErrObjectDoesNotExist) {
	// handle missing row
}
```

### Relations: `SelectRelated`, `PrefetchRelated`, and M2M Managers

```go
// Single-query SQL JOIN via SelectRelated (forward FK & reverse OneToOne)
user, err := UserObjects(db).
	SelectRelated("userprofile").
	Get(ctx, orm.KV{"username": "test"})
profile, err := user.Userprofile(ctx, db) // served from cache (0 extra queries)

// Batched IN-query loading via PrefetchRelated (with custom Prefetch queryset)
authors, err := AuthorObjects(db).
	PrefetchRelated(
		"first_book",
		orm.Prefetch("books", BookObjects(db).Filter(orm.KV{"rating__gte": 4.0})),
	).
	Fetch(ctx)

for _, a := range authors {
	firstBook, _ := a.FirstBook(ctx, db) // cached
	booksMgr, _ := a.Books(db)           // reverse/M2M RelatedManager
	books, _ := booksMgr.All().Fetch(ctx)
	_ = firstBook
	_ = books
}

// Modifying ManyToMany links
authorsMgr, _ := book.Authors(db)
err = authorsMgr.Add(ctx, author1, author2)
err = authorsMgr.Remove(ctx, author1)
```

### `Annotate`, Filtered `Aggregate`, `Case`/`When`, and `Window` Functions

```go
// Filtered aggregates (SQL FILTER (WHERE ...))
totals, err := AuthorObjects(db).Aggregate(ctx, map[string]orm.Expression{
	"senior_age_sum": orm.Sum("age", orm.WithFilter(orm.Q(orm.KV{"age__gte": 40}))),
	"avg_age":        orm.Avg("age"),
})

// Conditional Case / When annotations
rows, err := CaseTestModelObjects(db).Annotate(map[string]orm.Expression{
	"label": orm.NewCase(
		[]*orm.When{
			orm.NewWhen(orm.KV{"integer": 1}, orm.NewValue("one")),
			orm.NewWhen(orm.KV{"integer": 2}, orm.NewValue("two")),
		},
		orm.NewValue("other"),
		nil,
	),
}).OrderBy("pk").Fetch(ctx)

label, _ := rows[0].State().GetAnnotation("label")

// Window functions: OVER (PARTITION BY ... ORDER BY ...)
emps, err := EmployeeObjects(db).Annotate(map[string]orm.Expression{
	"dept_running_total": orm.NewWindow(
		orm.Sum("salary"),
		orm.WithPartitionBy(orm.F("department")),
		orm.WithWindowOrderBy(orm.F("hire_date").Asc()),
	),
	"hire_rank": orm.NewWindow(
		orm.DenseRank(),
		orm.WithWindowOrderBy(orm.ExtractYear(orm.F("hire_date")).Asc()),
	),
}).OrderBy("department", "dept_running_total").Fetch(ctx)
```

### Transactions, Nested Savepoints & `OnCommit` Hooks

```go
err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
	reporter, err := ReporterObjects(db).Create(txCtx, orm.KV{
		"first_name": "Ada",
		"last_name":  "Lovelace",
	})
	if err != nil {
		return err // rolls back the transaction
	}

	// Nested Atomic uses a SQL SAVEPOINT automatically
	_ = conn.Atomic(txCtx, db, conn.AtomicOptions{}, func(spCtx context.Context) error {
		return someRecoverableError // rolls back only to the savepoint
	})

	// Fires only when the outermost transaction commits
	conn.OnCommit(txCtx, db, func() {
		publishCreatedEvent(reporter.ID)
	})
	return nil
})
```

### Programmatic Migrations (`db/migrations`)

```go
exec, err := migrations.NewMigrationExecutor(ctx, db, myMigrations,
	migrations.WithProgressCallback(func(action string, m *migrations.Migration, fake bool) {
		log.Printf("%s %s.%s (fake=%v)", action, m.AppLabel, m.Name, fake)
	}),
)
if err != nil {
	log.Fatal(err)
}

// Apply all pending migrations (records into django_migrations)
state, err := exec.Migrate(ctx, nil)
```

---

## Testing

### Vet & Full Test Suite (SQLite3 Default)

```sh
go vet ./...
go test -count=1 ./...
```

*(Note: `ir`, `codegen`, `cmd/gjango`, and `tests/interop` automatically skip Python-dependent subtests if `python/.venv` or `third_party/django/tests` is not set up.)*

### Testing Against Live PostgreSQL

Use `-p 1` when running multiple test packages against a shared PostgreSQL database:

```sh
ORMTEST_BACKEND=postgresql \
ORMTEST_DSN="postgres://postgres:password@localhost:5432/gjango_test?sslmode=disable" \
go test -p 1 -count=1 ./tests/...
```

### Testing Compatibility Against an External Django Project

`tests/external_compat` validates end-to-end SchemaIR extraction, Go code compilation (`--single-package`), model registration, and (optionally) live PostgreSQL queries against any local Django project without checking any project-specific paths into git:

```sh
GJANGO_EXTERNAL_PROJECT_DIR=/path/to/my-django-project \
GJANGO_EXTERNAL_SETTINGS=myproject.settings \
GJANGO_EXTERNAL_PYTHON=/path/to/my-django-project/.venv/bin/python \
GJANGO_EXTERNAL_PG_DSN="postgres://postgres:password@localhost:5432/mydb?sslmode=disable" \
go test -v -count=1 ./tests/external_compat/...
```

Optional environment variables:
- `GJANGO_EXTERNAL_DOTENV`: path to a `.env` file loaded before Django setup
- `GJANGO_EXTERNAL_INIT_CALLABLE`: `module:func` initialization hook invoked before `django.setup()`

---

## Example Polyglot Project

See [`examples/bookstore`](examples/bookstore/README.md) for a complete runnable monorepo combining a Django 5.2 app (`examples/bookstore/django_app`) and a Go `net/http` API powered by generated Gjango models (`examples/bookstore/go_app`) sharing the exact same schema, migrations, and SQLite3/PostgreSQL database with automated bidirectional Python ↔ Go interoperability tests.

---

## Django ORM Test Parity Status

See [docs/PROGRESS.md](docs/PROGRESS.md) for the subsystem-by-subsystem tracker generated from the Django 5.2.20 AST inventory (122 ORM test apps / 7,542 test methods total).

**122 / 122** Django ORM test suites (**7,542 / 7,542** test methods across **all 9 subsystems — 100% complete**), plus core runtime, backend, GeoDjango (`gis/`), migration, codegen, polyglot example (`examples/bookstore`), and Python↔Go interop tests, are ported and passing on **both SQLite3 and live PostgreSQL**.
