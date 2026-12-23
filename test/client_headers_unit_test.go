package test

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/cucumber/godog"

	"github.com/algorand/go-algorand-sdk/v2/client/v2/algod"
	"github.com/algorand/go-algorand-sdk/v2/client/v2/indexer"
)

// @unit.client-no-headers

var expectedHeaderKeys []string

func ClientHeadersUnitContext(s *godog.ScenarioContext) {
	s.Step(`^an algod v(\d+) client connected to mock server with token "([^"]*)"$`, anAlgodClientConnectedToMockServerWithToken)
	s.Step(`^an indexer v(\d+) client connected to mock server with token "([^"]*)"$`, anIndexerClientConnectedToMockServerWithToken)
	s.Step(`^expected headers$`, expectedHeaders)
	s.Step(`^we make an arbitrary algod call$`, weMakeAnArbitraryAlgodCall)
	s.Step(`^we make an arbitrary indexer call$`, weMakeAnArbitraryIndexerCall)
	s.Step(`^expect the observed header keys to equal the expected header keys$`, expectTheObservedHeaderKeysToEqualTheExpectedHeaderKeys)
}

func anAlgodClientConnectedToMockServerWithToken(version int, token string) (err error) {
	if version != 2 {
		return fmt.Errorf("unsupported algod client version %d", version)
	}
	algodC, err = algod.MakeClient(mockServer.URL, token)
	return err
}

func anIndexerClientConnectedToMockServerWithToken(version int, token string) (err error) {
	if version != 2 {
		return fmt.Errorf("unsupported indexer client version %d", version)
	}
	indexerC, err = indexer.MakeClient(mockServer.URL, token)
	return err
}

func expectedHeaders(table *godog.Table) error {
	expectedHeaderKeys = nil
	for i, row := range table.Rows {
		if len(row.Cells) != 1 {
			return fmt.Errorf("expected headers row %d has %d cells, want 1", i, len(row.Cells))
		}
		key := strings.ToLower(row.Cells[0].Value)
		if i == 0 && key == "key" {
			continue // header row
		}
		expectedHeaderKeys = append(expectedHeaderKeys, key)
	}
	return nil
}

func weMakeAnArbitraryAlgodCall() error {
	receivedHeaderKeys = nil
	// The mock server answers with an empty body, so the call itself fails;
	// only the request it sent matters here.
	_, _ = algodC.Status().Do(context.Background())
	return nil
}

func weMakeAnArbitraryIndexerCall() error {
	receivedHeaderKeys = nil
	_, _ = indexerC.HealthCheck().Do(context.Background())
	return nil
}

// expectTheObservedHeaderKeysToEqualTheExpectedHeaderKeys checks that the
// client sent no header outside the expected set, which is what a client with
// no token must guarantee: no authentication header, not even an empty one.
//
// The expected set lists every header a client's HTTP stack might send, and
// Go's transport sends a subset of it: it never sets "accept" or
// "connection" (keep-alive is the HTTP/1.1 default). So a missing expected
// header is fine, but an unexpected one fails.
func expectTheObservedHeaderKeysToEqualTheExpectedHeaderKeys() error {
	if len(receivedHeaderKeys) == 0 {
		return fmt.Errorf("no request observed")
	}
	expected := make(map[string]bool, len(expectedHeaderKeys))
	for _, key := range expectedHeaderKeys {
		expected[key] = true
	}
	var unexpected []string
	for _, key := range receivedHeaderKeys {
		if !expected[key] {
			unexpected = append(unexpected, key)
		}
	}
	if len(unexpected) > 0 {
		sort.Strings(unexpected)
		return fmt.Errorf("unexpected headers %v, expected only %v", unexpected, expectedHeaderKeys)
	}
	return nil
}
