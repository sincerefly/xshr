package render

import "errors"

type InputError struct{ Code string }

func (e *InputError) Error() string { return e.Code }
func inputError(code string) error  { return &InputError{Code: code} }
func ErrorCode(err error) string {
	var e *InputError
	if errors.As(err, &e) {
		return e.Code
	}
	return "invalid_content"
}
