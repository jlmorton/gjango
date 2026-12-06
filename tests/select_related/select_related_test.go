package select_related

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/go-django-orm/go-django-orm/db/conn"
	"github.com/go-django-orm/go-django-orm/db/dberr"
	"github.com/go-django-orm/go-django-orm/orm"
	"github.com/go-django-orm/go-django-orm/ormtest"
)

func createTree(t *testing.T, ctx context.Context, db *conn.DB, stringTree string) {
	t.Helper()
	names := strings.Fields(stringTree)
	if len(names) != 8 {
		t.Fatalf("expected 8 names, got %d (%v)", len(names), names)
	}

	dom, err := DomainObjects(db).Get(ctx, orm.KV{"name": names[0]})
	if err != nil {
		dom, err = DomainObjects(db).Create(ctx, orm.KV{"name": names[0]})
		ormtest.AssertNoError(t, err)
	}

	king, err := KingdomObjects(db).Get(ctx, orm.KV{"name": names[1]})
	if err != nil {
		king, err = KingdomObjects(db).Create(ctx, orm.KV{"name": names[1], "domain": dom})
		ormtest.AssertNoError(t, err)
	}

	phy, err := PhylumObjects(db).Get(ctx, orm.KV{"name": names[2]})
	if err != nil {
		phy, err = PhylumObjects(db).Create(ctx, orm.KV{"name": names[2], "kingdom": king})
		ormtest.AssertNoError(t, err)
	}

	kl, err := KlassObjects(db).Get(ctx, orm.KV{"name": names[3]})
	if err != nil {
		kl, err = KlassObjects(db).Create(ctx, orm.KV{"name": names[3], "phylum": phy})
		ormtest.AssertNoError(t, err)
	}

	ord, err := OrderObjects(db).Get(ctx, orm.KV{"name": names[4]})
	if err != nil {
		ord, err = OrderObjects(db).Create(ctx, orm.KV{"name": names[4], "klass": kl})
		ormtest.AssertNoError(t, err)
	}

	fam, err := FamilyObjects(db).Get(ctx, orm.KV{"name": names[5]})
	if err != nil {
		fam, err = FamilyObjects(db).Create(ctx, orm.KV{"name": names[5], "order": ord})
		ormtest.AssertNoError(t, err)
	}

	gen, err := GenusObjects(db).Get(ctx, orm.KV{"name": names[6]})
	if err != nil {
		gen, err = GenusObjects(db).Create(ctx, orm.KV{"name": names[6], "family": fam})
		ormtest.AssertNoError(t, err)
	}

	_, err = SpeciesObjects(db).Get(ctx, orm.KV{"name": names[7]})
	if err != nil {
		_, err = SpeciesObjects(db).Create(ctx, orm.KV{"name": names[7], "genus": gen})
		ormtest.AssertNoError(t, err)
	}
}

func assertFieldErrorMessage(t *testing.T, err error, want string) {
	t.Helper()
	ormtest.AssertErrorIs(t, err, dberr.ErrFieldError)
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("expected error containing %q, got %q", want, err.Error())
	}
}

func TestSelectRelatedTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)
	ctx := context.Background()
	db := tc.DB()

	createTree(t, ctx, db, "Eukaryota Animalia Anthropoda Insecta Diptera Drosophilidae Drosophila melanogaster")
	createTree(t, ctx, db, "Eukaryota Animalia Chordata Mammalia Primates Hominidae Homo sapiens")
	createTree(t, ctx, db, "Eukaryota Plantae Magnoliophyta Magnoliopsida Fabales Fabaceae Pisum sativum")
	createTree(t, ctx, db, "Eukaryota Fungi Basidiomycota Homobasidiomycatae Agaricales Amanitacae Amanita muscaria")

	tc.RunCtx("SelectRelatedTests/test_access_fks_without_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 8, func(ctx context.Context) error {
			fly, err := SpeciesObjects(db).Get(ctx, orm.KV{"name": "melanogaster"})
			if err != nil {
				return err
			}
			g, err := fly.Genus(ctx, db)
			if err != nil {
				return err
			}
			f, err := g.Family(ctx, db)
			if err != nil {
				return err
			}
			o, err := f.Order(ctx, db)
			if err != nil {
				return err
			}
			k, err := o.Klass(ctx, db)
			if err != nil {
				return err
			}
			p, err := k.Phylum(ctx, db)
			if err != nil {
				return err
			}
			kg, err := p.Kingdom(ctx, db)
			if err != nil {
				return err
			}
			d, err := kg.Domain(ctx, db)
			if err != nil {
				return err
			}
			if d.Name != "Eukaryota" {
				return fmt.Errorf("expected Eukaryota, got %q", d.Name)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedTests/test_access_fks_with_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			person, err := SpeciesObjects(db).SelectRelated("genus__family__order__klass__phylum__kingdom__domain").Get(ctx, orm.KV{"name": "sapiens"})
			if err != nil {
				return err
			}
			g, err := person.Genus(ctx, db)
			if err != nil {
				return err
			}
			f, err := g.Family(ctx, db)
			if err != nil {
				return err
			}
			o, err := f.Order(ctx, db)
			if err != nil {
				return err
			}
			k, err := o.Klass(ctx, db)
			if err != nil {
				return err
			}
			p, err := k.Phylum(ctx, db)
			if err != nil {
				return err
			}
			kg, err := p.Kingdom(ctx, db)
			if err != nil {
				return err
			}
			d, err := kg.Domain(ctx, db)
			if err != nil {
				return err
			}
			if d.Name != "Eukaryota" {
				return fmt.Errorf("expected Eukaryota, got %q", d.Name)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedTests/test_list_without_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 9, func(ctx context.Context) error {
			world, err := SpeciesObjects(db).All().Fetch(ctx)
			if err != nil {
				return err
			}
			families := make([]string, 0, len(world))
			for _, o := range world {
				g, err := o.Genus(ctx, db)
				if err != nil {
					return err
				}
				f, err := g.Family(ctx, db)
				if err != nil {
					return err
				}
				families = append(families, f.Name)
			}
			slices.Sort(families)
			want := []string{"Amanitacae", "Drosophilidae", "Fabaceae", "Hominidae"}
			if !slices.Equal(families, want) {
				return fmt.Errorf("got %v, want %v", families, want)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedTests/test_list_with_select_related", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			world, err := SpeciesObjects(db).SelectRelated().Fetch(ctx)
			if err != nil {
				return err
			}
			families := make([]string, 0, len(world))
			for _, o := range world {
				g, err := o.Genus(ctx, db)
				if err != nil {
					return err
				}
				f, err := g.Family(ctx, db)
				if err != nil {
					return err
				}
				families = append(families, f.Name)
			}
			slices.Sort(families)
			want := []string{"Amanitacae", "Drosophilidae", "Fabaceae", "Hominidae"}
			if !slices.Equal(families, want) {
				return fmt.Errorf("got %v, want %v", families, want)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedTests/test_list_with_depth", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 5, func(ctx context.Context) error {
			world, err := SpeciesObjects(db).SelectRelated("genus__family").Fetch(ctx)
			if err != nil {
				return err
			}
			orders := make([]string, 0, len(world))
			for _, o := range world {
				g, err := o.Genus(ctx, db)
				if err != nil {
					return err
				}
				f, err := g.Family(ctx, db)
				if err != nil {
					return err
				}
				ord, err := f.Order(ctx, db)
				if err != nil {
					return err
				}
				orders = append(orders, ord.Name)
			}
			slices.Sort(orders)
			want := []string{"Agaricales", "Diptera", "Fabales", "Primates"}
			if !slices.Equal(orders, want) {
				return fmt.Errorf("got %v, want %v", orders, want)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedTests/test_select_related_with_extra", func(t *testing.T, ctx context.Context, db *conn.DB) {
		items, err := SpeciesObjects(db).All().SelectRelated().Extra(map[string]string{"a": "select_related_species.id + 10"}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		if len(items) == 0 {
			t.Fatal("expected non-empty items")
		}
		s := items[0]
		extraVal, ok := s.State().GetExtra("a")
		if !ok {
			t.Fatal("expected extra 'a'")
		}
		if fmt.Sprintf("%v", extraVal) != fmt.Sprintf("%d", s.ID+10) {
			t.Fatalf("expected %d, got %v", s.ID+10, extraVal)
		}
	})

	tc.RunCtx("SelectRelatedTests/test_certain_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			world, err := SpeciesObjects(db).SelectRelated("genus__family").Fetch(ctx)
			if err != nil {
				return err
			}
			families := make([]string, 0, len(world))
			for _, o := range world {
				g, err := o.Genus(ctx, db)
				if err != nil {
					return err
				}
				f, err := g.Family(ctx, db)
				if err != nil {
					return err
				}
				families = append(families, f.Name)
			}
			slices.Sort(families)
			want := []string{"Amanitacae", "Drosophilidae", "Fabaceae", "Hominidae"}
			if !slices.Equal(families, want) {
				return fmt.Errorf("got %v, want %v", families, want)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedTests/test_more_certain_fields", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 2, func(ctx context.Context) error {
			world, err := SpeciesObjects(db).Filter(orm.KV{"genus__name": "Amanita"}).SelectRelated("genus__family").Fetch(ctx)
			if err != nil {
				return err
			}
			orders := make([]string, 0, len(world))
			for _, o := range world {
				g, err := o.Genus(ctx, db)
				if err != nil {
					return err
				}
				f, err := g.Family(ctx, db)
				if err != nil {
					return err
				}
				ord, err := f.Order(ctx, db)
				if err != nil {
					return err
				}
				orders = append(orders, ord.Name)
			}
			want := []string{"Agaricales"}
			if !slices.Equal(orders, want) {
				return fmt.Errorf("got %v, want %v", orders, want)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedTests/test_field_traversal", func(t *testing.T, ctx context.Context, db *conn.DB) {
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			sp, err := SpeciesObjects(db).All().SelectRelated("genus__family__order").OrderBy("id").Slice(0, 1).Get(ctx)
			if err != nil {
				return err
			}
			g, err := sp.Genus(ctx, db)
			if err != nil {
				return err
			}
			f, err := g.Family(ctx, db)
			if err != nil {
				return err
			}
			ord, err := f.Order(ctx, db)
			if err != nil {
				return err
			}
			if ord.Name != "Diptera" {
				return fmt.Errorf("expected Diptera, got %q", ord.Name)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedTests/test_none_clears_list", func(t *testing.T, ctx context.Context, db *conn.DB) {
		queryset := SpeciesObjects(db).SelectRelated("genus").SelectRelated("")
		if queryset.RawQuery().SelectRelatedAll || len(queryset.RawQuery().SelectRelated) != 0 {
			t.Fatalf("expected select_related cleared, got all=%v map=%v", queryset.RawQuery().SelectRelatedAll, queryset.RawQuery().SelectRelated)
		}
	})

	tc.RunCtx("SelectRelatedTests/test_chaining", func(t *testing.T, ctx context.Context, db *conn.DB) {
		allSpecies, err := SpeciesObjects(db).OrderBy("id").Slice(0, 2).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		parent1, parent2 := allSpecies[0], allSpecies[1]
		_, err = HybridSpeciesObjects(db).Create(ctx, orm.KV{
			"name":     "hybrid",
			"parent_1": parent1,
			"parent_2": parent2,
		})
		ormtest.AssertNoError(t, err)
		qs := HybridSpeciesObjects(db).SelectRelated("parent_1").SelectRelated("parent_2")
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			objs, err := qs.Fetch(ctx)
			if err != nil {
				return err
			}
			obj := objs[0]
			p1, err := obj.Parent1(ctx, db)
			if err != nil {
				return err
			}
			p2, err := obj.Parent2(ctx, db)
			if err != nil {
				return err
			}
			if !orm.Equal(p1, parent1) {
				return fmt.Errorf("expected parent_1=%v, got %v", parent1, p1)
			}
			if !orm.Equal(p2, parent2) {
				return fmt.Errorf("expected parent_2=%v, got %v", parent2, p2)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedTests/test_reverse_relation_caching", func(t *testing.T, ctx context.Context, db *conn.DB) {
		species, err := SpeciesObjects(db).SelectRelated("genus").Filter(orm.KV{"name": "melanogaster"}).First(ctx)
		ormtest.AssertNoError(t, err)
		var genus *Genus
		ormtest.AssertNumQueriesCtx(t, ctx, db, 0, func(ctx context.Context) error {
			g, err := species.Genus(ctx, db)
			if err != nil {
				return err
			}
			genus = g
			if g.Name != "Drosophila" {
				return fmt.Errorf("expected Drosophila, got %q", g.Name)
			}
			return nil
		})
		if len(genus.State().FieldsCache) != 0 {
			t.Fatalf("expected empty genus fields_cache, got %v", genus.State().FieldsCache)
		}
		ormtest.AssertNumQueriesCtx(t, ctx, db, 1, func(ctx context.Context) error {
			rel, err := genus.SpeciesSet(db)
			if err != nil {
				return err
			}
			firstM, err := rel.All().First(ctx)
			if err != nil {
				return err
			}
			firstSp := firstM.(*Species)
			if firstSp.Name != "melanogaster" {
				return fmt.Errorf("expected melanogaster, got %q", firstSp.Name)
			}
			return nil
		})
	})

	tc.RunCtx("SelectRelatedTests/test_select_related_after_values", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := SpeciesObjects(db).ValuesQuery("name").SelectRelated("genus").Maps(ctx)
		if err == nil || !strings.Contains(err.Error(), "Cannot call select_related() after .values() or .values_list()") {
			t.Fatalf("expected Cannot call select_related() after .values() or .values_list(), got %v", err)
		}
	})

	tc.RunCtx("SelectRelatedTests/test_select_related_after_values_list", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := SpeciesObjects(db).ValuesListQuery("name").SelectRelated("genus").Rows(ctx)
		if err == nil || !strings.Contains(err.Error(), "Cannot call select_related() after .values() or .values_list()") {
			t.Fatalf("expected Cannot call select_related() after .values() or .values_list(), got %v", err)
		}
	})
}

func TestSelectRelatedValidationTests(t *testing.T) {
	tc := ormtest.NewTestCase(t, orm.DefaultRegistry)

	const nonRelationalError = "Non-relational field given in select_related: '%s'. Choices are: %s"
	const invalidError = "Invalid field name(s) given in select_related: '%s'. Choices are: %s"

	tc.RunCtx("SelectRelatedValidationTests/test_non_relational_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := SpeciesObjects(db).SelectRelated("name__some_field").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(nonRelationalError, "name", "genus"))

		_, err = SpeciesObjects(db).SelectRelated("name").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(nonRelationalError, "name", "genus"))

		_, err = DomainObjects(db).SelectRelated("name").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(nonRelationalError, "name", "(none)"))
	})

	tc.RunCtx("SelectRelatedValidationTests/test_non_relational_field_nested", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := SpeciesObjects(db).SelectRelated("genus__name").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(nonRelationalError, "name", "family"))
	})

	tc.RunCtx("SelectRelatedValidationTests/test_many_to_many_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := PizzaObjects(db).SelectRelated("toppings").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(invalidError, "toppings", "(none)"))
	})

	tc.RunCtx("SelectRelatedValidationTests/test_reverse_relational_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := SpeciesObjects(db).SelectRelated("child_1").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(invalidError, "child_1", "genus"))
	})

	tc.RunCtx("SelectRelatedValidationTests/test_invalid_field", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := SpeciesObjects(db).SelectRelated("invalid_field").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(invalidError, "invalid_field", "genus"))

		_, err = SpeciesObjects(db).SelectRelated("genus__related_invalid_field").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(invalidError, "related_invalid_field", "family"))

		_, err = DomainObjects(db).SelectRelated("invalid_field").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(invalidError, "invalid_field", "(none)"))
	})

	tc.RunCtx("SelectRelatedValidationTests/test_generic_relations", func(t *testing.T, ctx context.Context, db *conn.DB) {
		_, err := BookmarkObjects(db).SelectRelated("tags").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(invalidError, "tags", "(none)"))

		_, err = TaggedItemObjects(db).SelectRelated("content_object").Fetch(ctx)
		assertFieldErrorMessage(t, err, fmt.Sprintf(invalidError, "content_object", "content_type"))
	})
}
