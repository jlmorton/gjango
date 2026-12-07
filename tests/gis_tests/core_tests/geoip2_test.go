package core_tests

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGeoIP2(t *testing.T) {
	geoDir := testutil.DataPath("geoip2")
	cityDB := "GeoLite2-City-Test.mmdb"
	countryDB := "GeoLite2-Country-Test.mmdb"
	cityPath := filepath.Join(geoDir, cityDB)
	countryPath := filepath.Join(geoDir, countryDB)

	ipv4Str := "2.125.160.216"
	ipv6Str := "::ffff:027d:a0d8"
	queries := []any{ipv4Str, ipv6Str, net.ParseIP(ipv4Str), net.ParseIP(ipv6Str)}

	expectedCountry := map[string]any{
		"continent_code":       "EU",
		"continent_name":       "Europe",
		"country_code":         "GB",
		"country_name":         "United Kingdom",
		"is_in_european_union": false,
	}

	t.Run("GeoLite2Test/test_init", func(t *testing.T) {
		for _, g := range []*gis.GeoIP2{} {
			_ = g
		}
		g1, err := gis.NewGeoIP2(cityPath)
		testutil.AssertNoError(t, err)
		g2, err := gis.NewGeoIP2(geoDir, gis.GeoIP2Options{Cache: gis.GeoIP2ModeAuto, City: cityDB, Country: countryDB})
		testutil.AssertNoError(t, err)
		g3, err := gis.NewGeoIP2(countryPath)
		testutil.AssertNoError(t, err)
		for _, g := range []*gis.GeoIP2{g1, g2, g3} {
			if g.Path() == "" {
				t.Fatal("expected non-empty path")
			}
			_ = g.Close()
		}
		if _, err := gis.NewGeoIP2(cityPath, gis.GeoIP2Options{Cache: 23}); !errors.Is(err, gis.ErrGeoIP2) {
			t.Fatalf("expected ErrGeoIP2, got %v", err)
		}
		if _, err := gis.NewGeoIP2("foo", gis.GeoIP2Options{Cache: gis.GeoIP2ModeAuto}); !errors.Is(err, gis.ErrGeoIP2) {
			t.Fatalf("expected ErrGeoIP2, got %v", err)
		}
	})

	t.Run("GeoLite2Test/test_no_database_file", func(t *testing.T) {
		invalidPath := testutil.DataPath("invalid")
		_, err := gis.NewGeoIP2(invalidPath)
		if !errors.Is(err, gis.ErrGeoIP2) {
			t.Fatalf("expected ErrGeoIP2, got %v", err)
		}
	})

	t.Run("GeoLite2Test/test_bad_query", func(t *testing.T) {
		g, err := gis.NewGeoIP2(countryPath)
		testutil.AssertNoError(t, err)
		defer g.Close()
		if _, err := g.City(ipv4Str); !errors.Is(err, gis.ErrGeoIP2) {
			t.Fatalf("expected ErrGeoIP2 calling City on country DB, got %v", err)
		}
		for _, bad := range []any{123, 123.45, []byte{}, map[string]any{}} {
			if _, err := g.Country(bad); err == nil {
				t.Fatalf("expected error for bad query %T", bad)
			}
		}
	})

	t.Run("GeoLite2Test/test_country", func(t *testing.T) {
		g, err := gis.NewGeoIP2(countryPath)
		testutil.AssertNoError(t, err)
		defer g.Close()
		if g.IsCity() || !g.IsCountry() {
			t.Fatalf("unexpected flags IsCity=%v IsCountry=%v", g.IsCity(), g.IsCountry())
		}
		for _, q := range queries {
			got, err := g.Country(q)
			testutil.AssertNoError(t, err)
			if !reflect.DeepEqual(got, expectedCountry) {
				t.Fatalf("query %v: got %#v, want %#v", q, got, expectedCountry)
			}
			cc, _ := g.CountryCode(q)
			cn, _ := g.CountryName(q)
			if cc != "GB" || cn != "United Kingdom" {
				t.Fatalf("unexpected code/name: %v %v", cc, cn)
			}
		}
	})

	t.Run("GeoLite2Test/test_country_using_city_database", func(t *testing.T) {
		g, err := gis.NewGeoIP2(cityPath)
		testutil.AssertNoError(t, err)
		defer g.Close()
		if !g.IsCity() || g.IsCountry() {
			t.Fatalf("unexpected flags IsCity=%v IsCountry=%v", g.IsCity(), g.IsCountry())
		}
		for _, q := range queries {
			got, err := g.Country(q)
			testutil.AssertNoError(t, err)
			if !reflect.DeepEqual(got, expectedCountry) {
				t.Fatalf("got %#v", got)
			}
		}
	})

	t.Run("GeoLite2Test/test_city", func(t *testing.T) {
		g, err := gis.NewGeoIP2(cityPath)
		testutil.AssertNoError(t, err)
		defer g.Close()
		for _, q := range queries {
			got, err := g.City(q)
			testutil.AssertNoError(t, err)
			if got["city"] != "Boxford" || got["country_code"] != "GB" || got["postal_code"] != "OX1" || got["region_code"] != "ENG" || got["time_zone"] != "Europe/London" {
				t.Fatalf("unexpected city result: %#v", got)
			}
			geom, err := g.GEOS(q)
			testutil.AssertNoError(t, err)
			if geom.SRID() != 4326 {
				t.Fatalf("got srid %d", geom.SRID())
			}
			ll, _ := g.LonLat(q)
			latLon, _ := g.LatLon(q)
			if ll != [2]float64{-1.25, 51.75} || latLon != [2]float64{51.75, -1.25} {
				t.Fatalf("unexpected coords: %v %v", ll, latLon)
			}
		}
	})

	t.Run("GeoLite2Test/test_not_found", func(t *testing.T) {
		g1, err := gis.NewGeoIP2(countryPath)
		testutil.AssertNoError(t, err)
		g2, err := gis.NewGeoIP2(cityPath)
		testutil.AssertNoError(t, err)
		for _, q := range []string{"127.0.0.1", "::1"} {
			if _, err := g1.Country(q); !errors.Is(err, gis.ErrAddressNotFound) {
				t.Fatalf("expected ErrAddressNotFound for %s, got %v", q, err)
			}
			if _, err := g2.City(q); !errors.Is(err, gis.ErrAddressNotFound) {
				t.Fatalf("expected ErrAddressNotFound for %s, got %v", q, err)
			}
		}
	})

	t.Run("GeoLite2Test/test_del", func(t *testing.T) {
		g, err := gis.NewGeoIP2(cityPath)
		testutil.AssertNoError(t, err)
		if err := g.Close(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("GeoLite2Test/test_repr", func(t *testing.T) {
		g, err := gis.NewGeoIP2(cityPath)
		testutil.AssertNoError(t, err)
		rep := g.String()
		if !strings.Contains(rep, "<GeoIP2 [v") || !strings.Contains(rep, cityPath) {
			t.Fatalf("unexpected repr: %q", rep)
		}
	})

	t.Run("GeoLite2Test/test_coords_deprecation_warning", func(t *testing.T) {
		g, err := gis.NewGeoIP2(cityPath)
		testutil.AssertNoError(t, err)
		c, err := g.Coords(ipv4Str)
		testutil.AssertNoError(t, err)
		if c != [2]float64{-1.25, 51.75} {
			t.Fatalf("unexpected coords %v", c)
		}
	})

	t.Run("GeoLite2Test/test_open_deprecation_warning", func(t *testing.T) {
		g, err := gis.GeoIP2Open(cityPath, gis.GeoIP2ModeAuto)
		testutil.AssertNoError(t, err)
		_ = g.Close()
	})

	t.Run("ErrorTest/test_missing_path", func(t *testing.T) {
		if _, err := gis.NewGeoIP2(""); !errors.Is(err, gis.ErrGeoIP2) {
			t.Fatalf("expected ErrGeoIP2, got %v", err)
		}
	})

	t.Run("ErrorTest/test_unsupported_database", func(t *testing.T) {
		tmp := filepath.Join(t.TempDir(), "unsupported.mmdb")
		// Copy valid mmdb header or create test mmdb? Reuse GeoLite2-City-Test but replace database_type string in metadata!
		raw, err := os.ReadFile(cityPath)
		testutil.AssertNoError(t, err)
		patched := strings.ReplaceAll(string(raw), "GeoLite2-City", "GeoLite2-ASN!")
		err = os.WriteFile(tmp, []byte(patched), 0644)
		testutil.AssertNoError(t, err)
		if _, err := gis.NewGeoIP2(tmp); !errors.Is(err, gis.ErrGeoIP2) {
			t.Fatalf("expected ErrGeoIP2 for unsupported edition, got %v", err)
		}
	})
}
