"""WSGI config for bookstore_proj."""
import os

from django.core.wsgi import get_wsgi_application

os.environ.setdefault("DJANGO_SETTINGS_MODULE", "bookstore_proj.settings")
application = get_wsgi_application()
