package rules

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/nayaccr/nyasub/internal/source/normalize"
)

type Template struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	NodeFilter    json.RawMessage `json:"node_filter"`
	NodeTransform json.RawMessage `json:"node_transform"`
	RulePayload   json.RawMessage `json:"rule_payload"`
	Revision      int64           `json:"revision"`
	Enabled       bool            `json:"enabled"`
}

type Filter struct {
	Action  string `json:"action"`
	Field   string `json:"field"`
	Pattern string `json:"pattern"`
}
type Transform struct {
	Type        string `json:"type"`
	Pattern     string `json:"pattern,omitempty"`
	Replacement string `json:"replacement,omitempty"`
	Value       string `json:"value,omitempty"`
}

func Apply(template Template, nodes []normalize.Node) ([]normalize.Node, error) {
	if !template.Enabled {
		return nil, fmt.Errorf("rule template is disabled")
	}
	var filters []Filter
	if len(template.NodeFilter) > 0 {
		if err := json.Unmarshal(template.NodeFilter, &filters); err != nil {
			return nil, fmt.Errorf("decode filters: %w", err)
		}
	}
	var transforms []Transform
	if len(template.NodeTransform) > 0 {
		if err := json.Unmarshal(template.NodeTransform, &transforms); err != nil {
			return nil, fmt.Errorf("decode transforms: %w", err)
		}
	}
	compiled := make([]*regexp.Regexp, len(filters))
	hasInclude := false
	for i, filter := range filters {
		re, err := regexp.Compile(filter.Pattern)
		if err != nil {
			return nil, fmt.Errorf("filter %d: %w", i, err)
		}
		compiled[i] = re
		if filter.Action == "include" {
			hasInclude = true
		}
	}
	result := make([]normalize.Node, 0, len(nodes))
	for _, node := range nodes {
		allowed := !hasInclude
		for i, filter := range filters {
			if compiled[i].MatchString(filterValue(node, filter.Field)) {
				switch filter.Action {
				case "include":
					allowed = true
				case "exclude":
					allowed = false
				default:
					return nil, fmt.Errorf("unknown filter action %q", filter.Action)
				}
			}
		}
		if allowed {
			result = append(result, node)
		}
	}
	for i, transform := range transforms {
		switch transform.Type {
		case "rename":
			re, err := regexp.Compile(transform.Pattern)
			if err != nil {
				return nil, fmt.Errorf("transform %d: %w", i, err)
			}
			for j := range result {
				result[j].Name = re.ReplaceAllString(result[j].Name, transform.Replacement)
			}
		case "prefix":
			for j := range result {
				result[j].Name = transform.Value + result[j].Name
			}
		case "suffix":
			for j := range result {
				result[j].Name += transform.Value
			}
		case "add_tag":
			for j := range result {
				result[j].Tags = appendUnique(result[j].Tags, transform.Value)
			}
		case "sort_name":
			sort.SliceStable(result, func(a, b int) bool { return result[a].Name < result[b].Name })
		case "dedupe":
			result = normalize.Dedupe(result)
		default:
			return nil, fmt.Errorf("unknown transform type %q", transform.Type)
		}
	}
	return result, nil
}

func filterValue(node normalize.Node, field string) string {
	switch field {
	case "name":
		return node.Name
	case "protocol":
		return node.Protocol
	case "source_id":
		return node.SourceID
	case "tag", "tags":
		return strings.Join(node.Tags, ",")
	default:
		return ""
	}
}

func appendUnique(values []string, value string) []string {
	for _, current := range values {
		if current == value {
			return values
		}
	}
	return append(values, value)
}
