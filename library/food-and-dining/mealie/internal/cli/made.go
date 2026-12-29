// Copyright 2026 Aaron Ky-Riesenbach and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.

// pp:data-source live
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/kitchen"

	"github.com/spf13/cobra"
)

func isLater(when time.Time, recorded string) bool {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if last, err := time.Parse(layout, recorded); err == nil {
			return when.After(last)
		}
	}
	return true
}

func newNovelMadeCmd(flags *rootFlags) *cobra.Command {
	var note, date string
	cmd := &cobra.Command{
		Use:         "made <recipe>",
		Short:       "Record that a recipe was cooked, by name, with an optional note.",
		Example:     "  mealie-pp-cli made lasagne --note 'extra basil' --dry-run",
		Annotations: map[string]string{"pp:data-source": "live", "pp:happy-args": "recipe=lasagne;--note=pp-test", "pp:live-happy-path": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "made")
			}
			if err := requireArg(cmd, args, "recipe"); err != nil {
				return err
			}
			when := time.Now()
			if date != "" {
				day, err := parseDay(date)
				if err != nil {
					return err
				}
				when = day.Add(18 * time.Hour)
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			recipe, err := m.findRecipe(strings.Join(args, " "))
			if err != nil {
				return err
			}
			user, err := mealieGet[struct {
				FullName string `json:"fullName"`
				Username string `json:"username"`
			}](m, "/api/users/self", nil)
			if err != nil {
				return err
			}
			name := user.FullName
			if name == "" {
				name = user.Username
			}
			stamp := when.UTC().Format(time.RFC3339)
			household, err := mealieGet[struct {
				LastMade string `json:"lastMade"`
			}](m, "/api/households/self/recipes/"+url.PathEscape(recipe.Slug), nil)
			if err != nil {
				return err
			}
			if isLater(when, household.LastMade) {
				if err := m.patch("/api/recipes/"+url.PathEscape(recipe.Slug)+"/last-made", struct {
					Timestamp string `json:"timestamp"`
				}{stamp}); err != nil {
					return err
				}
			}
			event := struct {
				RecipeID  string `json:"recipeId"`
				Subject   string `json:"subject"`
				EventType string `json:"eventType"`
				Message   string `json:"eventMessage,omitempty"`
				Timestamp string `json:"timestamp"`
			}{recipe.ID, name + " made this", "comment", note, stamp}
			if _, _, err := m.client.Post(m.ctx, "/api/recipes/timeline/events", event); err != nil {
				return m.fail(fmt.Errorf("adding the timeline entry failed: %w", err))
			}
			result := struct {
				Recipe string `json:"recipe"`
				Slug   string `json:"slug"`
				MadeAt string `json:"made_at"`
				Note   string `json:"note,omitempty"`
			}{recipe.Name, recipe.Slug, stamp, note}
			return emit(cmd, flags, result, func() []string {
				return []string{fmt.Sprintf("Recorded %s as made on %s", recipe.Name, when.Format(kitchen.DateLayout))}
			})
		},
	}
	cmd.Flags().StringVar(&note, "note", "", "Note added to the recipe timeline")
	cmd.Flags().StringVar(&date, "date", "", "Day it was cooked: YYYY-MM-DD, today or yesterday (default now)")
	return cmd
}
