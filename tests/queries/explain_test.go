package queries

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestExplain(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	suite.RunTestCase("ExplainTests/test_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b := db.Backend()

		type explainable interface {
			Explain(ctx context.Context, opts ...orm.ExplainOption) (string, error)
		}
		_ = explainable(nil) // compile-time check avoided; use closures below.

		runners := []func(...orm.ExplainOption) (string, error){
			func(opts ...orm.ExplainOption) (string, error) {
				return TagObjects(db).Filter(orm.KV{"name": "test"}).Explain(ctx, opts...)
			},
			func(opts ...orm.ExplainOption) (string, error) {
				return TagObjects(db).Filter(orm.KV{"name": "test"}).SelectRelated("parent").Explain(ctx, opts...)
			},
			func(opts ...orm.ExplainOption) (string, error) {
				return TagObjects(db).Filter(orm.KV{"name": "test"}).PrefetchRelated("children").Explain(ctx, opts...)
			},
			func(opts ...orm.ExplainOption) (string, error) {
				return TagObjects(db).Filter(orm.KV{"name": "test"}).Annotate(map[string]orm.Expression{"c": orm.Count("children")}).Explain(ctx, opts...)
			},
			func(opts ...orm.ExplainOption) (string, error) {
				return TagObjects(db).Filter(orm.KV{"name": "test"}).ValuesListQuery("name").Explain(ctx, opts...)
			},
		}
		if b.Features().SupportsSelectUnion() {
			runners = append(runners, func(opts ...orm.ExplainOption) (string, error) {
				return TagObjects(db).OrderBy().Union(TagObjects(db).OrderBy().Filter(orm.KV{"name": "test"})).Explain(ctx, opts...)
			})
		}
		if b.Features().SupportsSelectForUpdate() {
			runners = append(runners, func(opts ...orm.ExplainOption) (string, error) {
				return TagObjects(db).SelectForUpdate().Filter(orm.KV{"name": "test"}).Explain(ctx, opts...)
			})
		}

		formats := []string{""}
		if b.Vendor() == "postgresql" {
			formats = []string{"", "TEXT", "JSON", "XML", "YAML", "text", "json", "xml", "yaml"}
		}

		for idx, run := range runners {
			for _, format := range formats {
				var opts []orm.ExplainOption
				if format != "" {
					opts = append(opts, orm.WithExplainFormat(format))
				}
				var res string
				queries := ormtest.CaptureQueries(t, db, func() {
					var err error
					res, err = run(opts...)
					ormtest.AssertNoError(t, err)
				})
				if len(queries) != 1 {
					t.Fatalf("idx=%d format=%q: expected 1 query, got %d", idx, format, len(queries))
				}
				if !strings.HasPrefix(queries[0].SQL, "EXPLAIN") {
					t.Fatalf("idx=%d format=%q: expected EXPLAIN prefix, got %q", idx, format, queries[0].SQL)
				}
				if res == "" {
					t.Fatalf("idx=%d format=%q: expected non-empty explain output", idx, format)
				}
				switch strings.ToLower(format) {
				case "xml":
					var doc any
					if err := xml.Unmarshal([]byte(res), &doc); err != nil {
						t.Fatalf("QuerySet.Explain() XML invalid: %v\noutput:\n%s", err, res)
					}
				case "json":
					var parsed any
					if err := json.Unmarshal([]byte(res), &parsed); err != nil {
						t.Fatalf("QuerySet.Explain() JSON invalid: %v\noutput:\n%s", err, res)
					}
				}
			}
		}
	})

	suite.RunTestCase("ExplainTests/test_unknown_options", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := TagObjects(db).All().Explain(ctx, orm.WithExplainOptions(map[string]any{"TEST": 1, "TEST2": 1}))
		if err == nil || !strings.Contains(err.Error(), "Unknown options: TEST, TEST2") {
			t.Fatalf("expected 'Unknown options: TEST, TEST2', got %v", err)
		}
	})

	suite.RunTestCase("ExplainTests/test_unknown_format", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b := db.Backend()
		expected := "DOES NOT EXIST is not a recognized format."
		if b.Vendor() == "postgresql" {
			expected += " Allowed formats: JSON, TEXT, XML, YAML"
		} else {
			expected += " " + b.DisplayName() + " does not support any formats."
		}
		_, err := TagObjects(db).All().Explain(ctx, orm.WithExplainFormat("does not exist"))
		if err == nil || !strings.Contains(err.Error(), expected) {
			t.Fatalf("expected %q, got %v", expected, err)
		}
	})

	suite.RunTestCase("ExplainTests/test_postgres_options", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if db.Backend().Vendor() != "postgresql" {
			t.Skip("PostgreSQL specific")
		}
		var pgVer int
		row := db.QueryRowContext(ctx, "SHOW server_version_num")
		var verStr string
		if err := row.Scan(&verStr); err == nil {
			pgVer, _ = strconv.Atoi(strings.TrimSpace(verStr))
		}

		testOptions := []map[string]any{
			{"COSTS": false, "BUFFERS": true, "ANALYZE": true},
			{"costs": false, "buffers": true, "analyze": true},
			{"verbose": true, "timing": TrueVal(), "analyze": true},
			{"verbose": false, "timing": false, "analyze": true},
			{"summary": true},
			{"settings": true},
			{"analyze": true, "wal": true},
		}
		if pgVer >= 160000 {
			testOptions = append(testOptions, map[string]any{"generic_plan": true})
		}
		if pgVer >= 170000 {
			testOptions = append(testOptions,
				map[string]any{"memory": true},
				map[string]any{"serialize": "TEXT", "analyze": true},
				map[string]any{"serialize": "text", "analyze": true},
				map[string]any{"serialize": "BINARY", "analyze": true},
				map[string]any{"serialize": "binary", "analyze": true},
			)
		}

		qs := TagObjects(db).Filter(orm.KV{"name": "test"})
		for _, opts := range testOptions {
			err := conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
				queries := ormtest.CaptureQueries(t, db, func() {
					_, e := qs.Explain(txCtx, orm.WithExplainFormat("text"), orm.WithExplainOptions(opts))
					ormtest.AssertNoError(t, e)
				})
				if len(queries) != 1 {
					t.Fatalf("expected 1 query, got %d", len(queries))
				}
				for name, val := range opts {
					var expectedFrag string
					switch v := val.(type) {
					case string:
						expectedFrag = strings.ToUpper(name) + " " + strings.ToUpper(v)
					case bool:
						if v {
							expectedFrag = strings.ToUpper(name) + " true"
						} else {
							expectedFrag = strings.ToUpper(name) + " false"
						}
					}
					if !strings.Contains(queries[0].SQL, expectedFrag) {
						t.Fatalf("expected %q in SQL %q", expectedFrag, queries[0].SQL)
					}
				}
				return nil
			})
			ormtest.AssertNoError(t, err)
		}
	})

	suite.RunTestCase("ExplainTests/test_multi_page_text_explain", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().SupportsSelectUnion() {
			t.Skip("backend does not support union")
		}
		if db.Backend().Vendor() != "postgresql" {
			t.Skip("This backend does not support TEXT format.")
		}
		baseQS := TagObjects(db).OrderBy()
		others := make([]*orm.QuerySet[*Tag], 100)
		for i := range others {
			others[i] = baseQS
		}
		qs := baseQS.Filter(orm.KV{"name": "test"}).Union(others...)
		res, err := qs.Explain(ctx, orm.WithExplainFormat("text"))
		ormtest.AssertNoError(t, err)
		if strings.Count(res, "\n") < 100 {
			t.Fatalf("expected >= 100 lines, got %d", strings.Count(res, "\n"))
		}
	})

	suite.RunTestCase("ExplainTests/test_option_sql_injection", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := TagObjects(db).Filter(orm.KV{"name": "test"}).Explain(
			ctx,
			orm.WithExplainOptions(map[string]any{"SUMMARY true) SELECT 1; --": true}),
		)
		expected := "Invalid option name: 'SUMMARY true) SELECT 1; --'"
		if err == nil || !strings.Contains(err.Error(), expected) {
			t.Fatalf("expected %q, got %v", expected, err)
		}
	})

	suite.RunTestCase("ExplainTests/test_invalid_option_names", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		qs := TagObjects(db).Filter(orm.KV{"name": "test"})
		invalids := []string{
			`opt"ion`,
			`o'ption`,
			"op`tion",
			"opti on",
			"option--",
			"optio\tn",
			"o\nption",
			"option;",
			"你 好",
			"option[",
			"option]",
		}
		for _, bad := range invalids {
			_, err := qs.Explain(ctx, orm.WithExplainOptions(map[string]any{bad: true}))
			if err == nil || !strings.Contains(err.Error(), "Invalid option name:") {
				t.Fatalf("option=%q: expected 'Invalid option name:', got %v", bad, err)
			}
		}
	})

	suite.RunTestCase("ExplainTests/test_mysql_text_to_traditional", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MySQL specific")
		}
	})

	suite.RunTestCase("ExplainTests/test_mysql_analyze", func(t *testing.T, tc *ormtest.TestCase) {
		if tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MariaDB and MySQL >= 8.0.18 specific.")
		}
	})

	suite.RunTestCase("ExplainUnsupportedTests/test_message", func(t *testing.T, tc *ormtest.TestCase) {
		b := tc.DB().Backend()
		if b.Vendor() == "sqlite" || b.Vendor() == "postgresql" || b.Vendor() == "mysql" {
			t.Skip("supports_explaining_query_execution is true")
		}
		_, err := TagObjects(tc.DB()).Filter(orm.KV{"name": "test"}).Explain(tc.Ctx())
		if !errors.Is(err, dberr.ErrNotSupported) {
			t.Fatalf("expected NotSupportedError, got %v", err)
		}
	})
}

func TrueVal() bool { return true }
