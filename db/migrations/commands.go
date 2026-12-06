package migrations

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// CommandError represents a Django management CommandError.
type CommandError struct {
	Message string
}

func (e *CommandError) Error() string { return e.Message }

// CommandExitError represents a Django SystemExit(code) raised by a management command.
type CommandExitError struct {
	Code    int
	Message string
}

func (e *CommandExitError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("command exited with status %d", e.Code)
}

// SystemCheckMessage represents a check result returned by CommandEnv.CheckFn.
type SystemCheckMessage struct {
	ID    string
	Msg   string
	Level int // >= 40 is Error/Critical
}

// SystemCheckError represents a Django SystemCheckError.
type SystemCheckError struct {
	Message string
}

func (e *SystemCheckError) Error() string { return e.Message }

// AutodetectorRunner abstracts MigrationAutodetector for custom migration commands.
type AutodetectorRunner interface {
	Changes(graph *MigrationGraph, opts ...AutodetectOption) (map[string][]*Migration, error)
}

// CommandEnv configures the execution environment for migration management commands
// (migrate, makemigrations, showmigrations, sqlmigrate, squashmigrations, optimizemigration),
// decoupling them from Python global registries (apps, connections, settings, stdout/stderr).
type CommandEnv struct {
	Connections     map[string]*conn.DB
	DummyDatabases  map[string]bool
	InstalledApps   []string
	AppModules      map[string]string // e.g. "django.contrib.auth" -> "auth"
	MigrationModules map[string]MigrationModuleSpec
	ModuleRegistry  map[string][]*Migration
	AppBaseDirs     map[string]string
	ProjectState    *ProjectState
	Routers         []DatabaseRouter
	AuthUserModel   string
	SwappableSettings map[string]string

	Stdout io.Writer
	Stderr io.Writer
	Stdin  io.Reader

	SupportsColor  bool
	CanRollbackDDL *bool
	NowFn          func() time.Time
	DjangoVersion  string

	CheckFn                    func(ctx context.Context, tags []string, databases []string, env *CommandEnv) ([]SystemCheckMessage, error)
	HasTableHook               func(ctx context.Context, dbAlias string, rec *MigrationRecorder) (bool, error)
	CheckConsistentHistoryHook func(ctx context.Context, loader *MigrationLoader, db *conn.DB) error
	RuntimeWarningFn           func(msg string)
	ExecuteSQLHook             func(ctx context.Context, db *conn.DB, sql string)
	RunFormattersFn            func(paths []string, stderr io.Writer)
	FormatterCommandExists     *bool
	AutodetectorFactory        func(fromState, toState *ProjectState, q Questioner) AutodetectorRunner
}

// MigrateOptions configures CommandEnv.Migrate.
type MigrateOptions struct {
	AppLabel            string
	MigrationName       string
	Database            string
	Fake                bool
	FakeInitial         bool
	Plan                bool
	RunSyncDB           bool
	CheckUnapplied      bool
	Prune               bool
	NoInput             bool
	Verbosity           *int
	NoColor             bool
	SkipChecks          *bool
	RequiresSystemChecks []string
}

// MakeMigrationsOptions configures CommandEnv.MakeMigrations.
type MakeMigrationsOptions struct {
	AppLabels  []string
	DryRun     bool
	Merge      bool
	Empty      bool
	NoInput    bool
	Name       string
	NoHeader   bool
	Check      bool
	Scriptable bool
	Update     bool
	Verbosity  *int
	NoColor    bool
}

// ShowMigrationsOptions configures CommandEnv.ShowMigrations.
type ShowMigrationsOptions struct {
	AppLabels []string
	Database  string
	Format    string // "list" (default) or "plan"
	Verbosity *int
	NoColor   bool
}

// SQLMigrateOptions configures CommandEnv.SQLMigrate.
type SQLMigrateOptions struct {
	AppLabel             string
	MigrationName        string
	Database             string
	Backwards            bool
	Verbosity            *int
	NoColor              bool
	SkipChecks           *bool
	RequiresSystemChecks []string
}

// SquashMigrationsOptions configures CommandEnv.SquashMigrations.
type SquashMigrationsOptions struct {
	AppLabel           string
	StartMigrationName string
	MigrationName      string
	NoOptimize         bool
	NoInput            bool
	SquashedName       string
	NoHeader           bool
	Verbosity          *int
	NoColor            bool
}

// OptimizeMigrationOptions configures CommandEnv.OptimizeMigration.
type OptimizeMigrationOptions struct {
	AppLabel      string
	MigrationName string
	Check         bool
	Verbosity     *int
	NoColor       bool
}

func (e *CommandEnv) stdout() io.Writer {
	if e != nil && e.Stdout != nil {
		return e.Stdout
	}
	return io.Discard
}

func (e *CommandEnv) stderr() io.Writer {
	if e != nil && e.Stderr != nil {
		return e.Stderr
	}
	return io.Discard
}

func (e *CommandEnv) stdin() io.Reader {
	if e != nil && e.Stdin != nil {
		return e.Stdin
	}
	return strings.NewReader("")
}

func (e *CommandEnv) docsVersion() string {
	if e != nil && e.DjangoVersion != "" {
		return e.DjangoVersion
	}
	return "5.2"
}

func (e *CommandEnv) now() time.Time {
	if e != nil && e.NowFn != nil {
		return e.NowFn()
	}
	return time.Now()
}

func (e *CommandEnv) colorEnabled(noColor bool) bool {
	return e != nil && e.SupportsColor && !noColor
}

func (e *CommandEnv) writeStyled(w io.Writer, msg, ending, ansiCode string, color bool) {
	if w == nil {
		return
	}
	full := msg + ending
	if color && ansiCode != "" {
		_, _ = fmt.Fprintf(w, "\x1b[%sm%s\x1b[0m", ansiCode, full)
		return
	}
	_, _ = io.WriteString(w, full)
}

func (e *CommandEnv) writeLine(w io.Writer, msg string) {
	if w != nil {
		_, _ = io.WriteString(w, msg+"\n")
	}
}

func (e *CommandEnv) dbAlias(alias string) string {
	if alias == "" {
		return "default"
	}
	return alias
}

func (e *CommandEnv) connection(alias string) *conn.DB {
	if e == nil || e.Connections == nil {
		return nil
	}
	return e.Connections[e.dbAlias(alias)]
}

func (e *CommandEnv) loaderOpts(alias string, build bool, ignoreNoMigrations bool, replaceMigrations bool) []LoaderOption {
	opts := []LoaderOption{
		WithLoaderBuild(build),
		WithIgnoreNoMigrations(ignoreNoMigrations),
		WithLoaderReplaceMigrations(replaceMigrations),
		WithLoaderDBAlias(e.dbAlias(alias)),
	}
	if len(e.InstalledApps) > 0 {
		opts = append(opts, WithLoaderInstalledApps(e.InstalledApps...))
	}
	if len(e.MigrationModules) > 0 {
		mods := make(map[string]MigrationModuleSpec, len(e.MigrationModules))
		for k, v := range e.MigrationModules {
			mods[k] = v
		}
		opts = append(opts, WithMigrationModules(mods))
	}
	for modPath, migs := range e.ModuleRegistry {
		opts = append(opts, WithLoaderModuleMigrations(modPath, migs...))
	}
	return opts
}

func (e *CommandEnv) validateAppLabel(label string) error {
	for _, app := range e.InstalledApps {
		if app == label {
			return nil
		}
	}
	if short, ok := e.AppModules[label]; ok {
		for _, app := range e.InstalledApps {
			if app == short {
				return fmt.Errorf("No installed app with label '%s'. Did you mean '%s'?", label, short)
			}
		}
	}
	if idx := strings.LastIndex(label, "."); idx >= 0 {
		tail := label[idx+1:]
		for _, app := range e.InstalledApps {
			if app == tail {
				return fmt.Errorf("No installed app with label '%s'. Did you mean '%s'?", label, tail)
			}
		}
	}
	return fmt.Errorf("No installed app with label '%s'.", label)
}

func (e *CommandEnv) runChecks(ctx context.Context, skipChecks *bool, tags []string, databases []string, noColor bool) error {
	if e == nil || e.CheckFn == nil {
		return nil
	}
	if skipChecks == nil || *skipChecks {
		return nil
	}
	msgs, err := e.CheckFn(ctx, tags, databases, e)
	if err != nil {
		if e.colorEnabled(noColor) {
			return &SystemCheckError{Message: fmt.Sprintf("\x1b[31;1m%s\x1b[0m", err.Error())}
		}
		return &SystemCheckError{Message: err.Error()}
	}
	var errs []string
	for _, m := range msgs {
		if m.Level >= 40 {
			if m.ID != "" {
				errs = append(errs, fmt.Sprintf("?: (%s) %s", m.ID, m.Msg))
			} else {
				errs = append(errs, m.Msg)
			}
		}
	}
	if len(errs) > 0 {
		body := "SystemCheckError:\n" + strings.Join(errs, "\n")
		if e.colorEnabled(noColor) {
			body = "\x1b[31;1m" + body + "\x1b[0m"
		}
		return &SystemCheckError{Message: body}
	}
	return nil
}

func (e *CommandEnv) buildAutodetector(fromState, toState *ProjectState, q Questioner) AutodetectorRunner {
	if e != nil && e.AutodetectorFactory != nil {
		return e.AutodetectorFactory(fromState, toState, q)
	}
	return NewMigrationAutodetector(fromState, toState, q)
}

func (e *CommandEnv) currentProjectState() *ProjectState {
	if e != nil && e.ProjectState != nil {
		return e.ProjectState.Clone()
	}
	return NewProjectState()
}

func (e *CommandEnv) registerWrittenMigration(appLabel string, m *Migration) {
	if e == nil || m == nil {
		return
	}
	if spec, ok := e.MigrationModules[appLabel]; ok {
		replaced := false
		for i, cur := range spec.Migrations {
			if cur != nil && cur.Name == m.Name {
				spec.Migrations[i] = m
				replaced = true
				break
			}
		}
		if !replaced {
			spec.Migrations = append(spec.Migrations, m)
		}
		e.MigrationModules[appLabel] = spec
		return
	}
	modName := appLabel + "." + MigrationsModuleName
	if e.ModuleRegistry == nil {
		e.ModuleRegistry = make(map[string][]*Migration)
	}
	migs := e.ModuleRegistry[modName]
	replaced := false
	for i, cur := range migs {
		if cur != nil && cur.Name == m.Name {
			migs[i] = m
			replaced = true
			break
		}
	}
	if !replaced {
		migs = append(migs, m)
	}
	e.ModuleRegistry[modName] = migs
}

func (e *CommandEnv) removeRegisteredMigration(appLabel, migName string) {
	if e == nil {
		return
	}
	if spec, ok := e.MigrationModules[appLabel]; ok {
		kept := make([]*Migration, 0, len(spec.Migrations))
		for _, cur := range spec.Migrations {
			if cur != nil && cur.Name != migName {
				kept = append(kept, cur)
			}
		}
		spec.Migrations = kept
		e.MigrationModules[appLabel] = spec
	}
	modName := appLabel + "." + MigrationsModuleName
	if migs, ok := e.ModuleRegistry[modName]; ok {
		kept := make([]*Migration, 0, len(migs))
		for _, cur := range migs {
			if cur != nil && cur.Name != migName {
				kept = append(kept, cur)
			}
		}
		e.ModuleRegistry[modName] = kept
	}
}

func (e *CommandEnv) newWriter(m *Migration, includeHeader bool) *MigrationWriter {
	w := NewMigrationWriter(m, includeHeader)
	w.DjangoVersion = e.docsVersion()
	w.NowFn = e.NowFn
	w.AppBaseDirs = e.AppBaseDirs
	w.MigrationModules = e.MigrationModules
	return w
}

func (e *CommandEnv) runFormatters(writtenPaths []string, stderr io.Writer) {
	if e != nil && e.RunFormattersFn != nil {
		e.RunFormattersFn(writtenPaths, stderr)
	}
}

func (e *CommandEnv) hasFormatter() bool {
	if e != nil && e.FormatterCommandExists != nil {
		return *e.FormatterCommandExists
	}
	return false
}

func (e *CommandEnv) appConfigs(appLabels []string) []*AppConfig {
	set := make(map[string]struct{})
	var labels []string
	if len(appLabels) > 0 {
		for _, a := range appLabels {
			if _, ok := set[a]; !ok {
				set[a] = struct{}{}
				labels = append(labels, a)
			}
		}
	} else {
		for _, a := range e.InstalledApps {
			if _, ok := set[a]; !ok {
				set[a] = struct{}{}
				labels = append(labels, a)
			}
		}
	}
	out := make([]*AppConfig, 0, len(labels))
	for _, a := range labels {
		out = append(out, &AppConfig{Label: a, Name: a})
	}
	return out
}

func loaderMigrationsSlice(loader *MigrationLoader) []*Migration {
	seen := make(map[MigrationKey]*Migration)
	for k, m := range loader.DiskMigrations {
		seen[k] = m
	}
	for k, m := range loader.Replacements {
		seen[k] = m
	}
	keys := make([]MigrationKey, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sortMigrationKeys(keys)
	out := make([]*Migration, 0, len(keys))
	for _, k := range keys {
		out = append(out, seen[k])
	}
	return out
}

// Migrate executes the Django `migrate` command semantics against env.
func (e *CommandEnv) Migrate(ctx context.Context, opts MigrateOptions) error {
	verbosity := 1
	if opts.Verbosity != nil {
		verbosity = *opts.Verbosity
	}
	alias := e.dbAlias(opts.Database)
	if err := e.runChecks(ctx, opts.SkipChecks, opts.RequiresSystemChecks, []string{alias}, opts.NoColor); err != nil {
		return err
	}

	db := e.connection(alias)
	loader, err := NewMigrationLoader(ctx, db, e.loaderOpts(alias, true, true, true)...)
	if err != nil {
		return err
	}
	if e.CheckConsistentHistoryHook != nil {
		if err := e.CheckConsistentHistoryHook(ctx, loader, db); err != nil {
			return err
		}
	} else if err := loader.CheckConsistentHistory(ctx, db); err != nil {
		return err
	}

	conflicts := loader.DetectConflicts()
	if len(conflicts) > 0 {
		return &CommandError{Message: formatConflictError(conflicts)}
	}

	if opts.AppLabel != "" {
		if err := e.validateAppLabel(opts.AppLabel); err != nil {
			return &CommandError{Message: err.Error()}
		}
		_, isMigrated := loader.MigratedApps[opts.AppLabel]
		if opts.RunSyncDB {
			if isMigrated {
				return &CommandError{
					Message: fmt.Sprintf("Can't use run_syncdb with app '%s' as it has migrations.", opts.AppLabel),
				}
			}
		} else if !isMigrated {
			return &CommandError{
				Message: fmt.Sprintf("App '%s' does not have migrations.", opts.AppLabel),
			}
		}
	}

	var targets []MigrationKey
	targetAppLabelsOnly := true
	if opts.AppLabel != "" && opts.MigrationName != "" {
		if opts.MigrationName == "zero" {
			targets = []MigrationKey{{App: opts.AppLabel, Name: ""}}
		} else {
			m, err := loader.GetMigrationByPrefix(opts.AppLabel, opts.MigrationName)
			if err != nil {
				switch err.(type) {
				case *AmbiguityError:
					return &CommandError{
						Message: fmt.Sprintf("More than one migration matches '%s' in app '%s'. Please be more specific.", opts.MigrationName, opts.AppLabel),
					}
				case *KeyNotFoundError:
					return &CommandError{
						Message: fmt.Sprintf("Cannot find a migration matching '%s' from app '%s'.", opts.MigrationName, opts.AppLabel),
					}
				default:
					return &CommandError{Message: err.Error()}
				}
			}
			target := MigrationKey{App: opts.AppLabel, Name: m.Name}
			if !loader.Graph.Contains(target) {
				if rep, isRep := loader.Replacements[target]; isRep && len(rep.Replaces) > 0 {
					target = rep.Replaces[len(rep.Replaces)-1]
				}
			}
			targets = []MigrationKey{target}
		}
		targetAppLabelsOnly = false
	} else if opts.AppLabel != "" {
		for _, leaf := range loader.Graph.LeafNodes(opts.AppLabel) {
			targets = append(targets, leaf)
		}
	} else {
		targets = loader.Graph.LeafNodes("")
	}

	recorder := NewMigrationRecorder(db)
	if opts.Prune {
		if opts.AppLabel == "" {
			return &CommandError{Message: "Migrations can be pruned only when an app is specified."}
		}
		if verbosity > 0 {
			e.writeStyled(e.stdout(), "Pruning migrations:", "\n", "36;1", e.colorEnabled(opts.NoColor))
		}
		var toPrune []MigrationKey
		for k := range loader.AppliedMigrations {
			if k.App != opts.AppLabel {
				continue
			}
			if _, onDisk := loader.DiskMigrations[k]; !onDisk {
				toPrune = append(toPrune, k)
			}
		}
		sortMigrationKeys(toPrune)
		toPruneSet := make(map[MigrationKey]struct{}, len(toPrune))
		for _, k := range toPrune {
			toPruneSet[k] = struct{}{}
		}
		var blockedSquashed []MigrationKey
		for repKey, repMig := range loader.Replacements {
			for _, replaced := range repMig.Replaces {
				if _, ok := toPruneSet[replaced]; ok {
					blockedSquashed = append(blockedSquashed, repKey)
					break
				}
			}
		}
		sortMigrationKeys(blockedSquashed)
		if len(blockedSquashed) > 0 {
			e.writeStyled(e.stdout(), "  Cannot use --prune because the following squashed migrations have their 'replaces' attributes and may not be recorded as applied:", "\n", "36", e.colorEnabled(opts.NoColor))
			for _, k := range blockedSquashed {
				e.writeLine(e.stdout(), fmt.Sprintf("    %s.%s", k.App, k.Name))
			}
			e.writeStyled(e.stdout(), "  Re-run 'manage.py migrate' if they are not marked as applied, and remove 'replaces' attributes in their Migration classes.", "\n", "36", e.colorEnabled(opts.NoColor))
		} else if len(toPrune) > 0 {
			for _, k := range toPrune {
				if verbosity > 0 {
					e.writeStyled(e.stdout(), fmt.Sprintf("  Pruning %s.%s", k.App, k.Name), "", "1", e.colorEnabled(opts.NoColor))
				}
				if err := recorder.RecordUnapplied(ctx, k.App, k.Name); err != nil {
					return err
				}
				if verbosity > 0 {
					e.writeStyled(e.stdout(), " OK", "\n", "32;1", e.colorEnabled(opts.NoColor))
				}
			}
		} else if verbosity > 0 {
			e.writeLine(e.stdout(), "  No migrations to prune.")
		}
	}

	unmigratedList := sortedKeysSet(loader.UnmigratedApps)
	var migStart time.Time
	exec, err := NewMigrationExecutor(
		ctx, db, loaderMigrationsSlice(loader),
		WithUnmigratedApps(unmigratedList...),
		WithRouters(e.Routers...),
		WithProgressCallback(func(action string, m *Migration, fake bool) {
			if verbosity < 1 {
				return
			}
			computeTime := verbosity > 1
			color := e.colorEnabled(opts.NoColor)
			switch action {
			case "apply_start":
				if computeTime {
					migStart = time.Now()
				}
				e.writeStyled(e.stdout(), fmt.Sprintf("  Applying %s...", m), "", "", false)
			case "apply_success":
				elapsed := ""
				if computeTime {
					elapsed = fmt.Sprintf(" (%.3fs)", time.Since(migStart).Seconds())
				}
				if fake {
					e.writeStyled(e.stdout(), " FAKED"+elapsed, "\n", "32;1", color)
				} else {
					e.writeStyled(e.stdout(), " OK"+elapsed, "\n", "32;1", color)
				}
			case "unapply_start":
				if computeTime {
					migStart = time.Now()
				}
				e.writeStyled(e.stdout(), fmt.Sprintf("  Unapplying %s...", m), "", "", false)
			case "unapply_success":
				elapsed := ""
				if computeTime {
					elapsed = fmt.Sprintf(" (%.3fs)", time.Since(migStart).Seconds())
				}
				if fake {
					e.writeStyled(e.stdout(), " FAKED"+elapsed, "\n", "32;1", color)
				} else {
					e.writeStyled(e.stdout(), " OK"+elapsed, "\n", "32;1", color)
				}
			case "render_start":
				if computeTime {
					migStart = time.Now()
				}
				e.writeStyled(e.stdout(), "  Rendering model states...", "", "", false)
			case "render_success":
				elapsed := ""
				if computeTime {
					elapsed = fmt.Sprintf(" (%.3fs)", time.Since(migStart).Seconds())
				}
				e.writeStyled(e.stdout(), " DONE"+elapsed, "\n", "32;1", color)
			}
		}),
	)
	if err != nil {
		return err
	}

	plan, err := exec.MigrationPlan(ctx, targets, false)
	if err != nil {
		return err
	}

	if opts.Plan {
		color := e.colorEnabled(opts.NoColor)
		e.writeStyled(e.stdout(), "Planned operations:", "\n", "1", color)
		if len(plan) == 0 {
			e.writeLine(e.stdout(), "  No planned migration operations.")
		} else {
			for _, step := range plan {
				e.writeStyled(e.stdout(), step.Migration.String(), "\n", "36;1", color)
				for _, op := range step.Migration.Operations {
					msg, isErr := describeOperation(op, step.Backwards)
					ansi := ""
					if isErr {
						ansi = "31;1"
					}
					e.writeStyled(e.stdout(), "    "+msg, "\n", ansi, color)
				}
			}
			if opts.CheckUnapplied {
				return &CommandExitError{Code: 1}
			}
		}
		return nil
	}

	if opts.CheckUnapplied {
		if len(plan) > 0 {
			return &CommandExitError{Code: 1}
		}
		return nil
	}
	if opts.Prune {
		return nil
	}

	runSyncDB := opts.RunSyncDB && len(loader.UnmigratedApps) > 0
	color := e.colorEnabled(opts.NoColor)
	if verbosity >= 1 {
		e.writeStyled(e.stdout(), "Operations to perform:", "\n", "36;1", color)
		if runSyncDB {
			if opts.AppLabel != "" {
				e.writeStyled(e.stdout(), "  Synchronize unmigrated app: "+opts.AppLabel, "\n", "1", color)
			} else {
				e.writeStyled(e.stdout(), "  Synchronize unmigrated apps: ", "", "1", color)
				e.writeLine(e.stdout(), strings.Join(unmigratedList, ", "))
			}
		}
		if targetAppLabelsOnly {
			appSet := make(map[string]struct{})
			for _, t := range targets {
				appSet[t.App] = struct{}{}
			}
			appsOut := sortedKeysSet(appSet)
			joined := "(none)"
			if len(appsOut) > 0 {
				joined = strings.Join(appsOut, ", ")
			}
			e.writeStyled(e.stdout(), "  Apply all migrations: ", "", "1", color)
			e.writeLine(e.stdout(), joined)
		} else if len(targets) > 0 {
			if targets[0].Name == "" {
				e.writeStyled(e.stdout(), "  Unapply all migrations: ", "", "1", color)
				e.writeLine(e.stdout(), targets[0].App)
			} else {
				e.writeStyled(e.stdout(), "  Target specific migration: ", "", "1", color)
				e.writeLine(e.stdout(), fmt.Sprintf("%s, from %s", targets[0].Name, targets[0].App))
			}
		}
	}

	preMigrateState, err := exec.createProjectState(true)
	if err != nil {
		return err
	}
	preMigrateApps, err := preMigrateState.Apps()
	if err != nil {
		return err
	}
	sigApps := e.appConfigs(nil)
	EmitPreMigrateSignal(sigApps, verbosity, !opts.NoInput, alias, e.stdout(), plan, preMigrateApps)

	if runSyncDB {
		if verbosity >= 1 {
			e.writeStyled(e.stdout(), "Synchronizing apps without migrations:", "\n", "36;1", color)
		}
		syncTargets := unmigratedList
		if opts.AppLabel != "" {
			syncTargets = []string{opts.AppLabel}
		}
		if err := e.syncApps(ctx, db, alias, syncTargets, verbosity); err != nil {
			return err
		}
	}

	if verbosity >= 1 {
		e.writeStyled(e.stdout(), "Running migrations:", "\n", "36;1", color)
	}
	fake := opts.Fake
	fakeInitial := opts.FakeInitial
	if len(plan) == 0 {
		if verbosity >= 1 {
			e.writeLine(e.stdout(), "  No migrations to apply.")
			loaderPS, err := loader.ProjectState(nil, true)
			if err != nil {
				return err
			}
			curPS := e.currentProjectState()
			// Preserve RealApps from loader state if caller didn't populate RealApps
			ad := e.buildAutodetector(loaderPS, curPS, NewMigrationQuestioner(nil, nil, false))
			changes, err := ad.Changes(loader.Graph)
			if err != nil {
				return err
			}
			if len(changes) > 0 {
				changedApps := make([]string, 0, len(changes))
				for app := range changes {
					changedApps = append(changedApps, app)
				}
				sort.Strings(changedApps)
				quoted := make([]string, len(changedApps))
				for i, a := range changedApps {
					quoted[i] = fmt.Sprintf("'%s'", a)
				}
				e.writeStyled(
					e.stdout(),
					fmt.Sprintf("  Your models in app(s): %s have changes that are not yet reflected in a migration, and so won't be applied.", strings.Join(quoted, ", ")),
					"\n", "36", color,
				)
				e.writeStyled(
					e.stdout(),
					"  Run 'manage.py makemigrations' to make new migrations, and then re-run 'manage.py migrate' to apply them.",
					"\n", "36", color,
				)
			}
		}
		fake = false
		fakeInitial = false
	}

	postMigrateState, err := exec.Migrate(
		ctx, targets,
		WithPlan(plan),
		WithState(preMigrateState.Clone()),
		WithFake(fake),
		WithFakeInitial(fakeInitial),
	)
	if err != nil {
		return err
	}
	postMigrateApps, err := postMigrateState.Apps()
	if err != nil {
		return err
	}
	EmitPostMigrateSignal(sigApps, verbosity, !opts.NoInput, alias, e.stdout(), plan, postMigrateApps)
	return nil
}

func (e *CommandEnv) syncApps(ctx context.Context, db *conn.DB, alias string, appLabels []string, verbosity int) error {
	if db == nil {
		return nil
	}
	var existingTables []string
	if db.Introspection() != nil {
		var err error
		existingTables, err = db.Introspection().TableNames(ctx, false)
		if err != nil {
			return err
		}
	}
	tableSet := make(map[string]struct{}, len(existingTables))
	for _, t := range existingTables {
		tableSet[strings.ToLower(t)] = struct{}{}
	}
	appSet := make(map[string]struct{}, len(appLabels))
	for _, a := range appLabels {
		appSet[a] = struct{}{}
	}

	ps := e.currentProjectState()
	keys := ps.SortedModelKeys()

	if verbosity >= 1 {
		e.writeLine(e.stdout(), "  Creating tables...")
	}

	se := NewMigrationSchemaEditor(ctx, db, false)
	se.SetRouters(e.Routers...)
	maxLen := db.Operations().MaxNameLength()

	for _, key := range keys {
		if _, ok := appSet[key.App]; !ok {
			continue
		}
		ms := ps.Models[key]
		if ms == nil || !shouldMigrateModel(ms) {
			continue
		}
		if !AllowMigrate(e.Routers, alias, key.App, map[string]any{"model_name": ms.Name}) {
			continue
		}
		tbl := ms.EffectiveDBTable()
		if _, exists := tableSet[strings.ToLower(tbl)]; exists {
			continue
		}
		if verbosity >= 3 {
			e.writeLine(e.stdout(), fmt.Sprintf("    Processing %s.%s model", key.App, ms.Name))
		}
		if verbosity >= 1 {
			displayTbl := tbl
			if maxLen > 0 {
				displayTbl = db.Operations().TruncateName(tbl, maxLen)
			}
			e.writeLine(e.stdout(), fmt.Sprintf("    Creating table %s", displayTbl))
		}
		spec, err := ms.ToTableSpec(ps, db.Backend())
		if err != nil {
			return err
		}
		if e.ExecuteSQLHook != nil {
			e.ExecuteSQLHook(ctx, db, fmt.Sprintf("CREATE TABLE %s", spec.Name))
		}
		if err := se.CreateTable(ctx, spec); err != nil {
			return err
		}
		if e.ExecuteSQLHook != nil {
			for _, col := range spec.Columns {
				if col.References != nil {
					e.ExecuteSQLHook(ctx, db, fmt.Sprintf("CREATE INDEX ON %s (%s)", spec.Name, col.Name))
				}
			}
			for _, idx := range spec.Indexes {
				e.ExecuteSQLHook(ctx, db, fmt.Sprintf("CREATE INDEX %s ON %s (%s)", idx.Name, spec.Name, strings.Join(idx.Columns, ", ")))
			}
		}
		m2mSpecs, err := ms.ImplicitM2MTableSpecs(ps, db.Backend())
		if err != nil {
			return err
		}
		for _, m2mSpec := range m2mSpecs {
			if e.ExecuteSQLHook != nil {
				e.ExecuteSQLHook(ctx, db, fmt.Sprintf("CREATE TABLE %s", m2mSpec.Name))
			}
			if err := se.CreateTable(ctx, m2mSpec); err != nil {
				return err
			}
		}
	}
	if err := se.FlushDeferredSQL(ctx); err != nil {
		return err
	}
	if verbosity >= 1 {
		e.writeLine(e.stdout(), "    Running deferred SQL...")
	}
	return nil
}

func describeOperation(op Operation, backwards bool) (string, bool) {
	prefix := ""
	isError := false
	action := ""
	hasAction := false

	switch o := op.(type) {
	case *RunGo:
		hasAction = true
		if backwards {
			if o.ReverseCode == nil && o.ReverseCodeRef == nil {
				action = "IRREVERSIBLE"
				isError = true
			} else {
				action = o.ReverseDoc
			}
		} else {
			action = o.Doc
		}
	case *RunSQL:
		hasAction = true
		var raw any
		if backwards {
			if !o.Reversible() {
				action = "IRREVERSIBLE"
				isError = true
			} else if len(o.ReverseStatements) > 0 {
				parts := make([]string, len(o.ReverseStatements))
				for i, s := range o.ReverseStatements {
					parts[i] = "'" + s.SQL + "'"
				}
				raw = "[" + strings.Join(parts, ", ") + "]"
			} else {
				raw = o.ReverseSQL
			}
		} else {
			if len(o.Statements) > 0 {
				parts := make([]string, len(o.Statements))
				for i, s := range o.Statements {
					parts[i] = "'" + s.SQL + "'"
				}
				raw = "[" + strings.Join(parts, ", ") + "]"
			} else {
				raw = o.SQL
			}
		}
		if raw != nil && !isError {
			action = fmt.Sprint(raw)
		}
	default:
		if backwards {
			prefix = "Undo "
		}
	}

	if hasAction {
		action = strings.ReplaceAll(action, "\n", "")
	}
	if action != "" {
		action = " -> " + action
	}
	return prefix + op.Describe() + truncateChars(action, 40), isError
}

func truncateChars(s string, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxChars {
		return s
	}
	if maxChars == 1 {
		return "…"
	}
	return string(runes[:maxChars-1]) + "…"
}

// ShowMigrations executes `showmigrations --list` or `showmigrations --plan`.
func (e *CommandEnv) ShowMigrations(ctx context.Context, opts ShowMigrationsOptions) error {
	verbosity := 1
	if opts.Verbosity != nil {
		verbosity = *opts.Verbosity
	}
	alias := e.dbAlias(opts.Database)
	db := e.connection(alias)
	format := opts.Format
	if format == "" {
		format = "list"
	}

	if format == "plan" {
		return e.showPlan(ctx, db, alias, opts.AppLabels, verbosity, opts.NoColor)
	}
	return e.showList(ctx, db, alias, opts.AppLabels, verbosity, opts.NoColor)
}

func (e *CommandEnv) validateShowApps(appNames []string) error {
	hasBad := false
	for _, a := range appNames {
		if err := e.validateAppLabel(a); err != nil {
			e.writeLine(e.stderr(), err.Error())
			hasBad = true
		}
	}
	if hasBad {
		return &CommandExitError{Code: 2}
	}
	return nil
}

func (e *CommandEnv) showList(ctx context.Context, db *conn.DB, alias string, appNames []string, verbosity int, noColor bool) error {
	loader, err := NewMigrationLoader(ctx, db, e.loaderOpts(alias, true, true, true)...)
	if err != nil {
		return err
	}
	recorder := NewMigrationRecorder(db)
	recorded, err := recorder.AppliedMigrations(ctx)
	if err != nil {
		return err
	}
	graph := loader.Graph

	var targets []string
	if len(appNames) > 0 {
		if err := e.validateShowApps(appNames); err != nil {
			return err
		}
		targets = appNames
	} else {
		targets = sortedKeysSet(loader.MigratedApps)
	}

	color := e.colorEnabled(noColor)
	for _, appName := range targets {
		e.writeStyled(e.stdout(), appName, "\n", "1", color)
		shown := make(map[MigrationKey]struct{})
		for _, leaf := range graph.LeafNodes(appName) {
			plan, err := graph.ForwardsPlan(leaf)
			if err != nil {
				return err
			}
			for _, planNode := range plan {
				if _, ok := shown[planNode]; ok || planNode.App != appName {
					continue
				}
				title := planNode.Name
				m := graph.Nodes[planNode]
				if m != nil && len(m.Replaces) > 0 {
					title += fmt.Sprintf(" (%d squashed migrations)", len(m.Replaces))
				}
				appliedRec, isApplied := loader.AppliedMigrations[planNode]
				if isApplied {
					var out string
					if _, isRecorded := recorded[planNode]; isRecorded {
						out = " [X] " + title
					} else {
						title += " Run 'manage.py migrate' to finish recording."
						out = " [-] " + title
					}
					if verbosity >= 2 && !appliedRec.Applied.IsZero() {
						out += fmt.Sprintf(" (applied at %s)", appliedRec.Applied.Format("2006-01-02 15:04:05"))
					}
					e.writeLine(e.stdout(), out)
				} else {
					e.writeLine(e.stdout(), " [ ] "+title)
				}
				shown[planNode] = struct{}{}
			}
		}
		if len(shown) == 0 {
			e.writeStyled(e.stdout(), " (no migrations)", "\n", "31;1", color)
		}
	}
	return nil
}

func (e *CommandEnv) showPlan(ctx context.Context, db *conn.DB, alias string, appNames []string, verbosity int, noColor bool) error {
	loader, err := NewMigrationLoader(ctx, db, e.loaderOpts(alias, true, false, true)...)
	if err != nil {
		return err
	}
	graph := loader.Graph
	var targetNodes []MigrationKey
	if len(appNames) > 0 {
		if err := e.validateShowApps(appNames); err != nil {
			return err
		}
		appSet := make(map[string]struct{}, len(appNames))
		for _, a := range appNames {
			appSet[a] = struct{}{}
		}
		for _, leaf := range graph.LeafNodes("") {
			if _, ok := appSet[leaf.App]; ok {
				targetNodes = append(targetNodes, leaf)
			}
		}
	} else {
		targetNodes = graph.LeafNodes("")
	}

	var plan []*GraphNode
	seen := make(map[MigrationKey]struct{})
	for _, target := range targetNodes {
		fp, err := graph.ForwardsPlan(target)
		if err != nil {
			return err
		}
		for _, k := range fp {
			if _, ok := seen[k]; ok {
				continue
			}
			seen[k] = struct{}{}
			if node := graph.NodeMap[k]; node != nil {
				plan = append(plan, node)
			}
		}
	}

	for _, node := range plan {
		deps := ""
		if verbosity >= 2 && len(node.Parents) > 0 {
			parents := make([]MigrationKey, 0, len(node.Parents))
			for pk := range node.Parents {
				parents = append(parents, pk)
			}
			sortMigrationKeys(parents)
			pStrs := make([]string, len(parents))
			for i, pk := range parents {
				pStrs[i] = fmt.Sprintf("%s.%s", pk.App, pk.Name)
			}
			deps = fmt.Sprintf(" ... (%s)", strings.Join(pStrs, ", "))
		}
		prefix := "[ ]  "
		if _, applied := loader.AppliedMigrations[node.Key]; applied {
			prefix = "[X]  "
		}
		e.writeLine(e.stdout(), fmt.Sprintf("%s%s.%s%s", prefix, node.Key.App, node.Key.Name, deps))
	}
	if len(plan) == 0 {
		e.writeStyled(e.stdout(), "(no migrations)", "\n", "31;1", e.colorEnabled(noColor))
	}
	return nil
}

// SQLMigrate outputs SQL statements for a single migration forwards or backwards.
func (e *CommandEnv) SQLMigrate(ctx context.Context, opts SQLMigrateOptions) (string, error) {
	verbosity := 1
	if opts.Verbosity != nil {
		verbosity = *opts.Verbosity
	}
	alias := e.dbAlias(opts.Database)
	if err := e.runChecks(ctx, opts.SkipChecks, opts.RequiresSystemChecks, []string{alias}, opts.NoColor); err != nil {
		return "", err
	}

	db := e.connection(alias)
	loader, err := NewMigrationLoader(ctx, db, e.loaderOpts(alias, true, false, false)...)
	if err != nil {
		return "", err
	}
	if err := e.validateAppLabel(opts.AppLabel); err != nil {
		return "", &CommandError{Message: err.Error()}
	}
	if _, ok := loader.MigratedApps[opts.AppLabel]; !ok {
		return "", &CommandError{Message: fmt.Sprintf("App '%s' does not have migrations", opts.AppLabel)}
	}

	m, err := loader.GetMigrationByPrefix(opts.AppLabel, opts.MigrationName)
	if err != nil {
		switch err.(type) {
		case *AmbiguityError:
			return "", &CommandError{
				Message: fmt.Sprintf("More than one migration matches '%s' in app '%s'. Please be more specific.", opts.MigrationName, opts.AppLabel),
			}
		case *KeyNotFoundError:
			return "", &CommandError{
				Message: fmt.Sprintf("Cannot find a migration matching '%s' from app '%s'. Is it in INSTALLED_APPS?", opts.MigrationName, opts.AppLabel),
			}
		default:
			return "", &CommandError{Message: err.Error()}
		}
	}

	target := MigrationKey{App: opts.AppLabel, Name: m.Name}
	nodeMig := loader.Graph.Nodes[target]
	if nodeMig == nil {
		nodeMig = m
	}

	canRollbackDDL := db != nil && db.Features() != nil && db.Features().CanRollbackDDL()
	if e.CanRollbackDDL != nil {
		canRollbackDDL = *e.CanRollbackDDL
	}
	outputTx := nodeMig.IsAtomic() && canRollbackDDL

	sqlStatements, err := loader.CollectSQL(ctx, []PlanStep{{Migration: nodeMig, Backwards: opts.Backwards}})
	if err != nil {
		return "", err
	}
	if len(sqlStatements) == 0 {
		if verbosity >= 1 {
			e.writeLine(e.stderr(), "No operations found.")
		}
		return "", nil
	}

	var lines []string
	if outputTx {
		if startSQL := startTransactionSQL(db); startSQL != "" {
			lines = append(lines, startSQL)
		}
	}
	lines = append(lines, sqlStatements...)
	if outputTx {
		if endSQL := endTransactionSQL(db); endSQL != "" {
			lines = append(lines, endSQL)
		}
	}
	out := strings.Join(lines, "\n") + "\n"
	_, _ = io.WriteString(e.stdout(), out)
	return out, nil
}

func startTransactionSQL(db *conn.DB) string {
	if db == nil || db.Backend() == nil {
		return "BEGIN;"
	}
	switch db.Backend().Vendor() {
	case "mysql":
		return "SET AUTOCOMMIT = 0;"
	default:
		return "BEGIN;"
	}
}

func endTransactionSQL(db *conn.DB) string {
	return "COMMIT;"
}

// MakeMigrations executes Django's `makemigrations` command logic.
func (e *CommandEnv) MakeMigrations(ctx context.Context, opts MakeMigrationsOptions) error {
	verbosity := 1
	if opts.Verbosity != nil {
		verbosity = *opts.Verbosity
	}
	dryRun := opts.DryRun || opts.Check
	if opts.Name != "" && !isValidPythonIdentifier(opts.Name) {
		return &CommandError{Message: "The migration name must be a valid Python identifier."}
	}

	// Deduplicate requested app labels
	appSet := make(map[string]struct{})
	var appLabels []string
	hasBadLabels := false
	for _, app := range opts.AppLabels {
		if _, seen := appSet[app]; seen {
			continue
		}
		appSet[app] = struct{}{}
		if err := e.validateAppLabel(app); err != nil {
			e.writeLine(e.stderr(), err.Error())
			hasBadLabels = true
		} else {
			appLabels = append(appLabels, app)
		}
	}
	if hasBadLabels {
		return &CommandExitError{Code: 2}
	}
	sort.Strings(appLabels)

	// Load disk state with nil DB so replaced migrations aren't resolved from DB
	loader, err := NewMigrationLoader(ctx, nil, e.loaderOpts("default", true, true, true)...)
	if err != nil {
		return err
	}

	// Consistency checks per database respecting DATABASE_ROUTERS
	aliasesToCheck := []string{"default"}
	if len(e.Routers) > 0 && len(e.Connections) > 0 {
		aliasesToCheck = make([]string, 0, len(e.Connections))
		for alias := range e.Connections {
			aliasesToCheck = append(aliasesToCheck, alias)
		}
	}
	sort.Strings(aliasesToCheck)

	curPS := e.currentProjectState()
	modelsByApp := make(map[string][]*ModelState)
	for _, k := range curPS.SortedModelKeys() {
		ms := curPS.Models[k]
		if ms != nil {
			modelsByApp[k.App] = append(modelsByApp[k.App], ms)
		}
	}

	for _, alias := range aliasesToCheck {
		if e.DummyDatabases[alias] {
			continue
		}
		db := e.connection(alias)
		if db == nil {
			continue
		}
		anyAllowed := false
		for _, appLabel := range e.InstalledApps {
			for _, ms := range modelsByApp[appLabel] {
				if AllowMigrate(e.Routers, alias, appLabel, map[string]any{"model_name": ms.Name}) {
					anyAllowed = true
					break
				}
			}
			if anyAllowed {
				break
			}
		}
		if !anyAllowed {
			continue
		}

		if e.CheckConsistentHistoryHook != nil {
			err = e.CheckConsistentHistoryHook(ctx, loader, db)
		} else if e.HasTableHook != nil {
			rec := NewMigrationRecorder(db)
			has, herr := e.HasTableHook(ctx, alias, rec)
			if herr != nil {
				err = herr
			} else if has {
				err = loader.CheckConsistentHistory(ctx, db)
			}
		} else {
			err = loader.CheckConsistentHistory(ctx, db)
		}
		if err != nil {
			if errors.Is(err, dberr.ErrOperational) || strings.Contains(strings.ToLower(err.Error()), "could not connect") {
				warnMsg := fmt.Sprintf("Got an error checking a consistent migration history performed for database connection '%s': %s", alias, err.Error())
				if e.RuntimeWarningFn != nil {
					e.RuntimeWarningFn(warnMsg)
				} else {
					e.writeLine(e.stderr(), warnMsg)
				}
				continue
			}
			return err
		}
	}

	conflicts := loader.DetectConflicts()
	if len(appLabels) > 0 {
		filtered := make(map[string][]string)
		for app, names := range conflicts {
			if _, ok := appSet[app]; ok {
				filtered[app] = names
			}
		}
		conflicts = filtered
	}
	if len(conflicts) > 0 && !opts.Merge {
		return &CommandError{Message: formatConflictError(conflicts)}
	}

	logOut := e.stdout()
	if opts.Scriptable {
		logOut = e.stderr()
	}

	if opts.Merge && len(conflicts) == 0 {
		e.writeLine(logOut, "No conflicts detected to merge.")
		return nil
	}
	if opts.Merge && len(conflicts) > 0 {
		return e.handleMerge(loader, conflicts, opts, verbosity, dryRun, logOut)
	}

	var questioner Questioner
	var qBase *MigrationQuestioner
	if !opts.NoInput {
		iq := NewInteractiveMigrationQuestioner(
			NewMigrationQuestioner(nil, appLabels, dryRun),
			e.stdin(),
			logOut,
		)
		iq.InstalledApps = toSet(e.InstalledApps)
		iq.MigrationModules = e.MigrationModules
		qBase = iq.MigrationQuestioner
		questioner = iq
	} else {
		nq := NewNonInteractiveMigrationQuestioner(
			NewMigrationQuestioner(nil, appLabels, dryRun),
			verbosity,
			func(msg string) { e.writeLine(logOut, msg) },
		)
		nq.InstalledApps = toSet(e.InstalledApps)
		nq.MigrationModules = e.MigrationModules
		qBase = nq.MigrationQuestioner
		questioner = nq
	}

	fromState, err := loader.ProjectState(nil, true)
	if err != nil {
		return err
	}
	ad := e.buildAutodetector(fromState, curPS, questioner)
	if realAD, ok := ad.(*MigrationAutodetector); ok && e.AuthUserModel != "" {
		if realAD.SwappableSettings == nil {
			realAD.SwappableSettings = make(map[string]string)
		}
		realAD.SwappableSettings["AUTH_USER_MODEL"] = e.AuthUserModel
	}

	if opts.Empty {
		if len(appLabels) == 0 {
			return &CommandError{Message: "You must supply at least one app label when using --empty."}
		}
		changes := make(map[string][]*Migration, len(appLabels))
		for _, app := range appLabels {
			changes[app] = []*Migration{NewMigration(app, "custom")}
		}
		if realAD, ok := ad.(*MigrationAutodetector); ok {
			changes = realAD.ArrangeForGraph(changes, loader.Graph, opts.Name)
		} else {
			changes = NewMigrationAutodetector(fromState, curPS, questioner).ArrangeForGraph(changes, loader.Graph, opts.Name)
		}
		return e.writeMigrationFiles(changes, nil, opts, verbosity, dryRun, logOut)
	}

	var adOpts []AutodetectOption
	if len(appLabels) > 0 {
		adOpts = append(adOpts, WithTrimToApps(appLabels...), WithConvertApps(appLabels...))
	}
	if opts.Name != "" {
		adOpts = append(adOpts, WithMigrationName(opts.Name))
	}
	if e.AuthUserModel != "" {
		adOpts = append(adOpts, WithAuthUserModel(e.AuthUserModel))
	}
	if len(e.SwappableSettings) > 0 {
		adOpts = append(adOpts, WithSwappableSettings(e.SwappableSettings))
	}

	changes, err := ad.Changes(loader.Graph, adOpts...)
	if err != nil {
		return err
	}
	if qBase != nil && qBase.LastErr != nil {
		if qErr, ok := qBase.LastErr.(*QuestionerExitError); ok {
			return &CommandExitError{Code: qErr.Code, Message: qErr.Message}
		}
		return qBase.LastErr
	}

	// Skip apps with ambiguous namespace migration packages when auto-discovering all apps.
	if len(appLabels) == 0 {
		for app := range changes {
			if spec, ok := e.MigrationModules[app]; ok && spec.NamespaceAmbiguous {
				delete(changes, app)
			}
		}
	}

	if len(changes) == 0 {
		if verbosity >= 1 {
			if len(appLabels) == 1 {
				e.writeLine(logOut, fmt.Sprintf("No changes detected in app '%s'", appLabels[0]))
			} else if len(appLabels) > 1 {
				e.writeLine(logOut, fmt.Sprintf("No changes detected in apps '%s'", strings.Join(appLabels, "', '")))
			} else {
				e.writeLine(logOut, "No changes detected")
			}
		}
		return nil
	}

	if opts.Update {
		if err := e.writeToLastMigrationFiles(ctx, changes, opts, verbosity, dryRun, logOut); err != nil {
			return err
		}
	} else {
		if err := e.writeMigrationFiles(changes, nil, opts, verbosity, dryRun, logOut); err != nil {
			return err
		}
	}
	if opts.Check {
		return &CommandExitError{Code: 1}
	}
	return nil
}

func (e *CommandEnv) writeToLastMigrationFiles(
	ctx context.Context,
	changes map[string][]*Migration,
	opts MakeMigrationsOptions,
	verbosity int,
	dryRun bool,
	logOut io.Writer,
) error {
	db := e.connection("default")
	loader, err := NewMigrationLoader(ctx, db, e.loaderOpts("default", true, false, true)...)
	if err != nil {
		return err
	}

	newChanges := make(map[string][]*Migration)
	prevPaths := make(map[string]string)

	for _, appLabel := range sortedMapKeys(changes) {
		appMigrations := changes[appLabel]
		leafNodes := loader.Graph.LeafNodes(appLabel)
		if len(leafNodes) == 0 {
			return &CommandError{
				Message: fmt.Sprintf("App %s has no migration, cannot update last migration.", appLabel),
			}
		}
		leafKey := leafNodes[0]
		leafMig := loader.Graph.Nodes[leafKey]
		if len(leafMig.Replaces) > 0 {
			return &CommandError{
				Message: fmt.Sprintf("Cannot update squash migration '%s'.", leafMig),
			}
		}
		if _, applied := loader.AppliedMigrations[leafKey]; applied {
			return &CommandError{
				Message: fmt.Sprintf("Cannot update applied migration '%s'.", leafMig),
			}
		}

		var depending []*Migration
		diskKeys := make([]MigrationKey, 0, len(loader.DiskMigrations))
		for k := range loader.DiskMigrations {
			diskKeys = append(diskKeys, k)
		}
		sortMigrationKeys(diskKeys)
		for _, dk := range diskKeys {
			dm := loader.DiskMigrations[dk]
			for _, dep := range dm.Dependencies {
				if dep == leafKey {
					depending = append(depending, dm)
					break
				}
			}
		}
		if len(depending) > 0 {
			parts := make([]string, len(depending))
			for i, dm := range depending {
				parts[i] = fmt.Sprintf("'%s'", dm)
			}
			return &CommandError{
				Message: fmt.Sprintf("Cannot update migration '%s' that migrations %s depend on.", leafMig, strings.Join(parts, ", ")),
			}
		}

		for _, m := range appMigrations {
			leafMig.Operations = append(leafMig.Operations, m.Operations...)
			for _, dep := range m.Dependencies {
				if dep.App == "__setting__" || dep.App != m.AppLabel {
					leafMig.Dependencies = append(leafMig.Dependencies, dep)
				}
			}
		}
		leafMig.Dependencies = dedupKeys(leafMig.Dependencies)
		optimizer := NewMigrationOptimizer()
		leafMig.Operations = optimizer.Optimize(leafMig.Operations, appLabel)

		prevWriter := e.newWriter(leafMig, !opts.NoHeader)
		prevPath, err := prevWriter.Path()
		if err != nil {
			return err
		}

		oldName := leafMig.Name
		nameFrag := opts.Name
		if nameFrag == "" {
			nameFrag = leafMig.SuggestName()
		}
		prefix := leafMig.Name
		if len(prefix) > 4 {
			prefix = prefix[:4]
		}
		suggested := prefix + "_" + nameFrag
		var newName string
		if leafMig.Name == suggested {
			newName = leafMig.Name + "_updated"
		} else {
			newName = suggested
		}
		leafMig.Name = newName
		e.removeRegisteredMigration(appLabel, oldName)

		newChanges[appLabel] = []*Migration{leafMig}
		prevPaths[appLabel] = prevPath
	}

	return e.writeMigrationFiles(newChanges, prevPaths, opts, verbosity, dryRun, logOut)
}

func (e *CommandEnv) writeMigrationFiles(
	changes map[string][]*Migration,
	updatePrevPaths map[string]string,
	opts MakeMigrationsOptions,
	verbosity int,
	dryRun bool,
	logOut io.Writer,
) error {
	color := e.colorEnabled(opts.NoColor)
	dirCreated := make(map[string]bool)
	var writtenFiles []string

	for _, appLabel := range sortedMapKeys(changes) {
		appMigrations := changes[appLabel]
		if verbosity >= 1 {
			e.writeStyled(logOut, fmt.Sprintf("Migrations for '%s':", appLabel), "\n", "36;1", color)
		}
		for _, m := range appMigrations {
			writer := e.newWriter(m, !opts.NoHeader)
			writerPath, err := writer.Path()
			if err != nil {
				return err
			}
			relPath := relativeMigrationPath(writerPath)
			if verbosity >= 1 {
				e.writeStyled(logOut, "  ", "", "", false)
				e.writeStyled(logOut, relPath+"\n", "\n", "1", color)
				for _, op := range m.Operations {
					e.writeLine(logOut, "    "+FormattedDescription(op))
				}
				if opts.Scriptable {
					e.writeLine(e.stdout(), relPath)
				}
			}

			if !dryRun {
				content, err := writer.AsString()
				if err != nil {
					return err
				}
				migDir := filepath.Dir(writerPath)
				if !dirCreated[appLabel] {
					if err := os.MkdirAll(migDir, 0o755); err != nil {
						return err
					}
					initPath := filepath.Join(migDir, "__init__.py")
					if _, statErr := os.Stat(initPath); os.IsNotExist(statErr) {
						if err := os.WriteFile(initPath, nil, 0o644); err != nil {
							return err
						}
					}
					dirCreated[appLabel] = true
				}
				if err := os.WriteFile(writerPath, []byte(content), 0o644); err != nil {
					return err
				}
				writtenFiles = append(writtenFiles, writerPath)
				e.registerWrittenMigration(appLabel, m)

				if prevPath, ok := updatePrevPaths[appLabel]; ok && prevPath != "" {
					relPrev := relativeMigrationPath(prevPath)
					if writer.NeedsManualPorting {
						e.writeStyled(
							logOut,
							fmt.Sprintf(
								"Updated migration %s requires manual porting.\nPrevious migration %s was kept and must be deleted after porting functions manually.",
								relPath, relPrev,
							),
							"\n", "31;1", color,
						)
					} else {
						if err := os.Remove(prevPath); err != nil && !os.IsNotExist(err) {
							return err
						}
						e.writeLine(logOut, fmt.Sprintf("Deleted %s", relPrev))
					}
				}
			} else if verbosity == 3 {
				content, err := writer.AsString()
				if err != nil {
					return err
				}
				e.writeStyled(logOut, fmt.Sprintf("Full migrations file '%s':", writer.Filename()), "\n", "36;1", color)
				e.writeLine(logOut, content)
			}
		}
	}
	e.runFormatters(writtenFiles, e.stderr())
	return nil
}

func (e *CommandEnv) handleMerge(
	loader *MigrationLoader,
	conflicts map[string][]string,
	opts MakeMigrationsOptions,
	verbosity int,
	dryRun bool,
	logOut io.Writer,
) error {
	var questioner interface {
		AskMerge(string) bool
	}
	if !opts.NoInput {
		questioner = NewInteractiveMigrationQuestioner(nil, e.stdin(), logOut)
	} else {
		questioner = NewMigrationQuestioner(map[string]bool{"ask_merge": true}, nil, dryRun)
	}
	color := e.colorEnabled(opts.NoColor)
	var writtenFiles []string

	for _, appLabel := range sortedMapKeys(conflicts) {
		migNames := conflicts[appLabel]
		type mergeItem struct {
			mig       *Migration
			ancestry  []MigrationKey
			branchOps []Operation
		}
		var items []mergeItem
		for _, name := range migNames {
			m, err := loader.GetMigration(appLabel, name)
			if err != nil {
				return err
			}
			fp, err := loader.Graph.ForwardsPlan(MigrationKey{App: appLabel, Name: name})
			if err != nil {
				return err
			}
			var ancestry []MigrationKey
			for _, k := range fp {
				if k.App == appLabel {
					ancestry = append(ancestry, k)
				}
			}
			items = append(items, mergeItem{mig: m, ancestry: ancestry})
		}

		minLen := len(items[0].ancestry)
		for _, it := range items[1:] {
			if len(it.ancestry) < minLen {
				minLen = len(it.ancestry)
			}
		}
		commonCount := 0
		for i := 0; i < minLen; i++ {
			first := items[0].ancestry[i]
			allEq := true
			for _, it := range items[1:] {
				if it.ancestry[i] != first {
					allEq = false
					break
				}
			}
			if !allEq {
				break
			}
			commonCount++
		}
		if commonCount == 0 {
			return fmt.Errorf("Could not find common ancestor of %s", formatStringListPython(migNames))
		}

		for i := range items {
			branch := items[i].ancestry[commonCount:]
			for _, bk := range branch {
				bm, err := loader.GetMigration(bk.App, bk.Name)
				if err == nil && bm != nil {
					items[i].branchOps = append(items[i].branchOps, bm.Operations...)
				}
			}
		}

		if verbosity > 0 {
			e.writeStyled(logOut, fmt.Sprintf("Merging %s", appLabel), "\n", "36;1", color)
			for _, it := range items {
				e.writeStyled(logOut, fmt.Sprintf("  Branch %s", it.mig.Name), "\n", "1", color)
				for _, op := range it.branchOps {
					e.writeLine(logOut, "    "+FormattedDescription(op))
				}
			}
		}

		if questioner.AskMerge(appLabel) {
			biggest := 0
			hasNum := false
			for _, it := range items {
				if n, ok := ParseMigrationNumber(it.mig.Name); ok {
					if !hasNum || n > biggest {
						biggest = n
						hasNum = true
					}
				}
			}
			if !hasNum {
				biggest = 1
			}
			parts := []string{fmt.Sprintf("%04d", biggest+1)}
			if opts.Name != "" {
				parts = append(parts, opts.Name)
			} else {
				parts = append(parts, "merge")
				sortedNames := make([]string, len(items))
				for i, it := range items {
					sortedNames[i] = it.mig.Name
				}
				sort.Strings(sortedNames)
				leafJoined := strings.Join(sortedNames, "_")
				if len(leafJoined) > 47 {
					parts = append(parts, e.now().Format("20060102_1504"))
				} else {
					parts = append(parts, leafJoined)
				}
			}
			mergeMig := NewMigration(appLabel, strings.Join(parts, "_"))
			for _, it := range items {
				mergeMig.Dependencies = append(mergeMig.Dependencies, MigrationKey{App: appLabel, Name: it.mig.Name})
			}

			writer := e.newWriter(mergeMig, !opts.NoHeader)
			writerPath, err := writer.Path()
			if err != nil {
				return err
			}
			content, err := writer.AsString()
			if err != nil {
				return err
			}
			if !dryRun {
				if err := os.MkdirAll(filepath.Dir(writerPath), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(writerPath, []byte(content), 0o644); err != nil {
					return err
				}
				writtenFiles = append(writtenFiles, writerPath)
				e.registerWrittenMigration(appLabel, mergeMig)
				if verbosity > 0 {
					e.writeLine(logOut, "\nCreated new merge migration "+writerPath)
					if opts.Scriptable {
						e.writeLine(e.stdout(), writerPath)
					}
				}
			} else if verbosity == 3 {
				e.writeStyled(logOut, fmt.Sprintf("Full merge migrations file '%s':", writer.Filename()), "\n", "36;1", color)
				e.writeLine(logOut, content)
			}
		}
	}
	e.runFormatters(writtenFiles, e.stderr())
	return nil
}

// SquashMigrations executes Django's `squashmigrations` command logic.
func (e *CommandEnv) SquashMigrations(ctx context.Context, opts SquashMigrationsOptions) error {
	verbosity := 1
	if opts.Verbosity != nil {
		verbosity = *opts.Verbosity
	}
	if err := e.validateAppLabel(opts.AppLabel); err != nil {
		return &CommandError{Message: err.Error()}
	}

	db := e.connection("default")
	loader, err := NewMigrationLoader(ctx, db, e.loaderOpts("default", true, false, true)...)
	if err != nil {
		return err
	}
	if _, ok := loader.MigratedApps[opts.AppLabel]; !ok {
		return &CommandError{
			Message: fmt.Sprintf("App '%s' does not have migrations (so squashmigrations on it makes no sense)", opts.AppLabel),
		}
	}

	endMig, err := findCommandMigration(loader, opts.AppLabel, opts.MigrationName)
	if err != nil {
		return err
	}

	fp, err := loader.Graph.ForwardsPlan(endMig.Key())
	if err != nil {
		return err
	}
	var toSquash []*Migration
	for _, k := range fp {
		if k.App == endMig.AppLabel {
			m, err := loader.GetMigration(k.App, k.Name)
			if err != nil {
				return err
			}
			toSquash = append(toSquash, m)
		}
	}

	var startMig *Migration
	if opts.StartMigrationName != "" {
		sm, err := findCommandMigration(loader, opts.AppLabel, opts.StartMigrationName)
		if err != nil {
			return err
		}
		startMig, err = loader.GetMigration(sm.AppLabel, sm.Name)
		if err != nil {
			return err
		}
		idx := -1
		for i, m := range toSquash {
			if m.AppLabel == startMig.AppLabel && m.Name == startMig.Name {
				idx = i
				break
			}
		}
		if idx < 0 {
			return &CommandError{
				Message: fmt.Sprintf(
					"The migration '%s' cannot be found. Maybe it comes after the migration '%s'?\nHave a look at:\n  python manage.py showmigrations %s\nto debug this issue.",
					startMig, endMig, opts.AppLabel,
				),
			}
		}
		toSquash = toSquash[idx:]
	}

	color := e.colorEnabled(opts.NoColor)
	if verbosity > 0 || !opts.NoInput {
		e.writeStyled(e.stdout(), "Will squash the following migrations:", "\n", "36;1", color)
		for _, m := range toSquash {
			e.writeLine(e.stdout(), " - "+m.Name)
		}
		if !opts.NoInput {
			iq := NewInteractiveMigrationQuestioner(nil, e.stdin(), e.stdout())
			f := false
			ok, _ := iq.BooleanInput("Do you wish to proceed? [y/N]", &f)
			if !ok {
				return nil
			}
		}
	}

	var operations []Operation
	depSet := make(map[MigrationKey]struct{})
	var dependencies []MigrationKey
	first := true
	for _, sm := range toSquash {
		if len(sm.Replaces) > 0 {
			return &CommandError{
				Message: fmt.Sprintf(
					"You cannot squash squashed migrations! Please transition it to a normal migration first: https://docs.djangoproject.com/en/%s/topics/migrations/#squashing-migrations",
					e.docsVersion(),
				),
			}
		}
		operations = append(operations, sm.Operations...)
		for _, dep := range sm.Dependencies {
			if dep.App == "__setting__" || dep.App != sm.AppLabel || first {
				if _, seen := depSet[dep]; !seen {
					depSet[dep] = struct{}{}
					dependencies = append(dependencies, dep)
				}
			}
		}
		first = false
	}

	var newOps []Operation
	if opts.NoOptimize {
		if verbosity > 0 {
			e.writeStyled(e.stdout(), "(Skipping optimization.)", "\n", "36;1", color)
		}
		newOps = operations
	} else {
		if verbosity > 0 {
			e.writeStyled(e.stdout(), "Optimizing...", "\n", "36;1", color)
		}
		optimizer := NewMigrationOptimizer()
		newOps = optimizer.Optimize(operations, endMig.AppLabel)
		if verbosity > 0 {
			if len(newOps) == len(operations) {
				e.writeLine(e.stdout(), "  No optimizations possible.")
			} else {
				e.writeLine(e.stdout(), fmt.Sprintf("  Optimized from %d operations to %d operations.", len(operations), len(newOps)))
			}
		}
	}

	var replaces []MigrationKey
	for _, m := range toSquash {
		if len(m.Replaces) > 0 {
			replaces = append(replaces, m.Replaces...)
		} else {
			replaces = append(replaces, MigrationKey{App: m.AppLabel, Name: m.Name})
		}
	}

	var name string
	var newMig *Migration
	if opts.StartMigrationName != "" && startMig != nil {
		if opts.SquashedName != "" {
			prefix := strings.SplitN(startMig.Name, "_", 2)[0]
			name = prefix + "_" + opts.SquashedName
		} else {
			name = fmt.Sprintf("%s_squashed_%s", startMig.Name, endMig.Name)
		}
		newMig = NewMigration(opts.AppLabel, name, newOps...)
	} else {
		sqPart := opts.SquashedName
		if sqPart == "" {
			sqPart = "squashed_" + endMig.Name
		}
		name = "0001_" + sqPart
		newMig = NewMigration(opts.AppLabel, name, newOps...)
		newMig.Initial = Bool(true)
	}
	newMig.Dependencies = dependencies
	newMig.Replaces = replaces

	writer := e.newWriter(newMig, !opts.NoHeader)
	writerPath, err := writer.Path()
	if err != nil {
		return err
	}
	if _, err := os.Stat(writerPath); err == nil {
		return &CommandError{
			Message: fmt.Sprintf("Migration %s already exists. Use a different name.", newMig.Name),
		}
	}
	content, err := writer.AsString()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(writerPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(writerPath, []byte(content), 0o644); err != nil {
		return err
	}
	e.registerWrittenMigration(opts.AppLabel, newMig)
	e.runFormatters([]string{writerPath}, e.stderr())

	if verbosity > 0 {
		e.writeStyled(e.stdout(), "Created new squashed migration "+writerPath, "\n", "36;1", color)
		e.writeLine(e.stdout(), "  You should commit this migration but leave the old ones in place;")
		e.writeLine(e.stdout(), "  the new migration will be used for new installs. Once you are sure")
		e.writeLine(e.stdout(), "  all instances of the codebase have applied the migrations you squashed,")
		e.writeLine(e.stdout(), "  you can delete them.")
		if writer.NeedsManualPorting {
			e.writeStyled(e.stdout(), "Manual porting required", "\n", "36;1", color)
			e.writeLine(e.stdout(), "  Your migrations contained functions that must be manually copied over,")
			e.writeLine(e.stdout(), "  as we could not safely copy their implementation.")
			e.writeLine(e.stdout(), "  See the comment at the top of the squashed migration for details.")
			if e.hasFormatter() {
				e.writeStyled(e.stdout(), `Squashed migration couldn't be formatted using the "black" command. You can call it manually.`, "\n", "31;1", color)
			}
		}
	}
	return nil
}

// OptimizeMigration executes Django's `optimizemigration` command logic.
func (e *CommandEnv) OptimizeMigration(ctx context.Context, opts OptimizeMigrationOptions) error {
	verbosity := 1
	if opts.Verbosity != nil {
		verbosity = *opts.Verbosity
	}
	if err := e.validateAppLabel(opts.AppLabel); err != nil {
		return &CommandError{Message: err.Error()}
	}

	loader, err := NewMigrationLoader(ctx, nil, e.loaderOpts("default", true, false, true)...)
	if err != nil {
		return err
	}
	if _, ok := loader.MigratedApps[opts.AppLabel]; !ok {
		return &CommandError{Message: fmt.Sprintf("App '%s' does not have migrations.", opts.AppLabel)}
	}
	m, err := findCommandMigration(loader, opts.AppLabel, opts.MigrationName)
	if err != nil {
		return err
	}

	optimizer := NewMigrationOptimizer()
	newOps := optimizer.Optimize(m.Operations, m.AppLabel)
	if len(newOps) == len(m.Operations) {
		if verbosity > 0 {
			e.writeLine(e.stdout(), "No optimizations possible.")
		}
		return nil
	}

	color := e.colorEnabled(opts.NoColor)
	if verbosity > 0 {
		e.writeLine(e.stdout(), fmt.Sprintf("Optimizing from %d operations to %d operations.", len(m.Operations), len(newOps)))
	}
	if opts.Check {
		return &CommandExitError{Code: 1}
	}

	m.Operations = newOps
	writer := e.newWriter(m, true)
	content, err := writer.AsString()
	if err != nil {
		return err
	}
	if writer.NeedsManualPorting {
		if len(m.Replaces) > 0 {
			return &CommandError{
				Message: fmt.Sprintf(
					"Migration will require manual porting but is already a squashed migration.\nTransition to a normal migration first: https://docs.djangoproject.com/en/%s/topics/migrations/#squashing-migrations",
					e.docsVersion(),
				),
			}
		}
		optMig := NewMigration(opts.AppLabel, m.Name+"_optimized", newOps...)
		optMig.Dependencies = m.Dependencies
		optMig.Replaces = []MigrationKey{{App: m.AppLabel, Name: m.Name}}
		writer = e.newWriter(optMig, true)
		content, err = writer.AsString()
		if err != nil {
			return err
		}
		if verbosity > 0 {
			e.writeStyled(e.stdout(), "Manual porting required", "\n", "36;1", color)
			e.writeLine(e.stdout(), "  Your migrations contained functions that must be manually copied over,")
			e.writeLine(e.stdout(), "  as we could not safely copy their implementation.")
			e.writeLine(e.stdout(), "  See the comment at the top of the optimized migration for details.")
			if e.hasFormatter() {
				e.writeStyled(e.stdout(), `Optimized migration couldn't be formatted using the "black" command. You can call it manually.`, "\n", "31;1", color)
			}
		}
		e.registerWrittenMigration(opts.AppLabel, optMig)
	} else {
		e.registerWrittenMigration(opts.AppLabel, m)
	}

	writerPath, err := writer.Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(writerPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(writerPath, []byte(content), 0o644); err != nil {
		return err
	}
	e.runFormatters([]string{writerPath}, e.stderr())

	if verbosity > 0 {
		e.writeStyled(e.stdout(), "Optimized migration "+writerPath, "\n", "36;1", color)
	}
	return nil
}

func findCommandMigration(loader *MigrationLoader, appLabel, namePrefix string) (*Migration, error) {
	m, err := loader.GetMigrationByPrefix(appLabel, namePrefix)
	if err != nil {
		switch err.(type) {
		case *AmbiguityError:
			return nil, &CommandError{
				Message: fmt.Sprintf("More than one migration matches '%s' in app '%s'. Please be more specific.", namePrefix, appLabel),
			}
		case *KeyNotFoundError:
			return nil, &CommandError{
				Message: fmt.Sprintf("Cannot find a migration matching '%s' from app '%s'.", namePrefix, appLabel),
			}
		default:
			return nil, &CommandError{Message: err.Error()}
		}
	}
	return m, nil
}

func formatConflictError(conflicts map[string][]string) string {
	apps := sortedMapKeys(conflicts)
	parts := make([]string, len(apps))
	for i, app := range apps {
		parts[i] = fmt.Sprintf("%s in %s", strings.Join(conflicts[app], ", "), app)
	}
	return fmt.Sprintf(
		"Conflicting migrations detected; multiple leaf nodes in the migration graph: (%s).\nTo fix them run 'python manage.py makemigrations --merge'",
		strings.Join(parts, "; "),
	)
}

func relativeMigrationPath(p string) string {
	cwd, err := os.Getwd()
	if err != nil {
		return p
	}
	rel, err := filepath.Rel(cwd, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		return p
	}
	return rel
}

func isValidPythonIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if r != '_' && !unicode.IsLetter(r) {
				return false
			}
		} else {
			if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				return false
			}
		}
	}
	return true
}

func formatStringListPython(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = "'" + s + "'"
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func sortedKeysSet(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedMapKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func toSet(items []string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, s := range items {
		out[s] = struct{}{}
	}
	return out
}

// Unused helper guard if needed elsewhere
var _ = regexp.MustCompile
