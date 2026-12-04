package marketplace

import "testing"

func TestNumericCents(t *testing.T) {
	tests := []struct {
		value string
		want  int64
	}{
		{value: "12.34", want: 1234},
		{value: "12.3", want: 1230},
		{value: "12.00", want: 1200},
	}
	for _, test := range tests {
		got, err := numericCents(test.value)
		if err != nil {
			t.Errorf("numericCents(%q) error = %v", test.value, err)
			continue
		}
		if got != test.want {
			t.Errorf("numericCents(%q) = %d, want %d", test.value, got, test.want)
		}
	}
}

func TestProductSlugHasIDAndCanBeParsed(t *testing.T) {
	slug := productSlug("Hollow Knight", 42)
	if slug != "hollow-knight-42" {
		t.Fatalf("productSlug() = %q", slug)
	}
	if id, ok := productIDFromSlug(slug); !ok || id != 42 {
		t.Fatalf("productIDFromSlug(%q) = (%d, %v)", slug, id, ok)
	}
}