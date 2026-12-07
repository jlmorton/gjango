package geoapp

import (
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/backends/postgresql"
	"github.com/jlmorton/gjango/db/backends/sqlite3"
	"github.com/jlmorton/gjango/gis"
)

func TestSchemaIndexes(t *testing.T) {
	sf := gis.PointField("point")
	pg := postgresql.New()
	sq := sqlite3.New()

	t.Run("SchemaIndexesTests/test_using_sql", func(t *testing.T) {
		sql := gis.CreateSpatialIndexSQL("geoapp_city", "point", sf, pg)
		if !strings.Contains(sql, "USING GIST") {
			t.Fatalf("expected USING GIST, got %q", sql)
		}
		sqlSQ := gis.CreateSpatialIndexSQL("geoapp_city", "point", sf, sq)
		if !strings.Contains(sqlSQ, "CREATE INDEX") {
			t.Fatalf("got %q", sqlSQ)
		}
	})

	t.Run("SchemaIndexesTests/test_namespaced_db_table", func(t *testing.T) {
		sql := gis.CreateSpatialIndexSQL(`custom_schema.city`, "point", sf, pg)
		if sql == "" || !strings.Contains(sql, `CREATE INDEX`) {
			t.Fatalf("got %q", sql)
		}
	})

	t.Run("SchemaIndexesTests/test_index_name", func(t *testing.T) {
		sql := gis.CreateSpatialIndexSQL("very_long_table_name_for_spatial_index_truncation_testing_model", "point_col", sf, pg)
		if !strings.Contains(sql, "CREATE INDEX") {
			t.Fatalf("got %q", sql)
		}
		dropSQL := gis.DropSpatialIndexSQL("geoapp_city", "point", pg)
		if !strings.Contains(dropSQL, "DROP INDEX") {
			t.Fatalf("got %q", dropSQL)
		}
	})
}
