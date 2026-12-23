package main

import (
	"strings"
	"testing"
)

func TestChecklist(t *testing.T) {
	var b strings.Builder
	if render(strings.NewReader(" Fix date \n\nShip\n"), &b) != nil || b.String() != "- [ ] Fix date\n- [ ] Ship\n" {
		t.Fatal(b.String())
	}
}
