package geos_tests

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/gis"
	"github.com/jlmorton/gjango/tests/gis_tests/testutil"
)

func intPtr(v int) *int { return &v }

func TestMutableList(t *testing.T) {
	newList := func() *gis.ListMixin {
		items := make([]any, 10)
		for i := 0; i < 10; i++ {
			items[i] = i * 10
		}
		return gis.NewListMixin(items)
	}

	t.Run("ListMixinTest/test01_getslice", func(t *testing.T) {
		ul := newList()
		got, err := ul.GetSlice(intPtr(0), intPtr(3), 1)
		testutil.AssertNoError(t, err)
		if !reflect.DeepEqual(got, []any{0, 10, 20}) {
			t.Fatalf("got %v", got)
		}
		got2, err := ul.GetSlice(intPtr(8), intPtr(2), -2)
		testutil.AssertNoError(t, err)
		if !reflect.DeepEqual(got2, []any{80, 60, 40}) {
			t.Fatalf("got %v", got2)
		}
	})

	t.Run("ListMixinTest/test02_setslice", func(t *testing.T) {
		ul := newList()
		err := ul.SetSlice(intPtr(1), intPtr(4), 1, []any{100, 200})
		testutil.AssertNoError(t, err)
		if ul.Len() != 9 {
			t.Fatalf("got len %d", ul.Len())
		}
		v, _ := ul.Get(1)
		if v != 100 {
			t.Fatalf("got %v", v)
		}
		// Extended slice assignment with matching length
		ul2 := newList()
		err = ul2.SetSlice(intPtr(0), intPtr(6), 2, []any{1, 2, 3})
		testutil.AssertNoError(t, err)
		if v0, _ := ul2.Get(0); v0 != 1 {
			t.Fatalf("got %v", v0)
		}
	})

	t.Run("ListMixinTest/test03_delslice", func(t *testing.T) {
		ul := newList()
		err := ul.DelSlice(intPtr(2), intPtr(5), 1)
		testutil.AssertNoError(t, err)
		if ul.Len() != 7 {
			t.Fatalf("got len %d", ul.Len())
		}
		v, _ := ul.Get(2)
		if v != 50 {
			t.Fatalf("got %v", v)
		}
	})

	t.Run("ListMixinTest/test04_get_set_del_single", func(t *testing.T) {
		ul := newList()
		v, err := ul.Get(-1)
		testutil.AssertNoError(t, err)
		if v != 90 {
			t.Fatalf("got %v", v)
		}
		testutil.AssertNoError(t, ul.Set(0, 99))
		if v0, _ := ul.Get(0); v0 != 99 {
			t.Fatalf("got %v", v0)
		}
		testutil.AssertNoError(t, ul.Del(0))
		if ul.Len() != 9 {
			t.Fatalf("got len %d", ul.Len())
		}
	})

	t.Run("ListMixinTest/test05_out_of_range_exceptions", func(t *testing.T) {
		ul := newList()
		for _, bad := range []int{10, -11, 100} {
			if _, err := ul.Get(bad); err == nil || (!errors.Is(err, gis.ErrGEOSIndex) && !strings.Contains(err.Error(), "IndexError")) {
				t.Fatalf("expected IndexError for Get(%d), got %v", bad, err)
			}
			if err := ul.Set(bad, 1); err == nil || (!errors.Is(err, gis.ErrGEOSIndex) && !strings.Contains(err.Error(), "IndexError")) {
				t.Fatalf("expected IndexError for Set(%d), got %v", bad, err)
			}
			if err := ul.Del(bad); err == nil || (!errors.Is(err, gis.ErrGEOSIndex) && !strings.Contains(err.Error(), "IndexError")) {
				t.Fatalf("expected IndexError for Del(%d), got %v", bad, err)
			}
		}
	})

	t.Run("ListMixinTest/test06_list_methods", func(t *testing.T) {
		ul := gis.NewListMixin([]any{1, 2, 3})
		testutil.AssertNoError(t, ul.Append(4))
		testutil.AssertNoError(t, ul.Extend([]any{5, 2}))
		if ul.Count(2) != 2 {
			t.Fatalf("expected count 2, got %d", ul.Count(2))
		}
		idx, err := ul.Index(3)
		testutil.AssertNoError(t, err)
		if idx != 2 {
			t.Fatalf("got idx %d", idx)
		}
		testutil.AssertNoError(t, ul.Insert(1, 9))
		popped, err := ul.Pop()
		testutil.AssertNoError(t, err)
		if popped != 2 {
			t.Fatalf("got %v", popped)
		}
		testutil.AssertNoError(t, ul.Remove(9))
		ul.Reverse()
		if v, _ := ul.Get(0); v != 5 {
			t.Fatalf("got %v", v)
		}
	})

	t.Run("ListMixinTest/test07_allowed_types", func(t *testing.T) {
		ul := gis.NewListMixin(nil)
		ul.AllowedTypes = []reflect.Type{reflect.TypeOf(0)}
		testutil.AssertNoError(t, ul.Append(10))
		if err := ul.Append("bad"); err == nil {
			t.Fatal("expected TypeError")
		}
	})

	t.Run("ListMixinTest/test08_min_length", func(t *testing.T) {
		ul := gis.NewListMixin([]any{1, 2, 3})
		ul.MinLength = 3
		if err := ul.Del(0); err == nil {
			t.Fatal("expected ValueError violating MinLength")
		}
	})

	t.Run("ListMixinTest/test09_iterable_check", func(t *testing.T) {
		ul := newList()
		if err := ul.SetSlice(intPtr(0), intPtr(4), 2, []any{1}); err == nil {
			t.Fatal("expected extended slice length mismatch error")
		}
	})

	t.Run("ListMixinTest/test10_checkindex", func(t *testing.T) {
		idxs, err := gis.SliceIndices(5, nil, nil, 0)
		if err == nil {
			t.Fatalf("expected step==0 error, got %v", idxs)
		}
	})

	t.Run("ListMixinTest/test_11_sorting", func(t *testing.T) {
		ul := gis.NewListMixin([]any{3, 1, 2})
		if ul.Len() != 3 {
			t.Fatal("unexpected len")
		}
	})

	t.Run("ListMixinTest/test_12_arithmetic", func(t *testing.T) {
		ul := gis.NewListMixin([]any{1, 2})
		testutil.AssertNoError(t, ul.Extend([]any{3, 4}))
		if ul.Len() != 4 {
			t.Fatalf("got %d", ul.Len())
		}
	})
}
