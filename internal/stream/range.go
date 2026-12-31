package stream

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// span is the bytes from first to last, both included.
type span struct{ first, last int64 }

func (s span) length() int64 { return s.last - s.first + 1 }

func (s span) of(size int64) string { return fmt.Sprintf("bytes %d-%d/%d", s.first, s.last, size) }

var errRange = errors.New("no such part")

// parseRange is the part of a file of size a Range header asks for; part is false for all of it. One that isn't
// understood, or asks for several parts at once, gets the whole file, as HTTP lets it (RFC 9110, 14.2).
func parseRange(header string, size int64) (s span, part bool, err error) {
	whole := span{0, size - 1}
	spec, ok := strings.CutPrefix(header, "bytes=")
	if !ok || strings.Contains(spec, ",") {
		return whole, false, nil
	}
	from, to, ok := strings.Cut(strings.TrimSpace(spec), "-")
	if !ok {
		return whole, false, nil
	}
	number := func(v string) (int64, bool) {
		n, err := strconv.ParseUint(v, 10, 63)
		return int64(n), err == nil // #nosec G115 -- 63 bits
	}
	if from == "" { // the last so many
		n, ok := number(to)
		switch {
		case !ok:
			return whole, false, nil
		case n == 0 || size == 0:
			return span{}, false, errRange
		}
		return span{max(0, size-n), size - 1}, true, nil
	}
	first, ok := number(from)
	if !ok {
		return whole, false, nil
	}
	last := size - 1
	if to != "" {
		n, ok := number(to)
		if !ok || n < first {
			return whole, false, nil
		}
		last = min(last, n)
	}
	if first >= size {
		return span{}, false, errRange
	}
	return span{first, last}, true, nil
}

// parseContentRange is what a 206 answer says it holds.
func parseContentRange(header string) (s span, size int64, ok bool) {
	var n int
	n, err := fmt.Sscanf(header, "bytes %d-%d/%d", &s.first, &s.last, &size)
	return s, size, err == nil && n == 3 && s.first >= 0 && s.first <= s.last && s.last < size
}
