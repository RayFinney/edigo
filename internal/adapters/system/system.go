// Package system implements the Clock and IDGenerator ports.
package system

import (
	"time"

	"github.com/google/uuid"
)

type Clock struct{}

func (Clock) Now() time.Time { return time.Now().UTC() }

// IDGen yields UUIDv7 strings (time-ordered, index-friendly).
type IDGen struct{}

func (IDGen) NewID() string {
	id, err := uuid.NewV7()
	if err != nil {
		// NewV7 only fails if crypto/rand fails; nothing sensible to do.
		panic(err)
	}
	return id.String()
}
