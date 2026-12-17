package philips

import (
	"errors"
	"strings"
	"testing"
)

// encrypted was made with EncryptionContext of aioairctrl 0.3.1. Its counter
// goes up before it encrypts, so key is one above the key it was given.
var encrypted = []struct {
	name, plaintext, payload string
	key                      clientKey
}{
	{
		name:      "write",
		key:       0x00A3F1C2,
		plaintext: `{"state":{"desired":{"CommandType":"app","DeviceId":"","EnduserId":"","D03102":0}}}`,
		payload:   "00A3F1C247309AA1B6C3BBB04F72213021CBB9A4BB15000A8706AB4BDB4C6069F4F2041B4E289E23048902B13AB32B36D5A935CBE3B078D4D5B7EA0C757B087B029A6BF521A1FE98BA0EEE424B389F8FBC5F995E70C0580898AD8790F2CBD25BB88AE38178F1DF8AD12341BAAC5E375049D8C3A4858DD29D06810FE3852CCEB87192AB9F",
	},
	{
		name:      "whole block, counter wrapped",
		key:       0,
		plaintext: "0123456789abcdef",
		payload:   "00000000FA8381ABBBAED5A025C20C8860400ECC329D25055E5E9671CDF4E222B9B4280A6AD9300049210C3B89CB3EA6531208697A2C9F762A3EE82BDE09D85C5143AACA",
	},
	{
		name:    "empty",
		key:     0x10,
		payload: "0000001008038590E6E3F910B5B9669ED869CFE7BBAE9AE906D553738AAA71539E2CC5F941A39D134EDC4CA6BBBA904128FBB747",
	},
}

func TestEncryptionMatchesAioairctrl(t *testing.T) {
	for _, tc := range encrypted {
		t.Run(tc.name, func(t *testing.T) {
			payload, err := encrypt(tc.key, []byte(tc.plaintext))
			if err != nil || string(payload) != tc.payload {
				t.Errorf("encrypted to %s, error %v, want %s", payload, err, tc.payload)
			}
			text, err := decrypt([]byte(tc.payload))
			if err != nil || string(text) != tc.plaintext {
				t.Errorf("decrypted to %q, error %v, want %q", text, err, tc.plaintext)
			}
		})
	}
}

func TestDecryptRejects(t *testing.T) {
	good := encrypted[0].payload
	sign := func(body string) string { return body + digest(body) }
	for name, payload := range map[string]string{
		"nothing":          "",
		"only a digest":    good[len(good)-digestSize:],
		"changed":          strings.Replace(good, "47309A", "47309B", 1),
		"cut short":        good[:len(good)-1],
		"no ciphertext":    sign("00A3F1C2"),
		"part of a block":  sign("00A3F1C2" + "47309AA1"),
		"not hex":          sign("00A3F1C2" + strings.Repeat("xy", 16)),
		"padding is wrong": sign(good[:keyChars+32]),
	} {
		t.Run(name, func(t *testing.T) {
			if text, err := decrypt([]byte(payload)); !errors.Is(err, ErrUnreadable) {
				t.Errorf("got %q, error %v, want ErrUnreadable", text, err)
			}
		})
	}
}

func TestParseKey(t *testing.T) {
	if key, err := parseKey([]byte("00A3F1C2")); err != nil || key != 0x00A3F1C2 {
		t.Errorf("got %v, error %v", key, err)
	}
	for _, text := range []string{"", "A3F1C2", "00A3F1C2F", "00A3F1CX", "+0A3F1C2"} {
		if key, err := parseKey([]byte(text)); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%q gives %v, error %v, want ErrUnreadable", text, key, err)
		}
	}
}
