package obs

import (
	"crypto/rand"
	"encoding/hex"
)

// requestIDBytes is 16 bytes → 32 hex characters, matching a trace ID's width so
// the two read consistently side by side in logs.
const requestIDBytes = 16

// NewRequestID returns a random hex request identifier.
//
// crypto/rand rather than math/rand: not for secrecy, but because two processes
// starting in the same second must not generate the same sequence. math/rand's
// global source is deterministically seeded unless explicitly seeded otherwise,
// and colliding request IDs across replicas make log correlation silently wrong —
// the worst kind of wrong, since nothing looks broken.
//
// rand.Read from crypto/rand cannot fail on any supported platform; it panics
// internally if the OS entropy source is unavailable, which is unrecoverable
// anyway. So there is no error to return and no fallback worth writing.
func NewRequestID() string {
	b := make([]byte, requestIDBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
