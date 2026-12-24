# Novel features brainstorm (subagent audit trail)
Personas: Priya (CRM/ops analyst, weekly CSV enrichment), Dan (dispatcher, depot ranking), Sam (forms dev, postcode failure triage), Ruth (civic-data researcher, constituency rollups).
Candidates (15): enrich, check, audit, distance, closest, within, matrix, rollup, boundary-shift, locate, codes, here, normalize, compare, reverse-enrich.
Survivors: enrich 10, check 10, distance 9, closest 8, rollup 7, locate 7 (all hand-code, pp:data-source live).
Killed: audit->check, within->closest, matrix->closest, boundary-shift->rollup, codes (thin wrapper), here (thin rename of postcodes reverse), normalize->check, compare->distance, reverse-enrich->enrich (--lat-col/--lon-col).
