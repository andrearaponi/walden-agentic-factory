// Package pairwider holds one share of the order check: two starts and a close, the team at metadata and the service at full.
package pairwider

import (
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing/ordercheck"
)

func TestLaunchSafetyOrderPair(t *testing.T) { ordercheck.OrderPair(t, ordercheck.Wider) }
