package sqlite

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestCopyLimitedEnforcesExpandedSizeLimit(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantError bool
	}{
		{name: "exact limit", input: "12345678"},
		{name: "over limit", input: "123456789", wantError: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var destination bytes.Buffer
			err := copyLimited(&destination, strings.NewReader(test.input), 8)
			if (err != nil) != test.wantError {
				t.Fatalf("expected error %t, got %v", test.wantError, err)
			}
			if destination.Len() > 8 {
				t.Fatalf("wrote %d bytes beyond the 8-byte limit", destination.Len())
			}
		})
	}
}

func TestCopyLimitedPropagatesReaderErrors(t *testing.T) {
	expectedError := io.ErrUnexpectedEOF
	reader := iotest.ErrReader(expectedError)
	var destination bytes.Buffer
	if err := copyLimited(&destination, reader, 8); !errors.Is(err, expectedError) {
		t.Fatalf("expected %v, got %v", expectedError, err)
	}
}
