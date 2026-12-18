package cli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mpr/internal/client"
	"mpr/internal/config"
)

func TestFetchPriceObservationsAgainstLocalServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/services/v1.1/reports/42/Prices" {
			t.Errorf("request path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("q"); got != "report_date=01/01/2025:01/31/2025" {
			t.Errorf("query q = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"report_date":"01/02/2025","price":"$8.50"}]}`))
	}))
	defer server.Close()

	cfg := config.Config{BaseURL: server.URL, Timeout: 2 * time.Second, RPS: 0}
	got, err := fetchPriceObservations(
		context.Background(), cfg, client.New(server.Client(), nil, 1, "test"),
		"42", "Prices", "price", "report_date", "01/01/2025", "01/31/2025",
	)
	if err != nil {
		t.Fatalf("fetchPriceObservations() error = %v", err)
	}
	if len(got) != 1 || got[0].Value != 8.5 {
		t.Fatalf("fetchPriceObservations() = %+v", got)
	}
}
