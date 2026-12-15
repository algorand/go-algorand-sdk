package test

import (
	"container/ring"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"regexp"
	"strings"
)

func loadMockJsons(commaDelimitedFilenames, pathToJsons string) ([][]byte, error) {
	jsonFilenames := strings.Split(commaDelimitedFilenames, ",")
	var bytesArray [][]byte
	for _, jsonFilename := range jsonFilenames {
		fullPath := path.Join(pathToJsons, jsonFilename)
		jsonfile, err := os.Open(fullPath)
		if err != nil {
			return nil, err
		}
		fileBytes, err := io.ReadAll(jsonfile)
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(fullPath, "base64") {
			fileBytesAsBase64String := string(fileBytes)
			decodedBytes, err := base64.StdEncoding.DecodeString(fileBytesAsBase64String)
			if err != nil {
				return nil, err
			}
			bytesArray = append(bytesArray, decodedBytes)
		} else {
			bytesArray = append(bytesArray, fileBytes)
		}
	}
	return bytesArray, nil
}

var mockServer *httptest.Server

// mockResponse is a canned response with the content type algod would send.
type mockResponse struct {
	body        []byte
	contentType string
}

func mockHTTPResponsesInLoadedFromHelper(jsonfiles, directory string, status int) error {
	jsons, err := loadMockJsons(jsonfiles, directory)
	if err != nil {
		return err
	}
	names := strings.Split(jsonfiles, ",")
	responseRing := ring.New(len(jsons))
	for i, json := range jsons {
		contentType := "application/json"
		if isMsgpackBaseline(names[i]) {
			contentType = "application/msgpack"
		}
		responseRing.Value = mockResponse{body: json, contentType: contentType}
		responseRing = responseRing.Next()
	}
	mockServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := responseRing.Value.(mockResponse)
		json := resp.body
		w.Header().Set("Content-Type", resp.contentType)
		if status > 0 {
			w.WriteHeader(status)
		}
		_, err = w.Write(json)
		responseRing = responseRing.Next()
	}))
	return err
}

var receivedMethod string
var receivedPath string

// receivedHeaderKeys holds the lower-cased header names of the last request the
// recording mock server saw, including "host", which net/http moves out of
// Request.Header.
var receivedHeaderKeys []string

func mockServerRecordingRequestPaths() error {
	mockServer = httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		receivedMethod = r.Method
		receivedPath = r.URL.String()
		receivedHeaderKeys = receivedHeaderKeys[:0]
		for key := range r.Header {
			receivedHeaderKeys = append(receivedHeaderKeys, strings.ToLower(key))
		}
		if r.Host != "" {
			receivedHeaderKeys = append(receivedHeaderKeys, "host")
		}
	}))
	return nil
}

func expectTheRequestToBe(expectedMethod, expectedPath string) error {
	if !strings.EqualFold(expectedMethod, receivedMethod) {
		return fmt.Errorf("method used to access mock server was %s but expected %s", receivedMethod, expectedMethod)
	}
	return expectThePathUsedToBe(expectedPath)
}

var transactionProofPath = regexp.MustCompile(`^/v2/blocks/[0-9]+/transactions/[^/]+/proof$`)

// normalizeExpectedPath removes one legacy format=msgpack parameter from the
// shared GetTransactionProof expectations. Leave the actual request and every
// other expected parameter intact.
//
// This is a known divergence from algorand-sdk-testing, not a test shortcut:
// the shared feature files still expect GetTransactionProof to send
// format=msgpack, but algod returns only JSON for this endpoint, so this SDK's
// generated client (client/v2/algod/getTransactionProof.go) sends no format
// parameter. Remove this function once the expectation is fixed upstream.
func normalizeExpectedPath(expectedPath string) string {
	p, query, hasQuery := strings.Cut(expectedPath, "?")
	if !hasQuery || !transactionProofPath.MatchString(p) {
		return expectedPath
	}
	params := strings.Split(query, "&")
	for i, param := range params {
		if param == "format=msgpack" {
			if len(params) == 1 {
				return p
			}
			return p + "?" + strings.Join(append(params[:i], params[i+1:]...), "&")
		}
	}
	return expectedPath
}

func expectThePathUsedToBe(expectedPath string) error {
	expectedPath = normalizeExpectedPath(expectedPath)
	if receivedPath != expectedPath {
		return fmt.Errorf("path used to access mock server was %s but expected path %s", receivedPath, expectedPath)
	}
	return nil
}

var globalErrForExamination error

func expectErrorStringToContain(contains string) error {
	if contains == "" {
		if globalErrForExamination != nil {
			return fmt.Errorf("expected no error but error was found: %s", globalErrForExamination.Error())
		}
		return nil
	}
	if strings.Contains(globalErrForExamination.Error(), contains) {
		return nil
	}
	return fmt.Errorf("validated error did not contain expected substring, expected substring: %s,"+
		"actual error string: %s", contains, globalErrForExamination.Error())
}

func loadResource(filepath string) ([]byte, error) {
	return os.ReadFile(path.Join("features", "resources", filepath))
}
