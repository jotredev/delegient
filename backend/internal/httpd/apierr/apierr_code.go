package apierr

import "errors"

// IsCode reports whether err is, or wraps, an Error with this code.
func IsCode(err error, code string) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Code == code
}
