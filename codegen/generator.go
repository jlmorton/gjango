// Package codegen generates gofmt-formatted Go model structs, metadata,
// typed QuerySet managers, FieldRef descriptors, and relation helpers from *ir.SchemaIR.
package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/ir"
)

const ormModuleBase = "github.com/jlmorton/gjango"

// Options configures Go model code generation from a *ir.SchemaIR.
type Options struct {
	OutDir        string // Target directory for generated files.
	PackageName   string // Optional Go package name override.
	SinglePackage bool   // Emit all apps into one Go package to avoid cross-app import cycles.
	ModulePath    string // Optional Go module import prefix for OutDir (auto-detected from go.mod if empty).
}

// Result describes the files written by Generate.
type Result struct {
	Files       []string
	PackageName string
}

// Generate renders Go files for schema and writes them to opts.OutDir.
func Generate(schema *ir.SchemaIR, opts Options) (*Result, error) {
	if opts.OutDir == "" {
		opts.OutDir = "."
	}
	files, pkgName, err := renderAll(schema, opts)
	if err != nil {
		return nil, err
	}

	written := make([]string, 0, len(files))
	relPaths := make([]string, 0, len(files))
	for rel := range files {
		relPaths = append(relPaths, rel)
	}
	sort.Strings(relPaths)

	for _, rel := range relPaths {
		full := filepath.Join(opts.OutDir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return nil, fmt.Errorf("create directory for %s: %w", full, err)
		}
		if err := os.WriteFile(full, files[rel], 0o644); err != nil {
			return nil, fmt.Errorf("write %s: %w", full, err)
		}
		written = append(written, full)
	}
	return &Result{
		Files:       written,
		PackageName: pkgName,
	}, nil
}

// GenerateFiles renders gofmt-formatted Go source files in memory, keyed by
// path relative to OutDir.
func GenerateFiles(schema *ir.SchemaIR, opts Options) (map[string][]byte, error) {
	files, _, err := renderAll(schema, opts)
	return files, err
}

// --- Template View Models ---

type importSpec struct {
	Alias string
	Path  string
}

type fileData struct {
	PackageName         string
	Imports             []importSpec
	Models              []*modelData
	EmitAppRegisterFunc bool
	AppRegisterFuncName string
	EmitRegisterModels  bool
	AppRegisterFuncs    []string
	WiringStmts         []string
	MetaVarNames        []string
	BuiltinDefaults     []builtinDefaultData
	EmitHelpers         bool
	HelpersCode         string
}

type builtinDefaultData struct {
	Label     string
	FieldName string
	FuncExpr  string
}

type modelData struct {
	AppLabel             string
	ModelName            string
	ObjectName           string
	Label                string
	LabelLower           string
	DBTable              string
	StructName           string
	MetaVarName          string
	FieldsStructType     string
	FieldsVarName        string
	ObjectsFuncName      string
	Abstract             bool
	Proxy                bool
	ProxyTargetLabel     string
	Managed              bool
	AutoCreated          bool
	Ordering             []string
	GetLatestBy          []string
	OrderWithRespectTo   string
	UniqueTogether       [][]string
	DefaultRelatedName   string
	SelectOnSave         bool
	StructFields         []*structFieldData
	LocalFieldExprs        []fieldExprData
	M2MFieldExprs          []fieldExprData
	GenericRelationExprs   []string
	GenericForeignKeyExprs []string
	IndexExprs             []string
	ConstraintExprs      []string
	StaticInitFields     []staticInitData
	CallableInitFields   []callableInitData
	DBDefaultUnsetAttnames []string
	CustomFieldClasses   []customFieldClassData
	HasCustomFieldClasses bool
	IsCompositePK        bool
	PKGoField            *structFieldData
	PKGoFields           []*structFieldData
	FKHelpers            []fkHelperData
	M2MHelpers           []m2mHelperData
	RevFKHelpers         []revManagerHelperData
	RevM2MHelpers        []revManagerHelperData
	RevO2OHelpers        []revO2OHelperData
	RevOrderWrtHelpers   []revOrderWrtHelperData
	HasOrderWrt          bool
	DateNavHelpers       []dateNavHelperData
	FieldRefs            []fieldRefData
}

type structFieldData struct {
	IRName          string
	Attname         string
	GoName          string
	GoType          string
	BaseGoType      string
	SliceElemGoType string
	ElemConvertFunc string
	IsNull          bool
	IsRelation      bool
	RelationToField string
	ConvertFunc     string
	Comment         string
	SwitchCases     []string
}

type fieldExprData struct {
	Expr    string
	Comment string
}

type staticInitData struct {
	GoName   string
	InitExpr string
}

type callableInitData struct {
	FieldName string
	Attname   string
}

type customFieldClassData struct {
	Name       string
	FieldClass string
}

type parentLinkSyncField struct {
	GoName     string
	BaseGoType string
	IsNull     bool
}

type fkHelperData struct {
	FieldName         string
	Attname           string
	CachedMethod      string
	SetMethod         string
	GetMethod         string
	TargetType        string
	TargetMetaExpr    string
	TargetFieldGoName string
	TargetIsNull      bool
	IDFieldGoName     string
	IDBaseGoType      string
	IDIsNull          bool
	ToFieldName       string
	IsO2O             bool
	ReverseAccessor   string
	SyncedPKFields    []parentLinkSyncField
}

type m2mHelperData struct {
	FieldName  string
	MethodName string
}

type revManagerHelperData struct {
	AccessorName string
	MethodName   string
}

type revOrderWrtHelperData struct {
	GetMethod       string
	SetMethod       string
	OrderedMetaExpr string
}

type revO2OHelperData struct {
	AccessorName      string
	MethodName        string
	CachedMethod      string
	SetMethod         string
	SourceType        string
	SourceMetaExpr    string
	SourceObjectName  string
	SourceSetMethod   string
	FKFieldName       string
	TargetFieldGoName string
	TargetBaseGoType  string
	TargetIsNull      bool
	TargetIsAutoField bool
}

type dateNavHelperData struct {
	FieldName      string
	NextMethod     string
	PreviousMethod string
}

type fieldRefData struct {
	GoName string
	GoType string
	Path   string
}

// --- Internal Resolution Model ---

type resolvedModel struct {
	IR         *ir.ModelIR
	App        *ir.AppIR
	PkgDir     string // app subpackage dir in multi-pkg mode
	PkgName    string // Go package name containing this model
	ImportPath string // Go import path if in another package
	StructName string
	MetaVar    string
	FieldsType string
	FieldsVar  string
	ObjectsFn  string

	StructFieldsByAtt  map[string]*structFieldData
	StructFieldsByName map[string]*structFieldData
	AncestorFields     map[string]struct{}
	UsedMemberNames    map[string]bool
	Data               *modelData
}

type helperUsage struct {
	convInt64     bool
	convFloat64   bool
	convBool      bool
	convString    bool
	convBytes     bool
	convDate      bool
	convDateTime  bool
	convTime      bool
	convDuration  bool
	convDecimal   bool
	convUUID      bool
	convSlice     bool
	mustDecimal   bool
	mustUUID      bool
	mustDate      bool
	mustTime      bool
	mustDateTime  bool
	mustBase64    bool
	mustJSON      bool
}

func (h *helperUsage) merge(o helperUsage) {
	h.convInt64 = h.convInt64 || o.convInt64
	h.convFloat64 = h.convFloat64 || o.convFloat64
	h.convBool = h.convBool || o.convBool
	h.convString = h.convString || o.convString
	h.convBytes = h.convBytes || o.convBytes
	h.convDate = h.convDate || o.convDate
	h.convDateTime = h.convDateTime || o.convDateTime
	h.convTime = h.convTime || o.convTime
	h.convDuration = h.convDuration || o.convDuration
	h.convDecimal = h.convDecimal || o.convDecimal
	h.convUUID = h.convUUID || o.convUUID
	h.convSlice = h.convSlice || o.convSlice
	h.mustDecimal = h.mustDecimal || o.mustDecimal
	h.mustUUID = h.mustUUID || o.mustUUID
	h.mustDate = h.mustDate || o.mustDate
	h.mustTime = h.mustTime || o.mustTime
	h.mustDateTime = h.mustDateTime || o.mustDateTime
	h.mustBase64 = h.mustBase64 || o.mustBase64
	h.mustJSON = h.mustJSON || o.mustJSON
}

func renderAll(schema *ir.SchemaIR, opts Options) (map[string][]byte, string, error) {
	if schema == nil {
		return nil, "", fmt.Errorf("schema is nil")
	}

	// Collect all emittable models indexed by "<app_label>.<model_name>".
	allByLabel := make(map[string]*resolvedModel)
	var orderedApps []*ir.AppIR
	for i := range schema.Apps {
		orderedApps = append(orderedApps, &schema.Apps[i])
	}
	sort.SliceStable(orderedApps, func(i, j int) bool {
		return orderedApps[i].Label < orderedApps[j].Label
	})

	// Determine package name(s) and struct names.
	singlePkgName := opts.PackageName
	if opts.SinglePackage && singlePkgName == "" {
		if len(orderedApps) == 1 {
			singlePkgName = sanitizePkgName(orderedApps[0].Label)
		} else {
			singlePkgName = "models"
		}
	}
	if opts.SinglePackage {
		singlePkgName = sanitizePkgName(singlePkgName)
	}

	// Count ObjectName frequency across all apps in SinglePackage mode for disambiguation.
	objNameCounts := make(map[string]int)
	for _, app := range orderedApps {
		for i := range app.Models {
			m := &app.Models[i]
			if m.Abstract || m.Swapped != "" {
				continue
			}
			base := toExportedStructName(m.ObjectName)
			objNameCounts[base]++
		}
	}

	usedPkgSymbols := make(map[string]map[string]bool)
	var allModels []*resolvedModel

	var outBaseImport string
	if !opts.SinglePackage {
		outBaseImport = resolveOutImportBase(opts.OutDir, opts.ModulePath)
	}

	for _, app := range orderedApps {
		pkgName := singlePkgName
		pkgDir := ""
		if !opts.SinglePackage {
			if opts.PackageName != "" && len(orderedApps) == 1 {
				pkgName = sanitizePkgName(opts.PackageName)
			} else {
				pkgName = sanitizePkgName(app.Label)
			}
			pkgDir = sanitizeDirName(app.Label)
		}
		if usedPkgSymbols[pkgName] == nil {
			usedPkgSymbols[pkgName] = map[string]bool{
				"RegisterModels": true,
			}
		}

		// Sort models deterministically.
		models := make([]*ir.ModelIR, 0, len(app.Models))
		for i := range app.Models {
			m := &app.Models[i]
			if m.Abstract || m.Swapped != "" {
				continue
			}
			models = append(models, m)
		}
		sort.SliceStable(models, func(i, j int) bool {
			return models[i].ModelName < models[j].ModelName
		})

		for _, m := range models {
			base := toExportedStructName(m.ObjectName)
			if opts.SinglePackage && objNameCounts[base] > 1 {
				base = toPascalCase(app.Label) + base
			}
			structName := allocUniquePkgSymbol(usedPkgSymbols[pkgName], base)
			metaVar := allocUniquePkgSymbol(usedPkgSymbols[pkgName], structName+"Meta")
			fieldsType := allocUniquePkgSymbol(usedPkgSymbols[pkgName], structName+"FieldsStruct")
			fieldsVar := allocUniquePkgSymbol(usedPkgSymbols[pkgName], structName+"Fields")
			objectsFn := allocUniquePkgSymbol(usedPkgSymbols[pkgName], structName+"Objects")

			var impPath string
			if !opts.SinglePackage && outBaseImport != "" {
				impPath = outBaseImport + "/" + pkgDir
			}

			rm := &resolvedModel{
				IR:                 m,
				App:                app,
				PkgDir:             pkgDir,
				PkgName:            pkgName,
				ImportPath:         impPath,
				StructName:         structName,
				MetaVar:            metaVar,
				FieldsType:         fieldsType,
				FieldsVar:          fieldsVar,
				ObjectsFn:          objectsFn,
				StructFieldsByAtt:  make(map[string]*structFieldData),
				StructFieldsByName: make(map[string]*structFieldData),
				AncestorFields:     make(map[string]struct{}),
				UsedMemberNames:    initReservedModelMembers(),
			}
			labelLower := strings.ToLower(m.AppLabel + "." + m.ModelName)
			allByLabel[labelLower] = rm
			allModels = append(allModels, rm)
		}
	}

	// Precompute ancestor field sets for MTI / Proxy models.
	for _, rm := range allModels {
		collectAncestorFields(rm, allByLabel, rm.AncestorFields, make(map[string]bool))
	}

	// Check for cross-app import cycles in multi-package mode.
	if !opts.SinglePackage && len(orderedApps) > 1 {
		if cycle := detectImportCycle(allModels, allByLabel); cycle != "" {
			return nil, "", fmt.Errorf("cross-app import cycle detected (%s); re-run with --single-package to generate all apps into one Go package", cycle)
		}
	}

	// Pass 1: Build struct fields, Field expressions, FieldRef handles, and PK accessors.
	appHelpers := make(map[string]*helperUsage)
	appImports := make(map[string]map[string]importSpec)
	appWiring := make(map[string][]string)
	appBuiltinDefaults := make(map[string][]builtinDefaultData)

	ensureAppTracking := func(appLabel string) {
		if appHelpers[appLabel] == nil {
			appHelpers[appLabel] = &helperUsage{}
		}
		if appImports[appLabel] == nil {
			appImports[appLabel] = make(map[string]importSpec)
		}
	}

	for _, rm := range allModels {
		ensureAppTracking(rm.App.Label)
		hu := appHelpers[rm.App.Label]
		imps := appImports[rm.App.Label]

		md := buildModelData(rm, allByLabel, opts, hu, imps, &appWiring, &appBuiltinDefaults)
		rm.Data = md
	}

	// Pass 2: Build forward FK/O2O/M2M helpers and reverse relation helpers (now that all StructFieldsByName exist!).
	for _, rm := range allModels {
		hu := appHelpers[rm.App.Label]
		imps := appImports[rm.App.Label]
		buildForwardRelHelpers(rm, allByLabel, opts, imps)
		_ = hu
	}
	for _, rm := range allModels {
		buildReverseRelHelpers(rm, allByLabel, opts, appImports)
	}

	// Pass 3: Render files.
	files := make(map[string][]byte)
	if opts.SinglePackage {
		var combinedHelpers helperUsage
		for _, hu := range appHelpers {
			combinedHelpers.merge(*hu)
		}

		if len(orderedApps) <= 1 {
			var fd fileData
			fd.PackageName = singlePkgName
			fd.EmitRegisterModels = true
			fd.EmitHelpers = len(allModels) > 0

			mergedImps := make(map[string]importSpec)
			for _, app := range orderedApps {
				for k, v := range appImports[app.Label] {
					mergedImps[k] = v
				}
				fd.WiringStmts = append(fd.WiringStmts, appWiring[app.Label]...)
				fd.BuiltinDefaults = append(fd.BuiltinDefaults, appBuiltinDefaults[app.Label]...)
			}
			for _, rm := range allModels {
				fd.Models = append(fd.Models, rm.Data)
				fd.MetaVarNames = append(fd.MetaVarNames, rm.MetaVar)
			}
			if fd.EmitHelpers {
				fd.HelpersCode = renderHelpers(combinedHelpers, mergedImps)
			}
			if len(fd.BuiltinDefaults) > 0 {
				addBuiltinDefaultImports(fd.BuiltinDefaults, mergedImps)
			}
			if len(fd.Models) > 0 {
				addStdModelImports(mergedImps)
			} else {
				mergedImps[ormModuleBase+"/orm"] = importSpec{Path: ormModuleBase + "/orm"}
			}
			fd.Imports = sortedImports(mergedImps)

			src, err := renderAndFormat(&fd)
			if err != nil {
				return nil, "", err
			}
			files["models_gen.go"] = src
			return files, singlePkgName, nil
		}

		// Multiple apps in SinglePackage mode: <app>_models_gen.go per app + models_gen.go coordinator.
		var regFuncs []string
		usedRegFuncs := make(map[string]bool)
		var allBuiltins []builtinDefaultData
		for _, app := range orderedApps {
			regFnName := allocUniqueName(usedRegFuncs, "register"+toPascalCase(app.Label)+"Models")
			regFuncs = append(regFuncs, regFnName)

			var fd fileData
			fd.PackageName = singlePkgName
			fd.EmitAppRegisterFunc = true
			fd.AppRegisterFuncName = regFnName
			fd.WiringStmts = appWiring[app.Label]
			allBuiltins = append(allBuiltins, appBuiltinDefaults[app.Label]...)

			imps := make(map[string]importSpec)
			for k, v := range appImports[app.Label] {
				imps[k] = v
			}
			for _, rm := range allModels {
				if rm.App.Label == app.Label {
					fd.Models = append(fd.Models, rm.Data)
					fd.MetaVarNames = append(fd.MetaVarNames, rm.MetaVar)
				}
			}
			if len(fd.Models) > 0 {
				addStdModelImports(imps)
			} else {
				imps[ormModuleBase+"/orm"] = importSpec{Path: ormModuleBase + "/orm"}
			}
			fd.Imports = sortedImports(imps)

			src, err := renderAndFormat(&fd)
			if err != nil {
				return nil, "", err
			}
			files[sanitizeDirName(app.Label)+"_models_gen.go"] = src
		}

		// Coordinator models_gen.go with RegisterModels, init(), and shared helpers.
		coordImps := map[string]importSpec{
			ormModuleBase + "/orm": {Path: ormModuleBase + "/orm"},
		}
		var coord fileData
		coord.PackageName = singlePkgName
		coord.EmitRegisterModels = true
		coord.AppRegisterFuncs = regFuncs
		coord.BuiltinDefaults = allBuiltins
		if len(allModels) > 0 {
			coord.EmitHelpers = true
			coord.HelpersCode = renderHelpers(combinedHelpers, coordImps)
		}
		if len(allBuiltins) > 0 {
			addBuiltinDefaultImports(allBuiltins, coordImps)
		}
		coord.Imports = sortedImports(coordImps)
		coordSrc, err := renderAndFormat(&coord)
		if err != nil {
			return nil, "", err
		}
		files["models_gen.go"] = coordSrc
		return files, singlePkgName, nil
	}

	// Single-app package mode: <app>/models_gen.go
	var firstPkg string
	for _, app := range orderedApps {
		ensureAppTracking(app.Label)
		var pkgName string
		if opts.PackageName != "" && len(orderedApps) == 1 {
			pkgName = sanitizePkgName(opts.PackageName)
		} else {
			pkgName = sanitizePkgName(app.Label)
		}
		if firstPkg == "" {
			firstPkg = pkgName
		}

		var fd fileData
		fd.PackageName = pkgName
		fd.EmitRegisterModels = true
		fd.WiringStmts = appWiring[app.Label]
		fd.BuiltinDefaults = appBuiltinDefaults[app.Label]

		imps := make(map[string]importSpec)
		for k, v := range appImports[app.Label] {
			imps[k] = v
		}
		for _, rm := range allModels {
			if rm.App.Label == app.Label {
				fd.Models = append(fd.Models, rm.Data)
				fd.MetaVarNames = append(fd.MetaVarNames, rm.MetaVar)
			}
		}
		if len(fd.Models) > 0 {
			fd.EmitHelpers = true
			fd.HelpersCode = renderHelpers(*appHelpers[app.Label], imps)
			addStdModelImports(imps)
		} else {
			imps[ormModuleBase+"/orm"] = importSpec{Path: ormModuleBase + "/orm"}
		}
		if len(fd.BuiltinDefaults) > 0 {
			addBuiltinDefaultImports(fd.BuiltinDefaults, imps)
		}
		fd.Imports = sortedImports(imps)

		src, err := renderAndFormat(&fd)
		if err != nil {
			return nil, "", err
		}
		files[filepath.Join(sanitizeDirName(app.Label), "models_gen.go")] = src
	}
	if firstPkg == "" {
		firstPkg = sanitizePkgName(opts.PackageName)
	}
	return files, firstPkg, nil
}

func renderAndFormat(fd *fileData) ([]byte, error) {
	var buf bytes.Buffer
	if err := fileTmpl.Execute(&buf, fd); err != nil {
		return nil, fmt.Errorf("execute template: %w", err)
	}
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("gofmt failed: %w\n--- source ---\n%s", err, numberedSource(buf.String()))
	}
	return formatted, nil
}

func numberedSource(src string) string {
	lines := strings.Split(src, "\n")
	var b strings.Builder
	for i, l := range lines {
		fmt.Fprintf(&b, "%4d: %s\n", i+1, l)
	}
	return b.String()
}

func addStdModelImports(imps map[string]importSpec) {
	imps["context"] = importSpec{Path: "context"}
	imps[ormModuleBase+"/db/conn"] = importSpec{Path: ormModuleBase + "/db/conn"}
	imps[ormModuleBase+"/db/dberr"] = importSpec{Path: ormModuleBase + "/db/dberr"}
	imps[ormModuleBase+"/orm"] = importSpec{Path: ormModuleBase + "/orm"}
}

func addBuiltinDefaultImports(builtins []builtinDefaultData, imps map[string]importSpec) {
	for _, b := range builtins {
		if strings.Contains(b.FuncExpr, "types.") {
			imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		}
		if strings.Contains(b.FuncExpr, "time.") {
			imps["time"] = importSpec{Path: "time"}
		}
	}
}

func sortedImports(m map[string]importSpec) []importSpec {
	var std, thirdParty []importSpec
	for _, spec := range m {
		if !strings.Contains(spec.Path, ".") {
			std = append(std, spec)
		} else {
			thirdParty = append(thirdParty, spec)
		}
	}
	sort.Slice(std, func(i, j int) bool { return std[i].Path < std[j].Path })
	sort.Slice(thirdParty, func(i, j int) bool { return thirdParty[i].Path < thirdParty[j].Path })
	return append(std, thirdParty...)
}

// --- Model & Field Building ---

func buildModelData(
	rm *resolvedModel,
	allByLabel map[string]*resolvedModel,
	opts Options,
	hu *helperUsage,
	imps map[string]importSpec,
	appWiring *map[string][]string,
	appBuiltins *map[string][]builtinDefaultData,
) *modelData {
	m := rm.IR
	md := &modelData{
		AppLabel:           m.AppLabel,
		ModelName:          m.ModelName,
		ObjectName:         m.ObjectName,
		Label:              m.AppLabel + "." + m.ObjectName,
		LabelLower:         strings.ToLower(m.AppLabel + "." + m.ModelName),
		DBTable:            m.DBTable,
		StructName:         rm.StructName,
		MetaVarName:        rm.MetaVar,
		FieldsStructType:   rm.FieldsType,
		FieldsVarName:      rm.FieldsVar,
		ObjectsFuncName:    rm.ObjectsFn,
		Abstract:           m.Abstract,
		Proxy:              m.Proxy,
		Managed:            m.Managed,
		AutoCreated:        m.AutoCreated,
		Ordering:           m.Ordering,
		GetLatestBy:        m.GetLatestBy,
		OrderWithRespectTo: m.OrderWithRespectTo,
		UniqueTogether:     m.UniqueTogether,
		DefaultRelatedName: m.DefaultRelatedName,
		SelectOnSave:       m.SelectOnSave,
		IsCompositePK:      len(m.CompositePKFields) > 1,
		HasOrderWrt:        m.OrderWithRespectTo != "" && !m.Abstract && !m.Proxy && !m.AutoCreated,
	}
	if md.HasOrderWrt {
		rm.UsedMemberNames["GetNextInOrder"] = true
		rm.UsedMemberNames["GetPreviousInOrder"] = true
	}

	// Track used names on FieldsStruct separately (no BaseModel/Model method collisions).
	usedFieldRefNames := make(map[string]bool)

	// Record parent target for proxy/MTI wiring.
	parentKeys := make([]string, 0, len(m.Parents))
	for k := range m.Parents {
		parentKeys = append(parentKeys, k)
	}
	sort.Strings(parentKeys)
	if m.Proxy && len(parentKeys) > 0 {
		md.ProxyTargetLabel = parentKeys[0]
		if parentRM, ok := allByLabel[strings.ToLower(parentKeys[0])]; ok {
			ref := modelMetaRef(rm, parentRM, opts, imps)
			(*appWiring)[rm.App.Label] = append((*appWiring)[rm.App.Label],
				fmt.Sprintf("%s.ProxyForModel = %s", rm.MetaVar, ref),
				fmt.Sprintf("%s.Parents = map[*orm.ModelMeta]*orm.OneToOneField{%s: nil}", rm.MetaVar, ref),
				fmt.Sprintf("%s.ParentOrder = []*orm.ModelMeta{%s}", rm.MetaVar, ref),
			)
		}
	} else if !m.Proxy && len(parentKeys) > 0 {
		var mapEntries []string
		var orderEntries []string
		for _, pk := range parentKeys {
			linkFieldName := m.Parents[pk]
			parentRM, ok := allByLabel[strings.ToLower(pk)]
			if !ok {
				continue
			}
			ref := modelMetaRef(rm, parentRM, opts, imps)
			orderEntries = append(orderEntries, ref)
			if linkFieldName != "" {
				mapEntries = append(mapEntries, fmt.Sprintf("%s: _dgoFindO2O(%s, %q)", ref, rm.MetaVar, linkFieldName))
			} else {
				mapEntries = append(mapEntries, fmt.Sprintf("%s: nil", ref))
			}
		}
		if len(orderEntries) > 0 {
			(*appWiring)[rm.App.Label] = append((*appWiring)[rm.App.Label],
				fmt.Sprintf("%s.Parents = map[*orm.ModelMeta]*orm.OneToOneField{%s}", rm.MetaVar, strings.Join(mapEntries, ", ")),
				fmt.Sprintf("%s.ParentOrder = []*orm.ModelMeta{%s}", rm.MetaVar, strings.Join(orderEntries, ", ")),
			)
		}
	}

	// Collect all attnames to avoid ambiguous SwitchCases when name != attname.
	allAttnames := make(map[string]bool, len(m.Fields))
	for i := range m.Fields {
		if m.Fields[i].Attname != "" {
			allAttnames[m.Fields[i].Attname] = true
		}
	}

	for i := range m.Fields {
		f := &m.Fields[i]
		if f.Relation != nil && f.Relation.Kind == "generic_relation" {
			if !m.Proxy && !isInheritedField(rm, f) {
				targetLabel := resolveTargetLabel(f.Relation.TargetApp, f.Relation.TargetModel, allByLabel)
				optsArgs := []string{fmt.Sprintf("%q", f.Name), fmt.Sprintf("%q", targetLabel)}
				if f.Relation.ContentTypeField != "" {
					optsArgs = append(optsArgs, fmt.Sprintf("orm.WithGenericContentTypeField(%q)", f.Relation.ContentTypeField))
				}
				if f.Relation.ObjectIDField != "" {
					optsArgs = append(optsArgs, fmt.Sprintf("orm.WithGenericObjectIDField(%q)", f.Relation.ObjectIDField))
				}
				if f.Relation.ForConcreteModel != nil && !*f.Relation.ForConcreteModel {
					optsArgs = append(optsArgs, "orm.WithForConcreteModel(false)")
				}
				if f.Relation.RelatedQueryName != "" {
					optsArgs = append(optsArgs, fmt.Sprintf("orm.WithGenericRelatedQueryName(%q)", f.Relation.RelatedQueryName))
				}
				md.GenericRelationExprs = append(md.GenericRelationExprs, fmt.Sprintf("orm.NewGenericRelation(%s)", strings.Join(optsArgs, ", ")))
			}
			continue
		}
		if f.Relation != nil && f.Relation.Kind == "generic_foreign_key" {
			if !m.Proxy && !isInheritedField(rm, f) {
				ctField := f.Relation.ContentTypeField
				if ctField == "" {
					ctField = "content_type"
				}
				fkField := f.Relation.ObjectIDField
				if fkField == "" {
					fkField = "object_id"
				}
				optsArgs := []string{fmt.Sprintf("%q", f.Name), fmt.Sprintf("%q", ctField), fmt.Sprintf("%q", fkField)}
				if f.Relation.ForConcreteModel != nil && !*f.Relation.ForConcreteModel {
					optsArgs = append(optsArgs, "orm.WithGFKForConcreteModel(false)")
				}
				md.GenericForeignKeyExprs = append(md.GenericForeignKeyExprs, fmt.Sprintf("orm.NewGenericForeignKey(%s)", strings.Join(optsArgs, ", ")))
			}
			continue
		}
		if f.Virtual && f.Relation != nil && (f.Relation.Kind == "fk" || f.Relation.Kind == "o2o") {
			if !m.Proxy && !isInheritedField(rm, f) {
				if isCustomFieldClass(f.FieldClass) {
					md.CustomFieldClasses = append(md.CustomFieldClasses, customFieldClassData{
						Name:       f.Name,
						FieldClass: f.FieldClass,
					})
				}
				expr, comment := buildForeignObjectExpr(f, allByLabel, imps, hu)
				md.LocalFieldExprs = append(md.LocalFieldExprs, fieldExprData{Expr: expr, Comment: comment})
			}
			refName := allocUniqueName(usedFieldRefNames, toPascalCase(f.Name))
			md.FieldRefs = append(md.FieldRefs, fieldRefData{
				GoName: refName,
				GoType: "any",
				Path:   f.Name,
			})
			continue
		}
		if isVirtualField(f) {
			continue
		}
		isM2M := f.Relation != nil && f.Relation.Kind == "m2m"
		isInherited := isInheritedField(rm, f)

		if isCustomFieldClass(f.FieldClass) {
			md.CustomFieldClasses = append(md.CustomFieldClasses, customFieldClassData{
				Name:       f.Name,
				FieldClass: f.FieldClass,
			})
		}

		if isM2M {
			// M2M has no struct column field; only LocalField/ManyToMany entry and FieldRef.
			if !m.Proxy && !isInherited {
				expr, comment := buildM2MFieldExpr(f, allByLabel, imps)
				md.M2MFieldExprs = append(md.M2MFieldExprs, fieldExprData{Expr: expr, Comment: comment})
			}
			refName := allocUniqueName(usedFieldRefNames, toPascalCase(f.Name))
			md.FieldRefs = append(md.FieldRefs, fieldRefData{
				GoName: refName,
				GoType: "any",
				Path:   f.Name,
			})
			continue
		}

		// Concrete scalar / FK / O2O / Generated / Array field.
		baseType, convFunc, isRich := resolveFieldBaseType(f, allByLabel)
		var sliceElemGoType, elemConvFunc string
		if isArrayField(f) && strings.HasPrefix(baseType, "[]") && baseType != "[]byte" {
			sliceElemGoType = strings.TrimPrefix(baseType, "[]")
			_, elemConvFunc, _ = resolveFieldBaseType(f.BaseField, allByLabel)
			hu.convSlice = true
			markTypeImportsAndHelpers(sliceElemGoType, false, elemConvFunc, imps, hu)
		}
		markTypeImportsAndHelpers(baseType, f.Null, convFunc, imps, hu)

		goType := baseType
		if f.Null {
			goType = "types.Null[" + baseType + "]"
			imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		}

		att := f.Attname
		if att == "" {
			att = f.Name
		}
		rawGoName := toPascalCase(att)
		goName := allocUniqueMemberName(rm.UsedMemberNames, rawGoName)

		var commentParts []string
		if isCustomFieldClass(f.FieldClass) {
			commentParts = append(commentParts, "FieldClass: "+f.FieldClass)
		}
		if f.Generated && f.GeneratedSQL != "" {
			commentParts = append(commentParts, "Generated: "+f.GeneratedSQL)
		}

		cases := []string{att}
		if f.Name != "" && f.Name != att && !allAttnames[f.Name] {
			cases = append(cases, f.Name)
		}

		var relToField string
		if f.Relation != nil && len(f.Relation.ToFields) > 0 && f.Relation.ToFields[0] != "" {
			relToField = f.Relation.ToFields[0]
		}
		sf := &structFieldData{
			IRName:          f.Name,
			Attname:         att,
			GoName:          goName,
			GoType:          goType,
			BaseGoType:      baseType,
			SliceElemGoType: sliceElemGoType,
			ElemConvertFunc: elemConvFunc,
			IsNull:          f.Null,
			IsRelation:      f.Relation != nil,
			RelationToField: relToField,
			ConvertFunc:     convFunc,
			Comment:         strings.Join(commentParts, "; "),
			SwitchCases:     cases,
		}
		md.StructFields = append(md.StructFields, sf)
		rm.StructFieldsByAtt[att] = sf
		if f.Name != "" {
			rm.StructFieldsByName[f.Name] = sf
		}

		// LocalFields expression (skip inherited fields and proxy models).
		if !m.Proxy && !isInherited {
			expr, comment := buildConcreteFieldExpr(f, allByLabel, imps, hu)
			md.LocalFieldExprs = append(md.LocalFieldExprs, fieldExprData{Expr: expr, Comment: comment})
		}

		// Static / Callable defaults initialization in New<Model>().
		if f.DefaultIsCallable {
			if builtinExpr, ok := resolveBuiltinCallableDefault(f.DefaultCallableName); ok {
				(*appBuiltins)[rm.App.Label] = append((*appBuiltins)[rm.App.Label], builtinDefaultData{
					Label:     md.Label,
					FieldName: f.Name,
					FuncExpr:  builtinExpr,
				})
			}
			md.CallableInitFields = append(md.CallableInitFields, callableInitData{
				FieldName: f.Name,
				Attname:   att,
			})
		} else if f.HasDefault && f.Default != nil && f.Default.Kind != "null" {
			if initExpr, ok := renderDefaultValueExpr(f.Default, baseType, isRich, imps, hu); ok {
				if f.Null {
					initExpr = "types.Some(" + initExpr + ")"
					imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
				}
				md.StaticInitFields = append(md.StaticInitFields, staticInitData{
					GoName:   goName,
					InitExpr: initExpr,
				})
			}
		}
		if f.HasDBDefault && !f.HasDefault && !f.DefaultIsCallable {
			md.DBDefaultUnsetAttnames = append(md.DBDefaultUnsetAttnames, att)
		}

		// FieldRef handle(s).
		if f.Relation != nil {
			// Emit both relation-name FieldRef[any] (for .Rel() / model equality) and attname FieldRef[baseType].
			relRefName := allocUniqueName(usedFieldRefNames, toPascalCase(f.Name))
			md.FieldRefs = append(md.FieldRefs, fieldRefData{
				GoName: relRefName,
				GoType: "any",
				Path:   f.Name,
			})
			if att != f.Name {
				idRefName := allocUniqueName(usedFieldRefNames, toPascalCase(att))
				md.FieldRefs = append(md.FieldRefs, fieldRefData{
					GoName: idRefName,
					GoType: baseType,
					Path:   att,
				})
			}
		} else {
			refName := allocUniqueName(usedFieldRefNames, toPascalCase(f.Name))
			md.FieldRefs = append(md.FieldRefs, fieldRefData{
				GoName: refName,
				GoType: baseType,
				Path:   f.Name,
			})
		}
	}

	md.HasCustomFieldClasses = len(md.CustomFieldClasses) > 0

	// Resolve PK Go field(s).
	if md.IsCompositePK {
		var compInit []string
		compInit = append(compInit, fmt.Sprintf("%s.Normalize()", rm.MetaVar))
		for _, pkName := range m.CompositePKFields {
			if sf, ok := rm.StructFieldsByName[pkName]; ok {
				md.PKGoFields = append(md.PKGoFields, sf)
			} else if sf, ok := rm.StructFieldsByAtt[pkName]; ok {
				md.PKGoFields = append(md.PKGoFields, sf)
			}
			compInit = append(compInit, fmt.Sprintf("if f, err := %s.GetField(%q); err == nil { %s.CompositePKFields = append(%s.CompositePKFields, f) }", rm.MetaVar, pkName, rm.MetaVar, rm.MetaVar))
		}
		if len(md.PKGoFields) != len(m.CompositePKFields) {
			md.IsCompositePK = false
			md.PKGoFields = nil
		} else {
			(*appWiring)[rm.App.Label] = append((*appWiring)[rm.App.Label],
				fmt.Sprintf("%s.CompositePKFields = nil", rm.MetaVar),
			)
			(*appWiring)[rm.App.Label] = append((*appWiring)[rm.App.Label], compInit...)
			(*appWiring)[rm.App.Label] = append((*appWiring)[rm.App.Label],
				fmt.Sprintf("%s.Normalize()", rm.MetaVar),
			)
		}
	}
	if !md.IsCompositePK && m.PKField != "" {
		if sf, ok := rm.StructFieldsByName[m.PKField]; ok {
			md.PKGoField = sf
		} else if sf, ok := rm.StructFieldsByAtt[m.PKField]; ok {
			md.PKGoField = sf
		}
	}

	// Indexes (Meta.indexes + legacy Meta.index_together).
	for _, idx := range m.Indexes {
		md.IndexExprs = append(md.IndexExprs, buildIndexExpr(idx))
	}
	for _, it := range m.IndexTogether {
		if len(it) > 0 {
			md.IndexExprs = append(md.IndexExprs, fmt.Sprintf("orm.Index(%s)", formatStringSlice(it)))
		}
	}

	// Constraints.
	for _, c := range m.Constraints {
		md.ConstraintExprs = append(md.ConstraintExprs, buildConstraintExpr(c))
	}

	return md
}

func buildForwardRelHelpers(
	rm *resolvedModel,
	allByLabel map[string]*resolvedModel,
	opts Options,
	imps map[string]importSpec,
) {
	m := rm.IR
	md := rm.Data
	for i := range m.Fields {
		f := &m.Fields[i]
		if !isVirtualField(f) && !f.Null && (f.InternalType == "DateField" || f.InternalType == "DateTimeField") {
			pascal := toPascalCase(f.Name)
			nextMethod := allocUniqueMemberName(rm.UsedMemberNames, "GetNextBy"+pascal)
			prevMethod := allocUniqueMemberName(rm.UsedMemberNames, "GetPreviousBy"+pascal)
			md.DateNavHelpers = append(md.DateNavHelpers, dateNavHelperData{
				FieldName:      f.Name,
				NextMethod:     nextMethod,
				PreviousMethod: prevMethod,
			})
		}
		if f.Relation == nil || isVirtualField(f) {
			continue
		}
		if f.Relation.Kind == "m2m" {
			methodName := allocUniqueMemberName(rm.UsedMemberNames, toPascalCase(f.Name))
			md.M2MHelpers = append(md.M2MHelpers, m2mHelperData{
				FieldName:  f.Name,
				MethodName: methodName,
			})
			continue
		}

		// ForeignKey or OneToOneField
		targetKey := strings.ToLower(f.Relation.TargetApp + "." + f.Relation.TargetModel)
		targetRM, ok := allByLabel[targetKey]
		if !ok {
			continue
		}
		// Ensure cross-app visibility is valid in multi-package mode.
		if !opts.SinglePackage && targetRM.PkgName != rm.PkgName && targetRM.ImportPath == "" {
			continue
		}

		att := f.Attname
		if att == "" {
			att = f.Name
		}
		idSF, ok := rm.StructFieldsByAtt[att]
		if !ok {
			continue
		}

		// Determine target field on target model.
		toField := ""
		if len(f.Relation.ToFields) > 0 && f.Relation.ToFields[0] != "" {
			toField = f.Relation.ToFields[0]
		} else if targetRM.IR.PKField != "" {
			toField = targetRM.IR.PKField
		}
		targetSF := targetRM.StructFieldsByName[toField]
		if targetSF == nil {
			targetSF = targetRM.StructFieldsByAtt[toField]
		}
		if targetSF == nil && targetRM.Data.PKGoField != nil {
			targetSF = targetRM.Data.PKGoField
		}
		if targetSF == nil {
			continue
		}

		// Type mismatch safety guard (e.g., if target field is nullable and FK isn't).
		if targetSF.IsNull && !idSF.IsNull {
			continue
		}
		if idSF.BaseGoType != targetSF.BaseGoType {
			continue
		}

		targetType := modelTypeRef(rm, targetRM, opts, imps)
		targetMeta := modelMetaRef(rm, targetRM, opts, imps)

		baseMethod := toPascalCase(f.Name)
		getMethod := allocUniqueMemberName(rm.UsedMemberNames, baseMethod)
		setMethod := allocUniqueMemberName(rm.UsedMemberNames, "Set"+baseMethod)
		cachedMethod := allocUniqueMemberName(rm.UsedMemberNames, "Cached"+baseMethod)

		lookupKey := "pk"
		if len(f.Relation.ToFields) > 0 && f.Relation.ToFields[0] != "" {
			lookupKey = f.Relation.ToFields[0]
		}

		isO2O := f.Relation.Kind == "o2o"
		var revAccessor string
		if isO2O && !strings.HasSuffix(f.Relation.RelatedName, "+") {
			revAccessor = f.Relation.RelatedName
			if revAccessor == "" {
				if targetRM.IR.DefaultRelatedName != "" {
					r := strings.NewReplacer(
						"%(app_label)s", m.AppLabel,
						"%(class)s", m.ModelName,
					)
					revAccessor = r.Replace(targetRM.IR.DefaultRelatedName)
				} else {
					revAccessor = m.ModelName
				}
			}
		}

		var syncedPKFields []parentLinkSyncField
		if f.Relation.ParentLink {
			seenSync := map[string]bool{idSF.GoName: true}
			curRM := targetRM
			curSF := targetSF
			for curRM != nil && curSF != nil {
				if childSF, ok := rm.StructFieldsByAtt[curSF.Attname]; ok && !seenSync[childSF.GoName] && childSF.BaseGoType == idSF.BaseGoType && childSF.IsNull == idSF.IsNull {
					seenSync[childSF.GoName] = true
					syncedPKFields = append(syncedPKFields, parentLinkSyncField{
						GoName:     childSF.GoName,
						BaseGoType: childSF.BaseGoType,
						IsNull:     childSF.IsNull,
					})
				}
				var curIRField *ir.FieldIR
				for j := range curRM.IR.Fields {
					if curRM.IR.Fields[j].Name == curSF.IRName || curRM.IR.Fields[j].Attname == curSF.Attname {
						curIRField = &curRM.IR.Fields[j]
						break
					}
				}
				if curIRField == nil || curIRField.Relation == nil || !curIRField.Relation.ParentLink {
					break
				}
				nextKey := strings.ToLower(curIRField.Relation.TargetApp + "." + curIRField.Relation.TargetModel)
				nextRM, ok := allByLabel[nextKey]
				if !ok || nextRM == curRM {
					break
				}
				nextToField := ""
				if len(curIRField.Relation.ToFields) > 0 && curIRField.Relation.ToFields[0] != "" {
					nextToField = curIRField.Relation.ToFields[0]
				} else if nextRM.IR.PKField != "" {
					nextToField = nextRM.IR.PKField
				}
				nextSF := nextRM.StructFieldsByName[nextToField]
				if nextSF == nil {
					nextSF = nextRM.StructFieldsByAtt[nextToField]
				}
				if nextSF == nil {
					nextSF = nextRM.Data.PKGoField
				}
				curRM = nextRM
				curSF = nextSF
			}
		}

		md.FKHelpers = append(md.FKHelpers, fkHelperData{
			FieldName:         f.Name,
			Attname:           att,
			CachedMethod:      cachedMethod,
			SetMethod:         setMethod,
			GetMethod:         getMethod,
			TargetType:        targetType,
			TargetMetaExpr:    targetMeta,
			TargetFieldGoName: targetSF.GoName,
			TargetIsNull:      targetSF.IsNull,
			IDFieldGoName:     idSF.GoName,
			IDBaseGoType:      idSF.BaseGoType,
			IDIsNull:          idSF.IsNull,
			ToFieldName:       lookupKey,
			IsO2O:             isO2O,
			ReverseAccessor:   revAccessor,
			SyncedPKFields:    syncedPKFields,
		})
	}
}

func buildReverseRelHelpers(
	srcRM *resolvedModel,
	allByLabel map[string]*resolvedModel,
	opts Options,
	appImports map[string]map[string]importSpec,
) {
	m := srcRM.IR
	if m.Abstract || m.Proxy || m.AutoCreated {
		return
	}
	for i := range m.Fields {
		f := &m.Fields[i]
		if f.Relation == nil || isVirtualField(f) {
			continue
		}
		if isInheritedField(srcRM, f) {
			continue
		}
		rel := f.Relation
		targetKey := strings.ToLower(rel.TargetApp + "." + rel.TargetModel)
		targetRM, ok := allByLabel[targetKey]
		if !ok {
			continue
		}
		if m.OrderWithRespectTo != "" && f.Name == m.OrderWithRespectTo && (opts.SinglePackage || srcRM.PkgName == targetRM.PkgName) {
			getMethod := allocUniqueMemberName(targetRM.UsedMemberNames, "Get"+toPascalCase(m.ModelName)+"Order")
			setMethod := allocUniqueMemberName(targetRM.UsedMemberNames, "Set"+toPascalCase(m.ModelName)+"Order")
			targetRM.Data.RevOrderWrtHelpers = append(targetRM.Data.RevOrderWrtHelpers, revOrderWrtHelperData{
				GetMethod:       getMethod,
				SetMethod:       setMethod,
				OrderedMetaExpr: srcRM.MetaVar,
			})
		}
		if strings.HasSuffix(rel.RelatedName, "+") {
			continue
		}
		if rel.Kind == "m2m" && srcRM == targetRM && rel.Symmetrical {
			continue
		}

		accessor := rel.RelatedName
		if accessor == "" {
			if targetRM.IR.DefaultRelatedName != "" {
				r := strings.NewReplacer(
					"%(app_label)s", m.AppLabel,
					"%(class)s", m.ModelName,
				)
				accessor = r.Replace(targetRM.IR.DefaultRelatedName)
			} else if rel.Kind == "o2o" {
				accessor = m.ModelName
			} else {
				accessor = m.ModelName + "_set"
			}
		}

		switch rel.Kind {
		case "fk":
			methodName := allocUniqueMemberName(targetRM.UsedMemberNames, toPascalCase(accessor))
			targetRM.Data.RevFKHelpers = append(targetRM.Data.RevFKHelpers, revManagerHelperData{
				AccessorName: accessor,
				MethodName:   methodName,
			})
		case "m2m":
			methodName := allocUniqueMemberName(targetRM.UsedMemberNames, toPascalCase(accessor))
			targetRM.Data.RevM2MHelpers = append(targetRM.Data.RevM2MHelpers, revManagerHelperData{
				AccessorName: accessor,
				MethodName:   methodName,
			})
		case "o2o":
			// Only emit reverse O2O typed getter if target package can reference source package without cycle.
			if !opts.SinglePackage && srcRM.PkgName != targetRM.PkgName {
				// In multi-package mode, source already imports target if it has FKHelper; target importing source would cycle!
				continue
			}
			toField := targetRM.IR.PKField
			if len(rel.ToFields) > 0 && rel.ToFields[0] != "" {
				toField = rel.ToFields[0]
			}
			targetSF := targetRM.StructFieldsByName[toField]
			if targetSF == nil {
				targetSF = targetRM.StructFieldsByAtt[toField]
			}
			if targetSF == nil {
				targetSF = targetRM.Data.PKGoField
			}
			if targetSF == nil {
				continue
			}
			imps := appImports[targetRM.App.Label]
			imps["errors"] = importSpec{Path: "errors"}
			srcType := modelTypeRef(targetRM, srcRM, opts, imps)
			srcMeta := modelMetaRef(targetRM, srcRM, opts, imps)
			basePascal := toPascalCase(accessor)
			methodName := allocUniqueMemberName(targetRM.UsedMemberNames, basePascal)
			setMethod := allocUniqueMemberName(targetRM.UsedMemberNames, "Set"+basePascal)
			cachedMethod := allocUniqueMemberName(targetRM.UsedMemberNames, "Cached"+basePascal)
			var srcSetMethod string
			for _, fh := range srcRM.Data.FKHelpers {
				if fh.FieldName == f.Name {
					srcSetMethod = fh.SetMethod
					break
				}
			}
			var targetIsAuto bool
			if tfIR, found := targetRM.IR.FindField(toField); found {
				targetIsAuto = (tfIR.AutoCreated || strings.HasSuffix(tfIR.InternalType, "AutoField")) && targetSF.BaseGoType == "int64"
			}
			targetRM.Data.RevO2OHelpers = append(targetRM.Data.RevO2OHelpers, revO2OHelperData{
				AccessorName:      accessor,
				MethodName:        methodName,
				CachedMethod:      cachedMethod,
				SetMethod:         setMethod,
				SourceType:        srcType,
				SourceMetaExpr:    srcMeta,
				SourceObjectName:  srcRM.IR.ObjectName,
				SourceSetMethod:   srcSetMethod,
				FKFieldName:       f.Name,
				TargetFieldGoName: targetSF.GoName,
				TargetBaseGoType:  targetSF.BaseGoType,
				TargetIsNull:      targetSF.IsNull,
				TargetIsAutoField: targetIsAuto,
			})
		}
	}
}

func collectAncestorFields(rm *resolvedModel, allByLabel map[string]*resolvedModel, out map[string]struct{}, visited map[string]bool) {
	label := strings.ToLower(rm.IR.AppLabel + "." + rm.IR.ModelName)
	if visited[label] {
		return
	}
	visited[label] = true
	for parentLabel := range rm.IR.Parents {
		pRM, ok := allByLabel[strings.ToLower(parentLabel)]
		if !ok {
			continue
		}
		for i := range pRM.IR.Fields {
			out[pRM.IR.Fields[i].Name] = struct{}{}
		}
		collectAncestorFields(pRM, allByLabel, out, visited)
	}
}

func isInheritedField(rm *resolvedModel, f *ir.FieldIR) bool {
	if f.Relation != nil && f.Relation.ParentLink {
		// Direct parent links belong to this model; ancestor parent links are inherited.
		for _, linkName := range rm.IR.Parents {
			if linkName == f.Name {
				return false
			}
		}
	}
	_, ok := rm.AncestorFields[f.Name]
	return ok
}

func modelTypeRef(from, target *resolvedModel, opts Options, imps map[string]importSpec) string {
	if opts.SinglePackage || from.PkgName == target.PkgName {
		return target.StructName
	}
	alias := allocPkgAlias(target.PkgName, target.ImportPath, imps)
	return alias + "." + target.StructName
}

func modelMetaRef(from, target *resolvedModel, opts Options, imps map[string]importSpec) string {
	if opts.SinglePackage || from.PkgName == target.PkgName {
		return target.MetaVar
	}
	alias := allocPkgAlias(target.PkgName, target.ImportPath, imps)
	return alias + "." + target.MetaVar
}

var reservedImportAliases = map[string]bool{
	"context": true, "fmt": true, "strconv": true, "strings": true,
	"time": true, "json": true, "base64": true,
	"conn": true, "dberr": true, "types": true, "orm": true,
}

func allocPkgAlias(pkgName, importPath string, imps map[string]importSpec) string {
	if existing, ok := imps[importPath]; ok {
		if existing.Alias != "" {
			return existing.Alias
		}
		return filepath.Base(importPath)
	}
	base := filepath.Base(importPath)
	alias := pkgName
	if reservedImportAliases[alias] {
		alias = "app_" + alias
	}
	if alias != base {
		imps[importPath] = importSpec{Alias: alias, Path: importPath}
		return alias
	}
	imps[importPath] = importSpec{Path: importPath}
	return base
}

// --- Field Type & Constructor Resolution ---

func isVirtualField(f *ir.FieldIR) bool {
	if f == nil {
		return true
	}
	if f.Virtual || f.InternalType == "CompositePrimaryKey" || f.InternalType == "GenericForeignKey" {
		return true
	}
	if f.Relation != nil && f.Relation.Kind == "generic_relation" {
		return true
	}
	if f.FieldClass == "django.contrib.contenttypes.fields.GenericRelation" {
		return true
	}
	return false
}

func isArrayField(f *ir.FieldIR) bool {
	if f == nil || f.BaseField == nil {
		return false
	}
	if f.InternalType == "ArrayField" {
		return true
	}
	return strings.HasPrefix(f.GoTypeHint, "[]") && f.GoTypeHint != "[]byte"
}

func resolveFieldBaseType(f *ir.FieldIR, allByLabel map[string]*resolvedModel) (baseType, convFunc string, isRich bool) {
	if isArrayField(f) {
		elemBase, _, _ := resolveFieldBaseType(f.BaseField, allByLabel)
		return "[]" + elemBase, "", false
	}
	if f.Relation != nil && (f.Relation.Kind == "fk" || f.Relation.Kind == "o2o") {
		targetKey := strings.ToLower(f.Relation.TargetApp + "." + f.Relation.TargetModel)
		if targetRM, ok := allByLabel[targetKey]; ok {
			var tf *ir.FieldIR
			if len(f.Relation.ToFields) > 0 && f.Relation.ToFields[0] != "" {
				tf, _ = targetRM.IR.FindField(f.Relation.ToFields[0])
			}
			if tf == nil && targetRM.IR.PKField != "" {
				tf, _ = targetRM.IR.FindField(targetRM.IR.PKField)
			}
			if tf != nil && tf != f {
				return resolveFieldBaseType(tf, allByLabel)
			}
		}
		if f.GoTypeHint != "" {
			return resolveGoTypeHint(f.GoTypeHint)
		}
		return "int64", "_dgoToInt64", false
	}

	switch f.InternalType {
	case "AutoField", "BigAutoField", "SmallAutoField",
		"IntegerField", "BigIntegerField", "SmallIntegerField",
		"PositiveIntegerField", "PositiveBigIntegerField", "PositiveSmallIntegerField":
		return "int64", "_dgoToInt64", false
	case "FloatField":
		return "float64", "_dgoToFloat64", false
	case "DecimalField":
		return "types.Decimal", "_dgoToDecimal", true
	case "BooleanField":
		return "bool", "_dgoToBool", false
	case "CharField", "TextField", "SlugField", "EmailField", "URLField",
		"FileField", "FilePathField", "GenericIPAddressField":
		return "string", "_dgoToString", false
	case "UUIDField":
		return "types.UUID", "_dgoToUUID", true
	case "DateField":
		return "types.Date", "_dgoToDate", true
	case "DateTimeField":
		return "time.Time", "_dgoToDateTime", false
	case "TimeField":
		return "types.Time", "_dgoToTime", true
	case "DurationField":
		return "types.Duration", "_dgoToDuration", true
	case "BinaryField":
		return "[]byte", "_dgoToBytes", false
	case "JSONField":
		return "any", "", false
	case "GeneratedField":
		if f.GoTypeHint != "" {
			return resolveGoTypeHint(f.GoTypeHint)
		}
		return "any", "", false
	default:
		if f.GoTypeHint != "" {
			return resolveGoTypeHint(f.GoTypeHint)
		}
		return "string", "_dgoToString", false
	}
}

func resolveGoTypeHint(hint string) (baseType, convFunc string, isRich bool) {
	switch hint {
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64":
		return "int64", "_dgoToInt64", false
	case "float32", "float64":
		return "float64", "_dgoToFloat64", false
	case "decimal.Decimal":
		return "types.Decimal", "_dgoToDecimal", true
	case "bool":
		return "bool", "_dgoToBool", false
	case "string":
		return "string", "_dgoToString", false
	case "uuid.UUID":
		return "types.UUID", "_dgoToUUID", true
	case "time.Time":
		return "time.Time", "_dgoToDateTime", false
	case "time.Duration":
		return "types.Duration", "_dgoToDuration", true
	case "[]byte":
		return "[]byte", "_dgoToBytes", false
	case "json.RawMessage", "any":
		return "any", "", false
	default:
		return "any", "", false
	}
}

func markTypeImportsAndHelpers(baseType string, isNull bool, convFunc string, imps map[string]importSpec, hu *helperUsage) {
	if isNull || strings.HasPrefix(baseType, "types.") {
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
	}
	if baseType == "time.Time" {
		imps["time"] = importSpec{Path: "time"}
	}
	switch convFunc {
	case "_dgoToInt64":
		hu.convInt64 = true
	case "_dgoToFloat64":
		hu.convFloat64 = true
	case "_dgoToBool":
		hu.convBool = true
	case "_dgoToString":
		hu.convString = true
	case "_dgoToBytes":
		hu.convBytes = true
	case "_dgoToDate":
		hu.convDate = true
	case "_dgoToDateTime":
		hu.convDateTime = true
	case "_dgoToTime":
		hu.convTime = true
	case "_dgoToDuration":
		hu.convDuration = true
	case "_dgoToDecimal":
		hu.convDecimal = true
	case "_dgoToUUID":
		hu.convUUID = true
	}
}

func buildConcreteFieldExpr(
	f *ir.FieldIR,
	allByLabel map[string]*resolvedModel,
	imps map[string]importSpec,
	hu *helperUsage,
) (string, string) {
	var comment string
	if isCustomFieldClass(f.FieldClass) {
		comment = "FieldClass: " + f.FieldClass
	}

	if f.Relation != nil {
		return buildRelFieldExpr(f, allByLabel, imps, hu), comment
	}

	if isArrayField(f) {
		baseExpr, _ := buildConcreteFieldExpr(f.BaseField, allByLabel, imps, hu)
		fieldOpts := buildFieldOptions(f, false, allByLabel, imps, hu)
		if f.ArraySize != nil && *f.ArraySize > 0 {
			fieldOpts = append(fieldOpts, fmt.Sprintf("orm.WithArraySize(%d)", *f.ArraySize))
		}
		optSuffix := ""
		if len(fieldOpts) > 0 {
			optSuffix = ", " + strings.Join(fieldOpts, ", ")
		}
		return fmt.Sprintf("orm.NewArrayField(%q, %s%s)", f.Name, baseExpr, optSuffix), comment
	}

	fieldOpts := buildFieldOptions(f, false, allByLabel, imps, hu)
	optSuffix := ""
	if len(fieldOpts) > 0 {
		optSuffix = ", " + strings.Join(fieldOpts, ", ")
	}

	if f.Generated || f.InternalType == "GeneratedField" {
		outField := buildOutputFieldForGenerated(f)
		persist := "false"
		if f.GeneratedPersist {
			persist = "true"
		}
		expr := fmt.Sprintf("orm.NewGeneratedField(%q, orm.NewRawSQL(%q, nil), %s, %s%s)", f.Name, f.GeneratedSQL, outField, persist, optSuffix)
		return expr, comment
	}

	ctor := scalarConstructorForInternalType(f.InternalType, f.GoTypeHint)
	if ctor == "orm.NewDecimalField" {
		maxDigits := 10
		decPlaces := 2
		if f.MaxDigits != nil {
			maxDigits = *f.MaxDigits
		}
		if f.DecimalPlaces != nil {
			decPlaces = *f.DecimalPlaces
		}
		return fmt.Sprintf("orm.NewDecimalField(%q, %d, %d%s)", f.Name, maxDigits, decPlaces, optSuffix), comment
	}
	return fmt.Sprintf("%s(%q%s)", ctor, f.Name, optSuffix), comment
}

func scalarConstructorForInternalType(internalType, goTypeHint string) string {
	switch internalType {
	case "AutoField":
		return "orm.NewAutoField"
	case "BigAutoField":
		return "orm.NewBigAutoField"
	case "SmallAutoField":
		return "orm.NewSmallAutoField"
	case "IntegerField":
		return "orm.NewIntegerField"
	case "BigIntegerField":
		return "orm.NewBigIntegerField"
	case "SmallIntegerField":
		return "orm.NewSmallIntegerField"
	case "PositiveIntegerField":
		return "orm.NewPositiveIntegerField"
	case "PositiveBigIntegerField":
		return "orm.NewPositiveBigIntegerField"
	case "PositiveSmallIntegerField":
		return "orm.NewPositiveSmallIntegerField"
	case "FloatField":
		return "orm.NewFloatField"
	case "DecimalField":
		return "orm.NewDecimalField"
	case "BooleanField":
		return "orm.NewBooleanField"
	case "CharField":
		return "orm.NewCharField"
	case "TextField":
		return "orm.NewTextField"
	case "SlugField":
		return "orm.NewSlugField"
	case "EmailField":
		return "orm.NewEmailField"
	case "URLField":
		return "orm.NewURLField"
	case "FileField":
		return "orm.NewFileField"
	case "FilePathField":
		return "orm.NewFilePathField"
	case "GenericIPAddressField":
		return "orm.NewGenericIPAddressField"
	case "UUIDField":
		return "orm.NewUUIDField"
	case "DateField":
		return "orm.NewDateField"
	case "DateTimeField":
		return "orm.NewDateTimeField"
	case "TimeField":
		return "orm.NewTimeField"
	case "DurationField":
		return "orm.NewDurationField"
	case "BinaryField":
		return "orm.NewBinaryField"
	case "JSONField":
		return "orm.NewJSONField"
	default:
		switch goTypeHint {
		case "int32", "int64", "int16":
			return "orm.NewBigIntegerField"
		case "float64", "float32":
			return "orm.NewFloatField"
		case "decimal.Decimal":
			return "orm.NewDecimalField"
		case "bool":
			return "orm.NewBooleanField"
		case "uuid.UUID":
			return "orm.NewUUIDField"
		case "time.Time":
			return "orm.NewDateTimeField"
		case "time.Duration":
			return "orm.NewDurationField"
		case "[]byte":
			return "orm.NewBinaryField"
		case "json.RawMessage":
			return "orm.NewJSONField"
		default:
			return "orm.NewTextField"
		}
	}
}

func buildOutputFieldForGenerated(f *ir.FieldIR) string {
	switch f.GoTypeHint {
	case "int32", "int64", "int16":
		return `orm.NewBigIntegerField("")`
	case "float64", "float32":
		return `orm.NewFloatField("")`
	case "decimal.Decimal":
		md, dp := 10, 2
		if f.MaxDigits != nil {
			md = *f.MaxDigits
		}
		if f.DecimalPlaces != nil {
			dp = *f.DecimalPlaces
		}
		return fmt.Sprintf(`orm.NewDecimalField("", %d, %d)`, md, dp)
	case "bool":
		return `orm.NewBooleanField("")`
	case "uuid.UUID":
		return `orm.NewUUIDField("")`
	case "time.Time":
		return `orm.NewDateTimeField("")`
	case "time.Duration":
		return `orm.NewDurationField("")`
	case "[]byte":
		return `orm.NewBinaryField("")`
	case "json.RawMessage":
		return `orm.NewJSONField("")`
	default:
		return `orm.NewTextField("")`
	}
}

func buildFieldOptions(f *ir.FieldIR, isRelation bool, allByLabel map[string]*resolvedModel, imps map[string]importSpec, hu *helperUsage) []string {
	var opts []string
	if f.Attname != "" && f.Attname != f.Name && (!isRelation || f.Attname != f.Name+"_id") {
		opts = append(opts, fmt.Sprintf("orm.WithAttname(%q)", f.Attname))
	}
	if f.Column != "" && f.Column != f.Attname {
		opts = append(opts, fmt.Sprintf("orm.WithColumn(%q)", f.Column))
	}
	if f.PrimaryKey {
		opts = append(opts, "orm.WithPrimaryKey()")
	}
	if f.AutoCreated {
		opts = append(opts, "orm.WithAutoCreated()")
	}
	if f.Null {
		opts = append(opts, "orm.WithNull()")
	}
	if f.Blank {
		opts = append(opts, "orm.WithBlank()")
	}
	if f.Unique && (!isRelation || f.Relation.Kind != "o2o") {
		opts = append(opts, "orm.WithUnique()")
	}
	if !isRelation && f.DBIndex {
		opts = append(opts, "orm.WithDBIndex()")
	} else if isRelation && f.Relation.Kind == "fk" && !f.DBIndex {
		opts = append(opts, "func(bf *orm.BaseField) { bf.DBIndex = false }")
	} else if isRelation && f.Relation.Kind == "o2o" && f.DBIndex {
		opts = append(opts, "orm.WithDBIndex()")
	}
	if !f.Editable && !f.AutoNow && !f.AutoNowAdd && !f.Generated && f.InternalType != "BinaryField" {
		opts = append(opts, "orm.WithEditable(false)")
	}
	if f.MaxLength != nil && *f.MaxLength > 0 && f.InternalType != "UUIDField" {
		opts = append(opts, fmt.Sprintf("orm.WithMaxLength(%d)", *f.MaxLength))
	}
	if f.AutoNow {
		opts = append(opts, "orm.WithAutoNow()")
	}
	if f.AutoNowAdd {
		opts = append(opts, "orm.WithAutoNowAdd()")
	}
	if f.HasDefault && f.DefaultIsCallable {
		if builtinExpr, ok := resolveBuiltinCallableDefault(f.DefaultCallableName); ok {
			if strings.Contains(builtinExpr, "types.") {
				imps["github.com/jmorton/go-django-orm/db/types"] = importSpec{Path: "github.com/jmorton/go-django-orm/db/types"}
			}
			if strings.Contains(builtinExpr, "time.") {
				imps["time"] = importSpec{Path: "time"}
			}
			opts = append(opts, fmt.Sprintf("orm.WithDefaultFunc(%s)", builtinExpr))
		} else {
			opts = append(opts, "func(bf *orm.BaseField) { bf.HasDefaultVal = true }")
		}
	}
	if f.HasDefault && !f.DefaultIsCallable && f.Default != nil {
		if f.Default.Kind == "null" {
			opts = append(opts, "orm.WithDefault(nil)")
		} else {
			baseType, _, isRich := resolveFieldBaseType(f, allByLabel)
			if defExpr, ok := renderDefaultValueExpr(f.Default, baseType, isRich, imps, hu); ok {
				opts = append(opts, fmt.Sprintf("orm.WithDefault(%s)", defExpr))
			}
		}
	}
	if f.HasDBDefault {
		opts = append(opts, fmt.Sprintf("orm.WithDBDefault(%q)", f.DBDefaultSQL))
	}
	if f.DBCollation != "" {
		opts = append(opts, fmt.Sprintf("orm.WithCollation(%q)", f.DBCollation))
	}
	if f.DBComment != "" {
		opts = append(opts, fmt.Sprintf("orm.WithComment(%q)", f.DBComment))
	}
	if len(f.Choices) > 0 {
		var cs []string
		for _, c := range f.Choices {
			valExpr := renderAnyLiteral(c.Value)
			if c.Group != "" {
				cs = append(cs, fmt.Sprintf("orm.Choice{Value: %s, Label: %q, Group: %q}", valExpr, c.Label, c.Group))
			} else {
				cs = append(cs, fmt.Sprintf("orm.Choice{Value: %s, Label: %q}", valExpr, c.Label))
			}
		}
		opts = append(opts, fmt.Sprintf("orm.WithChoices(%s)", strings.Join(cs, ", ")))
	}
	return opts
}

func buildRelFieldExpr(
	f *ir.FieldIR,
	allByLabel map[string]*resolvedModel,
	imps map[string]importSpec,
	hu *helperUsage,
) string {
	rel := f.Relation
	targetLabel := resolveTargetLabel(rel.TargetApp, rel.TargetModel, allByLabel)
	ctor := "orm.NewForeignKey"
	if rel.Kind == "o2o" {
		ctor = "orm.NewOneToOneField"
	}

	var relOpts []string
	if len(rel.ToFields) > 0 && rel.ToFields[0] != "" {
		relOpts = append(relOpts, fmt.Sprintf("orm.WithToField(%q)", rel.ToFields[0]))
	}
	if rel.OnDelete != "" {
		relOpts = append(relOpts, buildOnDeleteOption(rel.OnDelete, imps))
	}
	if rel.RelatedName != "" {
		relOpts = append(relOpts, fmt.Sprintf("orm.WithRelatedName(%q)", rel.RelatedName))
	}
	if rel.RelatedQueryName != "" {
		relOpts = append(relOpts, fmt.Sprintf("orm.WithRelatedQueryName(%q)", rel.RelatedQueryName))
	}
	if !rel.DBConstraint {
		relOpts = append(relOpts, "orm.WithDBConstraint(false)")
	}
	if rel.ParentLink {
		relOpts = append(relOpts, "orm.WithParentLink()")
	}

	for _, fo := range buildFieldOptions(f, true, allByLabel, imps, hu) {
		relOpts = append(relOpts, fmt.Sprintf("orm.WithRelFieldOption(%s)", fo))
	}

	if len(relOpts) == 0 {
		return fmt.Sprintf("%s(%q, %q)", ctor, f.Name, targetLabel)
	}
	return fmt.Sprintf("%s(%q, %q, %s)", ctor, f.Name, targetLabel, strings.Join(relOpts, ", "))
}

func buildForeignObjectExpr(
	f *ir.FieldIR,
	allByLabel map[string]*resolvedModel,
	imps map[string]importSpec,
	hu *helperUsage,
) (string, string) {
	var comment string
	if isCustomFieldClass(f.FieldClass) {
		comment = "FieldClass: " + f.FieldClass
	}
	rel := f.Relation
	targetLabel := resolveTargetLabel(rel.TargetApp, rel.TargetModel, allByLabel)
	fromLit := formatStringSlice(rel.FromFields)
	toLit := formatStringSlice(rel.ToFields)

	var relOpts []string
	if rel.OnDelete != "" {
		relOpts = append(relOpts, buildOnDeleteOption(rel.OnDelete, imps))
	}
	if rel.RelatedName != "" {
		relOpts = append(relOpts, fmt.Sprintf("orm.WithRelatedName(%q)", rel.RelatedName))
	}
	if rel.RelatedQueryName != "" {
		relOpts = append(relOpts, fmt.Sprintf("orm.WithRelatedQueryName(%q)", rel.RelatedQueryName))
	}
	if !rel.DBConstraint {
		relOpts = append(relOpts, "orm.WithDBConstraint(false)")
	}
	for _, fo := range buildFieldOptions(f, true, allByLabel, imps, hu) {
		relOpts = append(relOpts, fmt.Sprintf("orm.WithRelFieldOption(%s)", fo))
	}
	if len(relOpts) == 0 {
		return fmt.Sprintf("orm.NewForeignObject(%q, %q, %s, %s)", f.Name, targetLabel, fromLit, toLit), comment
	}
	return fmt.Sprintf("orm.NewForeignObject(%q, %q, %s, %s, %s)", f.Name, targetLabel, fromLit, toLit, strings.Join(relOpts, ", ")), comment
}

func buildM2MFieldExpr(
	f *ir.FieldIR,
	allByLabel map[string]*resolvedModel,
	imps map[string]importSpec,
) (string, string) {
	var comment string
	if isCustomFieldClass(f.FieldClass) {
		comment = "FieldClass: " + f.FieldClass
	}
	rel := f.Relation
	targetLabel := resolveTargetLabel(rel.TargetApp, rel.TargetModel, allByLabel)

	var relOpts []string
	if rel.RelatedName != "" {
		relOpts = append(relOpts, fmt.Sprintf("orm.WithRelatedName(%q)", rel.RelatedName))
	}
	if rel.RelatedQueryName != "" {
		relOpts = append(relOpts, fmt.Sprintf("orm.WithRelatedQueryName(%q)", rel.RelatedQueryName))
	}
	if !rel.DBConstraint {
		relOpts = append(relOpts, "orm.WithDBConstraint(false)")
	}
	if rel.ThroughApp != "" && rel.ThroughModel != "" {
		throughKey := strings.ToLower(rel.ThroughApp + "." + rel.ThroughModel)
		if _, exists := allByLabel[throughKey]; exists {
			throughLabel := resolveTargetLabel(rel.ThroughApp, rel.ThroughModel, allByLabel)
			relOpts = append(relOpts, fmt.Sprintf("orm.WithThrough(%q)", throughLabel))
		}
	}
	if len(rel.ThroughFields) == 2 {
		relOpts = append(relOpts, fmt.Sprintf("orm.WithThroughFields(%q, %q)", rel.ThroughFields[0], rel.ThroughFields[1]))
	}
	relOpts = append(relOpts, fmt.Sprintf("orm.WithSymmetrical(%t)", rel.Symmetrical))
	_ = imps

	return fmt.Sprintf("orm.NewManyToManyField(%q, %q, %s)", f.Name, targetLabel, strings.Join(relOpts, ", ")), comment
}

func resolveTargetLabel(app, model string, allByLabel map[string]*resolvedModel) string {
	key := strings.ToLower(app + "." + model)
	if rm, ok := allByLabel[key]; ok {
		return rm.IR.AppLabel + "." + rm.IR.ObjectName
	}
	return app + "." + model
}

func buildOnDeleteOption(od string, imps map[string]importSpec) string {
	switch od {
	case "CASCADE", "PROTECT", "RESTRICT", "SET_NULL", "SET_DEFAULT", "DO_NOTHING":
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		return "orm.WithOnDelete(types." + od + ")"
	default:
		if strings.HasPrefix(od, "SET(") && strings.HasSuffix(od, ")") {
			inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(od, "SET("), ")"))
			if inner == "None" || inner == "" {
				return "orm.WithOnDeleteSet(nil)"
			}
			if iv, err := strconv.ParseInt(inner, 10, 64); err == nil {
				return fmt.Sprintf("orm.WithOnDeleteSet(int64(%d))", iv)
			}
			if _, err := strconv.ParseFloat(inner, 64); err == nil {
				return fmt.Sprintf("orm.WithOnDeleteSet(float64(%s))", inner)
			}
			return fmt.Sprintf("orm.WithOnDeleteSet(%q)", strings.Trim(inner, "'\""))
		}
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		return "orm.WithOnDelete(types.CASCADE)"
	}
}

func buildIndexExpr(idx ir.IndexIR) string {
	var opts []string
	if idx.Name != "" {
		opts = append(opts, fmt.Sprintf("orm.WithIndexName(%q)", idx.Name))
	}
	if idx.ConditionSQL != "" {
		opts = append(opts, fmt.Sprintf("orm.WithIndexCondition(orm.Q(&orm.ExtraWhere{SQLs: []string{%q}}))", idx.ConditionSQL))
	}
	if len(idx.Include) > 0 {
		opts = append(opts, fmt.Sprintf("orm.WithIndexInclude(%s)", formatStringArgs(idx.Include)))
	}
	if len(idx.Opclasses) > 0 {
		opts = append(opts, fmt.Sprintf("orm.WithIndexOpClasses(%s)", formatStringArgs(idx.Opclasses)))
	}
	if idx.DBTablespace != "" {
		opts = append(opts, fmt.Sprintf("orm.WithIndexTablespace(%q)", idx.DBTablespace))
	}
	optSuffix := ""
	if len(opts) > 0 {
		optSuffix = ", " + strings.Join(opts, ", ")
	}
	if len(idx.Expressions) > 0 && len(idx.Fields) == 0 {
		var exprs []string
		for _, e := range idx.Expressions {
			exprs = append(exprs, fmt.Sprintf("orm.NewRawSQL(%q, nil)", e))
		}
		return fmt.Sprintf("orm.IndexExpr(%q, []orm.Expression{%s}%s)", idx.Name, strings.Join(exprs, ", "), optSuffix)
	}
	return fmt.Sprintf("orm.Index(%s%s)", formatStringSlice(idx.Fields), optSuffix)
}

func buildConstraintExpr(c ir.ConstraintIR) string {
	var opts []string
	if c.ConditionSQL != "" && c.Kind != "check" {
		opts = append(opts, fmt.Sprintf("orm.WithCondition(orm.Q(&orm.ExtraWhere{SQLs: []string{%q}}))", c.ConditionSQL))
	}
	if len(c.Include) > 0 {
		opts = append(opts, fmt.Sprintf("orm.WithInclude(%s)", formatStringArgs(c.Include)))
	}
	if len(c.Opclasses) > 0 {
		opts = append(opts, fmt.Sprintf("orm.WithOpClasses(%s)", formatStringArgs(c.Opclasses)))
	}
	if c.NullsDistinct != nil {
		opts = append(opts, fmt.Sprintf("orm.WithNullsDistinct(%t)", *c.NullsDistinct))
	}
	switch strings.ToUpper(c.Deferrable) {
	case "DEFERRED":
		opts = append(opts, "orm.WithDeferrable(orm.DeferrableDeferred)")
	case "IMMEDIATE":
		opts = append(opts, "orm.WithDeferrable(orm.DeferrableImmediate)")
	}
	if c.ViolationErrorCode != "" {
		opts = append(opts, fmt.Sprintf("orm.WithViolationErrorCode(%q)", c.ViolationErrorCode))
	}
	if c.ViolationErrorMessage != "" {
		opts = append(opts, fmt.Sprintf("orm.WithViolationErrorMessage(%q)", c.ViolationErrorMessage))
	}
	optSuffix := ""
	if len(opts) > 0 {
		optSuffix = ", " + strings.Join(opts, ", ")
	}

	switch c.Kind {
	case "unique":
		if len(c.Expressions) > 0 && len(c.Fields) == 0 {
			var exprs []string
			for _, e := range c.Expressions {
				if strings.HasPrefix(e, "F(") && strings.HasSuffix(e, ")") {
					fname := strings.Trim(e[2:len(e)-1], `"'`)
					exprs = append(exprs, fmt.Sprintf("orm.F(%q)", fname))
				} else {
					exprs = append(exprs, fmt.Sprintf("orm.NewRawSQL(%q, nil)", e))
				}
			}
			return fmt.Sprintf("orm.UniqueConstraintExpr(%q, []orm.Expression{%s}%s)", c.Name, strings.Join(exprs, ", "), optSuffix)
		}
		return fmt.Sprintf("orm.UniqueConstraint(%q, %s%s)", c.Name, formatStringSlice(c.Fields), optSuffix)
	case "check":
		return fmt.Sprintf("orm.CheckConstraintSQL(%q, %q%s)", c.Name, c.ConditionSQL, optSuffix)
	case "exclusion":
		var exs []string
		for _, e := range c.Expressions {
			exs = append(exs, fmt.Sprintf("orm.ExclusionExpression{Expr: orm.NewRawSQL(%q, nil)}", e))
		}
		return fmt.Sprintf("orm.ExclusionConstraint(%q, []orm.ExclusionExpression{%s}%s)", c.Name, strings.Join(exs, ", "), optSuffix)
	default:
		return fmt.Sprintf("orm.CheckConstraintSQL(%q, %q%s)", c.Name, c.ConditionSQL, optSuffix)
	}
}

// --- Defaults & Literals ---

func resolveBuiltinCallableDefault(name string) (string, bool) {
	switch name {
	case "uuid.uuid4":
		return "func() any { return types.NewUUID() }", true
	case "datetime.datetime.now", "django.utils.timezone.now":
		return "func() any { return time.Now().UTC() }", true
	case "datetime.date.today":
		return "func() any { return types.DateFromTime(time.Now().UTC()) }", true
	case "datetime.time.now":
		return "func() any { return types.TimeFromTime(time.Now().UTC()) }", true
	case "builtins.list":
		return "func() any { return []any{} }", true
	case "builtins.dict":
		return "func() any { return map[string]any{} }", true
	default:
		return "", false
	}
}

func renderDefaultValueExpr(d *ir.DefaultIR, baseType string, isRich bool, imps map[string]importSpec, hu *helperUsage) (string, bool) {
	if d == nil {
		return "", false
	}
	_ = isRich
	if d.Kind == "null" {
		if baseType == "any" || strings.HasPrefix(baseType, "[]") {
			return "nil", true
		}
		return "", false
	}

	// Strict target-type coercion so static defaults always match the generated Go struct field type.
	switch baseType {
	case "bool":
		if d.Kind == "bool" {
			if b, _ := d.Value.(bool); b {
				return "true", true
			}
			return "false", true
		}
		return "", false
	case "int64":
		switch d.Kind {
		case "int":
			if n, ok := asInt64(d.Value); ok {
				return fmt.Sprintf("int64(%d)", n), true
			}
		case "float":
			if f, ok := asFloat64(d.Value); ok {
				return fmt.Sprintf("int64(%d)", int64(f)), true
			}
		}
		return "", false
	case "float64":
		switch d.Kind {
		case "float":
			if d.Value == nil {
				return "", false
			}
			if f, ok := asFloat64(d.Value); ok {
				return "float64(" + strconv.FormatFloat(f, 'g', -1, 64) + ")", true
			}
		case "int":
			if n, ok := asInt64(d.Value); ok {
				return fmt.Sprintf("float64(%d)", n), true
			}
		}
		return "", false
	case "string":
		switch d.Kind {
		case "string", "repr", "decimal", "uuid", "date", "time", "datetime":
			s, _ := d.Value.(string)
			return strconv.Quote(s), true
		case "int":
			if n, ok := asInt64(d.Value); ok {
				return strconv.Quote(strconv.FormatInt(n, 10)), true
			}
		case "float":
			if f, ok := asFloat64(d.Value); ok {
				return strconv.Quote(strconv.FormatFloat(f, 'g', -1, 64)), true
			}
		case "bool":
			b, _ := d.Value.(bool)
			return strconv.Quote(strconv.FormatBool(b)), true
		case "json":
			if raw, err := json.Marshal(d.Value); err == nil {
				return strconv.Quote(string(raw)), true
			}
		}
		return "", false
	case "types.Decimal":
		var raw string
		switch d.Kind {
		case "decimal", "string":
			raw, _ = d.Value.(string)
		case "int":
			if n, ok := asInt64(d.Value); ok {
				raw = strconv.FormatInt(n, 10)
			}
		case "float":
			if f, ok := asFloat64(d.Value); ok {
				raw = strconv.FormatFloat(f, 'g', -1, 64)
			}
		}
		if raw == "" {
			return "", false
		}
		if _, err := types.ParseDecimal(raw); err != nil {
			return "", false
		}
		hu.mustDecimal = true
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		return fmt.Sprintf("_dgoMustDecimal(%q)", raw), true
	case "types.UUID":
		if d.Kind == "uuid" || d.Kind == "string" {
			s, _ := d.Value.(string)
			if _, err := types.ParseUUID(s); err == nil {
				hu.mustUUID = true
				imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
				return fmt.Sprintf("_dgoMustUUID(%q)", s), true
			}
		}
		return "", false
	case "types.Date":
		if d.Kind == "date" || d.Kind == "string" {
			s, _ := d.Value.(string)
			if _, err := types.ParseDate(s); err == nil {
				hu.mustDate = true
				imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
				return fmt.Sprintf("_dgoMustDate(%q)", s), true
			}
		}
		return "", false
	case "types.Time":
		if d.Kind == "time" || d.Kind == "string" {
			s, _ := d.Value.(string)
			if _, err := types.ParseTime(s); err == nil {
				hu.mustTime = true
				imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
				return fmt.Sprintf("_dgoMustTime(%q)", s), true
			}
		}
		return "", false
	case "time.Time":
		if d.Kind == "datetime" || d.Kind == "date" {
			s, _ := d.Value.(string)
			if s != "" {
				hu.mustDateTime = true
				imps["time"] = importSpec{Path: "time"}
				return fmt.Sprintf("_dgoMustDateTime(%q)", s), true
			}
		}
		return "", false
	case "types.Duration":
		if d.Kind == "duration" {
			if secs, ok := asFloat64(d.Value); ok {
				us := int64(secs * 1e6)
				imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
				return fmt.Sprintf("types.DurationFromMicroseconds(%d)", us), true
			}
		}
		return "", false
	case "[]byte":
		switch d.Kind {
		case "bytes":
			s, _ := d.Value.(string)
			hu.mustBase64 = true
			return fmt.Sprintf("_dgoMustBase64(%q)", s), true
		case "string":
			s, _ := d.Value.(string)
			return fmt.Sprintf("[]byte(%q)", s), true
		}
		return "", false
	}

	if strings.HasPrefix(baseType, "[]") {
		if d.Kind != "json" {
			return "", false
		}
		items, ok := d.Value.([]any)
		if !ok {
			return "", false
		}
		elemBase := strings.TrimPrefix(baseType, "[]")
		if len(items) == 0 {
			return baseType + "{}", true
		}
		elemExprs := make([]string, 0, len(items))
		for _, item := range items {
			sub := inferDefaultIRFromAny(item)
			expr, ok := renderDefaultValueExpr(sub, elemBase, false, imps, hu)
			if !ok {
				return "", false
			}
			elemExprs = append(elemExprs, expr)
		}
		return fmt.Sprintf("%s{%s}", baseType, strings.Join(elemExprs, ", ")), true
	}

	// "any" (JSONField / untyped) accepts any JSON-compatible value.
	switch d.Kind {
	case "bool":
		b, _ := d.Value.(bool)
		if b {
			return "true", true
		}
		return "false", true
	case "int":
		if n, ok := asInt64(d.Value); ok {
			return fmt.Sprintf("int64(%d)", n), true
		}
		return "", false
	case "float":
		if d.Value == nil {
			return "", false
		}
		if f, ok := asFloat64(d.Value); ok {
			return "float64(" + strconv.FormatFloat(f, 'g', -1, 64) + ")", true
		}
		return "", false
	case "string":
		s, _ := d.Value.(string)
		return strconv.Quote(s), true
	case "decimal":
		s, _ := d.Value.(string)
		if _, err := types.ParseDecimal(s); err != nil {
			return strconv.Quote(s), true
		}
		hu.mustDecimal = true
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		return fmt.Sprintf("_dgoMustDecimal(%q)", s), true
	case "uuid":
		s, _ := d.Value.(string)
		if _, err := types.ParseUUID(s); err != nil {
			return strconv.Quote(s), true
		}
		hu.mustUUID = true
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		return fmt.Sprintf("_dgoMustUUID(%q)", s), true
	case "date":
		s, _ := d.Value.(string)
		if _, err := types.ParseDate(s); err != nil {
			return strconv.Quote(s), true
		}
		hu.mustDate = true
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		return fmt.Sprintf("_dgoMustDate(%q)", s), true
	case "time":
		s, _ := d.Value.(string)
		if _, err := types.ParseTime(s); err != nil {
			return strconv.Quote(s), true
		}
		hu.mustTime = true
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		return fmt.Sprintf("_dgoMustTime(%q)", s), true
	case "datetime":
		s, _ := d.Value.(string)
		hu.mustDateTime = true
		imps["time"] = importSpec{Path: "time"}
		return fmt.Sprintf("_dgoMustDateTime(%q)", s), true
	case "duration":
		if secs, ok := asFloat64(d.Value); ok {
			us := int64(secs * 1e6)
			imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
			return fmt.Sprintf("types.DurationFromMicroseconds(%d)", us), true
		}
		return "", false
	case "bytes":
		s, _ := d.Value.(string)
		hu.mustBase64 = true
		return fmt.Sprintf("_dgoMustBase64(%q)", s), true
	case "json":
		raw, err := json.Marshal(d.Value)
		if err != nil {
			return "", false
		}
		hu.mustJSON = true
		return fmt.Sprintf("_dgoMustJSON(%q)", string(raw)), true
	default:
		return "", false
	}
}

func inferDefaultIRFromAny(v any) *ir.DefaultIR {
	switch x := v.(type) {
	case nil:
		return &ir.DefaultIR{Kind: "null", Value: nil}
	case bool:
		return &ir.DefaultIR{Kind: "bool", Value: x}
	case float64:
		if float64(int64(x)) == x {
			return &ir.DefaultIR{Kind: "int", Value: x}
		}
		return &ir.DefaultIR{Kind: "float", Value: x}
	case int64:
		return &ir.DefaultIR{Kind: "int", Value: float64(x)}
	case int:
		return &ir.DefaultIR{Kind: "int", Value: float64(x)}
	case string:
		return &ir.DefaultIR{Kind: "string", Value: x}
	default:
		return &ir.DefaultIR{Kind: "json", Value: v}
	}
}

func renderAnyLiteral(v any) string {
	switch x := v.(type) {
	case nil:
		return "nil"
	case bool:
		return strconv.FormatBool(x)
	case float64:
		if float64(int64(x)) == x {
			return fmt.Sprintf("int64(%d)", int64(x))
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	case int64:
		return fmt.Sprintf("int64(%d)", x)
	case int:
		return fmt.Sprintf("int64(%d)", x)
	case string:
		return strconv.Quote(x)
	default:
		return fmt.Sprintf("%q", fmt.Sprint(x))
	}
}

func asInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	default:
		return 0, false
	}
}

func asFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func formatStringSlice(ss []string) string {
	if len(ss) == 0 {
		return "nil"
	}
	return "[]string{" + formatStringArgs(ss) + "}"
}

func formatStringArgs(ss []string) string {
	quoted := make([]string, len(ss))
	for i, s := range ss {
		quoted[i] = strconv.Quote(s)
	}
	return strings.Join(quoted, ", ")
}

// --- Identifier Sanitization & Collision Resolution ---

var goKeywords = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true,
	"default": true, "defer": true, "else": true, "fallthrough": true, "for": true,
	"func": true, "go": true, "goto": true, "if": true, "import": true,
	"interface": true, "map": true, "package": true, "range": true, "return": true,
	"select": true, "struct": true, "switch": true, "type": true, "var": true,
}

var commonAcronyms = map[string]string{
	"id":   "ID",
	"uuid": "UUID",
	"url":  "URL",
	"uri":  "URI",
	"ip":   "IP",
	"sql":  "SQL",
	"db":   "DB",
	"api":  "API",
	"http": "HTTP",
}

func initReservedModelMembers() map[string]bool {
	return map[string]bool{
		"BaseModel":     true,
		"ModelMeta":     true,
		"State":         true,
		"GetFieldValue": true,
		"SetFieldValue": true,
		"PK":            true,
		"SetPK":         true,
		"Save":          true,
		"Delete":        true,
		"RefreshFromDB": true,
	}
}

func toPascalCase(s string) string {
	parts := splitIdentParts(s)
	if len(parts) == 0 {
		return "Field"
	}
	var b strings.Builder
	for _, p := range parts {
		if acro, ok := commonAcronyms[strings.ToLower(p)]; ok && p == strings.ToLower(p) {
			b.WriteString(acro)
			continue
		}
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	out := b.String()
	runes := []rune(out)
	if len(runes) == 0 || unicode.IsDigit(runes[0]) || !unicode.IsUpper(runes[0]) {
		out = "F" + out
	}
	return out
}

func toExportedStructName(s string) string {
	parts := splitIdentParts(s)
	if len(parts) == 0 {
		return "Model"
	}
	var b strings.Builder
	for _, p := range parts {
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		b.WriteString(string(runes))
	}
	out := b.String()
	runes := []rune(out)
	if len(runes) == 0 || unicode.IsDigit(runes[0]) || !unicode.IsUpper(runes[0]) {
		out = "M" + out
	}
	return out
}

func splitIdentParts(s string) []string {
	var parts []string
	var cur strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else if cur.Len() > 0 {
			parts = append(parts, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

func sanitizePkgName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else if r == '-' || r == '.' {
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "models"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "pkg_" + out
	}
	if goKeywords[out] {
		out += "_pkg"
	}
	return out
}

func sanitizeDirName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "app"
	}
	return out
}

func allocUniqueName(used map[string]bool, desired string) string {
	if !used[desired] {
		used[desired] = true
		return desired
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s%d", desired, i)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}

func allocUniqueMemberName(used map[string]bool, desired string) string {
	if !used[desired] {
		used[desired] = true
		return desired
	}
	cand := desired + "Field"
	if !used[cand] {
		used[cand] = true
		return cand
	}
	return allocUniqueName(used, desired)
}

func allocUniquePkgSymbol(used map[string]bool, desired string) string {
	return allocUniqueName(used, desired)
}

func isCustomFieldClass(fc string) bool {
	if fc == "" {
		return false
	}
	return !strings.HasPrefix(fc, "django.db.models.") && !strings.HasPrefix(fc, "django.contrib.")
}

// --- Module Path & Cycle Detection ---

func resolveOutImportBase(outDir, override string) string {
	if override != "" {
		return strings.TrimRight(override, "/")
	}
	absOut, err := filepath.Abs(outDir)
	if err != nil {
		return ""
	}
	dir := absOut
	for {
		modFile := filepath.Join(dir, "go.mod")
		if data, err := os.ReadFile(modFile); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "module ") {
					modPath := strings.TrimSpace(strings.TrimPrefix(line, "module "))
					rel, err := filepath.Rel(dir, absOut)
					if err != nil {
						return ""
					}
					rel = filepath.ToSlash(rel)
					if rel == "." || rel == "" {
						return modPath
					}
					return strings.TrimRight(modPath, "/") + "/" + strings.TrimLeft(rel, "/")
				}
			}
			return ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func detectImportCycle(allModels []*resolvedModel, allByLabel map[string]*resolvedModel) string {
	adj := make(map[string]map[string]bool)
	for _, rm := range allModels {
		srcApp := rm.App.Label
		if adj[srcApp] == nil {
			adj[srcApp] = make(map[string]bool)
		}
		for parentLabel := range rm.IR.Parents {
			if pRM, ok := allByLabel[strings.ToLower(parentLabel)]; ok && pRM.App.Label != srcApp {
				adj[srcApp][pRM.App.Label] = true
			}
		}
		for i := range rm.IR.Fields {
			f := &rm.IR.Fields[i]
			if f.Relation == nil || f.Relation.Kind == "m2m" {
				continue
			}
			tKey := strings.ToLower(f.Relation.TargetApp + "." + f.Relation.TargetModel)
			if tRM, ok := allByLabel[tKey]; ok && tRM.App.Label != srcApp {
				adj[srcApp][tRM.App.Label] = true
			}
		}
	}

	state := make(map[string]int) // 0=unvisited, 1=visiting, 2=done
	var path []string
	var dfs func(u string) string
	dfs = func(u string) string {
		state[u] = 1
		path = append(path, u)
		targets := make([]string, 0, len(adj[u]))
		for v := range adj[u] {
			targets = append(targets, v)
		}
		sort.Strings(targets)
		for _, v := range targets {
			if state[v] == 1 {
				return strings.Join(append(path, v), " -> ")
			}
			if state[v] == 0 {
				if cyc := dfs(v); cyc != "" {
					return cyc
				}
			}
		}
		path = path[:len(path)-1]
		state[u] = 2
		return ""
	}

	nodes := make([]string, 0, len(adj))
	for k := range adj {
		nodes = append(nodes, k)
	}
	sort.Strings(nodes)
	for _, n := range nodes {
		if state[n] == 0 {
			if cyc := dfs(n); cyc != "" {
				return cyc
			}
		}
	}
	return ""
}

// --- Shared Conversion & Wiring Helpers Emitter ---

func renderHelpers(hu helperUsage, imps map[string]importSpec) string {
	var b strings.Builder
	b.WriteString(`func _dgoFindO2O(meta *orm.ModelMeta, name string) *orm.OneToOneField {
	if meta == nil {
		return nil
	}
	for _, f := range meta.LocalFields {
		if f.Name() == name {
			if o2o, ok := f.(*orm.OneToOneField); ok {
				return o2o
			}
		}
	}
	return nil
}
`)

	if hu.convInt64 {
		imps["fmt"] = importSpec{Path: "fmt"}
		imps["strconv"] = importSpec{Path: "strconv"}
		imps["strings"] = importSpec{Path: "strings"}
		b.WriteString(`
func _dgoToInt64(val any) (int64, error) {
	switch v := val.(type) {
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	case int32:
		return int64(v), nil
	case int16:
		return int64(v), nil
	case int8:
		return int64(v), nil
	case uint64:
		return int64(v), nil
	case uint:
		return int64(v), nil
	case uint32:
		return int64(v), nil
	case uint16:
		return int64(v), nil
	case uint8:
		return int64(v), nil
	case float64:
		return int64(v), nil
	case float32:
		return int64(v), nil
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	case string:
		return strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	case []byte:
		return strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to int64", val)
	}
}
`)
	}

	if hu.convFloat64 {
		imps["fmt"] = importSpec{Path: "fmt"}
		imps["strconv"] = importSpec{Path: "strconv"}
		imps["strings"] = importSpec{Path: "strings"}
		b.WriteString(`
func _dgoToFloat64(val any) (float64, error) {
	switch v := val.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int32:
		return float64(v), nil
	case string:
		return strconv.ParseFloat(strings.TrimSpace(v), 64)
	case []byte:
		return strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to float64", val)
	}
}
`)
	}

	if hu.convBool {
		imps["fmt"] = importSpec{Path: "fmt"}
		imps["strings"] = importSpec{Path: "strings"}
		b.WriteString(`
func _dgoToBool(val any) (bool, error) {
	switch v := val.(type) {
	case bool:
		return v, nil
	case int64:
		return v != 0, nil
	case int:
		return v != 0, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "t", "1", "yes":
			return true, nil
		case "false", "f", "0", "no", "":
			return false, nil
		}
	}
	return false, fmt.Errorf("cannot convert %T to bool", val)
}
`)
	}

	if hu.convString {
		imps["fmt"] = importSpec{Path: "fmt"}
		b.WriteString(`
func _dgoToString(val any) (string, error) {
	switch v := val.(type) {
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	default:
		return fmt.Sprint(v), nil
	}
}
`)
	}

	if hu.convBytes {
		imps["fmt"] = importSpec{Path: "fmt"}
		b.WriteString(`
func _dgoToBytes(val any) ([]byte, error) {
	switch v := val.(type) {
	case []byte:
		return v, nil
	case string:
		return []byte(v), nil
	default:
		return nil, fmt.Errorf("cannot convert %T to []byte", val)
	}
}
`)
	}

	if hu.convDate {
		imps["fmt"] = importSpec{Path: "fmt"}
		imps["time"] = importSpec{Path: "time"}
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		b.WriteString(`
func _dgoToDate(val any) (types.Date, error) {
	switch v := val.(type) {
	case types.Date:
		return v, nil
	case time.Time:
		return types.DateFromTime(v), nil
	case string:
		return types.ParseDate(v)
	case []byte:
		return types.ParseDate(string(v))
	default:
		return types.Date{}, fmt.Errorf("cannot convert %T to types.Date", val)
	}
}
`)
	}

	if hu.convDateTime || hu.mustDateTime {
		imps["time"] = importSpec{Path: "time"}
		imps["strings"] = importSpec{Path: "strings"}
		imps["fmt"] = importSpec{Path: "fmt"}
		b.WriteString(`
func _dgoParseDateTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02",
	} {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid datetime %q", s)
}
`)
	}

	if hu.convDateTime {
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		b.WriteString(`
func _dgoToDateTime(val any) (time.Time, error) {
	switch v := val.(type) {
	case time.Time:
		return v, nil
	case types.Date:
		return v.Time(), nil
	case string:
		return _dgoParseDateTime(v)
	case []byte:
		return _dgoParseDateTime(string(v))
	default:
		return time.Time{}, fmt.Errorf("cannot convert %T to time.Time", val)
	}
}
`)
	}

	if hu.convTime {
		imps["fmt"] = importSpec{Path: "fmt"}
		imps["time"] = importSpec{Path: "time"}
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		b.WriteString(`
func _dgoToTime(val any) (types.Time, error) {
	switch v := val.(type) {
	case types.Time:
		return v, nil
	case time.Time:
		return types.TimeFromTime(v), nil
	case string:
		return types.ParseTime(v)
	case []byte:
		return types.ParseTime(string(v))
	default:
		return types.Time{}, fmt.Errorf("cannot convert %T to types.Time", val)
	}
}
`)
	}

	if hu.convDuration {
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		b.WriteString(`
func _dgoToDuration(val any) (types.Duration, error) {
	var d types.Duration
	if err := d.Scan(val); err != nil {
		return 0, err
	}
	return d, nil
}
`)
	}

	if hu.convDecimal {
		imps["fmt"] = importSpec{Path: "fmt"}
		imps["strconv"] = importSpec{Path: "strconv"}
		imps["strings"] = importSpec{Path: "strings"}
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		b.WriteString(`
func _dgoToDecimal(val any) (types.Decimal, error) {
	switch v := val.(type) {
	case types.Decimal:
		return v, nil
	case string:
		return types.ParseDecimal(strings.TrimSpace(v))
	case []byte:
		return types.ParseDecimal(strings.TrimSpace(string(v)))
	case int64:
		return types.NewDecimalFromInt(v, 0), nil
	case int:
		return types.NewDecimalFromInt(int64(v), 0), nil
	case float64:
		return types.ParseDecimal(strconv.FormatFloat(v, 'f', -1, 64))
	case interface{ AsDecimal() types.Decimal }:
		return v.AsDecimal(), nil
	default:
		return types.Decimal{}, fmt.Errorf("cannot convert %T to types.Decimal", val)
	}
}
`)
	}

	if hu.convUUID {
		imps["fmt"] = importSpec{Path: "fmt"}
		imps[ormModuleBase+"/db/dberr"] = importSpec{Path: ormModuleBase + "/db/dberr"}
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		b.WriteString(`
func _dgoToUUID(val any) (types.UUID, error) {
	switch v := val.(type) {
	case types.UUID:
		return v, nil
	case string:
		u, err := types.ParseUUIDFlexible(v)
		if err != nil {
			return types.UUID{}, dberr.NewValidationError(err.Error(), "invalid", nil)
		}
		return u, nil
	case []byte:
		if len(v) == 16 {
			var out types.UUID
			copy(out[:], v)
			return out, nil
		}
		u, err := types.ParseUUIDFlexible(string(v))
		if err != nil {
			return types.UUID{}, dberr.NewValidationError(err.Error(), "invalid", nil)
		}
		return u, nil
	default:
		return types.UUID{}, dberr.NewValidationError(fmt.Sprintf("“%v” is not a valid UUID.", val), "invalid", nil)
	}
}
`)
	}

	if hu.convSlice {
		imps["encoding/json"] = importSpec{Path: "encoding/json"}
		imps["fmt"] = importSpec{Path: "fmt"}
		imps["reflect"] = importSpec{Path: "reflect"}
		imps["strings"] = importSpec{Path: "strings"}
		b.WriteString(`
func _dgoToSlice[T any](val any, elemConv func(any) (T, error)) ([]T, error) {
	if val == nil {
		return nil, nil
	}
	if typed, ok := val.([]T); ok {
		return typed, nil
	}
	var rawElems []any
	switch v := val.(type) {
	case []any:
		rawElems = v
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil, nil
		}
		if strings.HasPrefix(trimmed, "[") {
			if err := json.Unmarshal([]byte(trimmed), &rawElems); err != nil {
				return nil, err
			}
		} else {
			return nil, fmt.Errorf("cannot convert string %q to []%T", v, *new(T))
		}
	case []byte:
		trimmed := strings.TrimSpace(string(v))
		if trimmed == "" {
			return nil, nil
		}
		if strings.HasPrefix(trimmed, "[") {
			if err := json.Unmarshal([]byte(trimmed), &rawElems); err != nil {
				return nil, err
			}
		} else {
			return nil, fmt.Errorf("cannot convert []byte to []%T", *new(T))
		}
	default:
		rv := reflect.ValueOf(val)
		if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
			return nil, fmt.Errorf("cannot convert %T to []%T", val, *new(T))
		}
		rawElems = make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			rawElems[i] = rv.Index(i).Interface()
		}
	}
	out := make([]T, len(rawElems))
	for i, elem := range rawElems {
		if elem == nil {
			continue
		}
		if elemConv == nil {
			cast, ok := elem.(T)
			if !ok {
				return nil, fmt.Errorf("cannot convert element %T to %T", elem, *new(T))
			}
			out[i] = cast
			continue
		}
		conv, err := elemConv(elem)
		if err != nil {
			return nil, err
		}
		out[i] = conv
	}
	return out, nil
}
`)
	}

	if hu.mustDecimal {
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		b.WriteString(`
func _dgoMustDecimal(s string) types.Decimal {
	d, err := types.ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return d
}
`)
	}
	if hu.mustUUID {
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		b.WriteString(`
func _dgoMustUUID(s string) types.UUID {
	u, err := types.ParseUUID(s)
	if err != nil {
		panic(err)
	}
	return u
}
`)
	}
	if hu.mustDate {
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		b.WriteString(`
func _dgoMustDate(s string) types.Date {
	d, err := types.ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d
}
`)
	}
	if hu.mustTime {
		imps[ormModuleBase+"/db/types"] = importSpec{Path: ormModuleBase + "/db/types"}
		b.WriteString(`
func _dgoMustTime(s string) types.Time {
	t, err := types.ParseTime(s)
	if err != nil {
		panic(err)
	}
	return t
}
`)
	}
	if hu.mustDateTime {
		imps["time"] = importSpec{Path: "time"}
		b.WriteString(`
func _dgoMustDateTime(s string) time.Time {
	t, err := _dgoParseDateTime(s)
	if err != nil {
		panic(err)
	}
	return t
}
`)
	}
	if hu.mustBase64 {
		imps["encoding/base64"] = importSpec{Path: "encoding/base64"}
		b.WriteString(`
func _dgoMustBase64(s string) []byte {
	v, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return v
}
`)
	}
	if hu.mustJSON {
		imps["encoding/json"] = importSpec{Path: "encoding/json"}
		b.WriteString(`
func _dgoMustJSON(s string) any {
	var out any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		panic(err)
	}
	return out
}
`)
	}

	return b.String()
}
