package kmd

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenHeader(t *testing.T) {
	for _, tc := range []struct {
		name, token string
		wantHeader  bool
	}{
		{"empty token sends no header", "", false},
		{"token sends header", "secret", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			var present bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got, present = r.Header[http.CanonicalHeaderKey(kmdTokenHeader)]
				_, _ = w.Write([]byte(`{}`))
			}))
			t.Cleanup(server.Close)

			client, err := MakeClient(server.URL, tc.token)
			require.NoError(t, err)
			_, _ = client.Version()

			assert.Equal(t, tc.wantHeader, present)
			if tc.wantHeader {
				assert.Equal(t, []string{tc.token}, got)
			}
		})
	}
}
