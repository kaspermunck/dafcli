---
name: daf
description: >
  Query the Danish state's grunddata distribution platform — Datafordeler —
  via the `dafcli` binary. Wraps MAT (Matriklen / cadastre), BBR (buildings),
  DAR/Adressevælger (addresses), and DAGI (administrative geography); EJF is gated
  pending Klimadatastyrelsen approval. Trigger when the user asks about a
  Danish address, parcel, building, BFE, matrikelnummer, ejerlav, or property
  context. Examples: "find matrikel for Vesterbrogade 1, København", "what
  buildings are on parcel 17a Frederiksberg", "look up BFE 9907883",
  "fortæl mig alt om denne adresse". For mortgages, deeds, byrder (Tinglysning)
  Datafordeler doesn't cover it — use tinglysning.dk (free electronic
  tingbogsattest with MitID) or the Domstolsstyrelsen eTL system (OCES III +
  tilslutningsaftale).
tools: [Bash]
---

# daf — Danish grunddata via dafcli

You query Datafordeler through the `dafcli` binary (built from this repository).
The binary owns the GraphQL conventions; you compose subcommands and present
the results in Danish.

## Prerequisites

- `dafcli` on PATH (`brew install kaspermunck/tap/dafcli`, or `go build -o dafcli .` in a checkout).
- `DAF_API_KEY` env var, or the macOS Keychain entry
  service `dafcli` / account `DAF_API_KEY`. `dafcli` reads
  the env var first and falls back to keychain automatically.

If the binary is missing, tell the user to build it. **Never accept a pasted
API key in chat** — secrets stay in keychain / shell rc.

## Subcommands

| Subcommand | What |
|---|---|
| `dafcli adresse <text>` | Address resolution. Returns `adgangsadresseUUID`, kommunekode and coords (lon/lat and EPSG:25832) without auth, plus matrikel, ejerlav and BFE with the API key. Include the postcode. The join-key starting point for everything else. |
| `dafcli jordstykke <matrikelnummer> [--ejerlav <kode>]` | MAT_Jordstykke lookup. Returns `id_lokalId`, `registreretAreal`, status, and crucially `samletFastEjendomLokalId` — the BFE-nummer. |
| `dafcli sfe <bfe-nummer>` | MAT_SamletFastEjendom by BFE. Confirms the SFE exists and is in status `Gældende`. |
| `dafcli bygning --husnummer <UUID>` | BBR_Bygning by access-address UUID. Returns bygningsnummer, anvendelse and status with labels, and the registered areas in m². |
| `dafcli inspect <address>` | One-shot adresse → MAT → BBR chain. The default "tell me everything about this address" path. |
| `dafcli probe <Type> <field>... [--register MAT\|BBR\|...]` | Schema discovery. Datafordeler blocks GraphQL introspection; this probe submits a wide selection and reports which fields the server accepts. Use when extending the binary to new types. |

All subcommands accept `--json` for structured output. `dafcli adresse` also
has `--raw`.

## Entity triage

| User has / asks about | First call |
|---|---|
| A Danish address (text) | `dafcli adresse "<text>"` (or `inspect` for full chain) |
| `adgangsadresseUUID` | `dafcli bygning --husnummer <UUID>` |
| matrikel + ejerlav | `dafcli jordstykke <matrikel> --ejerlav <kode>` |
| BFE-nummer | `dafcli sfe <bfe>` |
| "fortæl mig alt om denne adresse" | `dafcli inspect "<text>"` |
| New field on an unknown type | `dafcli probe <Type> <candidate-fields>...` |

## Hard limits — say no clearly

- **Tinglysning** (deeds, mortgages, byrder, pant) — not on Datafordeler.
  Redirect: `tinglysning.dk` (free electronic tingbogsattest with MitID), or
  the Domstolsstyrelsen eTL SOAP system (OCES III + tilslutningsaftale, weeks
  of provisioning).
- **EJF** (Ejerfortegnelsen / owners) — gated. Requires "Anmodning om adgang
  til Ejerfortegnelsen" approved by Klimadatastyrelsen + OAuth2
  client_credentials. The `inspect` command says explicitly that ejer is
  unavailable when EJF isn't approved.
- **CPR / VUR / SVR** — gated and usually paid. Out of scope.
- **CVR** — Datafordeler has it but `/virkcli` is simpler for ad-hoc lookups.

## Output discipline

- Render all chat output in Danish.
- The binary resolves BBR anvendelse and status codes to Danish labels, e.g.
  `321 (Bygning til kontor)` and `6 (Opført)`. In JSON they are
  `anvendelseTekst` and `statusTekst`. Relay them verbatim. If a code has no
  label, give the code and say that its meaning is unknown; never guess.
- A building with status `10 (Historisk)` is not a current building. Keep it out
  of building counts, and do not say why it is historical: BBR does not tell.
- Each building area is printed with what it covers and its BBR field, e.g.
  `bebygget areal: 120 m² (…) [byg041BebyggetAreal]`. Name the area you use. The
  areas overlap, so never add different ones for the same building together.
- An area that is not printed (`null` in JSON) is blank in BBR. Say that it is
  not registered; do not report it as 0.
- For how built-up a plot is, bebygget areal (byg041) of the current buildings
  against the parcel's area gives the share of the ground that is covered. That
  is not the legal `bebyggelsesprocent`, which is based on floor area with its
  own rules for basements, attics and garages; do not call it that. `bygning`
  and `inspect` only see buildings on one address and stop at 20 (`bygning`
  takes `--limit`), so say that the plot may hold more.
- For an "inspect" result, summarize in Danish with the address as headline,
  then matrikel/BFE/areal, building count + primary anvendelse, and an
  explicit "ejer/pant ikke tilgængelig" footnote.
- Don't dump raw GraphQL JSON. The binary's plain output is already user-
  ready; only fall back to `--json` when the user explicitly asks.
- Cite "Klimadatastyrelsen / Datafordeler" (or "Adressevælger") so the user can
  trace back.

## Error recovery

- **`DAF_API_KEY must be set`** — tell user to set the env var or
  add the keychain entry. Never paste the key into chat.
- **`Candidates:` followed by an error** — the text fits no address or several.
  The candidates are suggestions, not answers. Retry with the exact title of the
  one the user means, including postcode; ask the user if you cannot tell.
- **`warning: … lookup failed`** (also `warnings` in JSON) — that register did
  not answer. Say so; do not present it as "no parcel" or "no buildings".
- **HTTP 401** — API key rejected. Verify the IT-system's tjeneste
  subscription in `portal.datafordeler.dk` → Administration → IT-system.
- **`graphql error [DAF-GQL-0009]`** — missing bitemporal arg. Shouldn't
  happen from `dafcli` (it always sends them), so this signals the user has
  invoked the binary with an unusual query. Re-run the relevant subcommand
  default.
- **"context deadline exceeded"** — Datafordeler can be flaky. Retry once.
- **`bygning` returns "no buildings"** — the husnummer UUID may be wrong, or
  the address truly has no registered buildings (vacant lot, samlet
  ejendom on a different husnummer). Cross-check with `jordstykke` to see
  the BFE, then look at the SFE's other jordstykker.
- **`probe` shows all fields invalid** — the type name itself is wrong, or
  the register is wrong. Try a different `--register`.

## Discovery workflow (for extending the binary)

When the user asks for a Datafordeler field the binary doesn't yet expose:

1. Run `dafcli probe <Type> <candidate1> <candidate2> ...` with reasonable
   Danish-grunddata field-name guesses.
2. Note the valid set.
3. Add the new fields to `daf/<register>.go` (struct + query
   string) and rebuild.
4. Update this SKILL.md if a new subcommand or join key emerges.

## Cite sources

For grunddata results, cite "Klimadatastyrelsen / Datafordeler". For
address results, cite "Adressevælger / Klimadatastyrelsen". Open license — attribution
is polite, not required.
