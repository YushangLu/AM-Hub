package engine

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

func TestLoginSteps(t *testing.T) {
	for _, mfa := range []bool{true, false} {
		transcript := "startup... MDL-ACCOUNT>   MDL-PASSWORD>connecting"
		expected := "name@example.invalid\np:a ss 你好\n"
		if mfa {
			transcript += "2FA code: "
			expected += "091234\n"
		}
		var sent bytes.Buffer
		items := [][]byte{[]byte("name@example.invalid"), []byte("p:a ss 你好"), []byte("091234")}
		err := loginDialogue(context.Background(), iotest.OneByteReader(strings.NewReader(transcript)), &sent, func(ctx context.Context, f LoginField) ([]byte, error) { return items[f], nil }, func(string) {})
		if err != nil || sent.String() != expected {
			t.Fatalf("dialogue failed: %v", err)
		}
		for i, v := range items {
			if i == 2 && !mfa {
				continue
			}
			if !bytes.Equal(v, make([]byte, len(v))) {
				t.Fatal("retained input")
			}
		}
	}
}
func TestLoginAbort(t *testing.T) {
	for _, v := range []string{"12345", "1234567", "12345x", "１２３４５６", "123\n45"} {
		if CheckEntry(Verification, []byte(v)) == nil {
			t.Fatal("bad code accepted")
		}
	}
	for _, v := range []string{"a:b", "x y", "x\x03", "\r", "x\n"} {
		if CheckEntry(Account, []byte(v)) == nil {
			t.Fatal("bad account accepted")
		}
	}
	var sent bytes.Buffer
	var calls int
	err := loginDialogue(context.Background(), strings.NewReader("2FA code: MDL-PASSWORD>MDL-ACCOUNT>"), &sent, func(ctx context.Context, f LoginField) ([]byte, error) { calls++; return nil, context.Canceled }, func(string) {})
	if calls != 1 || !errors.Is(err, context.Canceled) || sent.Len() != 0 {
		t.Fatal("unexpected credential write")
	}
}
