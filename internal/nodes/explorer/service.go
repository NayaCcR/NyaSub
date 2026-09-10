package explorer

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
	"github.com/nayaccr/nyasub/internal/nodes/metadata"
	"github.com/nayaccr/nyasub/internal/source/normalize"
	"github.com/nayaccr/nyasub/internal/textutil"
)

type Service struct {
	DB  *database.DB
	Box *appcrypto.Box
}

type Scope struct {
	UserID         string
	OrganizationID string
	Admin          bool
}

type Query struct {
	Search, SourceID, Protocol, Region, Tag, Group string
	Limit, Offset                                  int
}

type Tag struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Value string `json:"value"`
	Color string `json:"color"`
}

type Node struct {
	ID            string     `json:"id"`
	SourceID      string     `json:"source_id"`
	SourceName    string     `json:"source_name"`
	SourceType    string     `json:"source_type"`
	Name          string     `json:"name"`
	Protocol      string     `json:"protocol"`
	Server        string     `json:"server"`
	Port          int        `json:"port"`
	RegionCode    string     `json:"region_code"`
	RegionName    string     `json:"region_name"`
	Tags          []Tag      `json:"tags"`
	Groups        []string   `json:"groups"`
	Enabled       bool       `json:"enabled"`
	Overridden    bool       `json:"overridden"`
	SourceVersion int64      `json:"source_version"`
	LastSyncAt    *time.Time `json:"last_sync_at"`
	LastSeenAt    *time.Time `json:"last_seen_at"`
}

type Facet struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type Page struct {
	Items     []Node  `json:"items"`
	Total     int     `json:"total"`
	Protocols []Facet `json:"protocols"`
	Regions   []Facet `json:"regions"`
	Sources   []Facet `json:"sources"`
	Tags      []Facet `json:"tags"`
	Groups    []Facet `json:"groups"`
}

func (s *Service) List(ctx context.Context, scope Scope, query Query) (Page, error) {
	base := `SELECT sn.id,ss.id,ss.name,ss.source_type,sn.name,sn.protocol,
		COALESCE(o.payload_ciphertext,sn.payload_ciphertext),COALESCE(o.payload_nonce,sn.payload_nonce),ss.content_version,ss.last_sync_at,nh.last_seen_at,
		COALESCE(o.enabled,true),CASE WHEN o.node_id IS NOT NULL AND ss.source_type<>'manual' THEN true ELSE false END
		FROM source_nodes sn
		JOIN subscription_sources ss ON ss.id=sn.source_id AND ss.deleted_at IS NULL
		LEFT JOIN source_node_overrides o ON o.node_id=sn.id
		LEFT JOIN node_history nh ON nh.source_id=sn.source_id AND nh.fingerprint=sn.fingerprint `
	var rows *sql.Rows
	var err error
	if scope.Admin {
		rows, err = s.DB.Query(ctx, base+`WHERE ss.organization_id=$1 ORDER BY ss.name,sn.position`, scope.OrganizationID)
	} else {
		rows, err = s.DB.Query(ctx, base+`JOIN user_source_assignments usa ON usa.source_id=ss.id WHERE usa.user_id=$1 AND ss.organization_id=$2 AND ss.enabled AND COALESCE(o.enabled,true) ORDER BY ss.name,sn.position`, scope.UserID, scope.OrganizationID)
	}
	if err != nil {
		return Page{}, err
	}
	items := make([]Node, 0)
	for rows.Next() {
		var item Node
		var cipher, nonce []byte
		var lastSync, lastSeen sql.NullTime
		if err := rows.Scan(&item.ID, &item.SourceID, &item.SourceName, &item.SourceType, &item.Name, &item.Protocol, &cipher, &nonce, &item.SourceVersion, &lastSync, &lastSeen, &item.Enabled, &item.Overridden); err != nil {
			rows.Close()
			return Page{}, err
		}
		plain, err := s.Box.Decrypt(cipher, nonce, []byte("source-node:"+item.SourceID))
		if err != nil {
			rows.Close()
			return Page{}, fmt.Errorf("decrypt node metadata: %w", err)
		}
		var normalized normalize.Node
		if err := json.Unmarshal(plain, &normalized); err != nil {
			rows.Close()
			return Page{}, err
		}
		item.Server, item.Port = normalized.Server, normalized.Port
		item.Name, item.Protocol = normalized.Name, normalized.Protocol
		item.Name, item.SourceName = textutil.Clean(item.Name), textutil.Clean(item.SourceName)
		region := metadata.Infer(item.Name)
		item.RegionCode, item.RegionName = region.Code, region.Name
		item.Tags = []Tag{}
		item.Groups = []string{}
		if lastSync.Valid {
			item.LastSyncAt = &lastSync.Time
		}
		if lastSeen.Valid {
			item.LastSeenAt = &lastSeen.Time
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Page{}, err
	}
	rows.Close()

	tagsByNode, err := s.loadTags(ctx, scope)
	if err != nil {
		return Page{}, err
	}
	for index := range items {
		items[index].Tags = tagsByNode[items[index].ID]
		if items[index].Tags == nil {
			items[index].Tags = []Tag{}
		}
		for _, tag := range items[index].Tags {
			if tag.Key == "group" {
				items[index].Groups = append(items[index].Groups, tag.Value)
			}
		}
	}
	page := buildFacets(items)
	filtered := make([]Node, 0, len(items))
	for _, item := range items {
		if matches(item, query) {
			filtered = append(filtered, item)
		}
	}
	page.Total = len(filtered)
	if query.Offset < 0 {
		query.Offset = 0
	}
	if query.Limit < 1 || query.Limit > 200 {
		query.Limit = 50
	}
	start := min(query.Offset, len(filtered))
	end := min(start+query.Limit, len(filtered))
	page.Items = filtered[start:end]
	return page, nil
}

func (s *Service) loadTags(ctx context.Context, scope Scope) (map[string][]Tag, error) {
	base := `SELECT ntr.node_id,nt.id,nt.tag_key,nt.tag_value,nt.color FROM node_tag_relations ntr JOIN node_tags nt ON nt.id=ntr.tag_id JOIN source_nodes sn ON sn.id=ntr.node_id JOIN subscription_sources ss ON ss.id=sn.source_id `
	var rows *sql.Rows
	var err error
	if scope.Admin {
		rows, err = s.DB.Query(ctx, base+`WHERE ss.organization_id=$1 ORDER BY nt.tag_key,nt.tag_value`, scope.OrganizationID)
	} else {
		rows, err = s.DB.Query(ctx, base+`JOIN user_source_assignments usa ON usa.source_id=ss.id WHERE usa.user_id=$1 AND ss.organization_id=$2 ORDER BY nt.tag_key,nt.tag_value`, scope.UserID, scope.OrganizationID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string][]Tag{}
	for rows.Next() {
		var nodeID string
		var tag Tag
		if err := rows.Scan(&nodeID, &tag.ID, &tag.Key, &tag.Value, &tag.Color); err != nil {
			return nil, err
		}
		result[nodeID] = append(result[nodeID], tag)
	}
	return result, rows.Err()
}

func matches(item Node, query Query) bool {
	search := strings.ToLower(strings.TrimSpace(query.Search))
	if search != "" && !strings.Contains(strings.ToLower(item.Name+" "+item.SourceName+" "+item.Server), search) {
		return false
	}
	if query.SourceID != "" && item.SourceID != query.SourceID {
		return false
	}
	if query.Protocol != "" && item.Protocol != query.Protocol {
		return false
	}
	if query.Region != "" && item.RegionCode != query.Region {
		return false
	}
	if query.Group != "" {
		found := false
		for _, group := range item.Groups {
			if group == query.Group {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if query.Tag != "" {
		found := false
		for _, tag := range item.Tags {
			if tag.ID == query.Tag || tag.Key+":"+tag.Value == query.Tag || tag.Value == query.Tag {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func buildFacets(items []Node) Page {
	protocols, regions, sources, tags, groups := map[string]Facet{}, map[string]Facet{}, map[string]Facet{}, map[string]Facet{}, map[string]Facet{}
	for _, item := range items {
		increment(protocols, item.Protocol, strings.ToUpper(item.Protocol))
		increment(regions, item.RegionCode, item.RegionName)
		increment(sources, item.SourceID, item.SourceName)
		for _, tag := range item.Tags {
			increment(tags, tag.ID, tag.Key+":"+tag.Value)
		}
		for _, group := range item.Groups {
			increment(groups, group, group)
		}
	}
	return Page{Items: []Node{}, Protocols: facets(protocols), Regions: facets(regions), Sources: facets(sources), Tags: facets(tags), Groups: facets(groups)}
}

func increment(values map[string]Facet, value, label string) {
	item := values[value]
	item.Value, item.Label, item.Count = value, label, item.Count+1
	values[value] = item
}

func facets(values map[string]Facet) []Facet {
	result := make([]Facet, 0, len(values))
	for _, item := range values {
		result = append(result, item)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Label < result[j].Label })
	return result
}
