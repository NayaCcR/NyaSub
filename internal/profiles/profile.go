package profiles

import "encoding/json"

type Profile struct {
	ID               string          `json:"id"`
	OrganizationID   string          `json:"organization_id"`
	Name             string          `json:"name"`
	ProviderID       string          `json:"provider_id"`
	RuleTemplateID   string          `json:"rule_template_id"`
	TargetFormat     string          `json:"target_format"`
	Parameters       json.RawMessage `json:"parameters"`
	Selection        Selection       `json:"selection"`
	ShortLinkEnabled bool            `json:"short_link_enabled"`
	Enabled          bool            `json:"enabled"`
	Revision         int64           `json:"revision"`
}
