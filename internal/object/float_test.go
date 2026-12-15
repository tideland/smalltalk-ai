package object

import (
	"strings"
	"testing"
)

// TestFloatProtocol checks published Pharo 12 Float and BoxedFloat64 selectors.
// Image initialization and VM allocation remain outside the source protocol.
//
// Verifies: J-16@1/AC-02.
func TestFloatProtocol(t *testing.T) {
	c, _ := NewRuntime().Class("Float")
	seen := map[string]bool{}
	for _, m := range c.BuiltinMethods() {
		seen[m.Selector] = true
	}
	const protocol = `defaultComparisonPrecision denormalized e emax emin fromIEEE32Bit: fromIEEE64Bit:
fromIEEE64BitWord: halfPi infinity isAbstract machineEpsilon maxExactInteger nan
negativeInfinity negativeZero one pi precision radix readFrom: readFrom:ifFail:
threePi twoPi zero abs absPrintExactlyOn:base: absPrintInexactlyOn:base:
absPrintOn:base:digitCount: adaptToFraction:andCompare: adaptToFraction:andSend:
adaptToInteger:andCompare: adaptToInteger:andSend: asApproximateFraction
asApproximateFractionAtOrder: asFloat asFraction asMinimalDecimalFraction
asScaledDecimal asTrueFraction at: at:put: basicAt: basicAt:put: deepCopy exponent
floorLog: hash isFinite isFloat isInfinite isLiteral isNaN isPowerOfTwo
isSelfEvaluating isZero literalEqual: negated printOn:base: reciprocalFloorLog:
reciprocalLogBase2 shallowCopy signBit significand significandAsInteger
timesTwoPower: veryDeepCopyWith: * + - / < <= = > >= exp fractionPart ln truncated
~=`
	for _, selector := range strings.Fields(protocol) {
		if !seen[selector] {
			t.Errorf("missing Float selector %s", selector)
		}
	}
}
