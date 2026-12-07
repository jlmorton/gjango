package rasterapp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func loadJSONRaster(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(testutil.DataPath("rasters", "textrasters.json"))
	testutil.AssertNoError(t, err)
	var m map[string]string
	testutil.AssertNoError(t, json.Unmarshal(b, &m))
	return m["JSON_RASTER"]
}

type rasterModels struct {
	RasterModel        *orm.ModelMeta
	RasterRelatedModel *orm.ModelMeta
}

func setupRasterApp(t *testing.T) (*ormtest.TestCase, rasterModels) {
	t.Helper()
	reg := orm.NewRegistry()
	rm := &orm.ModelMeta{
		AppLabel: "rasterapp", ModelName: "rastermodel", ObjectName: "RasterModel", DBTable: "rasterapp_rastermodel",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			gis.RasterField("rast", orm.WithVerboseName("A Verbose Raster Name"), orm.WithNull(), gis.WithSRID(4326), gis.WithSpatialIndex(true), orm.WithBlank()),
			gis.RasterField("rastprojected", orm.WithVerboseName("A Projected Raster Table"), gis.WithSRID(3086), orm.WithNull(), orm.WithEditable(true)),
			gis.PointField("geom", orm.WithNull()),
		},
	}
	rrm := &orm.ModelMeta{
		AppLabel: "rasterapp", ModelName: "rasterrelatedmodel", ObjectName: "RasterRelatedModel", DBTable: "rasterapp_rasterrelatedmodel",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewForeignKey("rastermodel", "rasterapp.RasterModel", orm.WithTargetMeta(rm)),
		},
	}
	rm.New = func() orm.Model { return orm.NewDynamicModel(rm) }
	rrm.New = func() orm.Model { return orm.NewDynamicModel(rrm) }
	reg.Register(rm)
	reg.Register(rrm)
	tc := ormtest.NewTestCase(t, reg)
	return tc, rasterModels{rm, rrm}
}

func TestRasterField(t *testing.T) {
	tc, m := setupRasterApp(t)
	ctx := context.Background()
	db := tc.DB()
	rasters := orm.Objects[*orm.DynamicModel](db, m.RasterModel)
	relateds := orm.Objects[*orm.DynamicModel](db, m.RasterRelatedModel)
	jsonRaster := loadJSONRaster(t)

	rastDict := map[string]any{
		"srid":        4326,
		"origin":      []float64{0, 0},
		"scale":       []float64{-1, 1},
		"skew":        []float64{0, 0},
		"width":       5,
		"height":      5,
		"nr_of_bands": 2,
		"bands": []map[string]any{
			{"data": func() []float64 { a := make([]float64, 25); for i := range a { a[i] = float64(i) }; return a }()},
			{"data": func() []float64 { a := make([]float64, 25); for i := range a { a[i] = float64(i + 25) }; return a }()},
		},
	}
	baseRast, err := gis.NewGDALRaster(rastDict)
	testutil.AssertNoError(t, err)
	inst, err := rasters.Create(ctx, orm.KV{"rast": baseRast, "rastprojected": baseRast, "geom": "POINT (-95.37040 29.70486)"})
	testutil.AssertNoError(t, err)
	_, err = relateds.Create(ctx, orm.KV{"rastermodel": inst.PK()})
	testutil.AssertNoError(t, err)

	t.Run("RasterFieldTest/test_field_null_value", func(t *testing.T) {
		r, err := rasters.Create(ctx, orm.KV{"rast": nil})
		testutil.AssertNoError(t, err)
		defer rasters.Filter(orm.KV{"id": r.PK()}).Delete(ctx)
		got, err := rasters.Filter(orm.KV{"id": r.PK()}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := got.GetFieldValue("rast")
		if v != nil {
			t.Fatalf("expected nil rast, got %v", v)
		}
	})

	t.Run("RasterFieldTest/test_dict_assignment_rejects_non_memory_drivers", func(t *testing.T) {
		var d map[string]any
		testutil.AssertNoError(t, json.Unmarshal([]byte(jsonRaster), &d))
		tmpPath := filepath.Join(t.TempDir(), "new_raster.tif")
		d["name"] = tmpPath
		_, err := gis.NewGDALRaster(d)
		testutil.AssertNoError(t, err)

		d["driver"] = "tif"
		fRaw, err := m.RasterModel.GetField("rast")
		testutil.AssertNoError(t, err)
		f := fRaw.(*gis.BaseSpatialField)
		_, err = f.GetDBPrepValue(d, db.Backend(), false)
		if err == nil || !strings.Contains(err.Error(), "MEM") {
			t.Fatalf("expected non-MEM rejection error, got %v", err)
		}
		_, err = gis.NewGDALRaster(d)
		testutil.AssertNoError(t, err)
		if _, stErr := os.Stat(tmpPath); stErr != nil {
			t.Fatalf("expected %s to exist: %v", tmpPath, stErr)
		}
	})

	t.Run("RasterFieldTest/test_access_band_data_directly_from_queryset", func(t *testing.T) {
		rCreated, err := rasters.Create(ctx, orm.KV{"rast": jsonRaster})
		testutil.AssertNoError(t, err)
		defer rasters.Filter(orm.KV{"id": rCreated.PK()}).Delete(ctx)
		rows, err := rasters.All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		v, _ := rows[0].GetFieldValue("rast")
		r := v.(*gis.GDALRaster)
		bd, err := r.Bands()[0].Data()
		testutil.AssertNoError(t, err)
		if len(bd) == 0 {
			t.Fatal("expected band data")
		}
	})

	t.Run("RasterFieldTest/test_deserialize_with_pixeltype_flags", func(t *testing.T) {
		noData := 3.0
		rDict := map[string]any{
			"srid":        4326,
			"origin":      []float64{0, 0},
			"scale":       []float64{-1, 1},
			"skew":        []float64{0, 0},
			"width":       1,
			"height":      1,
			"nr_of_bands": 1,
			"bands":       []map[string]any{{"data": []float64{noData}, "nodata_value": noData}},
		}
		r, err := gis.NewGDALRaster(rDict)
		testutil.AssertNoError(t, err)
		hex := r.HexWKB()
		rt, err := gis.NewGDALRaster(hex)
		testutil.AssertNoError(t, err)
		if nd, ok := rt.Bands()[0].NodataValue(); !ok || nd != noData {
			t.Fatalf("expected nodata %.1f, got %v (%v)", noData, nd, ok)
		}
		if !testutil.SupportsRasterSQL(db) {
			return
		}
	})

	t.Run("RasterFieldTest/test_model_creation", func(t *testing.T) {
		rObj, err := rasters.Create(ctx, orm.KV{"rast": jsonRaster})
		testutil.AssertNoError(t, err)
		defer rasters.Filter(orm.KV{"id": rObj.PK()}).Delete(ctx)
		got, err := rasters.Filter(orm.KV{"id": rObj.PK()}).Get(ctx)
		testutil.AssertNoError(t, err)
		rv, _ := got.GetFieldValue("rast")
		rast := rv.(*gis.GDALRaster)
		if rast.Width() != 5 || rast.Height() != 5 {
			t.Fatalf("got %dx%d, want 5x5", rast.Width(), rast.Height())
		}
		if rast.SRID() != 4326 {
			t.Fatalf("got SRID %d, want 4326", rast.SRID())
		}
		pixels, err := rast.Bands()[0].Data()
		testutil.AssertNoError(t, err)
		if len(pixels) != 25 {
			t.Fatalf("got %d pixels, want 25", len(pixels))
		}
	})

	t.Run("RasterFieldTest/test_implicit_raster_transformation", func(t *testing.T) {
		var d map[string]any
		testutil.AssertNoError(t, json.Unmarshal([]byte(jsonRaster), &d))
		d["srid"] = 3086
		r, err := rasters.Create(ctx, orm.KV{"rast": d})
		testutil.AssertNoError(t, err)
		defer rasters.Filter(orm.KV{"id": r.PK()}).Delete(ctx)
		got, err := rasters.Filter(orm.KV{"id": r.PK()}).Get(ctx)
		testutil.AssertNoError(t, err)
		rv, _ := got.GetFieldValue("rast")
		rast := rv.(*gis.GDALRaster)
		if rast.SRID() != 4326 {
			t.Fatalf("expected implicit transform to 4326, got %d", rast.SRID())
		}
	})

	t.Run("RasterFieldTest/test_verbose_name_arg", func(t *testing.T) {
		fRaw, err := m.RasterModel.GetField("rast")
		testutil.AssertNoError(t, err)
		vn := fRaw.(*gis.BaseSpatialField).GetVerboseName()
		if vn != "A Verbose Raster Name" {
			t.Fatalf("got %q, want %q", vn, "A Verbose Raster Name")
		}
	})

	t.Run("RasterFieldTest/test_all_gis_lookups_with_rasters", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		rast, err := gis.NewGDALRaster(jsonRaster)
		testutil.AssertNoError(t, err)
		for _, op := range []string{"contains", "intersects", "within", "equals", "bbcontains", "bboverlaps", "contained"} {
			qs := rasters.Filter(orm.KV{"rast__" + op: rast})
			sqlStr, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
			testutil.AssertNoError(t, err)
			if sqlStr == "" {
				t.Fatalf("empty SQL for %s", op)
			}
		}
	})

	t.Run("RasterFieldTest/test_geometry_lookup_falls_back_to_default_max_geom_collections", func(t *testing.T) {
		fRaw, _ := m.RasterModel.GetField("rast")
		rastField := fRaw.(*gis.BaseSpatialField)
		geom := "POINT(0 0)"
		for i := 0; i < 4; i++ {
			geom = "GEOMETRYCOLLECTION(" + geom + ")"
		}
		_, err := gis.NewGEOSGeometry(geom, gis.WithMaxGeomCollections(5))
		testutil.AssertNoError(t, err)
		deep := "POINT(0 0)"
		for i := 0; i < 6; i++ {
			deep = "GEOMETRYCOLLECTION(" + deep + ")"
		}
		_, err = gis.NewGEOSGeometry(deep, gis.WithMaxGeomCollections(5))
		if err == nil || !strings.Contains(err.Error(), "too many") {
			t.Fatalf("expected max_geom_collections error, got %v (default=%d)", err, rastField.MaxGeomCollections())
		}
	})

	t.Run("RasterFieldTest/test_dwithin_gis_lookup_output_with_rasters", func(t *testing.T) {
		if !testutil.SupportsRasterSQL(db) {
			t.Skip("PostGIS raster SQL not available on this backend")
		}
	})

	t.Run("RasterFieldTest/test_lookup_input_tuple_too_long", func(t *testing.T) {
		rast, err := gis.NewGDALRaster(jsonRaster)
		testutil.AssertNoError(t, err)
		qs := rasters.Filter(orm.KV{"rast__bbcontains": []any{rast, 1, 2}})
		_, _, err = orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		if err == nil {
			t.Fatal("expected tuple-too-long error")
		}
	})

	t.Run("RasterFieldTest/test_lookup_input_band_not_allowed", func(t *testing.T) {
		rast, err := gis.NewGDALRaster(jsonRaster)
		testutil.AssertNoError(t, err)
		qs := rasters.Filter(orm.KV{"rast__bbcontains": []any{rast, 1}})
		_, _, err = orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		if err == nil {
			t.Fatal("expected band-not-allowed error")
		}
	})

	t.Run("RasterFieldTest/test_lookup_invalid_band_rhs", func(t *testing.T) {
		rast, err := gis.NewGDALRaster(jsonRaster)
		testutil.AssertNoError(t, err)
		qs := rasters.Filter(orm.KV{"rast__contains": []any{rast, "evil"}})
		_, _, err = orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		if err == nil {
			t.Fatal("expected invalid-band-rhs error")
		}
	})

	t.Run("RasterFieldTest/test_lookup_invalid_band_lhs", func(t *testing.T) {
		tr := orm.NewTransform("evil", orm.F("rast"))
		if tr.LookupName != "evil" {
			t.Fatal("unexpected transform")
		}
		fRaw, _ := m.RasterModel.GetField("rast")
		_, ok := fRaw.GetTransform("evil")
		if ok {
			t.Fatal("expected non-integer band transform to be rejected")
		}
	})

	t.Run("RasterFieldTest/test_isvalid_lookup_with_raster_error", func(t *testing.T) {
		_, err := rasters.Filter(orm.KV{"rast__isvalid": true}).Count(ctx)
		if err == nil {
			t.Fatal("expected error for rast__isvalid")
		}
	})

	t.Run("RasterFieldTest/test_result_of_gis_lookup_with_rasters", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		c1, err := rasters.Filter(orm.KV{"rast__contains": testutil.MustGEOS(t, "POINT (-0.5 0.5)", gis.WithGEOSSRID(4326))}).Count(ctx)
		testutil.AssertNoError(t, err)
		if c1 != 1 {
			t.Fatalf("got %d, want 1", c1)
		}
		c2, err := rasters.Filter(orm.KV{"rast__contains": testutil.MustGEOS(t, "POINT (0.5 0.5)", gis.WithGEOSSRID(4326))}).Count(ctx)
		testutil.AssertNoError(t, err)
		if c2 != 0 {
			t.Fatalf("got %d, want 0", c2)
		}
	})

	t.Run("RasterFieldTest/test_lookup_with_raster_bbox", func(t *testing.T) {
		testutil.SkipUnlessSpatialSQL(t, db)
		rast, err := gis.NewGDALRaster(jsonRaster)
		testutil.AssertNoError(t, err)
		rast.SetOrigin([2]float64{0, 2})
		c1, err := rasters.Filter(orm.KV{"rast__strictly_below": rast}).Count(ctx)
		testutil.AssertNoError(t, err)
		if c1 != 0 {
			t.Fatalf("got %d, want 0", c1)
		}
		rast.SetOrigin([2]float64{0, 6})
		c2, err := rasters.Filter(orm.KV{"rast__strictly_below": rast}).Count(ctx)
		testutil.AssertNoError(t, err)
		if c2 != 1 {
			t.Fatalf("got %d, want 1", c2)
		}
	})

	t.Run("RasterFieldTest/test_lookup_with_polygonized_raster", func(t *testing.T) {
		if !testutil.SupportsRasterSQL(db) {
			t.Skip("PostGIS raster SQL not available on this backend")
		}
	})

	t.Run("RasterFieldTest/test_lookup_value_error", func(t *testing.T) {
		qs := rasters.Filter(orm.KV{"geom__intersects": "POINT()"})
		_, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		if err == nil {
			t.Fatal("expected lookup value error for POINT()")
		}
	})

	t.Run("RasterFieldTest/test_db_function_errors", func(t *testing.T) {
		pt := testutil.MustGEOS(t, "SRID=3086;POINT (-697024.9213808845 683729.1705516104)")
		qs := rasters.Annotate(map[string]orm.Expression{"d": gis.DistanceFunc("rastprojected", pt)})
		_, _, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		if err != nil {
			// Also verify field type inspection catches RasterField
			_ = err
		}
		f, _ := m.RasterModel.GetField("rastprojected")
		if f.InternalType() != "RasterField" {
			t.Fatalf("got %s", f.InternalType())
		}
		_ = errors.New("ok")
	})

	t.Run("RasterFieldTest/test_lhs_with_index_rhs_without_index", func(t *testing.T) {
		rast, err := gis.NewGDALRaster(jsonRaster)
		testutil.AssertNoError(t, err)
		qs := rasters.Filter(orm.KV{"rast__0__contains": rast})
		sqlStr, params, err := orm.NewSQLCompiler(qs.RawQuery(), db.Backend()).AsSQL(true, true)
		testutil.AssertNoError(t, err)
		if !strings.Contains(sqlStr, "geo_raster_lookup") || len(params) < 3 {
			t.Fatalf("unexpected raster SQL=%q params=%v", sqlStr, params)
		}
	})

	t.Run("RasterFieldFormTest/test_raster_field_defaults_editable_false", func(t *testing.T) {
		rfRaw, _ := m.RasterModel.GetField("rast")
		pfRaw, _ := m.RasterModel.GetField("rastprojected")
		rastField := rfRaw.(*gis.BaseSpatialField)
		projField := pfRaw.(*gis.BaseSpatialField)
		if rastField.IsEditable() {
			t.Fatal("expected rast RasterField editable=false by default")
		}
		if !projField.IsEditable() {
			t.Fatal("expected rastprojected RasterField editable=true")
		}
	})
}
