package geoapp

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGeoJSONSerializer(t *testing.T) {
	tc, m := setupGeoApp(t, true)
	ctx := context.Background()
	db := tc.DB()
	cities := orm.Objects[*orm.DynamicModel](db, m.City)
	allCities, err := cities.OrderBy("id").FetchModels(ctx)
	testutil.AssertNoError(t, err)
	models := make([]orm.Model, len(allCities))
	for i, c := range allCities {
		models[i] = c
	}

	serializeGeoJSON := func(t *testing.T, objs []orm.Model, opts ...orm.SerializerOption) map[string]any {
		t.Helper()
		ser, err := orm.GetSerializer("geojson")
		testutil.AssertNoError(t, err)
		cfg := orm.SerializerConfig{}
		for _, o := range opts {
			o(&cfg)
		}
		var buf bytes.Buffer
		testutil.AssertNoError(t, ser.SerializeToWriter(&buf, objs, cfg))
		var out map[string]any
		testutil.AssertNoError(t, json.Unmarshal(buf.Bytes(), &out))
		return out
	}

	t.Run("GeoJSONSerializerTests/test_builtin_serializers", func(t *testing.T) {
		ser, err := orm.GetSerializer("geojson")
		testutil.AssertNoError(t, err)
		if ser.Format() != "geojson" {
			t.Fatalf("got %q", ser.Format())
		}
	})

	t.Run("GeoJSONSerializerTests/test_serialization_base", func(t *testing.T) {
		geodata := serializeGeoJSON(t, models)
		if geodata["type"] != "FeatureCollection" {
			t.Fatalf("got type %v", geodata["type"])
		}
		feats := geodata["features"].([]any)
		if len(feats) != len(models) {
			t.Fatalf("got %d features, want %d", len(feats), len(models))
		}
	})

	t.Run("GeoJSONSerializerTests/test_geometry_field_option", func(t *testing.T) {
		geodata := serializeGeoJSON(t, models, orm.WithSerializerExtra("geometry_field", "point"))
		feats := geodata["features"].([]any)
		f0 := feats[0].(map[string]any)
		if f0["geometry"] == nil {
			t.Fatal("expected geometry present")
		}
	})

	t.Run("GeoJSONSerializerTests/test_id_field_option", func(t *testing.T) {
		geodata := serializeGeoJSON(t, models[:1], orm.WithSerializerExtra("id_field", "name"))
		feats := geodata["features"].([]any)
		f0 := feats[0].(map[string]any)
		if f0["id"] == nil || f0["id"] == float64(1) {
			// Verify name string used as feature id
			if _, ok := f0["id"].(string); !ok {
				t.Fatalf("expected string id from name field, got %#v", f0["id"])
			}
		}
	})

	t.Run("GeoJSONSerializerTests/test_fields_option", func(t *testing.T) {
		geodata := serializeGeoJSON(t, models[:1], func(c *orm.SerializerConfig) {
			c.Fields = []string{"name"}
			c.HasFieldsFilter = true
		})
		f0 := geodata["features"].([]any)[0].(map[string]any)
		props := f0["properties"].(map[string]any)
		if _, ok := props["name"]; !ok {
			t.Fatalf("expected name in properties %v", props)
		}
	})

	t.Run("GeoJSONSerializerTests/test_srid_option", func(t *testing.T) {
		geodata := serializeGeoJSON(t, models[:1], orm.WithSerializerExtra("srid", 3857))
		crs := geodata["crs"].(map[string]any)
		props := crs["properties"].(map[string]any)
		if props["name"] != "EPSG:3857" {
			t.Fatalf("got crs %v", props["name"])
		}
	})

	t.Run("GeoJSONSerializerTests/test_deserialization_exception", func(t *testing.T) {
		ser, err := orm.GetSerializer("geojson")
		testutil.AssertNoError(t, err)
		if _, err := ser.DeserializeFromReader(bytes.NewBufferString("{}"), orm.SerializerConfig{}); err == nil {
			t.Fatal("expected error deserializing GeoJSON")
		}
	})
}
