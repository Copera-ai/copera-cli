package commands

import (
	"testing"

	"github.com/copera/copera-cli/internal/api"
	"github.com/stretchr/testify/require"
)

func TestLinkedAssetIdentityIsPerDesign(t *testing.T) {
	source := api.ArtifactVersion{}
	source.AuthoringManifest.Assets = []api.ArtifactAsset{{ID: "original", Path: "assets/icon.svg", ContentDigest: sha256Hex([]byte("original"))}}
	fork := api.ArtifactVersion{}
	fork.AuthoringManifest.Assets = append([]api.ArtifactAsset(nil), source.AuthoringManifest.Assets...)
	fork.AuthoringManifest.Assets[0].ID = "copy"
	require.True(t, sameLinkedStructure(&source, &fork))
	require.Equal(t, "original", source.AuthoringManifest.Assets[0].ID)
	require.Equal(t, "copy", fork.AuthoringManifest.Assets[0].ID)
	fork.AuthoringManifest.Assets[0].ContentDigest = sha256Hex([]byte("replacement"))
	require.False(t, sameLinkedStructure(&source, &fork))
}
