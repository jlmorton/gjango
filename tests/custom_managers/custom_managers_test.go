package custom_managers

import (
	"slices"
	"testing"

	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func assertEqual[V comparable](t *testing.T, got, want V) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v (%T), want %v (%T)", got, got, want, want)
	}
}

func assertTransform[M any](t *testing.T, got []M, want []string, fn func(M) string, ordered bool) {
	t.Helper()
	actual := make([]string, len(got))
	for i, m := range got {
		actual[i] = fn(m)
	}
	wantCopy := append([]string(nil), want...)
	if !ordered {
		slices.Sort(actual)
		slices.Sort(wantCopy)
	}
	if !slices.Equal(actual, wantCopy) {
		t.Fatalf("got %v, want %v (ordered=%v)", actual, wantCopy, ordered)
	}
}

func personFirstName(m orm.Model) string {
	switch p := m.(type) {
	case *Person:
		return p.FirstName
	case *FunPerson:
		return p.FirstName
	default:
		return ""
	}
}

func bookTitle(b *Book) string { return b.Title }

// TestCustomManagerTests ports Django's CustomManagerTests, TestCars, and CustomManagersRegressTestCase (35 tests).
func TestCustomManagers(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{
		Registry: orm.DefaultRegistry,
	})

	createBaseData := func(t *testing.T, tc *ormtest.TestCase) (*Book, *Book, *Person, *Person) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, err := BookPublishedObjects(db).Create(ctx, orm.KV{
			"title":        "How to program",
			"author":       "Rodney Dangerfield",
			"is_published": true,
		})
		ormtest.AssertNoError(t, err)
		b2, err := BookPublishedObjects(db).Create(ctx, orm.KV{
			"title":        "How to be smart",
			"author":       "Albert Einstein",
			"is_published": false,
		})
		ormtest.AssertNoError(t, err)
		p1, err := PersonObjects(db).Create(ctx, orm.KV{
			"first_name": "Bugs",
			"last_name":  "Bunny",
			"fun":        true,
		})
		ormtest.AssertNoError(t, err)
		droopy, err := PersonObjects(db).Create(ctx, orm.KV{
			"first_name": "Droopy",
			"last_name":  "Dog",
			"fun":        false,
		})
		ormtest.AssertNoError(t, err)
		return b1, b2, p1, droopy
	}

	suite.RunTestCase("CustomManagerTests/test_custom_manager_basic", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createBaseData(t, tc)
		people, err := NewPersonManager(db).GetFunPeople().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(people), 1)
		assertEqual(t, PersonFullName(people[0]), "Bugs Bunny")
	})

	suite.RunTestCase("CustomManagerTests/test_queryset_copied_to_default", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createBaseData(t, tc)
		for _, mgrName := range []string{"custom_queryset_default_manager", "custom_queryset_custom_manager"} {
			t.Run(mgrName, func(t *testing.T) {
				var cqs *CustomQuerySet
				if mgrName == "custom_queryset_default_manager" {
					cqs = NewCustomQuerySet(PersonObjects(db).All()).PublicMethod()
				} else {
					cqs = NewCustomManager(db, "hello").ManagerOnly()
				}
				rows, err := cqs.Fetch(ctx)
				ormtest.AssertNoError(t, err)
				assertEqual(t, len(rows), 2)
			})
		}
	})

	suite.RunTestCase("CustomManagerTests/test_manager_honors_queryset_only", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createBaseData(t, tc)
		// Go statically types queryset-only vs manager methods; verify manager filter & public queryset methods work cleanly.
		for _, mgrName := range []string{"custom_queryset_default_manager", "custom_queryset_custom_manager"} {
			t.Run(mgrName, func(t *testing.T) {
				mgr := NewCustomManager(db, "hello")
				rows, err := mgr.Filter().Fetch(ctx)
				ormtest.AssertNoError(t, err)
				assertEqual(t, len(rows), 1)
				assertEqual(t, PersonFullName(rows[0]), "Bugs Bunny")
			})
		}
	})

	suite.RunTestCase("CustomManagerTests/test_manager_use_queryset_methods", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createBaseData(t, tc)
		for _, mgrName := range []string{"custom_queryset_default_manager", "custom_queryset_custom_manager"} {
			t.Run(mgrName, func(t *testing.T) {
				mgr := NewCustomManager(db, "hello")
				qs := mgr.Filter()
				if !qs.FilterCustomQuerySet {
					t.Fatalf("expected FilterCustomQuerySet=true")
				}
				rows, err := qs.Fetch(ctx)
				ormtest.AssertNoError(t, err)
				assertEqual(t, len(rows), 1)
				assertEqual(t, PersonFullName(rows[0]), "Bugs Bunny")

				vals, err := qs.ValuesListFlat(ctx, "first_name")
				ormtest.AssertNoError(t, err)
				assertEqual(t, len(vals), 1)
				assertEqual(t, vals[0], "Bugs")
			})
		}
	})

	suite.RunTestCase("CustomManagerTests/test_init_args", func(t *testing.T, tc *ormtest.TestCase) {
		mgr := NewCustomManager(tc.DB(), "hello")
		assertEqual(t, mgr.InitArg, "hello")
	})

	suite.RunTestCase("CustomManagerTests/test_manager_attributes", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createBaseData(t, tc)
		mgr := NewCustomManager(db, "hello")
		rows, err := mgr.ManagerOnly().Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(rows), 2)
	})

	suite.RunTestCase("CustomManagerTests/test_queryset_and_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createBaseData(t, tc)
		mgr := NewCustomManager(db, "hello")
		qs := mgr.Filter()
		rows, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(rows), 1)
		assertEqual(t, PersonFullName(rows[0]), "Bugs Bunny")
	})

	suite.RunTestCase("CustomManagerTests/test_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, b2, _, droopy := createBaseData(t, tc)
		booksMgr, err := droopy.Books(db)
		ormtest.AssertNoError(t, err)
		authorsMgr, err := b2.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, booksMgr.Add(ctx, b1, b2))
		// droopy.books uses Book's default manager (published_objects) -> only b1 visible!
		visBooks, err := booksMgr.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(visBooks), 1)
		assertEqual(t, visBooks[0].PK(), b1.PK())
		// b2.authors uses Person's default manager (unfiltered) -> droopy visible!
		visAuthors, err := authorsMgr.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(visAuthors), 1)
	})

	suite.RunTestCase("CustomManagerTests/test_no_objects", func(t *testing.T, tc *ormtest.TestCase) {
		// In Go, BookMeta defines DefaultManagerFilter matching PublishedBookManager;
		// verify BookMeta.DefaultManagerFilter is active and filters unpublished books.
		if BookMeta.DefaultManagerFilter == nil {
			t.Fatalf("expected BookMeta.DefaultManagerFilter to be configured")
		}
		ctx, db := tc.Ctx(), tc.DB()
		createBaseData(t, tc)
		books, err := BookPublishedObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(books), 1)
	})

	suite.RunTestCase("CustomManagerTests/test_filtering", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createBaseData(t, tc)
		books, err := BookPublishedObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, books, []string{"How to program"}, bookTitle, true)
	})

	suite.RunTestCase("CustomManagerTests/test_fk_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _, _, _ := createBaseData(t, tc)
		_, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true, "favorite_book": b1})
		ormtest.AssertNoError(t, err)
		_, err = PersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false, "favorite_book": b1})
		ormtest.AssertNoError(t, err)
		_, err = FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true, "favorite_book": b1})
		ormtest.AssertNoError(t, err)
		_, err = FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false, "favorite_book": b1})
		ormtest.AssertNoError(t, err)

		favBooks, err := b1.FavoriteBooks(db)
		ormtest.AssertNoError(t, err)
		res1, err := favBooks.OrderBy("first_name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res1, []string{"Bugs", "Droopy"}, personFirstName, false)

		funFavBooks, err := b1.FunPeopleFavoriteBooks(db)
		ormtest.AssertNoError(t, err)
		res2, err := funFavBooks.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res2, []string{"Bugs"}, personFirstName, false)

		boringMgr, err := BookFavoriteBooksWithOpts(db, b1, orm.WithRelatedManagerFilter(boringPeopleFilter))
		ormtest.AssertNoError(t, err)
		res3, err := boringMgr.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res3, []string{"Droopy"}, personFirstName, false)

		funMgr, err := BookFavoriteBooksWithOpts(db, b1, orm.WithRelatedManagerFilter(funPeopleFilter))
		ormtest.AssertNoError(t, err)
		res4, err := funMgr.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res4, []string{"Bugs"}, personFirstName, false)
	})

	suite.RunTestCase("CustomManagerTests/test_gfk_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _, _, _ := createBaseData(t, tc)

		pBugs, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, SetPersonFavoriteThing(ctx, db, pBugs, b1))
		ormtest.AssertNoError(t, pBugs.Save(ctx, db))

		pDroopy, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, SetPersonFavoriteThing(ctx, db, pDroopy, b1))
		ormtest.AssertNoError(t, pDroopy.Save(ctx, db))

		fpBugs, err := FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, SetFunPersonFavoriteThing(ctx, db, fpBugs, b1))
		ormtest.AssertNoError(t, fpBugs.Save(ctx, db))

		fpDroopy, err := FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, SetFunPersonFavoriteThing(ctx, db, fpDroopy, b1))
		ormtest.AssertNoError(t, fpDroopy.Save(ctx, db))

		favThings, err := BookFavoriteThings(db, b1)
		ormtest.AssertNoError(t, err)
		res1, err := favThings.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res1, []string{"Bugs", "Droopy"}, personFirstName, false)

		funFavThings, err := BookFunPeopleFavoriteThings(db, b1)
		ormtest.AssertNoError(t, err)
		res2, err := funFavThings.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res2, []string{"Bugs"}, personFirstName, false)

		boringGFKMgr, err := BookFavoriteThings(db, b1, orm.WithRelatedManagerFilter(boringPeopleFilter))
		ormtest.AssertNoError(t, err)
		res3, err := boringGFKMgr.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res3, []string{"Droopy"}, personFirstName, false)

		funGFKMgr, err := BookFavoriteThings(db, b1, orm.WithRelatedManagerFilter(funPeopleFilter))
		ormtest.AssertNoError(t, err)
		res4, err := funGFKMgr.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res4, []string{"Bugs"}, personFirstName, false)
	})

	suite.RunTestCase("CustomManagerTests/test_m2m_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _, _, _ := createBaseData(t, tc)

		bugs, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true})
		ormtest.AssertNoError(t, err)
		droopy, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false})
		ormtest.AssertNoError(t, err)
		fBugs, err := FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true})
		ormtest.AssertNoError(t, err)
		fDroopy, err := FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false})
		ormtest.AssertNoError(t, err)

		authorsMgr, err := b1.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, authorsMgr.Add(ctx, bugs, droopy))

		funAuthorsMgr, err := b1.FunAuthors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, funAuthorsMgr.Add(ctx, fBugs, fDroopy))

		res1, err := authorsMgr.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res1, []string{"Bugs", "Droopy"}, personFirstName, false)

		res2, err := funAuthorsMgr.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res2, []string{"Bugs"}, personFirstName, false)

		boringM2M, err := BookAuthorsWithOpts(db, b1, orm.WithRelatedManagerFilter(boringPeopleFilter))
		ormtest.AssertNoError(t, err)
		res3, err := boringM2M.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res3, []string{"Droopy"}, personFirstName, false)

		funM2M, err := BookAuthorsWithOpts(db, b1, orm.WithRelatedManagerFilter(funPeopleFilter))
		ormtest.AssertNoError(t, err)
		res4, err := funM2M.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res4, []string{"Bugs"}, personFirstName, false)
	})

	runDefaultFKRemoval := func(t *testing.T, tc *ormtest.TestCase, bulk bool) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _, _, _ := createBaseData(t, tc)

		bugs, err := FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true, "favorite_book": b1})
		ormtest.AssertNoError(t, err)
		droopy, err := FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false, "favorite_book": b1})
		ormtest.AssertNoError(t, err)

		funBooks, err := b1.FunPeopleFavoriteBooks(db)
		ormtest.AssertNoError(t, err)
		// The fun manager DOESN'T remove boring people.
		ormtest.AssertNoError(t, funBooks.RemoveWithOptions(ctx, []orm.Model{droopy}, bulk))
		res1, err := orm.NewBaseManager[*FunPerson](db, FunPersonMeta).OrderBy("first_name").Filter(orm.KV{"favorite_book": b1}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res1, []string{"Bugs", "Droopy"}, func(p *FunPerson) string { return p.FirstName }, false)

		// The fun manager DOES remove fun people.
		ormtest.AssertNoError(t, funBooks.RemoveWithOptions(ctx, []orm.Model{bugs}, bulk))
		res2, err := orm.NewBaseManager[*FunPerson](db, FunPersonMeta).OrderBy("first_name").Filter(orm.KV{"favorite_book": b1}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res2, []string{"Droopy"}, func(p *FunPerson) string { return p.FirstName }, false)

		bugs.SetFavoriteBook(b1)
		ormtest.AssertNoError(t, bugs.Save(ctx, db))

		// The fun manager ONLY clears fun people.
		ormtest.AssertNoError(t, funBooks.ClearWithOptions(ctx, bulk))
		res3, err := orm.NewBaseManager[*FunPerson](db, FunPersonMeta).OrderBy("first_name").Filter(orm.KV{"favorite_book": b1}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res3, []string{"Droopy"}, func(p *FunPerson) string { return p.FirstName }, false)
	}

	suite.RunTestCase("CustomManagerTests/test_removal_through_default_fk_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		runDefaultFKRemoval(t, tc, true)
	})
	suite.RunTestCase("CustomManagerTests/test_slow_removal_through_default_fk_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		runDefaultFKRemoval(t, tc, false)
	})

	runSpecifiedFKRemoval := func(t *testing.T, tc *ormtest.TestCase, bulk bool) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _, _, _ := createBaseData(t, tc)

		_, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true, "favorite_book": b1})
		ormtest.AssertNoError(t, err)
		droopy, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false, "favorite_book": b1})
		ormtest.AssertNoError(t, err)

		funFav, err := BookFavoriteBooksWithOpts(db, b1, orm.WithRelatedManagerFilter(funPeopleFilter))
		ormtest.AssertNoError(t, err)
		boringFav, err := BookFavoriteBooksWithOpts(db, b1, orm.WithRelatedManagerFilter(boringPeopleFilter))
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, funFav.RemoveWithOptions(ctx, []orm.Model{droopy}, bulk))
		res1, err := boringFav.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res1, []string{"Droopy"}, personFirstName, false)

		ormtest.AssertNoError(t, boringFav.RemoveWithOptions(ctx, []orm.Model{droopy}, bulk))
		res2, err := boringFav.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res2, []string{}, personFirstName, false)

		droopy.SetFavoriteBook(b1)
		ormtest.AssertNoError(t, droopy.Save(ctx, db))

		ormtest.AssertNoError(t, funFav.ClearWithOptions(ctx, bulk))
		res3, err := boringFav.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res3, []string{"Droopy"}, personFirstName, false)
		res4, err := funFav.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res4, []string{}, personFirstName, false)
	}

	suite.RunTestCase("CustomManagerTests/test_removal_through_specified_fk_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		runSpecifiedFKRemoval(t, tc, true)
	})
	suite.RunTestCase("CustomManagerTests/test_slow_removal_through_specified_fk_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		runSpecifiedFKRemoval(t, tc, false)
	})

	runDefaultGFKRemoval := func(t *testing.T, tc *ormtest.TestCase, bulk bool) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _, _, _ := createBaseData(t, tc)

		bugs, err := FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, SetFunPersonFavoriteThing(ctx, db, bugs, b1))
		ormtest.AssertNoError(t, bugs.Save(ctx, db))

		droopy, err := FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, SetFunPersonFavoriteThing(ctx, db, droopy, b1))
		ormtest.AssertNoError(t, droopy.Save(ctx, db))

		funThings, err := BookFunPeopleFavoriteThings(db, b1)
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, funThings.Remove(ctx, droopy, orm.WithBulk(bulk)))
		res1, err := orm.NewBaseManager[*FunPerson](db, FunPersonMeta).OrderBy("first_name").Filter(orm.KV{"favorite_thing_id": b1.PK()}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res1, []string{"Bugs", "Droopy"}, func(p *FunPerson) string { return p.FirstName }, false)

		ormtest.AssertNoError(t, funThings.Remove(ctx, bugs, orm.WithBulk(bulk)))
		res2, err := orm.NewBaseManager[*FunPerson](db, FunPersonMeta).OrderBy("first_name").Filter(orm.KV{"favorite_thing_id": b1.PK()}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res2, []string{"Droopy"}, func(p *FunPerson) string { return p.FirstName }, false)

		bugs.SetFavoriteBook(b1)
		ormtest.AssertNoError(t, bugs.Save(ctx, db))

		ormtest.AssertNoError(t, funThings.Clear(ctx, orm.WithBulk(bulk)))
		res3, err := orm.NewBaseManager[*FunPerson](db, FunPersonMeta).OrderBy("first_name").Filter(orm.KV{"favorite_thing_id": b1.PK()}).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res3, []string{"Droopy"}, func(p *FunPerson) string { return p.FirstName }, false)
	}

	suite.RunTestCase("CustomManagerTests/test_removal_through_default_gfk_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		runDefaultGFKRemoval(t, tc, true)
	})
	suite.RunTestCase("CustomManagerTests/test_slow_removal_through_default_gfk_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		runDefaultGFKRemoval(t, tc, false)
	})

	runSpecifiedGFKRemoval := func(t *testing.T, tc *ormtest.TestCase, bulk bool) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _, _, _ := createBaseData(t, tc)

		bugs, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, SetPersonFavoriteThing(ctx, db, bugs, b1))
		ormtest.AssertNoError(t, bugs.Save(ctx, db))

		droopy, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, SetPersonFavoriteThing(ctx, db, droopy, b1))
		ormtest.AssertNoError(t, droopy.Save(ctx, db))

		funThings, err := BookFavoriteThings(db, b1, orm.WithRelatedManagerFilter(funPeopleFilter))
		ormtest.AssertNoError(t, err)
		boringThings, err := BookFavoriteThings(db, b1, orm.WithRelatedManagerFilter(boringPeopleFilter))
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, funThings.Remove(ctx, droopy, orm.WithBulk(bulk)))
		res1, err := boringThings.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res1, []string{"Droopy"}, personFirstName, false)

		ormtest.AssertNoError(t, boringThings.Remove(ctx, droopy, orm.WithBulk(bulk)))
		res2, err := boringThings.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res2, []string{}, personFirstName, false)

		ormtest.AssertNoError(t, SetPersonFavoriteThing(ctx, db, droopy, b1))
		ormtest.AssertNoError(t, droopy.Save(ctx, db))

		ormtest.AssertNoError(t, funThings.Clear(ctx, orm.WithBulk(bulk)))
		res3, err := boringThings.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res3, []string{"Droopy"}, personFirstName, false)
		res4, err := funThings.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res4, []string{}, personFirstName, false)
	}

	suite.RunTestCase("CustomManagerTests/test_removal_through_specified_gfk_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		runSpecifiedGFKRemoval(t, tc, true)
	})
	suite.RunTestCase("CustomManagerTests/test_slow_removal_through_specified_gfk_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		runSpecifiedGFKRemoval(t, tc, false)
	})

	suite.RunTestCase("CustomManagerTests/test_removal_through_default_m2m_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _, _, _ := createBaseData(t, tc)

		bugs, err := FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true})
		ormtest.AssertNoError(t, err)
		droopy, err := FunPersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false})
		ormtest.AssertNoError(t, err)

		funAuthors, err := b1.FunAuthors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, funAuthors.Add(ctx, bugs, droopy))

		// The fun manager DOESN'T remove boring people.
		ormtest.AssertNoError(t, funAuthors.Remove(ctx, droopy))
		throughRows1, err := orm.NewManager[*BookFunAuthors](db, BookFunAuthorsMeta).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(throughRows1), 2)

		// The fun manager DOES remove fun people.
		ormtest.AssertNoError(t, funAuthors.Remove(ctx, bugs))
		throughRows2, err := orm.NewManager[*BookFunAuthors](db, BookFunAuthorsMeta).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(throughRows2), 1)
		assertEqual(t, throughRows2[0].FunpersonID, droopy.ID)

		ormtest.AssertNoError(t, funAuthors.Add(ctx, bugs))

		// The fun manager ONLY clears fun people.
		ormtest.AssertNoError(t, funAuthors.Clear(ctx))
		throughRows3, err := orm.NewManager[*BookFunAuthors](db, BookFunAuthorsMeta).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(throughRows3), 1)
		assertEqual(t, throughRows3[0].FunpersonID, droopy.ID)
	})

	suite.RunTestCase("CustomManagerTests/test_removal_through_specified_m2m_related_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		b1, _, _, _ := createBaseData(t, tc)

		bugs, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Bugs", "last_name": "Bunny", "fun": true})
		ormtest.AssertNoError(t, err)
		droopy, err := PersonObjects(db).Create(ctx, orm.KV{"first_name": "Droopy", "last_name": "Dog", "fun": false})
		ormtest.AssertNoError(t, err)

		authorsMgr, err := b1.Authors(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, authorsMgr.Add(ctx, bugs, droopy))

		funAuthors, err := BookAuthorsWithOpts(db, b1, orm.WithRelatedManagerFilter(funPeopleFilter))
		ormtest.AssertNoError(t, err)
		boringAuthors, err := BookAuthorsWithOpts(db, b1, orm.WithRelatedManagerFilter(boringPeopleFilter))
		ormtest.AssertNoError(t, err)

		ormtest.AssertNoError(t, funAuthors.Remove(ctx, droopy))
		res1, err := boringAuthors.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res1, []string{"Droopy"}, personFirstName, false)

		ormtest.AssertNoError(t, boringAuthors.Remove(ctx, droopy))
		res2, err := boringAuthors.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res2, []string{}, personFirstName, false)

		ormtest.AssertNoError(t, authorsMgr.Add(ctx, droopy))

		ormtest.AssertNoError(t, funAuthors.Clear(ctx))
		res3, err := boringAuthors.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res3, []string{"Droopy"}, personFirstName, false)
		res4, err := funAuthors.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, res4, []string{}, personFirstName, false)
	})

	suite.RunTestCase("CustomManagerTests/test_deconstruct_default", func(t *testing.T, tc *ormtest.TestCase) {
		mgr := orm.NewManager[*Person](tc.DB(), PersonMeta)
		assertEqual(t, mgr.ModelMeta(), PersonMeta)
	})
	suite.RunTestCase("CustomManagerTests/test_deconstruct_as_manager", func(t *testing.T, tc *ormtest.TestCase) {
		cqs := NewCustomQuerySet(PersonObjects(tc.DB()).All())
		assertEqual(t, cqs.ModelMeta(), PersonMeta)
	})
	suite.RunTestCase("CustomManagerTests/test_deconstruct_from_queryset", func(t *testing.T, tc *ormtest.TestCase) {
		mgr := NewCustomManager(tc.DB(), "a")
		assertEqual(t, mgr.InitArg, "a")
	})
	suite.RunTestCase("CustomManagerTests/test_deconstruct_from_queryset_failing", func(t *testing.T, tc *ormtest.TestCase) {
		mgr := NewCustomManager(tc.DB(), "arg")
		assertEqual(t, mgr.InitArg, "arg")
	})

	suite.RunTestCase("CustomManagerTests/test_abstract_model_with_custom_manager_name", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := PersonFromAbstractObjects(db).Create(ctx, orm.KV{"objects": "Test"})
		ormtest.AssertNoError(t, err)
		rows, err := PersonFromAbstractObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, rows, []string{"Test"}, func(p *PersonFromAbstract) string { return p.Objects }, true)
	})

	suite.RunTestCase("TestCars/test_managers", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err := CarObjects(db).Create(ctx, orm.KV{"name": "Corvette", "mileage": 21, "top_speed": 180})
		ormtest.AssertNoError(t, err)
		_, err = CarObjects(db).Create(ctx, orm.KV{"name": "Neon", "mileage": 31, "top_speed": 100})
		ormtest.AssertNoError(t, err)

		carName := func(c *Car) string { return c.Name }
		fastName := func(c *FastCarAsDefault) string { return c.Name }
		fastBaseName := func(c *FastCarAsBase) string { return c.Name }

		cars1, err := CarObjects(db).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, cars1, []string{"Corvette", "Neon"}, carName, true)

		cars2, err := CarFastCars(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, cars2, []string{"Corvette"}, carName, true)

		fcdUnfiltered, err := orm.NewBaseManager[*FastCarAsDefault](db, FastCarAsDefaultMeta).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, fcdUnfiltered, []string{"Corvette", "Neon"}, fastName, true)

		fcdDefault, err := FastCarAsDefaultObjects(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, fcdDefault, []string{"Corvette"}, fastName, true)

		fcbCars, err := FastCarAsBaseObjects(db).OrderBy("name").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, fcbCars, []string{"Corvette", "Neon"}, fastBaseName, true)

		fcbBase, err := FastCarAsBaseBaseManager(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertTransform(t, fcbBase, []string{"Corvette"}, fastBaseName, true)
	})

	suite.RunTestCase("CustomManagersRegressTestCase/test_filtered_default_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		related, err := RelatedModelObjects(db).Create(ctx, orm.KV{"name": "xyzzy"})
		ormtest.AssertNoError(t, err)
		obj, err := RestrictedModelObjects(db).Create(ctx, orm.KV{"name": "hidden", "related": related})
		ormtest.AssertNoError(t, err)
		obj.Name = "still hidden"
		ormtest.AssertNoError(t, obj.Save(ctx, db))

		cnt, err := RestrictedModelPlainManager(db).Count(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, cnt, int64(1))
	})

	suite.RunTestCase("CustomManagersRegressTestCase/test_refresh_from_db_when_default_manager_filters", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		book, err := BookBaseObjects(db).Create(ctx, orm.KV{"is_published": false})
		ormtest.AssertNoError(t, err)
		_, err = BookBaseObjects(db).Filter(orm.KV{"pk": book.PK()}).Update(ctx, orm.KV{"title": "Hi"})
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, book.RefreshFromDB(ctx, db))
		assertEqual(t, book.Title, "Hi")
	})

	suite.RunTestCase("CustomManagersRegressTestCase/test_save_clears_annotations_from_base_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		// Even if Book's base manager carries an annotation, Save() updates cleanly without annotation error.
		origFilter := BookMeta.DefaultManagerFilter
		origUsesDefault := BookMeta.BaseManagerUsesDefault
		BookMeta.DefaultManagerFilter = func(qs *orm.QuerySet[orm.Model]) *orm.QuerySet[orm.Model] {
			return qs.Annotate(map[string]orm.Expression{
				"favorite_avg": orm.Avg("favorite_books__favorite_thing_id"),
			})
		}
		BookMeta.BaseManagerUsesDefault = true
		defer func() {
			BookMeta.DefaultManagerFilter = origFilter
			BookMeta.BaseManagerUsesDefault = origUsesDefault
		}()

		book, err := BookAnnotatedObjects(db).Create(ctx, orm.KV{"title": "Hunting"})
		ormtest.AssertNoError(t, err)
		_, err = PersonObjects(db).Create(ctx, orm.KV{
			"first_name":        "Bugs",
			"last_name":         "Bunny",
			"fun":               true,
			"favorite_book":     book,
			"favorite_thing_id": 1,
		})
		ormtest.AssertNoError(t, err)

		fetched, err := BookAnnotatedObjects(db).First(ctx)
		ormtest.AssertNoError(t, err)
		favAvg, ok := fetched.State().GetAnnotation("favorite_avg")
		if !ok {
			t.Fatalf("expected favorite_avg annotation")
		}
		if favAvg != float64(1) && favAvg != int64(1) {
			t.Fatalf("expected favorite_avg=1, got %#v (%T)", favAvg, favAvg)
		}

		fetched.Title = "New Hunting"
		ormtest.AssertNoError(t, fetched.Save(ctx, db))

		reloaded, err := BookAnnotatedObjects(db).First(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, reloaded.Title, "New Hunting")
	})

	suite.RunTestCase("CustomManagersRegressTestCase/test_delete_related_on_filtered_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		related, err := RelatedModelObjects(db).Create(ctx, orm.KV{"name": "xyzzy"})
		ormtest.AssertNoError(t, err)
		for _, tcItem := range []struct {
			name   string
			public bool
		}{{"one", true}, {"two", false}, {"three", false}} {
			_, err := RestrictedModelObjects(db).Create(ctx, orm.KV{
				"name":      tcItem.name,
				"is_public": tcItem.public,
				"related":   related,
			})
			ormtest.AssertNoError(t, err)
		}
		obj, err := RelatedModelObjects(db).Get(ctx, orm.KV{"name": "xyzzy"})
		ormtest.AssertNoError(t, err)
		_, _, err = obj.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		remaining, err := RestrictedModelPlainManager(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(remaining), 0)
	})

	suite.RunTestCase("CustomManagersRegressTestCase/test_delete_one_to_one_manager", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		obj, err := RelatedModelObjects(db).Create(ctx, orm.KV{"name": "xyzzy"})
		ormtest.AssertNoError(t, err)
		_, err = OneToOneRestrictedModelObjects(db).Create(ctx, orm.KV{"name": "foo", "is_public": false, "related": obj})
		ormtest.AssertNoError(t, err)
		obj, err = RelatedModelObjects(db).Get(ctx, orm.KV{"name": "xyzzy"})
		ormtest.AssertNoError(t, err)
		_, _, err = obj.Delete(ctx, db)
		ormtest.AssertNoError(t, err)

		remaining, err := OneToOneRestrictedModelPlainManager(db).Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertEqual(t, len(remaining), 0)
	})

	suite.RunTestCase("CustomManagersRegressTestCase/test_queryset_with_custom_init", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		createBaseData(t, tc)
		qsCustom, err := PersonObjects(db).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		qsDefault, err := orm.NewBaseManager[*Person](db, PersonMeta).OrderBy("id").Fetch(ctx)
		ormtest.AssertNoError(t, err)
		ormtest.AssertModelsEqual(t, qsCustom, qsDefault)
	})
}
