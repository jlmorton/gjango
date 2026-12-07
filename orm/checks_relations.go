package orm

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/jlmorton/gjango/db/backend"
	"github.com/jlmorton/gjango/db/types"
)

// WithExplicitRelatedName sets RelatedName and records that related_name was explicitly passed
// (so even empty string "" is validated by fields.E306).
func WithExplicitRelatedName(name string) RelationOption {
	return func(v any) {
		switch f := v.(type) {
		case *ForeignKey:
			f.RelatedName = name
			ensureExtra(&f.BaseField)["related_name_set"] = true
		case *OneToOneField:
			f.RelatedName = name
			ensureExtra(&f.BaseField)["related_name_set"] = true
		case *ForeignObject:
			f.RelatedName = name
			ensureExtra(&f.BaseField)["related_name_set"] = true
		case *ManyToManyField:
			f.RelatedName = name
			ensureExtra(&f.BaseField)["related_name_set"] = true
		}
	}
}

// WithExplicitThroughFields sets ThroughFields on ManyToManyField and marks that through_fields was explicitly provided
// (allowing empty elements like ("", "invitee") to trigger fields.E337).
func WithExplicitThroughFields(fromField, toField string) RelationOption {
	return func(v any) {
		if f, ok := v.(*ManyToManyField); ok {
			f.ThroughFields = [2]string{fromField, toField}
			ensureExtra(&f.BaseField)["through_fields_set"] = true
		}
	}
}

var pythonKeywords = map[string]bool{
	"False": true, "None": true, "True": true,
	"and": true, "as": true, "assert": true, "async": true, "await": true,
	"break": true, "class": true, "continue": true, "def": true, "del": true,
	"elif": true, "else": true, "except": true, "finally": true, "for": true,
	"from": true, "global": true, "if": true, "import": true, "in": true,
	"is": true, "lambda": true, "nonlocal": true, "not": true, "or": true,
	"pass": true, "raise": true, "return": true, "try": true, "while": true,
	"with": true, "yield": true,
}

func isPythonIdentifier(s string) bool {
	if s == "" || pythonKeywords[s] {
		return false
	}
	for i, r := range s {
		if i == 0 {
			if r != '_' && !unicode.IsLetter(r) && !unicode.In(r, unicode.Nl) {
				return false
			}
		} else {
			if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.In(r, unicode.Nl, unicode.Mn, unicode.Mc, unicode.Pc) {
				return false
			}
		}
	}
	return true
}

func resolveTargetBestEffort(reg *Registry, self *ModelMeta, target string) (*ModelMeta, bool) {
	if target == "" {
		return nil, false
	}
	if strings.EqualFold(target, "self") {
		return self, self != nil
	}
	if reg == nil {
		return nil, false
	}
	if strings.Contains(target, ".") {
		if m, ok := reg.GetModelByLabel(target); ok && m != nil {
			return m, true
		}
		return nil, false
	}
	if self != nil && self.AppLabel != "" {
		if m, ok := reg.GetModel(self.AppLabel, target); ok && m != nil {
			return m, true
		}
	}
	lower := strings.ToLower(target)
	var matches []*ModelMeta
	for _, m := range reg.AllModels() {
		if m != nil && (m.ModelName == lower || m.ObjectName == target) {
			matches = append(matches, m)
		}
	}
	if len(matches) == 1 {
		return matches[0], true
	}
	return nil, false
}

func isRegisteredNonAbstract(reg *Registry, m *ModelMeta) bool {
	if m == nil || m.Abstract {
		return false
	}
	if reg == nil {
		return true
	}
	if found, ok := reg.GetModelByLabel(m.LabelLower()); ok && found == m {
		return true
	}
	for _, cand := range reg.AllModels() {
		if cand == m {
			return true
		}
	}
	return false
}

func resolveFKTarget(fk *ForeignKey, meta *ModelMeta, reg *Registry) (*ModelMeta, string) {
	if fk == nil {
		return nil, ""
	}
	if fk.TargetMeta != nil {
		return fk.TargetMeta, fk.TargetMeta.ObjectName
	}
	if fk.TargetModel != "" {
		if m, ok := resolveTargetBestEffort(reg, meta, fk.TargetModel); ok {
			return m, m.ObjectName
		}
	}
	return nil, fk.TargetModel
}

func resolveM2MTarget(m2m *ManyToManyField, meta *ModelMeta, reg *Registry) (*ModelMeta, string) {
	if m2m == nil {
		return nil, ""
	}
	if m2m.TargetMeta != nil {
		return m2m.TargetMeta, m2m.TargetMeta.ObjectName
	}
	if m2m.TargetModel != "" {
		if m, ok := resolveTargetBestEffort(reg, meta, m2m.TargetModel); ok {
			return m, m.ObjectName
		}
	}
	return nil, m2m.TargetModel
}

func resolveFieldTargetMeta(f Field, meta *ModelMeta, reg *Registry) *ModelMeta {
	switch rf := f.(type) {
	case *ForeignKey:
		t, _ := resolveFKTarget(rf, meta, reg)
		return t
	case *OneToOneField:
		t, _ := resolveFKTarget(&rf.ForeignKey, meta, reg)
		return t
	case *ForeignObject:
		t, _ := resolveFKTarget(&rf.ForeignKey, meta, reg)
		return t
	case *ManyToManyField:
		t, _ := resolveM2MTarget(rf, meta, reg)
		return t
	default:
		return nil
	}
}

func resolveM2MThrough(m2m *ManyToManyField, meta *ModelMeta, reg *Registry) (through *ModelMeta, missing bool) {
	if m2m == nil {
		return nil, false
	}
	if m2m.Through != nil {
		if isRegisteredNonAbstract(reg, m2m.Through) {
			return m2m.Through, false
		}
		return m2m.Through, true
	}
	if m2m.ThroughModel != "" {
		if m, ok := resolveTargetBestEffort(reg, meta, m2m.ThroughModel); ok && !m.Abstract {
			return m, false
		}
		return nil, true
	}
	return nil, false
}

type relSpecInfo struct {
	Field        RelatedField
	FieldName    string
	RelatedModel *ModelMeta
	AccessorName string
	QueryName    string
	Hidden       bool
}

func computeRelNames(f Field, bf *BaseField, relatedName, relatedQueryName string, isMultiple, isM2M, symmetrical bool, meta, target *ModelMeta) (relName, relQueryName string, hidden bool) {
	if isM2M && symmetrical && meta != nil && target != nil && meta == target {
		hidden = true
	}
	if strings.HasSuffix(relatedName, "+") {
		hidden = true
	}
	if relatedName != "" {
		if meta != nil {
			relName = formatRelatedName(relatedName, meta)
		} else {
			relName = relatedName
		}
	} else if !hidden {
		if meta != nil && meta.DefaultRelatedName != "" {
			relName = formatRelatedName(meta.DefaultRelatedName, meta)
		} else if meta != nil {
			if isMultiple {
				relName = meta.ModelName + "_set"
			} else {
				relName = meta.ModelName
			}
		}
	}

	if relatedQueryName != "" {
		if meta != nil {
			relQueryName = formatRelatedName(relatedQueryName, meta)
		} else {
			relQueryName = relatedQueryName
		}
	} else if relatedName != "" {
		if meta != nil {
			relQueryName = formatRelatedName(relatedName, meta)
		} else {
			relQueryName = relatedName
		}
	} else if meta != nil && meta.DefaultRelatedName != "" && !hidden {
		relQueryName = formatRelatedName(meta.DefaultRelatedName, meta)
	} else if meta != nil {
		relQueryName = meta.ModelName
	}

	return relName, relQueryName, hidden
}

func collectReverseRelationsForTarget(target *ModelMeta, reg *Registry) []ReverseRelation {
	if target == nil {
		return nil
	}
	if len(target.RelatedObjects) > 0 {
		return target.RelatedObjects
	}
	if reg == nil {
		return nil
	}
	var out []ReverseRelation
	seenFields := make(map[Field]struct{})
	for _, m := range reg.AllModels() {
		if m == nil || m.Abstract || m.Proxy {
			continue
		}
		for _, f := range m.LocalFields {
			switch rf := f.(type) {
			case *ForeignKey:
				t, _ := resolveFKTarget(rf, m, reg)
				if t == nil || t.GetConcreteModel() != target.GetConcreteModel() {
					continue
				}
				if _, seen := seenFields[rf]; seen {
					continue
				}
				seenFields[rf] = struct{}{}
				acc, qn, hid := computeRelNames(rf, &rf.BaseField, rf.RelatedName, rf.RelatedQueryName, true, false, false, m, t)
				out = append(out, &ManyToOneRel{
					FieldRel:         rf,
					ModelMeta:        t,
					RelatedModelMeta: m,
					RelName:          acc,
					RelQueryName:     qn,
					Hidden:           hid,
				})
			case *OneToOneField:
				t, _ := resolveFKTarget(&rf.ForeignKey, m, reg)
				if t == nil || t.GetConcreteModel() != target.GetConcreteModel() {
					continue
				}
				if _, seen := seenFields[rf]; seen {
					continue
				}
				seenFields[rf] = struct{}{}
				acc, qn, hid := computeRelNames(rf, &rf.BaseField, rf.RelatedName, rf.RelatedQueryName, false, false, false, m, t)
				out = append(out, &OneToOneRel{
					ManyToOneRel: ManyToOneRel{
						FieldRel:         rf,
						ModelMeta:        t,
						RelatedModelMeta: m,
						RelName:          acc,
						RelQueryName:     qn,
						Hidden:           hid,
					},
				})
			case *ForeignObject:
				t, _ := resolveFKTarget(&rf.ForeignKey, m, reg)
				if t == nil || t.GetConcreteModel() != target.GetConcreteModel() {
					continue
				}
				if _, seen := seenFields[rf]; seen {
					continue
				}
				seenFields[rf] = struct{}{}
				acc, qn, hid := computeRelNames(rf, &rf.BaseField, rf.RelatedName, rf.RelatedQueryName, true, false, false, m, t)
				out = append(out, &ManyToOneRel{
					FieldRel:         rf,
					ModelMeta:        t,
					RelatedModelMeta: m,
					RelName:          acc,
					RelQueryName:     qn,
					Hidden:           hid,
				})
			}
		}
		for _, m2m := range m.LocalManyToMany {
			t, _ := resolveM2MTarget(m2m, m, reg)
			if t == nil || t.GetConcreteModel() != target.GetConcreteModel() {
				continue
			}
			if _, seen := seenFields[m2m]; seen {
				continue
			}
			seenFields[m2m] = struct{}{}
			acc, qn, hid := computeRelNames(m2m, &m2m.BaseField, m2m.RelatedName, m2m.RelatedQueryName, true, true, m2m.Symmetrical, m, t)
			out = append(out, &ManyToManyRel{
				FieldRel:         m2m,
				ModelMeta:        t,
				RelatedModelMeta: m,
				RelName:          acc,
				RelQueryName:     qn,
				Hidden:           hid,
				Symmetrical:      m2m.Symmetrical,
			})
		}
	}
	return out
}

func checkRelatedFieldBase(f Field, bf *BaseField, meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	var relatedName, relatedQueryName string
	var isMultiple, isM2M, symmetrical bool
	var target *ModelMeta
	var targetLabel string
	var explicitTargetMeta *ModelMeta

	switch rf := f.(type) {
	case *ForeignKey:
		relatedName, relatedQueryName = rf.RelatedName, rf.RelatedQueryName
		isMultiple = true
		explicitTargetMeta = rf.TargetMeta
		target, targetLabel = resolveFKTarget(rf, meta, reg)
	case *OneToOneField:
		relatedName, relatedQueryName = rf.RelatedName, rf.RelatedQueryName
		isMultiple = false
		explicitTargetMeta = rf.TargetMeta
		target, targetLabel = resolveFKTarget(&rf.ForeignKey, meta, reg)
	case *ForeignObject:
		relatedName, relatedQueryName = rf.RelatedName, rf.RelatedQueryName
		isMultiple = true
		explicitTargetMeta = rf.TargetMeta
		target, targetLabel = resolveFKTarget(&rf.ForeignKey, meta, reg)
	case *ManyToManyField:
		relatedName, relatedQueryName = rf.RelatedName, rf.RelatedQueryName
		isMultiple = true
		isM2M = true
		symmetrical = rf.Symmetrical
		explicitTargetMeta = rf.TargetMeta
		target, targetLabel = resolveM2MTarget(rf, meta, reg)
	}

	var errors []CheckMessage

	// 1. _check_related_name_is_valid (fields.E306)
	relatedNameSet := relatedName != "" || (bf != nil && bf.Extra != nil && bf.Extra["related_name_set"] == true)
	if relatedNameSet {
		rn := relatedName
		if meta != nil {
			rn = formatRelatedName(rn, meta)
		}
		if !(isPythonIdentifier(rn) || strings.HasSuffix(rn, "+")) {
			objName := ""
			if meta != nil {
				objName = meta.ObjectName
			}
			errors = append(errors, CheckMessage{
				ID:      "fields.E306",
				Message: fmt.Sprintf("The name '%s' is invalid related_name for field %s.%s", relatedName, objName, f.Name()),
				Hint:    "Related name must be a valid Python identifier or end with a '+'",
				Obj:     f,
			})
		}
	}

	relName, relQueryName, relIsHidden := computeRelNames(f, bf, relatedName, relatedQueryName, isMultiple, isM2M, symmetrical, meta, target)

	// 2. _check_related_query_name_is_valid (fields.E308, fields.E309)
	if !relIsHidden && relQueryName != "" {
		if strings.HasSuffix(relQueryName, "_") {
			errors = append(errors, CheckMessage{
				ID:      "fields.E308",
				Message: fmt.Sprintf("Reverse query name '%s' must not end with an underscore.", relQueryName),
				Hint:    "Add or change a related_name or related_query_name argument for this field.",
				Obj:     f,
			})
		}
		if strings.Contains(relQueryName, LookupSep) {
			errors = append(errors, CheckMessage{
				ID:      "fields.E309",
				Message: fmt.Sprintf("Reverse query name '%s' must not contain '__'.", relQueryName),
				Hint:    "Add or change a related_name or related_query_name argument for this field.",
				Obj:     f,
			})
		}
	}

	// 3. _check_relation_model_exists (fields.E300)
	swapped := ""
	if target != nil {
		swapped = target.ResolvedSwapped(opts.Settings)
	}
	targetExists := target != nil && isRegisteredNonAbstract(reg, target)
	if !targetExists && swapped == "" {
		missingName := targetLabel
		if explicitTargetMeta != nil {
			missingName = explicitTargetMeta.ObjectName
		}
		errors = append(errors, CheckMessage{
			ID:      "fields.E300",
			Message: fmt.Sprintf("Field defines a relation with model '%s', which is either not installed, or is abstract.", missingName),
			Obj:     f,
		})
	}

	// 4. _check_referencing_to_swapped_model (fields.E301)
	if target != nil && swapped != "" {
		errors = append(errors, CheckMessage{
			ID:      "fields.E301",
			Message: fmt.Sprintf("Field defines a relation with the model '%s', which has been swapped out.", target.Label()),
			Hint:    fmt.Sprintf("Update the relation to point at 'settings.%s'.", target.Swappable),
			Obj:     f,
		})
	}

	// 5. _check_clashes (fields.E302, E303, E304, E305)
	if target != nil && !target.Abstract && meta != nil {
		fieldName := fmt.Sprintf("%s.%s", meta.Label(), f.Name())
		for _, cf := range target.Fields {
			if cf == nil {
				continue
			}
			if !relIsHidden && cf.Name() == relName {
				clashName := fmt.Sprintf("%s.%s", target.Label(), cf.Name())
				errors = append(errors, CheckMessage{
					ID:      "fields.E302",
					Message: fmt.Sprintf("Reverse accessor '%s.%s' for '%s' clashes with field name '%s'.", target.ObjectName, relName, fieldName, clashName),
					Hint:    fmt.Sprintf("Rename field '%s', or add/change a related_name argument to the definition for field '%s'.", clashName, fieldName),
					Obj:     f,
				})
			}
			if cf.Name() == relQueryName {
				clashName := fmt.Sprintf("%s.%s", target.Label(), cf.Name())
				errors = append(errors, CheckMessage{
					ID:      "fields.E303",
					Message: fmt.Sprintf("Reverse query name for '%s' clashes with field name '%s'.", fieldName, clashName),
					Hint:    fmt.Sprintf("Rename field '%s', or add/change a related_name argument to the definition for field '%s'.", clashName, fieldName),
					Obj:     f,
				})
			}
		}

		for _, clashRel := range collectReverseRelationsForTarget(target, reg) {
			if clashRel == nil || sameRelatedField(clashRel.Field(), f) {
				continue
			}
			clashFieldName := ""
			if clashRel.RelatedModel() != nil && clashRel.Field() != nil {
				clashFieldName = fmt.Sprintf("%s.%s", clashRel.RelatedModel().Label(), clashRel.Field().Name())
			}
			clashAcc := clashRel.AccessorName()
			if !relIsHidden && clashAcc != "" && clashAcc == relName {
				errors = append(errors, CheckMessage{
					ID:      "fields.E304",
					Message: fmt.Sprintf("Reverse accessor '%s.%s' for '%s' clashes with reverse accessor for '%s'.", target.ObjectName, relName, fieldName, clashFieldName),
					Hint:    fmt.Sprintf("Add or change a related_name argument to the definition for '%s' or '%s'.", fieldName, clashFieldName),
					Obj:     f,
				})
			}
			if clashAcc != "" && clashAcc == relQueryName {
				errors = append(errors, CheckMessage{
					ID:      "fields.E305",
					Message: fmt.Sprintf("Reverse query name for '%s' clashes with reverse query name for '%s'.", fieldName, clashFieldName),
					Hint:    fmt.Sprintf("Add or change a related_name argument to the definition for '%s' or '%s'.", fieldName, clashFieldName),
					Obj:     f,
				})
			}
		}
	}

	return errors
}

func sameRelatedField(a, b Field) bool {
	if a == nil || b == nil {
		return false
	}
	if a == b {
		return true
	}
	unwrapFK := func(f Field) *ForeignKey {
		switch v := f.(type) {
		case *ForeignKey:
			return v
		case *OneToOneField:
			return &v.ForeignKey
		case *ForeignObject:
			return &v.ForeignKey
		default:
			return nil
		}
	}
	fa, fb := unwrapFK(a), unwrapFK(b)
	return fa != nil && fa == fb
}

func checkForeignObject(f Field, meta *ModelMeta, reg *Registry) []CheckMessage {
	var fk *ForeignKey
	var toFields []string
	switch v := f.(type) {
	case *ForeignKey:
		fk = v
		if v.ToField != "" {
			toFields = []string{v.ToField}
		} else {
			toFields = []string{""}
		}
	case *OneToOneField:
		fk = &v.ForeignKey
		if v.ToField != "" {
			toFields = []string{v.ToField}
		} else {
			toFields = []string{""}
		}
	case *ForeignObject:
		fk = &v.ForeignKey
		toFields = v.ToFields
	default:
		return nil
	}

	target, _ := resolveFKTarget(fk, meta, reg)
	if target == nil || target.Abstract {
		return nil
	}

	var errors []CheckMessage

	// 1. _check_to_fields_exist (fields.E312)
	for _, tf := range toFields {
		if tf == "" {
			continue
		}
		if _, err := target.GetField(tf); err != nil {
			errors = append(errors, CheckMessage{
				ID:      "fields.E312",
				Message: fmt.Sprintf("The to_field '%s' doesn't exist on the related model '%s'.", tf, target.Label()),
				Obj:     f,
			})
		}
	}

	// 2. _check_to_fields_composite_pk (fields.E347)
	for _, tf := range toFields {
		var fld Field
		if tf == "" {
			fld = target.PK
		} else {
			fld, _ = target.GetField(tf)
		}
		if _, isCPK := fld.(*CompositePrimaryKey); isCPK {
			errors = append(errors, CheckMessage{
				ID:      "fields.E347",
				Message: fmt.Sprintf("Field defines a relation involving model '%s' which has a CompositePrimaryKey and such relations are not supported.", target.ObjectName),
				Obj:     f,
			})
		}
	}

	// 3. _check_unique_target (fields.E310, fields.E311)
	var foreignRelFields []Field
	for _, tf := range toFields {
		var fld Field
		if tf == "" {
			fld = target.PK
		} else {
			var err error
			fld, err = target.GetField(tf)
			if err != nil {
				return errors
			}
		}
		if fld != nil {
			foreignRelFields = append(foreignRelFields, fld)
		}
	}
	if len(foreignRelFields) == 0 {
		return errors
	}

	hasUnique := false
	for _, rf := range foreignRelFields {
		if rf.IsUnique() || rf.IsPrimaryKey() {
			hasUnique = true
			break
		}
	}
	if !hasUnique {
		foreignSet := make(map[string]struct{}, len(foreignRelFields))
		for _, rf := range foreignRelFields {
			foreignSet[rf.Name()] = struct{}{}
		}
		for _, ut := range target.UniqueTogether {
			if len(ut) > 0 && isSubsetOfSet(ut, foreignSet) {
				hasUnique = true
				break
			}
		}
		if !hasUnique {
			for _, c := range target.Constraints {
				if c.Kind == backend.ConstraintUnique && c.Condition == nil && len(c.Expressions) == 0 && len(c.Fields) > 0 {
					if isSubsetOfSet(c.Fields, foreignSet) {
						hasUnique = true
						break
					}
				}
			}
		}
		if !hasUnique {
			pkFields := target.PKFields()
			if len(pkFields) > 0 && len(pkFields) == len(foreignSet) {
				allMatch := true
				for _, pkf := range pkFields {
					if _, ok := foreignSet[pkf.Name()]; !ok {
						allMatch = false
						break
					}
				}
				if allMatch {
					hasUnique = true
				}
			}
		}
	}

	if !hasUnique {
		if len(foreignRelFields) > 1 {
			quoted := make([]string, len(foreignRelFields))
			for i, rf := range foreignRelFields {
				quoted[i] = fmt.Sprintf("'%s'", rf.Name())
			}
			errors = append(errors, CheckMessage{
				ID:      "fields.E310",
				Message: fmt.Sprintf("No subset of the fields %s on model '%s' is unique.", strings.Join(quoted, ", "), target.ObjectName),
				Hint:    "Mark a single field as unique=True or add a set of fields to a unique constraint (via unique_together or a UniqueConstraint (without condition) in the model Meta.constraints).",
				Obj:     f,
			})
		} else {
			errors = append(errors, CheckMessage{
				ID:      "fields.E311",
				Message: fmt.Sprintf("'%s.%s' must be unique because it is referenced by a foreign key.", target.ObjectName, foreignRelFields[0].Name()),
				Hint:    "Add unique=True to this field or add a UniqueConstraint (without condition) in the model Meta.constraints.",
				Obj:     f,
			})
		}
	}

	return errors
}

func isSubsetOfSet(sub []string, super map[string]struct{}) bool {
	for _, s := range sub {
		if _, ok := super[s]; !ok {
			return false
		}
	}
	return true
}

func checkFKOnDelete(fk *ForeignKey) []CheckMessage {
	if fk == nil {
		return nil
	}
	if fk.OnDelete == types.SET_NULL && !fk.IsNull() {
		return []CheckMessage{{
			ID:      "fields.E320",
			Message: "Field specifies on_delete=SET_NULL, but cannot be null.",
			Hint:    "Set null=True argument on the field, or change the on_delete rule.",
			Obj:     fk,
		}}
	}
	if fk.OnDelete == types.SET_DEFAULT && !fk.HasDefault() {
		return []CheckMessage{{
			ID:      "fields.E321",
			Message: "Field specifies on_delete=SET_DEFAULT, but has no default value.",
			Hint:    "Set a default value, or change the on_delete rule.",
			Obj:     fk,
		}}
	}
	return nil
}

func checkFKUnique(fk *ForeignKey) []CheckMessage {
	if fk != nil && fk.IsUnique() {
		return []CheckMessage{{
			ID:      "fields.W342",
			Message: "Setting unique=True on a ForeignKey has the same effect as using a OneToOneField.",
			Hint:    "ForeignKey(unique=True) is usually better served by a OneToOneField.",
			Obj:     fk,
		}}
	}
	return nil
}

func checkManyToMany(m2m *ManyToManyField, meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	var errors []CheckMessage

	// 1. _check_unique (fields.E330)
	if m2m.IsUnique() {
		errors = append(errors, CheckMessage{
			ID:      "fields.E330",
			Message: "ManyToManyFields cannot be unique.",
			Obj:     m2m,
		})
	}

	// 2. _check_relationship_model (fields.E331, E347, E333..E339)
	errors = append(errors, checkM2MRelationshipModel(m2m, meta, reg)...)

	// 3. _check_ignored_options (fields.W340, W341, W345, W346)
	hasNullArg := m2m.IsNull() || (m2m.Extra != nil && m2m.Extra["has_null_arg"] == true)
	if hasNullArg {
		errors = append(errors, CheckMessage{
			ID:      "fields.W340",
			Message: "null has no effect on ManyToManyField.",
			Obj:     m2m,
		})
	}
	hasValidators := len(m2m.Validators) > 0 || (m2m.Extra != nil && m2m.Extra["raw_validators"] != nil)
	if hasValidators {
		errors = append(errors, CheckMessage{
			ID:      "fields.W341",
			Message: "ManyToManyField does not support validators.",
			Obj:     m2m,
		})
	}
	target, _ := resolveM2MTarget(m2m, meta, reg)
	isSelfRef := strings.EqualFold(m2m.TargetModel, "self") || (meta != nil && target == meta)
	hasRelatedName := m2m.RelatedName != "" || (m2m.Extra != nil && m2m.Extra["related_name_set"] == true)
	if isSelfRef && m2m.Symmetrical && hasRelatedName {
		errors = append(errors, CheckMessage{
			ID:      "fields.W345",
			Message: `related_name has no effect on ManyToManyField with a symmetrical relationship, e.g. to "self".`,
			Obj:     m2m,
		})
	}
	if m2m.DBComment != "" {
		errors = append(errors, CheckMessage{
			ID:      "fields.W346",
			Message: "db_comment has no effect on ManyToManyField.",
			Obj:     m2m,
		})
	}

	// 4. _check_table_uniqueness (fields.E340, fields.W344)
	errors = append(errors, checkM2MTableUniqueness(m2m, meta, reg, opts)...)

	return errors
}

func checkM2MRelationshipModel(m2m *ManyToManyField, meta *ModelMeta, reg *Registry) []CheckMessage {
	var errors []CheckMessage
	through, missingThrough := resolveM2MThrough(m2m, meta, reg)
	qualifiedThrough := m2m.ThroughModel
	if through != nil {
		qualifiedThrough = through.Label()
	}

	target, _ := resolveM2MTarget(m2m, meta, reg)
	hasThroughFields := m2m.ThroughFields[0] != "" || m2m.ThroughFields[1] != "" || (m2m.Extra != nil && m2m.Extra["through_fields_set"] == true)
	fieldDesc := m2m.Name()
	if meta != nil {
		fieldDesc = fmt.Sprintf("%s.%s", meta.Label(), m2m.Name())
	}

	if missingThrough {
		errors = append(errors, CheckMessage{
			ID:      "fields.E331",
			Message: fmt.Sprintf("Field specifies a many-to-many relation through model '%s', which has not been installed.", qualifiedThrough),
			Obj:     m2m,
		})
	} else if meta != nil {
		if !hasThroughFields {
			var compPKModelName string
			if target != nil && target.CompositePKField != nil {
				compPKModelName = target.ObjectName
			} else if meta.CompositePKField != nil {
				compPKModelName = meta.ObjectName
			}
			if compPKModelName != "" {
				errors = append(errors, CheckMessage{
					ID:      "fields.E347",
					Message: fmt.Sprintf("Field defines a relation involving model '%s' which has a CompositePrimaryKey and such relations are not supported.", compPKModelName),
					Obj:     m2m,
				})
			}
		}

		if through != nil && target != nil {
			fromName := meta.ObjectName
			toName := target.ObjectName
			relModelName := through.ObjectName
			selfRef := meta == target

			countFKsTo := func(wanted *ModelMeta) int {
				cnt := 0
				for _, tf := range through.Fields {
					t := resolveFKOrO2OTarget(tf, through, reg)
					if t == wanted {
						cnt++
					}
				}
				return cnt
			}

			if selfRef {
				seenSelf := countFKsTo(meta)
				if seenSelf > 2 && !hasThroughFields {
					errors = append(errors, CheckMessage{
						ID:      "fields.E333",
						Message: fmt.Sprintf("The model is used as an intermediate model by '%s', but it has more than two foreign keys to '%s', which is ambiguous. You must specify which two foreign keys Django should use via the through_fields keyword argument.", fieldDesc, fromName),
						Hint:    "Use through_fields to specify which two foreign keys Django should use.",
						Obj:     through,
					})
				}
			} else {
				seenFrom := countFKsTo(meta)
				seenTo := countFKsTo(target)
				if seenFrom > 1 && !hasThroughFields {
					errors = append(errors, CheckMessage{
						ID:      "fields.E334",
						Message: fmt.Sprintf("The model is used as an intermediate model by '%s', but it has more than one foreign key from '%s', which is ambiguous. You must specify which foreign key Django should use via the through_fields keyword argument.", fieldDesc, fromName),
						Hint:    fmt.Sprintf(`If you want to create a recursive relationship, use ManyToManyField("self", through="%s").`, relModelName),
						Obj:     m2m,
					})
				}
				if seenTo > 1 && !hasThroughFields {
					errors = append(errors, CheckMessage{
						ID:      "fields.E335",
						Message: fmt.Sprintf("The model is used as an intermediate model by '%s', but it has more than one foreign key to '%s', which is ambiguous. You must specify which foreign key Django should use via the through_fields keyword argument.", fieldDesc, toName),
						Hint:    fmt.Sprintf(`If you want to create a recursive relationship, use ManyToManyField("self", through="%s").`, relModelName),
						Obj:     m2m,
					})
				}
				if seenFrom == 0 || seenTo == 0 {
					errors = append(errors, CheckMessage{
						ID:      "fields.E336",
						Message: fmt.Sprintf("The model is used as an intermediate model by '%s', but it does not have a foreign key to '%s' or '%s'.", fieldDesc, fromName, toName),
						Obj:     through,
					})
				}
			}
		}
	}

	if hasThroughFields {
		if m2m.ThroughFields[0] == "" || m2m.ThroughFields[1] == "" {
			errors = append(errors, CheckMessage{
				ID:      "fields.E337",
				Message: fmt.Sprintf("Field specifies 'through_fields' but does not provide the names of the two link fields that should be used for the relation through model '%s'.", qualifiedThrough),
				Hint:    "Make sure you specify 'through_fields' as through_fields=('field1', 'field2')",
				Obj:     m2m,
			})
		} else if through != nil && meta != nil && target != nil {
			pairs := []struct {
				fieldName    string
				relatedModel *ModelMeta
			}{
				{m2m.ThroughFields[0], meta},
				{m2m.ThroughFields[1], target},
			}
			for _, p := range pairs {
				var possible []string
				for _, tf := range through.Fields {
					if resolveFKOrO2OTarget(tf, through, reg) == p.relatedModel {
						possible = append(possible, tf.Name())
					}
				}
				hint := ""
				if len(possible) > 0 {
					hint = fmt.Sprintf("Did you mean one of the following foreign keys to '%s': %s?", p.relatedModel.ObjectName, strings.Join(possible, ", "))
				}
				tf, err := through.GetField(p.fieldName)
				if err != nil || tf == nil {
					errors = append(errors, CheckMessage{
						ID:      "fields.E338",
						Message: fmt.Sprintf("The intermediary model '%s' has no field '%s'.", qualifiedThrough, p.fieldName),
						Hint:    hint,
						Obj:     m2m,
					})
				} else if resolveFKOrO2OTarget(tf, through, reg) != p.relatedModel {
					errors = append(errors, CheckMessage{
						ID:      "fields.E339",
						Message: fmt.Sprintf("'%s.%s' is not a foreign key to '%s'.", through.ObjectName, p.fieldName, p.relatedModel.ObjectName),
						Hint:    hint,
						Obj:     m2m,
					})
				}
			}
		}
	}

	return errors
}

func resolveFKOrO2OTarget(f Field, owner *ModelMeta, reg *Registry) *ModelMeta {
	switch rf := f.(type) {
	case *ForeignKey:
		t, _ := resolveFKTarget(rf, owner, reg)
		return t
	case *OneToOneField:
		t, _ := resolveFKTarget(&rf.ForeignKey, owner, reg)
		return t
	default:
		return nil
	}
}

func effectiveM2MDBTable(m2m *ManyToManyField, meta *ModelMeta) string {
	if m2m.Through != nil && m2m.Through.DBTable != "" {
		return m2m.Through.DBTable
	}
	if m2m.DBTable != "" {
		return m2m.DBTable
	}
	if meta != nil && meta.DBTable != "" {
		return meta.DBTable + "_" + m2m.Name()
	}
	return ""
}

func checkM2MTableUniqueness(m2m *ManyToManyField, meta *ModelMeta, reg *Registry, opts *CheckOptions) []CheckMessage {
	if reg == nil || meta == nil {
		return nil
	}
	through, missing := resolveM2MThrough(m2m, meta, reg)
	if missing {
		return nil
	}
	if through != nil && !through.Managed {
		return nil
	}
	if through == nil && !meta.Managed {
		return nil
	}
	m2mTable := effectiveM2MDBTable(m2m, meta)
	if m2mTable == "" {
		return nil
	}

	var throughConcrete *ModelMeta
	if through != nil {
		throughConcrete = through.GetConcreteModel()
	}

	var clashingObj string
	for _, other := range reg.AllModels() {
		if other == nil || other.Abstract || !other.Managed {
			continue
		}
		if through != nil && other == through {
			continue
		}
		if other.DBTable != m2mTable {
			continue
		}
		if throughConcrete != nil && other.GetConcreteModel() == throughConcrete {
			continue
		}
		if other.AutoCreated {
			// Find the M2M field that auto-created `other`.
			for _, src := range reg.AllModels() {
				if src == nil {
					continue
				}
				for _, om2m := range src.LocalManyToMany {
					if om2m == m2m {
						continue
					}
					if om2m.Through == other {
						clashingObj = fmt.Sprintf("%s.%s", src.Label(), om2m.Name())
						break
					}
				}
				if clashingObj != "" {
					break
				}
			}
		} else {
			clashingObj = other.Label()
		}
		if clashingObj != "" {
			break
		}
	}

	// Also check unfinalized auto-created M2M tables in reg.
	if clashingObj == "" {
		for _, src := range reg.AllModels() {
			if src == nil || src.Abstract || !src.Managed {
				continue
			}
			for _, om2m := range src.LocalManyToMany {
				if om2m == m2m || om2m.Through != nil || om2m.ThroughModel != "" {
					continue
				}
				if effectiveM2MDBTable(om2m, src) == m2mTable {
					clashingObj = fmt.Sprintf("%s.%s", src.Label(), om2m.Name())
					break
				}
			}
			if clashingObj != "" {
				break
			}
		}
	}

	if clashingObj == "" {
		return nil
	}
	if opts != nil && opts.HasDatabaseRouters {
		return []CheckMessage{{
			ID:      "fields.W344",
			Message: fmt.Sprintf("The field's intermediary table '%s' clashes with the table name of '%s'.", m2mTable, clashingObj),
			Hint:    fmt.Sprintf("You have configured settings.DATABASE_ROUTERS. Verify that the table of '%s' is correctly routed to a separate database.", clashingObj),
			Obj:     m2m,
		}}
	}
	return []CheckMessage{{
		ID:      "fields.E340",
		Message: fmt.Sprintf("The field's intermediary table '%s' clashes with the table name of '%s'.", m2mTable, clashingObj),
		Obj:     m2m,
	}}
}
