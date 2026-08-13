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
	for rows.Next() {
		var item Provider
		var kind string
		var owner sql.NullString
		var cipher, nonce []byte
		var timeout int
		if rows.Scan(&item.ID, &item.OrganizationID, &owner, &item.Name, &kind, &item.Endpoint, &cipher, &nonce, &item.Status, &item.PrivacyLevel, &item.Visibility, &item.Capabilities, &timeout, &item.Revision, &item.Enabled) != nil {
			continue
		}
		item.Type = Type(kind)
		item.Timeout = time.Duration(timeout) * time.Second
		if owner.Valid {
			item.OwnerUserID = owner.String
		}
		if len(cipher) > 0 {
			plain, decryptErr := m.Box.Decrypt(cipher, nonce, []byte("provider-api-key:"+item.ID))
			if decryptErr != nil {
				continue
			}
			item.APIKey = string(plain)
		}
		converter, lookupErr := m.Registry.Converter(item.Type)
		if lookupErr != nil {
			continue
		}
		capabilities, testErr := converter.Test(ctx, item)
		status := "healthy"
		if testErr != nil {
			status = "unavailable"
			capabilities = item.Capabilities
		}
		_, _ = m.DB.Exec(ctx, `UPDATE converter_providers SET status=$2,capabilities=$3,last_tested_at=now() WHERE id=$1`, item.ID, status, capabilities)
	}
}
