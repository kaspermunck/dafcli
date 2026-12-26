package daf

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func hit(vejnavn, nr, place string) AdresseHit {
	return AdresseHit{Type: "husnummer", ID: vejnavn + nr + place, Vejnavn: vejnavn, Husnummer: nr,
		Titel: vejnavn + " " + nr + ", " + place}
}

// Hits shaped like the answers from adressevaelger.dk.
var (
	vesterbrogade = []AdresseHit{
		hit("Vesterbrogade", "1", "4930 Maribo"),
		hit("Vesterbrogade", "1", "Humlum, 7600 Struer"),
		hit("Vesterbrogade", "1A", "1620 København V"),
		hit("Vesterbrogade", "1B", "1620 København V"),
	}
	eksempelvej = []AdresseHit{
		hit("Eksempelvej", "100", "2900 Hellerup"),
		hit("Eksempelvej", "100", "4600 Køge"),
		hit("Eksempelvej", "100A", "4600 Køge"),
	}
)

func TestMatchAdresse(t *testing.T) {
	plads := []AdresseHit{hit("Store Eksempel Plads", "10", "8000 Aarhus C")}
	tests := []struct {
		query string
		hits  []AdresseHit
		want  string // title, or the start of the reason when prefixed with "!"
		cands int
	}{
		{"Eksempelvej 100 Hellerup", eksempelvej, "Eksempelvej 100, 2900 Hellerup", 0},
		{"Eksempelvej 100, 4600", eksempelvej, "Eksempelvej 100, 4600 Køge", 0},
		{"eksempelvej 100 a, 4600 Køge", eksempelvej, "Eksempelvej 100A, 4600 Køge", 0},
		{"Eksempelvej 100", eksempelvej, "!matches several", 2},
		{"Eksempelvej 100 B, 4600 Køge", eksempelvej, "!the street has no such house number", 2},
		{"Eksempelvej 100, 9999 Ingensted", eksempelvej, "!street and number exist", 2},
		{"Vesterbrogade 1, Struer", vesterbrogade, "Vesterbrogade 1, Humlum, 7600 Struer", 0},
		{"Vesterbrogade 1, København", vesterbrogade, "!the street has no such house number", 2},
		{"Novo Allé 1, 2880 Bagsværd", []AdresseHit{hit("Novo Alle", "1", "2880 Bagsværd")}, "Novo Alle 1, 2880 Bagsværd", 0},
		{"Ndr. Frihavnsgade 10", []AdresseHit{hit("Nordre Frihavnsgade", "10", "2100 København Ø"),
			hit("Nordre Frihavnsgade", "100", "2100 København Ø")}, "Nordre Frihavnsgade 10, 2100 København Ø", 0},
		{"Store Eksempel Plads 10, 2. th, 8000 Århus C", plads, "Store Eksempel Plads 10, 8000 Aarhus C", 0},
		{"Store Eksempel Plads 10, 2. sal", plads, "Store Eksempel Plads 10, 8000 Aarhus C", 0},
		{"zzzzqqq 99", []AdresseHit{hit("Skagensvej", "99", "9982 Ålbæk")}, "!no exact match", 1},
		{"Vesterbrogade", []AdresseHit{{Type: "navngivenvejpostnummer", Titel: "Vesterbrogade 1620 København V"}}, "!matches streets only", 1},
		{"Nørregade 9999", nil, "!no address found", 0},
	}
	for _, tt := range tests {
		got, err := matchAdresse(tt.query, tt.hits)
		reason, wantErr := strings.CutPrefix(tt.want, "!")
		if !wantErr {
			if err != nil || got.Titel != tt.want {
				t.Errorf("%q: got %v, %v; want %q", tt.query, got, err, tt.want)
			}
			continue
		}
		var m *AdresseMatchError
		if !errors.As(err, &m) || !strings.HasPrefix(m.Reason, reason) || len(m.Candidates) != tt.cands {
			t.Errorf("%q: got %v, %+v; want %q with %d candidates", tt.query, got, err, reason, tt.cands)
		}
	}
}

func TestMatchAdresseCutOffList(t *testing.T) {
	hits := []AdresseHit{hit("Skolevej", "1", "5750 Ringe")}
	for len(hits) < adressevaelgerPageSize {
		hits = append(hits, hit("Skolevej", "1", "4000 Roskilde"))
	}
	if h, err := matchAdresse("Skolevej 1, Ringe", hits); err == nil {
		t.Errorf("accepted %v from a list that was cut off", h)
	}
}

func TestSearchText(t *testing.T) {
	for in, want := range map[string]string{
		"Hovedgaden 12 A, 2970 Hørsholm": "Hovedgaden 12A, 2970 Hørsholm",
		"Store Eksempel Plads 10, 2. sal til venstre, Aarhus Centrum, 8000 Aarhus C, Danmark": "Store Eksempel Plads 10, 8000",
	} {
		if got := searchText(in); got != want {
			t.Errorf("searchText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUTM32ToLonLat(t *testing.T) {
	// Reference values from PROJ (EPSG:25832 to EPSG:4326).
	for _, p := range [][4]float64{
		{716807.89, 6184169.34, 12.455185160613674, 55.75455486519827},
		{892000, 6120000, 15.142993362168728, 55.07146196572888},
		{441700, 6350000, 8.032759856374563, 57.289261692192866},
	} {
		lon, lat := utm32ToLonLat(p[0], p[1])
		if math.Abs(lon-p[2]) > 1e-8 || math.Abs(lat-p[3]) > 1e-8 {
			t.Errorf("utm32ToLonLat(%v, %v) = %v, %v; want %v, %v", p[0], p[1], lon, lat, p[2], p[3])
		}
	}
}

// fakeDatafordeler serves only the given version and answers by type name.
func fakeDatafordeler(t *testing.T, version string, answers map[string]string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/"+version) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct{ Query string }
		if err := json.Unmarshal(body, &req); err != nil {
			t.Error(err)
		}
		for typeName, nodes := range answers {
			if strings.Contains(req.Query, typeName+"(") {
				io.WriteString(w, `{"data":{"`+typeName+`":{"nodes":`+nodes+`}}}`)
				return
			}
		}
		t.Errorf("unexpected query %s", req.Query)
	}))
	t.Cleanup(srv.Close)
	old := graphqlBase
	graphqlBase = srv.URL
	t.Cleanup(func() { graphqlBase = old })
	return &Client{http: srv.Client(), apiKey: "k"}
}

func TestAddJordstykkeOnNewerVersion(t *testing.T) {
	c := fakeDatafordeler(t, "v3", map[string]string{
		"DAR_Husnummer":  `[{"jordstykke":"77"}]`,
		"MAT_Jordstykke": `[{"matrikelnummer":"2hq","samletFastEjendomLokalId":"7870540","ejerlavLokalId":"12751"}]`,
		"MAT_Ejerlav":    `[{"ejerlavskode":12751,"ejerlavsnavn":"Bagsværd By"}]`,
	})
	a := &Adresse{ID: "x"}
	if err := c.AddJordstykke(a); err != nil {
		t.Fatal(err)
	}
	j := a.Jordstykke
	if j.Matrikelnr != "2hq" || j.BFE != "7870540" || j.Ejerlav.Kode != 12751 || j.Ejerlav.Navn != "Bagsværd By" {
		t.Errorf("got %+v", j)
	}
}

func TestAddJordstykkeWithoutParcel(t *testing.T) {
	c := fakeDatafordeler(t, "v2", map[string]string{"DAR_Husnummer": `[{"jordstykke":null}]`})
	a := &Adresse{ID: "x"}
	if err := c.AddJordstykke(a); err == nil || a.Jordstykke != nil {
		t.Errorf("got %+v, %v; want an error", a.Jordstykke, err)
	}
}

func TestQueryRawAllVersionsGone(t *testing.T) {
	c := fakeDatafordeler(t, "v99", nil)
	if _, err := c.QueryRaw("MAT", "{}"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("got %v, want a 404 error", err)
	}
}
