package subconverter

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/nayaccr/nyasub/internal/provider"
	"gopkg.in/yaml.v3"
)

type routingGroup struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Nodes     []string `json:"nodes"`
	Proxies   []string `json:"proxies"`
	URL       string   `json:"url,omitempty"`
	Interval  int      `json:"interval,omitempty"`
	Tolerance int      `json:"tolerance,omitempty"`
}

type importedRouting struct {
	config []byte
	rules  []string
	groups []routingGroup
}

// SubConverter's external INI format is documented at:
// https://github.com/tindy2013/subconverter/blob/master/README-cn.md#外部配置
// Rules are inline or carried in local data: URIs, so this never asks the
// converter to fetch upstream subscription URLs or third-party rulesets.
func buildImportedRouting(input provider.Request) (*importedRouting, error) {
	var payload struct {
		Format        string          `json:"format"`
		Rules         []string        `json:"rules"`
		RuleProviders json.RawMessage `json:"rule-providers"`
	}
	if len(input.RulePayload) == 0 || string(input.RulePayload) == "null" {
		return nil, nil
	}
	if err := json.Unmarshal(input.RulePayload, &payload); err != nil {
		return nil, fmt.Errorf("decode SubConverter rule payload: %w", err)
	}
	if payload.Format != "clash" {
		return nil, nil
	}
	if len(payload.RuleProviders) > 0 && string(payload.RuleProviders) != "null" && string(payload.RuleProviders) != "{}" {
		return nil, fmt.Errorf("SubConverter imported routing does not support rule-providers; import expanded rules instead")
	}
	if len(payload.Rules) == 0 {
		return nil, fmt.Errorf("Clash routing template contains no rules")
	}
	var groups []routingGroup
	if len(input.Groups) > 0 && string(input.Groups) != "null" {
		if err := json.Unmarshal(input.Groups, &groups); err != nil {
			return nil, fmt.Errorf("decode resolved SubConverter routing groups: %w", err)
		}
	}
	for i := range groups {
		if groups[i].Proxies != nil {
			if groups[i].Nodes != nil {
				return nil, fmt.Errorf("resolved routing group %q contains both nodes and proxies", groups[i].Name)
			}
			groups[i].Nodes = groups[i].Proxies
		}
	}
	names := map[string]bool{"DIRECT": true, "REJECT": true}
	for _, group := range groups {
		if err := safeINIValue(group.Name); err != nil {
			return nil, fmt.Errorf("invalid routing group name: %w", err)
		}
		if strings.ContainsAny(group.Name, ",=") || strings.HasPrefix(group.Name, "!!") || names[group.Name] {
			return nil, fmt.Errorf("routing group %q has a duplicate, reserved or unsupported name", group.Name)
		}
		names[group.Name] = true
	}
	nodeNames := make(map[string]string, len(input.Nodes))
	convertedNames := make(map[string]bool, len(input.Nodes))
	for _, node := range input.Nodes {
		if err := safeINIValue(node.Name); err != nil {
			return nil, fmt.Errorf("node name cannot be used in imported routing: %w", err)
		}
		if names[node.Name] || nodeNames[node.Name] != "" {
			return nil, fmt.Errorf("node name %q collides with another node or routing group; rename it in NyaSub", node.Name)
		}
		// processRemark in SubConverter always replaces '=' with '-'. Keep the
		// exact matcher aligned, and reject collisions instead of guessing names.
		converted := strings.ReplaceAll(node.Name, "=", "-")
		if convertedNames[converted] || names[converted] {
			return nil, fmt.Errorf("node name %q becomes ambiguous after SubConverter name normalization", node.Name)
		}
		nodeNames[node.Name] = converted
		convertedNames[converted] = true
	}

	var config strings.Builder
	config.WriteString("[custom]\nenable_rule_generator=true\noverwrite_original_rules=true\n")
	// The resolved groups refer to names after NyaSub transforms. Prevent the
	// converter's default rename/emoji settings from invalidating those names.
	config.WriteString("add_emoji=false\nremove_old_emoji=false\nrename=^(.+)$@$1\n")
	for _, group := range groups {
		line, err := encodeRoutingGroup(group, names, nodeNames)
		if err != nil {
			return nil, err
		}
		config.WriteString("custom_proxy_group=")
		config.WriteString(line)
		config.WriteByte('\n')
	}
	normalizedRules := make([]string, 0, len(payload.Rules))
	encodedRules := make([]string, 0, len(payload.Rules))
	policies := make([]string, 0, len(payload.Rules))
	for i, rule := range payload.Rules {
		line, normalized, policy, err := encodeRoutingRule(rule)
		if err != nil {
			return nil, fmt.Errorf("Clash routing rule %d: %w", i+1, err)
		}
		if !names[policy] {
			return nil, fmt.Errorf("Clash routing rule %d references unknown group %q", i+1, policy)
		}
		encodedRules = append(encodedRules, line)
		policies = append(policies, policy)
		normalizedRules = append(normalizedRules, normalized)
	}
	writeRoutingRulesets(&config, encodedRules, policies)
	return &importedRouting{config: []byte(config.String()), rules: normalizedRules, groups: groups}, nil
}

// The default max_allowed_rulesets is 64, counting INI entries rather than
// individual rules. Pack adjacent rules sharing a policy, without moving any
// rule across another policy. FINAL stays inline even next to the same policy.
// Backends may raise this limit, so templates with more than 64 policy runs are
// still sent; validateResponse rejects any backend truncation before delivery.
func writeRoutingRulesets(config *strings.Builder, encoded, policies []string) {
	write := func(line string) {
		config.WriteString("ruleset=")
		config.WriteString(line)
		config.WriteByte('\n')
	}
	if len(encoded) <= 64 {
		for _, line := range encoded {
			write(line)
		}
		return
	}
	for start := 0; start < len(encoded); {
		policy := policies[start]
		final := policy + ",[]FINAL"
		if encoded[start] == final {
			write(final)
			start++
			continue
		}
		var chunk strings.Builder
		end := start
		for end < len(encoded) && policies[end] == policy && encoded[end] != final {
			chunk.WriteString(strings.TrimPrefix(encoded[end], policy+",[]"))
			chunk.WriteByte('\n')
			end++
		}
		// INIBinding takes the first comma as group separator and the last as
		// interval separator. An explicit interval preserves the data URI comma.
		// dataGet URL-decodes before URL-safe base64 decoding; avoid '+' and '/'.
		write(policy + ",data:text/plain;base64," + base64.RawURLEncoding.EncodeToString([]byte(chunk.String())) + ",86400")
		start = end
	}
}

func safeINIValue(value string) error {
	if value == "" || value != strings.TrimSpace(value) {
		return fmt.Errorf("value must be nonempty with no leading or trailing whitespace")
	}
	for _, r := range value {
		if unicode.IsControl(r) || r == '`' || r == '\u2028' || r == '\u2029' {
			return fmt.Errorf("control characters and backticks are not supported in SubConverter routing values")
		}
	}
	// External configuration is also a template. Do not turn imported names
	// or rule values into executable template expressions.
	for _, marker := range []string{"{{", "{%", "{#"} {
		if strings.Contains(value, marker) {
			return fmt.Errorf("template expressions are not supported in SubConverter routing values")
		}
	}
	return nil
}

func encodeRoutingGroup(group routingGroup, groups map[string]bool, nodes map[string]string) (string, error) {
	parts := []string{group.Name, group.Type}
	switch group.Type {
	case "select", "url-test", "fallback", "load-balance":
	default:
		return "", fmt.Errorf("routing group %q has unsupported type %q", group.Name, group.Type)
	}
	if len(group.Nodes) == 0 {
		return "", fmt.Errorf("routing group %q has no available nodes or policies", group.Name)
	}
	for _, member := range group.Nodes {
		if err := safeINIValue(member); err != nil {
			return "", fmt.Errorf("routing group %q contains an invalid member: %w", group.Name, err)
		}
		if member == group.Name {
			return "", fmt.Errorf("routing group %q references itself", group.Name)
		}
		if groups[member] {
			parts = append(parts, "[]"+member)
		} else if converted, ok := nodes[member]; ok {
			// Regexes select only actual serialized nodes. Literal metacharacters
			// in airport node names cannot widen a selection to other nodes.
			parts = append(parts, "^"+regexp.QuoteMeta(converted)+"$")
		} else {
			return "", fmt.Errorf("routing group %q references unavailable node or group %q", group.Name, member)
		}
	}
	if group.Type != "select" {
		if err := safeINIValue(group.URL); err != nil {
			return "", fmt.Errorf("routing group %q has an invalid health-check URL: %w", group.Name, err)
		}
		endpoint, err := url.Parse(group.URL)
		if err != nil || (endpoint.Scheme != "https" && endpoint.Scheme != "http") || endpoint.Host == "" || endpoint.User != nil {
			return "", fmt.Errorf("routing group %q requires an HTTP(S) health-check URL without credentials", group.Name)
		}
		if group.Interval < 1 || group.Tolerance < 0 {
			return "", fmt.Errorf("routing group %q requires a positive interval and nonnegative tolerance", group.Name)
		}
		timing := strconv.Itoa(group.Interval)
		if group.Tolerance > 0 {
			timing += ",," + strconv.Itoa(group.Tolerance)
		}
		parts = append(parts, group.URL, timing)
	}
	return strings.Join(parts, "`"), nil
}

func encodeRoutingRule(rule string) (encoded, normalized, policy string, err error) {
	if err = safeINIValue(rule); err != nil {
		return
	}
	parts := strings.Split(rule, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" {
			err = fmt.Errorf("rule contains an empty field")
			return
		}
	}
	kind := strings.ToUpper(parts[0])
	if kind == "MATCH" || kind == "FINAL" {
		if len(parts) != 2 {
			err = fmt.Errorf("MATCH rules must contain only a policy")
			return
		}
		policy = parts[1]
		return policy + ",[]FINAL", "MATCH," + policy, policy, nil
	}
	switch kind {
	case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "IP-CIDR", "IP-CIDR6", "SRC-IP-CIDR", "GEOIP", "SRC-PORT", "DST-PORT", "PROCESS-NAME":
	default:
		err = fmt.Errorf("unsupported rule type %q; rule providers and advanced expressions require expanded basic rules", kind)
		return
	}
	if len(parts) < 3 || len(parts) > 4 || (len(parts) == 4 && parts[3] != "no-resolve") {
		err = fmt.Errorf("expected TYPE,value,policy[,no-resolve]")
		return
	}
	policy = parts[2]
	parts[0] = kind
	normalized = strings.Join(parts, ",")
	encoded = policy + ",[]" + kind + "," + parts[1]
	if len(parts) == 4 {
		encoded += "," + parts[3]
	}
	return
}

func (routing *importedRouting) applyQuery(query url.Values, baseURL, ticket string) error {
	switch query.Get("target") {
	case "clash", "clash-meta", "clashr":
	default:
		return fmt.Errorf("SubConverter imported routing only supports clash, clash-meta and clashr targets; received %q", query.Get("target"))
	}
	for _, key := range []string{"config", "rename", "groups"} {
		if query.Get(key) != "" {
			return fmt.Errorf("SubConverter parameter %q conflicts with the imported routing template; remove it or choose another template", key)
		}
	}
	for key, value := range map[string]string{"emoji": "false", "append_type": "false", "list": "false", "insert": "false", "expand": "true", "script": "false"} {
		if query.Has(key) && query.Get(key) != value {
			return fmt.Errorf("SubConverter parameter %q conflicts with the imported routing template (requires %s)", key, value)
		}
		query.Set(key, value)
	}
	query.Set("config", baseURL+"/internal/converter-rules/"+ticket)
	return nil
}

func (routing *importedRouting) validateResponse(target string, body []byte) error {
	if target != "clash" && target != "clash-meta" && target != "clashr" {
		return fmt.Errorf("SubConverter imported routing only supports clash, clash-meta and clashr targets; received %q", target)
	}
	type outputGroup struct {
		Name      string   `yaml:"name"`
		Type      string   `yaml:"type"`
		Proxies   []string `yaml:"proxies"`
		URL       string   `yaml:"url"`
		Interval  int      `yaml:"interval"`
		Tolerance int      `yaml:"tolerance"`
	}
	var output struct {
		Rules     []string      `yaml:"rules"`
		OldRules  []string      `yaml:"Rule"`
		Groups    []outputGroup `yaml:"proxy-groups"`
		OldGroups []outputGroup `yaml:"Proxy Group"`
	}
	if err := yaml.Unmarshal(body, &output); err != nil {
		return fmt.Errorf("SubConverter did not return a valid Clash configuration with the imported routing template")
	}
	if output.Rules == nil {
		output.Rules = output.OldRules
	}
	if len(output.Rules) != len(routing.rules) {
		return fmt.Errorf("SubConverter did not apply all imported rules: expected %d, received %d; check converter config access, data URI support and max_allowed_rulesets/rule limits", len(routing.rules), len(output.Rules))
	}
	for i, rule := range output.Rules {
		_, normalized, _, err := encodeRoutingRule(rule)
		if err != nil || normalized != routing.rules[i] {
			return fmt.Errorf("SubConverter changed imported routing rule %d; check converter config support", i+1)
		}
	}
	groupNames := make(map[string]outputGroup, len(output.Groups)+len(output.OldGroups))
	for _, group := range output.Groups {
		groupNames[group.Name] = group
	}
	for _, group := range output.OldGroups {
		groupNames[group.Name] = group
	}
	for _, group := range routing.groups {
		actual, exists := groupNames[group.Name]
		if !exists {
			return fmt.Errorf("SubConverter did not apply imported routing group %q", group.Name)
		}
		if actual.Type != group.Type || len(actual.Proxies) != len(group.Nodes) {
			return fmt.Errorf("SubConverter changed imported routing group %q; check converter protocol support and name transformations", group.Name)
		}
		for i, member := range group.Nodes {
			if actual.Proxies[i] != strings.ReplaceAll(member, "=", "-") {
				return fmt.Errorf("SubConverter changed members of imported routing group %q; check converter protocol support and name transformations", group.Name)
			}
		}
		if group.Type != "select" && (actual.URL != group.URL || actual.Interval != group.Interval || actual.Tolerance != group.Tolerance) {
			return fmt.Errorf("SubConverter changed health-check settings of imported routing group %q", group.Name)
		}
	}
	return nil
}
