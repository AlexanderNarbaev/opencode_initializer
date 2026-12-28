package executor

// Snapshot freezes the input shared by the two arms of a comparison.
func Snapshot(root string) (string, func(), error) {
	return (&LocalExecutor{}).workspace(Request{Root: root})
}
