package core_tests

import (
	"reflect"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
)

func TestFieldsTests(t *testing.T) {
	t.Run("FieldsTests/test_area_field_deepcopy", func(t *testing.T) {
		f := gis.NewAreaField(gis.PolygonField("poly"))
		cp := f.Clone()
		if cp == f || cp.InternalType() != "AreaField" {
			t.Fatalf("unexpected clone %v", cp)
		}
	})

	t.Run("FieldsTests/test_distance_field_deepcopy", func(t *testing.T) {
		f := gis.NewDistanceField(gis.PointField("pt"))
		cp := f.Clone()
		if cp == f || cp.InternalType() != "DistanceField" {
			t.Fatalf("unexpected clone %v", cp)
		}
	})

	t.Run("GeometryFieldTests/test_deconstruct_empty", func(t *testing.T) {
		f := gis.GeometryField("geom")
		path, args, kwargs := f.Deconstruct()
		if path != "django.contrib.gis.db.models.fields.GeometryField" || len(args) != 0 {
			t.Fatalf("unexpected deconstruct: %s %v", path, args)
		}
		if !reflect.DeepEqual(kwargs, map[string]any{"srid": 4326}) {
			t.Fatalf("unexpected kwargs: %v", kwargs)
		}
	})

	t.Run("GeometryFieldTests/test_deconstruct_values", func(t *testing.T) {
		f := gis.GeometryField("geom",
			gis.WithSRID(4067),
			gis.WithSpatialIndex(false),
			gis.WithDim(3),
			gis.WithGeography(true),
			gis.WithExtent([4]float64{518124.75, 5923892.0, 523320.25, 5930198.0}),
			gis.WithTolerance(0.01),
		)
		_, _, kwargs := f.Deconstruct()
		expected := map[string]any{
			"srid":          4067,
			"spatial_index": false,
			"dim":           3,
			"geography":     true,
			"extent":        [4]float64{518124.75, 5923892.0, 523320.25, 5930198.0},
			"tolerance":     0.01,
		}
		if !reflect.DeepEqual(kwargs, expected) {
			t.Fatalf("got %v, want %v", kwargs, expected)
		}
	})

	t.Run("GeometryFieldTests/test_deconstruct_max_geom_collections", func(t *testing.T) {
		f := gis.GeometryField("geom", gis.WithFieldMaxGeomCollections(10))
		_, _, kwargs := f.Deconstruct()
		if !reflect.DeepEqual(kwargs, map[string]any{"srid": 4326, "max_geom_collections": 10}) {
			t.Fatalf("got %v", kwargs)
		}
	})

	t.Run("GeometryFieldTests/test_formfield_forwards_max_geom_collections", func(t *testing.T) {
		f := gis.GeometryField("geom", gis.WithFieldMaxGeomCollections(1))
		ff := gis.FormGeometryField(gis.WithFormMaxCollections(f.MaxGeomCollections()))
		if ff.MaxCollections != 1 {
			t.Fatalf("got %d, want 1", ff.MaxCollections)
		}
	})

	t.Run("GeometryFieldTests/test_get_prep_value_without_max_geom_collections_uses_default", func(t *testing.T) {
		f := gis.GeometryField("geom")
		if f.MaxGeomCollections() != gis.MaxGeomCollections {
			t.Fatalf("got %d", f.MaxGeomCollections())
		}
		val, err := f.GetPrepValue("POINT(1 2)")
		if err != nil {
			t.Fatal(err)
		}
		g, ok := val.(*gis.GEOSGeometry)
		if !ok || g.SRID() != 4326 {
			t.Fatalf("unexpected prep value %T %v", val, val)
		}
	})

	t.Run("RasterFieldTests/test_deconstruct_editable", func(t *testing.T) {
		f1 := gis.RasterField("rst")
		_, _, kw1 := f1.Deconstruct()
		if !reflect.DeepEqual(kw1, map[string]any{"srid": 4326}) {
			t.Fatalf("got %v", kw1)
		}
		f2 := gis.RasterField("rst", orm.WithEditable(true))
		_, _, kw2 := f2.Deconstruct()
		if !reflect.DeepEqual(kw2, map[string]any{"srid": 4326, "editable": true}) {
			t.Fatalf("got %v", kw2)
		}
	})
}
