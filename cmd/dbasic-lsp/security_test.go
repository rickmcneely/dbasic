package main

import (
	"bufio"
	"strings"
	"testing"
)

// The buffer for a message is made from its Content-Length before any of it
// arrives, so a huge length must be refused rather than allocated.
func TestHugeContentLengthIsRefused(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("Content-Length: 99999999999999\r\n\r\n{}"))
	if _, err := readMessage(r); err == nil {
		t.Error("a message claiming to be about 100 TB was accepted")
	}
	r = bufio.NewReader(strings.NewReader("Content-Length: 2\r\n\r\n{}"))
	if msg, err := readMessage(r); err != nil || string(msg) != "{}" {
		t.Errorf("an ordinary message: %q, %v", msg, err)
	}
}
