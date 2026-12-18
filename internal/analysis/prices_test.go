package analysis

import (
	"math"
	"testing"
)

func TestExtractAndEvaluatePriceAlert(t *testing.T) {
	payload := []byte(`{"results":[{"report_date":"01/02/2025","Price":"$1,234.50"},{"report_date":"01/03/2025","PRICE":"980.25"},{"report_date":"01/04/2025","price":""}]}`)
	values, err := Extract(payload, "price", "report_date")
	if err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	if len(values) != 2 || values[0].Value != 1234.5 || values[1].Value != 980.25 || values[0].Date != "01/02/2025" {
		t.Fatalf("Extract() = %+v", values)
	}
	alert, err := EvaluateAlert("price", "above", 1000, values)
	if err != nil {
		t.Fatalf("EvaluateAlert() error = %v", err)
	}
	if !alert.Triggered || alert.Observations != 2 || len(alert.Matches) != 1 || alert.Matches[0].Date != "01/02/2025" {
		t.Fatalf("alert = %+v", alert)
	}
}

func TestComparePricePeriods(t *testing.T) {
	valuesA := []Observation{{Value: 10}, {Value: 14}}
	valuesB := []Observation{{Value: 12}, {Value: 18}}
	comparison, err := Compare("price", "2024-01-01", "2024-01-31", valuesA, "2025-01-01", "2025-01-31", valuesB)
	if err != nil {
		t.Fatalf("Compare() error = %v", err)
	}
	if comparison.PeriodA.Mean != 12 || comparison.PeriodB.Mean != 15 || comparison.MeanChange != 3 || comparison.PercentChange == nil || *comparison.PercentChange != 25 {
		t.Fatalf("comparison = %+v", comparison)
	}
}

func TestExtractRejectsInvalidPriceFieldAndCompareRejectsEmptyPeriod(t *testing.T) {
	if _, err := Extract([]byte(`{"results":[{"date":"today"}]}`), "price", "date"); err == nil {
		t.Fatal("Extract() accepted a missing price field")
	}
	if _, err := Compare("price", "a", "b", nil, "c", "d", []Observation{{Value: 1}}); err == nil {
		t.Fatal("Compare() accepted an empty period")
	}
	if _, err := EvaluateAlert("price", "sideways", 1, nil); err == nil {
		t.Fatal("EvaluateAlert() accepted an invalid direction")
	}
	if _, err := EvaluateAlert("price", "above", math.NaN(), nil); err == nil {
		t.Fatal("EvaluateAlert() accepted a non-finite threshold")
	}
}
