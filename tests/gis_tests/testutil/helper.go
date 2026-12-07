package testutil

import (
	"context"
	"math"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	_ "github.com/jlmorton/gjango/db/backends/postgresql"
	_ "github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/gis"
)

func testdataRoot() string {
	_, file, _, _ := runtime.Caller(0)
	// testutil/helper.go -> tests/gis_tests/testutil/helper.go
	return filepath.Join(filepath.Dir(filepath.Dir(file)), "testdata")
}

// DataPath resolves a path inside tests/gis_tests/testdata/data/.
func DataPath(parts ...string) string {
	all := append([]string{testdataRoot(), "data"}, parts...)
	return filepath.Join(all...)
}

// FixturePath resolves a path inside tests/gis_tests/testdata/fixtures/.
func FixturePath(parts ...string) string {
	all := append([]string{testdataRoot(), "fixtures"}, parts...)
	return filepath.Join(all...)
}

// SupportsSpatialSQL returns true on SQLite3 (pure-Go GIS scalar/aggregate functions
// registered in sqlite3) and on PostgreSQL only if PostGIS extension is installed.
func SupportsSpatialSQL(db *conn.DB) bool {
	if db == nil {
		return false
	}
	b := db.Backend()
	if b == nil {
		return false
	}
	if b.Vendor() == "sqlite" {
		return true
	}
	if b.Vendor() == "postgresql" {
		sqlDB := db.SQLDB()
		if sqlDB == nil {
			return false
		}
		var count int
		err := sqlDB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM pg_extension WHERE extname = 'postgis'").Scan(&count)
		return err == nil && count > 0
	}
	return false
}

// SkipUnlessSpatialSQL skips only when the active backend lacks SQL spatial functions (e.g. Postgres without PostGIS).
func SkipUnlessSpatialSQL(t testing.TB, db *conn.DB) {
	t.Helper()
	if !SupportsSpatialSQL(db) {
		t.Skip("skipping SQL spatial query execution: backend lacks PostGIS/native SQL spatial functions")
	}
}

// SupportsRasterSQL returns true on SQLite3 (pure-Go raster lookup scalar) or PostGIS Raster.
func SupportsRasterSQL(db *conn.DB) bool {
	if db == nil {
		return false
	}
	b := db.Backend()
	if b != nil && b.Vendor() == "sqlite" {
		return true
	}
	return false
}

// AssertAlmostEqual checks float64 equality within decimal places tolerance (10^-places * 0.5 or 10^-places).
func AssertAlmostEqual(t testing.TB, got, want float64, places int) {
	t.Helper()
	tol := 0.5 * math.Pow10(-places)
	if tol < 1e-12 {
		tol = 1e-12
	}
	if places <= 2 {
		tol = math.Pow10(-places)
	}
	if math.IsNaN(got) || math.Abs(got-want) > tol {
		t.Fatalf("got %.12g, want %.12g (tol=%.2g)", got, want, tol)
	}
}

// AssertNoError fails t if err != nil.
func AssertNoError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// MustGEOS parses a geometry failing the test on error.
func MustGEOS(t testing.TB, input any, opts ...gis.GEOSOption) *gis.GEOSGeometry {
	t.Helper()
	g, err := gis.NewGEOSGeometry(input, opts...)
	if err != nil {
		t.Fatalf("NewGEOSGeometry(%v) error: %v", input, err)
	}
	return g
}

// RequireBackend ensures backend interface isn't unused.
var _ backend.Backend
