package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/sincerefly/xshr/internal/render"
	"io"
)

type CommandError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Detail    string `json:"detail,omitempty"`
	Status    int    `json:"status,omitempty"`
	Element   string `json:"element,omitempty"`
	Reference string `json:"reference,omitempty"`
}

func (e *CommandError) Error() string {
	msg := e.Code + ": " + e.Message
	if e.Element != "" {
		msg += " (" + e.Element
		if e.Reference != "" {
			msg += ": " + e.Reference
		}
		msg += ")"
	}
	return msg
}

var advice = map[string]string{
	"unauthorized":                   "Configure the publishing token.",
	"forbidden":                      "Check the space and its token.",
	"not_found":                      "Check the share ID and expiry.",
	"revision_conflict":              "Fetch the latest revision and review changes before retrying.",
	"revision_required":              "Supply the expected revision.",
	"insufficient_storage":           "Ask the operator to free disk space.",
	"rate_limited":                   "Wait before retrying.",
	"upload_busy":                    "Wait for ongoing uploads to finish.",
	"upload_limit":                   "Reduce the upload size.",
	"manifest_limit":                 "Reduce the manifest size.",
	"invalid_cursor":                 "Restart listing without a cursor.",
	"invalid_manifest":               "Review the dry-run file list and upload limits.",
	"invalid_multipart":              "Check client and server compatibility.",
	"missing_manifest":               "Check client and server compatibility.",
	"invalid_file":                   "Check the file size and contents.",
	"invalid_ttl":                    "Choose a TTL supported by the space.",
	"invalid_template":               "Use a template reported by doctor.",
	"invalid_style":                  "Use a style reported by doctor.",
	"standalone_requires_style_none": "Use style none with standalone HTML.",
	"missing_presentation_file":      "Supply the required presentation source.",
	"invalid_presentation_file":      "Review the presentation source and size.",
	"invalid_presentation":           "Review the layout and CSS.",
	"unexpected_part":                "Check client and server compatibility.",
	"unexpected_presentation_part":   "Check client and server compatibility.",
	"extra_part":                     "Check client and server compatibility.",
	"render_failed":                  "Check the input content and presentation.",
	"operation_failed":               "Check server health and logs.",
}

var renderAdvice = map[string]string{
	"unsupported_element":            "Use supported semantic HTML elements or template none for a standalone page.",
	"unsupported_link":               "Use a local path, fragment, HTTP, HTTPS or mailto link.",
	"unsupported_image_reference":    "Use an image path within the entry directory; remote images and unsafe paths are not supported.",
	"unsupported_image_type":         "Use PNG, JPEG, GIF or WebP.",
	"unsupported_resource_reference": "Use local resources; remote scripts and stylesheets are not supported.",
	"missing_resource":               "A referenced local resource is missing; review the upload file list.",
	"resource_too_large":             "Reduce the referenced resource size.",
	"invalid_content":                "Check the input content and presentation.",
}

func serverError(status int, b []byte) error {
	var response struct {
		Error struct {
			Code      string `json:"code"`
			Detail    string `json:"detail"`
			Element   string `json:"element"`
			Reference string `json:"reference"`
		} `json:"error"`
	}
	_ = json.Unmarshal(b, &response)
	if msg, ok := advice[response.Error.Code]; ok {
		detail := ""
		element, ref := "", ""
		if response.Error.Code == "render_failed" {
			if advice, ok := renderAdvice[response.Error.Detail]; ok {
				detail = response.Error.Detail
				msg = advice
				element, ref = render.DiagnosticLocation(response.Error.Element, response.Error.Reference)
			}
		}
		return &CommandError{Code: response.Error.Code, Message: msg, Detail: detail, Status: status, Element: element, Reference: ref}
	}
	return &CommandError{Code: "server_error", Message: "Check server health, configuration and version.", Status: status}
}
func ReportError(w io.Writer, err error, jsonMode bool) {
	var e *CommandError
	if !errors.As(err, &e) {
		// Local errors can include paths or arbitrary server/config content; JSON has a safe stable fallback.
		if !jsonMode {
			fmt.Fprintln(w, err)
			return
		}
		e = &CommandError{Code: "local_error", Message: "Check command arguments, local files and client configuration."}
	}
	if !jsonMode {
		fmt.Fprintln(w, e)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"error": e})
}
