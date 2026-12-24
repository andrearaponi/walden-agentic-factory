// Package pairnarrower holds one share of the order check: two starts and a close, the team at full and the service at metadata.
package pairnarrower

import (
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing/ordercheck"
)

func TestLaunchSafetyOrderPair(t *testing.T) { ordercheck.OrderPair(t, ordercheck.Narrower) }
