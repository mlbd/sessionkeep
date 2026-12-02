//go:build !windows

package cli

import "time"

// eventNow is the time a hook event is recorded with. Outside Windows, time.Now reads a clock
// fine enough that hooks run one after another never share a time.
func eventNow() time.Time { return time.Now() }
