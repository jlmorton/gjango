"""AST-based scanner for cataloging Django 5.2 ORM test suites.

Walks Django's ``tests/`` directory using Python's ``ast`` module, inspects
imports, base classes (``TestCase``, ``TransactionTestCase``, ``SimpleTestCase``,
``SkipTest``), models, test classes, and ``test_*`` methods, and outputs:
  - ``docs/test_inventory.json``: complete machine-readable catalog
  - ``docs/PROGRESS.md``: subsystem-grouped markdown progress tracker
"""

from __future__ import annotations

import argparse
import ast
from dataclasses import dataclass, field
import json
from pathlib import Path
from typing import Iterable


WORKTREE_ROOT = Path(__file__).resolve().parents[2]

SUBSYSTEM_ORDER: list[str] = [
    "Core CRUD & QuerySet",
    "Lookups & Expressions & Aggregates",
    "Relations & Inheritance & Prefetch",
    "Transactions & Constraints & Indexes",
    "Fields",
    "Schema & Migrations",
    "PostgreSQL",
    "GIS",
    "Backends & Misc ORM",
]

ORM_IMPORT_PREFIXES: tuple[str, ...] = (
    "django.db",
    "django.contrib.postgres",
    "django.contrib.gis",
    "django.contrib.contenttypes",
    "django.core.serializers",
)

TEST_BASE_NAMES: frozenset[str] = frozenset(
    {
        "TestCase",
        "TransactionTestCase",
        "SimpleTestCase",
        "LiveServerTestCase",
        "SkipTest",
    }
)

NON_TEST_BASE_SUFFIXES: tuple[str, ...] = (
    "Model",
    "Manager",
    "Migration",
    "Form",
    "ModelForm",
    "Field",
    "Widget",
    "Admin",
)

# Explicit subsystem assignment for every ORM-related Django test suite.
SUBSYSTEM_APPS: dict[str, list[str]] = {
    "Core CRUD & QuerySet": [
        "async",
        "basic",
        "bulk_create",
        "composite_pk",
        "custom_columns",
        "custom_managers",
        "custom_methods",
        "custom_pk",
        "defer",
        "defer_regress",
        "delete",
        "delete_regress",
        "distinct_on_fields",
        "empty",
        "extra_regress",
        "force_insert_update",
        "get_earliest_or_latest",
        "get_or_create",
        "managers_regress",
        "multiple_database",
        "null_queries",
        "order_with_respect_to",
        "ordering",
        "properties",
        "queries",
        "queryset_pickle",
        "raw_query",
        "reserved_names",
        "save_delete_hooks",
        "str",
        "update",
        "update_only_fields",
    ],
    "Lookups & Expressions & Aggregates": [
        "aggregation",
        "aggregation_regress",
        "annotations",
        "custom_lookups",
        "dates",
        "datetimes",
        "db_functions",
        "expressions",
        "expressions_case",
        "expressions_window",
        "filtered_relation",
        "lookup",
        "or_lookups",
        "string_lookup",
        "xor_lookups",
    ],
    "Relations & Inheritance & Prefetch": [
        "foreign_object",
        "generic_relations",
        "generic_relations_regress",
        "known_related_objects",
        "m2m_and_m2o",
        "m2m_intermediary",
        "m2m_multiple",
        "m2m_recursive",
        "m2m_regress",
        "m2m_signals",
        "m2m_through",
        "m2m_through_regress",
        "m2o_recursive",
        "many_to_many",
        "many_to_one",
        "many_to_one_null",
        "model_inheritance",
        "model_inheritance_regress",
        "mutually_referential",
        "nested_foreign_keys",
        "null_fk",
        "null_fk_ordering",
        "one_to_one",
        "prefetch_related",
        "proxy_model_inheritance",
        "proxy_models",
        "reverse_lookup",
        "select_related",
        "select_related_onetoone",
        "select_related_regress",
    ],
    "Transactions & Constraints & Indexes": [
        "constraints",
        "indexes",
        "model_indexes",
        "select_for_update",
        "transaction_hooks",
        "transactions",
    ],
    "Fields": [
        "datatypes",
        "field_deconstruction",
        "field_defaults",
        "field_subclassing",
        "from_db_value",
        "max_lengths",
        "model_enums",
        "model_fields",
    ],
    "Schema & Migrations": [
        "migrate_signals",
        "migration_test_data_persistence",
        "migrations",
        "schema",
    ],
    "PostgreSQL": [
        "postgres_tests",
    ],
    "GIS": [
        "gis_tests",
    ],
    "Backends & Misc ORM": [
        "absolute_url_overrides",
        "backends",
        "contenttypes_tests",
        "db_typecasts",
        "db_utils",
        "dbshell",
        "empty_models",
        "fixtures",
        "fixtures_model_package",
        "fixtures_regress",
        "inspectdb",
        "introspection",
        "invalid_models_tests",
        "model_meta",
        "model_options",
        "model_package",
        "model_regress",
        "model_utils",
        "serializers",
        "signals",
        "sites_framework",
        "swappable_models",
        "timezones",
        "unmanaged_models",
        "validation",
    ],
}

APP_TO_SUBSYSTEM: dict[str, str] = {
    app: subsystem
    for subsystem, apps in SUBSYSTEM_APPS.items()
    for app in apps
}

# Purely non-ORM / HTTP / template / admin / form / middleware / mail / staticfiles /
# sessions / csrf / view-only / general-framework suites excluded from ORM inventory.
EXCLUDED_NON_ORM_APPS: dict[str, str] = {
    "admin_autodiscover": "admin",
    "admin_changelist": "admin",
    "admin_checks": "admin",
    "admin_custom_urls": "admin",
    "admin_default_site": "admin",
    "admin_docs": "admin",
    "admin_filters": "admin",
    "admin_inlines": "admin",
    "admin_ordering": "admin",
    "admin_registration": "admin",
    "admin_scripts": "admin_cli",
    "admin_utils": "admin",
    "admin_views": "admin",
    "admin_widgets": "admin",
    "app_loading": "app_registry",
    "apps": "app_registry",
    "asgi": "http_asgi",
    "auth_tests": "contrib_auth",
    "bash_completion": "cli",
    "builtin_server": "http_server",
    "cache": "cache_framework",
    "check_framework": "system_checks_general",
    "conditional_processing": "http",
    "context_processors": "templates",
    "csrf_tests": "csrf",
    "decorators": "views_decorators",
    "deprecation": "utils_deprecation",
    "dispatch": "signals_dispatcher",
    "file_storage": "files_storage",
    "file_uploads": "http_uploads",
    "files": "files",
    "flatpages_tests": "contrib_flatpages",
    "forms_tests": "forms",
    "generic_inline_admin": "admin",
    "generic_views": "views",
    "get_object_or_404": "views_shortcuts",
    "handlers": "http_handlers",
    "httpwrappers": "http",
    "humanize_tests": "contrib_humanize",
    "i18n": "i18n",
    "inline_formsets": "forms",
    "logging_tests": "logging",
    "mail": "mail",
    "messages_tests": "contrib_messages",
    "middleware": "middleware",
    "middleware_exceptions": "middleware",
    "model_forms": "forms",
    "model_formsets": "forms",
    "model_formsets_regress": "forms",
    "modeladmin": "admin",
    "no_models": "app_registry",
    "pagination": "paginator",
    "project_template": "project_template",
    "redirects_tests": "contrib_redirects",
    "requests_tests": "http",
    "resolve_url": "urls",
    "responses": "http",
    "servers": "http_server",
    "sessions_tests": "sessions",
    "settings_tests": "settings",
    "shell": "cli_shell",
    "shortcuts": "views_shortcuts",
    "signed_cookies_tests": "http_cookies",
    "signing": "crypto_signing",
    "sitemaps_tests": "contrib_sitemaps",
    "sites_tests": "contrib_sites_http",
    "sphinx": "docs",
    "staticfiles_tests": "staticfiles",
    "syndication_tests": "contrib_syndication",
    "template_backends": "templates",
    "template_loader": "templates",
    "template_tests": "templates",
    "test_client": "test_framework",
    "test_client_regress": "test_framework",
    "test_exceptions": "test_framework",
    "test_runner": "test_framework",
    "test_runner_apps": "test_framework",
    "test_utils": "test_framework",
    "urlpatterns": "urls",
    "urlpatterns_reverse": "urls",
    "user_commands": "cli_commands",
    "utils_tests": "utils",
    "validators": "validators",
    "version": "version",
    "view_tests": "views",
    "wsgi": "http_wsgi",
}


@dataclass
class TestClassInfo:
    """AST summary for a single test class containing ``test_*`` methods."""

    name: str
    bases: list[str]
    line: int
    has_async_tests: bool
    test_methods: list[str] = field(default_factory=list)

    @property
    def test_count(self) -> int:
        return len(self.test_methods)

    def to_dict(self) -> dict[str, object]:
        return {
            "name": self.name,
            "bases": self.bases,
            "line": self.line,
            "has_async_tests": self.has_async_tests,
            "test_count": self.test_count,
            "test_methods": self.test_methods,
        }


@dataclass
class TestFileInfo:
    """AST summary for a Python file containing one or more test classes."""

    path: str
    imports: list[str]
    orm_imports: list[str]
    uses_skip_test: bool
    classes: list[TestClassInfo] = field(default_factory=list)

    @property
    def total_classes(self) -> int:
        return len(self.classes)

    @property
    def total_test_methods(self) -> int:
        return sum(cls.test_count for cls in self.classes)

    def to_dict(self) -> dict[str, object]:
        return {
            "path": self.path,
            "total_classes": self.total_classes,
            "total_test_methods": self.total_test_methods,
            "uses_skip_test": self.uses_skip_test,
            "orm_imports": self.orm_imports,
            "classes": [cls.to_dict() for cls in self.classes],
        }


@dataclass
class AppScanResult:
    """Complete AST scan result for a single Django test app directory."""

    name: str
    has_models: bool
    orm_imports: list[str]
    base_classes: list[str]
    uses_skip_test: bool
    files: list[TestFileInfo] = field(default_factory=list)

    @property
    def total_files(self) -> int:
        return len(self.files)

    @property
    def total_classes(self) -> int:
        return sum(f.total_classes for f in self.files)

    @property
    def total_test_methods(self) -> int:
        return sum(f.total_test_methods for f in self.files)


def resolve_default_tests_dir() -> Path:
    """Locate ``third_party/django/tests`` from the worktree or main checkout."""
    candidates = [
        WORKTREE_ROOT / "third_party" / "django" / "tests",
        WORKTREE_ROOT.parents[1] / "third_party" / "django" / "tests"
        if WORKTREE_ROOT.parent.name == ".worktrees"
        else None,
        Path(__file__).resolve().parents[2] / "third_party" / "django" / "tests",
    ]
    for candidate in candidates:
        if candidate is not None and candidate.is_dir():
            return candidate
    raise FileNotFoundError(
        "Could not locate third_party/django/tests; pass --tests-dir explicitly."
    )


def detect_django_version(tests_dir: Path) -> str:
    """Read Django's ``VERSION`` tuple via AST from ``django/__init__.py``."""
    init_file = tests_dir.parent / "django" / "__init__.py"
    if not init_file.is_file():
        return "5.2.20"
    tree = ast.parse(init_file.read_text(encoding="utf-8"))
    for node in tree.body:
        if isinstance(node, ast.Assign):
            for target in node.targets:
                if isinstance(target, ast.Name) and target.id == "VERSION":
                    value = ast.literal_eval(node.value)
                    if isinstance(value, tuple) and len(value) >= 3:
                        return f"{value[0]}.{value[1]}.{value[2]}"
    return "5.2.20"


def _iter_module_classes(node: ast.AST) -> Iterable[ast.ClassDef]:
    """Yield module-level ClassDef nodes, descending into if/try/with blocks."""
    container_types = (ast.If, ast.Try, ast.With, ast.For, ast.While)
    if hasattr(ast, "TryStar"):
        container_types = (*container_types, ast.TryStar)
    for child in ast.iter_child_nodes(node):
        if isinstance(child, ast.ClassDef):
            yield child
        elif isinstance(child, container_types):
            yield from _iter_module_classes(child)


def _iter_class_methods(
    node: ast.ClassDef,
) -> Iterable[ast.FunctionDef | ast.AsyncFunctionDef]:
    """Yield test method definitions inside a ClassDef body."""
    container_types = (ast.If, ast.Try, ast.With, ast.For, ast.While)
    if hasattr(ast, "TryStar"):
        container_types = (*container_types, ast.TryStar)
    for child in ast.iter_child_nodes(node):
        if isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef)):
            yield child
        elif isinstance(child, container_types):
            for sub in ast.iter_child_nodes(child):
                if isinstance(sub, (ast.FunctionDef, ast.AsyncFunctionDef)):
                    yield sub


def _extract_imports(tree: ast.AST) -> tuple[list[str], bool]:
    """Extract sorted module/symbol imports and whether SkipTest is referenced."""
    imports: set[str] = set()
    uses_skip_test = False
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                imports.add(alias.name)
        elif isinstance(node, ast.ImportFrom):
            mod = node.module or ""
            for alias in node.names:
                if alias.name == "SkipTest":
                    uses_skip_test = True
                imports.add(f"{mod}.{alias.name}" if mod else alias.name)
        elif isinstance(node, ast.Name) and node.id == "SkipTest":
            uses_skip_test = True
        elif isinstance(node, ast.Attribute) and node.attr == "SkipTest":
            uses_skip_test = True
    return sorted(imports), uses_skip_test


def _is_non_test_class(bases: list[str]) -> bool:
    """Return True if base classes clearly mark a Model/Manager/Migration/Form."""
    for base in bases:
        leaf = base.split(".")[-1]
        if leaf in TEST_BASE_NAMES or leaf.endswith(("TestCase", "Tests", "Mixin")):
            return False
    for base in bases:
        leaf = base.split(".")[-1]
        if leaf.endswith(NON_TEST_BASE_SUFFIXES):
            return True
    return False


def scan_python_file(py_file: Path, rel_path: str) -> tuple[TestFileInfo | None, list[str], bool, bool]:
    """Parse a Python file and return TestFileInfo (if any test classes) plus signals."""
    try:
        tree = ast.parse(py_file.read_text(encoding="utf-8"), filename=str(py_file))
    except SyntaxError:
        return None, [], False, False
    imports, uses_skip_test = _extract_imports(tree)
    orm_imports = sorted(
        imp for imp in imports if imp.startswith(ORM_IMPORT_PREFIXES)
    )

    has_model_subclass = False
    test_classes: list[TestClassInfo] = []
    for cls in _iter_module_classes(tree):
        bases = [ast.unparse(b) for b in cls.bases]
        if any(b.split(".")[-1] == "Model" for b in bases):
            has_model_subclass = True
        if _is_non_test_class(bases):
            continue

        methods: list[str] = []
        has_async = False
        for fn in _iter_class_methods(cls):
            if fn.name.startswith("test_"):
                methods.append(fn.name)
                if isinstance(fn, ast.AsyncFunctionDef):
                    has_async = True

        if methods:
            test_classes.append(
                TestClassInfo(
                    name=cls.name,
                    bases=bases,
                    line=cls.lineno,
                    has_async_tests=has_async,
                    test_methods=methods,
                )
            )

    file_info = (
        TestFileInfo(
            path=rel_path,
            imports=imports,
            orm_imports=orm_imports,
            uses_skip_test=uses_skip_test,
            classes=test_classes,
        )
        if test_classes
        else None
    )
    return file_info, orm_imports, uses_skip_test, has_model_subclass


def scan_app_dir(app_dir: Path) -> AppScanResult:
    """Scan all Python files in a single Django test app directory."""
    has_models = (app_dir / "models.py").is_file() or (app_dir / "models").is_dir()
    orm_imports: set[str] = set()
    base_classes: set[str] = set()
    uses_skip_test = False
    test_files: list[TestFileInfo] = []

    for py_file in sorted(app_dir.rglob("*.py")):
        if "__pycache__" in py_file.parts:
            continue
        rel_path = py_file.relative_to(app_dir).as_posix()
        file_info, file_orm_imports, file_skip, file_has_model = scan_python_file(
            py_file, rel_path
        )
        orm_imports.update(file_orm_imports)
        uses_skip_test = uses_skip_test or file_skip
        has_models = has_models or file_has_model
        if file_info is not None:
            test_files.append(file_info)
            for cls in file_info.classes:
                base_classes.update(cls.bases)

    return AppScanResult(
        name=app_dir.name,
        has_models=has_models,
        orm_imports=sorted(orm_imports),
        base_classes=sorted(base_classes),
        uses_skip_test=uses_skip_test,
        files=test_files,
    )


def scan_tests_directory(
    tests_dir: Path,
) -> tuple[dict[str, AppScanResult], dict[str, str]]:
    """Scan all directories in ``tests_dir`` and classify ORM vs non-ORM suites."""
    included_apps: dict[str, AppScanResult] = {}
    excluded_dirs: dict[str, str] = {}

    for entry in sorted(tests_dir.iterdir()):
        if not entry.is_dir() or entry.name.startswith(("__", ".")):
            continue
        result = scan_app_dir(entry)
        if result.total_test_methods == 0:
            excluded_dirs[entry.name] = "no_tests"
            continue

        if entry.name in APP_TO_SUBSYSTEM:
            included_apps[entry.name] = result
        elif entry.name in EXCLUDED_NON_ORM_APPS:
            excluded_dirs[entry.name] = EXCLUDED_NON_ORM_APPS[entry.name]
        else:
            raise ValueError(
                f"Unclassified Django test directory {entry.name!r} "
                f"(files={result.total_files}, tests={result.total_test_methods}, "
                f"orm_imports={result.orm_imports[:5]}). "
                "Add it to SUBSYSTEM_APPS or EXCLUDED_NON_ORM_APPS."
            )

    return included_apps, excluded_dirs


def build_inventory(tests_dir: Path) -> dict[str, object]:
    """Build the full JSON-serializable Django 5.2 ORM test inventory."""
    django_version = detect_django_version(tests_dir)
    included_apps, excluded_dirs = scan_tests_directory(tests_dir)

    subsystem_summaries: dict[str, dict[str, int]] = {}
    subsystems_list: list[dict[str, object]] = []

    for subsystem in SUBSYSTEM_ORDER:
        apps_in_sub = sorted(
            name for name in SUBSYSTEM_APPS[subsystem] if name in included_apps
        )
        sub_files = sum(included_apps[a].total_files for a in apps_in_sub)
        sub_classes = sum(included_apps[a].total_classes for a in apps_in_sub)
        sub_tests = sum(included_apps[a].total_test_methods for a in apps_in_sub)
        summary = {
            "total_apps": len(apps_in_sub),
            "total_files": sub_files,
            "total_classes": sub_classes,
            "total_test_methods": sub_tests,
        }
        subsystem_summaries[subsystem] = summary
        subsystems_list.append(
            {
                "name": subsystem,
                "apps": apps_in_sub,
                "summary": summary,
            }
        )

    apps_payload: dict[str, dict[str, object]] = {}
    for app_name in sorted(included_apps):
        res = included_apps[app_name]
        apps_payload[app_name] = {
            "subsystem": APP_TO_SUBSYSTEM[app_name],
            "status": "pending",
            "has_models": res.has_models,
            "uses_skip_test": res.uses_skip_test,
            "orm_imports": res.orm_imports,
            "base_classes": res.base_classes,
            "total_files": res.total_files,
            "total_classes": res.total_classes,
            "total_test_methods": res.total_test_methods,
            "files": [f.to_dict() for f in res.files],
        }

    total_files = sum(res.total_files for res in included_apps.values())
    total_classes = sum(res.total_classes for res in included_apps.values())
    total_test_methods = sum(
        res.total_test_methods for res in included_apps.values()
    )

    return {
        "django_version": django_version,
        "generated_by": "python/gjango_compiler/test_inventory.py",
        "summary": {
            "total_apps": len(included_apps),
            "total_files": total_files,
            "total_classes": total_classes,
            "total_test_methods": total_test_methods,
            "excluded_dirs_count": len(excluded_dirs),
            "subsystems": subsystem_summaries,
        },
        "subsystems": subsystems_list,
        "apps": apps_payload,
        "excluded_dirs": dict(sorted(excluded_dirs.items())),
    }


def generate_progress_markdown(inventory: dict[str, object]) -> str:
    """Render ``docs/PROGRESS.md`` from the computed inventory dictionary."""
    version = inventory["django_version"]
    summary = inventory["summary"]
    subsystems = inventory["subsystems"]
    apps_data = inventory["apps"]

    lines: list[str] = [
        f"# Django {version} ORM Test Suite Progress",
        "",
        "Generated by `python/gjango_compiler/test_inventory.py` from "
        "`third_party/django/tests/`.",
        "",
        "## Overall Summary",
        "",
        "| Metric | Count |",
        "| --- | ---: |",
        f"| ORM Test Apps | {summary['total_apps']} |",
        f"| Test Files | {summary['total_files']} |",
        f"| Test Classes | {summary['total_classes']} |",
        f"| Test Methods | {summary['total_test_methods']} |",
        f"| Excluded Non-ORM / Helper Dirs | {summary['excluded_dirs_count']} |",
        "",
        "## Subsystem Overview",
        "",
        "| Subsystem | Apps | Files | Classes | Tests | Status |",
        "| --- | ---: | ---: | ---: | ---: | --- |",
    ]

    for sub in subsystems:
        s = sub["summary"]
        lines.append(
            f"| {sub['name']} | {s['total_apps']} | {s['total_files']} | "
            f"{s['total_classes']} | {s['total_test_methods']} | pending |"
        )
    lines.append(
        f"| **Total** | **{summary['total_apps']}** | **{summary['total_files']}** | "
        f"**{summary['total_classes']}** | **{summary['total_test_methods']}** | **pending** |"
    )
    lines.append("")

    for idx, sub in enumerate(subsystems, start=1):
        s = sub["summary"]
        lines.extend(
            [
                f"## {idx}. {sub['name']}",
                "",
                "| App | Files | Classes | Tests | Status |",
                "| --- | ---: | ---: | ---: | --- |",
            ]
        )
        for app_name in sub["apps"]:
            app_info = apps_data[app_name]
            lines.append(
                f"| `{app_name}` | {app_info['total_files']} | "
                f"{app_info['total_classes']} | {app_info['total_test_methods']} | "
                f"{app_info['status']} |"
            )
        lines.append(
            f"| **Subtotal** | **{s['total_files']}** | "
            f"**{s['total_classes']}** | **{s['total_test_methods']}** | **pending** |"
        )
        lines.append("")

    return "\n".join(lines)


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    """Parse CLI arguments for generating inventory JSON and progress markdown."""
    parser = argparse.ArgumentParser(
        description="Scan Django 5.2 ORM tests and generate inventory artifacts."
    )
    parser.add_argument(
        "--tests-dir",
        type=Path,
        default=None,
        help="Path to Django tests directory (defaults to third_party/django/tests).",
    )
    parser.add_argument(
        "--json-out",
        type=Path,
        default=WORKTREE_ROOT / "docs" / "test_inventory.json",
        help="Output path for machine-readable inventory JSON.",
    )
    parser.add_argument(
        "--md-out",
        type=Path,
        default=WORKTREE_ROOT / "docs" / "PROGRESS.md",
        help="Output path for markdown progress tracker.",
    )
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    """Entry point: scan Django tests and write JSON + markdown outputs."""
    args = parse_args(argv)
    tests_dir = args.tests_dir or resolve_default_tests_dir()
    inventory = build_inventory(tests_dir)

    args.json_out.parent.mkdir(parents=True, exist_ok=True)
    args.json_out.write_text(
        json.dumps(inventory, indent=2) + "\n", encoding="utf-8"
    )

    args.md_out.parent.mkdir(parents=True, exist_ok=True)
    args.md_out.write_text(
        generate_progress_markdown(inventory), encoding="utf-8"
    )

    summary = inventory["summary"]
    print(
        f"Django {inventory['django_version']} ORM inventory generated: "
        f"{summary['total_apps']} apps, {summary['total_files']} files, "
        f"{summary['total_classes']} classes, {summary['total_test_methods']} test methods"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
