// Package agents holds the default agents that ship inside the pipespec
// binary. `pipespec hub` connects them to a project.
package agents

import "embed"

// FS has one folder per default agent.
//
//go:embed proposer implementer verifier reviewer
var FS embed.FS

// Agent is a default agent in the catalog.
type Agent struct {
	Name        string
	Description string
}

// Catalog lists the default agents in the order they usually run.
var Catalog = []Agent{
	{"proposer", "Turns a ticket into an OpenSpec change: proposal, tasks, spec deltas"},
	{"implementer", "Writes the code for an OpenSpec change, a test for every scenario"},
	{"verifier", "Checks the code against every scenario of the change, runs the tests"},
	{"reviewer", "Reviews the diff against the team checklist"},
}
