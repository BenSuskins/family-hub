// Package assert keeps test setup short without ignoring errors.
package assert

import (
	"io"
	"strings"
	"testing"
)

// NoError stops the test when a step it relies on fails.
func NoError(t testing.TB, err error, step ...string) {
	t.Helper()
	if err != nil {
		t.Fatal(describe(err, step))
	}
}

// Check fails the test but lets it continue. Use it in handlers and other
// goroutines, where a test must not be stopped.
func Check(t testing.TB, err error, step ...string) {
	t.Helper()
	if err != nil {
		t.Error(describe(err, step))
	}
}

func describe(err error, step []string) string {
	return strings.Join(append(step, err.Error()), ": ")
}

// Must unwraps a result and stops the test on an error: assert.Must(open())(t).
func Must[T any](value T, err error) func(testing.TB) T {
	return func(t testing.TB) T {
		t.Helper()
		NoError(t, err)
		return value
	}
}

// Succeeds suits deferred clean-up: defer assert.Succeeds(t, file.Close).
func Succeeds(t testing.TB, step func() error) {
	t.Helper()
	Check(t, step())
}

// Write sends a stub response body.
func Write(t testing.TB, writer io.Writer, body string) {
	t.Helper()
	_, err := io.WriteString(writer, body)
	Check(t, err)
}
