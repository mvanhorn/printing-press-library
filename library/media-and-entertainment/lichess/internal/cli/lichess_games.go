// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/lichess/internal/client"
)

// ndjsonHeaders asks Lichess for NDJSON on streaming exports. Lichess answers
// application/json with 404 on /api/games/user, so the header is required.
var ndjsonHeaders = map[string]string{"Accept": "application/x-ndjson"}

type lichessPlayerRef struct {
	Name  string `json:"name"`
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
}

type lichessGameSide struct {
	User       lichessPlayerRef `json:"user"`
	Rating     int              `json:"rating"`
	RatingDiff int              `json:"ratingDiff"`
	Berserk    bool             `json:"berserk"`
}

type lichessGame struct {
	ID        string `json:"id"`
	Rated     bool   `json:"rated"`
	Variant   string `json:"variant"`
	Speed     string `json:"speed"`
	Perf      string `json:"perf"`
	Status    string `json:"status"`
	Winner    string `json:"winner"`
	CreatedAt int64  `json:"createdAt"`
	Players   struct {
		White lichessGameSide `json:"white"`
		Black lichessGameSide `json:"black"`
	} `json:"players"`
	Opening struct {
		ECO  string `json:"eco"`
		Name string `json:"name"`
	} `json:"opening"`
}

// side returns the color the given user played, or "" when they did not play.
func (g lichessGame) side(userID string) string {
	id := strings.ToLower(userID)
	switch {
	case strings.ToLower(g.Players.White.User.ID) == id:
		return "white"
	case strings.ToLower(g.Players.Black.User.ID) == id:
		return "black"
	}
	return ""
}

func (g lichessGame) player(color string) lichessGameSide {
	if color == "white" {
		return g.Players.White
	}
	return g.Players.Black
}

func opposite(color string) string {
	if color == "white" {
		return "black"
	}
	return "white"
}

// result returns win, loss, or draw from the perspective of color. Aborted or
// unfinished games without a winner and without a draw status return "".
func (g lichessGame) result(color string) string {
	if g.Winner == "" {
		switch g.Status {
		case "draw", "stalemate", "insufficientMaterialClaim", "repetition", "fiftyMoves":
			return "draw"
		case "outoftime", "timeout":
			// A flag with no winner is a draw by insufficient mating material.
			return "draw"
		}
		return ""
	}
	if g.Winner == color {
		return "win"
	}
	return "loss"
}

// fetchUserGames exports a user's recent games as parsed structs. params are
// passed straight to GET /api/games/user/{username}.
func fetchUserGames(ctx context.Context, c *client.Client, username string, params map[string]string) ([]lichessGame, error) {
	path := "/api/games/user/" + url.PathEscape(username)
	raw, err := c.GetWithHeaders(ctx, path, params, ndjsonHeaders)
	if err != nil {
		return nil, err
	}
	var games []lichessGame
	if err := json.Unmarshal(raw, &games); err != nil {
		return nil, fmt.Errorf("parsing games for %s: %w", username, err)
	}
	return games, nil
}

type wdl struct {
	Games    int     `json:"games"`
	Wins     int     `json:"wins"`
	Draws    int     `json:"draws"`
	Losses   int     `json:"losses"`
	ScorePct float64 `json:"score_pct"`
}

func (w *wdl) add(res string) {
	switch res {
	case "win":
		w.Wins++
	case "draw":
		w.Draws++
	case "loss":
		w.Losses++
	default:
		return
	}
	w.Games++
	w.ScorePct = round1(100 * (float64(w.Wins) + 0.5*float64(w.Draws)) / float64(w.Games))
}

func round1(v float64) float64 {
	f, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', 1, 64), 64)
	return f
}

// sortedWDL turns a keyed tally into rows sorted by games desc then key.
type wdlRow struct {
	Key string `json:"key"`
	wdl
}

func sortedWDL(m map[string]*wdl) []wdlRow {
	rows := make([]wdlRow, 0, len(m))
	for k, v := range m {
		rows = append(rows, wdlRow{Key: k, wdl: *v})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Games != rows[j].Games {
			return rows[i].Games > rows[j].Games
		}
		return rows[i].Key < rows[j].Key
	})
	return rows
}

func tally(m map[string]*wdl, key, res string) {
	if res == "" {
		return
	}
	if m[key] == nil {
		m[key] = &wdl{}
	}
	m[key].add(res)
}

// gameParams builds the shared export params for novel commands.
func gameParams(max int, perf, color string) map[string]string {
	p := map[string]string{"max": strconv.Itoa(max), "opening": "true"}
	if perf != "" {
		p["perfType"] = perf
	}
	if color != "" {
		p["color"] = color
	}
	return p
}

func validColor(color string) bool {
	return color == "" || color == "white" || color == "black"
}
