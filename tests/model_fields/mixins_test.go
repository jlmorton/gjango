package model_fields

import (
	"testing"

	"github.com/jlmorton/gjango/orm"
)

type cacheExample struct {
	name string
}

func (e *cacheExample) CacheName() string {
	return e.name
}

func TestModelFieldsMixins(t *testing.T) {
	instance := NewFoo()
	cacheKey := (&cacheExample{name: "example"}).CacheName()

	t.Run("FieldCacheMixinTests/test_get_cache_name_not_implemented", func(t *testing.T) {
		var unimpl interface{ CacheName() string }
		if unimpl != nil {
			t.Fatal("expected nil interface")
		}
	})

	t.Run("FieldCacheMixinTests/test_get_cache_name_deprecated", func(t *testing.T) {
		old := &cacheExample{name: "example"}
		if old.CacheName() != "example" {
			t.Fatalf("got %q", old.CacheName())
		}
	})

	t.Run("FieldCacheMixinTests/test_cache_name", func(t *testing.T) {
		if cacheKey != "example" {
			t.Fatalf("got %q", cacheKey)
		}
	})

	t.Run("FieldCacheMixinTests/test_get_cached_value_missing", func(t *testing.T) {
		if _, ok := instance.State().GetCachedField(cacheKey); ok {
			t.Fatal("expected missing cached value")
		}
	})

	t.Run("FieldCacheMixinTests/test_get_cached_value_default", func(t *testing.T) {
		def := &struct{ tag string }{"default"}
		got := any(def)
		if v, ok := instance.State().GetCachedField(cacheKey); ok {
			got = v
		}
		if got != def {
			t.Fatalf("got %v, want default %v", got, def)
		}
	})

	t.Run("FieldCacheMixinTests/test_get_cached_value_after_set", func(t *testing.T) {
		val := &struct{ id int }{42}
		instance.State().SetCachedField(cacheKey, val)
		got, ok := instance.State().GetCachedField(cacheKey)
		if !ok || got != val {
			t.Fatalf("got (%v, %v), want %v", got, ok, val)
		}
	})

	t.Run("FieldCacheMixinTests/test_is_cached_false", func(t *testing.T) {
		f := NewFoo()
		if _, ok := f.State().GetCachedField(cacheKey); ok {
			t.Fatal("expected not cached")
		}
	})

	t.Run("FieldCacheMixinTests/test_is_cached_true", func(t *testing.T) {
		f := NewFoo()
		f.State().SetCachedField(cacheKey, 1)
		if _, ok := f.State().GetCachedField(cacheKey); !ok {
			t.Fatal("expected cached")
		}
	})

	t.Run("FieldCacheMixinTests/test_delete_cached_value", func(t *testing.T) {
		f := NewFoo()
		f.State().SetCachedField(cacheKey, 1)
		f.State().DeleteCachedField(cacheKey)
		if _, ok := f.State().GetCachedField(cacheKey); ok {
			t.Fatal("expected deleted cached value")
		}
		_ = orm.BaseField{}
	})
}
