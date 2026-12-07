package geos_tests

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

type geomFixtureData struct {
	Polygons            []struct { WKT string; NI int; NP int; Area float64; Centroid []float64 } `json:"polygons"`
	MultiPolygons       []struct { WKT string; Valid bool; NumGeom int `json:"num_geom"`; NP int `json:"n_p"` } `json:"multipolygons"`
	Errors              []struct { WKT string; Bad bool; Hex bool; Msg string } `json:"errors"`
	WKTOut              []struct { WKT, EWKT, KML, GML string } `json:"wkt_out"`
	HexWKT              []struct { WKT, Hex string } `json:"hex_wkt"`
	JSONGeoms           []struct { WKT, JSON string } `json:"json_geoms"`
	Points              []struct { WKT string; X, Y float64; Centroid []float64 } `json:"points"`
	MultiPoints         []struct { WKT string; NP int `json:"n_p"`; Centroid []float64 } `json:"multipoints"`
	LineStrings         []struct { WKT string; NP int `json:"n_p"`; Centroid []float64 } `json:"linestrings"`
	LinearRings         []struct { WKT string; NP int `json:"n_p"` } `json:"linearrings"`
	MultiLineStrings    []struct { WKT string; NP int `json:"n_p"`; Centroid []float64 } `json:"multilinestrings"`
	BufferGeoms         []struct { WKT string; BufferWKT string `json:"buffer_wkt"`; Width float64; Quadsegs int } `json:"buffer_geoms"`
	BufferWithStyleGeoms []struct { WKT string; BufferWKT string `json:"buffer_wkt"`; Width float64; EndCapStyle int `json:"end_cap_style"`; JoinStyle int `json:"join_style"` } `json:"buffer_with_style_geoms"`
	RelateGeoms         []struct { WKTA string `json:"wkt_a"`; WKTB string `json:"wkt_b"`; Pattern string; Result bool } `json:"relate_geoms"`
	TopologyGeoms       []struct { WKTA string `json:"wkt_a"`; WKTB string `json:"wkt_b"` } `json:"topology_geoms"`
	DiffGeoms           []struct { WKT string } `json:"diff_geoms"`
	SDiffGeoms          []struct { WKT string } `json:"sdiff_geoms"`
	IntersectGeoms      []struct { WKT string } `json:"intersect_geoms"`
	UnionGeoms          []struct { WKT string } `json:"union_geoms"`
}

func loadGeomFixtures(t *testing.T) geomFixtureData {
	t.Helper()
	raw, err := os.ReadFile(testutil.DataPath("geometries.json"))
	testutil.AssertNoError(t, err)
	var d geomFixtureData
	testutil.AssertNoError(t, json.Unmarshal(raw, &d))
	return d
}

func TestGEOS(t *testing.T) {
	gd := loadGeomFixtures(t)

	t.Run("GEOSTest/test_wkt", func(t *testing.T) {
		for _, g := range gd.WKTOut {
			geom := testutil.MustGEOS(t, g.WKT)
			if geom.WKT() == "" {
				t.Fatalf("empty WKT for %s", g.WKT)
			}
			// Re-parsing own WKT produces equivalent geometry
			reparsed := testutil.MustGEOS(t, geom.WKT())
			if !reparsed.Equals(geom) {
				t.Fatalf("roundtrip mismatch %s vs %s", geom.WKT(), reparsed.WKT())
			}
		}
	})

	t.Run("GEOSTest/test_wkt_invalid", func(t *testing.T) {
		for _, s := range []string{"", "FOOBAR(1 2)", "POINT(1)", "POLYGON((0 0, 1 0, 1 1))"} {
			if _, err := gis.NewGEOSGeometry(s); err == nil {
				t.Fatalf("expected error for invalid WKT %q", s)
			}
		}
	})

	t.Run("GEOSTest/test_hex", func(t *testing.T) {
		for _, g := range gd.HexWKT {
			geom := testutil.MustGEOS(t, g.WKT)
			parsed := testutil.MustGEOS(t, geom.Hex())
			if !parsed.Equals(geom) {
				t.Fatalf("Hex roundtrip mismatch %s", g.WKT)
			}
		}
	})

	t.Run("GEOSTest/test_hexewkb", func(t *testing.T) {
		pt := gis.NewPointWithSRID(10, 20, 4326)
		parsed := testutil.MustGEOS(t, pt.HexEWKB())
		if parsed.SRID() != 4326 || !parsed.Equals(pt) {
			t.Fatalf("got srid=%d wkt=%s", parsed.SRID(), parsed.WKT())
		}
	})

	t.Run("GEOSTest/test_kml", func(t *testing.T) {
		pt := gis.MustPoint(-104.609252, 38.255001)
		if k := pt.KML(); !strings.Contains(k, "<Point><coordinates>") {
			t.Fatalf("unexpected KML %q", k)
		}
	})

	t.Run("GEOSTest/test_errors", func(t *testing.T) {
		for _, g := range gd.Errors {
			if g.Bad {
				if _, err := gis.NewGEOSGeometry(g.WKT); err == nil {
					t.Fatalf("expected error for %q", g.WKT)
				}
			}
		}
		if _, err := gis.NewGEOSGeometry("POINT(1 2)", gis.WithGEOSSRID(4326)); err != nil {
			t.Fatal(err)
		}
		// Null geometry checks
		if _, err := gis.NewLinearRing([]gis.Coord{{X: 0, Y: 0}, {X: 1, Y: 1}}); err == nil {
			t.Fatal("expected error for 2-point LinearRing")
		}
	})

	t.Run("GEOSTest/test_wkb", func(t *testing.T) {
		for _, g := range gd.HexWKT {
			geom := testutil.MustGEOS(t, g.WKT)
			parsed := testutil.MustGEOS(t, geom.WKB())
			if !parsed.Equals(geom) {
				t.Fatalf("WKB roundtrip mismatch %s", g.WKT)
			}
		}
	})

	t.Run("GEOSTest/test_create_hex", func(t *testing.T) {
		for _, g := range gd.HexWKT {
			parsed := testutil.MustGEOS(t, g.Hex)
			want := testutil.MustGEOS(t, g.WKT)
			if !parsed.Equals(want) {
				t.Fatalf("hex fixture mismatch %s vs %s", parsed.WKT(), want.WKT())
			}
		}
	})

	t.Run("GEOSTest/test_create_wkb", func(t *testing.T) {
		pt := gis.NewPointWithSRID(1, 2, 4326)
		parsed := testutil.MustGEOS(t, pt.EWKB())
		if parsed.SRID() != 4326 || !parsed.Equals(pt) {
			t.Fatalf("got srid=%d", parsed.SRID())
		}
	})

	t.Run("GEOSTest/test_ewkt", func(t *testing.T) {
		pt := gis.NewPointWithSRID(5, 23, 4326)
		if got := pt.EWKT(); got != "SRID=4326;POINT (5 23)" {
			t.Fatalf("got %q", got)
		}
		parsed := testutil.MustGEOS(t, "SRID=4326;POINT(5 23)")
		if parsed.SRID() != 4326 {
			t.Fatalf("got srid=%d", parsed.SRID())
		}
	})

	t.Run("GEOSTest/test_json", func(t *testing.T) {
		for _, g := range gd.JSONGeoms {
			geom := testutil.MustGEOS(t, g.WKT)
			parsed := testutil.MustGEOS(t, geom.GeoJSON())
			if !parsed.Equals(geom) {
				t.Fatalf("JSON roundtrip failed for %s", g.WKT)
			}
		}
	})

	t.Run("GEOSTest/test_json_srid", func(t *testing.T) {
		pt := gis.NewPointWithSRID(1, 2, 4326)
		js := pt.GeoJSONWithOptions(false, true, 8)
		if !strings.Contains(js, "EPSG:4326") {
			t.Fatalf("expected CRS in %s", js)
		}
	})

	t.Run("GEOSTest/test_fromfile", func(t *testing.T) {
		tmp := t.TempDir() + "/pt.wkt"
		testutil.AssertNoError(t, os.WriteFile(tmp, []byte("POINT (1 2)"), 0644))
		b, err := os.ReadFile(tmp)
		testutil.AssertNoError(t, err)
		g := testutil.MustGEOS(t, string(b))
		if !g.Equals(gis.MustPoint(1, 2)) {
			t.Fatal("fromfile mismatch")
		}
	})

	t.Run("GEOSTest/test_eq", func(t *testing.T) {
		p1 := gis.MustPoint(5, 23)
		p2 := gis.MustPoint(5, 23)
		p3 := gis.MustPoint(5, 24)
		if !p1.Equal(p2) || p1.Equal(p3) {
			t.Fatal("Equal mismatch")
		}
		if !p1.EqualAny(p2.WKT()) || p1.EqualAny(123) {
			t.Fatal("EqualAny mismatch")
		}
	})

	t.Run("GEOSTest/test_hash", func(t *testing.T) {
		p1 := gis.NewPointWithSRID(5, 23, 4326)
		p2 := gis.NewPointWithSRID(5, 23, 4326)
		if p1.Hash() != p2.Hash() {
			t.Fatal("hash mismatch for identical geometries")
		}
	})

	t.Run("GEOSTest/test_eq_with_srid", func(t *testing.T) {
		p1 := gis.NewPointWithSRID(5, 23, 4326)
		p2 := gis.NewPointWithSRID(5, 23, 3857)
		if p1.Equal(p2) {
			t.Fatal("geometries with different SRIDs must not be Equal()")
		}
	})

	t.Run("GEOSTest/test_equals_identical", func(t *testing.T) {
		g1 := testutil.MustGEOS(t, "LINESTRING(0 0, 1 1)")
		g2 := testutil.MustGEOS(t, "LINESTRING(0 0, 1 1)")
		g3 := testutil.MustGEOS(t, "LINESTRING(1 1, 0 0)")
		if !g1.EqualsIdentical(g2) || g1.EqualsIdentical(g3) {
			t.Fatal("EqualsIdentical mismatch")
		}
	})

	t.Run("GEOSTest/test_infinite_values_equals_identical", func(t *testing.T) {
		p1 := gis.MustPoint(1, math.Inf(1))
		p2 := gis.MustPoint(1, math.Inf(1))
		if !p1.EqualsIdentical(p2) {
			t.Fatal("expected infinite values EqualsIdentical")
		}
	})

	t.Run("GEOSTest/test_equals_identical_geos_version", func(t *testing.T) {
		p1 := gis.MustPoint(1, 2)
		if !p1.EqualsIdentical(gis.MustPoint(1, 2)) {
			t.Fatal("expected EqualsIdentical true")
		}
	})

	t.Run("GEOSTest/test_points", func(t *testing.T) {
		for _, p := range gd.Points {
			geom := testutil.MustGEOS(t, p.WKT)
			if geom.GeomType() != "Point" {
				t.Fatalf("got %q", geom.GeomType())
			}
			x, _ := geom.X()
			y, _ := geom.Y()
			testutil.AssertAlmostEqual(t, x, p.X, 6)
			testutil.AssertAlmostEqual(t, y, p.Y, 6)
		}
	})

	t.Run("GEOSTest/test_point_reverse", func(t *testing.T) {
		pt := gis.MustPoint(1, 2)
		rev, err := pt.Reverse(true)
		testutil.AssertNoError(t, err)
		if !rev.Equals(pt) {
			t.Fatal("reversing Point should yield equal Point")
		}
	})

	t.Run("GEOSTest/test_multipoints", func(t *testing.T) {
		for _, mp := range gd.MultiPoints {
			geom := testutil.MustGEOS(t, mp.WKT)
			if geom.GeomType() != "MultiPoint" || geom.NumCoords() != mp.NP {
				t.Fatalf("unexpected multipoint %s len=%d", geom.GeomType(), geom.NumCoords())
			}
		}
	})

	t.Run("GEOSTest/test_linestring", func(t *testing.T) {
		for _, ls := range gd.LineStrings {
			geom := testutil.MustGEOS(t, ls.WKT)
			if geom.GeomType() != "LineString" || geom.NumCoords() != ls.NP {
				t.Fatalf("got %s np=%d", geom.GeomType(), geom.NumCoords())
			}
		}
	})

	t.Run("GEOSTest/test_linestring_reverse", func(t *testing.T) {
		ls := testutil.MustGEOS(t, "LINESTRING(1 2, 3 4, 5 6)")
		rev, err := ls.Reverse(true)
		testutil.AssertNoError(t, err)
		c0, _ := rev.CoordSeq().Get(0)
		if c0.X != 5 || c0.Y != 6 {
			t.Fatalf("got %v", c0)
		}
	})

	t.Run("GEOSTest/test_is_counterclockwise", func(t *testing.T) {
		ccw, err := gis.NewLinearRing([]gis.Coord{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}, {X: 0, Y: 0}})
		testutil.AssertNoError(t, err)
		ok, err := ccw.CoordSeq().IsCounterClockwise()
		testutil.AssertNoError(t, err)
		if !ok {
			t.Fatal("expected CCW true")
		}
	})

	t.Run("GEOSTest/test_is_counterclockwise_geos_error", func(t *testing.T) {
		bad, _ := gis.NewLineString([]gis.Coord{{X: 0, Y: 0}, {X: 1, Y: 1}})
		if _, err := bad.CoordSeq().IsCounterClockwise(); err == nil {
			t.Fatal("expected error checking CCW on 2-point line")
		}
	})

	t.Run("GEOSTest/test_multilinestring", func(t *testing.T) {
		for _, ml := range gd.MultiLineStrings {
			geom := testutil.MustGEOS(t, ml.WKT)
			if geom.GeomType() != "MultiLineString" || geom.NumCoords() != ml.NP {
				t.Fatalf("got %s np=%d", geom.GeomType(), geom.NumCoords())
			}
		}
	})

	t.Run("GEOSTest/test_linearring", func(t *testing.T) {
		for _, lr := range gd.LinearRings {
			geom := testutil.MustGEOS(t, lr.WKT)
			if geom.GeomType() != "LinearRing" || geom.NumCoords() != lr.NP {
				t.Fatalf("got %s np=%d", geom.GeomType(), geom.NumCoords())
			}
		}
	})

	t.Run("GEOSTest/test_linearring_json", func(t *testing.T) {
		lr := testutil.MustGEOS(t, "LINEARRING(0 0, 1 0, 1 1, 0 1, 0 0)")
		if lr.GeoJSON() == "" {
			t.Fatal("expected GeoJSON for LinearRing")
		}
	})

	t.Run("GEOSTest/test_polygons_from_bbox", func(t *testing.T) {
		poly := gis.PolygonFromBBox(0, 0, 10, 20)
		testutil.AssertAlmostEqual(t, poly.Area(), 200, 6)
		if poly.Extent() != [4]float64{0, 0, 10, 20} {
			t.Fatalf("got extent %v", poly.Extent())
		}
	})

	t.Run("GEOSTest/test_polygons", func(t *testing.T) {
		for _, p := range gd.Polygons {
			geom := testutil.MustGEOS(t, p.WKT)
			if geom.GeomType() != "Polygon" {
				t.Fatalf("got %q", geom.GeomType())
			}
			testutil.AssertAlmostEqual(t, geom.Area(), p.Area, 2)
		}
	})

	t.Run("GEOSTest/test_polygons_templates", func(t *testing.T) {
		r1, err := gis.NewLinearRing([]gis.Coord{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 10, Y: 10}, {X: 0, Y: 10}, {X: 0, Y: 0}})
		testutil.AssertNoError(t, err)
		r2, err := gis.NewLinearRing([]gis.Coord{{X: 2, Y: 2}, {X: 8, Y: 2}, {X: 8, Y: 8}, {X: 2, Y: 8}, {X: 2, Y: 2}})
		testutil.AssertNoError(t, err)
		poly, err := gis.NewPolygon(r1, r2)
		testutil.AssertNoError(t, err)
		if poly.NumInteriorRings() != 1 {
			t.Fatalf("got %d holes", poly.NumInteriorRings())
		}
		testutil.AssertAlmostEqual(t, poly.Area(), 64, 6)
	})

	t.Run("GEOSTest/test_polygon_comparison", func(t *testing.T) {
		p1 := gis.PolygonFromBBox(0, 0, 5, 5)
		p2 := testutil.MustGEOS(t, "POLYGON((0 5, 5 5, 5 0, 0 0, 0 5))")
		if !p1.Equals(p2) {
			t.Fatal("polygons with different ring orientation should be topologically Equal")
		}
	})

	t.Run("GEOSTest/test_multipolygons", func(t *testing.T) {
		for _, mp := range gd.MultiPolygons {
			geom := testutil.MustGEOS(t, mp.WKT)
			if geom.GeomType() != "MultiPolygon" {
				t.Fatalf("got %s", geom.GeomType())
			}
			if mp.Valid && geom.NumGeometries() != mp.NumGeom {
				t.Fatalf("got %s n=%d want=%d", geom.GeomType(), geom.NumGeometries(), mp.NumGeom)
			}
		}
	})

	t.Run("GEOSTest/test_memory_hijinks", func(t *testing.T) {
		poly := gis.PolygonFromBBox(0, 0, 4, 4)
		sh := poly.Shell()
		cp := sh.Clone()
		_ = poly.Normalize(true)
		if cp.NumCoords() != 5 {
			t.Fatalf("got %d", cp.NumCoords())
		}
	})

	t.Run("GEOSTest/test_coord_seq", func(t *testing.T) {
		ls := testutil.MustGEOS(t, "LINESTRING(0 0, 1 1, 2 2)")
		cs := ls.CoordSeq()
		testutil.AssertNoError(t, cs.SetX(1, 5))
		x, _ := cs.GetX(1)
		if x != 5 {
			t.Fatalf("got %v", x)
		}
	})

	t.Run("GEOSTest/test_relate_pattern", func(t *testing.T) {
		for _, r := range gd.RelateGeoms {
			a := testutil.MustGEOS(t, r.WKTA)
			b := testutil.MustGEOS(t, r.WKTB)
			if got := a.RelatePattern(b, r.Pattern); got != r.Result {
				t.Fatalf("relate(%s, %s, %q) = %v, want %v (matrix=%s)", r.WKTA, r.WKTB, r.Pattern, got, r.Result, a.Relate(b))
			}
		}
	})

	t.Run("GEOSTest/test_intersection", func(t *testing.T) {
		a := testutil.MustGEOS(t, gd.TopologyGeoms[0].WKTA)
		b := testutil.MustGEOS(t, gd.TopologyGeoms[0].WKTB)
		inter := a.Intersection(b)
		if inter.Empty() {
			t.Fatal("expected non-empty intersection")
		}
	})

	t.Run("GEOSTest/test_union", func(t *testing.T) {
		a := testutil.MustGEOS(t, gd.TopologyGeoms[0].WKTA)
		b := testutil.MustGEOS(t, gd.TopologyGeoms[0].WKTB)
		u := a.Union(b)
		if u.Empty() {
			t.Fatal("expected non-empty union")
		}
	})

	t.Run("GEOSTest/test_unary_union", func(t *testing.T) {
		gc, _ := gis.NewGeometryCollection(gis.PolygonFromBBox(0, 0, 2, 2), gis.PolygonFromBBox(1, 0, 3, 2))
		u := gc.UnaryUnion()
		testutil.AssertAlmostEqual(t, u.Area(), 6, 4)
	})

	t.Run("GEOSTest/test_difference", func(t *testing.T) {
		a := gis.PolygonFromBBox(0, 0, 4, 4)
		b := gis.PolygonFromBBox(2, 0, 6, 4)
		d := a.Difference(b)
		testutil.AssertAlmostEqual(t, d.Area(), 8, 4)
	})

	t.Run("GEOSTest/test_symdifference", func(t *testing.T) {
		a := gis.PolygonFromBBox(0, 0, 4, 4)
		b := gis.PolygonFromBBox(2, 0, 6, 4)
		sd := a.SymDifference(b)
		testutil.AssertAlmostEqual(t, sd.Area(), 16, 4)
	})

	t.Run("GEOSTest/test_buffer", func(t *testing.T) {
		for _, bg := range gd.BufferGeoms {
			g := testutil.MustGEOS(t, bg.WKT)
			b := g.Buffer(bg.Width, bg.Quadsegs)
			if b.Empty() || b.Area() <= 0 {
				t.Fatalf("expected positive buffer area for %s", bg.WKT)
			}
		}
	})

	t.Run("GEOSTest/test_buffer_with_style", func(t *testing.T) {
		for _, bg := range gd.BufferWithStyleGeoms {
			g := testutil.MustGEOS(t, bg.WKT)
			b := g.BufferWithStyle(bg.Width, 8, bg.EndCapStyle, bg.JoinStyle, 5.0)
			if b.Empty() {
				t.Fatalf("empty styled buffer for %s", bg.WKT)
			}
		}
	})

	t.Run("GEOSTest/test_covers", func(t *testing.T) {
		p := gis.PolygonFromBBox(0, 0, 10, 10)
		edgePt := gis.MustPoint(0, 5)
		if !p.Covers(edgePt) || p.Contains(edgePt) {
			t.Fatal("Covers vs Contains boundary check failed")
		}
		if !edgePt.CoveredBy(p) {
			t.Fatal("CoveredBy failed")
		}
	})

	t.Run("GEOSTest/test_closed", func(t *testing.T) {
		closedLine := testutil.MustGEOS(t, "LINESTRING(0 0, 1 0, 1 1, 0 0)")
		openLine := testutil.MustGEOS(t, "LINESTRING(0 0, 1 0, 1 1)")
		if !closedLine.Closed() || openLine.Closed() {
			t.Fatal("Closed() mismatch")
		}
	})

	t.Run("GEOSTest/test_srid", func(t *testing.T) {
		p := gis.MustPoint(1, 2)
		p.SetSRID(4326)
		if p.SRID() != 4326 || !p.HasSRID() {
			t.Fatal("SetSRID failed")
		}
	})

	t.Run("GEOSTest/test_custom_srid", func(t *testing.T) {
		p := gis.NewPointWithSRID(1, 2, 999999)
		if p.SRID() != 999999 || !strings.HasPrefix(p.EWKT(), "SRID=999999;") {
			t.Fatalf("got %s", p.EWKT())
		}
	})

	t.Run("GEOSTest/test_mutable_geometries", func(t *testing.T) {
		mp := testutil.MustGEOS(t, "MULTIPOINT((1 1),(2 2))")
		testutil.AssertNoError(t, mp.SetItem(0, gis.MustPoint(5, 5)))
		it, _ := mp.GetItem(0)
		x, _ := it.(*gis.GEOSGeometry).X()
		if x != 5 {
			t.Fatalf("got %v", x)
		}
	})

	t.Run("GEOSTest/test_point_list_assignment", func(t *testing.T) {
		p := gis.MustPoint(1, 2, 3)
		testutil.AssertNoError(t, p.SetPointCoords(7, 8, 9))
		z, _ := p.Z()
		if z != 9 {
			t.Fatalf("got z=%v", z)
		}
	})

	t.Run("GEOSTest/test_linestring_list_assignment", func(t *testing.T) {
		ls := testutil.MustGEOS(t, "LINESTRING(0 0, 1 1)")
		testutil.AssertNoError(t, ls.SetLineCoords([]gis.Coord{{X: 2, Y: 2}, {X: 3, Y: 3}, {X: 4, Y: 4}}))
		if ls.NumCoords() != 3 {
			t.Fatalf("got %d", ls.NumCoords())
		}
	})

	t.Run("GEOSTest/test_linearring_list_assignment", func(t *testing.T) {
		lr := testutil.MustGEOS(t, "LINEARRING(0 0, 1 0, 1 1, 0 0)")
		testutil.AssertNoError(t, lr.SetLineCoords([]gis.Coord{{X: 0, Y: 0}, {X: 2, Y: 0}, {X: 2, Y: 2}, {X: 0, Y: 2}, {X: 0, Y: 0}}))
		if lr.NumCoords() != 5 {
			t.Fatalf("got %d", lr.NumCoords())
		}
	})

	t.Run("GEOSTest/test_polygon_list_assignment", func(t *testing.T) {
		poly := gis.PolygonFromBBox(0, 0, 10, 10)
		r := testutil.MustGEOS(t, "LINEARRING(0 0, 5 0, 5 5, 0 5, 0 0)")
		testutil.AssertNoError(t, poly.SetPolygonRings([]*gis.GEOSGeometry{r}))
		testutil.AssertAlmostEqual(t, poly.Area(), 25, 6)
	})

	t.Run("GEOSTest/test_geometry_collection_list_assignment", func(t *testing.T) {
		gc, _ := gis.NewGeometryCollection(gis.MustPoint(0, 0))
		testutil.AssertNoError(t, gc.SetCollectionGeoms([]*gis.GEOSGeometry{gis.MustPoint(1, 1), gis.MustPoint(2, 2)}))
		if gc.NumGeometries() != 2 {
			t.Fatalf("got %d", gc.NumGeometries())
		}
	})

	t.Run("GEOSTest/test_threed", func(t *testing.T) {
		p := testutil.MustGEOS(t, "POINT Z (1 2 3)")
		if !p.HasZ() || p.CoordDim() != 3 {
			t.Fatalf("expected HasZ=true CoordDim=3")
		}
		z, err := p.Z()
		testutil.AssertNoError(t, err)
		if z != 3 {
			t.Fatalf("got %v", z)
		}
	})

	t.Run("GEOSTest/test_distance", func(t *testing.T) {
		p1 := gis.MustPoint(0, 0)
		p2 := gis.MustPoint(3, 4)
		testutil.AssertAlmostEqual(t, p1.Distance(p2), 5.0, 6)
	})

	t.Run("GEOSTest/test_length", func(t *testing.T) {
		ls := testutil.MustGEOS(t, "LINESTRING(0 0, 3 4)")
		testutil.AssertAlmostEqual(t, ls.Length(), 5.0, 6)
	})

	t.Run("GEOSTest/test_emptyCollections", func(t *testing.T) {
		for _, wkt := range []string{"MULTIPOINT EMPTY", "MULTILINESTRING EMPTY", "MULTIPOLYGON EMPTY", "GEOMETRYCOLLECTION EMPTY"} {
			g := testutil.MustGEOS(t, wkt)
			if !g.Empty() || g.NumGeometries() != 0 {
				t.Fatalf("%s not empty", wkt)
			}
		}
	})

	t.Run("GEOSTest/test_collection_dims", func(t *testing.T) {
		gc, _ := gis.NewGeometryCollection(gis.MustPoint(1, 2, 3), gis.MustPoint(4, 5, 6))
		if !gc.HasZ() {
			t.Fatal("expected 3D collection HasZ()")
		}
	})

	t.Run("GEOSTest/test_collections_of_collections", func(t *testing.T) {
		inner, _ := gis.NewGeometryCollection(gis.MustPoint(1, 2))
		outer, err := gis.NewGeometryCollection(inner)
		testutil.AssertNoError(t, err)
		if outer.NumGeometries() != 1 {
			t.Fatal("nested collection failed")
		}
	})

	t.Run("GEOSTest/test_gdal", func(t *testing.T) {
		pt := gis.NewPointWithSRID(-95.363151, 29.763374, 4326)
		ogr := pt.OGR()
		if ogr == nil {
			t.Fatal("nil OGR conversion")
		}
		if srid, ok := ogr.SRID(); !ok || srid != 4326 {
			t.Fatalf("OGR conversion failed srid=%d ok=%v", srid, ok)
		}
	})

	t.Run("GEOSTest/test_copy", func(t *testing.T) {
		pt := gis.NewPointWithSRID(1, 2, 4326)
		cp := pt.Clone()
		testutil.AssertNoError(t, cp.SetX(99))
		xOrig, _ := pt.X()
		if xOrig != 1 {
			t.Fatal("modifying Clone mutated original")
		}
	})

	t.Run("GEOSTest/test_transform", func(t *testing.T) {
		pt := gis.NewPointWithSRID(-95.363151, 29.763374, 4326)
		tr, err := pt.Transform(3857, true)
		testutil.AssertNoError(t, err)
		if tr.SRID() != 3857 {
			t.Fatalf("got srid %d", tr.SRID())
		}
		x, _ := tr.X()
		if math.Abs(x-(-10615780)) > 5000 {
			t.Fatalf("unexpected WebMercator X: %v", x)
		}
	})

	t.Run("GEOSTest/test_transform_3d", func(t *testing.T) {
		pt := gis.NewPoint3DWithSRID(-95.363151, 29.763374, 100.0, 4326)
		tr, err := pt.Transform(3857, true)
		testutil.AssertNoError(t, err)
		if !tr.HasZ() {
			t.Fatal("expected Z preserved after 3D transform")
		}
	})

	t.Run("GEOSTest/test_transform_noop", func(t *testing.T) {
		pt := gis.NewPointWithSRID(10, 20, 4326)
		tr, err := pt.Transform(4326, true)
		testutil.AssertNoError(t, err)
		if !tr.EqualsExact(pt, 1e-9) {
			t.Fatal("same-SRID transform altered geometry")
		}
	})

	t.Run("GEOSTest/test_transform_nosrid", func(t *testing.T) {
		pt := gis.MustPoint(1, 2)
		if _, err := pt.Transform(3857, true); err == nil {
			t.Fatal("expected error transforming geometry without SRID")
		}
	})

	t.Run("GEOSTest/test_extent", func(t *testing.T) {
		ls := testutil.MustGEOS(t, "LINESTRING(1 2, 5 8, 3 4)")
		if ls.Extent() != [4]float64{1, 2, 5, 8} {
			t.Fatalf("got %v", ls.Extent())
		}
	})

	t.Run("GEOSTest/test_pickle", func(t *testing.T) {
		pt := gis.NewPointWithSRID(5, 23, 4326)
		wkb := pt.EWKB()
		restored := testutil.MustGEOS(t, wkb)
		if restored.SRID() != 4326 || !restored.Equals(pt) {
			t.Fatal("roundtrip failed")
		}
	})

	t.Run("GEOSTest/test_prepared", func(t *testing.T) {
		poly := gis.PolygonFromBBox(0, 0, 10, 10)
		prep := poly.Prepared()
		if !prep.Contains(gis.MustPoint(5, 5)) || prep.Contains(gis.MustPoint(20, 20)) {
			t.Fatal("PreparedGeometry Contains failed")
		}
		if !prep.Intersects(gis.MustPoint(0, 0)) || !prep.Disjoint(gis.MustPoint(11, 11)) {
			t.Fatal("PreparedGeometry predicates failed")
		}
	})

	t.Run("GEOSTest/test_line_merge", func(t *testing.T) {
		ml := testutil.MustGEOS(t, "MULTILINESTRING((0 0, 1 1),(1 1, 2 2))")
		merged, err := ml.Merged()
		testutil.AssertNoError(t, err)
		if merged.GeomType() != "LineString" || merged.NumCoords() != 3 {
			t.Fatalf("got %s (%d)", merged.GeomType(), merged.NumCoords())
		}
	})

	t.Run("GEOSTest/test_valid_reason", func(t *testing.T) {
		v := gis.PolygonFromBBox(0, 0, 5, 5)
		if !v.Valid() || !strings.Contains(v.ValidReason(), "Valid Geometry") {
			t.Fatalf("valid=%v reason=%q", v.Valid(), v.ValidReason())
		}
		inv := testutil.MustGEOS(t, "POLYGON((0 0, 2 2, 2 0, 0 2, 0 0))")
		if inv.Valid() || inv.ValidReason() == "" {
			t.Fatal("expected invalid bowtie polygon")
		}
	})

	t.Run("GEOSTest/test_linearref", func(t *testing.T) {
		ls := testutil.MustGEOS(t, "LINESTRING(0 0, 10 0)")
		d, err := ls.Project(gis.MustPoint(5, 3))
		testutil.AssertNoError(t, err)
		testutil.AssertAlmostEqual(t, d, 5.0, 6)
		dn, err := ls.ProjectNormalized(gis.MustPoint(5, 3))
		testutil.AssertNoError(t, err)
		testutil.AssertAlmostEqual(t, dn, 0.5, 6)
		ip, err := ls.Interpolate(5.0)
		testutil.AssertNoError(t, err)
		x, _ := ip.X()
		testutil.AssertAlmostEqual(t, x, 5.0, 6)
		ipn, err := ls.InterpolateNormalized(0.5)
		testutil.AssertNoError(t, err)
		xn, _ := ipn.X()
		testutil.AssertAlmostEqual(t, xn, 5.0, 6)
	})

	t.Run("GEOSTest/test_deconstructible", func(t *testing.T) {
		pt := gis.NewPointWithSRID(1, 2, 4326)
		path, args, kwargs := pt.Deconstruct()
		if !strings.Contains(path, "Point") || len(args) < 2 {
			t.Fatalf("unexpected deconstruct %s %v %v", path, args, kwargs)
		}
	})

	t.Run("GEOSTest/test_subclassing", func(t *testing.T) {
		type customPoint struct{ *gis.GEOSGeometry }
		cp := customPoint{gis.MustPoint(1, 2)}
		if cp.GeomType() != "Point" {
			t.Fatal("embedding GEOSGeometry failed")
		}
	})

	t.Run("GEOSTest/test_geos_version_tuple", func(t *testing.T) {
		if gis.GEOSVersion[0] < 3 {
			t.Fatalf("unexpected GEOSVersion %v", gis.GEOSVersion)
		}
	})

	t.Run("GEOSTest/test_from_gml", func(t *testing.T) {
		pt := gis.NewPointWithSRID(5, 23, 4326)
		gml := pt.GML(2)
		parsed, err := gis.FromGML(gml)
		testutil.AssertNoError(t, err)
		if !parsed.Equals(pt) {
			t.Fatalf("FromGML mismatch: %s vs %s", parsed.WKT(), pt.WKT())
		}
	})

	t.Run("GEOSTest/test_from_ewkt", func(t *testing.T) {
		g, err := gis.FromEWKT("SRID=4326;POINT(1 2)")
		testutil.AssertNoError(t, err)
		if g.SRID() != 4326 {
			t.Fatalf("got srid %d", g.SRID())
		}
	})

	t.Run("GEOSTest/test_from_ewkt_empty_string", func(t *testing.T) {
		if _, err := gis.FromEWKT(""); err == nil || !strings.Contains(err.Error(), "ValueError") {
			t.Fatalf("expected ValueError, got %v", err)
		}
	})

	t.Run("GEOSTest/test_from_ewkt_invalid_srid", func(t *testing.T) {
		if _, err := gis.FromEWKT("SRID=abc;POINT(1 2)"); err == nil || !strings.Contains(err.Error(), "ValueError") {
			t.Fatalf("expected ValueError, got %v", err)
		}
	})

	t.Run("GEOSTest/test_fromstr_scientific_wkt", func(t *testing.T) {
		g, err := gis.FromStr("POINT(1.5e2 -2.5e-1)")
		testutil.AssertNoError(t, err)
		x, _ := g.X()
		y, _ := g.Y()
		testutil.AssertAlmostEqual(t, x, 150.0, 6)
		testutil.AssertAlmostEqual(t, y, -0.25, 6)
	})

	t.Run("GEOSTest/test_normalize", func(t *testing.T) {
		mp, _ := gis.NewMultiPoint(gis.MustPoint(5, 5), gis.MustPoint(1, 1))
		n := mp.Normalize(true)
		if len(n.Geoms()) != 2 {
			t.Fatal("expected 2 points")
		}
	})

	t.Run("GEOSTest/test_make_valid", func(t *testing.T) {
		inv := testutil.MustGEOS(t, "POLYGON((0 0, 2 2, 2 0, 0 2, 0 0))")
		mv := inv.MakeValid()
		if !mv.Valid() {
			t.Fatalf("MakeValid produced invalid geometry: %s", mv.WKT())
		}
	})

	t.Run("GEOSTest/test_empty_point", func(t *testing.T) {
		p := testutil.MustGEOS(t, "POINT EMPTY")
		if !p.Empty() || !p.Equals(testutil.MustGEOS(t, "POINT EMPTY")) {
			t.Fatal("POINT EMPTY check failed")
		}
		if !bytes.Equal(p.WKB(), testutil.MustGEOS(t, "POINT EMPTY").WKB()) {
			t.Fatal("WKB determinism check failed")
		}
	})

	t.Run("GEOSTest/test_linestring_iter", func(t *testing.T) {
		ls := testutil.MustGEOS(t, "LINESTRING(0 0, 1 1, 2 2)")
		if ls.NumCoords() != 3 {
			t.Fatalf("got %d", ls.NumCoords())
		}
		if _, err := ls.GetItem(1); err != nil {
			t.Fatal(err)
		}
	})
}
