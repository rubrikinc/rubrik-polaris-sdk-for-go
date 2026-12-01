// Copyright 2025 Rubrik, Inc.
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

package sla

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/internal/handler"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/internal/testsetup"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/log"
)

var client *graphql.Client

func TestMain(m *testing.M) {
	if testsetup.BoolEnvSet("TEST_INTEGRATION") {
		polAccount, err := polaris.DefaultServiceAccount(true)
		if err != nil {
			fmt.Printf("failed to get default service account: %v\n", err)
			os.Exit(1)
		}

		logger := log.NewStandardLogger()
		logger.SetLogLevel(log.Info)
		if err := polaris.SetLogLevelFromEnv(logger); err != nil {
			fmt.Printf("failed to get log level from env: %v\n", err)
			os.Exit(1)
		}

		polClient, err := polaris.NewClientWithLogger(polAccount, logger)
		if err != nil {
			fmt.Printf("failed to create polaris client: %v\n", err)
			os.Exit(1)
		}
		client = polClient.GQL
	}

	os.Exit(m.Run())
}

func TestGitHubConfigReadback(t *testing.T) {
	id := uuid.New()
	payload := fmt.Sprintf(`{"id":%q,"objectSpecificConfigs":{"githubSlaConfig":{"isDeveloperCollaborationEnabled":true}}}`, id)
	for _, tt := range []struct {
		name     string
		response string
		read     func(context.Context, *graphql.Client) ([]Domain, error)
	}{
		{
			name:     "ByID",
			response: `{"data":{"result":` + payload + `}}`,
			read: func(ctx context.Context, client *graphql.Client) ([]Domain, error) {
				domain, err := DomainByID(ctx, client, id)
				return []Domain{domain}, err
			},
		},
		{
			name:     "List",
			response: `{"data":{"result":{"nodes":[` + payload + `]}}}`,
			read: func(ctx context.Context, client *graphql.Client) ([]Domain, error) {
				return ListDomains(ctx, client, nil)
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, r *http.Request) {
				var request struct{ Query string }
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
				}
				if !strings.Contains(request.Query, "githubSlaConfig { isDeveloperCollaborationEnabled }") {
					t.Error("GitHub SLA config missing from read query")
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, tt.response)
			}))
			defer srv.Close()

			domains, err := tt.read(t.Context(), graphql.NewTestClient(srv))
			if err != nil || len(domains) != 1 {
				t.Fatalf("got %d domains, err = %v; want one domain", len(domains), err)
			}
			if config := domains[0].ObjectSpecificConfigs.GitHubConfig; config == nil || !config.DeveloperCollaborationEnabled {
				t.Errorf("got GitHub config %+v; want Developer Collaboration enabled", config)
			}
		})
	}
}

func TestGitHubConfigReadFallback(t *testing.T) {
	for _, tt := range []struct {
		name      string
		response  string
		wantRetry bool
	}{
		{
			name:      "FeatureOff",
			response:  `{"errors":[{"message":"Account does not have the appropriate features enabled to access the field.","path":["result","nodes",0,"objectSpecificConfigs","githubSlaConfig"],"extensions":{"code":403}}]}`,
			wantRetry: true,
		},
		{
			name:      "OlderSchema",
			response:  `{"errors":[{"message":"Cannot query field 'githubSlaConfig' on type 'ObjectSpecificConfigs'."}]}`,
			wantRetry: true,
		},
		{
			name:     "OtherError",
			response: `{"errors":[{"message":"Permission denied","path":["result","nodes",0,"name"],"extensions":{"code":403}}]}`,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					Query     string
					Variables struct{ After string }
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "application/json")
				attempt := requests.Add(1)
				if got := strings.Contains(request.Query, "githubSlaConfig"); got != (attempt == 1) {
					t.Errorf("request %d includes GitHub config = %v", attempt, got)
				}
				switch attempt {
				case 1:
					fmt.Fprint(w, tt.response)
				case 2:
					fmt.Fprint(w, `{"data":{"result":{"nodes":[{"name":"First"}],"pageInfo":{"hasNextPage":true,"endCursor":"next"}}}}`)
				case 3:
					if request.Variables.After != "next" {
						t.Errorf("got cursor %q; want next", request.Variables.After)
					}
					fmt.Fprint(w, `{"data":{"result":{"nodes":[{"name":"Second"}]}}}`)
				default:
					t.Errorf("unexpected request %d", attempt)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer srv.Close()

			domains, err := ListDomains(t.Context(), graphql.NewTestClient(srv), nil)
			if !tt.wantRetry {
				if err == nil || requests.Load() != 1 {
					t.Fatalf("want the original error with no retry; got %v after %d requests", err, requests.Load())
				}
				return
			}
			if err != nil || len(domains) != 2 || requests.Load() != 3 {
				t.Fatalf("want two domains and one retry; got %d domains, %d requests, err = %v", len(domains), requests.Load(), err)
			}
			if domains[0].ObjectSpecificConfigs.GitHubConfig != nil || domains[1].ObjectSpecificConfigs.GitHubConfig != nil {
				t.Error("GitHub config should be unset when RSC does not support reading it")
			}
		})
	}
}

// TestDomainByID ensures that the two graphql queries to fetch an SLA domain
// (by ID and by list) return the same result. If it fails, it's likely that the
// graphql queries needs to be updated.
func TestDomainByID(t *testing.T) {
	ctx := context.Background()

	if !testsetup.BoolEnvSet("TEST_INTEGRATION") {
		t.Skipf("skipping due to env TEST_INTEGRATION not set")
	}

	slaID := uuid.MustParse("00000000-0000-0000-0000-000000000000")

	domainByID, err := DomainByID(ctx, client, slaID)
	if err != nil {
		t.Fatalf("DomainByID failed: %v", err)
	}

	domains, err := ListDomains(ctx, client, nil)
	if err != nil {
		t.Fatalf("ListDomains failed: %v", err)
	}

	var domainFromList *Domain
	for i := range domains {
		if domains[i].ID == slaID {
			domainFromList = &domains[i]
			break
		}
	}
	if domainFromList == nil {
		t.Fatalf("SLA domain %s not found in list", slaID)
	}

	// Sort ObjectType in both as the order is not guaranteed.
	slices.Sort(domainFromList.ObjectTypes)
	slices.Sort(domainByID.ObjectTypes)

	if diff := cmp.Diff(*domainFromList, domainByID); diff != "" {
		t.Errorf("DomainByID mismatch (-list +byID):\n%s", diff)
	}
}
