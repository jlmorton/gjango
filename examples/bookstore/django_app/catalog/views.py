"""JSON HTTP views for the bookstore catalog."""
from __future__ import annotations

import json
from datetime import date
from decimal import Decimal, InvalidOperation
from typing import Any

from django.db import IntegrityError, transaction
from django.db.models import Avg, Count, Max, Min, Q, Sum
from django.http import HttpRequest, HttpResponse, JsonResponse

from .models import Author, Book, Publisher, Review, Tag


def _serialize_book(book: Book) -> dict[str, Any]:
    tags = [
        {"id": t.id, "slug": t.slug, "label": t.label}
        for t in sorted(book.tags.all(), key=lambda x: x.slug)
    ]
    reviews = list(book.reviews.all())
    review_count = len(reviews)
    return {
        "id": book.id,
        "title": book.title,
        "isbn": book.isbn,
        "author": {
            "id": book.author.id,
            "name": book.author.name,
            "country": book.author.country,
        },
        "publisher": {
            "id": book.publisher.id,
            "name": book.publisher.name,
            "city": book.publisher.city,
        },
        "tags": tags,
        "price": str(book.price),
        "pages": book.pages,
        "published_date": book.published_date.isoformat(),
        "rating": book.rating,
        "status": book.status,
        "metadata": book.metadata,
        "review_count": review_count,
    }


def _json_body(request: HttpRequest) -> dict[str, Any]:
    if not request.body:
        return {}
    return json.loads(request.body.decode("utf-8"))


def books_collection(request: HttpRequest) -> HttpResponse:
    if request.method == "GET":
        qs = (
            Book.objects.select_related("author", "publisher")
            .prefetch_related("tags", "reviews")
            .order_by("-published_date", "title")
        )
        status = request.GET.get("status", "").strip()
        if status:
            qs = qs.filter(status=status)
        author_id = request.GET.get("author_id", "").strip()
        if author_id:
            qs = qs.filter(author_id=int(author_id))
        tag_slug = request.GET.get("tag", "").strip()
        if tag_slug:
            qs = qs.filter(tags__slug=tag_slug)
        search = request.GET.get("search", "").strip()
        if search:
            qs = qs.filter(Q(title__icontains=search) | Q(author__name__icontains=search))

        return JsonResponse({"books": [_serialize_book(b) for b in qs]})

    if request.method == "POST":
        try:
            payload = _json_body(request)
            price = Decimal(str(payload["price"]))
            pub_date = date.fromisoformat(payload["published_date"])
            author = Author.objects.get(id=payload["author_id"])
            publisher = Publisher.objects.get(id=payload["publisher_id"])
        except (KeyError, ValueError, TypeError, InvalidOperation, Author.DoesNotExist, Publisher.DoesNotExist) as exc:
            return JsonResponse({"error": str(exc)}, status=400)

        try:
            with transaction.atomic():
                book = Book.objects.create(
                    title=payload["title"],
                    isbn=payload["isbn"],
                    author=author,
                    publisher=publisher,
                    price=price,
                    pages=int(payload["pages"]),
                    published_date=pub_date,
                    rating=float(payload.get("rating", 0.0)),
                    status=payload.get("status", Book.Status.DRAFT),
                    metadata=payload.get("metadata", {}),
                )
                tag_slugs = payload.get("tag_slugs") or []
                if tag_slugs:
                    tags = list(Tag.objects.filter(slug__in=tag_slugs))
                    book.tags.set(tags)
        except IntegrityError as exc:
            return JsonResponse({"error": str(exc)}, status=409)

        book = (
            Book.objects.select_related("author", "publisher")
            .prefetch_related("tags", "reviews")
            .get(id=book.id)
        )
        return JsonResponse(_serialize_book(book), status=201)

    return JsonResponse({"error": "method not allowed"}, status=405)


def author_summary(request: HttpRequest, author_id: int) -> HttpResponse:
    if request.method != "GET":
        return JsonResponse({"error": "method not allowed"}, status=405)
    try:
        author = Author.objects.get(id=author_id)
    except Author.DoesNotExist:
        return JsonResponse({"error": "author not found"}, status=404)

    books = (
        Book.objects.filter(author=author)
        .select_related("author", "publisher")
        .prefetch_related("tags", "reviews")
        .order_by("-published_date", "title")
    )
    agg = Book.objects.filter(author=author).aggregate(
        book_count=Count("id"),
        total_pages=Sum("pages"),
        avg_price=Avg("price"),
        avg_rating=Avg("rating"),
    )
    review_count = Review.objects.filter(book__author=author).count()
    return JsonResponse(
        {
            "author": {
                "id": author.id,
                "name": author.name,
                "country": author.country,
                "bio": author.bio,
                "birth_year": author.birth_year,
            },
            "summary": {
                "book_count": agg["book_count"] or 0,
                "total_pages": agg["total_pages"] or 0,
                "avg_price": f"{agg['avg_price']:.2f}" if agg["avg_price"] is not None else "0.00",
                "avg_rating": round(float(agg["avg_rating"] or 0.0), 4),
                "review_count": review_count,
            },
            "books": [_serialize_book(b) for b in books],
        }
    )


def book_reviews(request: HttpRequest, book_id: int) -> HttpResponse:
    if request.method != "POST":
        return JsonResponse({"error": "method not allowed"}, status=405)
    try:
        payload = _json_body(request)
        score = int(payload["score"])
        reviewer_name = str(payload["reviewer_name"])
    except (KeyError, ValueError, TypeError) as exc:
        return JsonResponse({"error": str(exc)}, status=400)

    if score < 1 or score > 5:
        return JsonResponse({"error": "score must be between 1 and 5"}, status=400)

    try:
        with transaction.atomic():
            book = Book.objects.get(id=book_id)
            review = Review.objects.create(
                book=book,
                reviewer_name=reviewer_name,
                score=score,
                body=str(payload.get("body", "")),
            )
            avg_score = Review.objects.filter(book=book).aggregate(avg=Avg("score"))["avg"]
            book.rating = float(avg_score or 0.0)
            book.save(update_fields=["rating"])
    except Book.DoesNotExist:
        return JsonResponse({"error": "book not found"}, status=404)
    except IntegrityError as exc:
        return JsonResponse({"error": str(exc)}, status=409)

    return JsonResponse(
        {
            "id": review.id,
            "book_id": book.id,
            "reviewer_name": review.reviewer_name,
            "score": review.score,
            "body": review.body,
            "created_at": review.created_at.isoformat(),
            "book_rating": book.rating,
        },
        status=201,
    )


def catalog_stats(request: HttpRequest) -> HttpResponse:
    if request.method != "GET":
        return JsonResponse({"error": "method not allowed"}, status=405)

    book_agg = Book.objects.aggregate(
        total_books=Count("id"),
        total_pages=Sum("pages"),
        avg_price=Avg("price"),
        min_price=Min("price"),
        max_price=Max("price"),
        avg_rating=Avg("rating"),
    )
    status_rows = (
        Book.objects.values("status")
        .annotate(count=Count("id"))
        .order_by("status")
    )
    by_status = {row["status"]: row["count"] for row in status_rows}

    return JsonResponse(
        {
            "total_books": book_agg["total_books"] or 0,
            "total_authors": Author.objects.count(),
            "total_publishers": Publisher.objects.count(),
            "total_tags": Tag.objects.count(),
            "total_reviews": Review.objects.count(),
            "total_pages": book_agg["total_pages"] or 0,
            "avg_price": f"{book_agg['avg_price']:.2f}" if book_agg["avg_price"] is not None else "0.00",
            "min_price": f"{book_agg['min_price']:.2f}" if book_agg["min_price"] is not None else "0.00",
            "max_price": f"{book_agg['max_price']:.2f}" if book_agg["max_price"] is not None else "0.00",
            "avg_rating": round(float(book_agg["avg_rating"] or 0.0), 4),
            "by_status": by_status,
        }
    )
