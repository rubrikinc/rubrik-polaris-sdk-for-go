// Copyright 2021 Rubrik, Inc.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package graphql

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"

	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/internal/assert"
	internalerrors "github.com/rubrikinc/rubrik-polaris-sdk-for-go/internal/errors"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/internal/handler"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/log"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/token"
)

func TestRequestUnauthenticated(t *testing.T) {
	tmpl, err := template.ParseFiles("testdata/auth_error_response.json")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancelCause(context.Background())
	defer assert.Context(t, ctx, cancel)

	// Respond with status code 401 and additional details in the body.
	srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(401)
		if err := tmpl.Execute(w, nil); err != nil {
			cancel(err)
		}
	}))
	defer srv.Close()

	_, err = NewTestClient(srv).Request(ctx, "me { name }", nil)
	if err == nil || !strings.HasSuffix(err.Error(), "JWT validation failed: Missing or invalid credentials (code: 16)") {
		t.Fatalf("invalid error: %v", err)
	}
}

func TestRequestWithInternalServerErrorJSONBody(t *testing.T) {
	tmpl, err := template.ParseFiles("testdata/graphql_error_response.json")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancelCause(context.Background())
	defer assert.Context(t, ctx, cancel)

	// Respond with status code 500 and additional details in the JSON body.
	srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(500)
		if err := tmpl.Execute(w, nil); err != nil {
			cancel(err)
		}
	}))
	defer srv.Close()

	_, err = NewTestClient(srv).Request(ctx, "me { name }", nil)
	if err == nil || !strings.HasSuffix(err.Error(), "INTERNAL: invalid status transition of feature CLOUDACCOUNTS from CONNECTED to CONNECTING (code: 500, traceId: 9D7LJciYbUSaTTaLQuJcMA==)") {
		t.Fatalf("invalid error: %v", err)
	}
}

func TestRequestWithInternalServerErrorNoBody(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer assert.Context(t, ctx, cancel)

	// Respond with status code 500 and no additional details.
	srv := httptest.NewServer(handler.Token(func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(500)
	}))
	defer srv.Close()

	_, err := NewTestClient(srv).Request(ctx, "me { name }", nil)
	if err == nil || !strings.HasSuffix(err.Error(), "graphql response has no body (status code 500)") {
		t.Fatalf("invalid error: %v", err)
	}
}

func TestRequestWithInternalServerErrorTextBody(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer assert.Context(t, ctx, cancel)

	// Respond with status code 500 and additional details in the text body.
	srv := httptest.NewServer(handler.Token(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(500)
		w.Write([]byte("database is corrupt"))
	}))
	defer srv.Close()

	_, err := NewTestClient(srv).Request(ctx, "me { name }", nil)
	if err == nil || !strings.HasSuffix(err.Error(), "graphql response has Content-Type text/plain (status code 500): \"database is corrupt\"") {
		t.Fatalf("invalid error: %v", err)
	}
}

func TestRequestWithBadGatewayRetry(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer assert.Context(t, ctx, cancel)

	// First request responds with a 502, second request succeeds.
	attempt := 0
	srv := httptest.NewServer(handler.Token(func(w http.ResponseWriter, req *http.Request) {
		attempt++
		if attempt == 1 {
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			w.WriteHeader(502)
			w.Write([]byte("<html><body>502 Bad Gateway</body></html>"))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":{"result":"ok"}}`))
	}))
	defer srv.Close()

	client := NewTestClient(srv)
	client.retryDelay = 10 * time.Millisecond

	buf, err := client.Request(ctx, "me { name }", nil)
	if err != nil {
		t.Fatalf("expected retry to succeed, got error: %v", err)
	}
	if !strings.Contains(string(buf), `"result":"ok"`) {
		t.Fatalf("unexpected response: %s", string(buf))
	}
	if attempt != 2 {
		t.Fatalf("expected 2 attempts, got %d", attempt)
	}
}

func TestRequestWithGQLError(t *testing.T) {
	tmpl, err := template.ParseFiles("testdata/graphql_error_response.json")
	if err != nil {
		t.Error(err)
	}

	srv := httptest.NewServer(handler.Token(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := tmpl.Execute(w, nil); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	_, err = NewTestClient(srv).Request(t.Context(), "me { name }", nil)
	var gqlErr GQLError
	if !errors.As(err, &gqlErr) {
		t.Fatal(err)
	}
}

func TestRequestWithJSONError(t *testing.T) {
	tmpl, err := template.ParseFiles("testdata/auth_error_response.json")
	if err != nil {
		t.Error(err)
	}

	srv := httptest.NewServer(handler.Token(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := tmpl.Execute(w, nil); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	_, err = NewTestClient(srv).Request(t.Context(), "me { name }", nil)
	var jsonErr internalerrors.JSONError
	if !errors.As(err, &jsonErr) {
		t.Fatal(err)
	}
}

func TestRequestWithCanceledContext(t *testing.T) {
	srv := httptest.NewServer(handler.Token(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"data":{"result":"ok"}}`)); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	// Canceled context.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := NewTestClient(srv).Request(ctx, "me { name }", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestRequestWithDeadlineExceededContext(t *testing.T) {
	srv := httptest.NewServer(handler.Token(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"data":{"result":"ok"}}`)); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	// Deadline exceeded context.
	ctx, cancel := context.WithTimeout(t.Context(), 0*time.Second)
	defer cancel()

	_, err := NewTestClient(srv).Request(ctx, "me { name }", nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestExtractOperationName(t *testing.T) {
	tt := []struct {
		query      string
		expectedOp string
	}{
		// empty / invalid
		{"", ""},
		{"{ foo }", ""},
		{"{ foo() }", ""},
		{"{ foo(bar) }", ""},
		{"{ (", ""},
		{"{ query(", ""},
		{" query ({", ""},
		{" query {", ""},

		// valid
		{"mutation RubrikPolarisSDKRequest($input: String!) { foo(input: $input){} }", "RubrikPolarisSDKRequest"},
		{" query Foo { foo(input: $input){} }", "Foo"},
		{"query Bar () { foo(input: $input){} }", "Bar"},
		{"query	Buz	{ foo(input: $input){} }", "Buz"}, // with tabs
	}

	for _, tc := range tt {
		tc := tc
		t.Run(tc.query, func(t *testing.T) {
			if op := operationName(tc.query); op != tc.expectedOp {
				t.Fatalf("%q returned %q, expected %q", tc.query, op, tc.expectedOp)
			}
		})
	}
}

// roundTripperFunc adapts a function to the http.RoundTripper interface.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestNewClientWithParamsTransport verifies that GraphQL requests are sent
// through the transport of the HTTP client passed in, with authentication
// added, and that the client passed in is not modified.
func TestNewClientWithParamsTransport(t *testing.T) {
	srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, req *http.Request) {
		w.Write([]byte(`{"data":{"deploymentVersion":"v20261210-1"}}`))
	}))
	defer srv.Close()

	var mu sync.Mutex
	var auths []string
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		auths = append(auths, req.Header.Get("Authorization"))
		mu.Unlock()
		return http.DefaultTransport.RoundTrip(req)
	})
	httpClient := &http.Client{Transport: transport}

	tokenSource := token.NewUserSource(srv.Client(), srv.URL+"/api/session", "username", "password")
	client := NewClientWithParams(srv.URL+"/api", tokenSource, Params{
		HTTPClient: httpClient,
		Logger:     &log.DiscardLogger{},
	})

	if _, err := client.DeploymentVersion(context.Background()); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(auths) != 1 || !strings.HasPrefix(auths[0], "Bearer ") {
		t.Fatalf("invalid Authorization headers: %q", auths)
	}
	if _, ok := httpClient.Transport.(roundTripperFunc); !ok {
		t.Fatalf("http client transport was modified: %T", httpClient.Transport)
	}
}

// TestNewClientWithParamsNilTransport verifies that an HTTP client without a
// transport falls back to http.DefaultTransport.
func TestNewClientWithParamsNilTransport(t *testing.T) {
	srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, req *http.Request) {
		w.Write([]byte(`{"data":{"deploymentVersion":"v20261210-1"}}`))
	}))
	defer srv.Close()

	httpClient := &http.Client{}
	tokenSource := token.NewUserSource(srv.Client(), srv.URL+"/api/session", "username", "password")
	client := NewClientWithParams(srv.URL+"/api", tokenSource, Params{
		HTTPClient: httpClient,
		Logger:     &log.DiscardLogger{},
	})

	version, err := client.DeploymentVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if version != "v20261210-1" {
		t.Fatalf("invalid version: %q", version)
	}
	if httpClient.Transport != nil {
		t.Fatalf("http client transport was modified: %T", httpClient.Transport)
	}
}

// TestNewClientWithParamsZeroValue verifies that the zero value of Params
// gives a working client.
func TestNewClientWithParamsZeroValue(t *testing.T) {
	srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, req *http.Request) {
		w.Write([]byte(`{"data":{"deploymentVersion":"v20261210-1"}}`))
	}))
	defer srv.Close()

	tokenSource := token.NewUserSource(srv.Client(), srv.URL+"/api/session", "username", "password")
	client := NewClientWithParams(srv.URL+"/api", tokenSource, Params{})

	version, err := client.DeploymentVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if version != "v20261210-1" {
		t.Fatalf("invalid version: %q", version)
	}
}
