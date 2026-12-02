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

package access

import (
	"context"
	"encoding/json"

	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/log"
)

// Operation represents an RSC role permission operation.
type Operation string

const (
	// OperationViewCluster grants visibility of clusters. RSC automatically
	// grants OperationViewClusterReference alongside it, so the two must always
	// be granted together.
	OperationViewCluster Operation = "VIEW_CLUSTER"

	// OperationViewClusterReference grants visibility of cluster references. RSC
	// automatically grants this alongside OperationViewCluster, so the two must
	// always be granted together.
	OperationViewClusterReference Operation = "VIEW_CLUSTER_REFERENCE"

	// OperationExportDataClassGlobal grants downloading of data classification
	// results. RSC automatically grants OperationViewDataClassGlobal alongside
	// it, so OperationViewDataClassGlobal must be granted whenever this is.
	OperationExportDataClassGlobal Operation = "EXPORT_DATA_CLASS_GLOBAL"

	// OperationViewDataClassGlobal grants visibility of data classification
	// results. RSC automatically grants this alongside
	// OperationExportDataClassGlobal. It may be granted on its own.
	OperationViewDataClassGlobal Operation = "VIEW_DATA_CLASS_GLOBAL"
)

// ApplicableRootScope represents the objects under an applicable root on which
// an operation may be granted.
type ApplicableRootScope string

const (
	// RootScopeSelfOnly means only the root object itself.
	RootScopeSelfOnly ApplicableRootScope = "SELF_ONLY"

	// RootScopeSelfAndDescendants means the root object and all of its
	// descendants.
	RootScopeSelfAndDescendants ApplicableRootScope = "SELF_AND_DESCENDANTS"

	// RootScopeDescendantsOnly means the descendants of the root, not the root
	// itself.
	RootScopeDescendantsOnly ApplicableRootScope = "DESCENDANTS_ONLY"

	// RootScopeCurrentOrgOnly means only the caller's org object under the
	// organization root.
	RootScopeCurrentOrgOnly ApplicableRootScope = "CURRENT_ORG_ONLY"
)

// ApplicableRoot represents a hierarchy root on which an operation may be
// granted.
type ApplicableRoot struct {
	RootID string              `json:"rootId"`
	Scope  ApplicableRootScope `json:"scope"`
}

// ApplicableRootsForOperation returns the hierarchy roots on which the
// specified operation may be granted in the caller's org. An empty slice means
// the operation has no root restriction.
func ApplicableRootsForOperation(ctx context.Context, gql *graphql.Client, operation Operation) ([]ApplicableRoot, error) {
	gql.Log().Print(log.Trace)

	query := allApplicableRootsForOperationQuery
	buf, err := gql.Request(ctx, query, struct {
		Operation Operation `json:"operation"`
	}{Operation: operation})
	if err != nil {
		return nil, graphql.RequestError(query, err)
	}

	var payload struct {
		Data struct {
			Result []ApplicableRoot `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(buf, &payload); err != nil {
		return nil, graphql.UnmarshalError(query, err)
	}

	return payload.Data.Result, nil
}
