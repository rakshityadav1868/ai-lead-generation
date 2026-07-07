package icprules

import (
	"reflect"
	"testing"
)

func TestCleanGeographies(t *testing.T) {
	cases := []struct {
		name     string
		in       []string
		expected []string
	}{
		{
			name:     "Global to unrestricted",
			in:       []string{"global"},
			expected: []string{},
		},
		{
			name:     "Worldwide to unrestricted",
			in:       []string{"worldwide"},
			expected: []string{},
		},
		{
			name:     "United States remains restricted",
			in:       []string{"united states"},
			expected: []string{"united states"},
		},
		{
			name:     "Europe remains restricted",
			in:       []string{"europe"},
			expected: []string{"europe"},
		},
		{
			name:     "Global, English-speaking to unrestricted",
			in:       []string{"global", "english-speaking"},
			expected: []string{},
		},
		{
			name:     "Global with restricted region",
			in:       []string{"global", "europe"},
			expected: []string{"europe"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := cleanGeographies(tc.in)
			if len(res) == 0 && len(tc.expected) == 0 {
				return
			}
			if !reflect.DeepEqual(res, tc.expected) {
				t.Errorf("cleanGeographies(%v) = %v; expected %v", tc.in, res, tc.expected)
			}
		})
	}
}
