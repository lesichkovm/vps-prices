package providers

import (
	"context"
	"fmt"
	"regexp"
	"strconv"

	"github.com/lesichkovm/vps-prices/internal/model"
)

type RaffProvider struct {
	client *HTTPClient
	url    string
}

func NewRaffProvider(client *HTTPClient, customURL string) *RaffProvider {
	u := "https://rafftechnologies.com/pricing"
	if customURL != "" {
		u = customURL
	}
	return &RaffProvider{client: client, url: u}
}

func (p *RaffProvider) Name() string {
	return "Raff Technologies"
}

func (p *RaffProvider) Fetch(ctx context.Context) ([]model.Plan, error) {
	body, err := p.client.Get(ctx, p.url, nil)
	if err != nil {
		return nil, fmt.Errorf("Raff Technologies fetch failed: %w", err)
	}

	plans, err := parseRaffPricingPlans(string(body), p.url)
	if err != nil {
		return nil, fmt.Errorf("Raff Technologies parse failed: %w", err)
	}

	return plans, nil
}

func parseRaffPricingPlans(html, sourceURL string) ([]model.Plan, error) {
	// The first server-side rendered table on /pricing is the default Cost-Optimized Linux table.
	tbodyRe := regexp.MustCompile(`(?s)<tbody[^>]*>(.*?)</tbody>`)
	tbodyMatch := tbodyRe.FindStringSubmatch(html)
	if len(tbodyMatch) != 2 {
		return nil, fmt.Errorf("pricing table body not found")
	}

	rowRe := regexp.MustCompile(`(?s)<tr[^>]*>(.*?)</tr>`)
	cpuRe := regexp.MustCompile(`>(\d+) vCPU<`)
	gbRe := regexp.MustCompile(`>(\d+(?:\.\d+)?) GB<`)
	splitPriceRe := regexp.MustCompile(`\$</span><span[^>]*>(\d+(?:\.\d+)?)</span>`)
	simplePriceRe := regexp.MustCompile(`\$(\d+(?:\.\d+)?)\s*/mo`)

	rows := rowRe.FindAllStringSubmatch(tbodyMatch[1], -1)
	plans := make([]model.Plan, 0, len(rows))

	for _, rowMatch := range rows {
		row := rowMatch[1]

		cpuMatch := cpuRe.FindStringSubmatch(row)
		gbMatches := gbRe.FindAllStringSubmatch(row, -1)
		priceMatch := splitPriceRe.FindStringSubmatch(row)
		if len(priceMatch) != 2 {
			priceMatch = simplePriceRe.FindStringSubmatch(row)
		}

		if len(cpuMatch) != 2 || len(gbMatches) < 2 || len(priceMatch) != 2 {
			continue
		}

		price, err := strconv.ParseFloat(priceMatch[1], 64)
		if err != nil || price <= 0 {
			continue
		}

		cpu := cpuMatch[1]
		memory := gbMatches[0][1]
		disk := gbMatches[1][1]

		plans = append(plans, model.Plan{
			Provider:      "Raff Technologies",
			Memory:        memory,
			CPU:           cpu,
			Disk:          disk,
			Price:         fmt.Sprintf("%.2f", price),
			Currency:      "usd",
			PlanID:        fmt.Sprintf("Raff-CO-%svCPU-%sGB", cpu, memory),
			OriginalPrice: price,
			USDPrice:      price,
			Region:        "US East",
			SourceURL:     sourceURL,
		})
	}

	if len(plans) == 0 {
		return nil, fmt.Errorf("no pricing rows found")
	}

	return plans, nil
}
