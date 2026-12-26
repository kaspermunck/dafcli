package daf

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// AdresseMatchError reports that a text did not identify one address.
// Candidates holds the nearest search hits, best first.
type AdresseMatchError struct {
	Query      string
	Reason     string
	Candidates []AdresseHit
}

func (e *AdresseMatchError) Error() string {
	return fmt.Sprintf("%q: %s", e.Query, e.Reason)
}

var (
	postnrToken = regexp.MustCompile(`^[0-9]{4}$`)
	letterToken = regexp.MustCompile(`^[a-zæø]$`)
	// Floor and door, which an access address does not have.
	unitToken = regexp.MustCompile(`^([0-9]{1,3}|st|stuen|kl|kælder|sal|th|tv|mf|dør|lejl|danmark)$`)
)

var tokenAliases = map[string]string{
	"kbh": "københavn", "ndr": "nordre", "sdr": "søndre", "gl": "gammel",
	"skt": "sankt", "sct": "sankt",
}

// adresseTokens lowercases and splits a text, evening out spellings that
// mean the same: Allé/Alle, Århus/Aarhus, Ndr./Nordre.
func adresseTokens(s string) []string {
	s = strings.NewReplacer("é", "e", "å", "aa", "ü", "y", "ö", "ø", "ä", "æ").Replace(strings.ToLower(s))
	tokens := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, t := range tokens {
		if full, ok := tokenAliases[t]; ok {
			tokens[i] = full
		}
	}
	return tokens
}

type adresseQuery struct {
	tokens []string
	postnr string
}

func parseAdresseQuery(s string) adresseQuery {
	q := adresseQuery{tokens: adresseTokens(s)}
	// The first token is always part of the street name.
	for i := len(q.tokens) - 1; i > 0; i-- {
		if postnrToken.MatchString(q.tokens[i]) {
			q.postnr = q.tokens[i]
			break
		}
	}
	return q
}

// afterHusnummer returns the tokens following the hit's street and number, or
// false when the text does not start with exactly that street and number.
func (q adresseQuery) afterHusnummer(h AdresseHit) ([]string, bool) {
	street := adresseTokens(h.Vejnavn)
	n := len(street)
	if len(q.tokens) <= n || !slices.Equal(q.tokens[:n], street) {
		return nil, false
	}
	nr, rest := q.tokens[n], q.tokens[n+1:]
	// "12 A" is the same number as "12A", and never number 12.
	if len(rest) > 0 && letterToken.MatchString(rest[0]) {
		nr, rest = nr+rest[0], rest[1:]
	}
	return rest, nr == strings.ToLower(h.Husnummer)
}

// inPlace reports whether the postcode and town in the text fit the hit.
// A postcode settles it; without one, every town word must fit.
func (q adresseQuery) inPlace(h AdresseHit, rest []string) bool {
	_, place, _ := strings.Cut(h.Titel, ", ")
	placeTokens := adresseTokens(place)
	if q.postnr != "" {
		return slices.Contains(placeTokens, q.postnr)
	}
	for _, t := range rest {
		if !unitToken.MatchString(t) && !slices.Contains(placeTokens, t) {
			return false
		}
	}
	return true
}

// onStreetInPlace reports whether the hit is on the street and in the place
// the text names, whatever its number.
func (q adresseQuery) onStreetInPlace(h AdresseHit) bool {
	n := len(adresseTokens(h.Vejnavn))
	return len(q.tokens) > n+1 && slices.Equal(q.tokens[:n], adresseTokens(h.Vejnavn)) && q.inPlace(h, q.tokens[n+1:])
}

// matchAdresse picks the one hit the text identifies.
func matchAdresse(query string, hits []AdresseHit) (*AdresseHit, error) {
	q := parseAdresseQuery(query)
	fail := func(reason string, candidates []AdresseHit) (*AdresseHit, error) {
		return nil, &AdresseMatchError{Query: query, Reason: reason, Candidates: candidates}
	}

	var numbers, sameNumber, sameStreet, matches []AdresseHit
	lastIsSameNumber := false
	for _, h := range hits {
		if h.Type != "husnummer" {
			continue
		}
		numbers = append(numbers, h)
		if q.onStreetInPlace(h) {
			sameStreet = append(sameStreet, h)
		}
		rest, ok := q.afterHusnummer(h)
		lastIsSameNumber = ok
		if !ok {
			continue
		}
		sameNumber = append(sameNumber, h)
		if q.inPlace(h, rest) {
			matches = append(matches, h)
		}
	}

	switch {
	case len(hits) == 0:
		return fail("no address found; check the spelling, house number and postcode", nil)
	case len(numbers) == 0:
		return fail("matches streets only; add a house number", hits)
	// Exact numbers come first, so the list was cut off among them.
	case q.postnr == "" && lastIsSameNumber && len(hits) >= adressevaelgerPageSize:
		return fail("too many places have this street and number; add a postcode", sameNumber)
	case len(matches) == 1:
		return &matches[0], nil
	case len(matches) > 1:
		return fail("matches several addresses; add a postcode or town", matches)
	case len(sameStreet) > 0:
		return fail("the street has no such house number; its nearest numbers are listed", sameStreet)
	case len(sameNumber) > 0:
		return fail("street and number exist, but not in that place", sameNumber)
	}
	return fail("no exact match; the nearest addresses are only suggestions", numbers)
}
