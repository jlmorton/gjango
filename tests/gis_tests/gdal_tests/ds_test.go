package gdal_tests

import (
	"errors"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestDataSource(t *testing.T) {
	citiesShp := testutil.DataPath("cities", "cities.shp")
	testPolyShp := testutil.DataPath("test_poly", "test_poly.shp")

	t.Run("DataSourceTest/test01_valid_shp", func(t *testing.T) {
		ds, err := gis.OpenDataSource(citiesShp)
		testutil.AssertNoError(t, err)
		if ds.Len() != 1 || ds.Driver.Name != "ESRI Shapefile" {
			t.Fatalf("unexpected ds %d %v", ds.Len(), ds.Driver)
		}
		if !strings.HasSuffix(ds.Name, "cities.shp") {
			t.Fatalf("got name %q", ds.Name)
		}
	})

	t.Run("DataSourceTest/test_ds_input_pathlib", func(t *testing.T) {
		ds, err := gis.OpenDataSource(testutil.DataPath("cities", "cities.shp"))
		testutil.AssertNoError(t, err)
		if ds.Len() != 1 {
			t.Fatalf("got %d layers", ds.Len())
		}
	})

	t.Run("DataSourceTest/test02_invalid_shp", func(t *testing.T) {
		if _, err := gis.OpenDataSource(testutil.DataPath("nonexistent.shp")); !errors.Is(err, gis.ErrGDAL) {
			t.Fatalf("expected ErrGDAL, got %v", err)
		}
	})

	t.Run("DataSourceTest/test03a_layers", func(t *testing.T) {
		ds, err := gis.OpenDataSource(citiesShp)
		testutil.AssertNoError(t, err)
		layer, err := ds.Layer(0)
		testutil.AssertNoError(t, err)
		if layer.Len() != 3 || layer.NumFields() != 4 {
			t.Fatalf("got features=%d fields=%d", layer.Len(), layer.NumFields())
		}
		if _, err := ds.Layer("invalid"); err == nil {
			t.Fatal("expected error for invalid layer name")
		}
		if _, err := ds.Layer(99); err == nil {
			t.Fatal("expected error for invalid layer index")
		}
	})

	t.Run("DataSourceTest/test03b_layer_slice", func(t *testing.T) {
		ds, err := gis.OpenDataSource(citiesShp)
		testutil.AssertNoError(t, err)
		layer, _ := ds.Layer(0)
		sliced := layer.Slice(0, 2)
		if len(sliced) != 2 {
			t.Fatalf("expected 2 sliced features, got %d", len(sliced))
		}
	})

	t.Run("DataSourceTest/test03c_layer_references", func(t *testing.T) {
		ds, err := gis.OpenDataSource(citiesShp)
		testutil.AssertNoError(t, err)
		layer, _ := ds.Layer(0)
		geoms := layer.GetOGRGeoms()
		if len(geoms) != 3 || len(layer.GetGEOSGeoms()) != 3 {
			t.Fatalf("got %d geoms", len(geoms))
		}
	})

	t.Run("DataSourceTest/test04_features", func(t *testing.T) {
		ds, err := gis.OpenDataSource(citiesShp)
		testutil.AssertNoError(t, err)
		layer, _ := ds.Layer(0)
		feats := layer.Features()
		if feats[0].Len() != 4 {
			t.Fatalf("got %d fields", feats[0].Len())
		}
		name, err := feats[0].Get("Name")
		testutil.AssertNoError(t, err)
		if name != "Pueblo" {
			t.Fatalf("got %v, want Pueblo", name)
		}
	})

	t.Run("DataSourceTest/test05_geometries", func(t *testing.T) {
		ds, err := gis.OpenDataSource(citiesShp)
		testutil.AssertNoError(t, err)
		layer, _ := ds.Layer(0)
		feats := layer.Features()
		for _, f := range feats {
			if f.Geom == nil || f.GeomType().Name != "Point" {
				t.Fatalf("unexpected feat geom %v", f.GeomType())
			}
		}
		ext := layer.Extent()
		if ext == nil || ext.MinX >= ext.MaxX {
			t.Fatalf("unexpected extent %v", ext)
		}
	})

	t.Run("DataSourceTest/test06_spatial_filter", func(t *testing.T) {
		ds, err := gis.OpenDataSource(citiesShp)
		testutil.AssertNoError(t, err)
		layer, _ := ds.Layer(0)
		// Filter around Pueblo (~ -104.609, 38.255)
		testutil.AssertNoError(t, layer.SetSpatialFilter([4]float64{-105, 38, -104, 39}))
		if layer.Len() != 1 {
			t.Fatalf("expected 1 filtered feature, got %d", layer.Len())
		}
		testutil.AssertNoError(t, layer.SetSpatialFilter(nil))
		if layer.Len() != 3 {
			t.Fatalf("expected 3 features after clearing filter, got %d", layer.Len())
		}
	})

	t.Run("DataSourceTest/test07_integer_overflow", func(t *testing.T) {
		ds, err := gis.OpenDataSource(testPolyShp)
		testutil.AssertNoError(t, err)
		layer, _ := ds.Layer(0)
		if layer.Len() == 0 {
			t.Fatal("expected features in test_poly.shp")
		}
	})

	t.Run("DataSourceTest/test_nonexistent_field", func(t *testing.T) {
		ds, err := gis.OpenDataSource(citiesShp)
		testutil.AssertNoError(t, err)
		layer, _ := ds.Layer(0)
		f0 := layer.Features()[0]
		if _, err := f0.Field("DoesNotExist"); err == nil {
			t.Fatal("expected error for nonexistent field")
		}
		if _, err := layer.GetFields("DoesNotExist"); err == nil {
			t.Fatal("expected error for GetFields nonexistent field")
		}
	})
}
