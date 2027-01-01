# README/SKILL review findings (binance-pp-cli)

Agentic review of README.md and SKILL.md against the built CLI.
- Error: config path used the spec title slug (binance-spot-market-pp-cli); fixed to ~/.config/binance-pp-cli/config.toml.
- Error: troubleshooting described a non-existent "list" command for not found; replaced with invalid-symbol guidance (exit 3, Binance -1121).
- Warnings fixed: slippage recipe wording, trades --select example fields, candle cache path (data.db).
- Remaining generator boilerplate noted for retro (credential prose for a keyless API, generic sink list).
