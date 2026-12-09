module github.com/go-jimu/critical

go 1.26.0

retract (
	v0.1.0 // Wrong log level.
	[v0.1.0, v0.1.0] // [critical] Loses outbox rows on restart; upgrade now.
)
