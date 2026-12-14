package vehicle

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/db"
	"github.com/chargespot/backend/internal/httpx"
)

const (
	maxVehiclesPerUser        = 10
	maxPendingRequestsPerUser = 5
)

var (
	ErrVehicleNotFound = httpx.NotFound("Vehicle")
	ErrVariantNotFound = httpx.NotFound("Vehicle variant")
	ErrVehicleInUse    = httpx.Conflict("vehicle_in_use",
		"This vehicle has an upcoming or active booking. Cancel it before removing the vehicle.")
	ErrPlateTaken = httpx.Conflict("plate_taken", "You already added a vehicle with this plate number.").
			WithDetails(map[string]any{"plate_no": "You already added a vehicle with this plate number."})
	ErrTooManyVehicles = httpx.New(http.StatusUnprocessableEntity, "vehicle_limit",
		"You can save up to 10 vehicles. Remove one to add another.")
	ErrTooManyRequests = httpx.New(http.StatusUnprocessableEntity, "request_limit",
		"You already have 5 pending requests. We'll review them soon.")

	plateRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9 \-]{1,13}[A-Z0-9]$`)
)

type Service struct{ store *db.Store }

func NewService(store *db.Store) *Service { return &Service{store: store} }

// ===== Catalog =====

func (s *Service) ListBrands(ctx context.Context) ([]Brand, error) {
	rows, err := s.store.ListBrands(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Brand, 0, len(rows))
	for _, r := range rows {
		out = append(out, Brand{ID: r.ID, Name: r.Name, LogoURL: r.LogoUrl, ModelCount: r.ModelCount})
	}
	return out, nil
}

func (s *Service) ListModels(ctx context.Context, brandID uuid.UUID) ([]Model, error) {
	if _, err := s.store.GetBrand(ctx, brandID); err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.NotFound("Brand")
		}
		return nil, err
	}
	rows, err := s.store.ListModelsByBrand(ctx, brandID)
	if err != nil {
		return nil, err
	}
	out := make([]Model, 0, len(rows))
	for _, r := range rows {
		out = append(out, Model{ID: r.ID, BrandID: r.BrandID, Name: r.Name, BodyType: r.BodyType, ImageURL: r.ImageUrl, VariantCount: r.VariantCount})
	}
	return out, nil
}

func (s *Service) ListVariants(ctx context.Context, modelID uuid.UUID) ([]Variant, error) {
	rows, err := s.store.ListVariantsByModel(ctx, modelID)
	if err != nil {
		return nil, err
	}
	out := make([]Variant, 0, len(rows))
	for _, r := range rows {
		out = append(out, Variant{
			ID: r.ID, ModelID: r.ModelID, VariantName: r.VariantName, YearFrom: r.YearFrom, YearTo: r.YearTo,
			BatteryCapacityKWh: r.BatteryCapacityKwh, UsableBatteryKWh: r.UsableBatteryKwh, MaxACPowerKW: r.MaxAcPowerKw,
			MaxDCPowerKW: r.MaxDcPowerKw, RangeKM: r.RangeKm, Connectors: r.Connectors,
		})
	}
	return out, nil
}

// GetVariant returns a variant with brand/model names; only active variants are visible.
func (s *Service) GetVariant(ctx context.Context, id uuid.UUID) (Variant, error) {
	r, err := s.store.GetVariantDetail(ctx, id)
	if err != nil {
		if db.IsNotFound(err) {
			return Variant{}, ErrVariantNotFound
		}
		return Variant{}, err
	}
	if !r.IsActive {
		return Variant{}, ErrVariantNotFound
	}
	brandID := r.BrandID
	return Variant{
		ID: r.ID, ModelID: r.ModelID, VariantName: r.VariantName, YearFrom: r.YearFrom, YearTo: r.YearTo,
		BatteryCapacityKWh: r.BatteryCapacityKwh, UsableBatteryKWh: r.UsableBatteryKwh, MaxACPowerKW: r.MaxAcPowerKw,
		MaxDCPowerKW: r.MaxDcPowerKw, RangeKM: r.RangeKm, Connectors: r.Connectors,
		BrandID: &brandID, BrandName: r.BrandName, ModelName: r.ModelName, BodyType: r.BodyType,
	}, nil
}

// ===== My vehicles =====

func (s *Service) ListMine(ctx context.Context, userID uuid.UUID) ([]UserVehicle, error) {
	rows, err := s.store.ListUserVehicles(ctx, db.ListUserVehiclesParams{UserID: userID})
	if err != nil {
		return nil, err
	}
	out := make([]UserVehicle, 0, len(rows))
	for _, r := range rows {
		out = append(out, userVehicleFromRow(r))
	}
	return out, nil
}

// GetMine returns one of the user's vehicles (404 if it belongs to someone else).
func (s *Service) GetMine(ctx context.Context, userID, id uuid.UUID) (UserVehicle, error) {
	rows, err := s.store.ListUserVehicles(ctx, db.ListUserVehiclesParams{UserID: userID, ID: &id})
	if err != nil {
		return UserVehicle{}, err
	}
	if len(rows) == 0 {
		return UserVehicle{}, ErrVehicleNotFound
	}
	return userVehicleFromRow(rows[0]), nil
}

type AddInput struct {
	VariantID uuid.UUID `json:"variant_id" validate:"required"`
	Nickname  *string   `json:"nickname" validate:"omitempty,max=40"`
	PlateNo   *string   `json:"plate_no" validate:"omitempty,max=15"`
	IsDefault bool      `json:"is_default"`
}

type UpdateInput struct {
	Nickname *string `json:"nickname" validate:"omitempty,max=40"`
	PlateNo  *string `json:"plate_no" validate:"omitempty,max=15"`
}

// NormalizePlate uppercases and tidies a plate ("cab 1234" -> "CAB 1234"); empty -> nil.
func NormalizePlate(p *string) (*string, error) {
	if p == nil {
		return nil, nil
	}
	v := strings.Join(strings.Fields(strings.ToUpper(*p)), " ")
	if v == "" {
		return nil, nil
	}
	if !plateRe.MatchString(v) {
		return nil, httpx.Validation(map[string]any{"plate_no": "Use letters, numbers, spaces or dashes (e.g. CAB-1234)."})
	}
	return &v, nil
}

func trimOrNil(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}

func (s *Service) Add(ctx context.Context, userID uuid.UUID, in AddInput) (UserVehicle, error) {
	if _, err := s.GetVariant(ctx, in.VariantID); err != nil {
		if err == ErrVariantNotFound {
			return UserVehicle{}, httpx.Validation(map[string]any{"variant_id": "Choose a vehicle from the catalog."})
		}
		return UserVehicle{}, err
	}
	plate, err := NormalizePlate(in.PlateNo)
	if err != nil {
		return UserVehicle{}, err
	}

	var id uuid.UUID
	err = s.store.ExecTx(ctx, func(q *db.Queries) error {
		n, err := q.CountUserVehicles(ctx, userID)
		if err != nil {
			return err
		}
		if n >= maxVehiclesPerUser {
			return ErrTooManyVehicles
		}
		makeDefault := in.IsDefault || n == 0 // first vehicle is always the default
		if makeDefault {
			if err := q.ClearDefaultVehicle(ctx, userID); err != nil {
				return err
			}
		}
		uv, err := q.CreateUserVehicle(ctx, db.CreateUserVehicleParams{
			UserID: userID, VariantID: in.VariantID, Nickname: trimOrNil(in.Nickname), PlateNo: plate, IsDefault: makeDefault,
		})
		if err != nil {
			if _, ok := db.UniqueViolation(err); ok {
				return ErrPlateTaken
			}
			return err
		}
		id = uv.ID
		return nil
	})
	if err != nil {
		return UserVehicle{}, err
	}
	return s.GetMine(ctx, userID, id)
}

// Update edits nickname/plate. Omitted fields keep their value; "" clears a field.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, in UpdateInput) (UserVehicle, error) {
	cur, err := s.GetMine(ctx, userID, id)
	if err != nil {
		return UserVehicle{}, err
	}
	nick, plate := cur.Nickname, cur.PlateNo
	if in.Nickname != nil {
		nick = trimOrNil(in.Nickname)
	}
	if in.PlateNo != nil {
		if plate, err = NormalizePlate(in.PlateNo); err != nil {
			return UserVehicle{}, err
		}
	}
	if _, err := s.store.UpdateUserVehicle(ctx, db.UpdateUserVehicleParams{ID: id, UserID: userID, Nickname: nick, PlateNo: plate}); err != nil {
		if _, ok := db.UniqueViolation(err); ok {
			return UserVehicle{}, ErrPlateTaken
		}
		if db.IsNotFound(err) {
			return UserVehicle{}, ErrVehicleNotFound
		}
		return UserVehicle{}, err
	}
	return s.GetMine(ctx, userID, id)
}

func (s *Service) SetDefault(ctx context.Context, userID, id uuid.UUID) (UserVehicle, error) {
	err := s.store.ExecTx(ctx, func(q *db.Queries) error {
		if err := q.ClearDefaultVehicle(ctx, userID); err != nil {
			return err
		}
		n, err := q.SetDefaultVehicle(ctx, db.SetDefaultVehicleParams{ID: id, UserID: userID})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrVehicleNotFound
		}
		return nil
	})
	if err != nil {
		return UserVehicle{}, err
	}
	return s.GetMine(ctx, userID, id)
}

// Delete soft-deletes a vehicle (past bookings keep their reference). Vehicles with
// active bookings cannot be removed. If the default is removed, the oldest remaining
// vehicle becomes the default.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	if _, err := s.GetMine(ctx, userID, id); err != nil {
		return err
	}
	return s.store.ExecTx(ctx, func(q *db.Queries) error {
		active, err := q.CountActiveReservationsForVehicle(ctx, id)
		if err != nil {
			return err
		}
		if active > 0 {
			return ErrVehicleInUse
		}
		if _, err := q.SoftDeleteUserVehicle(ctx, db.SoftDeleteUserVehicleParams{ID: id, UserID: userID}); err != nil {
			if db.IsNotFound(err) {
				return ErrVehicleNotFound
			}
			return err
		}
		return q.PromoteOldestVehicleToDefault(ctx, &userID)
	})
}

// ===== "Can't find my car?" requests =====

type RequestInput struct {
	BrandName   string  `json:"brand_name" validate:"required,min=1,max=60"`
	ModelName   string  `json:"model_name" validate:"required,min=1,max=60"`
	VariantName *string `json:"variant_name" validate:"omitempty,max=80"`
	Year        *int32  `json:"year" validate:"omitempty,gte=2000,lte=2100"`
	Notes       *string `json:"notes" validate:"omitempty,max=1000"`
}

func (s *Service) CreateRequest(ctx context.Context, userID uuid.UUID, in RequestInput) (Request, error) {
	n, err := s.store.CountPendingUserVehicleRequests(ctx, userID)
	if err != nil {
		return Request{}, err
	}
	if n >= maxPendingRequestsPerUser {
		return Request{}, ErrTooManyRequests
	}
	r, err := s.store.CreateVehicleRequest(ctx, db.CreateVehicleRequestParams{
		UserID: userID, BrandName: strings.TrimSpace(in.BrandName), ModelName: strings.TrimSpace(in.ModelName),
		VariantName: trimOrNil(in.VariantName), Year: in.Year, Notes: trimOrNil(in.Notes),
	})
	if err != nil {
		return Request{}, err
	}
	return requestFromDB(r), nil
}

func (s *Service) ListRequests(ctx context.Context, userID uuid.UUID) ([]Request, error) {
	rows, err := s.store.ListUserVehicleRequests(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Request, 0, len(rows))
	for _, r := range rows {
		out = append(out, requestFromDB(r))
	}
	return out, nil
}
