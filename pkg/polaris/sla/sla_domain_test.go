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
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/internal/handler"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	gqlsla "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/sla"
)

func TestGitHubConfigReadback(t *testing.T) {
	id := uuid.New()
	payload := fmt.Sprintf(`{"id":%q,"objectSpecificConfigs":{"githubSlaConfig":{"isDeveloperCollaborationEnabled":true}}}`, id)
	for _, tt := range []struct {
		name     string
		response string
		read     func(context.Context, API) ([]gqlsla.Domain, error)
	}{
		{
			name:     "ByID",
			response: `{"data":{"result":` + payload + `}}`,
			read: func(ctx context.Context, api API) ([]gqlsla.Domain, error) {
				domain, err := api.DomainByID(ctx, id)
				return []gqlsla.Domain{domain}, err
			},
		},
		{
			name:     "List",
			response: `{"data":{"result":{"nodes":[` + payload + `]}}}`,
			read: func(ctx context.Context, api API) ([]gqlsla.Domain, error) {
				return api.Domains(ctx, "")
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					Query     string
					Variables struct {
						FlagName            core.FeatureFlagName
						IncludeGitHubConfig bool
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
				}
				if request.Variables.FlagName != "" {
					if request.Variables.FlagName != core.FeatureFlagGitHubDeveloperCollaboration {
						t.Errorf("unexpected flag lookup: %s", request.Variables.FlagName)
					}
					fmt.Fprintf(w, `{"data":{"result":{"name":%q,"variant":"true"}}}`, request.Variables.FlagName)
					return
				}
				if !request.Variables.IncludeGitHubConfig || !strings.Contains(request.Query, "githubSlaConfig @include(if: $includeGitHubConfig)") {
					t.Error("GitHub SLA config missing from read query")
				}
				fmt.Fprint(w, tt.response)
			}))
			defer srv.Close()

			api := Wrap(&polaris.Client{GQL: graphql.NewTestClient(srv)})
			domains, err := tt.read(t.Context(), api)
			if err != nil || len(domains) != 1 {
				t.Fatalf("got %d domains, err = %v; want one domain", len(domains), err)
			}
			if config := domains[0].ObjectSpecificConfigs.GitHubConfig; config == nil || !config.DeveloperCollaborationEnabled {
				t.Errorf("got GitHub config %+v; want Developer Collaboration enabled", config)
			}
		})
	}
}

func TestGitHubConfigFeatureFlags(t *testing.T) {
	for _, tt := range []struct {
		name             string
		actionsEnabled   bool
		flagsUnavailable bool
	}{
		{name: "BothOff"},
		{name: "ActionsOnly", actionsEnabled: true},
		{name: "FlagsUnavailable", flagsUnavailable: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var flagReads, pages atomic.Int32
			srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					Variables struct {
						After               string
						FlagName            core.FeatureFlagName
						IncludeGitHubConfig *bool
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
				}
				if name := request.Variables.FlagName; name != "" {
					flagReads.Add(1)
					if tt.flagsUnavailable {
						fmt.Fprint(w, `{"errors":[{"message":"Permission denied","extensions":{"code":403}}]}`)
						return
					}
					if name != core.FeatureFlagGitHubDeveloperCollaboration && name != core.FeatureFlagGitHubActionsProtection {
						t.Errorf("unexpected flag lookup: %s", name)
					}
					enabled := name == core.FeatureFlagGitHubActionsProtection && tt.actionsEnabled
					fmt.Fprintf(w, `{"data":{"result":{"name":%q,"variant":"%t"}}}`, name, enabled)
					return
				}

				if include := request.Variables.IncludeGitHubConfig; include == nil || *include != tt.actionsEnabled {
					t.Errorf("expected includeGitHubConfig to be %v", tt.actionsEnabled)
				}
				switch pages.Add(1) {
				case 1:
					fmt.Fprint(w, `{"data":{"result":{"nodes":[{"name":"First"}],"pageInfo":{"hasNextPage":true,"endCursor":"next"}}}}`)
				case 2:
					if request.Variables.After != "next" {
						t.Errorf("got cursor %q; want next", request.Variables.After)
					}
					fmt.Fprint(w, `{"data":{"result":{"nodes":[{"name":"Second"}]}}}`)
				default:
					t.Error("unexpected SLA page request")
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer srv.Close()

			api := Wrap(&polaris.Client{GQL: graphql.NewTestClient(srv)})
			domains, err := api.Domains(t.Context(), "")
			if err != nil || len(domains) != 2 || flagReads.Load() != 2 || pages.Load() != 2 {
				t.Fatalf("want two domains and one lookup per flag; got %d domains, %d flag reads, %d pages, err = %v", len(domains), flagReads.Load(), pages.Load(), err)
			}
		})
	}
}
