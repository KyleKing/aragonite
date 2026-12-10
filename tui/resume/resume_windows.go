package resume

import tea "charm.land/bubbletea/v2"

// Watch does nothing, because Windows has no SIGCONT.
func Watch(*tea.Program) func() { return func() {} }
