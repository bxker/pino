// Package b64 is unpadded base64url, the way keys and tokens are written.
package b64

import (
	"encoding/base64"
	"strings"
)

func Encode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func Decode(s string) []byte {
	s = strings.TrimRight(strings.NewReplacer("+", "-", "/", "_").Replace(s), "=")
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil
	}
	return b
}
