package platform

import (
	"strings"
	"testing"
)

func TestOpenPostgres_HidesThePasswordInErrors(t *testing.T) {
	t.Parallel()

	_, err := OpenPostgres(t.Context(), "postgres://app:s3cret@localhost:notaport/exchange")

	if err == nil {
		t.Fatal("OpenPostgres() error = nil, want an error for a bad port")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Error("the error contains the password")
	}
}
