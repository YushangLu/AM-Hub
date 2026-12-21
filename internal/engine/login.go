package engine

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"time"
	"unicode"
	"unicode/utf8"
)

type LoginField uint8

const (
	Account LoginField = iota
	Password
	Verification
)

// The receiver owns, and clears, the returned buffer. No strings from the
// terminal go to the renderer, diagnostics or disk.
type LoginPrompt func(context.Context, LoginField) ([]byte, error)

var errLoginPipe = errors.New("登录服务未就绪，请检查应用与内置服务是否配套")

func CheckEntry(field LoginField, b []byte) error {
	if len(b) == 0 || len(b) > 1024 || !utf8.Valid(b) || bytes.IndexFunc(b, unicode.IsControl) != -1 {
		return errors.New("请检查登录信息，不能包含换行或控制字符")
	}
	switch field {
	case Account:
		if bytes.IndexByte(b, ':') >= 0 || bytes.IndexFunc(b, unicode.IsSpace) != -1 {
			return errors.New("请检查 Apple 账户格式")
		}
	case Password:
		if b[len(b)-1] == ' ' {
			return errors.New("此登录服务不支持以空格结尾的密码")
		}
	case Verification:
		if len(b) != 6 || bytes.IndexFunc(b, func(r rune) bool { return r < '0' || r > '9' }) != -1 {
			return errors.New("请输入六位数字验证码")
		}
	default:
		return errLoginPipe
	}
	return nil
}

// Pace short bursts for the emulated UART. It has a very small receive FIFO.
func writeLogin(ctx context.Context, w io.Writer, b []byte) error {
	for len(b) > 0 {
		k := min(len(b), 4)
		if n, err := w.Write(b[:k]); err != nil || n != k {
			return errLoginPipe
		}
		b = b[k:]
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
	return nil
}
func loginDialogue(ctx context.Context, r io.Reader, w io.Writer, ask LoginPrompt, progress func(string)) error {
	// Read prompts even when split across buffers and without a trailing newline.
	// Ignore all other guest output. Only a single response per prompt is allowed.
	br := bufio.NewReaderSize(r, 512)
	pos := 0
	prompts := []string{"MDL-ACCOUNT>", "MDL-PASSWORD>", "2FA code: "}
	field := Account
	for {
		ch, e := br.ReadByte()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e == io.EOF && field >= Verification {
			return nil
		}
		if e != nil {
			return errLoginPipe
		}
		if int(field) >= len(prompts) {
			continue
		}
		key := prompts[field]
		if ch != key[pos] {
			pos = 0
			if ch != key[0] {
				continue
			}
		}
		pos++
		if pos != len(key) {
			continue
		}
		pos = 0
		data, err := ask(ctx, field)
		if err == nil {
			err = CheckEntry(field, data)
		}
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			err = writeLogin(ctx, w, data)
		}
		clear(data)
		if err != nil {
			return err
		}
		if n, e := w.Write([]byte{'\n'}); n != 1 || e != nil {
			return errLoginPipe
		}
		if field == Password {
			progress("正在登录 Apple Music…")
		}
		if field == Verification {
			progress("正在验证…")
		}
		field++
	}
}
