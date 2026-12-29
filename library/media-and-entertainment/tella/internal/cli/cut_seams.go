package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type clipSeams struct {
	ClipID string            `json:"clip_id"`
	Seams  []json.RawMessage `json:"seams"`
}

func labelSeams(data json.RawMessage, op string) json.RawMessage {
	var response map[string]json.RawMessage
	if json.Unmarshal(data, &response) != nil {
		return data
	}
	var seams []map[string]any
	if json.Unmarshal(response["seams"], &seams) != nil || len(seams) == 0 {
		return data
	}
	var clip struct{ UpdatedAt string }
	_ = json.Unmarshal(response["clip"], &clip)
	for _, s := range seams {
		if s == nil {
			continue
		}
		s["operation"] = op
		s["updatedAt"] = clip.UpdatedAt
	}
	response["seams"], _ = json.Marshal(seams)
	out, _ := json.Marshal(response)
	return out
}

func readSeams(data json.RawMessage) []json.RawMessage {
	var response struct {
		Seams []json.RawMessage `json:"seams"`
	}
	_ = json.Unmarshal(data, &response)
	return response.Seams
}

func (c clipSeams) warn(cmd *cobra.Command, flags *rootFlags) {
	if flags.asJSON || len(c.Seams) == 0 {
		return
	}
	var times []string
	for _, raw := range c.Seams[:min(3, len(c.Seams))] {
		var seam struct {
			Time float64 `json:"timeMs"`
		}
		if json.Unmarshal(raw, &seam) == nil {
			times = append(times, formatTimestamp(int(seam.Time), true))
		}
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "warning: clip %s has %d cut seams to review at %s\n", c.ClipID, len(c.Seams), strings.Join(times, ", "))
}

type seamReport []clipSeams

func (r *seamReport) add(id string, data json.RawMessage) {
	seams := readSeams(data)
	if seams == nil {
		return
	}
	for i, c := range *r {
		if c.ClipID == id {
			(*r)[i].Seams = append(c.Seams, seams...)
			return
		}
	}
	*r = append(*r, clipSeams{id, seams})
}

func (r seamReport) warn(cmd *cobra.Command, flags *rootFlags) {
	for _, c := range r {
		c.warn(cmd, flags)
	}
}
