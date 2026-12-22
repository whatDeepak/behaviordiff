package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"version"}, &o, &e); code != 0 || o.String() != version+"\n" {
		t.Fatalf("code=%d out=%q", code, o.String())
	}
}

func TestUsageAndUnknown(t *testing.T) {
	var o, e bytes.Buffer
	if code := run(nil, &o, &e); code != 2 || !strings.Contains(e.String(), "usage") {
		t.Fatalf("code=%d err=%q", code, e.String())
	}
	if code := run([]string{"nope"}, &o, &e); code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestRunRequiresFlags(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"run"}, &o, &e); code != 2 || !strings.Contains(e.String(), "required") {
		t.Fatalf("code=%d err=%q", code, e.String())
	}
}

func TestDeltaRequiresBothSides(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"delta", "-old", "a"}, &o, &e); code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestCheckRequiresFlags(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"check", "--project", "."}, &o, &e); code != 2 || !strings.Contains(e.String(), "required") {
		t.Fatalf("code=%d err=%q", code, e.String())
	}
}
