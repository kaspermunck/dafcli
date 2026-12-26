package daf

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Adressevælger is Klimadatastyrelsen's replacement for DAWA's address search
// (DAWA closed permanently on 1 October 2026). It returns address data only;
// matrikel and ejerlav have to come from Datafordeler, see Client.AddJordstykke.
//
// The token is the public placeholder Klimadatastyrelsen asks callers to send
// until it introduces user management. It is not a secret.
const adressevaelgerToken = "adressevaelger123"

const (
	// Longer search texts are rejected.
	adressevaelgerMaxText = 73
	// A search returns at most this many hits, whatever `max` says.
	adressevaelgerPageSize = 100
)

var adressevaelgerBase = "https://adressevaelger.dk"

// AdresseHit is one house number returned by the Adressevælger search.
type AdresseHit struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Titel     string `json:"titel"`
	Vejnavn   string `json:"vejnavn"`
	Husnummer string `json:"husnummer"`
}

// Adresse is an access address (DAR Husnummer) with the join keys into the
// other registers. The JSON names match the DAWA record earlier versions
// emitted, so callers that read those keep working.
type Adresse struct {
	ID                string `json:"id"`
	Adressebetegnelse string `json:"adressebetegnelse"`
	Husnr             string `json:"husnr"`
	Status            string `json:"status"`
	Vejstykke         struct {
		Navn string `json:"navn"`
		Kode string `json:"kode"`
	} `json:"vejstykke"`
	Postnummer struct {
		Nr   string `json:"nr"`
		Navn string `json:"navn"`
	} `json:"postnummer"`
	Kommune struct {
		Kode string `json:"kode"`
	} `json:"kommune"`
	Adgangspunkt struct {
		// Koordinater is [longitude, latitude].
		Koordinater []float64 `json:"koordinater"`
		// UTM32 is [easting, northing] in EPSG:25832, as Plandata expects.
		UTM32 []float64 `json:"utm32"`
	} `json:"adgangspunkt"`
	// Jordstykke is nil until AddJordstykke has filled it in.
	Jordstykke *AdresseJordstykke `json:"jordstykke"`
}

// AdresseJordstykke is the parcel an address stands on.
type AdresseJordstykke struct {
	Matrikelnr string `json:"matrikelnr"`
	BFE        string `json:"bfe"`
	Ejerlav    struct {
		Kode int    `json:"kode"`
		Navn string `json:"navn"`
	} `json:"ejerlav"`
}

// FindAdresse resolves free text to exactly one access address. It returns an
// *AdresseMatchError when the text fits no address or more than one, because
// the search is fuzzy and its first hit can be a different street or town.
func FindAdresse(query string) (*Adresse, error) {
	hits, err := searchHusnumre(query)
	if err != nil {
		return nil, err
	}
	hit, err := matchAdresse(query, hits)
	if err != nil {
		return nil, err
	}
	return adresseByID(hit.ID)
}

func searchHusnumre(query string) ([]AdresseHit, error) {
	params := url.Values{"tekst": {searchText(query)}, "max": {"200"}}
	raw, err := adressevaelgerGet("/husnumre/soeg", params)
	if err != nil {
		return nil, err
	}
	var res struct {
		Fund []AdresseHit `json:"fund"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("parse Adressevælger search: %w", err)
	}
	return res.Fund, nil
}

var spacedLetter = regexp.MustCompile(`([0-9]) ([A-Za-z])(,| |$)`)

// searchText adapts a text to what the search accepts. "12 A" finds nothing
// while "12A" does, and texts over the length limit are shortened to street,
// number and postcode.
func searchText(query string) string {
	query = spacedLetter.ReplaceAllString(strings.TrimSpace(query), "$1$2$3")
	if utf8.RuneCountInString(query) <= adressevaelgerMaxText {
		return query
	}
	short, _, _ := strings.Cut(query, ",")
	if nr := parseAdresseQuery(query).postnr; nr != "" && !strings.Contains(short, nr) {
		short += ", " + nr
	}
	if r := []rune(short); len(r) > adressevaelgerMaxText {
		short = string(r[:adressevaelgerMaxText])
	}
	return short
}

func adresseByID(id string) (*Adresse, error) {
	raw, err := adressevaelgerGet("/husnumre/"+url.PathEscape(id), url.Values{})
	if err != nil {
		return nil, err
	}
	var res struct {
		Husnummer struct {
			ID           string `json:"id_lokalid"`
			Tekst        string `json:"husnummertekst"`
			Betegnelse   string `json:"adgangsadressebetegnelse"`
			Vejnavn      string `json:"vejnavn"`
			Status       string `json:"status"`
			Adgangspunkt struct {
				Koordinater *struct {
					X float64 `json:"x"`
					Y float64 `json:"y"`
				} `json:"koordinater"`
			} `json:"adgangspunkt"`
			Postnummer struct {
				Navn   string `json:"navn"`
				Postnr string `json:"postnr"`
			} `json:"postnummer"`
			Kommunedel struct {
				Kommune string `json:"kommune"`
				Vejkode string `json:"vejkode"`
			} `json:"navngivenvejkommunedel"`
		} `json:"husnummer"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("parse Adressevælger husnummer: %w", err)
	}
	h := res.Husnummer
	if h.ID == "" {
		return nil, fmt.Errorf("Adressevælger returned no husnummer for %s", id)
	}

	a := &Adresse{ID: h.ID, Adressebetegnelse: h.Betegnelse, Husnr: h.Tekst, Status: h.Status}
	a.Vejstykke.Navn, a.Vejstykke.Kode = h.Vejnavn, h.Kommunedel.Vejkode
	a.Postnummer.Nr, a.Postnummer.Navn = h.Postnummer.Postnr, h.Postnummer.Navn
	a.Kommune.Kode = h.Kommunedel.Kommune
	if p := h.Adgangspunkt.Koordinater; p != nil {
		lon, lat := utm32ToLonLat(p.X, p.Y)
		a.Adgangspunkt.Koordinater = []float64{lon, lat}
		a.Adgangspunkt.UTM32 = []float64{p.X, p.Y}
	}
	return a, nil
}

func adressevaelgerGet(path string, params url.Values) ([]byte, error) {
	params.Set("token", adressevaelgerToken)
	c := &http.Client{Timeout: 15 * time.Second}
	resp, err := c.Get(adressevaelgerBase + path + "?" + params.Encode())
	if err != nil {
		return nil, fmt.Errorf("Adressevælger request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read Adressevælger response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Adressevælger HTTP %d: %s", resp.StatusCode, trunc(string(raw), 200))
	}
	return raw, nil
}

// AddJordstykke fills in the parcel of an address: DAR gives the parcel's id,
// MAT its matrikelnummer, BFE and ejerlav.
func (c *Client) AddJordstykke(a *Adresse) error {
	type husnummer struct {
		Jordstykke string `json:"jordstykke"`
	}
	hs, err := nodesByID[husnummer](c, "DAR", "DAR_Husnummer", a.ID, "jordstykke")
	if err != nil {
		return fmt.Errorf("DAR husnummer: %w", err)
	}
	if len(hs) == 0 || hs[0].Jordstykke == "" {
		return errors.New("DAR has no jordstykke for this address")
	}
	js, err := nodesByID[Jordstykke](c, "MAT", "MAT_Jordstykke", hs[0].Jordstykke,
		"matrikelnummer samletFastEjendomLokalId ejerlavLokalId")
	if err != nil {
		return fmt.Errorf("MAT jordstykke: %w", err)
	}
	if len(js) == 0 {
		return fmt.Errorf("MAT has no current jordstykke %s", hs[0].Jordstykke)
	}
	type ejerlav struct {
		Kode int    `json:"ejerlavskode"`
		Navn string `json:"ejerlavsnavn"`
	}
	es, err := nodesByID[ejerlav](c, "MAT", "MAT_Ejerlav", js[0].EjerlavLokalId, "ejerlavskode ejerlavsnavn")
	if err != nil {
		return fmt.Errorf("MAT ejerlav: %w", err)
	}
	if len(es) == 0 {
		return fmt.Errorf("MAT has no current ejerlav %s", js[0].EjerlavLokalId)
	}

	j := &AdresseJordstykke{Matrikelnr: js[0].Matrikelnummer, BFE: js[0].BFE()}
	j.Ejerlav.Kode, j.Ejerlav.Navn = es[0].Kode, es[0].Navn
	a.Jordstykke = j
	return nil
}

// nodesByID fetches the currently valid nodes with the given id_lokalId.
func nodesByID[T any](c *Client, register, typeName, id, fields string) ([]T, error) {
	ts := NowTimestamp()
	raw, err := c.QueryRaw(register, fmt.Sprintf(
		`{ %s(registreringstid:%q, virkningstid:%q, where:{id_lokalId:{eq:%q}}, first:1) { nodes { %s } } }`,
		typeName, ts, ts, id, fields))
	if err != nil {
		return nil, err
	}
	data, err := decodeGraphQL[map[string]struct {
		Nodes []T `json:"nodes"`
	}](raw)
	if err != nil {
		return nil, err
	}
	return data[typeName].Nodes, nil
}
