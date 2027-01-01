package config

import "os"

// BasePath is set from the environment at start-up, so it is not known to the
// analysis: both the prefixed and the unprefixed form are served.
var BasePath = os.Getenv("BasePath")
