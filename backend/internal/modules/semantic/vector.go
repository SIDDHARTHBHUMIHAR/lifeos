package semantic

import (
	"database/sql/driver"
	"fmt"
	"strconv"
	"strings"
)

// Vector is a Postgres real[] (e.g. {0.12,-0.5,…}).
type Vector []float32

func (v Vector) Value() (driver.Value, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(x), 'g', -1, 32))
	}
	b.WriteByte('}')
	return b.String(), nil
}

func (v *Vector) Scan(src any) error {
	var s string
	switch t := src.(type) {
	case string:
		s = t
	case []byte:
		s = string(t)
	case nil:
		*v = nil
		return nil
	default:
		return fmt.Errorf("vector: unsupported type %T", src)
	}
	s = strings.Trim(s, "{}")
	if s == "" {
		*v = Vector{}
		return nil
	}
	parts := strings.Split(s, ",")
	out := make(Vector, len(parts))
	for i, p := range parts {
		f, err := strconv.ParseFloat(p, 32)
		if err != nil {
			return fmt.Errorf("vector: %w", err)
		}
		out[i] = float32(f)
	}
	*v = out
	return nil
}
