package auth

import "errors"

func ValidatePasswordStrength(password string) error {
    if len(password) < 8 {
        return errors.New("password must be at least 8 characters")
    }
    // Optional: check for uppercase, lowercase, digit
    return nil
}
