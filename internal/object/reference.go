package object

import (
	"slices"
	"strings"
)

// MethodReference describes a supported runtime message for the read-only browser.
//
// Implements: J-08@2/AC-05.
type MethodReference struct {
	Protocol, Selector, Header, Owner, Description string
}

// builtinReference supplies headers and concise contracts for registered runtime selectors.
var builtinReference = map[string]MethodReference{
	"JSONDocument/at:":                 {Protocol: "navigation", Selector: "at:", Header: "at: aPath", Owner: "JSONDocument", Description: "Return the value at a slash-delimited path as an ordinary Smalltalk object."},
	"JSONDocument/includesPath:":       {Protocol: "navigation", Selector: "includesPath:", Header: "includesPath: aPath", Owner: "JSONDocument", Description: "Test whether the path exists, including JSON null."},
	"JSONDocument/at:keysAndValuesDo:": {Protocol: "enumerating", Selector: "at:keysAndValuesDo:", Header: "at: aPath keysAndValuesDo: aBlock", Owner: "JSONDocument", Description: "Iterate object keys or one-based array indexes with their values."},
	"JSONDocument/jsonDocumentAt:":     {Protocol: "navigation", Selector: "jsonDocumentAt:", Header: "jsonDocumentAt: aPath", Owner: "JSONDocument", Description: "Return a read-only document rooted at the selected value, or nil when absent."},
	"JSONDocument/jsonAt:":             {Protocol: "converting", Selector: "jsonAt:", Header: "jsonAt: aPath", Owner: "JSONDocument", Description: "Return the selected value as JSON text."},
	"JSONDocument/asObject":            {Protocol: "converting", Selector: "asObject", Header: "asObject", Owner: "JSONDocument", Description: "Return a detached Smalltalk value for the entire document."},
	"JSONDocument/asJSONString":        {Protocol: "converting", Selector: "asJSONString", Header: "asJSONString", Owner: "JSONDocument", Description: "Serialize the entire document to JSON text."},

	"String/asFraction":   {Protocol: "converting", Header: "asFraction", Description: "Parse a signed ratio or fixed-point value and reduce it."},
	"String/asFloat":      {Protocol: "converting", Header: "asFloat", Description: "Parse complete decimal text with optional exponent."},
	"asInteger":           {Protocol: "converting", Header: "asInteger", Description: "Truncate toward zero."},
	"asDecimal:rounding:": {Protocol: "converting", Header: "asDecimal: scale rounding: mode", Description: "Convert to Decimal at the requested scale using a rounding Symbol."},
	"asDecimal":           {Protocol: "converting", Header: "asDecimal", Description: "Convert fixed-point text, a ratio or a finite number exactly, failing on excess scale."},
	"asSymbol":            {Protocol: "converting", Header: "asSymbol", Description: "Convert a short identifier to a Symbol."},
	"isIdentifier":        {Protocol: "converting", Header: "isIdentifier", Description: "Test for a letter followed by letters, digits or underscores."},
	"localShortString":    {Protocol: "converting", Header: "localShortString", Description: "Display the timestamp in host local time as YY-MM-DD hh:mm:ss."},
	"className":           {Protocol: "converting", Header: "className", Description: "Return the actual class name as text."},
	"fromJSON:":           {Protocol: "converting", Header: "fromJSON: aDocument", Description: "Populate mapped slots from a JSONDocument and return the receiver."},
	"toJSON":              {Protocol: "converting", Header: "toJSON", Description: "Convert the mapped receiver to a JSONDocument."},
	"error:":              {Protocol: "error handling", Header: "error: aString", Description: "Fail the current run with a diagnostic."},
	"yourself":            {Protocol: "accessing", Header: "yourself", Description: "Return the receiver."},
	"=":                   {Protocol: "comparing", Header: "= anObject", Description: "Compare primitive values by value and other objects by identity."},
	"size":                {Protocol: "accessing", Header: "size", Description: "Return the number of elements or entries."},
	"at:":                 {Protocol: "accessing", Header: "at: anIndex", Description: "Return the element at the given one-based index."},
	"at:put:":             {Protocol: "accessing", Header: "at: anIndex put: anObject", Description: "Replace the element at the given one-based index and return the new value."},
	"Dictionary/at:":      {Protocol: "accessing", Header: "at: aKey", Description: "Return the value associated with the key. An absent key signals an error."},
	"Dictionary/at:put:": {Protocol: "accessing", Header: "at: aKey put: anObject",
		Description: "Store the value under the key and return the value."},
	"includesKey:":   {Protocol: "testing", Header: "includesKey: aKey", Description: "Test whether the dictionary contains the key."},
	"includes:":      {Protocol: "testing", Header: "includes: anObject", Description: "Test whether the set contains an equal element."},
	"add:":           {Protocol: "adding", Header: "add: anObject", Description: "Append the element and return it."},
	"Set/add:":       {Protocol: "adding", Header: "add: anObject", Description: "Add the element if an equal member is absent. Return the argument."},
	"do:":            {Protocol: "enumerating", Header: "do: aBlock", Description: "Evaluate a one-argument block for each element in sequence order. Return the receiver."},
	"Dictionary/do:": {Protocol: "enumerating", Header: "do: aBlock", Description: "Evaluate a one-argument block for each initial value in unspecified order. Return the receiver."},
	"Set/do:":        {Protocol: "enumerating", Header: "do: aBlock", Description: "Evaluate a one-argument block once per initial member in unspecified order. Return the receiver."},
	"keysAndValuesDo:": {Protocol: "enumerating", Header: "keysAndValuesDo: aBlock",
		Description: "Evaluate a two-argument block with each initial key and value in unspecified order. Return the receiver."},
	"collect:":                    {Protocol: "enumerating", Header: "collect: aBlock", Description: "Apply the block to each element and return its results in an OrderedCollection."},
	"select:":                     {Protocol: "enumerating", Header: "select: aBlock", Description: "Return an OrderedCollection of the elements for which the block answers true."},
	"to:":                         {Protocol: "intervals", Header: "to: anInteger", Description: "Create a lazy inclusive interval with step 1."},
	"to:by:":                      {Protocol: "intervals", Header: "to: anInteger by: aStep", Description: "Create a lazy inclusive interval with the given nonzero step."},
	"ifTrue:":                     {Protocol: "controlling", Header: "ifTrue: aBlock", Description: "Evaluate the block and return its result when the receiver is true. Otherwise return nil."},
	"ifFalse:":                    {Protocol: "controlling", Header: "ifFalse: aBlock", Description: "Evaluate the block and return its result when the receiver is false. Otherwise return nil."},
	"ifTrue:ifFalse:":             {Protocol: "controlling", Header: "ifTrue: trueBlock ifFalse: falseBlock", Description: "Evaluate only the selected block and return its result."},
	"Decimal/+":                   {Protocol: "arithmetic", Header: "+ aNumber", Description: "Add exactly while preserving the larger scale."},
	"Decimal/-":                   {Protocol: "arithmetic", Header: "- aNumber", Description: "Subtract exactly while preserving the larger scale."},
	"Decimal/*":                   {Protocol: "arithmetic", Header: "* aNumber", Description: "Multiply exactly and add the operand scales."},
	"Decimal/asString":            {Protocol: "converting", Header: "asString", Description: "Format in fixed-point with the stored number of fractional places."},
	"divideBy:scale:rounding:":    {Protocol: "arithmetic", Header: "divideBy: aNumber scale: places rounding: mode", Description: "Divide to the requested scale using a rounding Symbol."},
	"roundToScale:rounding:":      {Protocol: "arithmetic", Header: "roundToScale: places rounding: mode", Description: "Return the requested scale using a rounding Symbol."},
	"normalized":                  {Protocol: "converting", Header: "normalized", Description: "Remove trailing fractional zeros."},
	"scale":                       {Protocol: "accessing", Header: "scale", Description: "Return the number of stored fractional places."},
	"precision":                   {Protocol: "accessing", Header: "precision", Description: "Count the digits of the integer coefficient."},
	"asIntegerExact":              {Protocol: "converting", Header: "asIntegerExact", Description: "Convert to an Integer only when the value is integral."},
	"squared":                     {Protocol: "arithmetic", Header: "squared", Description: "Multiply the receiver by itself using its own arithmetic."},
	"raisedToInteger:":            {Protocol: "arithmetic", Header: "raisedToInteger: exponent", Description: "Raise to an integer power. Negative exponents require Float."},
	"sqrt":                        {Protocol: "arithmetic", Header: "sqrt", Description: "Return a Decimal square root for a Decimal, otherwise a Float."},
	"asFloat":                     {Protocol: "converting", Header: "asFloat", Description: "Convert to binary64, possibly losing precision."},
	"abs":                         {Protocol: "arithmetic", Header: "abs", Description: "Return the absolute value."},
	"negated":                     {Protocol: "arithmetic", Header: "negated", Description: "Return the additive inverse."},
	"isZero":                      {Protocol: "testing", Header: "isZero", Description: "Test whether the value is zero."},
	"isPositive":                  {Protocol: "testing", Header: "isPositive", Description: "Test whether the value is strictly positive."},
	"isNegative":                  {Protocol: "testing", Header: "isNegative", Description: "Test whether the value is strictly negative."},
	"setUp":                       {Protocol: "fixtures", Header: "setUp", Description: "Prepare a fresh test fixture. The default does nothing."},
	"tearDown":                    {Protocol: "fixtures", Header: "tearDown", Description: "Clean up a test fixture. The default does nothing."},
	"assert:":                     {Protocol: "asserting", Header: "assert: aBoolean", Description: "Fail the test unless the argument is true."},
	"deny:":                       {Protocol: "asserting", Header: "deny: aBoolean", Description: "Fail the test unless the argument is false."},
	"assert:equals:":              {Protocol: "asserting", Header: "assert: actual equals: expected", Description: "Fail the test when the values differ."},
	"Integer/+":                   {Protocol: "arithmetic", Header: "+ anInteger", Description: "Add two Integers."},
	"Integer/-":                   {Protocol: "arithmetic", Header: "- anInteger", Description: "Subtract the argument from the receiver."},
	"Integer/*":                   {Protocol: "arithmetic", Header: "* anInteger", Description: "Multiply two Integers."},
	"Integer///":                  {Protocol: "arithmetic", Header: "// anInteger", Description: "Divide and round the quotient toward negative infinity."},
	"Integer/\\\\":                {Protocol: "arithmetic", Header: "\\\\ anInteger", Description: "Return the remainder corresponding to floor division."},
	"Integer/asString":            {Protocol: "converting", Header: "asString", Description: "Return the signed decimal representation."},
	"String/,":                    {Protocol: "concatenating", Header: ", aString", Description: "Join the receiver and argument."},
	"String/size":                 {Protocol: "accessing", Header: "size", Description: "Count Unicode code points."},
	"String/at:":                  {Protocol: "accessing", Header: "at: anIndex", Description: "Return the code point as a one-character String at the one-based index."},
	"String/copyFrom:to:":         {Protocol: "copying", Header: "copyFrom: start to: stop", Description: "Copy the inclusive one-based code-point range."},
	"String/includesSubstring:":   {Protocol: "testing", Header: "includesSubstring: aString", Description: "Test whether the receiver contains the substring."},
	"String/findString:":          {Protocol: "searching", Header: "findString: aString", Description: "Return the first one-based code-point index, or zero when absent."},
	"String/copyReplaceAll:with:": {Protocol: "copying", Header: "copyReplaceAll: search with: replacement", Description: "Replace all nonoverlapping occurrences in a copy."},
	"String/splitOn:":             {Protocol: "converting", Header: "splitOn: delimiter", Description: "Return an OrderedCollection of pieces. An empty delimiter splits by code point."},
	"String/trimBoth":             {Protocol: "converting", Header: "trimBoth", Description: "Remove leading and trailing Unicode whitespace."},
	"String/asUppercase":          {Protocol: "converting", Header: "asUppercase", Description: "Return the Unicode uppercase form."},
	"String/asLowercase":          {Protocol: "converting", Header: "asLowercase", Description: "Return the Unicode lowercase form."},
	"String/asInteger":            {Protocol: "converting", Header: "asInteger", Description: "Parse a signed decimal Integer of either size."},
	"<":                           {Protocol: "comparing", Header: "< anObject", Description: "Test whether the receiver is less than a compatible scalar argument."},
	"<=":                          {Protocol: "comparing", Header: "<= anObject", Description: "Test whether the receiver is less than or equal to a compatible scalar argument."},
	">":                           {Protocol: "comparing", Header: "> anObject", Description: "Test whether the receiver is greater than a compatible scalar argument."},
	">=":                          {Protocol: "comparing", Header: ">= anObject", Description: "Test whether the receiver is greater than or equal to a compatible scalar argument."},

	"Bag/add:":           {Protocol: "adding", Header: "add: anObject", Description: "Increase the count of this element by one and return the argument."},
	"Bag/includes:":      {Protocol: "testing", Header: "includes: anObject", Description: "Answer true if the bag contains at least one equal element."},
	"Bag/occurrencesOf:": {Protocol: "accessing", Header: "occurrencesOf: anObject", Description: "Return the number of equal elements, or zero when absent."},
	"Bag/size":           {Protocol: "accessing", Header: "size", Description: "Count all occurrences, including duplicates."},
	"Bag/do:":            {Protocol: "enumerating", Header: "do: aBlock", Description: "Evaluate a one-argument block once per initial occurrence, in unspecified order. Return the bag."},

	"year":              {Protocol: "accessing", Header: "year", Description: "Return the calendar year as an Integer."},
	"month":             {Protocol: "accessing", Header: "month", Description: "Return the month as an Integer from 1 (January) to 12 (December)."},
	"day":               {Protocol: "accessing", Header: "day", Description: "Return the day of the month as an Integer from 1 to 31."},
	"hour":              {Protocol: "accessing", Header: "hour", Description: "Return the hour as an Integer from 0 to 23."},
	"minute":            {Protocol: "accessing", Header: "minute", Description: "Return the minute within the hour, from 0 to 59."},
	"second":            {Protocol: "accessing", Header: "second", Description: "Return the whole seconds within the minute, from 0 to 59."},
	"Date/+":            {Protocol: "arithmetic", Header: "+ aDuration", Description: "Shift the date by a whole number of 24-hour days. A partial day signals an error."},
	"DateTime/+":        {Protocol: "arithmetic", Header: "+ aDuration", Description: "Shift the UTC timestamp by the signed duration and return a new DateTime."},
	"Time/+":            {Protocol: "arithmetic", Header: "+ aDuration", Description: "Shift the clock by a signed duration, wrapping at midnight."},
	"Duration/+":        {Protocol: "arithmetic", Header: "+ aDuration", Description: "Return the sum of two durations. Overflow signals an error."},
	"Date/asString":     {Protocol: "converting", Header: "asString", Description: "Format the calendar date as YYYY-MM-DD."},
	"DateTime/asString": {Protocol: "converting", Header: "asString", Description: "Format the UTC timestamp as RFC 3339 text with a Z suffix."},
	"Time/asString":     {Protocol: "converting", Header: "asString", Description: "Format the clock time as HH:MM:SS with fractional seconds when needed."},
	"Duration/asString": {Protocol: "converting", Header: "asString", Description: "Return signed duration text with units, for example '1h30m0s'."},
	"asSeconds":         {Protocol: "converting", Header: "asSeconds", Description: "Return the total duration in seconds as a Float, including fractions of a second."},
	"asNanoSeconds":     {Protocol: "converting", Header: "asNanoSeconds", Description: "Return the total signed duration in nanoseconds as an Integer."},

	"sin":              {Protocol: "mathematics", Header: "sin", Description: "Return the sine of the receiver in radians as a Float."},
	"cos":              {Protocol: "mathematics", Header: "cos", Description: "Return the cosine of the receiver in radians as a Float."},
	"tan":              {Protocol: "mathematics", Header: "tan", Description: "Return the tangent of the receiver in radians as a Float."},
	"arcSin":           {Protocol: "mathematics", Header: "arcSin", Description: "Return the inverse sine in radians. A value outside −1 to 1 yields NaN."},
	"arcCos":           {Protocol: "mathematics", Header: "arcCos", Description: "Return the inverse cosine in radians. A value outside −1 to 1 yields NaN."},
	"arcTan":           {Protocol: "mathematics", Header: "arcTan", Description: "Return the inverse tangent in radians as a Float."},
	"sinh":             {Protocol: "mathematics", Header: "sinh", Description: "Return the hyperbolic sine as a Float."},
	"cosh":             {Protocol: "mathematics", Header: "cosh", Description: "Return the hyperbolic cosine as a Float."},
	"tanh":             {Protocol: "mathematics", Header: "tanh", Description: "Return the hyperbolic tangent as a Float."},
	"ln":               {Protocol: "mathematics", Header: "ln", Description: "Return the natural logarithm as a Float. Zero yields negative infinity."},
	"log":              {Protocol: "mathematics", Header: "log", Description: "Return the base-10 logarithm as a Float."},
	"log2":             {Protocol: "mathematics", Header: "log2", Description: "Return the base-2 logarithm as a Float."},
	"exp":              {Protocol: "mathematics", Header: "exp", Description: "Return Euler's number raised to the receiver as a Float."},
	"degreesToRadians": {Protocol: "converting", Header: "degreesToRadians", Description: "Convert an angle in degrees to radians as a Float."},
	"radiansToDegrees": {Protocol: "converting", Header: "radiansToDegrees", Description: "Convert an angle in radians to degrees as a Float."},

	"/":                    {Protocol: "arithmetic", Header: "/ aNumber", Description: "Divide exactly, returning a reduced Fraction or a whole Integer. A Float divisor gives a Float. Zero signals an error."},
	"numerator":            {Protocol: "accessing", Header: "numerator", Description: "Return the signed numerator of the reduced ratio."},
	"denominator":          {Protocol: "accessing", Header: "denominator", Description: "Return the positive denominator of the reduced ratio. Whole numbers have denominator 1."},
	"reciprocal":           {Protocol: "arithmetic", Header: "reciprocal", Description: "Return one divided by the receiver as a reduced Fraction or Integer. Zero signals an error."},
	"asFraction":           {Protocol: "converting", Header: "asFraction", Description: "Return the exact reduced ratio. A whole value gives an Integer."},
	"Fraction/+":           {Protocol: "arithmetic", Header: "+ aNumber", Description: "Add as an exact ratio unless the argument is a Float."},
	"Fraction/-":           {Protocol: "arithmetic", Header: "- aNumber", Description: "Subtract the argument as an exact ratio unless it is a Float."},
	"Fraction/*":           {Protocol: "arithmetic", Header: "* aNumber", Description: "Multiply as an exact ratio unless the argument is a Float."},
	"Fraction///":          {Protocol: "arithmetic", Header: "// aNumber", Description: "Divide by a nonzero number and return the greatest Integer no larger than the quotient."},
	"Fraction/asString":    {Protocol: "converting", Header: "asString", Description: "Return the reduced numerator and denominator separated by a slash."},
	"Fraction/printString": {Protocol: "printing", Header: "printString", Description: "Return the reduced ratio as text, for example '3/4'."},
	"~=":                   {Protocol: "comparing", Header: "~= anObject", Description: "Test for unequal numeric values. A nonnumber or NaN always compares unequal."},
	"truncated":            {Protocol: "rounding", Header: "truncated", Description: "Discard the fractional part toward zero and return an Integer."},
	"rounded":              {Protocol: "rounding", Header: "rounded", Description: "Return the nearest Integer, rounding ties away from zero."},
	"ceiling":              {Protocol: "rounding", Header: "ceiling", Description: "Return the smallest Integer greater than or equal to the receiver."},
	"floor":                {Protocol: "rounding", Header: "floor", Description: "Return the greatest Integer less than or equal to the receiver."},

	"Float/+":                     {Protocol: "arithmetic", Header: "+ aNumber", Description: "Add the argument using binary64 arithmetic and return a Float."},
	"Float/-":                     {Protocol: "arithmetic", Header: "- aNumber", Description: "Subtract the argument using binary64 arithmetic and return a Float."},
	"Float/*":                     {Protocol: "arithmetic", Header: "* aNumber", Description: "Multiply by the argument using binary64 arithmetic and return a Float."},
	"Float//":                     {Protocol: "arithmetic", Header: "/ aNumber", Description: "Divide using binary64 arithmetic. A zero divisor signals an error."},
	"Float///":                    {Protocol: "arithmetic", Header: "// aNumber", Description: "Divide in binary64 and round the quotient down to an Integer. Zero divisors signal an error."},
	"Float/reciprocal":            {Protocol: "arithmetic", Header: "reciprocal", Description: "Return one divided by this Float. Zero signals an error."},
	"Float/at:":                   {Protocol: "bits", Header: "at: wordIndex", Description: "Return the unsigned 32-bit word at index 1 (high) or 2 (low)."},
	"Float/basicAt:":              {Protocol: "bits", Header: "basicAt: wordIndex", Description: "Return the unsigned 32-bit word at index 1 (high) or 2 (low)."},
	"Float/at:put:":               {Protocol: "bits", Header: "at: wordIndex put: unsignedWord", Description: "Return a new Float with the high (1) or low (2) 32-bit word replaced."},
	"Float/basicAt:put:":          {Protocol: "bits", Header: "basicAt: wordIndex put: unsignedWord", Description: "Return a new Float with the high (1) or low (2) 32-bit word replaced."},
	"adaptToInteger:andSend:":     {Protocol: "arithmetic", Header: "adaptToInteger: anInteger andSend: aSelector", Description: "Use the Integer as the left operand and this Float as the right, for example with #'-'."},
	"adaptToFraction:andSend:":    {Protocol: "arithmetic", Header: "adaptToFraction: aFraction andSend: aSelector", Description: "Use the Fraction as the left operand and this Float as the right, for example with #'/'."},
	"adaptToInteger:andCompare:":  {Protocol: "comparing", Header: "adaptToInteger: anInteger andCompare: aSelector", Description: "Compare the Integer on the left with this Float on the right, for example with #'<'."},
	"adaptToFraction:andCompare:": {Protocol: "comparing", Header: "adaptToFraction: aFraction andCompare: aSelector", Description: "Compare the Fraction on the left with this Float on the right, for example with #'<'."},

	"integerPart":          {Protocol: "rounding", Header: "integerPart", Description: "Return the part before the decimal point as a Float, truncating toward zero."},
	"fractionPart":         {Protocol: "rounding", Header: "fractionPart", Description: "Return the signed fractional part as a Float."},
	"successor":            {Protocol: "arithmetic", Header: "successor", Description: "Return the next representable Float toward positive infinity."},
	"predecessor":          {Protocol: "arithmetic", Header: "predecessor", Description: "Return the next representable Float toward negative infinity."},
	"Float/asString":       {Protocol: "converting", Header: "asString", Description: "Return decimal text for this Float, using an exponent when needed."},
	"Float/printString":    {Protocol: "printing", Header: "printString", Description: "Return a decimal representation that distinguishes whole Floats from Integers."},
	"isFloat":              {Protocol: "testing", Header: "isFloat", Description: "Answer true because the receiver is a Float."},
	"isLiteral":            {Protocol: "testing", Header: "isLiteral", Description: "Answer true because the receiver represents a literal value."},
	"isSelfEvaluating":     {Protocol: "testing", Header: "isSelfEvaluating", Description: "Answer true because evaluating this literal returns its own value."},
	"isFinite":             {Protocol: "testing", Header: "isFinite", Description: "Answer false for either infinity or NaN and true for finite values."},
	"isInfinite":           {Protocol: "testing", Header: "isInfinite", Description: "Test for positive or negative infinity."},
	"isNaN":                {Protocol: "testing", Header: "isNaN", Description: "Test whether the value is NaN (not a number)."},
	"isPowerOfTwo":         {Protocol: "testing", Header: "isPowerOfTwo", Description: "Always answer false for Float, even for an integral value such as 2.0."},
	"negative":             {Protocol: "testing", Header: "negative", Description: "Test the IEEE sign bit. Negative zero also answers true."},
	"positive":             {Protocol: "testing", Header: "positive", Description: "Answer true for a value greater than or equal to zero, including negative zero."},
	"strictlyPositive":     {Protocol: "testing", Header: "strictlyPositive", Description: "Answer true for a value greater than zero. Both signed zeros answer false."},
	"sign":                 {Protocol: "accessing", Header: "sign", Description: "Return 0 for either zero, otherwise −1 or 1 according to the sign bit."},
	"signBit":              {Protocol: "bits", Header: "signBit", Description: "Return the IEEE sign bit as 0 or 1, including for signed zero."},
	"exponent":             {Protocol: "bits", Header: "exponent", Description: "Return the binary exponent, −1 for zero and 1024 for nonfinite values."},
	"significand":          {Protocol: "bits", Header: "significand", Description: "Return this Float scaled by two to the negative of its binary exponent."},
	"significandAsInteger": {Protocol: "bits", Header: "significandAsInteger", Description: "Return the unsigned significand as an Integer, including the implicit bit for normal values."},
	"asIEEE32BitWord":      {Protocol: "bits", Header: "asIEEE32BitWord", Description: "Round to binary32 and return its unsigned 32-bit IEEE bit pattern."},
	"asIEEE64BitWord":      {Protocol: "bits", Header: "asIEEE64BitWord", Description: "Return the unsigned 64-bit IEEE bit pattern of this Float."},
	"hash":                 {Protocol: "accessing", Header: "hash", Description: "Return an Integer hash. Finite whole numbers use their integer value."},
	"copy":                 {Protocol: "copying", Header: "copy", Description: "Return this immutable Float unchanged."},
	"shallowCopy":          {Protocol: "copying", Header: "shallowCopy", Description: "Return this immutable Float unchanged."},
	"deepCopy":             {Protocol: "copying", Header: "deepCopy", Description: "Return this immutable Float unchanged without allocating another value."},
	"veryDeepCopyWith:":    {Protocol: "copying", Header: "veryDeepCopyWith: aCopier", Description: "Return this immutable Float unchanged. The copier is ignored."},

	"Float/asInteger":               {Protocol: "converting", Header: "asInteger", Description: "Truncate a finite Float toward zero and return an Integer."},
	"Float/asFraction":              {Protocol: "converting", Header: "asFraction", Description: "Convert the exact binary value to a reduced Fraction or Integer. Nonfinite values signal an error."},
	"asTrueFraction":                {Protocol: "converting", Header: "asTrueFraction", Description: "Return the exact ratio represented by the finite binary64 value, reduced to an Integer when whole."},
	"asMinimalDecimalFraction":      {Protocol: "converting", Header: "asMinimalDecimalFraction", Description: "Convert the shortest round-trip decimal spelling to an exact ratio. For 0.1 this gives 1/10."},
	"asApproximateFraction":         {Protocol: "converting", Header: "asApproximateFraction", Description: "Approximate a finite Float by continued fractions with denominator at most 10 billion."},
	"asApproximateFractionAtOrder:": {Protocol: "converting", Header: "asApproximateFractionAtOrder: anOrder", Description: "Limit the continued-fraction approximation to order 1 through 1024. Zero selects the default maximum."},
	"asScaledDecimal":               {Protocol: "converting", Header: "asScaledDecimal", Description: "Convert a finite Float to a Decimal rounded to 14 fractional places."},
	"asScaledDecimal:":              {Protocol: "converting", Header: "asScaledDecimal: places", Description: "Convert a finite Float to a Decimal with 0 through 4096 fractional places."},

	"literalEqual:":              {Protocol: "comparing", Header: "literalEqual: anObject", Description: "Require another Float with the same IEEE bits. This distinguishes the signed zeros."},
	"closeTo:":                   {Protocol: "comparing", Header: "closeTo: aNumber", Description: "Test equality or an absolute difference below 0.0001 times the largest of 1 and both magnitudes."},
	"min:":                       {Protocol: "comparing", Header: "min: aNumber", Description: "Return the smaller value as a Float."},
	"max:":                       {Protocol: "comparing", Header: "max: aNumber", Description: "Return the larger value as a Float."},
	"arcTan:":                    {Protocol: "mathematics", Header: "arcTan: xCoordinate", Description: "Use the receiver as y and the argument as x. Return the quadrant-aware angle in radians."},
	"raisedTo:":                  {Protocol: "mathematics", Header: "raisedTo: anExponent", Description: "Raise the receiver to a numeric power using binary64 arithmetic."},
	"log:":                       {Protocol: "mathematics", Header: "log: aBase", Description: "Return the logarithm in the given base as a Float."},
	"floorLog:":                  {Protocol: "mathematics", Header: "floorLog: aBase", Description: "Return the logarithm in the given base rounded down to an Integer."},
	"reciprocalFloorLog:":        {Protocol: "mathematics", Header: "reciprocalFloorLog: aBase", Description: "Return the same rounded-down integer logarithm as floorLog: in this runtime."},
	"reciprocalLogBase2":         {Protocol: "mathematics", Header: "reciprocalLogBase2", Description: "Return one divided by the base-2 logarithm as a Float."},
	"timesTwoPower:":             {Protocol: "arithmetic", Header: "timesTwoPower: anExponent", Description: "Multiply by two raised to the Integer exponent, limited to −4096 through 4096."},
	"printShowingDecimalPlaces:": {Protocol: "printing", Header: "printShowingDecimalPlaces: places", Description: "Return a String with 0 through 1000 digits after the decimal point."},
	"printStringBase:":           {Protocol: "printing", Header: "printStringBase: radix", Description: "Return the Float as text in base 2 through 36, using uppercase letters for digits above 9."},
}

// classReferences lists class-side construction and numeric constants by receiver.
var classReferences = map[string][]MethodReference{
	"Object": {
		{Selector: "new", Header: "new", Description: "Create an Object with no instance variables."},
	},
	"Array": {
		{Selector: "new", Header: "new", Description: "Create a fixed-size Array of length zero. Use new: for a nonzero length."},
	},
	"Bag": {
		{Selector: "new", Header: "new", Description: "Create an empty Bag that counts repeated elements."},
	},
	"Dictionary": {
		{Selector: "new", Header: "new", Description: "Create an empty Dictionary for key-value associations."},
	},
	"Set": {
		{Selector: "new", Header: "new", Description: "Create an empty Set of distinct elements."},
	},
	"OrderedCollection": {
		{Selector: "new", Header: "new", Description: "Create an empty, growable collection that keeps insertion order."},
	},
	"Float": {
		{Selector: "fromString:", Header: "fromString: text", Description: "Parse floating-point text, for example '1.25e-3', as binary64."},
		{Selector: "fromIEEE32Bit:", Header: "fromIEEE32Bit: unsignedWord", Description: "Interpret an unsigned 32-bit Integer as an IEEE binary32 bit pattern and widen it to Float."},
		{Selector: "fromIEEE64Bit:", Header: "fromIEEE64Bit: unsignedWord", Description: "Interpret an unsigned 64-bit Integer as an IEEE binary64 bit pattern."},
		{Selector: "fromIEEE64BitWord:", Header: "fromIEEE64BitWord: unsignedWord", Description: "Rebuild the Float from the unsigned Integer returned by asIEEE64BitWord."},
		{Selector: "pi", Header: "pi", Description: "Return π as a Float, the angle in radians of a half turn."},
		{Selector: "halfPi", Header: "halfPi", Description: "Return π/2 as a Float, the angle in radians of a quarter turn."},
		{Selector: "twoPi", Header: "twoPi", Description: "Return 2π as a Float, the angle in radians of a full turn."},
		{Selector: "threePi", Header: "threePi", Description: "Return 3π as a Float, the angle in radians of one and a half turns."},
		{Selector: "e", Header: "e", Description: "Return Euler's number, the base of natural logarithms, as a Float."},
		{Selector: "zero", Header: "zero", Description: "Return the Float 0.0."},
		{Selector: "one", Header: "one", Description: "Return the Float 1.0."},
		{Selector: "negativeZero", Header: "negativeZero", Description: "Return the IEEE negative zero, whose sign bit is 1."},
		{Selector: "infinity", Header: "infinity", Description: "Return positive infinity as a Float."},
		{Selector: "negativeInfinity", Header: "negativeInfinity", Description: "Return negative infinity as a Float."},
		{Selector: "nan", Header: "nan", Description: "Return an IEEE not-a-number value. Test it with isNaN."},
		{Selector: "machineEpsilon", Header: "machineEpsilon", Description: "Return the gap between 1.0 and its successor, equal to 2 raised to −52."},
		{Selector: "defaultComparisonPrecision", Header: "defaultComparisonPrecision", Description: "Return 0.0001, the tolerance factor used by closeTo:."},
		{Selector: "precision", Header: "precision", Description: "Return the number of significant binary digits in a normal Float, including the implicit bit (53)."},
		{Selector: "radix", Header: "radix", Description: "Return 2, the base used for binary floating-point representation."},
		{Selector: "emin", Header: "emin", Description: "Return −1022, the smallest exponent of a normal binary64 value."},
		{Selector: "emax", Header: "emax", Description: "Return 1023, the largest exponent of a finite binary64 value."},
		{Selector: "maxExactInteger", Header: "maxExactInteger", Description: "Return 2 raised to 53, the upper limit for consecutive exactly representable positive integers."},
		{Selector: "denormalized", Header: "denormalized", Description: "Answer true because binary64 supports subnormal values."},
		{Selector: "isAbstract", Header: "isAbstract", Description: "Answer true. Create Float values with literals or conversion messages instead of new."},
	},
	"Date": {
		{Selector: "today", Header: "today", Description: "Return the current UTC calendar date."},
		{Selector: "fromString:", Header: "fromString: text", Description: "Parse a date in YYYY-MM-DD form, for example '2026-12-18'."},
	},
	"DateTime": {
		{Selector: "now", Header: "now", Description: "Return the current date and time in UTC."},
		{Selector: "fromString:", Header: "fromString: text", Description: "Parse an RFC 3339 timestamp with a zone and convert it to UTC, for example '2026-12-18T12:30:00Z'."},
	},
	"Time": {
		{Selector: "now", Header: "now", Description: "Return the current UTC time of day."},
		{Selector: "fromString:", Header: "fromString: text", Description: "Parse HH:MM:SS with optional fractional seconds, for example '15:04:05.25'."},
	},
	"Duration": {
		{Selector: "seconds:", Header: "seconds: anInteger", Description: "Create a signed Duration from a whole number of seconds."},
		{Selector: "fromString:", Header: "fromString: text", Description: "Parse elapsed time with units, for example '1h30m' or '-250ms'."},
	},
	"Fraction": {
		{Selector: "fromString:", Header: "fromString: text", Description: "Reduce a ratio of two decimal integers such as '6/8'. Whole results become Integers. A zero denominator signals an error."},
	},
}

// floatStreamReferences documents the stream sends dispatched by the interpreter.
var floatStreamReferences = []MethodReference{
	{Selector: "printOn:base:", Header: "printOn: aStream base: radix", Description: "Write the signed Float in base 2 through 36 to the stream and return the receiver."},
	{Selector: "absPrintExactlyOn:base:", Header: "absPrintExactlyOn: aStream base: radix", Description: "Write the magnitude in base 2 through 36 using the default digit limit. Return the receiver."},
	{Selector: "absPrintInexactlyOn:base:", Header: "absPrintInexactlyOn: aStream base: radix", Description: "Write the magnitude as absPrintExactlyOn:base: does in this runtime. Return the receiver."},
	{Selector: "absPrintOn:base:digitCount:", Header: "absPrintOn: aStream base: radix digitCount: count", Description: "Write the magnitude in base 2 through 36 with at most count fractional digits (1 through 4096). Return the receiver."},
}

// BuiltinMethods returns detached descriptions for effective kernel methods and constructors.
//
// Implements: J-08@2/AC-05, J-11@1/AC-06, J-16@1, J-16@12/AC-42, J-16@14/AC-51, J-17@3/AC-25.
func (c *Class) BuiltinMethods() []MethodReference {
	var refs []MethodReference
	seen := map[string]bool{}
	for owner := c; owner != nil; owner = owner.superclass {
		for selector, method := range owner.methods {
			if seen[selector] {
				continue
			}
			seen[selector] = true
			if !method.kernel {
				continue
			}
			ref, ok := builtinReference[owner.name+"/"+selector]
			if !ok {
				ref = builtinReference[selector]
			}
			ref.Selector, ref.Owner = selector, owner.name
			refs = append(refs, ref)
		}
	}
	for _, ref := range classReferences[c.name] {
		ref.Owner = c.name + " class"
		ref.Protocol = "creation"
		if ref.Selector == "new" {
			ref.Protocol = "instance creation"
		}
		refs = append(refs, ref)
	}
	if c.name == "Float" {
		for _, ref := range floatStreamReferences {
			ref.Owner = "Float"
			ref.Protocol = "printing"
			refs = append(refs, ref)
		}
	}
	if c.name == "Array" {
		refs = append(refs, MethodReference{Protocol: "instance creation", Selector: "new:", Header: "new: aSize", Owner: "Array class",
			Description: "Create a fixed-size array whose elements are initialized to nil."})
	}
	switch c.name {
	case "Integer", "Fraction", "Decimal", "Float", "Date", "DateTime", "Time", "Duration":
		refs = append(refs, MethodReference{Owner: c.name + " class", Protocol: "reading", Selector: "readFrom:", Header: "readFrom: input", Description: "Read one value from a stream or parse a complete String."}, MethodReference{Owner: c.name + " class", Protocol: "reading", Selector: "readFrom:ifFail:", Header: "readFrom: input ifFail: block", Description: "Evaluate the block on failure without advancing the cursor."})
	}
	if c.name == "Decimal" {
		refs = append(refs,
			MethodReference{Protocol: "instance creation", Selector: "fromString:", Header: "fromString: aString", Owner: "Decimal class", Description: "Parse fixed-point decimal text exactly."},
			MethodReference{Protocol: "instance creation", Selector: "fromInteger:", Header: "fromInteger: anInteger", Owner: "Decimal class", Description: "Construct a scale-zero Decimal from an Integer."},
		)
	}
	slices.SortFunc(refs, func(a, b MethodReference) int {
		if result := strings.Compare(a.Protocol, b.Protocol); result != 0 {
			return result
		}
		return strings.Compare(a.Selector, b.Selector)
	})
	return refs
}
