package phoneverify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestHTTPCallerSendsTheCall(t *testing.T) {
	id := uuid.New()
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/calls" || r.Header.Get(EventsSecretHeader) != "svc-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	c := NewHTTPCaller(srv.URL+"/", "svc-secret")
	if err := c.Call(context.Background(), CallRequest{VerificationID: id, Phone: "+94712777453", Code: "5731"}); err != nil {
		t.Fatal(err)
	}
	if got["verification_id"] != id.String() || got["phone"] != "+94712777453" || got["code"] != "5731" {
		t.Fatalf("sent %v", got)
	}
}

func TestHTTPCallerReportsRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"asterisk_unavailable"}`))
	}))
	defer srv.Close()

	err := NewHTTPCaller(srv.URL, "x").Call(context.Background(), CallRequest{VerificationID: uuid.New(), Phone: "+94712777453", Code: "5731"})
	if err == nil || !strings.Contains(err.Error(), "503") || !strings.Contains(err.Error(), "asterisk_unavailable") {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(err.Error(), "5731") {
		t.Fatal("error message contains the code")
	}
}
