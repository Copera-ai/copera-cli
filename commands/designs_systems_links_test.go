package commands_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/copera/copera-cli/internal/api"
	"github.com/copera/copera-cli/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLinkedDesignSystems(t *testing.T) {
	const (
		system   = "dddddddddddddddddddddddd"
		one      = "111111111111111111111111"
		two      = "222222222222222222222222"
		after    = "333333333333333333333333"
		file     = "index.html"
		extra    = "shared/components/new.css"
		base     = "header\nbody\nfooter\n"
		revised  = "header\nbody\nnew footer\n"
		edited   = "override\nbody\nfooter\n"
		conflict = "header\nbody\nother footer\n"
		merged   = "override\nbody\nnew footer\n"
	)
	var revision, forks, pushes atomic.Int32
	var firstKey atomic.Value
	var localConflict, oversized, unsupported, badContent, stale, denied atomic.Bool
	revision.Store(1)
	localConflict.Store(true)
	stale.Store(true)
	artifact := func(id, version, text string) api.Artifact {
		a := designPullFixture(file, text, 1)
		a.ID = id
		a.CurrentVersion.ArtifactID = id
		a.CurrentDraftVersionID = version
		a.CurrentVersion.ID = version
		a.CanEdit = true
		a.CurrentVersion.AuthoringManifest.SchemaVersion = 1
		a.CurrentVersion.AuthoringManifest.Assets = []api.ArtifactAsset{{ID: id, Path: "assets/logo.png", ContentDigest: digestOf("png"), MediaType: "image/png", Usage: "image"}}
		if version == ver2ID || version == after {
			a.CurrentVersion.Files = append(a.CurrentVersion.Files, api.ArtifactFileRef{Path: extra, MediaType: "text/css", ContentDigest: digestOf("a{}"), UTF8Bytes: 3})
		}
		if version == ver2ID && oversized.Load() {
			a.CurrentVersion.Files[0].UTF8Bytes = 1<<20 + 1
		}
		if version == ver2ID && unsupported.Load() {
			a.CurrentVersion.AuthoringManifest.DefaultPageID = "other"
		}
		return a
	}
	getSystem := func(w http.ResponseWriter, _ *http.Request) {
		version := verID
		if revision.Load() == 2 {
			version = ver2ID
		}
		testutil.RespondJSON(w, 200, map[string]any{"id": system, "revision": revision.Load(), "available": true, "sourceArtifactId": artID, "sourceVersionId": version})
	}
	var updatedOne, updatedTwo atomic.Bool
	textFor := func(id, version string) string {
		if id == two {
			if version == after {
				return merged
			}
			if localConflict.Load() {
				return conflict
			}
			return edited
		}
		if version == ver2ID || version == after {
			return revised
		}
		return base
	}
	routes := testutil.MockRoutes{
		"GET /workspace/info": func(w http.ResponseWriter, _ *http.Request) {
			testutil.RespondJSON(w, 200, api.Workspace{ID: designWorkspaceID})
		},
		"GET " + systemsPath + "/" + system: getSystem,
		"POST " + systemsPath + "/save-from": func(w http.ResponseWriter, r *http.Request) {
			var input api.ArtifactSystemSave
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&input))
			assert.Equal(t, api.ArtifactSystemSave{SystemID: system, ArtifactID: artID, Name: "Base", VersionID: ver2ID, ExpectedRevision: 1}, input)
			revision.Store(2)
			getSystem(w, r)
		},
		"POST /artifacts/" + artID + "/fork": func(w http.ResponseWriter, r *http.Request) {
			var input api.ArtifactForkInput
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&input))
			assert.Equal(t, verID, input.VersionID)
			assert.False(t, input.Plain)
			assert.Len(t, input.IdempotencyKey, 64)
			if input.Title == one {
				if firstKey.Load() == nil {
					firstKey.Store(input.IdempotencyKey)
					testutil.RespondError(w, 409, "BUSY", "retry this request")
					return
				}
				assert.Equal(t, firstKey.Load(), input.IdempotencyKey)
			}
			id := one
			if forks.Add(1) == 2 {
				id = two
			}
			testutil.RespondJSON(w, 201, artifact(id, verID, base))
		},
		"GET /artifacts/" + artID + "/versions/{version}": func(w http.ResponseWriter, r *http.Request) {
			version := r.PathValue("version")
			testutil.RespondJSON(w, 200, artifact(artID, version, textFor(artID, version)).CurrentVersion)
		},
		"GET /artifacts/{id}/versions/{version}/source": func(w http.ResponseWriter, r *http.Request) {
			id, version, name := r.PathValue("id"), r.PathValue("version"), r.URL.Query().Get("path")
			text := textFor(id, version)
			if name == extra {
				text = "a{}"
			}
			if badContent.Load() {
				text = "X" + text[1:]
			}
			testutil.RespondJSON(w, 200, api.ArtifactSourcePage{ArtifactID: id, VersionID: version, Path: name, EndOffset: int64(len(text)), Text: text, EOF: true})
		},
	}
	for _, id := range []string{one, two} {
		routes["GET /artifacts/"+id] = func(w http.ResponseWriter, r *http.Request) {
			version := verID
			if id == one && updatedOne.Load() || id == two && updatedTwo.Load() {
				version = after
			}
			a := artifact(id, version, textFor(id, version))
			if version == after {
				a.HeadRevision = 2
			}
			a.CanEdit = !denied.Load()
			testutil.RespondJSON(w, 200, a)
		}
		routes["POST /artifacts/"+id+"/versions"] = func(w http.ResponseWriter, r *http.Request) {
			pushes.Add(1)
			var input api.ArtifactPushInput
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&input))
			assert.Equal(t, verID, input.BaseVersionID)
			assert.Equal(t, 1, input.ExpectedHeadRevision)
			assert.Len(t, input.IdempotencyKey, 64)
			assert.Nil(t, input.Project)
			assert.Nil(t, input.AuthoringManifest)
			assert.Empty(t, input.RemovedPaths)
			assert.Equal(t, []api.ArtifactContentFile{{Path: file, Content: textFor(id, after), MediaType: "text/html"}, {Path: extra, Content: "a{}", MediaType: "text/css"}}, input.Files)
			if id == two && stale.Swap(false) {
				testutil.RespondError(w, 409, "STALE_HEAD", "Changed draft")
				return
			}
			outcome := "created"
			if id == one {
				outcome = "replayed"
				updatedOne.Store(true)
			} else {
				updatedTwo.Store(true)
			}
			testutil.RespondJSON(w, 201, api.ArtifactPushResult{Outcome: outcome, ArtifactID: id, HeadRevision: 2, Version: api.ArtifactVersion{ID: after, ArtifactID: id}})
		}
	}
	srv := testutil.NewMockServer(t, routes.Handler())
	setupHome(t, srv.URL)
	registry := filepath.Join(t.TempDir(), "consumers.json")
	run := func(code int, cmd string, args ...string) string {
		t.Helper()
		result := testutil.RunCommand(t, append([]string{"designs", "systems", cmd, system, "--json", "--registry", registry}, args...), "")
		require.Equal(t, code, result.ExitCode, "%s %s", result.Stdout, result.Stderr)
		return result.Stdout
	}
	run(5, "fork", "--expected-revision", "2")
	require.NoFileExists(t, registry)
	run(5, "fork", "--title", one)
	assert.Contains(t, readFile(t, registry), "pendingFork")
	run(5, "fork", "--title", two)
	assert.Zero(t, forks.Load())
	for _, id := range []string{one, two} {
		out := run(0, "fork", "--expected-revision", "1", "--title", id)
		assert.Contains(t, out, id)
		assert.Contains(t, out, verID)
	}
	assert.Equal(t, int32(2), forks.Load())
	assert.Contains(t, run(0, "rollout"), "current")
	result := testutil.RunCommand(t, []string{"designs", "systems", "save-from", artID, "--name", "Base", "--system", system, "--expected-revision", "1", "--version", ver2ID, "--json"}, "")
	require.Equal(t, 0, result.ExitCode, result.Stderr)
	before := readFile(t, registry)
	run(2, "rollout", "--apply", "--all")
	run(2, "rollout", "--apply", "--expected-revision", "2")
	run(5, "rollout", "--apply", "--expected-revision", "1", "--all")
	run(5, "rollout", "--apply", "--expected-revision", "2", "--design", artID)
	preview := run(5, "rollout")
	for _, value := range []string{one, two, "ready", "conflict", "component", "screen", "dryRun"} {
		assert.Contains(t, preview, value)
	}
	assert.Equal(t, before, readFile(t, registry))
	for _, flag := range []*atomic.Bool{&oversized, &unsupported, &badContent, &denied} {
		flag.Store(true)
		code := 5
		if flag == &oversized {
			code = 1
		}
		run(code, "rollout", "--apply", "--all", "--expected-revision", "2")
		flag.Store(false)
	}
	assert.Zero(t, pushes.Load())
	assert.Equal(t, before, readFile(t, registry))
	partial := run(5, "rollout", "--apply", "--expected-revision", "2", "--all")
	assert.Contains(t, partial, "applied")
	assert.Contains(t, partial, "conflict")
	assert.Equal(t, int32(1), pushes.Load())
	localConflict.Store(false)
	staleReport := run(5, "rollout", "--apply", "--expected-revision", "2", "--design", two)
	assert.Contains(t, staleReport, "conflict")
	assert.NotContains(t, staleReport, one)
	retry := run(0, "rollout", "--apply", "--expected-revision", "2", "--all")
	assert.Contains(t, retry, "current")
	assert.Contains(t, retry, "merge")
	assert.Equal(t, int32(3), pushes.Load())
	repeat := run(0, "rollout", "--apply", "--expected-revision", "2", "--all")
	assert.Equal(t, 2, strings.Count(repeat, "current"))
	assert.Equal(t, int32(3), pushes.Load())
	// Replay a rollout after the draft writes succeeded but the registry was lost.
	require.NoError(t, os.WriteFile(registry, []byte(before), 0600))
	recovered := run(0, "rollout", "--apply", "--expected-revision", "2", "--all")
	assert.Contains(t, recovered, "already_merged")
	assert.Equal(t, int32(3), pushes.Load())
	assert.NoFileExists(t, registry+".lock")
	require.NoError(t, os.WriteFile(registry, []byte(strings.Repeat("x", 1<<20+1)), 0600))
	run(1, "rollout")
}

func TestDesignSystemSaveRejectsPartialUpdate(t *testing.T) {
	for _, args := range [][]string{{"--expected-revision", "1"}, {"--system", artID}, {"--system", artID, "--expected-revision", "1"}, {"--system", artID, "--expected-revision", "0", "--version", verID}} {
		result := testutil.RunCommand(t, append([]string{"designs", "systems", "save-from", artID, "--name", "Base", "--json"}, args...), "")
		assert.Equal(t, 2, result.ExitCode, result.Stderr)
	}
}
