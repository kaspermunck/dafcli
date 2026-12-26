package daf

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestBygningerByHusnummerLabels(t *testing.T) {
	c := fakeDatafordeler(t, "v2", map[string]string{"BBR_Bygning": `[
		{"byg007Bygningsnummer":1,"byg021BygningensAnvendelse":"421","status":"6"},
		{"byg007Bygningsnummer":2,"byg021BygningensAnvendelse":"930","status":"10"},
		{"byg007Bygningsnummer":3,"byg021BygningensAnvendelse":"888","status":"88"}]`})
	bs, err := c.BygningerByHusnummer("x", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"421 (Grundskole)", "6 (Opført)"}, {"930 (Udhus)", "10 (Historisk)"}, {"888", "88"}}
	for i, b := range bs {
		got := [2]string{WithLabel(b.Anvendelse, b.AnvendelseTekst), WithLabel(b.Status, b.StatusTekst)}
		if got != want[i] {
			t.Errorf("building %d: got %v, want %v", i+1, got, want[i])
		}
	}
}

func TestBygningArealer(t *testing.T) {
	c := fakeDatafordeler(t, "v2", map[string]string{"BBR_Bygning": `[
		{"byg007Bygningsnummer":1,"byg038SamletBygningsareal":200,"byg041BebyggetAreal":100,"byg042ArealIndbyggetGarage":0,"byg049ArealAfOverdaekketAreal":null},
		{"byg007Bygningsnummer":2}]`})
	bs, err := c.BygningerByHusnummer("x", 0)
	if err != nil {
		t.Fatal(err)
	}
	// A registered 0 is kept; blank areas are left out.
	want := []Areal{
		{"samlet bygningsareal", "summen af etagernes arealer, uden kælder og tagetage", "byg038SamletBygningsareal", 200},
		{"bebygget areal", "normalt stueetagens areal, uden åbne overdækninger", "byg041BebyggetAreal", 100},
		{"indbygget garage", "inden for bygningens ydervægge, indgår i bebygget areal", "byg042ArealIndbyggetGarage", 0},
	}
	if got := bs[0].Arealer(); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := bs[1].Arealer(); len(got) != 0 {
		t.Errorf("building without areas: got %+v", got)
	}
}

// Every area must be asked for, and be read from the field its label names.
func TestBygningArealerMatchQuery(t *testing.T) {
	typ := reflect.TypeOf(Bygning{})
	var b Bygning
	v := reflect.ValueOf(&b).Elem()
	fields := map[int]string{}
	for i := range typ.NumField() {
		if typ.Field(i).Type == reflect.TypeOf((*int)(nil)) {
			n := i
			v.Field(i).Set(reflect.ValueOf(&n))
			fields[i] = typ.Field(i).Tag.Get("json")
		}
	}
	arealer := b.Arealer()
	if len(arealer) != len(fields) {
		t.Fatalf("got %d areas, want %d", len(arealer), len(fields))
	}
	for _, a := range arealer {
		if fields[a.M2] != a.Felt {
			t.Errorf("%s: labelled %s but read from %s", a.Navn, a.Felt, fields[a.M2])
		}
		if !strings.Contains(bygningFields, a.Felt+"\n") {
			t.Errorf("%s is not in the query", a.Felt)
		}
	}
}
