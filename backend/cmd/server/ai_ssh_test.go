package main

import "testing"

func TestParseAICommandOutputIgnoresEcho(t *testing.T) {
	marker := "HGtest"
	raw := "echo __HGtest_BEGIN__ ... __HGtest_END__:0\r\n" +
		"\x1b[32m__HGtest_BEGIN__\x1b[0m\r\n" +
		"hello\r\n" +
		"__HGtest_END__:7\r\n"
	output, exitCode, ok := parseAICommandOutput(raw, marker)
	if !ok {
		t.Fatal("output was not recognized")
	}
	if output != "hello" || exitCode != 7 {
		t.Fatalf("output=%q exit=%d", output, exitCode)
	}
}

func TestShellQuote(t *testing.T) {
	if got := shellQuote("a'b"); got != `'a'\''b'` {
		t.Fatalf("shellQuote = %q", got)
	}
}
