// Command bookstore-api runs the Gjango-powered bookstore HTTP JSON API server.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/examples/bookstore/go_app/models"
	"github.com/jlmorton/gjango/examples/bookstore/go_app/server"
	"github.com/jlmorton/gjango/examples/bookstore/go_app/service"
	"github.com/jlmorton/gjango/orm"
)

func main() {
	var (
		addr     = flag.String("addr", ":8080", "HTTP listen address")
		dbFlag   = flag.String("db", "", "Database DSN or SQLite file path (overrides DATABASE_URL)")
		migrate  = flag.Bool("migrate", false, "Create schema tables if missing before serving")
	)
	flag.Parse()

	dsn := strings.TrimSpace(*dbFlag)
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	if dsn == "" {
		dsn = "examples/bookstore/django_app/db.sqlite3"
	}

	var b backend.Backend
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		b = postgresql.New()
	} else {
		b = sqlite3.New()
	}

	db, err := conn.Open(conn.DefaultAlias, b, dsn)
	if err != nil {
		log.Fatalf("open %s database: %v", b.Vendor(), err)
	}
	defer db.Close()

	if *migrate {
		reg := orm.NewRegistry()
		if err := models.RegisterModels(reg); err != nil {
			log.Fatalf("register models: %v", err)
		}
		if err := orm.CreateSchema(context.Background(), db, reg); err != nil {
			log.Fatalf("create schema: %v", err)
		}
	}

	svc := service.New(db)
	srv := server.New(svc)

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	fmt.Printf("bookstore-api listening on %s (%s)\n", *addr, b.Vendor())
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("listen and serve: %v", err)
	}
}
