package main

import "testing"

func TestSecretFlag(t *testing.T) {
	var s secretFlag
	for _, bad := range []string{"", "=file", "NAME=", "a b=file", "1X=file"} {
		if s.Set(bad) == nil {
			t.Errorf("-secret %q was taken", bad)
		}
	}
	if err := s.Set("TOKEN=/a/file"); err != nil || s.Set("TOKEN") == nil {
		t.Errorf("a secret given once must be taken, and given twice refused (%v)", err)
	}
}
