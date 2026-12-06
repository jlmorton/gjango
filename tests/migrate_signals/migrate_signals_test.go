package migrate_signals

import (
	"bytes"
	"context"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/ormtest"
)

type signalRecorder struct {
	callCount int
	callArgs  migrations.MigrateSignalArgs
	hasArgs   bool
}

func connectRecorder(t *testing.T, sig *migrations.MigrateSignal, sender string) *signalRecorder {
	t.Helper()
	rec := &signalRecorder{}
	id := sig.Connect(sender, func(args migrations.MigrateSignalArgs) {
		rec.callCount++
		rec.callArgs = args
		rec.hasArgs = true
	})
	t.Cleanup(func() {
		sig.Disconnect(id)
	})
	return rec
}

// TestMigrateSignalTests ports Django's migrate_signals.tests.MigrateSignalTests (3 tests).
func TestMigrateSignalTests(t *testing.T) {
	appCfg := &migrations.AppConfig{
		Label:  "migrate_signals",
		Name:   "migrate_signals",
		Models: map[string]*migrations.ModelState{},
	}

	db, err := ormtest.OpenTestDB()
	ormtest.AssertNoError(t, err)
	t.Cleanup(func() {
		_ = db.Close()
	})

	// Simulate test runner calling migrate on startup with one-time receivers connected.
	oneTimePre := &signalRecorder{}
	var preID uint64
	preID = migrations.PreMigrateSignal.Connect("migrate_signals", func(args migrations.MigrateSignalArgs) {
		if args.Using == conn.DefaultAlias {
			oneTimePre.callCount++
			oneTimePre.callArgs = args
			oneTimePre.hasArgs = true
			migrations.PreMigrateSignal.Disconnect(preID)
		}
	})
	t.Cleanup(func() { migrations.PreMigrateSignal.Disconnect(preID) })

	oneTimePost := &signalRecorder{}
	var postID uint64
	postID = migrations.PostMigrateSignal.Connect("migrate_signals", func(args migrations.MigrateSignalArgs) {
		if args.Using == conn.DefaultAlias {
			oneTimePost.callCount++
			oneTimePost.callArgs = args
			oneTimePost.hasArgs = true
			migrations.PostMigrateSignal.Disconnect(postID)
		}
	})
	t.Cleanup(func() { migrations.PostMigrateSignal.Disconnect(postID) })

	ctx := context.Background()
	_, _, err = migrations.RunMigrateCommand(ctx, migrations.MigrateCommandOptions{
		DB:          db,
		AppConfigs:  []*migrations.AppConfig{appCfg},
		Verbosity:   0,
		Interactive: false,
	})
	ormtest.AssertNoError(t, err)

	t.Run("MigrateSignalTests/test_call_time", func(t *testing.T) {
		if oneTimePre.callCount != 1 {
			t.Fatalf("pre_migrate call_counter = %d, want 1", oneTimePre.callCount)
		}
		if oneTimePost.callCount != 1 {
			t.Fatalf("post_migrate call_counter = %d, want 1", oneTimePost.callCount)
		}
	})

	t.Run("MigrateSignalTests/test_args", func(t *testing.T) {
		preRec := connectRecorder(t, migrations.PreMigrateSignal, "migrate_signals")
		postRec := connectRecorder(t, migrations.PostMigrateSignal, "migrate_signals")

		var stdout bytes.Buffer
		stdout.WriteString("test_args")

		_, _, err := migrations.RunMigrateCommand(ctx, migrations.MigrateCommandOptions{
			DB:          db,
			AppConfigs:  []*migrations.AppConfig{appCfg},
			Verbosity:   0,
			Interactive: false,
			Stdout:      &stdout,
		})
		ormtest.AssertNoError(t, err)

		for _, tc := range []struct {
			name string
			rec  *signalRecorder
		}{
			{"pre_migrate", preRec},
			{"post_migrate", postRec},
		} {
			if tc.rec.callCount != 1 {
				t.Fatalf("%s callCount = %d, want 1", tc.name, tc.rec.callCount)
			}
			args := tc.rec.callArgs
			if args.AppConfig != appCfg {
				t.Fatalf("%s AppConfig mismatch: got %v, want %v", tc.name, args.AppConfig, appCfg)
			}
			if args.Verbosity != 0 {
				t.Fatalf("%s Verbosity = %d, want 0", tc.name, args.Verbosity)
			}
			if args.Interactive {
				t.Fatalf("%s Interactive = true, want false", tc.name)
			}
			if args.Using != conn.DefaultAlias {
				t.Fatalf("%s Using = %q, want %q", tc.name, args.Using, conn.DefaultAlias)
			}
			if args.Stdout == nil {
				t.Fatalf("%s Stdout is nil", tc.name)
			}
			if buf, ok := args.Stdout.(*bytes.Buffer); !ok || buf.String() != "test_args" {
				t.Fatalf("%s Stdout mismatch", tc.name)
			}
			if len(args.Plan) != 0 {
				t.Fatalf("%s Plan len = %d, want 0", tc.name, len(args.Plan))
			}
			if args.Apps == nil {
				t.Fatalf("%s Apps is nil", tc.name)
			}
		}
	})

	t.Run("MigrateSignalTests/test_migrations_only", func(t *testing.T) {
		customMig := &migrations.Migration{
			AppLabel: "migrate_signals",
			Name:     "0001_initial",
			Operations: []migrations.Operation{
				&migrations.CreateModel{
					Name: "Signal",
					Fields: []migrations.FieldState{
						{
							Name:        "id",
							Type:        "AutoField",
							PrimaryKey:  true,
							AutoCreated: true,
							Unique:      true,
						},
					},
				},
			},
		}
		t.Cleanup(func() {
			exec, err := migrations.NewMigrationExecutor(ctx, db, []*migrations.Migration{customMig})
			if err == nil {
				_, _ = exec.Migrate(ctx, []migrations.MigrationKey{{App: "migrate_signals", Name: "zero"}})
			}
		})

		preRec := connectRecorder(t, migrations.PreMigrateSignal, "migrate_signals")
		postRec := connectRecorder(t, migrations.PostMigrateSignal, "migrate_signals")

		_, _, err := migrations.RunMigrateCommand(ctx, migrations.MigrateCommandOptions{
			DB:          db,
			Migrations:  []*migrations.Migration{customMig},
			AppConfigs:  []*migrations.AppConfig{appCfg},
			Verbosity:   0,
			Interactive: false,
		})
		ormtest.AssertNoError(t, err)

		for _, tc := range []struct {
			name string
			rec  *signalRecorder
		}{
			{"pre_migrate", preRec},
			{"post_migrate", postRec},
		} {
			if tc.rec.callCount != 1 {
				t.Fatalf("%s callCount = %d, want 1", tc.name, tc.rec.callCount)
			}
			args := tc.rec.callArgs
			if args.AppConfig != appCfg {
				t.Fatalf("%s AppConfig mismatch", tc.name)
			}
			if args.Verbosity != 0 || args.Interactive || args.Using != conn.DefaultAlias {
				t.Fatalf("%s basic args mismatch: %+v", tc.name, args)
			}
			if len(args.Plan) != 1 || args.Plan[0].Migration != customMig || args.Plan[0].Backwards {
				t.Fatalf("%s plan mismatch: %+v", tc.name, args.Plan)
			}
			if args.Apps == nil {
				t.Fatalf("%s Apps is nil", tc.name)
			}
		}

		if got := preRec.callArgs.Apps.GetModels("migrate_signals"); len(got) != 0 {
			t.Fatalf("pre_migrate apps.GetModels() len = %d, want 0", len(got))
		}
		postModels := postRec.callArgs.Apps.GetModels("migrate_signals")
		if len(postModels) != 1 || postModels[0].Label() != "migrate_signals.Signal" {
			t.Fatalf("post_migrate models = %v, want [migrate_signals.Signal]", postModels)
		}

		// Migrating with an empty plan.
		preRec2 := connectRecorder(t, migrations.PreMigrateSignal, "migrate_signals")
		postRec2 := connectRecorder(t, migrations.PostMigrateSignal, "migrate_signals")
		_, _, err = migrations.RunMigrateCommand(ctx, migrations.MigrateCommandOptions{
			DB:          db,
			Migrations:  []*migrations.Migration{customMig},
			AppConfigs:  []*migrations.AppConfig{appCfg},
			Verbosity:   0,
			Interactive: false,
		})
		ormtest.AssertNoError(t, err)

		preModels2 := preRec2.callArgs.Apps.GetModels("migrate_signals")
		if len(preModels2) != 1 || preModels2[0].Label() != "migrate_signals.Signal" {
			t.Fatalf("pre_migrate2 models = %v, want [migrate_signals.Signal]", preModels2)
		}
		postModels2 := postRec2.callArgs.Apps.GetModels("migrate_signals")
		if len(postModels2) != 1 || postModels2[0].Label() != "migrate_signals.Signal" {
			t.Fatalf("post_migrate2 models = %v, want [migrate_signals.Signal]", postModels2)
		}

		// Migrating with an empty plan and --check doesn't emit signals.
		preRec3 := connectRecorder(t, migrations.PreMigrateSignal, "migrate_signals")
		postRec3 := connectRecorder(t, migrations.PostMigrateSignal, "migrate_signals")
		_, _, err = migrations.RunMigrateCommand(ctx, migrations.MigrateCommandOptions{
			DB:             db,
			Migrations:     []*migrations.Migration{customMig},
			AppConfigs:     []*migrations.AppConfig{appCfg},
			Verbosity:      0,
			Interactive:    false,
			CheckUnapplied: true,
		})
		ormtest.AssertNoError(t, err)
		if preRec3.callCount != 0 || postRec3.callCount != 0 {
			t.Fatalf("expected 0 signal calls with CheckUnapplied on empty plan, got pre=%d post=%d", preRec3.callCount, postRec3.callCount)
		}
	})
}
