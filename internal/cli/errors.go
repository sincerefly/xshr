package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

type CommandError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"status,omitempty"`
}

func (e *CommandError) Error() string { return e.Code + ": " + e.Message }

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

func serverError(status int, b []byte) error {
	var response struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(b, &response)
	if msg, ok := advice[response.Error.Code]; ok {
		return &CommandError{Code: response.Error.Code, Message: msg, Status: status}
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
