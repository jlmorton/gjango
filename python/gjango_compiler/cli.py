"""CLI entrypoint for extracting Django 5.2 model metadata into SchemaIR JSON."""

from __future__ import annotations

import argparse
import json
import os
import sys
from pathlib import Path

import django
from django.conf import settings

try:
    from gjango_compiler.extract import extract_schema
except ImportError:
    from extract import extract_schema


def _parse_csv_list(values: list[str] | None) -> list[str]:
    if not values:
        return []
    out: list[str] = []
    for item in values:
        for part in item.split(","):
            stripped = part.strip()
            if stripped:
                out.append(stripped)
    return out


def _resolve_django_tests_dir(explicit: str | None) -> Path:
    if explicit:
        path = Path(explicit).resolve()
        if not path.is_dir():
            raise FileNotFoundError(f"Django tests dir not found: {path}")
        return path

    candidates = [
        Path(django.__file__).resolve().parent.parent / "tests",
        Path(__file__).resolve().parents[2] / "third_party" / "django" / "tests",
    ]
    for candidate in candidates:
        if candidate.is_dir():
            return candidate
    raise FileNotFoundError(
        "Could not locate third_party/django/tests; pass --django-tests-dir explicitly"
    )


def _setup_django_test_apps(
    app_labels: list[str], tests_dir: Path, extra_apps: list[str]
) -> None:
    tests_str = str(tests_dir)
    if tests_str not in sys.path:
        sys.path.insert(0, tests_str)

    installed: list[str] = []
    for app in [*extra_apps, *app_labels]:
        if app not in installed:
            installed.append(app)

    if not settings.configured:
        settings.configure(
            DATABASES={
                "default": {"ENGINE": "django.db.backends.sqlite3"},
                "other": {"ENGINE": "django.db.backends.sqlite3"},
            },
            INSTALLED_APPS=installed,
            SECRET_KEY="gjango-compiler-django-test-secret-key",
            DEFAULT_AUTO_FIELD="django.db.models.AutoField",
            USE_TZ=False,
        )
    django.setup()


def _load_dotenv_file(path_str: str) -> None:
    path = Path(path_str).expanduser().resolve()
    if not path.is_file():
        raise FileNotFoundError(f"dotenv file not found: {path}")
    try:
        from dotenv import load_dotenv  # type: ignore

        load_dotenv(str(path), override=False)
        return
    except ImportError:
        pass
    for raw_line in path.read_text(encoding="utf-8").splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, val = line.split("=", 1)
        key = key.strip()
        val = val.strip().strip('"').strip("'")
        if key:
            os.environ.setdefault(key, val)


def _invoke_init_callable(spec: str) -> None:
    import importlib

    if ":" in spec:
        mod_path, fn_name = spec.split(":", 1)
    elif "." in spec:
        mod_path, fn_name = spec.rsplit(".", 1)
    else:
        raise ValueError(f"Invalid --init-callable {spec!r}; expected module:func or module.func")
    mod = importlib.import_module(mod_path)
    fn = getattr(mod, fn_name)
    fn()


def _setup_project_settings(
    settings_module: str,
    pythonpaths: list[str],
    dotenv_files: list[str] | None = None,
    init_callables: list[str] | None = None,
) -> None:
    for raw_path in reversed(pythonpaths):
        for part in raw_path.split(os.pathsep):
            if part:
                resolved = str(Path(part).resolve())
                if resolved not in sys.path:
                    sys.path.insert(0, resolved)
    os.environ["DJANGO_SETTINGS_MODULE"] = settings_module
    for env_file in dotenv_files or []:
        _load_dotenv_file(env_file)
    for spec in init_callables or []:
        _invoke_init_callable(spec)
    django.setup()


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="gjango_compiler",
        description="Extract Django 5.2 model metadata into SchemaIR JSON.",
    )
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument(
        "--django-test",
        action="append",
        metavar="APP[,APP...]",
        help="Extract Django test suite app(s) (e.g. basic,many_to_one).",
    )
    mode.add_argument(
        "--settings",
        metavar="MODULE",
        help="Dotted Django settings module path for a real project (e.g. myproject.settings).",
    )

    parser.add_argument(
        "--django-tests-dir",
        metavar="DIR",
        help="Path to Django's tests directory when using --django-test.",
    )
    parser.add_argument(
        "--extra-apps",
        action="append",
        metavar="APP[,APP...]",
        help="Additional apps to add to INSTALLED_APPS in --django-test mode (not emitted unless listed).",
    )
    parser.add_argument(
        "--pythonpath",
        action="append",
        default=[],
        metavar="DIR",
        help="Directory to prepend to sys.path (may be repeated; used with --settings).",
    )
    parser.add_argument(
        "--dotenv",
        action="append",
        default=[],
        metavar="FILE",
        help="Load environment variables from FILE before django.setup() (may be repeated).",
    )
    parser.add_argument(
        "--init-callable",
        action="append",
        default=[],
        metavar="MODULE:FUNC",
        help="Invoke a zero-argument setup callable before django.setup() (e.g. shared.env:init_env).",
    )
    parser.add_argument(
        "--apps",
        action="append",
        metavar="APP[,APP...]",
        help="Comma-separated app labels to extract in --settings mode (defaults to all loaded apps).",
    )
    parser.add_argument(
        "-o",
        "--output",
        metavar="FILE",
        help="Write JSON output to FILE instead of stdout.",
    )
    parser.add_argument(
        "--indent",
        type=int,
        default=2,
        help="JSON indentation level (default: 2; 0 for compact).",
    )
    parser.add_argument(
        "--generated-at",
        metavar="TIMESTAMP",
        help="Override generated_at RFC3339 timestamp for deterministic output.",
    )
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)

    if args.django_test:
        target_apps = _parse_csv_list(args.django_test)
        if not target_apps:
            parser.error("--django-test requires at least one app label")
        extra_apps = _parse_csv_list(args.extra_apps)
        tests_dir = _resolve_django_tests_dir(args.django_tests_dir)
        _setup_django_test_apps(target_apps, tests_dir, extra_apps)
    else:
        _setup_project_settings(
            args.settings,
            args.pythonpath,
            dotenv_files=args.dotenv,
            init_callables=args.init_callable,
        )
        target_apps = _parse_csv_list(args.apps)

    schema = extract_schema(
        app_labels=target_apps or None,
        generated_at=args.generated_at,
    )

    indent = args.indent if args.indent > 0 else None
    payload = json.dumps(schema, indent=indent, sort_keys=True) + "\n"

    if args.output:
        out_path = Path(args.output)
        out_path.parent.mkdir(parents=True, exist_ok=True)
        out_path.write_text(payload, encoding="utf-8")
    else:
        try:
            sys.stdout.write(payload)
            sys.stdout.flush()
        except BrokenPipeError:
            pass
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
