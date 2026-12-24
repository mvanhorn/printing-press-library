# ebi-ena-pp-cli shipcheck

Run 1: 7/7 legs PASS, scorecard 92/100 Grade A. Sample output probe 3/5: runs-for example used samplesheet output that does not echo the study accession; tally example (library_strategy over tax_tree(9606), 41 counts) timed out at 10s.

Fixes: narrative examples switched to runs-for --as manifest --limit 3 and tally --by library_layout; tally concurrency 4 -> 6 and default --max-values 60 -> 25.

Run 2: 7/7 legs PASS (verify PASS, validate-narrative PASS, dogfood PASS, workflow-verify workflow-pass, apify-audit PASS, verify-skill PASS, scorecard PASS). Scorecard 93/100 Grade A. Sample output probe 5/5.

Every novel command was run live: runs-for (paired split, samplesheet, md5), fields check (bad field, bad vocab value, case-insensitive vocab match, exit 2 on invalid), tally (library_layout PAIRED/SINGLE sums to total), resolve (run, secondary study, biosample, taxon, assembly, unknown), audit (read_run fill rates with missing accessions).

Verdict: ship
