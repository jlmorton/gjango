package gdal_tests

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

type ogrFixtureData struct {
	WKTOut        []struct{ WKT, EWKT, KML, GML string } `json:"wkt_out"`
	HexWKT        []struct{ WKT, Hex string }            `json:"hex_wkt"`
	JSONGeoms     []struct{ WKT, JSON string }           `json:"json_geoms"`
	Points        []struct{ WKT string; X, Y float64 }   `json:"points"`
	MultiPoints   []struct{ WKT string }                 `json:"multipoints"`
	LineStrings   []struct{ WKT string }                 `json:"linestrings"`
	LinearRings   []struct{ WKT string }                 `json:"linearrings"`
	MultiLineStrings []struct{ WKT string }              `json:"multilinestrings"`
	Polygons      []struct{ WKT string; Area float64 }   `json:"polygons"`
	MultiPolygons []struct{ WKT string }                 `json:"multipolygons"`
	TopologyGeoms []struct {
		WKTA string `json:"wkt_a"`
		WKTB string `json:"wkt_b"`
	} `json:"topology_geoms"`
	CurvedGeoms []struct {
		WKT  string
		Name string
		Num  int
	} `json:"curved_geoms"`
}

func loadOGRFixtures(t *testing.T) ogrFixtureData {
	t.Helper()
	raw, err := os.ReadFile(testutil.DataPath("geometries.json"))
	testutil.AssertNoError(t, err)
	var d ogrFixtureData
	testutil.AssertNoError(t, json.Unmarshal(raw, &d))
	return d
}

func mustOGR(t *testing.T, input any, srs ...any) *gis.OGRGeometry {
	t.Helper()
	g, err := gis.NewOGRGeometry(input, srs...)
	if err != nil {
		t.Fatalf("NewOGRGeometry(%v) failed: %v", input, err)
	}
	return g
}

func TestOGRGeom(t *testing.T) {
	gd := loadOGRFixtures(t)

	t.Run("OGRGeomTest/test_geomtype", func(t *testing.T) {
		for _, name := range []string{"Point", "LineString", "Polygon", "MultiPoint", "MultiLineString", "MultiPolygon", "GeometryCollection"} {
			gt, err := gis.NewOGRGeomType(name)
			testutil.AssertNoError(t, err)
			if gt.Name != name {
				t.Fatalf("got %q, want %q", gt.Name, name)
			}
		}
	})

	t.Run("OGRGeomTest/test_geom_type_repr", func(t *testing.T) {
		gt, _ := gis.NewOGRGeomType("Point")
		if gt.String() != "Point" || !strings.Contains(gt.Django(), "Point") {
			t.Fatalf("got %q %q", gt.String(), gt.Django())
		}
	})

	t.Run("OGRGeomTest/test_geomtype_25d", func(t *testing.T) {
		gt, err := gis.NewOGRGeomType("POINT25D")
		testutil.AssertNoError(t, err)
		if gt.Django() != "PointField" {
			t.Fatalf("got %q", gt.Django())
		}
	})

	t.Run("OGRGeomTest/test_wkt", func(t *testing.T) {
		for _, g := range gd.WKTOut {
			og := mustOGR(t, g.WKT)
			if og.WKT() == "" {
				t.Fatalf("empty WKT for %s", g.WKT)
			}
		}
	})

	t.Run("OGRGeomTest/test_ewkt", func(t *testing.T) {
		og := mustOGR(t, "POINT(1 2)", 4326)
		if !strings.HasPrefix(og.EWKT(), "SRID=4326;") {
			t.Fatalf("got %q", og.EWKT())
		}
		og2 := mustOGR(t, og.EWKT())
		if srid, ok := og2.SRID(); !ok || srid != 4326 {
			t.Fatalf("got srid %d %v", srid, ok)
		}
	})

	t.Run("OGRGeomTest/test_gml", func(t *testing.T) {
		og := mustOGR(t, "POINT(5 23)", 4326)
		if !strings.Contains(og.GML(), "<gml:") {
			t.Fatalf("got %q", og.GML())
		}
	})

	t.Run("OGRGeomTest/test_hex", func(t *testing.T) {
		for _, g := range gd.HexWKT {
			og := mustOGR(t, g.WKT)
			if len(og.Hex()) == 0 {
				t.Fatal("empty Hex")
			}
			parsed := mustOGR(t, og.Hex())
			if !parsed.Equals(og) {
				t.Fatal("Hex roundtrip mismatch")
			}
		}
	})

	t.Run("OGRGeomTest/test_wkb", func(t *testing.T) {
		for _, g := range gd.HexWKT {
			og := mustOGR(t, g.WKT)
			parsed := mustOGR(t, og.WKB())
			if !parsed.Equals(og) {
				t.Fatal("WKB roundtrip mismatch")
			}
		}
	})

	t.Run("OGRGeomTest/test_json", func(t *testing.T) {
		for _, g := range gd.JSONGeoms {
			og := mustOGR(t, g.WKT)
			parsed := mustOGR(t, og.JSON())
			if !parsed.Equals(og) {
				t.Fatal("JSON roundtrip mismatch")
			}
		}
	})

	t.Run("OGRGeomTest/test_json_named_crs", func(t *testing.T) {
		js := `{"type": "Point", "coordinates": [5, 23], "crs": {"type": "name", "properties": {"name": "EPSG:4326"}}}`
		og := mustOGR(t, js)
		if srid, ok := og.SRID(); !ok || srid != 4326 {
			t.Fatalf("got %d %v", srid, ok)
		}
	})

	t.Run("OGRGeomTest/test_json_null_crs", func(t *testing.T) {
		js := `{"type": "Point", "coordinates": [5, 23], "crs": null}`
		og := mustOGR(t, js)
		if _, ok := og.SRID(); ok {
			t.Fatal("expected no SRID for null crs")
		}
	})

	t.Run("OGRGeomTest/test_malformed_crs_values_raise_valueerror", func(t *testing.T) {
		for _, bad := range []string{
			`{"type": "Point", "coordinates": [1, 2], "crs": {"type": "link", "properties": {"href": "http://example.com"}}}`,
			`{"type": "Point", "coordinates": [1, 2], "crs": {"type": "link"}}`,
		} {
			if _, err := gis.NewOGRGeometry(bad); err == nil {
				t.Fatalf("expected error for %s", bad)
			}
		}
	})

	t.Run("OGRGeomTest/test_null_char_in_crs_value_raises_valueerror", func(t *testing.T) {
		bad := `{"type": "Point", "coordinates": [1, 2], "crs": {"type": "name\u0000x", "properties": {"href": "http://example.com"}}}`
		if _, err := gis.NewOGRGeometry(bad); err == nil {
			t.Fatal("expected error for NUL byte in CRS")
		}
	})

	t.Run("OGRGeomTest/test_malformed_crs_value_does_not_mask_subsequent_external_crs", func(t *testing.T) {
		bad := `{"type": "GeometryCollection", "geometries": [{"type": "Point", "coordinates": [1, 2], "crs": {"type": "name"}}, {"type": "Point", "coordinates": [3, 4], "crs": {"type": "link", "properties": {"href": "http://example.com"}}}]}`
		if _, err := gis.NewOGRGeometry(bad); err == nil {
			t.Fatal("expected error for external CRS")
		}
	})

	t.Run("OGRGeomTest/test_points", func(t *testing.T) {
		for _, p := range gd.Points {
			og := mustOGR(t, p.WKT)
			if og.GeomName() != "POINT" {
				t.Fatalf("got %q", og.GeomName())
			}
		}
	})

	t.Run("OGRGeomTest/test_multipoints", func(t *testing.T) {
		for _, mp := range gd.MultiPoints {
			og := mustOGR(t, mp.WKT)
			if og.GeomName() != "MULTIPOINT" {
				t.Fatalf("got %q", og.GeomName())
			}
		}
	})

	t.Run("OGRGeomTest/test_linestring", func(t *testing.T) {
		for _, ls := range gd.LineStrings {
			og := mustOGR(t, ls.WKT)
			if og.GeomName() != "LINESTRING" {
				t.Fatalf("got %q", og.GeomName())
			}
		}
	})

	t.Run("OGRGeomTest/test_multilinestring", func(t *testing.T) {
		for _, ml := range gd.MultiLineStrings {
			og := mustOGR(t, ml.WKT)
			if og.GeomName() != "MULTILINESTRING" {
				t.Fatalf("got %q", og.GeomName())
			}
		}
	})

	t.Run("OGRGeomTest/test_linearring", func(t *testing.T) {
		for _, lr := range gd.LinearRings {
			og := mustOGR(t, lr.WKT)
			if og.Empty() {
				t.Fatal("unexpected empty ring")
			}
		}
	})

	t.Run("OGRGeomTest/test_polygons", func(t *testing.T) {
		for _, p := range gd.Polygons {
			og := mustOGR(t, p.WKT)
			testutil.AssertAlmostEqual(t, og.Area(), p.Area, 2)
		}
	})

	t.Run("OGRGeomTest/test_polygons_templates", func(t *testing.T) {
		og := mustOGR(t, "POLYGON((0 0, 10 0, 10 10, 0 10, 0 0),(2 2, 8 2, 8 8, 2 8, 2 2))")
		testutil.AssertAlmostEqual(t, og.Area(), 64, 4)
	})

	t.Run("OGRGeomTest/test_closepolygons", func(t *testing.T) {
		og := mustOGR(t, "POLYGON((0 0, 5 0, 5 5, 0 5, 0 0))")
		sh := og.Shell()
		if sh == nil || sh.Empty() {
			t.Fatal("expected shell")
		}
	})

	t.Run("OGRGeomTest/test_multipolygons", func(t *testing.T) {
		for _, mp := range gd.MultiPolygons {
			og := mustOGR(t, mp.WKT)
			if og.GeomName() != "MULTIPOLYGON" {
				t.Fatalf("got %q", og.GeomName())
			}
		}
	})

	t.Run("OGRGeomTest/test_srs", func(t *testing.T) {
		og := mustOGR(t, "POINT(1 2)", 4326)
		if og.SRS() == nil {
			t.Fatal("expected SRS")
		}
		testutil.AssertNoError(t, og.SetSRID(3857))
		srid, ok := og.SRID()
		if !ok || srid != 3857 {
			t.Fatalf("got %d %v", srid, ok)
		}
	})

	t.Run("OGRGeomTest/test_srs_transform", func(t *testing.T) {
		og := mustOGR(t, "POINT(-95.363151 29.763374)", 4326)
		tr, err := og.Transform(3857, true)
		testutil.AssertNoError(t, err)
		srid, _ := tr.SRID()
		if srid != 3857 {
			t.Fatalf("got srid %d", srid)
		}
	})

	t.Run("OGRGeomTest/test_transform_dim", func(t *testing.T) {
		og := mustOGR(t, "POINT Z (-95.36 29.76 100)", 4326)
		tr, err := og.Transform(3857, true)
		testutil.AssertNoError(t, err)
		if !tr.Is3D() {
			t.Fatal("expected 3D preserved across OGR transform")
		}
	})

	t.Run("OGRGeomTest/test_difference", func(t *testing.T) {
		a := mustOGR(t, "POLYGON((0 0, 4 0, 4 4, 0 4, 0 0))")
		b := mustOGR(t, "POLYGON((2 0, 6 0, 6 4, 2 4, 2 0))")
		d := a.Difference(b)
		testutil.AssertAlmostEqual(t, d.Area(), 8, 4)
	})

	t.Run("OGRGeomTest/test_intersection", func(t *testing.T) {
		a := mustOGR(t, gd.TopologyGeoms[0].WKTA)
		b := mustOGR(t, gd.TopologyGeoms[0].WKTB)
		if a.Intersection(b).Empty() {
			t.Fatal("empty intersection")
		}
	})

	t.Run("OGRGeomTest/test_symdifference", func(t *testing.T) {
		a := mustOGR(t, "POLYGON((0 0, 4 0, 4 4, 0 4, 0 0))")
		b := mustOGR(t, "POLYGON((2 0, 6 0, 6 4, 2 4, 2 0))")
		testutil.AssertAlmostEqual(t, a.SymDifference(b).Area(), 16, 4)
	})

	t.Run("OGRGeomTest/test_union", func(t *testing.T) {
		a := mustOGR(t, "POLYGON((0 0, 2 0, 2 2, 0 2, 0 0))")
		b := mustOGR(t, "POLYGON((1 0, 3 0, 3 2, 1 2, 1 0))")
		testutil.AssertAlmostEqual(t, a.Union(b).Area(), 6, 4)
	})

	t.Run("OGRGeomTest/test_add", func(t *testing.T) {
		a := mustOGR(t, "POLYGON((0 0, 2 0, 2 2, 0 2, 0 0))")
		b := mustOGR(t, "POLYGON((1 0, 3 0, 3 2, 1 2, 1 0))")
		testutil.AssertAlmostEqual(t, a.Union(b).Area(), 6, 4)
	})

	t.Run("OGRGeomTest/test_extent", func(t *testing.T) {
		og := mustOGR(t, "LINESTRING(1 2, 5 8)")
		if og.Extent() != [4]float64{1, 2, 5, 8} {
			t.Fatalf("got %v", og.Extent())
		}
		if !og.Envelope().Equal([4]float64{1, 2, 5, 8}) {
			t.Fatal("Envelope mismatch")
		}
	})

	t.Run("OGRGeomTest/test_25D", func(t *testing.T) {
		og := mustOGR(t, "POINT(1 2 3)")
		if !og.Is3D() || og.CoordDim() != 3 {
			t.Fatalf("expected 3D coordDim=3, got %v %d", og.Is3D(), og.CoordDim())
		}
	})

	t.Run("OGRGeomTest/test_pickle", func(t *testing.T) {
		og := mustOGR(t, "POINT(1 2)", 4326)
		restored := mustOGR(t, og.WKB(), 4326)
		if !restored.Equals(og) {
			t.Fatal("WKB restore mismatch")
		}
	})

	t.Run("OGRGeomTest/test_ogrgeometry_transform_workaround", func(t *testing.T) {
		og := mustOGR(t, "POINT(1 2)", 4326)
		tr, err := og.Transform(4326, true)
		testutil.AssertNoError(t, err)
		if !tr.Equals(og) {
			t.Fatal("transform workaround failed")
		}
	})

	t.Run("OGRGeomTest/test_equivalence_regression", func(t *testing.T) {
		og1 := mustOGR(t, "POINT(1 2)")
		og2 := mustOGR(t, "POINT(1 2)")
		if !og1.Equal(og2) {
			t.Fatal("Equal failed")
		}
	})

	t.Run("OGRGeomTest/test_contains", func(t *testing.T) {
		poly := mustOGR(t, "POLYGON((0 0, 5 0, 5 5, 0 5, 0 0))")
		if !poly.Contains(mustOGR(t, "POINT(2 2)")) {
			t.Fatal("Contains failed")
		}
	})
	t.Run("OGRGeomTest/test_crosses", func(t *testing.T) {
		if !mustOGR(t, "LINESTRING(0 0, 2 2)").Crosses(mustOGR(t, "LINESTRING(0 2, 2 0)")) {
			t.Fatal("Crosses failed")
		}
	})
	t.Run("OGRGeomTest/test_disjoint", func(t *testing.T) {
		if !mustOGR(t, "POINT(0 0)").Disjoint(mustOGR(t, "POINT(1 1)")) {
			t.Fatal("Disjoint failed")
		}
	})
	t.Run("OGRGeomTest/test_equals", func(t *testing.T) {
		if !mustOGR(t, "LINESTRING(0 0, 1 1)").Equals(mustOGR(t, "LINESTRING(1 1, 0 0)")) {
			t.Fatal("Equals failed")
		}
	})
	t.Run("OGRGeomTest/test_intersects", func(t *testing.T) {
		if !mustOGR(t, "LINESTRING(0 0, 2 2)").Intersects(mustOGR(t, "POINT(1 1)")) {
			t.Fatal("Intersects failed")
		}
	})
	t.Run("OGRGeomTest/test_overlaps", func(t *testing.T) {
		if !mustOGR(t, "POLYGON((0 0, 2 0, 2 2, 0 2, 0 0))").Overlaps(mustOGR(t, "POLYGON((1 1, 3 1, 3 3, 1 3, 1 1))")) {
			t.Fatal("Overlaps failed")
		}
	})
	t.Run("OGRGeomTest/test_touches", func(t *testing.T) {
		if !mustOGR(t, "POLYGON((0 0, 2 0, 2 2, 0 2, 0 0))").Touches(mustOGR(t, "POLYGON((2 0, 4 0, 4 2, 2 2, 2 0))")) {
			t.Fatal("Touches failed")
		}
	})
	t.Run("OGRGeomTest/test_within", func(t *testing.T) {
		if !mustOGR(t, "POINT(2 2)").Within(mustOGR(t, "POLYGON((0 0, 5 0, 5 5, 0 5, 0 0))")) {
			t.Fatal("Within failed")
		}
	})

	t.Run("OGRGeomTest/test_from_gml", func(t *testing.T) {
		g := mustOGR(t, `<gml:Point><gml:coordinates>5,23</gml:coordinates></gml:Point>`)
		if !g.Equals(mustOGR(t, "POINT(5 23)")) {
			t.Fatal("OGR FromGML failed")
		}
	})

	t.Run("OGRGeomTest/test_empty", func(t *testing.T) {
		g := mustOGR(t, "POINT EMPTY")
		if !g.Empty() {
			t.Fatal("expected empty")
		}
	})

	t.Run("OGRGeomTest/test_empty_point_to_geos", func(t *testing.T) {
		g := mustOGR(t, "POINT EMPTY")
		geos, err := g.ToGEOS()
		testutil.AssertNoError(t, err)
		if !geos.Empty() {
			t.Fatal("expected empty GEOS")
		}
	})

	t.Run("OGRGeomTest/test_geometry_types", func(t *testing.T) {
		for _, wkt := range []string{"POINT(1 2)", "LINESTRING(0 0, 1 1)", "POLYGON((0 0, 1 0, 1 1, 0 0))"} {
			if mustOGR(t, wkt).WKT() == "" {
				t.Fatal("empty WKT")
			}
		}
	})

	t.Run("OGRGeomTest/test_is_3d_and_set_3d", func(t *testing.T) {
		g := mustOGR(t, "POINT(1 2)")
		if g.Is3D() {
			t.Fatal("expected 2D")
		}
		g.Set3D(true)
		if !g.Is3D() || g.CoordDim() != 3 {
			t.Fatal("Set3D(true) failed")
		}
		g.Set3D(false)
		if g.Is3D() {
			t.Fatal("Set3D(false) failed")
		}
	})

	t.Run("OGRGeomTest/test_wkt_and_wkb_output", func(t *testing.T) {
		g := mustOGR(t, "POINT Z (1 2 3)")
		if !strings.Contains(g.WKT(), "1") || len(g.WKB()) == 0 {
			t.Fatal("empty output")
		}
	})

	t.Run("OGRGeomTest/test_measure_is_measure_and_set_measure", func(t *testing.T) {
		g := mustOGR(t, "POINT M (1 2 3)")
		if !g.IsMeasured() {
			t.Fatal("expected IsMeasured=true")
		}
		g.SetMeasured(false)
		if g.IsMeasured() {
			t.Fatal("SetMeasured(false) failed")
		}
	})

	t.Run("OGRGeomTest/test_point_m_coordinate", func(t *testing.T) {
		g := mustOGR(t, "POINT M (1 2 4)")
		if !g.IsMeasured() || g.CoordDim() != 3 {
			t.Fatalf("IsMeasured=%v dim=%d", g.IsMeasured(), g.CoordDim())
		}
	})

	t.Run("OGRGeomTest/test_point_m_tuple", func(t *testing.T) {
		g := mustOGR(t, "POINT ZM (1 2 3 4)")
		if !g.Is3D() || !g.IsMeasured() || g.CoordDim() != 4 {
			t.Fatalf("dim=%d 3d=%v m=%v", g.CoordDim(), g.Is3D(), g.IsMeasured())
		}
	})

	t.Run("OGRGeomTest/test_point_m_wkt_wkb", func(t *testing.T) {
		g := mustOGR(t, "POINT M (1 2 5)")
		if !strings.Contains(g.WKT(), "POINT M") {
			t.Fatalf("got WKT %q", g.WKT())
		}
		parsed := mustOGR(t, g.WKB())
		if !parsed.IsMeasured() {
			t.Fatal("expected M preserved across WKB")
		}
	})

	t.Run("OGRGeomTest/test_point_m_dimension_types", func(t *testing.T) {
		g := mustOGR(t, "POINT M (1 2 5)")
		if g.GeomType().Num == 0 {
			t.Fatal("unexpected geom type 0")
		}
	})

	t.Run("OGRGeomTest/test_point_m_dimension_geos", func(t *testing.T) {
		g := mustOGR(t, "POINT M (1 2 5)")
		if g.GEOS() == nil {
			t.Fatal("expected GEOS conversion")
		}
	})

	t.Run("OGRGeomTest/test_centroid", func(t *testing.T) {
		g := mustOGR(t, "POLYGON((0 0, 10 0, 10 10, 0 10, 0 0))")
		c := g.Centroid()
		if !c.Equals(mustOGR(t, "POINT(5 5)")) {
			t.Fatalf("got centroid %s", c.WKT())
		}
	})

	t.Run("OGRGeomTest/test_linestring_m_dimension", func(t *testing.T) {
		g := mustOGR(t, "LINESTRING M (0 0 1, 1 1 2)")
		if !g.IsMeasured() {
			t.Fatal("expected measured linestring")
		}
	})

	t.Run("OGRGeomTest/test_polygon_m_dimension", func(t *testing.T) {
		g := mustOGR(t, "POLYGON M ((0 0 1, 1 0 2, 1 1 3, 0 0 1))")
		if !g.IsMeasured() {
			t.Fatal("expected measured polygon")
		}
	})

	t.Run("OGRGeomTest/test_multi_geometries_m_dimension", func(t *testing.T) {
		g := mustOGR(t, "MULTIPOINT M ((0 0 1),(1 1 2))")
		if !g.IsMeasured() {
			t.Fatal("expected measured multipoint")
		}
	})

	t.Run("OGRGeomTest/test_has_curve", func(t *testing.T) {
		cs := mustOGR(t, "CIRCULARSTRING(0 0, 1 1, 2 0)")
		pt := mustOGR(t, "POINT(0 0)")
		if !cs.HasCurve() || pt.HasCurve() {
			t.Fatalf("HasCurve mismatch %v %v", cs.HasCurve(), pt.HasCurve())
		}
	})

	t.Run("OGRGeomTest/test_get_linear_geometry", func(t *testing.T) {
		cs := mustOGR(t, "CIRCULARSTRING(0 0, 1 1, 2 0)")
		lin := cs.GetLinearGeometry()
		if lin == nil || lin.HasCurve() || lin.GeomName() != "LINESTRING" {
			t.Fatalf("GetLinearGeometry failed: %s", lin.WKT())
		}
	})

	t.Run("OGRGeomTest/test_get_linear_geometry_no_conversion_possible", func(t *testing.T) {
		pt := mustOGR(t, "POINT(0 0)")
		lin := pt.GetLinearGeometry()
		if !lin.Equals(pt) {
			t.Fatal("point GetLinearGeometry should return equivalent point")
		}
	})

	t.Run("OGRGeomTest/test_get_curve_geometry", func(t *testing.T) {
		ls := mustOGR(t, "LINESTRING(0 0, 1 1, 2 0)")
		cg := ls.GetCurveGeometry()
		if cg == nil {
			t.Fatal("nil GetCurveGeometry")
		}
	})

	t.Run("OGRGeomTest/test_get_curve_geometry_no_conversion_possible", func(t *testing.T) {
		pt := mustOGR(t, "POINT(0 0)")
		cg := pt.GetCurveGeometry()
		if !cg.Equals(pt) {
			t.Fatal("point GetCurveGeometry should return equivalent point")
		}
	})

	t.Run("OGRGeomTest/test_curved_geometries", func(t *testing.T) {
		for _, cg := range gd.CurvedGeoms {
			og := mustOGR(t, cg.WKT)
			if !og.HasCurve() {
				t.Fatalf("expected HasCurve true for %s", cg.WKT)
			}
		}
	})

	t.Run("OGRGeomTest/test_circularstring_has_linestring_features", func(t *testing.T) {
		cs := mustOGR(t, "CIRCULARSTRING(0 0, 1 1, 2 0)")
		if cs.GetLinearGeometry().WKT() == "" {
			t.Fatal("empty linear conversion")
		}
	})

	t.Run("OGRGeomTest/test_curvepolygon_has_polygon_features", func(t *testing.T) {
		cp := mustOGR(t, "CURVEPOLYGON(CIRCULARSTRING(0 0, 2 2, 4 0, 2 -2, 0 0))")
		lin := cp.GetLinearGeometry()
		if lin.GeomName() != "POLYGON" || lin.Area() <= 0 {
			t.Fatalf("got %s area=%v", lin.GeomName(), lin.Area())
		}
	})

	t.Run("DeprecationTests/test_coord_setter_deprecation", func(t *testing.T) {
		g := mustOGR(t, "POINT(1 2)")
		g.Set3D(true)
		if g.CoordDim() != 3 {
			t.Fatal("coord_dim setter check failed")
		}
	})
}
