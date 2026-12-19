# Polish (Phase 5.5), chembl

Polish pass:
  Verify:      100% -> 100%
  Scorecard:   94 -> 97 (+3)
  Tools-audit: 0 -> 0 pending findings
  Dogfood:     WARN -> PASS
  Fixed: numeric max_phase / mw_freebase / alogp / qed_weighted / num_ro5_violations in target ligands, target drugs and molecule profile JSON (null when missing); removed dead helpers hasChangedLocalFlags and requiredInputWaived; gofmt.
  Skipped: 50 raw gosec findings, all in generator-emitted files (retro); cache_freshness 5/10 (generator did not emit freshness helper).
  ship_recommendation: ship

Post-polish live dogfood rerun (source changed): PASS 332/332, acceptance marker re-minted. Category switched to health per orchestrator instruction (education is not in the 4.36.2 category enum).
Decisions: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2.
