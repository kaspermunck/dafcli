package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/kaspermunck/dafcli/daf"
	"github.com/spf13/cobra"
)

var (
	inspectJSON     bool
	inspectEnvelope bool
)

var inspectCmd = &cobra.Command{
	Use:   "inspect <address>",
	Short: "End-to-end address → MAT → BBR chain for a Danish address",
	Long: `Resolves an address, looks up its parcel in MAT (with BFE), and lists the
buildings on the access-address from BBR. The one-shot path for "tell me what
you can see about this address."

If one register fails, the rest is still returned. The failure is printed as a
warning and listed under "warnings" in JSON output.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := daf.NewClientFromEnv()
		if err != nil {
			return err
		}
		a, err := findAdresse(cmd.ErrOrStderr(), strings.Join(args, " "), 10)
		if err != nil {
			return err
		}

		var warnings []string
		var jordstykker []daf.Jordstykke
		err = client.AddJordstykke(a)
		if err == nil {
			j := a.Jordstykke
			jordstykker, err = client.Jordstykker(j.Matrikelnr, strconv.Itoa(j.Ejerlav.Kode), 5)
		}
		if err != nil {
			warnings = append(warnings, "matrikel lookup failed: "+err.Error())
		}
		bygninger, bbrErr := client.BygningerByHusnummer(a.ID, 20)
		if bbrErr != nil {
			warnings = append(warnings, "BBR lookup failed: "+bbrErr.Error())
		}
		printWarnings(cmd.ErrOrStderr(), warnings)

		payload := map[string]any{
			"adresse":     a,
			"jordstykker": jordstykker,
			"bygninger":   bygninger,
			"warnings":    nonNil(warnings),
		}
		if inspectEnvelope {
			return encodeJSON(daf.Wrap("AddressInspection", payload))
		}
		if inspectJSON {
			return encodeJSON(payload)
		}

		printInspect(a, jordstykker, bygninger, bbrErr != nil)
		return nil
	},
}

func init() {
	inspectCmd.Flags().BoolVar(&inspectJSON, "json", false, "print full chain result as JSON")
	inspectCmd.Flags().BoolVar(&inspectEnvelope, "envelope", false, "emit the shared envelope (Kind=AddressInspection)")
	rootCmd.AddCommand(inspectCmd)
}

func printInspect(a *daf.Adresse, js []daf.Jordstykke, bs []daf.Bygning, bbrFailed bool) {
	w := os.Stdout
	fmt.Fprintf(w, "Adresse: %s\n", a.Adressebetegnelse)
	fmt.Fprintf(w, "  adgangsadresseUUID: %s\n", a.ID)
	if j := a.Jordstykke; j != nil {
		fmt.Fprintf(w, "  matrikelnr / ejerlav: %s, %s (%d)\n", j.Matrikelnr, j.Ejerlav.Navn, j.Ejerlav.Kode)
	} else {
		fmt.Fprintln(w, "  matrikelnr / ejerlav: opslag fejlede")
	}

	if len(js) > 0 {
		fmt.Fprintln(w, "\nMAT_Jordstykke")
		for _, j := range js {
			fmt.Fprintf(w, "  - id_lokalId %s, %d m², status %s, BFE %s\n", j.IDLokalId, j.RegistreretAreal, j.Status, j.SamletFastEjendomLokalId)
		}
	}

	if bbrFailed {
		fmt.Fprintln(w, "\nBBR_Bygning — opslag fejlede")
	} else {
		fmt.Fprintf(w, "\nBBR_Bygning — %d stk.\n", len(bs))
	}
	for _, b := range bs {
		anvLabel := daf.BBRAnvendelseLabel(b.Anvendelse)
		anv := b.Anvendelse
		if anvLabel != "" {
			anv = fmt.Sprintf("%s (%s)", b.Anvendelse, anvLabel)
		}
		fmt.Fprintf(w, "  - bygning %d, anvendelse %s, status %s\n", b.Bygningsnummer, anv, b.Status)
	}

	fmt.Fprintln(w, "\nEjer + pant: ikke tilgængelig — EJF kræver godkendelse, Tinglysning kører separat.")
}
