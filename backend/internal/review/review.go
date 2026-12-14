// Package review implements station reviews: a public, paginated list per station with a
// rating breakdown, and one editable review per signed-in user per station.
package review

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
)

// Public is a review as shown to everyone. Authors appear as "First L." only.
type Public struct {
	ID        uuid.UUID `json:"id"`
	Rating    int16     `json:"rating"`
	Comment   *string   `json:"comment"`
	Author    string    `json:"author"`
	IsMine    bool      `json:"is_mine"`
	CreatedAt time.Time `json:"created_at"`
	Edited    bool      `json:"edited"`
}

// Mine is the caller's own review, including moderation status.
type Mine struct {
	ID        uuid.UUID `json:"id"`
	StationID uuid.UUID `json:"station_id"`
	Rating    int16     `json:"rating"`
	Comment   *string   `json:"comment"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type StationReviews struct {
	httpx.List[Public]
	// Breakdown maps star rating ("1".."5") to the number of published reviews.
	Breakdown map[string]int32 `json:"breakdown"`
}

type Input struct {
	Rating  int16   `json:"rating" validate:"required,gte=1,lte=5"`
	Comment *string `json:"comment" validate:"omitempty,max=2000"`
}

// DisplayName turns "Nimal Perera" into "Nimal P." to avoid exposing full names.
func DisplayName(full string) string {
	parts := strings.Fields(full)
	if len(parts) == 0 {
		return "ChargeSpot driver"
	}
	if len(parts) == 1 {
		return parts[0]
	}
	r, _ := utf8.DecodeRuneInString(parts[len(parts)-1])
	return parts[0] + " " + strings.ToUpper(string(r)) + "."
}

type Service struct{ store *db.Store }

func NewService(store *db.Store) *Service { return &Service{store: store} }

func (s *Service) ensureStation(ctx context.Context, id uuid.UUID) error {
	ok, err := s.store.StationExists(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("Station")
	}
	return nil
}

func (s *Service) List(ctx context.Context, stationID uuid.UUID, viewer *uuid.UUID, p httpx.Page) (StationReviews, error) {
	if err := s.ensureStation(ctx, stationID); err != nil {
		return StationReviews{}, err
	}
	rows, err := s.store.ListStationReviews(ctx, db.ListStationReviewsParams{StationID: stationID, Lim: p.Limit(), Off: p.Offset()})
	if err != nil {
		return StationReviews{}, err
	}
	total, err := s.store.CountStationReviews(ctx, stationID)
	if err != nil {
		return StationReviews{}, err
	}
	counts, err := s.store.StationRatingBreakdown(ctx, stationID)
	if err != nil {
		return StationReviews{}, err
	}
	out := make([]Public, 0, len(rows))
	for _, r := range rows {
		out = append(out, Public{
			ID: r.ID, Rating: r.Rating, Comment: r.Comment, Author: DisplayName(r.FullName),
			IsMine:    viewer != nil && *viewer == r.UserID,
			CreatedAt: r.CreatedAt, Edited: r.UpdatedAt.Sub(r.CreatedAt) > time.Minute,
		})
	}
	bd := map[string]int32{"1": 0, "2": 0, "3": 0, "4": 0, "5": 0}
	for _, c := range counts {
		bd[string(rune('0'+c.Rating))] = c.Count
	}
	return StationReviews{List: httpx.NewList(out, p, total), Breakdown: bd}, nil
}

func toMine(r db.Review) Mine {
	return Mine{ID: r.ID, StationID: r.StationID, Rating: r.Rating, Comment: r.Comment, Status: r.Status, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// GetMine returns the caller's review for a station, or (nil, nil) if there is none.
func (s *Service) GetMine(ctx context.Context, userID, stationID uuid.UUID) (*Mine, error) {
	r, err := s.store.GetUserReview(ctx, db.GetUserReviewParams{UserID: userID, StationID: stationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m := toMine(r)
	return &m, nil
}

// Save creates or replaces the caller's review (one per station). Empty comments become NULL.
func (s *Service) Save(ctx context.Context, userID, stationID uuid.UUID, in Input) (Mine, error) {
	if in.Comment != nil {
		t := strings.TrimSpace(*in.Comment)
		in.Comment = &t
		if t == "" {
			in.Comment = nil
		}
	}
	if err := httpx.Validate(in); err != nil {
		return Mine{}, err
	}
	if err := s.ensureStation(ctx, stationID); err != nil {
		return Mine{}, err
	}
	r, err := s.store.UpsertReview(ctx, db.UpsertReviewParams{UserID: userID, StationID: stationID, Rating: in.Rating, Comment: in.Comment})
	if err != nil {
		return Mine{}, err
	}
	return toMine(r), nil
}

func (s *Service) Delete(ctx context.Context, userID, stationID uuid.UUID) error {
	n, err := s.store.DeleteUserReview(ctx, db.DeleteUserReviewParams{UserID: userID, StationID: stationID})
	if err != nil {
		return err
	}
	if n == 0 {
		return httpx.NotFound("Review")
	}
	return nil
}

type Handler struct {
	svc    *Service
	userID func(*gin.Context) uuid.UUID
}

func NewHandler(svc *Service, userID func(*gin.Context) uuid.UUID) *Handler {
	return &Handler{svc: svc, userID: userID}
}

// RegisterPublic mounts GET /stations/:id/reviews on a group with optional auth.
func (h *Handler) RegisterPublic(rg *gin.RouterGroup) {
	rg.GET("/stations/:id/reviews", h.list)
}

// RegisterMe mounts the caller's own review endpoints on an authenticated group.
func (h *Handler) RegisterMe(rg *gin.RouterGroup) {
	rg.GET("/me/reviews/:station_id", h.getMine)
	rg.PUT("/me/reviews/:station_id", h.save)
	rg.DELETE("/me/reviews/:station_id", h.remove)
}

func (h *Handler) list(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "id", "Station")
	if !ok {
		return
	}
	var viewer *uuid.UUID
	if uid := h.userID(c); uid != uuid.Nil {
		viewer = &uid
	}
	res, err := h.svc.List(c.Request.Context(), id, viewer, httpx.ParsePage(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) getMine(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "station_id", "Station")
	if !ok {
		return
	}
	m, err := h.svc.GetMine(c.Request.Context(), h.userID(c), id)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if m == nil {
		httpx.Fail(c, httpx.NotFound("Review"))
		return
	}
	c.JSON(http.StatusOK, m)
}

func (h *Handler) save(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "station_id", "Station")
	if !ok {
		return
	}
	var in Input
	if err := httpx.BindJSON(c, &in); err != nil {
		httpx.Fail(c, err)
		return
	}
	m, err := h.svc.Save(c.Request.Context(), h.userID(c), id, in)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, m)
}

func (h *Handler) remove(c *gin.Context) {
	id, ok := httpx.ParamUUID(c, "station_id", "Station")
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), h.userID(c), id); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
