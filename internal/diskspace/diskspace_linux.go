package diskspace

// available is the Mac's; on Linux what statfs says is all there is.
func available(string) uint64 { return 0 }
