# AviationWeather CLI Absorb Manifest

Accepted scope: agent decision under overnight batch authorization (2026-12-05), lane policy rev 2. Read-only, keyless. Deprecated endpoints (airsigmet, isigmet, dataserver) dropped, not stubbed: superseded by sigmet/metar/taf.

Sources: cyanheads/aviation-weather-mcp-server, finack/aviation-mcp, daedalus/mcp-metar, avweather-cli (npm), avwx-engine (PyPI).

### Absorbed (match or beat everything that exists)
| # | Feature | Best Source | Our Implementation | Added Value |
|---|---------|-------------|--------------------|-------------|
| 1 | Current METAR for stations/state/bbox | cyanheads/aviation-weather-mcp-server get_metar; mcp-metar get_metar | aviationweather-pp-cli metar | json default, @state and bbox, hours back, --taf include, --select |
| 2 | TAF forecast | cyanheads get_taf; avweather-cli taf | aviationweather-pp-cli taf | json default, include METAR, valid/issue time |
| 3 | PIREPs near a point | finack/aviation-mcp pireps; cyanheads get_pireps | aviationweather-pp-cli pirep | radius, altitude band, min intensity, age |
| 4 | SIGMETs (domestic + intl) | cyanheads get_sigmets | aviationweather-pp-cli sigmet | hazard + level filters |
| 5 | G-AIRMETs (CONUS) | cyanheads get_airmets | aviationweather-pp-cli gairmet | product sierra/tango/zulu, hazard, forecast hour |
| 6 | AIRMETs (Alaska) | AWC API | aviationweather-pp-cli airmet | hazard/level |
| 7 | Center Weather Advisories | AWC API | aviationweather-pp-cli cwa | hazard filter |
| 8 | Meteorological Information Statements | AWC API | aviationweather-pp-cli mis | by CWSU |
| 9 | TFM Convective Forecast | AWC API | aviationweather-pp-cli tcf | geojson |
| 10 | Winds/temps aloft (FD) | avweather-cli winds | aviationweather-pp-cli windtemp | region/level/cycle |
| 11 | Alaska area forecasts | AWC API | aviationweather-pp-cli areafcst | region |
| 12 | Aviation forecast discussions | AWC API | aviationweather-pp-cli fcstdisc | WFO, aviation-only or full |
| 13 | Station info | cyanheads get_station_info | aviationweather-pp-cli stationinfo | ids/bbox |
| 14 | Airport info with runways | finack/aviation-mcp airport | aviationweather-pp-cli airport | runways, elevation, identifiers |
| 15 | Navaids | AWC API | aviationweather-pp-cli navaid | freq, mag dec |
| 16 | Fixes/waypoints | AWC API | aviationweather-pp-cli fix | lat/lon |
| 17 | Features and obstacles | AWC API | aviationweather-pp-cli obstacle | bbox geojson; features via aviationweather-pp-cli feature |
| 18 | Rate-limit and UA compliance | AWC docs (100 req/min) | (behavior in aviationweather-pp-cli doctor) client limiter under 100/min, descriptive User-Agent, 204 treated as empty | agents cannot get the IP blocked |

### Transcendence (only possible with our approach)
| # | Feature | Command | Buildability | Score | Why Only We Can Do This | Long Description |
|---|---------|---------|--------------|-------|------------------------|------------------|
| 1 | Preflight brief | aviationweather-pp-cli brief | hand-code | 9/10 | Composes METAR, TAF, PIREPs near endpoints, and SIGMET/G-AIRMET/CWA polygons intersecting the route into one briefing | Use this command for a full preflight package across a departure/destination (and optional alternate) set. Do NOT use it for a single airport's forecast at a specific ETA; use 'taf-window' instead. |
| 2 | TAF ETA window | aviationweather-pp-cli taf-window | hand-code | 8/10 | Resolves TAF FM/BECMG/TEMPO/PROB groups over a time window into prevailing and worst-case conditions | Use this command for one airport's forecast conditions at a specific arrival/departure window. Do NOT use it for a multi-airport preflight package; use 'brief' instead. |
| 3 | Runway crosswind | aviationweather-pp-cli crosswind | hand-code | 8/10 | Joins airport runway headings with current METAR wind for head/cross/tailwind per runway end incl. gusts | none |
| 4 | Flight-category scan | aviationweather-pp-cli categories | hand-code | 7/10 | Derives ceiling and sorts a state/bbox worst-first with category counts | Use this command to scan a whole state or bounding box for IFR/LIFR pockets. Do NOT use it to find usable airports near one specific airport; use 'alternates' instead. |
| 5 | Alternates finder | aviationweather-pp-cli alternates | hand-code | 7/10 | Joins nearby airports (runway length) with METAR categories, sorted by distance | Use this command to find usable airports near one specific airport. Do NOT use it to survey a whole state's conditions; use 'categories' instead. |
| 6 | METAR trend | aviationweather-pp-cli trend | hand-code | 6/10 | Computes category transitions, pressure tendency and temp/dewpoint spread from hours-back METARs | none |

Hand-code count: 6. Stubs: none.
