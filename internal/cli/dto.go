package cli

// RootRequest carries what the composition root resolved for the root command.
type RootRequest struct {
	Version       string
	HomeDirectory string
}
