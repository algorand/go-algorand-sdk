package algod

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/algorand/go-algorand-sdk/v2/client/v2/common/models"
	"github.com/algorand/go-algorand-sdk/v2/encoding/msgpack"
	"github.com/algorand/go-algorand-sdk/v2/types"
)

func TestBlockPreservesBinaryTEALState(t *testing.T) {
	const key, value = "\xffkey", "\xfe\x00value"
	block := models.BlockResponse{}
	block.Block.Payset = make(types.Payset, 1)
	block.Block.Payset[0].EvalDelta.GlobalDelta = types.StateDelta{
		key: {Action: types.SetBytesAction, Bytes: value},
	}
	body := msgpack.Encode(block)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/blocks/42?format=msgpack", r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/msgpack")
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)

	client, err := MakeClient(server.URL, "")
	require.NoError(t, err)
	got, err := client.Block(42).Do(context.Background())
	require.NoError(t, err)
	require.Len(t, got.Payset, 1)
	assert.Equal(t, block.Block.Payset[0].EvalDelta.GlobalDelta, got.Payset[0].EvalDelta.GlobalDelta)
}

// The cucumber block_load and block_sha512 fixtures are JSON, which Block().Do
// never requests. This covers the same fields over MessagePack, using algod's
// wire keys rather than the SDK's own codec tags, so a wrong tag fails here.
func TestBlockDecodesLoadAndSha512FromMessagePack(t *testing.T) {
	var branch512 types.Sha512Digest
	for i := range branch512 {
		branch512[i] = byte(i + 1)
	}
	body := msgpack.Encode(map[string]interface{}{
		"block": map[string]interface{}{
			"rnd":     uint64(42),
			"prev512": branch512[:],
			"ld":      uint64(750000),
			"ct":      uint64(1234),
		},
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/blocks/42?format=msgpack", r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/msgpack")
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)

	client, err := MakeClient(server.URL, "")
	require.NoError(t, err)
	got, err := client.Block(42).Do(context.Background())
	require.NoError(t, err)
	assert.Equal(t, types.Round(42), got.Round)
	assert.Equal(t, branch512, got.Branch512)
	assert.Equal(t, types.Micros(750000), got.Load)
	assert.Equal(t, types.Micros(1234), got.CongestionTax)
}

func TestBlockRejectsJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/blocks/42?format=msgpack", r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"block":{"rnd":42}}`))
	}))
	t.Cleanup(server.Close)

	client, err := MakeClient(server.URL, "")
	require.NoError(t, err)
	_, err = client.Block(42).Do(context.Background())
	require.Error(t, err)
}
