package qr

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// The hashes are of codes that the QR reader of macOS read back correctly, one for every size and layout.
func TestKnownCodes(t *testing.T) {
	for n, want := range map[int]string{1: "2e7add7dfd32", 26: "c766eb3a7715", 62: "3b5e4fe9421b", 84: "a86eb2f9de74", 106: "3054abc3df26", 122: "050aabe624d9", 152: "ac5dd5547301", 180: "2358701dd44f", 213: "e469f557b7e5"} {
		m, err := Encode(strings.Repeat("aZ9/?=&%", 30)[:n])
		if err != nil {
			t.Fatal(n, err)
		}
		var b strings.Builder
		for _, row := range m {
			for _, on := range row {
				if on {
					b.WriteByte('1')
				} else {
					b.WriteByte('0')
				}
			}
		}
		sum := sha256.Sum256([]byte(b.String()))
		if got := hex.EncodeToString(sum[:6]); got != want {
			t.Errorf("%d: %q,", n, got)
		}
	}
	if _, err := Encode(strings.Repeat("x", 214)); err == nil {
		t.Error("too long must be an error")
	}
}
