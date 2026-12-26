package daf

import "testing"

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
