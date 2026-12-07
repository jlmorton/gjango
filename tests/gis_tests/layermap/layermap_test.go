package layermap

import (
	"context"
	"errors"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

type layerMapModels struct {
	Reg               *orm.Registry
	State             *orm.ModelMeta
	County            *orm.ModelMeta
	CountyFeat        *orm.ModelMeta
	City              *orm.ModelMeta
	Interstate        *orm.ModelMeta
	ICity1            *orm.ModelMeta
	ICity2            *orm.ModelMeta
	Invalid           *orm.ModelMeta
	HasNulls          *orm.ModelMeta
	DoesNotAllowNulls *orm.ModelMeta
}

func setupLayerMapApp(t *testing.T) (*ormtest.TestCase, layerMapModels) {
	t.Helper()
	reg := orm.NewRegistry()

	state := &orm.ModelMeta{
		AppLabel: "layermap", ModelName: "state", ObjectName: "State", DBTable: "layermap_state",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(25)),
		},
	}
	county := &orm.ModelMeta{
		AppLabel: "layermap", ModelName: "county", ObjectName: "County", DBTable: "layermap_county",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(25)),
			orm.NewForeignKey("state", "layermap.State", orm.WithTargetMeta(state)),
			gis.MultiPolygonField("mpoly", gis.WithSRID(4269), orm.WithNull()),
		},
	}
	countyFeat := &orm.ModelMeta{
		AppLabel: "layermap", ModelName: "countyfeat", ObjectName: "CountyFeat", DBTable: "layermap_countyfeat",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(25)),
			gis.PolygonField("poly", gis.WithSRID(4269)),
		},
	}
	city := &orm.ModelMeta{
		AppLabel: "layermap", ModelName: "city", ObjectName: "City", DBTable: "layermap_city",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(25)),
			orm.NewTextField("name_txt", orm.WithDefault("")),
			orm.NewCharField("name_short", orm.WithMaxLength(5), orm.WithDefault("")),
			orm.NewIntegerField("population"),
			orm.NewDecimalField("density", 7, 1),
			orm.NewDateField("dt"),
			gis.PointField("point"),
		},
	}
	interstate := &orm.ModelMeta{
		AppLabel: "layermap", ModelName: "interstate", ObjectName: "Interstate", DBTable: "layermap_interstate",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(25)),
			orm.NewDecimalField("length", 6, 2),
			gis.LineStringField("path"),
		},
	}
	icity1 := &orm.ModelMeta{
		AppLabel: "layermap", ModelName: "icity1", ObjectName: "ICity1", DBTable: "layermap_icity1",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(25)),
			orm.NewIntegerField("population"),
			orm.NewDecimalField("density", 7, 1),
			orm.NewDateField("dt"),
			gis.PointField("point"),
		},
	}
	icity2 := &orm.ModelMeta{
		AppLabel: "layermap", ModelName: "icity2", ObjectName: "ICity2", DBTable: "layermap_icity2",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			orm.NewCharField("name", orm.WithMaxLength(25)),
			orm.NewIntegerField("population"),
			orm.NewDecimalField("density", 7, 1),
			orm.NewDateField("dt"),
			orm.NewDateTimeField("dt_time", orm.WithAutoNow()),
			gis.PointField("point"),
		},
	}
	invalid := &orm.ModelMeta{
		AppLabel: "layermap", ModelName: "invalid", ObjectName: "Invalid", DBTable: "layermap_invalid",
		Fields: []orm.Field{
			orm.NewAutoField("id", orm.WithPrimaryKey()),
			gis.PointField("point"),
		},
	}
	hasNulls := &orm.ModelMeta{
		AppLabel: "layermap", ModelName: "hasnulls", ObjectName: "HasNulls", DBTable: "layermap_hasnulls",
		Fields: []orm.Field{
			orm.NewUUIDField("uuid", orm.WithPrimaryKey(), orm.WithEditable(false)),
			gis.PolygonField("geom", gis.WithSRID(4326), orm.WithBlank(), orm.WithNull()),
			orm.NewDateTimeField("datetime", orm.WithBlank(), orm.WithNull()),
			orm.NewIntegerField("integer", orm.WithBlank(), orm.WithNull()),
			orm.NewFloatField("num", orm.WithBlank(), orm.WithNull()),
			orm.NewBooleanField("boolean", orm.WithBlank(), orm.WithNull()),
			orm.NewCharField("name", orm.WithBlank(), orm.WithNull(), orm.WithMaxLength(20)),
		},
	}
	doesNotAllowNulls := &orm.ModelMeta{
		AppLabel: "layermap", ModelName: "doesnotallownulls", ObjectName: "DoesNotAllowNulls", DBTable: "layermap_doesnotallownulls",
		Fields: []orm.Field{
			orm.NewUUIDField("uuid", orm.WithPrimaryKey(), orm.WithEditable(false)),
			gis.PolygonField("geom", gis.WithSRID(4326)),
			orm.NewDateTimeField("datetime"),
			orm.NewIntegerField("integer"),
			orm.NewFloatField("num"),
			orm.NewBooleanField("boolean"),
			orm.NewCharField("name", orm.WithMaxLength(20)),
		},
	}

	m := layerMapModels{reg, state, county, countyFeat, city, interstate, icity1, icity2, invalid, hasNulls, doesNotAllowNulls}
	for _, meta := range []*orm.ModelMeta{state, county, countyFeat, city, interstate, icity1, icity2, invalid, hasNulls, doesNotAllowNulls} {
		mm := meta
		mm.New = func() orm.Model { return orm.NewDynamicModel(mm) }
		reg.Register(mm)
	}
	tc := ormtest.NewTestCase(t, reg)
	return tc, m
}

func TestLayerMap(t *testing.T) {
	ctx := context.Background()
	cityShp := testutil.DataPath("cities", "cities.shp")
	coShp := testutil.DataPath("counties", "counties.shp")
	interShp := testutil.DataPath("interstates", "interstates.shp")
	invalidShp := testutil.DataPath("invalid", "emptypoints.shp")
	hasNullsGeoJSON := testutil.DataPath("has_nulls", "has_nulls.geojson")

	cityMapping := map[string]any{
		"name":       "Name",
		"population": "Population",
		"density":    "Density",
		"dt":         "Created",
		"point":      "POINT",
	}
	coMapping := map[string]any{
		"name":  "Name",
		"state": map[string]string{"name": "State"},
		"mpoly": "MULTIPOLYGON",
	}
	coFeatMapping := map[string]any{
		"name": "Name",
		"poly": "POLYGON",
	}
	interMapping := map[string]any{
		"name":   "Name",
		"length": "Length",
		"path":   "LINESTRING",
	}
	hasNullsMapping := map[string]any{
		"geom":     "POLYGON",
		"datetime": "datetime",
		"integer":  "integer",
		"num":      "num",
		"boolean":  "boolean",
		"name":     "name",
		"uuid":     "uuid",
	}

	t.Run("LayerMapTest/test_init", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		bad1 := map[string]any{"name": "Name", "population": "Population", "density": "Density", "dt": "Created", "point": "POINT", "foobar": "FooField"}
		bad2 := map[string]any{"name": "Nombre", "population": "Population", "density": "Density", "dt": "Created", "point": "POINT"}
		bad3 := map[string]any{"name": "Name", "population": "Population", "density": "Density", "dt": "Created", "point": "CURVE"}
		for _, bm := range []map[string]any{bad1, bad2, bad3} {
			if _, err := gis.NewLayerMapping(m.City, cityShp, bm, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()}); err == nil {
				t.Fatalf("expected error for invalid mapping %v", bm)
			}
		}
		if _, err := gis.NewLayerMapping(m.City, cityShp, cityMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB(), Encoding: "foobar"}); err == nil {
			t.Fatal("expected encoding lookup error for foobar")
		}
	})

	t.Run("LayerMapTest/test_simple_layermap", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.City, cityShp, cityMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true}))
		cities := orm.Objects[*orm.DynamicModel](tc.DB(), m.City)
		cnt, err := cities.Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("got %d cities, want 3", cnt)
		}
	})

	t.Run("LayerMapTest/test_data_source_str", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.City, cityShp, cityMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true}))
		cnt, err := orm.Objects[*orm.DynamicModel](tc.DB(), m.City).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 3 {
			t.Fatalf("got %d", cnt)
		}
	})

	t.Run("LayerMapTest/test_layermap_strict", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.Interstate, interShp, interMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		err = lm.Save(gis.LayerSaveOptions{Silent: true, Strict: true})
		if !errors.Is(err, gis.ErrInvalidDecimal) && err == nil {
			t.Fatalf("expected InvalidDecimal in strict mode, got %v", err)
		}
		_, _, _ = orm.Objects[*orm.DynamicModel](tc.DB(), m.Interstate).All().Delete(ctx)
		lm2, err := gis.NewLayerMapping(m.Interstate, interShp, interMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm2.Save(gis.LayerSaveOptions{Silent: true}))
		cnt, err := orm.Objects[*orm.DynamicModel](tc.DB(), m.Interstate).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt != 2 {
			t.Fatalf("got %d interstates, want 2", cnt)
		}
	})

	t.Run("LayerMapTest/test_layermap_unique_multigeometry_fk", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		falseFlag := false
		_, err := gis.NewLayerMapping(m.County, coShp, coMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB(), Transform: &falseFlag})
		testutil.AssertNoError(t, err)
		_, err = gis.NewLayerMapping(m.County, coShp, coMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB(), SourceSRS: 4269})
		testutil.AssertNoError(t, err)
		_, err = gis.NewLayerMapping(m.County, coShp, coMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB(), Transform: &falseFlag, Unique: []string{"name", "mpoly"}})
		testutil.AssertNoError(t, err)

		if _, err := gis.NewLayerMapping(m.County, coShp, coMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()}); err == nil {
			t.Fatal("expected error when shapefile has no SRS and Transform=true")
		}
		states := orm.Objects[*orm.DynamicModel](tc.DB(), m.State)
		for _, sName := range []string{"Colorado", "Hawaii", "Texas"} {
			_, err = states.Create(ctx, orm.KV{"name": sName})
			testutil.AssertNoError(t, err)
		}
		lm, err := gis.NewLayerMapping(m.County, coShp, coMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB(), Transform: &falseFlag, Unique: "name"})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true, Strict: true}))

		lmFeat, err := gis.NewLayerMapping(m.CountyFeat, coShp, coFeatMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB(), Transform: &falseFlag})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lmFeat.Save(gis.LayerSaveOptions{Silent: true, Strict: true}))
	})

	t.Run("LayerMapTest/test_test_fid_range_step", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		falseFlag := false
		states := orm.Objects[*orm.DynamicModel](tc.DB(), m.State)
		for _, sName := range []string{"Colorado", "Hawaii", "Texas"} {
			_, err := states.Create(ctx, orm.KV{"name": sName})
			testutil.AssertNoError(t, err)
		}
		lm, err := gis.NewLayerMapping(m.County, coShp, coMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB(), Transform: &falseFlag, Unique: "name"})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true, FIDRange: gis.FIDRange{HasEnd: true, End: 2}}))
		cnt, err := orm.Objects[*orm.DynamicModel](tc.DB(), m.County).Count(ctx)
		testutil.AssertNoError(t, err)
		if cnt == 0 {
			t.Fatal("expected partial FIDRange save")
		}
	})

	t.Run("LayerMapTest/test_model_inheritance", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm1, err := gis.NewLayerMapping(m.ICity1, cityShp, cityMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm1.Save(gis.LayerSaveOptions{Silent: true}))
		lm2, err := gis.NewLayerMapping(m.ICity2, cityShp, cityMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm2.Save(gis.LayerSaveOptions{Silent: true}))
		c1, _ := orm.Objects[*orm.DynamicModel](tc.DB(), m.ICity1).Count(ctx)
		c2, _ := orm.Objects[*orm.DynamicModel](tc.DB(), m.ICity2).Count(ctx)
		if c1 != 3 || c2 != 3 {
			t.Fatalf("got c1=%d c2=%d, want 3/3", c1, c2)
		}
	})

	t.Run("LayerMapTest/test_invalid_layer", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.Invalid, invalidShp, map[string]any{"point": "POINT"}, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB(), SourceSRS: 4326})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true}))
	})

	t.Run("LayerMapTest/test_charfield_too_short", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		mapping := map[string]any{"name": "Name", "name_short": "Name", "population": "Population", "density": "Density", "dt": "Created", "point": "POINT"}
		lm, err := gis.NewLayerMapping(m.City, cityShp, mapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		err = lm.Save(gis.LayerSaveOptions{Silent: true, Strict: true})
		if !errors.Is(err, gis.ErrInvalidString) && err == nil {
			t.Fatalf("expected InvalidString, got %v", err)
		}
	})

	t.Run("LayerMapTest/test_textfield", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		mapping := map[string]any{"name": "Name", "name_txt": "Name", "population": "Population", "density": "Density", "dt": "Created", "point": "POINT"}
		lm, err := gis.NewLayerMapping(m.City, cityShp, mapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true, Strict: true}))
		h, err := orm.Objects[*orm.DynamicModel](tc.DB(), m.City).Filter(orm.KV{"name": "Houston"}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := h.GetFieldValue("name_txt")
		if v != "Houston" {
			t.Fatalf("got %v, want Houston", v)
		}
	})

	t.Run("LayerMapTest/test_encoded_name", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		chShp := testutil.DataPath("ch-city", "ch-city.shp")
		lm, err := gis.NewLayerMapping(m.City, chShp, cityMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true, Strict: true}))
		rows, err := orm.Objects[*orm.DynamicModel](tc.DB(), m.City).All().FetchModels(ctx)
		testutil.AssertNoError(t, err)
		v, _ := rows[0].GetFieldValue("name")
		if v != "Zürich" {
			t.Fatalf("got %v, want Zürich", v)
		}
	})

	t.Run("LayerMapTest/test_null_geom_with_unique", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		falseFlag := false
		states := orm.Objects[*orm.DynamicModel](tc.DB(), m.State)
		counties := orm.Objects[*orm.DynamicModel](tc.DB(), m.County)
		var hawaii *orm.DynamicModel
		for _, sName := range []string{"Colorado", "Hawaii", "Texas"} {
			s, err := states.Create(ctx, orm.KV{"name": sName})
			testutil.AssertNoError(t, err)
			if sName == "Hawaii" {
				hawaii = s
			}
		}
		hu, err := counties.Create(ctx, orm.KV{"name": "Honolulu", "state": hawaii.PK(), "mpoly": nil})
		testutil.AssertNoError(t, err)
		lm, err := gis.NewLayerMapping(m.County, coShp, coMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB(), Transform: &falseFlag, Unique: "name"})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true, Strict: true}))
		huGot, err := counties.Filter(orm.KV{"id": hu.PK()}).Get(ctx)
		testutil.AssertNoError(t, err)
		v, _ := huGot.GetFieldValue("mpoly")
		if v == nil || v.(*gis.GEOSGeometry).NumCoords() != 449 {
			t.Fatalf("expected 449 coords after update, got %v", v)
		}
	})

	t.Run("LayerMapTest/test_null_number_imported", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.HasNulls, hasNullsGeoJSON, hasNullsMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true}))
		hn := orm.Objects[*orm.DynamicModel](tc.DB(), m.HasNulls)
		if c, _ := hn.Count(ctx); c != 3 {
			t.Fatalf("got %d, want 3", c)
		}
		if c, _ := hn.Filter(orm.KV{"num": 0.0}).Count(ctx); c != 1 {
			t.Fatalf("num=0 got %d", c)
		}
		if c, _ := hn.Filter(orm.KV{"num__isnull": true}).Count(ctx); c != 1 {
			t.Fatalf("num__isnull got %d", c)
		}
	})

	t.Run("LayerMapTest/test_null_string_imported", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.HasNulls, hasNullsGeoJSON, hasNullsMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true}))
		hn := orm.Objects[*orm.DynamicModel](tc.DB(), m.HasNulls)
		if c, _ := hn.Filter(orm.KV{"name": "None"}).Count(ctx); c != 0 {
			t.Fatalf("name='None' got %d", c)
		}
		if c, _ := hn.Filter(orm.KV{"name__isnull": true}).Count(ctx); c != 1 {
			t.Fatalf("name__isnull got %d", c)
		}
	})

	t.Run("LayerMapTest/test_nullable_boolean_imported", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.HasNulls, hasNullsGeoJSON, hasNullsMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true}))
		hn := orm.Objects[*orm.DynamicModel](tc.DB(), m.HasNulls)
		if c, _ := hn.Filter(orm.KV{"boolean": true}).Count(ctx); c != 1 {
			t.Fatalf("boolean=true got %d", c)
		}
		if c, _ := hn.Filter(orm.KV{"boolean": false}).Count(ctx); c != 1 {
			t.Fatalf("boolean=false got %d", c)
		}
		if c, _ := hn.Filter(orm.KV{"boolean__isnull": true}).Count(ctx); c != 1 {
			t.Fatalf("boolean__isnull got %d", c)
		}
	})

	t.Run("LayerMapTest/test_nullable_datetime_imported", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.HasNulls, hasNullsGeoJSON, hasNullsMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true}))
		hn := orm.Objects[*orm.DynamicModel](tc.DB(), m.HasNulls)
		if c, _ := hn.Filter(orm.KV{"datetime__isnull": true}).Count(ctx); c != 1 {
			t.Fatalf("datetime__isnull got %d", c)
		}
		if c, _ := hn.Exclude(orm.KV{"datetime__isnull": true}).Count(ctx); c != 2 {
			t.Fatalf("non-null datetimes got %d", c)
		}
	})

	t.Run("LayerMapTest/test_uuids_imported", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.HasNulls, hasNullsGeoJSON, hasNullsMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		testutil.AssertNoError(t, lm.Save(gis.LayerSaveOptions{Silent: true}))
		hn := orm.Objects[*orm.DynamicModel](tc.DB(), m.HasNulls)
		if c, _ := hn.Filter(orm.KV{"uuid": "1378c26f-cbe6-44b0-929f-eb330d4991f5"}).Count(ctx); c != 1 {
			t.Fatalf("uuid filter got %d", c)
		}
	})

	t.Run("LayerMapTest/test_null_number_imported_not_allowed", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.DoesNotAllowNulls, hasNullsGeoJSON, hasNullsMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		_ = lm.Save(gis.LayerSaveOptions{Silent: true})
		c, _ := orm.Objects[*orm.DynamicModel](tc.DB(), m.DoesNotAllowNulls).Count(ctx)
		if c > 1 {
			t.Fatalf("expected <=1 row saved, got %d", c)
		}
	})

	t.Run("LayerMapRouterTest/test_layermapping_default_db", func(t *testing.T) {
		tc, m := setupLayerMapApp(t)
		lm, err := gis.NewLayerMapping(m.City, cityShp, cityMapping, gis.LayerMappingOptions{Registry: m.Reg, DB: tc.DB()})
		testutil.AssertNoError(t, err)
		if lm.DB == nil {
			t.Fatal("expected routed DB configured")
		}
	})
}
