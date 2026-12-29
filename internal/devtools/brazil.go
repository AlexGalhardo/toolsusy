package devtools

import (
	"regexp"
	"strings"
)

func digitsOf(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}

		return r
	}, s)
}

// repeated reports a number made of one character.
func repeated(s string) bool { return s != "" && strings.Count(s, s[:1]) == len(s) }

func cpfCheck(base string) byte {
	sum := 0
	for i := range len(base) {
		sum += int(base[i]-'0') * (len(base) + 1 - i)
	}

	r := sum * 10 % 11
	if r == 10 {
		r = 0
	}

	return byte('0' + r)
}

// CPFValid checks the two check digits of a CPF, punctuation or not.
func CPFValid(input string) bool {
	s := digitsOf(input)
	if len(s) != 11 || repeated(s) {
		return false
	}

	return cpfCheck(s[:9]) == s[9] && cpfCheck(s[:10]) == s[10]
}

// CPFFormat writes eleven digits as 000.000.000-00.
func CPFFormat(s string) string {
	d := digitsOf(s)
	cut := func(from, to int) string { return d[min(from, len(d)):min(to, len(d))] }

	return cut(0, 3) + "." + cut(3, 6) + "." + cut(6, 9) + "-" + cut(9, len(d))
}

// CPFGenerate makes a number that passes the check digits.
func CPFGenerate() string {
	for {
		base := make([]byte, 9)
		for i := range base {
			base[i] = "0123456789"[randomInt(10)]
		}

		s := string(base)
		if repeated(s) {
			continue
		}

		s += string(cpfCheck(s))

		return s + string(cpfCheck(s))
	}
}

// cnpjCheck weighs each character by its ASCII code less 48, which covers the
// alphanumeric format.
func cnpjCheck(chars string) byte {
	n := len(chars)
	sum := 0

	for i := range n {
		sum += int(chars[i]-'0') * ((n-1-i)%8 + 2)
	}

	r := sum % 11
	if r < 2 {
		return '0'
	}

	return byte('0' + 11 - r)
}

// CNPJClean is the upper-case letters and digits of an input.
func CNPJClean(s string) string {
	return strings.Map(func(r rune) rune {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') {
			return r
		}

		return -1
	}, strings.ToUpper(s))
}

var cnpjPattern = regexp.MustCompile(`^[0-9A-Z]{12}\d{2}$`)

// CNPJValid checks the two check digits of a numeric or alphanumeric CNPJ.
func CNPJValid(input string) bool {
	s := CNPJClean(input)
	if !cnpjPattern.MatchString(s) || repeated(s) {
		return false
	}

	return cnpjCheck(s[:12]) == s[12] && cnpjCheck(s[:13]) == s[13]
}

// CNPJFormat writes fourteen characters as 00.000.000/0000-00.
func CNPJFormat(input string) string {
	s := CNPJClean(input)
	cut := func(from, to int) string { return s[min(from, len(s)):min(to, len(s))] }

	return cut(0, 2) + "." + cut(2, 5) + "." + cut(5, 8) + "/" + cut(8, 12) + "-" + cut(12, len(s))
}

const alphanumerics = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// CNPJGenerate makes the head office number of an invented company.
func CNPJGenerate(alphanumeric bool) string {
	size := 10
	if alphanumeric {
		size = len(alphanumerics)
	}

	root := make([]byte, 8)
	for i := range root {
		root[i] = alphanumerics[randomInt(size)]
	}

	s := string(root) + "0001"
	s += string(cnpjCheck(s))

	return s + string(cnpjCheck(s))
}

// CEPNormalize returns the eight digits of a CEP, or false if there are not
// eight.
func CEPNormalize(input string) (string, bool) {
	d := digitsOf(input)
	if len(d) != 8 {
		return "", false
	}

	return d, true
}
