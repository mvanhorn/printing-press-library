# Upwork reader acceptance

On 2027-01-01 from 19:17 to 19:18 Chile time (UTC−03:00), the embedded reader ran against signed-in Chrome with English labels. Each row below is a separate invocation of `upwork-pp-cli` with the arguments shown. All exited 0. Job IDs are placeholders. The detail check used the first search result. The cost report used a separate job. Each search loaded a fresh page, so counts across commands can differ.

| Arguments | Observed result and checks |
|---|---|
| `listings find --query wordpress --json` | 10 jobs, 10 distinct IDs. Every title and summary was nonempty. |
| `listings detail --id "$FIRST_ID" --json` | ID matched, buyer and summary present, requiredConnects 14. |
| `invitations --json` | invitations was an array. Contents and size withheld. |
| `shortlist --query wordpress --max-proposals 20 --json` | 4 matches sorted by ascending proposal ceiling, all between 0 and 20. All 3 overLimit rows exceeded 20. 3 unknownOrOpenEnded rows stayed separate. |
| `verification --query wordpress --json` | 9 verified and 1 unverified. Each bucket agreed with its payment label. |
| `contracts --query wordpress --json` | 4 fixed and 6 hourly. Checked each row against the start of its terms. |
| `competition --query wordpress --json` | 8 bounded, medianBoundedCeiling 35. The sum of band counts equaled bounded plus unknownOrOpenEnded. |
| `repairs --query wordpress --json` | 5 matched and 5 other. Each signal occurred in its source row. Only matched rows had signals. |
| `connects --id "$SECOND_ID" --json` | Both inputs present. Confirmed shortfall equals max(0, required − available). Account values withheld. |
| `watchlist --data-source live --json` | 10 entries. Each contained only id, url and title. |
| `sync --db "$DB" --json` | 10 stored watchlist rows, all with id equal to url. Sync timestamp recorded. |
| `search wordpress --data-source local --db "$DB" --json` | 3 matches with Node unavailable. All 3 were in the temporary index. |

The [Press live matrix](live-cases.json) lists each command, check type and outcome from a separate full run. The [acceptance marker](phase5-acceptance.json) identifies the tested source. Skips are unverified. The [research notes](../research/research.json) document page routes, extracted fields and known limitations.

The matrix field `omitted_write_probes` refers only to absent `error_path_real` checks. Other checks for those commands ran and are listed individually.
