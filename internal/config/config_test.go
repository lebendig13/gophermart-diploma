package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testSecretKey = "gophermart-test-secret"

func TestParseDefaults(t *testing.T) {
	t.Setenv("RUN_ADDRESS", "")
	t.Setenv("DATABASE_URI", "")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "")
	t.Setenv("SECRET_KEY", "")

	cfg, err := Parse(nil)
	require.NoError(t, err)
	assert.Equal(t, "localhost:8080", cfg.RunAddress)
	assert.Empty(t, cfg.DatabaseURI)
	assert.Empty(t, cfg.AccrualSystemAddress)
	assert.Equal(t, DefaultSecretKey, cfg.SecretKey)
}

func TestParseDefaultsWithSecretKey(t *testing.T) {
	t.Setenv("RUN_ADDRESS", "")
	t.Setenv("DATABASE_URI", "")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "")
	t.Setenv("SECRET_KEY", testSecretKey)

	cfg, err := Parse(nil)
	require.NoError(t, err)
	assert.Equal(t, "localhost:8080", cfg.RunAddress)
	assert.Empty(t, cfg.DatabaseURI)
	assert.Empty(t, cfg.AccrualSystemAddress)
	assert.Equal(t, testSecretKey, cfg.SecretKey)
}

func TestParseFlags(t *testing.T) {
	t.Setenv("RUN_ADDRESS", "")
	t.Setenv("DATABASE_URI", "")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "")
	t.Setenv("SECRET_KEY", "")

	cfg, err := Parse([]string{"-a", ":9090", "-d", "postgres://u:p@h/db", "-r", "localhost:8081", "-s", testSecretKey})
	require.NoError(t, err)
	assert.Equal(t, ":9090", cfg.RunAddress)
	assert.Equal(t, "postgres://u:p@h/db", cfg.DatabaseURI)
	assert.Equal(t, "http://localhost:8081", cfg.AccrualSystemAddress)
	assert.Equal(t, testSecretKey, cfg.SecretKey)
}

func TestParseEnvOverridesFlags(t *testing.T) {
	t.Setenv("RUN_ADDRESS", ":7070")
	t.Setenv("DATABASE_URI", "postgresql://env/db")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "http://accrual:8080")
	t.Setenv("SECRET_KEY", "s3cret")

	cfg, err := Parse([]string{"-a", ":9090", "-r", "localhost:8081"})
	require.NoError(t, err)
	assert.Equal(t, ":7070", cfg.RunAddress)
	assert.Equal(t, "postgresql://env/db", cfg.DatabaseURI)
	assert.Equal(t, "http://accrual:8080", cfg.AccrualSystemAddress)
	assert.Equal(t, "s3cret", cfg.SecretKey)
}

func TestParseBadFlag(t *testing.T) {
	_, err := Parse([]string{"-unknown"})
	assert.Error(t, err)
}
