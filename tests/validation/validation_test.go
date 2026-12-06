package validation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/orm"
	"github.com/jlmorton/gjango/ormtest"
)

func setupValidationModels() {
	validateAnswerToUniverse := orm.ValidatorFunc(func(val any) error {
		switch v := val.(type) {
		case int64:
			if v != 42 {
				return dberr.NewValidationError(fmt.Sprintf("%d is not the answer to the universe", v), "invalid", nil)
			}
		case int:
			if v != 42 {
				return dberr.NewValidationError(fmt.Sprintf("%d is not the answer to the universe", v), "invalid", nil)
			}
		}
		return nil
	})

	// ModelToValidate
	for i, f := range ModelToValidateMeta.LocalFields {
		switch f.Name() {
		case "parent":
			ModelToValidateMeta.LocalFields[i] = orm.NewForeignKey(
				"parent", "validation.ModelToValidate",
				orm.WithToField("id"),
				orm.WithOnDelete(types.SET_NULL),
				orm.WithRelatedQueryName("modeltovalidate"),
				orm.WithLimitChoicesTo(orm.Q(orm.KV{"number": 10})),
				orm.WithRelFieldOption(orm.WithNull()),
				orm.WithRelFieldOption(orm.WithBlank()),
			)
		case "email":
			ModelToValidateMeta.LocalFields[i] = orm.NewEmailField("email", orm.WithBlank(), orm.WithMaxLength(254))
		case "url":
			ModelToValidateMeta.LocalFields[i] = orm.NewURLField("url", orm.WithBlank(), orm.WithMaxLength(200))
		case "f_with_custom_validator":
			ModelToValidateMeta.LocalFields[i] = orm.NewIntegerField("f_with_custom_validator", orm.WithNull(), orm.WithBlank(), orm.WithValidators(validateAnswerToUniverse))
		case "f_with_iterable_of_validators":
			ModelToValidateMeta.LocalFields[i] = orm.NewIntegerField("f_with_iterable_of_validators", orm.WithNull(), orm.WithBlank(), orm.WithValidators(validateAnswerToUniverse))
		}
	}
	ModelToValidateMeta.CleanFunc = func(model orm.Model) error {
		m, ok := model.(*ModelToValidate)
		if !ok {
			return nil
		}
		if m.Number == 11 {
			return dberr.NewValidationError("Invalid number shouldn't be allowed", "invalid", nil)
		}
		return nil
	}

	// GenericIPAddressTestModel
	for i, f := range GenericIPAddressTestModelMeta.LocalFields {
		switch f.Name() {
		case "v4_ip":
			GenericIPAddressTestModelMeta.LocalFields[i] = orm.NewGenericIPAddressField("v4_ip", orm.WithNull(), orm.WithBlank(), orm.WithMaxLength(39), orm.WithProtocol("IPv4"))
		case "v6_ip":
			GenericIPAddressTestModelMeta.LocalFields[i] = orm.NewGenericIPAddressField("v6_ip", orm.WithNull(), orm.WithBlank(), orm.WithMaxLength(39), orm.WithProtocol("IPv6"))
		case "ip_verbose_name":
			GenericIPAddressTestModelMeta.LocalFields[i] = orm.NewGenericIPAddressField("ip_verbose_name", orm.WithNull(), orm.WithBlank(), orm.WithMaxLength(39), orm.WithVerboseName("IP Address Verbose Name"))
		}
	}

	// GenericIPAddrUnpackUniqueTest
	for i, f := range GenericIPAddrUnpackUniqueTestMeta.LocalFields {
		if f.Name() == "generic_v4unpack_ip" {
			GenericIPAddrUnpackUniqueTestMeta.LocalFields[i] = orm.NewGenericIPAddressField("generic_v4unpack_ip", orm.WithNull(), orm.WithBlank(), orm.WithUnique(), orm.WithMaxLength(39), orm.WithUnpackIPv4(true))
		}
	}

	// CustomMessagesModel
	customValidator := orm.ValidatorFunc(func(val any) error {
		return dberr.NewValidationError("Whoa there!", "invalid", nil)
	})
	for i, f := range CustomMessagesModelMeta.LocalFields {
		switch f.Name() {
		case "other":
			CustomMessagesModelMeta.LocalFields[i] = orm.NewIntegerField("other", orm.WithNull(), orm.WithBlank(), orm.WithValidators(customValidator))
		case "number":
			CustomMessagesModelMeta.LocalFields[i] = orm.NewIntegerField("number", orm.WithColumn("number_val"), orm.WithErrorMessages(map[string]string{
				"null": "NULL error value",
			}))
		}
	}

	// UniqueErrorsModel
	for i, f := range UniqueErrorsModelMeta.LocalFields {
		switch f.Name() {
		case "name":
			UniqueErrorsModelMeta.LocalFields[i] = orm.NewCharField("name", orm.WithUnique(), orm.WithMaxLength(100), orm.WithErrorMessages(map[string]string{
				"unique": "Custom unique name message.",
			}))
		case "no":
			UniqueErrorsModelMeta.LocalFields[i] = orm.NewIntegerField("no", orm.WithUnique(), orm.WithErrorMessages(map[string]string{
				"unique": "Custom unique number message.",
			}))
		}
	}

	// UniqueForDateModel
	for i, f := range UniqueForDateModelMeta.LocalFields {
		switch f.Name() {
		case "count":
			UniqueForDateModelMeta.LocalFields[i] = orm.NewIntegerField("count", orm.WithUniqueForDate("start_date"))
		case "order":
			UniqueForDateModelMeta.LocalFields[i] = orm.NewIntegerField("order", orm.WithUniqueForMonth("end_date"))
		case "name":
			UniqueForDateModelMeta.LocalFields[i] = orm.NewCharField("name", orm.WithMaxLength(100), orm.WithUniqueForYear("end_date"))
		}
	}

	// Post
	for i, f := range PostMeta.LocalFields {
		switch f.Name() {
		case "title":
			PostMeta.LocalFields[i] = orm.NewCharField("title", orm.WithBlank(), orm.WithMaxLength(50), orm.WithUniqueForDate("posted"))
		case "slug":
			PostMeta.LocalFields[i] = orm.NewCharField("slug", orm.WithBlank(), orm.WithMaxLength(50), orm.WithUniqueForYear("posted"))
		case "subtitle":
			PostMeta.LocalFields[i] = orm.NewCharField("subtitle", orm.WithBlank(), orm.WithMaxLength(50), orm.WithUniqueForMonth("posted"))
		}
	}

	// FlexibleDatePost
	for i, f := range FlexibleDatePostMeta.LocalFields {
		switch f.Name() {
		case "title":
			FlexibleDatePostMeta.LocalFields[i] = orm.NewCharField("title", orm.WithBlank(), orm.WithMaxLength(50), orm.WithUniqueForDate("posted"))
		case "slug":
			FlexibleDatePostMeta.LocalFields[i] = orm.NewCharField("slug", orm.WithBlank(), orm.WithMaxLength(50), orm.WithUniqueForYear("posted"))
		case "subtitle":
			FlexibleDatePostMeta.LocalFields[i] = orm.NewCharField("subtitle", orm.WithBlank(), orm.WithMaxLength(50), orm.WithUniqueForMonth("posted"))
		}
	}

	// Product
	ProductMeta.Constraints = []orm.ConstraintDef{
		orm.CheckConstraint("price_gt_discounted_price_validation", orm.Q(orm.KV{"price__gt": orm.F("discounted_price")})),
	}

	// UniqueFuncConstraintModel
	UniqueFuncConstraintModelMeta.Constraints = []orm.ConstraintDef{
		orm.UniqueConstraintExpr("func_lower_field_uq", []orm.Expression{orm.Lower(orm.F("field"))}),
	}

	_ = RegisterModels(orm.DefaultRegistry)
}

func newValidationSuite(t *testing.T) *ormtest.Suite {
	t.Helper()
	setupValidationModels()
	return ormtest.NewSuite(t, ormtest.Config{
		Models: []*orm.ModelMeta{
			ArticleMeta,
			AuthorMeta,
			ProductMeta,
			ChildProductMeta,
			CustomMessagesModelMeta,
			CustomPKModelMeta,
			FlexibleDatePostMeta,
			GenericIPAddressTestModelMeta,
			GenericIPAddrUnpackUniqueTestMeta,
			UniqueFieldsModelMeta,
			ModelToValidateMeta,
			PostMeta,
			UniqueConstraintConditionProductMeta,
			UniqueConstraintProductMeta,
			ChildUniqueConstraintProductMeta,
			UniqueErrorsModelMeta,
			UniqueForDateModelMeta,
			UniqueFuncConstraintModelMeta,
			UniqueTogetherModelMeta,
		},
	})
}

func baseModelToValidate() *ModelToValidate {
	m := NewModelToValidate()
	m.Number = 10
	m.Email = "test@example.com"
	m.Name = "Some Name"
	m.Created = time.Now().UTC()
	return m
}

func assertValidationErrorDictKeys(t *testing.T, err error, expectedKeys ...string) *dberr.ValidationError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected ValidationError, got nil")
	}
	ve, ok := err.(*dberr.ValidationError)
	if !ok {
		t.Fatalf("expected *dberr.ValidationError, got %T: %v", err, err)
	}
	md := ve.MessageDict()
	for _, k := range expectedKeys {
		if _, ok := md[k]; !ok {
			t.Fatalf("expected key %q in ValidationError.MessageDict()=%v", k, md)
		}
	}
	return ve
}

func TestValidation(t *testing.T) {
	suite := newValidationSuite(t)
	ctx := context.Background()

	// BaseModelValidationTests (13)
	suite.RunTestCase("BaseModelValidationTests/test_missing_required_field_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := NewModelToValidate()
		mtv.FWithCustomValidator = types.Some[int64](42)
		mtv.State().MarkFieldUnset("number")
		mtv.State().MarkFieldUnset("created")
		err := orm.FullClean(ctx, db, mtv)
		ve := assertValidationErrorDictKeys(t, err, "name", "number")
		md := ve.MessageDict()
		if len(md["name"]) == 0 || md["name"][0] != "This field cannot be blank." {
			t.Fatalf("unexpected name error: %v", md["name"])
		}
		if len(md["number"]) == 0 || md["number"][0] != "This field cannot be null." {
			t.Fatalf("unexpected number error: %v", md["number"])
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_with_correct_value_model_validates", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		if err := orm.FullClean(ctx, db, mtv); err != nil {
			t.Fatalf("expected valid model, got %v", err)
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_custom_validate_method", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.Number = 11
		err := orm.FullClean(ctx, db, mtv)
		ve := assertValidationErrorDictKeys(t, err, dberr.NonFieldErrors)
		if got := ve.MessageDict()[dberr.NonFieldErrors][0]; got != "Invalid number shouldn't be allowed" {
			t.Fatalf("unexpected non-field error: %q", got)
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_wrong_FK_value_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.ParentID = types.Some[int64](3)
		err := orm.FullClean(ctx, db, mtv)
		ve := assertValidationErrorDictKeys(t, err, "parent")
		if !strings.Contains(ve.MessageDict()["parent"][0], "is not a valid choice") {
			t.Fatalf("unexpected parent FK error: %v", ve.MessageDict()["parent"])
		}

		mtv2 := baseModelToValidate()
		mtv2.UfmID = types.Some("nonexistent")
		err2 := orm.FullClean(ctx, db, mtv2)
		ve2 := assertValidationErrorDictKeys(t, err2, "ufm")
		if !strings.Contains(ve2.MessageDict()["ufm"][0], "is not a valid choice") {
			t.Fatalf("unexpected ufm FK error: %v", ve2.MessageDict()["ufm"])
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_correct_FK_value_validates", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		parent := baseModelToValidate()
		if err := parent.Save(ctx, db); err != nil {
			t.Fatalf("save parent: %v", err)
		}
		mtv := baseModelToValidate()
		mtv.ParentID = types.Some(parent.ID)
		if err := orm.FullClean(ctx, db, mtv); err != nil {
			t.Fatalf("expected valid FK, got %v", err)
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_limited_FK_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		parent := baseModelToValidate()
		parent.Number = 11
		if err := parent.Save(ctx, db); err != nil {
			t.Fatalf("save parent: %v", err)
		}
		mtv := baseModelToValidate()
		mtv.ParentID = types.Some(parent.ID)
		err := orm.FullClean(ctx, db, mtv)
		ve := assertValidationErrorDictKeys(t, err, "parent")
		if !strings.Contains(ve.MessageDict()["parent"][0], "is not a valid choice") {
			t.Fatalf("unexpected limited FK error: %v", ve.MessageDict()["parent"])
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_FK_validates_using_base_manager", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		author := NewAuthor()
		author.Name = "Archived Author"
		author.Archived = true
		if err := author.Save(ctx, db); err != nil {
			t.Fatalf("save author: %v", err)
		}
		article := NewArticle()
		article.Title = "Title"
		article.AuthorID = author.ID
		article.PubDate = time.Now().UTC()
		if err := orm.FullClean(ctx, db, article); err != nil {
			t.Fatalf("expected article with archived author to pass FK validation using base manager, got %v", err)
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_wrong_email_value_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.Email = "not-an-email"
		err := orm.FullClean(ctx, db, mtv)
		ve := assertValidationErrorDictKeys(t, err, "email")
		if ve.MessageDict()["email"][0] != "Enter a valid email address." {
			t.Fatalf("unexpected email error: %v", ve.MessageDict()["email"])
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_correct_email_value_passes", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.Email = "valid@example.com"
		if err := orm.FullClean(ctx, db, mtv); err != nil {
			t.Fatalf("expected valid email, got %v", err)
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_wrong_url_value_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.URL = "not a url"
		err := orm.FullClean(ctx, db, mtv)
		ve := assertValidationErrorDictKeys(t, err, "url")
		if ve.MessageDict()["url"][0] != "Enter a valid URL." {
			t.Fatalf("unexpected url error: %v", ve.MessageDict()["url"])
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_text_greater_that_charfields_max_length_raises_errors", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.Name = strings.Repeat("a", 101)
		err := orm.FullClean(ctx, db, mtv)
		ve := assertValidationErrorDictKeys(t, err, "name")
		if !strings.Contains(ve.MessageDict()["name"][0], "Ensure this value has at most 100 characters") {
			t.Fatalf("unexpected max_length error: %v", ve.MessageDict()["name"])
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_malformed_slug_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.Slug = "not a slug!"
		err := orm.FullClean(ctx, db, mtv)
		ve := assertValidationErrorDictKeys(t, err, "slug")
		if !strings.Contains(ve.MessageDict()["slug"][0], "slug") {
			t.Fatalf("unexpected slug error: %v", ve.MessageDict()["slug"])
		}
	})

	suite.RunTestCase("BaseModelValidationTests/test_full_clean_does_not_mutate_exclude", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := NewModelToValidate()
		exclude := []string{"name", "created", "number"}
		orig := append([]string(nil), exclude...)
		err := orm.FullCleanWithOptions(ctx, db, mtv, orm.WithCleanExclude(exclude...))
		if err != nil {
			t.Fatalf("expected nil with excluded required fields, got %v", err)
		}
		if len(exclude) != len(orig) {
			t.Fatalf("exclude slice mutated: %v != %v", exclude, orig)
		}
		for i := range exclude {
			if exclude[i] != orig[i] {
				t.Fatalf("exclude[%d] mutated: %q != %q", i, exclude[i], orig[i])
			}
		}
	})

	// ModelFormsTests (3)
	suite.RunTestCase("ModelFormsTests/test_partial_validation", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := NewModelToValidate()
		mtv.Name = "Partial"
		mtv.Number = 10
		err := orm.FullCleanWithOptions(ctx, db, mtv, orm.WithCleanExclude("created"))
		if err != nil {
			t.Fatalf("expected partial validation with excluded created to pass, got %v", err)
		}
	})

	suite.RunTestCase("ModelFormsTests/test_validation_with_empty_blank_field", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.Email = ""
		mtv.URL = ""
		mtv.Slug = ""
		if err := orm.FullClean(ctx, db, mtv); err != nil {
			t.Fatalf("expected blank optional fields to pass, got %v", err)
		}
	})

	suite.RunTestCase("ModelFormsTests/test_validation_with_invalid_blank_field", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.Email = "bad"
		err := orm.FullClean(ctx, db, mtv)
		assertValidationErrorDictKeys(t, err, "email")
	})

	// GenericIPAddressFieldTests (10)
	suite.RunTestCase("GenericIPAddressFieldTests/test_correct_generic_ip_passes", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		for _, ip := range []string{"1.2.3.4", "2001:db8::1", "::ffff:192.0.2.1"} {
			m := NewGenericIPAddressTestModel()
			m.GenericIP = types.Some(ip)
			if err := orm.FullClean(ctx, db, m); err != nil {
				t.Fatalf("expected IP %q to pass, got %v", ip, err)
			}
		}
	})

	suite.RunTestCase("GenericIPAddressFieldTests/test_invalid_generic_ip_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		for _, ip := range []string{"foo", "1.2.3.4.5", "2001::db8::1"} {
			m := NewGenericIPAddressTestModel()
			m.GenericIP = types.Some(ip)
			err := orm.FullClean(ctx, db, m)
			assertValidationErrorDictKeys(t, err, "generic_ip")
		}
	})

	suite.RunTestCase("GenericIPAddressFieldTests/test_correct_v4_ip_passes", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m := NewGenericIPAddressTestModel()
		m.V4IP = types.Some("192.168.1.1")
		if err := orm.FullClean(ctx, db, m); err != nil {
			t.Fatalf("expected v4 IP to pass, got %v", err)
		}
	})

	suite.RunTestCase("GenericIPAddressFieldTests/test_invalid_v4_ip_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		for _, ip := range []string{"2001:db8::1", "999.1.1.1", "abc"} {
			m := NewGenericIPAddressTestModel()
			m.V4IP = types.Some(ip)
			err := orm.FullClean(ctx, db, m)
			ve := assertValidationErrorDictKeys(t, err, "v4_ip")
			if ve.MessageDict()["v4_ip"][0] != "Enter a valid IPv4 address." {
				t.Fatalf("unexpected v4 message for %q: %v", ip, ve.MessageDict()["v4_ip"])
			}
		}
	})

	suite.RunTestCase("GenericIPAddressFieldTests/test_correct_v6_ip_passes", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m := NewGenericIPAddressTestModel()
		m.V6IP = types.Some("2001:0db8:0000:0000:0000:0000:0000:0001")
		if err := orm.FullClean(ctx, db, m); err != nil {
			t.Fatalf("expected v6 IP to pass, got %v", err)
		}
	})

	suite.RunTestCase("GenericIPAddressFieldTests/test_invalid_v6_ip_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		for _, ip := range []string{"1.2.3.4", "2001:db8::g", "abc"} {
			m := NewGenericIPAddressTestModel()
			m.V6IP = types.Some(ip)
			err := orm.FullClean(ctx, db, m)
			ve := assertValidationErrorDictKeys(t, err, "v6_ip")
			if ve.MessageDict()["v6_ip"][0] != "Enter a valid IPv6 address." {
				t.Fatalf("unexpected v6 message for %q: %v", ip, ve.MessageDict()["v6_ip"])
			}
		}
	})

	suite.RunTestCase("GenericIPAddressFieldTests/test_v6_uniqueness_detection", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m1 := NewGenericIPAddressTestModel()
		m1.GenericIP = types.Some("2001:0db8:0000:0000:0000:0000:0000:0001")
		if err := orm.FullClean(ctx, db, m1); err != nil {
			t.Fatalf("clean m1: %v", err)
		}
		if err := m1.Save(ctx, db); err != nil {
			t.Fatalf("save m1: %v", err)
		}
		m2 := NewGenericIPAddressTestModel()
		m2.GenericIP = types.Some("2001:db8::1")
		err := orm.FullClean(ctx, db, m2)
		assertValidationErrorDictKeys(t, err, "generic_ip")
	})

	suite.RunTestCase("GenericIPAddressFieldTests/test_v4_unpack_uniqueness_detection", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m1 := NewGenericIPAddrUnpackUniqueTest()
		m1.GenericV4unpackIP = types.Some("192.0.2.1")
		if err := orm.FullClean(ctx, db, m1); err != nil {
			t.Fatalf("clean m1: %v", err)
		}
		if err := m1.Save(ctx, db); err != nil {
			t.Fatalf("save m1: %v", err)
		}
		m2 := NewGenericIPAddrUnpackUniqueTest()
		m2.GenericV4unpackIP = types.Some("::ffff:192.0.2.1")
		err := orm.FullClean(ctx, db, m2)
		assertValidationErrorDictKeys(t, err, "generic_v4unpack_ip")
	})

	suite.RunTestCase("GenericIPAddressFieldTests/test_empty_generic_ip_passes", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m := NewGenericIPAddressTestModel()
		if err := orm.FullClean(ctx, db, m); err != nil {
			t.Fatalf("expected empty generic IP model to pass, got %v", err)
		}
	})

	suite.RunTestCase("GenericIPAddressFieldTests/test_multiple_invalid_ip_raises_error", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m := NewGenericIPAddressTestModel()
		m.GenericIP = types.Some("bad1")
		m.V4IP = types.Some("bad2")
		m.V6IP = types.Some("bad3")
		err := orm.FullClean(ctx, db, m)
		assertValidationErrorDictKeys(t, err, "generic_ip", "v4_ip", "v6_ip")
	})

	// PerformConstraintChecksTest (7)
	suite.RunTestCase("PerformConstraintChecksTest/test_full_clean_with_check_constraints", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		p := NewProduct()
		p.Price = types.Some[int64](10)
		p.DiscountedPrice = types.Some[int64](15)
		err := orm.FullClean(ctx, db, p)
		assertValidationErrorDictKeys(t, err, dberr.NonFieldErrors)

		p2 := NewProduct()
		p2.Price = types.Some[int64](20)
		p2.DiscountedPrice = types.Some[int64](15)
		if err := orm.FullClean(ctx, db, p2); err != nil {
			t.Fatalf("expected valid product, got %v", err)
		}
	})

	suite.RunTestCase("PerformConstraintChecksTest/test_full_clean_with_check_constraints_on_child_model", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		cp := NewChildProduct()
		cp.Price = types.Some[int64](10)
		cp.DiscountedPrice = types.Some[int64](15)
		err := orm.FullClean(ctx, db, cp)
		assertValidationErrorDictKeys(t, err, dberr.NonFieldErrors)
	})

	suite.RunTestCase("PerformConstraintChecksTest/test_full_clean_with_check_constraints_disabled", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		p := NewProduct()
		p.Price = types.Some[int64](10)
		p.DiscountedPrice = types.Some[int64](15)
		if err := orm.FullCleanWithOptions(ctx, db, p, orm.WithValidateConstraints(false)); err != nil {
			t.Fatalf("expected nil with validate_constraints=false, got %v", err)
		}
	})

	suite.RunTestCase("PerformConstraintChecksTest/test_full_clean_with_unique_constraints", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		p1 := NewUniqueConstraintProduct()
		p1.Name = "p1"
		p1.Color = "red"
		p1.Rank = 1
		if err := p1.Save(ctx, db); err != nil {
			t.Fatalf("save p1: %v", err)
		}

		// Composite unique constraint (name, color) -> NON_FIELD_ERRORS
		p2 := NewUniqueConstraintProduct()
		p2.Name = "p1"
		p2.Color = "red"
		p2.Rank = 2
		err := orm.FullClean(ctx, db, p2)
		assertValidationErrorDictKeys(t, err, dberr.NonFieldErrors)

		// Single-field UniqueConstraint (rank) -> "rank"
		p3 := NewUniqueConstraintProduct()
		p3.Name = "p3"
		p3.Color = "blue"
		p3.Rank = 1
		err3 := orm.FullClean(ctx, db, p3)
		assertValidationErrorDictKeys(t, err3, "rank")

		// Child model inherits parent UniqueConstraints
		cp := NewChildUniqueConstraintProduct()
		cp.Name = "p1"
		cp.Color = "red"
		cp.Rank = 3
		errChild := orm.FullClean(ctx, db, cp)
		assertValidationErrorDictKeys(t, errChild, dberr.NonFieldErrors)
	})

	suite.RunTestCase("PerformConstraintChecksTest/test_full_clean_with_unique_constraints_disabled", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		p1 := NewUniqueConstraintProduct()
		p1.Name = "dup"
		p1.Color = "green"
		p1.Rank = 10
		if err := p1.Save(ctx, db); err != nil {
			t.Fatalf("save p1: %v", err)
		}
		p2 := NewUniqueConstraintProduct()
		p2.Name = "dup"
		p2.Color = "green"
		p2.Rank = 10
		if err := orm.FullCleanWithOptions(ctx, db, p2, orm.WithValidateConstraints(false)); err != nil {
			t.Fatalf("expected nil with validate_constraints=false, got %v", err)
		}
	})

	suite.RunTestCase("PerformConstraintChecksTest/test_full_clean_with_partial_unique_constraints", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		p1 := NewUniqueConstraintConditionProduct()
		p1.Name = "partial"
		p1.Color = types.None[string]()
		if err := p1.Save(ctx, db); err != nil {
			t.Fatalf("save p1: %v", err)
		}
		// Matches condition (color IS NULL) -> NON_FIELD_ERRORS
		p2 := NewUniqueConstraintConditionProduct()
		p2.Name = "partial"
		p2.Color = types.None[string]()
		err := orm.FullClean(ctx, db, p2)
		assertValidationErrorDictKeys(t, err, dberr.NonFieldErrors)

		// Does not match condition (color is set) -> valid
		p3 := NewUniqueConstraintConditionProduct()
		p3.Name = "partial"
		p3.Color = types.Some("red")
		if err := orm.FullClean(ctx, db, p3); err != nil {
			t.Fatalf("expected partial unique constraint to skip when condition false, got %v", err)
		}
	})

	suite.RunTestCase("PerformConstraintChecksTest/test_full_clean_with_partial_unique_constraints_disabled", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		p1 := NewUniqueConstraintConditionProduct()
		p1.Name = "partial_dis"
		p1.Color = types.None[string]()
		if err := p1.Save(ctx, db); err != nil {
			t.Fatalf("save p1: %v", err)
		}
		p2 := NewUniqueConstraintConditionProduct()
		p2.Name = "partial_dis"
		p2.Color = types.None[string]()
		if err := orm.FullCleanWithOptions(ctx, db, p2, orm.WithValidateConstraints(false)); err != nil {
			t.Fatalf("expected nil with validate_constraints=false, got %v", err)
		}
	})

	// CustomMessagesTests (2)
	suite.RunTestCase("CustomMessagesTests/test_custom_simple_validator_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		cmm := NewCustomMessagesModel()
		cmm.Other = types.Some[int64](12)
		cmm.Number = 12
		err := orm.FullClean(ctx, db, cmm)
		ve := assertValidationErrorDictKeys(t, err, "other")
		if ve.MessageDict()["other"][0] != "Whoa there!" {
			t.Fatalf("unexpected custom validator message: %v", ve.MessageDict()["other"])
		}
	})

	suite.RunTestCase("CustomMessagesTests/test_custom_null_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		cmm := NewCustomMessagesModel()
		cmm.Other = types.Some[int64](42)
		cmm.State().MarkFieldUnset("number")
		err := orm.FullClean(ctx, db, cmm)
		ve := assertValidationErrorDictKeys(t, err, "number")
		if ve.MessageDict()["number"][0] != "NULL error value" {
			t.Fatalf("unexpected custom null message: %v", ve.MessageDict()["number"])
		}
	})

	// ValidationMessagesTest (10)
	assertCleanFieldError := func(t *testing.T, f orm.Field, val any, expectedSubstr string) {
		t.Helper()
		_, err := orm.CleanField(f, val, nil)
		if err == nil {
			t.Fatalf("expected ValidationError for %s with %v, got nil", f.Name(), val)
		}
		ve, ok := err.(*dberr.ValidationError)
		if !ok {
			t.Fatalf("expected *dberr.ValidationError, got %T: %v", err, err)
		}
		msgs := ve.Messages()
		if len(msgs) == 0 || !strings.Contains(msgs[0], expectedSubstr) {
			t.Fatalf("field %s (%v): got %v, want substring %q", f.Name(), val, msgs, expectedSubstr)
		}
	}

	suite.RunTestCase("ValidationMessagesTest/test_autofield_field_raises_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f := orm.NewAutoField("id", orm.WithPrimaryKey())
		assertCleanFieldError(t, f, "f", "must be an integer")
	})

	suite.RunTestCase("ValidationMessagesTest/test_integer_field_raises_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f := orm.NewIntegerField("num")
		assertCleanFieldError(t, f, "f", "must be an integer")
	})

	suite.RunTestCase("ValidationMessagesTest/test_boolean_field_raises_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f := orm.NewBooleanField("flag")
		assertCleanFieldError(t, f, "foo", "must be either True or False")
	})

	suite.RunTestCase("ValidationMessagesTest/test_nullable_boolean_field_raises_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f := orm.NewBooleanField("flag", orm.WithNull())
		assertCleanFieldError(t, f, "foo", "must be either True, False, or None")
	})

	suite.RunTestCase("ValidationMessagesTest/test_float_field_raises_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f := orm.NewFloatField("val")
		assertCleanFieldError(t, f, "f", "must be a float")
	})

	suite.RunTestCase("ValidationMessagesTest/test_decimal_field_raises_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f := orm.NewDecimalField("dec", 4, 2)
		assertCleanFieldError(t, f, "f", "must be a decimal number")
	})

	suite.RunTestCase("ValidationMessagesTest/test_null_boolean_field_raises_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f := orm.NewBooleanField("nflag", orm.WithNull())
		assertCleanFieldError(t, f, "foo", "must be either True, False, or None")
	})

	suite.RunTestCase("ValidationMessagesTest/test_date_field_raises_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f := orm.NewDateField("dt")
		assertCleanFieldError(t, f, "f", "has an invalid date format")
		assertCleanFieldError(t, f, "2020-13-40", "invalid date")
	})

	suite.RunTestCase("ValidationMessagesTest/test_datetime_field_raises_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f := orm.NewDateTimeField("dtm")
		assertCleanFieldError(t, f, "f", "has an invalid format")
		assertCleanFieldError(t, f, "2020-13-40 12:00:00", "invalid date/time")
	})

	suite.RunTestCase("ValidationMessagesTest/test_time_field_raises_error_message", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f := orm.NewTimeField("tm")
		assertCleanFieldError(t, f, "f", "has an invalid format")
		assertCleanFieldError(t, f, "25:99:00", "invalid time")
	})

	// PickableValidationErrorTestCase (1)
	suite.RunTestCase("PickableValidationErrorTestCase/test_validationerror_is_picklable", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		orig := dberr.NewValidationError("Example error", "invalid", map[string]any{"x": 1})
		data, err := json.Marshal(orig)
		if err != nil {
			t.Fatalf("marshal ValidationError: %v", err)
		}
		var decoded dberr.ValidationError
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("unmarshal ValidationError: %v", err)
		}
		if decoded.Message != orig.Message || decoded.Code != orig.Code {
			t.Fatalf("round-trip mismatch: got %+v, want %+v", decoded, orig)
		}

		dictErr := dberr.NewFieldValidationError(map[string][]*dberr.ValidationError{
			"field": {orig},
		})
		dictData, err := json.Marshal(dictErr)
		if err != nil {
			t.Fatalf("marshal FieldValidationError: %v", err)
		}
		var dictDecoded dberr.ValidationError
		if err := json.Unmarshal(dictData, &dictDecoded); err != nil {
			t.Fatalf("unmarshal FieldValidationError: %v", err)
		}
		if len(dictDecoded.MessageDict()["field"]) != 1 || dictDecoded.MessageDict()["field"][0] != "Example error" {
			t.Fatalf("dict round-trip mismatch: %v", dictDecoded.MessageDict())
		}
	})

	// GetUniqueCheckTests (7)
	hasCheck := func(checks []orm.UniqueCheck, targetModel *orm.ModelMeta, fields ...string) bool {
		for _, c := range checks {
			if c.Model != targetModel || len(c.Fields) != len(fields) {
				continue
			}
			match := true
			for i := range fields {
				if c.Fields[i] != fields[i] {
					match = false
					break
				}
			}
			if match {
				return true
			}
		}
		return false
	}

	suite.RunTestCase("GetUniqueCheckTests/test_unique_fields_get_collected", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m := NewUniqueFieldsModel()
		checks, _ := orm.GetUniqueChecks(m)
		if !hasCheck(checks, UniqueFieldsModelMeta, "unique_charfield") {
			t.Fatalf("missing unique_charfield in %+v", checks)
		}
		if !hasCheck(checks, UniqueFieldsModelMeta, "unique_integerfield") {
			t.Fatalf("missing unique_integerfield in %+v", checks)
		}
		if hasCheck(checks, UniqueFieldsModelMeta, "non_unique_field") {
			t.Fatalf("unexpected non_unique_field in %+v", checks)
		}
	})

	suite.RunTestCase("GetUniqueCheckTests/test_unique_together_gets_picked_up_and_converted_to_tuple", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m := NewUniqueTogetherModel()
		checks, _ := orm.GetUniqueChecks(m)
		if !hasCheck(checks, UniqueTogetherModelMeta, "ifield", "cfield") {
			t.Fatalf("missing (ifield, cfield) in %+v", checks)
		}
		if !hasCheck(checks, UniqueTogetherModelMeta, "ifield", "efield") {
			t.Fatalf("missing (ifield, efield) in %+v", checks)
		}
	})

	suite.RunTestCase("GetUniqueCheckTests/test_unique_together_normalization", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		metaCopy := &orm.ModelMeta{
			AppLabel:   "validation",
			ModelName:  "utnorm",
			ObjectName: "UTNorm",
			DBTable:    "validation_utnorm",
			UniqueTogether: [][]string{
				{"cfield"},
			},
			LocalFields: []orm.Field{
				orm.NewAutoField("id", orm.WithPrimaryKey(), orm.WithAutoCreated()),
				orm.NewCharField("cfield", orm.WithMaxLength(20)),
			},
		}
		metaCopy.Normalize()
		if len(metaCopy.UniqueTogether) != 1 || len(metaCopy.UniqueTogether[0]) != 1 || metaCopy.UniqueTogether[0][0] != "cfield" {
			t.Fatalf("unexpected normalized UniqueTogether: %+v", metaCopy.UniqueTogether)
		}
	})

	suite.RunTestCase("GetUniqueCheckTests/test_primary_key_is_considered_unique", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m := NewCustomPKModel()
		checks, _ := orm.GetUniqueChecks(m)
		if !hasCheck(checks, CustomPKModelMeta, "my_pk_field") {
			t.Fatalf("expected primary key check in %+v", checks)
		}
	})

	suite.RunTestCase("GetUniqueCheckTests/test_unique_for_date_gets_picked_up", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m := NewUniqueForDateModel()
		_, dateChecks := orm.GetUniqueChecks(m)
		want := []orm.DateCheck{
			{Model: UniqueForDateModelMeta, Lookup: "date", Field: "count", DateField: "start_date"},
			{Model: UniqueForDateModelMeta, Lookup: "month", Field: "order", DateField: "end_date"},
			{Model: UniqueForDateModelMeta, Lookup: "year", Field: "name", DateField: "end_date"},
		}
		for _, w := range want {
			found := false
			for _, dc := range dateChecks {
				if dc == w {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("missing date check %+v in %+v", w, dateChecks)
			}
		}
	})

	suite.RunTestCase("GetUniqueCheckTests/test_unique_for_date_exclusion", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m := NewUniqueForDateModel()
		_, dateChecks := orm.GetUniqueChecks(m, "start_date", "name")
		if len(dateChecks) != 1 || dateChecks[0].Field != "order" {
			t.Fatalf("unexpected dateChecks after exclusion: %+v", dateChecks)
		}
	})

	suite.RunTestCase("GetUniqueCheckTests/test_func_unique_constraint_ignored", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m := NewUniqueFuncConstraintModel()
		checks, dateChecks := orm.GetUniqueChecks(m)
		if !hasCheck(checks, UniqueFuncConstraintModelMeta, "id") || len(checks) != 1 || len(dateChecks) != 0 {
			t.Fatalf("expected only id check and no date checks, got checks=%+v dateChecks=%+v", checks, dateChecks)
		}
	})

	// PerformUniqueChecksTest (7)
	suite.RunTestCase("PerformUniqueChecksTest/test_primary_key_unique_check_not_performed_when_adding_and_pk_not_specified", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m1 := NewAuthor()
		m1.Name = "A1"
		if err := m1.Save(ctx, db); err != nil {
			t.Fatalf("save m1: %v", err)
		}
		m2 := NewAuthor()
		m2.Name = "A2"
		if err := orm.ValidateUnique(ctx, db, m2); err != nil {
			t.Fatalf("expected no PK unique check when Adding and PK is 0: %v", err)
		}
	})

	suite.RunTestCase("PerformUniqueChecksTest/test_primary_key_unique_check_performed_when_adding_and_pk_specified", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m1 := NewCustomPKModel()
		m1.MyPkField = "pk1"
		if err := m1.Save(ctx, db); err != nil {
			t.Fatalf("save m1: %v", err)
		}
		m2 := NewCustomPKModel()
		m2.MyPkField = "pk1"
		err := orm.ValidateUnique(ctx, db, m2)
		assertValidationErrorDictKeys(t, err, "my_pk_field")
	})

	suite.RunTestCase("PerformUniqueChecksTest/test_primary_key_unique_check_not_performed_when_not_adding", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m1 := NewCustomPKModel()
		m1.MyPkField = "pk_edit"
		if err := m1.Save(ctx, db); err != nil {
			t.Fatalf("save m1: %v", err)
		}
		m1.State().Adding = false
		if err := orm.ValidateUnique(ctx, db, m1); err != nil {
			t.Fatalf("expected no PK unique error when Updating same PK: %v", err)
		}
	})

	suite.RunTestCase("PerformUniqueChecksTest/test_unique_db_default", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		m1 := NewUniqueFieldsModel()
		m1.UniqueCharfield = "u1"
		m1.NonUniqueField = 1
		m1.State().MarkFieldUnset("unique_integerfield")
		if err := m1.Save(ctx, db); err != nil {
			t.Fatalf("save m1: %v", err)
		}

		m2 := NewUniqueFieldsModel()
		m2.UniqueCharfield = "u2"
		m2.NonUniqueField = 2
		m2.State().MarkFieldUnset("unique_integerfield")
		err := orm.FullClean(ctx, db, m2)
		assertValidationErrorDictKeys(t, err, "unique_integerfield")
	})

	suite.RunTestCase("PerformUniqueChecksTest/test_unique_for_date", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		p1 := NewPost()
		p1.Title = "Hello"
		p1.Slug = "hello"
		p1.Subtitle = "Sub"
		p1.Posted = types.NewDate(2020, 5, 10)
		if err := p1.Save(ctx, db); err != nil {
			t.Fatalf("save p1: %v", err)
		}

		p2 := NewPost()
		p2.Title = "Hello"
		p2.Slug = "other"
		p2.Subtitle = "Other"
		p2.Posted = types.NewDate(2020, 5, 10)
		err := orm.FullClean(ctx, db, p2)
		assertValidationErrorDictKeys(t, err, "title")

		p3 := NewPost()
		p3.Title = "Diff"
		p3.Slug = "hello"
		p3.Subtitle = "Sub"
		p3.Posted = types.NewDate(2020, 5, 12)
		err3 := orm.FullClean(ctx, db, p3)
		assertValidationErrorDictKeys(t, err3, "slug", "subtitle")
	})

	suite.RunTestCase("PerformUniqueChecksTest/test_unique_for_date_with_nullable_date", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		f1 := NewFlexibleDatePost()
		f1.Title = "Flex"
		f1.Posted = types.None[types.Date]()
		if err := f1.Save(ctx, db); err != nil {
			t.Fatalf("save f1: %v", err)
		}
		f2 := NewFlexibleDatePost()
		f2.Title = "Flex"
		f2.Posted = types.None[types.Date]()
		if err := orm.FullClean(ctx, db, f2); err != nil {
			t.Fatalf("expected nullable date None to skip unique_for_date check, got %v", err)
		}
	})

	suite.RunTestCase("PerformUniqueChecksTest/test_unique_errors", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		u1 := NewUniqueErrorsModel()
		u1.Name = "dupname"
		u1.No = 77
		if err := u1.Save(ctx, db); err != nil {
			t.Fatalf("save u1: %v", err)
		}
		u2 := NewUniqueErrorsModel()
		u2.Name = "dupname"
		u2.No = 77
		err := orm.FullClean(ctx, db, u2)
		ve := assertValidationErrorDictKeys(t, err, "name", "no")
		md := ve.MessageDict()
		if md["name"][0] != "Custom unique name message." {
			t.Fatalf("unexpected custom unique name msg: %v", md["name"])
		}
		if md["no"][0] != "Custom unique number message." {
			t.Fatalf("unexpected custom unique no msg: %v", md["no"])
		}
	})

	// TestModelsWithValidators (3)
	suite.RunTestCase("TestModelsWithValidators/test_custom_validator_passes_for_correct_value", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.FWithCustomValidator = types.Some[int64](42)
		if err := orm.FullClean(ctx, db, mtv); err != nil {
			t.Fatalf("expected 42 to pass custom validator, got %v", err)
		}
	})

	suite.RunTestCase("TestModelsWithValidators/test_custom_validator_raises_error_for_incorrect_value", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.FWithCustomValidator = types.Some[int64](12)
		err := orm.FullClean(ctx, db, mtv)
		ve := assertValidationErrorDictKeys(t, err, "f_with_custom_validator")
		if ve.MessageDict()["f_with_custom_validator"][0] != "12 is not the answer to the universe" {
			t.Fatalf("unexpected validator error: %v", ve.MessageDict()["f_with_custom_validator"])
		}
	})

	suite.RunTestCase("TestModelsWithValidators/test_field_validators_can_be_any_iterable", func(t *testing.T, tc *ormtest.TestCase) {
		db := tc.DB()
		_ = db
		mtv := baseModelToValidate()
		mtv.FWithIterableOfValidators = types.Some[int64](12)
		err := orm.FullClean(ctx, db, mtv)
		assertValidationErrorDictKeys(t, err, "f_with_iterable_of_validators")
	})
}
