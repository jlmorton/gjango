// Package dbshell implements Django 5.2-compatible database client shell
// command-line argument and environment construction for SQLite3, PostgreSQL,
// MySQL, and Oracle.
package dbshell

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/jlmorton/gjango/db/dberr"
)

// ErrCommandError indicates a management command failure (matching Django's CommandError).
var ErrCommandError = errors.New("command error")

// ErrKeyError indicates a missing required key in settings (matching Python's KeyError).
var ErrKeyError = errors.New("key error")

// CommandRunner executes a command with the given argv and optional extra environment variables.
// When extraEnv is empty/nil, the child process inherits the parent environment directly.
type CommandRunner func(args []string, extraEnv map[string]string) error

// Client represents a backend-specific database shell launcher.
type Client interface {
	ExecutableName() string
	SettingsToCmdArgsEnv(settings map[string]any, parameters []string) ([]string, map[string]string, error)
	RunShell(parameters []string) error
}

// DefaultRunner executes args using os/exec, inheriting stdin/stdout/stderr.
func DefaultRunner(args []string, extraEnv map[string]string) error {
	if len(args) == 0 {
		return fmt.Errorf("%w: empty command", ErrCommandError)
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if len(extraEnv) > 0 {
		env := os.Environ()
		for k, v := range extraEnv {
			env = append(env, k+"="+v)
		}
		cmd.Env = env
	}
	return cmd.Run()
}

// RunShellWith handles common execution, error formatting (missing executable,
// non-zero exit code), and optional environment merging.
func RunShellWith(execName string, settings map[string]any, parameters []string, fn func(map[string]any, []string) ([]string, map[string]string, error), runner CommandRunner) error {
	if runner == nil {
		runner = DefaultRunner
	}
	args, env, err := fn(settings, parameters)
	if err != nil {
		return err
	}
	if len(env) == 0 {
		env = nil
	}
	if err := runner(args, env); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: You appear not to have the '%s' program installed or on your path.", ErrCommandError, execName)
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("%w: \"%s\" returned non-zero exit status %d.", ErrCommandError, strings.Join(args, " "), exitErr.ExitCode())
		}
		if strings.Contains(err.Error(), "returned non-zero exit status") {
			return fmt.Errorf("%w: %s", ErrCommandError, err.Error())
		}
		return fmt.Errorf("%w: %v", ErrCommandError, err)
	}
	return nil
}

// BaseClient mirrors django.db.backends.base.client.BaseDatabaseClient.
type BaseClient struct {
	ExecName     string
	SettingsDict map[string]any
	Runner       CommandRunner
	ArgsEnvFn    func(settings map[string]any, parameters []string) ([]string, map[string]string, error)
}

// ExecutableName returns the executable name for this client.
func (c *BaseClient) ExecutableName() string {
	return c.ExecName
}

// SettingsToCmdArgsEnv returns NotImplementedError unless overridden via ArgsEnvFn.
func (c *BaseClient) SettingsToCmdArgsEnv(settings map[string]any, parameters []string) ([]string, map[string]string, error) {
	if c.ArgsEnvFn != nil {
		return c.ArgsEnvFn(settings, parameters)
	}
	return nil, nil, dberr.NewNotSupportedError(
		"subclasses of BaseDatabaseClient must provide a settings_to_cmd_args_env() method or override a runshell().",
		nil,
	)
}

// RunShell executes the database client shell.
func (c *BaseClient) RunShell(parameters []string) error {
	fn := c.SettingsToCmdArgsEnv
	return RunShellWith(c.ExecName, c.SettingsDict, parameters, fn, c.Runner)
}

// PathValue represents a filesystem path setting (equivalent to Python's pathlib.Path).
type PathValue string

// String returns the cleaned path string.
func (p PathValue) String() string {
	return filepath.Clean(string(p))
}

func settingString(m map[string]any, key string) (string, bool) {
	if m == nil {
		return "", false
	}
	val, ok := m[key]
	if !ok || val == nil {
		return "", false
	}
	switch v := val.(type) {
	case string:
		return v, v != ""
	case PathValue:
		s := v.String()
		return s, s != ""
	case fmt.Stringer:
		s := v.String()
		return s, s != ""
	default:
		s := fmt.Sprint(v)
		return s, s != ""
	}
}

func settingMap(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	sub, _ := m[key].(map[string]any)
	return sub
}

// --- SQLite3 ---

// SQLiteClient implements Django's django.db.backends.sqlite3.client.DatabaseClient.
type SQLiteClient struct {
	SettingsDict map[string]any
	Runner       CommandRunner
}

// ExecutableName returns "sqlite3".
func (*SQLiteClient) ExecutableName() string { return "sqlite3" }

// SettingsToCmdArgsEnv builds the sqlite3 command arguments and nil environment.
func (*SQLiteClient) SettingsToCmdArgsEnv(settings map[string]any, parameters []string) ([]string, map[string]string, error) {
	name, ok := settingString(settings, "NAME")
	if !ok {
		if raw, exists := settings["NAME"]; exists && raw != nil {
			name = fmt.Sprint(raw)
		}
	}
	args := make([]string, 0, 2+len(parameters))
	args = append(args, "sqlite3", name)
	args = append(args, parameters...)
	return args, nil, nil
}

// RunShell executes the sqlite3 shell.
func (c *SQLiteClient) RunShell(parameters []string) error {
	return RunShellWith(c.ExecutableName(), c.SettingsDict, parameters, c.SettingsToCmdArgsEnv, c.Runner)
}

// --- PostgreSQL ---

// PostgresClient implements Django's django.db.backends.postgresql.client.DatabaseClient.
type PostgresClient struct {
	SettingsDict map[string]any
	Runner       CommandRunner
}

// ExecutableName returns "psql".
func (*PostgresClient) ExecutableName() string { return "psql" }

// SettingsToCmdArgsEnv builds psql CLI arguments and PG* environment variables.
func (*PostgresClient) SettingsToCmdArgsEnv(settings map[string]any, parameters []string) ([]string, map[string]string, error) {
	args := []string{"psql"}
	options := settingMap(settings, "OPTIONS")

	host, _ := settingString(settings, "HOST")
	port, _ := settingString(settings, "PORT")
	dbname, _ := settingString(settings, "NAME")
	user, _ := settingString(settings, "USER")
	passwd, _ := settingString(settings, "PASSWORD")

	passfile, _ := settingString(options, "passfile")
	service, _ := settingString(options, "service")
	sslmode, _ := settingString(options, "sslmode")
	sslrootcert, _ := settingString(options, "sslrootcert")
	sslcert, _ := settingString(options, "sslcert")
	sslkey, _ := settingString(options, "sslkey")

	if dbname == "" && service == "" {
		dbname = "postgres"
	}
	if user != "" {
		args = append(args, "-U", user)
	}
	if host != "" {
		args = append(args, "-h", host)
	}
	if port != "" {
		args = append(args, "-p", port)
	}
	args = append(args, parameters...)
	if dbname != "" {
		args = append(args, dbname)
	}

	env := make(map[string]string)
	if passwd != "" {
		env["PGPASSWORD"] = passwd
	}
	if service != "" {
		env["PGSERVICE"] = service
	}
	if sslmode != "" {
		env["PGSSLMODE"] = sslmode
	}
	if sslrootcert != "" {
		env["PGSSLROOTCERT"] = sslrootcert
	}
	if sslcert != "" {
		env["PGSSLCERT"] = sslcert
	}
	if sslkey != "" {
		env["PGSSLKEY"] = sslkey
	}
	if passfile != "" {
		env["PGPASSFILE"] = passfile
	}
	if len(env) == 0 {
		env = nil
	}
	return args, env, nil
}

// RunShell executes psql while ignoring SIGINT in the parent process so psql handles query cancellation.
func (c *PostgresClient) RunShell(parameters []string) error {
	return runWithIgnoredSIGINT(func() error {
		return RunShellWith(c.ExecutableName(), c.SettingsDict, parameters, c.SettingsToCmdArgsEnv, c.Runner)
	})
}

func runWithIgnoredSIGINT(fn func() error) error {
	wasIgnored := signal.Ignored(syscall.SIGINT)
	signal.Ignore(syscall.SIGINT)
	defer func() {
		if !wasIgnored {
			// Register and immediately stop a Notify channel to restore default
			// SIGINT disposition after signal.Ignore.
			ch := make(chan os.Signal, 1)
			signal.Notify(ch, syscall.SIGINT)
			signal.Stop(ch)
		}
	}()
	return fn()
}

// --- MySQL ---

// MySQLClient implements Django's django.db.backends.mysql.client.DatabaseClient.
type MySQLClient struct {
	SettingsDict map[string]any
	Runner       CommandRunner
}

// ExecutableName returns "mysql".
func (*MySQLClient) ExecutableName() string { return "mysql" }

// SettingsToCmdArgsEnv builds mysql CLI arguments and MYSQL_PWD environment variable.
func (*MySQLClient) SettingsToCmdArgsEnv(settings map[string]any, parameters []string) ([]string, map[string]string, error) {
	for _, reqKey := range []string{"OPTIONS", "NAME", "USER", "PASSWORD", "HOST", "PORT"} {
		if _, ok := settings[reqKey]; !ok {
			return nil, nil, fmt.Errorf("%w: %q", ErrKeyError, reqKey)
		}
	}

	options := settingMap(settings, "OPTIONS")
	pick := func(optKeys []string, settingKey string) string {
		for _, ok := range optKeys {
			if v, exists := settingString(options, ok); exists {
				return v
			}
		}
		v, _ := settingString(settings, settingKey)
		return v
	}

	database := pick([]string{"database", "db"}, "NAME")
	user := pick([]string{"user"}, "USER")
	password := pick([]string{"password", "passwd"}, "PASSWORD")
	host := pick([]string{"host"}, "HOST")
	port := pick([]string{"port"}, "PORT")

	sslMap := settingMap(options, "ssl")
	serverCA, _ := settingString(sslMap, "ca")
	clientCert, _ := settingString(sslMap, "cert")
	clientKey, _ := settingString(sslMap, "key")
	defaultsFile, _ := settingString(options, "read_default_file")
	charset, _ := settingString(options, "charset")

	args := []string{"mysql"}
	var env map[string]string

	if defaultsFile != "" {
		args = append(args, "--defaults-file="+defaultsFile)
	}
	if user != "" {
		args = append(args, "--user="+user)
	}
	if password != "" {
		env = map[string]string{"MYSQL_PWD": password}
	}
	if host != "" {
		if strings.Contains(host, "/") {
			args = append(args, "--socket="+host)
		} else {
			args = append(args, "--host="+host)
		}
	}
	if port != "" {
		args = append(args, "--port="+port)
	}
	if serverCA != "" {
		args = append(args, "--ssl-ca="+serverCA)
	}
	if clientCert != "" {
		args = append(args, "--ssl-cert="+clientCert)
	}
	if clientKey != "" {
		args = append(args, "--ssl-key="+clientKey)
	}
	if charset != "" {
		args = append(args, "--default-character-set="+charset)
	}
	if database != "" {
		args = append(args, database)
	}
	args = append(args, parameters...)
	return args, env, nil
}

// RunShell executes mysql while ignoring SIGINT in the parent process.
func (c *MySQLClient) RunShell(parameters []string) error {
	return runWithIgnoredSIGINT(func() error {
		return RunShellWith(c.ExecutableName(), c.SettingsDict, parameters, c.SettingsToCmdArgsEnv, c.Runner)
	})
}

// --- Oracle ---

// OracleClient implements Django's django.db.backends.oracle.client.DatabaseClient.
type OracleClient struct {
	SettingsDict map[string]any
	Runner       CommandRunner
	LookPath     func(file string) (string, error)
}

// ExecutableName returns "sqlplus".
func (*OracleClient) ExecutableName() string { return "sqlplus" }

// OracleDSN builds the Oracle DSN string from settings, matching Django's oracle/utils.py dsn().
func OracleDSN(settings map[string]any) string {
	port, _ := settingString(settings, "PORT")
	name, _ := settingString(settings, "NAME")
	if port != "" {
		host, _ := settingString(settings, "HOST")
		host = strings.TrimSpace(host)
		if host == "" {
			host = "localhost"
		}
		return fmt.Sprintf("(DESCRIPTION=(ADDRESS=(PROTOCOL=TCP)(HOST=%s)(PORT=%s))(CONNECT_DATA=(SID=%s)))", host, port, name)
	}
	return name
}

// ConnectString returns the sqlplus connect string `<user>/"<password>"@<dsn>`.
func OracleConnectString(settings map[string]any) string {
	user, _ := settingString(settings, "USER")
	password, _ := settingString(settings, "PASSWORD")
	return fmt.Sprintf(`%s/"%s"@%s`, user, password, OracleDSN(settings))
}

// SettingsToCmdArgsEnv builds sqlplus CLI arguments (optionally wrapped with rlwrap).
func (c *OracleClient) SettingsToCmdArgsEnv(settings map[string]any, parameters []string) ([]string, map[string]string, error) {
	args := []string{"sqlplus", "-L", OracleConnectString(settings)}
	lookPath := c.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if wrapperPath, err := lookPath("rlwrap"); err == nil && wrapperPath != "" {
		args = append([]string{wrapperPath}, args...)
	}
	args = append(args, parameters...)
	return args, nil, nil
}

// RunShell executes sqlplus.
func (c *OracleClient) RunShell(parameters []string) error {
	return RunShellWith(c.ExecutableName(), c.SettingsDict, parameters, c.SettingsToCmdArgsEnv, c.Runner)
}
