package orm

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"unicode"

	"github.com/jlmorton/gjango/db/backend"
)

func checkModelInternal(meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	if meta == nil {
		return nil
	}
	var errors []CheckMessage

	errors = append(errors, checkSwappable(meta, reg, opts)...)
	errors = append(errors, checkProxyModel(meta)...)
	errors = append(errors, checkManagers(meta, opts)...)

	if meta.ResolvedSwapped(opts.Settings) == "" {
		errors = append(errors, checkModelFields(meta, reg, opts)...)
		errors = append(errors, checkM2MThroughSameRelationship(meta, reg)...)
		errors = append(errors, checkLongColumnNames(meta, reg, opts)...)

		var clashErrors []CheckMessage
		clashErrors = append(clashErrors, checkIDField(meta)...)
		clashErrors = append(clashErrors, checkFieldNameClashes(meta, reg)...)
		clashErrors = append(clashErrors, checkModelNameDBLookupClashes(meta)...)
		clashErrors = append(clashErrors, checkPropertyNameRelatedFieldAccessorClashes(meta, reg)...)
		clashErrors = append(clashErrors, checkSinglePrimaryKey(meta)...)
		errors = append(errors, clashErrors...)

		if len(clashErrors) == 0 {
			errors = append(errors, checkColumnNameClashes(meta, opts)...)
		}

		errors = append(errors, checkUniqueTogether(meta, opts)...)
		errors = append(errors, checkIndexes(meta, opts)...)
		errors = append(errors, checkOrderingWithOpts(meta, reg, opts)...)
		errors = append(errors, checkConstraints(meta, opts)...)
		errors = append(errors, checkDefaultPK(meta, opts)...)
		errors = append(errors, checkDBTableComment(meta, opts)...)
		errors = append(errors, checkCompositePK(meta)...)
	}

	return errors
}

func checkSwappable(meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	swapped := meta.ResolvedSwapped(opts.Settings)
	if swapped == "" {
		return nil
	}
	parts := strings.Split(swapped, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return []CheckMessage{{
			ID:      "models.E001",
			Message: fmt.Sprintf("'%s' is not of the form 'app_label.app_name'.", meta.Swappable),
		}}
	}
	if reg != nil {
		if target, ok := reg.GetModelByLabel(swapped); ok && target != nil && !target.Abstract {
			return nil
		}
	}
	return []CheckMessage{{
		ID:      "models.E002",
		Message: fmt.Sprintf("'%s' references '%s.%s', which has not been installed, or is abstract.", meta.Swappable, parts[0], parts[1]),
	}}
}

func checkProxyModel(meta *ModelMeta) []CheckMessage {
	if meta.Proxy && (len(meta.LocalFields) > 0 || len(meta.LocalManyToMany) > 0) {
		return []CheckMessage{{
			ID:      "models.E017",
			Message: fmt.Sprintf("Proxy model '%s' contains model fields.", meta.ObjectName),
		}}
	}
	return nil
}

func checkManagers(meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	if opts == nil {
		return nil
	}
	var errors []CheckMessage
	for _, fn := range opts.ModelManagers[meta] {
		if fn != nil {
			errors = append(errors, fn()...)
		}
	}
	return errors
}

func checkModelFields(meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	var errors []CheckMessage
	for _, f := range meta.LocalFields {
		errors = append(errors, checkFieldInternal(f, meta, reg, opts)...)
	}
	for _, m2m := range meta.LocalManyToMany {
		errors = append(errors, checkFieldInternal(m2m, meta, reg, opts)...)
	}
	return errors
}

func checkM2MThroughSameRelationship(meta *ModelMeta, reg *Registry) []CheckMessage {
	type sig struct {
		target        *ModelMeta
		source        *ModelMeta
		through       *ModelMeta
		throughFields [2]string
	}
	var seen []sig
	var errors []CheckMessage
	for _, m2m := range meta.LocalManyToMany {
		target, _ := resolveM2MTarget(m2m, meta, reg)
		if target == nil || target.Abstract {
			continue
		}
		through, _ := resolveM2MThrough(m2m, meta, reg)
		if through == nil || through.Abstract {
			continue
		}
		s := sig{
			target:        target,
			source:        meta,
			through:       through,
			throughFields: m2m.ThroughFields,
		}
		dup := false
		for _, prev := range seen {
			if prev == s {
				dup = true
				break
			}
		}
		if dup {
			errors = append(errors, CheckMessage{
				ID:      "models.E003",
				Message: fmt.Sprintf("The model has two identical many-to-many relations through the intermediate model '%s'.", through.Label()),
				Obj:     meta,
			})
		} else {
			seen = append(seen, s)
		}
	}
	return errors
}

func checkLongColumnNames(meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	active := opts.activeDatabases(meta)
	if len(active) == 0 {
		return nil
	}
	allowedLen := 0
	dbAlias := ""
	for _, db := range active {
		b := db.Backend
		if b == nil || truncatesNames(b) {
			continue
		}
		maxLen := b.Operations().MaxNameLength()
		if maxLen <= 0 {
			continue
		}
		if allowedLen == 0 || maxLen < allowedLen {
			allowedLen = maxLen
			dbAlias = db.Alias
		}
	}
	if allowedLen == 0 {
		return nil
	}

	var errors []CheckMessage
	for _, f := range meta.LocalFields {
		if f == nil || isDBColumnExplicit(f) {
			continue
		}
		col := f.Column()
		if col != "" && len(col) > allowedLen {
			errors = append(errors, CheckMessage{
				ID:      "models.E018",
				Message: fmt.Sprintf("Autogenerated column name too long for field %q. Maximum length is \"%d\" for database %q.", col, allowedLen, dbAlias),
				Hint:    "Set the column name manually using 'db_column'.",
				Obj:     meta,
			})
		}
	}

	for _, m2m := range meta.LocalManyToMany {
		if m2m == nil {
			continue
		}
		through, missing := resolveM2MThrough(m2m, meta, reg)
		if missing {
			continue
		}
		if through != nil {
			for _, mf := range through.LocalFields {
				if mf == nil || isDBColumnExplicit(mf) {
					continue
				}
				col := mf.Column()
				if col != "" && len(col) > allowedLen {
					errors = append(errors, CheckMessage{
						ID:      "models.E019",
						Message: fmt.Sprintf("Autogenerated column name too long for M2M field %q. Maximum length is \"%d\" for database %q.", col, allowedLen, dbAlias),
						Hint:    "Use 'through' to create a separate model for M2M and then set column_name using 'db_column'.",
						Obj:     meta,
					})
				}
			}
			continue
		}

		// Auto-created M2M through table (if Finalize has not run yet).
		target, _ := resolveM2MTarget(m2m, meta, reg)
		if target == nil {
			continue
		}
		fromCol := meta.ModelName + "_id"
		toCol := target.ModelName + "_id"
		if meta == target {
			fromCol = "from_" + meta.ModelName + "_id"
			toCol = "to_" + target.ModelName + "_id"
		}
		for _, col := range []string{fromCol, toCol} {
			if len(col) > allowedLen {
				errors = append(errors, CheckMessage{
					ID:      "models.E019",
					Message: fmt.Sprintf("Autogenerated column name too long for M2M field %q. Maximum length is \"%d\" for database %q.", col, allowedLen, dbAlias),
					Hint:    "Use 'through' to create a separate model for M2M and then set column_name using 'db_column'.",
					Obj:     meta,
				})
			}
		}
	}
	return errors
}

func checkIDField(meta *ModelMeta) []CheckMessage {
	for _, f := range meta.LocalFields {
		if f != nil && f.Name() == "id" && f != meta.PK && !f.IsPrimaryKey() {
			if meta.PK == nil || meta.PK.Name() == "id" {
				return []CheckMessage{{
					ID:      "models.E004",
					Message: "'id' can only be used as a field name if the field also sets 'primary_key=True'.",
					Obj:     meta,
				}}
			}
		}
	}
	return nil
}

type usedFieldInfo struct {
	name      string
	ownerMeta *ModelMeta
}

func checkFieldNameClashes(meta *ModelMeta, reg *Registry) []CheckMessage {
	var errors []CheckMessage
	usedFields := make(map[string]usedFieldInfo)

	var concreteParents []*ModelMeta
	for _, p := range meta.GetParentList() {
		if p != nil && !p.Abstract {
			concreteParents = append(concreteParents, p)
		}
	}

	// 1. Check multi-inheritance clashes between parent models (models.E005).
	for _, parent := range concreteParents {
		for _, f := range parent.LocalConcreteFields {
			if f == nil {
				continue
			}
			clash, ok := usedFields[f.Name()]
			if !ok && f.Attname() != "" {
				clash, ok = usedFields[f.Attname()]
			}
			if ok {
				errors = append(errors, CheckMessage{
					ID:      "models.E005",
					Message: fmt.Sprintf("The field '%s' from parent model '%s' clashes with the field '%s' from parent model '%s'.", clash.name, clash.ownerMeta.LabelLower(), f.Name(), parent.LabelLower()),
					Obj:     meta,
				})
			}
			usedFields[f.Name()] = usedFieldInfo{name: f.Name(), ownerMeta: parent}
			if f.Attname() != "" {
				usedFields[f.Attname()] = usedFieldInfo{name: f.Name(), ownerMeta: parent}
			}
		}
		for _, m2m := range parent.LocalManyToMany {
			if m2m == nil {
				continue
			}
			if clash, ok := usedFields[m2m.Name()]; ok {
				errors = append(errors, CheckMessage{
					ID:      "models.E005",
					Message: fmt.Sprintf("The field '%s' from parent model '%s' clashes with the field '%s' from parent model '%s'.", clash.name, clash.ownerMeta.LabelLower(), m2m.Name(), parent.LabelLower()),
					Obj:     meta,
				})
			}
			usedFields[m2m.Name()] = usedFieldInfo{name: m2m.Name(), ownerMeta: parent}
		}
	}

	// 2. Include reverse relations (such as child accessors on parent) in usedFields.
	for _, parent := range concreteParents {
		for _, rel := range collectReverseRelationsForTarget(parent, reg) {
			qname := rel.QueryName()
			if qname != "" {
				if _, exists := usedFields[qname]; !exists {
					usedFields[qname] = usedFieldInfo{name: qname, ownerMeta: parent}
				}
			}
			aname := rel.AccessorName()
			if aname != "" {
				if _, exists := usedFields[aname]; !exists {
					usedFields[aname] = usedFieldInfo{name: aname, ownerMeta: parent}
				}
			}
		}
	}

	// 3. Check diamond MTI parent_link clashes (models.E006 on meta).
	localFieldSet := make(map[Field]struct{}, len(meta.LocalFields))
	for _, lf := range meta.LocalFields {
		localFieldSet[lf] = struct{}{}
	}
	for _, p := range meta.orderedParents() {
		link := meta.Parents[p]
		if link == nil {
			continue
		}
		// Only check parent links not already in LocalFields here; LocalFields are checked in step 4.
		if _, inLocal := localFieldSet[link]; inLocal {
			continue
		}
		if clash, ok := usedFields[link.Name()]; ok {
			errors = append(errors, CheckMessage{
				ID:      "models.E006",
				Message: fmt.Sprintf("The field '%s' clashes with the field '%s' from model '%s'.", link.Name(), clash.name, clash.ownerMeta.LabelLower()),
				Obj:     meta,
			})
		}
	}

	// 4. Check local fields on meta (models.E006 on field).
	for _, f := range meta.LocalFields {
		if f == nil {
			continue
		}
		clash, ok := usedFields[f.Name()]
		if !ok && f.Attname() != "" {
			clash, ok = usedFields[f.Attname()]
		}
		idConflict := f.Name() == "id" && ok && clash.name == "id" && clash.ownerMeta == meta
		if ok && !idConflict {
			errors = append(errors, CheckMessage{
				ID:      "models.E006",
				Message: fmt.Sprintf("The field '%s' clashes with the field '%s' from model '%s'.", f.Name(), clash.name, clash.ownerMeta.LabelLower()),
				Obj:     f,
			})
		}
		usedFields[f.Name()] = usedFieldInfo{name: f.Name(), ownerMeta: meta}
		if f.Attname() != "" {
			usedFields[f.Attname()] = usedFieldInfo{name: f.Name(), ownerMeta: meta}
		}
	}

	// Also check local fields inherited via abstract ancestors against concrete parents (e.g. AnotherChild(AbstractParent, ConcreteParent)).
	for _, f := range meta.LocalConcreteFields {
		if f == nil {
			continue
		}
		if _, inLocal := localFieldSet[f]; inLocal {
			continue
		}
		clash, ok := usedFields[f.Name()]
		if !ok && f.Attname() != "" {
			clash, ok = usedFields[f.Attname()]
		}
		if ok && clash.ownerMeta != meta {
			// Only clash if abstract parent precedes the concrete parent in ParentOrder, or concrete parent is indirect.
			errors = append(errors, CheckMessage{
				ID:      "models.E006",
				Message: fmt.Sprintf("The field '%s' clashes with the field '%s' from model '%s'.", f.Name(), clash.name, clash.ownerMeta.LabelLower()),
				Obj:     f,
			})
		}
	}

	return errors
}

func checkModelNameDBLookupClashes(meta *ModelMeta) []CheckMessage {
	name := meta.ObjectName
	if strings.HasPrefix(name, "_") || strings.HasSuffix(name, "_") {
		return []CheckMessage{{
			ID:      "models.E023",
			Message: fmt.Sprintf("The model name '%s' cannot start or end with an underscore as it collides with the query lookup syntax.", name),
			Obj:     meta,
		}}
	}
	if strings.Contains(name, LookupSep) {
		return []CheckMessage{{
			ID:      "models.E024",
			Message: fmt.Sprintf("The model name '%s' cannot contain double underscores as it collides with the query lookup syntax.", name),
			Obj:     meta,
		}}
	}
	return nil
}

func checkPropertyNameRelatedFieldAccessorClashes(meta *ModelMeta, reg *Registry) []CheckMessage {
	if len(meta.PropertyGetters) == 0 && len(meta.PropertySetters) == 0 {
		return nil
	}
	var errors []CheckMessage
	checkField := func(f Field) {
		if f == nil || !f.IsRelation() {
			return
		}
		var target *ModelMeta
		switch rf := f.(type) {
		case *ForeignKey:
			target, _ = resolveFKTarget(rf, meta, reg)
		case *OneToOneField:
			target, _ = resolveFKTarget(&rf.ForeignKey, meta, reg)
		case *ForeignObject:
			target, _ = resolveFKTarget(&rf.ForeignKey, meta, reg)
		case *ManyToManyField:
			target, _ = resolveM2MTarget(rf, meta, reg)
		}
		if target == nil {
			return
		}
		att := f.Attname()
		if meta.PropertyGetters[att] != nil || meta.PropertySetters[att] != nil {
			errors = append(errors, CheckMessage{
				ID:      "models.E025",
				Message: fmt.Sprintf("The property '%s' clashes with a related field accessor.", att),
				Obj:     meta,
			})
		}
	}
	for _, f := range meta.ConcreteFields {
		checkField(f)
	}
	for _, m2m := range meta.ManyToMany {
		checkField(m2m)
	}
	return errors
}

func checkSinglePrimaryKey(meta *ModelMeta) []CheckMessage {
	var pkCount int
	for _, f := range meta.LocalFields {
		if f != nil && f.IsPrimaryKey() {
			pkCount++
		}
	}
	if pkCount > 1 {
		return []CheckMessage{{
			ID:      "models.E026",
			Message: "The model cannot have more than one field with 'primary_key=True'.",
			Obj:     meta,
		}}
	}
	return nil
}

func checkColumnNameClashes(meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	used := make(map[string]struct{})
	var errors []CheckMessage
	for _, f := range meta.LocalFields {
		if f == nil || !f.IsConcrete() {
			continue
		}
		if opts != nil && opts.DefaultBackend != nil && f.DBType(opts.DefaultBackend) == "" {
			continue
		}
		col := f.Column()
		if col == "" {
			continue
		}
		if _, exists := used[col]; exists {
			errors = append(errors, CheckMessage{
				ID:      "models.E007",
				Message: fmt.Sprintf("Field '%s' has column name '%s' that is used by another field.", f.Name(), col),
				Hint:    "Specify a 'db_column' for the field.",
				Obj:     meta,
			})
		} else {
			used[col] = struct{}{}
		}
	}
	return errors
}

func checkUniqueTogether(meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	if opts != nil {
		if raw, ok := opts.ModelRawUniqueTogether[meta]; ok {
			return checkRawUniqueTogether(meta, raw)
		}
	}
	var errors []CheckMessage
	for _, group := range meta.UniqueTogether {
		errors = append(errors, checkLocalFields(meta, group, "unique_together")...)
	}
	return errors
}

func checkRawUniqueTogether(meta *ModelMeta, raw any) []CheckMessage {
	if raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case []string:
		return checkLocalFields(meta, v, "unique_together")
	case [][]string:
		var errors []CheckMessage
		for _, g := range v {
			errors = append(errors, checkLocalFields(meta, g, "unique_together")...)
		}
		return errors
	case []any:
		var groups [][]string
		for _, item := range v {
			switch g := item.(type) {
			case []string:
				groups = append(groups, g)
			case []any:
				var strs []string
				for _, elem := range g {
					s, ok := elem.(string)
					if !ok {
						return []CheckMessage{{
							ID:      "models.E011",
							Message: "All 'unique_together' elements must be lists or tuples.",
							Obj:     meta,
						}}
					}
					strs = append(strs, s)
				}
				groups = append(groups, strs)
			default:
				return []CheckMessage{{
					ID:      "models.E011",
					Message: "All 'unique_together' elements must be lists or tuples.",
					Obj:     meta,
				}}
			}
		}
		var errors []CheckMessage
		for _, g := range groups {
			errors = append(errors, checkLocalFields(meta, g, "unique_together")...)
		}
		return errors
	default:
		return []CheckMessage{{
			ID:      "models.E010",
			Message: "'unique_together' must be a list or tuple.",
			Obj:     meta,
		}}
	}
}

func checkLocalFields(meta *ModelMeta, fields []string, option string) []CheckMessage {
	forwardMap := make(map[string]Field, len(meta.Fields)*2+1)
	for _, f := range meta.Fields {
		if f == nil {
			continue
		}
		forwardMap[f.Name()] = f
		if f.Attname() != "" {
			forwardMap[f.Attname()] = f
		}
	}
	for _, m2m := range meta.ManyToMany {
		if m2m != nil {
			forwardMap[m2m.Name()] = m2m
		}
	}
	for _, m2m := range meta.LocalManyToMany {
		if m2m != nil {
			forwardMap[m2m.Name()] = m2m
		}
	}
	if meta.CompositePKField != nil {
		forwardMap[meta.CompositePKField.Name()] = meta.CompositePKField
	}

	localSet := make(map[Field]struct{}, len(meta.LocalFields)+len(meta.LocalConcreteFields))
	for _, lf := range meta.LocalFields {
		localSet[lf] = struct{}{}
	}
	for _, lf := range meta.LocalConcreteFields {
		localSet[lf] = struct{}{}
	}

	var errors []CheckMessage
	for _, fname := range fields {
		f, ok := forwardMap[fname]
		if !ok {
			errors = append(errors, CheckMessage{
				ID:      "models.E012",
				Message: fmt.Sprintf("'%s' refers to the nonexistent field '%s'.", option, fname),
				Obj:     meta,
			})
			continue
		}
		if f.IsManyToMany() {
			errors = append(errors, CheckMessage{
				ID:      "models.E013",
				Message: fmt.Sprintf("'%s' refers to a ManyToManyField '%s', but ManyToManyFields are not permitted in '%s'.", option, fname, option),
				Obj:     meta,
			})
		} else if _, isCPK := f.(*CompositePrimaryKey); isCPK {
			errors = append(errors, CheckMessage{
				ID:      "models.E048",
				Message: fmt.Sprintf("'%s' refers to a CompositePrimaryKey '%s', but CompositePrimaryKeys are not permitted in '%s'.", option, fname, option),
				Obj:     meta,
			})
		} else if _, isLocal := localSet[f]; !isLocal {
			errors = append(errors, CheckMessage{
				ID:      "models.E016",
				Message: fmt.Sprintf("'%s' refers to field '%s' which is not local to model '%s'.", option, fname, meta.ObjectName),
				Hint:    "This issue may be caused by multi-table inheritance.",
				Obj:     meta,
			})
		}
	}
	return errors
}

func checkIndexes(meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	var errors []CheckMessage
	var refFieldNames []string
	seenRef := make(map[string]struct{})
	addRef := func(name string) {
		if _, ok := seenRef[name]; !ok {
			seenRef[name] = struct{}{}
			refFieldNames = append(refFieldNames, name)
		}
	}

	hasCondition := false
	hasInclude := false
	hasExprs := false

	for _, idx := range meta.Indexes {
		if idx.Name != "" {
			first := rune(idx.Name[0])
			if first == '_' || unicode.IsDigit(first) {
				errors = append(errors, CheckMessage{
					ID:      "models.E033",
					Message: fmt.Sprintf("The index name '%s' cannot start with an underscore or a number.", idx.Name),
					Obj:     meta,
				})
			}
			if len(idx.Name) > 30 {
				errors = append(errors, CheckMessage{
					ID:      "models.E034",
					Message: fmt.Sprintf("The index name '%s' cannot be longer than 30 characters.", idx.Name),
					Obj:     meta,
				})
			}
		}
		if idx.Condition != nil {
			hasCondition = true
		}
		if len(idx.Include) > 0 {
			hasInclude = true
		}
		if len(idx.Expressions) > 0 {
			hasExprs = true
			for _, expr := range idx.Expressions {
				for _, ref := range extractExprReferences(expr) {
					if len(ref) > 0 {
						addRef(ref[0])
					}
				}
			}
		}
	}

	for _, db := range opts.activeDatabases(meta) {
		b := db.Backend
		if hasCondition && !(backendHasFeature(b, "supports_partial_indexes") || opts.hasRequiredFeature(meta, "supports_partial_indexes")) {
			errors = append(errors, CheckMessage{
				ID:      "models.W037",
				Message: fmt.Sprintf("%s does not support indexes with conditions.", b.DisplayName()),
				Hint:    "Conditions will be ignored. Silence this warning if you don't care about it.",
				Obj:     meta,
			})
		}
		if hasInclude && !(backendHasFeature(b, "supports_covering_indexes") || opts.hasRequiredFeature(meta, "supports_covering_indexes")) {
			errors = append(errors, CheckMessage{
				ID:      "models.W040",
				Message: fmt.Sprintf("%s does not support indexes with non-key columns.", b.DisplayName()),
				Hint:    "Non-key columns will be ignored. Silence this warning if you don't care about it.",
				Obj:     meta,
			})
		}
		if hasExprs && !(backendHasFeature(b, "supports_expression_indexes") || opts.hasRequiredFeature(meta, "supports_expression_indexes")) {
			errors = append(errors, CheckMessage{
				ID:      "models.W043",
				Message: fmt.Sprintf("%s does not support indexes on expressions.", b.DisplayName()),
				Hint:    "An index won't be created. Silence this warning if you don't care about it.",
				Obj:     meta,
			})
		}
	}

	var fields []string
	for _, idx := range meta.Indexes {
		for _, spec := range idx.Fields {
			fields = append(fields, strings.TrimPrefix(spec, "-"))
		}
	}
	for _, idx := range meta.Indexes {
		fields = append(fields, idx.Include...)
	}
	fields = append(fields, refFieldNames...)

	errors = append(errors, checkLocalFields(meta, fields, "indexes")...)
	return errors
}

func checkOrderingWithOpts(meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	if (opts != nil && opts.ModelOrderingClash[meta]) || (meta.OrderWithRespectTo != "" && len(meta.Ordering) > 0) {
		return []CheckMessage{{
			ID:      "models.E021",
			Message: "'ordering' and 'order_with_respect_to' cannot be used together.",
			Obj:     meta,
		}}
	}
	if opts != nil {
		if raw, hasRaw := opts.ModelRawOrdering[meta]; hasRaw {
			rv := reflect.ValueOf(raw)
			if raw == nil || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array) {
				return []CheckMessage{{
					ID:      "models.E014",
					Message: "'ordering' must be a tuple or list (even if you want to order by only one field).",
					Obj:     meta,
				}}
			}
		}
	}
	if meta.OrderWithRespectTo != "" || len(meta.Ordering) == 0 {
		return nil
	}

	var errors []CheckMessage
	var plainFields []string
	var relatedFields []string

	for _, spec := range meta.Ordering {
		if spec == "?" {
			continue
		}
		f := strings.TrimPrefix(spec, "-")
		if strings.Contains(f, LookupSep) {
			relatedFields = append(relatedFields, f)
		} else {
			plainFields = append(plainFields, f)
		}
	}

	for _, fieldPath := range relatedFields {
		curMeta := meta
		var curField Field
		parts := strings.Split(fieldPath, LookupSep)
		failed := false
		for _, part := range parts {
			if curMeta == nil {
				if curField == nil {
					failed = true
					break
				}
				_, hasTr := curField.GetTransform(part)
				_, hasLk := curField.GetLookup(part)
				if !hasTr && !hasLk {
					failed = true
					break
				}
				// Transform continues on same field (e.g. JSONField key transform) unless lookup.
				if !hasTr {
					curField = nil
				}
				continue
			}

			if part == "pk" {
				curField = curMeta.PK
				curMeta = nil
				continue
			}

			fld, err := curMeta.GetField(part)
			if err == nil && fld != nil {
				curField = fld
				if fld.IsRelation() {
					curMeta = resolveFieldTargetMeta(fld, curMeta, reg)
				} else {
					curMeta = nil
				}
				continue
			}

			// Try reverse relation on curMeta.
			var matchedRel ReverseRelation
			for _, rel := range collectReverseRelationsForTarget(curMeta, reg) {
				if rel.QueryName() == part || rel.AccessorName() == part {
					matchedRel = rel
					break
				}
			}
			if matchedRel != nil {
				curField = matchedRel.Field()
				curMeta = matchedRel.RelatedModel()
				continue
			}

			if curField != nil {
				_, hasTr := curField.GetTransform(part)
				_, hasLk := curField.GetLookup(part)
				if hasTr || hasLk {
					if !hasTr {
						curField = nil
					}
					curMeta = nil
					continue
				}
			}
			failed = true
			break
		}
		if failed {
			errors = append(errors, CheckMessage{
				ID:      "models.E015",
				Message: fmt.Sprintf("'ordering' refers to the nonexistent field, related field, or lookup '%s'.", fieldPath),
				Obj:     meta,
			})
		}
	}

	validFields := make(map[string]struct{}, len(meta.Fields)*2+len(meta.RelatedObjects)+1)
	validFields["pk"] = struct{}{}
	for _, f := range meta.Fields {
		if f == nil || f.IsManyToMany() {
			continue
		}
		validFields[f.Name()] = struct{}{}
		if f.Attname() != "" {
			validFields[f.Attname()] = struct{}{}
		}
	}
	for _, rel := range collectReverseRelationsForTarget(meta, reg) {
		if qn := rel.QueryName(); qn != "" {
			validFields[qn] = struct{}{}
		}
	}

	for _, f := range plainFields {
		if _, ok := validFields[f]; !ok {
			errors = append(errors, CheckMessage{
				ID:      "models.E015",
				Message: fmt.Sprintf("'ordering' refers to the nonexistent field, related field, or lookup '%s'.", f),
				Obj:     meta,
			})
		}
	}
	return errors
}

func checkConstraints(meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	var errors []CheckMessage
	for _, db := range opts.activeDatabases(meta) {
		b := db.Backend
		for _, c := range meta.Constraints {
			switch c.Kind {
			case backend.ConstraintCheck:
				errors = append(errors, checkCheckConstraint(meta, c, b, opts)...)
			case backend.ConstraintUnique:
				errors = append(errors, checkUniqueConstraint(meta, c, b, opts)...)
			}
		}
	}
	return errors
}

func checkCheckConstraint(meta *ModelMeta, c ConstraintDef, b backend.Backend, opts *CheckOptions) []CheckMessage {
	var errors []CheckMessage
	supportsCheck := backendHasFeature(b, "supports_table_check_constraints")
	reqCheck := opts.hasRequiredFeature(meta, "supports_table_check_constraints")
	if !(supportsCheck || reqCheck) {
		errors = append(errors, CheckMessage{
			ID:      "models.W027",
			Message: fmt.Sprintf("%s does not support check constraints.", b.DisplayName()),
			Hint:    "A constraint won't be created. Silence this warning if you don't care about it.",
			Obj:     meta,
		})
		return errors
	}
	if supportsCheck || !reqCheck {
		var refs [][]string
		hasRaw := c.CheckSQL != ""
		if c.Check != nil {
			refs = append(refs, extractQReferences(c.Check)...)
			if containsRawSQLInQ(c.Check) {
				hasRaw = true
			}
		}
		if c.CheckExpr != nil {
			refs = append(refs, extractExprReferences(c.CheckExpr)...)
			if containsRawSQLInExpr(c.CheckExpr) {
				hasRaw = true
			}
		}
		if hasRaw {
			errors = append(errors, CheckMessage{
				ID:      "models.W045",
				Message: fmt.Sprintf("Check constraint '%s' contains RawSQL() expression and won't be validated during the model full_clean().", c.Name),
				Hint:    "Silence this warning if you don't care about it.",
				Obj:     meta,
			})
		}
		errors = append(errors, checkConstraintReferences(meta, refs)...)
	}
	return errors
}

func checkUniqueConstraint(meta *ModelMeta, c ConstraintDef, b backend.Backend, opts *CheckOptions) []CheckMessage {
	combined := make([]string, 0, len(c.Fields)+len(c.Include))
	combined = append(combined, c.Fields...)
	combined = append(combined, c.Include...)
	errors := checkLocalFields(meta, combined, "constraints")

	supportsPartial := backendHasFeature(b, "supports_partial_indexes")
	reqPartial := opts.hasRequiredFeature(meta, "supports_partial_indexes")
	if c.Condition != nil && !(supportsPartial || reqPartial) {
		errors = append(errors, CheckMessage{
			ID:      "models.W036",
			Message: fmt.Sprintf("%s does not support unique constraints with conditions.", b.DisplayName()),
			Hint:    "A constraint won't be created. Silence this warning if you don't care about it.",
			Obj:     meta,
		})
	}
	if c.Deferrable != "" && !(backendHasFeature(b, "supports_deferrable_unique_constraints") || opts.hasRequiredFeature(meta, "supports_deferrable_unique_constraints")) {
		errors = append(errors, CheckMessage{
			ID:      "models.W038",
			Message: fmt.Sprintf("%s does not support deferrable unique constraints.", b.DisplayName()),
			Hint:    "A constraint won't be created. Silence this warning if you don't care about it.",
			Obj:     meta,
		})
	}
	if len(c.Include) > 0 && !(backendHasFeature(b, "supports_covering_indexes") || opts.hasRequiredFeature(meta, "supports_covering_indexes")) {
		errors = append(errors, CheckMessage{
			ID:      "models.W039",
			Message: fmt.Sprintf("%s does not support unique constraints with non-key columns.", b.DisplayName()),
			Hint:    "A constraint won't be created. Silence this warning if you don't care about it.",
			Obj:     meta,
		})
	}
	supportsExpr := backendHasFeature(b, "supports_expression_indexes")
	reqExpr := opts.hasRequiredFeature(meta, "supports_expression_indexes")
	if len(c.Expressions) > 0 && !(supportsExpr || reqExpr) {
		errors = append(errors, CheckMessage{
			ID:      "models.W044",
			Message: fmt.Sprintf("%s does not support unique constraints on expressions.", b.DisplayName()),
			Hint:    "A constraint won't be created. Silence this warning if you don't care about it.",
			Obj:     meta,
		})
	}
	if c.NullsDistinct != nil && !(backendHasFeature(b, "supports_nulls_distinct_unique_constraints") || opts.hasRequiredFeature(meta, "supports_nulls_distinct_unique_constraints")) {
		errors = append(errors, CheckMessage{
			ID:      "models.W047",
			Message: fmt.Sprintf("%s does not support unique constraints with nulls distinct.", b.DisplayName()),
			Hint:    "A constraint won't be created. Silence this warning if you don't care about it.",
			Obj:     meta,
		})
	}

	var refs [][]string
	if c.Condition != nil && (supportsPartial || !reqPartial) {
		refs = append(refs, extractQReferences(c.Condition)...)
	}
	if len(c.Expressions) > 0 && (supportsExpr || !reqExpr) {
		for _, expr := range c.Expressions {
			refs = append(refs, extractExprReferences(expr)...)
		}
	}
	errors = append(errors, checkConstraintReferences(meta, refs)...)
	return errors
}

func checkConstraintReferences(meta *ModelMeta, refs [][]string) []CheckMessage {
	var errors []CheckMessage
	var fields []string
	seenFields := make(map[string]struct{})
	addField := func(name string) {
		if _, ok := seenFields[name]; !ok {
			seenFields[name] = struct{}{}
			fields = append(fields, name)
		}
	}

	seenJoined := make(map[string]struct{})
	for _, ref := range refs {
		if len(ref) == 0 {
			continue
		}
		fieldName := ref[0]
		lookups := ref[1:]
		if fieldName != "pk" || meta.CompositePKField != nil {
			addField(fieldName)
		}
		if len(lookups) == 0 {
			continue
		}
		var field Field
		if fieldName == "pk" {
			field = meta.PK
		} else {
			var err error
			field, err = meta.GetField(fieldName)
			if err != nil {
				continue
			}
		}
		if field == nil || !field.IsRelation() || field.IsManyToMany() {
			continue
		}
		firstLookup := lookups[0]
		_, hasTr := field.GetTransform(firstLookup)
		_, hasLk := field.GetLookup(firstLookup)
		if !hasTr && !hasLk {
			joined := strings.Join(ref, LookupSep)
			if _, seen := seenJoined[joined]; !seen {
				seenJoined[joined] = struct{}{}
				errors = append(errors, CheckMessage{
					ID:      "models.E041",
					Message: fmt.Sprintf("'constraints' refers to the joined field '%s'.", joined),
					Obj:     meta,
				})
			}
		}
	}
	errors = append(errors, checkLocalFields(meta, fields, "constraints")...)
	return errors
}

func checkDefaultPK(meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	if opts == nil || !opts.WarnDefaultPK || meta.Abstract || meta.PK == nil || !meta.PK.IsAutoCreated() {
		return nil
	}
	if o2o, ok := meta.PK.(*OneToOneField); ok && o2o.ParentLink {
		return nil
	}
	appCfg := opts.AppConfigClass
	if appCfg == "" {
		appCfg = "AppConfig"
	}
	return []CheckMessage{{
		ID:      "models.W042",
		Message: fmt.Sprintf("Auto-created primary key used when not defining a primary key type, by default '%s'.", opts.DefaultAutoField),
		Hint:    fmt.Sprintf("Configure the DEFAULT_AUTO_FIELD setting or the %s.default_auto_field attribute to point to a subclass of AutoField, e.g. 'django.db.models.BigAutoField'.", appCfg),
		Obj:     meta,
	}}
}

func checkDBTableComment(meta *ModelMeta, opts *CheckOptions) []CheckMessage {
	if meta.DBTableComment == "" {
		return nil
	}
	var errors []CheckMessage
	for _, db := range opts.activeDatabases(meta) {
		b := db.Backend
		if !(backendHasFeature(b, "supports_comments") || opts.hasRequiredFeature(meta, "supports_comments")) {
			errors = append(errors, CheckMessage{
				ID:      "models.W046",
				Message: fmt.Sprintf("%s does not support comments on tables (db_table_comment).", b.DisplayName()),
				Obj:     meta,
			})
		}
	}
	return errors
}

func checkCompositePK(meta *ModelMeta) []CheckMessage {
	if meta == nil || meta.Proxy {
		return nil
	}
	var cpk *CompositePrimaryKey
	for _, f := range meta.LocalFields {
		if cand, ok := f.(*CompositePrimaryKey); ok {
			cpk = cand
			break
		}
	}
	if cpk == nil {
		cpk = meta.CompositePKField
	}
	if cpk == nil {
		return nil
	}

	var errors []CheckMessage
	localSet := make(map[Field]struct{}, len(meta.LocalFields))
	for _, lf := range meta.LocalFields {
		localSet[lf] = struct{}{}
	}
	seenCols := make(map[string][]string)

	for _, fname := range cpk.FieldNames {
		hint := ""
		f, err := meta.GetField(fname)
		if err != nil || f == nil {
			hint = fmt.Sprintf("'%s' is not a valid field.", fname)
		} else if f.Column() == "" {
			hint = fmt.Sprintf("'%s' field has no column.", fname)
		} else if f.IsNull() {
			hint = fmt.Sprintf("'%s' field may not set 'null=True'.", fname)
		} else if f.IsGenerated() {
			hint = fmt.Sprintf("'%s' field is a generated field.", fname)
		} else if _, isLocal := localSet[f]; !isLocal {
			hint = fmt.Sprintf("'%s' field is not a local field.", fname)
		} else {
			seenCols[f.Column()] = append(seenCols[f.Column()], fname)
		}
		if hint != "" {
			errors = append(errors, CheckMessage{
				ID:      "models.E042",
				Message: fmt.Sprintf("'%s' cannot be included in the composite primary key.", fname),
				Hint:    hint,
				Obj:     meta,
			})
		}
	}

	for _, names := range seenCols {
		if len(names) > 1 {
			first := names[0]
			rest := names[1:]
			quoted := make([]string, len(rest))
			for i, r := range rest {
				quoted[i] = fmt.Sprintf("'%s'", r)
			}
			dups := strings.Join(quoted, ", ")
			errors = append(errors, CheckMessage{
				ID:      "models.E042",
				Message: fmt.Sprintf("%s cannot be included in the composite primary key.", dups),
				Hint:    fmt.Sprintf("%s and '%s' are the same fields.", dups, first),
				Obj:     meta,
			})
		}
	}
	return errors
}

// --- Expression / QNode inspection helpers ---

func extractQReferences(q *QNode) [][]string {
	if q == nil {
		return nil
	}
	var refs [][]string
	for _, child := range q.Children {
		switch c := child.(type) {
		case *QNode:
			refs = append(refs, extractQReferences(c)...)
		case Predicate:
			refs = append(refs, strings.Split(c.Path, LookupSep))
			if expr, ok := c.Value.(Expression); ok {
				refs = append(refs, extractExprReferences(expr)...)
			} else if subQ, ok := c.Value.(*QNode); ok {
				refs = append(refs, extractQReferences(subQ)...)
			}
		case KV:
			keys := make([]string, 0, len(c))
			for k := range c {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				refs = append(refs, strings.Split(k, LookupSep))
				if expr, ok := c[k].(Expression); ok {
					refs = append(refs, extractExprReferences(expr)...)
				} else if subQ, ok := c[k].(*QNode); ok {
					refs = append(refs, extractQReferences(subQ)...)
				}
			}
		case Expression:
			refs = append(refs, extractExprReferences(c)...)
		}
	}
	return refs
}

func extractExprReferences(expr Expression) [][]string {
	if expr == nil {
		return nil
	}
	var refs [][]string
	switch e := expr.(type) {
	case *FExpr:
		refs = append(refs, strings.Split(e.Name, LookupSep))
	case *ExpressionWrapper:
		if e.Item != nil {
			if q, ok := e.Item.(*QNode); ok {
				refs = append(refs, extractQReferences(q)...)
			} else if ex, ok := e.Item.(Expression); ok && ex != e.Expr {
				refs = append(refs, extractExprReferences(ex)...)
			}
		}
		for _, src := range e.GetSourceExpressions() {
			refs = append(refs, extractExprReferences(src)...)
		}
	case *When:
		if q, ok := e.Condition.(*QNode); ok {
			refs = append(refs, extractQReferences(q)...)
		} else if ex, ok := e.Condition.(Expression); ok {
			refs = append(refs, extractExprReferences(ex)...)
		}
		if e.Then != nil {
			refs = append(refs, extractExprReferences(e.Then)...)
		}
	default:
		for _, src := range expr.GetSourceExpressions() {
			refs = append(refs, extractExprReferences(src)...)
		}
	}
	return refs
}

func containsRawSQLInQ(q *QNode) bool {
	if q == nil {
		return false
	}
	for _, child := range q.Children {
		switch c := child.(type) {
		case *QNode:
			if containsRawSQLInQ(c) {
				return true
			}
		case Predicate:
			if expr, ok := c.Value.(Expression); ok && containsRawSQLInExpr(expr) {
				return true
			}
			if subQ, ok := c.Value.(*QNode); ok && containsRawSQLInQ(subQ) {
				return true
			}
		case KV:
			for _, v := range c {
				if expr, ok := v.(Expression); ok && containsRawSQLInExpr(expr) {
					return true
				}
				if subQ, ok := v.(*QNode); ok && containsRawSQLInQ(subQ) {
					return true
				}
			}
		case Expression:
			if containsRawSQLInExpr(c) {
				return true
			}
		}
	}
	return false
}

func containsRawSQLInExpr(expr Expression) bool {
	if expr == nil {
		return false
	}
	switch e := expr.(type) {
	case *RawSQL:
		return true
	case *ExpressionWrapper:
		if q, ok := e.Item.(*QNode); ok && containsRawSQLInQ(q) {
			return true
		}
		if ex, ok := e.Item.(Expression); ok && ex != e.Expr && containsRawSQLInExpr(ex) {
			return true
		}
	case *When:
		if q, ok := e.Condition.(*QNode); ok && containsRawSQLInQ(q) {
			return true
		}
		if ex, ok := e.Condition.(Expression); ok && containsRawSQLInExpr(ex) {
			return true
		}
	}
	for _, src := range expr.GetSourceExpressions() {
		if containsRawSQLInExpr(src) {
			return true
		}
	}
	return false
}
