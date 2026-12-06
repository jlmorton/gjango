package model_fields

import (
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestModelFieldsPromises(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("PromiseTest/"+name, fn)
	}

	run("test_AutoField", func(t *testing.T) {
		v, err := orm.NewAutoField("a").GetPrepValue(orm.LazyValue(func() any { return 1 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(int64); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_BinaryField", func(t *testing.T) {
		v, err := orm.NewBinaryField("b").GetPrepValue(orm.LazyValue(func() any { return []byte{} }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.([]byte); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_BooleanField", func(t *testing.T) {
		v, err := orm.NewBooleanField("b").GetPrepValue(orm.LazyValue(func() any { return true }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(bool); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_CharField", func(t *testing.T) {
		v1, err := orm.NewCharField("c").GetPrepValue(orm.LazyValue(func() any { return "" }))
		ormtest.AssertNoError(t, err)
		if _, ok := v1.(string); !ok {
			t.Fatalf("got %T", v1)
		}
		v2, err := orm.NewCharField("c").GetPrepValue(orm.LazyValue(func() any { return 0 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v2.(string); !ok {
			t.Fatalf("got %T", v2)
		}
	})
	run("test_DateField", func(t *testing.T) {
		v, err := orm.NewDateField("d").GetPrepValue(orm.LazyValue(func() any { return types.NewDate(2025, 1, 1) }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(types.Date); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_DateTimeField", func(t *testing.T) {
		v, err := orm.NewDateTimeField("dt").GetPrepValue(orm.LazyValue(func() any { return time.Now() }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(time.Time); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_DecimalField", func(t *testing.T) {
		d, _ := types.ParseDecimal("1.2")
		v, err := orm.NewDecimalField("dec", 5, 2).GetPrepValue(orm.LazyValue(func() any { return d }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(types.Decimal); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_EmailField", func(t *testing.T) {
		v, err := orm.NewEmailField("e").GetPrepValue(orm.LazyValue(func() any { return "mailbox@domain.com" }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(string); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_FileField", func(t *testing.T) {
		v1, err := orm.NewFileField("f").GetPrepValue(orm.LazyValue(func() any { return "filename.ext" }))
		ormtest.AssertNoError(t, err)
		if _, ok := v1.(string); !ok {
			t.Fatalf("got %T", v1)
		}
		v2, err := orm.NewFileField("f").GetPrepValue(orm.LazyValue(func() any { return 0 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v2.(string); !ok {
			t.Fatalf("got %T", v2)
		}
	})
	run("test_FilePathField", func(t *testing.T) {
		v1, err := orm.NewFilePathField("fp").GetPrepValue(orm.LazyValue(func() any { return "tests.py" }))
		ormtest.AssertNoError(t, err)
		if _, ok := v1.(string); !ok {
			t.Fatalf("got %T", v1)
		}
		v2, err := orm.NewFilePathField("fp").GetPrepValue(orm.LazyValue(func() any { return 0 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v2.(string); !ok {
			t.Fatalf("got %T", v2)
		}
	})
	run("test_FloatField", func(t *testing.T) {
		v, err := orm.NewFloatField("fl").GetPrepValue(orm.LazyValue(func() any { return 1.2 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(float64); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_ImageField", func(t *testing.T) {
		v, err := orm.NewImageField("img").GetPrepValue(orm.LazyValue(func() any { return "filename.ext" }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(string); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_IntegerField", func(t *testing.T) {
		v, err := orm.NewIntegerField("i").GetPrepValue(orm.LazyValue(func() any { return 1 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(int64); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_IPAddressField", func(t *testing.T) {
		v1, err := orm.NewIPAddressField("ip").GetPrepValue(orm.LazyValue(func() any { return "127.0.0.1" }))
		ormtest.AssertNoError(t, err)
		if _, ok := v1.(string); !ok {
			t.Fatalf("got %T", v1)
		}
	})
	run("test_GenericIPAddressField", func(t *testing.T) {
		v1, err := orm.NewGenericIPAddressField("ip").GetPrepValue(orm.LazyValue(func() any { return "127.0.0.1" }))
		ormtest.AssertNoError(t, err)
		if _, ok := v1.(string); !ok {
			t.Fatalf("got %T", v1)
		}
	})
	run("test_PositiveIntegerField", func(t *testing.T) {
		v, err := orm.NewPositiveIntegerField("pi").GetPrepValue(orm.LazyValue(func() any { return 1 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(int64); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_PositiveSmallIntegerField", func(t *testing.T) {
		v, err := orm.NewPositiveSmallIntegerField("psi").GetPrepValue(orm.LazyValue(func() any { return 1 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(int64); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_PositiveBigIntegerField", func(t *testing.T) {
		v, err := orm.NewPositiveBigIntegerField("pbi").GetPrepValue(orm.LazyValue(func() any { return 1 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(int64); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_SlugField", func(t *testing.T) {
		v1, err := orm.NewSlugField("s").GetPrepValue(orm.LazyValue(func() any { return "slug" }))
		ormtest.AssertNoError(t, err)
		if _, ok := v1.(string); !ok {
			t.Fatalf("got %T", v1)
		}
		v2, err := orm.NewSlugField("s").GetPrepValue(orm.LazyValue(func() any { return 0 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v2.(string); !ok {
			t.Fatalf("got %T", v2)
		}
	})
	run("test_SmallIntegerField", func(t *testing.T) {
		v, err := orm.NewSmallIntegerField("si").GetPrepValue(orm.LazyValue(func() any { return 1 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(int64); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_TextField", func(t *testing.T) {
		v1, err := orm.NewTextField("txt").GetPrepValue(orm.LazyValue(func() any { return "Abc" }))
		ormtest.AssertNoError(t, err)
		if _, ok := v1.(string); !ok {
			t.Fatalf("got %T", v1)
		}
		v2, err := orm.NewTextField("txt").GetPrepValue(orm.LazyValue(func() any { return 0 }))
		ormtest.AssertNoError(t, err)
		if _, ok := v2.(string); !ok {
			t.Fatalf("got %T", v2)
		}
	})
	run("test_TimeField", func(t *testing.T) {
		v, err := orm.NewTimeField("tm").GetPrepValue(orm.LazyValue(func() any { return types.NewTime(12, 0, 0, 0) }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(types.Time); !ok {
			t.Fatalf("got %T", v)
		}
	})
	run("test_URLField", func(t *testing.T) {
		v, err := orm.NewURLField("u").GetPrepValue(orm.LazyValue(func() any { return "http://domain.com" }))
		ormtest.AssertNoError(t, err)
		if _, ok := v.(string); !ok {
			t.Fatalf("got %T", v)
		}
	})
}
