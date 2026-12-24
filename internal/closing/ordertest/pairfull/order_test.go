// Package pairfull holds one share of the order check: two starts and a close, both starts at full.
package pairfull

import (
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing/ordercheck"
)

func TestLaunchSafetyOrderPair(t *testing.T) { ordercheck.OrderPair(t, ordercheck.Equal) }
