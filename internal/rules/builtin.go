package rules

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/nayaccr/nyasub/internal/database"
	ruletemplates "github.com/nayaccr/nyasub/rule-templates"
)

// SeedDefault is called in the transaction that creates a new organization.
// Existing installations and edited templates are never replaced on startup.
func SeedDefault(ctx context.Context, tx *database.Tx, organizationID string) error {
	payload, err := ruletemplates.Files.ReadFile("payloads/airport-default.json")
	if err != nil {
		return fmt.Errorf("read bundled default rules: %w", err)
	}
	if err := ValidateRoutingPayload(payload); err != nil {
		return fmt.Errorf("invalid bundled default rules: %w", err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO rule_templates(organization_id,name,description,node_filter,node_transform,rule_payload,priority,enabled) VALUES($1,$2,$3,$4,$5,$6,1,true)`,
		organizationID, "机场分流 · 默认", "随源码提供的机场分流快照，含 9816 条规则与 11 个动态策略组；可在规则模板页面编辑。", json.RawMessage(`[]`), json.RawMessage(`[]`), json.RawMessage(payload))
	return err
}
