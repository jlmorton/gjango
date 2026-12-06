package migrations_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jlmorton/gjango/db/migrations"
)

type lineFeedReader struct {
	lines []string
	idx   int
}

func (r *lineFeedReader) ReadLine() (string, error) {
	if r.idx >= len(r.lines) {
		return "", io.EOF
	}
	line := r.lines[r.idx]
	r.idx++
	return line, nil
}

func (r *lineFeedReader) Read(p []byte) (int, error) {
	return 0, io.EOF
}

func TestQuestionerTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("QuestionerTests/"+name, fn)
	}

	run("test_ask_initial_with_disabled_migrations", func(t *testing.T) {
		q := migrations.NewMigrationQuestioner(nil, nil, false)
		q.InstalledApps = map[string]struct{}{"migrations": {}}
		q.MigrationModules = map[string]migrations.MigrationModuleSpec{
			"migrations": {Disabled: true},
		}
		if q.AskInitial("migrations") {
			t.Fatal("expected AskInitial('migrations') == false when migrations are disabled")
		}
	})

	run("test_ask_not_null_alteration", func(t *testing.T) {
		q := migrations.NewMigrationQuestioner(nil, nil, false)
		ok, val := q.AskNotNullAlteration("field_name", "model_name")
		if ok || val != nil {
			t.Fatalf("expected (false, nil), got (%v, %v)", ok, val)
		}
	})

	run("test_ask_not_null_alteration_not_provided", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: []string{"2"}}, &out)
		ok, val := q.AskNotNullAlteration("field_name", "model_name")
		if ok || !migrations.IsNotProvided(val) {
			t.Fatalf("expected (false, NotProvidedValue), got (%v, %#v)", ok, val)
		}
	})
}

func TestQuestionerHelperMethodsTests(t *testing.T) {
	run := func(name string, fn func(t *testing.T)) {
		t.Run("QuestionerHelperMethodsTests/"+name, fn)
	}

	run("test_questioner_default_timedelta", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: []string{"datetime.timedelta(days=1)"}}, &out)
		val, err := q.AskDefault("")
		if err != nil {
			t.Fatal(err)
		}
		td, ok := val.(migrations.TimedeltaValue)
		if !ok || td.Duration() != 24*time.Hour {
			t.Fatalf("expected TimedeltaValue(days=1), got %#v", val)
		}
	})

	run("test_questioner_default_no_user_entry", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: []string{""}}, &out)
		val, err := q.AskDefault("datetime.timedelta(days=1)")
		if err != nil {
			t.Fatal(err)
		}
		td, ok := val.(migrations.TimedeltaValue)
		if !ok || td.Duration() != 24*time.Hour {
			t.Fatalf("expected TimedeltaValue(days=1), got %#v", val)
		}
	})

	run("test_questioner_no_default_no_user_entry", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: []string{"", "exit"}}, &out)
		_, err := q.AskDefault("")
		var exitErr *migrations.QuestionerExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("expected QuestionerExitError, got %v", err)
		}
		if !strings.Contains(out.String(), "Please enter some code, or 'exit' (without quotes) to exit.") {
			t.Fatalf("missing prompt message in %q", out.String())
		}
	})

	run("test_questioner_no_default_syntax_error", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: []string{"bad code", "exit"}}, &out)
		_, err := q.AskDefault("")
		var exitErr *migrations.QuestionerExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("expected QuestionerExitError, got %v", err)
		}
		if !strings.Contains(out.String(), "SyntaxError: invalid syntax") {
			t.Fatalf("missing SyntaxError in %q", out.String())
		}
	})

	run("test_questioner_no_default_name_error", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: []string{"datetim", "exit"}}, &out)
		_, err := q.AskDefault("")
		var exitErr *migrations.QuestionerExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("expected QuestionerExitError, got %v", err)
		}
		if !strings.Contains(out.String(), "NameError: name 'datetim' is not defined") {
			t.Fatalf("missing NameError in %q", out.String())
		}
	})

	run("test_questioner_no_default_attribute_error", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: []string{"datetime.dat", "exit"}}, &out)
		_, err := q.AskDefault("")
		var exitErr *migrations.QuestionerExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("expected QuestionerExitError, got %v", err)
		}
		if !strings.Contains(out.String(), "AttributeError: module 'datetime' has no attribute 'dat'") {
			t.Fatalf("missing AttributeError in %q", out.String())
		}
	})

	run("test_questioner_no_default_keyboard_interrupt", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: nil}, &out)
		q.NextLineErr = errors.New("KeyboardInterrupt")
		_, err := q.AskDefault("")
		var exitErr *migrations.QuestionerExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("expected QuestionerExitError, got %v", err)
		}
		if !strings.Contains(out.String(), "Cancelled.\n") {
			t.Fatalf("missing Cancelled.\\n in %q", out.String())
		}
	})

	run("test_questioner_no_default_no_user_entry_boolean", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: []string{"", "n"}}, &out)
		val, err := q.BooleanInput("Proceed?", nil)
		if err != nil {
			t.Fatal(err)
		}
		if val {
			t.Fatal("expected false")
		}
	})

	run("test_questioner_default_no_user_entry_boolean", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: []string{""}}, &out)
		defTrue := true
		val, err := q.BooleanInput("Proceed?", &defTrue)
		if err != nil {
			t.Fatal(err)
		}
		if !val {
			t.Fatal("expected true")
		}
	})

	run("test_questioner_bad_user_choice", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: []string{"10", "garbage", "1"}}, &out)
		question := "Make a choice:"
		val, err := q.ChoiceInput(question, []string{"a", "b", "c"})
		if err != nil {
			t.Fatal(err)
		}
		expectedMsg := question + "\n 1) a\n 2) b\n 3) c\n"
		if !strings.Contains(out.String(), expectedMsg) {
			t.Fatalf("missing choices prompt in %q", out.String())
		}
		if val != 1 {
			t.Fatalf("expected 1, got %d", val)
		}
	})

	run("test_questioner_no_choice_keyboard_interrupt", func(t *testing.T) {
		var out bytes.Buffer
		q := migrations.NewInteractiveMigrationQuestioner(nil, &lineFeedReader{lines: nil}, &out)
		q.NextLineErr = errors.New("KeyboardInterrupt")
		question := "Make a choice:"
		_, err := q.ChoiceInput(question, []string{"a", "b", "c"})
		var exitErr *migrations.QuestionerExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("expected QuestionerExitError, got %v", err)
		}
		expectedMsg := question + "\n 1) a\n 2) b\n 3) c\nSelect an option: \nCancelled.\n"
		if !strings.Contains(out.String(), expectedMsg) {
			t.Fatalf("missing interrupt prompt %q in %q", expectedMsg, out.String())
		}
	})
}
