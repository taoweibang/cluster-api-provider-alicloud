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
	"os"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/aliyun/credentials-go/credentials"
	"github.com/pkg/errors"
)

const (
	envAccessKeyID     = "ALIBABA_CLOUD_ACCESS_KEY_ID"
	envAccessKeySecret = "ALIBABA_CLOUD_ACCESS_KEY_SECRET"
	envSecurityToken   = "ALIBABA_CLOUD_SECURITY_TOKEN"
)

// NewOpenAPIConfigFromEnv builds an openapi.Config from environment variables for the given region.
// Used when AliCloudClusterControllerIdentity is referenced (controller principal).
// If static credentials are unset, falls back to the ECS instance RAM role via the metadata service
// (same idea as CAPA using EC2 instance profiles on the management cluster).
func NewOpenAPIConfigFromEnv(region string) (*openapi.Config, error) {
	return NewOpenAPIConfigFromEnvWithECSMetadata(region, "")
}

// NewOpenAPIConfigFromEnvWithECSMetadata is like NewOpenAPIConfigFromEnv but allows an optional
// ECS RAM role name from AliCloudClusterControllerIdentity.spec.ecsMetadataRoleName.
// When ecsMetadataRoleName is empty, the credentials provider discovers the attached role from metadata.
func NewOpenAPIConfigFromEnvWithECSMetadata(region, ecsMetadataRoleName string) (*openapi.Config, error) {
	ak := os.Getenv(envAccessKeyID)
	sk := os.Getenv(envAccessKeySecret)
	if ak == "" || sk == "" {
		return newOpenAPIConfigFromECSMetadata(region, ecsMetadataRoleName)
	}
	token := os.Getenv(envSecurityToken)
	if token == "" {
		token = os.Getenv("ALICLOUD_SECURITY_TOKEN")
	}
	return newOpenAPIConfig(region, ak, sk, token)
}

func newOpenAPIConfigFromECSMetadata(region, roleName string) (*openapi.Config, error) {
	if region == "" {
		return nil, errors.New("region is required")
	}
	cfg := &credentials.Config{
		Type: tea.String("ecs_ram_role"),
	}
	if roleName != "" {
		cfg.RoleName = tea.String(roleName)
	}
	cred, err := credentials.NewCredential(cfg)
	if err != nil {
		return nil, errors.Wrap(err, "no static credentials in env and failed to init ECS RAM role credential provider")
	}
	openCfg := &openapi.Config{
		RegionId:   tea.String(region),
		Credential: cred,
	}
	return openCfg, nil
}

func newOpenAPIConfig(region, ak, sk, securityToken string) (*openapi.Config, error) {
	if region == "" {
		return nil, errors.New("region is required")
	}
	cfg := &openapi.Config{
		AccessKeyId:     tea.String(ak),
		AccessKeySecret: tea.String(sk),
		RegionId:        tea.String(region),
	}
	if securityToken != "" {
		cfg.SecurityToken = tea.String(securityToken)
	}
	return cfg, nil
}

// NewOpenAPIConfig is an alias for NewOpenAPIConfigFromEnv for backward compatibility.
// Deprecated: use NewOpenAPIConfigFromEnv or identity resolution via ClusterScope.OpenAPIConfig.
func NewOpenAPIConfig(region string) (*openapi.Config, error) {
	return NewOpenAPIConfigFromEnv(region)
}
