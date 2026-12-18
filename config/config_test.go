package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validTestConfig = `app:
  env: dev
mysql:
  user: root
  database: mall
jwt:
  secret: "01234567890123456789012345678901"
  issuer: mall
`

func writeTestConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestLoadTrustedProxiesFromEnv(t *testing.T) {
	t.Setenv("MALL_APP_ENV", "dev")
	t.Setenv("MALL_SERVER_TRUSTED_PROXIES", "172.16.0.0/12")
	cfg, err := Load(writeTestConfig(t, validTestConfig))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(cfg.Server.TrustedProxies) != 1 || cfg.Server.TrustedProxies[0] != "172.16.0.0/12" {
		t.Fatalf("trusted proxies = %#v, want [172.16.0.0/12]", cfg.Server.TrustedProxies)
	}
}

func TestLoadEnvironmentOnlyConfigKeys(t *testing.T) {
	t.Setenv("MALL_APP_ENV", "dev")
	t.Setenv("MALL_MYSQL_USER", "env-user")
	t.Setenv("MALL_MYSQL_DATABASE", "env-db")
	t.Setenv("MALL_JWT_SECRET", "01234567890123456789012345678901")
	t.Setenv("MALL_JWT_ISSUER", "env-issuer")
	t.Setenv("MALL_LOG_FILENAME", "")
	t.Setenv("MALL_PAYMENT_MOCK_PAY_ENABLED", "false")

	cfg, err := Load(writeTestConfig(t, "app:\n  env: dev\n"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.MySQL.User != "env-user" || cfg.MySQL.Database != "env-db" {
		t.Fatalf("MySQL env values not loaded: user=%q database=%q", cfg.MySQL.User, cfg.MySQL.Database)
	}
	if cfg.JWT.Secret != "01234567890123456789012345678901" || cfg.JWT.Issuer != "env-issuer" {
		t.Fatalf("JWT env values not loaded: issuer=%q secret length=%d", cfg.JWT.Issuer, len(cfg.JWT.Secret))
	}
	if cfg.Log.Filename != "" {
		t.Fatalf("empty env should disable file logging, got filename=%q", cfg.Log.Filename)
	}
	if cfg.Payment.MockPayEnabled {
		t.Fatal("MALL_PAYMENT_MOCK_PAY_ENABLED=false should disable mock pay")
	}
}

func TestLoadTrustedProxiesFromEnvOnly(t *testing.T) {
	t.Setenv("MALL_APP_ENV", "dev")
	t.Setenv("MALL_MYSQL_USER", "env-user")
	t.Setenv("MALL_MYSQL_DATABASE", "env-db")
	t.Setenv("MALL_JWT_SECRET", "01234567890123456789012345678901")
	t.Setenv("MALL_SERVER_TRUSTED_PROXIES", "172.16.0.0/12")
	cfg, err := Load(writeTestConfig(t, "app:\n  env: dev\n"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(cfg.Server.TrustedProxies) != 1 || cfg.Server.TrustedProxies[0] != "172.16.0.0/12" {
		t.Fatalf("trusted proxies = %#v, want [172.16.0.0/12]", cfg.Server.TrustedProxies)
	}
}

func TestProductionRejectsMockPay(t *testing.T) {
	t.Setenv("MALL_APP_ENV", "prod")
	t.Setenv("MALL_PAYMENT_MOCK_PAY_ENABLED", "true")
	content := strings.Replace(validTestConfig, "env: dev", "env: prod", 1)
	_, err := Load(writeTestConfig(t, content))
	if err == nil || !strings.Contains(err.Error(), "mock_pay_enabled") {
		t.Fatalf("Load() error = %v, want prod mock_pay_enabled rejection", err)
	}
}

func TestRejectsInvalidTrustedProxyFromEnv(t *testing.T) {
	t.Setenv("MALL_APP_ENV", "dev")
	t.Setenv("MALL_SERVER_TRUSTED_PROXIES", "not-an-ip")
	// YAML 没有 trusted_proxies；失败必须来自环境变量的解析/校验。
	_, err := Load(writeTestConfig(t, validTestConfig))
	if err == nil || !strings.Contains(err.Error(), "trusted_proxies") {
		t.Fatalf("Load() error = %v, want trusted_proxies rejection", err)
	}
}
