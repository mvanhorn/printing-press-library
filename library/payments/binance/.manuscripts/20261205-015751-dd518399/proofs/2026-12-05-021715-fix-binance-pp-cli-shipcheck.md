# binance-pp-cli shipcheck

Run 1: 7/7 legs PASS, scorecard 95/100 (A), verify PASS. Live sample probe 4/5: candles rows carried no symbol token.
Fix: candles rows now include symbol and interval. gofmt applied to binance_market.go and generated which.go.
Run 2: 7/7 legs PASS, scorecard 95/100 (A), live sample probe 5/5 (100%).
Remaining WARN: one generated dead helper (endpointPositionalArgs), generator-owned.
go test -count=1 ./... : all packages ok.
Verdict: ship
