package auth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testSecret = []byte("test-secret")

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("pass123")
	require.NoError(t, err)
	assert.NotEqual(t, "pass123", hash, "пароль не должен храниться в открытом виде")

	assert.True(t, CheckPassword(hash, "pass123"))
	assert.False(t, CheckPassword(hash, "wrong"))
	assert.False(t, CheckPassword("not-a-bcrypt-hash", "pass123"))
}

func TestBuildAndParseToken(t *testing.T) {
	token, err := BuildToken(testSecret, 42, time.Hour)
	require.NoError(t, err)

	userID, err := ParseToken(testSecret, token)
	require.NoError(t, err)
	assert.Equal(t, int64(42), userID)
}

func TestParseTokenErrors(t *testing.T) {
	expired, err := BuildToken(testSecret, 1, -time.Minute)
	require.NoError(t, err)

	otherKey, err := BuildToken([]byte("other-secret"), 1, time.Hour)
	require.NoError(t, err)

	tests := []struct {
		name  string
		token string
	}{
		{name: "empty", token: ""},
		{name: "garbage", token: "not.a.jwt"},
		{name: "expired", token: expired},
		{name: "wrong secret", token: otherKey},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseToken(testSecret, tt.token)
			assert.ErrorIs(t, err, ErrInvalidToken)
		})
	}
}
