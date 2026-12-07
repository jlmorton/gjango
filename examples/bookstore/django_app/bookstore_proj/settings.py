"""Django settings for the polyglot bookstore example project."""
from __future__ import annotations

import os
from pathlib import Path
from urllib.parse import unquote, urlparse

BASE_DIR = Path(__file__).resolve().parent.parent

SECRET_KEY = os.environ.get(
    "DJANGO_SECRET_KEY",
    "bookstore-example-dev-secret-key-not-for-production",
)
DEBUG = os.environ.get("DJANGO_DEBUG", "1") == "1"
ALLOWED_HOSTS = ["*"]
APPEND_SLASH = False


def _database_config() -> dict[str, object]:
    pg_dsn = os.environ.get("BOOKSTORE_PG_DSN", "").strip()
    if pg_dsn:
        parsed = urlparse(pg_dsn)
        return {
            "ENGINE": "django.db.backends.postgresql",
            "NAME": unquote(parsed.path.lstrip("/")),
            "USER": unquote(parsed.username or ""),
            "PASSWORD": unquote(parsed.password or ""),
            "HOST": parsed.hostname or "localhost",
            "PORT": str(parsed.port or 5432),
        }

    db_path = os.environ.get("BOOKSTORE_DB_PATH", "").strip()
    if not db_path:
        db_path = str(BASE_DIR / "db.sqlite3")
    return {
        "ENGINE": "django.db.backends.sqlite3",
        "NAME": db_path,
    }


DATABASES = {
    "default": _database_config(),
}

INSTALLED_APPS = [
    "catalog.apps.CatalogConfig",
]

MIDDLEWARE: list[str] = []

ROOT_URLCONF = "bookstore_proj.urls"
WSGI_APPLICATION = "bookstore_proj.wsgi.application"

LANGUAGE_CODE = "en-us"
TIME_ZONE = "UTC"
USE_I18N = False
USE_TZ = True

DEFAULT_AUTO_FIELD = "django.db.models.BigAutoField"
