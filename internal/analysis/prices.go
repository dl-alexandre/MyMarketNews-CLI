// Package analysis evaluates commodity prices returned by the MPR API.
package analysis

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type Observation struct {
	Date  string         `json:"date,omitempty"`
	Value float64        `json:"value"`
	Row   map[string]any `json:"row"`
}

type Alert struct {
	Field        string        `json:"field"`
	Direction    string        `json:"direction"`
	Threshold    float64       `json:"threshold"`
	Triggered    bool          `json:"triggered"`
	Observations int           `json:"observations"`
	Matches      []Observation `json:"matches"`
}

type PeriodSummary struct {
	Start string  `json:"start"`
	End   string  `json:"end"`
	Count int     `json:"count"`
	Mean  float64 `json:"mean"`
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
}

type Comparison struct {
	Field         string        `json:"field"`
	PeriodA       PeriodSummary `json:"period_a"`
	PeriodB       PeriodSummary `json:"period_b"`
	MeanChange    float64       `json:"mean_change"`
	PercentChange *float64      `json:"percent_change,omitempty"`
}

// Extract reads MPR's results envelope (or a top-level row array) and extracts
// numeric values from one field. Currency symbols, commas, and accounting
// parentheses in string values are accepted.
func Extract(payload []byte, field, dateField string) ([]Observation, error) {
	field = strings.TrimSpace(field)
	if field == "" {
		return nil, errors.New("price field is required")
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode MPR response: %w", err)
	}
	rows, err := responseRows(decoded)
	if err != nil {
		return nil, err
	}
	observations := make([]Observation, 0, len(rows))
	for index, row := range rows {
		value, ok := lookupFold(row, field)
		if !ok {
			return nil, fmt.Errorf("price field %q was not present in result row %d", field, index+1)
		}
		price, ok := numericValue(value)
		if !ok {
			// USDA rows commonly use an empty value for unavailable prices.
			if value == nil || strings.TrimSpace(fmt.Sprint(value)) == "" {
				continue
			}
			return nil, fmt.Errorf("price field %q in result row %d is not numeric: %v", field, index+1, value)
		}
		date := ""
		if dateField != "" {
			if rawDate, found := lookupFold(row, dateField); found && rawDate != nil {
				date = fmt.Sprint(rawDate)
			}
		}
		observations = append(observations, Observation{Date: date, Value: price, Row: row})
	}
	return observations, nil
}

func EvaluateAlert(field, direction string, threshold float64, observations []Observation) (Alert, error) {
	direction = strings.ToLower(strings.TrimSpace(direction))
	if direction != "above" && direction != "below" {
		return Alert{}, errors.New("direction must be above or below")
	}
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) {
		return Alert{}, errors.New("threshold must be finite")
	}
	alert := Alert{Field: field, Direction: direction, Threshold: threshold, Observations: len(observations), Matches: make([]Observation, 0)}
	for _, observation := range observations {
		matched := observation.Value > threshold
		if direction == "below" {
			matched = observation.Value < threshold
		}
		if matched {
			alert.Matches = append(alert.Matches, observation)
		}
	}
	alert.Triggered = len(alert.Matches) != 0
	return alert, nil
}

func Compare(field, startA, endA string, valuesA []Observation, startB, endB string, valuesB []Observation) (Comparison, error) {
	if len(valuesA) == 0 || len(valuesB) == 0 {
		return Comparison{}, errors.New("both comparison periods must contain numeric prices")
	}
	a := summarize(startA, endA, valuesA)
	b := summarize(startB, endB, valuesB)
	comparison := Comparison{Field: field, PeriodA: a, PeriodB: b, MeanChange: b.Mean - a.Mean}
	if a.Mean != 0 {
		change := comparison.MeanChange / math.Abs(a.Mean) * 100
		comparison.PercentChange = &change
	}
	return comparison, nil
}

func summarize(start, end string, values []Observation) PeriodSummary {
	summary := PeriodSummary{Start: start, End: end, Count: len(values), Min: values[0].Value, Max: values[0].Value}
	for _, value := range values {
		summary.Mean += value.Value
		if value.Value < summary.Min {
			summary.Min = value.Value
		}
		if value.Value > summary.Max {
			summary.Max = value.Value
		}
	}
	summary.Mean /= float64(len(values))
	return summary
}

func responseRows(value any) ([]map[string]any, error) {
	var rows []any
	switch typed := value.(type) {
	case []any:
		rows = typed
	case map[string]any:
		results, ok := lookupFold(typed, "results")
		if !ok {
			return nil, errors.New("MPR response is missing a results array")
		}
		array, ok := results.([]any)
		if !ok {
			return nil, errors.New("MPR results field is not an array")
		}
		rows = array
	default:
		return nil, errors.New("MPR response must be a results object or row array")
	}
	result := make([]map[string]any, 0, len(rows))
	for index, row := range rows {
		object, ok := row.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("MPR result row %d is not an object", index+1)
		}
		result = append(result, object)
	}
	return result, nil
}

func lookupFold(object map[string]any, key string) (any, bool) {
	if value, ok := object[key]; ok {
		return value, true
	}
	for candidate, value := range object {
		if strings.EqualFold(candidate, key) {
			return value, true
		}
	}
	return nil, false
}

func numericValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case json.Number:
		parsed, err := typed.Float64()
		return parsed, err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0)
	case float64:
		return typed, !math.IsNaN(typed) && !math.IsInf(typed, 0)
	case int64:
		return float64(typed), true
	case string:
		text := strings.TrimSpace(typed)
		negative := strings.HasPrefix(text, "(") && strings.HasSuffix(text, ")")
		if negative {
			text = strings.TrimSpace(text[1 : len(text)-1])
		}
		text = strings.NewReplacer("$", "", ",", "", " ", "").Replace(text)
		text = strings.TrimSuffix(text, "%")
		parsed, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return 0, false
		}
		if negative {
			parsed = -parsed
		}
		return parsed, true
	default:
		return 0, false
	}
}
