package main

import (
	"errors"
	"strconv"
	"strings"
)

type split struct {
	tip, total, share, extra int64 // extra is the number of people who pay one cent more.
}

func calculate(amount, people, rate string) (split, error) {
	cents, ok := hundredths(amount, 99_999_999)
	if !ok {
		return split{}, errors.New("Bill: enter 0 to 999999.99 (up to 2 decimals).")
	}
	count, ok := digits(strings.TrimSpace(people))
	if !ok || count < 1 || count > 100 {
		return split{}, errors.New("People: enter a whole number from 1 to 100.")
	}
	basisPoints, ok := hundredths(rate, 10_000)
	if !ok {
		return split{}, errors.New("Tip: enter 0 to 100 (up to 2 decimals).")
	}

	// The input bounds keep the product within int64. Round the tip once,
	// half up to the nearest cent, before dividing the total among diners.
	tip := (cents*basisPoints + 5_000) / 10_000
	total := cents + tip
	return split{tip: tip, total: total, share: total / count, extra: total % count}, nil
}

func hundredths(text string, limit int64) (int64, bool) {
	integer, fraction, hasDot := strings.Cut(strings.TrimSpace(text), ".")
	value, ok := digits(integer)
	if !ok || value > limit/100 {
		return 0, false
	}
	value *= 100
	if hasDot {
		part, ok := digits(fraction)
		if !ok || len(fraction) > 2 {
			return 0, false
		}
		if len(fraction) == 1 {
			part *= 10
		}
		value += part
	}
	return value, value <= limit
}

func digits(text string) (int64, bool) {
	for _, digit := range text {
		if digit < '0' || digit > '9' {
			return 0, false
		}
	}
	value, err := strconv.ParseInt(text, 10, 64)
	return value, err == nil
}
