# Polyglot Django 5.2 + Gjango Bookstore Example

A complete, runnable polyglot monorepo demonstrating a **Python Django 5.2** application and a **Go Gjango** service/HTTP API sharing the exact same database schema, constraints, indexes, and records on both **SQLite3** and **PostgreSQL**.

## Architecture

```
                     +------------------------------------------+
                     |     django_app/catalog/models.py         |
                     |  (Author, Publisher, Tag, Book, Review)  |
                     +--------------------+---------------------+
                                          |
                     gjango extract       |       manage.py migrate
             +----------------------------+----------------------------+
             v                                                         v
+-------------------------+                              +---------------------------+
|     schema.ir.json      |                              | Shared SQLite3 / Postgres |
+------------+------------+                              |         Database          |
             | gjango generate                           +-------------+-------------+
             v                                                         ^
+-------------------------+                                            |
| go_app/models/          |      Go Gjango ORM + net/http API          |
|   models_gen.go         +--------------------------------------------+
+------------+------------+                                            ^
             |                                                         |
             v                                                         |
+-------------------------+      Python Django ORM + JSON views        |
| go_app/service & server +--------------------------------------------+
+-------------------------+
```

## Directory Layout

```
examples/bookstore/
├── README.md
├── generate.sh                         # 2-step gjango extract + generate script
├── schema.ir.json                      # Extracted SchemaIR JSON for catalog
├── interop_test.go                     # Pure-Go + bidirectional Django<->Go tests
├── django_app/
│   ├── manage.py
│   ├── bookstore_proj/
│   │   ├── settings.py                 # BOOKSTORE_DB_PATH (SQLite) / BOOKSTORE_PG_DSN (Postgres)
│   │   ├── urls.py
│   │   └── wsgi.py
│   └── catalog/
│       ├── models.py                   # Author, Publisher, Tag, Book, Review
│       ├── migrations/0001_initial.py
│       └── views.py                    # Django JSON HTTP endpoints
└── go_app/
    ├── models/models_gen.go            # Generated via cmd/gjango generate
    ├── service/service.go              # Gjango service layer (ORM, tx, aggregations)
    ├── server/server.go                # net/http JSON API server
    └── cmd/bookstore-api/main.go       # Standalone Go HTTP binary
```

## Schema & ORM Features Demonstrated

- **Django Models (`catalog/models.py`)**:
  - `Author`, `Publisher`, `Tag`, `Book`, and `Review`
  - `ForeignKey` (`ON DELETE CASCADE` and `PROTECT`), `ManyToManyField` (`Book.tags`)
  - `DecimalField` (`price`), `PositiveIntegerField` (`pages`), `DateField` (`published_date`), `FloatField` (`rating`), `DateTimeField(auto_now_add=True)` (`created_at`)
  - `TextChoices` (`Book.Status`: `draft`, `published`, `archived`)
  - `JSONField` (`Book.metadata`)
  - `CheckConstraint` (`book_price_non_negative`, `book_pages_positive`, `review_score_1_to_5`), `UniqueConstraint` (`unique_author_book_title`), and `Index` (`book_status_pub_idx`)
- **Go Gjango Service (`go_app/service/service.go`)**:
  - Typed `FieldRef` handles (`models.BookFields`, `models.AuthorFields`, etc.), `orm.Q` boolean trees, and `orm.KV` relation lookups
  - `SelectRelated("author", "publisher")` and `PrefetchRelated("tags", "reviews")`
  - `Annotate` with `orm.NewCase`/`orm.NewWhen` (`price_tier`) and `orm.NewWindow(orm.DenseRank(), ...)` (`author_price_rank`)
  - `Aggregate` (`Count` with `WithFilter`, `Sum` with `WithAggDefault`, `Avg`, `Min`, `Max`) and `ValuesQuery(...).Annotate(...).Maps(...)`
  - `conn.Atomic` with nested savepoints and `conn.OnCommit` hooks
  - M2M `Add` / `Remove`, partial `orm.WithUpdateFields(...)` saves, and cascading `Delete`

## Code Generation

Regenerate `schema.ir.json` and `go_app/models/models_gen.go` directly from `django_app`:

```bash
./examples/bookstore/generate.sh
```

Or run the two `gjango` CLI commands manually from the repository root:

```bash
go run ./cmd/gjango extract \
  --settings bookstore_proj.settings \
  --pythonpath examples/bookstore/django_app \
  --apps catalog \
  --generated-at "2026-01-01T00:00:00Z" \
  -o examples/bookstore/schema.ir.json

go run ./cmd/gjango generate \
  --ir examples/bookstore/schema.ir.json \
  --out examples/bookstore/go_app/models \
  --single-package \
  --package models
```

## Running Django & Go Side-by-Side

### 1. Shared SQLite Database

Apply Django migrations:

```bash
export BOOKSTORE_DB_PATH="/tmp/bookstore.sqlite3"
python/.venv/bin/python examples/bookstore/django_app/manage.py migrate
```

Start the Django HTTP server on port `8000`:

```bash
BOOKSTORE_DB_PATH="/tmp/bookstore.sqlite3" \
  python/.venv/bin/python examples/bookstore/django_app/manage.py runserver 127.0.0.1:8000
```

In a second terminal, start the Go Gjango HTTP server against the exact same SQLite file on port `8080`:

```bash
go run ./examples/bookstore/go_app/cmd/bookstore-api \
  -addr 127.0.0.1:8080 \
  -db /tmp/bookstore.sqlite3
```

### 2. Shared PostgreSQL Database

```bash
export DATABASE_URL="postgres://postgres:password@localhost:5432/bookstore?sslmode=disable"
export BOOKSTORE_PG_DSN="$DATABASE_URL"

# Run Django migrations (requires psycopg/psycopg2 in your Python environment)
# python/.venv/bin/python examples/bookstore/django_app/manage.py migrate

# Or let the Go binary initialize the schema with -migrate:
go run ./examples/bookstore/go_app/cmd/bookstore-api \
  -addr 127.0.0.1:8080 \
  -db "$DATABASE_URL" \
  -migrate
```

### HTTP Endpoints (Identical Contract on Both Servers)

- `GET /api/books` — List books (`?status=`, `?author_id=`, `?tag=`, `?search=`, `?min_price=`, `?max_price=`)
- `POST /api/books` — Create a book inside an atomic transaction with M2M tag slugs
- `GET /api/authors/{id}/summary` — Author metadata, aggregated book/review metrics, and book list
- `POST /api/books/{id}/reviews` — Add a review and update the book's rating atomically
- `GET /api/stats` — Catalog-wide totals, price min/avg/max, and status breakdown

## Running Tests

Run the full test suite (pure-Go service/API tests + SchemaIR extraction round-trip + bidirectional SQLite Django↔Go interop):

```bash
go vet ./examples/...
go test -v -count=1 ./examples/...
```

Run against live PostgreSQL:

```bash
ORMTEST_BACKEND=postgresql \
ORMTEST_DSN="postgres://postgres:password@localhost:5432/gjango_test?sslmode=disable" \
  go test -v -count=1 ./examples/...
```

> Note: `TestDjangoGoPostgresInterop` requires `psycopg` or `psycopg2` in `python/.venv`; when absent, it skips cleanly while `TestBookstoreServiceAndAPI` exercises the full Go service and `net/http` API against live PostgreSQL.
