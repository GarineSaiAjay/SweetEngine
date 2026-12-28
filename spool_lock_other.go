//go:build !unix

package sweetengine

// lockDir does nothing here: do not share a spool between processes.
func lockDir(string) (unlock func(), err error) { return func() {}, nil }
