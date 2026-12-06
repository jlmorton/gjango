package migrations

import (
	"context"
	"fmt"
	"io"
	"sort"
	"sync"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// MigrateSignalArgs holds the keyword arguments delivered to pre_migrate and post_migrate receivers,
// matching Django 5.2's django.db.models.signals.{pre_migrate,post_migrate}.
type MigrateSignalArgs struct {
	AppConfig   *AppConfig
	Verbosity   int
	Interactive bool
	Using       string
	Stdout      io.Writer
	Plan        []PlanStep
	Apps        *StateApps
}

// MigrateSignalReceiver handles a pre_migrate or post_migrate signal dispatch.
type MigrateSignalReceiver func(args MigrateSignalArgs)

type migrateSignalEntry struct {
	id     uint64
	sender string // empty string matches any sender AppConfig
	fn     MigrateSignalReceiver
}

// MigrateSignal manages registered receivers for pre_migrate or post_migrate signals.
type MigrateSignal struct {
	mu        sync.RWMutex
	nextID    uint64
	receivers []migrateSignalEntry
}

// PreMigrateSignal is emitted before migrations run for each app with models.
var PreMigrateSignal = &MigrateSignal{}

// PostMigrateSignal is emitted after migrations run for each app with models.
var PostMigrateSignal = &MigrateSignal{}

// Connect registers fn to be invoked when the signal fires. If senderApp is non-empty,
// fn is only invoked when args.AppConfig.Label == senderApp. Returns a connection ID
// that can be passed to Disconnect.
func (s *MigrateSignal) Connect(senderApp string, fn MigrateSignalReceiver) uint64 {
	if s == nil || fn == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextID++
	id := s.nextID
	s.receivers = append(s.receivers, migrateSignalEntry{
		id:     id,
		sender: senderApp,
		fn:     fn,
	})
	return id
}

// Disconnect removes a receiver previously registered with Connect.
func (s *MigrateSignal) Disconnect(id uint64) {
	if s == nil || id == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range s.receivers {
		if r.id == id {
			s.receivers = append(s.receivers[:i], s.receivers[i+1:]...)
			return
		}
	}
}

// Send dispatches the signal to all matching receivers.
func (s *MigrateSignal) Send(args MigrateSignalArgs) {
	if s == nil {
		return
	}
	s.mu.RLock()
	var matched []MigrateSignalReceiver
	senderLabel := ""
	if args.AppConfig != nil {
		senderLabel = args.AppConfig.Label
	}
	for _, r := range s.receivers {
		if r.sender == "" || r.sender == senderLabel {
			matched = append(matched, r.fn)
		}
	}
	s.mu.RUnlock()

	for _, fn := range matched {
		fn(args)
	}
}

// EmitPreMigrateSignal emits PreMigrateSignal for every AppConfig in appConfigs.
func EmitPreMigrateSignal(appConfigs []*AppConfig, verbosity int, interactive bool, using string, stdout io.Writer, plan []PlanStep, apps *StateApps) {
	for _, ac := range appConfigs {
		if ac == nil {
			continue
		}
		if verbosity >= 2 && stdout != nil {
			fmt.Fprintf(stdout, "Running pre-migrate handlers for application %s\n", ac.Label)
		}
		PreMigrateSignal.Send(MigrateSignalArgs{
			AppConfig:   ac,
			Verbosity:   verbosity,
			Interactive: interactive,
			Using:       using,
			Stdout:      stdout,
			Plan:        plan,
			Apps:        apps,
		})
	}
}

// EmitPostMigrateSignal emits PostMigrateSignal for every AppConfig in appConfigs.
func EmitPostMigrateSignal(appConfigs []*AppConfig, verbosity int, interactive bool, using string, stdout io.Writer, plan []PlanStep, apps *StateApps) {
	for _, ac := range appConfigs {
		if ac == nil {
			continue
		}
		if verbosity >= 2 && stdout != nil {
			fmt.Fprintf(stdout, "Running post-migrate handlers for application %s\n", ac.Label)
		}
		PostMigrateSignal.Send(MigrateSignalArgs{
			AppConfig:   ac,
			Verbosity:   verbosity,
			Interactive: interactive,
			Using:       using,
			Stdout:      stdout,
			Plan:        plan,
			Apps:        apps,
		})
	}
}

// MigrateCommandOptions configures RunMigrateCommand, mirroring Django's manage.py migrate.
type MigrateCommandOptions struct {
	DB             *conn.DB
	Migrations     []*Migration
	AppConfigs     []*AppConfig
	Targets        []MigrationKey
	Verbosity      int
	Interactive    bool
	Stdout         io.Writer
	Fake           bool
	FakeInitial    bool
	CheckUnapplied bool
	PlanOnly       bool
	ExecutorOpts   []ExecutorOption
}

// ErrUnappliedMigrations is returned when CheckUnapplied is true and unapplied migrations exist.
var ErrUnappliedMigrations = dberr.NewOperationalError("unapplied migrations exist", nil)

// RunMigrateCommand executes the migrate command workflow including pre_migrate and post_migrate signals.
func RunMigrateCommand(ctx context.Context, opts MigrateCommandOptions) (*ProjectState, []PlanStep, error) {
	if opts.DB == nil {
		return nil, nil, dberr.NewInterfaceError("RunMigrateCommand requires non-nil *conn.DB", nil)
	}
	exec, err := NewMigrationExecutor(ctx, opts.DB, opts.Migrations, opts.ExecutorOpts...)
	if err != nil {
		return nil, nil, err
	}

	targets := opts.Targets
	if targets == nil {
		targets = exec.Graph.LeafNodes("")
	}

	plan, err := exec.MigrationPlan(ctx, targets, false)
	if err != nil {
		return nil, nil, err
	}

	if opts.PlanOnly {
		return nil, plan, nil
	}

	if opts.CheckUnapplied {
		if len(plan) > 0 {
			return nil, plan, ErrUnappliedMigrations
		}
		return nil, plan, nil
	}

	preMigrateState, err := exec.createProjectState(true)
	if err != nil {
		return nil, plan, err
	}
	preMigrateApps, err := preMigrateState.Apps()
	if err != nil {
		return nil, plan, err
	}

	appConfigs := resolveSignalAppConfigs(opts.AppConfigs, preMigrateApps, exec.Migrations)
	using := opts.DB.Alias()

	EmitPreMigrateSignal(appConfigs, opts.Verbosity, opts.Interactive, using, opts.Stdout, plan, preMigrateApps)

	fake := opts.Fake
	fakeInitial := opts.FakeInitial
	if len(plan) == 0 {
		fake = false
		fakeInitial = false
	}

	postMigrateState, err := exec.Migrate(
		ctx,
		targets,
		WithPlan(plan),
		WithState(preMigrateState.Clone()),
		WithFake(fake),
		WithFakeInitial(fakeInitial),
	)
	if err != nil {
		return nil, plan, err
	}

	postMigrateState.ClearAppsCache()
	postMigrateApps, err := postMigrateState.Apps()
	if err != nil {
		return nil, plan, err
	}

	postAppConfigs := resolveSignalAppConfigs(opts.AppConfigs, postMigrateApps, exec.Migrations)
	EmitPostMigrateSignal(postAppConfigs, opts.Verbosity, opts.Interactive, using, opts.Stdout, plan, postMigrateApps)

	return postMigrateState, plan, nil
}

func resolveSignalAppConfigs(explicit []*AppConfig, stateApps *StateApps, migs []*Migration) []*AppConfig {
	if len(explicit) > 0 {
		return explicit
	}
	seen := make(map[string]*AppConfig)
	if stateApps != nil {
		for label, ac := range stateApps.AppConfigs {
			seen[label] = ac
		}
	}
	for _, m := range migs {
		if m != nil && m.AppLabel != "" {
			if _, ok := seen[m.AppLabel]; !ok {
				seen[m.AppLabel] = &AppConfig{
					Label:  m.AppLabel,
					Name:   m.AppLabel,
					Models: make(map[string]*ModelState),
				}
			}
		}
	}
	labels := make([]string, 0, len(seen))
	for l := range seen {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	out := make([]*AppConfig, 0, len(labels))
	for _, l := range labels {
		out = append(out, seen[l])
	}
	return out
}
