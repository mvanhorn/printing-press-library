# Phase 21 publish blocker: alphafold-db

Publish now selected (lane policy rev 2; agent decision under overnight batch authorization (2026-12-05), lane policy rev 2).
Required category: education (task brief). The publish repo has library/education/ (ankiweb, dreaming, lawhub, quranku), but
cli-printing-press 4.36.2 `publish package --category education` exits with:
  --category must be one of: ai, auth, cloud, commerce, developer-tools, devices, food-and-dining, health, maps, marketing, media-and-entertainment, monitoring, other, payments, productivity, project-management, sales-and-crm, social-and-messaging, travel
The same enum rejects `generate --category education`. cli-printing-press origin/main (9e897da5a) internal/categories has no education entry either.
Lane policy forbids reinstalling printing-press and requires the task category, so the lane parks here.

State at park: CLI promoted to ~/printing-press/library/alphafold-db (shipcheck 7/7 PASS, scorecard 87/100, full live dogfood 124/124, polish ship). Lock released by promote.
Resume: once the enum includes education (or a different category is chosen), run printing-press-publish against ~/printing-press/library/alphafold-db with PRESS_SCOPE=slot-11-86b194bf and PUBLISH_REPO_DIR=<cli-dir>/printing-press/.publish-repo-slot-11-86b194bf.

Resolution: orchestrator decision to publish under category health (protein/biomedical data, alongside clinical-trials and drug-enforcement). Published with publish package --category health.
