"""Introspect loaded Django 5.2 models and emit deterministic SchemaIR JSON."""

from __future__ import annotations

import base64
import datetime
import decimal
import enum
import functools
import math
import uuid
from typing import Any

import django
from django.apps import apps
from django.db import DEFAULT_DB_ALIAS, connections
from django.db.backends.sqlite3.base import DatabaseWrapper as SQLiteDatabaseWrapper
from django.db.models import NOT_PROVIDED, Field
from django.db.models.constraints import CheckConstraint, UniqueConstraint
from django.db.models.fields.composite import CompositePrimaryKey
from django.db.models.sql import Query
from django.utils.duration import duration_iso_string
from django.utils.functional import Promise

SCHEMA_VERSION = "1.0"

_INTERNAL_TYPE_GO_HINTS: dict[str, str] = {
    "AutoField": "int32",
    "BigAutoField": "int64",
    "SmallAutoField": "int16",
    "IntegerField": "int32",
    "BigIntegerField": "int64",
    "SmallIntegerField": "int16",
    "PositiveIntegerField": "int32",
    "PositiveBigIntegerField": "int64",
    "PositiveSmallIntegerField": "int16",
    "FloatField": "float64",
    "DecimalField": "decimal.Decimal",
    "BooleanField": "bool",
    "CharField": "string",
    "TextField": "string",
    "EmailField": "string",
    "SlugField": "string",
    "URLField": "string",
    "FileField": "string",
    "FilePathField": "string",
    "GenericIPAddressField": "string",
    "UUIDField": "uuid.UUID",
    "DateField": "time.Time",
    "DateTimeField": "time.Time",
    "TimeField": "time.Time",
    "DurationField": "time.Duration",
    "BinaryField": "[]byte",
    "JSONField": "json.RawMessage",
}


class _CompilerContext:
    """Lazy helper to compile SQL fragments without requiring a live DB server."""

    def __init__(self) -> None:
        self._sqlite_conn: SQLiteDatabaseWrapper | None = None

    def _get_sqlite(self) -> tuple[Any, Any]:
        if self._sqlite_conn is None:
            self._sqlite_conn = SQLiteDatabaseWrapper(
                {"ENGINE": "django.db.backends.sqlite3", "NAME": ":memory:"}
            )
        return self._sqlite_conn, self._sqlite_conn.schema_editor(collect_sql=True)

    def _connections_to_try(self) -> list[tuple[Any, Any]]:
        candidates: list[tuple[Any, Any]] = []
        try:
            conn = connections[DEFAULT_DB_ALIAS]
            if conn.vendor == "sqlite":
                candidates.append((conn, conn.schema_editor(collect_sql=True)))
            elif conn.vendor != "dummy":
                candidates.append((conn, conn.schema_editor(collect_sql=True)))
        except Exception:
            pass
        candidates.append(self._get_sqlite())
        return candidates

    def db_default_sql(self, field: Field) -> str:
        for conn, schema_editor in self._connections_to_try():
            try:
                sql, params = schema_editor.db_default_sql(field)
                if params:
                    sql = sql % tuple(schema_editor.quote_value(p) for p in params)
                return str(sql)
            except Exception:
                continue
        return repr(field.db_default)

    def generated_sql(self, field: Field) -> str:
        for conn, schema_editor in self._connections_to_try():
            try:
                sql, params = field.generated_sql(conn)
                if params:
                    sql = sql % tuple(schema_editor.quote_value(p) for p in params)
                return str(sql)
            except Exception:
                continue
        return repr(getattr(field, "expression", ""))

    def condition_sql(self, model: type, condition: Any) -> str:
        if condition is None:
            return ""
        for conn, schema_editor in self._connections_to_try():
            try:
                query = Query(model=model, alias_cols=False)
                where = query.build_where(condition)
                compiler = query.get_compiler(connection=conn)
                sql, params = where.as_sql(compiler, conn)
                if params:
                    sql = sql % tuple(schema_editor.quote_value(p) for p in params)
                return str(sql)
            except Exception:
                continue
        return repr(condition)


def _callable_qualname(fn: Any) -> str:
    if isinstance(fn, functools.partial):
        inner = _callable_qualname(fn.func)
        return f"functools.partial({inner})"
    mod = getattr(fn, "__module__", "")
    qual = getattr(fn, "__qualname__", "") or getattr(fn, "__name__", "")
    if mod and qual:
        return f"{mod}.{qual}"
    if qual:
        return qual
    cls = type(fn)
    return f"{cls.__module__}.{cls.__qualname__}"


def _json_safe(value: Any) -> Any:
    if isinstance(value, enum.Enum):
        value = value.value
    if isinstance(value, Promise):
        return str(value)
    if value is None or isinstance(value, (bool, int, str)):
        return value
    if isinstance(value, float):
        return value if math.isfinite(value) else repr(value)
    if isinstance(value, (decimal.Decimal, uuid.UUID)):
        return str(value)
    if isinstance(value, (datetime.datetime, datetime.date, datetime.time)):
        return value.isoformat()
    if isinstance(value, datetime.timedelta):
        return duration_iso_string(value)
    if isinstance(value, (bytes, bytearray, memoryview)):
        return base64.b64encode(bytes(value)).decode("ascii")
    if isinstance(value, (list, tuple)):
        return [_json_safe(item) for item in value]
    if isinstance(value, dict):
        return {str(k): _json_safe(v) for k, v in sorted(value.items(), key=lambda kv: str(kv[0]))}
    return str(value)


def _extract_default(value: Any) -> dict[str, Any]:
    if isinstance(value, enum.Enum):
        value = value.value
    if isinstance(value, Promise):
        value = str(value)

    if value is None:
        return {"kind": "null", "value": None}
    if isinstance(value, bool):
        return {"kind": "bool", "value": value}
    if isinstance(value, int):
        return {"kind": "int", "value": value}
    if isinstance(value, float):
        if math.isfinite(value):
            return {"kind": "float", "value": value}
        return {"kind": "float", "value": None, "raw": repr(value)}
    if isinstance(value, decimal.Decimal):
        s = str(value)
        return {"kind": "decimal", "value": s, "raw": s}
    if isinstance(value, uuid.UUID):
        s = str(value)
        return {"kind": "uuid", "value": s, "raw": s}
    if isinstance(value, datetime.datetime):
        iso = value.isoformat()
        return {"kind": "datetime", "value": iso, "raw": iso}
    if isinstance(value, datetime.date):
        iso = value.isoformat()
        return {"kind": "date", "value": iso, "raw": iso}
    if isinstance(value, datetime.time):
        iso = value.isoformat()
        return {"kind": "time", "value": iso, "raw": iso}
    if isinstance(value, datetime.timedelta):
        return {
            "kind": "duration",
            "value": value.total_seconds(),
            "raw": duration_iso_string(value),
        }
    if isinstance(value, (bytes, bytearray, memoryview)):
        b64 = base64.b64encode(bytes(value)).decode("ascii")
        return {"kind": "bytes", "value": b64, "raw": b64}
    if isinstance(value, str):
        return {"kind": "string", "value": value}
    if isinstance(value, (list, tuple, dict)):
        return {"kind": "json", "value": _json_safe(value)}
    return {"kind": "repr", "value": str(value), "raw": repr(value)}


def _infer_go_type_hint(field: Field) -> str:
    internal_type = field.get_internal_type()
    is_array = internal_type == "ArrayField" or any(
        cls.__name__ == "ArrayField" for cls in field.__class__.__mro__
    )
    if is_array and hasattr(field, "base_field"):
        base_hint = _infer_go_type_hint(field.base_field)
        return f"[]{base_hint}" if base_hint else "[]any"
    if internal_type == "GeneratedField" and getattr(field, "output_field", None) is not None:
        return _infer_go_type_hint(field.output_field)
    if (
        internal_type in ("ForeignKey", "OneToOneField")
        or (
            getattr(field, "is_relation", False)
            and (getattr(field, "many_to_one", False) or getattr(field, "one_to_one", False))
        )
    ):
        try:
            target = field.target_field
            if target is not None and target is not field:
                return _infer_go_type_hint(target)
        except Exception:
            pass
    hint = _INTERNAL_TYPE_GO_HINTS.get(internal_type, "")
    if hint:
        return hint
    for cls in field.__class__.__mro__:
        if cls.__name__ in _INTERNAL_TYPE_GO_HINTS:
            return _INTERNAL_TYPE_GO_HINTS[cls.__name__]
    return ""


def _format_on_delete(on_delete: Any) -> str:
    if on_delete is None:
        return ""
    if hasattr(on_delete, "deconstruct"):
        try:
            path, args, _kwargs = on_delete.deconstruct()
            if path == "django.db.models.SET":
                arg = args[0] if args else None
                arg_desc = _callable_qualname(arg) if callable(arg) else repr(arg)
                return f"SET({arg_desc})"
        except Exception:
            pass
    name = getattr(on_delete, "__name__", "")
    if name in ("CASCADE", "PROTECT", "RESTRICT", "SET_NULL", "SET_DEFAULT", "DO_NOTHING"):
        return name
    return _callable_qualname(on_delete)


def _resolve_model_ref(target: Any, source_model: type | None) -> tuple[str, str]:
    if isinstance(target, str):
        if target == "self" and source_model is not None:
            return source_model._meta.app_label, source_model._meta.model_name
        if "." in target:
            app_label, model_name = target.split(".", 1)
            return app_label, model_name.lower()
        app_label = source_model._meta.app_label if source_model is not None else ""
        return app_label, target.lower()
    if hasattr(target, "_meta"):
        return target._meta.app_label, target._meta.model_name
    return "", str(target)


def _extract_choices(field: Field) -> list[dict[str, Any]]:
    raw_choices = field.choices
    if not raw_choices:
        return []
    result: list[dict[str, Any]] = []
    for key, val in raw_choices:
        if isinstance(val, (list, tuple)) and not isinstance(val, (str, bytes)):
            group = str(key)
            for sub_val, sub_label in val:
                result.append(
                    {
                        "value": _json_safe(sub_val),
                        "label": str(sub_label),
                        "group": group,
                    }
                )
        else:
            result.append(
                {
                    "value": _json_safe(key),
                    "label": str(val),
                }
            )
    return result


def _extract_relation(field: Field) -> dict[str, Any]:
    rel = field.remote_field
    if field.one_to_one:
        kind = "o2o"
    elif field.many_to_many:
        kind = "m2m"
    elif getattr(field, "one_to_many", False) and not getattr(field, "concrete", True):
        kind = "generic_relation"
    else:
        kind = "fk"

    target_app, target_model = _resolve_model_ref(rel.model, getattr(field, "model", None))

    from_fields: list[str] = []
    to_fields: list[str] = []
    if kind in ("fk", "o2o"):
        try:
            rel_pairs = field.related_fields
            from_fields = [lhs.name for lhs, _ in rel_pairs]
            to_fields = [rhs.name for _, rhs in rel_pairs]
        except Exception:
            raw_from = getattr(field, "from_fields", None) or ()
            raw_to = getattr(field, "to_fields", None) or ()
            from_fields = [
                field.name if f == "self" else str(f) for f in raw_from
            ]
            to_fields = [str(f) for f in raw_to if f is not None]

    if kind == "generic_relation":
        related_query_name = getattr(rel, "related_query_name", None) or ""
    else:
        try:
            related_query_name = field.related_query_name() or ""
        except Exception:
            related_query_name = rel.related_query_name or ""

    through_app = ""
    through_model = ""
    through_fields: list[str] = []
    if kind == "m2m":
        through = getattr(rel, "through", None)
        if through is not None:
            through_app, through_model = _resolve_model_ref(
                through, getattr(field, "model", None)
            )
        if getattr(rel, "through_fields", None):
            through_fields = [str(f) for f in rel.through_fields]

    lct = getattr(rel, "limit_choices_to", None)
    if not lct:
        lct_desc = ""
    elif callable(lct):
        lct_desc = _callable_qualname(lct)
    else:
        lct_desc = repr(lct)

    db_constraint = bool(
        getattr(field, "db_constraint", getattr(rel, "db_constraint", True))
    )

    out: dict[str, Any] = {
        "kind": kind,
        "target_app": target_app,
        "target_model": target_model,
        "db_constraint": db_constraint,
    }
    if to_fields:
        out["to_fields"] = to_fields
    if from_fields:
        out["from_fields"] = from_fields
    on_delete = _format_on_delete(getattr(rel, "on_delete", None))
    if on_delete:
        out["on_delete"] = on_delete
    if rel.related_name:
        out["related_name"] = rel.related_name
    if related_query_name:
        out["related_query_name"] = related_query_name
    if through_app:
        out["through_app"] = through_app
    if through_model:
        out["through_model"] = through_model
    if through_fields:
        out["through_fields"] = through_fields
    if kind == "m2m" and getattr(rel, "symmetrical", False):
        out["symmetrical"] = True
    if getattr(rel, "parent_link", False):
        out["parent_link"] = True
    if lct_desc:
        out["limit_choices_to_desc"] = lct_desc
    if kind == "generic_relation":
        ct_field = getattr(field, "content_type_field_name", "") or ""
        fk_field = getattr(field, "object_id_field_name", "") or ""
        if ct_field and ct_field != "content_type":
            out["content_type_field"] = str(ct_field)
        if fk_field and fk_field != "object_id":
            out["object_id_field"] = str(fk_field)
        if not getattr(field, "for_concrete_model", True):
            out["for_concrete_model"] = False
    return out


def _int_or_none(val: Any) -> int | None:
    if isinstance(val, int) and not isinstance(val, bool):
        return val
    return None


def _extract_field(field: Field, ctx: _CompilerContext) -> dict[str, Any]:
    field_class = f"{field.__class__.__module__}.{field.__class__.__qualname__}"
    internal_type = field.get_internal_type()
    name = field.name or ""
    attname = getattr(field, "attname", None) or name
    column = field.column if getattr(field, "column", None) is not None else ""

    generated = bool(getattr(field, "generated", False))
    output_field = getattr(field, "output_field", None) if generated else None

    max_length = _int_or_none(getattr(field, "max_length", None))
    if max_length is None and output_field is not None:
        max_length = _int_or_none(getattr(output_field, "max_length", None))

    max_digits = _int_or_none(getattr(field, "max_digits", None))
    if max_digits is None and output_field is not None:
        max_digits = _int_or_none(getattr(output_field, "max_digits", None))

    decimal_places = _int_or_none(getattr(field, "decimal_places", None))
    if decimal_places is None and output_field is not None:
        decimal_places = _int_or_none(getattr(output_field, "decimal_places", None))

    has_default = bool(field.has_default())
    default_is_callable = False
    default_callable_name = ""
    default_ir: dict[str, Any] | None = None
    if has_default:
        if callable(field.default):
            default_is_callable = True
            default_callable_name = _callable_qualname(field.default)
        else:
            default_ir = _extract_default(field.default)

    has_db_default = bool(hasattr(field, "has_db_default") and field.has_db_default())
    db_default_sql = ctx.db_default_sql(field) if has_db_default else ""

    generated_sql = ctx.generated_sql(field) if generated else ""
    generated_persist = bool(getattr(field, "db_persist", False)) if generated else False

    is_virtual = not bool(getattr(field, "concrete", True)) and not bool(
        getattr(field, "many_to_many", False)
    )

    out: dict[str, Any] = {
        "name": name,
        "attname": attname,
        "column": column,
        "field_class": field_class,
        "internal_type": internal_type,
        "go_type_hint": _infer_go_type_hint(field),
        "null": bool(field.null),
        "blank": bool(field.blank),
        "primary_key": bool(field.primary_key),
        "auto_created": bool(field.auto_created),
        "unique": bool(field.unique),
        "db_index": bool(field.db_index),
        "editable": bool(field.editable),
        "has_default": has_default,
    }
    if is_virtual:
        out["virtual"] = True

    if max_length is not None:
        out["max_length"] = max_length
    if max_digits is not None:
        out["max_digits"] = max_digits
    if decimal_places is not None:
        out["decimal_places"] = decimal_places
    if getattr(field, "auto_now", False):
        out["auto_now"] = True
    if getattr(field, "auto_now_add", False):
        out["auto_now_add"] = True
    if default_ir is not None:
        out["default"] = default_ir
    if default_is_callable:
        out["default_is_callable"] = True
        out["default_callable_name"] = default_callable_name
    if has_db_default:
        out["has_db_default"] = True
        out["db_default_sql"] = db_default_sql
    if generated:
        out["generated"] = True
        out["generated_sql"] = generated_sql
        out["generated_persist"] = generated_persist

    base_field = getattr(field, "base_field", None)
    if isinstance(base_field, Field):
        out["base_field"] = _extract_field(base_field, ctx)
        array_size = _int_or_none(getattr(field, "size", None))
        if array_size is not None:
            out["array_size"] = array_size

    choices = _extract_choices(field)
    if choices:
        out["choices"] = choices

    if field.is_relation and field.remote_field is not None:
        out["relation"] = _extract_relation(field)
    elif field.is_relation and hasattr(field, "ct_field") and hasattr(field, "fk_field"):
        gfk_rel: dict[str, Any] = {
            "kind": "generic_foreign_key",
            "target_app": "",
            "target_model": "",
            "db_constraint": False,
        }
        ct_field = getattr(field, "ct_field", "") or ""
        fk_field = getattr(field, "fk_field", "") or ""
        if ct_field and ct_field != "content_type":
            gfk_rel["content_type_field"] = str(ct_field)
        if fk_field and fk_field != "object_id":
            gfk_rel["object_id_field"] = str(fk_field)
        if not getattr(field, "for_concrete_model", True):
            gfk_rel["for_concrete_model"] = False
        out["relation"] = gfk_rel

    db_comment = getattr(field, "db_comment", None)
    if db_comment:
        out["db_comment"] = str(db_comment)
    db_collation = getattr(field, "db_collation", None)
    if db_collation:
        out["db_collation"] = str(db_collation)

    return out


def _extract_index(index: Any, model: type, ctx: _CompilerContext) -> dict[str, Any]:
    out: dict[str, Any] = {"name": index.name or ""}
    if getattr(index, "fields", None):
        out["fields"] = [str(f) for f in index.fields]
    if getattr(index, "expressions", None):
        out["expressions"] = [repr(expr) for expr in index.expressions]
    if getattr(index, "condition", None) is not None:
        out["condition_sql"] = ctx.condition_sql(model, index.condition)
    if getattr(index, "include", None):
        out["include"] = [str(f) for f in index.include]
    if getattr(index, "opclasses", None):
        out["opclasses"] = [str(o) for o in index.opclasses]
    if getattr(index, "db_tablespace", None):
        out["db_tablespace"] = str(index.db_tablespace)
    return out


def _extract_constraint(
    constraint: Any, model: type, ctx: _CompilerContext
) -> dict[str, Any]:
    if isinstance(constraint, UniqueConstraint):
        kind = "unique"
    elif isinstance(constraint, CheckConstraint):
        kind = "check"
    elif constraint.__class__.__name__ == "ExclusionConstraint":
        kind = "exclusion"
    else:
        kind = constraint.__class__.__name__.lower()

    out: dict[str, Any] = {
        "kind": kind,
        "name": constraint.name or "",
    }

    if getattr(constraint, "fields", None):
        out["fields"] = [str(f) for f in constraint.fields]

    if getattr(constraint, "expressions", None):
        exprs: list[str] = []
        for expr in constraint.expressions:
            if isinstance(expr, (list, tuple)) and len(expr) == 2:
                exprs.append(f"{expr[0]!r} WITH {expr[1]}")
            else:
                exprs.append(repr(expr))
        out["expressions"] = exprs

    if getattr(constraint, "condition", None) is not None:
        out["condition_sql"] = ctx.condition_sql(model, constraint.condition)

    if getattr(constraint, "include", None):
        out["include"] = [str(f) for f in constraint.include]

    if getattr(constraint, "opclasses", None):
        out["opclasses"] = [str(o) for o in constraint.opclasses]

    nulls_distinct = getattr(constraint, "nulls_distinct", None)
    if nulls_distinct is not None:
        out["nulls_distinct"] = bool(nulls_distinct)

    deferrable = getattr(constraint, "deferrable", None)
    if deferrable is not None:
        out["deferrable"] = str(getattr(deferrable, "value", deferrable))

    index_type = getattr(constraint, "index_type", None)
    if index_type:
        out["index_type"] = str(index_type)

    violation_code = getattr(constraint, "violation_error_code", None)
    if violation_code:
        out["violation_error_code"] = str(violation_code)

    violation_msg = getattr(constraint, "violation_error_message", None)
    default_msg = getattr(constraint, "default_violation_error_message", None)
    if violation_msg is not None and violation_msg != default_msg:
        out["violation_error_message"] = str(violation_msg)

    return out


def _extract_ordering_item(item: Any) -> str:
    if isinstance(item, str):
        return item
    # OrderBy(expr, descending=...)
    if hasattr(item, "expression") and hasattr(item, "descending"):
        inner = _extract_ordering_item(item.expression)
        if not inner:
            return ""
        if getattr(item, "descending", False) and not inner.startswith("-"):
            return f"-{inner}"
        return inner
    # F("field_name")
    if hasattr(item, "name") and isinstance(getattr(item, "name", None), str):
        return item.name
    # Func transforms such as Lower(F("name")) -> "name__lower"
    src_exprs = getattr(item, "source_expressions", None)
    if src_exprs and len(src_exprs) == 1:
        func_name = (
            getattr(item, "function", None) or item.__class__.__name__
        ).lower()
        if func_name in ("lower", "upper", "trim", "length"):
            inner = _extract_ordering_item(src_exprs[0])
            if inner:
                return f"{inner}__{func_name}"
    return ""


def _extract_model(model: type, ctx: _CompilerContext) -> dict[str, Any]:
    meta = model._meta
    pk = meta.pk
    pk_field = pk.name if pk is not None else ""
    composite_pk_fields: list[str] = []
    if isinstance(pk, CompositePrimaryKey):
        composite_pk_fields = [str(f) for f in pk.field_names]

    if meta.get_latest_by is None:
        get_latest_by: list[str] = []
    elif isinstance(meta.get_latest_by, str):
        get_latest_by = [meta.get_latest_by]
    else:
        get_latest_by = [str(x) for x in meta.get_latest_by]

    owrt = meta.order_with_respect_to
    order_with_respect_to = (
        owrt.name if hasattr(owrt, "name") else (str(owrt) if owrt else "")
    )

    parents = {
        f"{parent._meta.app_label}.{parent._meta.model_name}": (
            link.name if link is not None else ""
        )
        for parent, link in meta.parents.items()
    }

    fields = [_extract_field(f, ctx) for f in meta.get_fields() if isinstance(f, Field)]
    indexes = [_extract_index(idx, model, ctx) for idx in meta.indexes]
    constraints = [_extract_constraint(c, model, ctx) for c in meta.constraints]

    out: dict[str, Any] = {
        "app_label": meta.app_label,
        "model_name": meta.model_name,
        "object_name": meta.object_name,
        "db_table": meta.db_table,
        "abstract": bool(meta.abstract),
        "proxy": bool(meta.proxy),
        "managed": bool(meta.managed),
        "auto_created": bool(meta.auto_created),
        "pk_field": pk_field,
        "fields": fields,
    }

    if meta.swapped:
        out["swapped"] = str(meta.swapped)
    if composite_pk_fields:
        out["composite_pk_fields"] = composite_pk_fields
    if meta.ordering:
        ordering = [item for o in meta.ordering if (item := _extract_ordering_item(o))]
        if ordering:
            out["ordering"] = ordering
    if get_latest_by:
        out["get_latest_by"] = get_latest_by
    if order_with_respect_to:
        out["order_with_respect_to"] = order_with_respect_to
    if meta.unique_together:
        out["unique_together"] = [
            [str(col) for col in group] for group in meta.unique_together
        ]
    index_together = getattr(meta, "index_together", None)
    if index_together:
        out["index_together"] = [[str(col) for col in group] for group in index_together]
    if parents:
        out["parents"] = parents
    if meta.default_related_name:
        out["default_related_name"] = meta.default_related_name
    if meta.select_on_save:
        out["select_on_save"] = True
    if meta.required_db_vendor:
        out["required_db_vendor"] = meta.required_db_vendor
    if indexes:
        out["indexes"] = indexes
    if constraints:
        out["constraints"] = constraints

    return out


def extract_schema(
    app_labels: list[str] | None = None,
    *,
    generated_at: str | None = None,
) -> dict[str, Any]:
    """Extract SchemaIR dict for the given Django app labels (or all loaded apps)."""
    if app_labels:
        selected = sorted(set(app_labels))
        app_configs = [apps.get_app_config(label) for label in selected]
    else:
        app_configs = sorted(apps.get_app_configs(), key=lambda c: c.label)

    ctx = _CompilerContext()
    extracted_apps: list[dict[str, Any]] = []
    for app_config in app_configs:
        models = sorted(
            app_config.get_models(include_auto_created=True),
            key=lambda m: m._meta.model_name,
        )
        extracted_apps.append(
            {
                "label": app_config.label,
                "name": app_config.name,
                "models": [_extract_model(m, ctx) for m in models],
            }
        )

    ts = (
        generated_at
        if generated_at is not None
        else datetime.datetime.now(datetime.timezone.utc)
        .replace(microsecond=0)
        .isoformat()
        .replace("+00:00", "Z")
    )

    return {
        "version": SCHEMA_VERSION,
        "django_version": django.get_version(),
        "generated_at": ts,
        "apps": extracted_apps,
    }
