# Phase 4.85 output review
status: WARN (2 warnings), both fixed:
- term genes ranking: rows come back in accession order, so a capped scan ranked unreviewed entries. Now defaults to reviewed Swiss-Prot proteins (--reviewed) with --max 5000; GO:0006915/9606 ranks BAX, BCL2, TP53, RIPK1 first. Truncation note on stderr.
- gene evidence buckets did not sum to total: added `unclassified` bucket (P04637: 837+136+4+46+20 = 1043).
