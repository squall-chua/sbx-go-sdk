package client

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/squall-chua/sbx-go-sdk/internal/cli"
	"github.com/squall-chua/sbx-go-sdk/internal/transport"
)

// Sentinels callers branch on.
var (
	ErrSandboxNotFound   = errors.New("sandbox not found")
	ErrSandboxExists     = errors.New("sandbox already exists")
	ErrSandboxNotRunning = errors.New("sandbox not running")
	// ErrSandboxInUse reports a 409 "sandbox_in_use": since sbx v0.55.0 the
	// daemon refuses to delete a running sandbox, not only one with an open
	// session. Stop it first, or remove with force.
	ErrSandboxInUse        = errors.New("sandbox running or in use")
	ErrExecNotFound        = errors.New("exec not found")
	ErrIncompatibleVersion = errors.New("incompatible sbx/daemon version")
	ErrDaemonNotRunning    = errors.New("sandboxd not running")
	ErrBinaryNotFound      = cli.ErrBinaryNotFound
	ErrUnexpectedFormat    = errors.New("unexpected sbx output format")
	// ErrKitRejected reports that `sbx kit validate` refused an artifact. The
	// CLI marks every refusal with an "INVALID:" line, whether the cause is a
	// malformed spec.yaml or a source that kit.allowedSources forbids; the
	// wrapped message carries which. Verified 2026-07-27 against sbx v0.37.0.
	ErrKitRejected = errors.New("kit rejected by sbx")

	// ErrSignatureInvalid reports that `sbx kit verify` found a signature that
	// does not check out: absent, made by an identity or key other than the
	// one demanded, or over content that has since changed. It is an expected
	// outcome to branch on, not a malfunction.
	//
	// A misuse of the command — verifying keylessly with no identity given, a
	// missing file — is NOT this error; those stay a plain *CLIError, so a
	// caller cannot mistake "I asked wrongly" for "this kit is not trustworthy".
	ErrSignatureInvalid = errors.New("kit signature not verified")
)

// APIError is a structured non-2xx response from the daemon REST API.
type APIError struct {
	Op      string
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("sbx %s: HTTP %d: %s", e.Op, e.Status, e.Message)
}

// CLIError re-exports a shell-out failure for callers (errors.As friendly).
type CLIError = cli.Error

// ParseMessage extracts {"message":...} from a daemon error body, falling back to
// the raw body.
func ParseMessage(body []byte) string {
	var m struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &m) == nil && m.Message != "" {
		return m.Message
	}
	return string(body)
}

// MapError converts a transport error to a typed APIError/sentinel. Exported for
// sibling packages (sandbox, exec).
func MapError(op string, err error) error { return mapHTTPError(op, err) }

// mapHTTPError converts a transport.HTTPStatusError into an *APIError, joined with
// a sentinel when the status maps to one. Non-transport errors pass through.
func mapHTTPError(op string, err error) error {
	var se *transport.HTTPStatusError
	if !errors.As(err, &se) {
		return err
	}
	ae := &APIError{Op: op, Status: se.Status, Message: ParseMessage(se.Body)}
	switch se.Status {
	case 404:
		return errors.Join(ErrSandboxNotFound, ae)
	case 409:
		var b struct {
			Code string `json:"code"`
		}
		if json.Unmarshal(se.Body, &b) == nil && b.Code == "sandbox_in_use" {
			return errors.Join(ErrSandboxInUse, ae)
		}
		return errors.Join(ErrSandboxExists, ae)
	}
	return ae
}
