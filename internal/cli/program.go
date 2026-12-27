package cli

import "os"

// Program is the homelab program a part of it starts for a command of its own: this one, but in the Mac app, whose
// background part runs inside the app's main program (app/onerow.go) and starts the homelab that ships beside it.
var Program = os.Executable
