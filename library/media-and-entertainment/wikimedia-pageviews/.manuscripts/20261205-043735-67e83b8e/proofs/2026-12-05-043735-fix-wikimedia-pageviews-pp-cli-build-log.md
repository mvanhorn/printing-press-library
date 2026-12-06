# wikimedia-pageviews-pp-cli build log
- Generated 27 endpoint commands across 10 resources from the hand-authored internal YAML spec (apis.guru swagger metrics subset plus live-verified AQS 2.0 top-per-country and mediarequests).
- Hand-coded 8 commands: summary, compare (absorbed row 14), spikes, breakdown, trending, top-history, health-report, attention-gap. Shared helpers in aqs_helpers.go and top_lists.go. No stubs.
- Zero-fill: AQS omits zero days and answers 404 for empty windows; fetchArticleDaily fills both with zero. Default window ends two days ago (data lag).
- top-history stores complete daily top lists with a per-day coverage table and reports only against covered days.
- Requests are serial; the generated client honors Retry-After / adaptive backoff on 429.
- Unit tests: aqs_novel_test.go (stats, spikes, top diff/noise, top-history coverage, monthly collector, bot signals, window parsing).
- Live smoke: all 8 commands returned real data. 2026-11-02 en.wikipedia top list is a genuine upstream 404; examples use 2026-12-02.
