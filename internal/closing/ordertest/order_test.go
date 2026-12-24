// Package ordertest holds the parts of the order check that fit one package:
// the start with two closes, the rows of the actions and the copies about files.
// The packages below it hold the copies about the choice and the parts with two
// starts, divided by their pair of choices. The check itself is in
// internal/closing/ordercheck.
package ordertest

import (
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing/ordercheck"
)

func TestLaunchSafetyOrderWidens(t *testing.T) { ordercheck.OrderWidens(t) }

func TestLaunchSafetyOrderNarrows(t *testing.T) { ordercheck.OrderNarrows(t) }

func TestLaunchSafetyOrderSame(t *testing.T) { ordercheck.OrderSame(t) }

func TestLaunchSafetyActions(t *testing.T) { ordercheck.Actions(t) }

func TestLaunchSafetyOrderCopiesFiles(t *testing.T) { ordercheck.CopiesFiles(t) }
