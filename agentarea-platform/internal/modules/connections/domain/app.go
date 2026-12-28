package domain

import "time"

// AppVersion is one published version of an app the platform serves itself;
// Files is empty in a list.
type AppVersion struct {
	Version     int
	Files       map[string]string
	Note        string
	PublishedBy string
	At          time.Time
	Live        bool
}
