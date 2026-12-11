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

// Package polaris contains code to interact with the RSC platform on a high
// level. Relies on the graphql package for low level queries.
package polaris

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/internal/env"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/log"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/token"
)

const (
	// Client environmental variables.
	keyLogLevel         = "RUBRIK_LOGLEVEL"
	keyTokenCache       = "RUBRIK_TOKEN_CACHE"
	keyTokenCacheDir    = "RUBRIK_TOKEN_CACHE_DIR"
	keyTokenCacheSecret = "RUBRIK_TOKEN_CACHE_SECRET"
)

// TokenCache is used to configure the token cache. When passed to
// NewClientWithParams, a nil *TokenCache enables the token cache using the
// default directory and secret. Dir and Secret must not be set when Enable is
// false.
//
// Note, if the user account or service account has environment variable
// override enabled, the token cache values can be overridden.
type TokenCache struct {
	Enable bool   // Enable the token cache.
	Dir    string // Directory to store the cached tokens in.
	Secret string // Secret to encrypt the cached tokens with.
}

// CacheParams is used to configure the token cache.
//
// Deprecated: use TokenCache.
type CacheParams = TokenCache

// Client is used to make calls to the RSC platform.
type Client struct {
	Account Account
	GQL     *graphql.Client
}

// NewClient returns a new Client for the specified Account. To customize the
// client, use NewClientWithParams.
//
// The client will cache authentication tokens by default, this behavior can be
// overridden by setting the environment variable RUBRIK_TOKEN_CACHE to
// false, given that the account specified allows environment variable
// overrides.
func NewClient(account Account) (*Client, error) {
	return NewClientWithParams(account, Params{})
}

// NewClientWithCacheParams returns a new Client for the specified Account.
//
// Note, the cache parameters specified can be overridden by environmental
// variables if the specified account allows environment variable overrides.
//
// Deprecated: use NewClientWithParams.
func NewClientWithCacheParams(account Account, tokenCache TokenCache) (*Client, error) {
	// Dir and secret were silently ignored when the token cache was
	// disabled, clear them to pass the validation in NewClientWithParams.
	if !tokenCache.Enable {
		tokenCache = TokenCache{}
	}
	return NewClientWithParams(account, Params{
		TokenCache: &tokenCache,
	})
}

// NewClientWithLogger returns a new Client for the specified Account.
//
// The client will cache authentication tokens by default, this behavior can be
// overridden by setting the environment variable RUBRIK_TOKEN_CACHE to
// false, given that the account specified allows environment variable
// overrides.
//
// Deprecated: use NewClientWithParams.
func NewClientWithLogger(account Account, logger log.Logger) (*Client, error) {
	return NewClientWithParams(account, Params{
		Logger: logger,
	})
}

// NewClientWithLoggerAndCacheParams returns a new Client for the specified
// Account.
//
// Note, the cache parameters specified can be overridden by environmental
// variables if the specified account allows environment variable overrides.
//
// Deprecated: use NewClientWithParams.
func NewClientWithLoggerAndCacheParams(account Account, tokenCache TokenCache, logger log.Logger) (*Client, error) {
	// Dir and secret were silently ignored when the token cache was
	// disabled, clear them to pass the validation in NewClientWithParams.
	if !tokenCache.Enable {
		tokenCache = TokenCache{}
	}
	return NewClientWithParams(account, Params{
		Logger:     logger,
		TokenCache: &tokenCache,
	})
}

// Params holds the parameters used to create a new Client.
type Params struct {
	// HTTPClient is used for all requests made to RSC, both token requests
	// and GraphQL requests. For GraphQL requests the client is copied and its
	// transport is wrapped to add authentication, the client passed in is not
	// modified. If the client's transport is nil, http.DefaultTransport is
	// used. If nil, http.DefaultClient is used.
	HTTPClient *http.Client

	// Logger is used for logging. If nil, log.DiscardLogger is used.
	Logger log.Logger

	// TokenCache configures the token cache. If nil, the token cache is
	// enabled using the default directory and secret. To disable the token
	// cache, pass a TokenCache with Enable set to false. Dir and Secret must
	// not be set when Enable is false.
	TokenCache *TokenCache
}

// NewClientWithParams returns a new Client for the specified Account, using
// the given parameters. The zero value of Params gives the same client as
// NewClient.
//
// Note, the cache parameters specified can be overridden by environmental
// variables if the specified account allows environment variable overrides.
func NewClientWithParams(account Account, params Params) (*Client, error) {
	if params.HTTPClient == nil {
		params.HTTPClient = http.DefaultClient
	}
	if params.Logger == nil {
		params.Logger = log.DiscardLogger{}
	}
	cacheParams := TokenCache{Enable: true}
	if params.TokenCache != nil {
		cacheParams = *params.TokenCache
		if !cacheParams.Enable && (cacheParams.Dir != "" || cacheParams.Secret != "") {
			return nil, errors.New("token cache dir and secret require the token cache to be enabled")
		}
	}

	if account.allowEnvOverride() {
		if name, val := env.Lookup(keyTokenCache); val != "" {
			b, err := strconv.ParseBool(val)
			if err != nil {
				return nil, fmt.Errorf("failed to parse %s: %s", name, err)
			}
			cacheParams.Enable = b
		}
		if val := env.Get(keyTokenCacheDir); val != "" {
			cacheParams.Dir = val
		}
		if val := env.Get(keyTokenCacheSecret); val != "" {
			cacheParams.Secret = val
		}
	}

	var tokenSource token.Source
	switch account := account.(type) {
	case *ServiceAccount:
		tokenSource = token.NewServiceAccountSourceWithLogger(
			params.HTTPClient, account.TokenURL(), account.ClientID, account.ClientSecret, params.Logger)
	case *UserAccount:
		tokenSource = token.NewUserSourceWithLogger(
			params.HTTPClient, account.TokenURL(), account.Username, account.Password, params.Logger)
	default:
		return nil, errors.New("invalid account type")
	}

	if cacheParams.Enable {
		cacheDir := os.TempDir()
		if cacheParams.Dir != "" {
			cacheDir = cacheParams.Dir
		}

		// When a custom secret is used, we append the custom secret to the
		// suffix material to ensure the token is written to separate file,
		// since it/ will be encrypted with the custom secret.
		keyMaterial := account.cacheKeyMaterial()
		suffixMaterial := account.cacheSuffixMaterial()
		if cacheParams.Secret != "" {
			keyMaterial = cacheParams.Secret
			suffixMaterial += cacheParams.Secret
		}

		var err error
		tokenSource, err = token.NewCacheWithDir(tokenSource, cacheDir, keyMaterial, suffixMaterial)
		if err != nil {
			return nil, fmt.Errorf("failed to create token cache: %s", err)
		}
	}

	return &Client{
		Account: account,
		GQL: graphql.NewClientWithParams(account.APIURL(), tokenSource, graphql.Params{
			HTTPClient: params.HTTPClient,
			Logger:     params.Logger,
		}),
	}, nil
}

// SetLogger sets the logger to use.
func (c *Client) SetLogger(logger log.Logger) {
	c.GQL.SetLogger(logger)
}

// SetLogLevelFromEnv sets the log level of the logger to the log level
// specified in the RUBRIK_LOGLEVEL environment variable.
func SetLogLevelFromEnv(logger log.Logger) error {
	level := env.Get(keyLogLevel)
	if level == "" {
		return nil
	}
	if strings.ToLower(level) == "off" {
		level = "fatal"
	}

	l, err := log.ParseLogLevel(level)
	if err != nil {
		return fmt.Errorf("failed to parse log level: %s", err)
	}
	logger.SetLogLevel(l)

	return nil
}
