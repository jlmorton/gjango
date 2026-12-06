package model_utils

import (
	"errors"
	"testing"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/orm"
)

func TestNamedTupleClassTests(t *testing.T) {
	t.Run("NamedTupleClassTests/test_immutability", func(t *testing.T) {
		rowClass := orm.CreateNamedTupleClass("field1", "field2")
		row, err := rowClass("value1", "value2")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		v1, err := row.Get("field1")
		if err != nil || v1 != "value1" {
			t.Fatalf("Get(field1) = (%v, %v), want value1", v1, err)
		}
		v2, err := row.Get("field2")
		if err != nil || v2 != "value2" {
			t.Fatalf("Get(field2) = (%v, %v), want value2", v2, err)
		}
		err = row.Set("field3", "value3")
		if !errors.Is(err, dberr.ErrFieldError) {
			t.Fatalf("expected immutability error, got %v", err)
		}
	})
}
