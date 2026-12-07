package geoapp

import (
	"context"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGeoExpressions(t *testing.T) {
	tc, m := setupGeoApp(t, true)
	ctx := context.Background()
	db := tc.DB()
	cities := orm.Objects[*orm.DynamicModel](db, m.City)
	manyPts := orm.Objects[*orm.DynamicModel](db, m.ManyPointModel)

	t.Run("GeoExpressionsTests/test_geometry_value_annotation", func(t *testing.T) {
		p := gis.NewPointWithSRID(1, 2, 4326)
		val := orm.NewValue(p.EWKT())
		val.OutputField = gis.GeometryField("g", gis.WithSRID(4326))
		res, err := cities.Filter(orm.KV{"name": "Houston"}).Annotate(map[string]orm.Expression{"val": val}).All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		v, _ := res[0].State().GetAnnotation("val")
		g := v.(*gis.GEOSGeometry)
		if !g.Equals(p) {
			t.Fatalf("got %v", g)
		}
	})

	t.Run("GeoExpressionsTests/test_geometry_value_annotation_different_srid", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p := gis.NewPointWithSRID(-95.363151, 29.763374, 4326)
		distExpr := gis.DistanceFunc("point", p)
		res, err := cities.Filter(orm.KV{"name": "Dallas"}).Annotate(map[string]orm.Expression{"d": distExpr}).All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(res) != 1 {
			t.Fatal("expected 1 city")
		}
	})

	t.Run("GeoExpressionsTests/test_geography_value", func(t *testing.T) {
		geogField := gis.PointField("pt", gis.WithSRID(4326), gis.WithGeography(true))
		val := orm.NewValue(gis.NewPointWithSRID(1, 2, 4326).EWKT())
		val.OutputField = geogField
		res, err := cities.Filter(orm.KV{"name": "Houston"}).Annotate(map[string]orm.Expression{"g": val}).All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(res) != 1 {
			t.Fatal("expected 1 row")
		}
	})

	t.Run("GeoExpressionsTests/test_update_from_other_field", func(t *testing.T) {
		p1 := gis.NewPointWithSRID(1, 2, 4326)
		p2 := gis.NewPointWithSRID(3, 4, 4326)
		obj, err := manyPts.Create(ctx, orm.KV{"point1": p1, "point2": p2, "point3": p1})
		testutil.AssertNoError(t, err)
		_, err = manyPts.Filter(orm.KV{"id": obj.PK()}).Update(ctx, orm.KV{"point1": orm.F("point2")})
		testutil.AssertNoError(t, err)
		got, err := manyPts.Filter(orm.KV{"id": obj.PK()}).Get(ctx)
		testutil.AssertNoError(t, err)
		v1, _ := got.GetFieldValue("point1")
		if !v1.(*gis.GEOSGeometry).Equals(p2) {
			t.Fatalf("got %v, want %v", v1, p2)
		}
	})

	t.Run("GeoExpressionsTests/test_multiple_annotation", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		res, err := cities.Annotate(map[string]orm.Expression{
			"c1": gis.Centroid("point"),
			"c2": gis.EnvelopeFunc("point"),
		}).Filter(orm.KV{"name": "Houston"}).All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		if len(res) != 1 {
			t.Fatal("expected 1 city")
		}
	})

	t.Run("GeoExpressionsTests/test_update_with_expression", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		p1 := gis.NewPointWithSRID(1, 2, 4326)
		obj, err := manyPts.Create(ctx, orm.KV{"point1": p1, "point2": p1, "point3": p1})
		testutil.AssertNoError(t, err)
		_, err = manyPts.Filter(orm.KV{"id": obj.PK()}).Update(ctx, orm.KV{"point2": gis.Translate("point1", 10, 20)})
		testutil.AssertNoError(t, err)
		got, err := manyPts.Filter(orm.KV{"id": obj.PK()}).Get(ctx)
		testutil.AssertNoError(t, err)
		v2, _ := got.GetFieldValue("point2")
		if !v2.(*gis.GEOSGeometry).Equals(gis.NewPointWithSRID(11, 22, 4326)) {
			t.Fatalf("got %v", v2)
		}
	})
}
