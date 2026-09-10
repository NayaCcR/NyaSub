package subscription

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/nayaccr/nyasub/internal/rules"
	"github.com/nayaccr/nyasub/internal/source/normalize"
)

// Routing policy groups are resolved against the final authorized node pool.
// Extra manual groups remain available unless they collide with a policy/node.
func distributionGroups(payload json.RawMessage, nodes []normalize.Node) (json.RawMessage, error) {
	routing, _, err := rules.ResolveRoutingGroups(payload, nodes)
	if err != nil {
		return nil, err
	}
	manual := nodeGroups(nodes)
	if routing == nil {
		return manual, nil
	}
	if manual == nil {
		return routing, nil
	}
	var groups, extra []map[string]any
	if err := json.Unmarshal(routing, &groups); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(manual, &extra); err != nil {
		return nil, err
	}
	used := map[string]bool{"DIRECT": true, "REJECT": true, "REJECT-DROP": true, "PASS": true}
	for _, node := range nodes {
		used[node.Name] = true
	}
	for _, group := range groups {
		used[group["name"].(string)] = true
	}
	for _, group := range extra {
		name := group["name"].(string)
		if !used[name] {
			groups = append(groups, group)
			used[name] = true
		}
	}
	return json.Marshal(groups)
}

// Different sources often reuse names. Client group membership is name-based,
// so disambiguate after rule transforms without changing the stored names.
func uniqueNodeNames(nodes []normalize.Node) []normalize.Node {
	result := append([]normalize.Node(nil), nodes...)
	reserved, used := map[string]bool{}, map[string]bool{}
	for _, node := range nodes {
		reserved[node.Name] = true
	}
	for i := range result {
		base := result[i].Name
		if used[base] {
			for number := 2; ; number++ {
				candidate := fmt.Sprintf("%s (%d)", base, number)
				if !reserved[candidate] && !used[candidate] {
					result[i].Name = candidate
					break
				}
			}
		}
		used[result[i].Name] = true
	}
	return result
}

// nodeGroups supplies explicit membership to providers after selection and renaming.
func nodeGroups(nodes []normalize.Node) json.RawMessage {
	type group struct {
		Name  string   `json:"name"`
		Type  string   `json:"type"`
		Nodes []string `json:"nodes"`
	}
	members := map[string][]string{}
	for _, node := range nodes {
		seen := map[string]bool{}
		for _, tag := range node.Tags {
			if !strings.HasPrefix(tag, "group=") {
				continue
			}
			name := strings.TrimPrefix(tag, "group=")
			if name != "" && !seen[name] {
				members[name] = append(members[name], node.Name)
				seen[name] = true
			}
		}
	}
	if len(members) == 0 {
		return nil
	}
	names := make([]string, 0, len(members))
	for name := range members {
		names = append(names, name)
	}
	sort.Strings(names)
	groups := make([]group, 0, len(names))
	for _, name := range names {
		groups = append(groups, group{Name: name, Type: "select", Nodes: members[name]})
	}
	raw, _ := json.Marshal(groups)
	return raw
}
