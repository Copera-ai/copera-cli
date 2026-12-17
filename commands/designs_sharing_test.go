package commands_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const designShareParticipant = "cccccccccccccccccccccccc"
const designShareAccess = `{"id":"` + artID + `","ownerId":"owner","myRole":"owner","canManageAccess":true,"generalAccess":{"access":"restricted","role":null},"participants":[],"public":{"enabled":false},"accessRevision":1}`

func TestDesignsSharingCommands(t *testing.T) {
	for _, tc := range []struct {
		name, method, suffix, body string
		args                       []string
	}{
		{"access", "GET", "/access", "", []string{"access", artID}},
		{"add", "POST", "/participants", `{"participantIds":["` + designShareParticipant + `"],"role":"viewer"}`, []string{"participants", "add", artID, "--participant", designShareParticipant, "--role", "viewer"}},
		{"set role", "PATCH", "/participant/" + designShareParticipant, `{"role":"editor"}`, []string{"participants", "set-role", artID, designShareParticipant, "--role", "editor"}},
		{"remove", "DELETE", "/participant/" + designShareParticipant, "", []string{"participants", "remove", artID, designShareParticipant, "--force"}},
		{"general", "PUT", "/general-access", `{"access":"workspace","role":"editor"}`, []string{"general-access", artID, "--access", "workspace", "--role", "editor"}},
		{"general without role", "PUT", "/general-access", `{"access":"workspace","removeParticipants":true}`, []string{"general-access", artID, "--access", "workspace", "--remove-participants"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := testutil.NewMockServer(t, testutil.MockRoutes{tc.method + " /artifacts/" + artID + tc.suffix: func(w http.ResponseWriter, r *http.Request) {
				if tc.body != "" {
					var body json.RawMessage
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.JSONEq(t, tc.body, string(body))
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, designShareAccess)
			}}.Handler())
			setupHome(t, srv.URL)
			result := testutil.RunCommand(t, append([]string{"designs"}, append(tc.args, "--json")...), "")
			require.Equal(t, 0, result.ExitCode, result.Stderr)
			assert.Contains(t, result.Stdout, artID)
		})
	}
}

func TestDesignsSharingWorkspaceRole(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{"GET /artifacts/" + artID + "/access": func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"generalAccess":{"access":"workspace","role":"editor"}}`)
	}}.Handler())
	setupHome(t, srv.URL)
	result := testutil.RunCommand(t, []string{"designs", "access", artID, "--output", "plain"}, "")
	require.Equal(t, 0, result.ExitCode, result.Stderr)
	assert.Contains(t, result.Stdout, "Workspace role: editor")
}

func TestDesignsSharingConfirmAndErrors(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{"GET /artifacts/" + artID + "/access": func(w http.ResponseWriter, r *http.Request) {
		testutil.RespondError(w, 403, "FORBIDDEN", "cannot manage access")
	}}.Handler())
	setupHome(t, srv.URL)
	for _, args := range [][]string{{"participants", "remove", artID, designShareParticipant}, {"unpublish", artID}} {
		result := testutil.RunCommand(t, append([]string{"designs", "--no-input"}, args...), "")
		assert.Equal(t, 2, result.ExitCode, result.Stderr)
	}
	result := testutil.RunCommand(t, []string{"designs", "access", artID, "--json"}, "")
	assert.Equal(t, 4, result.ExitCode)
	assert.NotContains(t, result.Stderr, "Drive access")
	result = testutil.RunCommand(t, []string{"designs", "participants", "add", artID, "--participant", designShareParticipant, "--role", "admin"}, "")
	assert.Equal(t, 2, result.ExitCode)
	result = testutil.RunCommand(t, []string{"designs", "general-access", artID, "--access", "workspace", "--role", "admin"}, "")
	assert.Equal(t, 2, result.ExitCode)
	assert.Contains(t, result.Stderr, "--role must be viewer or editor")
	result = testutil.RunCommand(t, []string{"designs", "general-access", artID, "--access", "restricted", "--role", "editor"}, "")
	assert.Equal(t, 2, result.ExitCode)
	assert.Contains(t, result.Stderr, "--role requires --access workspace")
}

func TestDesignsPublicationCommands(t *testing.T) {
	for _, tc := range []struct {
		name                                string
		existing, active, displayable, race bool
	}{
		{"new", false, false, true, false}, {"already published", true, false, true, false}, {"active request", false, true, true, false}, {"hidden link", true, false, false, false}, {"publish race completed", false, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			published := tc.existing
			posts, links, followed := 0, 0, 0
			const requestID = "dddddddddddddddddddddddd"
			srv := testutil.NewMockServer(t, testutil.MockRoutes{
				"GET /artifacts/" + artID: func(w http.ResponseWriter, r *http.Request) {
					testutil.RespondJSON(w, 200, api.Artifact{ID: artID, CurrentVersion: api.ArtifactVersion{ID: verID, Version: 4}})
				},
				"GET /artifacts/" + artID + "/publish-preview": func(w http.ResponseWriter, r *http.Request) {
					assert.Equal(t, verID, r.URL.Query().Get("versionId"))
					fmt.Fprintf(w, `{"artifactId":%q,"versionId":%q,"version":4,"expectedPublishRevision":2,"reviewDigest":"review","snapshotDigest":"snapshot","buildDigest":"build","outputDigest":"output","publishable":true,"blockers":[],"findings":[{"code":"review-code","path":"index.html","blocking":false}],"reviewSources":[]}`, artID, verID)
				},
				"GET /artifacts/" + artID + "/publication": func(w http.ResponseWriter, r *http.Request) {
					active := ""
					if tc.active && !published {
						active = `,"activeRequest":{"id":"` + requestID + `","state":"building"}`
					}
					current := ""
					if published {
						current = `,"currentPublication":{"id":"publication","versionId":"` + verID + `","version":4}`
					}
					fmt.Fprintf(w, `{"artifactId":%q,"published":%t,"publishRevision":2,"draftHasChanges":false,"publicLink":{"active":%t,"displayable":%t,"url":null}%s%s}`, artID, published, tc.existing, tc.displayable, active, current)
				},
				"POST /artifacts/" + artID + "/publish": func(w http.ResponseWriter, r *http.Request) {
					posts++
					if tc.race {
						published = true
						w.WriteHeader(http.StatusConflict)
						fmt.Fprint(w, `{"code":"INVALID_STATE","reason":"publish_in_progress","requestId":"`+requestID+`","message":"already publishing"}`)
						return
					}
					var body struct {
						VersionID, ReviewDigest, SnapshotDigest, BuildDigest, OutputDigest, IdempotencyKey string
						AuthorityConfirmed, PrivacyConfirmed                                               bool
						ExpectedPublishRevision                                                            int
					}
					require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.True(t, body.AuthorityConfirmed)
					assert.True(t, body.PrivacyConfirmed)
					assert.Equal(t, "review", body.ReviewDigest)
					assert.NotEmpty(t, body.IdempotencyKey)
					fmt.Fprintf(w, `{"id":%q,"artifactId":%q,"versionId":%q,"state":"queued"}`, requestID, artID, verID)
				},
				"GET /artifacts/" + artID + "/publish-requests/" + requestID: func(w http.ResponseWriter, r *http.Request) {
					followed++
					published = true
					fmt.Fprintf(w, `{"id":%q,"artifactId":%q,"versionId":%q,"state":"published"}`, requestID, artID, verID)
				},
				"POST /artifacts/" + artID + "/public-link": func(w http.ResponseWriter, r *http.Request) {
					links++
					fmt.Fprint(w, `{"active":true,"displayable":true,"url":"https://public.copera.ai/design"}`)
				},
			}.Handler())
			setupHome(t, srv.URL)
			result := testutil.RunCommand(t, []string{"designs", "publish", artID, "--yes", "--json"}, "")
			require.Equal(t, 0, result.ExitCode, result.Stderr)
			assert.Contains(t, result.Stderr, "review-code")
			assert.Contains(t, result.Stderr, "authority")
			assert.Contains(t, result.Stderr, "privacy")
			if tc.existing {
				assert.Zero(t, posts)
				assert.Zero(t, links)
			} else {
				assert.Equal(t, 1, links)
				if tc.race {
					assert.Zero(t, followed)
				} else {
					assert.Equal(t, 1, followed)
				}
				if tc.active {
					assert.Zero(t, posts)
				} else {
					assert.Equal(t, 1, posts)
				}
			}
			if !tc.displayable {
				assert.Contains(t, result.Stdout, `"displayable": false`)
			} else if !tc.existing {
				assert.Contains(t, result.Stdout, "https://public.copera.ai/design")
			}
		})
	}
}

func TestDesignsPublishRequiresConsent(t *testing.T) {
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"GET /artifacts/" + artID: func(w http.ResponseWriter, r *http.Request) {
			testutil.RespondJSON(w, 200, api.Artifact{ID: artID, CurrentVersion: api.ArtifactVersion{ID: verID, Version: 4}})
		},
		"GET /artifacts/" + artID + "/publish-preview": func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"artifactId":%q,"versionId":%q,"publishable":true,"findings":[],"reviewSources":[]}`, artID, verID)
		},
	}.Handler())
	setupHome(t, srv.URL)
	result := testutil.RunCommand(t, []string{"designs", "publish", artID, "--json"}, "")
	assert.Equal(t, 2, result.ExitCode)
	assert.Contains(t, result.Stderr, "--yes")
}

func TestDesignsPagesRenameAdvancesLinkedFolder(t *testing.T) {
	dir := designPublishFolder(t)
	// The file base is still the remote head even if its cached revision is old.
	statePath := filepath.Join(dir, ".copera/design.json")
	staleState, err := os.ReadFile(statePath)
	require.NoError(t, err)
	require.Contains(t, string(staleState), `"headRevision":4`)
	require.NoError(t, os.WriteFile(statePath, []byte(strings.Replace(string(staleState), `"headRevision":4`, `"headRevision":3`, 1)), 0600))
	t.Chdir(dir)
	const next = "eeeeeeeeeeeeeeeeeeeeeeee"
	version := api.ArtifactVersion{ID: verID, Version: 4, AuthoringManifest: api.ArtifactManifest{DefaultPageID: "home", Pages: []api.ArtifactManifestPage{{ID: "home", Title: "Old", Surface: "page", Entrypoint: designEntrypoint}}}}
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"GET /artifacts/" + artID: func(w http.ResponseWriter, r *http.Request) {
			testutil.RespondJSON(w, 200, api.Artifact{ID: artID, HeadRevision: 4, CurrentVersion: version})
		},
		"PATCH /artifacts/" + artID + "/pages": func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				BaseVersionID        string
				ExpectedHeadRevision int
				Pages                []struct {
					PageID string
					Title  string
				}
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, verID, body.BaseVersionID)
			assert.Equal(t, 4, body.ExpectedHeadRevision)
			require.Len(t, body.Pages, 1)
			assert.Equal(t, "New name", body.Pages[0].Title)
			testutil.RespondJSON(w, 201, api.ArtifactPushResult{ArtifactID: artID, HeadRevision: 5, Outcome: "created", Version: api.ArtifactVersion{ID: next, Version: 5}})
		},
		"GET /artifacts/" + artID + "/versions/" + next: func(w http.ResponseWriter, r *http.Request) {
			version.ID = next
			version.Version = 5
			version.AuthoringManifest.Pages[0].Title = "New name"
			testutil.RespondJSON(w, 200, version)
		},
	}.Handler())
	setupHome(t, srv.URL)
	list := testutil.RunCommand(t, []string{"designs", "pages", "list", "--output", "plain"}, "")
	require.Equal(t, 0, list.ExitCode, list.Stderr)
	for _, v := range []string{"home", "Old", "page", designEntrypoint, "default"} {
		assert.Contains(t, list.Stdout, v)
	}
	renamed := testutil.RunCommand(t, []string{"designs", "pages", "rename", "--page", "home=New name", "--json"}, "")
	require.Equal(t, 0, renamed.ExitCode, renamed.Stderr)
	state, err := os.ReadFile(filepath.Join(dir, ".copera/design.json"))
	require.NoError(t, err)
	assert.Contains(t, string(state), next)
	assert.Contains(t, string(state), "New name")
	var saved struct {
		Files         map[string]string
		BaseVersionID string
		HeadRevision  int
	}
	require.NoError(t, json.Unmarshal(state, &saved))
	assert.Equal(t, next, saved.BaseVersionID)
	assert.Equal(t, 5, saved.HeadRevision)
	assert.Equal(t, digestOf("old"), saved.Files[designEntrypoint])
	assert.NotContains(t, strings.ToLower(renamed.Stdout), "stale_head")
}

func TestDesignsForcePushKeepsHeadPageNames(t *testing.T) {
	dir := designPublishFolder(t)
	head := api.ArtifactVersion{ID: ver2ID, Version: 5, Files: []api.ArtifactFileRef{{Path: designEntrypoint, MediaType: "text/javascript", ContentDigest: digestOf("old")}}, AuthoringManifest: api.ArtifactManifest{SchemaVersion: 1, DefaultPageID: "renamed", Pages: []api.ArtifactManifestPage{{ID: "renamed", Title: "Remote title", Surface: "page", Entrypoint: designEntrypoint}}}}
	srv := testutil.NewMockServer(t, testutil.MockRoutes{
		"GET /artifacts/" + artID: func(w http.ResponseWriter, r *http.Request) {
			testutil.RespondJSON(w, 200, api.Artifact{ID: artID, HeadRevision: 5, CurrentVersion: head})
		},
		"POST /artifacts/" + artID + "/versions": func(w http.ResponseWriter, r *http.Request) {
			var body api.ArtifactPushInput
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.NotNil(t, body.AuthoringManifest)
			assert.Equal(t, "renamed", body.AuthoringManifest.DefaultPageID)
			assert.Equal(t, head.AuthoringManifest.Pages, body.AuthoringManifest.Pages)
			assert.Equal(t, ver2ID, body.BaseVersionID)
			head.ID = "ffffffffffffffffffffffff"
			head.Version = 6
			testutil.RespondJSON(w, 201, api.ArtifactPushResult{ArtifactID: artID, Outcome: "created", HeadRevision: 6, Version: head})
		},
	}.Handler())
	setupHome(t, srv.URL)
	result := testutil.RunCommand(t, []string{"designs", "push", dir, "--force", "--no-check", "-m", "Keep page names", "--json"}, "")
	require.Equal(t, 0, result.ExitCode, result.Stderr)
}

func TestDesignsPublicationReadAndUnpublish(t *testing.T) {
	for _, name := range []string{"publication", "unpublish"} {
		t.Run(name, func(t *testing.T) {
			method := "GET"
			suffix := "publication"
			args := []string{"designs", name, artID, "--output", "plain"}
			if name == "unpublish" {
				method = "POST"
				suffix = "unpublish"
				args = append(args, "--force")
			}
			srv := testutil.NewMockServer(t, testutil.MockRoutes{method + " /artifacts/" + artID + "/" + suffix: func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, int64(0), r.ContentLength)
				fmt.Fprint(w, `{"published":false,"publishRevision":3,"publicLink":{"active":false,"displayable":false,"url":null}}`)
			}}.Handler())
			setupHome(t, srv.URL)
			result := testutil.RunCommand(t, args, "")
			require.Equal(t, 0, result.ExitCode, result.Stderr)
			assert.Contains(t, result.Stdout, "Published: false")
		})
	}
}

func TestDesignsPublishRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, code      string
		blocked, failed bool
	}{
		{name: "blocked preview", blocked: true}, {name: "stale review", code: "ARTIFACT_PUBLISH_REVIEW_STALE"}, {name: "failed publication", failed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes, links := 0, 0
			srv := testutil.NewMockServer(t, testutil.MockRoutes{
				"GET /artifacts/" + artID: func(w http.ResponseWriter, r *http.Request) {
					testutil.RespondJSON(w, 200, api.Artifact{ID: artID, CurrentVersion: api.ArtifactVersion{ID: verID, Version: 4}})
				},
				"GET /artifacts/" + artID + "/publish-preview": func(w http.ResponseWriter, r *http.Request) {
					fmt.Fprintf(w, `{"artifactId":%q,"versionId":%q,"publishable":%t,"blockers":["sensitive"],"findings":[],"reviewSources":[]}`, artID, verID, !tc.blocked)
				},
				"GET /artifacts/" + artID + "/publication": func(w http.ResponseWriter, r *http.Request) {
					fmt.Fprint(w, `{"published":false,"publicLink":{"active":false}}`)
				},
				"POST /artifacts/" + artID + "/publish": func(w http.ResponseWriter, r *http.Request) {
					writes++
					if tc.code != "" {
						testutil.RespondError(w, 409, tc.code, "review changed")
						return
					}
					fmt.Fprint(w, `{"id":"request","state":"queued"}`)
				},
				"GET /artifacts/" + artID + "/publish-requests/request": func(w http.ResponseWriter, r *http.Request) {
					fmt.Fprint(w, `{"id":"request","state":"failed","failureCode":"build_failed"}`)
				},
				"POST /artifacts/" + artID + "/public-link": func(w http.ResponseWriter, r *http.Request) { links++; fmt.Fprint(w, `{}`) },
			}.Handler())
			setupHome(t, srv.URL)
			result := testutil.RunCommand(t, []string{"designs", "publish", artID, "--yes", "--json"}, "")
			assert.Equal(t, 5, result.ExitCode, result.Stderr)
			assert.Zero(t, links)
			if tc.blocked {
				assert.Zero(t, writes)
			} else {
				assert.Equal(t, 1, writes)
				assert.Contains(t, result.Stderr, "Preview again and ask again")
			}
		})
	}
}
