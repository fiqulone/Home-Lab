package protocol

import (
	"encoding/binary"
	"net"
)

func Send(conn net.Conn, data []byte) error {
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(data)))
	if _, err := conn.Write(size[:]); err != nil {
		return err
	}
	for len(data) > 0 {
		n := min(len(data), 32768)
		if sent, err := conn.Write(data[:n]); err != nil || sent != n {
			return ErrDenied
		}
		data = data[n:]
	}
	return nil
}

func Receive(conn net.Conn, limit int) ([]byte, error) {
	var size [5]byte
	if n, err := conn.Read(size[:]); err != nil || n != 4 {
		return nil, ErrDenied
	}
	length := int(binary.BigEndian.Uint32(size[:]))
	if length > limit {
		return nil, ErrDenied
	}
	data := make([]byte, length)
	for pos := 0; pos < length; {
		count := min(length-pos, 32768)
		if n, err := conn.Read(data[pos : pos+count]); err != nil || n != count {
			return nil, ErrDenied
		}
		pos += count
	}
	return data, nil
}
