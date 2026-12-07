package polaris

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/log"
)

const testJWT = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNT" +
	"E2MjM5MDIyLCJleHAiOjE5MTM4ODA5OTl9.og3Lk43zo-gCS4pns3KqMO01Cgh2FH7F-u81T6FaxTk"

func TestNewClientTokenCacheEnvOverride(t *testing.T) {
	dropEnvs(t, keyTokenCache, keyTokenCacheDir, keyTokenCacheSecret)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/client_token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"client_id": "id", "access_token": testJWT})
	})
	mux.HandleFunc("/api/graphql", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"deploymentVersion":"v20260101"}}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	testCases := []struct {
		name      string
		env       string
		enable    bool
		wantCache bool
	}{
		{name: "Unset", enable: true, wantCache: true},
		{name: "False", env: "false", enable: true, wantCache: false},
		{name: "Zero", env: "0", enable: true, wantCache: false},
		{name: "True", env: "true", enable: false, wantCache: true},
		{name: "Invalid", env: "maybe", enable: true, wantCache: true},
		{name: "InvalidDisabled", env: "maybe", enable: false, wantCache: false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv(keyTokenCache, testCase.env)

			account, err := ServiceAccountFromText(toText(serviceAccount{AccessTokenURI: srv.URL + "/api/client_token"}), true)
			if err != nil {
				t.Fatal(err)
			}

			dir := t.TempDir()
			client, err := NewClientWithLoggerAndCacheParams(account, CacheParams{Enable: testCase.enable, Dir: dir}, log.DiscardLogger{})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := client.GQL.DeploymentVersion(t.Context()); err != nil {
				t.Fatal(err)
			}

			files, err := filepath.Glob(filepath.Join(dir, "token-*"))
			if err != nil {
				t.Fatal(err)
			}
			if gotCache := len(files) > 0; gotCache != testCase.wantCache {
				t.Fatalf("RUBRIK_TOKEN_CACHE=%q, CacheParams.Enable=%t: token cached = %t, want %t",
					testCase.env, testCase.enable, gotCache, testCase.wantCache)
			}
		})
	}
}
