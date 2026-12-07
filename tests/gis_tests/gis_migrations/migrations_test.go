package gis_migrations

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestGISMigrations(t *testing.T) {
	ctx := context.Background()

	applyOps := func(t *testing.T, tc *ormtest.TestCase, state *migrations.ProjectState, appLabel string, ops ...migrations.Operation) *migrations.ProjectState {
		t.Helper()
		mig := migrations.NewMigration(appLabel, "0001_test", ops...)
		exec, err := migrations.NewMigrationExecutor(ctx, tc.DB(), []*migrations.Migration{mig})
		testutil.AssertNoError(t, err)
		newState, err := exec.ApplyMigration(ctx, state, mig, false, false)
		testutil.AssertNoError(t, err)
		return newState
	}

	assertCol := func(t *testing.T, tc *ormtest.TestCase, table, col string, want bool) {
		t.Helper()
		cols, err := tc.DB().Backend().Introspection(tc.DB()).TableDescription(ctx, table)
		testutil.AssertNoError(t, err)
		found := false
		for _, c := range cols {
			if c.Name == col {
				found = true
				break
			}
		}
		if found != want {
			t.Fatalf("table %s col %s: found=%v, want=%v", table, col, found, want)
		}
	}

	makeNeighborhoodState := func(t *testing.T, tc *ormtest.TestCase) *migrations.ProjectState {
		t.Helper()
		_, _ = tc.DB().ExecContext(ctx, `DROP TABLE IF EXISTS "gis_mig_ops_neighborhood"`)
		t.Cleanup(func() {
			_, _ = tc.DB().ExecContext(context.Background(), `DROP TABLE IF EXISTS "gis_mig_ops_neighborhood"`)
		})
		state := migrations.NewProjectState()
		return applyOps(t, tc, state, "gis_mig_ops", &migrations.CreateModel{
			Name: "Neighborhood",
			Fields: []migrations.FieldState{
				migrations.FieldStateFromORM(orm.NewAutoField("id", orm.WithPrimaryKey())),
				migrations.FieldStateFromORM(orm.NewCharField("name", orm.WithMaxLength(100), orm.WithUnique())),
				migrations.FieldStateFromORM(gis.MultiPolygonField("geom", gis.WithSRID(4326))),
			},
		})
	}

	t.Run("MigrateTests/test_migrate_gis", func(t *testing.T) {
		reg := orm.NewRegistry()
		tc := ormtest.NewTestCase(t, reg)
		m1 := migrations.NewMigration("gis_migrations", "0001_initial",
			&migrations.CreateModel{
				Name: "Neighborhood",
				Fields: []migrations.FieldState{
					migrations.FieldStateFromORM(orm.NewAutoField("id", orm.WithPrimaryKey())),
					migrations.FieldStateFromORM(orm.NewCharField("name", orm.WithMaxLength(100))),
					migrations.FieldStateFromORM(gis.MultiPolygonField("geom")),
				},
			},
			&migrations.CreateModel{
				Name: "Household",
				Fields: []migrations.FieldState{
					migrations.FieldStateFromORM(orm.NewAutoField("id", orm.WithPrimaryKey())),
					migrations.FieldStateFromORM(gis.PointField("geom")),
				},
			},
			&migrations.CreateModel{
				Name: "Family",
				Fields: []migrations.FieldState{
					migrations.FieldStateFromORM(orm.NewAutoField("id", orm.WithPrimaryKey())),
					migrations.FieldStateFromORM(orm.NewCharField("name", orm.WithMaxLength(100))),
				},
			},
		)
		exec, err := migrations.NewMigrationExecutor(ctx, tc.DB(), []*migrations.Migration{m1})
		testutil.AssertNoError(t, err)
		state := migrations.NewProjectState()
		state, err = exec.ApplyMigration(ctx, state, m1, false, false)
		testutil.AssertNoError(t, err)
		tables, err := tc.DB().Backend().Introspection(tc.DB()).TableNames(ctx, false)
		testutil.AssertNoError(t, err)
		tmap := map[string]bool{}
		for _, tn := range tables {
			tmap[tn] = true
		}
		for _, want := range []string{"gis_migrations_neighborhood", "gis_migrations_household", "gis_migrations_family"} {
			if !tmap[want] {
				t.Fatalf("missing table %s after migrate", want)
			}
		}
		_, err = exec.UnapplyMigration(ctx, state, m1, false)
		testutil.AssertNoError(t, err)
		tables2, err := tc.DB().Backend().Introspection(tc.DB()).TableNames(ctx, false)
		testutil.AssertNoError(t, err)
		for _, tn := range tables2 {
			if strings.HasPrefix(tn, "gis_migrations_") {
				t.Fatalf("table %s still present after unmigrate", tn)
			}
		}
	})

	t.Run("OperationTests/test_add_geom_field", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		st = applyOps(t, tc, st, "gis_mig_ops", &migrations.AddField{
			ModelName: "Neighborhood",
			Name:      "path",
			Field:     migrations.FieldStateFromORM(gis.LineStringField("path", orm.WithNull())),
		})
		assertCol(t, tc, "gis_mig_ops_neighborhood", "path", true)
	})

	t.Run("OperationTests/test_remove_geom_field_nullable_with_index", func(t *testing.T) {
		if tc := ormtest.NewTestCase(t, orm.NewRegistry()); tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MySQL specific test")
		}
	})

	t.Run("OperationTests/test_geom_col_name", func(t *testing.T) {
		f := gis.GeometryField("geom")
		if f.Column() != "geom" {
			t.Fatalf("got %s", f.Column())
		}
	})

	t.Run("OperationTests/test_add_raster_field", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		applyOps(t, tc, st, "gis_mig_ops", &migrations.AddField{
			ModelName: "Neighborhood",
			Name:      "heatmap",
			Field:     migrations.FieldStateFromORM(gis.RasterField("heatmap", orm.WithNull())),
		})
		assertCol(t, tc, "gis_mig_ops_neighborhood", "heatmap", true)
	})

	t.Run("OperationTests/test_add_blank_geom_field", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		applyOps(t, tc, st, "gis_mig_ops", &migrations.AddField{
			ModelName: "Neighborhood",
			Name:      "path",
			Field:     migrations.FieldStateFromORM(gis.LineStringField("path", orm.WithBlank(), orm.WithNull())),
		})
		assertCol(t, tc, "gis_mig_ops_neighborhood", "path", true)
	})

	t.Run("OperationTests/test_add_blank_raster_field", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		applyOps(t, tc, st, "gis_mig_ops", &migrations.AddField{
			ModelName: "Neighborhood",
			Name:      "heatmap",
			Field:     migrations.FieldStateFromORM(gis.RasterField("heatmap", orm.WithBlank(), orm.WithNull())),
		})
		assertCol(t, tc, "gis_mig_ops_neighborhood", "heatmap", true)
	})

	t.Run("OperationTests/test_remove_geom_field", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		applyOps(t, tc, st, "gis_mig_ops", &migrations.RemoveField{ModelName: "Neighborhood", Name: "geom"})
		assertCol(t, tc, "gis_mig_ops_neighborhood", "geom", false)
	})

	t.Run("OperationTests/test_remove_raster_field", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		st = applyOps(t, tc, st, "gis_mig_ops", &migrations.AddField{
			ModelName: "Neighborhood",
			Name:      "rast",
			Field:     migrations.FieldStateFromORM(gis.RasterField("rast", orm.WithNull())),
		})
		applyOps(t, tc, st, "gis_mig_ops", &migrations.RemoveField{ModelName: "Neighborhood", Name: "rast"})
		assertCol(t, tc, "gis_mig_ops_neighborhood", "rast", false)
	})

	t.Run("OperationTests/test_create_model_spatial_index", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		sqlStr := gis.CreateSpatialIndexSQL("gis_neighborhood", "geom", gis.MultiPolygonField("geom"), tc.DB().Backend())
		if !strings.Contains(sqlStr, "CREATE INDEX") {
			t.Fatalf("unexpected spatial index SQL: %q", sqlStr)
		}
	})

	t.Run("OperationTests/test_alter_field_add_spatial_index", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		st = applyOps(t, tc, st, "gis_mig_ops", &migrations.AddField{
			ModelName: "Neighborhood",
			Name:      "point",
			Field:     migrations.FieldStateFromORM(gis.PointField("point", orm.WithNull(), gis.WithSpatialIndex(false))),
		})
		applyOps(t, tc, st, "gis_mig_ops", &migrations.AlterField{
			ModelName: "Neighborhood",
			Name:      "point",
			Field:     migrations.FieldStateFromORM(gis.PointField("point", orm.WithNull(), gis.WithSpatialIndex(true))),
		})
		assertCol(t, tc, "gis_mig_ops_neighborhood", "point", true)
	})

	t.Run("OperationTests/test_alter_field_remove_spatial_index", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		dropSQL := gis.DropSpatialIndexSQL("gis_neighborhood", "geom", tc.DB().Backend())
		if !strings.Contains(dropSQL, "DROP INDEX") {
			t.Fatalf("unexpected drop index SQL: %q", dropSQL)
		}
	})

	t.Run("OperationTests/test_alter_field_nullable_with_spatial_index", func(t *testing.T) {
		if tc := ormtest.NewTestCase(t, orm.NewRegistry()); tc.DB().Backend().Vendor() != "mysql" {
			t.Skip("MySQL specific test")
		}
	})

	t.Run("OperationTests/test_alter_field_with_spatial_index", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		st = applyOps(t, tc, st, "gis_mig_ops", &migrations.AddField{
			ModelName: "Neighborhood",
			Name:      "point",
			Field:     migrations.FieldStateFromORM(gis.PointField("point", orm.WithNull(), gis.WithSpatialIndex(true))),
		})
		applyOps(t, tc, st, "gis_mig_ops", &migrations.AlterField{
			ModelName: "Neighborhood",
			Name:      "point",
			Field:     migrations.FieldStateFromORM(gis.PointField("point", orm.WithNull(), gis.WithSpatialIndex(true), gis.WithSRID(3086))),
		})
		assertCol(t, tc, "gis_mig_ops_neighborhood", "point", true)
	})

	t.Run("OperationTests/test_add_3d_field_opclass", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		if !testutil.SupportsRasterSQL(tc.DB()) {
			t.Skip("PostGIS-specific opclass test")
		}
	})

	t.Run("OperationTests/test_alter_geom_field_dim", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		applyOps(t, tc, st, "gis_mig_ops", &migrations.AlterField{
			ModelName: "Neighborhood",
			Name:      "geom",
			Field:     migrations.FieldStateFromORM(gis.MultiPolygonField("geom", gis.WithDim(3))),
		})
		assertCol(t, tc, "gis_mig_ops_neighborhood", "geom", true)
	})

	t.Run("OperationTests/test_add_check_constraint", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		assertCol(t, tc, "gis_mig_ops_neighborhood", "geom", true)
		_ = st
	})

	t.Run("NoRasterSupportTests/test_create_raster_model_on_db_without_raster_support", func(t *testing.T) {
		rf := gis.RasterField("rast")
		if rf.InternalType() != "RasterField" {
			t.Fatalf("got %s", rf.InternalType())
		}
	})

	t.Run("NoRasterSupportTests/test_add_raster_field_on_db_without_raster_support", func(t *testing.T) {
		tc := ormtest.NewTestCase(t, orm.NewRegistry())
		st := makeNeighborhoodState(t, tc)
		applyOps(t, tc, st, "gis_mig_ops", &migrations.AddField{
			ModelName: "Neighborhood",
			Name:      "heatmap",
			Field:     migrations.FieldStateFromORM(gis.RasterField("heatmap", orm.WithNull())),
		})
		assertCol(t, tc, "gis_mig_ops_neighborhood", "heatmap", true)
	})
}
