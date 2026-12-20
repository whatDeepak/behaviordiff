package main

import (
	"bytes"
	"testing"
)

func TestVersion(t *testing.T) {
	var b bytes.Buffer
	if code := run([]string{"version"}, &b); code != 0 || b.String() != version+"\n" {
		t.Fatalf("code=%d out=%q", code, b.String())
	}
}

func TestUsage(t *testing.T) {
	var b bytes.Buffer
	if code := run(nil, &b); code != 2 {
		t.Fatalf("code=%d", code)
	}
}
