package test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeExpectedPath(t *testing.T) {
	const proof = "/v2/blocks/123/transactions/txid/proof"
	for _, tc := range []struct{ name, path, want string }{
		{"legacy format only", proof + "?format=msgpack", proof},
		{"preserve other params", proof + "?first=1&format=msgpack&hashtype=sha512_256&first=%32", proof + "?first=1&hashtype=sha512_256&first=%32"},
		{"leave duplicate format visible", proof + "?format=msgpack&format=msgpack", proof + "?format=msgpack"},
		{"other format unchanged", proof + "?format=json", proof + "?format=json"},
		{"encoded value unchanged", proof + "?format=%6dsgpack", proof + "?format=%6dsgpack"},
		{"other parameter unchanged", proof + "?other=format=msgpack", proof + "?other=format=msgpack"},
		{"other endpoint unchanged", "/v2/blocks/123?format=msgpack", "/v2/blocks/123?format=msgpack"},
		{"path suffix unchanged", proof + "/extra?format=msgpack", proof + "/extra?format=msgpack"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, normalizeExpectedPath(tc.path))
		})
	}
}
