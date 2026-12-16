package flows

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Sign erzeugt eine Signatur im Format t=<unix>,v1=<hmac-sha256-hex> über "<t>.<body>".
func Sign(secret string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(fmt.Appendf(nil, "%d.", ts))
	mac.Write(body)
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

// Verify prüft eine Signatur zeitkonstant; maxAge=0 schaltet die Altersprüfung ab.
func Verify(secret, header string, body []byte, now time.Time, maxAge time.Duration) bool {
	var ts int64
	var sigs []string
	for part := range strings.SplitSeq(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			ts, _ = strconv.ParseInt(v, 10, 64)
		case "v1":
			sigs = append(sigs, v)
		}
	}
	if ts == 0 || len(sigs) == 0 {
		return false
	}
	age := now.Sub(time.Unix(ts, 0))
	if maxAge > 0 && (age > maxAge || age < -maxAge) {
		return false
	}
	_, expected, _ := strings.Cut(Sign(secret, ts, body), "v1=")
	for _, sig := range sigs {
		if hmac.Equal([]byte(sig), []byte(expected)) {
			return true
		}
	}
	return false
}

// NewToken erzeugt ein zufälliges URL-taugliches Token mit Präfix und seinen SHA-256-Hash zum
// Speichern.
func NewToken(prefix string) (token string, hash []byte, err error) {
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = prefix + base64.RawURLEncoding.EncodeToString(raw)
	return token, HashToken(token), nil
}

// HashToken liefert den gespeicherten Hash eines Tokens.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
