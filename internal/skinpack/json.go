package skinpack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Obj is a JSON object that keeps its keys' order: the order of a pack's
// fields matters, as rand's slots count them depth first (draw.go).
type Obj struct {
	Keys []string
	M    map[string]any
}

// Get is the value under key, nil when there is none.
func (o *Obj) Get(key string) any {
	if o == nil {
		return nil
	}
	return o.M[key]
}

// Has says whether the object has key.
func (o *Obj) Has(key string) bool {
	if o == nil {
		return false
	}
	_, ok := o.M[key]
	return ok
}

// decode reads one JSON value: nil, bool, float64, string, []any or *Obj.
func decode(data []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	v, err := decodeValue(d)
	if err == nil {
		if _, err2 := d.Token(); err2 != io.EOF {
			err = errors.New("more after the end of the JSON")
		}
	}
	if err != nil {
		line, col := lineCol(data, d.InputOffset())
		var se *json.SyntaxError
		if errors.As(err, &se) {
			line, col = lineCol(data, se.Offset)
		}
		return nil, fmt.Errorf("line %d, column %d: %v", line, col, err)
	}
	return v, nil
}

func decodeValue(d *json.Decoder) (any, error) {
	t, err := d.Token()
	if err != nil {
		if err == io.EOF {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	switch t := t.(type) {
	case json.Delim:
		switch t {
		case '{':
			o := &Obj{M: map[string]any{}}
			for d.More() {
				kt, err := d.Token()
				if err != nil {
					return nil, err
				}
				k, _ := kt.(string)
				v, err := decodeValue(d)
				if err != nil {
					return nil, err
				}
				if _, dup := o.M[k]; dup {
					return nil, fmt.Errorf("the key %q twice in one object", k)
				}
				o.Keys = append(o.Keys, k)
				o.M[k] = v
			}
			if _, err := d.Token(); err != nil {
				return nil, err
			}
			return o, nil
		case '[':
			a := []any{}
			for d.More() {
				v, err := decodeValue(d)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			if _, err := d.Token(); err != nil {
				return nil, err
			}
			return a, nil
		}
		return nil, fmt.Errorf("unexpected %v", t)
	default:
		return t, nil
	}
}

func lineCol(data []byte, off int64) (int, int) {
	if off > int64(len(data)) {
		off = int64(len(data))
	}
	line, col := 1, 1
	for _, b := range data[:off] {
		if b == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return line, col
}
