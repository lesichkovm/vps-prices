package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	htmlpkg "html"
	"math"
	"regexp"
	"strings"

	"github.com/lesichkovm/vps-prices/internal/model"
)

var ErrManualProvider = errors.New("provider requires manual review due to anti-bot protection or missing public API")

type ContaboProvider struct {
	client *HTTPClient
	url    string
}

func NewContaboProvider(client *HTTPClient, customURL string) *ContaboProvider {
	u := "https://contabo.com/en/pricing/"
	if customURL != "" {
		u = customURL
	}
	return &ContaboProvider{client: client, url: u}
}

func (p *ContaboProvider) Name() string {
	return "Contabo"
}

type contaboSchemaProduct struct {
	Name   string `json:"name"`
	Offers []struct {
		PriceCurrency string  `json:"priceCurrency"`
		LowPrice      float64 `json:"lowPrice"`
	} `json:"offers"`
}

func (p *ContaboProvider) Fetch(ctx context.Context) ([]model.Plan, error) {
	body, err := p.client.Get(ctx, p.url, nil)
	if err != nil {
		return nil, fmt.Errorf("Contabo fetch failed: %w", err)
	}

	plans, err := parseContaboPricingPlans(string(body), p.url)
	if err != nil {
		return nil, fmt.Errorf("Contabo parse failed: %w", err)
	}

	return plans, nil
}

func parseContaboPricingPlans(htmlContent, sourceURL string) ([]model.Plan, error) {
	rowRe := regexp.MustCompile(`(?s)<tr[^>]*class="[^"]*\bdesktop-data-row\b[^"]*"[^>]*>.*?</tr>`)
	nameRe := regexp.MustCompile(`(?s)table-title-spec[^>]*>\s*([^<]+)`)
	coreNameRe := regexp.MustCompile(`^Cloud VPS [0-9]+$`)
	cpuRe := regexp.MustCompile(`(\d+)\s*vCPU Cores`)
	memoryRe := regexp.MustCompile(`(\d+)\s*GB RAM`)
	storageRe := regexp.MustCompile(`(\d+)\s*GB\s*(SSD|NVMe)`)
	sortPricesRe := regexp.MustCompile(`data-sort-prices="([^"]+)"`)
	scriptRe := regexp.MustCompile(`(?s)<script[^>]*type="application/ld\+json"[^>]*>(.*?)</script>`)

	schemaPrices, err := contaboSchemaPrices(scriptRe, htmlContent)
	if err != nil {
		return nil, err
	}

	rows := rowRe.FindAllString(htmlContent, -1)
	plans := make([]model.Plan, 0, len(rows))

	for _, row := range rows {
		nameMatch := nameRe.FindStringSubmatch(row)
		if len(nameMatch) != 2 {
			continue
		}

		name := strings.TrimSpace(nameMatch[1])
		if !coreNameRe.MatchString(name) {
			continue
		}

		cpuMatch := cpuRe.FindStringSubmatch(row)
		memoryMatch := memoryRe.FindStringSubmatch(row)
		sortPriceMatch := sortPricesRe.FindStringSubmatch(row)
		if len(cpuMatch) != 2 || len(memoryMatch) != 2 || len(sortPriceMatch) != 2 {
			return nil, fmt.Errorf("incomplete Core VPS row for %s", name)
		}

		disk := contaboDiskGB(storageRe, row)
		if disk == "" {
			return nil, fmt.Errorf("storage not found for %s", name)
		}

		var sortPrices map[string]float64
		if err := json.Unmarshal([]byte(htmlpkg.UnescapeString(sortPriceMatch[1])), &sortPrices); err != nil {
			return nil, fmt.Errorf("parsing sort prices for %s: %w", name, err)
		}

		sortPriceEUR, ok := sortPrices["EUR"]
		if !ok || sortPriceEUR <= 0 {
			return nil, fmt.Errorf("EUR monthly price not found for %s", name)
		}
		// data-sort-prices contains the regular monthly net catalog price in
		// micro-EUR. The site sometimes emits float noise (e.g. 8300000.000000001),
		// so round to the nearest micro-unit. The visible marketing prices on the
		// page are discounted 24-month effective rates.
		priceEUR := math.Round(sortPriceEUR) / 1_000_000.0

		schemaPrice, ok := schemaPrices[name]
		if !ok {
			return nil, fmt.Errorf("schema.org monthly price not found for %s", name)
		}
		if math.Abs(schemaPrice-priceEUR) > 0.01 {
			return nil, fmt.Errorf("monthly price mismatch for %s: table %.6f, schema %.6f", name, priceEUR, schemaPrice)
		}

		plans = append(plans, model.Plan{
			Provider:      "Contabo",
			Memory:        memoryMatch[1],
			CPU:           cpuMatch[1],
			Disk:          disk,
			Price:         fmt.Sprintf("%.2f", priceEUR),
			Currency:      "eur",
			PlanID:        name,
			OriginalPrice: priceEUR,
			Region:        "European Union",
			SourceURL:     sourceURL,
		})
	}

	if len(plans) == 0 {
		return nil, fmt.Errorf("no Core VPS pricing rows found")
	}

	return plans, nil
}

func contaboSchemaPrices(scriptRe *regexp.Regexp, htmlContent string) (map[string]float64, error) {
	prices := make(map[string]float64)
	for _, scriptMatch := range scriptRe.FindAllStringSubmatch(htmlContent, -1) {
		var product contaboSchemaProduct
		if err := json.Unmarshal([]byte(scriptMatch[1]), &product); err != nil {
			continue
		}
		if !strings.HasPrefix(product.Name, "Cloud VPS ") || strings.Contains(product.Name, "Plus") {
			continue
		}
		for _, offer := range product.Offers {
			if strings.EqualFold(offer.PriceCurrency, "EUR") && offer.LowPrice > 0 {
				prices[product.Name] = offer.LowPrice
			}
		}
	}

	if len(prices) == 0 {
		return nil, fmt.Errorf("no Core VPS schema.org prices found")
	}
	return prices, nil
}

func contaboDiskGB(storageRe *regexp.Regexp, row string) string {
	matches := storageRe.FindAllStringSubmatch(row, -1)
	if len(matches) == 0 {
		return ""
	}

	// Some Contabo plans offer a larger SSD or a smaller NVMe disk. The data
	// model has a single disk field, so use the first listed/base SSD capacity.
	return matches[0][1]
}
