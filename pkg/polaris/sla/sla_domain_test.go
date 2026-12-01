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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/internal/handler"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
)

func TestGitHubSLAConfig(t *testing.T) {
	for _, tt := range []struct {
		name string
		flag core.FeatureFlagName
	}{
		{name: "BothOff"},
		{name: "DeveloperCollaboration", flag: core.FeatureFlagGitHubDeveloperCollaboration},
		{name: "ActionsOnly", flag: core.FeatureFlagGitHubActionsProtection},
	} {
		t.Run(tt.name, func(t *testing.T) {
			id := uuid.New()
			enabled := tt.flag != ""
			srv := httptest.NewServer(handler.GraphQL(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					Variables struct {
						FlagName            core.FeatureFlagName
						IncludeGitHubConfig *bool
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
					return
				}
				if flag := request.Variables.FlagName; flag != "" {
					fmt.Fprintf(w, `{"data":{"result":{"name":%q,"variant":"%t"}}}`, flag, flag == tt.flag)
					return
				}

				include := request.Variables.IncludeGitHubConfig
				if enabled {
					if include == nil || !*include {
						t.Error("includeGitHubConfig must be true")
					}
					fmt.Fprintf(w, `{"data":{"result":{"id":%q,"objectSpecificConfigs":{"githubSlaConfig":{"isDeveloperCollaborationEnabled":true}}}}}`, id)
				} else {
					if include != nil {
						t.Error("includeGitHubConfig must be omitted")
					}
					fmt.Fprintf(w, `{"data":{"result":{"id":%q}}}`, id)
				}
			}))
			defer srv.Close()

			domain, err := Wrap(&polaris.Client{GQL: graphql.NewTestClient(srv)}).DomainByID(t.Context(), id)
			if err != nil {
				t.Fatal(err)
			}
			config := domain.ObjectSpecificConfigs.GitHubConfig
			if (config != nil) != enabled || (config != nil && !config.DeveloperCollaborationEnabled) {
				t.Errorf("unexpected GitHub SLA config: %+v", config)
			}
		})
	}
}
