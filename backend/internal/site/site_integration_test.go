package site_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/chargespot/backend/internal/httpx"
	"github.com/chargespot/backend/internal/site"
	"github.com/chargespot/backend/internal/testutil"
)

func TestContactStoresValidMessagesAndDropsHoneypot(t *testing.T) {
	store := testutil.Store(t)
	svc := site.NewService(store)
	ctx := context.Background()
	subject := "IT contact " + uuid.NewString()[:8]
	t.Cleanup(func() { _, _ = store.Pool.Exec(ctx, `DELETE FROM contact_messages WHERE subject = $1`, subject) })

	count := func() int {
		var n int
		_ = store.Pool.QueryRow(ctx, `SELECT count(*) FROM contact_messages WHERE subject = $1`, subject).Scan(&n)
		return n
	}

	err := svc.SubmitContact(ctx, site.ContactInput{
		Name: "  Kamal  ", Email: "kamal@example.com", Subject: subject, Message: "Is there a charger in Jaffna yet?",
	})
	if err != nil || count() != 1 {
		t.Fatalf("valid message not stored: %v (count %d)", err, count())
	}

	// Honeypot: accepted without error but not stored.
	err = svc.SubmitContact(ctx, site.ContactInput{
		Name: "Bot", Email: "bot@example.com", Subject: subject, Message: "Buy cheap things now!!", Website: "http://spam.test",
	})
	if err != nil || count() != 1 {
		t.Fatalf("honeypot should be dropped silently: %v (count %d)", err, count())
	}

	// Whitespace-only message fails validation after trimming.
	err = svc.SubmitContact(ctx, site.ContactInput{Name: "Kamal", Email: "kamal@example.com", Subject: subject, Message: "            "})
	var he *httpx.Error
	if !errors.As(err, &he) || he.Code != "validation_error" {
		t.Fatalf("want validation_error, got %v", err)
	}
}

func TestPublicStats(t *testing.T) {
	store := testutil.Store(t)
	st, err := site.NewService(store).Stats(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Stations < 15 || st.Cities < 4 || st.Chargers < st.DcChargers || st.AvailableNow > st.Chargers || st.MaxPowerKw <= 0 {
		t.Fatalf("unexpected stats: %+v", st)
	}
}
