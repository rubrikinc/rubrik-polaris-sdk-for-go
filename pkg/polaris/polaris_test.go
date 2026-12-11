// Copyright 2026 Rubrik, Inc.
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

package polaris

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/internal/handler"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/log"
)

// roundTripperFunc adapts a function to the http.RoundTripper interface.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestNewClientWithParamsZeroValue verifies that the zero value of Params
// gives a working client.
func TestNewClientWithParamsZeroValue(t *testing.T) {
	srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, req *http.Request) {
		w.Write([]byte(`{"data":{"deploymentVersion":"v20261210-1"}}`))
	}))
	defer srv.Close()

	// Point the token cache at a temporary directory, the zero value of the
	// TokenCache field enables the token cache in the default directory.
	dir := t.TempDir()
	t.Setenv(keyTokenCacheDir, dir)
	account := &ServiceAccount{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		apiURL:       srv.URL + "/api",
		tokenURL:     srv.URL + "/api/client_token",
		envOverride:  true,
	}
	client, err := NewClientWithParams(account, Params{})
	if err != nil {
		t.Fatal(err)
	}

	version, err := client.GQL.DeploymentVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if version != "v20261210-1" {
		t.Fatalf("invalid version: %q", version)
	}

	// Verify that the token cache is enabled by default.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("token cache dir is empty, token cache should be enabled by default")
	}
}

func TestNewClientWithParamsDisabledTokenCache(t *testing.T) {
	testCases := []struct {
		name       string
		tokenCache TokenCache
	}{{
		name:       "Dir",
		tokenCache: TokenCache{Dir: "dir"},
	}, {
		name:       "Secret",
		tokenCache: TokenCache{Secret: "secret"},
	}}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewClientWithParams(&ServiceAccount{}, Params{
				HTTPClient: http.DefaultClient,
				Logger:     log.DiscardLogger{},
				TokenCache: &tc.tokenCache,
			})
			if err == nil || err.Error() != "token cache dir and secret require the token cache to be enabled" {
				t.Fatalf("invalid error: %v", err)
			}
		})
	}
}

// TestNewClientWithLoggerAndCacheParamsDisabledTokenCache verifies that the
// deprecated constructors still accept a dir and secret when the token cache
// is disabled.
func TestNewClientWithLoggerAndCacheParamsDisabledTokenCache(t *testing.T) {
	account := &ServiceAccount{apiURL: "http://localhost/api", tokenURL: "http://localhost/api/client_token"}
	cacheParams := CacheParams{Dir: "dir", Secret: "secret"}
	if _, err := NewClientWithLoggerAndCacheParams(account, cacheParams, log.DiscardLogger{}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewClientWithCacheParams(account, cacheParams); err != nil {
		t.Fatal(err)
	}
}

// TestNewClientWithParamsTokenCacheEnvOverride verifies that the
// RUBRIK_TOKEN_CACHE environment variable overrides the token cache enable
// parameter.
func TestNewClientWithParamsTokenCacheEnvOverride(t *testing.T) {
	srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, req *http.Request) {
		w.Write([]byte(`{"data":{"deploymentVersion":"v20261210-1"}}`))
	}))
	defer srv.Close()

	testCases := []struct {
		name      string
		key       string
		env       string
		cached    bool
		errPrefix string
	}{{
		name:   "NoOverride",
		key:    "RUBRIK_TOKEN_CACHE",
		cached: true,
	}, {
		name: "Disable",
		key:  "RUBRIK_TOKEN_CACHE",
		env:  "false",
	}, {
		name: "DisablePolarisPrefix",
		key:  "RUBRIK_POLARIS_TOKEN_CACHE",
		env:  "false",
	}, {
		name:      "Invalid",
		key:       "RUBRIK_TOKEN_CACHE",
		env:       "invalid",
		errPrefix: "failed to parse RUBRIK_TOKEN_CACHE: ",
	}, {
		name:      "InvalidPolarisPrefix",
		key:       "RUBRIK_POLARIS_TOKEN_CACHE",
		env:       "invalid",
		errPrefix: "failed to parse RUBRIK_POLARIS_TOKEN_CACHE: ",
	}}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("RUBRIK_TOKEN_CACHE", "")
			t.Setenv("RUBRIK_POLARIS_TOKEN_CACHE", "")
			t.Setenv(tc.key, tc.env)

			account := &ServiceAccount{
				ClientID:     "client-id",
				ClientSecret: "client-secret",
				apiURL:       srv.URL + "/api",
				tokenURL:     srv.URL + "/api/client_token",
				envOverride:  true,
			}
			dir := t.TempDir()
			client, err := NewClientWithParams(account, Params{
				HTTPClient: http.DefaultClient,
				Logger:     log.DiscardLogger{},
				TokenCache: &TokenCache{Enable: true, Dir: dir},
			})
			if tc.errPrefix != "" {
				if err == nil || !strings.HasPrefix(err.Error(), tc.errPrefix) {
					t.Fatalf("invalid error: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}

			if _, err := client.GQL.DeploymentVersion(context.Background()); err != nil {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if cached := len(entries) > 0; cached != tc.cached {
				t.Fatalf("invalid token cache state: cached=%t, want: %t", cached, tc.cached)
			}
		})
	}
}

// TestNewClientWithParamsHTTPClient verifies that the HTTP client passed in is
// used for both the token request and the GraphQL request, and that the
// client passed in is not modified.
func TestNewClientWithParamsHTTPClient(t *testing.T) {
	srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, req *http.Request) {
		w.Write([]byte(`{"data":{"deploymentVersion":"v20261210-1"}}`))
	}))
	defer srv.Close()

	var mu sync.Mutex
	var paths []string
	transport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		paths = append(paths, req.URL.Path)
		mu.Unlock()
		return http.DefaultTransport.RoundTrip(req)
	})
	httpClient := &http.Client{Transport: transport}

	account := &ServiceAccount{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		apiURL:       srv.URL + "/api",
		tokenURL:     srv.URL + "/api/client_token",
	}
	client, err := NewClientWithParams(account, Params{
		HTTPClient: httpClient,
		Logger:     log.DiscardLogger{},
		TokenCache: &TokenCache{},
	})
	if err != nil {
		t.Fatal(err)
	}

	version, err := client.GQL.DeploymentVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if version != "v20261210-1" {
		t.Fatalf("invalid version: %q", version)
	}

	mu.Lock()
	defer mu.Unlock()
	if want := []string{"/api/client_token", "/api/graphql"}; !slices.Equal(paths, want) {
		t.Fatalf("invalid request paths: %v, want: %v", paths, want)
	}
	if _, ok := httpClient.Transport.(roundTripperFunc); !ok {
		t.Fatalf("http client transport was modified: %T", httpClient.Transport)
	}
}
