# Phytosanitary & Fumigation Organizer

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools for micro and small businesses in India and the Philippines.

Explainer: https://sreenivas-sadhu-prabhakara.github.io/phytosanitary-fumigation-organizer/

## What it does

Perishable agri shipments rot while phytosanitary certificates and fumigation records lag. This tool keeps them in step with the vessel:

- **Destination requirement** — for each shipment, whether a phytosanitary certificate, an import permit, a commodity treatment and ISPM 15 packaging treatment are needed, from destination rules you record (with source and checked-on date). Most specific rule wins, field by field; with nothing recorded it falls back on the ISPM 32 commodity category and labels the answer an estimate.
- **Plant-quarantine application** — a draft in the fields of the ISPM 12 model phytosanitary certificate, filled from the shipment, your exporter profile and the logged treatments, with every missing field listed. Print it or download as text.
- **Treatment certificate log** — fumigation / heat-treatment certificates checked against a schedule: dose, exposure, temperature, final gas concentration, concentration × time (trapezoidal rule over the readings), core temperature and minutes, and timing against the sailing date.
- **Inspection reminders** — a backwards plan from the cargo cut-off (or ETD less a buffer): book fumigator, start treatment, certificate logged, book inspection, inspection, phyto in hand — each overdue / due soon / on track / done. The board lists shipments most urgent first.

## Who it's for

Agri and processed-plant-product exporters — fresh fruit and vegetables, spices, grains, coir and cocopeat, seeds, dried and processed plant products — who handle their own plant-quarantine paperwork.

## The named rules it implements

| Rule | What the tool does with it |
|---|---|
| International Plant Protection Convention (IPPC) | Phyto certificates are issued by the exporting NPPO to the importing country's requirements; the tool records those requirements rather than inventing them |
| ISPM 12 — Phytosanitary certificates | Application laid out in the model certificate's fields |
| ISPM 15 — Regulation of wood packaging material in international trade | Solid wood packaging → treatment + IPPC mark required; processed wood (plywood, OSB, particle board, veneer) outside it. HT schedule 56 °C core for 30 min shipped; MB bands shipped as read from Annex 1 and labelled *check current rules* |
| ISPM 32 — Categorization of commodities according to their pest risk | Categories 1–4 used only as a labelled fallback estimate |
| India — Destructive Insects and Pests Act, 1914; DPPQS | Named as the plant-quarantine authority for Indian exports |
| Philippines — Plant Quarantine Law of 1978 (PD 1433); Bureau of Plant Industry | Named as the plant-quarantine authority for Philippine exports |
| Montreal Protocol | A rule asking for methyl bromide carries a note: MB is phased out except for quarantine and pre-shipment use; confirm the destination accepts it |

## Install and run

Go 1.25+, standard library only.

```sh
go build -o phytosanitary-fumigation-organizer .
./phytosanitary-fumigation-organizer                 # http://127.0.0.1:8080
./phytosanitary-fumigation-organizer -addr 127.0.0.1:8137 -data ~/phyto.json
go test ./...
```

Data lives in one JSON file (`-data`, default `./phytosanitary-fumigation-organizer-data.json`), written atomically with owner-only permissions. The interface is embedded in the binary; the tool makes no outbound network calls.

Layout: `main.go` (flags), `server.go` (JSON API + embedded `web/`), `store.go` (atomic JSON file), `internal/phyto/` (pure logic and tests), `docs/` (Pages explainer).

## Scope and accuracy

What it does **not** do:

- **No country's import conditions are shipped.** They change and only the destination's current text counts; you record each rule with its source. A rule checked over a year ago (or never dated) is flagged.
- **No commodity fumigation schedules are shipped** — only the ISPM 15 wood-packaging ones. Add the schedule your import permit or the destination names. The ISPM 15 methyl bromide bands (21/16/10 °C; CT 650/800/900 g·h/m³; final 24/28/32 g/m³ over 24 h) are labelled *check current rules*.
- **The application is a draft, not an official form**, and no form number is claimed. It is not submitted anywhere — key it into DPPQS's online system or take it to a BPI plant-quarantine office.
- **Lead times are this tool's conventions** (calendar days, no holiday calendar): book fumigator 2 days ahead, treatment 2 days, book inspection 3 days ahead, inspection to certificate 2 days, cut-off 2 days before ETD, remind 3 days ahead. Set your own.
- **The treatment-to-sailing age limit defaults to off.** Some destinations limit it; set it if yours does (check current rules).
- "Treatment done" in the plan means enough certificates are linked to the shipment; whether each passes its check is shown separately on the certificate.
- Not legal advice. Confirm every requirement with the destination NPPO, your import permit, DPPQS or the Bureau of Plant Industry.

## Licence

MIT — see [LICENSE](LICENSE).
