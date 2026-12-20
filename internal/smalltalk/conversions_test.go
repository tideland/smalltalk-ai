package smalltalk

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
)

// TestConversionMatrix executes every public source and target pair and checks signed ties.
//
// Verifies: J-18@1/AC-01, J-18@1/AC-02, J-18@1/AC-03, J-18@1/AC-17.
func TestConversionMatrix(t *testing.T) {
	rt := classlib.NewRuntime()
	examples := map[string]string{
		"'+6/-3' asFraction className":                                             "Integer",
		"'-1.25E+2' asFloat asString":                                              "-125.0",
		"'9223372036854775808' asInteger className":                                "LargeInteger",
		"0.1 asDecimal asString":                                                   "0.1000000000000000055511151231257827021181583404541015625",
		"'0.1' asDecimal asString":                                                 "0.1",
		"(1 / 8) asDecimal asString":                                               "0.125",
		"((1 / 3) asDecimal: 2 rounding: #halfEven) asString":                      "0.33",
		"('-9.995' asDecimal: 2 rounding: #halfEven) asString":                     "-10.00",
		"| d | d := '1.254' asDecimal. d printShowingDecimalPlaces: 1. d asString": "1.254",
		"'2.0' asDecimal asIntegerExact asString":                                  "2",
		"'2' printString":                                                          "'2'",
	}
	const large = "9223372036854775808"
	for src, wants := range map[string][]string{
		"'+2'":              {"2", "2", "2", "2.0", "+2"},
		"2":                 {"2", "2", "2", "2.0", "2"},
		large:               {large, large, large, "9.223372036854776e+18", large},
		"(-5 / 2)":          {"-2", "-5/2", "-2.5", "-2.5", "-5/2"},
		"'-2.50' asDecimal": {"-2", "-5/2", "-2.50", "-2.5", "-2.50"},
		"-2.5":              {"-2", "-5/2", "-2.5", "-2.5", "-2.5"},
	} {
		for i, sel := range strings.Fields("asInteger asFraction asDecimal asFloat asString") {
			examples[src+" "+sel+" asString"] = wants[i]
		}
	}
	for mode, pair := range map[string][]string{
		"up": {"3", "-3"}, "down": {"2", "-2"}, "ceiling": {"3", "-2"}, "floor": {"2", "-3"},
		"halfUp": {"3", "-3"}, "halfDown": {"2", "-2"}, "halfEven": {"2", "-2"},
	} {
		for i, n := range []int{5, -5} {
			examples[fmt.Sprintf("((%d / 2) asDecimal: 0 rounding: #%s) asString", n, mode)] = pair[i]
		}
	}
	checkPrinting(t, rt, examples, "'' asInteger", "'1x' asDecimal", "'1/0' asFraction", "'12/2x' asFraction", "'2e' asFloat", "'2e500' asFloat", "'1.0.2' asFloat", "'1 + 2' asInteger", "'1' + 2", "'0x1p2' asFloat", "'NaN' asFloat", "'0.1' asDecimal asIntegerExact", "Float infinity asInteger", "Float nan asFraction", "Float infinity asDecimal", "Float nan asDecimal: 2 rounding: #up", "(1 / 3) asDecimal", "1 asDecimal: 4097 rounding: #down", "(2 raisedToInteger: 131070) asDecimal: 2 rounding: #up", "(1 / (2 raisedToInteger: 4097)) asDecimal")
	for _, sel := range []string{"asInteger", "asDecimal", "asFloat", "asFraction"} {
		if _, err := rt.Send(rt.String(strings.Repeat("9", 50000)), sel); err == nil {
			t.Error(sel, "accepted oversized input")
		}
	}
}
