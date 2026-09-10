package provider

import (
	"context"
	"database/sql"
	"time"

	appcrypto "github.com/nayaccr/nyasub/internal/crypto"
	"github.com/nayaccr/nyasub/internal/database"
)

type Monitor struct {
	DB       *database.DB
	Box      *appcrypto.Box
	Registry *Registry
}

func (m *Monitor) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	m.check(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.check(ctx)
		}
	}
}

func (m *Monitor) check(ctx context.Context) {
	rows, err := m.DB.Query(ctx, `SELECT id,organization_id,owner_user_id,name,type,endpoint,api_key_ciphertext,api_key_nonce,status,privacy_level,visibility,capabilities,timeout_seconds,revision,enabled FROM converter_providers WHERE enabled`)
	if err != nil {
		return
	}
	defer rows.Close()
	type candidate struct {
		item          Provider
		cipher, nonce []byte
	}
	var candidates []candidate
	for rows.Next() {
		var item Provider
		var kind string
		var owner sql.NullString
		var cipher, nonce, capabilities []byte
		var timeout int
		if rows.Scan(&item.ID, &item.OrganizationID, &owner, &item.Name, &kind, &item.Endpoint, &cipher, &nonce, &item.Status, &item.PrivacyLevel, &item.Visibility, &capabilities, &timeout, &item.Revision, &item.Enabled) != nil {
			continue
		}
		item.Capabilities = capabilities
		item.Type = Type(kind)
		item.Timeout = time.Duration(timeout) * time.Second
		if owner.Valid {
			item.OwnerUserID = owner.String
		}
		candidates = append(candidates, candidate{item: item, cipher: cipher, nonce: nonce})
	}
	if rows.Err() != nil {
		return
	}
	// Release SQLite's only connection before a converter test or UPDATE needs
	// the database. Network calls must not keep a cursor open either.
	rows.Close()
	for _, candidate := range candidates {
		if ctx.Err() != nil {
			return
		}
		item := candidate.item
		status := "unavailable"
		capabilities := item.Capabilities
		canTest := true
		if len(candidate.cipher) > 0 {
			plain, decryptErr := m.Box.Decrypt(candidate.cipher, candidate.nonce, []byte("provider-api-key:"+item.ID))
			if decryptErr != nil {
				canTest = false
			} else {
				item.APIKey = string(plain)
			}
		}
		converter, lookupErr := m.Registry.Converter(item.Type)
		if canTest && lookupErr == nil {
			timeout := item.Timeout
			if timeout <= 0 {
				timeout = 30 * time.Second
			}
			testContext, cancel := context.WithTimeout(ctx, timeout)
			result, testErr := converter.Test(testContext, item)
			cancel()
			if testErr == nil {
				status, capabilities = "healthy", result
			}
		}
		if ctx.Err() != nil {
			return
		}
		_, _ = m.DB.Exec(ctx, `UPDATE converter_providers SET status=$2,capabilities=$3,last_tested_at=now() WHERE id=$1 AND enabled`, item.ID, status, capabilities)
	}
}
