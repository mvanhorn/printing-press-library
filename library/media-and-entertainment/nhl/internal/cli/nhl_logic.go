// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: shared pure logic for the NHL novel commands (team next, h2h,
// standings race, players form/compare, schedule density).

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/nhl/internal/client"
	"github.com/spf13/cobra"
)

const nhlPlayerSearchURL = "https://search.d3.nhle.com/api/v1/search/player"

var (
	nhlTeamRe   = regexp.MustCompile(`^[A-Z]{3}$`)
	nhlSeasonRe = regexp.MustCompile(`^[0-9]{8}$`)
	nhlDateRe   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// normalizeTeam upper-cases a team abbreviation and validates its shape.
func normalizeTeam(s string) (string, error) {
	t := strings.ToUpper(strings.TrimSpace(s))
	if !nhlTeamRe.MatchString(t) {
		return "", fmt.Errorf("team %q must be a three-letter NHL abbreviation such as TOR, EDM, or NYR", s)
	}
	return t, nil
}

// nhlGame is the subset of a schedule game this CLI reads.
type nhlGame struct {
	ID           int64  `json:"id"`
	GameDate     string `json:"gameDate"`
	StartTimeUTC string `json:"startTimeUTC"`
	GameState    string `json:"gameState"`
	GameType     int    `json:"gameType"`
	Venue        struct {
		Default string `json:"default"`
	} `json:"venue"`
	AwayTeam     nhlGameTeam `json:"awayTeam"`
	HomeTeam     nhlGameTeam `json:"homeTeam"`
	TVBroadcasts []struct {
		Network     string `json:"network"`
		CountryCode string `json:"countryCode"`
	} `json:"tvBroadcasts"`
	GameOutcome *struct {
		LastPeriodType string `json:"lastPeriodType"`
	} `json:"gameOutcome"`
	PeriodDescriptor *struct {
		PeriodType string `json:"periodType"`
	} `json:"periodDescriptor"`
}

type nhlGameTeam struct {
	Abbrev string `json:"abbrev"`
	Score  *int   `json:"score"`
}

func gameIsCompleted(g nhlGame) bool { return g.GameState == "FINAL" || g.GameState == "OFF" }
func gameIsLive(g nhlGame) bool      { return g.GameState == "LIVE" || g.GameState == "CRIT" }
func gameIsUpcoming(g nhlGame) bool {
	return g.GameState == "FUT" || g.GameState == "PRE"
}

// gameCounts reports whether a game counts toward records (regular season or playoffs).
func gameCounts(g nhlGame) bool { return g.GameType == 2 || g.GameType == 3 }

func gameLastPeriod(g nhlGame) string {
	if g.GameOutcome != nil && g.GameOutcome.LastPeriodType != "" {
		return g.GameOutcome.LastPeriodType
	}
	if g.PeriodDescriptor != nil {
		return g.PeriodDescriptor.PeriodType
	}
	return ""
}

// teamGameView is one game from the perspective of a single team.
type teamGameView struct {
	GameID       int64    `json:"game_id"`
	Date         string   `json:"date"`
	StartTimeUTC string   `json:"start_time_utc,omitempty"`
	State        string   `json:"state"`
	Opponent     string   `json:"opponent"`
	HomeAway     string   `json:"home_away"`
	Venue        string   `json:"venue,omitempty"`
	GoalsFor     *int     `json:"goals_for,omitempty"`
	GoalsAgainst *int     `json:"goals_against,omitempty"`
	Result       string   `json:"result,omitempty"`
	EndedIn      string   `json:"ended_in,omitempty"`
	TV           []string `json:"tv,omitempty"`
}

// viewForTeam projects a game onto one team. ok is false when the team did not play.
func viewForTeam(g nhlGame, team string) (teamGameView, bool) {
	var us, them nhlGameTeam
	v := teamGameView{GameID: g.ID, Date: g.GameDate, StartTimeUTC: g.StartTimeUTC, State: g.GameState, Venue: g.Venue.Default}
	switch team {
	case g.HomeTeam.Abbrev:
		us, them, v.HomeAway = g.HomeTeam, g.AwayTeam, "home"
	case g.AwayTeam.Abbrev:
		us, them, v.HomeAway = g.AwayTeam, g.HomeTeam, "away"
	default:
		return v, false
	}
	v.Opponent = them.Abbrev
	v.GoalsFor, v.GoalsAgainst = us.Score, them.Score
	seen := map[string]bool{}
	for _, b := range g.TVBroadcasts {
		if b.Network != "" && !seen[b.Network] {
			seen[b.Network] = true
			v.TV = append(v.TV, b.Network)
		}
	}
	if gameIsCompleted(g) && us.Score != nil && them.Score != nil {
		v.EndedIn = gameLastPeriod(g)
		v.Result = gameResult(*us.Score, *them.Score, v.EndedIn, g.GameType)
	}
	return v, true
}

// gameResult returns W, L, or OTL (a regular-season loss in overtime or a
// shootout). Playoff games have no OTL, so an overtime playoff loss is an L.
func gameResult(goalsFor, goalsAgainst int, endedIn string, gameType int) string {
	if goalsFor > goalsAgainst {
		return "W"
	}
	if gameType == 2 && (endedIn == "OT" || endedIn == "SO") {
		return "OTL"
	}
	return "L"
}

// streakOf returns the current streak (e.g. W3, L1, OTL2) from results ordered oldest to newest.
func streakOf(results []string) string {
	if len(results) == 0 {
		return ""
	}
	last := results[len(results)-1]
	n := 0
	for i := len(results) - 1; i >= 0 && results[i] == last; i-- {
		n++
	}
	return fmt.Sprintf("%s%d", last, n)
}

// parseScheduleGames reads the games array from a club-schedule-season response.
func parseScheduleGames(data json.RawMessage) ([]nhlGame, error) {
	var resp struct {
		Games []nhlGame `json:"games"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parsing schedule: %w", err)
	}
	sort.SliceStable(resp.Games, func(i, j int) bool {
		if resp.Games[i].StartTimeUTC != resp.Games[j].StartTimeUTC {
			return resp.Games[i].StartTimeUTC < resp.Games[j].StartTimeUTC
		}
		return resp.Games[i].ID < resp.Games[j].ID
	})
	return resp.Games, nil
}

// standingRow is the subset of a standings entry this CLI reads.
type standingRow struct {
	TeamAbbrev struct {
		Default string `json:"default"`
	} `json:"teamAbbrev"`
	TeamName struct {
		Default string `json:"default"`
	} `json:"teamName"`
	ConferenceAbbrev   string  `json:"conferenceAbbrev"`
	DivisionAbbrev     string  `json:"divisionAbbrev"`
	DivisionName       string  `json:"divisionName"`
	DivisionSequence   int     `json:"divisionSequence"`
	ConferenceSequence int     `json:"conferenceSequence"`
	WildcardSequence   int     `json:"wildcardSequence"`
	Points             int     `json:"points"`
	GamesPlayed        int     `json:"gamesPlayed"`
	PointPctg          float64 `json:"pointPctg"`
	Wins               int     `json:"wins"`
	Losses             int     `json:"losses"`
	OtLosses           int     `json:"otLosses"`
	RegulationWins     int     `json:"regulationWins"`
	StreakCode         string  `json:"streakCode"`
	StreakCount        int     `json:"streakCount"`
	L10Wins            int     `json:"l10Wins"`
	L10Losses          int     `json:"l10Losses"`
	L10OtLosses        int     `json:"l10OtLosses"`
}

func (r standingRow) record() string { return fmt.Sprintf("%d-%d-%d", r.Wins, r.Losses, r.OtLosses) }

func parseStandings(data json.RawMessage) ([]standingRow, error) {
	var resp struct {
		Standings []standingRow `json:"standings"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parsing standings: %w", err)
	}
	return resp.Standings, nil
}

// raceRow is one team's playoff-race line.
type raceRow struct {
	Team                 string  `json:"team"`
	Name                 string  `json:"name"`
	Conference           string  `json:"conference"`
	Division             string  `json:"division"`
	ConferenceRank       int     `json:"conference_rank"`
	Position             string  `json:"position"`
	Points               int     `json:"points"`
	GamesPlayed          int     `json:"games_played"`
	Record               string  `json:"record"`
	PointPct             float64 `json:"point_pct"`
	Pace82               int     `json:"points_pace_82"`
	PointsVsCutline      int     `json:"points_vs_cutline"`
	GamesInHandVsCutline int     `json:"games_in_hand_vs_cutline"`
	Streak               string  `json:"streak,omitempty"`
	L10                  string  `json:"l10"`
}

// buildRace computes the playoff race for each conference. Teams in a playoff
// spot are compared against the first team out (division seeds against their
// division's 4th-place team; positive = cushion); teams out
// are compared against the second wildcard (negative = points back).
// Games in hand is the comparison team's games played minus this team's.
func buildRace(rows []standingRow, conference string) []raceRow {
	byConf := map[string][]standingRow{}
	for _, r := range rows {
		if conference != "" && !strings.EqualFold(r.ConferenceAbbrev, conference) {
			continue
		}
		byConf[r.ConferenceAbbrev] = append(byConf[r.ConferenceAbbrev], r)
	}
	confs := make([]string, 0, len(byConf))
	for c := range byConf {
		confs = append(confs, c)
	}
	sort.Strings(confs)
	out := make([]raceRow, 0, len(rows))
	for _, c := range confs {
		teams := byConf[c]
		sort.SliceStable(teams, func(i, j int) bool { return teams[i].ConferenceSequence < teams[j].ConferenceSequence })
		var wc2, firstOut *standingRow
		// divChaser is the best team in each division outside its top three.
		divChaser := map[string]*standingRow{}
		for i := range teams {
			switch teams[i].WildcardSequence {
			case 2:
				wc2 = &teams[i]
			case 3:
				firstOut = &teams[i]
			}
			if teams[i].DivisionSequence > 3 {
				if cur := divChaser[teams[i].DivisionAbbrev]; cur == nil || teams[i].DivisionSequence < cur.DivisionSequence {
					divChaser[teams[i].DivisionAbbrev] = &teams[i]
				}
			}
		}
		for _, t := range teams {
			rr := raceRow{
				Team: t.TeamAbbrev.Default, Name: t.TeamName.Default, Conference: t.ConferenceAbbrev,
				Division: t.DivisionAbbrev, ConferenceRank: t.ConferenceSequence, Points: t.Points,
				GamesPlayed: t.GamesPlayed, Record: t.record(), PointPct: roundTo(t.PointPctg, 3),
				Pace82: int(t.PointPctg*164 + 0.5),
				L10:    fmt.Sprintf("%d-%d-%d", t.L10Wins, t.L10Losses, t.L10OtLosses),
			}
			if t.StreakCode != "" {
				rr.Streak = fmt.Sprintf("%s%d", t.StreakCode, t.StreakCount)
			}
			var cmp *standingRow
			switch {
			case t.WildcardSequence == 0:
				rr.Position = fmt.Sprintf("division %d", t.DivisionSequence)
				// Top-three division spots are guaranteed, so only the division's
				// 4th-place team can take this spot.
				cmp = divChaser[t.DivisionAbbrev]
				if cmp == nil {
					cmp = firstOut
				}
			case t.WildcardSequence <= 2:
				rr.Position = fmt.Sprintf("wildcard %d", t.WildcardSequence)
				cmp = firstOut
			default:
				rr.Position = "out"
				cmp = wc2
			}
			if cmp != nil {
				rr.PointsVsCutline = t.Points - cmp.Points
				rr.GamesInHandVsCutline = cmp.GamesPlayed - t.GamesPlayed
			}
			out = append(out, rr)
		}
	}
	return out
}

func roundTo(v float64, places int) float64 {
	p := 1.0
	for i := 0; i < places; i++ {
		p *= 10
	}
	if v < 0 {
		return float64(int64(v*p-0.5)) / p
	}
	return float64(int64(v*p+0.5)) / p
}

// h2hSummary is the season series between two teams from team A's view.
type h2hSummary struct {
	Team         string         `json:"team"`
	Opponent     string         `json:"opponent"`
	Season       string         `json:"season"`
	TeamWins     int            `json:"team_wins"`
	OpponentWins int            `json:"opponent_wins"`
	TeamOTL      int            `json:"team_ot_losses"`
	OpponentOTL  int            `json:"opponent_ot_losses"`
	TeamGoals    int            `json:"team_goals"`
	OppGoals     int            `json:"opponent_goals"`
	Completed    []teamGameView `json:"completed"`
	Live         []teamGameView `json:"live"`
	Remaining    []teamGameView `json:"remaining"`
}

func buildH2H(games []nhlGame, team, opp, season string) h2hSummary {
	s := h2hSummary{Team: team, Opponent: opp, Season: season,
		Completed: make([]teamGameView, 0), Live: make([]teamGameView, 0), Remaining: make([]teamGameView, 0)}
	for _, g := range games {
		if !gameCounts(g) {
			continue
		}
		v, ok := viewForTeam(g, team)
		if !ok || v.Opponent != opp {
			continue
		}
		switch {
		case gameIsCompleted(g):
			s.Completed = append(s.Completed, v)
			if v.GoalsFor != nil && v.GoalsAgainst != nil {
				s.TeamGoals += *v.GoalsFor
				s.OppGoals += *v.GoalsAgainst
			}
			switch v.Result {
			case "W":
				s.TeamWins++
				if g.GameType == 2 && (v.EndedIn == "OT" || v.EndedIn == "SO") {
					s.OpponentOTL++
				}
			case "OTL":
				s.OpponentWins++
				s.TeamOTL++
			case "L":
				s.OpponentWins++
			}
		case gameIsLive(g):
			s.Live = append(s.Live, v)
		default:
			s.Remaining = append(s.Remaining, v)
		}
	}
	return s
}

// densityRow is one team's games for a schedule week.
type densityRow struct {
	Team            string   `json:"team"`
	Games           int      `json:"games"`
	LightNightGames int      `json:"light_night_games"`
	BackToBacks     int      `json:"back_to_backs"`
	Dates           []string `json:"dates"`
}

type scheduleWeek struct {
	GameWeek []struct {
		Date          string    `json:"date"`
		NumberOfGames int       `json:"numberOfGames"`
		Games         []nhlGame `json:"games"`
	} `json:"gameWeek"`
}

// buildDensity counts each team's games in the week, games on light nights
// (league game count <= threshold), and back-to-back pairs.
func buildDensity(w scheduleWeek, lightThreshold int) []densityRow {
	byTeam := map[string]*densityRow{}
	add := func(team, date string, light bool) {
		if team == "" {
			return
		}
		r := byTeam[team]
		if r == nil {
			r = &densityRow{Team: team, Dates: make([]string, 0, 4)}
			byTeam[team] = r
		}
		r.Games++
		if light {
			r.LightNightGames++
		}
		r.Dates = append(r.Dates, date)
	}
	for _, day := range w.GameWeek {
		n := 0
		for _, g := range day.Games {
			if gameCounts(g) {
				n++
			}
		}
		light := n > 0 && n <= lightThreshold
		for _, g := range day.Games {
			if !gameCounts(g) {
				continue
			}
			add(g.AwayTeam.Abbrev, day.Date, light)
			add(g.HomeTeam.Abbrev, day.Date, light)
		}
	}
	out := make([]densityRow, 0, len(byTeam))
	for _, r := range byTeam {
		sort.Strings(r.Dates)
		for i := 1; i < len(r.Dates); i++ {
			a, errA := time.Parse("2006-01-02", r.Dates[i-1])
			b, errB := time.Parse("2006-01-02", r.Dates[i])
			if errA == nil && errB == nil && b.Sub(a) == 24*time.Hour {
				r.BackToBacks++
			}
		}
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Games != out[j].Games {
			return out[i].Games > out[j].Games
		}
		if out[i].LightNightGames != out[j].LightNightGames {
			return out[i].LightNightGames > out[j].LightNightGames
		}
		return out[i].Team < out[j].Team
	})
	return out
}

// playerHit is one player search result.
type playerHit struct {
	PlayerID   string `json:"playerId"`
	Name       string `json:"name"`
	Position   string `json:"positionCode"`
	TeamAbbrev string `json:"teamAbbrev"`
	Active     bool   `json:"active"`
}

// pickPlayer chooses the best search hit: exact name match among active
// players, then any active player, then an exact retired match, then the first hit.
func pickPlayer(hits []playerHit, query string) (playerHit, bool) {
	if len(hits) == 0 {
		return playerHit{}, false
	}
	q := strings.ToLower(strings.TrimSpace(query))
	for _, h := range hits {
		if h.Active && strings.ToLower(h.Name) == q {
			return h, true
		}
	}
	for _, h := range hits {
		if h.Active {
			return h, true
		}
	}
	for _, h := range hits {
		if strings.ToLower(h.Name) == q {
			return h, true
		}
	}
	return hits[0], true
}

// nhlPlayerIDRe guards player IDs before they are placed in request paths.
var nhlPlayerIDRe = regexp.MustCompile(`^[0-9]{1,10}$`)

// termSafe strips control characters (ESC, CSI and friends, but not newline
// or tab) from API strings before they are printed to a terminal.
func termSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// termSafeWriter wraps human-mode output so API-supplied strings cannot
// inject terminal escape sequences.
type termSafeWriter struct{ w io.Writer }

func (t termSafeWriter) Write(p []byte) (int, error) {
	if _, err := io.WriteString(t.w, termSafe(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// novelValidationErr reports a novel-command usage error. Under --dry-run --json
// it emits the standard {dry_run: true, success: false, error} JSON envelope;
// under --json/--agent without --dry-run it emits {error, usage} so machine
// callers never receive empty stdout on exit 2.
func novelValidationErr(cmd *cobra.Command, flags *rootFlags, err error) error {
	uerr := usageErr(err)
	if flags != nil && flags.dryRun {
		return dryRunValidationErr(cmd, flags, uerr)
	}
	if cmd != nil && flags != nil && flags.asJSON {
		_ = writeEncodedJSON(cmd.OutOrStdout(), map[string]any{
			"error": err.Error(),
			"usage": endpointUsageLine(cmd),
		}, "", "")
	}
	return uerr
}

// resolvePlayerErr reports a player-resolution failure. Typed not-found errors
// skip classifyAPIError's envelope, so write the --json envelope here.
func resolvePlayerErr(w io.Writer, flags *rootFlags, err error) error {
	var typed *cliError
	if errors.As(err, &typed) {
		if code := ExitCode(err); code == 3 {
			writeAPIErrorEnvelope(w, flags, err, code)
		}
		return err
	}
	return classifyAPIError(w, err, flags)
}

// resolvePlayerID turns a numeric ID or a name into a player ID.
// When the name matches several active players and none exactly, the
// remaining active matches are listed on warn so the caller can disambiguate.
func resolvePlayerID(ctx context.Context, c *client.Client, query string, warn io.Writer) (string, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return "", usageErr(fmt.Errorf("player name or ID is required"))
	}
	if nhlPlayerIDRe.MatchString(q) {
		return q, nil
	}
	data, err := c.Get(ctx, nhlPlayerSearchURL, map[string]string{"q": q, "culture": "en-us", "limit": "20"})
	if err != nil {
		return "", fmt.Errorf("searching for player %q: %w", q, err)
	}
	var hits []playerHit
	if err := json.Unmarshal(data, &hits); err != nil {
		return "", fmt.Errorf("parsing player search: %w", err)
	}
	valid := hits[:0]
	for _, h := range hits {
		if nhlPlayerIDRe.MatchString(h.PlayerID) {
			valid = append(valid, h)
		}
	}
	h, ok := pickPlayer(valid, q)
	if !ok {
		return "", notFoundErr(fmt.Errorf("no NHL player matches %q; try a last name or a numeric player ID", q))
	}
	if others := otherActiveMatches(valid, h, q); len(others) > 0 && warn != nil {
		parts := make([]string, 0, len(others))
		for _, o := range others {
			parts = append(parts, fmt.Sprintf("%s (%s, %s)", termSafe(o.Name), termSafe(o.TeamAbbrev), o.PlayerID))
		}
		fmt.Fprintf(warn, "note: %q matched several active players; using %s (%s, %s). Others: %s. Pass a full name or player ID to pick another.\n",
			q, termSafe(h.Name), termSafe(h.TeamAbbrev), h.PlayerID, strings.Join(parts, "; "))
	}
	return h.PlayerID, nil
}

// otherActiveMatches returns the active hits other than picked when picked was
// not an exact name match, i.e. when the choice among them was a guess.
func otherActiveMatches(hits []playerHit, picked playerHit, query string) []playerHit {
	if strings.EqualFold(strings.TrimSpace(picked.Name), strings.TrimSpace(query)) {
		return nil
	}
	var out []playerHit
	for _, h := range hits {
		if h.Active && h.PlayerID != picked.PlayerID {
			out = append(out, h)
		}
	}
	return out
}

// playerLanding is the subset of /player/{id}/landing this CLI reads.
type playerLanding struct {
	PlayerID  int64 `json:"playerId"`
	FirstName struct {
		Default string `json:"default"`
	} `json:"firstName"`
	LastName struct {
		Default string `json:"default"`
	} `json:"lastName"`
	Position          string `json:"position"`
	CurrentTeamAbbrev string `json:"currentTeamAbbrev"`
	IsActive          bool   `json:"isActive"`
	FeaturedStats     *struct {
		Season        int `json:"season"`
		RegularSeason *struct {
			SubSeason map[string]any `json:"subSeason"`
			Career    map[string]any `json:"career"`
		} `json:"regularSeason"`
	} `json:"featuredStats"`
}

func (p playerLanding) name() string {
	return strings.TrimSpace(p.FirstName.Default + " " + p.LastName.Default)
}

func numField(m map[string]any, key string) float64 {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return v
	case json.Number:
		f, _ := v.Float64()
		return f
	}
	return 0
}

// gameLogRow is the subset of a game-log row this CLI reads.
type gameLogRow struct {
	GameID         int64   `json:"gameId"`
	GameDate       string  `json:"gameDate"`
	OpponentAbbrev string  `json:"opponentAbbrev"`
	HomeRoadFlag   string  `json:"homeRoadFlag"`
	Goals          int     `json:"goals"`
	Assists        int     `json:"assists"`
	Points         int     `json:"points"`
	Shots          int     `json:"shots"`
	PlusMinus      int     `json:"plusMinus"`
	TOI            string  `json:"toi"`
	Decision       string  `json:"decision"`
	ShotsAgainst   int     `json:"shotsAgainst"`
	GoalsAgainst   int     `json:"goalsAgainst"`
	SavePctg       float64 `json:"savePctg"`
}

// logRowView projects a game-log row to position-specific snake_case fields.
func logRowView(r gameLogRow, goalie bool) map[string]any {
	m := map[string]any{
		"game_id":   r.GameID,
		"date":      r.GameDate,
		"opponent":  r.OpponentAbbrev,
		"home_road": r.HomeRoadFlag,
		"toi":       r.TOI,
	}
	if goalie {
		m["decision"] = r.Decision
		m["shots_against"] = r.ShotsAgainst
		m["goals_against"] = r.GoalsAgainst
		m["save_pct"] = roundTo(r.SavePctg, 3)
		return m
	}
	m["goals"] = r.Goals
	m["assists"] = r.Assists
	m["points"] = r.Points
	m["shots"] = r.Shots
	m["plus_minus"] = r.PlusMinus
	return m
}

// filterWeekFrom drops schedule days before start (YYYY-MM-DD).
func filterWeekFrom(w scheduleWeek, start string) scheduleWeek {
	out := w
	out.GameWeek = out.GameWeek[:0:0]
	for _, d := range w.GameWeek {
		if d.Date >= start {
			out.GameWeek = append(out.GameWeek, d)
		}
	}
	return out
}

// toiMinutes converts "MM:SS" to minutes.
func toiMinutes(s string) float64 {
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0
	}
	m, err1 := strconv.Atoi(parts[0])
	sec, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0
	}
	return float64(m) + float64(sec)/60
}

// formSummary compares the last N games against season per-game rates.
type formSummary struct {
	Games    int                `json:"games"`
	Totals   map[string]float64 `json:"last_n_totals"`
	PerGame  map[string]float64 `json:"last_n_per_game"`
	Season   map[string]float64 `json:"season_per_game"`
	Delta    map[string]float64 `json:"delta_per_game"`
	Log      []map[string]any   `json:"games_log"`
	Goalie   bool               `json:"goalie"`
	Decision map[string]int     `json:"decisions,omitempty"`
}

// buildForm summarizes the most recent n rows (the log is newest first).
func buildForm(log []gameLogRow, n int, goalie bool, season map[string]any) formSummary {
	if n > len(log) {
		n = len(log)
	}
	recent := log[:n]
	f := formSummary{Games: n, Totals: map[string]float64{}, PerGame: map[string]float64{}, Season: map[string]float64{}, Delta: map[string]float64{}, Log: make([]map[string]any, 0, n), Goalie: goalie}
	for _, r := range recent {
		f.Log = append(f.Log, logRowView(r, goalie))
	}
	gp := numField(season, "gamesPlayed")
	if goalie {
		f.Decision = map[string]int{}
		var sa, ga, mins float64
		for _, r := range recent {
			sa += float64(r.ShotsAgainst)
			ga += float64(r.GoalsAgainst)
			mins += toiMinutes(r.TOI)
			if r.Decision != "" {
				f.Decision[r.Decision]++
			}
		}
		f.Totals["shots_against"], f.Totals["goals_against"] = sa, ga
		if sa > 0 {
			f.PerGame["save_pct"] = roundTo((sa-ga)/sa, 3)
		}
		if mins > 0 {
			f.PerGame["gaa"] = roundTo(ga*60/mins, 2)
		}
		f.Season["save_pct"] = roundTo(numField(season, "savePctg"), 3)
		f.Season["gaa"] = roundTo(numField(season, "goalsAgainstAvg"), 2)
		for _, k := range []string{"save_pct", "gaa"} {
			if _, ok := f.PerGame[k]; ok && gp > 0 {
				f.Delta[k] = roundTo(f.PerGame[k]-f.Season[k], 3)
			}
		}
		return f
	}
	var mins float64
	for _, r := range recent {
		f.Totals["goals"] += float64(r.Goals)
		f.Totals["assists"] += float64(r.Assists)
		f.Totals["points"] += float64(r.Points)
		f.Totals["shots"] += float64(r.Shots)
		f.Totals["plus_minus"] += float64(r.PlusMinus)
		mins += toiMinutes(r.TOI)
	}
	keys := map[string]string{"goals": "goals", "assists": "assists", "points": "points", "shots": "shots", "plus_minus": "plusMinus"}
	for k, sk := range keys {
		if n > 0 {
			f.PerGame[k] = roundTo(f.Totals[k]/float64(n), 2)
		}
		if gp > 0 {
			f.Season[k] = roundTo(numField(season, sk)/gp, 2)
		}
		if n > 0 && gp > 0 {
			f.Delta[k] = roundTo(f.PerGame[k]-f.Season[k], 2)
		}
	}
	if n > 0 {
		f.PerGame["toi_minutes"] = roundTo(mins/float64(n), 1)
	}
	return f
}
