package play

import (
	"encoding/binary"
	"errors"
)

type pbuf []byte

func (m *pbuf) tag(f, wire int) { *m = binary.AppendUvarint(*m, uint64(f<<3|wire)) }

func (m *pbuf) num(f int, v uint64) {
	m.tag(f, 0)
	*m = binary.AppendUvarint(*m, v)
}

func (m *pbuf) fixed64(f int, v uint64) {
	m.tag(f, 1)
	*m = binary.LittleEndian.AppendUint64(*m, v)
}

func (m *pbuf) raw(f int, b []byte) {
	m.tag(f, 2)
	*m = binary.AppendUvarint(*m, uint64(len(b)))
	*m = append(*m, b...)
}

func (m *pbuf) str(f int, s string) { m.raw(f, []byte(s)) }
func (m *pbuf) msg(f int, b pbuf)   { m.raw(f, b) }

type pfield struct {
	n uint64
	b []byte
}

type pmsg map[int][]pfield

var errProto = errors.New("bad protobuf response")

func parse(b []byte) (pmsg, error) {
	m := pmsg{}
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return nil, errProto
		}
		b = b[n:]
		var f pfield
		switch key & 7 {
		case 0:
			f.n, n = binary.Uvarint(b)
			if n <= 0 {
				return nil, errProto
			}
			b = b[n:]
		case 1:
			if len(b) < 8 {
				return nil, errProto
			}
			f.n, b = binary.LittleEndian.Uint64(b), b[8:]
		case 2:
			l, n := binary.Uvarint(b)
			if n <= 0 || uint64(len(b)-n) < l {
				return nil, errProto
			}
			f.b, b = b[n:n+int(l)], b[n+int(l):]
		case 5:
			if len(b) < 4 {
				return nil, errProto
			}
			f.n, b = uint64(binary.LittleEndian.Uint32(b)), b[4:]
		default:
			return nil, errProto
		}
		m[int(key>>3)] = append(m[int(key>>3)], f)
	}
	return m, nil
}

func (m pmsg) get(path ...int) pmsg {
	for _, f := range path {
		if len(m[f]) == 0 {
			return pmsg{}
		}
		m, _ = parse(m[f][0].b)
		if m == nil {
			return pmsg{}
		}
	}
	return m
}

func (m pmsg) all(f int) []pmsg {
	var out []pmsg
	for _, v := range m[f] {
		if p, err := parse(v.b); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func (m pmsg) str(f int) string {
	if len(m[f]) == 0 {
		return ""
	}
	return string(m[f][0].b)
}

func (m pmsg) num(f int) uint64 {
	if len(m[f]) == 0 {
		return 0
	}
	return m[f][0].n
}
