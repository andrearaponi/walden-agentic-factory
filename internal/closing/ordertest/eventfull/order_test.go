// Package eventfull holds one share of the order check: two starts at full and the event, and the three starts.
package eventfull

import (
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing/ordercheck"
)

func TestLaunchSafetyOrderEvent(t *testing.T) { ordercheck.OrderEvent(t, ordercheck.Equal) }
