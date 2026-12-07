package dbshell_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/jlmorton/gjango/db/dbshell"
	"github.com/jlmorton/gjango/ormtest"
)

func TestDbshellCommandTestCase(t *testing.T) {
	t.Run("DbshellCommandTestCase/test_command_missing", func(t *testing.T) {
		suite := ormtest.NewSuite(t, ormtest.Config{})
		vendor := suite.DB().Backend().Vendor()
		var client dbshell.Client
		switch vendor {
		case "postgresql":
			client = &dbshell.PostgresClient{
				SettingsDict: map[string]any{"NAME": "dbname"},
				Runner: func([]string, map[string]string) error {
					return exec.ErrNotFound
				},
			}
		case "mysql":
			client = &dbshell.MySQLClient{
				SettingsDict: map[string]any{"NAME": "dbname", "USER": nil, "PASSWORD": nil, "HOST": nil, "PORT": nil, "OPTIONS": map[string]any{}},
				Runner: func([]string, map[string]string) error {
					return exec.ErrNotFound
				},
			}
		default:
			client = &dbshell.SQLiteClient{
				SettingsDict: map[string]any{"NAME": ":memory:"},
				Runner: func([]string, map[string]string) error {
					return exec.ErrNotFound
				},
			}
		}
		wantMsg := fmt.Sprintf("You appear not to have the '%s' program installed or on your path.", client.ExecutableName())
		err := client.RunShell(nil)
		if !errors.Is(err, dbshell.ErrCommandError) || !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("got err=%v, want CommandError containing %q", err, wantMsg)
		}
	})
}

func TestSqliteDbshellCommandTestCase(t *testing.T) {
	client := &dbshell.SQLiteClient{}
	runArgsEnv := func(settings map[string]any, params []string) ([]string, map[string]string) {
		args, env, err := client.SettingsToCmdArgsEnv(settings, params)
		ormtest.AssertNoError(t, err)
		return args, env
	}

	t.Run("SqliteDbshellCommandTestCase/test_path_name", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{"NAME": dbshell.PathValue("test.db.sqlite3")}, nil)
		wantArgs := []string{"sqlite3", "test.db.sqlite3"}
		if !reflect.DeepEqual(args, wantArgs) || env != nil {
			t.Fatalf("got (%v, %v), want (%v, nil)", args, env, wantArgs)
		}
	})

	t.Run("SqliteDbshellCommandTestCase/test_parameters", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{"NAME": "test.db.sqlite3"}, []string{"-help"})
		wantArgs := []string{"sqlite3", "test.db.sqlite3", "-help"}
		if !reflect.DeepEqual(args, wantArgs) || env != nil {
			t.Fatalf("got (%v, %v), want (%v, nil)", args, env, wantArgs)
		}
	})

	t.Run("SqliteDbshellCommandTestCase/test_non_zero_exit_status_when_path_to_db_is_path", func(t *testing.T) {
		settings := map[string]any{
			"ENGINE": "django.db.backends.sqlite3",
			"NAME":   dbshell.PathValue("test.db.sqlite3"),
		}
		c := &dbshell.SQLiteClient{
			SettingsDict: settings,
			Runner: func(args []string, _ map[string]string) error {
				return fmt.Errorf("%q returned non-zero exit status 1.", strings.Join(args, " "))
			},
		}
		err := c.RunShell(nil)
		wantMsg := `"sqlite3 test.db.sqlite3" returned non-zero exit status 1.`
		if !errors.Is(err, dbshell.ErrCommandError) || !strings.Contains(err.Error(), wantMsg) {
			t.Fatalf("got err=%v, want %q", err, wantMsg)
		}
	})
}

func TestPostgreSqlDbshellCommandTestCase(t *testing.T) {
	client := &dbshell.PostgresClient{}
	runArgsEnv := func(settings map[string]any, params []string) ([]string, map[string]string) {
		if _, ok := settings["OPTIONS"]; !ok {
			settings["OPTIONS"] = map[string]any{}
		}
		args, env, err := client.SettingsToCmdArgsEnv(settings, params)
		ormtest.AssertNoError(t, err)
		return args, env
	}

	t.Run("PostgreSqlDbshellCommandTestCase/test_basic", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME":     "dbname",
			"USER":     "someuser",
			"PASSWORD": "somepassword",
			"HOST":     "somehost",
			"PORT":     "444",
		}, nil)
		wantArgs := []string{"psql", "-U", "someuser", "-h", "somehost", "-p", "444", "dbname"}
		wantEnv := map[string]string{"PGPASSWORD": "somepassword"}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}
	})

	t.Run("PostgreSqlDbshellCommandTestCase/test_nopass", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME": "dbname",
			"USER": "someuser",
			"HOST": "somehost",
			"PORT": "444",
		}, nil)
		wantArgs := []string{"psql", "-U", "someuser", "-h", "somehost", "-p", "444", "dbname"}
		if !reflect.DeepEqual(args, wantArgs) || env != nil {
			t.Fatalf("got (%v, %v), want (%v, nil)", args, env, wantArgs)
		}
	})

	t.Run("PostgreSqlDbshellCommandTestCase/test_ssl_certificate", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME": "dbname",
			"USER": "someuser",
			"HOST": "somehost",
			"PORT": "444",
			"OPTIONS": map[string]any{
				"sslmode":     "verify-ca",
				"sslrootcert": "root.crt",
				"sslcert":     "client.crt",
				"sslkey":      "client.key",
			},
		}, nil)
		wantArgs := []string{"psql", "-U", "someuser", "-h", "somehost", "-p", "444", "dbname"}
		wantEnv := map[string]string{
			"PGSSLCERT":     "client.crt",
			"PGSSLKEY":      "client.key",
			"PGSSLMODE":     "verify-ca",
			"PGSSLROOTCERT": "root.crt",
		}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}
	})

	t.Run("PostgreSqlDbshellCommandTestCase/test_service", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"OPTIONS": map[string]any{"service": "django_test"},
		}, nil)
		wantArgs := []string{"psql"}
		wantEnv := map[string]string{"PGSERVICE": "django_test"}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}
	})

	t.Run("PostgreSqlDbshellCommandTestCase/test_passfile", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME": "dbname",
			"USER": "someuser",
			"HOST": "somehost",
			"PORT": "444",
			"OPTIONS": map[string]any{
				"passfile": "~/.custompgpass",
			},
		}, nil)
		wantArgs := []string{"psql", "-U", "someuser", "-h", "somehost", "-p", "444", "dbname"}
		wantEnv := map[string]string{"PGPASSFILE": "~/.custompgpass"}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}

		args2, env2 := runArgsEnv(map[string]any{
			"OPTIONS": map[string]any{
				"service":  "django_test",
				"passfile": "~/.custompgpass",
			},
		}, nil)
		wantArgs2 := []string{"psql"}
		wantEnv2 := map[string]string{"PGSERVICE": "django_test", "PGPASSFILE": "~/.custompgpass"}
		if !reflect.DeepEqual(args2, wantArgs2) || !reflect.DeepEqual(env2, wantEnv2) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args2, env2, wantArgs2, wantEnv2)
		}
	})

	t.Run("PostgreSqlDbshellCommandTestCase/test_column", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME":     "dbname",
			"USER":     "some:user",
			"PASSWORD": "some:password",
			"HOST":     "::1",
			"PORT":     "444",
		}, nil)
		wantArgs := []string{"psql", "-U", "some:user", "-h", "::1", "-p", "444", "dbname"}
		wantEnv := map[string]string{"PGPASSWORD": "some:password"}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}
	})

	t.Run("PostgreSqlDbshellCommandTestCase/test_accent", func(t *testing.T) {
		username := "rôle"
		password := "sésame"
		args, env := runArgsEnv(map[string]any{
			"NAME":     "dbname",
			"USER":     username,
			"PASSWORD": password,
			"HOST":     "somehost",
			"PORT":     "444",
		}, nil)
		wantArgs := []string{"psql", "-U", username, "-h", "somehost", "-p", "444", "dbname"}
		wantEnv := map[string]string{"PGPASSWORD": password}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}
	})

	t.Run("PostgreSqlDbshellCommandTestCase/test_parameters", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{"NAME": "dbname"}, []string{"--help"})
		wantArgs := []string{"psql", "--help", "dbname"}
		if !reflect.DeepEqual(args, wantArgs) || env != nil {
			t.Fatalf("got (%v, %v), want (%v, nil)", args, env, wantArgs)
		}
	})

	t.Run("PostgreSqlDbshellCommandTestCase/test_sigint_handler", func(t *testing.T) {
		if signal.Ignored(syscall.SIGINT) {
			t.Fatal("SIGINT should not be ignored initially")
		}
		var ignoredDuringRun bool
		c := &dbshell.PostgresClient{
			SettingsDict: map[string]any{"NAME": "dbname"},
			Runner: func([]string, map[string]string) error {
				ignoredDuringRun = signal.Ignored(syscall.SIGINT)
				return nil
			},
		}
		ormtest.AssertNoError(t, c.RunShell(nil))
		if !ignoredDuringRun {
			t.Fatal("expected SIGINT to be ignored while psql runs")
		}
		if signal.Ignored(syscall.SIGINT) {
			t.Fatal("expected SIGINT handler to be restored after psql exits")
		}
	})

	t.Run("PostgreSqlDbshellCommandTestCase/test_crash_password_does_not_leak", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{"PASSWORD": "somepassword"}, nil)
		c := &dbshell.PostgresClient{
			SettingsDict: map[string]any{"PASSWORD": "somepassword"},
			Runner: func(runArgs []string, runEnv map[string]string) error {
				cmd := exec.Command("sh", "-c", "exit 1", "--")
				cmd.Args = append([]string{"sh", "-c", "exit 1"}, runArgs[1:]...)
				merged := os.Environ()
				for k, v := range runEnv {
					merged = append(merged, k+"="+v)
				}
				cmd.Env = merged
				return cmd.Run()
			},
		}
		_ = args
		_ = env
		err := c.RunShell(nil)
		if err == nil {
			t.Fatal("expected error from failing client")
		}
		if strings.Contains(err.Error(), "somepassword") {
			t.Fatalf("password leaked in error message: %v", err)
		}
	})
}

func TestMySqlDbshellCommandTestCase(t *testing.T) {
	client := &dbshell.MySQLClient{}
	runArgsEnv := func(settings map[string]any, params []string) ([]string, map[string]string) {
		args, env, err := client.SettingsToCmdArgsEnv(settings, params)
		ormtest.AssertNoError(t, err)
		return args, env
	}

	t.Run("MySqlDbshellCommandTestCase/test_fails_with_keyerror_on_incomplete_config", func(t *testing.T) {
		_, _, err := client.SettingsToCmdArgsEnv(map[string]any{}, nil)
		if !errors.Is(err, dbshell.ErrKeyError) {
			t.Fatalf("got err=%v, want ErrKeyError", err)
		}
	})

	t.Run("MySqlDbshellCommandTestCase/test_basic_params_specified_in_settings", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME":     "somedbname",
			"USER":     "someuser",
			"PASSWORD": "somepassword",
			"HOST":     "somehost",
			"PORT":     444,
			"OPTIONS":  map[string]any{},
		}, nil)
		wantArgs := []string{"mysql", "--user=someuser", "--host=somehost", "--port=444", "somedbname"}
		wantEnv := map[string]string{"MYSQL_PWD": "somepassword"}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}
	})

	t.Run("MySqlDbshellCommandTestCase/test_options_override_settings_proper_values", func(t *testing.T) {
		settingsPort := 444
		optionsPort := 555
		wantArgs := []string{"mysql", "--user=optionuser", "--host=optionhost", fmt.Sprintf("--port=%d", optionsPort), "optiondbname"}
		wantEnv := map[string]string{"MYSQL_PWD": "optionpassword"}
		for _, pair := range [][2]string{{"database", "password"}, {"db", "passwd"}} {
			args, env := runArgsEnv(map[string]any{
				"NAME":     "settingdbname",
				"USER":     "settinguser",
				"PASSWORD": "settingpassword",
				"HOST":     "settinghost",
				"PORT":     settingsPort,
				"OPTIONS": map[string]any{
					pair[0]: "optiondbname",
					"user":  "optionuser",
					pair[1]: "optionpassword",
					"host":  "optionhost",
					"port":  optionsPort,
				},
			}, nil)
			if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
				t.Fatalf("pair %v: got (%v, %v), want (%v, %v)", pair, args, env, wantArgs, wantEnv)
			}
		}
	})

	t.Run("MySqlDbshellCommandTestCase/test_options_non_deprecated_keys_preferred", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME":     "settingdbname",
			"USER":     "someuser",
			"PASSWORD": "settingpassword",
			"HOST":     "somehost",
			"PORT":     444,
			"OPTIONS": map[string]any{
				"database": "optiondbname",
				"db":       "deprecatedoptiondbname",
				"password": "optionpassword",
				"passwd":   "deprecatedoptionpassword",
			},
		}, nil)
		wantArgs := []string{"mysql", "--user=someuser", "--host=somehost", "--port=444", "optiondbname"}
		wantEnv := map[string]string{"MYSQL_PWD": "optionpassword"}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}
	})

	t.Run("MySqlDbshellCommandTestCase/test_options_charset", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME":     "somedbname",
			"USER":     "someuser",
			"PASSWORD": "somepassword",
			"HOST":     "somehost",
			"PORT":     444,
			"OPTIONS":  map[string]any{"charset": "utf8mb4"},
		}, nil)
		wantArgs := []string{"mysql", "--user=someuser", "--host=somehost", "--port=444", "--default-character-set=utf8mb4", "somedbname"}
		wantEnv := map[string]string{"MYSQL_PWD": "somepassword"}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}
	})

	t.Run("MySqlDbshellCommandTestCase/test_can_connect_using_sockets", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME":     "somedbname",
			"USER":     "someuser",
			"PASSWORD": "somepassword",
			"HOST":     "/path/to/mysql.socket.file",
			"PORT":     nil,
			"OPTIONS":  map[string]any{},
		}, nil)
		wantArgs := []string{"mysql", "--user=someuser", "--socket=/path/to/mysql.socket.file", "somedbname"}
		wantEnv := map[string]string{"MYSQL_PWD": "somepassword"}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}
	})

	t.Run("MySqlDbshellCommandTestCase/test_ssl_certificate_is_added", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME":     "somedbname",
			"USER":     "someuser",
			"PASSWORD": "somepassword",
			"HOST":     "somehost",
			"PORT":     444,
			"OPTIONS": map[string]any{
				"ssl": map[string]any{
					"ca":   "sslca",
					"cert": "sslcert",
					"key":  "sslkey",
				},
			},
		}, nil)
		wantArgs := []string{"mysql", "--user=someuser", "--host=somehost", "--port=444", "--ssl-ca=sslca", "--ssl-cert=sslcert", "--ssl-key=sslkey", "somedbname"}
		wantEnv := map[string]string{"MYSQL_PWD": "somepassword"}
		if !reflect.DeepEqual(args, wantArgs) || !reflect.DeepEqual(env, wantEnv) {
			t.Fatalf("got (%v, %v), want (%v, %v)", args, env, wantArgs, wantEnv)
		}
	})

	t.Run("MySqlDbshellCommandTestCase/test_parameters", func(t *testing.T) {
		args, env := runArgsEnv(map[string]any{
			"NAME":     "somedbname",
			"USER":     nil,
			"PASSWORD": nil,
			"HOST":     nil,
			"PORT":     nil,
			"OPTIONS":  map[string]any{},
		}, []string{"--help"})
		wantArgs := []string{"mysql", "somedbname", "--help"}
		if !reflect.DeepEqual(args, wantArgs) || env != nil {
			t.Fatalf("got (%v, %v), want (%v, nil)", args, env, wantArgs)
		}
	})

	t.Run("MySqlDbshellCommandTestCase/test_crash_password_does_not_leak", func(t *testing.T) {
		c := &dbshell.MySQLClient{
			SettingsDict: map[string]any{
				"NAME":     "somedbname",
				"USER":     "someuser",
				"PASSWORD": "somepassword",
				"HOST":     "somehost",
				"PORT":     444,
				"OPTIONS":  map[string]any{},
			},
			Runner: func(runArgs []string, runEnv map[string]string) error {
				cmd := exec.Command("sh", "-c", "exit 1", "--")
				cmd.Args = append([]string{"sh", "-c", "exit 1"}, runArgs[1:]...)
				merged := os.Environ()
				for k, v := range runEnv {
					merged = append(merged, k+"="+v)
				}
				cmd.Env = merged
				return cmd.Run()
			},
		}
		err := c.RunShell(nil)
		if err == nil {
			t.Fatal("expected error from failing client")
		}
		if strings.Contains(err.Error(), "somepassword") {
			t.Fatalf("password leaked in error message: %v", err)
		}
	})

	t.Run("MySqlDbshellCommandTestCase/test_sigint_handler", func(t *testing.T) {
		if signal.Ignored(syscall.SIGINT) {
			t.Fatal("SIGINT should not be ignored initially")
		}
		var ignoredDuringRun bool
		c := &dbshell.MySQLClient{
			SettingsDict: map[string]any{
				"NAME": "somedbname", "USER": nil, "PASSWORD": nil, "HOST": nil, "PORT": nil, "OPTIONS": map[string]any{},
			},
			Runner: func([]string, map[string]string) error {
				ignoredDuringRun = signal.Ignored(syscall.SIGINT)
				return nil
			},
		}
		ormtest.AssertNoError(t, c.RunShell(nil))
		if !ignoredDuringRun {
			t.Fatal("expected SIGINT to be ignored while mysql runs")
		}
		if signal.Ignored(syscall.SIGINT) {
			t.Fatal("expected SIGINT handler to be restored after mysql exits")
		}
	})
}

func TestOracleDbshellTests(t *testing.T) {
	settings := map[string]any{
		"USER":     "scott",
		"PASSWORD": "tiger",
		"HOST":     "localhost",
		"PORT":     "1521",
		"NAME":     "XE",
	}
	runWithRlwrap := func(rlwrap bool, params []string) ([]string, map[string]string) {
		c := &dbshell.OracleClient{
			LookPath: func(file string) (string, error) {
				if rlwrap && file == "rlwrap" {
					return "/usr/bin/rlwrap", nil
				}
				return "", exec.ErrNotFound
			},
		}
		args, env, err := c.SettingsToCmdArgsEnv(settings, params)
		ormtest.AssertNoError(t, err)
		return args, env
	}

	t.Run("OracleDbshellTests/test_without_rlwrap", func(t *testing.T) {
		args, env := runWithRlwrap(false, nil)
		wantArgs := []string{"sqlplus", "-L", dbshell.OracleConnectString(settings)}
		if !reflect.DeepEqual(args, wantArgs) || env != nil {
			t.Fatalf("got (%v, %v), want (%v, nil)", args, env, wantArgs)
		}
	})

	t.Run("OracleDbshellTests/test_with_rlwrap", func(t *testing.T) {
		args, env := runWithRlwrap(true, nil)
		wantArgs := []string{"/usr/bin/rlwrap", "sqlplus", "-L", dbshell.OracleConnectString(settings)}
		if !reflect.DeepEqual(args, wantArgs) || env != nil {
			t.Fatalf("got (%v, %v), want (%v, nil)", args, env, wantArgs)
		}
	})

	t.Run("OracleDbshellTests/test_parameters", func(t *testing.T) {
		args, env := runWithRlwrap(false, []string{"-HELP"})
		wantArgs := []string{"sqlplus", "-L", dbshell.OracleConnectString(settings), "-HELP"}
		if !reflect.DeepEqual(args, wantArgs) || env != nil {
			t.Fatalf("got (%v, %v), want (%v, nil)", args, env, wantArgs)
		}
	})
}
