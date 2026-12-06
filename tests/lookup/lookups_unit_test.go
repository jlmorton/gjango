package lookup

import (
	"strings"
	"testing"
	"time"

	"github.com/go-django-orm/go-django-orm/orm"
)

func TestLookupUnitTests(t *testing.T) {
	t.Run("LookupTests/test_equality", func(t *testing.T) {
		lkp := orm.NewLookup(orm.NewValue(1), orm.NewValue(2))
		if !lkp.Equal(lkp) {
			t.Fatal("expected lookup == lookup")
		}
		if !lkp.Equal(orm.NewLookup(lkp.LHS(), lkp.RHS())) {
			t.Fatal("expected lookup == Lookup(lkp.LHS(), lkp.RHS())")
		}
		if lkp.Equal(orm.NewLookup(lkp.LHS(), orm.NewValue(3))) {
			t.Fatal("expected lookup != Lookup(lkp.LHS(), Value(3))")
		}
		if lkp.Equal(orm.NewLookup(orm.NewValue(3), lkp.RHS())) {
			t.Fatal("expected lookup != Lookup(Value(3), lkp.RHS())")
		}
		custom := orm.Exact(lkp.LHS(), lkp.RHS())
		if lkp.Equal(custom) {
			t.Fatal("expected lookup != CustomLookup(lkp.LHS(), lkp.RHS())")
		}
	})

	t.Run("LookupTests/test_repr", func(t *testing.T) {
		cases := []struct {
			got      string
			expected string
		}{
			{
				got:      orm.NewLookup(orm.NewValue(1), orm.NewValue("a")).String(),
				expected: "Lookup(Value(1), Value('a'))",
			},
			{
				got: orm.NewYearLookup(
					orm.NewValue(time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)),
					orm.NewValue(time.Date(2010, 1, 1, 23, 59, 59, 0, time.UTC)),
				).String(),
				expected: "YearLookup(Value(datetime.datetime(2010, 1, 1, 0, 0)), Value(datetime.datetime(2010, 1, 1, 23, 59)))",
			},
		}
		for _, tc := range cases {
			if tc.got != tc.expected {
				t.Fatalf("repr mismatch:\n got:  %q\n want: %q", tc.got, tc.expected)
			}
		}
	})

	t.Run("LookupTests/test_hash", func(t *testing.T) {
		lkp := orm.NewLookup(orm.NewValue(1), orm.NewValue(2))
		if lkp.Hash() != lkp.Hash() {
			t.Fatal("expected hash(lookup) == hash(lookup)")
		}
		if lkp.Hash() != orm.NewLookup(lkp.LHS(), lkp.RHS()).Hash() {
			t.Fatal("expected hash(lookup) == hash(Lookup(lkp.LHS(), lkp.RHS()))")
		}
		if lkp.Hash() == orm.NewLookup(lkp.LHS(), orm.NewValue(3)).Hash() {
			t.Fatal("expected hash(lookup) != hash(Lookup(lkp.LHS(), Value(3)))")
		}
		if lkp.Hash() == orm.NewLookup(orm.NewValue(3), lkp.RHS()).Hash() {
			t.Fatal("expected hash(lookup) != hash(Lookup(Value(3), lkp.RHS()))")
		}
		if lkp.Hash() == orm.Exact(lkp.LHS(), lkp.RHS()).Hash() {
			t.Fatal("expected hash(lookup) != hash(CustomLookup(lkp.LHS(), lkp.RHS()))")
		}
	})

	t.Run("YearLookupTests/test_get_bound_params", func(t *testing.T) {
		lkp := orm.NewYearLookup(
			orm.NewValue(time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC), orm.NewDateTimeField("")),
			orm.NewValue(time.Date(2010, 1, 1, 23, 59, 59, 0, time.UTC), orm.NewDateTimeField("")),
		)
		_, err := lkp.GetBoundParams(
			time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2010, 1, 1, 23, 59, 59, 0, time.UTC),
		)
		if err == nil || !strings.Contains(err.Error(), "subclasses of YearLookup must provide a get_bound_params() method") {
			t.Fatalf("expected NotImplementedError message, got %v", err)
		}
	})
}
