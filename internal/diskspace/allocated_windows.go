package diskspace

import "io/fs"

// allocated is a file's size on Windows, where its blocks aren't told.
func allocated(info fs.FileInfo) int64 { return info.Size() }
