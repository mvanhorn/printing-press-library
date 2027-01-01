## Customer model

1. Helsinki-region commuter (Kirsi, takes the R train Kerava to Helsinki, plus the IC to Tampere twice a week)
   - Today: opens the Junat app or junalahdot.fi, looks up the HKI or KE board, scrolls to find her train, works out the delay by comparing scheduled and estimated times herself. If she uses the raw API, she has to already know that "Helsinki asema" is HKI and that commuter trains are listed by `commuterLineID` rather than train number.
   - Weekly ritual: checks the board every morning before leaving. On Tampere days she checks one long-distance train (IC 27) by number: is it on time, which track, how many cars and is there a restaurant car.
   - Frustration: the raw `live-trains/station/HKI` response is a list of trains, each with a full timetable. The row she needs (her station, her direction, delay in minutes, track, cancelled) is buried inside it. Station names don't resolve to codes. Train status, composition and GPS position are three separate calls.

2. Winter driver / road-trip planner (Antti, drives E18 Helsinki to Turku and Route 4 north to Oulu in winter)
   - Today: uses liikennetilanne.fintraffic.fi in a browser, clicks weather station icons and camera thumbnails along the road one at a time.
   - Weekly ritual: before a drive (usually weekly in winter), checks road surface temperature, friction or condition forecasts, and a few cameras along the route, plus any roadworks or incidents on that road number.
   - Frustration: the weather station, weathercam and traffic-message feeds are separate, keyed by numeric IDs and returned as large GeoJSON. The question "what's near this place" or "what's on Route 4" means downloading everything and filtering by distance or road number by hand.

3. Maritime and logistics watcher (Mikko, freight forwarder tracking ships into Port of Helsinki FIHEL and Turku FITKU)
   - Today: uses MarineTraffic-style sites (paywalled for detail) or raw `ais/v1/locations` plus `port-call/v2/visits` and joins MMSI to vessel name himself.
   - Weekly ritual: several times a week, checks whether a named vessel is underway and when it is due at port, and looks at the expected arrivals and departures at one or two ports.
   - Frustration: AIS locations carry no names. Port-call visits identify vessels by IMO/MMSI. Getting "Finnlines X: position, speed, ETA FIHEL" takes three endpoints and a join.

4. Agent answering travel-disruption questions (an assistant asked "is my train late?", "is the road to Turku icy?", "where is the Viking Grace?")
   - Today: has to pick among about 200 raw endpoints across three hosts, know the station and port codes, and parse large payloads that eat context.
   - Weekly ritual: several queries a day for whoever it serves, each one a single question that should be a single call.
   - Frustration: no single command answers a human-shaped question. Raw responses are huge. Strict query validation returns 400 on any guessed parameter, so guessing costs a failed call.

## Candidates (pre-cut)

| # | Name | Command | Description | Persona | Source | Kill/keep checks | Long Description |
|---|------|---------|-------------|---------|--------|------------------|------------------|
| C1 | Station board | `board <station name or code> [--to <station>] [--arrivals] [--late]` | Resolves a station name to its short code using synced `metadata/stations`, calls `live-trains/station/{code}` (or the `{from}/{to}` pair), and flattens each train to its row at that station: scheduled, estimate or actual time, delay in minutes, track, cancelled, commuter line ID or category+number. `// pp:data-source live` | Commuter, agent | (a) | Passes all: no LLM, Digitraffic only, keyless, verifiable against the raw endpoint | Needed vs C2 |
| C2 | Train status | `train <number> [--date YYYY-MM-DD]` | One-shot: `trains/latest/{n}` (or by date) plus `compositions/{date}/{n}` plus `train-locations/latest/{n}`. Shows the passed stations with delay at each, the next stop and estimate, cause codes decoded via `metadata/cause-category-codes`, a car count and services summary (restaurant, pets, accessible), and the last GPS fix with speed. `// pp:data-source live` | Commuter, agent | (a) | Passes all | Needed vs C1 |
| C3 | Delay ranking | `delays <station>` | Ranks the trains at a station by current delay. `// pp:data-source live` | Commuter | (a) | Passes, but it is a sort of C1's output | none |
| C4 | Why late | `why-late <train>` | Decodes the cause codes on a train's timetable rows into readable reasons. `// pp:data-source live` | Commuter, agent | (b) | Passes, but it is one field of C2 | none |
| C5 | Disruptions near a place | `disruptions <station or lat,lon> [--radius km] [--mode rail,road]` | Merges rail `passenger-information/active` (filtered to the resolved station and its neighbours), `trafficrestriction-notifications.json` and `trackwork-notifications.json` (by distance from the location geometry), and road `traffic-announcements` plus `roadworks` (by distance), into one list sorted by distance with type, start/end and headline. `// pp:data-source live` | Agent, commuter, driver | (c) | Passes. Distance filtering is mechanical; no classification needed | Needed vs C7 |
| C6 | Road weather near a place | `road-weather near <lat,lon or place name> [--n 3]` | Resolves the place (coordinates, a synced rail station name, or a weather station name), picks the N nearest road weather stations from synced `weather/v2/stations` and fetches their `/data` (air and road temperature, road condition, wind), plus the N nearest weathercam stations with direct image URLs and capture times. `// pp:data-source live` | Driver, agent | (a) | Passes | Needed vs C7 |
| C7 | Road conditions by road number | `road <number> [--from km --to km]` | For one road number (4, 1/E18), combines `weather/v2/forecast-sections` for that road (overall road condition now, +2h, +4h, +6h, +12h), active `traffic-announcements` and `roadworks` whose location references that road, and the weathercams on that road from synced station metadata (roadNumber). `// pp:data-source live` | Driver | (b) | Passes. Forecast sections and weathercam metadata both carry road number | Needed vs C6, C5 |
| C8 | Vessel lookup | `vessel <mmsi, imo or name>` | Resolves a name to an MMSI using synced `ais/v1/vessels` (FTS), then shows the latest `ais/v1/locations` fix (lat/lon, SOG, COG, nav status, age), the metadata (type, destination, ETA, draught), and the vessel's upcoming and recent `port-call/v2/visits`. `// pp:data-source live` | Maritime watcher, agent | (a) | Passes | Needed vs C9 |
| C9 | Port board | `port <locode or port name> [--hours 24]` | Expected and actual arrivals and departures for a port from `port-call/v2/visits`, joined to AIS vessel names and types and the current distance from the latest AIS fix. Adds active winter-navigation restrictions for the port from `winter-navigation/v2/locations/{locode}`. `// pp:data-source live` | Maritime watcher | (a) | Passes | Needed vs C8 |
| C10 | Station finder | `stations find <name>` | Local fuzzy search over synced rail stations. `// pp:data-source local` | Commuter, agent | (c) | Duplicates the framework `search "<term>" --type stations`, and C1 already resolves names | none |
| C11 | Line punctuality | `punctuality [--date] [--line R]` | From `trains/{date}`, computes per-commuter-line and per-category on-time percentage (within 3 min at destination), average delay, and cancellations. `// pp:data-source computed` | Analyst | (c) | Passes mechanically; verifiable. Demand is speculative (nothing in the brief) | none |
| C12 | Icebreaker status | `ice <locode>` | Winter-navigation restrictions plus assigned icebreakers for a port. `// pp:data-source live` | Maritime watcher | (b) | Passes, but seasonal and narrow | none |
| C13 | Watch a train | `watch-train <n> --until arrival` | Polls train status until it arrives. | Commuter | (a) | Scope creep: needs a persistent polling process. Descoped, it becomes `train <n>` run again | none |
| C14 | Cameras along a road | `cams <road>` | Lists the weathercams on a road with image URLs. | Driver | (b) | Passes, but it is a subset of C7 | none |
| C15 | Trains near me | `trains near <lat,lon>` | Nearest live trains from `train-locations/latest`, by distance. | Agent | (c) | Passes, but no persona asks this weekly | none |
| C16 | Vessels near a point | `vessels near <lat,lon> --radius` | Filters AIS locations by distance from a point. | Maritime watcher | (c) | Passes, but the weekly question is "where is my vessel" or "what's coming to my port", not "what's near a point" | none |

## Survivors and kills

Pass 3 answers for each survivor:

- C1 `board`
  - Weekly use: yes, daily for commuters, and the top workflow in the brief.
  - Wrapper or leverage: leverage. It resolves names to codes, flattens the timetable to one row per train with delay math, and covers both `--to` station pairs and `--late` sorting.
  - Transcendence: the raw endpoint returns full timetables and needs a code. This returns one row per train with delay in minutes.
  - Sibling kill: absorbs C3 (`--late`) and C10 (name resolution).
  - Buildability: hand-code.
  - Long description: valid, because an agent could confuse it with `train`.
- C2 `train`
  - Weekly use: yes, the long-distance commuter checks it twice a week and agents get "is my train late?" constantly.
  - Wrapper or leverage: leverage, a three-endpoint join plus cause-code decoding.
  - Transcendence: no competitor puts composition, GPS and delay reasons in one answer.
  - Sibling kill: absorbs C4 and C13.
  - Buildability: hand-code.
  - Long description: valid, versus `board`.
- C6 `road-weather near`
  - Weekly use: weekly in winter for drivers.
  - Wrapper or leverage: leverage, through nearest-neighbour search over synced station metadata plus live data fetches.
  - Transcendence: replaces clicking map icons one by one.
  - Sibling kill: none absorbed.
  - Buildability: hand-code.
  - Long description: valid, versus `road`.
- C7 `road`
  - Weekly use: weekly in winter for fixed routes.
  - Wrapper or leverage: leverage, a three-feed join keyed on road number.
  - Transcendence: forecast condition plus incidents plus cameras for "Route 4" in one call.
  - Sibling kill: absorbs C14.
  - Buildability: hand-code.
  - Long description: valid, versus `road-weather` and `disruptions`.
- C8 `vessel`
  - Weekly use: several times a week for the maritime persona.
  - Wrapper or leverage: leverage. It resolves a name to an MMSI and joins AIS position, metadata and port calls.
  - Transcendence: free, keyless "where is ship X and when does it arrive".
  - Sibling kill: absorbs C16's location half.
  - Buildability: hand-code.
  - Long description: valid, versus `port`.
- C9 `port`
  - Weekly use: several times a week.
  - Wrapper or leverage: leverage. It joins visits with AIS names and distance-to-port, and adds the winter restrictions.
  - Transcendence: an arrivals and departures board for a port does not exist in the raw API.
  - Sibling kill: absorbs C12.
  - Buildability: hand-code.
  - Long description: valid, versus `vessel`.
- C5 `disruptions`
  - Weekly use: moderate. Agents and commuters ask "anything going on near Tampere?". It sits at the bar but clears it on the agent persona.
  - Wrapper or leverage: leverage, five feeds merged and filtered by distance.
  - Transcendence: the only cross-mode view.
  - Sibling kill: none.
  - Buildability: hand-code.
  - Long description: valid, versus `road`.

### Survivors

| # | Feature | Command | Score | Buildability | How It Works | Evidence | Long Description |
|---|---------|---------|-------|--------------|--------------|----------|------------------|
| 1 | Station board with name lookup and delay math | `board <station> [--to <station>] [--arrivals] [--late]` | 10/10 (DF3 UP3 BF2 RB2) | hand-code | Resolves the name via synced `metadata/stations`, calls `live-trains/station/{code}` or `/{from}/{to}`, and flattens each train to its timetable row at that station (scheduled, live estimate or actual, delay minutes, track, cancelled, commuterLineID). `// pp:data-source live` | Brief Top Workflow 1 and Build Priority 4 name `board`. Absorbed rows 1-2 (junalahdot.fi, Junat app) show the demand. The brief's table stakes list "station-code lookup by name" and "delay computed from scheduled vs actual/estimate" | Use this command for every train at one station, or between two stations with --to. Do NOT use it to follow one specific train across its route; use 'train' instead. |
| 2 | One-shot train status | `train <number> [--date YYYY-MM-DD]` | 10/10 (DF3 UP3 BF2 RB2) | hand-code | Joins `trains/latest/{n}` (or `trains/{date}/{n}`), `compositions/{date}/{n}` and `train-locations/latest/{n}`, and decodes cause codes via synced `metadata/cause-category-codes`. Shows delay at each passed station, the next stop and estimate, a car and services summary, and the last GPS fix with speed. `// pp:data-source live` | Brief Top Workflow 2 and Build Priority 4 name `train` "combining schedule + composition + location". Absorbed rows 3, 6 and 8 come from three separate sources (PyPI, rata API, node-digitraffic) | Use this command for one train's status, composition and position. Do NOT use it to list what departs from a station; use 'board' instead. |
| 3 | Road weather and cameras near a place | `road-weather near <lat,lon or place name> [--n 3]` | 8/10 (DF3 UP2 BF2 RB1) | hand-code | Ranks synced `weather/v2/stations` and `weathercam/v1/stations` by haversine distance from the resolved point (coordinates, a rail station name via synced stations, or a weather station name), then fetches `weather/v2/stations/{id}/data` and `weathercam/v1/stations/{id}/data` for the N nearest and returns road/air temperature, road condition, wind and image URLs with capture times. `// pp:data-source live` | Brief Top Workflow 3 ("weathercam images near a place"). Absorbed rows 15 and 17 come from liikennetilanne, which needs map clicking | Use this command for conditions around a point or town. Do NOT use it for a whole road; use 'road' instead. |
| 4 | Road conditions by road number | `road <number> [--from-km N --to-km N]` | 7/10 (DF3 UP2 BF1 RB1) | hand-code | Filters `weather/v2/forecast-sections` by roadNumber (overallRoadCondition now and at the forecast steps), active `traffic-message/v2/traffic-announcements` and `roadworks` whose location references that road, and synced weathercam stations with that roadNumber. Orders the output by road address. `// pp:data-source live` | Brief Top Workflow 3 (road weather, announcements, roadworks). Absorbed rows 16, 18 and 19. BF1 because matching announcement locations to road numbers needs the traffic-message location model | Use this command for one numbered road end to end. Do NOT use it for conditions around one point; use 'road-weather near' instead. For combined rail and road incidents around a place, use 'disruptions'. |
| 5 | Vessel lookup | `vessel <mmsi, imo or name>` | 8/10 (DF3 UP2 BF2 RB1) | hand-code | Resolves a name to an MMSI via synced `ais/v1/vessels` (FTS), then joins `ais/v1/vessels/{mmsi}` (type, destination, ETA, draught), `ais/v1/locations?mmsi=` (position, SOG, COG, nav status, fix age) and `port-call/v2/visits` for that vessel (recent and upcoming). `// pp:data-source live` | Brief Top Workflow 4 ("vessel positions by MMSI ... port calls"). Absorbed rows 23-25. The brief's data layer lists vessel-name search | Use this command to follow one ship. Do NOT use it to see everything arriving at a port; use 'port' instead. |
| 6 | Port arrivals and departures board | `port <locode or port name> [--hours 24]` | 7/10 (DF2 UP2 BF2 RB1) | hand-code | Pulls `port-call/v2/visits` for the locode within the window, joins vessel names and types from synced `ais/v1/vessels` and current distance from `ais/v1/locations`, and adds active restrictions from `winter-navigation/v2/locations/{locode}`. Name resolution comes from synced `port-call/v2/ports`. `// pp:data-source live` | Brief Top Workflow 4 ("port calls and visits for a port (FIHEL, FITKU...)"). Absorbed rows 25-27 | Use this command for what is due in or out of one port. Do NOT use it to track one named vessel; use 'vessel' instead. |
| 7 | Cross-mode disruptions near a place | `disruptions <station or lat,lon> [--radius 25] [--mode rail,road]` | 6/10 (DF2 UP2 BF1 RB1) | hand-code | Merges rail `passenger-information/active` (station match), `trafficrestriction-notifications.json` and `trackwork-notifications.json` (filtered by distance), and road `traffic-announcements` plus `roadworks` (filtered by distance), sorted by distance, with type, validity window and title. `// pp:data-source live` | Brief Users line ("agents answering 'is my train late / is the road icy'"). Absorbed rows 12-14 and 18-19 are split across two hosts with no combined view. BF1 because of the geometry-distance filtering over GeoJSON | Use this command for all active incidents around one place across rail and road. Do NOT use it for road-by-number conditions; use 'road' instead. Do NOT use it for a single train's delay; use 'train' instead. |

### Killed candidates

| Feature | Kill reason | Closest surviving sibling |
|---------|-------------|---------------------------|
| C3 `delays <station>` | Just a sort of the board's rows. As a separate command it would force a second call for the same data | `board --late` |
| C4 `why-late <train>` | One field (cause codes) of the train status. Too thin to stand alone | `train` (decodes the cause codes inline) |
| C10 `stations find <name>` | Duplicates the framework `search "<term>" --type stations` over synced metadata, and `board` already resolves names | `board` (name resolution) |
| C11 `punctuality` | No demand signal in the brief (research backing 0, user pain 1). Analyst persona only, not weekly. Pulls the very large `trains/{date}` payload. Scores 4/10 | `train` |
| C12 `ice <locode>` | Seasonal and narrow. The winter restriction data is one join inside the port view | `port` |
| C13 `watch-train` | Scope creep: needs a persistent polling process. Descoped, it becomes running `train` again | `train` |
| C14 `cams <road>` | A strict subset of the road view, which already lists the cameras on the road | `road` |
| C15 `trains near <lat,lon>` | No persona asks this weekly. A novelty query | `train` |
| C16 `vessels near <lat,lon>` | The persona's weekly questions are "where is my ship" and "what's due at my port", not "what's near a point". Raw `ais locations` covers the rest | `vessel`, `port` |