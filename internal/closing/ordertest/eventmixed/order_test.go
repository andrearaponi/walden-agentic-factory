// Package eventmixed holds one share of the order check: two starts with different choices and the event.
package eventmixed

import (
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing/ordercheck"
)

func TestLaunchSafetyOrderEvent(t *testing.T) {
	ordercheck.OrderEvent(t, ordercheck.Wider, ordercheck.Narrower)
}
