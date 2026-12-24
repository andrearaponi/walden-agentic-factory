// Package copieschoice holds the copies of the order check about the choice.
package copieschoice

import (
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing/ordercheck"
)

func TestLaunchSafetyOrderCopiesChoice(t *testing.T) { ordercheck.CopiesChoice(t) }
