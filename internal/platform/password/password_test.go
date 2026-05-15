package password

import (
	"strings"
	"testing"

	"github.com/gurch101/goweb/internal/assert"
)

func TestHashAndVerify(t *testing.T) {
	t.Parallel()

	encoded, err := Hash("correct horse battery staple")
	assert.Nil(t, err)
	assert.True(t, Verify("correct horse battery staple", encoded))
	assert.False(t, Verify("wrong", encoded))

	parts := strings.Split(encoded, "$")
	assert.Equal(t, len(parts), 4)
	assert.Equal(t, parts[0], "pbkdf2_sha256")
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	t.Parallel()

	cases := []string{
		"",
		"bcrypt$1$salt$hash",
		"pbkdf2_sha256$0$salt$hash",
		"pbkdf2_sha256$bad$salt$hash",
		"pbkdf2_sha256$1$%%%$hash",
		"pbkdf2_sha256$1$c2FsdA$%%%",
	}

	for _, encoded := range cases {
		assert.False(t, Verify("password", encoded))
	}
}

func TestPBKDF2DerivesRequestedKeyLength(t *testing.T) {
	t.Parallel()

	key := pbkdf2([]byte("password"), []byte("salt"), 2, 48)
	assert.Equal(t, len(key), 48)
	assert.NotEqual(t, string(key), string(pbkdf2([]byte("password"), []byte("other"), 2, 48)))
}
