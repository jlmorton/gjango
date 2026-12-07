"""URL configuration for bookstore_proj."""
from django.urls import path

from catalog import views

urlpatterns = [
    path("api/books", views.books_collection, name="books-collection"),
    path("api/authors/<int:author_id>/summary", views.author_summary, name="author-summary"),
    path("api/books/<int:book_id>/reviews", views.book_reviews, name="book-reviews"),
    path("api/stats", views.catalog_stats, name="catalog-stats"),
]
