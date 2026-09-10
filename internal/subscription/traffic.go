package subscription

import (
	"context"
	"fmt"
	"strings"

	"github.com/nayaccr/nyasub/internal/source"
	"github.com/nayaccr/nyasub/internal/source/normalize"
)

// applyTrafficHeaders replaces converter metadata with the quotas belonging to
// the actual sources selected by this profile, on cache hits as well as misses.
func (s *Service) applyTrafficHeaders(ctx context.Context, userID string, nodes []normalize.Node, result Result) (Result, error) {
	items, err := source.ListForUser(ctx, s.DB, userID)
	if err != nil {
		return Result{}, err
	}
	selected := make(map[string]bool)
	for _, node := range nodes {
		selected[node.SourceID] = true
	}
	filtered := make([]source.Summary, 0, len(items))
	for _, item := range items {
		if selected[item.ID] {
			filtered = append(filtered, item)
		}
	}
	traffic := source.AggregateTraffic(filtered)
	headers := make(map[string]string, len(result.Headers)+2)
	for key, value := range result.Headers {
		if !strings.EqualFold(key, "Subscription-Userinfo") && !strings.EqualFold(key, "X-NyaSub-Traffic") {
			headers[key] = value
		}
	}
	headers["X-NyaSub-Traffic"] = "unreported"
	if traffic.Known > 0 {
		headers["X-NyaSub-Traffic"] = "partial"
	}
	if traffic.Complete {
		headers["X-NyaSub-Traffic"] = "complete"
		if traffic.Stale {
			headers["X-NyaSub-Traffic"] = "stale"
		}
		value := fmt.Sprintf("upload=%d; download=%d; total=%d", traffic.Upload, traffic.Download, traffic.Total)
		if traffic.ExpireAt != nil {
			value += fmt.Sprintf("; expire=%d", traffic.ExpireAt.Unix())
		}
		headers["Subscription-Userinfo"] = value
	}
	result.Headers = headers
	return result, nil
}
