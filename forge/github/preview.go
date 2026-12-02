package github

import "time"

// PreviewTimeout bounds one preview read. A preview is a glance, so a gh
// invocation that outlives this is reported as a failure rather than left
// pending forever.
const PreviewTimeout = 10 * time.Second
