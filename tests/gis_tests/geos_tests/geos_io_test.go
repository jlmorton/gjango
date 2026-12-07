package geos_tests

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGEOSIO(t *testing.T) {
	t.Run("GEOSIOTest/test01_wktreader", func(t *testing.T) {
		r := gis.NewWKTReader()
		g1, err := r.Read("POINT (23 5)")
		testutil.AssertNoError(t, err)
		if g1.GeomType() != "Point" {
			t.Fatalf("got %q", g1.GeomType())
		}
		g2, err := r.Read([]byte("POINT (23 5)"))
		testutil.AssertNoError(t, err)
		if !g1.Equals(g2) {
			t.Fatal("bytes/string WKT mismatch")
		}
		if _, err := r.Read(123); err == nil {
			t.Fatal("expected error for invalid WKTReader input")
		}
	})

	t.Run("GEOSIOTest/test02_wktwriter", func(t *testing.T) {
		g := testutil.MustGEOS(t, "POINT(1.5 2.5)")
		w := gis.NewWKTWriter()
		if !bytes.Contains(w.Write(g), []byte("POINT")) {
			t.Fatalf("unexpected WKT: %s", w.Write(g))
		}
		w3 := gis.NewWKTWriter()
		w3.OutDim = 3
		g3 := testutil.MustGEOS(t, "POINT Z (1 2 3)")
		if !bytes.Contains(w3.Write(g3), []byte("3")) {
			t.Fatalf("expected 3D coord in %s", w3.Write(g3))
		}
	})

	t.Run("GEOSIOTest/test_wktwriter_constructor_arguments", func(t *testing.T) {
		g := testutil.MustGEOS(t, "POINT Z (1.25 2.50 3.75)")
		w := &gis.WKTWriter{OutDim: 2, Trim: true, Precision: 1, HasPrecision: true}
		out := string(w.Write(g))
		if out != "POINT (1.3 2.5)" && out != "POINT (1.2 2.5)" {
			t.Fatalf("unexpected formatted WKT %q", out)
		}
	})

	t.Run("GEOSIOTest/test03_wkbreader", func(t *testing.T) {
		r := gis.NewWKBReader()
		pt := gis.MustPoint(5, 23)
		g1, err := r.Read(pt.WKB())
		testutil.AssertNoError(t, err)
		if !g1.Equals(pt) {
			t.Fatal("WKBReader roundtrip failed")
		}
		g2, err := r.Read(string(pt.Hex()))
		testutil.AssertNoError(t, err)
		if !g2.Equals(pt) {
			t.Fatal("Hex WKBReader roundtrip failed")
		}
	})

	t.Run("GEOSIOTest/test04_wkbwriter", func(t *testing.T) {
		w := gis.NewWKBWriter()
		pt := gis.NewPointWithSRID(1, 2, 4326)
		testutil.AssertNoError(t, w.SetByteOrder(0))
		w.IncludeSRID = true
		hx := w.WriteHex(pt)
		parsed, err := gis.NewGEOSGeometry(hx)
		testutil.AssertNoError(t, err)
		if parsed.SRID() != 4326 || !parsed.Equals(pt) {
			t.Fatalf("got srid=%d %v", parsed.SRID(), parsed.WKT())
		}
		if err := w.SetByteOrder(99); err == nil {
			t.Fatal("expected invalid byteorder error")
		}
	})

	t.Run("GEOSIOTest/test_wkt_writer_trim", func(t *testing.T) {
		g := gis.MustPoint(1, 2)
		w := &gis.WKTWriter{Trim: true}
		if got := string(w.Write(g)); got != "POINT (1 2)" {
			t.Fatalf("got %q", got)
		}
		w2 := &gis.WKTWriter{Trim: false}
		if got := string(w2.Write(g)); !bytes.Contains([]byte(got), []byte(".")) {
			t.Fatalf("expected trailing zeros without trim, got %q", got)
		}
	})

	t.Run("GEOSIOTest/test_wkt_writer_precision", func(t *testing.T) {
		g := gis.MustPoint(1.23456, 2.34567)
		w := &gis.WKTWriter{Precision: 2, HasPrecision: true, Trim: true}
		got := string(w.Write(g))
		if got != "POINT (1.23 2.35)" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("GEOSIOTest/test_empty_point_wkb", func(t *testing.T) {
		p := testutil.MustGEOS(t, "POINT EMPTY")
		parsed, err := gis.NewGEOSGeometry(p.WKB())
		testutil.AssertNoError(t, err)
		if !parsed.Empty() {
			t.Fatalf("expected empty point, got %s", parsed.WKT())
		}
		_ = hex.EncodeToString(p.WKB())
	})

	t.Run("GEOSIOTest/test_empty_polygon_wkb", func(t *testing.T) {
		p := testutil.MustGEOS(t, "POLYGON EMPTY")
		parsed, err := gis.NewGEOSGeometry(p.WKB())
		testutil.AssertNoError(t, err)
		if !parsed.Empty() || parsed.GeomType() != "Polygon" {
			t.Fatalf("expected empty polygon, got %s", parsed.WKT())
		}
	})
}
