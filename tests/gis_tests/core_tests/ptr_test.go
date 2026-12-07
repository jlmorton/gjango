package core_tests

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jlmorton/gjango/gis"
)

func TestCPointerBase(t *testing.T) {
	t.Run("CPointerBaseTests/test", func(t *testing.T) {
		freed := 0
		dummyType := reflect.TypeOf((*int)(nil))
		ptr := gis.NewCPointerBase(dummyType, func(a any) error {
			freed++
			return nil
		}, errors.New("null pointer"))
		if _, err := ptr.Ptr(); err == nil {
			t.Fatal("expected error reading unset ptr")
		}
		v := 42
		if err := ptr.SetPtr(&v); err != nil {
			t.Fatal(err)
		}
		got, err := ptr.Ptr()
		if err != nil || got != &v {
			t.Fatalf("unexpected ptr: %v %v", got, err)
		}
		ptr.Close()
		if freed != 1 {
			t.Fatalf("expected destructor called once, got %d", freed)
		}
	})

	t.Run("CPointerBaseTests/test_destructor_catches_importerror", func(t *testing.T) {
		dummyType := reflect.TypeOf((*int)(nil))
		ptr := gis.NewCPointerBase(dummyType, func(a any) error {
			return errors.New("AttributeError: 'NoneType' object has no attribute 'foo'")
		}, errors.New("null pointer"))
		v := 7
		if err := ptr.SetPtr(&v); err != nil {
			t.Fatal(err)
		}
		// Should not panic when closing
		ptr.Close()
	})
}
