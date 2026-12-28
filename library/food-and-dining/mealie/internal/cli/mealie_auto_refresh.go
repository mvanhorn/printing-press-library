package cli

import (
	"maps"
	"strings"
)

func init() {
	for path, resources := range maps.Clone(readCommandResources) {
		readCommandResources[strings.ReplaceAll(path, "_", "-")] = resources
	}
	for command, resource := range map[string]string{
		"categories empty": "categories-empty",
		"foods empty":      "foods-empty",
		"labels empty":     "labels-empty",
		"tags empty":       "tags-empty",
		"tools empty":      "tools-empty",
		"groups members":   "groups-members",
		"users my-ratings": "users-self-ratings",
	} {
		readCommandResources["mealie-pp-cli "+command] = []string{resource}
	}
}
