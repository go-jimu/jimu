package rules

// RegionBuilds returns how many times the transaction-region analysis has run in this process.
func RegionBuilds() int64 {
	return regionBuilds.Load()
}
