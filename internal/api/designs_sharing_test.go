package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDesignsSharingClientDecode(t *testing.T) {
	client := New("https://api.example", "tok_test_fake", time.Second)
	client.httpClient.Transport = designContractTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"design","ownerId":"owner","myRole":"owner","canManageAccess":true,"generalAccess":{"access":"restricted","role":null},"participants":[{"id":"user","kind":"user","role":"viewer"}],"public":{"enabled":false},"accessRevision":3,"alreadyParticipants":[{"id":"old","kind":"team","role":"editor"}]}`))}, nil
	})
	out, err := client.ArtifactAddParticipants(context.Background(), "design", ArtifactParticipantsInput{ParticipantIDs: []string{"user"}, Role: "viewer"})
	require.NoError(t, err)
	assert.Equal(t, "design", out.ID)
	require.NotNil(t, out.AccessRevision)
	assert.Equal(t, 3, *out.AccessRevision)
	assert.Nil(t, out.GeneralAccess.Role)
	require.Len(t, out.Participants, 1)
	require.NotNil(t, out.Participants[0].Role)
	assert.Equal(t, "viewer", *out.Participants[0].Role)
	require.Len(t, out.AlreadyParticipants, 1)
	assert.Equal(t, "old", out.AlreadyParticipants[0].ID)
}

func TestDesignsPublishClientBody(t *testing.T) {
	client := New("https://api.example", "tok_test_fake", time.Second)
	client.httpClient.Transport = designContractTransport(func(r *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.JSONEq(t, `{"versionId":"version","expectedPublishRevision":2,"reviewDigest":"review","snapshotDigest":"snapshot","buildDigest":"build","outputDigest":"output","authorityConfirmed":true,"privacyConfirmed":true,"idempotencyKey":"key"}`, string(body))
		var fields map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(body, &fields))
		assert.Len(t, fields, 9)
		return &http.Response{StatusCode: 202, Body: io.NopCloser(strings.NewReader(`{"id":"request","artifactId":"design","versionId":"version","state":"queued","expectedPublishRevision":2,"requestedAt":"2026-11-28T12:00:00Z"}`))}, nil
	})
	out, err := client.ArtifactPublish(context.Background(), "design", ArtifactPublishInput{VersionID: "version", ExpectedPublishRevision: 2, ReviewDigest: "review", SnapshotDigest: "snapshot", BuildDigest: "build", OutputDigest: "output", AuthorityConfirmed: true, PrivacyConfirmed: true, IdempotencyKey: "key"})
	require.NoError(t, err)
	assert.Equal(t, "request", out.ID)
	assert.Equal(t, "queued", out.State)
}
