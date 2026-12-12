package client

import (
	"errors"
	"testing"

	"github.com/squall-chua/sbx-go-sdk/internal/transport"
	"github.com/stretchr/testify/require"
)

func TestMapHTTPError_NotFound(t *testing.T) {
	err := mapHTTPError("inspect", &transport.HTTPStatusError{Status: 404, Body: []byte(`{"message":"sandbox not found"}`)})
	require.ErrorIs(t, err, ErrSandboxNotFound)
	var ae *APIError
	require.ErrorAs(t, err, &ae)
	require.Equal(t, 404, ae.Status)
	require.Equal(t, "sandbox not found", ae.Message)
}

func TestMapHTTPError_PassthroughNon404(t *testing.T) {
	err := mapHTTPError("x", &transport.HTTPStatusError{Status: 500, Body: []byte(`{"message":"boom"}`)})
	require.False(t, errors.Is(err, ErrSandboxNotFound))
	var ae *APIError
	require.ErrorAs(t, err, &ae)
	require.Equal(t, 500, ae.Status)
}

// The 409 body is verbatim from a v0.56.0 daemon refusing DELETE on a running
// sandbox.
func TestMapHTTPError_InUse(t *testing.T) {
	err := mapHTTPError("remove", &transport.HTTPStatusError{Status: 409, Body: []byte(
		`{"code":"sandbox_in_use","message":"sandbox \"rmprobe\" is running or in use (e.g. an open SSH connection); stop it or close the connection, or retry with force to delete anyway"}`)})
	require.ErrorIs(t, err, ErrSandboxInUse)
	require.False(t, errors.Is(err, ErrSandboxExists))

	err = mapHTTPError("create", &transport.HTTPStatusError{Status: 409, Body: []byte(`{"message":"exists"}`)})
	require.ErrorIs(t, err, ErrSandboxExists)
	require.False(t, errors.Is(err, ErrSandboxInUse))
}
