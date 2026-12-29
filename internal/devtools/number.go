package devtools

import (
	"encoding/json"
	"math"
	"strconv"
)

// maxSafeInteger is the largest integer a double holds without gaps.
const maxSafeInteger = 1<<53 - 1

// float is the double JavaScript reads a JSON number as.
func float(n json.Number) float64 {
	// A number out of range parses as an infinity, which is also what
	// JSON.parse gives, so the error says nothing more.
	f, _ := strconv.ParseFloat(n.String(), 64)

	return f
}

// jsNumber prints a double as JavaScript does.
func jsNumber(f float64) string {
	switch {
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		return "0"
	}

	// encoding/json follows the ECMAScript format for finite numbers.
	b, err := json.Marshal(f)
	if err != nil {
		return "NaN"
	}

	return string(b)
}

// doubles writes a value as JSON.stringify writes what JSON.parse read: numbers
// become doubles, so 1.10 and 1.1 are the same text. exact keeps an integer a
// double cannot hold as written.
func doubles(value any, exact bool) any {
	switch v := value.(type) {
	case json.Number:
		f := float(v)
		if exact && isIntegerText(v.String()) && math.Abs(f) > maxSafeInteger {
			return v
		}

		if math.IsInf(f, 0) {
			return nil
		}

		return json.Number(jsNumber(f))
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = doubles(item, exact)
		}

		return out
	case *Object:
		out := newObject()
		for _, k := range v.keys {
			out.set(k, doubles(v.values[k], exact))
		}

		return out
	}

	return value
}

func isIntegerText(s string) bool {
	if s != "" && s[0] == '-' {
		s = s[1:]
	}

	return s != "" && digits(s) == len(s)
}
