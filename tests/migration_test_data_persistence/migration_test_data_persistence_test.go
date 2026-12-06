package migration_test_data_persistence

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func buildAppMigrations() []*migrations.Migration {
	m1 := &migrations.Migration{
		AppLabel: "migration_test_data_persistence",
		Name:     "0001_initial",
		Operations: []migrations.Operation{
			&migrations.CreateModel{
				Name: "Book",
				Fields: []migrations.FieldState{
					{
						Name:        "id",
						Type:        "AutoField",
						PrimaryKey:  true,
						AutoCreated: true,
						Unique:      true,
					},
					{
						Name:      "title",
						Type:      "CharField",
						MaxLength: 100,
					},
				},
			},
		},
	}
	m2 := &migrations.Migration{
		AppLabel:     "migration_test_data_persistence",
		Name:         "0002_add_book",
		Dependencies: []migrations.MigrationKey{{App: "migration_test_data_persistence", Name: "0001_initial"}},
		Operations: []migrations.Operation{
			&migrations.RunGo{
				Code: func(apps *migrations.StateApps, schemaEditor backend.SchemaEditor) error {
					bookMeta, err := apps.GetModel("migration_test_data_persistence", "Book")
					if err != nil {
						return err
					}
					_, err = orm.Objects[*orm.DynamicModel](apps.DB(), bookMeta).Create(
						apps.Context(),
						orm.KV{"title": "I Love Django"},
					)
					return err
				},
				ReverseCode: func(apps *migrations.StateApps, schemaEditor backend.SchemaEditor) error {
					bookMeta, err := apps.GetModel("migration_test_data_persistence", "Book")
					if err != nil {
						return err
					}
					_, _, err = orm.Objects[*orm.DynamicModel](apps.DB(), bookMeta).
						Filter(orm.KV{"title": "I Love Django"}).
						Delete(apps.Context())
					return err
				},
			},
		},
	}
	return []*migrations.Migration{m1, m2}
}

type serializedSnapshot struct {
	Books []Book `json:"books"`
}

func serializeDBState(ctx context.Context, db *conn.DB) ([]byte, error) {
	books, err := BookObjects(db).OrderBy("id").Fetch(ctx)
	if err != nil {
		return nil, err
	}
	var snap serializedSnapshot
	for _, b := range books {
		snap.Books = append(snap.Books, *b)
	}
	return json.Marshal(snap)
}

func restoreSerializedRollback(ctx context.Context, db *conn.DB, data []byte) error {
	var snap serializedSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return err
	}
	for _, b := range snap.Books {
		if _, err := BookObjects(db).Create(ctx, orm.KV{"id": b.ID, "title": b.Title}); err != nil {
			return err
		}
	}
	return nil
}

func flushManagedTables(ctx context.Context, db *conn.DB) error {
	_, _, err := BookObjects(db).Delete(ctx)
	return err
}

// TestMigrationTestDataPersistence ports Django's migration_test_data_persistence.tests (3 tests).
func TestMigrationTestDataPersistence(t *testing.T) {
	ctx := context.Background()
	db, err := ormtest.OpenTestDB()
	ormtest.AssertNoError(t, err)
	t.Cleanup(func() {
		_ = db.Close()
	})

	reg := orm.NewRegistry()
	ormtest.AssertNoError(t, reg.Register(BookMeta, UnmanagedMeta))
	ormtest.AssertNoError(t, reg.Finalize())

	migs := buildAppMigrations()
	exec, err := migrations.NewMigrationExecutor(ctx, db, migs)
	ormtest.AssertNoError(t, err)

	_, err = exec.Migrate(ctx, nil)
	ormtest.AssertNoError(t, err)
	t.Cleanup(func() {
		_, _ = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migration_test_data_persistence", Name: "zero"}})
	})

	// Serialize migrated database state for serialized_rollback = true cases.
	snapshot, err := serializeDBState(ctx, db)
	ormtest.AssertNoError(t, err)

	t.Run("MigrationDataPersistenceTestCase/test_persistence", func(t *testing.T) {
		// Simulate previous TransactionTestCase teardown flushing tables, then restoring via serialized_rollback.
		ormtest.AssertNoError(t, flushManagedTables(ctx, db))
		ormtest.AssertNoError(t, restoreSerializedRollback(ctx, db, snapshot))

		count, err := BookObjects(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		if count != 1 {
			t.Fatalf("Book count = %d, want 1", count)
		}
	})

	t.Run("MigrationDataPersistenceClassSetup/test_data_available_in_class_setup", func(t *testing.T) {
		// Simulate another TransactionTestCase having just torn down (flush), then setUpClass restores serialized_rollback.
		ormtest.AssertNoError(t, flushManagedTables(ctx, db))
		ormtest.AssertNoError(t, restoreSerializedRollback(ctx, db, snapshot))

		book, err := BookObjects(db).First(ctx)
		ormtest.AssertNoError(t, err)
		if book == nil || book.Title != "I Love Django" {
			t.Fatalf("expected Book{Title: 'I Love Django'}, got %+v", book)
		}
	})

	t.Run("MigrationDataNormalPersistenceTestCase/test_persistence", func(t *testing.T) {
		txCtx, rollback, err := db.BeginTestTransaction(ctx)
		ormtest.AssertNoError(t, err)
		t.Cleanup(func() {
			_ = rollback()
		})

		count, err := BookObjects(db).Count(txCtx)
		ormtest.AssertNoError(t, err)
		if count != 1 {
			t.Fatalf("Book count = %d, want 1", count)
		}
	})
}
