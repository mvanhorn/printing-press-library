### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-------------|--------------------|-------------|
| 1 | Current METAR for stations/state/bbox | cyanheads/aviation-weather-mcp-server get_metar; mcp-metar get_metar | (generated endpoint) metar get | json default, @state and bbox, hours back, --taf include, --select |
| 2 | TAF forecast | cyanheads get_taf; avweather-cli taf | (generated endpoint) taf get | json default, include METAR, valid/issue time |
| 3 | PIREPs near a point | finack/aviation-mcp pireps; cyanheads get_pireps | (generated endpoint) pirep get | radius, altitude band, min intensity, age |
| 4 | SIGMETs (domestic + intl) | cyanheads get_sigmets | (generated endpoint) sigmet get | hazard + level filters |
| 5 | G-AIRMETs (CONUS) | cyanheads get_airmets | (generated endpoint) gairmet get | product sierra/tango/zulu, hazard, forecast hour |
| 6 | AIRMETs (Alaska) | AWC API | (generated endpoint) airmet get | hazard/level |
| 7 | Center Weather Advisories | AWC API | (generated endpoint) cwa get | hazard filter |
| 8 | Meteorological Information Statements | AWC API | (generated endpoint) mis get | by CWSU |
| 9 | TFM Convective Forecast | AWC API | (generated endpoint) tcf get | geojson |
| 10 | Winds/temps aloft (FD) | avweather-cli winds | (generated endpoint) windtemp get | region/level/cycle |
| 11 | Alaska area forecasts | AWC API | (generated endpoint) areafcst get | region |
| 12 | Aviation forecast discussions | AWC API | (generated endpoint) fcstdisc get | WFO, aviation-only or full |
| 13 | Station info | cyanheads get_station_info | (generated endpoint) stationinfo get | ids/bbox |
| 14 | Airport info with runways | finack/aviation-mcp airport | (generated endpoint) airport get | runways, elevation, identifiers |
| 15 | Navaids | AWC API | (generated endpoint) navaid get | freq, mag dec |
| 16 | Fixes/waypoints | AWC API | (generated endpoint) fix get | lat/lon |
| 17 | Features and obstacles | AWC API | (generated endpoint) feature get; obstacle get | bbox geojson |
| 18 | Rate-limit and UA compliance | AWC docs (100 req/min) | (behavior in aviationweather-pp-cli doctor) client limiter under 100/min, descriptive User-Agent, 204 treated as empty | agents cannot get the IP blocked |
