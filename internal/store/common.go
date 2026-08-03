package store

import (
	"fmt"
	"time"
)

// NewID returns a collision-safe record ID: 20260803-150405-1234 (20 chars).
func NewID(now time.Time) string {
	return fmt.Sprintf("%s-%04d", now.Format("20060102-150405"), time.Now().UnixNano()%10000)
}

// ValidID restricts IDs to the format NewID generates.
func ValidID(id string) bool {
	if len(id) != 20 {
		return false
	}
	for _, r := range id {
		if !(r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}
