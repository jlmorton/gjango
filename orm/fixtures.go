package orm

import (
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

// ErrCommandError is returned for CLI/fixture command errors (matching Django's CommandError).
var ErrCommandError = errors.New("command error")

// CommandError represents django.core.management.base.CommandError.
type CommandError struct {
	Message string
	Cause   error
}

func (e *CommandError) Error() string {
	return e.Message
}

func (e *CommandError) Unwrap() error {
	return e.Cause
}

func (e *CommandError) Is(target error) bool {
	return target == ErrCommandError
}

func newCommandError(msg string, cause error) *CommandError {
	return &CommandError{Message: msg, Cause: cause}
}

type wrappedFixtureError struct {
	msg   string
	cause error
}

func (e *wrappedFixtureError) Error() string { return e.msg }
func (e *wrappedFixtureError) Unwrap() error { return e.cause }

func wrapFixtureErr(msg string, cause error) error {
	if cause == nil {
		return errors.New(msg)
	}
	return &wrappedFixtureError{msg: msg, cause: cause}
}

// FixtureWarning represents a warning emitted during DumpData or LoadData.
type FixtureWarning struct {
	Category string
	Message  string
}

// DumpDataOptions configures DumpData behavior, mirroring Django's dumpdata command.
type DumpDataOptions struct {
	Registry              *Registry
	AppLabels             []string
	Format                string
	Indent                int
	Database              string
	Exclude               []string
	UseNaturalForeignKeys bool
	UseNaturalPrimaryKeys bool
	UseBaseManager        bool
	PrimaryKeys           []string
	Output                string
	Stdout                io.Writer
	IsTTY                 bool
	Verbosity             int
	VerbositySet          bool
	WarningFunc           func(category, message string)
}

// DumpDataResult returns serialized output and any emitted warnings from DumpData.
type DumpDataResult struct {
	Output   string
	Warnings []FixtureWarning
}

// LoadDataOptions configures LoadData behavior, mirroring Django's loaddata command.
type LoadDataOptions struct {
	Registry              *Registry
	FixtureLabels         []string
	AppFixtureDirs        map[string]string // app_label -> default fixtures directory path
	FixtureDirs           []string          // equivalent to settings.FIXTURE_DIRS
	AppLabel              string
	Database              string
	IgnoreNonexistent     bool
	Exclude               []string
	Format                string
	Stdin                 io.Reader
	Stdout                io.Writer
	Verbosity             int
	VerbositySet          bool
	WarningFunc           func(category, message string)
	OnDisableConstraints  func()
	OnEnableConstraints   func()
}

// LoadDataResult summarizes installed fixture counts and warnings from LoadData.
type LoadDataResult struct {
	FixtureCount       int
	LoadedObjectCount  int
	FixtureObjectCount int
	Warnings           []FixtureWarning
}

func installedAppSet(reg *Registry) map[string]bool {
	apps := make(map[string]bool)
	for _, m := range reg.AllModels() {
		if m != nil && m.AppLabel != "" {
			apps[m.AppLabel] = true
		}
	}
	return apps
}

func parseAppsAndModelLabels(reg *Registry, labels []string) (map[*ModelMeta]bool, map[string]bool, error) {
	excludedModels := make(map[*ModelMeta]bool)
	excludedApps := make(map[string]bool)
	apps := installedAppSet(reg)

	for _, label := range labels {
		if strings.Contains(label, ".") {
			parts := strings.SplitN(label, ".", 2)
			appLabel, modelLabel := parts[0], parts[1]
			if !apps[appLabel] {
				return nil, nil, newCommandError(fmt.Sprintf("No installed app with label '%s'.", appLabel), nil)
			}
			m, ok := reg.GetModel(appLabel, modelLabel)
			if !ok || m == nil {
				return nil, nil, newCommandError(fmt.Sprintf("Unknown model: %s.%s", appLabel, modelLabel), nil)
			}
			excludedModels[m] = true
		} else {
			if !apps[label] {
				return nil, nil, newCommandError(fmt.Sprintf("No installed app with label '%s'.", label), nil)
			}
			excludedApps[label] = true
		}
	}
	return excludedModels, excludedApps, nil
}

// DumpData serializes database model rows matching Django's dumpdata management command.
func DumpData(ctx context.Context, db *conn.DB, opts DumpDataOptions) (*DumpDataResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	reg := opts.Registry
	if reg == nil {
		reg = DefaultRegistry
	}
	format := opts.Format
	if format == "" {
		format = "json"
	}
	verbosity := opts.Verbosity
	if !opts.VerbositySet {
		verbosity = 1
	}

	var primaryKeys []string
	for _, pk := range opts.PrimaryKeys {
		pk = strings.TrimSpace(pk)
		if pk != "" {
			primaryKeys = append(primaryKeys, pk)
		}
	}

	excludedModels, excludedApps, err := parseAppsAndModelLabels(reg, opts.Exclude)
	if err != nil {
		return nil, err
	}

	installedApps := installedAppSet(reg)
	type appEntry struct {
		appLabel string
		models   []*ModelMeta // nil means all models for this app
	}
	var orderedEntries []*appEntry
	entryMap := make(map[string]*appEntry)

	if len(opts.AppLabels) == 0 {
		if len(primaryKeys) > 0 {
			return nil, newCommandError("You can only use --pks option with one model", nil)
		}
		seenApps := make(map[string]bool)
		for _, m := range reg.AllModels() {
			if m == nil || m.AppLabel == "" || excludedApps[m.AppLabel] || seenApps[m.AppLabel] {
				continue
			}
			seenApps[m.AppLabel] = true
			e := &appEntry{appLabel: m.AppLabel, models: nil}
			entryMap[m.AppLabel] = e
			orderedEntries = append(orderedEntries, e)
		}
	} else {
		if len(opts.AppLabels) > 1 && len(primaryKeys) > 0 {
			return nil, newCommandError("You can only use --pks option with one model", nil)
		}
		for _, label := range opts.AppLabels {
			if strings.Contains(label, ".") {
				parts := strings.SplitN(label, ".", 2)
				appLabel, modelLabel := parts[0], parts[1]
				if !installedApps[appLabel] {
					return nil, newCommandError(fmt.Sprintf("No installed app with label '%s'.", appLabel), nil)
				}
				if excludedApps[appLabel] {
					continue
				}
				m, ok := reg.GetModel(appLabel, modelLabel)
				if !ok || m == nil {
					return nil, newCommandError(fmt.Sprintf("Unknown model: %s.%s", appLabel, modelLabel), nil)
				}
				e, exists := entryMap[appLabel]
				if !exists {
					e = &appEntry{appLabel: appLabel, models: []*ModelMeta{}}
					entryMap[appLabel] = e
					orderedEntries = append(orderedEntries, e)
				}
				if e.models != nil {
					found := false
					for _, em := range e.models {
						if em == m {
							found = true
							break
						}
					}
					if !found {
						e.models = append(e.models, m)
					}
				}
			} else {
				if len(primaryKeys) > 0 {
					return nil, newCommandError("You can only use --pks option with one model", nil)
				}
				if !installedApps[label] {
					return nil, newCommandError(fmt.Sprintf("No installed app with label '%s'.", label), nil)
				}
				if excludedApps[label] {
					continue
				}
				e, exists := entryMap[label]
				if !exists {
					e = &appEntry{appLabel: label, models: nil}
					entryMap[label] = e
					orderedEntries = append(orderedEntries, e)
				} else {
					e.models = nil
				}
			}
		}
	}

	impl, err := GetSerializer(format)
	if err != nil || !impl.IsPublic() {
		return nil, newCommandError(fmt.Sprintf("Unknown serialization format: %s", format), err)
	}

	var groups []AppModelGroup
	for _, e := range orderedEntries {
		groups = append(groups, AppModelGroup{AppLabel: e.appLabel, Models: e.models})
	}

	var models []*ModelMeta
	if opts.UseNaturalForeignKeys {
		models, err = SortDependencies(reg, groups, true)
		if err != nil {
			return nil, newCommandError(fmt.Sprintf("Unable to serialize database: %s", err), err)
		}
	} else {
		for _, g := range groups {
			if g.Models == nil {
				models = append(models, modelsForApp(reg, g.AppLabel)...)
			} else {
				models = append(models, g.Models...)
			}
		}
	}

	modelInSet := make(map[*ModelMeta]bool, len(models))
	for _, m := range models {
		modelInSet[m] = true
	}

	res := &DumpDataResult{}
	emitWarning := func(category, msg string) {
		res.Warnings = append(res.Warnings, FixtureWarning{Category: category, Message: msg})
		if opts.WarningFunc != nil {
			opts.WarningFunc(category, msg)
		}
	}

	var objs []Model
	for _, model := range models {
		if model == nil || excludedModels[model] {
			continue
		}
		if model.Proxy {
			if model.ProxyForModel == nil || !modelInSet[model.ProxyForModel] || excludedModels[model.ProxyForModel] {
				emitWarning("ProxyModelWarning", fmt.Sprintf("%s is a proxy model and won't be serialized.", model.Label()))
			}
			continue
		}
		qs := NewQuerySet[Model](db, model)
		if !opts.UseBaseManager && model.DefaultManagerFilter != nil {
			qs = model.DefaultManagerFilter(qs)
		}
		if model.PK != nil {
			qs = qs.OrderBy(model.PK.Name())
		}
		if len(primaryKeys) > 0 {
			converted := make([]any, 0, len(primaryKeys))
			for _, pkStr := range primaryKeys {
				val := any(pkStr)
				if model.PK != nil {
					if c, cErr := convertDeserializedScalar(model.PK, pkStr); cErr == nil {
						val = c
					}
				}
				converted = append(converted, val)
			}
			qs = qs.Filter(KV{"pk__in": converted})
		}
		fetched, qErr := qs.Fetch(ctx)
		if qErr != nil {
			return nil, newCommandError(fmt.Sprintf("Unable to serialize database: %s", qErr), qErr)
		}
		objs = append(objs, fetched...)
	}

	var serOpts []SerializerOption
	serOpts = append(serOpts, WithSerializerRegistry(reg), WithSerializerDB(ctx, db))
	if opts.Indent > 0 {
		serOpts = append(serOpts, WithSerializerIndent(opts.Indent))
	}
	if opts.UseNaturalForeignKeys {
		serOpts = append(serOpts, WithUseNaturalForeignKeys(true))
	}
	if opts.UseNaturalPrimaryKeys {
		serOpts = append(serOpts, WithUseNaturalPrimaryKeys(true))
	}
	if opts.Output != "" && opts.IsTTY && verbosity > 0 && opts.Stdout != nil {
		serOpts = append(serOpts, WithSerializerProgressOutput(opts.Stdout, len(objs)))
	}

	var buf bytes.Buffer
	if err := SerializeToWriter(&buf, format, objs, serOpts...); err != nil {
		return nil, newCommandError(fmt.Sprintf("Unable to serialize database: %s", err), err)
	}
	res.Output = buf.String()

	if opts.Output != "" {
		outPath := opts.Output
		ext := filepath.Ext(outPath)
		root := strings.TrimSuffix(outPath, ext)
		switch strings.ToLower(ext) {
		case ".gz":
			f, fErr := os.Create(outPath)
			if fErr != nil {
				return nil, newCommandError(fmt.Sprintf("Unable to serialize database: %s", fErr), fErr)
			}
			gw := gzip.NewWriter(f)
			_, wErr := gw.Write(buf.Bytes())
			c1 := gw.Close()
			c2 := f.Close()
			if wErr != nil || c1 != nil || c2 != nil {
				err := wErr
				if err == nil {
					err = c1
				}
				if err == nil {
					err = c2
				}
				return nil, newCommandError(fmt.Sprintf("Unable to serialize database: %s", err), err)
			}
		case ".bz2", ".lzma", ".xz", ".zip":
			emitWarning("RuntimeWarning", fmt.Sprintf("Unsupported file extension (%s). Fixtures saved in '%s'.", ext, filepath.Base(root)))
			if wErr := os.WriteFile(root, buf.Bytes(), 0o644); wErr != nil {
				return nil, newCommandError(fmt.Sprintf("Unable to serialize database: %s", wErr), wErr)
			}
		default:
			if wErr := os.WriteFile(outPath, buf.Bytes(), 0o644); wErr != nil {
				return nil, newCommandError(fmt.Sprintf("Unable to serialize database: %s", wErr), wErr)
			}
		}
	} else if opts.Stdout != nil {
		_, _ = opts.Stdout.Write(buf.Bytes())
	}

	return res, nil
}

type fixtureTarget struct {
	filePath    string
	fixtureDir  string
	fixtureName string
	serFmt      string
	cmpFmt      string
}

func supportedReadCompressionFormats() map[string]bool {
	return map[string]bool{
		"gz":  true,
		"bz2": true,
		"zip": true,
	}
}

func parseFixtureName(fixtureLabel string, stdinFormat string, pubFormats map[string]bool) (name string, serFmt string, cmpFmt string, err error) {
	if fixtureLabel == "-" {
		if stdinFormat == "" {
			return "", "", "", newCommandError("--format must be specified when reading from stdin.", nil)
		}
		return "-", stdinFormat, "stdin", nil
	}

	// Equivalent to Python's fixture_name.rsplit(".", 2).
	parts := splitRightN(fixtureLabel, ".", 2)
	cmpFormats := supportedReadCompressionFormats()

	if len(parts) > 1 && cmpFormats[parts[len(parts)-1]] {
		cmpFmt = parts[len(parts)-1]
		parts = parts[:len(parts)-1]
	}

	if len(parts) > 1 {
		last := parts[len(parts)-1]
		if pubFormats[last] {
			serFmt = last
			parts = parts[:len(parts)-1]
		} else {
			prefix := strings.Join(parts[:len(parts)-1], ".")
			return "", "", "", newCommandError(
				fmt.Sprintf("Problem installing fixture '%s': %s is not a known serialization format.", prefix, last),
				nil,
			)
		}
	}

	name = strings.Join(parts, ".")
	return name, serFmt, cmpFmt, nil
}

func splitRightN(s, sep string, maxSplits int) []string {
	var rev []string
	rem := s
	for i := 0; i < maxSplits; i++ {
		idx := strings.LastIndex(rem, sep)
		if idx < 0 {
			break
		}
		rev = append(rev, rem[idx+len(sep):])
		rem = rem[:idx]
	}
	rev = append(rev, rem)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func canonicalDirPath(p string) string {
	if p == "" {
		cwd, err := os.Getwd()
		if err == nil {
			p = cwd
		}
	}
	abs, err := filepath.Abs(p)
	if err == nil {
		p = abs
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return filepath.Clean(p)
}

func resolveFixtureDirs(reg *Registry, appFixtureDirs map[string]string, configuredDirs []string, onlyApp string) ([]string, error) {
	seenCfg := make(map[string]bool, len(configuredDirs))
	cleanCfg := make([]string, 0, len(configuredDirs))
	for _, d := range configuredDirs {
		norm := filepath.Clean(d)
		if abs, err := filepath.Abs(norm); err == nil {
			norm = abs
		}
		if seenCfg[norm] {
			return nil, dberr.NewImproperlyConfiguredError("settings.FIXTURE_DIRS contains duplicates.", nil)
		}
		seenCfg[norm] = true
		cleanCfg = append(cleanCfg, d)
	}

	appLabels := make([]string, 0, len(appFixtureDirs))
	for lbl := range appFixtureDirs {
		appLabels = append(appLabels, lbl)
	}
	sort.Strings(appLabels)

	var dirs []string
	for _, appLabel := range appLabels {
		appDir := appFixtureDirs[appLabel]
		normApp := filepath.Clean(appDir)
		if abs, err := filepath.Abs(normApp); err == nil {
			normApp = abs
		}
		for _, cfgDir := range configuredDirs {
			normCfg := filepath.Clean(cfgDir)
			if abs, err := filepath.Abs(normCfg); err == nil {
				normCfg = abs
			}
			if normApp == normCfg {
				return nil, dberr.NewImproperlyConfiguredError(
					fmt.Sprintf("'%s' is a default fixture directory for the '%s' app and cannot be listed in settings.FIXTURE_DIRS.", appDir, appLabel),
					nil,
				)
			}
		}
		if onlyApp != "" && appLabel != onlyApp {
			continue
		}
		if info, err := os.Stat(appDir); err == nil && info.IsDir() {
			dirs = append(dirs, appDir)
		}
	}
	dirs = append(dirs, cleanCfg...)
	dirs = append(dirs, "")

	out := make([]string, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, canonicalDirPath(d))
	}
	return out, nil
}

func humanizeDir(dir string) string {
	if dir == "" {
		return "absolute path"
	}
	return fmt.Sprintf("'%s'", dir)
}

func findFixtures(
	fixtureLabel string,
	dbAlias string,
	stdinFormat string,
	pubFormats []string,
	pubFormatSet map[string]bool,
	baseFixtureDirs []string,
) ([]fixtureTarget, error) {
	if fixtureLabel == "-" {
		name, serFmt, cmpFmt, err := parseFixtureName(fixtureLabel, stdinFormat, pubFormatSet)
		if err != nil {
			return nil, err
		}
		return []fixtureTarget{{
			filePath:    "-",
			fixtureDir:  "",
			fixtureName: name,
			serFmt:      serFmt,
			cmpFmt:      cmpFmt,
		}}, nil
	}

	fixtureName, serFmt, cmpFmt, err := parseFixtureName(fixtureLabel, stdinFormat, pubFormatSet)
	if err != nil {
		return nil, err
	}

	var dirPart, baseName string
	var searchDirs []string
	if filepath.IsAbs(fixtureName) {
		dirPart = filepath.Dir(fixtureName)
		baseName = filepath.Base(fixtureName)
		searchDirs = []string{dirPart}
	} else {
		cleanSlash := filepath.FromSlash(fixtureName)
		dirPart = filepath.Dir(cleanSlash)
		baseName = filepath.Base(cleanSlash)
		if dirPart != "." {
			for _, d := range baseFixtureDirs {
				searchDirs = append(searchDirs, filepath.Join(d, dirPart))
			}
		} else {
			searchDirs = baseFixtureDirs
		}
	}

	dbVariants := []string{dbAlias, ""}
	serVariants := pubFormats
	if serFmt != "" {
		serVariants = []string{serFmt}
	}
	cmpVariants := []string{"", "gz", "bz2", "zip"}
	if cmpFmt != "" {
		cmpVariants = []string{cmpFmt}
	}

	targets := make(map[string]struct{ ser, cmp string })
	for _, dbv := range dbVariants {
		for _, sv := range serVariants {
			for _, cv := range cmpVariants {
				parts := []string{baseName}
				if dbv != "" {
					parts = append(parts, dbv)
				}
				if sv != "" {
					parts = append(parts, sv)
				}
				if cv != "" {
					parts = append(parts, cv)
				}
				targets[strings.Join(parts, ".")] = struct{ ser, cmp string }{ser: sv, cmp: cv}
			}
		}
	}

	var found []fixtureTarget
	for _, dir := range searchDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var inDir []fixtureTarget
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if meta, ok := targets[entry.Name()]; ok {
				inDir = append(inDir, fixtureTarget{
					filePath:    filepath.Join(dir, entry.Name()),
					fixtureDir:  dir,
					fixtureName: baseName,
					serFmt:      meta.ser,
					cmpFmt:      meta.cmp,
				})
			}
		}
		if len(inDir) > 1 {
			return nil, newCommandError(
				fmt.Sprintf("Multiple fixtures named '%s' in %s. Aborting.", baseName, humanizeDir(dir)),
				nil,
			)
		}
		found = append(found, inDir...)
	}

	if len(found) == 0 {
		return nil, newCommandError(fmt.Sprintf("No fixture named '%s' found.", baseName), nil)
	}
	return found, nil
}

func openFixtureReader(target fixtureTarget, stdin io.Reader) (io.ReadCloser, error) {
	if target.cmpFmt == "stdin" {
		if stdin == nil {
			return nil, newCommandError("stdin reader must not be nil", nil)
		}
		return io.NopCloser(stdin), nil
	}
	f, err := os.Open(target.filePath)
	if err != nil {
		return nil, err
	}
	switch target.cmpFmt {
	case "":
		return f, nil
	case "gz":
		gr, gErr := gzip.NewReader(f)
		if gErr != nil {
			_ = f.Close()
			return nil, gErr
		}
		return &multiReadCloser{Reader: gr, closers: []io.Closer{gr, f}}, nil
	case "bz2":
		return &multiReadCloser{Reader: bzip2.NewReader(f), closers: []io.Closer{f}}, nil
	case "zip":
		info, sErr := f.Stat()
		if sErr != nil {
			_ = f.Close()
			return nil, sErr
		}
		zr, zErr := zip.NewReader(f, info.Size())
		if zErr != nil {
			_ = f.Close()
			return nil, zErr
		}
		if len(zr.File) != 1 {
			_ = f.Close()
			return nil, errors.New("Zip-compressed fixtures must contain one file.")
		}
		rc, rErr := zr.File[0].Open()
		if rErr != nil {
			_ = f.Close()
			return nil, rErr
		}
		return &multiReadCloser{Reader: rc, closers: []io.Closer{rc, f}}, nil
	default:
		_ = f.Close()
		return nil, fmt.Errorf("unsupported compression format %q", target.cmpFmt)
	}
}

type multiReadCloser struct {
	io.Reader
	closers []io.Closer
}

func (m *multiReadCloser) Close() error {
	var firstErr error
	for _, c := range m.closers {
		if c != nil {
			if err := c.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// LoadData loads database fixtures matching Django's loaddata management command.
func LoadData(ctx context.Context, db *conn.DB, opts LoadDataOptions) (*LoadDataResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(opts.FixtureLabels) == 0 {
		return nil, newCommandError("No database fixture specified. Please provide the path of at least one fixture in the command line.", nil)
	}
	reg := opts.Registry
	if reg == nil {
		reg = DefaultRegistry
	}
	dbAlias := opts.Database
	if dbAlias == "" {
		dbAlias = conn.DefaultAlias
	}
	verbosity := opts.Verbosity
	if !opts.VerbositySet {
		verbosity = 1
	}

	excludedModels, excludedApps, err := parseAppsAndModelLabels(reg, opts.Exclude)
	if err != nil {
		return nil, err
	}

	pubFormats := GetPublicSerializerFormats()
	pubFormatSet := make(map[string]bool, len(pubFormats))
	for _, pf := range pubFormats {
		pubFormatSet[pf] = true
	}

	baseFixtureDirs, err := resolveFixtureDirs(reg, opts.AppFixtureDirs, opts.FixtureDirs, opts.AppLabel)
	if err != nil {
		return nil, err
	}

	resolvedPerLabel := make([][]fixtureTarget, 0, len(opts.FixtureLabels))
	anyFound := false
	for _, lbl := range opts.FixtureLabels {
		targets, fErr := findFixtures(lbl, dbAlias, opts.Format, pubFormats, pubFormatSet, baseFixtureDirs)
		if fErr != nil {
			return nil, fErr
		}
		if len(targets) > 0 {
			anyFound = true
		}
		resolvedPerLabel = append(resolvedPerLabel, targets)
	}
	if !anyFound {
		return &LoadDataResult{}, nil
	}

	res := &LoadDataResult{}
	emitWarning := func(category, msg string) {
		res.Warnings = append(res.Warnings, FixtureWarning{Category: category, Message: msg})
		if opts.WarningFunc != nil {
			opts.WarningFunc(category, msg)
		}
	}

	err = conn.Atomic(ctx, db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		if opts.OnDisableConstraints != nil {
			opts.OnDisableConstraints()
		}
		defer func() {
			if opts.OnEnableConstraints != nil {
				opts.OnEnableConstraints()
			}
		}()

		loadedModels := make(map[*ModelMeta]bool)
		var objsWithDeferred []*DeserializedObject

		for _, targets := range resolvedPerLabel {
			for _, target := range targets {
				res.FixtureCount++
				rc, oErr := openFixtureReader(target, opts.Stdin)
				if oErr != nil {
					return newCommandError(fmt.Sprintf("Problem installing fixture '%s': %s", target.filePath, oErr), oErr)
				}

				if verbosity >= 2 && opts.Stdout != nil {
					fmt.Fprintf(opts.Stdout, "Installing %s fixture '%s' from %s.\n", target.serFmt, target.fixtureName, humanizeDir(target.fixtureDir))
				}

				objectsInFixture := 0
				loadedInFixture := 0
				showProgress := verbosity >= 3 && opts.Stdout != nil

				streamErr := DeserializeStreamFromReader(
					rc,
					target.serFmt,
					func(obj *DeserializedObject) error {
						objectsInFixture++
						if obj == nil || obj.Object == nil || obj.Object.ModelMeta() == nil {
							return nil
						}
						meta := obj.Object.ModelMeta()
						if excludedApps[meta.AppLabel] || excludedModels[meta] {
							return nil
						}
						loadedModels[meta] = true
						if sErr := obj.Save(txCtx, db); sErr != nil {
							msg := fmt.Sprintf("Could not load %s(pk=%v): %s", meta.Label(), obj.Object.PK(), sErr)
							return wrapFixtureErr(msg, sErr)
						}
						if len(obj.DeferredFields) > 0 {
							objsWithDeferred = append(objsWithDeferred, obj)
						}
						loadedInFixture++
						if showProgress {
							fmt.Fprintf(opts.Stdout, "\rProcessed %d object(s).", loadedInFixture)
						}
						return nil
					},
					WithSerializerRegistry(reg),
					WithSerializerDB(txCtx, db),
					WithIgnoreNonexistentFields(opts.IgnoreNonexistent),
					WithHandleForwardReferences(true),
				)
				_ = rc.Close()

				if streamErr != nil {
					var cmdErr *CommandError
					if errors.As(streamErr, &cmdErr) {
						return streamErr
					}
					return wrapFixtureErr(fmt.Sprintf("Problem installing fixture '%s': %s", target.filePath, streamErr), streamErr)
				}

				if objectsInFixture > 0 && showProgress {
					fmt.Fprintln(opts.Stdout)
				}
				res.LoadedObjectCount += loadedInFixture
				res.FixtureObjectCount += objectsInFixture

				if objectsInFixture == 0 {
					emitWarning("RuntimeWarning", fmt.Sprintf("No fixture data found for '%s'. (File format may be invalid.)", target.fixtureName))
				}
			}
		}

		for _, obj := range objsWithDeferred {
			if err := obj.SaveDeferredFields(txCtx, db, true); err != nil {
				return wrapFixtureErr(fmt.Sprintf("Problem installing fixtures: %s", err), err)
			}
		}

		if err := checkFixtureConstraints(txCtx, db, loadedModels); err != nil {
			return err
		}

		if res.LoadedObjectCount > 0 {
			if err := resetFixtureSequences(txCtx, db, loadedModels, verbosity, opts.Stdout); err != nil {
				return err
			}
		}

		if verbosity >= 1 && opts.Stdout != nil {
			if res.FixtureObjectCount == res.LoadedObjectCount {
				fmt.Fprintf(opts.Stdout, "Installed %d object(s) from %d fixture(s)\n", res.LoadedObjectCount, res.FixtureCount)
			} else {
				fmt.Fprintf(opts.Stdout, "Installed %d object(s) (of %d) from %d fixture(s)\n", res.LoadedObjectCount, res.FixtureObjectCount, res.FixtureCount)
			}
		}
		return nil
	})

	if err != nil {
		return nil, err
	}
	return res, nil
}

func checkFixtureConstraints(ctx context.Context, db *conn.DB, loadedModels map[*ModelMeta]bool) error {
	if db == nil || db.Backend() == nil || len(loadedModels) == 0 {
		return nil
	}
	vendor := db.Backend().Vendor()
	ops := db.Operations()

	switch vendor {
	case "postgresql":
		if _, err := db.ExecContext(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
			return wrapFixtureErr(fmt.Sprintf("Problem installing fixtures: %s", err), dberr.NewIntegrityError(err.Error(), err))
		}
		_, _ = db.ExecContext(ctx, "SET CONSTRAINTS ALL DEFERRED")
	case "sqlite", "sqlite3":
		tables := make([]string, 0, len(loadedModels))
		seen := make(map[string]bool)
		for m := range loadedModels {
			if m != nil && m.DBTable != "" && !seen[m.DBTable] {
				seen[m.DBTable] = true
				tables = append(tables, m.DBTable)
			}
		}
		sort.Strings(tables)
		for _, tableName := range tables {
			rows, err := db.QueryContext(ctx, fmt.Sprintf("PRAGMA foreign_key_check(%s)", ops.QuoteName(tableName)))
			if err != nil {
				return err
			}
			var badTable, refTable string
			var rowid int64
			var fkIdx int
			hasViolation := false
			if rows.Next() {
				if scanErr := rows.Scan(&badTable, &rowid, &refTable, &fkIdx); scanErr == nil {
					hasViolation = true
				}
			}
			_ = rows.Close()
			if hasViolation {
				msg := fmt.Sprintf(
					"Problem installing fixtures: The row in table '%s' with rowid '%d' has an invalid foreign key referencing %s.",
					tableName, rowid, refTable,
				)
				return dberr.NewIntegrityError(msg, nil)
			}
		}
	}
	return nil
}

func resetFixtureSequences(ctx context.Context, db *conn.DB, loadedModels map[*ModelMeta]bool, verbosity int, stdout io.Writer) error {
	if db == nil || db.Operations() == nil {
		return nil
	}
	sr, ok := db.Operations().(interface {
		SequenceResetSQL(tableName, pkColumn string) string
	})
	if !ok {
		return nil
	}
	seen := make(map[string]bool)
	var stmts []string
	for m := range loadedModels {
		if m == nil || m.Abstract || m.Proxy || !m.Managed || m.DBTable == "" || m.PK == nil || !m.PK.IsAutoField() {
			continue
		}
		if seen[m.DBTable] {
			continue
		}
		seen[m.DBTable] = true
		if sqlStr := sr.SequenceResetSQL(m.DBTable, m.PK.Column()); sqlStr != "" {
			stmts = append(stmts, sqlStr)
		}
	}
	if len(stmts) > 0 && verbosity >= 2 && stdout != nil {
		fmt.Fprintln(stdout, "Resetting sequences")
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
