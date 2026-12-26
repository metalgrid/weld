package main

import (
	"strconv"
	"strings"
	"testing"
)

func TestCalculate(t *testing.T) {
	for _, tc := range []struct {
		name, amount, people, rate string
		want                       split
	}{
		{"uneven dinner", "84.50", "3", "18", split{1521, 9971, 3323, 2}},
		{"half a cent rounds up", "0.01", "2", "50", split{1, 2, 1, 0}},
		{"below half rounds down", "0.01", "2", "49.99", split{0, 1, 0, 1}},
		{"one decimal and whitespace", " 12.5 ", " 1 ", " 8.5 ", split{106, 1356, 1356, 0}},
		{"zero bill and tip", "0", "100", "0", split{}},
		{"upper bounds", "999999.99", "100", "100", split{99999999, 199999998, 1999999, 98}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := calculate(tc.amount, tc.people, tc.rate)
			if err != nil || got != tc.want {
				t.Fatalf("calculate = %+v, %v; want %+v", got, err, tc.want)
			}
			people, _ := strconv.ParseInt(strings.TrimSpace(tc.people), 10, 64)
			if got.share*people+got.extra != got.total || got.extra < 0 || got.extra >= people {
				t.Fatalf("split does not conserve cents: %+v for %d people", got, people)
			}
		})
	}
}

func TestCalculateRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct{ amount, people, rate, field string }{
		{"", "1", "0", "Bill"},
		{"12.", "1", "0", "Bill"},
		{".50", "1", "0", "Bill"},
		{"0.001", "1", "0", "Bill"},
		{"-1", "1", "0", "Bill"},
		{"1,000", "1", "0", "Bill"},
		{"1e3", "1", "0", "Bill"},
		{"$10", "1", "0", "Bill"},
		{"1000000.00", "1", "0", "Bill"},
		{"9223372036854775807.99", "1", "0", "Bill"},
		{"1", "0", "0", "People"},
		{"1", "101", "0", "People"},
		{"1", "2.5", "0", "People"},
		{"1", "+2", "0", "People"},
		{"1", "２", "0", "People"},
		{"1", "1", "-1", "Tip"},
		{"1", "1", "100.01", "Tip"},
		{"1", "1", "20%", "Tip"},
	} {
		if got, err := calculate(tc.amount, tc.people, tc.rate); err == nil || !strings.HasPrefix(err.Error(), tc.field+":") || got != (split{}) {
			t.Errorf("calculate(%q, %q, %q) = %+v, %v; want %s error and no split", tc.amount, tc.people, tc.rate, got, err, tc.field)
		}
	}
}
