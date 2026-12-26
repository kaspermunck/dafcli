package daf

import "fmt"

// Bygning is a single BBR_Bygning node.
//
// Field names with Danish characters (ø, å, æ) trigger HotChocolate parse
// errors (HC0011) on this Datafordeler stack — fields like
// byg026Opførelsesår and byg041BebyggetAreal are omitted from v1. Re-add
// once the encoding is sorted.
type Bygning struct {
	IDLokalId      string `json:"id_lokalId"`
	Status         string `json:"status"`
	Bygningsnummer int    `json:"byg007Bygningsnummer"`
	Anvendelse     string `json:"byg021BygningensAnvendelse"`
	Husnummer      string `json:"husnummer"`

	// Labels for the codes above, filled in here. Empty for unknown codes.
	StatusTekst     string `json:"statusTekst,omitempty"`
	AnvendelseTekst string `json:"anvendelseTekst,omitempty"`
}

type bygningData struct {
	BBRBygning struct {
		Nodes []Bygning `json:"nodes"`
	} `json:"BBR_Bygning"`
}

// BygningerByHusnummer returns all buildings registered against an access-
// address UUID (DAR Husnummer.id_lokalId, as returned by FindAdresse).
func (c *Client) BygningerByHusnummer(husnummerUUID string, limit int) ([]Bygning, error) {
	if limit <= 0 {
		limit = 20
	}
	ts := NowTimestamp()
	query := fmt.Sprintf(`{
		BBR_Bygning(registreringstid:%q, virkningstid:%q, where:{husnummer:{eq:%q}}, first:%d) {
			nodes {
				id_lokalId
				status
				byg007Bygningsnummer
				byg021BygningensAnvendelse
				husnummer
			}
		}
	}`, ts, ts, husnummerUUID, limit)

	raw, err := c.QueryRaw("BBR", query)
	if err != nil {
		return nil, err
	}
	data, err := decodeGraphQL[bygningData](raw)
	if err != nil {
		return nil, err
	}
	nodes := data.BBRBygning.Nodes
	for i := range nodes {
		nodes[i].StatusTekst = bbrLivscyklus[nodes[i].Status]
		nodes[i].AnvendelseTekst = bbrAnvendelse[nodes[i].Anvendelse]
	}
	return nodes, nil
}

// bbrAnvendelse holds the BBR codes for a building's use, including the
// phased-out ones that older registrations still carry. Labels follow the
// code list the municipalities publish:
// https://aabenraa.dk/media/gv4nzikb/nye-anvendelseskoder-bygninger.pdf
var bbrAnvendelse = map[string]string{
	"110": "Stuehus til landbrugsejendom",
	"120": "Fritliggende enfamiliehus (parcelhus)",
	"130": "Række-, kæde- eller dobbelthus",
	"131": "Række- og kædehus",
	"132": "Dobbelthus",
	"140": "Etagebolig-bygning, flerfamiliehus eller tofamiliehus",
	"150": "Kollegium",
	"160": "Boligbygning til døgninstitution",
	"185": "Anneks i tilknytning til helårsbolig",
	"190": "Anden bygning til helårsbeboelse",
	"210": "Bygning til landbrug, gartneri, råstofudvinding o.lign.",
	"211": "Stald til svin",
	"212": "Stald til kvæg, får mv.",
	"213": "Stald til fjerkræ",
	"214": "Minkhal",
	"215": "Væksthus",
	"216": "Lade til foder, afgrøder mv.",
	"217": "Maskinhus, garage mv.",
	"218": "Lade til halm, hø mv.",
	"219": "Anden bygning til landbrug mv.",
	"220": "Bygning til industri, håndværk mv.",
	"221": "Bygning til industri med integreret produktionsapparat",
	"222": "Bygning til industri uden integreret produktionsapparat",
	"223": "Værksted",
	"229": "Anden bygning til produktion",
	"230": "El-, gas-, vand- eller varmeværk, forbrændingsanstalt mv.",
	"231": "Bygning til energiproduktion",
	"232": "Bygning til forsynings- og energidistribution",
	"233": "Bygning til vandforsyning",
	"234": "Bygning til håndtering af affald og spildevand",
	"239": "Anden bygning til energiproduktion og -distribution",
	"290": "Anden bygning til landbrug, industri etc.",
	"310": "Transport- og garageanlæg",
	"311": "Bygning til jernbane- og busdrift",
	"312": "Bygning til luftfart",
	"313": "Bygning til parkerings- og transportanlæg",
	"314": "Bygning til parkering af flere end to køretøjer i tilknytning til boliger",
	"315": "Havneanlæg",
	"319": "Andet transportanlæg",
	"320": "Bygning til kontor, handel, lager, herunder offentlig administration",
	"321": "Bygning til kontor",
	"322": "Bygning til detailhandel",
	"323": "Bygning til lager",
	"324": "Butikscenter",
	"325": "Tankstation",
	"329": "Anden bygning til kontor, handel og lager",
	"330": "Bygning til hotel, restaurant, vaskeri, frisør og anden servicevirksomhed",
	"331": "Hotel, kro og konferencecenter med overnatning",
	"332": "Bed & breakfast mv.",
	"333": "Restaurant, café og konferencecenter uden overnatning",
	"334": "Privat servicevirksomhed som frisør, vaskeri, netcafé mv.",
	"339": "Anden bygning til serviceerhverv",
	"390": "Anden bygning til transport, handel etc.",
	"410": "Bygning til biograf, teater, udstilling, bibliotek, museum, kirke o.lign.",
	"411": "Biograf, teater, koncertsted mv.",
	"412": "Museum",
	"413": "Bibliotek",
	"414": "Kirke eller anden bygning til trosudøvelse for statsanerkendte trossamfund",
	"415": "Forsamlingshus",
	"416": "Forlystelsespark",
	"419": "Anden bygning til kulturelle formål",
	"420": "Bygning til undervisning og forskning",
	"421": "Grundskole",
	"422": "Universitet",
	"429": "Anden bygning til undervisning og forskning",
	"430": "Bygning til hospital, sygehjem, fødeklinik o.lign.",
	"431": "Hospital og sygehus",
	"432": "Hospice, behandlingshjem mv.",
	"433": "Sundhedscenter, lægehus, fødeklinik mv.",
	"439": "Anden bygning til sundhedsformål",
	"440": "Bygning til daginstitution",
	"441": "Daginstitution",
	"442": "Servicefunktion på døgninstitution",
	"443": "Kaserne",
	"444": "Fængsel, arresthus mv.",
	"449": "Anden bygning til institutionsformål",
	"490": "Bygning til anden institution, herunder kaserne, fængsel o.lign.",
	"510": "Sommerhus",
	"520": "Bygning til feriekoloni, vandrehjem o.lign. bortset fra sommerhus",
	"521": "Feriecenter, center til campingplads mv.",
	"522": "Bygning med ferielejligheder til erhvervsmæssig udlejning",
	"523": "Bygning med ferielejligheder til eget brug",
	"529": "Anden bygning til ferieformål",
	"530": "Bygning til idrætsudøvelse (klubhus, idrætshal, svømmehal o.lign.)",
	"531": "Klubhus i forbindelse med fritid og idræt",
	"532": "Svømmehal",
	"533": "Idrætshal",
	"534": "Tribune i forbindelse med stadion",
	"535": "Bygning til heste",
	"539": "Anden bygning til idrætsformål",
	"540": "Kolonihavehus",
	"585": "Anneks i tilknytning til fritids- og sommerhus",
	"590": "Anden bygning til fritidsformål",
	"910": "Garage med plads til et eller to køretøjer",
	"920": "Carport",
	"930": "Udhus",
	"940": "Drivhus",
	"950": "Fritliggende overdækning",
	"960": "Fritliggende udestue",
	"970": "Tiloversbleven landbrugsbygning",
	"990": "Faldefærdig bygning",
	"999": "Ukendt bygning",
}

// bbrLivscyklus is BBR's code list for status, which buildings, cases and
// other BBR objects share: https://teknik.bbr.dk/kodelister/0/1/0/Livscyklus
var bbrLivscyklus = map[string]string{
	"1":  "Start",
	"2":  "Projekteret",
	"3":  "Under Opførelse",
	"4":  "Sagsgrund",
	"5":  "Oprettet",
	"6":  "Opført",
	"7":  "Gældende",
	"8":  "Godkendt",
	"9":  "Afsluttet",
	"10": "Historisk",
	"11": "Fejlregistreret",
	"12": "Midlertidig Afsluttet",
	"13": "Delvis Afsluttet",
	"14": "Henlagt",
	"15": "Modtaget",
	"16": "UnderBehandling",
	"17": "Fejl",
	"18": "Udført",
	"19": "Foreløbig",
	"20": "BomSagModtaget",
	"21": "BomSagUnderBehandling",
	"22": "BomSagFejl",
	"23": "BomSagUdført",
}

// WithLabel formats a code with its label, as in "920 (Carport)". A code
// without a known label is returned as it is.
func WithLabel(code, label string) string {
	if label == "" {
		return code
	}
	return code + " (" + label + ")"
}
