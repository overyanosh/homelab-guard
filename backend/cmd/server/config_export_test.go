package main

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestSafeExportName(t *testing.T) {
	cases := map[string]string{
		"searxng":          "searxng",
		"my stack":         "my_stack",
		"../etc/passwd":    "etc_passwd",
		".hidden":          "hidden",
		"":                 "item",
		"stack/with:chars": "stack_with_chars",
	}
	for input, want := range cases {
		if got := safeExportName(input); got != want {
			t.Fatalf("safeExportName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCsvSet(t *testing.T) {
	got := csvSet("alpha, beta,,alpha, gamma ")
	for _, name := range []string{"alpha", "beta", "gamma"} {
		if !got[name] {
			t.Fatalf("csvSet missing %q: %+v", name, got)
		}
	}
	if got[""] {
		t.Fatalf("csvSet should ignore empty entries: %+v", got)
	}
}

func TestAddZipFile(t *testing.T) {
	buf := &bytes.Buffer{}
	zw := zip.NewWriter(buf)
	if err := addZipFile(zw, "stacks/demo/docker-compose.yml", "services: {}\n"); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(reader.File) != 1 || reader.File[0].Name != "stacks/demo/docker-compose.yml" {
		t.Fatalf("unexpected zip contents: %+v", reader.File)
	}
}
