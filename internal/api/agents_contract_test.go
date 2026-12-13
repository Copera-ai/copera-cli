// Regenerate from the CLI repo root with SNAPSHOT set to apps/mcp/src/api-client/openapi.snapshot.json in the monorepo:
// jq --arg tag 'Public API Agent Setup' '{openapi,info,security,components:{securitySchemes:{bearerAuth:.components.securitySchemes.bearerAuth}},tags:[.tags[]|select(.name==$tag)],paths:(.paths|map_values(map_values(select(.tags|index($tag)))|select(length>0)))}' "$SNAPSHOT" > testdata/agents.openapi.json
package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgentsOpenAPIContract(t *testing.T) {
	data, err := os.ReadFile("../../testdata/agents.openapi.json")
	require.NoError(t, err)
	var snapshot struct {
		Paths map[string]map[string]designContractOperation
	}
	require.NoError(t, json.Unmarshal(data, &snapshot))

	const install, item = "aaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbb"
	params := strings.NewReplacer(
		"{installId}", install, "{id}", item, "{sourceId}", item, "{n}", "1",
		"{area}", item, "{channelId}", item, "{computeChannelId}", item, "{connectionId}", item,
	)
	// Key unexposed operations by "METHOD /path/{parameter}" with a reason.
	notExposed := map[string]string{}
	operations := map[string]designContractOperation{}
	for path, methods := range snapshot.Paths {
		for method, op := range methods {
			route := strings.ToUpper(method) + " " + path
			if reason, ok := notExposed[route]; ok {
				assert.NotEmpty(t, reason, "give a reason for excluding %s", route)
				continue
			}
			key := params.Replace(route)
			require.NotContains(t, operations, key, "duplicate route %s", route)
			operations[key] = op
		}
	}

	// Exercise each agent method with its actual input and output types. A new
	// method must match an operation even if the fixture hasn't been refreshed.
	for method := range reflect.TypeFor[*Client]().Methods() {
		if !strings.Contains(method.Name, "Agent") {
			continue
		}
		t.Run(method.Name, func(t *testing.T) {
			client := New("https://api.example", "tok_test_fake", time.Second)
			args := []reflect.Value{reflect.ValueOf(client), reflect.ValueOf(t.Context())}
			var input reflect.Type
			for i := 2; i < method.Type.NumIn(); i++ {
				arg := method.Type.In(i)
				switch arg.Kind() {
				case reflect.String:
					value := install
					if i > 2 {
						value = item
					}
					if method.Name == "AgentBrainItems" && i == 3 {
						value = "SKILLS"
					}
					args = append(args, reflect.ValueOf(value))
				case reflect.Bool:
					args = append(args, reflect.ValueOf(true))
				case reflect.Int:
					args = append(args, reflect.ValueOf(1))
				case reflect.Struct:
					input = arg
					args = append(args, reflect.Zero(arg))
				default:
					t.Fatalf("unhandled argument %s", arg)
				}
			}
			var route string
			var body map[string]json.RawMessage
			client.httpClient.Transport = designContractTransport(func(r *http.Request) (*http.Response, error) {
				require.Empty(t, route, "unexpected second request")
				route = r.Method + " " + r.URL.Path
				if method.Name == "AgentBrainItems" {
					assert.Equal(t, "SKILLS", r.URL.Query().Get("part"))
				}
				if r.Body != nil {
					defer r.Body.Close()
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
			})
			result := method.Func.Call(args)
			require.Nil(t, result[1].Interface())
			op, ok := operations[route]
			require.True(t, ok, "missing or duplicate operation %s", route)
			delete(operations, route)

			status := "200"
			if method.Name == "RunAgentRoutine" {
				status = "202"
			}
			response := op.Responses[status].Content["application/json"].Schema
			assertDesignContractFields(t, response, method.Type.Out(0), "response")
			request := op.RequestBody.Content["application/json"].Schema
			if input == nil {
				assert.Nil(t, request)
				assert.Nil(t, body)
			} else {
				require.NotNil(t, request)
				require.NotNil(t, body)
				assertDesignContractFields(t, request, input, "request")
				assertAgentRequired(t, request, input, body, "request")
			}
			assertAgentEnums(t, method.Name, request, op)
		})
	}

	for route := range operations {
		t.Errorf("operation not exposed by the CLI: %s", route)
	}
}

// Check the zero-value wire keys so omitempty can't hide a required field.
// For optional nested objects, check the keys when the object is present.
func assertAgentRequired(t *testing.T, schema *designContractSchema, model reflect.Type, body map[string]json.RawMessage, path string) {
	t.Helper()
	for name := range body {
		assert.NotNil(t, schema.field(name), "%s.%s is not allowed", path, name)
	}
	for _, name := range schema.Required {
		assert.Contains(t, body, name, "%s.%s is required", path, name)
	}
	for _, f := range reflect.VisibleFields(model) {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		child := schema.field(name)
		if child == nil {
			continue
		}
		typ := f.Type
		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ.Kind() == reflect.Slice && child.Items != nil {
			typ, child = typ.Elem(), child.Items
		}
		if typ.Kind() != reflect.Struct {
			continue
		}
		if len(child.AnyOf) > 0 {
			assertAgentVariants(t, child, typ, path+"."+name)
			continue
		}
		data, err := json.Marshal(reflect.Zero(typ).Interface())
		require.NoError(t, err)
		var fields map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(data, &fields))
		assertAgentRequired(t, child, typ, fields, path+"."+name)
	}
}

// Each anyOf variant has its own required fields, e.g. a user or a team.
func assertAgentVariants(t *testing.T, schema *designContractSchema, model reflect.Type, path string) {
	t.Helper()
	user := AgentParticipant{UserID: "user"}
	team := AgentParticipant{TeamID: "team"}
	var data []byte
	var err error
	switch model {
	case reflect.TypeFor[AgentParticipant]():
		data, err = json.Marshal([]AgentParticipant{user, team})
	case reflect.TypeFor[AgentAssignment]():
		data, err = json.Marshal([]AgentAssignment{{user, "ADMIN"}, {team, "MEMBER"}})
	case reflect.TypeFor[AgentKnowledgeItem]():
		data, err = json.Marshal([]AgentKnowledgeItem{
			{Kind: "fact", Key: "a", Title: "title", Text: "fact", Pinned: new(true)},
			{Kind: "text", Key: "b", Title: "title", Text: "text"},
			{Kind: "doc", Key: "c", DocumentID: "doc"},
			{Kind: "drive_file", Key: "d", Title: "title", DriveContentID: "file"},
			{Kind: "board", Key: "e", Title: "title", BoardID: "board", TableIDs: []string{"table"}, ViewID: "view"},
			{Kind: "url", Key: "f", Title: "title", URL: "https://example.org"},
		})
	default:
		t.Fatalf("missing examples for %s", model)
	}
	require.NoError(t, err)
	var examples []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &examples))
	for _, fields := range examples {
		var kind string
		if fields["kind"] != nil {
			require.NoError(t, json.Unmarshal(fields["kind"], &kind))
		}
		var variant *designContractSchema
		for _, choice := range schema.AnyOf {
			if (kind != "" && choice.field("kind") != nil && choice.field("kind").allows(kind)) ||
				(fields["userId"] != nil && choice.field("userId") != nil) ||
				(fields["teamId"] != nil && choice.field("teamId") != nil) {
				variant = choice
				break
			}
		}
		require.NotNil(t, variant, "%s has no variant for %s", path, fields)
		assertAgentRequired(t, variant, model, fields, path+"[]")
	}
}

func assertAgentEnums(t *testing.T, method string, request *designContractSchema, op designContractOperation) {
	t.Helper()
	check := func(field *designContractSchema, values string) {
		t.Helper()
		require.NotNil(t, field)
		for _, value := range strings.Fields(values) {
			assert.True(t, field.allows(value), "missing enum value %q", value)
		}
	}
	switch method {
	case "CreateAgent", "UpdateAgent":
		if method == "CreateAgent" {
			check(request.field("audience"), "PERSONAL PUBLIC")
		}
		avatar := request.field("avatar")
		require.NotNil(t, avatar)
		check(avatar.field("family"), "visor screen lens dome")
		check(avatar.field("color"), "lilac peach mint sky sun rose aqua orchid amber lime periwinkle coral")
	case "AgentBrainItems":
		var part *designContractSchema
		for _, param := range op.Parameters {
			if param.In == "query" && param.Name == "part" {
				part = param.Schema
			}
		}
		check(part, "LONG SKILLS PERSONALITY")
	case "SetAgentModel":
		check(request.field("level"), "auto faster smarter")
		check(request.field("effort"), "auto low medium high")
	case "SetAgentBudget":
		check(request.field("onLimit"), "PAUSE_AND_TELL ASK_ADMIN")
	case "SetAgentMembers":
		for _, role := range request.field("roles").Items.AnyOf {
			check(role.field("role"), "ADMIN MEMBER")
		}
	case "AddAgentKnowledge", "UpdateAgentKnowledge":
		check(request.field("audience"), "team customers")
	case "CreateAgentRoutine", "UpdateAgentRoutine":
		check(request.field("scheduleKind"), "manual daily weekly interval rrule working_hours")
		check(request.field("trigger").field("kind"), "schedule event run_at manual")
		check(request.field("delivery").field("kind"), "owner channel none")
		check(request.field("watch").field("kind"), "board_view row doc inbox url agent_matters")
		if method == "UpdateAgentRoutine" {
			check(request.field("status"), "active paused")
		}
	}
}
