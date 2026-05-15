package main

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"
)

var slugRX = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)

func validateRequired(values map[string]string) error {
	for name, value := range values {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", name)
		}
	}
	return nil
}

func validateEmail(value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("email is required")
	}
	if _, err := mail.ParseAddress(value); err != nil {
		return fmt.Errorf("email is invalid")
	}
	return nil
}

func validatePassword(value string) error {
	if len(value) < 12 {
		return fmt.Errorf("password must be at least 12 characters")
	}
	return nil
}

func validateSlug(value string) error {
	if !slugRX.MatchString(value) {
		return fmt.Errorf("slug must be 3-64 lowercase letters, numbers, or hyphens")
	}
	return nil
}

func validateTeamRole(value string) error {
	switch value {
	case "owner", "admin", "member":
		return nil
	default:
		return fmt.Errorf("role is invalid")
	}
}
