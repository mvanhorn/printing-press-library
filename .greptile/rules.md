# Review the changed CLI against its source and published contract

- Compare the request, response parser and CLI output with the checked-in
  specification or recorded example. Check a single result, an empty page,
  a next cursor and a partial failure. Show the exact field or record lost.
- For incremental sync, start with a cache older than one page. Check that
  a short fetch cannot mark the entire history complete. Advance the cursor
  only for durable records and verify safe replay after an interrupted write.
- Check cache keys across accounts, time periods, categories and data
  sources. For example, regular season and playoff results can share the
  same team and year. Check that live mode cannot silently return stale data.
- For a reprint, check the actual behavior against the existing patch ledger
  and the manuscript evidence. Distinguish generator-wide defects from a
  single adapter's mapping. Report a concrete command and wrong result.

Use recorded or synthetic examples. Keep credentials and private responses
out of review comments.
