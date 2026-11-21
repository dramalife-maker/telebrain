// Package taipei fixes the time zone of the program to Taiwan standard time (UTC+8, no daylight saving).
package taipei

import "time"

// Name is the IANA name of the zone, as the settings and the console call it.
const Name = "Asia/Taipei"

const offsetSeconds = 8 * 60 * 60

// Location is Taiwan standard time.
var Location = time.FixedZone("CST", offsetSeconds)

// Now returns the current time in Taiwan standard time.
func Now() time.Time { return time.Now().In(Location) }

// In converts an instant to Taiwan standard time.
func In(instant time.Time) time.Time { return instant.In(Location) }
