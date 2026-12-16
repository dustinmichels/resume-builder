//go:build desktop && testing

package main

// `mise run install:testing` builds with -tags testing, so "Resume Testing"
// runs beside an installed Resume Builder instead of handing off to it.
func init() { appID += ".testing" }
