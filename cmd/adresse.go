package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/kaspermunck/dafcli/daf"
	"github.com/spf13/cobra"
)

var (
	adresseLimit    int
	adresseJSON     bool
	adresseRaw      bool
	adresseEnvelope bool
)

var adresseCmd = &cobra.Command{
	Use:   "adresse <text>",
	Short: "Look up a Danish address: UUID, coordinates, matrikel and ejerlav",
	Long: `Resolves a free-text address via Adressevælger, Klimadatastyrelsen's
replacement for DAWA, and adds matrikel, ejerlav and BFE from Datafordeler.

The text must identify exactly one address. If it fits none or several, the
command fails and lists the candidates instead of guessing.

The address itself needs no auth. Matrikel, ejerlav and BFE need DAF_API_KEY;
without it they are left out with a warning.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a, err := findAdresse(cmd.ErrOrStderr(), strings.Join(args, " "), adresseLimit)
		if err != nil {
			return err
		}

		var warnings []string
		client, err := daf.NewClientFromEnv()
		if err == nil {
			err = client.AddJordstykke(a)
		}
		if err != nil {
			warnings = append(warnings, "matrikel lookup failed: "+err.Error())
		}
		printWarnings(cmd.ErrOrStderr(), warnings)

		payload := map[string]any{
			"top":          a,
			"alternatives": []daf.AdresseHit{},
			"warnings":     nonNil(warnings),
		}
		if adresseEnvelope {
			return encodeJSON(daf.Wrap("Address", payload))
		}
		if adresseRaw {
			return encodeJSON(a)
		}
		if adresseJSON {
			return encodeJSON(payload)
		}
		printAdresse(a)
		return nil
	},
}

func init() {
	adresseCmd.Flags().IntVar(&adresseLimit, "limit", 10, "max candidates to list when the text does not identify one address")
	adresseCmd.Flags().BoolVar(&adresseJSON, "json", false, "print parsed result as JSON")
	adresseCmd.Flags().BoolVar(&adresseRaw, "raw", false, "print only the address record (JSON)")
	adresseCmd.Flags().BoolVar(&adresseEnvelope, "envelope", false, "emit the shared {source,kind,version,data,fetchedAt} envelope (Kind=Address)")
	rootCmd.AddCommand(adresseCmd)
}

// findAdresse resolves the text and, when it does not identify one address,
// lists the candidates on w before returning the error.
func findAdresse(w io.Writer, query string, limit int) (*daf.Adresse, error) {
	a, err := daf.FindAdresse(query)
	var match *daf.AdresseMatchError
	if errors.As(err, &match) && len(match.Candidates) > 0 {
		fmt.Fprintln(w, "Candidates:")
		for i, h := range match.Candidates {
			if limit > 0 && i == limit {
				fmt.Fprintf(w, "  … and %d more\n", len(match.Candidates)-limit)
				break
			}
			fmt.Fprintf(w, "  - %s\n", h.Titel)
		}
	}
	return a, err
}

func printWarnings(w io.Writer, warnings []string) {
	for _, s := range warnings {
		fmt.Fprintf(w, "warning: %s\n", s)
	}
}

// nonNil makes an empty slice encode as [] rather than null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func printAdresse(a *daf.Adresse) {
	w := os.Stdout
	fmt.Fprintln(w, "Adresse")
	fmt.Fprintf(w, "  %s\n", a.Adressebetegnelse)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Identifiers")
	fmt.Fprintf(w, "  adgangsadresseUUID: %s\n", a.ID)
	if j := a.Jordstykke; j != nil {
		fmt.Fprintf(w, "  matrikelnummer:     %s\n", j.Matrikelnr)
		fmt.Fprintf(w, "  ejerlavskode:       %d\n", j.Ejerlav.Kode)
		fmt.Fprintf(w, "  ejerlavsnavn:       %s\n", j.Ejerlav.Navn)
		fmt.Fprintf(w, "  BFE:                %s\n", j.BFE)
	} else {
		fmt.Fprintln(w, "  matrikel/ejerlav:   ikke slået op")
	}
	fmt.Fprintf(w, "  kommunekode:        %s\n", a.Kommune.Kode)
	if k := a.Adgangspunkt.Koordinater; len(k) == 2 {
		fmt.Fprintf(w, "  ETRS89 (lon, lat):  %.6f, %.6f\n", k[0], k[1])
	}
	if p := a.Adgangspunkt.UTM32; len(p) == 2 {
		fmt.Fprintf(w, "  EPSG:25832 (x, y):  %.2f, %.2f\n", p[0], p[1])
	}

	fmt.Fprintln(w, "\nNext steps")
	if j := a.Jordstykke; j != nil {
		fmt.Fprintf(w, "  dafcli jordstykke %s --ejerlav %d\n", j.Matrikelnr, j.Ejerlav.Kode)
	}
	fmt.Fprintf(w, "  dafcli bygning --husnummer %s\n", a.ID)
}
