package render

import (
	"errors"
	"strings"
)

type InputError struct {
	Code      string
	Element   string
	Reference string
}

func (e *InputError) Error() string { return e.Code }
func inputError(code string) error  { return &InputError{Code: code} }
func ErrorCode(err error) string {
	var e *InputError
	if errors.As(err, &e) {
		return e.Code
	}
	return "invalid_content"
}

// DiagnosticLocation never returns credentials, queries, fragments, remote
// URLs, or arbitrary markup. Only a known element and a bounded local path.
func DiagnosticLocation(element, ref string) (string, string) {
	switch element {
	case "img", "script", "link", "element", "svg", "iframe", "object", "embed", "form", "video", "audio", "canvas", "style":
	default:
		return "", ""
	}
	ref, _, _ = strings.Cut(ref, "?")
	ref, _, _ = strings.Cut(ref, "#")
	if normalized, ok := localResource(ref); ok && len(normalized) <= 160 && !strings.ContainsAny(normalized, "<>") {
		return element, normalized
	}
	return element, ""
}
func locatedError(err error, element, ref string) error {
	var e *InputError
	if !errors.As(err, &e) {
		return err
	}
	element, ref = DiagnosticLocation(element, ref)
	return &InputError{Code: e.Code, Element: element, Reference: ref}
}
func ErrorLocation(err error) (string, string) {
	var e *InputError
	if errors.As(err, &e) {
		return DiagnosticLocation(e.Element, e.Reference)
	}
	return "", ""
}
