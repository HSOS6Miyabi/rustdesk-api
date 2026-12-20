package logrange

import (
	"errors"
	"strings"
	"time"
)

const layout = "2006-01-02"

type Range struct {
	FromSet, ToSet bool
	From           time.Time // inclusive stored-calendar midnight
	To             time.Time // exclusive next stored-calendar midnight
}

func Parse(from, through string) (Range, error) {
	var r Range
	for i, raw := range []string{strings.TrimSpace(from), strings.TrimSpace(through)} {
		if raw == "" {
			continue
		}
		d, err := time.Parse(layout, raw)
		if err != nil || d.Year() < 1 || d.Format(layout) != raw {
			if i == 0 {
				return Range{}, errors.New("无效的开始日期")
			}
			return Range{}, errors.New("无效的结束日期")
		}
		if i == 0 {
			r.From = d
			r.FromSet = true
		} else {
			r.To = d.AddDate(0, 0, 1)
			r.ToSet = true
		}
	}
	if r.FromSet && r.ToSet && !r.From.Before(r.To) {
		return Range{}, errors.New("开始日期不能晚于结束日期")
	}
	return r, nil
}
