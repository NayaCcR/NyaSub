package profiles

import (
	"strings"

	"github.com/nayaccr/nyasub/internal/source/normalize"
)

// Selection narrows a user's authorized nodes. It never grants source access.
type Selection struct {
	SourceIDs []string `json:"source_ids"`
	Groups    []string `json:"groups"`
}

func (s Selection) Apply(nodes []normalize.Node) []normalize.Node {
	result := make([]normalize.Node, 0, len(nodes))
	for _, node := range nodes {
		if len(s.SourceIDs) > 0 && !contains(s.SourceIDs, node.SourceID) {
			continue
		}
		if len(s.Groups) > 0 {
			matched := false
			for _, tag := range node.Tags {
				if strings.HasPrefix(tag, "group=") && contains(s.Groups, strings.TrimPrefix(tag, "group=")) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		result = append(result, node)
	}
	return result
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
