package seed

import (
	"strings"
	"testing"
)

func TestCatalogSplitsAtStations(t *testing.T) {
	catalog, stations, ok := strings.Cut(strings.ReplaceAll(catalogSQL, "\r\n", "\n"), stationsMarker)
	if !ok {
		t.Fatal("stations marker not found in catalog.sql")
	}
	if !strings.Contains(catalog, "INSERT INTO connector_types") || !strings.Contains(catalog, "INSERT INTO vehicle_variants") {
		t.Error("catalog part is missing connector types or vehicles")
	}
	if strings.Contains(catalog, "INSERT INTO stations") || strings.Contains(catalog, "INSERT INTO chargers") {
		t.Error("catalog part must not create stations or chargers")
	}
	if !strings.Contains(stations, "INSERT INTO stations") || !strings.Contains(stations, "INSERT INTO chargers") {
		t.Error("stations part is missing stations or chargers")
	}
}
