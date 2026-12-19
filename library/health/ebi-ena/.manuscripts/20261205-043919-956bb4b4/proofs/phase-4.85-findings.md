# Phase 4.85 output review

status: WARN (1 finding), fixed in-session.

- ranking-and-silent-drops (warning): tally counted only the first 25 vocabulary values by default, dropping RNA-Seq and WGS for human runs and reporting 63% unmatched. Fix: --max-values now defaults to 0 (every value); the JSON envelope carries complete=true/false and a note when values were skipped or counts failed. Verified live: tally read_run --query 'tax_tree(9606)' --by library_strategy counts 41 values, top RNA-Seq 2,922,636, unmatched 0, complete true.
- runs-for and audit timed out at the 10s probe limit during the review; re-timed at 2.9s and 3.3s. ENA latency varies; not a code defect.
