package luhn

import "testing"

func TestValid(t *testing.T) {
	tests := []struct {
		name   string
		number string
		want   bool
	}{
		{name: "valid from spec (orders)", number: "12345678903", want: true},
		{name: "valid from spec (orders list)", number: "9278923470", want: true},
		{name: "valid from spec (withdraw)", number: "2377225624", want: true},
		{name: "valid classic", number: "79927398713", want: true},
		{name: "valid single zero", number: "0", want: true},
		{name: "invalid checksum", number: "12345678900", want: false},
		{name: "invalid classic", number: "79927398710", want: false},
		{name: "empty", number: "", want: false},
		{name: "letters", number: "12345a78903", want: false},
		{name: "spaces", number: "1234 5678 903", want: false},
		{name: "negative sign", number: "-12345678903", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Valid(tt.number); got != tt.want {
				t.Errorf("Valid(%q) = %v, want %v", tt.number, got, tt.want)
			}
		})
	}
}
