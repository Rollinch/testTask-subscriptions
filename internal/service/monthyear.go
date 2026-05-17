package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type MonthYear struct {
	Time time.Time
}

func ParseMonthYear(s string) (MonthYear, error) {
	s = strings.TrimSpace(s)
	if _, err := time.Parse("01-2006", s); err != nil {
		return MonthYear{}, fmt.Errorf("invalid month-year format, expected MM-YYYY")
	}
	t, _ := time.Parse("01-2006", s)
	return MonthYear{Time: time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)}, nil
}

func (m MonthYear) String() string {
	if m.Time.IsZero() {
		return ""
	}
	return m.Time.Format("01-2006")
}

func (m MonthYear) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.String())
}

func (m *MonthYear) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return fmt.Errorf("month-year cannot be null")
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	parsed, err := ParseMonthYear(s)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}
