// Package user holds the User aggregate and password hashing.
package user

import (
	"regexp"
	"strings"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
)

var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

type User struct {
	ID    string
	Email string // normalized lowercase
	Name  string
	// PasswordHash is a PHC-encoded argon2id string. Never expose via API
	// or logs.
	PasswordHash string
	IsAdmin      bool
	DisabledAt   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func NormalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (u *User) Validate() error {
	v := &domain.ValidationError{}
	if !emailPattern.MatchString(u.Email) || u.Email != NormalizeEmail(u.Email) {
		v.Add("email", "must be a valid, lowercase email address")
	}
	if strings.TrimSpace(u.Name) == "" || len(u.Name) > 200 {
		v.Add("name", "must be 1-200 characters")
	}
	if v.Empty() {
		return nil
	}
	return v
}

func (u *User) Disabled() bool { return u.DisabledAt != nil }
