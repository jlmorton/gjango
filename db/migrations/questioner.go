package migrations

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// NotProvidedValue is the sentinel returned when a non-nullable alteration default
// is skipped (matching django.db.models.NOT_PROVIDED).
type NotProvidedValue struct{}

// IsNotProvided reports whether v is the NotProvidedValue sentinel.
func IsNotProvided(v any) bool {
	_, ok := v.(NotProvidedValue)
	return ok
}

// TimedeltaValue represents a Python datetime.timedelta literal entered interactively.
type TimedeltaValue struct {
	Days         int
	Seconds      int
	Microseconds int
}

// Duration returns the equivalent time.Duration.
func (t TimedeltaValue) Duration() time.Duration {
	return time.Duration(t.Days)*24*time.Hour +
		time.Duration(t.Seconds)*time.Second +
		time.Duration(t.Microseconds)*time.Microsecond
}

// QuestionerExitError indicates the user or non-interactive questioner aborted
// (matching sys.exit(code) in Django's MigrationQuestioner).
type QuestionerExitError struct {
	Code    int
	Message string
}

func (e *QuestionerExitError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("migration questioner exited with status %d", e.Code)
}

// MigrationQuestioner provides non-interactive answers for the autodetector,
// matching django.db.migrations.questioner.MigrationQuestioner.
type MigrationQuestioner struct {
	Defaults         map[string]bool
	SpecifiedApps    map[string]struct{}
	DryRun           bool
	InstalledApps    map[string]struct{}
	MigrationModules map[string]MigrationModuleSpec
	LastErr          error
}

// NewMigrationQuestioner constructs a MigrationQuestioner.
func NewMigrationQuestioner(defaults map[string]bool, specifiedApps []string, dryRun bool) *MigrationQuestioner {
	q := &MigrationQuestioner{
		Defaults:      make(map[string]bool, len(defaults)),
		SpecifiedApps: make(map[string]struct{}, len(specifiedApps)),
		DryRun:        dryRun,
	}
	for k, v := range defaults {
		q.Defaults[k] = v
	}
	for _, app := range specifiedApps {
		q.SpecifiedApps[app] = struct{}{}
	}
	return q
}

func (q *MigrationQuestioner) defaultBool(key string) bool {
	if q == nil || q.Defaults == nil {
		return false
	}
	return q.Defaults[key]
}

// AskInitial reports whether an initial migration should be created for appLabel.
func (q *MigrationQuestioner) AskInitial(appLabel string) bool {
	if q == nil {
		return false
	}
	if _, ok := q.SpecifiedApps[appLabel]; ok {
		return true
	}
	if q.InstalledApps != nil {
		if _, ok := q.InstalledApps[appLabel]; !ok {
			return q.defaultBool("ask_initial")
		}
	}
	if spec, ok := q.MigrationModules[appLabel]; ok {
		if spec.Disabled {
			return q.defaultBool("ask_initial")
		}
		if spec.NamespaceAmbiguous {
			return false
		}
		if spec.Dir != "" {
			entries, err := os.ReadDir(spec.Dir)
			if err != nil {
				return q.defaultBool("ask_initial")
			}
			for _, ent := range entries {
				name := ent.Name()
				if ent.IsDir() || name == "__init__.py" {
					continue
				}
				if strings.HasSuffix(name, ".py") || strings.HasSuffix(name, ".go") {
					return false
				}
			}
			return true
		}
		if len(spec.Migrations) > 0 {
			return false
		}
		if spec.ImportErr != "" {
			return q.defaultBool("ask_initial")
		}
		return true
	}
	return q.defaultBool("ask_initial")
}

// AskNotNullAddition returns (false, nil) in non-interactive base mode.
func (q *MigrationQuestioner) AskNotNullAddition(string, string) (bool, any) {
	return false, nil
}

// AskNotNullAlteration returns (false, nil) in non-interactive base mode.
func (q *MigrationQuestioner) AskNotNullAlteration(string, string) (bool, any) {
	return false, nil
}

// AskRename answers whether a field was renamed.
func (q *MigrationQuestioner) AskRename(string, string, string, *FieldState) bool {
	return q.defaultBool("ask_rename")
}

// AskRenameModel answers whether a model was renamed.
func (q *MigrationQuestioner) AskRenameModel(*ModelState, *ModelState) bool {
	return q.defaultBool("ask_rename_model")
}

// AskMerge answers whether divergent migration branches should be merged.
func (q *MigrationQuestioner) AskMerge(string) bool {
	return q.defaultBool("ask_merge")
}

// AskAutoNowAddAddition returns (false, nil) in non-interactive base mode.
func (q *MigrationQuestioner) AskAutoNowAddAddition(string, string) (bool, any) {
	return false, nil
}

// AskUniqueCallableDefaultAddition does nothing in non-interactive base mode.
func (q *MigrationQuestioner) AskUniqueCallableDefaultAddition(string, string) {}

// InteractiveMigrationQuestioner prompts the user via Input and PromptOutput,
// matching django.db.migrations.questioner.InteractiveMigrationQuestioner.
type InteractiveMigrationQuestioner struct {
	*MigrationQuestioner
	PromptOutput io.Writer
	Input        io.Reader
	scanner      *bufio.Scanner
	NextLineErr  error
}

// NewInteractiveMigrationQuestioner constructs an InteractiveMigrationQuestioner.
func NewInteractiveMigrationQuestioner(base *MigrationQuestioner, input io.Reader, output io.Writer) *InteractiveMigrationQuestioner {
	if base == nil {
		base = NewMigrationQuestioner(nil, nil, false)
	}
	if output == nil {
		output = os.Stdout
	}
	if input == nil {
		input = os.Stdin
	}
	return &InteractiveMigrationQuestioner{
		MigrationQuestioner: base,
		PromptOutput:        output,
		Input:               input,
	}
}

func (q *InteractiveMigrationQuestioner) writePrompt(msg string) {
	if q.PromptOutput != nil {
		_, _ = io.WriteString(q.PromptOutput, msg)
	}
}

func (q *InteractiveMigrationQuestioner) readLine() (string, error) {
	if q.NextLineErr != nil {
		err := q.NextLineErr
		q.NextLineErr = nil
		return "", err
	}
	if r, ok := q.Input.(interface{ ReadLine() (string, error) }); ok {
		return r.ReadLine()
	}
	if q.scanner == nil {
		q.scanner = bufio.NewScanner(q.Input)
	}
	if !q.scanner.Scan() {
		if err := q.scanner.Err(); err != nil {
			return "", err
		}
		return "", io.EOF
	}
	return q.scanner.Text(), nil
}

// BooleanInput prompts with question and reads y/n input (or returns defaultVal on blank input).
func (q *InteractiveMigrationQuestioner) BooleanInput(question string, defaultVal *bool) (bool, error) {
	q.writePrompt(question + " ")
	line, err := q.readLine()
	if err != nil {
		q.writePrompt("\nCancelled.\n")
		return false, &QuestionerExitError{Code: 1, Message: "Cancelled."}
	}
	result := strings.TrimSpace(line)
	if result == "" && defaultVal != nil {
		return *defaultVal, nil
	}
	for result == "" || (strings.ToLower(result[:1]) != "y" && strings.ToLower(result[:1]) != "n") {
		q.writePrompt("Please answer yes or no: ")
		line, err = q.readLine()
		if err != nil {
			q.writePrompt("\nCancelled.\n")
			return false, &QuestionerExitError{Code: 1, Message: "Cancelled."}
		}
		result = strings.TrimSpace(line)
	}
	return strings.ToLower(result[:1]) == "y", nil
}

// ChoiceInput displays numbered choices and returns the 1-based selected option.
func (q *InteractiveMigrationQuestioner) ChoiceInput(question string, choices []string) (int, error) {
	q.writePrompt(question + "\n")
	for i, c := range choices {
		q.writePrompt(fmt.Sprintf(" %d) %s\n", i+1, c))
	}
	q.writePrompt("Select an option: ")
	for {
		line, err := q.readLine()
		if err != nil {
			q.writePrompt("\nCancelled.\n")
			return 0, &QuestionerExitError{Code: 1, Message: "Cancelled."}
		}
		val, convErr := strconv.Atoi(strings.TrimSpace(line))
		if convErr == nil && val > 0 && val <= len(choices) {
			return val, nil
		}
		q.writePrompt("Please select a valid option: ")
	}
}

// AskDefault prompts for a one-off default expression and parses it into a Go value.
func (q *InteractiveMigrationQuestioner) AskDefault(defaultExpr string) (any, error) {
	q.writePrompt("Please enter the default value as valid Python.\n")
	if defaultExpr != "" {
		q.writePrompt(fmt.Sprintf("Accept the default '%s' by pressing 'Enter' or provide another value.\n", defaultExpr))
	}
	q.writePrompt("The datetime and django.utils.timezone modules are available, so it is possible to provide e.g. timezone.now as a value.\n")
	q.writePrompt("Type 'exit' to exit this prompt\n")

	for {
		if defaultExpr != "" {
			q.writePrompt(fmt.Sprintf("[default: %s] >>> ", defaultExpr))
		} else {
			q.writePrompt(">>> ")
		}
		line, err := q.readLine()
		if err != nil {
			q.writePrompt("\nCancelled.\n")
			return nil, &QuestionerExitError{Code: 1, Message: "Cancelled."}
		}
		code := strings.TrimSpace(line)
		if code == "" && defaultExpr != "" {
			code = defaultExpr
		}
		if code == "" {
			q.writePrompt("Please enter some code, or 'exit' (without quotes) to exit.\n")
			continue
		}
		if code == "exit" {
			return nil, &QuestionerExitError{Code: 1, Message: "exit"}
		}
		val, evalErr := evalDefaultExpr(code)
		if evalErr != nil {
			q.writePrompt(evalErr.Error() + "\n")
			continue
		}
		return val, nil
	}
}

func evalDefaultExpr(code string) (any, error) {
	if code == "timezone.now" || code == "timezone.now()" {
		return "timezone.now", nil
	}
	if strings.HasPrefix(code, "datetime.") {
		rest := strings.TrimPrefix(code, "datetime.")
		switch {
		case strings.HasPrefix(rest, "timedelta(") && strings.HasSuffix(rest, ")"):
			inner := strings.TrimSuffix(strings.TrimPrefix(rest, "timedelta("), ")")
			var td TimedeltaValue
			for _, part := range strings.Split(inner, ",") {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}
				kv := strings.SplitN(part, "=", 2)
				if len(kv) != 2 {
					return nil, errors.New("SyntaxError: invalid syntax")
				}
				n, err := strconv.Atoi(strings.TrimSpace(kv[1]))
				if err != nil {
					return nil, errors.New("ValueError: invalid timedelta argument")
				}
				switch strings.TrimSpace(kv[0]) {
				case "days":
					td.Days = n
				case "seconds":
					td.Seconds = n
				case "microseconds":
					td.Microseconds = n
				default:
					return nil, fmt.Errorf("TypeError: %q is an invalid keyword argument", strings.TrimSpace(kv[0]))
				}
			}
			return td, nil
		case strings.HasPrefix(rest, "date(") && strings.HasSuffix(rest, ")"):
			return code, nil
		case strings.HasPrefix(rest, "datetime(") && strings.HasSuffix(rest, ")"):
			return code, nil
		default:
			attr := strings.SplitN(rest, "(", 2)[0]
			return nil, fmt.Errorf("AttributeError: module 'datetime' has no attribute '%s'", attr)
		}
	}
	if (strings.HasPrefix(code, "'") && strings.HasSuffix(code, "'") && len(code) >= 2) ||
		(strings.HasPrefix(code, `"`) && strings.HasSuffix(code, `"`) && len(code) >= 2) {
		return code[1 : len(code)-1], nil
	}
	if code == "True" || code == "true" {
		return true, nil
	}
	if code == "False" || code == "false" {
		return false, nil
	}
	if code == "None" {
		return nil, nil
	}
	if n, err := strconv.Atoi(code); err == nil {
		return n, nil
	}
	if f, err := strconv.ParseFloat(code, 64); err == nil {
		return f, nil
	}
	if strings.ContainsAny(code, " \t") {
		return nil, errors.New("SyntaxError: invalid syntax")
	}
	return nil, fmt.Errorf("NameError: name '%s' is not defined", code)
}

func (q *InteractiveMigrationQuestioner) AskNotNullAdditionE(fieldName, modelName string) (bool, any, error) {
	if q.DryRun {
		return false, nil, nil
	}
	choice, err := q.ChoiceInput(
		fmt.Sprintf(
			"It is impossible to add a non-nullable field '%s' to %s without specifying a default. This is because the database needs something to populate existing rows.\nPlease select a fix:",
			fieldName, modelName,
		),
		[]string{
			"Provide a one-off default now (will be set on all existing rows with a null value for this column)",
			"Quit and manually define a default value in models.py.",
		},
	)
	if err != nil {
		return false, nil, err
	}
	if choice == 2 {
		return false, nil, &QuestionerExitError{Code: 3}
	}
	val, err := q.AskDefault("")
	if err != nil {
		return false, nil, err
	}
	return true, val, nil
}

func (q *InteractiveMigrationQuestioner) AskNotNullAddition(fieldName, modelName string) (bool, any) {
	ok, val, err := q.AskNotNullAdditionE(fieldName, modelName)
	if err != nil {
		q.LastErr = err
		return false, nil
	}
	return ok, val
}

func (q *InteractiveMigrationQuestioner) AskNotNullAlterationE(fieldName, modelName string) (bool, any, error) {
	if q.DryRun {
		return false, nil, nil
	}
	choice, err := q.ChoiceInput(
		fmt.Sprintf(
			"It is impossible to change a nullable field '%s' on %s to non-nullable without providing a default. This is because the database needs something to populate existing rows.\nPlease select a fix:",
			fieldName, modelName,
		),
		[]string{
			"Provide a one-off default now (will be set on all existing rows with a null value for this column)",
			"Ignore for now. Existing rows that contain NULL values will have to be handled manually, for example with a RunPython or RunSQL operation.",
			"Quit and manually define a default value in models.py.",
		},
	)
	if err != nil {
		return false, nil, err
	}
	if choice == 2 {
		return false, NotProvidedValue{}, nil
	}
	if choice == 3 {
		return false, nil, &QuestionerExitError{Code: 3}
	}
	val, err := q.AskDefault("")
	if err != nil {
		return false, nil, err
	}
	return true, val, nil
}

func (q *InteractiveMigrationQuestioner) AskNotNullAlteration(fieldName, modelName string) (bool, any) {
	ok, val, err := q.AskNotNullAlterationE(fieldName, modelName)
	if err != nil {
		q.LastErr = err
		return false, nil
	}
	return ok, val
}

func (q *InteractiveMigrationQuestioner) AskRename(modelName, oldName, newName string, field *FieldState) bool {
	typeName := "Field"
	if field != nil && field.Type != "" {
		typeName = field.Type
	}
	f := false
	res, err := q.BooleanInput(
		fmt.Sprintf("Was %s.%s renamed to %s.%s (a %s)? [y/N]", modelName, oldName, modelName, newName, typeName),
		&f,
	)
	if err != nil {
		q.LastErr = err
		return false
	}
	return res
}

func (q *InteractiveMigrationQuestioner) AskRenameModel(oldMS, newMS *ModelState) bool {
	f := false
	res, err := q.BooleanInput(
		fmt.Sprintf("Was the model %s.%s renamed to %s? [y/N]", oldMS.AppLabel, oldMS.Name, newMS.Name),
		&f,
	)
	if err != nil {
		q.LastErr = err
		return false
	}
	return res
}

func (q *InteractiveMigrationQuestioner) AskMerge(appLabel string) bool {
	f := false
	res, err := q.BooleanInput(
		"\nMerging will only work if the operations printed above do not conflict\n"+
			"with each other (working on different fields or models)\n"+
			"Should these migration branches be merged? [y/N]",
		&f,
	)
	if err != nil {
		q.LastErr = err
		return false
	}
	return res
}

func (q *InteractiveMigrationQuestioner) AskAutoNowAddAdditionE(fieldName, modelName string) (bool, any, error) {
	if q.DryRun {
		return false, nil, nil
	}
	choice, err := q.ChoiceInput(
		fmt.Sprintf(
			"It is impossible to add the field '%s' with 'auto_now_add=True' to %s without providing a default. This is because the database needs something to populate existing rows.",
			fieldName, modelName,
		),
		[]string{
			"Provide a one-off default now which will be set on all existing rows",
			"Quit and manually define a default value in models.py.",
		},
	)
	if err != nil {
		return false, nil, err
	}
	if choice == 2 {
		return false, nil, &QuestionerExitError{Code: 3}
	}
	val, err := q.AskDefault("timezone.now")
	if err != nil {
		return false, nil, err
	}
	return true, val, nil
}

func (q *InteractiveMigrationQuestioner) AskAutoNowAddAddition(fieldName, modelName string) (bool, any) {
	ok, val, err := q.AskAutoNowAddAdditionE(fieldName, modelName)
	if err != nil {
		q.LastErr = err
		return false, nil
	}
	return ok, val
}

func (q *InteractiveMigrationQuestioner) AskUniqueCallableDefaultAddition(fieldName, modelName string) {
	if q.DryRun {
		return
	}
	choice, err := q.ChoiceInput(
		fmt.Sprintf(
			"Callable default on unique field %s.%s will not generate unique values upon migrating.\nPlease choose how to proceed:",
			modelName, fieldName,
		),
		[]string{
			"Continue making this migration as the first step in writing a manual migration to generate unique values described here: https://docs.djangoproject.com/en/5.2/howto/writing-migrations/#migrations-that-add-unique-fields.",
			"Quit and edit field options in models.py.",
		},
	)
	if err != nil {
		q.LastErr = err
		return
	}
	if choice == 2 {
		q.LastErr = &QuestionerExitError{Code: 3}
	}
}

// NonInteractiveMigrationQuestioner aborts on prompts requiring defaults (matching
// django.db.migrations.questioner.NonInteractiveMigrationQuestioner).
type NonInteractiveMigrationQuestioner struct {
	*MigrationQuestioner
	Verbosity int
	Log       func(string)
}

// NewNonInteractiveMigrationQuestioner constructs a NonInteractiveMigrationQuestioner.
func NewNonInteractiveMigrationQuestioner(base *MigrationQuestioner, verbosity int, logFn func(string)) *NonInteractiveMigrationQuestioner {
	if base == nil {
		base = NewMigrationQuestioner(nil, nil, false)
	}
	return &NonInteractiveMigrationQuestioner{
		MigrationQuestioner: base,
		Verbosity:           verbosity,
		Log:                 logFn,
	}
}

func (q *NonInteractiveMigrationQuestioner) logLack(fieldName, modelName, reason string) {
	if q.Verbosity > 0 && q.Log != nil {
		q.Log(fmt.Sprintf("Field '%s' on model '%s' not migrated: %s.", fieldName, modelName, reason))
	}
}

func (q *NonInteractiveMigrationQuestioner) AskNotNullAddition(fieldName, modelName string) (bool, any) {
	q.logLack(fieldName, modelName, "it is impossible to add a non-nullable field without specifying a default")
	q.LastErr = &QuestionerExitError{Code: 3, Message: fmt.Sprintf("Field '%s' on model '%s' requires a default in non-interactive mode.", fieldName, modelName)}
	return false, nil
}

func (q *NonInteractiveMigrationQuestioner) AskNotNullAlteration(fieldName, modelName string) (bool, any) {
	if q.Log != nil {
		q.Log(fmt.Sprintf("Field '%s' on model '%s' given a default of NOT PROVIDED and must be corrected.", fieldName, modelName))
	}
	return false, NotProvidedValue{}
}

func (q *NonInteractiveMigrationQuestioner) AskAutoNowAddAddition(fieldName, modelName string) (bool, any) {
	q.logLack(fieldName, modelName, "it is impossible to add a field with 'auto_now_add=True' without specifying a default")
	q.LastErr = &QuestionerExitError{Code: 3, Message: fmt.Sprintf("Field '%s' on model '%s' requires a default in non-interactive mode.", fieldName, modelName)}
	return false, nil
}
