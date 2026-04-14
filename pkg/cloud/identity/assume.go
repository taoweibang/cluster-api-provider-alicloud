/*
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package identity

import (
	"strings"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	stssdk "github.com/alibabacloud-go/sts-20150401/v2/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/pkg/errors"

	infrav1 "sigs.k8s.io/cluster-api-provider-alicloud/v2/api/v1beta2"
)

// assumeRAMRole calls Alibaba STS AssumeRole using source permanent credentials.
func assumeRAMRole(source *openapi.Config, region string, role *infrav1.AliCloudClusterRoleIdentity) (*openapi.Config, error) {
	if source == nil {
		return nil, errors.New("source config is nil")
	}
	if role.Spec.RoleARN == "" {
		return nil, errors.New("roleARN is required")
	}

	stsCfg := &openapi.Config{
		AccessKeyId:     source.AccessKeyId,
		AccessKeySecret: source.AccessKeySecret,
		RegionId:        tea.String(region),
	}
	if source.SecurityToken != nil {
		stsCfg.SecurityToken = source.SecurityToken
	}

	stsClient, err := stssdk.NewClient(stsCfg)
	if err != nil {
		return nil, errors.Wrap(err, "creating STS client")
	}

	sessionName := role.Spec.SessionName
	if sessionName == "" {
		sessionName = defaultRoleSessionName(role.Name)
	}
	sessionName = sanitizeRoleSessionName(sessionName)

	duration := int64(role.Spec.DurationSeconds)
	if duration == 0 {
		duration = 3600
	}
	if duration < 900 {
		duration = 900
	}

	req := &stssdk.AssumeRoleRequest{
		RoleArn:         tea.String(role.Spec.RoleARN),
		RoleSessionName: tea.String(sessionName),
		DurationSeconds: tea.Int64(duration),
	}

	resp, err := stsClient.AssumeRole(req)
	if err != nil {
		return nil, errors.Wrap(err, "STS AssumeRole")
	}

	if resp == nil || resp.Body == nil || resp.Body.Credentials == nil {
		return nil, errors.New("STS AssumeRole returned empty credentials")
	}
	creds := resp.Body.Credentials
	if tea.StringValue(creds.AccessKeyId) == "" || tea.StringValue(creds.AccessKeySecret) == "" {
		return nil, errors.New("STS AssumeRole returned incomplete credentials")
	}
	out := &openapi.Config{
		AccessKeyId:     creds.AccessKeyId,
		AccessKeySecret: creds.AccessKeySecret,
		RegionId:        tea.String(region),
	}
	if creds.SecurityToken != nil && tea.StringValue(creds.SecurityToken) != "" {
		out.SecurityToken = creds.SecurityToken
	}
	return out, nil
}

const defaultCapaliSessionName = "capali-session"

func defaultRoleSessionName(roleName string) string {
	if roleName == "" {
		return defaultCapaliSessionName
	}
	return sanitizeRoleSessionName("capali-" + roleName)
}

// RAM requires RoleSessionName length 2–32.
func sanitizeRoleSessionName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return defaultCapaliSessionName
	}
	if len(s) > 32 {
		return s[:32]
	}
	if len(s) < 2 {
		return defaultCapaliSessionName
	}
	return s
}
