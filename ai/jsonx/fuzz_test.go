package jsonx

import (
	"encoding/json"
	"testing"
)

func FuzzDecode(f *testing.F) {
	f.Add("prose {'name': 'abc',}")
	f.Add(`{"ok":true}`)
	f.Fuzz(func(t *testing.T, s string) {
		for _, decode := range []func(string, any) error{LenientUnmarshal, UnmarshalObject} {
			var raw json.RawMessage
			if decode(s, &raw) == nil && !json.Valid(raw) {
				t.Fatal("invalid recovered JSON")
			}
		}
	})
}
