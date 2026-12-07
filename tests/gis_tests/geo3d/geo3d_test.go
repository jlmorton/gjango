package geo3d

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func setupGeo3D(t *testing.T) (*ormtest.TestCase, map[string]*orm.ModelMeta) {
	t.Helper()
	reg := orm.NewRegistry()
	models := map[string]*orm.ModelMeta{
		"City3D": {
			AppLabel: "geo3d", ModelName: "city3d", ObjectName: "City3D", DBTable: "geo3d_city3d",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(30)), gis.PointField("point", gis.WithDim(3))},
		},
		"Interstate2D": {
			AppLabel: "geo3d", ModelName: "interstate2d", ObjectName: "Interstate2D", DBTable: "geo3d_interstate2d",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(20)), gis.LineStringField("line")},
		},
		"Interstate3D": {
			AppLabel: "geo3d", ModelName: "interstate3d", ObjectName: "Interstate3D", DBTable: "geo3d_interstate3d",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(20)), gis.LineStringField("line", gis.WithDim(3))},
		},
		"Polygon3D": {
			AppLabel: "geo3d", ModelName: "polygon3d", ObjectName: "Polygon3D", DBTable: "geo3d_polygon3d",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(20)), gis.PolygonField("poly", gis.WithDim(3))},
		},
		"Polygon2D": {
			AppLabel: "geo3d", ModelName: "polygon2d", ObjectName: "Polygon2D", DBTable: "geo3d_polygon2d",
			Fields: []orm.Field{orm.NewAutoField("id", orm.WithPrimaryKey()), orm.NewCharField("name", orm.WithMaxLength(20)), gis.PolygonField("poly")},
		},
	}
	for _, m := range models {
		mm := m
		mm.New = func() orm.Model { return orm.NewDynamicModel(mm) }
		reg.Register(mm)
	}
	tc := ormtest.NewTestCase(t, reg)
	return tc, models
}

func TestGeo3D(t *testing.T) {
	tc, m := setupGeo3D(t)
	ctx := context.Background()
	db := tc.DB()
	cities := orm.Objects[*orm.DynamicModel](db, m["City3D"])
	lines := orm.Objects[*orm.DynamicModel](db, m["Interstate3D"])
	polys := orm.Objects[*orm.DynamicModel](db, m["Polygon3D"])

	_, _ = cities.Create(ctx, orm.KV{"name": "Houston", "point": gis.NewPoint3DWithSRID(-95.363151, 29.763374, 15, 4326)})
	_, _ = cities.Create(ctx, orm.KV{"name": "Dallas", "point": gis.NewPoint3DWithSRID(-96.801611, 32.782057, 130, 4326)})
	_, _ = lines.Create(ctx, orm.KV{"name": "I-45", "line": testutil.MustGEOS(t, "LINESTRING Z (0 0 0, 3 4 12)", gis.WithGEOSSRID(4326))})
	_, _ = polys.Create(ctx, orm.KV{"name": "P1", "poly": testutil.MustGEOS(t, "POLYGON Z ((0 0 0, 2 0 0, 2 2 10, 0 2 10, 0 0 0))", gis.WithGEOSSRID(4326))})

	t.Run("Geo3DTest/test_3d_hasz", func(t *testing.T) {
		c, err := cities.Filter(orm.KV{"name": "Houston"}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := c.GetFieldValue("point")
		if !v.(*gis.GEOSGeometry).HasZ() {
			t.Fatal("expected 3D point HasZ=true")
		}
	})

	t.Run("Geo3DTest/test_3d_polygons", func(t *testing.T) {
		p, err := polys.Filter(orm.KV{"name": "P1"}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := p.GetFieldValue("poly")
		g := v.(*gis.GEOSGeometry)
		if !g.HasZ() || g.GeomType() != "Polygon" {
			t.Fatalf("got %s hasZ=%v", g.GeomType(), g.HasZ())
		}
	})

	t.Run("Geo3DTest/test_3d_layermapping", func(t *testing.T) {
		tc2, m2 := setupGeo3D(t)
		lm, err := gis.NewLayerMapping(m2["City3D"], testutil.DataPath("cities", "cities.shp"), map[string]any{"name": "Name", "point": "POINT"}, gis.LayerMappingOptions{
			Registry: tc2.Registry(), DB: tc2.DB(),
		})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true}))
	})

	t.Run("Geo3DTest/test_bulk_create_point_field", func(t *testing.T) {
		tc2, m2 := setupGeo3D(t)
		cities2 := orm.Objects[*orm.DynamicModel](tc2.DB(), m2["City3D"])
		m1 := orm.NewDynamicModel(m2["City3D"])
		_ = m1.SetFieldValue("name", "Bulk1")
		_ = m1.SetFieldValue("point", gis.NewPoint3DWithSRID(1, 2, 3, 4326))
		_, err := cities2.BulkCreate(ctx, []*orm.DynamicModel{m1})
		testutil.AssertNoError(t, err)
	})

	t.Run("Geo3DTest/test_union", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := cities.Aggregate(ctx, map[string]orm.Expression{"u": gis.UnionAgg("point")})
		testutil.AssertNoError(t, err)
		if res["u"] == nil {
			t.Fatal("expected 3D union")
		}
	})

	t.Run("Geo3DTest/test_extent", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := cities.Aggregate(ctx, map[string]orm.Expression{"ext": gis.Extent3D("point")})
		testutil.AssertNoError(t, err)
		if ext, ok := res["ext"].([]float64); !ok || len(ext) != 6 {
			t.Fatalf("expected 6-element Extent3D, got %#v", res["ext"])
		}
	})

	t.Run("Geo3DTest/test_extent3d_filter", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := cities.Filter(orm.KV{"name": "Houston"}).Aggregate(ctx, map[string]orm.Expression{"ext": gis.Extent3D("point")})
		testutil.AssertNoError(t, err)
		ext := res["ext"].([]float64)
		testutil.AssertAlmostEqual(t, ext[2], 15, 6)
	})

	// Geo3DFunctionsTests (6)
	t.Run("Geo3DFunctionsTests/test_kml", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r, err := cities.Filter(orm.KV{"name": "Houston"}).Annotate(map[string]orm.Expression{"kml": gis.AsKML("point")}).Get(ctx)
		testutil.AssertNoError(t, err)
		k, _ := r.State().GetAnnotation("kml")
		if !strings.Contains(k.(string), ",15") {
			t.Fatalf("expected 3D Z coord in KML %q", k)
		}
	})

	t.Run("Geo3DFunctionsTests/test_geojson", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r, err := cities.Filter(orm.KV{"name": "Houston"}).Annotate(map[string]orm.Expression{"gj": gis.AsGeoJSON("point")}).Get(ctx)
		testutil.AssertNoError(t, err)
		s, _ := r.State().GetAnnotation("gj")
		var m2 map[string]any
		testutil.AssertNoError(t, json.Unmarshal([]byte(s.(string)), &m2))
		coords := m2["coordinates"].([]any)
		if len(coords) != 3 {
			t.Fatalf("expected 3D coordinates, got %v", coords)
		}
	})

	t.Run("Geo3DFunctionsTests/test_perimeter", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r, err := polys.Annotate(map[string]orm.Expression{"p": gis.Perimeter("poly")}).Get(ctx)
		testutil.AssertNoError(t, err)
		if v, _ := r.State().GetAnnotation("p"); v == nil {
			t.Fatal("expected perimeter")
		}
	})

	t.Run("Geo3DFunctionsTests/test_length", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r, err := lines.Annotate(map[string]orm.Expression{"l": gis.LengthFunc("line")}).Get(ctx)
		testutil.AssertNoError(t, err)
		if v, _ := r.State().GetAnnotation("l"); v == nil {
			t.Fatal("expected length")
		}
	})

	t.Run("Geo3DFunctionsTests/test_scale", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r, err := cities.Filter(orm.KV{"name": "Houston"}).Annotate(map[string]orm.Expression{"s": gis.Scale("point", 1, 1, 2)}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := r.State().GetAnnotation("s")
		z, _ := v.(*gis.GEOSGeometry).Z()
		testutil.AssertAlmostEqual(t, z, 30, 6)
	})

	t.Run("Geo3DFunctionsTests/test_translate", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		r, err := cities.Filter(orm.KV{"name": "Houston"}).Annotate(map[string]orm.Expression{"t": gis.Translate("point", 0, 0, 5)}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := r.State().GetAnnotation("t")
		z, _ := v.(*gis.GEOSGeometry).Z()
		testutil.AssertAlmostEqual(t, z, 20, 6)
	})
}
