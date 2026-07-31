package model

import (
	"testing"
	"time"

	"gorm.io/gorm"
)

// TestTextArrayRoundTrip encodes and decodes each case, so a change to either
// direction that breaks the pair fails here rather than corrupting a tech stack.
func TestTextArrayRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		in   TextArray
	}{
		{"empty", TextArray{}},
		{"single", TextArray{"Go"}},
		{"multiple", TextArray{"Go", "React", "PostgreSQL"}},
		// The cases that break naive implementations.
		{"embedded comma", TextArray{"React, TypeScript", "Go"}},
		{"embedded double quote", TextArray{`he said "hi"`}},
		{"embedded backslash", TextArray{`C:\path\to`}},
		{"embedded braces", TextArray{"{not an array}"}},
		{"empty string element", TextArray{"", "Go"}},
		{"literal NULL text", TextArray{"NULL"}},
		{"leading space preserved", TextArray{"  padded  "}},
		{"unicode", TextArray{"Uzbek — o'zbek", "Русский"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := tc.in.Value()
			if err != nil {
				t.Fatalf("Value() error: %v", err)
			}
			literal, ok := encoded.(string)
			if !ok {
				t.Fatalf("Value() returned %T, want string", encoded)
			}

			var out TextArray
			if err := out.Scan(literal); err != nil {
				t.Fatalf("Scan(%q) error: %v", literal, err)
			}
			if len(out) != len(tc.in) {
				t.Fatalf("length mismatch: got %d %#v, want %d %#v",
					len(out), out, len(tc.in), tc.in)
			}
			for i := range tc.in {
				if out[i] != tc.in[i] {
					t.Errorf("element %d: got %q, want %q", i, out[i], tc.in[i])
				}
			}
		})
	}
}

// TestTextArrayScanFromPostgres covers literals as Postgres actually emits them,
// which is not the same as what Value produces — Postgres only quotes elements
// that need it, so the decoder has to handle both quoted and bare forms.
func TestTextArrayScanFromPostgres(t *testing.T) {
	cases := []struct {
		literal string
		want    []string
	}{
		{`{}`, []string{}},
		{`{Go}`, []string{"Go"}},
		{`{Go,React}`, []string{"Go", "React"}},
		{`{Go,"React, TypeScript"}`, []string{"Go", "React, TypeScript"}},
		{`{"he said \"hi\""}`, []string{`he said "hi"`}},
		{`{"C:\\path"}`, []string{`C:\path`}},
		// An unquoted NULL is the SQL null and becomes "". A quoted "NULL" is the
		// four-character string and must survive as such — this pair is the whole
		// reason the decoder tracks whether an element arrived quoted.
		{`{NULL,Go}`, []string{"", "Go"}},
		{`{"NULL",Go}`, []string{"NULL", "Go"}},
		{`{ Go , React }`, []string{"Go", "React"}},
	}

	for _, tc := range cases {
		t.Run(tc.literal, func(t *testing.T) {
			var got TextArray
			if err := got.Scan(tc.literal); err != nil {
				t.Fatalf("Scan error: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("element %d: got %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// TestTextArrayScanNil covers a NULL column: the field must become an empty
// slice, not nil, because encoding/json renders nil as `null` and a client doing
// `techStack.map(...)` would break.
func TestTextArrayScanNil(t *testing.T) {
	var got TextArray
	if err := got.Scan(nil); err != nil {
		t.Fatalf("Scan(nil) error: %v", err)
	}
	if got == nil {
		t.Fatal("Scan(nil) produced a nil slice; want empty")
	}
	if len(got) != 0 {
		t.Fatalf("Scan(nil) produced %#v; want empty", got)
	}
}

// TestTextArrayValueNil documents that a nil slice encodes as the empty array,
// which is what keeps `NOT NULL DEFAULT '{}'` columns satisfiable from a zero
// value struct.
func TestTextArrayValueNil(t *testing.T) {
	var a TextArray
	v, err := a.Value()
	if err != nil {
		t.Fatalf("Value() error: %v", err)
	}
	if v != "{}" {
		t.Fatalf("got %v, want {}", v)
	}
}

func TestTextArrayScanMalformed(t *testing.T) {
	for _, literal := range []string{"Go,React", "{Go", "Go}"} {
		var got TextArray
		if err := got.Scan(literal); err == nil {
			t.Errorf("Scan(%q) succeeded; want an error", literal)
		}
	}
}

// TestJSONColumnRoundTrip covers the jsonb adapter used for project metrics.
func TestJSONColumnRoundTrip(t *testing.T) {
	type metric struct {
		Label string `json:"label"`
		Value string `json:"value"`
	}

	in := JSONColumn[[]metric]{Data: []metric{
		{Label: "Concurrent sessions", Value: "10,000+"},
		{Label: "Violations reduced", Value: "~70%"},
	}}

	encoded, err := in.Value()
	if err != nil {
		t.Fatalf("Value() error: %v", err)
	}

	var out JSONColumn[[]metric]
	if err := out.Scan(encoded); err != nil {
		t.Fatalf("Scan error: %v", err)
	}
	if len(out.Data) != 2 || out.Data[0].Value != "10,000+" {
		t.Fatalf("round trip lost data: %#v", out.Data)
	}
}

func TestJSONColumnScanNull(t *testing.T) {
	var out JSONColumn[[]string]
	if err := out.Scan(nil); err != nil {
		t.Fatalf("Scan(nil) error: %v", err)
	}
	if out.Data != nil {
		t.Fatalf("Scan(nil) produced %#v; want zero value", out.Data)
	}
}

// TestDeletedAtConversion is the guard against the bug this helper exists to
// prevent: reading gorm.DeletedAt.Time without checking .Valid hands the domain
// a pointer to year 1, and IsDeleted() then reports true for every live row.
func TestDeletedAtConversion(t *testing.T) {
	if got := timePtr(gorm.DeletedAt{}); got != nil {
		t.Errorf("unset DeletedAt converted to %v; want nil", got)
	}

	when := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	got := timePtr(gorm.DeletedAt{Time: when, Valid: true})
	if got == nil || !got.Equal(when) {
		t.Errorf("set DeletedAt converted to %v; want %v", got, when)
	}

	if d := deletedAt(nil); d.Valid {
		t.Error("deletedAt(nil) produced a valid marker")
	}
	if d := deletedAt(&when); !d.Valid || !d.Time.Equal(when) {
		t.Errorf("deletedAt(&t) produced %#v; want valid %v", d, when)
	}
}
