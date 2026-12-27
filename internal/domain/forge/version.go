package forge

import "time"

// Version is a file as it was at one commit.
type Version struct {
	SHA    string
	Branch string
	Main   bool // it is on the default branch
	At     time.Time
	Text   string
}
