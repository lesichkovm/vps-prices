package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/lesichkovm/vps-prices/internal/model"
)

const tovaHubCatalog = "https://tovahub.com/api/v1/plans?region=EU"

type TovaHubProvider struct {
	client *HTTPClient
	url    string
}

func NewTovaHubProvider(client *HTTPClient, customURL string) *TovaHubProvider {
	if customURL == "" {
		customURL = tovaHubCatalog
	}
	return &TovaHubProvider{client: client, url: customURL}
}

func (p *TovaHubProvider) Name() string { return "TovaHub" }

// Compare one fixed region. The public table has no region column, so
// combining regional catalogs would create duplicate hardware rows.
func (p *TovaHubProvider) Fetch(ctx context.Context) ([]model.Plan, error) {
	body, err := p.client.Get(ctx, p.url, nil)
	if err != nil {
		return nil, fmt.Errorf("TovaHub fetch: %w", err)
	}
	var res struct {
		Code string
		Data struct {
			Plans []struct {
				PlanID, Region, Family, Status, Currency string
				CPU, MemoryMb, StorageGb                 int
				Periods                                  []struct {
					Months    int
					USDAmount string
				}
			}
		}
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("TovaHub catalog: %w", err)
	}
	if res.Code != "ok" {
		return nil, fmt.Errorf("TovaHub catalog returned %q", res.Code)
	}

	var plans []model.Plan
	for _, item := range res.Data.Plans {
		// Exclude dedicated CPU (VDS). This is a list-price feed, not a stock check.
		if item.Family != "core" || item.Status != "active" {
			continue
		}
		if item.Region != "EU" || item.Currency != "USD" || item.PlanID == "" ||
			item.CPU <= 0 || item.MemoryMb <= 0 || item.StorageGb <= 0 {
			return nil, fmt.Errorf("invalid TovaHub Core plan %q", item.PlanID)
		}

		// usdAmount is the total in cents for the entire term. Never use
		// a discounted monthly equivalent from a longer commitment.
		var cents int64
		for _, period := range item.Periods {
			if period.Months != 1 {
				continue
			}
			amount, err := strconv.ParseInt(period.USDAmount, 10, 32)
			if err != nil || amount <= 0 || cents != 0 {
				return nil, fmt.Errorf("invalid or repeated monthly price for %s", item.PlanID)
			}
			cents = amount
		}
		if cents == 0 {
			return nil, fmt.Errorf("missing monthly price for %s", item.PlanID)
		}
		price := float64(cents) / 100
		plans = append(plans, model.Plan{
			Provider:      p.Name(),
			PlanID:        item.PlanID,
			Region:        "European Union",
			CPU:           strconv.Itoa(item.CPU),
			Memory:        fmt.Sprintf("%g", float64(item.MemoryMb)/1024),
			Disk:          strconv.Itoa(item.StorageGb),
			Currency:      "usd",
			Price:         fmt.Sprintf("%.2f", price),
			OriginalPrice: price,
			USDPrice:      price,
			SourceURL:     "https://tovahub.com/pricing/",
		})
	}
	if len(plans) == 0 {
		return nil, fmt.Errorf("no active TovaHub Core plans")
	}
	return plans, nil
}
