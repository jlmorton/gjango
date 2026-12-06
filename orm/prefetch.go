package orm

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
)

func init() {
	prefetchRunner = prefetchRelatedObjects
}

// Prefetch constructs a *PrefetchSpec for use with QuerySet.PrefetchRelated(...),
// optionally taking a custom AnyQuerySet (e.g. filtered/ordered).
func Prefetch(lookup string, queryset ...any) *PrefetchSpec {
	var qs AnyQuerySet
	var specErr error
	if len(queryset) > 0 && queryset[0] != nil {
		switch v := queryset[0].(type) {
		case *ValuesQuerySet:
			specErr = dberr.NewFieldError("Prefetch querysets cannot use raw(), values(), and values_list().", nil)
		case rawQuerySetMarker:
			specErr = dberr.NewFieldError("Prefetch querysets cannot use raw(), values(), and values_list().", nil)
		case AnyQuerySet:
			if v.RawQuery() != nil && v.RawQuery().ValuesMode {
				specErr = dberr.NewFieldError("Prefetch querysets cannot use raw(), values(), and values_list().", nil)
			} else {
				qs = v
			}
		default:
			specErr = dberr.NewFieldError(fmt.Sprintf("Prefetch() queryset must be a QuerySet, got %T", queryset[0]), nil)
		}
	}
	return &PrefetchSpec{
		PrefetchThrough: lookup,
		PrefetchTo:      lookup,
		Queryset:        qs,
		Err:             specErr,
	}
}

// GenericPrefetch constructs a *PrefetchSpec for a GenericForeignKey with per-model QuerySets.
func GenericPrefetch(lookup string, querysets []AnyQuerySet) *PrefetchSpec {
	var specErr error
	seenModels := make(map[*ModelMeta]struct{}, len(querysets))
	for _, qs := range querysets {
		if qs == nil {
			continue
		}
		if qs.RawQuery() != nil && qs.RawQuery().ValuesMode {
			specErr = dberr.NewFieldError("Prefetch querysets cannot use raw(), values(), and values_list().", nil)
			break
		}
		if meta := qs.ModelMeta(); meta != nil {
			cm := meta.GetConcreteModel()
			if _, exists := seenModels[cm]; exists {
				specErr = dberr.NewFieldError("Only one queryset is allowed for each content type.", nil)
				break
			}
			seenModels[cm] = struct{}{}
		}
	}
	return &PrefetchSpec{
		PrefetchThrough: lookup,
		PrefetchTo:      lookup,
		Querysets:       append([]AnyQuerySet(nil), querysets...),
		Err:             specErr,
	}
}

// NewGenericPrefetch constructs a *PrefetchSpec from variadic queryset arguments,
// validating missing/values/raw/duplicate querysets (matching Django's GenericPrefetch).
func NewGenericPrefetch(lookup string, querysets ...any) *PrefetchSpec {
	if len(querysets) == 0 {
		return &PrefetchSpec{
			PrefetchThrough: lookup,
			PrefetchTo:      lookup,
			Err:             dberr.NewFieldError("GenericPrefetch.__init__() missing 1 required positional argument: 'querysets'", nil),
		}
	}
	var rawList []any
	if len(querysets) == 1 {
		rv := reflect.ValueOf(querysets[0])
		if rv.Kind() == reflect.Slice {
			for i := 0; i < rv.Len(); i++ {
				rawList = append(rawList, rv.Index(i).Interface())
			}
		} else {
			rawList = querysets
		}
	} else {
		rawList = querysets
	}
	typed := make([]AnyQuerySet, 0, len(rawList))
	for _, item := range rawList {
		switch v := item.(type) {
		case *ValuesQuerySet, rawQuerySetMarker:
			return &PrefetchSpec{
				PrefetchThrough: lookup,
				PrefetchTo:      lookup,
				Err:             dberr.NewFieldError("Prefetch querysets cannot use raw(), values(), and values_list().", nil),
			}
		case AnyQuerySet:
			typed = append(typed, v)
		default:
			return &PrefetchSpec{
				PrefetchThrough: lookup,
				PrefetchTo:      lookup,
				Err:             dberr.NewFieldError(fmt.Sprintf("GenericPrefetch() queryset must be a QuerySet, got %T", item), nil),
			}
		}
	}
	return GenericPrefetch(lookup, typed)
}

// PrefetchedAs reads typed prefetched models from m.State().Prefetched(name) (or FieldsCache).
func PrefetchedAs[T Model](m Model, name string) ([]T, bool) {
	if m == nil {
		return nil, false
	}
	state := m.State()
	if list, ok := state.Prefetched(name); ok {
		out := make([]T, 0, len(list))
		for _, item := range list {
			if typed, ok := item.(T); ok {
				out = append(out, typed)
			}
		}
		return out, true
	}
	if single, ok := state.GetCachedField(name); ok {
		if single == nil {
			return nil, true
		}
		if typed, ok := single.(T); ok {
			return []T{typed}, true
		}
	}
	return nil, false
}

// PrefetchRelatedObjects executes batched prefetch queries for instances and populates
// each instance's State().FieldsCache / State().PrefetchedObjectsCache.
func PrefetchRelatedObjects(ctx context.Context, db *conn.DB, instances []Model, lookups ...any) error {
	return prefetchRelatedObjects(ctx, db, instances, lookups...)
}

func normalizePrefetchLookups(lookups []any, prefix string) ([]*PrefetchSpec, error) {
	out := make([]*PrefetchSpec, 0, len(lookups))
	for _, raw := range lookups {
		var spec *PrefetchSpec
		switch v := raw.(type) {
		case string:
			spec = &PrefetchSpec{PrefetchThrough: v, PrefetchTo: v}
		case *PrefetchSpec:
			if v == nil {
				continue
			}
			if v.Err != nil {
				return nil, v.Err
			}
			spec = v.clone()
		default:
			return nil, dberr.NewFieldError(fmt.Sprintf("prefetch_related() expects string or *PrefetchSpec, got %T", raw), nil)
		}
		if prefix != "" {
			spec.PrefetchThrough = prefix + LookupSep + spec.PrefetchThrough
			spec.PrefetchTo = prefix + LookupSep + spec.PrefetchTo
		}
		out = append(out, spec)
	}
	return out, nil
}

func prefetchRelatedObjects(ctx context.Context, db *conn.DB, instances []Model, lookups ...any) error {
	if len(instances) == 0 || len(lookups) == 0 {
		return nil
	}
	if db == nil {
		return dberr.NewInterfaceError("database connection must not be nil", nil)
	}

	allLookups, err := normalizePrefetchLookups(lookups, "")
	if err != nil {
		return err
	}
	doneQueries := make(map[string][]Model)
	autoLookups := make(map[string]struct{})
	followedAttrs := make(map[string]struct{})

	for len(allLookups) > 0 {
		lookup := allLookups[0]
		allLookups = allLookups[1:]

		if lookup.Err != nil {
			return lookup.Err
		}
		if _, done := doneQueries[lookup.PrefetchTo]; done {
			if lookup.Queryset != nil {
				return dberr.NewFieldError(fmt.Sprintf("'%s' lookup was already seen with a different queryset. You may need to adjust the ordering of your lookups.", lookup.PrefetchTo), nil)
			}
			continue
		}

		objList := instances
		throughAttrs := strings.Split(lookup.PrefetchThrough, LookupSep)
		toParts := strings.Split(lookup.PrefetchTo, LookupSep)

		for level, throughAttr := range throughAttrs {
			if len(objList) == 0 {
				break
			}
			prefetchTo := strings.Join(toParts[:level+1], LookupSep)
			if cachedList, done := doneQueries[prefetchTo]; done {
				objList = cachedList
				continue
			}

			toAttr := throughAttr
			if level < len(toParts) {
				toAttr = toParts[level]
			}
			asAttr := lookup.ToAttr != "" && level == len(throughAttrs)-1
			isLeaf := level == len(throughAttrs)-1

			firstMeta := objList[0].ModelMeta()
			if firstMeta == nil {
				return dberr.NewFieldError("prefetched model has nil ModelMeta", nil)
			}
			if isLeaf && asAttr {
				if _, conflictErr := firstMeta.GetPrefetchField(toAttr); conflictErr == nil {
					return dberr.NewFieldError(fmt.Sprintf("to_attr=%s conflicts with a field on the %s model.", toAttr, firstMeta.ObjectName), nil)
				}
			}

			relItem, err := firstMeta.GetPrefetchField(throughAttr)
			if err != nil {
				if !isLeaf {
					if cachedObjs, found := collectCachedAttrModels(objList, throughAttr); found {
						doneQueries[prefetchTo] = cachedObjs
						objList = cachedObjs
						continue
					}
				}
				if propObjs, isProp, pErr := collectPropertyModels(objList, throughAttr); isProp {
					if pErr != nil {
						return pErr
					}
					doneQueries[prefetchTo] = propObjs
					objList = propObjs
					continue
				}
				return dberr.NewFieldError(fmt.Sprintf("Cannot find '%s' on %s object, '%s' is an invalid parameter to prefetch_related()", throughAttr, firstMeta.ObjectName, lookup.PrefetchThrough), err)
			}

			var customQS AnyQuerySet
			var customQSs []AnyQuerySet
			if isLeaf && lookup.Queryset != nil {
				customQS = lookup.Queryset
				if customQS.RawQuery() != nil && customQS.RawQuery().ValuesMode {
					return dberr.NewFieldError("Prefetch querysets cannot use raw(), values(), and values_list().", nil)
				}
			}
			if isLeaf && len(lookup.Querysets) > 0 {
				customQSs = lookup.Querysets
			}

			fetchedList, additionalLookups, err := prefetchOneLevel(ctx, db, objList, relItem, lookup.PrefetchThrough, toAttr, asAttr, isLeaf, customQS, customQSs)
			if err != nil {
				return err
			}

			followKey := firstMeta.Label() + "." + throughAttr
			_, isAuto := autoLookups[lookup.PrefetchTo]
			_, alreadyFollowed := followedAttrs[followKey]
			_, donePrefetch := doneQueries[prefetchTo]
			if !(donePrefetch && isAuto && alreadyFollowed) {
				doneQueries[prefetchTo] = fetchedList
				if len(additionalLookups) > 0 {
					anyAdd := make([]any, len(additionalLookups))
					for i, a := range additionalLookups {
						anyAdd[i] = a
					}
					nested, err := normalizePrefetchLookups(anyAdd, prefetchTo)
					if err != nil {
						return err
					}
					for _, n := range nested {
						autoLookups[n.PrefetchTo] = struct{}{}
					}
					allLookups = append(nested, allLookups...)
				}
			}
			followedAttrs[followKey] = struct{}{}
			objList = fetchedList
		}
	}
	return nil
}

func prefetchOneLevel(
	ctx context.Context,
	db *conn.DB,
	instances []Model,
	relItem any,
	throughAttr string,
	toAttr string,
	asAttr bool,
	isLeaf bool,
	customQS AnyQuerySet,
	customQSs []AnyQuerySet,
) ([]Model, []*PrefetchSpec, error) {
	switch rel := relItem.(type) {
	case *ForeignKey:
		return prefetchForwardFK(ctx, db, instances, rel, toAttr, asAttr, customQS)
	case *OneToOneField:
		return prefetchForwardFK(ctx, db, instances, &rel.ForeignKey, toAttr, asAttr, customQS)
	case *ForeignObject:
		return prefetchForwardForeignObject(ctx, db, instances, rel, toAttr, asAttr, customQS)
	case *OneToOneRel:
		return prefetchReverseO2O(ctx, db, instances, rel, toAttr, asAttr, customQS)
	case *ManyToOneRel:
		return prefetchReverseM2O(ctx, db, instances, rel, toAttr, asAttr, customQS)
	case *ManyToManyField:
		if rel.RemoteRel == nil {
			return nil, nil, dberr.NewFieldError(fmt.Sprintf("ManyToManyField %q is not finalized", rel.Name()), nil)
		}
		return prefetchM2M(ctx, db, instances, rel.RemoteRel, false, toAttr, asAttr, customQS)
	case *ManyToManyRel:
		return prefetchM2M(ctx, db, instances, rel, true, toAttr, asAttr, customQS)
	case *GenericForeignKey:
		return prefetchGenericFK(ctx, db, instances, rel, toAttr, asAttr, customQS, customQSs)
	case *GenericRelation:
		return prefetchGenericRelation(ctx, db, instances, rel, toAttr, asAttr, customQS)
	case *GenericRel:
		return prefetchReverseGenericRel(ctx, db, instances, rel, toAttr, asAttr, customQS)
	default:
		return nil, nil, dberr.NewFieldError(fmt.Sprintf("'%s' does not resolve to an item that supports prefetching - this is an invalid parameter to prefetch_related().", throughAttr), nil)
	}
}

func prefetchForwardFK(
	ctx context.Context,
	db *conn.DB,
	instances []Model,
	fk *ForeignKey,
	cacheName string,
	asAttr bool,
	customQS AnyQuerySet,
) ([]Model, []*PrefetchSpec, error) {
	targetMeta := fk.TargetMeta
	targetField := fk.resolveTargetField()
	if targetMeta == nil || targetField == nil {
		return nil, nil, dberr.NewFieldError(fmt.Sprintf("ForeignKey %q has unresolved target", fk.Name()), nil)
	}

	var toFetch []Model
	var alreadyCached []Model
	fkVals := make([]any, 0, len(instances))
	seenVals := make(map[string]struct{})

	for _, inst := range instances {
		if !asAttr && customQS == nil && !inst.State().IsAutoParentCached(fk.Name()) {
			if cached, ok := inst.State().GetCachedField(fk.Name()); ok {
				if cm, ok := cached.(Model); ok && cm != nil {
					alreadyCached = append(alreadyCached, cm)
				}
				continue
			}
		}
		toFetch = append(toFetch, inst)
		val, err := inst.GetFieldValue(fk.Attname())
		if err != nil || val == nil {
			continue
		}
		if n, isWrapper := isNullWrapperEmpty(val); isWrapper && n {
			continue
		}
		k := fmt.Sprintf("%T:%#v", normalizePKForCompare(val), normalizePKForCompare(val))
		if _, seen := seenVals[k]; !seen {
			seenVals[k] = struct{}{}
			fkVals = append(fkVals, val)
		}
	}

	if len(toFetch) == 0 {
		return alreadyCached, nil, nil
	}

	var relModels []Model
	var additionalLookups []*PrefetchSpec
	if len(fkVals) > 0 {
		qs := buildPrefetchBaseQS(db, targetMeta, customQS, true)
		additionalLookups = clonePrefetchSpecs(qs.PrefetchLookups())
		qs.prefetchLookups = nil
		qs.query.ClearOrdering(true, true)
		var err error
		relModels, err = qs.Filter(KV{targetField.Name() + LookupSep + "in": fkVals}).Fetch(ctx)
		if err != nil {
			return nil, nil, err
		}
	}

	byKey := make(map[string]Model, len(relModels))
	for _, rm := range relModels {
		v, _ := rm.GetFieldValue(targetField.Attname())
		k := fmt.Sprintf("%T:%#v", normalizePKForCompare(v), normalizePKForCompare(v))
		byKey[k] = rm
	}

	for _, inst := range toFetch {
		val, err := inst.GetFieldValue(fk.Attname())
		var match Model
		if err == nil && val != nil {
			k := fmt.Sprintf("%T:%#v", normalizePKForCompare(val), normalizePKForCompare(val))
			match = byKey[k]
		}
		if asAttr {
			inst.State().SetCachedField(cacheName, match)
		} else {
			inst.State().SetCachedField(fk.Name(), match)
			if match != nil && fk.RemoteRel != nil && fk.RemoteRel.IsOneToOne() && !fk.RemoteRel.IsHidden() {
				match.State().SetCachedField(fk.RemoteRel.AccessorName(), inst)
			}
		}
	}

	all := append(alreadyCached, relModels...)
	return all, additionalLookups, nil
}

func prefetchReverseO2O(
	ctx context.Context,
	db *conn.DB,
	instances []Model,
	rel *OneToOneRel,
	cacheName string,
	asAttr bool,
	customQS AnyQuerySet,
) ([]Model, []*PrefetchSpec, error) {
	fk, ok := asFK(rel.FieldRel)
	if !ok {
		return nil, nil, dberr.NewFieldError("OneToOneRel field is not a ForeignKey", nil)
	}
	targetField := fk.resolveTargetField()
	if targetField == nil {
		targetField = rel.ModelMeta.PK
	}

	var toFetch []Model
	var alreadyCached []Model
	srcVals := make([]any, 0, len(instances))
	seen := make(map[string]struct{})
	lookupKey := cacheName
	if !asAttr {
		lookupKey = rel.AccessorName()
	}

	for _, inst := range instances {
		if cached, ok := inst.State().GetCachedField(lookupKey); ok {
			if cm, ok := cached.(Model); ok && cm != nil {
				alreadyCached = append(alreadyCached, cm)
			}
			continue
		}
		toFetch = append(toFetch, inst)
		val, err := inst.GetFieldValue(targetField.Attname())
		if err != nil || val == nil {
			continue
		}
		k := fmt.Sprintf("%T:%#v", normalizePKForCompare(val), normalizePKForCompare(val))
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			srcVals = append(srcVals, val)
		}
	}

	if len(toFetch) == 0 {
		return alreadyCached, nil, nil
	}

	var relModels []Model
	var additionalLookups []*PrefetchSpec
	if len(srcVals) > 0 {
		qs := buildPrefetchBaseQS(db, rel.RelatedModel(), customQS, true)
		additionalLookups = clonePrefetchSpecs(qs.PrefetchLookups())
		qs.prefetchLookups = nil
		qs.query.ClearOrdering(true, true)
		var err error
		relModels, err = qs.Filter(KV{fk.Name() + LookupSep + "in": srcVals}).Fetch(ctx)
		if err != nil {
			return nil, nil, err
		}
	}

	byKey := make(map[string]Model, len(relModels))
	instByKey := make(map[string]Model, len(toFetch))
	for _, inst := range toFetch {
		v, _ := inst.GetFieldValue(targetField.Attname())
		instByKey[fmt.Sprintf("%T:%#v", normalizePKForCompare(v), normalizePKForCompare(v))] = inst
	}
	hasChildPrefetch := hasChildPrefetchFor(additionalLookups, fk.Name())
	for _, rm := range relModels {
		v, _ := rm.GetFieldValue(fk.Attname())
		k := fmt.Sprintf("%T:%#v", normalizePKForCompare(v), normalizePKForCompare(v))
		byKey[k] = rm
		if !hasChildPrefetch {
			if parent, ok := instByKey[k]; ok {
				rm.State().SetCachedField(fk.Name(), parent)
			}
		}
	}

	for _, inst := range toFetch {
		v, _ := inst.GetFieldValue(targetField.Attname())
		k := fmt.Sprintf("%T:%#v", normalizePKForCompare(v), normalizePKForCompare(v))
		inst.State().SetCachedField(lookupKey, byKey[k])
	}

	return append(alreadyCached, relModels...), additionalLookups, nil
}

func extractTupleFields(m Model, fields []Field) ([]any, string, bool) {
	vals := make([]any, len(fields))
	keyParts := make([]string, len(fields))
	for i, f := range fields {
		if f == nil {
			return nil, "", false
		}
		raw, err := m.GetFieldValue(f.Attname())
		if err != nil || raw == nil {
			return nil, "", false
		}
		if n, isWrapper := isNullWrapperEmpty(raw); isWrapper && n {
			return nil, "", false
		}
		if u, isNil, uerr := unwrapValue(raw); uerr == nil {
			if isNil {
				return nil, "", false
			}
			raw = u
		}
		norm := normalizePKForCompare(raw)
		vals[i] = raw
		keyParts[i] = fmt.Sprintf("%T:%#v", norm, norm)
	}
	return vals, strings.Join(keyParts, "|"), true
}

func compositeValueKey(vals []any) string {
	parts := make([]string, len(vals))
	for i, v := range vals {
		norm := normalizePKForCompare(v)
		parts[i] = fmt.Sprintf("%T:%#v", norm, norm)
	}
	return strings.Join(parts, "|")
}

func prefetchForwardForeignObject(
	ctx context.Context,
	db *conn.DB,
	instances []Model,
	fo *ForeignObject,
	cacheName string,
	asAttr bool,
	customQS AnyQuerySet,
) ([]Model, []*PrefetchSpec, error) {
	targetMeta := fo.TargetMeta
	pairs := fo.RelatedFields()
	if targetMeta == nil || len(pairs) == 0 {
		return nil, nil, dberr.NewFieldError(fmt.Sprintf("ForeignObject %q has unresolved target", fo.Name()), nil)
	}
	localFields := make([]Field, len(pairs))
	foreignFields := make([]Field, len(pairs))
	for i, p := range pairs {
		localFields[i] = p[0]
		foreignFields[i] = p[1]
	}

	var toFetch []Model
	var alreadyCached []Model
	var tupleVals [][]any
	seenVals := make(map[string]struct{})

	for _, inst := range instances {
		if !asAttr && customQS == nil && !inst.State().IsAutoParentCached(fo.Name()) {
			if cached, ok := inst.State().GetCachedField(fo.Name()); ok {
				if cm, ok := cached.(Model); ok && cm != nil {
					alreadyCached = append(alreadyCached, cm)
				}
				continue
			}
		}
		toFetch = append(toFetch, inst)
		vals, k, ok := extractTupleFields(inst, localFields)
		if !ok {
			continue
		}
		if _, seen := seenVals[k]; !seen {
			seenVals[k] = struct{}{}
			tupleVals = append(tupleVals, vals)
		}
	}

	if len(toFetch) == 0 {
		return alreadyCached, nil, nil
	}

	var relModels []Model
	var additionalLookups []*PrefetchSpec
	if len(tupleVals) > 0 {
		qs := buildPrefetchBaseQS(db, targetMeta, customQS, true)
		additionalLookups = clonePrefetchSpecs(qs.PrefetchLookups())
		qs.prefetchLookups = nil
		qs.query.ClearOrdering(true, true)
		if len(pairs) == 1 {
			singleVals := make([]any, len(tupleVals))
			for i, tv := range tupleVals {
				singleVals[i] = tv[0]
			}
			qs = qs.Filter(KV{foreignFields[0].Name() + LookupSep + "in": singleVals})
		} else {
			lhsExprs := make([]Expression, len(foreignFields))
			for i, ff := range foreignFields {
				lhsExprs[i] = F(ff.Name())
			}
			qs = qs.Filter(&TupleLookup{
				Name:      "in",
				LHSExprs:  lhsExprs,
				RHSTuples: tupleVals,
			})
		}
		if fo.ExtraDescriptorFilter != nil {
			for _, extra := range fo.ExtraDescriptorFilter(nil) {
				qs = qs.Filter(extra)
			}
		}
		var err error
		relModels, err = qs.Fetch(ctx)
		if err != nil {
			return nil, nil, err
		}
	}

	byKey := make(map[string]Model, len(relModels))
	for _, rm := range relModels {
		if _, k, ok := extractTupleFields(rm, foreignFields); ok {
			byKey[k] = rm
		}
	}

	for _, inst := range toFetch {
		var match Model
		if _, k, ok := extractTupleFields(inst, localFields); ok {
			match = byKey[k]
		}
		if asAttr {
			inst.State().SetCachedField(cacheName, match)
		} else {
			inst.State().SetCachedField(fo.Name(), match)
		}
	}

	return append(alreadyCached, relModels...), additionalLookups, nil
}

func prefetchReverseM2O(
	ctx context.Context,
	db *conn.DB,
	instances []Model,
	rel *ManyToOneRel,
	cacheName string,
	asAttr bool,
	customQS AnyQuerySet,
) ([]Model, []*PrefetchSpec, error) {
	if fo, isFO := rel.FieldRel.(*ForeignObject); isFO {
		return prefetchReverseM2OForeignObject(ctx, db, instances, rel, fo, cacheName, asAttr, customQS)
	}
	fk, ok := asFK(rel.FieldRel)
	if !ok {
		return nil, nil, dberr.NewFieldError("ManyToOneRel field is not a ForeignKey", nil)
	}
	targetField := fk.resolveTargetField()
	if targetField == nil {
		targetField = rel.ModelMeta.PK
	}
	storeKey := cacheName
	if !asAttr {
		storeKey = rel.AccessorName()
		if storeKey == "" {
			storeKey = rel.QueryName()
		}
	}

	var toFetch []Model
	var alreadyCached []Model
	srcVals := make([]any, 0, len(instances))
	seen := make(map[string]struct{})
	for _, inst := range instances {
		if cached, ok := inst.State().Prefetched(storeKey); ok {
			alreadyCached = append(alreadyCached, cached...)
			continue
		}
		toFetch = append(toFetch, inst)
		val, err := inst.GetFieldValue(targetField.Attname())
		if err != nil || val == nil {
			continue
		}
		k := fmt.Sprintf("%T:%#v", normalizePKForCompare(val), normalizePKForCompare(val))
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			srcVals = append(srcVals, val)
		}
	}

	if len(toFetch) == 0 {
		return alreadyCached, nil, nil
	}

	var relModels []Model
	var additionalLookups []*PrefetchSpec
	if len(srcVals) > 0 {
		qs := buildPrefetchBaseQS(db, rel.RelatedModel(), customQS, false)
		additionalLookups = clonePrefetchSpecs(qs.PrefetchLookups())
		qs.prefetchLookups = nil
		var err error
		qsDB, err := resolvePrefetchDB(qs, db)
		if err != nil {
			return nil, nil, err
		}
		if err := applyPrefetchWindowAndFilter(qs, qsDB, fk.Name()+LookupSep+"in", srcVals, F(fk.Name())); err != nil {
			return nil, nil, err
		}
		relModels, err = qs.Fetch(ctx)
		if err != nil {
			return nil, nil, err
		}
	}

	instByKey := make(map[string]Model, len(toFetch))
	for _, inst := range toFetch {
		v, _ := inst.GetFieldValue(targetField.Attname())
		instByKey[fmt.Sprintf("%T:%#v", normalizePKForCompare(v), normalizePKForCompare(v))] = inst
	}

	hasChildPrefetch := hasChildPrefetchFor(additionalLookups, fk.Name())
	grouped := make(map[string][]Model)
	for _, rm := range relModels {
		v, _ := rm.GetFieldValue(fk.Attname())
		k := fmt.Sprintf("%T:%#v", normalizePKForCompare(v), normalizePKForCompare(v))
		grouped[k] = append(grouped[k], rm)
		if !hasChildPrefetch {
			if parent, ok := instByKey[k]; ok {
				if _, cached := rm.State().GetCachedField(fk.Name()); !cached {
					rm.State().SetCachedField(fk.Name(), parent)
				}
			}
		}
	}

	for _, inst := range toFetch {
		v, _ := inst.GetFieldValue(targetField.Attname())
		k := fmt.Sprintf("%T:%#v", normalizePKForCompare(v), normalizePKForCompare(v))
		list := grouped[k]
		if list == nil {
			list = []Model{}
		}
		inst.State().SetPrefetched(storeKey, list)
	}

	return append(alreadyCached, relModels...), additionalLookups, nil
}

func prefetchReverseM2OForeignObject(
	ctx context.Context,
	db *conn.DB,
	instances []Model,
	rel *ManyToOneRel,
	fo *ForeignObject,
	cacheName string,
	asAttr bool,
	customQS AnyQuerySet,
) ([]Model, []*PrefetchSpec, error) {
	pairs := fo.RelatedFields()
	if len(pairs) == 0 {
		return nil, nil, dberr.NewFieldError(fmt.Sprintf("ForeignObject %q has no related field pairs", fo.Name()), nil)
	}
	localFields := make([]Field, len(pairs))
	foreignFields := make([]Field, len(pairs))
	for i, p := range pairs {
		localFields[i] = p[0]
		foreignFields[i] = p[1]
	}

	storeKey := cacheName
	if !asAttr {
		storeKey = rel.AccessorName()
		if storeKey == "" {
			storeKey = rel.QueryName()
		}
	}

	var toFetch []Model
	var alreadyCached []Model
	var srcTuples [][]any
	seen := make(map[string]struct{})
	for _, inst := range instances {
		if cached, ok := inst.State().Prefetched(storeKey); ok {
			alreadyCached = append(alreadyCached, cached...)
			continue
		}
		toFetch = append(toFetch, inst)
		vals, k, ok := extractTupleFields(inst, foreignFields)
		if !ok {
			continue
		}
		if _, exists := seen[k]; !exists {
			seen[k] = struct{}{}
			srcTuples = append(srcTuples, vals)
		}
	}

	if len(toFetch) == 0 {
		return alreadyCached, nil, nil
	}

	var relModels []Model
	var additionalLookups []*PrefetchSpec
	if len(srcTuples) > 0 {
		qs := buildPrefetchBaseQS(db, rel.RelatedModel(), customQS, false)
		additionalLookups = clonePrefetchSpecs(qs.PrefetchLookups())
		qs.prefetchLookups = nil
		var filterVal any = srcTuples
		if len(pairs) == 1 {
			single := make([]any, len(srcTuples))
			for i, tv := range srcTuples {
				single[i] = tv[0]
			}
			filterVal = single
		}
		qs = qs.Filter(KV{fo.Name() + LookupSep + "in": filterVal})
		var err error
		relModels, err = qs.Fetch(ctx)
		if err != nil {
			return nil, nil, err
		}
	}

	instByKey := make(map[string]Model, len(toFetch))
	for _, inst := range toFetch {
		if _, k, ok := extractTupleFields(inst, foreignFields); ok {
			instByKey[k] = inst
		}
	}

	hasChildPrefetch := hasChildPrefetchFor(additionalLookups, fo.Name())
	grouped := make(map[string][]Model)
	for _, rm := range relModels {
		if _, k, ok := extractTupleFields(rm, localFields); ok {
			grouped[k] = append(grouped[k], rm)
			if !hasChildPrefetch {
				if parent, exists := instByKey[k]; exists {
					if _, cached := rm.State().GetCachedField(fo.Name()); !cached {
						rm.State().SetCachedField(fo.Name(), parent)
					}
				}
			}
		}
	}

	for _, inst := range toFetch {
		var list []Model
		if _, k, ok := extractTupleFields(inst, foreignFields); ok {
			list = grouped[k]
		}
		if list == nil {
			list = []Model{}
		}
		inst.State().SetPrefetched(storeKey, list)
	}

	return append(alreadyCached, relModels...), additionalLookups, nil
}

func prefetchM2M(
	ctx context.Context,
	db *conn.DB,
	instances []Model,
	rel *ManyToManyRel,
	reverse bool,
	cacheName string,
	asAttr bool,
	customQS AnyQuerySet,
) ([]Model, []*PrefetchSpec, error) {
	m2m := rel.FieldRel
	fromRel, toRel := m2m.throughLinkFields()
	if fromRel == nil || toRel == nil {
		return nil, nil, dberr.NewFieldError(fmt.Sprintf("could not resolve through link fields for %s", m2m.Name()), nil)
	}

	var targetMeta *ModelMeta
	var queryFieldName string
	var defaultCacheName string
	var sourceRel RelatedField
	if !reverse {
		targetMeta = rel.ModelMeta
		queryFieldName = rel.QueryName()
		defaultCacheName = m2m.Name()
		sourceRel = fromRel
	} else {
		targetMeta = rel.RelatedModelMeta
		queryFieldName = m2m.Name()
		defaultCacheName = rel.AccessorName()
		if defaultCacheName == "" {
			defaultCacheName = rel.QueryName()
		}
		sourceRel = toRel
	}

	storeKey := cacheName
	if !asAttr {
		storeKey = defaultCacheName
	}

	pairs := sourceRel.RelatedFields()
	if len(pairs) == 0 {
		return nil, nil, dberr.NewFieldError(fmt.Sprintf("prefetch M2M could not resolve link pairs for %s", sourceRel.Name()), nil)
	}
	localFields := make([]Field, len(pairs))
	foreignFields := make([]Field, len(pairs))
	for i, p := range pairs {
		localFields[i] = p[0]
		foreignFields[i] = p[1]
	}

	var toFetch []Model
	var alreadyCached []Model
	var srcVals []any
	var srcTuples [][]any
	seen := make(map[string]struct{})
	for _, inst := range instances {
		if cached, ok := inst.State().Prefetched(storeKey); ok {
			alreadyCached = append(alreadyCached, cached...)
			continue
		}
		toFetch = append(toFetch, inst)
		vals, k, ok := extractTupleFields(inst, foreignFields)
		if !ok {
			continue
		}
		if _, exists := seen[k]; !exists {
			seen[k] = struct{}{}
			if len(pairs) == 1 {
				srcVals = append(srcVals, vals[0])
			} else {
				srcTuples = append(srcTuples, vals)
			}
		}
	}

	if len(toFetch) == 0 {
		return alreadyCached, nil, nil
	}

	if (len(pairs) == 1 && len(srcVals) == 0) || (len(pairs) > 1 && len(srcTuples) == 0) {
		for _, inst := range toFetch {
			inst.State().SetPrefetched(storeKey, []Model{})
		}
		return alreadyCached, nil, nil
	}

	qs := buildPrefetchBaseQS(db, targetMeta, customQS, false)
	additionalLookups := clonePrefetchSpecs(qs.PrefetchLookups())
	qs.prefetchLookups = nil
	qsDB, err := resolvePrefetchDB(qs, db)
	if err != nil {
		return nil, nil, err
	}

	if len(pairs) == 1 {
		filterPath := queryFieldName + LookupSep + foreignFields[0].Name() + LookupSep + "in"
		if err := qs.query.AddQWithReuse(Q(Predicate{Path: filterPath, Value: srcVals}), true); err != nil {
			return nil, nil, err
		}
	} else {
		filterPath := queryFieldName + LookupSep + "in"
		if err := qs.query.AddQWithReuse(Q(Predicate{Path: filterPath, Value: srcTuples}), true); err != nil {
			return nil, nil, err
		}
	}

	// Identify the through table alias in qs.query so we can select source link column(s) alongside target columns.
	q := qs.query
	throughTable := rel.Through.GetConcreteModel().DBTable
	if sourceRel.ModelMeta() != nil {
		throughTable = sourceRel.ModelMeta().GetConcreteModel().DBTable
	}
	aliases := q.TableMap[throughTable]
	if len(aliases) == 0 {
		return nil, nil, dberr.NewFieldError(fmt.Sprintf("prefetch M2M could not locate through table alias for %s", throughTable), nil)
	}
	throughAlias := aliases[len(aliases)-1]
	if err := applyPrefetchWindowOnly(qs, qsDB, NewCol(throughAlias, localFields[0], localFields[0])); err != nil {
		return nil, nil, err
	}

	qn := qsDB.Backend().Operations().QuoteName
	extraKeys := make([]string, len(localFields))
	for i, lf := range localFields {
		ek := "_prefetch_related_val"
		if i > 0 || len(localFields) > 1 {
			ek = fmt.Sprintf("_prefetch_related_val_%d", i)
		}
		extraKeys[i] = ek
		q.ExtraSelect[ek] = ExtraSelectItem{
			SQL: fmt.Sprintf("%s.%s", qn(throughAlias), qn(lf.Column())),
		}
		q.ExtraSelectOrder = append(q.ExtraSelectOrder, ek)
	}

	relModels, extraRows, err := materializeQueryModels(ctx, qsDB, q)
	if err != nil {
		return nil, nil, err
	}

	grouped := make(map[string][]Model)
	for i, rm := range relModels {
		if i >= len(extraRows) {
			break
		}
		rowVals := make([]any, len(extraKeys))
		for j, ek := range extraKeys {
			rawSrc := extraRows[i][ek]
			if foreignFields[j] != nil {
				if conv, cErr := foreignFields[j].FromDBValue(rawSrc, nil, qsDB.Backend()); cErr == nil {
					rawSrc = conv
				}
			}
			rowVals[j] = rawSrc
		}
		k := compositeValueKey(rowVals)
		grouped[k] = append(grouped[k], rm)
	}

	for _, inst := range toFetch {
		var list []Model
		if _, k, ok := extractTupleFields(inst, foreignFields); ok {
			list = grouped[k]
		}
		if list == nil {
			list = []Model{}
		}
		inst.State().SetPrefetched(storeKey, list)
	}

	return append(alreadyCached, relModels...), additionalLookups, nil
}

func buildPrefetchBaseQS(db *conn.DB, meta *ModelMeta, customQS AnyQuerySet, useBaseManager bool) *QuerySet[Model] {
	if customQS != nil {
		base := customQS.CloneAny().toModelQS()
		if base.db == nil && base.usingAlias == "" && db != nil {
			base = base.UsingDB(db)
		} else if resolved, err := base.resolveDB(); err == nil && resolved != nil {
			base.db = resolved
		}
		return base
	}
	if useBaseManager {
		return NewBaseManager[Model](db, meta).GetQuerySet()
	}
	return NewManager[Model](db, meta).GetQuerySet()
}

func resolvePrefetchDB(qs *QuerySet[Model], fallback *conn.DB) (*conn.DB, error) {
	if qs != nil && (qs.db != nil || (qs.conns != nil && qs.usingAlias != "")) {
		return qs.resolveDB()
	}
	return fallback, nil
}

func hasChildPrefetchFor(lookups []*PrefetchSpec, fieldName string) bool {
	for _, spec := range lookups {
		if spec == nil {
			continue
		}
		if spec.PrefetchThrough == fieldName || strings.HasPrefix(spec.PrefetchThrough, fieldName+LookupSep) {
			if spec.ToAttr == "" || strings.Contains(spec.PrefetchThrough, LookupSep) {
				return true
			}
		}
	}
	return false
}

func applyPrefetchWindowAndFilter(qs *QuerySet[Model], qsDB *conn.DB, filterPath string, vals any, partitionExpr Expression) error {
	if err := applyPrefetchWindowOnly(qs, qsDB, partitionExpr); err != nil {
		return err
	}
	return qs.query.AddQWithReuse(Q(Predicate{Path: filterPath, Value: vals}), true)
}

func applyPrefetchWindowOnly(qs *QuerySet[Model], qsDB *conn.DB, partitionExpr Expression) error {
	if qs == nil || qs.query == nil {
		return nil
	}
	q := qs.query
	if q.LowMark == 0 && q.HighMark == nil {
		return nil
	}
	if qsDB == nil || qsDB.Backend() == nil || qsDB.Backend().Features() == nil || !qsDB.Backend().Features().SupportsOverClause() {
		return dberr.NewNotSupportedError("Prefetching from a limited queryset is only supported on backends that support window functions.", nil)
	}
	lowMark, highMark := q.LowMark, q.HighMark
	q.LowMark = 0
	q.HighMark = nil

	compiler := NewSQLCompiler(q, qsDB.Backend())
	orderByItems, err := compiler.GetOrderBy()
	if err != nil {
		return err
	}
	obExprs := make([]any, 0, len(orderByItems))
	for _, ob := range orderByItems {
		if ob.Expr != nil {
			obExprs = append(obExprs, ob.Expr)
		}
	}
	if partitionExpr != nil {
		resolvedPart, err := partitionExpr.ResolveExpression(q, true, nil, false, false)
		if err != nil {
			return err
		}
		partitionExpr = resolvedPart
	}
	win := NewWindow(RowNumber(), WithPartitionBy(partitionExpr), WithWindowOrderBy(obExprs...))
	if lowMark > 0 {
		gtCtor, _ := lookupRegistryLookup("gt")
		q.Where.Add(gtCtor(win, NewValue(lowMark)), "AND")
	}
	if highMark != nil {
		lteCtor, _ := lookupRegistryLookup("lte")
		q.Where.Add(lteCtor(win, NewValue(*highMark)), "AND")
	}
	return nil
}

func collectCachedAttrModels(instances []Model, attr string) ([]Model, bool) {
	var out []Model
	foundAny := false
	for _, inst := range instances {
		if inst == nil {
			continue
		}
		state := inst.State()
		if list, ok := state.Prefetched(attr); ok {
			foundAny = true
			for _, m := range list {
				if m != nil {
					out = append(out, m)
				}
			}
			continue
		}
		if val, ok := state.GetCachedField(attr); ok {
			foundAny = true
			if m, ok := val.(Model); ok && m != nil {
				out = append(out, m)
			}
		}
	}
	return out, foundAny
}

func collectPropertyModels(instances []Model, attr string) ([]Model, bool, error) {
	if len(instances) == 0 || instances[0] == nil || instances[0].ModelMeta() == nil {
		return nil, false, nil
	}
	meta := instances[0].ModelMeta()
	if _, ok, _ := meta.GetProperty(instances[0], attr); !ok {
		return nil, false, nil
	}
	var out []Model
	for _, inst := range instances {
		if inst == nil {
			continue
		}
		val, _, err := meta.GetProperty(inst, attr)
		if err != nil {
			return nil, true, err
		}
		if val == nil {
			continue
		}
		if m, ok := val.(Model); ok {
			if m != nil {
				out = append(out, m)
			}
			continue
		}
		rv := reflect.ValueOf(val)
		if rv.Kind() == reflect.Slice {
			for i := 0; i < rv.Len(); i++ {
				elem := rv.Index(i).Interface()
				if m, ok := elem.(Model); ok && m != nil {
					out = append(out, m)
				}
			}
		}
	}
	return out, true, nil
}

func normalizePKString(v any) string {
	u, isNil, err := unwrapValue(v)
	if err != nil || isNil || u == nil {
		return ""
	}
	return fmt.Sprint(normalizePKForCompare(u))
}

func prefetchGenericFK(
	ctx context.Context,
	db *conn.DB,
	instances []Model,
	gfk *GenericForeignKey,
	cacheName string,
	asAttr bool,
	customQS AnyQuerySet,
	customQSs []AnyQuerySet,
) ([]Model, []*PrefetchSpec, error) {
	storeKey := gfk.Name
	if asAttr {
		storeKey = cacheName
	}

	customByModel := make(map[*ModelMeta]AnyQuerySet, len(customQSs))
	for _, cqs := range customQSs {
		if cqs != nil && cqs.ModelMeta() != nil {
			customByModel[cqs.ModelMeta()] = cqs
			customByModel[cqs.ModelMeta().GetConcreteModel()] = cqs
		}
	}

	var toFetch []Model
	var alreadyCached []Model
	byCT := make(map[int64][]string)
	seenByCT := make(map[int64]map[string]struct{})
	instKeys := make(map[Model]struct {
		ctID int64
		pk   string
	})

	for _, inst := range instances {
		if !asAttr {
			if cached, ok := inst.State().GetCachedField(gfk.Name); ok {
				if cm, ok := cached.(Model); ok && cm != nil {
					alreadyCached = append(alreadyCached, cm)
				}
				continue
			}
		}
		toFetch = append(toFetch, inst)
		ctRaw, err1 := inst.GetFieldValue(gfk.ContentTypeFieldName)
		fkRaw, err2 := inst.GetFieldValue(gfk.ObjectIDFieldName)
		if err1 != nil || err2 != nil {
			continue
		}
		ctUnwrapped, ctNil, _ := unwrapValue(ctRaw)
		fkStr := normalizePKString(fkRaw)
		if ctNil || ctUnwrapped == nil || fkStr == "" {
			continue
		}
		ctID, err := toInt64Value(ctUnwrapped)
		if err != nil || ctID == 0 {
			continue
		}
		instKeys[inst] = struct {
			ctID int64
			pk   string
		}{ctID: ctID, pk: fkStr}
		if seenByCT[ctID] == nil {
			seenByCT[ctID] = make(map[string]struct{})
		}
		if _, seen := seenByCT[ctID][fkStr]; !seen {
			seenByCT[ctID][fkStr] = struct{}{}
			byCT[ctID] = append(byCT[ctID], fkStr)
		}
	}

	if len(toFetch) == 0 {
		return alreadyCached, nil, nil
	}

	var reg *Registry
	if len(instances) > 0 && instances[0].ModelMeta() != nil {
		reg = instances[0].ModelMeta().registry
	}
	if reg == nil {
		reg = DefaultRegistry
	}

	type ctKey struct {
		ctID int64
		pk   string
	}
	resolved := make(map[ctKey]Model)
	var allFetched []Model

	for ctID, pks := range byCT {
		ct, err := GetContentTypeByID(ctx, db, reg, ctID)
		if err != nil {
			return nil, nil, err
		}
		targetMeta, ok := reg.GetModel(ct.AppLabel, ct.Model)
		if !ok || targetMeta == nil {
			return nil, nil, dberr.NewFieldError(fmt.Sprintf("unknown ContentType %s.%s", ct.AppLabel, ct.Model), nil)
		}
		modelQS := customQS
		if len(customByModel) > 0 {
			if specific, ok := customByModel[targetMeta]; ok {
				modelQS = specific
			} else if specific, ok := customByModel[targetMeta.GetConcreteModel()]; ok {
				modelQS = specific
			}
		}
		qs := buildPrefetchBaseQS(db, targetMeta, modelQS, true)
		qs.prefetchLookups = nil
		pkField := targetMeta.PK
		prepPKs := make([]any, 0, len(pks))
		for _, p := range pks {
			if pkField != nil {
				if pv, pErr := pkField.GetPrepValue(p); pErr == nil {
					prepPKs = append(prepPKs, pv)
					continue
				}
			}
			prepPKs = append(prepPKs, p)
		}
		rows, err := qs.Filter(KV{"pk__in": prepPKs}).Fetch(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, rm := range rows {
			resolved[ctKey{ctID: ctID, pk: normalizePKString(rm.PK())}] = rm
			allFetched = append(allFetched, rm)
		}
	}

	for _, inst := range toFetch {
		k, ok := instKeys[inst]
		var match Model
		if ok {
			match = resolved[ctKey{ctID: k.ctID, pk: k.pk}]
		}
		inst.State().SetCachedField(storeKey, match)
	}

	return append(alreadyCached, allFetched...), nil, nil
}

func prefetchGenericRelation(
	ctx context.Context,
	db *conn.DB,
	instances []Model,
	gr *GenericRelation,
	cacheName string,
	asAttr bool,
	customQS AnyQuerySet,
) ([]Model, []*PrefetchSpec, error) {
	storeKey := gr.Name
	if asAttr {
		storeKey = cacheName
	}

	var toFetch []Model
	var alreadyCached []Model
	for _, inst := range instances {
		if cached, ok := inst.State().Prefetched(storeKey); ok {
			alreadyCached = append(alreadyCached, cached...)
			continue
		}
		toFetch = append(toFetch, inst)
	}

	if len(toFetch) == 0 {
		return alreadyCached, nil, nil
	}

	type ctGroup struct {
		ctID  int64
		gr    *GenericRelation
		pks   []any
		seen  map[string]struct{}
	}
	groupsByCT := make(map[int64]*ctGroup)
	var ctOrder []int64
	instCT := make(map[Model]int64, len(toFetch))
	var targetMeta *ModelMeta

	for _, inst := range toFetch {
		pkStr := normalizePKString(inst.PK())
		if pkStr == "" {
			continue
		}
		srcMeta := inst.ModelMeta()
		instGR := gr
		if srcMeta != nil {
			if found := srcMeta.GetGenericRelation(gr.Name); found != nil {
				instGR = found
			}
		}
		if targetMeta == nil {
			tm := instGR.TargetMeta
			if tm == nil && srcMeta != nil && srcMeta.registry != nil {
				if r, err := srcMeta.registry.resolveTargetLocked(srcMeta.AppLabel, srcMeta, instGR.TargetModel); err == nil {
					tm = r
					instGR.TargetMeta = r
				}
			}
			targetMeta = tm
		}
		ctSource := srcMeta
		if instGR.ForConcreteModel && srcMeta != nil {
			ctSource = srcMeta.GetConcreteModel()
		}
		ct, err := GetOrCreateContentTypeForModel(ctx, db, ctSource)
		if err != nil {
			return nil, nil, err
		}
		instCT[inst] = ct.ID
		grp, ok := groupsByCT[ct.ID]
		if !ok {
			grp = &ctGroup{
				ctID: ct.ID,
				gr:   instGR,
				seen: make(map[string]struct{}),
			}
			groupsByCT[ct.ID] = grp
			ctOrder = append(ctOrder, ct.ID)
		}
		if _, exists := grp.seen[pkStr]; !exists {
			grp.seen[pkStr] = struct{}{}
			grp.pks = append(grp.pks, inst.PK())
		}
	}

	if len(ctOrder) == 0 {
		for _, inst := range toFetch {
			inst.State().SetPrefetched(storeKey, []Model{})
		}
		return alreadyCached, nil, nil
	}
	if targetMeta == nil {
		return nil, nil, dberr.NewFieldError(fmt.Sprintf("GenericRelation %q target %q is not resolved", gr.Name, gr.TargetModel), nil)
	}

	qs := buildPrefetchBaseQS(db, targetMeta, customQS, false)
	additionalLookups := clonePrefetchSpecs(qs.PrefetchLookups())
	qs.prefetchLookups = nil

	var orQ *QNode
	for _, ctID := range ctOrder {
		grp := groupsByCT[ctID]
		ctLookup := strings.TrimSuffix(grp.gr.ContentTypeFieldName, "_id") + LookupSep + "pk"
		clause := Q(KV{
			ctLookup:                          ctID,
			grp.gr.ObjectIDFieldName + "__in": grp.pks,
		})
		if orQ == nil {
			orQ = clause
		} else {
			orQ = Or(orQ, clause)
		}
	}
	if err := qs.query.AddQWithReuse(orQ, true); err != nil {
		return nil, nil, err
	}
	relModels, err := qs.Fetch(ctx)
	if err != nil {
		return nil, nil, err
	}

	type ctPKKey struct {
		ctID int64
		pk   string
	}
	grouped := make(map[ctPKKey][]Model)
	for _, rm := range relModels {
		ctRaw, _ := rm.GetFieldValue(gr.ContentTypeFieldName)
		ctUnwrapped, ctNil, _ := unwrapValue(ctRaw)
		var ctID int64
		if !ctNil && ctUnwrapped != nil {
			ctID, _ = toInt64Value(ctUnwrapped)
		}
		v, _ := rm.GetFieldValue(gr.ObjectIDFieldName)
		k := ctPKKey{ctID: ctID, pk: normalizePKString(v)}
		grouped[k] = append(grouped[k], rm)
	}
	for _, inst := range toFetch {
		ctID := instCT[inst]
		k := ctPKKey{ctID: ctID, pk: normalizePKString(inst.PK())}
		list := grouped[k]
		if list == nil {
			list = []Model{}
		}
		inst.State().SetPrefetched(storeKey, list)
	}

	return append(alreadyCached, relModels...), additionalLookups, nil
}

func prefetchReverseGenericRel(
	ctx context.Context,
	db *conn.DB,
	instances []Model,
	rgr *GenericRel,
	cacheName string,
	asAttr bool,
	customQS AnyQuerySet,
) ([]Model, []*PrefetchSpec, error) {
	gr := rgr.GenericRelation
	storeKey := gr.RelatedQueryName
	if asAttr {
		storeKey = cacheName
	}

	ctSource := rgr.SourceMeta
	if gr.ForConcreteModel {
		ctSource = rgr.SourceMeta.GetConcreteModel()
	}
	ct, err := GetOrCreateContentTypeForModel(ctx, db, ctSource)
	if err != nil {
		return nil, nil, err
	}

	var toFetch []Model
	var alreadyCached []Model
	var pks []any
	seenPK := make(map[string]struct{})
	pkField := rgr.SourceMeta.PK
	for _, inst := range instances {
		if cached, ok := inst.State().Prefetched(storeKey); ok {
			alreadyCached = append(alreadyCached, cached...)
			continue
		}
		toFetch = append(toFetch, inst)
		ctRaw, err1 := inst.GetFieldValue(gr.ContentTypeFieldName)
		fkRaw, err2 := inst.GetFieldValue(gr.ObjectIDFieldName)
		if err1 != nil || err2 != nil {
			continue
		}
		ctUnwrapped, ctNil, _ := unwrapValue(ctRaw)
		fkStr := normalizePKString(fkRaw)
		if ctNil || ctUnwrapped == nil || fkStr == "" {
			continue
		}
		ctID, cErr := toInt64Value(ctUnwrapped)
		if cErr != nil || ctID != ct.ID {
			continue
		}
		if _, seen := seenPK[fkStr]; !seen {
			seenPK[fkStr] = struct{}{}
			if pkField != nil {
				if pv, pErr := pkField.GetPrepValue(fkStr); pErr == nil {
					pks = append(pks, pv)
					continue
				}
			}
			pks = append(pks, fkStr)
		}
	}

	if len(toFetch) == 0 {
		return alreadyCached, nil, nil
	}

	var relModels []Model
	var additionalLookups []*PrefetchSpec
	if len(pks) > 0 {
		qs := buildPrefetchBaseQS(db, rgr.SourceMeta, customQS, false)
		additionalLookups = clonePrefetchSpecs(qs.PrefetchLookups())
		qs.prefetchLookups = nil
		relModels, err = qs.Filter(KV{"pk__in": pks}).Fetch(ctx)
		if err != nil {
			return nil, nil, err
		}
	}

	byPK := make(map[string]Model, len(relModels))
	for _, rm := range relModels {
		byPK[normalizePKString(rm.PK())] = rm
	}

	for _, inst := range toFetch {
		ctRaw, err1 := inst.GetFieldValue(gr.ContentTypeFieldName)
		fkRaw, err2 := inst.GetFieldValue(gr.ObjectIDFieldName)
		var list []Model
		if err1 == nil && err2 == nil {
			ctUnwrapped, ctNil, _ := unwrapValue(ctRaw)
			if !ctNil && ctUnwrapped != nil {
				if ctID, cErr := toInt64Value(ctUnwrapped); cErr == nil && ctID == ct.ID {
					if m, ok := byPK[normalizePKString(fkRaw)]; ok && m != nil {
						list = []Model{m}
					}
				}
			}
		}
		if list == nil {
			list = []Model{}
		}
		inst.State().SetPrefetched(storeKey, list)
	}

	return append(alreadyCached, relModels...), additionalLookups, nil
}

// PrefetchResult holds the prefetched QuerySet and key extractors returned by GetPrefetchQuerysets.
type PrefetchResult struct {
	QuerySet     *QuerySet[Model]
	RelObjAttr   func(Model) any
	InstanceAttr func(Model) any
	Single       bool
	CacheName    string
	IsDescriptor bool
}

func validatePrefetchQuerysetsArg(querysets []AnyQuerySet) (AnyQuerySet, error) {
	if len(querysets) == 0 {
		return nil, nil
	}
	if len(querysets) != 1 {
		return nil, dberr.NewFieldError("querysets argument of get_prefetch_querysets() should have a length of 1.", nil)
	}
	return querysets[0], nil
}

// GetPrefetchQuerysets returns the prefetch QuerySet and key functions for a forward ForeignKey/OneToOneField.
func (f *ForeignKey) GetPrefetchQuerysets(db *conn.DB, instances []Model, querysets ...AnyQuerySet) (PrefetchResult, error) {
	customQS, err := validatePrefetchQuerysetsArg(querysets)
	if err != nil {
		return PrefetchResult{}, err
	}
	tf := f.resolveTargetField()
	if f.TargetMeta == nil || tf == nil {
		return PrefetchResult{}, dberr.NewFieldError(fmt.Sprintf("ForeignKey %q has unresolved target", f.Name()), nil)
	}
	qs := buildPrefetchBaseQS(db, f.TargetMeta, customQS, true)
	qs.query.ClearOrdering(true, true)
	vals := make([]any, 0, len(instances))
	for _, inst := range instances {
		if v, gErr := inst.GetFieldValue(f.Attname()); gErr == nil && v != nil {
			if n, isWrapper := isNullWrapperEmpty(v); !isWrapper || !n {
				vals = append(vals, v)
			}
		}
	}
	if len(vals) == 0 {
		qs = qs.None()
	} else {
		qs = qs.Filter(KV{tf.Name() + LookupSep + "in": vals})
	}
	return PrefetchResult{
		QuerySet:     qs,
		RelObjAttr:   func(m Model) any { v, _ := m.GetFieldValue(tf.Attname()); return normalizePKForCompare(v) },
		InstanceAttr: func(m Model) any { v, _ := m.GetFieldValue(f.Attname()); return normalizePKForCompare(v) },
		Single:       true,
		CacheName:    f.Name(),
	}, nil
}

// GetPrefetchQueryset is a deprecated alias for GetPrefetchQuerysets matching Django 5.2.
func (f *ForeignKey) GetPrefetchQueryset(db *conn.DB, instances []Model, queryset ...AnyQuerySet) (PrefetchResult, error) {
	return f.GetPrefetchQuerysets(db, instances, queryset...)
}

// GetPrefetchQuerysets returns the prefetch QuerySet and key functions for a reverse OneToOneRel.
func (r *OneToOneRel) GetPrefetchQuerysets(db *conn.DB, instances []Model, querysets ...AnyQuerySet) (PrefetchResult, error) {
	customQS, err := validatePrefetchQuerysetsArg(querysets)
	if err != nil {
		return PrefetchResult{}, err
	}
	fk, ok := asFK(r.FieldRel)
	if !ok {
		return PrefetchResult{}, dberr.NewFieldError("OneToOneRel field is not a ForeignKey", nil)
	}
	tf := fk.resolveTargetField()
	if tf == nil {
		tf = r.ModelMeta.PK
	}
	qs := buildPrefetchBaseQS(db, r.RelatedModel(), customQS, true)
	qs.query.ClearOrdering(true, true)
	vals := make([]any, 0, len(instances))
	for _, inst := range instances {
		if v, gErr := inst.GetFieldValue(tf.Attname()); gErr == nil && v != nil {
			vals = append(vals, v)
		}
	}
	if len(vals) == 0 {
		qs = qs.None()
	} else {
		qs = qs.Filter(KV{fk.Name() + LookupSep + "in": vals})
	}
	return PrefetchResult{
		QuerySet:     qs,
		RelObjAttr:   func(m Model) any { v, _ := m.GetFieldValue(fk.Attname()); return normalizePKForCompare(v) },
		InstanceAttr: func(m Model) any { v, _ := m.GetFieldValue(tf.Attname()); return normalizePKForCompare(v) },
		Single:       true,
		CacheName:    r.AccessorName(),
	}, nil
}

// GetPrefetchQueryset is a deprecated alias for GetPrefetchQuerysets matching Django 5.2.
func (r *OneToOneRel) GetPrefetchQueryset(db *conn.DB, instances []Model, queryset ...AnyQuerySet) (PrefetchResult, error) {
	return r.GetPrefetchQuerysets(db, instances, queryset...)
}

// GetPrefetchQuerysets returns the prefetch QuerySet and key functions for a reverse RelatedManager.
func (m *RelatedManager) GetPrefetchQuerysets(instances []Model, querysets ...AnyQuerySet) (PrefetchResult, error) {
	customQS, err := validatePrefetchQuerysetsArg(querysets)
	if err != nil {
		return PrefetchResult{}, err
	}
	tf := m.fk.resolveTargetField()
	if tf == nil {
		tf = m.rel.ModelMeta.PK
	}
	qs := buildPrefetchBaseQS(m.db, m.rel.RelatedModel(), customQS, false)
	vals := make([]any, 0, len(instances))
	for _, inst := range instances {
		if v, gErr := inst.GetFieldValue(tf.Attname()); gErr == nil && v != nil {
			vals = append(vals, v)
		}
	}
	if len(vals) == 0 {
		qs = qs.None()
	} else {
		qs = qs.Filter(KV{m.fk.Name() + LookupSep + "in": vals})
	}
	return PrefetchResult{
		QuerySet:     qs,
		RelObjAttr:   func(obj Model) any { v, _ := obj.GetFieldValue(m.fk.Attname()); return normalizePKForCompare(v) },
		InstanceAttr: func(obj Model) any { v, _ := obj.GetFieldValue(tf.Attname()); return normalizePKForCompare(v) },
		Single:       false,
		CacheName:    m.cacheName,
		IsDescriptor: false,
	}, nil
}

// GetPrefetchQueryset is a deprecated alias for GetPrefetchQuerysets matching Django 5.2.
func (m *RelatedManager) GetPrefetchQueryset(instances []Model, queryset ...AnyQuerySet) (PrefetchResult, error) {
	return m.GetPrefetchQuerysets(instances, queryset...)
}

// GetPrefetchQuerysets returns the prefetch QuerySet and key functions for a ManyRelatedManager.
func (m *ManyRelatedManager) GetPrefetchQuerysets(instances []Model, querysets ...AnyQuerySet) (PrefetchResult, error) {
	customQS, err := validatePrefetchQuerysetsArg(querysets)
	if err != nil {
		return PrefetchResult{}, err
	}
	var tf Field
	if fr := m.sourceField.ForeignRelatedFields(); len(fr) > 0 {
		tf = fr[0]
	}
	if tf == nil {
		tf = m.instance.ModelMeta().PK
	}
	qs := buildPrefetchBaseQS(m.db, m.targetModel, customQS, false)
	vals := make([]any, 0, len(instances))
	for _, inst := range instances {
		if v, gErr := inst.GetFieldValue(tf.Attname()); gErr == nil && v != nil {
			vals = append(vals, v)
		}
	}
	if len(vals) == 0 {
		qs = qs.None()
	} else {
		qs = qs.Filter(KV{m.queryFieldName + LookupSep + tf.Name() + LookupSep + "in": vals})
	}
	return PrefetchResult{
		QuerySet:     qs,
		InstanceAttr: func(obj Model) any { v, _ := obj.GetFieldValue(tf.Attname()); return normalizePKForCompare(v) },
		Single:       false,
		CacheName:    m.prefetchCacheName,
		IsDescriptor: false,
	}, nil
}

// GetPrefetchQueryset is a deprecated alias for GetPrefetchQuerysets matching Django 5.2.
func (m *ManyRelatedManager) GetPrefetchQueryset(instances []Model, queryset ...AnyQuerySet) (PrefetchResult, error) {
	return m.GetPrefetchQuerysets(instances, queryset...)
}

func clonePrefetchSpecs(in []*PrefetchSpec) []*PrefetchSpec {
	if len(in) == 0 {
		return nil
	}
	out := make([]*PrefetchSpec, len(in))
	for i, p := range in {
		out[i] = p.clone()
	}
	return out
}
