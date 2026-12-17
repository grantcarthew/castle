package philips

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// CoAP message format, RFC 7252 section 3.
const (
	version        = 1
	nonConfirmable = 1
	headerSize     = 4
	maxToken       = 8
	payloadMarker  = 0xFF

	codeGet  = 0x01
	codePost = 0x02

	optionObserve = 6
	optionURIPath = 11
)

var errMalformed = errors.New("malformed CoAP message")

// message is a CoAP message, without the options of one received.
type message struct {
	code    byte
	id      uint16
	token   string
	observe bool
	path    []string
	payload []byte
}

// encode writes m as a non-confirmable request. An observe option of 0, which
// subscribes, is written with no value.
func (m message) encode() []byte {
	b := []byte{version<<6 | nonConfirmable<<4 | byte(len(m.token)), m.code}
	b = binary.BigEndian.AppendUint16(b, m.id)
	b = append(b, m.token...)
	last := 0
	option := func(number int, value string) {
		b = append(b, byte(number-last)<<4|byte(len(value)))
		b = append(b, value...)
		last = number
	}
	if m.observe {
		option(optionObserve, "")
	}
	for _, segment := range m.path {
		option(optionURIPath, segment)
	}
	if len(m.payload) > 0 {
		b = append(b, payloadMarker)
		b = append(b, m.payload...)
	}
	return b
}

func decode(b []byte) (message, error) {
	if len(b) < headerSize || b[0]>>6 != version {
		return message{}, errMalformed
	}
	tokenSize := int(b[0] & 0x0F)
	if tokenSize > maxToken || len(b) < headerSize+tokenSize {
		return message{}, errMalformed
	}
	m := message{
		code:  b[1],
		id:    binary.BigEndian.Uint16(b[2:]),
		token: string(b[headerSize : headerSize+tokenSize]),
	}
	b = b[headerSize+tokenSize:]
	for len(b) > 0 {
		if b[0] == payloadMarker {
			if len(b) == 1 {
				return message{}, errMalformed
			}
			m.payload = b[1:]
			break
		}
		rest, err := skipOption(b)
		if err != nil {
			return message{}, err
		}
		b = rest
	}
	return m, nil
}

func skipOption(b []byte) ([]byte, error) {
	delta, size := int(b[0]>>4), int(b[0]&0x0F)
	b = b[1:]
	_, b, err := extended(delta, b)
	if err != nil {
		return nil, err
	}
	size, b, err = extended(size, b)
	if err != nil {
		return nil, err
	}
	if len(b) < size {
		return nil, errMalformed
	}
	return b[size:], nil
}

// extended resolves an option's delta or length, whose larger values continue
// in the bytes after it.
func extended(n int, b []byte) (int, []byte, error) {
	switch {
	case n < 13:
		return n, b, nil
	case n == 13 && len(b) >= 1:
		return int(b[0]) + 13, b[1:], nil
	case n == 14 && len(b) >= 2:
		return int(binary.BigEndian.Uint16(b)) + 269, b[2:], nil
	}
	return 0, nil, errMalformed
}

// check returns an error for a reply that reports one.
func (m message) check() error {
	if class := m.code >> 5; class != 2 {
		return fmt.Errorf("%w: CoAP code %d.%02d", ErrRefused, class, m.code&0x1F)
	}
	return nil
}
