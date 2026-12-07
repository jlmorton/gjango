package core_tests

import (
	"fmt"
	"math"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func TestDistanceTest(t *testing.T) {
	t.Run("DistanceTest/test_init", func(t *testing.T) {
		d1, err := gis.DFromMap(map[string]float64{"m": 100})
		testutil.AssertNoError(t, err)
		d2 := gis.D("km", 0.1)
		if !d1.Equal(d2) {
			t.Fatalf("expected %v == %v", d1, d2)
		}
		d3, err := gis.DFromMap(map[string]float64{"m": 100, "km": 0.1})
		testutil.AssertNoError(t, err)
		if !d3.Equal(gis.D("m", 200)) {
			t.Fatalf("expected 200m, got %v", d3)
		}
	})

	t.Run("DistanceTest/test_init_invalid", func(t *testing.T) {
		if _, err := gis.NewDistance("foobar", 100); err == nil {
			t.Fatal("expected error for invalid unit")
		}
		if _, err := gis.NewDistance("", 100); err == nil {
			t.Fatal("expected error for empty unit")
		}
	})

	t.Run("DistanceTest/test_init_invalid_area_only_units", func(t *testing.T) {
		if _, err := gis.NewDistance("ha", 100); err == nil {
			t.Fatal("expected error using area unit ha in Distance")
		}
		if _, err := gis.NewDistance("hectare", 100); err == nil {
			t.Fatal("expected error using area unit hectare in Distance")
		}
	})

	t.Run("DistanceTest/test_access", func(t *testing.T) {
		d := gis.D("m", 100)
		km, err := d.Get("km")
		testutil.AssertNoError(t, err)
		testutil.AssertAlmostEqual(t, km, 0.1, 6)
		cm, err := d.Get("cm")
		testutil.AssertNoError(t, err)
		testutil.AssertAlmostEqual(t, cm, 10000, 6)
	})

	t.Run("DistanceTest/test_access_invalid", func(t *testing.T) {
		d := gis.D("m", 100)
		if _, err := d.Get("foobar"); err == nil {
			t.Fatal("expected error for invalid attribute access")
		}
	})

	t.Run("DistanceTest/test_addition", func(t *testing.T) {
		d1 := gis.D("m", 100)
		d2 := gis.D("km", 0.2)
		d3 := d1.Add(d2)
		m, _ := d3.Get("m")
		testutil.AssertAlmostEqual(t, m, 300, 6)
		d4 := d2.Sub(d1)
		km, _ := d4.Get("km")
		testutil.AssertAlmostEqual(t, km, 0.1, 6)
		if d1.Sub(d2) == nil {
			t.Fatal("expected Sub result")
		}
	})

	t.Run("DistanceTest/test_multiplication", func(t *testing.T) {
		d1 := gis.D("m", 100)
		d3 := d1.MulScalar(2)
		m, _ := d3.Get("m")
		testutil.AssertAlmostEqual(t, m, 200, 6)
		d4 := d3.DivScalar(4)
		m4, _ := d4.Get("m")
		testutil.AssertAlmostEqual(t, m4, 50, 6)
		if q := d1.DivDistance(gis.D("m", 50)); math.Abs(q-2.0) > 1e-9 {
			t.Fatalf("expected ratio 2.0, got %v", q)
		}
		a := d1.MulDistance(gis.D("m", 100))
		sqm, _ := a.Get("sq_m")
		testutil.AssertAlmostEqual(t, sqm, 10000, 6)
	})

	t.Run("DistanceTest/test_unit_conversions", func(t *testing.T) {
		d1 := gis.D("m", 100)
		mi, _ := d1.Get("mi")
		d2 := gis.D("mi", mi)
		m2, _ := d2.Get("m")
		testutil.AssertAlmostEqual(t, m2, 100, 5)
		ft, _ := d1.Get("ft")
		testutil.AssertAlmostEqual(t, ft, 328.0839895, 4)
	})

	t.Run("DistanceTest/test_comparisons", func(t *testing.T) {
		d1 := gis.D("m", 100)
		d2 := gis.D("km", 1)
		d3 := gis.D("km", 0)
		if d1.Cmp(d2) >= 0 {
			t.Fatal("expected 100m < 1km")
		}
		if d2.Cmp(d1) <= 0 {
			t.Fatal("expected 1km > 100m")
		}
		if d1.Cmp(gis.D("cm", 10000)) != 0 {
			t.Fatal("expected 100m == 10000cm")
		}
		if !d1.Bool() || d3.Bool() {
			t.Fatal("Bool() mismatch")
		}
	})

	t.Run("DistanceTest/test_units_str", func(t *testing.T) {
		if got := gis.D("km", 5).String(); got != "5.0 km" {
			t.Fatalf("got %q", got)
		}
		if got := gis.D("m", 5.5).String(); got != "5.5 m" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("DistanceTest/test_furlong", func(t *testing.T) {
		d := gis.D("mi", 1)
		fur, err := d.Get("furlong")
		testutil.AssertNoError(t, err)
		testutil.AssertAlmostEqual(t, fur, 8.0, 4)
	})

	t.Run("DistanceTest/test_unit_att_name", func(t *testing.T) {
		cases := [][2]string{
			{"Meter", "m"},
			{"METER", "m"},
			{"Kilometer", "km"},
			{"US survey foot", "survey_ft"},
			{"Foot", "ft"},
			{"British yard", "british_yd"},
		}
		for _, tc := range cases {
			got, err := gis.DistanceUnitAttname(tc[0])
			testutil.AssertNoError(t, err)
			if got != tc[1] {
				t.Fatalf("DistanceUnitAttname(%q) = %q, want %q", tc[0], got, tc[1])
			}
		}
	})

	t.Run("DistanceTest/test_unit_att_name_invalid", func(t *testing.T) {
		if _, err := gis.DistanceUnitAttname("foobar"); err == nil {
			t.Fatal("expected error for unknown unit attname")
		}
	})

	t.Run("DistanceTest/test_hash", func(t *testing.T) {
		d1 := gis.D("m", 100)
		d2 := gis.D("km", 0.1)
		if d1.Hash() != d2.Hash() {
			t.Fatalf("hashes differ: %d vs %d", d1.Hash(), d2.Hash())
		}
	})
}

func TestAreaTest(t *testing.T) {
	t.Run("AreaTest/test_init", func(t *testing.T) {
		a1 := gis.A("sq_m", 100)
		a2 := gis.A("sq_km", 0.0001)
		if !a1.Equal(a2) {
			t.Fatalf("expected %v == %v", a1, a2)
		}
	})

	t.Run("AreaTest/test_init_invalid_a", func(t *testing.T) {
		if _, err := gis.NewArea("foobar", 10); err == nil {
			t.Fatal("expected error for invalid area unit")
		}
	})

	t.Run("AreaTest/test_access", func(t *testing.T) {
		a := gis.A("sq_m", 10000)
		ha, err := a.Get("ha")
		testutil.AssertNoError(t, err)
		testutil.AssertAlmostEqual(t, ha, 1.0, 6)
	})

	t.Run("AreaTest/test_access_invalid_a", func(t *testing.T) {
		a := gis.A("sq_m", 100)
		if _, err := a.Get("foobar"); err == nil {
			t.Fatal("expected error")
		}
	})

	t.Run("AreaTest/test_addition", func(t *testing.T) {
		a1 := gis.A("sq_m", 100)
		a2 := gis.A("sq_m", 50)
		v, _ := a1.Add(a2).Get("sq_m")
		testutil.AssertAlmostEqual(t, v, 150, 6)
		v2, _ := a1.Sub(a2).Get("sq_m")
		testutil.AssertAlmostEqual(t, v2, 50, 6)
	})

	t.Run("AreaTest/test_multiplication", func(t *testing.T) {
		a1 := gis.A("sq_m", 100)
		v, _ := a1.MulScalar(3).Get("sq_m")
		testutil.AssertAlmostEqual(t, v, 300, 6)
		v2, _ := a1.DivScalar(4).Get("sq_m")
		testutil.AssertAlmostEqual(t, v2, 25, 6)
	})

	t.Run("AreaTest/test_unit_conversions", func(t *testing.T) {
		a := gis.A("sq_km", 1)
		sqm, _ := a.Get("sq_m")
		testutil.AssertAlmostEqual(t, sqm, 1000000, 4)
		ha, _ := a.Get("ha")
		testutil.AssertAlmostEqual(t, ha, 100, 4)
	})

	t.Run("AreaTest/test_comparisons", func(t *testing.T) {
		a1 := gis.A("sq_m", 100)
		a2 := gis.A("sq_km", 1)
		if a1.Cmp(a2) >= 0 || a2.Cmp(a1) <= 0 {
			t.Fatal("comparison failed")
		}
		if !a1.Bool() || gis.A("sq_m", 0).Bool() {
			t.Fatal("Bool() mismatch")
		}
	})

	t.Run("AreaTest/test_units_str", func(t *testing.T) {
		if got := fmt.Sprintf("%s", gis.A("sq_m", 100)); got != "100.0 sq_m" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("AreaTest/test_hectare", func(t *testing.T) {
		a := gis.A("hectare", 2)
		sqm, _ := a.Get("sq_m")
		testutil.AssertAlmostEqual(t, sqm, 20000, 5)
	})

	t.Run("AreaTest/test_hectare_unit_att_name", func(t *testing.T) {
		got, err := gis.AreaUnitAttname("hectare")
		testutil.AssertNoError(t, err)
		if got != "ha" {
			t.Fatalf("got %q, want ha", got)
		}
	})

	t.Run("AreaTest/test_hash", func(t *testing.T) {
		a1 := gis.A("sq_m", 10000)
		a2 := gis.A("ha", 1)
		if a1.Hash() != a2.Hash() {
			t.Fatalf("hashes differ: %d vs %d", a1.Hash(), a2.Hash())
		}
	})
}
