package httpsig

// Just enough of Structured Field Values (RFC 8941) for RFC 9421 and RFC
// 9530: a dictionary whose members are inner lists of strings, or byte
// sequences, each with parameters. Anything else is refused, not guessed
// at.

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

type member struct {
	name   string
	list   []listItem // an inner list
	bytes  []byte     // a byte sequence
	params []param
}

type listItem struct {
	text   string
	params []param
}

type sfParser struct {
	s string
	i int
}

func parseDictionary(s string) ([]member, error) {
	p := &sfParser{s: s}
	var out []member
	p.spaces()
	for p.i < len(p.s) {
		name, err := p.key()
		if err != nil {
			return nil, err
		}
		m := member{name: name}
		if p.peek() == '=' {
			p.i++
			switch p.peek() {
			case '(':
				if m.list, err = p.innerList(); err != nil {
					return nil, err
				}
			case ':':
				if m.bytes, err = p.byteSequence(); err != nil {
					return nil, err
				}
			default:
				// A bare item: read and kept as nothing.
				if _, err = p.bareItem(); err != nil {
					return nil, err
				}
			}
		}
		if m.params, err = p.parameters(); err != nil {
			return nil, err
		}
		out = append(out, m)
		p.ows()
		if p.i >= len(p.s) {
			break
		}
		if p.peek() != ',' {
			return nil, errors.New("members must be separated by commas")
		}
		p.i++
		p.ows()
		if p.i >= len(p.s) {
			return nil, errors.New("a trailing comma")
		}
	}
	return out, nil
}

func (p *sfParser) peek() byte {
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *sfParser) spaces() {
	for p.peek() == ' ' {
		p.i++
	}
}

func (p *sfParser) ows() {
	for p.peek() == ' ' || p.peek() == '\t' {
		p.i++
	}
}

func (p *sfParser) key() (string, error) {
	start := p.i
	c := p.peek()
	if !(c >= 'a' && c <= 'z') && c != '*' {
		return "", errors.New("a key must start with a lowercase letter")
	}
	for p.i < len(p.s) {
		c = p.s[p.i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || strings.IndexByte("_-.*", c) >= 0 {
			p.i++
			continue
		}
		break
	}
	return p.s[start:p.i], nil
}

func (p *sfParser) innerList() ([]listItem, error) {
	p.i++ // (
	var items []listItem
	for {
		p.spaces()
		if p.peek() == ')' {
			p.i++
			return items, nil
		}
		if p.peek() != '"' {
			return nil, errors.New("components must be strings")
		}
		text, err := p.str()
		if err != nil {
			return nil, err
		}
		params, err := p.parameters()
		if err != nil {
			return nil, err
		}
		items = append(items, listItem{text: text, params: params})
		if c := p.peek(); c != ' ' && c != ')' {
			return nil, errors.New("an inner list that does not close")
		}
	}
}

func (p *sfParser) str() (string, error) {
	p.i++ // "
	var b strings.Builder
	for p.i < len(p.s) {
		c := p.s[p.i]
		p.i++
		switch {
		case c == '\\':
			if p.i >= len(p.s) || (p.s[p.i] != '"' && p.s[p.i] != '\\') {
				return "", errors.New("a bad escape")
			}
			b.WriteByte(p.s[p.i])
			p.i++
		case c == '"':
			return b.String(), nil
		case c < 0x20 || c > 0x7e:
			return "", errors.New("a string with a character it may not hold")
		default:
			b.WriteByte(c)
		}
	}
	return "", errors.New("a string that does not end")
}

func (p *sfParser) byteSequence() ([]byte, error) {
	p.i++ // :
	end := strings.IndexByte(p.s[p.i:], ':')
	if end < 0 {
		return nil, errors.New("a byte sequence that does not end")
	}
	raw := p.s[p.i : p.i+end]
	p.i += end + 1
	return base64.StdEncoding.DecodeString(raw)
}

func (p *sfParser) parameters() ([]param, error) {
	var params []param
	for p.peek() == ';' {
		p.i++
		p.spaces()
		name, err := p.key()
		if err != nil {
			return nil, err
		}
		var value any = true
		if p.peek() == '=' {
			p.i++
			if value, err = p.bareItem(); err != nil {
				return nil, err
			}
		}
		params = append(params, param{name, value})
	}
	return params, nil
}

func (p *sfParser) bareItem() (any, error) {
	c := p.peek()
	switch {
	case c == '"':
		return p.str()
	case c == '-' || (c >= '0' && c <= '9'):
		start := p.i
		p.i++
		for p.peek() >= '0' && p.peek() <= '9' {
			p.i++
		}
		if p.peek() == '.' {
			return nil, errors.New("decimals are not read")
		}
		return strconv.ParseInt(p.s[start:p.i], 10, 64)
	case c == '?':
		p.i++
		switch p.peek() {
		case '1':
			p.i++
			return true, nil
		case '0':
			p.i++
			return false, nil
		}
		return nil, errors.New("a bad boolean")
	case c == ':':
		return p.byteSequence()
	case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '*':
		start := p.i
		for p.i < len(p.s) && strings.IndexByte(" ,;()=\"", p.s[p.i]) < 0 {
			p.i++
		}
		return token(p.s[start:p.i]), nil
	}
	return nil, errors.New("an item that cannot be read")
}
