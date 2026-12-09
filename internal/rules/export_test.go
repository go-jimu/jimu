package rules

// SelectIn is Select over a given registry.
var SelectIn = selectIn

// RegionBuilds returns how many times the transaction-region analysis has run in this process.
func RegionBuilds() int64 {
	return regionBuilds.Load()
}
