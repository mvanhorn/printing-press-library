# Novel features review

## Customer model

### Researcher preparing a recurring briefing

They keep a list of public references, add URLs to a notebook, and look up source states individually. Each week they confirm the references are usable before opening the notebook. A successful add request does not establish that all expected references are present and active.

### Documentation maintainer loading revisions

They send publishable Markdown and PDFs through the upload endpoint and check whether processing finished. They load the latest revisions and verify the new sources each week. A rejected file can interrupt a batch after other files have already been uploaded.

### Automation operator inventorying notebooks

They page through owned or shared notebooks, list each notebook’s sources, and assemble metadata for downstream scripts. They capture weekly inventories and check what changed. An interrupted scan can look like a genuine removal.

## Candidates (pre-cut)

| Feature | Command | Persona | Source | Verdict |
|---|---|---|---|---|
| Source readiness | sources readiness | Researcher, maintainer | Persona, service | Keep |
| Expected URL reconciliation | sources reconcile | Researcher | Persona, service | Keep |
| Notebook inventory | notebooks inventory | Operator | Persona, cross-entity | Keep |
| Inventory comparison | notebooks inventory-diff | Operator | Persona, cross-entity | Keep |
| Upload file inspection | sources inspect-file | Maintainer | Persona, service | Keep |
| Readiness daemon | sources watch | Researcher, maintainer | Service | Cut |
| Duplicate dashboard | sources duplicates | Researcher | Persona | Cut |
| Automatic repair | sources repair | Maintainer | Service | Cut |
| Notebook totals | notebooks totals | Operator | Cross-entity | Cut |
| Persistent history | notebooks history | Operator | Cross-entity | Cut |
| Upload extraction estimator | sources estimate-words | Maintainer | Service | Cut |
| Generated briefing | notebooks brief | Researcher | Persona | Cut |

## Survivors and kills

### Survivors

| Feature | Command | Score | Buildability | Evidence |
|---|---|---|---|---|
| Source readiness | sources readiness | 9/10 | hand-code | List every source page for the weekly research or documentation handoff and group unresolved resource names and Google error details. |
| Expected URL reconciliation | sources reconcile | 8/10 | hand-code | Compare a researcher's weekly newline-delimited input list to optional originalUrl values across pages. Sources without a known URL do not establish a match. |
| Notebook inventory | notebooks inventory | 8/10 | hand-code | Join ListNotebooks with bounded per-parent ListSources and preserve completeness across a weekly metadata capture. |
| Inventory comparison | notebooks inventory-diff | 7/10 | hand-code | Compare two complete captures from the same account and selection by full resource names, using displayName and source state. |
| Upload file inspection | sources inspect-file | 7/10 | hand-code | Share upload's accepted MIME types and 209,715,200-byte maximum for checking revision files without an upload. |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---|---|---|
| Readiness daemon | A background process adds quota and lifecycle costs. | sources readiness |
| Duplicate dashboard | Reconciliation already reports duplicate matches in context. | sources reconcile |
| Automatic repair | Deletion is unavailable and retries may duplicate sources. | sources readiness |
| Notebook totals | Inventory can return the counts and records together. | notebooks inventory |
| Persistent history | Explicit snapshots deliver comparisons without account-scoped storage. | notebooks inventory-diff |
| Upload extraction estimator | Local code cannot verify Google's extracted word count. | sources inspect-file |
| Generated briefing | The documented API lacks notebook retrieval and synthesis. | sources readiness |
