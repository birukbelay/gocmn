package version

var (
	// Version is the build version (e.g. git tag or "dev")
	Version = "latest"
	// BuildTime is the timestamp when the binary was built
	BuildTime = "unknown"
	// CommitSHA is the Git commit hash of the build
	CommitSHA = "unknown"
)
