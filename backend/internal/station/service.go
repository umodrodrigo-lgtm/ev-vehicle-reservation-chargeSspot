// Package station provides station search (PostGIS), station detail with live charger
// status and compatibility, cities, connector types and favorites.
package station

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/charger"
	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/vehicle"
)

const (
	DefaultRadiusKM = 25.0
	MaxRadiusKM     = 300.0
)

// Summary is a station in search results / on the map.
type Summary struct {
	ID                 uuid.UUID       `json:"id"`
	Name               string          `json:"name"`
	Description        *string         `json:"description"`
	Address            string          `json:"address"`
	City               string          `json:"city"`
	Lat                float64         `json:"lat"`
	Lng                float64         `json:"lng"`
	OpeningHours       json.RawMessage `json:"opening_hours"`
	IsOpenNow          bool            `json:"is_open_now"`
	Amenities          []string        `json:"amenities"`
	Images             []string        `json:"images"`
	Phone              *string         `json:"phone"`
	AvgRating          float64         `json:"avg_rating"`
	ReviewCount        int32           `json:"review_count"`
	DistanceM          *float64        `json:"distance_m"`
	Connectors         []string        `json:"connectors"`
	MaxPowerKW         float64         `json:"max_power_kw"`
	HasAC              bool            `json:"has_ac"`
	HasDC              bool            `json:"has_dc"`
	ChargersTotal      int32           `json:"chargers_total"`
	ChargersAvailable  int32           `json:"chargers_available"`
	ChargersCompatible *int32          `json:"chargers_compatible"` // only when a vehicle was given
	IsFavorite         bool            `json:"is_favorite"`
}

// Detail is a station with its chargers.
type Detail struct {
	Summary
	Chargers []charger.View `json:"chargers"`
}

// SearchInput holds parsed query parameters.
type SearchInput struct {
	Lat, Lng      *float64
	RadiusKM      *float64
	Q, City       string
	Connectors    []string // requested connector codes
	Current       string   // AC | DC | ""
	MinPowerKW    *float64
	OpenNow       bool
	AvailableNow  bool
	FavoritesOnly bool
	UserID        *uuid.UUID
	Spec          *vehicle.Spec // compatibility filter (rule 2)
	Page          httpx.Page
	At            time.Time
}

type Service struct {
	store    *db.Store
	chargers *charger.Service
}

func NewService(store *db.Store, chargers *charger.Service) *Service {
	return &Service{store: store, chargers: chargers}
}

// effectiveFilters merges requested filters with vehicle compatibility. It returns ok=false
// when the combination can never match (e.g. DC requested for an AC-only car).
func effectiveFilters(in SearchInput) (connectors []string, current string, ok bool) {
	connectors = upperAll(in.Connectors)
	current = in.Current
	if in.Spec == nil {
		return connectors, current, true
	}
	if len(connectors) == 0 {
		connectors = slices.Clone(in.Spec.Connectors)
	} else {
		connectors = vehicle.SharedConnectors(in.Spec.Connectors, connectors)
	}
	if len(connectors) == 0 {
		return nil, "", false
	}
	if in.Spec.MaxDCPowerKW == nil { // car cannot DC charge
		if current == "DC" {
			return nil, "", false
		}
		current = "AC"
	}
	return connectors, current, true
}

func (s *Service) Search(ctx context.Context, in SearchInput) (httpx.List[Summary], error) {
	connectors, current, ok := effectiveFilters(in)
	if !ok {
		return httpx.NewList([]Summary{}, in.Page, 0), nil
	}

	var radiusM *float64
	if in.Lat != nil && in.Lng != nil {
		r := DefaultRadiusKM
		if in.RadiusKM != nil {
			r = math.Min(math.Max(*in.RadiusKM, 0.5), MaxRadiusKM)
		}
		r *= 1000
		radiusM = &r
	}
	var compat []string
	if in.Spec != nil {
		compat = connectors
	}
	nilIfEmpty := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	var connParam []string
	if len(connectors) > 0 {
		connParam = connectors
	}
	chargerFilter := len(connParam) > 0 || current != "" || in.MinPowerKW != nil || in.AvailableNow

	params := db.SearchStationsParams{
		At: in.At, Lat: in.Lat, Lng: in.Lng, UserID: in.UserID, CompatConnectors: compat,
		City: nilIfEmpty(in.City), Q: nilIfEmpty(strings.TrimSpace(in.Q)), RadiusM: radiusM,
		OpenNow: in.OpenNow, FavoritesOnly: in.FavoritesOnly, ChargerFilter: chargerFilter,
		CurrentType: nilIfEmpty(current), MinPowerKw: in.MinPowerKW, Connectors: connParam,
		AvailableNow: in.AvailableNow, Lim: in.Page.Limit(), Off: in.Page.Offset(),
	}
	rows, err := s.store.SearchStations(ctx, params)
	if err != nil {
		return httpx.List[Summary]{}, err
	}
	total, err := s.store.CountStations(ctx, db.CountStationsParams{
		City: params.City, Q: params.Q, Lat: params.Lat, Lng: params.Lng, RadiusM: params.RadiusM,
		OpenNow: params.OpenNow, At: params.At, FavoritesOnly: params.FavoritesOnly, UserID: params.UserID,
		ChargerFilter: params.ChargerFilter, CurrentType: params.CurrentType, MinPowerKw: params.MinPowerKw,
		Connectors: params.Connectors, AvailableNow: params.AvailableNow,
	})
	if err != nil {
		return httpx.List[Summary]{}, err
	}

	out := make([]Summary, 0, len(rows))
	for _, r := range rows {
		sm := Summary{
			ID: r.ID, Name: r.Name, Description: r.Description, Address: r.Address, City: r.City, Lat: r.Lat, Lng: r.Lng,
			OpeningHours: r.OpeningHours, IsOpenNow: r.IsOpenNow, Amenities: r.Amenities, Images: r.Images, Phone: r.Phone,
			AvgRating: r.AvgRating, ReviewCount: r.ReviewCount, DistanceM: roundPtr(r.DistanceM), Connectors: r.Connectors,
			MaxPowerKW: r.MaxPowerKw, HasAC: r.HasAc, HasDC: r.HasDc, ChargersTotal: r.ChargersTotal,
			ChargersAvailable: r.ChargersAvailable, IsFavorite: r.IsFavorite,
		}
		if in.Spec != nil {
			n := r.ChargersCompatible
			sm.ChargersCompatible = &n
		}
		out = append(out, sm)
	}
	return httpx.NewList(out, in.Page, total), nil
}

// Get returns a station with chargers. Disabled stations are hidden (404).
func (s *Service) Get(ctx context.Context, id uuid.UUID, userID *uuid.UUID, spec *vehicle.Spec, at time.Time) (Detail, error) {
	r, err := s.store.GetStation(ctx, db.GetStationParams{ID: id, At: at, UserID: userID})
	if err != nil {
		if db.IsNotFound(err) {
			return Detail{}, httpx.NotFound("Station")
		}
		return Detail{}, err
	}
	if r.Status != "active" {
		return Detail{}, httpx.NotFound("Station")
	}
	chargers, err := s.chargers.ListByStation(ctx, id, at, spec)
	if err != nil {
		return Detail{}, err
	}

	d := Detail{
		Summary: Summary{
			ID: r.ID, Name: r.Name, Description: r.Description, Address: r.Address, City: r.City, Lat: r.Lat, Lng: r.Lng,
			OpeningHours: r.OpeningHours, IsOpenNow: r.IsOpenNow, Amenities: r.Amenities, Images: r.Images, Phone: r.Phone,
			AvgRating: r.AvgRating, ReviewCount: r.ReviewCount, IsFavorite: r.IsFavorite, Connectors: []string{},
		},
		Chargers: chargers,
	}
	var compatible int32
	for _, c := range chargers {
		d.ChargersTotal++
		if c.LiveStatus == "available" {
			d.ChargersAvailable++
		}
		d.MaxPowerKW = math.Max(d.MaxPowerKW, c.PowerKW)
		d.HasAC = d.HasAC || c.CurrentType == "AC"
		d.HasDC = d.HasDC || c.CurrentType == "DC"
		for _, code := range c.Connectors {
			if !slices.Contains(d.Connectors, code) {
				d.Connectors = append(d.Connectors, code)
			}
		}
		if c.Compatibility != nil && c.Compatibility.Compatible {
			compatible++
		}
	}
	slices.Sort(d.Connectors)
	if spec != nil {
		d.ChargersCompatible = &compatible
	}
	return d, nil
}

type City struct {
	City         string `json:"city"`
	StationCount int32  `json:"station_count"`
}

func (s *Service) Cities(ctx context.Context) ([]City, error) {
	rows, err := s.store.ListCities(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]City, 0, len(rows))
	for _, r := range rows {
		out = append(out, City{City: r.City, StationCount: r.StationCount})
	}
	return out, nil
}

type ConnectorType struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	CurrentType string    `json:"current_type"`
}

func (s *Service) ConnectorTypes(ctx context.Context) ([]ConnectorType, error) {
	rows, err := s.store.ListConnectorTypes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ConnectorType, 0, len(rows))
	for _, r := range rows {
		out = append(out, ConnectorType{ID: r.ID, Code: r.Code, Name: r.Name, CurrentType: r.CurrentType})
	}
	return out, nil
}

func (s *Service) AddFavorite(ctx context.Context, userID, stationID uuid.UUID) error {
	ok, err := s.store.StationExists(ctx, stationID)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("Station")
	}
	return s.store.AddFavorite(ctx, db.AddFavoriteParams{UserID: userID, StationID: stationID})
}

func (s *Service) RemoveFavorite(ctx context.Context, userID, stationID uuid.UUID) error {
	return s.store.RemoveFavorite(ctx, db.RemoveFavoriteParams{UserID: userID, StationID: stationID})
}

func roundPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	r := math.Round(*v)
	return &r
}

func upperAll(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s = strings.ToUpper(strings.TrimSpace(s)); s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
