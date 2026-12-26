# dafcli

A CLI for querying Danish grunddata via the Datafordeler GraphQL APIs (Klimadatastyrelsen).

## Stack

- Go, structured as a cobra CLI
- `daf/` package: GraphQL client, Adressevælger client, typed queries per register
- `cmd/` package: cobra subcommands
- Auth via env var `DAF_API_KEY`, with macOS Keychain fallback (service `dafcli` / account `DAF_API_KEY`)

## CLI commands

```
dafcli adresse <text>                       # address → UUID + coordinates (no auth), matrikel (API key)
dafcli jordstykke <matrikel> [--ejerlav]    # MAT_Jordstykke; returns BFE via samletFastEjendomLokalId
dafcli sfe <bfe>                            # MAT_SamletFastEjendom by BFE-nummer
dafcli bygning --husnummer <UUID>           # BBR_Bygning by access-address UUID
dafcli inspect <text>                       # one-shot adresse → MAT → BBR chain
dafcli probe <Type> <field>... [--register MAT|BBR|...]   # schema discovery (introspection blocked)
```

All subcommands accept `--json`. `adresse` also has `--raw`.

Build: `go build -o dafcli .`
Install to PATH: `go install ./...` (binary lands in `~/go/bin`).

## Skill

A Claude Code skill named `daf` (in your skills directory) delegates to this
binary and handles the natural-language → subcommand triage. Same pattern as
the sibling CLIs in this suite.

## Datafordeler GraphQL conventions

These are non-obvious — the `daf` package encapsulates them so subcommands stay
clean. They were verified empirically against prod — Datafordeler's own docs
are vague.

- **Auth**: `?apiKey=<KEY>` query parameter (NOT `Authorization` header — that returns 401).
- **Bitemporal**: every query requires `registreringstid` + `virkningstid` (ISO-8601 with `.000Z`). Missing them → `DAF-GQL-0009`.
- **Connection types**: root queries return `{ nodes { ... } }` Relay envelopes.
- **Filtering**: HotChocolate `where: { field: { eq: "value" } }`. Operators: `eq, neq, in, nin, contains, startsWith, gt, gte, lt, lte`.
- **Schema introspection blocked** (`HC0046`) — use `dafcli probe` to discover field names.
- **Field naming**: `id_lokalId` (capital L), `matrikelnummer` (full word). Many obvious guesses (`bfeNummer`, `ejerlav`, `samletFastEjendom`) don't exist on Jordstykke.
- **Danish chars in field names** (ø/å/æ) trigger `HC0011`. The schema spells them out instead: `byg049ArealAfOverdaekketAreal`.
- **One unknown field fails the whole query.** Check a new field with `dafcli probe` before adding it.
- **Error messages MUST scrub the API key**: Go's `net/http` embeds the request URL in transport errors, leaking `?apiKey=…` into logs. See `daf.Client.scrubError`.

## Cross-register navigation

```
Adressevælger text  →  adgangsadresseUUID  (= DAR Husnummer.id_lokalId)
                                    │
                                    ▼
                       DAR_Husnummer.jordstykke
                                    │
                                    ▼
                       MAT_Jordstykke (where id_lokalId eq …)
                                    │
                                    ├─ matrikelnummer + ejerlavLokalId → MAT_Ejerlav (kode, navn)
                                    │
                                    └─ samletFastEjendomLokalId  =  BFE-nummer
                                                  │
                                                  ▼
                                  MAT_SamletFastEjendom (where id_lokalId eq BFE)

adgangsadresseUUID  =  DAR Husnummer.id_lokalId  =  BBR Bygning husnummer
```

## Endpoints

- GraphQL prod: `https://graphql.datafordeler.dk/<REGISTER>/v2` (REGISTER ∈ {MAT, BBR, DAR, DAGI, EJF, ...})
  - **Versions are retired in place.** `/v1` stopped serving in September 2026 and now returns
    `404` with an *empty body* — no error payload, nothing to parse. `daf.graphqlAPIVersions` lists
    the versions tried in order on a 404; extend it when Datafordeler moves past the last one.
- Adressevælger (open): `https://adressevaelger.dk/husnumre/soeg?tekst=…&token=adressevaelger123` and
  `/husnumre/<UUID>`. The token is a public placeholder. The search is fuzzy, ignores a town given
  without a postcode, caps at 100 hits and rejects texts over 73 characters. Never trust its first
  hit; `matchAdresse` decides.
- DAWA (`api.dataforsyningen.dk`) closed permanently on 1 October 2026.
- Legacy REST (phasing out 30 June 2026): `https://services.datafordeler.dk/<REGISTER>/...`
- OAuth2 token (for EJF / certificate auth): `https://auth.datafordeler.dk/realms/distribution/protocol/openid-connect/token`

## Out of scope

- **EJF** (Ejerfortegnelsen / owners) — gated; requires Klimadatastyrelsen approval + OAuth2 client_credentials.
- **Tinglysning** (deeds, mortgages, byrder, pant) — not on Datafordeler. Domstolsstyrelsen eTL system; OCES III + tilslutningsaftale.
- **CPR / VUR / SVR** — gated and usually paid.
- **CVR** — Datafordeler exposes it, but for ad-hoc company lookups [`virkcli`](https://github.com/kaspermunck/virkcli) wraps the dedicated VIRK distribution endpoint more ergonomically.

## Releasing

To publish a version, change the number in `VERSION` and merge it to `main`. The release workflow
tests, tags, publishes the binaries and updates the Homebrew formula. Don't create tags or GitHub
releases by hand. If the run fails, re-run its failed jobs. Never reuse a published number.

## This repository is public

`dafcli` is a standalone tool. Nothing personal or private may enter code, comments, tests, docs,
branch names, commit messages, pull requests or release notes. Use invented or generic examples.
