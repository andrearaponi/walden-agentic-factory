package herdr

// The scripted connector of the protocol tests, for the tests that also use the
// in-memory Core and therefore live outside this package.
var (
	ScriptCore = scriptCore
	ResultLine = resultLine
)

const WireHello = wireHello
