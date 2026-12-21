package logrange

import (
	"errors"
	"math"
	"net/url"
	"strconv"
)

const MaxCursorPageSize = 100

// CursorPage is a bounded descending-ID page. BeforeID=0 means the first page.
// Cursor IDs are decimal strings at the HTTP/JSON boundary, not JS numbers.
type CursorPage struct {
	Size     int
	BeforeID uint64
}

func (p CursorPage) Valid() bool {
	return p.Size >= 1 && p.Size <= MaxCursorPageSize && p.BeforeID <= math.MaxInt64
}

// ParseCursorPage selects the new cursor mode only when page_size/before_id is
// explicitly present. Legacy limit-only clients keep their existing behavior.
func ParseCursorPage(q url.Values) (CursorPage, bool, error) {
	sizes, sizeSet := q["page_size"]
	before, beforeSet := q["before_id"]
	if !sizeSet && !beforeSet {
		return CursorPage{}, false, nil
	}
	invalid := errors.New("无效的日志分页参数")
	if !sizeSet || len(sizes) != 1 || (beforeSet && len(before) != 1) {
		return CursorPage{}, true, invalid
	}
	size, err := strconv.ParseUint(sizes[0], 10, 8)
	if err != nil || strconv.FormatUint(size, 10) != sizes[0] || size == 0 || size > MaxCursorPageSize {
		return CursorPage{}, true, invalid
	}
	page := CursorPage{Size: int(size)}
	if beforeSet {
		id, err := strconv.ParseUint(before[0], 10, 63)
		if err != nil || id == 0 || strconv.FormatUint(id, 10) != before[0] {
			return CursorPage{}, true, invalid
		}
		page.BeforeID = id
	}
	return page, true, nil
}
