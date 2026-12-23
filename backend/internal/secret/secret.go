// Package secret holds a value that must never reach a log, an error or a
// JSON body by accident (D-194): every way to print it says "[redacted]",
// and Reveal is the only way out.
package secret

// Value is a secret string, e.g. a tablet's offline refresh token.
type Value struct{ v string }

// New wraps s.
func New(s string) Value { return Value{v: s} }

// Reveal returns the secret; call it only where it is written to its recipient.
func (s Value) Reveal() string { return s.v }

func (Value) String() string               { return "[redacted]" }
func (Value) GoString() string             { return "[redacted]" }
func (Value) MarshalJSON() ([]byte, error) { return []byte(`"[redacted]"`), nil }
func (Value) MarshalText() ([]byte, error) { return []byte("[redacted]"), nil }
