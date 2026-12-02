package keys

import (
	"slices"
	"strings"
)

// IsMoved reports whether action is a Moved binding's.
func IsMoved(action string) bool { return strings.HasPrefix(action, movedPrefix) }

// IsTick reports whether action is one of the tick kinds.
func IsTick(action string) bool { return slices.Contains(tickKinds(), TickKind(action)) }

// Reserved exposes reserved to black-box tests.
var Reserved = reserved

// ViewOptions exposes viewOptions to black-box tests.
var ViewOptions = viewOptions
