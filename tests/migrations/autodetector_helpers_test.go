package migrations_test

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/migrations"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
)

// adDeconstructibleObject mirrors Django's DeconstructibleObject test helper.
type adDeconstructibleObject struct {
	Args   []any
	Kwargs map[string]any
}

func (d adDeconstructibleObject) Deconstruct() (string, []any, map[string]any) {
	return "migrations.test_autodetector.DeconstructibleObject", d.Args, d.Kwargs
}

// adRegexValidator mirrors Django's RegexValidator for autodetector tests.
type adRegexValidator struct {
	Regex   any
	Message string
	Code    string
}

func (v adRegexValidator) Deconstruct() (string, []any, map[string]any) {
	return "django.core.validators.RegexValidator", []any{v.Regex, v.Message, v.Code}, nil
}

// adHardcodedFKField mirrors HardcodedForeignKey whose deconstruct omits "to".
type adHardcodedFKField struct {
	*migrations.FieldState
}

// adFixtures holds the shared ModelState fixtures defined on Django's AutodetectorTests.
type adFixtures struct {
	authorEmpty                                *migrations.ModelState
	authorName                                 *migrations.ModelState
	authorNameNull                             *migrations.ModelState
	authorNameLonger                           *migrations.ModelState
	authorNameRenamed                          *migrations.ModelState
	authorNameDefault                          *migrations.ModelState
	authorNameDBDefault                        *migrations.ModelState
	authorNameCheckConstraint                  *migrations.ModelState
	authorDatesAutoNow                         *migrations.ModelState
	authorDatesAutoNowAdd                      *migrations.ModelState
	authorNameDeconstructible1                 *migrations.ModelState
	authorNameDeconstructible2                 *migrations.ModelState
	authorNameDeconstructible3                 *migrations.ModelState
	authorNameDeconstructible4                 *migrations.ModelState
	authorNameDeconstructibleList1             *migrations.ModelState
	authorNameDeconstructibleList2             *migrations.ModelState
	authorNameDeconstructibleList3             *migrations.ModelState
	authorNameDeconstructibleTuple1            *migrations.ModelState
	authorNameDeconstructibleTuple2            *migrations.ModelState
	authorNameDeconstructibleTuple3            *migrations.ModelState
	authorNameDeconstructibleDict1             *migrations.ModelState
	authorNameDeconstructibleDict2             *migrations.ModelState
	authorNameDeconstructibleDict3             *migrations.ModelState
	authorNameNestedDeconstructible1           *migrations.ModelState
	authorNameNestedDeconstructible2           *migrations.ModelState
	authorNameNestedDeconstructibleChangedArg  *migrations.ModelState
	authorNameNestedDeconstructibleExtraArg    *migrations.ModelState
	authorNameNestedDeconstructibleChangedKw   *migrations.ModelState
	authorNameNestedDeconstructibleExtraKw     *migrations.ModelState
	authorCustomPK                             *migrations.ModelState
	authorWithBiographyNonBlank                *migrations.ModelState
	authorWithBiographyBlank                   *migrations.ModelState
	authorWithBook                             *migrations.ModelState
	authorWithBookOrderWRT                     *migrations.ModelState
	authorRenamedWithBook                      *migrations.ModelState
	authorWithPublisherString                  *migrations.ModelState
	authorWithPublisher                        *migrations.ModelState
	authorWithUser                             *migrations.ModelState
	authorWithCustomUser                       *migrations.ModelState
	authorProxy                                *migrations.ModelState
	authorProxyOptions                         *migrations.ModelState
	authorProxyNotProxy                        *migrations.ModelState
	authorProxyThird                           *migrations.ModelState
	authorProxyThirdNotProxy                   *migrations.ModelState
	authorProxyProxy                           *migrations.ModelState
	authorUnmanaged                            *migrations.ModelState
	authorUnmanagedManaged                     *migrations.ModelState
	authorUnmanagedDefaultPK                   *migrations.ModelState
	authorUnmanagedCustomPK                    *migrations.ModelState
	authorWithM2M                              *migrations.ModelState
	authorWithM2MBlank                         *migrations.ModelState
	authorWithM2MThrough                       *migrations.ModelState
	authorWithRenamedM2MThrough                *migrations.ModelState
	authorWithFormerM2M                        *migrations.ModelState
	authorWithOptions                          *migrations.ModelState
	authorWithDBTableComment                   *migrations.ModelState
	authorWithDBTableOptions                   *migrations.ModelState
	authorWithNewDBTableOptions                *migrations.ModelState
	authorRenamedWithDBTableOptions            *migrations.ModelState
	authorRenamedWithNewDBTableOptions         *migrations.ModelState
	contract                                   *migrations.ModelState
	contractRenamed                            *migrations.ModelState
	publisher                                  *migrations.ModelState
	publisherWithAuthor                        *migrations.ModelState
	publisherWithAardvarkAuthor                *migrations.ModelState
	publisherWithBook                          *migrations.ModelState
	otherPony                                  *migrations.ModelState
	otherPonyFood                              *migrations.ModelState
	otherStable                                *migrations.ModelState
	thirdThing                                 *migrations.ModelState
	book                                       *migrations.ModelState
	bookProxyFK                                *migrations.ModelState
	bookProxyProxyFK                           *migrations.ModelState
	bookMigrationsFK                           *migrations.ModelState
	bookWithNoAuthorFK                         *migrations.ModelState
	bookWithNoAuthor                           *migrations.ModelState
	bookWithAuthorRenamed                      *migrations.ModelState
	bookWithFieldAndAuthorRenamed              *migrations.ModelState
	bookWithMultipleAuthors                    *migrations.ModelState
	bookWithMultipleAuthorsThroughAttribution  *migrations.ModelState
	bookIndexes                                *migrations.ModelState
	bookUnorderedIndexes                       *migrations.ModelState
	bookUniqueTogether                         *migrations.ModelState
	bookUniqueTogether2                        *migrations.ModelState
	bookUniqueTogether3                        *migrations.ModelState
	bookUniqueTogether4                        *migrations.ModelState
	attribution                                *migrations.ModelState
	edition                                    *migrations.ModelState
	customUser                                 *migrations.ModelState
	customUserNoInherit                        *migrations.ModelState
	aardvark                                   *migrations.ModelState
	aardvarkTestapp                            *migrations.ModelState
	aardvarkBasedOnAuthor                      *migrations.ModelState
	aardvarkPKFKAuthor                         *migrations.ModelState
	knight                                     *migrations.ModelState
	rabbit                                     *migrations.ModelState
}

func adAutoPK(name string) migrations.FieldState {
	return migrations.FieldState{Name: name, Type: "AutoField", PrimaryKey: true}
}

func adChar(name string, maxLen int, opts ...func(*migrations.FieldState)) migrations.FieldState {
	f := migrations.FieldState{Name: name, Type: "CharField", MaxLength: maxLen}
	for _, fn := range opts {
		fn(&f)
	}
	return f
}

func adInt(name string, opts ...func(*migrations.FieldState)) migrations.FieldState {
	f := migrations.FieldState{Name: name, Type: "IntegerField"}
	for _, fn := range opts {
		fn(&f)
	}
	return f
}

func adFK(name, target string, opts ...func(*migrations.FieldState)) migrations.FieldState {
	f := migrations.FieldState{
		Name: name,
		Type: "ForeignKey",
		Relation: &migrations.RelationState{
			Kind:        "fk",
			TargetModel: target,
			OnDelete:    types.CASCADE,
		},
	}
	for _, fn := range opts {
		fn(&f)
	}
	return f
}

func adO2O(name, target string, opts ...func(*migrations.FieldState)) migrations.FieldState {
	f := migrations.FieldState{
		Name:   name,
		Type:   "OneToOneField",
		Unique: true,
		Relation: &migrations.RelationState{
			Kind:        "o2o",
			TargetModel: target,
			OnDelete:    types.CASCADE,
		},
	}
	for _, fn := range opts {
		fn(&f)
	}
	return f
}

func adM2M(name, target string, opts ...func(*migrations.FieldState)) migrations.FieldState {
	f := migrations.FieldState{
		Name: name,
		Type: "ManyToManyField",
		Relation: &migrations.RelationState{
			Kind:        "m2m",
			TargetModel: target,
		},
	}
	for _, fn := range opts {
		fn(&f)
	}
	return f
}

func newADFixtures() *adFixtures {
	f := &adFixtures{}
	idPK := adAutoPK("id")
	name200 := adChar("name", 200)
	title200 := adChar("title", 200)

	f.authorEmpty = migrations.NewModelState("testapp", "Author", []migrations.FieldState{idPK}, migrations.ModelOptions{})
	f.authorName = migrations.NewModelState("testapp", "Author", []migrations.FieldState{idPK, name200}, migrations.ModelOptions{})
	f.authorNameNull = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.Null = true }),
	}, migrations.ModelOptions{})
	f.authorNameLonger = migrations.NewModelState("testapp", "Author", []migrations.FieldState{idPK, adChar("name", 400)}, migrations.ModelOptions{})
	f.authorNameRenamed = migrations.NewModelState("testapp", "Author", []migrations.FieldState{idPK, adChar("names", 200)}, migrations.ModelOptions{})
	f.authorNameDefault = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = "Ada Lovelace" }),
	}, migrations.ModelOptions{})
	f.authorNameDBDefault = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDBDefault = true; fs.DBDefaultSQL = "Ada Lovelace" }),
	}, migrations.ModelOptions{})
	f.authorNameCheckConstraint = migrations.NewModelState("testapp", "Author", []migrations.FieldState{idPK, name200}, migrations.ModelOptions{
		Constraints: []migrations.ConstraintState{{
			Name:  "name_contains_bob",
			Kind:  "check",
			Check: orm.Q(orm.KV{"name__contains": "Bob"}),
		}},
	})
	f.authorDatesAutoNow = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK,
		{Name: "date_of_birth", Type: "DateField", AutoNow: true},
		{Name: "date_time_of_birth", Type: "DateTimeField", AutoNow: true},
		{Name: "time_of_birth", Type: "TimeField", AutoNow: true},
	}, migrations.ModelOptions{})
	f.authorDatesAutoNowAdd = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK,
		{Name: "date_of_birth", Type: "DateField", AutoNowAdd: true},
		{Name: "date_time_of_birth", Type: "DateTimeField", AutoNowAdd: true},
		{Name: "time_of_birth", Type: "TimeField", AutoNowAdd: true},
	}, migrations.ModelOptions{})

	f.authorNameDeconstructible1 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = adDeconstructibleObject{} }),
	}, migrations.ModelOptions{})
	f.authorNameDeconstructible2 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = adDeconstructibleObject{} }),
	}, migrations.ModelOptions{})
	f.authorNameDeconstructible3 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = migrations.FieldState{Type: "IntegerField"} }),
	}, migrations.ModelOptions{})
	f.authorNameDeconstructible4 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = migrations.FieldState{Type: "IntegerField"} }),
	}, migrations.ModelOptions{})

	f.authorNameDeconstructibleList1 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) {
			fs.HasDefault = true
			fs.Default = []any{adDeconstructibleObject{}, 123}
		}),
	}, migrations.ModelOptions{})
	f.authorNameDeconstructibleList2 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) {
			fs.HasDefault = true
			fs.Default = []any{adDeconstructibleObject{}, 123}
		}),
	}, migrations.ModelOptions{})
	f.authorNameDeconstructibleList3 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) {
			fs.HasDefault = true
			fs.Default = []any{adDeconstructibleObject{}, 999}
		}),
	}, migrations.ModelOptions{})

	f.authorNameDeconstructibleTuple1 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) {
			fs.HasDefault = true
			fs.Default = migrations.TupleValue{adDeconstructibleObject{}, 123}
		}),
	}, migrations.ModelOptions{})
	f.authorNameDeconstructibleTuple2 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) {
			fs.HasDefault = true
			fs.Default = migrations.TupleValue{adDeconstructibleObject{}, 123}
		}),
	}, migrations.ModelOptions{})
	f.authorNameDeconstructibleTuple3 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) {
			fs.HasDefault = true
			fs.Default = migrations.TupleValue{adDeconstructibleObject{}, 999}
		}),
	}, migrations.ModelOptions{})

	f.authorNameDeconstructibleDict1 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) {
			fs.HasDefault = true
			fs.Default = map[string]any{"item": adDeconstructibleObject{}, "otheritem": 123}
		}),
	}, migrations.ModelOptions{})
	f.authorNameDeconstructibleDict2 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) {
			fs.HasDefault = true
			fs.Default = map[string]any{"item": adDeconstructibleObject{}, "otheritem": 123}
		}),
	}, migrations.ModelOptions{})
	f.authorNameDeconstructibleDict3 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) {
			fs.HasDefault = true
			fs.Default = map[string]any{"item": adDeconstructibleObject{}, "otheritem": 999}
		}),
	}, migrations.ModelOptions{})

	makeNested := func(t2 string, extraArg bool, bVal string, extraKw bool) adDeconstructibleObject {
		args := []any{
			adDeconstructibleObject{Args: []any{1}},
			migrations.TupleValue{
				adDeconstructibleObject{Args: []any{"t1"}},
				adDeconstructibleObject{Args: []any{t2}},
			},
		}
		if extraArg {
			args = append(args, nil)
		}
		kw := map[string]any{
			"a": adDeconstructibleObject{Args: []any{"A"}},
			"b": adDeconstructibleObject{Kwargs: map[string]any{"B": adDeconstructibleObject{Args: []any{bVal}}}},
		}
		if extraKw {
			kw["c"] = nil
		}
		return adDeconstructibleObject{Args: args, Kwargs: kw}
	}
	f.authorNameNestedDeconstructible1 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = makeNested("t2", false, "c", false) }),
	}, migrations.ModelOptions{})
	f.authorNameNestedDeconstructible2 = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = makeNested("t2", false, "c", false) }),
	}, migrations.ModelOptions{})
	f.authorNameNestedDeconstructibleChangedArg = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = makeNested("t2-changed", false, "c", false) }),
	}, migrations.ModelOptions{})
	f.authorNameNestedDeconstructibleExtraArg = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = makeNested("t2", true, "c", false) }),
	}, migrations.ModelOptions{})
	f.authorNameNestedDeconstructibleChangedKw = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = makeNested("t2", false, "c-changed", false) }),
	}, migrations.ModelOptions{})
	f.authorNameNestedDeconstructibleExtraKw = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("name", 200, func(fs *migrations.FieldState) { fs.HasDefault = true; fs.Default = makeNested("t2", false, "c", true) }),
	}, migrations.ModelOptions{})

	f.authorCustomPK = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		adInt("pk_field", func(fs *migrations.FieldState) { fs.PrimaryKey = true }),
	}, migrations.ModelOptions{})
	f.authorWithBiographyNonBlank = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, {Name: "name", Type: "CharField"}, {Name: "biography", Type: "TextField"},
	}, migrations.ModelOptions{})
	f.authorWithBiographyBlank = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, {Name: "name", Type: "CharField", Blank: true}, {Name: "biography", Type: "TextField", Blank: true},
	}, migrations.ModelOptions{})

	f.authorWithBook = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, name200, adFK("book", "otherapp.Book"),
	}, migrations.ModelOptions{})
	f.authorWithBookOrderWRT = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, name200, adFK("book", "otherapp.Book"),
	}, migrations.ModelOptions{OrderWithRespectTo: "book"})
	f.authorRenamedWithBook = migrations.NewModelState("testapp", "Writer", []migrations.FieldState{
		idPK, name200, adFK("book", "otherapp.Book"),
	}, migrations.ModelOptions{})
	f.authorWithPublisherString = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, name200, adChar("publisher_name", 200),
	}, migrations.ModelOptions{})
	f.authorWithPublisher = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, name200, adFK("publisher", "testapp.Publisher"),
	}, migrations.ModelOptions{})
	f.authorWithUser = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, name200, adFK("user", "auth.User"),
	}, migrations.ModelOptions{})
	f.authorWithCustomUser = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, name200, adFK("user", "thirdapp.CustomUser"),
	}, migrations.ModelOptions{})

	f.authorProxy = migrations.NewModelState("testapp", "AuthorProxy", nil, migrations.ModelOptions{Proxy: true}, "testapp.author")
	f.authorProxyOptions = migrations.NewModelState("testapp", "AuthorProxy", nil, migrations.ModelOptions{Proxy: true, VerboseName: "Super Author"}, "testapp.author")
	f.authorProxyNotProxy = migrations.NewModelState("testapp", "AuthorProxy", nil, migrations.ModelOptions{}, "testapp.author")
	f.authorProxyThird = migrations.NewModelState("thirdapp", "AuthorProxy", nil, migrations.ModelOptions{Proxy: true}, "testapp.author")
	f.authorProxyThirdNotProxy = migrations.NewModelState("thirdapp", "AuthorProxy", nil, migrations.ModelOptions{}, "testapp.author")
	f.authorProxyProxy = migrations.NewModelState("testapp", "AAuthorProxyProxy", nil, migrations.ModelOptions{Proxy: true}, "testapp.authorproxy")

	f.authorUnmanaged = migrations.NewModelState("testapp", "AuthorUnmanaged", nil, migrations.ModelOptions{Managed: migrations.Bool(false)}, "testapp.author")
	f.authorUnmanagedManaged = migrations.NewModelState("testapp", "AuthorUnmanaged", nil, migrations.ModelOptions{}, "testapp.author")
	f.authorUnmanagedDefaultPK = migrations.NewModelState("testapp", "Author", []migrations.FieldState{idPK}, migrations.ModelOptions{})
	f.authorUnmanagedCustomPK = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		adInt("pk_field", func(fs *migrations.FieldState) { fs.PrimaryKey = true }),
	}, migrations.ModelOptions{})

	f.authorWithM2M = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adM2M("publishers", "testapp.Publisher"),
	}, migrations.ModelOptions{})
	f.authorWithM2MBlank = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adM2M("publishers", "testapp.Publisher", func(fs *migrations.FieldState) { fs.Blank = true }),
	}, migrations.ModelOptions{})
	f.authorWithM2MThrough = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adM2M("publishers", "testapp.Publisher", func(fs *migrations.FieldState) { fs.Relation.Through = "testapp.Contract" }),
	}, migrations.ModelOptions{})
	f.authorWithRenamedM2MThrough = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adM2M("publishers", "testapp.Publisher", func(fs *migrations.FieldState) { fs.Relation.Through = "testapp.Deal" }),
	}, migrations.ModelOptions{})
	f.authorWithFormerM2M = migrations.NewModelState("testapp", "Author", []migrations.FieldState{
		idPK, adChar("publishers", 100),
	}, migrations.ModelOptions{})

	f.authorWithOptions = migrations.NewModelState("testapp", "Author", []migrations.FieldState{idPK}, migrations.ModelOptions{
		Permissions: [][2]string{{"can_hire", "Can hire"}},
		VerboseName: "Authi",
	})
	f.authorWithDBTableComment = migrations.NewModelState("testapp", "Author", []migrations.FieldState{idPK}, migrations.ModelOptions{DBTableComment: "Table comment"})
	f.authorWithDBTableOptions = migrations.NewModelState("testapp", "Author", []migrations.FieldState{idPK}, migrations.ModelOptions{DBTable: "author_one"})
	f.authorWithNewDBTableOptions = migrations.NewModelState("testapp", "Author", []migrations.FieldState{idPK}, migrations.ModelOptions{DBTable: "author_two"})
	f.authorRenamedWithDBTableOptions = migrations.NewModelState("testapp", "NewAuthor", []migrations.FieldState{idPK}, migrations.ModelOptions{DBTable: "author_one"})
	f.authorRenamedWithNewDBTableOptions = migrations.NewModelState("testapp", "NewAuthor", []migrations.FieldState{idPK}, migrations.ModelOptions{DBTable: "author_three"})

	f.contract = migrations.NewModelState("testapp", "Contract", []migrations.FieldState{
		idPK, adFK("author", "testapp.Author"), adFK("publisher", "testapp.Publisher"),
	}, migrations.ModelOptions{})
	f.contractRenamed = migrations.NewModelState("testapp", "Deal", []migrations.FieldState{
		idPK, adFK("author", "testapp.Author"), adFK("publisher", "testapp.Publisher"),
	}, migrations.ModelOptions{})

	f.publisher = migrations.NewModelState("testapp", "Publisher", []migrations.FieldState{idPK, adChar("name", 100)}, migrations.ModelOptions{})
	f.publisherWithAuthor = migrations.NewModelState("testapp", "Publisher", []migrations.FieldState{
		idPK, adFK("author", "testapp.Author"), adChar("name", 100),
	}, migrations.ModelOptions{})
	f.publisherWithAardvarkAuthor = migrations.NewModelState("testapp", "Publisher", []migrations.FieldState{
		idPK, adFK("author", "testapp.Aardvark"), adChar("name", 100),
	}, migrations.ModelOptions{})
	f.publisherWithBook = migrations.NewModelState("testapp", "Publisher", []migrations.FieldState{
		idPK, adFK("author", "otherapp.Book"), adChar("name", 100),
	}, migrations.ModelOptions{})

	f.otherPony = migrations.NewModelState("otherapp", "Pony", []migrations.FieldState{idPK}, migrations.ModelOptions{})
	f.otherPonyFood = migrations.NewModelState("otherapp", "Pony", []migrations.FieldState{idPK}, migrations.ModelOptions{})
	f.otherPonyFood.Managers = []string{"food_qs", "food_mgr", "food_mgr_kwargs"}
	f.otherStable = migrations.NewModelState("otherapp", "Stable", []migrations.FieldState{idPK}, migrations.ModelOptions{})
	f.thirdThing = migrations.NewModelState("thirdapp", "Thing", []migrations.FieldState{idPK}, migrations.ModelOptions{})

	f.book = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adFK("author", "testapp.Author"), title200,
	}, migrations.ModelOptions{})
	f.bookProxyFK = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adFK("author", "thirdapp.AuthorProxy"), title200,
	}, migrations.ModelOptions{})
	f.bookProxyProxyFK = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adFK("author", "testapp.AAuthorProxyProxy"),
	}, migrations.ModelOptions{})
	f.bookMigrationsFK = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adFK("author", "migrations.UnmigratedModel"), title200,
	}, migrations.ModelOptions{})
	f.bookWithNoAuthorFK = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adInt("author"), title200,
	}, migrations.ModelOptions{})
	f.bookWithNoAuthor = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, title200,
	}, migrations.ModelOptions{})
	f.bookWithAuthorRenamed = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adFK("author", "testapp.Writer"), title200,
	}, migrations.ModelOptions{})
	f.bookWithFieldAndAuthorRenamed = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adFK("writer", "testapp.Writer"), title200,
	}, migrations.ModelOptions{})
	f.bookWithMultipleAuthors = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adM2M("authors", "testapp.Author"), title200,
	}, migrations.ModelOptions{})
	f.bookWithMultipleAuthorsThroughAttribution = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adM2M("authors", "testapp.Author", func(fs *migrations.FieldState) { fs.Relation.Through = "otherapp.Attribution" }), title200,
	}, migrations.ModelOptions{})
	f.bookIndexes = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adFK("author", "testapp.Author"), title200,
	}, migrations.ModelOptions{
		Indexes: []migrations.IndexState{{Fields: []string{"author", "title"}, Name: "book_title_author_idx"}},
	})
	f.bookUnorderedIndexes = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adFK("author", "testapp.Author"), title200,
	}, migrations.ModelOptions{
		Indexes: []migrations.IndexState{{Fields: []string{"title", "author"}, Name: "book_author_title_idx"}},
	})
	f.bookUniqueTogether = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adFK("author", "testapp.Author"), title200,
	}, migrations.ModelOptions{
		UniqueTogether: [][]string{{"author", "title"}},
	})
	f.bookUniqueTogether2 = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adFK("author", "testapp.Author"), title200,
	}, migrations.ModelOptions{
		UniqueTogether: [][]string{{"title", "author"}},
	})
	f.bookUniqueTogether3 = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adInt("newfield"), adFK("author", "testapp.Author"), title200,
	}, migrations.ModelOptions{
		UniqueTogether: [][]string{{"title", "newfield"}},
	})
	f.bookUniqueTogether4 = migrations.NewModelState("otherapp", "Book", []migrations.FieldState{
		idPK, adInt("newfield2"), adFK("author", "testapp.Author"), title200,
	}, migrations.ModelOptions{
		UniqueTogether: [][]string{{"title", "newfield2"}},
	})

	f.attribution = migrations.NewModelState("otherapp", "Attribution", []migrations.FieldState{
		idPK, adFK("author", "testapp.Author"), adFK("book", "otherapp.Book"),
	}, migrations.ModelOptions{})
	f.edition = migrations.NewModelState("thirdapp", "Edition", []migrations.FieldState{
		idPK, adFK("book", "otherapp.Book"),
	}, migrations.ModelOptions{})

	f.customUser = migrations.NewModelState("thirdapp", "CustomUser", []migrations.FieldState{
		idPK, adChar("username", 255),
	}, migrations.ModelOptions{}, "AbstractBaseUser")
	f.customUserNoInherit = migrations.NewModelState("thirdapp", "CustomUser", []migrations.FieldState{
		idPK, adChar("username", 255),
	}, migrations.ModelOptions{})

	f.aardvark = migrations.NewModelState("thirdapp", "Aardvark", []migrations.FieldState{idPK}, migrations.ModelOptions{})
	f.aardvarkTestapp = migrations.NewModelState("testapp", "Aardvark", []migrations.FieldState{idPK}, migrations.ModelOptions{})
	f.aardvarkBasedOnAuthor = migrations.NewModelState("testapp", "Aardvark", nil, migrations.ModelOptions{}, "testapp.Author")
	f.aardvarkPKFKAuthor = migrations.NewModelState("testapp", "Aardvark", []migrations.FieldState{
		adO2O("id", "testapp.Author", func(fs *migrations.FieldState) { fs.PrimaryKey = true }),
	}, migrations.ModelOptions{})

	f.knight = migrations.NewModelState("eggs", "Knight", []migrations.FieldState{idPK}, migrations.ModelOptions{})
	f.rabbit = migrations.NewModelState("eggs", "Rabbit", []migrations.FieldState{
		idPK, adFK("knight", "eggs.Knight"), adFK("parent", "eggs.Rabbit"),
	}, migrations.ModelOptions{
		UniqueTogether: [][]string{{"parent", "knight"}},
		Indexes:        []migrations.IndexState{{Fields: []string{"parent", "knight"}, Name: "rabbit_circular_fk_index"}},
	})
	return f
}

func makeProjectState(models ...*migrations.ModelState) *migrations.ProjectState {
	ps := migrations.NewProjectState()
	for _, ms := range models {
		ps.AddModel(ms.Clone())
	}
	return ps
}

func getADChanges(t *testing.T, before, after []*migrations.ModelState, q migrations.Questioner, opts ...migrations.AutodetectOption) map[string][]*migrations.Migration {
	t.Helper()
	ad := migrations.NewMigrationAutodetector(makeProjectState(before...), makeProjectState(after...), q)
	changes, err := ad.DetectChanges(nil, opts...)
	if err != nil {
		t.Fatalf("DetectChanges failed: %v", err)
	}
	return changes
}

func getADChangesStates(t *testing.T, before, after *migrations.ProjectState, q migrations.Questioner, opts ...migrations.AutodetectOption) map[string][]*migrations.Migration {
	t.Helper()
	ad := migrations.NewMigrationAutodetector(before, after, q)
	changes, err := ad.DetectChanges(nil, opts...)
	if err != nil {
		t.Fatalf("DetectChanges failed: %v", err)
	}
	return changes
}

func opTypeName(op migrations.Operation) string {
	t := reflect.TypeOf(op)
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	return t.Name()
}

func reprADChanges(changes map[string][]*migrations.Migration) string {
	var sb strings.Builder
	apps := make([]string, 0, len(changes))
	for a := range changes {
		apps = append(apps, a)
	}
	sort.Strings(apps)
	for _, app := range apps {
		fmt.Fprintf(&sb, "  %s:\n", app)
		for _, m := range changes[app] {
			fmt.Fprintf(&sb, "    %s (deps=%v):\n", m.Name, m.Dependencies)
			for _, op := range m.Operations {
				fmt.Fprintf(&sb, "      %s (%s)\n", opTypeName(op), op.Describe())
			}
		}
	}
	return sb.String()
}

func assertNumberMigrations(t *testing.T, changes map[string][]*migrations.Migration, appLabel string, want int) {
	t.Helper()
	got := len(changes[appLabel])
	if got != want {
		t.Fatalf("Incorrect number of migrations (%d) for %s (expected %d)\n%s", got, appLabel, want, reprADChanges(changes))
	}
}

func assertOperationTypes(t *testing.T, changes map[string][]*migrations.Migration, appLabel string, pos int, wantTypes []string) {
	t.Helper()
	migs := changes[appLabel]
	if len(migs) <= pos {
		t.Fatalf("No migration at index %d for %s\n%s", pos, appLabel, reprADChanges(changes))
	}
	m := migs[pos]
	got := make([]string, len(m.Operations))
	for i, op := range m.Operations {
		got[i] = opTypeName(op)
	}
	if !reflect.DeepEqual(got, wantTypes) {
		t.Fatalf("Operation type mismatch for %s.%s (expected %v, got %v):\n%s", appLabel, m.Name, wantTypes, got, reprADChanges(changes))
	}
}

func assertMigrationDependencies(t *testing.T, changes map[string][]*migrations.Migration, appLabel string, pos int, wantDeps ...migrations.MigrationKey) {
	t.Helper()
	migs := changes[appLabel]
	if len(migs) <= pos {
		t.Fatalf("No migration at index %d for %s\n%s", pos, appLabel, reprADChanges(changes))
	}
	m := migs[pos]
	gotSet := make(map[migrations.MigrationKey]struct{}, len(m.Dependencies))
	for _, d := range m.Dependencies {
		gotSet[d] = struct{}{}
	}
	wantSet := make(map[migrations.MigrationKey]struct{}, len(wantDeps))
	for _, d := range wantDeps {
		wantSet[d] = struct{}{}
	}
	if !reflect.DeepEqual(gotSet, wantSet) {
		t.Fatalf("Migration dependencies mismatch for %s.%s (expected %v, got %v):\n%s", appLabel, m.Name, wantDeps, m.Dependencies, reprADChanges(changes))
	}
}

func getADOp(t *testing.T, changes map[string][]*migrations.Migration, appLabel string, migPos, opPos int) migrations.Operation {
	t.Helper()
	migs := changes[appLabel]
	if len(migs) <= migPos {
		t.Fatalf("No migration at index %d for %s\n%s", migPos, appLabel, reprADChanges(changes))
	}
	m := migs[migPos]
	if len(m.Operations) <= opPos {
		t.Fatalf("No operation at index %d for %s.%s\n%s", opPos, appLabel, m.Name, reprADChanges(changes))
	}
	return m.Operations[opPos]
}

func assertStrEqCI(t *testing.T, label, got, want string) {
	t.Helper()
	if !strings.EqualFold(got, want) {
		t.Fatalf("%s mismatch: expected %q, got %q", label, want, got)
	}
}

func assertStrEq(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s mismatch: expected %q, got %q", label, want, got)
	}
}

func canonicalPairs(groups [][]string) []string {
	var out []string
	for _, g := range groups {
		out = append(out, strings.Join(g, ","))
	}
	sort.Strings(out)
	return out
}

func assertTogetherEq(t *testing.T, got, want [][]string) {
	t.Helper()
	gc := canonicalPairs(got)
	wc := canonicalPairs(want)
	if !reflect.DeepEqual(gc, wc) {
		t.Fatalf("unique_together mismatch: expected %v, got %v", want, got)
	}
}
