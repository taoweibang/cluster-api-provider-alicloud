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

// Package ram implements RAM role bootstrap operations for clusteralicloudadm.
// It uses the alibabacloud-go/ram-20150501 SDK directly — no external CLI required.
package ram

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	ramsdk "github.com/alibabacloud-go/ram-20150501/v2/client"
	"github.com/alibabacloud-go/tea/tea"
)

// Service wraps the RAM SDK client with idempotent bootstrap operations.
type Service struct {
	client *ramsdk.Client
}

// NewService constructs a Service from environment-variable credentials.
// Requires ALIBABA_CLOUD_ACCESS_KEY_ID / ALIBABA_CLOUD_ACCESS_KEY_SECRET.
// Optional: ALIBABA_CLOUD_SECURITY_TOKEN for STS sessions.
func NewService() (*Service, error) {
	akID := os.Getenv("ALIBABA_CLOUD_ACCESS_KEY_ID")
	akSecret := os.Getenv("ALIBABA_CLOUD_ACCESS_KEY_SECRET")

	if akID == "" || akSecret == "" {
		return nil, errors.New(
			"missing credentials: set ALIBABA_CLOUD_ACCESS_KEY_ID and ALIBABA_CLOUD_ACCESS_KEY_SECRET")
	}

	cfg := &openapi.Config{
		AccessKeyId:     tea.String(akID),
		AccessKeySecret: tea.String(akSecret),
		// RAM is a global service; the endpoint does not vary by region.
		Endpoint: tea.String("ram.aliyuncs.com"),
	}
	if token := os.Getenv("ALIBABA_CLOUD_SECURITY_TOKEN"); token != "" {
		cfg.SecurityToken = tea.String(token)
	}

	client, err := ramsdk.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("creating RAM SDK client: %w", err)
	}

	return &Service{client: client}, nil
}

// CreateOrUpdateRole creates (or verifies existence of) a RAM role with the
// given name and description, then creates/updates its managed policy and
// attaches it if not already attached. Idempotent.
func (s *Service) CreateOrUpdateRole(roleName, description, policyDocument string) error {
	policyName := roleName + "-policy"

	// 1. Create role if it does not exist.
	exists, err := s.roleExists(roleName)
	if err != nil {
		return err
	}
	if exists {
		fmt.Printf("  Role %q already exists, skipping creation.\n", roleName)
	} else {
		fmt.Printf("  Creating RAM role %q...\n", roleName)
		_, err = s.client.CreateRole(&ramsdk.CreateRoleRequest{
			RoleName:                 tea.String(roleName),
			Description:              tea.String(description),
			AssumeRolePolicyDocument: tea.String(ecsTrustPolicy()),
		})
		if err != nil {
			return fmt.Errorf("CreateRole %q: %w", roleName, err)
		}
		fmt.Printf("  Created %q.\n", roleName)
	}

	// 2. Create or update the managed policy.
	policyExists, err := s.policyExists(policyName)
	if err != nil {
		return err
	}
	if policyExists {
		fmt.Printf("  Policy %q already exists — creating new version...\n", policyName)
		if err := s.pruneOldPolicyVersions(policyName); err != nil {
			return err
		}
		_, err = s.client.CreatePolicyVersion(&ramsdk.CreatePolicyVersionRequest{
			PolicyName:     tea.String(policyName),
			PolicyDocument: tea.String(policyDocument),
			SetAsDefault:   tea.Bool(true),
		})
		if err != nil {
			return fmt.Errorf("CreatePolicyVersion %q: %w", policyName, err)
		}
	} else {
		fmt.Printf("  Creating policy %q...\n", policyName)
		_, err = s.client.CreatePolicy(&ramsdk.CreatePolicyRequest{
			PolicyName:     tea.String(policyName),
			PolicyDocument: tea.String(policyDocument),
			Description:    tea.String("CAPALI managed policy for " + roleName),
		})
		if err != nil {
			return fmt.Errorf("CreatePolicy %q: %w", policyName, err)
		}
	}

	// 3. Attach if not already attached.
	attached, err := s.policyAttachedToRole(roleName, policyName)
	if err != nil {
		return err
	}
	if attached {
		fmt.Printf("  Policy %q already attached to %q.\n", policyName, roleName)
	} else {
		fmt.Printf("  Attaching %q to %q...\n", policyName, roleName)
		_, err = s.client.AttachPolicyToRole(&ramsdk.AttachPolicyToRoleRequest{
			PolicyType: tea.String("Custom"),
			PolicyName: tea.String(policyName),
			RoleName:   tea.String(roleName),
		})
		if err != nil {
			return fmt.Errorf("AttachPolicyToRole %q → %q: %w", policyName, roleName, err)
		}
	}

	return nil
}

// DeleteRole detaches and deletes the managed policy created for the role,
// then deletes the role itself. No-ops if neither exists.
func (s *Service) DeleteRole(roleName string) error {
	policyName := roleName + "-policy"

	exists, err := s.roleExists(roleName)
	if err != nil {
		return err
	}
	if !exists {
		fmt.Printf("  Role %q does not exist, skipping.\n", roleName)
		return nil
	}

	// Detach all custom policies from the role.
	fmt.Printf("  Detaching policies from %q...\n", roleName)
	resp, err := s.client.ListPoliciesForRole(&ramsdk.ListPoliciesForRoleRequest{
		RoleName: tea.String(roleName),
	})
	if err != nil {
		return fmt.Errorf("ListPoliciesForRole %q: %w", roleName, err)
	}
	if resp.Body != nil && resp.Body.Policies != nil {
		for _, p := range resp.Body.Policies.Policy {
			if tea.StringValue(p.PolicyType) != "Custom" {
				continue
			}
			_, detachErr := s.client.DetachPolicyFromRole(&ramsdk.DetachPolicyFromRoleRequest{
				PolicyType: tea.String("Custom"),
				PolicyName: p.PolicyName,
				RoleName:   tea.String(roleName),
			})
			if detachErr != nil {
				fmt.Fprintf(os.Stderr, "  WARNING: detach %q from %q: %v\n",
					tea.StringValue(p.PolicyName), roleName, detachErr)
			}
			// Delete the managed policy if it matches our naming convention.
			if tea.StringValue(p.PolicyName) == policyName {
				if err := s.deleteAllPolicyVersions(policyName); err != nil {
					fmt.Fprintf(os.Stderr, "  WARNING: pruning versions of %q: %v\n", policyName, err)
				}
				_, delErr := s.client.DeletePolicy(&ramsdk.DeletePolicyRequest{
					PolicyName: tea.String(policyName),
				})
				if delErr != nil {
					fmt.Fprintf(os.Stderr, "  WARNING: delete policy %q: %v\n", policyName, delErr)
				}
			}
		}
	}

	fmt.Printf("  Deleting role %q...\n", roleName)
	_, err = s.client.DeleteRole(&ramsdk.DeleteRoleRequest{
		RoleName: tea.String(roleName),
	})
	if err != nil {
		return fmt.Errorf("DeleteRole %q: %w", roleName, err)
	}
	fmt.Printf("  Deleted %q.\n", roleName)
	return nil
}

// RAM service internal helpers.

func (s *Service) roleExists(roleName string) (bool, error) {
	_, err := s.client.GetRole(&ramsdk.GetRoleRequest{
		RoleName: tea.String(roleName),
	})
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("GetRole %q: %w", roleName, err)
	}
	return true, nil
}

func (s *Service) policyExists(policyName string) (bool, error) {
	_, err := s.client.GetPolicy(&ramsdk.GetPolicyRequest{
		PolicyType: tea.String("Custom"),
		PolicyName: tea.String(policyName),
	})
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, fmt.Errorf("GetPolicy %q: %w", policyName, err)
	}
	return true, nil
}

func (s *Service) policyAttachedToRole(roleName, policyName string) (bool, error) {
	resp, err := s.client.ListPoliciesForRole(&ramsdk.ListPoliciesForRoleRequest{
		RoleName: tea.String(roleName),
	})
	if err != nil {
		return false, fmt.Errorf("ListPoliciesForRole %q: %w", roleName, err)
	}
	if resp.Body == nil || resp.Body.Policies == nil {
		return false, nil
	}
	for _, p := range resp.Body.Policies.Policy {
		if tea.StringValue(p.PolicyName) == policyName {
			return true, nil
		}
	}
	return false, nil
}

// pruneOldPolicyVersions deletes non-default versions to stay within the 5-version limit.
func (s *Service) pruneOldPolicyVersions(policyName string) error {
	resp, err := s.client.ListPolicyVersions(&ramsdk.ListPolicyVersionsRequest{
		PolicyType: tea.String("Custom"),
		PolicyName: tea.String(policyName),
	})
	if err != nil {
		return fmt.Errorf("ListPolicyVersions %q: %w", policyName, err)
	}
	if resp.Body == nil || resp.Body.PolicyVersions == nil {
		return nil
	}
	for _, v := range resp.Body.PolicyVersions.PolicyVersion {
		if tea.BoolValue(v.IsDefaultVersion) {
			continue
		}
		_, delErr := s.client.DeletePolicyVersion(&ramsdk.DeletePolicyVersionRequest{
			PolicyName: tea.String(policyName),
			VersionId:  v.VersionId,
		})
		if delErr != nil {
			fmt.Fprintf(os.Stderr, "  WARNING: delete policy version %q/%q: %v\n",
				policyName, tea.StringValue(v.VersionId), delErr)
		}
	}
	return nil
}

func (s *Service) deleteAllPolicyVersions(policyName string) error {
	resp, err := s.client.ListPolicyVersions(&ramsdk.ListPolicyVersionsRequest{
		PolicyType: tea.String("Custom"),
		PolicyName: tea.String(policyName),
	})
	if err != nil {
		return err
	}
	if resp.Body == nil || resp.Body.PolicyVersions == nil {
		return nil
	}
	for _, v := range resp.Body.PolicyVersions.PolicyVersion {
		if tea.BoolValue(v.IsDefaultVersion) {
			continue
		}
		_, _ = s.client.DeletePolicyVersion(&ramsdk.DeletePolicyVersionRequest{
			PolicyName: tea.String(policyName),
			VersionId:  v.VersionId,
		})
	}
	return nil
}

// isNotFound returns true for RAM "EntityNotExist" errors.
func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "EntityNotExist") ||
		strings.Contains(msg, "NoSuchEntity") ||
		strings.Contains(msg, "404")
}

// ecsTrustPolicy returns the RAM trust policy that allows the ECS service to
// assume the role — required for ECS instance RAM role association.
func ecsTrustPolicy() string {
	doc := map[string]interface{}{
		"Version": "1",
		"Statement": []map[string]interface{}{
			{
				"Action": "sts:AssumeRole",
				"Effect": "Allow",
				"Principal": map[string]interface{}{
					"Service": []string{"ecs.aliyuncs.com"},
				},
			},
		},
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return ""
	}
	return string(b)
}
