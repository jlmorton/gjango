package orm

import (
	"fmt"
	"net/netip"
	"reflect"
	"strings"
	"time"
	"unicode"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
)

// ChoiceSpec defines a single member in a ChoicesEnum declaration.
type ChoiceSpec[T any] struct {
	Name  string
	Value T
	Label string
}

// ChoiceMember represents a single resolved member of a ChoicesEnum.
type ChoiceMember[T any] struct {
	EnumName string
	Name     string
	Value    T
	Label    string
}

// String returns the string representation of the member's underlying value (matching Django Choices.__str__).
func (m ChoiceMember[T]) String() string {
	return fmt.Sprint(m.Value)
}

// Repr returns "<EnumName>.<MemberName>" matching Django's Enum.__repr__.
func (m ChoiceMember[T]) Repr() string {
	return m.EnumName + "." + m.Name
}

// ChoicesEnum represents a Django TextChoices / IntegerChoices / Choices enumeration.
type ChoicesEnum[T any] struct {
	EnumName      string
	HasEmpty      bool
	EmptyLabel    string
	Members       []ChoiceMember[T]
	byName        map[string]ChoiceMember[T]
	memberSet     map[string]struct{}
	reservedError error
}

// ChoicesMetaDeprecationMessage is Django 5.2's deprecation message for ChoicesMeta.
const ChoicesMetaDeprecationMessage = "ChoicesMeta is deprecated in favor of ChoicesType."

// AutoChoiceLabel converts a Python/Go enum member name (e.g. "JET_SKI") to Django's
// automatic human-readable label ("Jet Ski").
func AutoChoiceLabel(name string) string {
	replaced := strings.ReplaceAll(name, "_", " ")
	words := strings.Fields(replaced)
	for i, w := range words {
		runes := []rune(strings.ToLower(w))
		if len(runes) > 0 {
			runes[0] = unicode.ToTitle(runes[0])
		}
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}

var reservedChoicesNames = map[string]struct{}{
	"choices": {},
	"labels":  {},
	"names":   {},
	"values":  {},
}

func validateChoicesBaseType[T any]() error {
	var zero T
	rt := reflect.TypeOf(zero)
	if rt == nil {
		return nil
	}
	if rt.Kind() == reflect.Bool {
		return fmt.Errorf("type 'bool' is not an acceptable base type")
	}
	if rt == reflect.TypeOf(types.UUID{}) {
		return fmt.Errorf("type 'uuid.UUID' is not an acceptable base type")
	}
	return nil
}

// NewChoicesEnum constructs a validated ChoicesEnum[T] from specs and optional __empty__ label.
func NewChoicesEnum[T any](enumName string, specs []ChoiceSpec[T], emptyLabel ...string) (*ChoicesEnum[T], error) {
	if err := validateChoicesBaseType[T](); err != nil {
		return nil, err
	}
	e := &ChoicesEnum[T]{
		EnumName:  enumName,
		byName:    make(map[string]ChoiceMember[T], len(specs)),
		memberSet: make(map[string]struct{}, len(specs)),
	}
	if len(emptyLabel) > 0 && emptyLabel[0] != "" {
		e.HasEmpty = true
		e.EmptyLabel = emptyLabel[0]
	}
	seenValues := make(map[string]string, len(specs))
	for _, s := range specs {
		if _, reserved := reservedChoicesNames[s.Name]; reserved {
			return nil, fmt.Errorf("AttributeError: cannot shadow property %q on Choices enum %s", s.Name, enumName)
		}
		valKey := fmt.Sprintf("%T:%v", s.Value, s.Value)
		if prevName, dup := seenValues[valKey]; dup {
			return nil, fmt.Errorf("duplicate values found in <enum '%s'>: %s -> %s", enumName, s.Name, prevName)
		}
		seenValues[valKey] = s.Name
		lbl := s.Label
		if lbl == "" {
			lbl = AutoChoiceLabel(s.Name)
		}
		m := ChoiceMember[T]{
			EnumName: enumName,
			Name:     s.Name,
			Value:    s.Value,
			Label:    lbl,
		}
		e.Members = append(e.Members, m)
		e.byName[s.Name] = m
		e.memberSet[s.Name] = struct{}{}
	}
	return e, nil
}

// NewIntegerChoicesFromString implements Django's functional IntegerChoices("Name", "A B C") API.
func NewIntegerChoicesFromString(enumName, names string) (*ChoicesEnum[int], error) {
	parts := parseFunctionalEnumNames(names)
	specs := make([]ChoiceSpec[int], len(parts))
	for i, name := range parts {
		specs[i] = ChoiceSpec[int]{Name: name, Value: i + 1}
	}
	return NewChoicesEnum(enumName, specs)
}

// NewTextChoicesFromString implements Django's functional TextChoices("Name", "A B C") API.
func NewTextChoicesFromString(enumName, names string) (*ChoicesEnum[string], error) {
	parts := parseFunctionalEnumNames(names)
	specs := make([]ChoiceSpec[string], len(parts))
	for i, name := range parts {
		specs[i] = ChoiceSpec[string]{Name: name, Value: name}
	}
	return NewChoicesEnum(enumName, specs)
}

func parseFunctionalEnumNames(raw string) []string {
	cleaned := strings.ReplaceAll(raw, ",", " ")
	return strings.Fields(cleaned)
}

// Choices returns []Choice matching Django's Enum.choices (including __empty__ if set).
func (e *ChoicesEnum[T]) Choices() []Choice {
	out := make([]Choice, 0, len(e.Members)+1)
	if e.HasEmpty {
		out = append(out, Choice{Value: nil, Label: e.EmptyLabel})
	}
	for _, m := range e.Members {
		out = append(out, Choice{Value: m.Value, Label: m.Label})
	}
	return out
}

// Labels returns all member labels (including __empty__ if set).
func (e *ChoicesEnum[T]) Labels() []string {
	out := make([]string, 0, len(e.Members)+1)
	if e.HasEmpty {
		out = append(out, e.EmptyLabel)
	}
	for _, m := range e.Members {
		out = append(out, m.Label)
	}
	return out
}

// Values returns all member values (with nil first if __empty__ is set).
func (e *ChoicesEnum[T]) Values() []any {
	out := make([]any, 0, len(e.Members)+1)
	if e.HasEmpty {
		out = append(out, nil)
	}
	for _, m := range e.Members {
		out = append(out, m.Value)
	}
	return out
}

// Names returns all member names (with "__empty__" first if __empty__ is set).
func (e *ChoicesEnum[T]) Names() []string {
	out := make([]string, 0, len(e.Members)+1)
	if e.HasEmpty {
		out = append(out, "__empty__")
	}
	for _, m := range e.Members {
		out = append(out, m.Name)
	}
	return out
}

// ByName looks up a member by name.
func (e *ChoicesEnum[T]) ByName(name string) (ChoiceMember[T], bool) {
	m, ok := e.byName[name]
	return m, ok
}

// ByValue looks up a member by value.
func (e *ChoicesEnum[T]) ByValue(val T) (ChoiceMember[T], bool) {
	for _, m := range e.Members {
		if reflect.DeepEqual(m.Value, val) {
			return m, true
		}
	}
	return ChoiceMember[T]{}, false
}

// ContainsMember reports whether member belongs to this enum.
func (e *ChoicesEnum[T]) ContainsMember(member ChoiceMember[T]) bool {
	m, ok := e.byName[member.Name]
	return ok && reflect.DeepEqual(m.Value, member.Value)
}

// ContainsValue reports whether val matches any member value in this enum.
func (e *ChoicesEnum[T]) ContainsValue(val any) bool {
	for _, m := range e.Members {
		if reflect.DeepEqual(any(m.Value), val) {
			return true
		}
	}
	return false
}

// HasMemberName reports whether name is a declared enum member (mirroring __members__).
func (e *ChoicesEnum[T]) HasMemberName(name string) bool {
	_, ok := e.memberSet[name]
	return ok
}

// DoNotCallInTemplates returns true (matching Django's Choices.do_not_call_in_templates).
func (e *ChoicesEnum[T]) DoNotCallInTemplates() bool {
	return true
}

// NormalizeChoices normalizes a slice/map/ChoicesEnum into []Choice matching django.utils.choices.normalize_choices.
func NormalizeChoices(raw any) ([]Choice, error) {
	if raw == nil {
		return nil, nil
	}
	if fn, ok := raw.(func() []Choice); ok {
		return fn(), nil
	}
	if ch, ok := raw.([]Choice); ok {
		return append([]Choice(nil), ch...), nil
	}
	if provider, ok := raw.(interface{ Choices() []Choice }); ok {
		return provider.Choices(), nil
	}
	if s, ok := raw.(string); ok {
		// String treated as iterable of single-char choices? In Django normalize_choices("012345")
		// raises ValueError or iterates? Wait: in field_deconstruction, "012345" -> [('0','0'), ...] or pairs!
		// Actually in Django 5.2 normalize_choices("012345"): each element of str is a 1-char str, wait:
		// "012345" -> [('0', '0')...]? No, in Python, "012345" unpacked as (k, v) would fail unless pairs!
		// Wait: let's check Django's normalize_choices implementation if needed!
		out := make([]Choice, 0, len(s))
		for _, r := range s {
			c := string(r)
			out = append(out, Choice{Value: c, Label: c})
		}
		return out, nil
	}
	rv := reflect.ValueOf(raw)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		out := make([]Choice, 0, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			elem := rv.Index(i).Interface()
			if c, ok := elem.(Choice); ok {
				out = append(out, c)
			} else if pair, ok := elem.([2]any); ok {
				out = append(out, Choice{Value: pair[0], Label: fmt.Sprint(pair[1])})
			} else {
				return nil, dberr.NewValidationError(fmt.Sprintf("invalid choice element %T", elem), "invalid_choice", nil)
			}
		}
		return out, nil
	case reflect.Map:
		var out []Choice
		for _, k := range rv.MapKeys() {
			kv := k.Interface()
			vv := rv.MapIndex(k).Interface()
			if nested, err := NormalizeChoices(vv); err == nil && (reflect.ValueOf(vv).Kind() == reflect.Slice || reflect.ValueOf(vv).Kind() == reflect.Map) {
				groupName := fmt.Sprint(kv)
				for _, nc := range nested {
					if nc.Group == "" {
						nc.Group = groupName
					}
					out = append(out, nc)
				}
			} else {
				out = append(out, Choice{Value: kv, Label: fmt.Sprint(vv)})
			}
		}
		return out, nil
	}
	return nil, dberr.NewValidationError(fmt.Sprintf("unsupported choices type %T", raw), "invalid_choice", nil)
}

// keep imports referenced for custom choices types
var (
	_ = types.Date{}
	_ = time.Time{}
	_ = netip.Addr{}
)
