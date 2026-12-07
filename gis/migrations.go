package gis

import (
	"context"
	"fmt"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/orm"
)

// RegisterGISFieldBuilder registers a helper so migration FieldState can preserve/reconstruct spatial fields.
// Notice db/migrations FieldState.ORMField stores the live orm.Field directly when created via FieldStateFromORM!
func SpatialMigrationFieldState(appLabel, modelName, fieldName string, f orm.Field) migrations.FieldState {
	return migrations.FieldStateFromORM(f)
}

// CreateSpatialIndexSQL returns backend-appropriate index creation SQL for a spatial field when needed.
func CreateSpatialIndexSQL(table, col string, sf SpatialField, b backend.Backend) string {
	if sf == nil || !sf.SpatialIndex() {
		return ""
	}
	idxName := fmt.Sprintf("%s_%s_id", table, col)
	if len(idxName) > 63 {
		idxName = idxName[:63]
	}
	if b != nil && b.Vendor() == "postgresql" {
		return fmt.Sprintf(`CREATE INDEX "%s" ON "%s" USING GIST ("%s")`, idxName, table, col)
	}
	return fmt.Sprintf(`CREATE INDEX IF NOT EXISTS "%s" ON "%s" ("%s")`, idxName, table, col)
}

// DropSpatialIndexSQL drops the spatial index for a field.
func DropSpatialIndexSQL(table, col string, b backend.Backend) string {
	idxName := fmt.Sprintf("%s_%s_id", table, col)
	if len(idxName) > 63 {
		idxName = idxName[:63]
	}
	if b != nil && b.Vendor() == "postgresql" {
		return fmt.Sprintf(`DROP INDEX IF EXISTS "%s"`, idxName)
	}
	return fmt.Sprintf(`DROP INDEX IF EXISTS "%s"`, idxName)
}

// ExecuteSQL ensures context-scoped DDL execution works on both backends.
func ApplyModelSchema(ctx context.Context, meta *orm.ModelMeta, exec backend.Executor, reg *orm.Registry, b backend.Backend) error {
	spec, err := orm.TableSpecFromModel(reg, b, meta)
	if err != nil {
		return err
	}
	se := b.SchemaEditor(exec)
	return se.CreateTable(ctx, spec)
}
