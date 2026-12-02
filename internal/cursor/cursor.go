package cursor

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Cursor struct {
	Nanos int64
	ID    string
}

func (c Cursor) Time() time.Time {
	return time.Unix(0, c.Nanos).UTC()
}

func Encode(nanos int64, id string) string {
	raw := strconv.FormatInt(nanos, 10) + "|" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func (c Cursor) Encode() string {
	return Encode(c.Nanos, c.ID)
}

func Decode(s string) (*Cursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("cursor: invalid base64: %w", err)
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 || parts[1] == "" {
		return nil, fmt.Errorf("cursor: malformed payload")
	}
	nanos, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("cursor: invalid timestamp: %w", err)
	}
	return &Cursor{Nanos: nanos, ID: parts[1]}, nil
}
