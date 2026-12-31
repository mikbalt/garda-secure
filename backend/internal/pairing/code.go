// Package pairing is the pair token of D-194: a one-shot code shown as a QR,
// bound by the first scan, approved by its issuer (Setujui), then collected
// by the device that scanned it. Scope site pairs a tablet (D-195).
package pairing

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// alphabet is Crockford base32: no I, L, O or U.
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

const codeLen = 10 // 50 bits

const redacted = "[redacted]"

// ErrInvalid is returned for any malformed input; callers answer one error
// for it, whatever the reason.
var ErrInvalid = errors.New("pairing: invalid input")

// Code is a pair code. Every way to print it says "[redacted]"; Display and
// URL are the only ways out, for the issuer's screen.
type Code struct{ raw string }

// NewCode draws a code from crypto/rand.
func NewCode() Code {
	var b [codeLen]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	for i := range b {
		b[i] = alphabet[b[i]&31] // 256 is a multiple of 32: uniform
	}
	return Code{raw: string(b[:])}
}

// ParseCode normalises a typed or scanned code: case, dashes and spaces are
// ignored, O reads as 0 and I or L as 1.
func ParseCode(s string) (Code, error) {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch r {
		case '-', ' ':
			continue
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		if r > unicode.MaxASCII || !strings.ContainsRune(alphabet, r) || b.Len() >= codeLen {
			return Code{}, ErrInvalid
		}
		b.WriteRune(r)
	}
	if b.Len() != codeLen {
		return Code{}, ErrInvalid
	}
	return Code{raw: b.String()}, nil
}

// Display is the code as the issuer types it: ABCDE-FGHJK.
func (c Code) Display() string { return c.raw[:5] + "-" + c.raw[5:] }

// URL is the QR content: origin is the installation's https://host.
func (c Code) URL(origin string) string {
	return strings.TrimRight(origin, "/") + "/pair/" + c.Display()
}

// Hash is what the database stores.
func (c Code) Hash() []byte {
	h := sha256.Sum256([]byte(c.raw))
	return h[:]
}

func (Code) String() string               { return redacted }
func (Code) GoString() string             { return redacted }
func (Code) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }

// InstallID is the 128 random bits a device makes once per install.
type InstallID struct{ raw [16]byte }

// ParseInstallID reads 32 hex characters.
func ParseInstallID(s string) (InstallID, error) {
	var id InstallID
	if len(s) != 32 {
		return id, ErrInvalid
	}
	if _, err := hex.Decode(id.raw[:], []byte(s)); err != nil {
		return id, ErrInvalid
	}
	return id, nil
}

// Hash is what the database stores.
func (i InstallID) Hash() []byte {
	h := sha256.Sum256(i.raw[:])
	return h[:]
}

func (InstallID) String() string               { return redacted }
func (InstallID) GoString() string             { return redacted }
func (InstallID) MarshalJSON() ([]byte, error) { return []byte(`"` + redacted + `"`), nil }

// MaxLabel is the longest device label, in characters.
const MaxLabel = 60

// ParseLabel checks a device label ("Samsung SM-T220"): 1 to 60 printable
// characters, no control or bidi-override characters. It is shown escaped.
func ParseLabel(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxLabel {
		return "", ErrInvalid
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return "", ErrInvalid
		}
	}
	return s, nil
}
