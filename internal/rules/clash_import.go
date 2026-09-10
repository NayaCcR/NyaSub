package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/nayaccr/nyasub/internal/nodes/metadata"
	"github.com/nayaccr/nyasub/internal/source/normalize"
	"gopkg.in/yaml.v3"
)

// RoutingPayload contains only routing settings, never upstream node credentials
// or client settings such as DNS, listening ports and controller secrets.
type RoutingPayload struct {
	Format string         `json:"format"`
	Rules  []string       `json:"rules"`
	Groups []RoutingGroup `json:"groups"`
}

type RoutingGroup struct {
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	Proxies         []string `json:"proxies"`
	IncludeAllNodes bool     `json:"include_all_nodes,omitempty"`
	Regions         []string `json:"regions,omitempty"`
	// NodesPosition inserts authorized dynamic nodes before this static index.
	// When absent, dynamic nodes follow all static choices.
	NodesPosition *int   `json:"nodes_position,omitempty"`
	URL           string `json:"url,omitempty"`
	Interval      int    `json:"interval,omitempty"`
	Tolerance     int    `json:"tolerance,omitempty"`
}

type ImportSummary struct {
	RuleCount        int `json:"rule_count"`
	GroupCount       int `json:"group_count"`
	RemovedNodeCount int `json:"removed_node_count"`
}

type ImportResult struct {
	NodeFilter    json.RawMessage `json:"node_filter"`
	NodeTransform json.RawMessage `json:"node_transform"`
	RulePayload   json.RawMessage `json:"rule_payload"`
	Summary       ImportSummary   `json:"summary"`
	Warnings      []string        `json:"warnings"`
}

// ImportClash extracts a portable routing template from a complete Clash YAML.
// Only node names are decoded, to replace upstream choices with dynamic groups.
func ImportClash(input []byte) (ImportResult, error) {
	if len(input) > 4*1024*1024 {
		return ImportResult{}, errors.New("Clash YAML 不能超过 4 MiB")
	}
	var document struct {
		Proxies []struct {
			Name string `yaml:"name"`
		} `yaml:"proxies"`
		Groups []struct {
			Name                string    `yaml:"name"`
			Type                string    `yaml:"type"`
			Proxies             []string  `yaml:"proxies"`
			Use                 []string  `yaml:"use"`
			IncludeAll          bool      `yaml:"include-all"`
			IncludeAllProxies   bool      `yaml:"include-all-proxies"`
			IncludeAllProviders bool      `yaml:"include-all-providers"`
			Filter              yaml.Node `yaml:"filter"`
			ExcludeFilter       yaml.Node `yaml:"exclude-filter"`
			IncludeType         yaml.Node `yaml:"include-type"`
			ExcludeType         yaml.Node `yaml:"exclude-type"`
			URL                 string    `yaml:"url"`
			Interval            int       `yaml:"interval"`
			Tolerance           int       `yaml:"tolerance"`
		} `yaml:"proxy-groups"`
		Rules         []string             `yaml:"rules"`
		RuleProviders map[string]yaml.Node `yaml:"rule-providers"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(input))
	if err := decoder.Decode(&document); err != nil {
		// YAML errors can quote the input, which may contain credentials.
		return ImportResult{}, errors.New("无法解析 Clash YAML，请检查文件格式")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return ImportResult{}, errors.New("仅支持单个 Clash YAML 文档")
	}
	if len(document.Rules) == 0 {
		return ImportResult{}, errors.New("Clash 配置没有 rules 路由规则")
	}
	if len(document.RuleProviders) > 0 {
		return ImportResult{}, errors.New("暂不支持外部 rule-providers，请先展开为 rules 后导入")
	}
	nodeNames := make(map[string]bool, len(document.Proxies))
	for _, node := range document.Proxies {
		if node.Name == "" || nodeNames[node.Name] {
			return ImportResult{}, errors.New("原配置存在空节点名称或重复节点名称")
		}
		nodeNames[node.Name] = true
	}
	groupNames := make(map[string]bool, len(document.Groups))
	for _, group := range document.Groups {
		if group.Name == "" || groupNames[group.Name] || builtinPolicy(group.Name) || nodeNames[group.Name] {
			return ImportResult{}, errors.New("原配置存在空策略组名称或冲突名称")
		}
		groupNames[group.Name] = true
	}
	result := ImportResult{
		NodeFilter: json.RawMessage(`[]`), NodeTransform: json.RawMessage(`[]`), Warnings: []string{},
		Summary: ImportSummary{RuleCount: len(document.Rules), GroupCount: len(document.Groups), RemovedNodeCount: len(document.Proxies)},
	}
	payload := RoutingPayload{Format: "clash", Rules: document.Rules, Groups: make([]RoutingGroup, 0, len(document.Groups))}
	for _, source := range document.Groups {
		if nonemptyYAML(source.Filter) || nonemptyYAML(source.ExcludeFilter) || nonemptyYAML(source.IncludeType) || nonemptyYAML(source.ExcludeType) {
			return ImportResult{}, fmt.Errorf("策略组 %q 含 filter/exclude-filter/include-type/exclude-type 筛选，暂不支持安全转换，请先展开候选节点后导入", source.Name)
		}
		if len(source.Use) > 0 || source.IncludeAllProviders {
			return ImportResult{}, fmt.Errorf("策略组 %q 引用了 proxy-provider，请先展开节点后导入", source.Name)
		}
		group := RoutingGroup{Name: source.Name, Type: source.Type, Proxies: []string{}, URL: source.URL, Interval: source.Interval, Tolerance: source.Tolerance}
		selected := map[string]bool{}
		unknownRegions := 0
		for _, candidate := range source.Proxies {
			if !nodeNames[candidate] {
				if !builtinPolicy(candidate) && !groupNames[candidate] {
					return ImportResult{}, fmt.Errorf("策略组 %q 有不存在的节点或组引用", source.Name)
				}
				group.Proxies = append(group.Proxies, candidate)
				continue
			}
			if group.NodesPosition == nil {
				position := len(group.Proxies)
				group.NodesPosition = &position
			}
			if selected[candidate] {
				continue
			}
			selected[candidate] = true
			region := metadata.Infer(candidate).Code
			if region == "OTHER" {
				unknownRegions++
			} else {
				group.Regions = appendUnique(group.Regions, region)
			}
		}
		if source.IncludeAll || source.IncludeAllProxies || (len(nodeNames) > 0 && len(selected) == len(nodeNames)) {
			group.IncludeAllNodes = true
			group.Regions = nil
		} else if len(selected) > 0 {
			if len(group.Regions) > 0 {
				result.Warnings = append(result.Warnings, fmt.Sprintf("策略组「%s」的机场节点已改为按地区 %s 动态匹配当前授权节点。", group.Name, strings.Join(group.Regions, "/")))
			}
			if unknownRegions > 0 {
				result.Warnings = append(result.Warnings, fmt.Sprintf("策略组「%s」有 %d 个节点无法识别地区，未将它们扩大为全部节点；请检查该组的地区配置。", group.Name, unknownRegions))
			}
		}
		if len(group.Proxies) == 0 && !group.IncludeAllNodes && len(group.Regions) == 0 {
			group.Proxies = []string{"REJECT"}
			group.NodesPosition = nil
			result.Warnings = append(result.Warnings, fmt.Sprintf("策略组「%s」没有可复用候选，暂以 REJECT 阻断；请编辑组配置。", group.Name))
		}
		payload.Groups = append(payload.Groups, group)
	}
	if err := validateRouting(payload); err != nil {
		return ImportResult{}, err
	}
	for i, rule := range payload.Rules {
		if strings.HasPrefix(strings.TrimSpace(rule), "MATCH,") && i != len(payload.Rules)-1 {
			result.Warnings = append(result.Warnings, "MATCH 后仍有规则，已保留原顺序；这些后续规则不会被匹配。")
			break
		}
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ImportResult{}, err
	}
	result.RulePayload = encoded
	return result, nil
}

// ParseRoutingPayload returns nil for legacy/provider-specific payloads. A
// payload claiming format=clash must pass validation before being distributed.
func ParseRoutingPayload(raw json.RawMessage) (*RoutingPayload, error) {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	var marker struct {
		Format string `json:"format"`
	}
	if err := json.Unmarshal(raw, &marker); err != nil {
		return nil, errors.New("规则载荷不是有效 JSON 对象")
	}
	if marker.Format != "clash" {
		return nil, nil
	}
	var payload RoutingPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, errors.New("Clash 路由模板字段格式无效")
	}
	if err := validateRouting(payload); err != nil {
		return nil, err
	}
	return &payload, nil
}

func ValidateRoutingPayload(raw json.RawMessage) error {
	_, err := ParseRoutingPayload(raw)
	return err
}

// ResolveRoutingGroups expands dynamic selectors using only the nodes already
// authorized and filtered for the recipient. Returned JSON uses the provider
// contract's nodes field for both node names and static policy/group references;
// dynamic template-only fields are not forwarded to converters.
func ResolveRoutingGroups(raw json.RawMessage, nodes []normalize.Node) (json.RawMessage, []string, error) {
	payload, err := ParseRoutingPayload(raw)
	if err != nil || payload == nil {
		return nil, nil, err
	}
	warnings := []string{}
	groups := make([]map[string]any, 0, len(payload.Groups))
	groupNames := map[string]bool{}
	for _, group := range payload.Groups {
		groupNames[group.Name] = true
	}
	for _, node := range nodes {
		if groupNames[node.Name] || builtinPolicy(node.Name) {
			return nil, nil, errors.New("分发节点名称与策略组或保留策略名称冲突，请重命名节点")
		}
	}
	for _, group := range payload.Groups {
		dynamic := []string{}
		for _, node := range nodes {
			if group.IncludeAllNodes || containsRegion(group.Regions, metadata.Infer(node.Name).Code) {
				dynamic = appendUnique(dynamic, node.Name)
			}
		}
		position := len(group.Proxies)
		if group.NodesPosition != nil {
			position = *group.NodesPosition
		}
		choices := make([]string, 0, len(group.Proxies)+len(dynamic))
		choices = append(choices, group.Proxies[:position]...)
		choices = append(choices, dynamic...)
		choices = append(choices, group.Proxies[position:]...)
		if len(dynamic) == 0 && (group.IncludeAllNodes || len(group.Regions) > 0) {
			if len(choices) > 0 {
				warnings = append(warnings, fmt.Sprintf("策略组「%s」没有匹配的授权节点，保留原有后备选项。", group.Name))
			} else {
				warnings = append(warnings, fmt.Sprintf("策略组「%s」没有匹配的授权节点或后备选项，已使用 REJECT。", group.Name))
			}
		}
		if len(choices) == 0 {
			choices = []string{"REJECT"}
		}
		resolved := map[string]any{"name": group.Name, "type": group.Type, "nodes": choices}
		if group.URL != "" {
			resolved["url"] = group.URL
		}
		if group.Interval > 0 {
			resolved["interval"] = group.Interval
		}
		if group.Tolerance > 0 {
			resolved["tolerance"] = group.Tolerance
		}
		groups = append(groups, resolved)
	}
	encoded, err := json.Marshal(groups)
	return encoded, warnings, err
}

func nonemptyYAML(node yaml.Node) bool {
	if node.Kind == 0 || node.Tag == "!!null" {
		return false
	}
	if node.Kind == yaml.AliasNode {
		return true
	}
	if node.Kind == yaml.SequenceNode || node.Kind == yaml.MappingNode {
		return len(node.Content) > 0
	}
	return strings.TrimSpace(node.Value) != ""
}

func containsRegion(regions []string, code string) bool {
	for _, region := range regions {
		if region == code {
			return true
		}
	}
	return false
}

func builtinPolicy(name string) bool {
	return name == "DIRECT" || name == "REJECT" || name == "REJECT-DROP" || name == "PASS"
}

func validateRouting(payload RoutingPayload) error {
	if len(payload.Rules) == 0 {
		return errors.New("Clash 路由模板至少需要一条规则")
	}
	groups := map[string]RoutingGroup{}
	for _, group := range payload.Groups {
		if strings.TrimSpace(group.Name) == "" || builtinPolicy(group.Name) {
			return errors.New("策略组名称为空或使用了保留策略名称")
		}
		if _, exists := groups[group.Name]; exists {
			return fmt.Errorf("策略组名称 %q 重复", group.Name)
		}
		switch group.Type {
		case "select", "url-test", "fallback", "load-balance":
		default:
			return fmt.Errorf("策略组 %q 的类型暂不支持", group.Name)
		}
		if group.NodesPosition != nil && (*group.NodesPosition < 0 || *group.NodesPosition > len(group.Proxies)) {
			return fmt.Errorf("策略组 %q 的动态节点插入位置无效", group.Name)
		}
		if group.Interval < 0 || group.Tolerance < 0 {
			return fmt.Errorf("策略组 %q 的测速参数不能为负数", group.Name)
		}
		if group.URL != "" {
			u, err := url.Parse(group.URL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
				return fmt.Errorf("策略组 %q 的测速 URL 无效或包含认证信息", group.Name)
			}
		}
		for _, region := range group.Regions {
			if len(region) != 2 || region[0] < 'A' || region[0] > 'Z' || region[1] < 'A' || region[1] > 'Z' {
				return fmt.Errorf("策略组 %q 的地区应为两位大写代码", group.Name)
			}
		}
		groups[group.Name] = group
	}
	state := map[string]int{}
	var visit func(string) error
	visit = func(name string) error {
		if builtinPolicy(name) {
			return nil
		}
		group, exists := groups[name]
		if !exists {
			return fmt.Errorf("引用了不存在的策略组 %q", name)
		}
		if state[name] == 1 {
			return fmt.Errorf("策略组 %q 存在循环引用", name)
		}
		if state[name] == 2 {
			return nil
		}
		state[name] = 1
		for _, candidate := range group.Proxies {
			if err := visit(candidate); err != nil {
				return err
			}
		}
		state[name] = 2
		return nil
	}
	for _, group := range payload.Groups {
		if err := visit(group.Name); err != nil {
			return err
		}
	}
	for i, rule := range payload.Rules {
		parts, err := splitRule(rule)
		if err != nil {
			return fmt.Errorf("第 %d 条路由规则格式无效", i+1)
		}
		if parts[0] == "RULE-SET" || parts[0] == "SUB-RULE" {
			return fmt.Errorf("第 %d 条规则依赖未导入的外部规则集或子规则", i+1)
		}
		if len(parts) < 2 || (parts[0] != "MATCH" && len(parts) < 3) {
			return fmt.Errorf("第 %d 条路由规则缺少条件或策略", i+1)
		}
		target := parts[len(parts)-1]
		if target == "no-resolve" {
			if len(parts) < 4 {
				return fmt.Errorf("第 %d 条路由规则缺少策略", i+1)
			}
			target = parts[len(parts)-2]
		}
		if err := visit(target); err != nil {
			return fmt.Errorf("第 %d 条规则: %w", i+1, err)
		}
	}
	return nil
}

// Split only top-level commas: logical AND/OR/NOT rules contain nested tuples.
func splitRule(rule string) ([]string, error) {
	parts := []string{}
	start, depth := 0, 0
	for i, char := range rule {
		switch char {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, errors.New("unbalanced rule")
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(rule[start:i]))
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, errors.New("unbalanced rule")
	}
	parts = append(parts, strings.TrimSpace(rule[start:]))
	for _, part := range parts {
		if part == "" {
			return nil, errors.New("empty rule field")
		}
	}
	return parts, nil
}
