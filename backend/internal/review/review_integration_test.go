package review_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/review"
	"github.com/chargespot/backend/internal/testutil"
)

func code(err error) string {
	var e *httpx.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func str(s string) *string { return &s }

func TestDisplayName(t *testing.T) {
	cases := map[string]string{"Nimal Perera": "Nimal P.", "Ayesha  de  silva": "Ayesha S.", "Madonna": "Madonna", "  ": "ChargeSpot driver"}
	for in, want := range cases {
		if got := review.DisplayName(in); got != want {
			t.Errorf("DisplayName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReviewLifecycleAndStationRating(t *testing.T) {
	store := testutil.Store(t)
	svc := review.NewService(store)
	ctx := context.Background()
	station := testutil.StationID(t, store, "Galle Fort Gate Charging")
	a, b := testutil.NewUser(t, store), testutil.NewUser(t, store)
	page := httpx.Page{Page: 1, PageSize: 20}

	before, err := svc.List(ctx, station, nil, page)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Save(ctx, a.ID, station, review.Input{Rating: 6}); code(err) != "validation_error" {
		t.Fatalf("rating 6: %v", err)
	}
	if _, err := svc.Save(ctx, a.ID, uuid.New(), review.Input{Rating: 4}); code(err) != "not_found" {
		t.Fatalf("unknown station: %v", err)
	}

	if _, err := svc.Save(ctx, a.ID, station, review.Input{Rating: 5, Comment: str("  Quick and easy.  ")}); err != nil {
		t.Fatal(err)
	}
	// Saving again edits the same review (one per user per station).
	m, err := svc.Save(ctx, a.ID, station, review.Input{Rating: 4, Comment: str("   ")})
	if err != nil || m.Rating != 4 || m.Comment != nil {
		t.Fatalf("edit: %+v %v", m, err)
	}
	if _, err := svc.Save(ctx, b.ID, station, review.Input{Rating: 2, Comment: str("Charger AC-2 was down.")}); err != nil {
		t.Fatal(err)
	}

	res, err := svc.List(ctx, station, &a.ID, page)
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalItems != before.TotalItems+2 || res.Breakdown["4"] != before.Breakdown["4"]+1 || res.Breakdown["2"] != before.Breakdown["2"]+1 {
		t.Fatalf("list/breakdown: %+v", res)
	}
	mine := 0
	for _, r := range res.Data {
		if r.IsMine {
			mine++
			if r.Author != "Test U." {
				t.Errorf("author shown as %q", r.Author)
			}
		}
	}
	if mine != 1 {
		t.Fatalf("expected exactly one is_mine review, got %d", mine)
	}

	// The trigger keeps the station's average in sync.
	var avg float64
	var count int32
	_ = store.Pool.QueryRow(ctx, `SELECT avg_rating, review_count FROM stations WHERE id = $1`, station).Scan(&avg, &count)
	if int64(count) != res.TotalItems {
		t.Fatalf("station review_count %d != %d", count, res.TotalItems)
	}

	// Hidden reviews disappear from the list but stay hidden when edited.
	_, _ = store.Pool.Exec(ctx, `UPDATE reviews SET status = 'hidden' WHERE user_id = $1`, b.ID)
	if m, _ := svc.Save(ctx, b.ID, station, review.Input{Rating: 3}); m.Status != "hidden" {
		t.Fatalf("editing must not republish a hidden review: %+v", m)
	}
	res, _ = svc.List(ctx, station, nil, page)
	if res.TotalItems != before.TotalItems+1 {
		t.Fatalf("hidden review still listed: %d", res.TotalItems)
	}

	if err := svc.Delete(ctx, a.ID, station); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.GetMine(ctx, a.ID, station); got != nil {
		t.Fatal("review not deleted")
	}
	if err := svc.Delete(ctx, a.ID, station); code(err) != "not_found" {
		t.Fatalf("second delete: %v", err)
	}
}
