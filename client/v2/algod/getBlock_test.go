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
