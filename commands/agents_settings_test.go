package commands_test

import "testing"

func TestAgentsSettings(t *testing.T) {
	const instructions = `{"instructions":"Plan\n","version":2,"updatedAt":null,"updatedByUserId":null}`
	const model = `{"level":"smarter","effort":"high"}`
	const speed = `{"ultraFast":false,"available":true}`
	const budget = `{"weeklyBasisPoints":null,"onLimit":"ASK_ADMIN"}`
	runAgentCases(t, []agentCase{
		{"instructions get " + agentID, "GET", "/instructions", "", instructions, ""},
		{"instructions set " + agentID + " --expected-version 0", "PUT", "/instructions", `{"instructions":"Plan\n","expectedVersion":0}`, instructions, "Plan\n"},
		{"instructions history " + agentID, "GET", "/instructions/history", "", `{"nodes":[` + instructions + `],"hasNextPage":false,"endCursor":null}`, ""},
		{"instructions restore " + agentID + " --version 1", "POST", "/instructions/restore", `{"version":1}`, instructions, ""},
		{"model get " + agentID, "GET", "/model", "", model, ""},
		{"model set " + agentID + " --level smarter --effort high", "PATCH", "/model", model, model, ""},
		{"speed get " + agentID, "GET", "/speed", "", speed, ""},
		{"speed set " + agentID + " standard", "PUT", "/speed", `{"ultraFast":false}`, speed, ""},
		{"budget get " + agentID, "GET", "/budget", "", budget, ""},
		{"budget set " + agentID + " --weekly none --on-limit ask-admin", "PUT", "/budget", budget, budget, ""},
	})
}
