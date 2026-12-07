package geoapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGISFunctions(t *testing.T) {
	tc, m := setupGeoApp(t, true)
	ctx := context.Background()
	db := tc.DB()
	cities := orm.Objects[*orm.DynamicModel](db, m.City)
	countries := orm.Objects[*orm.DynamicModel](db, m.Country)
	states := orm.Objects[*orm.DynamicModel](db, m.State)
	tracks := orm.Objects[*orm.DynamicModel](db, m.Track)
	manyPts := orm.Objects[*orm.DynamicModel](db, m.ManyPointModel)
	polys := orm.Objects[*orm.DynamicModel](db, m.PolygonModel)

	evalOne := func(t *testing.T, qs *orm.QuerySet[*orm.DynamicModel], fn *orm.Func) any {
		t.Helper()
		rows, err := qs.Annotate(map[string]orm.Expression{"val": fn}).Limit(1).FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(rows) == 0 {
			t.Fatal("no rows returned")
		}
		v, _ := rows[0].State().GetAnnotation("val")
		return v
	}

	t.Run("GISFunctionsTests/test_asgeojson", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Filter(orm.KV{"name": "Chicago"}), gis.AsGeoJSON("point", gis.AsGeoJSONOptions{BBox: true, CRS: true, Precision: 5}))
		var parsed map[string]any
		testutil.AssertNoError(t, json.Unmarshal([]byte(v.(string)), &parsed))
		if parsed["type"] != "Point" || parsed["bbox"] == nil || parsed["crs"] == nil {
			t.Fatalf("unexpected geojson %v", parsed)
		}
	})

	t.Run("GISFunctionsTests/test_asgeojson_option_0", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p1 := gis.NewPointWithSRID(1, 1, 4326)
		p2 := gis.NewPointWithSRID(-87.65018, 41.85039, 4326)
		p3, _ := p2.Transform(3857, true)
		obj, err := manyPts.Create(ctx, orm.KV{"point1": p1, "point2": p2, "point3": p3})
		testutil.AssertNoError(t, err)
		v := evalOne(t, manyPts.Filter(orm.KV{"id": obj.PK()}), gis.AsGeoJSON("point3"))
		var parsed map[string]any
		testutil.AssertNoError(t, json.Unmarshal([]byte(v.(string)), &parsed))
		if _, hasCRS := parsed["crs"]; hasCRS {
			t.Fatal("expected no CRS with default options=0")
		}
	})

	t.Run("GISFunctionsTests/test_asgml", func(t *testing.T) {
		if _, err := cities.Annotate(map[string]orm.Expression{"gml": gis.AsGML("name")}).All().FetchModels(ctx); err == nil {
			t.Fatal("expected TypeError for non-geometry field")
		}
		testutil.SkipUnlessSpatialSQL(t, db)
		v2 := evalOne(t, cities.Filter(orm.KV{"name": "Pueblo"}), gis.AsGML("point", gis.AsGMLOptions{Version: 2})).(string)
		if !strings.Contains(v2, "<gml:Point") || !strings.Contains(v2, "EPSG:4326") {
			t.Fatalf("got GML2 %q", v2)
		}
		v3 := evalOne(t, cities.Filter(orm.KV{"name": "Pueblo"}), gis.AsGML("point", gis.AsGMLOptions{Version: 3})).(string)
		if !strings.Contains(v3, `srsDimension="2"`) {
			t.Fatalf("got GML3 %q", v3)
		}
	})

	t.Run("GISFunctionsTests/test_askml", func(t *testing.T) {
		if _, err := cities.Annotate(map[string]orm.Expression{"kml": gis.AsKML("name")}).All().FetchModels(ctx); err == nil {
			t.Fatal("expected TypeError for non-geometry field")
		}
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Filter(orm.KV{"name": "Pueblo"}), gis.AsKML("point")).(string)
		if !strings.Contains(v, "<Point><coordinates>") {
			t.Fatalf("got KML %q", v)
		}
	})

	t.Run("GISFunctionsTests/test_assvg", func(t *testing.T) {
		if _, err := cities.Annotate(map[string]orm.Expression{"svg": gis.AsSVG("point", gis.AsSVGOptions{Precision: "foo"})}).All().FetchModels(ctx); err == nil {
			t.Fatal("expected TypeError for string precision")
		}
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Filter(orm.KV{"name": "Pueblo"}), gis.AsSVG("point")).(string)
		if !strings.Contains(v, `cx="-104.609`) {
			t.Fatalf("got SVG %q", v)
		}
	})

	t.Run("GISFunctionsTests/test_aswkb", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Filter(orm.KV{"name": "Pueblo"}), gis.AsWKB("point"))
		b, ok := v.([]byte)
		if !ok || len(b) == 0 {
			t.Fatalf("got %T %v", v, v)
		}
	})

	t.Run("GISFunctionsTests/test_aswkt", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Filter(orm.KV{"name": "Pueblo"}), gis.AsWKT("point")).(string)
		if !strings.HasPrefix(v, "POINT") {
			t.Fatalf("got %q", v)
		}
	})

	t.Run("GISFunctionsTests/test_azimuth", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Filter(orm.KV{"name": "Pueblo"}), gis.Azimuth(gis.NewPointWithSRID(0, 0, 4326), gis.NewPointWithSRID(1, 1, 4326)))
		fv := v.(float64)
		testutil.AssertAlmostEqual(t, fv, 0.7853981633974483, 6)
	})

	t.Run("GISFunctionsTests/test_bounding_circle", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, countries.OrderBy("name"), gis.BoundingCircle("mpoly", gis.BoundingCircleOptions{NumSeg: 12}))
		g := v.(*gis.GEOSGeometry)
		if g.GeomType() != "Polygon" || g.Area() <= 0 {
			t.Fatalf("got %v", g.WKT())
		}
	})

	t.Run("GISFunctionsTests/test_centroid", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, states.Exclude(orm.KV{"poly__isnull": true}), gis.Centroid("poly"))
		if g := v.(*gis.GEOSGeometry); g.GeomType() != "Point" {
			t.Fatalf("got %s", g.GeomType())
		}
	})

	t.Run("GISFunctionsTests/test_difference", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p := gis.PolygonFromBBox(-100, 25, -90, 35)
		p.SetSRID(4326)
		v := evalOne(t, states.Exclude(orm.KV{"poly__isnull": true}), gis.Difference("poly", p))
		if v.(*gis.GEOSGeometry) == nil {
			t.Fatal("nil difference")
		}
	})

	t.Run("GISFunctionsTests/test_difference_mixed_srid", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p := gis.PolygonFromBBox(-11000000, 3000000, -10000000, 4000000)
		p.SetSRID(3857)
		v := evalOne(t, states.Exclude(orm.KV{"poly__isnull": true}), gis.Difference("poly", p))
		if v.(*gis.GEOSGeometry) == nil {
			t.Fatal("nil mixed srid difference")
		}
	})

	t.Run("GISFunctionsTests/test_envelope", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, countries.OrderBy("name"), gis.EnvelopeFunc("mpoly"))
		if g := v.(*gis.GEOSGeometry); g.Empty() {
			t.Fatal("empty envelope")
		}
	})

	t.Run("GISFunctionsTests/test_force_polygon_cw", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		obj, err := polys.Create(ctx, orm.KV{"poly": testutil.MustGEOS(t, "POLYGON((0 0, 5 0, 5 5, 0 5, 0 0))", gis.WithGEOSSRID(4326))})
		testutil.AssertNoError(t, err)
		v := evalOne(t, polys.Filter(orm.KV{"id": obj.PK()}), gis.ForcePolygonCW("poly"))
		if v.(*gis.GEOSGeometry).Empty() {
			t.Fatal("empty ForcePolygonCW")
		}
	})

	t.Run("GISFunctionsTests/test_fromwkb", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		pt := gis.MustPoint(1, 2)
		v := evalOne(t, cities.Limit(1), gis.FromWKB(orm.NewValue(pt.WKB()), 4326))
		if g := v.(*gis.GEOSGeometry); g.SRID() != 4326 || !g.Equals(pt) {
			t.Fatalf("got %v", g)
		}
	})

	t.Run("GISFunctionsTests/test_fromwkt", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Limit(1), gis.FromWKT(orm.NewValue("POINT(5 23)"), 4326))
		if g := v.(*gis.GEOSGeometry); g.SRID() != 4326 || !g.Equals(gis.MustPoint(5, 23)) {
			t.Fatalf("got %v", g)
		}
	})

	t.Run("GISFunctionsTests/test_geohash", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Filter(orm.KV{"name": "Chicago"}), gis.GeoHash("point", 8)).(string)
		if len(v) != 8 {
			t.Fatalf("got geohash %q", v)
		}
	})

	t.Run("GISFunctionsTests/test_geometry_distance", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		rows, err := cities.OrderBy(gis.GeometryDistance("point", gis.NewPointWithSRID(-95.363151, 29.763374, 4326)).Asc()).Limit(1).FetchModels(ctx)
		testutil.AssertNoError(t, err)
		n, _ := rows[0].GetFieldValue("name")
		if n != "Houston" {
			t.Fatalf("closest city to Houston coords = %v, want Houston", n)
		}
	})

	t.Run("GISFunctionsTests/test_intersection", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		box := gis.PolygonFromBBox(-109, 37, -102, 41)
		box.SetSRID(4326)
		v := evalOne(t, states.Filter(orm.KV{"name": "Colorado"}), gis.Intersection("poly", box))
		if v.(*gis.GEOSGeometry).Empty() {
			t.Fatal("expected non-empty intersection")
		}
	})

	t.Run("GISFunctionsTests/test_isempty", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Limit(1), gis.IsEmpty("point")).(bool)
		if v {
			t.Fatal("expected IsEmpty == false")
		}
	})

	t.Run("GISFunctionsTests/test_isvalid", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, states.Exclude(orm.KV{"poly__isnull": true}), gis.IsValid("poly")).(bool)
		if !v {
			t.Fatal("expected IsValid == true")
		}
	})

	t.Run("GISFunctionsTests/test_area_with_regular_aggregate", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := states.Exclude(orm.KV{"poly__isnull": true}).Aggregate(ctx, map[string]orm.Expression{"total": orm.Sum(gis.AreaFunc("poly"))})
		testutil.AssertNoError(t, err)
		if res["total"] == nil {
			t.Fatal("expected Sum(Area) non-nil")
		}
	})

	t.Run("GISFunctionsTests/test_area_lookups", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		cnt, err := states.Exclude(orm.KV{"poly__isnull": true}).Annotate(map[string]orm.Expression{"a": gis.AreaFunc("poly")}).Filter(orm.KV{"a__gt": 0}).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt == 0 {
			t.Fatal("expected positive area states")
		}
	})

	t.Run("GISFunctionsTests/test_closest_point", func(t *testing.T) {
		// Closest point check via Project/Interpolate in Go
		ls := testutil.MustGEOS(t, "LINESTRING(0 0, 10 0)")
		d, err := ls.Project(gis.MustPoint(5, 5))
		testutil.AssertNoError(t, err)
		cp, err := ls.Interpolate(d)
		testutil.AssertNoError(t, err)
		if !cp.Equals(gis.MustPoint(5, 0)) {
			t.Fatalf("got %v", cp.WKT())
		}
	})

	t.Run("GISFunctionsTests/test_line_locate_point", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		_, err := tracks.Create(ctx, orm.KV{"name": "L", "line": testutil.MustGEOS(t, "LINESTRING(0 0, 10 0)", gis.WithGEOSSRID(4326))})
		testutil.AssertNoError(t, err)
		v := evalOne(t, tracks.Filter(orm.KV{"name": "L"}), gis.LineLocatePoint("line", gis.NewPointWithSRID(5, 2, 4326))).(float64)
		testutil.AssertAlmostEqual(t, v, 0.5, 6)
	})

	t.Run("GISFunctionsTests/test_make_valid", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		obj, err := polys.Create(ctx, orm.KV{"poly": testutil.MustGEOS(t, "POLYGON((0 0, 2 2, 2 0, 0 2, 0 0))", gis.WithGEOSSRID(4326))})
		testutil.AssertNoError(t, err)
		v := evalOne(t, polys.Filter(orm.KV{"id": obj.PK()}), gis.MakeValid("poly")).(*gis.GEOSGeometry)
		if !v.Valid() {
			t.Fatalf("expected valid geometry, got %s", v.WKT())
		}
	})

	t.Run("GISFunctionsTests/test_make_valid_multipolygon", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, countries.Limit(1), gis.MakeValid("mpoly")).(*gis.GEOSGeometry)
		if v == nil || v.Empty() {
			t.Fatal("expected non-empty multipolygon")
		}
	})

	t.Run("GISFunctionsTests/test_make_valid_output_field", func(t *testing.T) {
		fn := gis.MakeValid("point")
		q := orm.NewQuery(m.City)
		resolved, err := fn.ResolveExpression(q, true, nil, false, false)
		testutil.AssertNoError(t, err)
		out, err := resolved.GetOutputField()
		testutil.AssertNoError(t, err)
		if _, ok := out.(gis.SpatialField); !ok {
			t.Fatalf("expected SpatialField output field, got %T", out)
		}
	})

	t.Run("GISFunctionsTests/test_memsize", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Limit(1), gis.MemSize("point")).(int64)
		if v <= 0 {
			t.Fatalf("got memsize %d", v)
		}
	})

	t.Run("GISFunctionsTests/test_num_geom", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, countries.OrderBy("name"), gis.NumGeometries("mpoly")).(int64)
		if v <= 0 {
			t.Fatalf("got num_geom %d", v)
		}
	})

	t.Run("GISFunctionsTests/test_num_points", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Limit(1), gis.NumPoints("point")).(int64)
		if v != 1 {
			t.Fatalf("got %d", v)
		}
	})

	t.Run("GISFunctionsTests/test_point_on_surface", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, states.Exclude(orm.KV{"poly__isnull": true}), gis.PointOnSurface("poly")).(*gis.GEOSGeometry)
		if v.GeomType() != "Point" {
			t.Fatalf("got %s", v.GeomType())
		}
	})

	t.Run("GISFunctionsTests/test_reverse_geom", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		_, err := tracks.Create(ctx, orm.KV{"name": "Rev", "line": testutil.MustGEOS(t, "LINESTRING(1 2, 3 4)", gis.WithGEOSSRID(4326))})
		testutil.AssertNoError(t, err)
		v := evalOne(t, tracks.Filter(orm.KV{"name": "Rev"}), gis.Reverse("line")).(*gis.GEOSGeometry)
		cs := v.CoordSeq()
		c0, _ := cs.Get(0)
		if c0.X != 3 || c0.Y != 4 {
			t.Fatalf("got %v", c0)
		}
	})

	t.Run("GISFunctionsTests/test_scale", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		obj, err := polys.Create(ctx, orm.KV{"poly": testutil.MustGEOS(t, "POLYGON((0 0, 2 0, 2 2, 0 2, 0 0))", gis.WithGEOSSRID(4326))})
		testutil.AssertNoError(t, err)
		v := evalOne(t, polys.Filter(orm.KV{"id": obj.PK()}), gis.Scale("poly", 2, 3)).(*gis.GEOSGeometry)
		testutil.AssertAlmostEqual(t, v.Area(), 24, 4)
	})

	t.Run("GISFunctionsTests/test_snap_to_grid", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		obj, err := manyPts.Create(ctx, orm.KV{
			"point1": gis.NewPointWithSRID(1.23, 4.56, 4326),
			"point2": gis.NewPointWithSRID(1, 2, 4326),
			"point3": gis.NewPointWithSRID(1, 2, 3857),
		})
		testutil.AssertNoError(t, err)
		v := evalOne(t, manyPts.Filter(orm.KV{"id": obj.PK()}), gis.SnapToGrid("point1", 1.0)).(*gis.GEOSGeometry)
		x, _ := v.X()
		y, _ := v.Y()
		testutil.AssertAlmostEqual(t, x, 1.0, 6)
		testutil.AssertAlmostEqual(t, y, 5.0, 6)
	})

	t.Run("GISFunctionsTests/test_sym_difference", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p := gis.PolygonFromBBox(-109, 37, -100, 41)
		p.SetSRID(4326)
		v := evalOne(t, states.Filter(orm.KV{"name": "Colorado"}), gis.SymDifference("poly", p)).(*gis.GEOSGeometry)
		if v == nil || v.Empty() {
			t.Fatal("expected non-empty SymDifference")
		}
	})

	t.Run("GISFunctionsTests/test_transform", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		v := evalOne(t, cities.Filter(orm.KV{"name": "Houston"}), gis.TransformFunc("point", 3857)).(*gis.GEOSGeometry)
		if v.SRID() != 3857 {
			t.Fatalf("got srid %d", v.SRID())
		}
	})

	t.Run("GISFunctionsTests/test_translate", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		obj, err := manyPts.Create(ctx, orm.KV{
			"point1": gis.NewPointWithSRID(1, 2, 4326),
			"point2": gis.NewPointWithSRID(1, 2, 4326),
			"point3": gis.NewPointWithSRID(1, 2, 3857),
		})
		testutil.AssertNoError(t, err)
		v := evalOne(t, manyPts.Filter(orm.KV{"id": obj.PK()}), gis.Translate("point1", 5, 10)).(*gis.GEOSGeometry)
		x, _ := v.X()
		y, _ := v.Y()
		testutil.AssertAlmostEqual(t, x, 6.0, 6)
		testutil.AssertAlmostEqual(t, y, 12.0, 6)
	})

	t.Run("GISFunctionsTests/test_diff_intersection_union", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p := gis.PolygonFromBBox(-105, 38, -100, 42)
		p.SetSRID(4326)
		if evalOne(t, states.Filter(orm.KV{"name": "Colorado"}), gis.Intersection("poly", p)) == nil {
			t.Fatal("nil intersection")
		}
		if evalOne(t, states.Filter(orm.KV{"name": "Colorado"}), gis.Difference("poly", p)) == nil {
			t.Fatal("nil difference")
		}
		if evalOne(t, states.Filter(orm.KV{"name": "Colorado"}), gis.Union("poly", p)) == nil {
			t.Fatal("nil union")
		}
	})

	t.Run("GISFunctionsTests/test_union", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p := gis.PolygonFromBBox(-105, 38, -100, 42)
		p.SetSRID(4326)
		v := evalOne(t, states.Filter(orm.KV{"name": "Colorado"}), gis.Union("poly", p)).(*gis.GEOSGeometry)
		if v.Area() <= 0 {
			t.Fatal("expected positive union area")
		}
	})

	t.Run("GISFunctionsTests/test_union_mixed_srid", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p := gis.PolygonFromBBox(-11000000, 4000000, -10000000, 5000000)
		p.SetSRID(3857)
		v := evalOne(t, states.Filter(orm.KV{"name": "Colorado"}), gis.Union("poly", p)).(*gis.GEOSGeometry)
		if v.Area() <= 0 {
			t.Fatal("expected positive mixed SRID union area")
		}
	})

	t.Run("GISFunctionsTests/test_argument_validation", func(t *testing.T) {
		for _, badFn := range []*orm.Func{
			gis.AreaFunc("name"),
			gis.AsGeoJSON("name"),
			gis.AsGML("name"),
			gis.AsKML("name"),
			gis.Centroid("name"),
			gis.GeoHash("name"),
			gis.IsEmpty("name"),
			gis.IsValid("name"),
			gis.LengthFunc("name"),
			gis.MemSize("name"),
			gis.NumGeometries("name"),
			gis.NumPoints("name"),
			gis.Perimeter("name"),
		} {
			if _, err := cities.Annotate(map[string]orm.Expression{"x": badFn}).All().FetchModels(ctx); err == nil {
				t.Fatalf("expected error passing non-geometry field to %s", badFn.Function)
			}
		}
	})
}
