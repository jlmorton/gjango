package core_tests

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGeoForms(t *testing.T) {
	t.Run("GeometryFieldTest/test_init", func(t *testing.T) {
		f := gis.FormGeometryField()
		if f.SRID != 4326 || f.GeomType != "GEOMETRY" {
			t.Fatalf("unexpected defaults: srid=%d geomType=%q", f.SRID, f.GeomType)
		}
		if f.Widget.MapSRID() != 3857 {
			t.Fatalf("expected OpenLayers map_srid 3857, got %d", f.Widget.MapSRID())
		}
	})

	t.Run("GeometryFieldTest/test_srid", func(t *testing.T) {
		pt := testutil.MustGEOS(t, "SRID=4326;POINT(5 23)")
		f := gis.FormGeometryField(gis.WithFormSRID(4326))
		cleaned, err := f.Clean(pt)
		testutil.AssertNoError(t, err)
		if cleaned.SRID() != 4326 {
			t.Fatalf("got srid %d", cleaned.SRID())
		}

		// Reproject from MapSRID 3857 or source SRID to target field SRID
		f32140 := gis.FormGeometryField(gis.WithFormSRID(32140))
		cleaned2, err := f32140.Clean(pt)
		testutil.AssertNoError(t, err)
		if cleaned2.SRID() != 32140 {
			t.Fatalf("got srid %d", cleaned2.SRID())
		}
	})

	t.Run("GeometryFieldTest/test_widgets_reject_external_crs", func(t *testing.T) {
		f := gis.FormGeometryField()
		payload := `{"type": "Point", "coordinates": [1, 2], "crs": {"type": "name", "properties": {"name": "http://example.com/crs"}}}`
		if _, err := f.Clean(payload); err == nil {
			t.Fatal("expected external CRS GeoJSON rejection")
		}
	})

	t.Run("GeometryFieldTest/test_nested_external_crs_rejected", func(t *testing.T) {
		f := gis.FormGeometryField()
		payload := `{"type": "GeometryCollection", "geometries": [{"type": "Point", "coordinates": [1, 2], "crs": {"type": "link", "properties": {"href": "http://example.com"}}}]}`
		if _, err := f.Clean(payload); err == nil {
			t.Fatal("expected nested external CRS rejection")
		}
	})

	t.Run("GeometryFieldTest/test_external_crs_variants_rejected", func(t *testing.T) {
		f := gis.FormGeometryField()
		root := `{"type": "Point", "coordinates": [1, 2], "crs": {"type": "link", "properties": {"href": "http://example.com"}}}`
		variants := []string{
			strings.ReplaceAll(root, `"type"`, `"\u0074\u0079\u0070\u0065"`),
			strings.ReplaceAll(root, `"link"`, `"\u006c\u0069\u006e\u006b"`),
			strings.ReplaceAll(root, `"link"`, `"\u004c\u0049\u004e\u004b"`),
			strings.ReplaceAll(root, `"type"`, `"TYPE"`),
			strings.ReplaceAll(root, `"link"`, `"LINK"`),
			strings.ReplaceAll(root, `"link"`, `"linkSuffix"`),
			strings.ReplaceAll(root, `"link"`, `"link "`),
			strings.ReplaceAll(root, `"link"`, `"url"`),
			strings.ReplaceAll(root, `"type"`, `"type\u0000suffix"`),
		}
		for _, payload := range variants {
			if _, err := f.Clean(payload); err == nil {
				t.Fatalf("expected external crs variant rejection for %s", payload)
			}
		}
	})

	t.Run("GeometryFieldTest/test_geojson_comments", func(t *testing.T) {
		f := gis.FormGeometryField()
		if _, err := f.Clean(`/* comment */ {"type": "Point", "coordinates": [1, 2]}`); err == nil {
			t.Fatal("expected GeoJSON with comments rejected")
		}
	})

	t.Run("GeometryFieldTest/test_geojson_single_quotes", func(t *testing.T) {
		f := gis.FormGeometryField()
		if _, err := f.Clean(`{'type': 'Point', 'coordinates': [1, 2]}`); err == nil {
			t.Fatal("expected single-quoted GeoJSON rejected")
		}
	})

	t.Run("GeometryFieldTest/test_max_geom_collections_default", func(t *testing.T) {
		f := gis.FormGeometryField()
		nested := strings.Repeat("GEOMETRYCOLLECTION(", 205) + "POINT(1 2)" + strings.Repeat(")", 205)
		if _, err := f.Clean(nested); err == nil {
			t.Fatal("expected deeply nested GeometryCollection rejection")
		}
	})

	t.Run("GeometryFieldTest/test_max_geom_collections_override", func(t *testing.T) {
		f := gis.FormGeometryField(gis.WithFormMaxCollections(1))
		nested := "GEOMETRYCOLLECTION(GEOMETRYCOLLECTION(POINT(1 2)))"
		if _, err := f.Clean(nested); err == nil {
			t.Fatal("expected nested GeometryCollection exceeding override rejected")
		}
	})

	t.Run("GeometryFieldTest/test_max_geom_collections_widget_without_deserialize", func(t *testing.T) {
		f := gis.FormGeometryField(gis.WithFormWidget(&gis.TextInputWidget{}), gis.WithFormMaxCollections(1))
		nested := "GEOMETRYCOLLECTION(GEOMETRYCOLLECTION(POINT(1 2)))"
		if _, err := f.Clean(nested); err == nil {
			t.Fatal("expected deeply nested GeometryCollection rejected with TextInput")
		}
	})

	t.Run("GeometryFieldTest/test_max_geom_collections_custom_widget_uses_default", func(t *testing.T) {
		f := gis.FormGeometryField(gis.WithFormWidget(gis.NewBaseGeometryWidget()))
		if f.MaxCollections != gis.MaxGeomCollections {
			t.Fatalf("got %d", f.MaxCollections)
		}
	})

	t.Run("GeometryFieldTest/test_null", func(t *testing.T) {
		f := gis.FormGeometryField(gis.WithFormRequired(false))
		for _, v := range []any{nil, ""} {
			g, err := f.Clean(v)
			testutil.AssertNoError(t, err)
			if g != nil {
				t.Fatalf("expected nil, got %v", g)
			}
		}
		fReq := gis.FormGeometryField(gis.WithFormRequired(true))
		if _, err := fReq.Clean(""); err == nil {
			t.Fatal("expected required validation error")
		}
	})

	t.Run("GeometryFieldTest/test_geom_type", func(t *testing.T) {
		pntFld := gis.FormPointField()
		cleaned, err := pntFld.Clean("POINT(0 0)")
		testutil.AssertNoError(t, err)
		if cleaned.GeomType() != "Point" {
			t.Fatalf("got %q", cleaned.GeomType())
		}
		if _, err := pntFld.Clean("LINESTRING(0 0, 1 1)"); err == nil {
			t.Fatal("expected ValidationError for wrong geometry type")
		}
	})

	t.Run("GeometryFieldTest/test_raster_types", func(t *testing.T) {
		fld := gis.FormGeometryField()
		for _, val := range []string{
			`{"width": 10, "height": 10, "bands": [{"data": []}]}`,
			"/vsicurl/http://example.com/raster.tif",
		} {
			if _, err := fld.Clean(val); err == nil {
				t.Fatalf("expected ValidationError for raster input %s", val)
			}
		}
	})

	t.Run("GeometryFieldTest/test_geojson_deeply_nested", func(t *testing.T) {
		fld := gis.FormGeometryField()
		if _, err := fld.Clean(`{"type": "Point", "coordinates": [[[]]]}`); err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	t.Run("GeometryFieldTest/test_geojson_deeply_nested_text_input", func(t *testing.T) {
		fld := gis.FormGeometryField(gis.WithFormWidget(&gis.TextInputWidget{}))
		if _, err := fld.Clean(`{"type": "Point", "coordinates": [[[]]]}`); err == nil {
			t.Fatal("expected ValidationError")
		}
	})

	t.Run("GeometryFieldTest/test_to_python", func(t *testing.T) {
		fld := gis.FormGeometryField()
		good := []string{
			"POINT(5 23)",
			"MULTIPOLYGON(((0 0, 0 1, 1 1, 1 0, 0 0)))",
			"LINESTRING(0 0, 1 1)",
		}
		for _, in := range good {
			g, err := fld.ToPython(in)
			testutil.AssertNoError(t, err)
			if g.SRID() != fld.Widget.MapSRID() {
				t.Fatalf("expected srid %d, got %d", fld.Widget.MapSRID(), g.SRID())
			}
		}
		bad := []string{
			"POINT(5)",
			"MULTI   POLYGON(((0 0, 0 1, 1 1, 1 0, 0 0)))",
			"BLAH(0 0, 1 1)",
			`{"type": "FeatureCollection", "features": [{"geometry": {"type": "Point", "coordinates": [508375, 148905]}, "type": "Feature"}]}`,
		}
		for _, in := range bad {
			if _, err := fld.ToPython(in); err == nil {
				t.Fatalf("expected error for %q", in)
			}
		}
	})

	t.Run("GeometryFieldTest/test_to_python_different_map_srid", func(t *testing.T) {
		f := gis.FormGeometryField(gis.WithFormWidget(gis.NewOpenLayersWidget()))
		g, err := f.ToPython(`{ "type": "Point", "coordinates": [ 5.0, 23.0 ] }`)
		testutil.AssertNoError(t, err)
		if g.SRID() != 3857 {
			t.Fatalf("got srid %d", g.SRID())
		}
	})

	t.Run("GeometryFieldTest/test_field_with_text_widget", func(t *testing.T) {
		f := gis.FormPointField(gis.WithFormSRID(4326), gis.WithFormWidget(&gis.TextInputWidget{}))
		cleaned, err := f.Clean("POINT(5 23)")
		testutil.AssertNoError(t, err)
		if cleaned.SRID() != 4326 {
			t.Fatalf("got %d", cleaned.SRID())
		}
		if _, err := f.Clean("POINT(5)"); err == nil {
			t.Fatal("expected ValidationError")
		}
		pt := testutil.MustGEOS(t, "SRID=4326;POINT(5 23)")
		if f.HasChanged(pt, "POINT(5 23)") {
			t.Fatal("expected HasChanged == false")
		}
	})

	t.Run("GeometryFieldTest/test_field_string_value", func(t *testing.T) {
		f := gis.FormPointField(gis.WithFormSRID(4326))
		rendered := f.Widget.Render("pt1", "SRID=4326;POINT(7.3 44)", nil)
		if !strings.Contains(rendered, "textarea") {
			t.Fatalf("expected textarea in %s", rendered)
		}
		renderedEmpty := f.Widget.Render("pt2", "", nil)
		if !strings.Contains(renderedEmpty, "></textarea>") {
			t.Fatalf("expected empty textarea in %s", renderedEmpty)
		}
	})

	// SpecializedFieldTest (7)
	specializedGeoms := map[string]*gis.GEOSGeometry{
		"POINT":              testutil.MustGEOS(t, "SRID=4326;POINT(9.05 42.45)"),
		"MULTIPOINT":         testutil.MustGEOS(t, "SRID=4326;MULTIPOINT((13.18 14.50),(13.20 14.49))"),
		"LINESTRING":         testutil.MustGEOS(t, "SRID=4326;LINESTRING(-8.26 -0.52, -7.73 4.21, 6.85 3.77)"),
		"MULTILINESTRING":    testutil.MustGEOS(t, "SRID=4326;MULTILINESTRING((-16.43 -2.98,-17.22 2.98),(8.52 -8.78,12.39 -0.87))"),
		"POLYGON":            testutil.MustGEOS(t, "SRID=4326;POLYGON((-1.66 6.24,-3.86 -0.61,5.97 -3.95,9.84 9.49,-1.66 6.24))"),
		"MULTIPOLYGON":       testutil.MustGEOS(t, "SRID=4326;MULTIPOLYGON(((-17.57 13.09,-17.22 10.89,-13.97 10.19,-15.73 13.71,-17.57 13.09)))"),
		"GEOMETRYCOLLECTION": testutil.MustGEOS(t, "SRID=4326;GEOMETRYCOLLECTION(POINT(5.62 -0.26),LINESTRING(6.27 -1.17,5.77 -1.81))"),
	}
	checkSpec := func(t *testing.T, ff *gis.GISFormField, key string) {
		t.Helper()
		if _, err := ff.Clean(specializedGeoms[key]); err != nil {
			t.Fatalf("valid %s rejected: %v", key, err)
		}
		for k, g := range specializedGeoms {
			if k == key {
				continue
			}
			if _, err := ff.Clean(g.WKT()); err == nil {
				t.Fatalf("%s unexpectedly accepted %s", key, k)
			}
		}
		if _, err := ff.Clean(nil); err == nil {
			t.Fatal("expected required error")
		}
	}

	t.Run("SpecializedFieldTest/test_pointfield", func(t *testing.T) { checkSpec(t, gis.FormPointField(), "POINT") })
	t.Run("SpecializedFieldTest/test_multipointfield", func(t *testing.T) { checkSpec(t, gis.FormMultiPointField(), "MULTIPOINT") })
	t.Run("SpecializedFieldTest/test_linestringfield", func(t *testing.T) { checkSpec(t, gis.FormLineStringField(), "LINESTRING") })
	t.Run("SpecializedFieldTest/test_multilinestringfield", func(t *testing.T) { checkSpec(t, gis.FormMultiLineStringField(), "MULTILINESTRING") })
	t.Run("SpecializedFieldTest/test_polygonfield", func(t *testing.T) { checkSpec(t, gis.FormPolygonField(), "POLYGON") })
	t.Run("SpecializedFieldTest/test_multipolygonfield", func(t *testing.T) { checkSpec(t, gis.FormMultiPolygonField(), "MULTIPOLYGON") })
	t.Run("SpecializedFieldTest/test_geometrycollectionfield", func(t *testing.T) { checkSpec(t, gis.FormGeometryCollectionField(), "GEOMETRYCOLLECTION") })

	// OSMWidgetTest (2)
	t.Run("OSMWidgetTest/test_osm_widget", func(t *testing.T) {
		w := gis.NewOSMWidget()
		if w.TemplateName() != "gis/openlayers-osm.html" {
			t.Fatalf("got template %q", w.TemplateName())
		}
		out := w.Render("p", specializedGeoms["POINT"], nil)
		if !strings.Contains(out, "id_p") {
			t.Fatalf("missing id_p in %s", out)
		}
	})

	t.Run("OSMWidgetTest/test_default_lat_lon", func(t *testing.T) {
		w := gis.NewOSMWidget()
		if w.DefaultLon != 5 || w.DefaultLat != 47 || w.DefaultZoom != 12 {
			t.Fatalf("unexpected defaults: %v %v %v", w.DefaultLon, w.DefaultLat, w.DefaultZoom)
		}
		w2 := gis.NewOSMWidget(map[string]string{"default_lon": "20", "default_lat": "30", "default_zoom": "17"})
		out := w2.Render("p", nil, nil)
		if !strings.Contains(out, `data-default-lon="20"`) || !strings.Contains(out, `data-default-lat="30"`) || !strings.Contains(out, `data-default-zoom="17"`) {
			t.Fatalf("missing custom attrs in %s", out)
		}
	})

	// GeometryWidgetTests (5)
	t.Run("GeometryWidgetTests/test_get_context_attrs", func(t *testing.T) {
		w := gis.NewBaseGeometryWidget(map[string]string{"geom_type": "POINT"})
		out := w.Render("point", nil, map[string]string{"geom_type": "POINT2"})
		if !strings.Contains(out, "POINT2") {
			t.Fatalf("expected POINT2 override in %s", out)
		}
	})

	t.Run("GeometryWidgetTests/test_deserialize_logs_escaped_value", func(t *testing.T) {
		w := gis.NewBaseGeometryWidget()
		for _, val := range []string{"line\nbreak", "map 🗺️", "escape\x1b[31mred\x1b[0m"} {
			if g, err := w.Deserialize(val); err == nil || g != nil {
				t.Fatalf("expected error for %q", val)
			}
		}
	})

	t.Run("GeometryWidgetTests/test_deserialize_logs_trimmed_value", func(t *testing.T) {
		w := gis.NewBaseGeometryWidget()
		val := strings.Repeat("x", 5000)
		if g, err := w.Deserialize(val); err == nil || g != nil {
			t.Fatalf("expected error for oversized invalid value %T", g)
		}
	})

	t.Run("GeometryWidgetTests/test_subwidgets", func(t *testing.T) {
		w := gis.NewBaseGeometryWidget()
		out := w.Render("name", "value", nil)
		if !strings.Contains(out, `data-map-srid="4326"`) || !strings.Contains(out, `data-geom-type="GEOMETRY"`) {
			t.Fatalf("unexpected render %s", out)
		}
	})

	t.Run("GeometryWidgetTests/test_custom_serialization_widget", func(t *testing.T) {
		pt := testutil.MustGEOS(t, "SRID=4326;POINT(9.052734375 42.451171875)")
		w := gis.NewOpenLayersWidget()
		s := w.Serialize(pt)
		if s == "" {
			t.Fatal("expected serialized GeoJSON")
		}
		f := gis.FormPointField(gis.WithFormSRID(4326))
		cleaned, err := f.Clean(fmt.Sprintf("%s", pt.GeoJSON()))
		testutil.AssertNoError(t, err)
		if cleaned.SRID() != 4326 {
			t.Fatalf("got srid %d", cleaned.SRID())
		}
	})
}
