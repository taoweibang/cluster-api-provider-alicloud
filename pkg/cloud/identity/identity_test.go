package identity

import (
	"os"
	"testing"

	. "github.com/onsi/gomega"
)

func TestNewOpenAPIConfigFallsBackToECSMetadataWhenEnvUnset(t *testing.T) {
	g := NewWithT(t)

	origAK := os.Getenv(envAccessKeyID)
	origSK := os.Getenv(envAccessKeySecret)
	defer func() {
		_ = os.Setenv(envAccessKeyID, origAK)
		_ = os.Setenv(envAccessKeySecret, origSK)
	}()

	_ = os.Unsetenv(envAccessKeyID)
	_ = os.Unsetenv(envAccessKeySecret)

	cfg, err := NewOpenAPIConfig("cn-hangzhou")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(cfg).NotTo(BeNil())
	g.Expect(*cfg.RegionId).To(Equal("cn-hangzhou"))
	g.Expect(cfg.Credential).NotTo(BeNil())
}

func TestNewOpenAPIConfigFromEnvWithECSMetadataExplicitRoleName(t *testing.T) {
	g := NewWithT(t)

	origAK := os.Getenv(envAccessKeyID)
	origSK := os.Getenv(envAccessKeySecret)
	defer func() {
		_ = os.Setenv(envAccessKeyID, origAK)
		_ = os.Setenv(envAccessKeySecret, origSK)
	}()
	_ = os.Unsetenv(envAccessKeyID)
	_ = os.Unsetenv(envAccessKeySecret)

	cfg, err := NewOpenAPIConfigFromEnvWithECSMetadata("cn-shanghai", "my-ecs-ram-role")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(cfg).NotTo(BeNil())
	g.Expect(*cfg.RegionId).To(Equal("cn-shanghai"))
	g.Expect(cfg.Credential).NotTo(BeNil())
}

func TestNewOpenAPIConfigSuccess(t *testing.T) {
	g := NewWithT(t)

	origAK := os.Getenv(envAccessKeyID)
	origSK := os.Getenv(envAccessKeySecret)
	origToken := os.Getenv(envSecurityToken)
	defer func() {
		os.Setenv(envAccessKeyID, origAK)
		os.Setenv(envAccessKeySecret, origSK)
		if origToken != "" {
			os.Setenv(envSecurityToken, origToken)
		} else {
			os.Unsetenv(envSecurityToken)
		}
	}()

	os.Setenv(envAccessKeyID, "test-ak")
	os.Setenv(envAccessKeySecret, "test-sk")
	os.Unsetenv(envSecurityToken)

	config, err := NewOpenAPIConfig("cn-shanghai")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(config).NotTo(BeNil())
	g.Expect(*config.AccessKeyId).To(Equal("test-ak"))
	g.Expect(*config.AccessKeySecret).To(Equal("test-sk"))
	g.Expect(*config.RegionId).To(Equal("cn-shanghai"))
	g.Expect(config.SecurityToken).To(BeNil())
}

func TestNewOpenAPIConfigWithSecurityToken(t *testing.T) {
	g := NewWithT(t)

	origAK := os.Getenv(envAccessKeyID)
	origSK := os.Getenv(envAccessKeySecret)
	origToken := os.Getenv(envSecurityToken)
	defer func() {
		os.Setenv(envAccessKeyID, origAK)
		os.Setenv(envAccessKeySecret, origSK)
		if origToken != "" {
			os.Setenv(envSecurityToken, origToken)
		} else {
			os.Unsetenv(envSecurityToken)
		}
	}()

	os.Setenv(envAccessKeyID, "test-ak")
	os.Setenv(envAccessKeySecret, "test-sk")
	os.Setenv(envSecurityToken, "test-token")

	config, err := NewOpenAPIConfig("cn-hangzhou")
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(config.SecurityToken).NotTo(BeNil())
	g.Expect(*config.SecurityToken).To(Equal("test-token"))
}
