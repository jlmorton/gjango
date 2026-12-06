package queries

import (
	"context"
	"strings"
	"testing"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func TestQueriesJoinsAndMisc(t *testing.T) {
	suite := ormtest.NewSuite(t, ormtest.Config{Registry: newQueriesRegistry()})

	// 1. NullJoinPromotionOrTest (8 tests)
	seedNullJoinOr := func(t *testing.T, ctx context.Context, db *conn.DB) (d1 *ModelD, a1, a2 *ModelA) {
		t.Helper()
		d1 = &ModelD{Name: "foo"}
		d2 := &ModelD{Name: "bar"}
		ormtest.AssertNoError(t, d1.Save(ctx, db))
		ormtest.AssertNoError(t, d2.Save(ctx, db))

		a1 = &ModelA{Name: "a1"}
		a1.SetD(d1)
		ormtest.AssertNoError(t, a1.Save(ctx, db))

		c := &ModelC{Name: "c"}
		ormtest.AssertNoError(t, c.Save(ctx, db))
		b := &ModelB{Name: "b"}
		b.SetC(c)
		ormtest.AssertNoError(t, b.Save(ctx, db))

		a2 = &ModelA{Name: "a2"}
		a2.SetB(b)
		a2.SetD(d2)
		ormtest.AssertNoError(t, a2.Save(ctx, db))
		return
	}

	suite.RunTestCase("NullJoinPromotionOrTest/test_ticket_17886", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, a1, _ := seedNullJoinOr(t, ctx, db)
		qObj := orm.Q(orm.KV{"d__name": "foo"}).Or(orm.Q(orm.KV{"b__name": "foo"})).Or(orm.Q(orm.KV{"b__c__name": "foo"}))
		qs := ModelAObjects(db).Filter(qObj)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{a1.ID}, func(a *ModelA) int64 { return a.ID })
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)
	})

	suite.RunTestCase("NullJoinPromotionOrTest/test_isnull_filter_promotion", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, a1, a2 := seedNullJoinOr(t, ctx, db)
		idFn := func(a *ModelA) int64 { return a.ID }

		qs := ModelAObjects(db).Filter(orm.Q(orm.KV{"b__name__isnull": true}))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "LEFT OUTER"), 1)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{a1.ID}, idFn)

		qs = ModelAObjects(db).Filter(orm.Q(orm.KV{"b__name__isnull": true}).Not())
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 1)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{a2.ID}, idFn)

		qs = ModelAObjects(db).Filter(orm.Q(orm.KV{"b__name__isnull": true}).Not().Not())
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "LEFT OUTER"), 1)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{a1.ID}, idFn)

		qs = ModelAObjects(db).Filter(orm.Q(orm.KV{"b__name__isnull": false}))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 1)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{a2.ID}, idFn)

		qs = ModelAObjects(db).Filter(orm.Q(orm.KV{"b__name__isnull": false}).Not())
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "LEFT OUTER"), 1)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{a1.ID}, idFn)

		qs = ModelAObjects(db).Filter(orm.Q(orm.KV{"b__name__isnull": false}).Not().Not())
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 1)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{a2.ID}, idFn)
	})

	suite.RunTestCase("NullJoinPromotionOrTest/test_null_join_demotion", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := ModelAObjects(db).Filter(orm.Q(orm.KV{"b__name__isnull": false}).And(orm.Q(orm.KV{"b__name__isnull": true})))
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, qs.RawQuery()), " INNER JOIN "), true)

		qs = ModelAObjects(db).Filter(orm.Q(orm.KV{"b__name__isnull": true}).And(orm.Q(orm.KV{"b__name__isnull": false})))
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, qs.RawQuery()), " INNER JOIN "), true)

		qs = ModelAObjects(db).Filter(orm.Q(orm.KV{"b__name__isnull": false}).Or(orm.Q(orm.KV{"b__name__isnull": true})))
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, qs.RawQuery()), " LEFT OUTER JOIN "), true)

		qs = ModelAObjects(db).Filter(orm.Q(orm.KV{"b__name__isnull": true}).Or(orm.Q(orm.KV{"b__name__isnull": false})))
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, qs.RawQuery()), " LEFT OUTER JOIN "), true)
	})

	suite.RunTestCase("NullJoinPromotionOrTest/test_ticket_21366", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		n := &Note{Note: "n", Misc: "m"}
		ormtest.AssertNoError(t, n.Save(ctx, db))
		e := &ExtraInfo{Info: "info"}
		e.SetNote(n)
		ormtest.AssertNoError(t, e.Save(ctx, db))
		a := &Author{Name: "Author1", Num: 1}
		a.SetExtra(e)
		ormtest.AssertNoError(t, a.Save(ctx, db))
		rk := &Ranking{Rank: 1}
		rk.SetAuthor(a)
		ormtest.AssertNoError(t, rk.Save(ctx, db))
		r1 := &Report{Name: "Foo"}
		r1.SetCreator(a)
		ormtest.AssertNoError(t, r1.Save(ctx, db))
		r2 := &Report{Name: "Bar"}
		ormtest.AssertNoError(t, r2.Save(ctx, db))
		r3 := &Report{Name: "Bar"}
		r3.SetCreator(a)
		ormtest.AssertNoError(t, r3.Save(ctx, db))

		qs := ReportObjects(db).Filter(
			orm.Q(orm.KV{"creator__ranking__isnull": true}).Or(orm.Q(orm.KV{"creator__ranking__rank": 1, "name": "Foo"})),
		)
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 2)
		assertQueriesEqual(t, strings.Count(sqlStr, " JOIN "), 2)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs.OrderBy("name"), []int64{r2.ID, r1.ID}, func(r *Report) int64 { return r.ID })
	})

	suite.RunTestCase("NullJoinPromotionOrTest/test_ticket_21748", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		i1 := &Identifier{Name: "i1"}
		i2 := &Identifier{Name: "i2"}
		i3 := &Identifier{Name: "i3"}
		for _, idObj := range []*Identifier{i1, i2, i3} {
			ormtest.AssertNoError(t, idObj.Save(ctx, db))
		}
		p1 := &Program{}
		p1.SetIdentifier(i1)
		c1 := &Channel{}
		c1.SetIdentifier(i1)
		p2 := &Program{}
		p2.SetIdentifier(i2)
		ormtest.AssertNoError(t, p1.Save(ctx, db))
		ormtest.AssertNoError(t, c1.Save(ctx, db))
		ormtest.AssertNoError(t, p2.Save(ctx, db))

		idFn := func(i *Identifier) string { return i.Name }
		ormtest.AssertQuerySetEqualTransform(t, ctx, IdentifierObjects(db).Filter(orm.KV{"program": nil, "channel": nil}), []string{i3.Name}, idFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, IdentifierObjects(db).Exclude(orm.KV{"program": nil, "channel": nil}).OrderBy("name"), []string{i1.Name, i2.Name}, idFn)
	})

	suite.RunTestCase("NullJoinPromotionOrTest/test_ticket_21748_double_negated_and", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		i1 := &Identifier{Name: "i1"}
		i2 := &Identifier{Name: "i2"}
		i3 := &Identifier{Name: "i3"}
		for _, idObj := range []*Identifier{i1, i2, i3} {
			ormtest.AssertNoError(t, idObj.Save(ctx, db))
		}
		p1 := &Program{}
		p1.SetIdentifier(i1)
		c1 := &Channel{}
		c1.SetIdentifier(i1)
		p2 := &Program{}
		p2.SetIdentifier(i2)
		ormtest.AssertNoError(t, p1.Save(ctx, db))
		ormtest.AssertNoError(t, c1.Save(ctx, db))
		ormtest.AssertNoError(t, p2.Save(ctx, db))

		qsDoubleNeg := IdentifierObjects(db).Exclude(orm.Q(orm.KV{"program__id": p1.ID, "channel__id": c1.ID}).Not()).OrderBy("pk")
		qsFilter := IdentifierObjects(db).Filter(orm.KV{"program__id": p1.ID, "channel__id": c1.ID}).OrderBy("pk")
		r1, err := qsDoubleNeg.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := qsFilter.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(r1), len(r2))
		assertQueriesEqual(t, r1[0].ID, r2[0].ID)

		sqlDN := compileQuerySQL(t, db, qsDoubleNeg.RawQuery())
		sqlF := compileQuerySQL(t, db, qsFilter.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlF, "JOIN"), strings.Count(sqlDN, "JOIN"))
		assertQueriesEqual(t, strings.Count(sqlDN, "INNER JOIN"), 2)
		assertQueriesEqual(t, strings.Count(sqlF, "INNER JOIN"), strings.Count(sqlDN, "INNER JOIN"))
	})

	suite.RunTestCase("NullJoinPromotionOrTest/test_ticket_21748_double_negated_or", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		i1 := &Identifier{Name: "i1"}
		i2 := &Identifier{Name: "i2"}
		i3 := &Identifier{Name: "i3"}
		for _, idObj := range []*Identifier{i1, i2, i3} {
			ormtest.AssertNoError(t, idObj.Save(ctx, db))
		}
		p1 := &Program{}
		p1.SetIdentifier(i1)
		c1 := &Channel{}
		c1.SetIdentifier(i1)
		p2 := &Program{}
		p2.SetIdentifier(i2)
		ormtest.AssertNoError(t, p1.Save(ctx, db))
		ormtest.AssertNoError(t, c1.Save(ctx, db))
		ormtest.AssertNoError(t, p2.Save(ctx, db))

		qExpr := orm.Q(orm.KV{"program__id": p2.ID, "channel__id": c1.ID}).Or(orm.Q(orm.KV{"program__id": p1.ID}))
		qsFilter := IdentifierObjects(db).Filter(qExpr).OrderBy("pk")
		qsDoubleNeg := IdentifierObjects(db).Exclude(qExpr.Not()).OrderBy("pk")

		r1, err := qsDoubleNeg.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := qsFilter.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(r1), len(r2))
		for i := range r1 {
			assertQueriesEqual(t, r1[i].ID, r2[i].ID)
		}

		sqlDN := compileQuerySQL(t, db, qsDoubleNeg.RawQuery())
		sqlF := compileQuerySQL(t, db, qsFilter.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlF, "JOIN"), strings.Count(sqlDN, "JOIN"))
		assertQueriesEqual(t, strings.Count(sqlDN, "INNER JOIN"), 1)
		assertQueriesEqual(t, strings.Count(sqlF, "INNER JOIN"), strings.Count(sqlDN, "INNER JOIN"))
	})

	suite.RunTestCase("NullJoinPromotionOrTest/test_ticket_21748_complex_filter", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		i1 := &Identifier{Name: "i1"}
		i2 := &Identifier{Name: "i2"}
		i3 := &Identifier{Name: "i3"}
		for _, idObj := range []*Identifier{i1, i2, i3} {
			ormtest.AssertNoError(t, idObj.Save(ctx, db))
		}
		p1 := &Program{}
		p1.SetIdentifier(i1)
		c1 := &Channel{}
		c1.SetIdentifier(i1)
		p2 := &Program{}
		p2.SetIdentifier(i2)
		ormtest.AssertNoError(t, p1.Save(ctx, db))
		ormtest.AssertNoError(t, c1.Save(ctx, db))
		ormtest.AssertNoError(t, p2.Save(ctx, db))

		qs1 := IdentifierObjects(db).Filter(
			orm.Q(orm.KV{"program__id": p2.ID, "channel__id": c1.ID}).Not().And(orm.Q(orm.KV{"program__id": p1.ID})).Not(),
		).OrderBy("pk")
		qs2 := IdentifierObjects(db).Filter(
			orm.Q(orm.KV{"program__id": p2.ID, "channel__id": c1.ID}).Or(orm.Q(orm.KV{"program__id": p1.ID}).Not()),
		).OrderBy("pk")

		r1, err := qs1.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		r2, err := qs2.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(r1), len(r2))
		for i := range r1 {
			assertQueriesEqual(t, r1[i].ID, r2[i].ID)
		}

		sql1 := compileQuerySQL(t, db, qs1.RawQuery())
		sql2 := compileQuerySQL(t, db, qs2.RawQuery())
		assertQueriesEqual(t, strings.Count(sql1, "JOIN"), strings.Count(sql2, "JOIN"))
		assertQueriesEqual(t, strings.Count(sql1, "INNER JOIN"), 0)
		assertQueriesEqual(t, strings.Count(sql1, "INNER JOIN"), strings.Count(sql2, "INNER JOIN"))
	})

	// 2. ReverseJoinTrimmingTest (1 test)
	suite.RunTestCase("ReverseJoinTrimmingTest/test_reverse_trimming", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		tg := &Tag{}
		ormtest.AssertNoError(t, tg.Save(ctx, db))
		qs := TagObjects(db).Filter(orm.KV{"annotation__tag": tg.ID})
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), true)
		rows, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(rows), 0)
	})

	// 3. JoinReuseTest (8 tests)
	suite.RunTestCase("JoinReuseTest/test_fk_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := AnnotationObjects(db).Filter(orm.KV{"tag__name": "foo"}).Filter(orm.KV{"tag__name": "bar"})
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 1)
	})
	suite.RunTestCase("JoinReuseTest/test_fk_reuse_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := AnnotationObjects(db).Filter(orm.KV{"tag__name": "foo"}).SelectRelated("tag")
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 1)
	})
	suite.RunTestCase("JoinReuseTest/test_fk_reuse_annotation", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := AnnotationObjects(db).Filter(orm.KV{"tag__name": "foo"}).Annotate(map[string]orm.Expression{"cnt": orm.Count("tag__name")})
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 1)
	})
	suite.RunTestCase("JoinReuseTest/test_fk_reuse_disjunction", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := AnnotationObjects(db).Filter(orm.Q(orm.KV{"tag__name": "foo"}).Or(orm.Q(orm.KV{"tag__name": "bar"})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 1)
	})
	suite.RunTestCase("JoinReuseTest/test_fk_reuse_order_by", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := AnnotationObjects(db).Filter(orm.KV{"tag__name": "foo"}).OrderBy("tag__name")
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 1)
	})
	suite.RunTestCase("JoinReuseTest/test_revo2o_reuse", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := DetailObjects(db).Filter(orm.KV{"member__name": "foo"}).Filter(orm.KV{"member__name": "foo"})
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 1)
	})
	suite.RunTestCase("JoinReuseTest/test_revfk_noreuse", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := AuthorObjects(db).Filter(orm.KV{"report__name": "r4"}).Filter(orm.KV{"report__name": "r1"})
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 2)
	})
	suite.RunTestCase("JoinReuseTest/test_inverted_q_across_relations", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		springfield := &School{}
		hogward := &School{}
		ormtest.AssertNoError(t, springfield.Save(ctx, db))
		ormtest.AssertNoError(t, hogward.Save(ctx, db))
		st1 := &Student{}
		st1.SetSchool(springfield)
		hp := &Student{}
		hp.SetSchool(hogward)
		ormtest.AssertNoError(t, st1.Save(ctx, db))
		ormtest.AssertNoError(t, hp.Save(ctx, db))
		c1 := &Classroom{Name: "Potion"}
		c1.SetSchool(hogward)
		c2 := &Classroom{Name: "Main"}
		c2.SetSchool(springfield)
		ormtest.AssertNoError(t, c1.Save(ctx, db))
		ormtest.AssertNoError(t, c2.Save(ctx, db))

		qs := StudentObjects(db).Filter(
			orm.Q(orm.KV{"school__classroom__name": "Main"}).And(orm.Q(orm.KV{"school__classroom__has_blackboard": nil})).Not(),
		)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{hp.ID}, func(s *Student) int64 { return s.ID })
	})

	// 4. DisjunctionPromotionTests (11 tests)
	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion_select_related", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		fk1 := &FK1{F1: "f1", F2: "f2"}
		ormtest.AssertNoError(t, fk1.Save(ctx, db))
		basea := &BaseA{}
		basea.SetA(fk1)
		ormtest.AssertNoError(t, basea.Save(ctx, db))

		qs := BaseAObjects(db).Filter(orm.Q(orm.KV{"a": fk1}).Or(orm.Q(orm.KV{"b": 2})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), " JOIN "), 0)
		qs = qs.SelectRelated("a", "b")
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, " INNER JOIN "), 0)
		assertQueriesEqual(t, strings.Count(sqlStr, " LEFT OUTER JOIN "), 2)
		ormtest.AssertNumQueries(t, db, 1, func() {
			rows, err := qs.Fetch(ctx)
			ormtest.AssertNoError(t, err)
			assertQueriesEqual(t, len(rows), 1)
			assertQueriesEqual(t, rows[0].ID, basea.ID)
			assertQueriesEqual(t, rows[0].CachedA().ID, fk1.ID)
			assertQueriesEqual(t, rows[0].CachedB() == nil, true)
		})
	})

	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion1", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := BaseAObjects(db).Filter(orm.KV{"a__f1": "foo"})
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 1)
		qs = qs.Filter(orm.Q(orm.KV{"b__f1": "foo"}).Or(orm.Q(orm.KV{"b__f2": "foo"})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 2)

		qs = BaseAObjects(db).Filter(orm.Q(orm.KV{"b__f1": "foo"}).Or(orm.Q(orm.KV{"b__f2": "foo"})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 1)
		qs = qs.Filter(orm.KV{"a__f1": "foo"})
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 2)
	})

	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion2", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := BaseAObjects(db).Filter(orm.KV{"a__f1": "foo"})
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 1)
		qs = qs.Filter(orm.Q(orm.KV{"b__f1": "foo"}).Or(orm.Q(orm.KV{"c__f2": "foo"})))
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 2)

		qs = BaseAObjects(db).Filter(orm.Q(orm.KV{"b__f1": "foo"}).Or(orm.Q(orm.KV{"c__f2": "foo"})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "LEFT OUTER JOIN"), 2)
		qs = qs.Filter(orm.KV{"a__f1": "foo"})
		sqlStr = compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 2)
	})

	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion3", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := BaseAObjects(db).Filter(orm.KV{"a__f2": "bar"})
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 1)
		qs = qs.Filter(orm.Q(orm.KV{"a__f1": "foo"}).Or(orm.Q(orm.KV{"b__f2": "foo"})))
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 1)
	})

	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion3_demote", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := BaseAObjects(db).Filter(orm.Q(orm.KV{"a__f1": "foo"}).Or(orm.Q(orm.KV{"b__f2": "foo"}))).Filter(orm.KV{"a__f2": "bar"})
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 1)
	})

	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion4_demote", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := BaseAObjects(db).Filter(orm.Q(orm.KV{"a": 1}).Or(orm.Q(orm.KV{"a": 2})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 0)
		qs = qs.Filter(orm.KV{"a__f1": "foo"})
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 1)
	})

	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion4", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := BaseAObjects(db).Filter(orm.KV{"a__f1": "foo"})
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 1)
		qs = qs.Filter(orm.Q(orm.KV{"a": 1}).Or(orm.Q(orm.KV{"a": 2})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "INNER JOIN"), 1)
	})

	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion5_demote", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := BaseAObjects(db).Filter(orm.Q(orm.KV{"a": 1}).Or(orm.Q(orm.KV{"a": 2})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 0)
		qs = qs.Filter(orm.Q(orm.KV{"a__f1": "foo"}).Or(orm.Q(orm.KV{"b__f1": "foo"})))
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 1)

		qs = BaseAObjects(db).Filter(orm.Q(orm.KV{"a__f1": "foo"}).Or(orm.Q(orm.KV{"b__f1": "foo"})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "LEFT OUTER JOIN"), 2)
		qs = qs.Filter(orm.Q(orm.KV{"a": 1}).Or(orm.Q(orm.KV{"a": 2})))
		sqlStr = compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 1)
	})

	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion6", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := BaseAObjects(db).Filter(orm.Q(orm.KV{"a": 1}).Or(orm.Q(orm.KV{"a": 2})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 0)

		qs = BaseAObjects(db).Filter(orm.Q(orm.KV{"a__f1": "foo"}).And(orm.Q(orm.KV{"b__f1": "foo"})))
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 2)
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 0)

		qs = BaseAObjects(db).Filter(orm.Q(orm.KV{"a__f1": "foo"}).And(orm.Q(orm.KV{"b__f1": "foo"})))
		sqlStr = compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 0)
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 2)
		qs = qs.Filter(orm.Q(orm.KV{"a": 1}).Or(orm.Q(orm.KV{"a": 2})))
		sqlStr = compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 2)
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 0)
	})

	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion7", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := BaseAObjects(db).Filter(orm.Q(orm.KV{"a": 1}).Or(orm.Q(orm.KV{"a": 2})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "JOIN"), 0)

		qs = BaseAObjects(db).Filter(orm.Q(orm.KV{"a__f1": "foo"}).Or(orm.Q(orm.KV{"b__f1": "foo"}).And(orm.Q(orm.KV{"a__f1": "bar"}))))
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 1)

		qs = BaseAObjects(db).Filter(
			orm.Q(orm.KV{"a__f1": "foo"}).Or(orm.Q(orm.KV{"b__f1": "foo"})).And(orm.Q(orm.KV{"a__f1": "bar"}).Or(orm.Q(orm.KV{"c__f1": "foo"}))),
		)
		sqlStr = compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 3)
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 0)

		qs = BaseAObjects(db).Filter(
			orm.Q(orm.KV{"a__f1": "foo"}).Or(orm.Q(orm.KV{"a__f1": "bar"}).And(orm.Q(orm.KV{"b__f1": "bar"}).Or(orm.Q(orm.KV{"c__f1": "foo"})))),
		)
		sqlStr = compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 2)
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)
	})

	suite.RunTestCase("DisjunctionPromotionTests/test_disjunction_promotion_fexpression", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := BaseAObjects(db).Filter(orm.Q(orm.KV{"a__f1": orm.F("b__f1")}).Or(orm.Q(orm.KV{"b__f1": "foo"})))
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 1)
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)

		qs = BaseAObjects(db).Filter(orm.Q(orm.KV{"a__f1": orm.F("c__f1")}).Or(orm.Q(orm.KV{"b__f1": "foo"})))
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "LEFT OUTER JOIN"), 3)

		qs = BaseAObjects(db).Filter(
			orm.Q(orm.KV{"a__f1": orm.F("b__f1")}).Or(orm.Q(orm.KV{"a__f2": orm.F("b__f2")})).Or(orm.Q(orm.KV{"c__f1": "foo"})),
		)
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), "LEFT OUTER JOIN"), 3)

		qs = BaseAObjects(db).Filter(
			orm.Q(orm.KV{"a__f1": orm.F("c__f1")}).Or(orm.Q(orm.KV{"pk": 1}).And(orm.Q(orm.KV{"pk": 2}))),
		)
		sqlStr = compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "LEFT OUTER JOIN"), 2)
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 0)
	})

	// 5. ManyToManyExcludeTest (2 tests)
	suite.RunTestCase("ManyToManyExcludeTest/test_exclude_many_to_many", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		iExtra := &Identifier{Name: "extra"}
		iProgram := &Identifier{Name: "program"}
		iChannel := &Identifier{Name: "channel"}
		for _, idObj := range []*Identifier{iExtra, iProgram, iChannel} {
			ormtest.AssertNoError(t, idObj.Save(ctx, db))
		}
		program := &Program{}
		program.SetIdentifier(iProgram)
		ormtest.AssertNoError(t, program.Save(ctx, db))
		channel := &Channel{}
		channel.SetIdentifier(iChannel)
		ormtest.AssertNoError(t, channel.Save(ctx, db))
		progs, err := channel.Programs(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, progs.Add(ctx, program))

		nameFn := func(i *Identifier) string { return i.Name }
		ormtest.AssertQuerySetEqualTransform(t, ctx, IdentifierObjects(db).Exclude(orm.KV{"program__channel": channel}).OrderBy("name"), []string{iChannel.Name, iExtra.Name}, nameFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, IdentifierObjects(db).Exclude(orm.KV{"program__channel": nil}).OrderBy("name"), []string{iProgram.Name}, nameFn)
	})

	suite.RunTestCase("ManyToManyExcludeTest/test_ticket_12823", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		pg3 := &Page{Text: "pg3"}
		pg2 := &Page{Text: "pg2"}
		pg1 := &Page{Text: "pg1"}
		for _, pg := range []*Page{pg3, pg2, pg1} {
			ormtest.AssertNoError(t, pg.Save(ctx, db))
		}
		pa1 := &Paragraph{Text: "pa1"}
		pa2 := &Paragraph{Text: "pa2"}
		pa3 := &Paragraph{Text: "pa3"}
		for _, pa := range []*Paragraph{pa1, pa2, pa3} {
			ormtest.AssertNoError(t, pa.Save(ctx, db))
		}
		p1Pages, _ := pa1.Page(db)
		ormtest.AssertNoError(t, p1Pages.Set(ctx, []any{pg1, pg2}))
		p2Pages, _ := pa2.Page(db)
		ormtest.AssertNoError(t, p2Pages.Set(ctx, []any{pg2, pg3}))

		ch1 := &Chapter{Title: "ch1"}
		ch1.SetParagraph(pa1)
		ch2 := &Chapter{Title: "ch2"}
		ch2.SetParagraph(pa2)
		ch3 := &Chapter{Title: "ch3"}
		ch3.SetParagraph(pa3)
		for _, ch := range []*Chapter{ch1, ch2, ch3} {
			ormtest.AssertNoError(t, ch.Save(ctx, db))
		}
		b1 := &Book{Title: "b1"}
		b1.SetChapter(ch1)
		b2 := &Book{Title: "b2"}
		b2.SetChapter(ch2)
		b3 := &Book{Title: "b3"}
		b3.SetChapter(ch3)
		for _, b := range []*Book{b1, b2, b3} {
			ormtest.AssertNoError(t, b.Save(ctx, db))
		}

		qs := BookObjects(db).Exclude(orm.KV{"chapter__paragraph__page__text": "pg1"})
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, qs.RawQuery()), "IS NOT NULL"), false)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{b2.ID, b3.ID}, func(b *Book) int64 { return b.ID }, false)
	})

	// 6. RelabelCloneTest (1 test)
	suite.RunTestCase("RelabelCloneTest/test_ticket_19964", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		my1 := &MyObject{Data: "foo"}
		ormtest.AssertNoError(t, my1.Save(ctx, db))
		my1.SetParent(my1)
		ormtest.AssertNoError(t, my1.Save(ctx, db))
		my2 := &MyObject{Data: "bar"}
		my2.SetParent(my1)
		ormtest.AssertNoError(t, my2.Save(ctx, db))

		idFn := func(m *MyObject) int64 { return m.ID }
		parents := MyObjectObjects(db).Filter(orm.KV{"parent": orm.F("id")})
		children := MyObjectObjects(db).Filter(orm.KV{"parent__in": parents}).Exclude(orm.KV{"parent": orm.F("id")})
		ormtest.AssertQuerySetEqualTransform(t, ctx, parents, []int64{my1.ID}, idFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, children, []int64{my2.ID}, idFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, parents, []int64{my1.ID}, idFn)
	})

	// 7. Ticket20101Tests (1 test)
	suite.RunTestCase("Ticket20101Tests/test_ticket_20101", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		tg := &Tag{Name: "foo"}
		ormtest.AssertNoError(t, tg.Save(ctx, db))
		a1 := &Annotation{Name: "a1"}
		a1.SetTag(tg)
		a2 := &Annotation{Name: "a2"}
		a2.SetTag(tg)
		a3 := &Annotation{Name: "a3"}
		a3.SetTag(tg)
		for _, a := range []*Annotation{a1, a2, a3} {
			ormtest.AssertNoError(t, a.Save(ctx, db))
		}
		n := &Note{Note: "foo", Misc: "bar"}
		ormtest.AssertNoError(t, n.Save(ctx, db))

		idFn := func(nt *Note) int64 { return nt.ID }
		qs1 := NoteObjects(db).Exclude(orm.KV{"annotation__in": []*Annotation{a1, a2}})
		qs2 := NoteObjects(db).Filter(orm.KV{"annotation__in": []*Annotation{a3}})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs1, []int64{n.ID}, idFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs2, []int64{}, idFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs1.Or(qs2), []int64{n.ID}, idFn)
	})

	// 8. EmptyStringPromotionTests (1 test)
	suite.RunTestCase("EmptyStringPromotionTests/test_empty_string_promotion", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := RelatedObjectObjects(db).Filter(orm.KV{"single__name": ""})
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		if db.Backend().Features().InterpretsEmptyStringsAsNulls() {
			assertQueriesEqual(t, strings.Contains(sqlStr, "LEFT OUTER JOIN"), true)
		} else {
			assertQueriesEqual(t, strings.Contains(sqlStr, "LEFT OUTER JOIN"), false)
		}
	})

	// 9. ValuesSubqueryTests (1 test)
	suite.RunTestCase("ValuesSubqueryTests/test_values_in_subquery", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		o1 := &Order{ID: -2}
		o2 := &Order{ID: -1}
		ormtest.AssertNoError(t, o1.Save(ctx, db))
		ormtest.AssertNoError(t, o2.Save(ctx, db))
		oi1 := &OrderItem{Status: 0}
		oi1.SetOrder(o1)
		ormtest.AssertNoError(t, oi1.Save(ctx, db))
		oi1.Status = oi1.ID
		ormtest.AssertNoError(t, oi1.Save(ctx, db))
		oi2 := &OrderItem{Status: 0}
		oi2.SetOrder(o2)
		ormtest.AssertNoError(t, oi2.Save(ctx, db))

		ormtest.AssertQuerySetEqualTransform(
			t, ctx, OrderObjects(db).Filter(orm.KV{"items__in": OrderItemObjects(db).ValuesListQuery("status")}),
			[]int64{o1.ID}, func(o *Order) int64 { return o.ID },
		)
	})

	// 10. DoubleInSubqueryTests (1 test)
	suite.RunTestCase("DoubleInSubqueryTests/test_double_subquery_in", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		lfa1 := &LeafA{Data: "foo"}
		lfa2 := &LeafA{Data: "bar"}
		lfb1 := &LeafB{Data: "lfb1"}
		lfb2 := &LeafB{Data: "lfb2"}
		for _, m := range []struct{ save func() error }{
			{func() error { return lfa1.Save(ctx, db) }},
			{func() error { return lfa2.Save(ctx, db) }},
			{func() error { return lfb1.Save(ctx, db) }},
			{func() error { return lfb2.Save(ctx, db) }},
		} {
			ormtest.AssertNoError(t, m.save())
		}
		j1 := &Join{}
		j1.SetA(lfa1)
		j1.SetB(lfb1)
		j2 := &Join{}
		j2.SetA(lfa2)
		j2.SetB(lfb2)
		ormtest.AssertNoError(t, j1.Save(ctx, db))
		ormtest.AssertNoError(t, j2.Save(ctx, db))

		leafAs := LeafAObjects(db).Filter(orm.KV{"data": "foo"}).ValuesListQuery("pk")
		joins := JoinObjects(db).Filter(orm.KV{"a__in": leafAs}).ValuesListQuery("b__id")
		qs := LeafBObjects(db).Filter(orm.KV{"pk__in": joins})
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{lfb1.ID}, func(l *LeafB) int64 { return l.ID })
	})

	// 11. Ticket18785Tests (1 test)
	suite.RunTestCase("Ticket18785Tests/test_ticket_18785", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := ItemObjects(db).Exclude(orm.KV{"note__isnull": false}).Filter(orm.KV{"name": "something", "creator__extra__isnull": true}).OrderBy()
		sqlStr := compileQuerySQL(t, db, qs.RawQuery())
		assertQueriesEqual(t, strings.Count(sqlStr, "INNER JOIN"), 1)
		assertQueriesEqual(t, strings.Count(sqlStr, "OUTER JOIN"), 0)
	})

	// 12. Ticket20788Tests (1 test)
	suite.RunTestCase("Ticket20788Tests/test_ticket_20788", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertNoError(t, (&Paragraph{}).Save(ctx, db))
		paragraph := &Paragraph{}
		ormtest.AssertNoError(t, paragraph.Save(ctx, db))
		page := &Page{}
		ormtest.AssertNoError(t, page.Save(ctx, db))
		pp, _ := paragraph.Page(db)
		ormtest.AssertNoError(t, pp.Add(ctx, page))
		chapter := &Chapter{}
		chapter.SetParagraph(paragraph)
		ormtest.AssertNoError(t, chapter.Save(ctx, db))
		book := &Book{}
		book.SetChapter(chapter)
		ormtest.AssertNoError(t, book.Save(ctx, db))

		paragraph2 := &Paragraph{}
		ormtest.AssertNoError(t, paragraph2.Save(ctx, db))
		ormtest.AssertNoError(t, (&Page{}).Save(ctx, db))
		chapter2 := &Chapter{}
		chapter2.SetParagraph(paragraph2)
		ormtest.AssertNoError(t, chapter2.Save(ctx, db))
		book2 := &Book{}
		book2.SetChapter(chapter2)
		ormtest.AssertNoError(t, book2.Save(ctx, db))

		sentencesNotInPub := BookObjects(db).Exclude(orm.KV{"chapter__paragraph__page": page})
		ormtest.AssertQuerySetEqualTransform(t, ctx, sentencesNotInPub, []int64{book2.ID}, func(b *Book) int64 { return b.ID })
	})

	// 13. Ticket12807Tests (1 test)
	suite.RunTestCase("Ticket12807Tests/test_ticket_12807", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		p1 := &Paragraph{}
		p2 := &Paragraph{}
		ormtest.AssertNoError(t, p1.Save(ctx, db))
		ormtest.AssertNoError(t, p2.Save(ctx, db))

		qs := ParagraphObjects(db).Filter(
			orm.Q(orm.KV{"pk": p2.ID}).Or(orm.Q(orm.KV{"pk__in": []int64{}}).Not()).And(orm.Q(orm.KV{"pk": p1.ID})),
		)
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{p1.ID}, func(p *Paragraph) int64 { return p.ID })
	})

	// 14. RelatedLookupTypeTests (4 tests)
	seedRelLookupType := func(t *testing.T, ctx context.Context, db *conn.DB) (oa *ObjectA, poa *ProxyObjectA, coa *ChildObjectA, wrongType *Order, ob *ObjectB, pob1 *ProxyObjectB, c *ObjectC) {
		t.Helper()
		oa = &ObjectA{Name: "oa"}
		ormtest.AssertNoError(t, oa.Save(ctx, db))
		var err error
		poa, err = ProxyObjectAObjects(db).Get(ctx, orm.KV{"name": "oa"})
		ormtest.AssertNoError(t, err)
		coa = &ChildObjectA{Name: "coa"}
		ormtest.AssertNoError(t, coa.Save(ctx, db))
		wrongType = &Order{ID: oa.ID}
		ormtest.AssertNoError(t, wrongType.Save(ctx, db))
		ob = &ObjectB{Name: "ob", Num: 1}
		ob.SetObjecta(oa)
		ormtest.AssertNoError(t, ob.Save(ctx, db))
		pob1 = &ProxyObjectB{Name: "pob", Num: 2}
		pob1.SetObjecta(oa)
		ormtest.AssertNoError(t, pob1.Save(ctx, db))
		c = &ObjectC{}
		c.SetChildobjecta(coa)
		ormtest.AssertNoError(t, c.Save(ctx, db))
		return
	}

	suite.RunTestCase("RelatedLookupTypeTests/test_wrong_type_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, poa, coa, wrongType, ob, _, _ := seedRelLookupType(t, ctx, db)

		_, err := ObjectBObjects(db).Get(ctx, orm.KV{"objecta": wrongType})
		assertQueriesErrContains(t, err, `Must be "ObjectA" instance.`)
		_, err = ObjectBObjects(db).Filter(orm.KV{"objecta__in": []any{wrongType}}).Fetch(ctx)
		assertQueriesErrContains(t, err, `Must be "ObjectA" instance.`)
		_, err = ObjectBObjects(db).Filter(orm.KV{"objecta": wrongType}).Fetch(ctx)
		assertQueriesErrContains(t, err, `Must be "ObjectA" instance.`)
		_, err = ObjectAObjects(db).Filter(orm.KV{"objectb__in": []any{wrongType, ob}}).Fetch(ctx)
		assertQueriesErrContains(t, err, `Must be "ObjectB" instance.`)
		_, err = ObjectBObjects(db).Filter(orm.KV{"objecta__in": []any{poa, ob}}).Fetch(ctx)
		assertQueriesErrContains(t, err, `Must be "ObjectA" instance.`)
		_, err = ObjectCObjects(db).Exclude(orm.KV{"childobjecta__in": []any{coa, ob}}).Fetch(ctx)
		assertQueriesErrContains(t, err, `Must be "ChildObjectA" instance.`)
	})

	suite.RunTestCase("RelatedLookupTypeTests/test_wrong_backward_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		oa, _, _, wrongType, ob, _, _ := seedRelLookupType(t, ctx, db)

		_, err := ObjectAObjects(db).Filter(orm.KV{"objectb__in": []any{oa, ob}}).Fetch(ctx)
		assertQueriesErrContains(t, err, `Must be "ObjectB" instance.`)
		_, err = ObjectAObjects(db).Exclude(orm.KV{"objectb": oa}).Fetch(ctx)
		assertQueriesErrContains(t, err, `Must be "ObjectB" instance.`)
		_, err = ObjectAObjects(db).Get(ctx, orm.KV{"objectb": wrongType})
		assertQueriesErrContains(t, err, `Must be "ObjectB" instance.`)
	})

	suite.RunTestCase("RelatedLookupTypeTests/test_correct_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		oa, poa, coa, _, ob, pob1, c := seedRelLookupType(t, ctx, db)
		pob := ProxyObjectBObjects(db).All()
		idA := func(x *ObjectA) int64 { return x.ID }
		idB := func(x *ObjectB) int64 { return x.ID }
		idC := func(x *ObjectC) int64 { return x.ID }

		ormtest.AssertQuerySetEqualTransform(t, ctx, ObjectBObjects(db).Filter(orm.KV{"objecta": poa}).OrderBy("name"), []int64{ob.ID, pob1.ID}, idB)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ObjectAObjects(db).Filter(orm.KV{"objectb__in": pob}).OrderBy("pk"), []int64{oa.ID, oa.ID}, idA)

		ormtest.AssertQuerySetEqualTransform(t, ctx, ObjectBObjects(db).Filter(orm.KV{"objecta__in": []*ChildObjectA{coa}}), []int64{}, idB)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ObjectBObjects(db).Filter(orm.KV{"objecta__in": []any{poa, coa}}).OrderBy("name"), []int64{ob.ID, pob1.ID}, idB)
		ormtest.AssertQuerySetEqualTransform(t, ctx, ObjectCObjects(db).Exclude(orm.KV{"childobjecta": oa}), []int64{c.ID}, idC)

		ormtest.AssertNumQueries(t, db, 0, func() {
			_ = ObjectBObjects(db).Filter(orm.KV{"objecta__in": ObjectAObjects(db).All()})
		})
	})

	suite.RunTestCase("RelatedLookupTypeTests/test_values_queryset_lookup", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, _, _, _, ob, pob1, _ := seedRelLookupType(t, ctx, db)
		ob.Num = ob.ObjectaID
		ormtest.AssertNoError(t, ob.Save(ctx, db))
		pob1.Num = pob1.ObjectaID
		ormtest.AssertNoError(t, pob1.Save(ctx, db))

		ormtest.AssertQuerySetEqualTransform(
			t, ctx, ObjectBObjects(db).Filter(orm.KV{"objecta__in": ObjectBObjects(db).ValuesListQuery("num")}).OrderBy("pk"),
			[]int64{ob.ID, pob1.ID}, func(b *ObjectB) int64 { return b.ID },
		)
	})

	// 15. Ticket14056Tests (1 test)
	suite.RunTestCase("Ticket14056Tests/test_ticket_14056", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		s1 := &SharedConnection{Data: "s1"}
		s2 := &SharedConnection{Data: "s2"}
		s3 := &SharedConnection{Data: "s3"}
		for _, s := range []*SharedConnection{s1, s2, s3} {
			ormtest.AssertNoError(t, s.Save(ctx, db))
		}
		pa := &PointerA{}
		pa.SetConnection(s2)
		ormtest.AssertNoError(t, pa.Save(ctx, db))

		want := []int64{s2.ID, s1.ID, s3.ID}
		if db.Backend().Features().NullsOrderLargest() {
			want = []int64{s1.ID, s3.ID, s2.ID}
		}
		ormtest.AssertQuerySetEqualTransform(
			t, ctx, SharedConnectionObjects(db).OrderBy("-pointera__connection", "pk"),
			want, func(s *SharedConnection) int64 { return s.ID },
		)
	})

	// 16. Ticket20955Tests (1 test)
	suite.RunTestCase("Ticket20955Tests/test_ticket_20955", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		jack := &Staff{Name: "jackstaff"}
		ormtest.AssertNoError(t, jack.Save(ctx, db))
		jackstaff := &StaffUser{}
		jackstaff.SetStaff(jack)
		ormtest.AssertNoError(t, jackstaff.Save(ctx, db))

		jill := &Staff{Name: "jillstaff"}
		ormtest.AssertNoError(t, jill.Save(ctx, db))
		jillstaff := &StaffUser{}
		jillstaff.SetStaff(jill)
		ormtest.AssertNoError(t, jillstaff.Save(ctx, db))

		jackBase, err := jackstaff.BaseuserPtr(ctx, db)
		ormtest.AssertNoError(t, err)
		jillBase, err := jillstaff.BaseuserPtr(ctx, db)
		ormtest.AssertNoError(t, err)

		task := &Task{Title: "task"}
		task.SetCreator(jackBase)
		task.SetOwner(jillBase)
		ormtest.AssertNoError(t, task.Save(ctx, db))

		taskGet, err := TaskObjects(db).Get(ctx, orm.KV{"pk": task.ID})
		ormtest.AssertNoError(t, err)
		crGet, _ := taskGet.Creator(ctx, db)
		crSUGet, _ := crGet.Staffuser(ctx, db)
		crStaffGet, err := crSUGet.Staff(ctx, db)
		ormtest.AssertNoError(t, err)
		owGet, _ := taskGet.Owner(ctx, db)
		owSUGet, _ := owGet.Staffuser(ctx, db)
		owStaffGet, err := owSUGet.Staff(ctx, db)
		ormtest.AssertNoError(t, err)

		qs := TaskObjects(db).SelectRelated("creator__staffuser__staff", "owner__staffuser__staff")
		assertQueriesEqual(t, strings.Count(compileQuerySQL(t, db, qs.RawQuery()), " JOIN "), 6)
		taskSR, err := qs.Get(ctx, orm.KV{"pk": task.ID})
		ormtest.AssertNoError(t, err)

		ormtest.AssertNumQueries(t, db, 0, func() {
			crSR, err := taskSR.Creator(ctx, db)
			ormtest.AssertNoError(t, err)
			crSUSR, err := crSR.Staffuser(ctx, db)
			ormtest.AssertNoError(t, err)
			crStaffSR, err := crSUSR.Staff(ctx, db)
			ormtest.AssertNoError(t, err)
			assertQueriesEqual(t, crStaffSR.ID, crStaffGet.ID)

			owSR, err := taskSR.Owner(ctx, db)
			ormtest.AssertNoError(t, err)
			owSUSR, err := owSR.Staffuser(ctx, db)
			ormtest.AssertNoError(t, err)
			owStaffSR, err := owSUSR.Staff(ctx, db)
			ormtest.AssertNoError(t, err)
			assertQueriesEqual(t, owStaffSR.ID, owStaffGet.ID)
		})
	})

	// 17. Ticket21203Tests (1 test)
	suite.RunTestCase("Ticket21203Tests/test_ticket_21203", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		p := &Ticket21203Parent{ParentBool: true}
		ormtest.AssertNoError(t, p.Save(ctx, db))
		c := &Ticket21203Child{}
		c.SetParent(p)
		ormtest.AssertNoError(t, c.Save(ctx, db))

		qs := Ticket21203ChildObjects(db).SelectRelated("parent").Defer("parent__created")
		rows, err := qs.Fetch(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(rows), 1)
		assertQueriesEqual(t, rows[0].Childid, c.Childid)
		par, err := rows[0].Parent(ctx, db)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, par.ParentBool, true)
	})

	// 18. ValuesJoinPromotionTests (3 tests)
	suite.RunTestCase("ValuesJoinPromotionTests/test_values_no_promotion_for_existing", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		qs := NodeObjects(db).Filter(orm.KV{"parent__parent__isnull": false})
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, qs.RawQuery()), " INNER JOIN "), true)
		vqs := qs.ValuesQuery("parent__parent__id")
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, vqs.RawQuery()), " INNER JOIN "), true)
		vqs2 := NodeObjects(db).ValuesQuery("parent__parent__id")
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, vqs2.RawQuery()), " LEFT OUTER JOIN "), true)
	})

	suite.RunTestCase("ValuesJoinPromotionTests/test_non_nullable_fk_not_promoted", func(t *testing.T, tc *ormtest.TestCase) {
		_, db := tc.Ctx(), tc.DB()
		vqs := ObjectBObjects(db).ValuesQuery("objecta__name")
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, vqs.RawQuery()), " INNER JOIN "), true)
	})

	suite.RunTestCase("ValuesJoinPromotionTests/test_ticket_21376", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		a := &ObjectA{}
		ormtest.AssertNoError(t, a.Save(ctx, db))
		oc := &ObjectC{}
		oc.SetObjecta(a)
		ormtest.AssertNoError(t, oc.Save(ctx, db))

		qs := ObjectCObjects(db).Filter(orm.Q(orm.KV{"objecta": a}).Or(orm.Q(orm.KV{"objectb__objecta": a})))
		qs = qs.Filter(orm.Q(orm.KV{"objectb": 1}).Or(orm.Q(orm.KV{"objecta": a})))
		cnt, err := qs.Count(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, cnt, int64(1))
		tbl := db.Backend().Operations().QuoteName(ObjectBMeta.DBTable)
		assertQueriesEqual(t, strings.Contains(compileQuerySQL(t, db, qs.RawQuery()), " LEFT OUTER JOIN "+tbl), true)
	})

	// 19. ForeignKeyToBaseExcludeTests (1 test)
	suite.RunTestCase("ForeignKeyToBaseExcludeTests/test_ticket_21787", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sc1 := &SpecialCategory{SpecialName: "sc1", Name: "sc1"}
		sc2 := &SpecialCategory{SpecialName: "sc2", Name: "sc2"}
		sc3 := &SpecialCategory{SpecialName: "sc3", Name: "sc3"}
		for _, sc := range []*SpecialCategory{sc1, sc2, sc3} {
			ormtest.AssertNoError(t, sc.Save(ctx, db))
		}
		c1 := &CategoryItem{CategoryID: sc1.SimplecategoryPtrID}
		c2 := &CategoryItem{CategoryID: sc2.SimplecategoryPtrID}
		ormtest.AssertNoError(t, c1.Save(ctx, db))
		ormtest.AssertNoError(t, c2.Save(ctx, db))

		nameFn := func(sc *SpecialCategory) string { return sc.Name }
		ormtest.AssertQuerySetEqualTransform(t, ctx, SpecialCategoryObjects(db).Exclude(orm.KV{"categoryitem__id": c1.ID}).OrderBy("name"), []string{sc2.Name, sc3.Name}, nameFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, SpecialCategoryObjects(db).Filter(orm.KV{"categoryitem__id": c1.ID}), []string{sc1.Name}, nameFn)
	})

	// 20. ReverseM2MCustomPkTests (1 test)
	suite.RunTestCase("ReverseM2MCustomPkTests/test_ticket_21879", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		cpt1 := &CustomPkTag{ID: "cpt1", Tag: "cpt1"}
		ormtest.AssertNoError(t, cpt1.Save(ctx, db))
		cp1 := &CustomPk{Name: "cp1", Extra: "extra"}
		ormtest.AssertNoError(t, cp1.Save(ctx, db))
		tagsMgr, err := cp1.CustompktagSet(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, tagsMgr.Add(ctx, cpt1))

		ormtest.AssertQuerySetEqualTransform(t, ctx, CustomPkObjects(db).Filter(orm.KV{"custompktag": cpt1}), []string{cp1.Name}, func(c *CustomPk) string { return c.Name })
		ormtest.AssertQuerySetEqualTransform(t, ctx, CustomPkTagObjects(db).Filter(orm.KV{"custom_pk": cp1}), []string{cpt1.ID}, func(c *CustomPkTag) string { return c.ID })
	})

	// 21. Ticket22429Tests (1 test)
	suite.RunTestCase("Ticket22429Tests/test_ticket_22429", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		sc1 := &School{}
		sc2 := &School{}
		ormtest.AssertNoError(t, sc1.Save(ctx, db))
		ormtest.AssertNoError(t, sc2.Save(ctx, db))
		st1 := &Student{}
		st1.SetSchool(sc1)
		st2 := &Student{}
		st2.SetSchool(sc2)
		ormtest.AssertNoError(t, st1.Save(ctx, db))
		ormtest.AssertNoError(t, st2.Save(ctx, db))

		cr := &Classroom{}
		cr.SetSchool(sc1)
		ormtest.AssertNoError(t, cr.Save(ctx, db))
		stMgr, err := cr.Students(db)
		ormtest.AssertNoError(t, err)
		ormtest.AssertNoError(t, stMgr.Add(ctx, st1))

		qs := StudentObjects(db).Filter(orm.Q(orm.KV{"classroom__school": orm.F("school")}).Not())
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{st2.ID}, func(s *Student) int64 { return s.ID })
	})

	// 22. Ticket23605Tests (1 test)
	suite.RunTestCase("Ticket23605Tests/test_ticket_23605", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		a1 := &Ticket23605A{}
		a2 := &Ticket23605A{}
		ormtest.AssertNoError(t, a1.Save(ctx, db))
		ormtest.AssertNoError(t, a2.Save(ctx, db))
		c1 := &Ticket23605C{FieldC0: 10000.0}
		ormtest.AssertNoError(t, c1.Save(ctx, db))
		b1 := &Ticket23605B{FieldB0: types.Some[int64](10000), FieldB1: true}
		b1.SetModelcFk(c1)
		b1.SetModelaFk(a1)
		ormtest.AssertNoError(t, b1.Save(ctx, db))

		complexQ := orm.Q(orm.KV{
			"pk__in": Ticket23605AObjects(db).Filter(
				orm.Q(orm.KV{
					"ticket23605b__field_b0__gte": orm.NewCombinedExpression(orm.NewValue(1000000.0), "/", orm.F("ticket23605b__modelc_fk__field_c0")),
				}).And(
					orm.Q(orm.KV{"ticket23605b__field_b1": true}),
				).And(
					orm.Q(orm.KV{
						"ticket23605b__pk__in": Ticket23605BObjects(db).Filter(
							orm.Q(orm.KV{"field_b1": true}).And(
								orm.Q(orm.KV{"field_b0__gte": orm.NewCombinedExpression(orm.NewValue(1000000.0), "/", orm.F("modelc_fk__field_c0"))}),
							).Not(),
						),
					}).Not(),
				),
			).Filter(orm.KV{"ticket23605b__field_b1": true}),
		})
		idFn := func(a *Ticket23605A) int64 { return a.ID }
		ormtest.AssertQuerySetEqualTransform(t, ctx, Ticket23605AObjects(db).Filter(complexQ), []int64{a1.ID}, idFn)
		ormtest.AssertQuerySetEqualTransform(t, ctx, Ticket23605AObjects(db).Exclude(complexQ), []int64{a2.ID}, idFn)
	})

	// 23. TestTicket24279 (1 test)
	suite.RunTestCase("TestTicket24279/test_ticket_24278", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		ormtest.AssertNoError(t, (&School{}).Save(ctx, db))
		qs := SchoolObjects(db).Filter(orm.Q(orm.KV{"pk__in": []int64{}}).Or(orm.Q()))
		ormtest.AssertQuerySetEqualTransform(t, ctx, qs, []int64{}, func(s *School) int64 { return s.ID })
	})

	// 24. TestInvalidValuesRelation (1 test)
	suite.RunTestCase("TestInvalidValuesRelation/test_invalid_values", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		_, err1 := AnnotationObjects(db).Filter(orm.KV{"tag": "abc"}).Fetch(ctx)
		assertQueriesErrContains(t, err1, "invalid integer")
		_, err2 := AnnotationObjects(db).Filter(orm.KV{"tag__in": []any{123, "abc"}}).Fetch(ctx)
		assertQueriesErrContains(t, err2, "invalid integer")
	})

	// 25. TestInvalidFilterArguments (1 test)
	suite.RunTestCase("TestInvalidFilterArguments/test_filter_rejects_invalid_arguments", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		school := &School{}
		ormtest.AssertNoError(t, school.Save(ctx, db))
		err := SchoolObjects(db).Filter("invalid_bare_arg").Err()
		assertQueriesErrContains(t, err, "filter argument must be QItem")
	})

	// 26. TestTicket24605 (1 test)
	suite.RunTestCase("TestTicket24605/test_ticket_24605", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		i1 := &Individual{Alive: true}
		ormtest.AssertNoError(t, i1.Save(ctx, db))
		r1 := &RelatedIndividual{}
		r1.SetRelated(i1)
		ormtest.AssertNoError(t, r1.Save(ctx, db))

		i2 := &Individual{Alive: false}
		ormtest.AssertNoError(t, i2.Save(ctx, db))
		r2 := &RelatedIndividual{}
		r2.SetRelated(i2)
		ormtest.AssertNoError(t, r2.Save(ctx, db))

		i3 := &Individual{Alive: true}
		i4 := &Individual{Alive: false}
		ormtest.AssertNoError(t, i3.Save(ctx, db))
		ormtest.AssertNoError(t, i4.Save(ctx, db))

		idFn := func(i *Individual) int64 { return i.ID }
		ormtest.AssertQuerySetEqualTransform(
			t, ctx, IndividualObjects(db).Filter(orm.Q(orm.KV{"alive": false}), orm.Q(orm.KV{"related_individual__isnull": true})),
			[]int64{i4.ID}, idFn,
		)
		ormtest.AssertQuerySetEqualTransform(
			t, ctx, IndividualObjects(db).Exclude(orm.Q(orm.KV{"alive": false}), orm.Q(orm.KV{"related_individual__isnull": true})).OrderBy("pk"),
			[]int64{i1.ID, i2.ID, i3.ID}, idFn,
		)
	})

	// 27. Ticket23622Tests (1 test)
	suite.RunTestCase("Ticket23622Tests/test_ticket_23622", func(t *testing.T, tc *ormtest.TestCase) {
		ctx, db := tc.Ctx(), tc.DB()
		if !db.Backend().Features().CanDistinctOnFields() {
			t.Skip("backend does not support distinct on fields")
		}
		a1 := &Ticket23605A{}
		a2 := &Ticket23605A{}
		ormtest.AssertNoError(t, a1.Save(ctx, db))
		ormtest.AssertNoError(t, a2.Save(ctx, db))
		c1 := &Ticket23605C{FieldC0: 0.0}
		ormtest.AssertNoError(t, c1.Save(ctx, db))

		for _, row := range []struct {
			a  *Ticket23605A
			b0 int64
		}{
			{a1, 123}, {a1, 23}, {a1, 234}, {a1, 12},
			{a2, 567}, {a2, 76}, {a2, 7}, {a2, 56},
		} {
			b := &Ticket23605B{FieldB0: types.Some(row.b0), FieldB1: true}
			b.SetModelaFk(row.a)
			b.SetModelcFk(c1)
			ormtest.AssertNoError(t, b.Save(ctx, db))
		}

		qx := orm.Q(orm.KV{
			"ticket23605b__pk__in": Ticket23605BObjects(db).OrderBy("modela_fk", "-field_b1").Distinct("modela_fk"),
		}).And(orm.Q(orm.KV{"ticket23605b__field_b0__gte": 300}))
		qy := orm.Q(orm.KV{
			"ticket23605b__in": Ticket23605BObjects(db).OrderBy("modela_fk", "-field_b1").Distinct("modela_fk"),
		}).And(orm.Q(orm.KV{"ticket23605b__field_b0__gte": 300}))

		rx, err := Ticket23605AObjects(db).Filter(qx).ValuesListQuery("pk").Flat(ctx)
		ormtest.AssertNoError(t, err)
		ry, err := Ticket23605AObjects(db).Filter(qy).ValuesListQuery("pk").Flat(ctx)
		ormtest.AssertNoError(t, err)
		assertQueriesEqual(t, len(rx), len(ry))
		for i := range rx {
			assertQueriesEqual(t, rx[i], ry[i])
		}
		ormtest.AssertQuerySetEqualTransform(t, ctx, Ticket23605AObjects(db).Filter(qx), []int64{a2.ID}, func(a *Ticket23605A) int64 { return a.ID })
	})
}
