package validator_test

import (
	"regexp"
	"testing"

	"github.com/gurch101/goweb/internal/assert"
	"github.com/gurch101/goweb/internal/platform/validator"
)

func TestValidatorCheckStoresFirstErrorForField(t *testing.T) {
	t.Parallel()

	v := validator.New()
	v.Check(false, "email", "is required")
	v.Check(false, "email", "is invalid")

	assert.False(t, v.Valid())
	assert.Equal(t, v.FieldErrors["email"], "is required")
}

func TestValidatorHelpers(t *testing.T) {
	t.Parallel()

	assert.True(t, validator.NotBlank(" name "))
	assert.False(t, validator.NotBlank(" \t\n "))
	assert.True(t, validator.Matches("abc-123", regexp.MustCompile(`^[a-z]+-\d+$`)))
	assert.False(t, validator.Matches("abc", regexp.MustCompile(`^\d+$`)))
}
