package model_enums

import (
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"text/template"
	"time"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

func mustSuit(t *testing.T) *orm.ChoicesEnum[int] {
	t.Helper()
	e, err := orm.NewChoicesEnum("Suit", []orm.ChoiceSpec[int]{
		{Name: "DIAMOND", Value: 1, Label: "Diamond"},
		{Name: "SPADE", Value: 2, Label: "Spade"},
		{Name: "HEART", Value: 3, Label: "Heart"},
		{Name: "CLUB", Value: 4, Label: "Club"},
	})
	if err != nil {
		t.Fatalf("NewChoicesEnum(Suit): %v", err)
	}
	return e
}

func mustYearInSchool(t *testing.T) *orm.ChoicesEnum[string] {
	t.Helper()
	e, err := orm.NewChoicesEnum("YearInSchool", []orm.ChoiceSpec[string]{
		{Name: "FRESHMAN", Value: "FR", Label: "Freshman"},
		{Name: "SOPHOMORE", Value: "SO", Label: "Sophomore"},
		{Name: "JUNIOR", Value: "JR", Label: "Junior"},
		{Name: "SENIOR", Value: "SR", Label: "Senior"},
		{Name: "GRADUATE", Value: "GR", Label: "Graduate"},
	})
	if err != nil {
		t.Fatalf("NewChoicesEnum(YearInSchool): %v", err)
	}
	return e
}

func mustVehicle(t *testing.T) *orm.ChoicesEnum[int] {
	t.Helper()
	e, err := orm.NewChoicesEnum("Vehicle", []orm.ChoiceSpec[int]{
		{Name: "CAR", Value: 1, Label: "Carriage"},
		{Name: "TRUCK", Value: 2},
		{Name: "JET_SKI", Value: 3},
	}, "(Unknown)")
	if err != nil {
		t.Fatalf("NewChoicesEnum(Vehicle): %v", err)
	}
	return e
}

func mustGender(t *testing.T) *orm.ChoicesEnum[string] {
	t.Helper()
	e, err := orm.NewChoicesEnum("Gender", []orm.ChoiceSpec[string]{
		{Name: "MALE", Value: "M"},
		{Name: "FEMALE", Value: "F"},
		{Name: "NOT_SPECIFIED", Value: "X"},
	}, "(Undeclared)")
	if err != nil {
		t.Fatalf("NewChoicesEnum(Gender): %v", err)
	}
	return e
}

// TestModelEnums ports Django's model_enums.tests suite (22 tests).
func TestModelEnums(t *testing.T) {
	// ChoicesTests (18 tests)
	t.Run("ChoicesTests/test_integerchoices", func(t *testing.T) {
		Suit := mustSuit(t)
		wantChoices := []orm.Choice{
			{Value: 1, Label: "Diamond"},
			{Value: 2, Label: "Spade"},
			{Value: 3, Label: "Heart"},
			{Value: 4, Label: "Club"},
		}
		if !reflect.DeepEqual(Suit.Choices(), wantChoices) {
			t.Fatalf("Suit.Choices() = %+v, want %+v", Suit.Choices(), wantChoices)
		}
		if !reflect.DeepEqual(Suit.Labels(), []string{"Diamond", "Spade", "Heart", "Club"}) {
			t.Fatalf("Suit.Labels() = %v", Suit.Labels())
		}
		if !reflect.DeepEqual(Suit.Values(), []any{1, 2, 3, 4}) {
			t.Fatalf("Suit.Values() = %v", Suit.Values())
		}
		if !reflect.DeepEqual(Suit.Names(), []string{"DIAMOND", "SPADE", "HEART", "CLUB"}) {
			t.Fatalf("Suit.Names() = %v", Suit.Names())
		}
		diamond, ok := Suit.ByName("DIAMOND")
		if !ok {
			t.Fatal("missing DIAMOND")
		}
		if diamond.Repr() != "Suit.DIAMOND" {
			t.Fatalf("Repr() = %q, want Suit.DIAMOND", diamond.Repr())
		}
		if diamond.Label != "Diamond" || diamond.Value != 1 {
			t.Fatalf("DIAMOND = %+v", diamond)
		}
		byVal, ok := Suit.ByValue(1)
		if !ok || byVal != diamond {
			t.Fatalf("ByValue(1) = (%+v, %v), want %+v", byVal, ok, diamond)
		}
	})

	t.Run("ChoicesTests/test_integerchoices_auto_label", func(t *testing.T) {
		Vehicle := mustVehicle(t)
		if m, _ := Vehicle.ByName("CAR"); m.Label != "Carriage" {
			t.Fatalf("CAR.Label = %q, want Carriage", m.Label)
		}
		if m, _ := Vehicle.ByName("TRUCK"); m.Label != "Truck" {
			t.Fatalf("TRUCK.Label = %q, want Truck", m.Label)
		}
		if m, _ := Vehicle.ByName("JET_SKI"); m.Label != "Jet Ski" {
			t.Fatalf("JET_SKI.Label = %q, want Jet Ski", m.Label)
		}
	})

	t.Run("ChoicesTests/test_integerchoices_empty_label", func(t *testing.T) {
		Vehicle := mustVehicle(t)
		if c := Vehicle.Choices()[0]; c.Value != nil || c.Label != "(Unknown)" {
			t.Fatalf("Choices()[0] = %+v, want (nil, '(Unknown)')", c)
		}
		if Vehicle.Labels()[0] != "(Unknown)" {
			t.Fatalf("Labels()[0] = %q", Vehicle.Labels()[0])
		}
		if Vehicle.Values()[0] != nil {
			t.Fatalf("Values()[0] = %v, want nil", Vehicle.Values()[0])
		}
		if Vehicle.Names()[0] != "__empty__" {
			t.Fatalf("Names()[0] = %q, want __empty__", Vehicle.Names()[0])
		}
	})

	t.Run("ChoicesTests/test_integerchoices_functional_api", func(t *testing.T) {
		Place, err := orm.NewIntegerChoicesFromString("Place", "FIRST SECOND THIRD")
		if err != nil {
			t.Fatalf("NewIntegerChoicesFromString: %v", err)
		}
		if !reflect.DeepEqual(Place.Labels(), []string{"First", "Second", "Third"}) {
			t.Fatalf("Labels = %v", Place.Labels())
		}
		if !reflect.DeepEqual(Place.Values(), []any{1, 2, 3}) {
			t.Fatalf("Values = %v", Place.Values())
		}
		if !reflect.DeepEqual(Place.Names(), []string{"FIRST", "SECOND", "THIRD"}) {
			t.Fatalf("Names = %v", Place.Names())
		}
	})

	t.Run("ChoicesTests/test_integerchoices_containment", func(t *testing.T) {
		Suit := mustSuit(t)
		diamond, _ := Suit.ByName("DIAMOND")
		if !Suit.ContainsMember(diamond) {
			t.Fatal("expected DIAMOND in Suit")
		}
		if !Suit.ContainsValue(1) {
			t.Fatal("expected 1 in Suit")
		}
		if Suit.ContainsValue(0) {
			t.Fatal("expected 0 not in Suit")
		}
	})

	t.Run("ChoicesTests/test_textchoices", func(t *testing.T) {
		YearInSchool := mustYearInSchool(t)
		wantChoices := []orm.Choice{
			{Value: "FR", Label: "Freshman"},
			{Value: "SO", Label: "Sophomore"},
			{Value: "JR", Label: "Junior"},
			{Value: "SR", Label: "Senior"},
			{Value: "GR", Label: "Graduate"},
		}
		if !reflect.DeepEqual(YearInSchool.Choices(), wantChoices) {
			t.Fatalf("Choices = %+v, want %+v", YearInSchool.Choices(), wantChoices)
		}
		if !reflect.DeepEqual(YearInSchool.Labels(), []string{"Freshman", "Sophomore", "Junior", "Senior", "Graduate"}) {
			t.Fatalf("Labels = %v", YearInSchool.Labels())
		}
		if !reflect.DeepEqual(YearInSchool.Values(), []any{"FR", "SO", "JR", "SR", "GR"}) {
			t.Fatalf("Values = %v", YearInSchool.Values())
		}
		if !reflect.DeepEqual(YearInSchool.Names(), []string{"FRESHMAN", "SOPHOMORE", "JUNIOR", "SENIOR", "GRADUATE"}) {
			t.Fatalf("Names = %v", YearInSchool.Names())
		}
		fr, _ := YearInSchool.ByName("FRESHMAN")
		if fr.Repr() != "YearInSchool.FRESHMAN" || fr.Label != "Freshman" || fr.Value != "FR" {
			t.Fatalf("FRESHMAN = %+v", fr)
		}
		byVal, ok := YearInSchool.ByValue("FR")
		if !ok || byVal != fr {
			t.Fatalf("ByValue('FR') = (%+v, %v)", byVal, ok)
		}
	})

	t.Run("ChoicesTests/test_textchoices_auto_label", func(t *testing.T) {
		Gender := mustGender(t)
		if m, _ := Gender.ByName("MALE"); m.Label != "Male" {
			t.Fatalf("MALE.Label = %q", m.Label)
		}
		if m, _ := Gender.ByName("FEMALE"); m.Label != "Female" {
			t.Fatalf("FEMALE.Label = %q", m.Label)
		}
		if m, _ := Gender.ByName("NOT_SPECIFIED"); m.Label != "Not Specified" {
			t.Fatalf("NOT_SPECIFIED.Label = %q", m.Label)
		}
	})

	t.Run("ChoicesTests/test_textchoices_empty_label", func(t *testing.T) {
		Gender := mustGender(t)
		if c := Gender.Choices()[0]; c.Value != nil || c.Label != "(Undeclared)" {
			t.Fatalf("Choices()[0] = %+v", c)
		}
		if Gender.Labels()[0] != "(Undeclared)" {
			t.Fatalf("Labels()[0] = %q", Gender.Labels()[0])
		}
		if Gender.Values()[0] != nil {
			t.Fatalf("Values()[0] = %v", Gender.Values()[0])
		}
		if Gender.Names()[0] != "__empty__" {
			t.Fatalf("Names()[0] = %q", Gender.Names()[0])
		}
	})

	t.Run("ChoicesTests/test_textchoices_functional_api", func(t *testing.T) {
		Medal, err := orm.NewTextChoicesFromString("Medal", "GOLD SILVER BRONZE")
		if err != nil {
			t.Fatalf("NewTextChoicesFromString: %v", err)
		}
		if !reflect.DeepEqual(Medal.Labels(), []string{"Gold", "Silver", "Bronze"}) {
			t.Fatalf("Labels = %v", Medal.Labels())
		}
		if !reflect.DeepEqual(Medal.Values(), []any{"GOLD", "SILVER", "BRONZE"}) {
			t.Fatalf("Values = %v", Medal.Values())
		}
		if !reflect.DeepEqual(Medal.Names(), []string{"GOLD", "SILVER", "BRONZE"}) {
			t.Fatalf("Names = %v", Medal.Names())
		}
	})

	t.Run("ChoicesTests/test_textchoices_containment", func(t *testing.T) {
		YearInSchool := mustYearInSchool(t)
		fr, _ := YearInSchool.ByName("FRESHMAN")
		if !YearInSchool.ContainsMember(fr) {
			t.Fatal("expected FRESHMAN in YearInSchool")
		}
		if !YearInSchool.ContainsValue("FR") {
			t.Fatal("expected FR in YearInSchool")
		}
		if YearInSchool.ContainsValue("XX") {
			t.Fatal("expected XX not in YearInSchool")
		}
	})

	t.Run("ChoicesTests/test_textchoices_blank_value", func(t *testing.T) {
		BlankStr, err := orm.NewChoicesEnum("BlankStr", []orm.ChoiceSpec[string]{
			{Name: "EMPTY", Value: "", Label: "(Empty)"},
			{Name: "ONE", Value: "ONE", Label: "One"},
		})
		if err != nil {
			t.Fatalf("NewChoicesEnum(BlankStr): %v", err)
		}
		if !reflect.DeepEqual(BlankStr.Labels(), []string{"(Empty)", "One"}) {
			t.Fatalf("Labels = %v", BlankStr.Labels())
		}
		if !reflect.DeepEqual(BlankStr.Values(), []any{"", "ONE"}) {
			t.Fatalf("Values = %v", BlankStr.Values())
		}
		if !reflect.DeepEqual(BlankStr.Names(), []string{"EMPTY", "ONE"}) {
			t.Fatalf("Names = %v", BlankStr.Names())
		}
	})

	t.Run("ChoicesTests/test_invalid_definition", func(t *testing.T) {
		_, err := orm.NewChoicesEnum("Fruit", []orm.ChoiceSpec[int]{
			{Name: "APPLE", Value: 1, Label: "Apple"},
			{Name: "PINEAPPLE", Value: 1, Label: "Pineapple"},
		})
		if err == nil || !strings.Contains(err.Error(), "duplicate values found in <enum 'Fruit'>: PINEAPPLE -> APPLE") {
			t.Fatalf("expected duplicate value error, got %v", err)
		}
	})

	t.Run("ChoicesTests/test_str", func(t *testing.T) {
		Suit := mustSuit(t)
		Vehicle := mustVehicle(t)
		Gender := mustGender(t)
		YearInSchool := mustYearInSchool(t)
		for _, m := range Suit.Members {
			if m.String() != "1" && m.String() != "2" && m.String() != "3" && m.String() != "4" {
				t.Fatalf("unexpected Suit member string %q", m.String())
			}
		}
		for _, m := range Vehicle.Members {
			if m.String() == "" {
				t.Fatalf("empty Vehicle member string")
			}
		}
		for _, m := range Gender.Members {
			if m.String() != m.Value {
				t.Fatalf("Gender %s String() = %q, want %q", m.Name, m.String(), m.Value)
			}
		}
		for _, m := range YearInSchool.Members {
			if m.String() != m.Value {
				t.Fatalf("YearInSchool %s String() = %q, want %q", m.Name, m.String(), m.Value)
			}
		}
	})

	t.Run("ChoicesTests/test_templates", func(t *testing.T) {
		Suit := mustSuit(t)
		diamond, _ := Suit.ByName("DIAMOND")
		tmpl := template.Must(template.New("enum").Parse("{{.Label}}|{{.Value}}"))
		var sb strings.Builder
		if err := tmpl.Execute(&sb, diamond); err != nil {
			t.Fatalf("template execute: %v", err)
		}
		if sb.String() != "Diamond|1" {
			t.Fatalf("template output = %q, want Diamond|1", sb.String())
		}
	})

	t.Run("ChoicesTests/test_property_names_conflict_with_member_names", func(t *testing.T) {
		if _, err := orm.NewTextChoicesFromString("Properties", "choices labels names values"); err == nil {
			t.Fatal("expected error for reserved property names")
		}
	})

	t.Run("ChoicesTests/test_label_member", func(t *testing.T) {
		Stationery, err := orm.NewTextChoicesFromString("Stationery", "label stamp sticker")
		if err != nil {
			t.Fatalf("NewTextChoicesFromString: %v", err)
		}
		lbl, ok := Stationery.ByName("label")
		if !ok {
			t.Fatal("missing member 'label'")
		}
		if lbl.Label != "Label" || lbl.Value != "label" || lbl.Name != "label" {
			t.Fatalf("lbl = %+v", lbl)
		}
	})

	t.Run("ChoicesTests/test_do_not_call_in_templates_member", func(t *testing.T) {
		Special, err := orm.NewIntegerChoicesFromString("Special", "do_not_call_in_templates")
		if err != nil {
			t.Fatalf("NewIntegerChoicesFromString: %v", err)
		}
		if !Special.HasMemberName("do_not_call_in_templates") {
			t.Fatal("expected do_not_call_in_templates in members")
		}
		m, _ := Special.ByName("do_not_call_in_templates")
		if m.Label != "Do Not Call In Templates" || m.Value != 1 || m.Name != "do_not_call_in_templates" {
			t.Fatalf("m = %+v", m)
		}
	})

	t.Run("ChoicesTests/test_do_not_call_in_templates_nonmember", func(t *testing.T) {
		Suit := mustSuit(t)
		if Suit.HasMemberName("do_not_call_in_templates") {
			t.Fatal("expected do_not_call_in_templates not in Suit members")
		}
		if !Suit.DoNotCallInTemplates() {
			t.Fatal("expected DoNotCallInTemplates() == true")
		}
	})

	// CustomChoicesTests (3 tests)
	t.Run("CustomChoicesTests/test_labels_valid", func(t *testing.T) {
		sep, err := orm.NewChoicesEnum("Separator", []orm.ChoiceSpec[string]{
			{Name: "FS", Value: "\x1c", Label: "File Separator"},
			{Name: "GS", Value: "\x1d", Label: "Group Separator"},
			{Name: "RS", Value: "\x1e", Label: "Record Separator"},
			{Name: "US", Value: "\x1f", Label: "Unit Separator"},
		})
		if err != nil {
			t.Fatal(err)
		}
		consts, err := orm.NewChoicesEnum("Constants", []orm.ChoiceSpec[float64]{
			{Name: "PI", Value: 3.141592653589793, Label: "π"},
			{Name: "TAU", Value: 6.283185307179586, Label: "τ"},
		})
		if err != nil {
			t.Fatal(err)
		}
		moons, err := orm.NewChoicesEnum("MoonLandings", []orm.ChoiceSpec[types.Date]{
			{Name: "APOLLO_11", Value: types.Date{Year: 1969, Month: 7, Day: 20}, Label: "Apollo 11 (Eagle)"},
			{Name: "APOLLO_17", Value: types.Date{Year: 1972, Month: 12, Day: 11}, Label: "Apollo 17 (Challenger)"},
		})
		if err != nil {
			t.Fatal(err)
		}
		dts, err := orm.NewChoicesEnum("DateAndTime", []orm.ChoiceSpec[time.Time]{
			{Name: "A", Value: time.Date(2010, 10, 10, 10, 10, 10, 0, time.UTC)},
			{Name: "B", Value: time.Date(2011, 11, 11, 11, 11, 11, 0, time.UTC)},
		})
		if err != nil {
			t.Fatal(err)
		}
		meals, err := orm.NewChoicesEnum("MealTimes", []orm.ChoiceSpec[types.Time]{
			{Name: "BREAKFAST", Value: types.Time{Hour: 7}},
			{Name: "LUNCH", Value: types.Time{Hour: 13}},
			{Name: "DINNER", Value: types.Time{Hour: 18, Minute: 30}},
		})
		if err != nil {
			t.Fatal(err)
		}
		freqs, err := orm.NewChoicesEnum("Frequency", []orm.ChoiceSpec[time.Duration]{
			{Name: "DAY", Value: 24 * time.Hour, Label: "Day"},
			{Name: "HOUR", Value: time.Hour, Label: "Hour"},
			{Name: "SECOND", Value: time.Second, Label: "Second"},
		})
		if err != nil {
			t.Fatal(err)
		}
		piDec, _ := types.ParseDecimal("3.141592653589793")
		eDec, _ := types.ParseDecimal("2.718281828459045")
		nums, err := orm.NewChoicesEnum("Number", []orm.ChoiceSpec[types.Decimal]{
			{Name: "E", Value: eDec, Label: "e"},
			{Name: "PI", Value: piDec, Label: "π"},
		})
		if err != nil {
			t.Fatal(err)
		}
		ipv4s, err := orm.NewChoicesEnum("IPv4Address", []orm.ChoiceSpec[netip.Addr]{
			{Name: "LOCALHOST", Value: netip.MustParseAddr("127.0.0.1"), Label: "Localhost"},
			{Name: "GATEWAY", Value: netip.MustParseAddr("192.168.0.1"), Label: "Gateway"},
		})
		if err != nil {
			t.Fatal(err)
		}
		ipv4nets, err := orm.NewChoicesEnum("IPv4Network", []orm.ChoiceSpec[netip.Prefix]{
			{Name: "LOOPBACK", Value: netip.MustParsePrefix("127.0.0.0/8"), Label: "Loopback"},
			{Name: "PRIVATE_USE_A", Value: netip.MustParsePrefix("10.0.0.0/8"), Label: "Private-Use (Class A)"},
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, labels := range [][]string{
			sep.Labels(), consts.Labels(), moons.Labels(), dts.Labels(),
			meals.Labels(), freqs.Labels(), nums.Labels(), ipv4s.Labels(), ipv4nets.Labels(),
		} {
			for _, lbl := range labels {
				if lbl == "" {
					t.Fatalf("unexpected empty label in %v", labels)
				}
			}
		}
	})

	t.Run("CustomChoicesTests/test_bool_unsupported", func(t *testing.T) {
		_, err := orm.NewChoicesEnum("Boolean", []orm.ChoiceSpec[bool]{})
		if err == nil || !strings.Contains(err.Error(), "type 'bool' is not an acceptable base type") {
			t.Fatalf("expected bool base type error, got %v", err)
		}
	})

	t.Run("CustomChoicesTests/test_uuid_unsupported", func(t *testing.T) {
		u, _ := types.ParseUUID("972ce4eb-a95f-4a56-9339-68c208a76f18")
		_, err := orm.NewChoicesEnum("Identifier", []orm.ChoiceSpec[types.UUID]{
			{Name: "A", Value: u},
		})
		if err == nil {
			t.Fatal("expected error for uuid.UUID base type")
		}
	})

	// ChoicesMetaDeprecationTests (1 test)
	t.Run("ChoicesMetaDeprecationTests/test_deprecation_warning", func(t *testing.T) {
		if orm.ChoicesMetaDeprecationMessage != "ChoicesMeta is deprecated in favor of ChoicesType." {
			t.Fatalf("unexpected deprecation message: %q", orm.ChoicesMetaDeprecationMessage)
		}
	})
}
