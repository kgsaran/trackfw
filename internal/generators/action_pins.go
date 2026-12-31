package generators

import "fmt"

// actionPin is the immutable reference of one GitHub Action: the commit SHA that is
// executed and the release tag that commit corresponds to (ADR-2026-08-28, addendum
// of 2026-12-30).
type actionPin struct {
	SHA string
	Tag string
}

// actionPins is the single source of the action pins emitted by the workflow
// templates. It holds only the actions the templates use.
//
// TestActionPins_RepositoryWorkflowsAreCoupled keeps it equal to the pins in this
// repository's .github/workflows. When a Dependabot PR moves a SHA there, that test
// fails until this table (and the files derived from it) are updated.
var actionPins = map[string]actionPin{
	"actions/checkout": {SHA: "3d3c42e5aac5ba805825da76410c181273ba90b1", Tag: "v7.0.1"},
	"actions/setup-go": {SHA: "d8cbb8045d7f43706b9177cceb36c1f91a6644d5", Tag: "v7.1.0"},
}

// actionRef returns the full `uses:` value for action: "owner/repo@<sha40> # vX.Y.Z".
//
// It panics for an action outside actionPins. The argument is always a literal in a
// template, so this is a programming error, and returning an empty string would write
// a broken workflow into a user's repository without any error.
func actionRef(action string) string {
	pin, ok := actionPins[action]
	if !ok {
		panic(fmt.Sprintf("action %q has no pin in actionPins", action))
	}
	return action + "@" + pin.SHA + " # " + pin.Tag
}
