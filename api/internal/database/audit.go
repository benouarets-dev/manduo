package database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// AuditVerification beschreibt das Ergebnis der kryptografischen Kettenprüfung.
type AuditVerification struct {
	Valid    bool   `json:"valid"`
	Count    int    `json:"count"`
	HeadHash string `json:"headHash"`
}

// VerifyAuditChain prüft Sequenz, Vorgänger-Hash und SHA-256 jedes Audit-Eintrags des Mandanten.
func VerifyAuditChain(ctx context.Context, tx pgx.Tx, a Actor) (AuditVerification, error) {
	rows, err := tx.Query(ctx, `
SELECT seq, actor_user_id, action, object_type, object_id, created_at, prev_hash, event_hash
FROM audit_events
WHERE tenant_id = $1
ORDER BY seq ASC`, a.TenantID)
	if err != nil {
		return AuditVerification{}, err
	}
	defer rows.Close()

	expectedPrev := make([]byte, sha256.Size)
	var expectedSeq int64
	var head []byte

	for rows.Next() {
		var (
			seq        int64
			actorUser  uuid.NullUUID
			action     string
			objectType string
			objectID   uuid.UUID
			createdAt  time.Time
			prevHash   []byte
			eventHash  []byte
		)
		if err := rows.Scan(&seq, &actorUser, &action, &objectType, &objectID, &createdAt, &prevHash, &eventHash); err != nil {
			return AuditVerification{}, err
		}
		expectedSeq++
		if seq != expectedSeq || !bytes.Equal(prevHash, expectedPrev) {
			return AuditVerification{Valid: false, Count: int(expectedSeq)}, nil
		}
		actorStr := ""
		if actorUser.Valid {
			actorStr = actorUser.UUID.String()
		}
		// Muss exakt dem PostgreSQL-Format YYYY-MM-DD"T"HH24:MI:SS.US"Z" entsprechen.
		ts := createdAt.UTC().Format("2006-01-02T15:04:05.000000Z")
		payload := fmt.Sprintf("%d|%s|%s|%s|%s|%s|%s",
			seq, a.TenantID.String(), actorStr, action, objectType, objectID.String(), ts)
		sum := sha256.New()
		sum.Write(prevHash)
		sum.Write([]byte(payload))
		expected := sum.Sum(nil)
		if !bytes.Equal(eventHash, expected) {
			return AuditVerification{Valid: false, Count: int(expectedSeq)}, nil
		}
		expectedPrev = eventHash
		head = eventHash
	}
	if err := rows.Err(); err != nil {
		return AuditVerification{}, err
	}
	return AuditVerification{
		Valid:    true,
		Count:    int(expectedSeq),
		HeadHash: hex.EncodeToString(head),
	}, nil
}
