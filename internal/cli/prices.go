package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	cliver "github.com/dl-alexandre/cli-tools/version"
	"mpr/internal/analysis"
	"mpr/internal/client"
	"mpr/internal/config"
	"mpr/internal/query"
	"mpr/internal/util"
)

type VersionCmd struct{}

func (VersionCmd) Run() error {
	fmt.Printf("mpr %s (%s) built %s\n", cliver.Version, cliver.GitCommit, cliver.BuildTime)
	return nil
}

type PriceAlertCmd struct {
	SlugID     string  `arg:"" help:"Report slug ID"`
	Section    string  `help:"Report section containing prices" default:"Prices"`
	PriceField string  `help:"Result field to evaluate" name:"price-field" default:"price"`
	DateField  string  `help:"Result field used for the report date range" name:"date-field" default:"report_date"`
	Start      string  `help:"First report date to check" name:"start" required:""`
	End        string  `help:"Last report date to check" name:"end" required:""`
	Direction  string  `help:"Alert when price is above or below the threshold" default:"above"`
	Threshold  float64 `help:"Price threshold" required:""`
}

func (c *PriceAlertCmd) Run(globals *Globals) error {
	if err := validatePriceRange(c.Start, c.End); err != nil {
		return err
	}
	if math.IsNaN(c.Threshold) || math.IsInf(c.Threshold, 0) {
		return errors.New("threshold must be finite")
	}
	field := strings.TrimSpace(c.PriceField)
	dateField := strings.TrimSpace(c.DateField)
	if field == "" || dateField == "" {
		return errors.New("price-field and date-field must not be empty")
	}
	cfg := globals.ToConfig()
	observations, err := fetchPriceObservations(context.Background(), cfg, newClient(cfg), c.SlugID, c.Section, field, dateField, c.Start, c.End)
	if err != nil {
		return err
	}
	result, err := analysis.EvaluateAlert(field, c.Direction, c.Threshold, observations)
	if err != nil {
		return err
	}
	return writePriceJSON(os.Stdout, struct {
		SlugID  string         `json:"slug_id"`
		Section string         `json:"section"`
		Start   string         `json:"start"`
		End     string         `json:"end"`
		Alert   analysis.Alert `json:"alert"`
	}{c.SlugID, c.Section, c.Start, c.End, result})
}

type CompareCmd struct {
	SlugID     string `arg:"" help:"Report slug ID"`
	Section    string `help:"Report section containing prices" default:"Prices"`
	PriceField string `help:"Result field to compare" name:"price-field" default:"price"`
	DateField  string `help:"Result field used for date filtering" name:"date-field" default:"report_date"`
	StartA     string `help:"First date in historical period A" name:"start-a" required:""`
	EndA       string `help:"Last date in historical period A" name:"end-a" required:""`
	StartB     string `help:"First date in historical period B" name:"start-b" required:""`
	EndB       string `help:"Last date in historical period B" name:"end-b" required:""`
}

func (c *CompareCmd) Run(globals *Globals) error {
	if err := validatePriceRange(c.StartA, c.EndA); err != nil {
		return fmt.Errorf("period A: %w", err)
	}
	if err := validatePriceRange(c.StartB, c.EndB); err != nil {
		return fmt.Errorf("period B: %w", err)
	}
	field := strings.TrimSpace(c.PriceField)
	dateField := strings.TrimSpace(c.DateField)
	if field == "" || dateField == "" {
		return errors.New("price-field and date-field must not be empty")
	}
	cfg := globals.ToConfig()
	priceClient := newClient(cfg)
	valuesA, err := fetchPriceObservations(context.Background(), cfg, priceClient, c.SlugID, c.Section, field, dateField, c.StartA, c.EndA)
	if err != nil {
		return fmt.Errorf("fetch period A: %w", err)
	}
	valuesB, err := fetchPriceObservations(context.Background(), cfg, priceClient, c.SlugID, c.Section, field, dateField, c.StartB, c.EndB)
	if err != nil {
		return fmt.Errorf("fetch period B: %w", err)
	}
	comparison, err := analysis.Compare(field, c.StartA, c.EndA, valuesA, c.StartB, c.EndB, valuesB)
	if err != nil {
		return err
	}
	return writePriceJSON(os.Stdout, struct {
		SlugID     string              `json:"slug_id"`
		Section    string              `json:"section"`
		Comparison analysis.Comparison `json:"comparison"`
	}{c.SlugID, c.Section, comparison})
}

func fetchPriceObservations(ctx context.Context, cfg config.Config, priceClient *client.Client, slugID, section, priceField, dateField, start, end string) ([]analysis.Observation, error) {
	if strings.TrimSpace(slugID) == "" {
		return nil, errors.New("report slug ID is required")
	}
	builder := query.NewBuilder()
	builder.AddBetween(dateField, start, end)
	req := query.Request{
		BaseURL: cfg.BaseURL, APIVersion: "v1.1", Endpoint: "reports", SlugID: slugID,
		Section: strings.TrimSpace(section), Q: builder.String(),
	}
	url, err := req.URL()
	if err != nil {
		return nil, err
	}
	body, status, err := priceClient.Get(ctx, url)
	if err != nil {
		return nil, formatHTTPError(err, status)
	}
	return analysis.Extract(body, priceField, dateField)
}

func validatePriceRange(start, end string) error {
	startDate, ok := util.ParseDate(start)
	if !ok {
		return fmt.Errorf("invalid start date: %s", start)
	}
	endDate, ok := util.ParseDate(end)
	if !ok {
		return fmt.Errorf("invalid end date: %s", end)
	}
	if endDate.Before(startDate) {
		return errors.New("end date must not be before start date")
	}
	return nil
}

func writePriceJSON(w io.Writer, result any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}
