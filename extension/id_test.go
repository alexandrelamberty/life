package extension

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

// chromiumID is the extension ID Chromium derives from a manifest key: the
// first 16 bytes of the key's SHA-256, each hex digit as a letter a–p.
func chromiumID(t *testing.T, key string) string {
	der, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(der)
	h := hex.EncodeToString(sum[:16])
	out := make([]byte, len(h))
	for i := range h {
		v := h[i] - '0'
		if h[i] >= 'a' {
			v = h[i] - 'a' + 10
		}
		out[i] = 'a' + v
	}
	return string(out)
}
