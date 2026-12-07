// Package service provides the bookstore domain service layer backed by Gjango.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/jlmorton/gjango/db/conn"
	"github.com/jlmorton/gjango/db/dberr"
	"github.com/jlmorton/gjango/db/types"
	"github.com/jlmorton/gjango/examples/bookstore/go_app/models"
	"github.com/jlmorton/gjango/orm"
)

// ErrInvalidInput indicates a client validation error.
var ErrInvalidInput = errors.New("invalid input")

// ErrNotFound indicates a requested entity does not exist.
var ErrNotFound = errors.New("not found")

// ErrConflict indicates a unique/check constraint conflict.
var ErrConflict = errors.New("conflict")

// Service encapsulates bookstore catalog operations over a Gjango *conn.DB.
type Service struct {
	db             *conn.DB
	onCommitEvents atomic.Int64
}

// New constructs a Service using db.
func New(db *conn.DB) *Service {
	return &Service{db: db}
}

// OnCommitCount returns the number of committed transactions observed via conn.OnCommit.
func (s *Service) OnCommitCount() int64 {
	return s.onCommitEvents.Load()
}

// AuthorDTO represents serialized Author metadata.
type AuthorDTO struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Country   string `json:"country"`
	Bio       string `json:"bio,omitempty"`
	BirthYear *int64 `json:"birth_year,omitempty"`
}

// PublisherDTO represents serialized Publisher metadata.
type PublisherDTO struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	City    string `json:"city"`
	Website string `json:"website,omitempty"`
}

// TagDTO represents serialized Tag metadata.
type TagDTO struct {
	ID    int64  `json:"id"`
	Slug  string `json:"slug"`
	Label string `json:"label"`
}

// BookDTO represents serialized Book data with relations and query annotations.
type BookDTO struct {
	ID              int64          `json:"id"`
	Title           string         `json:"title"`
	ISBN            string         `json:"isbn"`
	Author          AuthorDTO      `json:"author"`
	Publisher       PublisherDTO   `json:"publisher"`
	Tags            []TagDTO       `json:"tags"`
	Price           string         `json:"price"`
	Pages           int64          `json:"pages"`
	PublishedDate   string         `json:"published_date"`
	Rating          float64        `json:"rating"`
	Status          string         `json:"status"`
	Metadata        map[string]any `json:"metadata"`
	ReviewCount     int            `json:"review_count"`
	PriceTier       string         `json:"price_tier,omitempty"`
	AuthorPriceRank int64          `json:"author_price_rank,omitempty"`
}

// ReviewDTO represents serialized Review data.
type ReviewDTO struct {
	ID           int64   `json:"id"`
	BookID       int64   `json:"book_id"`
	ReviewerName string  `json:"reviewer_name"`
	Score        int64   `json:"score"`
	Body         string  `json:"body"`
	CreatedAt    string  `json:"created_at"`
	BookRating   float64 `json:"book_rating"`
}

// AuthorSummaryMetrics holds aggregated book/review metrics for an Author.
type AuthorSummaryMetrics struct {
	BookCount   int64   `json:"book_count"`
	TotalPages  int64   `json:"total_pages"`
	AvgPrice    string  `json:"avg_price"`
	AvgRating   float64 `json:"avg_rating"`
	ReviewCount int64   `json:"review_count"`
}

// AuthorSummaryDTO is returned by GetAuthorSummary.
type AuthorSummaryDTO struct {
	Author  AuthorDTO            `json:"author"`
	Summary AuthorSummaryMetrics `json:"summary"`
	Books   []BookDTO            `json:"books"`
}

// StatsDTO holds catalog-wide aggregate statistics.
type StatsDTO struct {
	TotalBooks      int64            `json:"total_books"`
	PublishedBooks  int64            `json:"published_books"`
	TotalAuthors    int64            `json:"total_authors"`
	TotalPublishers int64            `json:"total_publishers"`
	TotalTags       int64            `json:"total_tags"`
	TotalReviews    int64            `json:"total_reviews"`
	TotalPages      int64            `json:"total_pages"`
	AvgPrice        string           `json:"avg_price"`
	MinPrice        string           `json:"min_price"`
	MaxPrice        string           `json:"max_price"`
	AvgRating       float64          `json:"avg_rating"`
	ByStatus        map[string]int64 `json:"by_status"`
}

// ListBooksFilter controls filtering for ListBooks.
type ListBooksFilter struct {
	Status   string
	AuthorID int64
	TagSlug  string
	Search   string
	MinPrice *types.Decimal
	MaxPrice *types.Decimal
}

// CreateBookInput holds payload fields for CreateBook.
type CreateBookInput struct {
	Title         string         `json:"title"`
	ISBN          string         `json:"isbn"`
	AuthorID      int64          `json:"author_id"`
	PublisherID   int64          `json:"publisher_id"`
	TagSlugs      []string       `json:"tag_slugs"`
	Price         string         `json:"price"`
	Pages         int64          `json:"pages"`
	PublishedDate string         `json:"published_date"`
	Rating        float64        `json:"rating"`
	Status        string         `json:"status"`
	Metadata      map[string]any `json:"metadata"`
}

// CreateReviewInput holds payload fields for AddReview.
type CreateReviewInput struct {
	ReviewerName string `json:"reviewer_name"`
	Score        int64  `json:"score"`
	Body         string `json:"body"`
}

// ListBooks queries books with SelectRelated, PrefetchRelated, Case/When price tiers,
// and Window DenseRank per author.
func (s *Service) ListBooks(ctx context.Context, filter ListBooksFilter) ([]BookDTO, error) {
	qs := models.BookObjects(s.db).
		SelectRelated("author", "publisher").
		PrefetchRelated("tags", "reviews")

	if filter.Status != "" {
		qs = qs.Filter(models.BookFields.Status.Exact(filter.Status))
	}
	if filter.AuthorID > 0 {
		qs = qs.Filter(models.BookFields.AuthorID.Exact(filter.AuthorID))
	}
	if filter.TagSlug != "" {
		qs = qs.Filter(orm.KV{"tags__slug": filter.TagSlug})
	}
	if filter.MinPrice != nil {
		qs = qs.Filter(models.BookFields.Price.Gte(*filter.MinPrice))
	}
	if filter.MaxPrice != nil {
		qs = qs.Filter(models.BookFields.Price.Lte(*filter.MaxPrice))
	}
	if strings.TrimSpace(filter.Search) != "" {
		term := strings.TrimSpace(filter.Search)
		q := orm.Q(models.BookFields.Title.IContains(term)).
			Or(orm.Q(models.BookFields.Author.Rel("name").IContains(term)))
		qs = qs.Filter(q)
	}

	premiumThreshold, _ := types.ParseDecimal("40.00")
	standardThreshold, _ := types.ParseDecimal("20.00")
	priceTier := orm.NewCase(
		[]*orm.When{
			orm.NewWhen(models.BookFields.Price.Gte(premiumThreshold), "premium"),
			orm.NewWhen(models.BookFields.Price.Gte(standardThreshold), "standard"),
		},
		"budget",
		orm.NewCharField("", orm.WithMaxLength(16)),
	)
	authorPriceRank := orm.NewWindow(
		orm.DenseRank(),
		orm.WithPartitionBy(models.BookFields.AuthorID.F()),
		orm.WithWindowOrderBy(models.BookFields.Price.Desc(), models.BookFields.ID.Asc()),
	)

	books, err := qs.
		Annotate(map[string]orm.Expression{
			"price_tier":        priceTier,
			"author_price_rank": authorPriceRank,
		}).
		OrderBy(models.BookFields.PublishedDate.Desc(), models.BookFields.Title.Asc()).
		Fetch(ctx)
	if err != nil {
		return nil, mapORMError(err)
	}

	out := make([]BookDTO, 0, len(books))
	for _, b := range books {
		dto, err := s.serializeBook(ctx, b)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, nil
}

// CreateBook creates a new Book inside conn.Atomic, attaches tags inside a nested savepoint,
// and registers a conn.OnCommit callback.
func (s *Service) CreateBook(ctx context.Context, in CreateBookInput) (*BookDTO, error) {
	if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.ISBN) == "" {
		return nil, fmt.Errorf("%w: title and isbn are required", ErrInvalidInput)
	}
	if in.Pages <= 0 {
		return nil, fmt.Errorf("%w: pages must be > 0", ErrInvalidInput)
	}
	price, err := types.ParseDecimal(strings.TrimSpace(in.Price))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid price %q: %v", ErrInvalidInput, in.Price, err)
	}
	if price.IsNegative() {
		return nil, fmt.Errorf("%w: price must be >= 0", ErrInvalidInput)
	}
	pubDate, err := types.ParseDate(strings.TrimSpace(in.PublishedDate))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid published_date %q: %v", ErrInvalidInput, in.PublishedDate, err)
	}

	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "draft"
	}
	switch status {
	case "draft", "published", "archived":
	default:
		return nil, fmt.Errorf("%w: invalid status %q", ErrInvalidInput, status)
	}

	var createdID int64
	err = conn.Atomic(ctx, s.db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		author, err := models.AuthorObjects(s.db).Get(txCtx, models.AuthorFields.ID.Exact(in.AuthorID))
		if err != nil {
			return mapORMError(err)
		}
		publisher, err := models.PublisherObjects(s.db).Get(txCtx, models.PublisherFields.ID.Exact(in.PublisherID))
		if err != nil {
			return mapORMError(err)
		}

		book := models.NewBook()
		book.Title = in.Title
		book.Isbn = in.ISBN
		book.SetAuthor(author)
		book.SetPublisher(publisher)
		book.Price = price
		book.Pages = in.Pages
		book.PublishedDate = pubDate
		book.Rating = in.Rating
		book.Status = status
		if in.Metadata != nil {
			book.Metadata = in.Metadata
		} else {
			book.Metadata = map[string]any{}
		}

		if err := book.Save(txCtx, s.db); err != nil {
			return mapORMError(err)
		}
		createdID = book.ID

		if len(in.TagSlugs) > 0 {
			// Demonstrate nested savepoint inside Atomic for M2M tag attachment.
			if err := conn.Atomic(txCtx, s.db, conn.AtomicOptions{}, func(spCtx context.Context) error {
				tags, err := models.TagObjects(s.db).
					Filter(models.TagFields.Slug.In(in.TagSlugs...)).
					Fetch(spCtx)
				if err != nil {
					return mapORMError(err)
				}
				if len(tags) > 0 {
					tagMgr, err := book.Tags(s.db)
					if err != nil {
						return err
					}
					rawTags := make([]any, len(tags))
					for i, tg := range tags {
						rawTags[i] = tg
					}
					if err := tagMgr.Add(spCtx, rawTags...); err != nil {
						return mapORMError(err)
					}
				}
				return nil
			}); err != nil {
				return err
			}
		}

		conn.OnCommit(txCtx, s.db, func() {
			s.onCommitEvents.Add(1)
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	return s.GetBookByID(ctx, createdID)
}

// GetBookByID fetches a single Book with SelectRelated + PrefetchRelated.
func (s *Service) GetBookByID(ctx context.Context, bookID int64) (*BookDTO, error) {
	books, err := models.BookObjects(s.db).
		Filter(models.BookFields.ID.Exact(bookID)).
		SelectRelated("author", "publisher").
		PrefetchRelated("tags", "reviews").
		Fetch(ctx)
	if err != nil {
		return nil, mapORMError(err)
	}
	if len(books) == 0 {
		return nil, ErrNotFound
	}
	dto, err := s.serializeBook(ctx, books[0])
	if err != nil {
		return nil, err
	}
	return &dto, nil
}

// UpdateBookTagsAndFields demonstrates M2M Add/Remove and partial WithUpdateFields Save inside Atomic.
func (s *Service) UpdateBookTagsAndFields(
	ctx context.Context,
	bookID int64,
	newPrice *types.Decimal,
	newStatus *string,
	addTagSlugs []string,
	removeTagSlugs []string,
) (*BookDTO, error) {
	err := conn.Atomic(ctx, s.db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		book, err := models.BookObjects(s.db).Get(txCtx, models.BookFields.ID.Exact(bookID))
		if err != nil {
			return mapORMError(err)
		}

		var updateFields []string
		if newPrice != nil {
			book.Price = *newPrice
			updateFields = append(updateFields, "price")
		}
		if newStatus != nil {
			book.Status = *newStatus
			updateFields = append(updateFields, "status")
		}
		if len(updateFields) > 0 {
			if err := book.Save(txCtx, s.db, orm.WithUpdateFields(updateFields...)); err != nil {
				return mapORMError(err)
			}
		}

		tagMgr, err := book.Tags(s.db)
		if err != nil {
			return err
		}
		if len(addTagSlugs) > 0 {
			addTags, err := models.TagObjects(s.db).Filter(models.TagFields.Slug.In(addTagSlugs...)).Fetch(txCtx)
			if err != nil {
				return mapORMError(err)
			}
			if len(addTags) > 0 {
				raw := make([]any, len(addTags))
				for i, t := range addTags {
					raw[i] = t
				}
				if err := tagMgr.Add(txCtx, raw...); err != nil {
					return mapORMError(err)
				}
			}
		}
		if len(removeTagSlugs) > 0 {
			remTags, err := models.TagObjects(s.db).Filter(models.TagFields.Slug.In(removeTagSlugs...)).Fetch(txCtx)
			if err != nil {
				return mapORMError(err)
			}
			if len(remTags) > 0 {
				raw := make([]any, len(remTags))
				for i, t := range remTags {
					raw[i] = t
				}
				if err := tagMgr.Remove(txCtx, raw...); err != nil {
					return mapORMError(err)
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetBookByID(ctx, bookID)
}

// AddReview inserts a Review and updates Book.Rating using WithUpdateFields inside conn.Atomic.
func (s *Service) AddReview(ctx context.Context, bookID int64, in CreateReviewInput) (*ReviewDTO, error) {
	if strings.TrimSpace(in.ReviewerName) == "" {
		return nil, fmt.Errorf("%w: reviewer_name is required", ErrInvalidInput)
	}
	if in.Score < 1 || in.Score > 5 {
		return nil, fmt.Errorf("%w: score must be between 1 and 5", ErrInvalidInput)
	}

	var rev *models.Review
	var newBookRating float64
	err := conn.Atomic(ctx, s.db, conn.AtomicOptions{}, func(txCtx context.Context) error {
		book, err := models.BookObjects(s.db).Get(txCtx, models.BookFields.ID.Exact(bookID))
		if err != nil {
			return mapORMError(err)
		}

		rev = models.NewReview()
		rev.SetBook(book)
		rev.ReviewerName = in.ReviewerName
		rev.Score = in.Score
		rev.Body = in.Body
		if err := rev.Save(txCtx, s.db); err != nil {
			return mapORMError(err)
		}

		agg, err := models.ReviewObjects(s.db).
			Filter(models.ReviewFields.BookID.Exact(bookID)).
			Aggregate(txCtx, map[string]orm.Expression{
				"avg_score": orm.Avg("score"),
			})
		if err != nil {
			return mapORMError(err)
		}
		newBookRating = round4(toFloat64(agg["avg_score"]))
		book.Rating = newBookRating
		if err := book.Save(txCtx, s.db, orm.WithUpdateFields("rating")); err != nil {
			return mapORMError(err)
		}

		conn.OnCommit(txCtx, s.db, func() {
			s.onCommitEvents.Add(1)
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &ReviewDTO{
		ID:           rev.ID,
		BookID:       bookID,
		ReviewerName: rev.ReviewerName,
		Score:        rev.Score,
		Body:         rev.Body,
		CreatedAt:    rev.CreatedAt.UTC().Format("2006-01-02T15:04:05.000000Z"),
		BookRating:   newBookRating,
	}, nil
}

// GetAuthorSummary returns Author metadata, aggregated metrics, and ranked books.
func (s *Service) GetAuthorSummary(ctx context.Context, authorID int64) (*AuthorSummaryDTO, error) {
	author, err := models.AuthorObjects(s.db).Get(ctx, models.AuthorFields.ID.Exact(authorID))
	if err != nil {
		return nil, mapORMError(err)
	}

	agg, err := models.BookObjects(s.db).
		Filter(models.BookFields.AuthorID.Exact(authorID)).
		Aggregate(ctx, map[string]orm.Expression{
			"book_count":  orm.Count("id"),
			"total_pages": orm.Sum("pages", orm.WithAggDefault(0)),
			"avg_price":   orm.Avg("price"),
			"avg_rating":  orm.Avg("rating"),
		})
	if err != nil {
		return nil, mapORMError(err)
	}

	reviewCount, err := models.ReviewObjects(s.db).
		Filter(orm.KV{"book__author_id": authorID}).
		Count(ctx)
	if err != nil {
		return nil, mapORMError(err)
	}

	books, err := s.ListBooks(ctx, ListBooksFilter{AuthorID: authorID})
	if err != nil {
		return nil, err
	}

	return &AuthorSummaryDTO{
		Author: AuthorDTO{
			ID:        author.ID,
			Name:      author.Name,
			Country:   author.Country,
			Bio:       author.Bio,
			BirthYear: author.BirthYear.Ptr(),
		},
		Summary: AuthorSummaryMetrics{
			BookCount:   toInt64(agg["book_count"]),
			TotalPages:  toInt64(agg["total_pages"]),
			AvgPrice:    toDecimalString(agg["avg_price"]),
			AvgRating:   round4(toFloat64(agg["avg_rating"])),
			ReviewCount: reviewCount,
		},
		Books: books,
	}, nil
}

// GetStats returns catalog-wide aggregate statistics using Aggregate and Values+Annotate.
func (s *Service) GetStats(ctx context.Context) (*StatsDTO, error) {
	bookAgg, err := models.BookObjects(s.db).Aggregate(ctx, map[string]orm.Expression{
		"total_books":     orm.Count("id"),
		"published_books": orm.Count("id", orm.WithFilter(orm.Q(models.BookFields.Status.Exact("published")))),
		"total_pages":     orm.Sum("pages", orm.WithAggDefault(0)),
		"avg_price":       orm.Avg("price"),
		"min_price":       orm.Min("price"),
		"max_price":       orm.Max("price"),
		"avg_rating":      orm.Avg("rating"),
	})
	if err != nil {
		return nil, mapORMError(err)
	}

	statusRows, err := models.BookObjects(s.db).
		ValuesQuery("status").
		Annotate(map[string]orm.Expression{"count": orm.Count("id")}).
		OrderBy("status").
		Maps(ctx)
	if err != nil {
		return nil, mapORMError(err)
	}
	byStatus := make(map[string]int64, len(statusRows))
	for _, row := range statusRows {
		st, _ := row["status"].(string)
		byStatus[st] = toInt64(row["count"])
	}

	totalAuthors, err := models.AuthorObjects(s.db).Count(ctx)
	if err != nil {
		return nil, mapORMError(err)
	}
	totalPublishers, err := models.PublisherObjects(s.db).Count(ctx)
	if err != nil {
		return nil, mapORMError(err)
	}
	totalTags, err := models.TagObjects(s.db).Count(ctx)
	if err != nil {
		return nil, mapORMError(err)
	}
	totalReviews, err := models.ReviewObjects(s.db).Count(ctx)
	if err != nil {
		return nil, mapORMError(err)
	}

	return &StatsDTO{
		TotalBooks:      toInt64(bookAgg["total_books"]),
		PublishedBooks:  toInt64(bookAgg["published_books"]),
		TotalAuthors:    totalAuthors,
		TotalPublishers: totalPublishers,
		TotalTags:       totalTags,
		TotalReviews:    totalReviews,
		TotalPages:      toInt64(bookAgg["total_pages"]),
		AvgPrice:        toDecimalString(bookAgg["avg_price"]),
		MinPrice:        toDecimalString(bookAgg["min_price"]),
		MaxPrice:        toDecimalString(bookAgg["max_price"]),
		AvgRating:       round4(toFloat64(bookAgg["avg_rating"])),
		ByStatus:        byStatus,
	}, nil
}

// DeleteAuthorCascade deletes an Author and all cascading Books, Reviews, and M2M links.
func (s *Service) DeleteAuthorCascade(ctx context.Context, authorID int64) (int64, map[string]int64, error) {
	author, err := models.AuthorObjects(s.db).Get(ctx, models.AuthorFields.ID.Exact(authorID))
	if err != nil {
		return 0, nil, mapORMError(err)
	}
	total, byModel, err := author.Delete(ctx, s.db)
	if err != nil {
		return 0, nil, mapORMError(err)
	}
	return total, byModel, nil
}

func (s *Service) serializeBook(ctx context.Context, b *models.Book) (BookDTO, error) {
	author := b.CachedAuthor()
	if author == nil {
		var err error
		author, err = b.Author(ctx, s.db)
		if err != nil {
			return BookDTO{}, mapORMError(err)
		}
	}
	publisher := b.CachedPublisher()
	if publisher == nil {
		var err error
		publisher, err = b.Publisher(ctx, s.db)
		if err != nil {
			return BookDTO{}, mapORMError(err)
		}
	}

	tagMgr, err := b.Tags(s.db)
	if err != nil {
		return BookDTO{}, err
	}
	tagModels, err := tagMgr.Fetch(ctx)
	if err != nil {
		return BookDTO{}, mapORMError(err)
	}
	tags := make([]TagDTO, 0, len(tagModels))
	for _, tm := range tagModels {
		if tg, ok := tm.(*models.Tag); ok {
			tags = append(tags, TagDTO{ID: tg.ID, Slug: tg.Slug, Label: tg.Label})
		}
	}
	sort.Slice(tags, func(i, j int) bool { return tags[i].Slug < tags[j].Slug })

	revMgr, err := b.Reviews(s.db)
	if err != nil {
		return BookDTO{}, err
	}
	revModels, err := revMgr.Fetch(ctx)
	if err != nil {
		return BookDTO{}, mapORMError(err)
	}

	var priceTier string
	if rawTier, ok := b.State().GetAnnotation("price_tier"); ok && rawTier != nil {
		priceTier = fmt.Sprint(rawTier)
	}
	var rank int64
	if rawRank, ok := b.State().GetAnnotation("author_price_rank"); ok && rawRank != nil {
		rank = toInt64(rawRank)
	}

	return BookDTO{
		ID:    b.ID,
		Title: b.Title,
		ISBN:  b.Isbn,
		Author: AuthorDTO{
			ID:        author.ID,
			Name:      author.Name,
			Country:   author.Country,
			Bio:       author.Bio,
			BirthYear: author.BirthYear.Ptr(),
		},
		Publisher: PublisherDTO{
			ID:      publisher.ID,
			Name:    publisher.Name,
			City:    publisher.City,
			Website: publisher.Website,
		},
		Tags:            tags,
		Price:           b.Price.StringFixed(2),
		Pages:           b.Pages,
		PublishedDate:   b.PublishedDate.String(),
		Rating:          b.Rating,
		Status:          b.Status,
		Metadata:        normalizeJSONMap(b.Metadata),
		ReviewCount:     len(revModels),
		PriceTier:       priceTier,
		AuthorPriceRank: rank,
	}, nil
}

func normalizeJSONMap(v any) map[string]any {
	if v == nil {
		return map[string]any{}
	}
	switch m := v.(type) {
	case map[string]any:
		return m
	case []byte:
		var out map[string]any
		if err := json.Unmarshal(m, &out); err == nil && out != nil {
			return out
		}
	case string:
		var out map[string]any
		if err := json.Unmarshal([]byte(m), &out); err == nil && out != nil {
			return out
		}
	}
	return map[string]any{}
}

func mapORMError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, dberr.ErrObjectDoesNotExist) {
		return ErrNotFound
	}
	if errors.Is(err, dberr.ErrIntegrity) {
		return fmt.Errorf("%w: %v", ErrConflict, err)
	}
	return err
}

func toInt64(v any) int64 {
	if v == nil {
		return 0
	}
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case int32:
		return int64(x)
	case float64:
		return int64(x)
	case float32:
		return int64(x)
	case types.Decimal:
		return x.IntPart()
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil {
			return n
		}
	case []byte:
		if n, err := strconv.ParseInt(strings.TrimSpace(string(x)), 10, 64); err == nil {
			return n
		}
	}
	return 0
}

func toFloat64(v any) float64 {
	if v == nil {
		return 0
	}
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int64:
		return float64(x)
	case int:
		return float64(x)
	case types.Decimal:
		f, _ := x.Float64()
		return f
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return f
		}
	case []byte:
		if f, err := strconv.ParseFloat(strings.TrimSpace(string(x)), 64); err == nil {
			return f
		}
	}
	return 0
}

func toDecimalString(v any) string {
	if v == nil {
		return "0.00"
	}
	switch x := v.(type) {
	case types.Decimal:
		return x.StringFixed(2)
	case string:
		if d, err := types.ParseDecimal(strings.TrimSpace(x)); err == nil {
			return d.StringFixed(2)
		}
	case []byte:
		if d, err := types.ParseDecimal(strings.TrimSpace(string(x))); err == nil {
			return d.StringFixed(2)
		}
	case float64:
		return fmt.Sprintf("%.2f", x)
	case int64:
		return fmt.Sprintf("%d.00", x)
	case int:
		return fmt.Sprintf("%d.00", x)
	}
	return "0.00"
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
