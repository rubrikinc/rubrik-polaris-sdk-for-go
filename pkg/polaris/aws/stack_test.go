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

package aws

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

type cloudFormationTestClient func(*http.Request) (*http.Response, error)

func (f cloudFormationTestClient) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestCloudFormationStackUpdate(t *testing.T) {
	const arn = "arn:aws:cloudformation:us-west-2:123456789012:stack/example/new-id"
	const template = "https://example.s3.us-west-2.amazonaws.com/template?X-Amz-Signature=example"
	describe := func(status string) string {
		return "<DescribeStacksResponse><DescribeStacksResult><Stacks><member><StackId>" + arn +
			"</StackId><StackName>example</StackName><StackStatus>" + status +
			"</StackStatus></member></Stacks></DescribeStacksResult></DescribeStacksResponse>"
	}
	failure := func(code, message string) string {
		return "<ErrorResponse><Error><Code>" + code + "</Code><Message>" + message + "</Message></Error></ErrorResponse>"
	}
	type call struct {
		action, name, response string
		httpStatus             int
	}
	for _, tc := range []struct {
		name    string
		calls   []call
		wantErr string
	}{
		{name: "ExistingStack", calls: []call{
			{"DescribeStacks", "example", describe("CREATE_COMPLETE"), 200},
			{"UpdateStack", "example", "<UpdateStackResponse><UpdateStackResult><StackId>" + arn + "</StackId></UpdateStackResult></UpdateStackResponse>", 200},
			{"DescribeStacks", arn, describe("UPDATE_COMPLETE"), 200},
		}},
		{name: "MissingStack", calls: []call{
			{"DescribeStacks", "example", failure("ValidationError", "Stack with id example does not exist"), 400},
			{"CreateStack", "example", "<CreateStackResponse><CreateStackResult><StackId>" + arn + "</StackId></CreateStackResult></CreateStackResponse>", 200},
			{"DescribeStacks", arn, describe("CREATE_COMPLETE"), 200},
		}},
		{name: "NoChanges", calls: []call{
			{"DescribeStacks", "example", describe("UPDATE_COMPLETE"), 200},
			{"UpdateStack", "example", failure("ValidationError", "No updates are to be performed."), 400},
		}},
		{name: "RedactsSignedURL", wantErr: "AWS returned AccessDenied", calls: []call{
			{"DescribeStacks", "example", describe("CREATE_COMPLETE"), 200},
			{"UpdateStack", "example", failure("AccessDenied", "Cannot read "+template), 400},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := tc.calls
			stack := &CloudFormationStack{name: "example", config: aws.Config{
				Region:      "us-west-2",
				Credentials: credentials.NewStaticCredentialsProvider("testing", "testing", ""),
				EndpointResolver: aws.EndpointResolverFunc(func(_, region string) (aws.Endpoint, error) {
					return aws.Endpoint{URL: "https://cloudformation.example.invalid", SigningRegion: region}, nil
				}),
				HTTPClient: cloudFormationTestClient(func(req *http.Request) (*http.Response, error) {
					if len(calls) == 0 {
						t.Fatal("unexpected AWS request")
					}
					want := calls[0]
					calls = calls[1:]
					if err := req.ParseForm(); err != nil {
						t.Fatal(err)
					}
					if req.Form.Get("Action") != want.action || req.Form.Get("StackName") != want.name {
						t.Fatalf("got %s for stack %s, want %s for stack %s",
							req.Form.Get("Action"), req.Form.Get("StackName"), want.action, want.name)
					}
					if want.action != "DescribeStacks" && req.Form.Get("TemplateURL") != template {
						t.Fatal("expected the original template URL in the AWS request")
					}
					return &http.Response{StatusCode: want.httpStatus, Header: http.Header{"Content-Type": {"text/xml"}},
						Body: io.NopCloser(strings.NewReader(want.response))}, nil
				}),
			}}
			err := stack.Update(t.Context(), template)
			if tc.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr) || strings.Contains(err.Error(), "X-Amz-Signature")) {
				t.Fatalf("expected %q without the signed URL, got %v", tc.wantErr, err)
			}
			if len(calls) != 0 {
				t.Fatalf("missing AWS calls: %v", calls)
			}
		})
	}
}
