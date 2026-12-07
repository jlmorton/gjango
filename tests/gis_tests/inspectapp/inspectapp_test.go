package inspectapp

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestInspectApp(t *testing.T) {
	reg := orm.NewRegistry()
	allOGR := &orm.ModelMeta{
		AppLabel: "inspectapp", ModelName: "allogrfields", ObjectName: "AllOGRFields", DBTable: "inspectapp_allogrfields",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewFloatField("f_float"),
			orm.NewIntegerField("f_int"),
			orm.NewCharField("f_char", orm.WithMaxLength(10)),
			orm.NewDateField("f_date"),
			orm.NewDateTimeField("f_datetime"),
			orm.NewTimeField("f_time"),
			orm.NewDecimalField("f_decimal", 5, 3),
			gis.PolygonField("geom"),
			gis.PointField("point"),
		},
	}
	fields3d := &orm.ModelMeta{
		AppLabel: "inspectapp", ModelName: "fields3d", ObjectName: "Fields3D", DBTable: "inspectapp_fields3d",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			gis.PointField("point", gis.WithDim(3)),
			gis.PointField("pointg", gis.WithDim(3), gis.WithGeography(true)),
			gis.LineStringField("line", gis.WithDim(3)),
			gis.PolygonField("poly", gis.WithDim(3)),
		},
	}
	allOGR.New = func() orm.Model { return orm.NewDynamicModel(allOGR) }
	fields3d.New = func() orm.Model { return orm.NewDynamicModel(fields3d) }
	reg.Register(allOGR)
	reg.Register(fields3d)
	tc := ormtest.NewTestCase(t, reg)
	db := tc.DB()
	ctx := context.Background()

	t.Run("InspectDbTests/test_geom_columns", func(t *testing.T) {
		cols, err := db.Backend().Introspection(db).TableDescription(ctx, "inspectapp_allogrfields")
		testutil.AssertNoError(t, err)
		colMap := map[string]bool{}
		for _, c := range cols {
			colMap[c.Name] = true
		}
		if !colMap["geom"] || !colMap["point"] {
			t.Fatalf("expected geom and point columns in %v", colMap)
		}
	})

	t.Run("InspectDbTests/test_3d_columns", func(t *testing.T) {
		cols, err := db.Backend().Introspection(db).TableDescription(ctx, "inspectapp_fields3d")
		testutil.AssertNoError(t, err)
		colMap := map[string]bool{}
		for _, c := range cols {
			colMap[c.Name] = true
		}
		for _, want := range []string{"point", "pointg", "line", "poly"} {
			if !colMap[want] {
				t.Fatalf("missing 3d column %s", want)
			}
		}
	})

	t.Run("OGRInspectTest/test_poly", func(t *testing.T) {
		shp := testutil.DataPath("test_poly", "test_poly.shp")
		out, err := gis.OGRInspect(shp, "MyModel")
		testutil.AssertNoError(t, err)
		for _, want := range []string{
			"# This is an auto-generated Django model module created by ogrinspect.",
			"from django.contrib.gis.db import models",
			"class MyModel(models.Model):",
			"float = models.FloatField()",
			"str = models.CharField(max_length=80)",
			"geom = models.PolygonField()",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in:\n%s", want, out)
			}
		}
	})

	t.Run("OGRInspectTest/test_poly_multi", func(t *testing.T) {
		shp := testutil.DataPath("test_poly", "test_poly.shp")
		out, err := gis.OGRInspect(shp, "MyModel", gis.OGRInspectOptions{MultiGeom: true})
		testutil.AssertNoError(t, err)
		if !strings.Contains(out, "geom = models.MultiPolygonField()") {
			t.Fatalf("expected MultiPolygonField in:\n%s", out)
		}
		gasShp := testutil.DataPath("gas_lines", "gas_leitung.shp")
		out2, err := gis.OGRInspect(gasShp, "MyModel", gis.OGRInspectOptions{MultiGeom: true})
		testutil.AssertNoError(t, err)
		if !strings.Contains(out2, "geom = models.MultiLineStringField(srid=31253)") {
			t.Fatalf("expected MultiLineStringField(srid=31253) in:\n%s", out2)
		}
	})

	t.Run("OGRInspectTest/test_date_field", func(t *testing.T) {
		shp := testutil.DataPath("cities", "cities.shp")
		out, err := gis.OGRInspect(shp, "City")
		testutil.AssertNoError(t, err)
		for _, want := range []string{
			"name = models.CharField(max_length=80)",
			"density = models.FloatField()",
			"created = models.DateField()",
			"geom = models.PointField()",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in:\n%s", want, out)
			}
		}
	})

	t.Run("OGRInspectTest/test_time_field", func(t *testing.T) {
		gt, err := gis.NewOGRGeomType("Polygon")
		testutil.AssertNoError(t, err)
		ds := &gis.DataSource{
			Layers: []*gis.Layer{{
				Name:      "inspectapp_allogrfields",
				GeomType:  gt,
				FieldDefs: []gis.OGRFieldDefn{{Name: "f_time", Type: gis.OFTTime}},
			}},
		}
		out, err := gis.OGRInspect(ds, "InspectappAllogrfields")
		testutil.AssertNoError(t, err)
		if !strings.Contains(out, "f_time = models.TimeField()") {
			t.Fatalf("expected TimeField in:\n%s", out)
		}
	})

	t.Run("OGRInspectTest/test_management_command", func(t *testing.T) {
		shp := testutil.DataPath("cities", "cities.shp")
		out, err := gis.OGRInspect(shp, "City", gis.OGRInspectOptions{
			Decimal:  []string{"density"},
			NameField: "name",
			Nulls:    []string{"population"},
			Blank:    []string{"created"},
			SRID:     3857,
		})
		testutil.AssertNoError(t, err)
		if !strings.Contains(out, "models.DecimalField(") || !strings.Contains(out, "null=True") || !strings.Contains(out, "blank=True") || !strings.Contains(out, "srid=3857") {
			t.Fatalf("unexpected ogrinspect options output:\n%s", out)
		}
	})

	t.Run("OGRInspectTest/test_mapping_option", func(t *testing.T) {
		shp := testutil.DataPath("cities", "cities.shp")
		out, err := gis.OGRInspect(shp, "City", gis.OGRInspectOptions{Mapping: true})
		testutil.AssertNoError(t, err)
		if !strings.Contains(out, "city_mapping = {") || !strings.Contains(out, "'geom': 'POINT'") {
			t.Fatalf("missing mapping dict in:\n%s", out)
		}
	})
}
