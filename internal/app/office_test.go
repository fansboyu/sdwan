package app

import (
	"testing"
	"time"
)

func TestOfficeFailureWindow(t *testing.T) {
	if officeFailureWindow("failed", true) != 10*time.Second || officeFailureWindow("verifying", true) != pathFailureWindow || officeFailureWindow("failed", false) != pathFailureWindow {
		t.Fatal("fast fallback needs two current failures")
	}
}
