package providers

import (
	"context"
	"fmt"
	htmlpkg "html"
	"regexp"
	"strconv"
	"strings"

	"github.com/lesichkovm/vps-prices/internal/model"
)

type IONOSProvider struct {
	client *HTTPClient
	url    string
}

func NewIONOSProvider(client *HTTPClient, customURL string) *IONOSProvider {
	u := "https://www.ionos.com/servers/vps"
	if customURL != "" {
		u = customURL
	}
	return &IONOSProvider{client: client, url: u}
}

func (p *IONOSProvider) Name() string {
	return "IONOS"
}

func (p *IONOSProvider) Fetch(ctx context.Context) ([]model.Plan, error) {
	body, err := p.client.Get(ctx, p.url, nil)
	if err != nil {
		return nil, fmt.Errorf("IONOS fetch failed: %w", err)
	}

	plans, err := parseIONOSVPSPlans(string(body), p.url)
	if err != nil {
		return nil, fmt.Errorf("IONOS parse failed: %w", err)
	}
	return plans, nil
}

func parseIONOSVPSPlans(htmlContent, sourceURL string) ([]model.Plan, error) {
	headingRe := regexp.MustCompile(`(?s)<h3[^>]*>\s*(VPS (?:S|M|L|XL)\+)\s*</h3>`)
	cpuRe := regexp.MustCompile(`(?s)<strong>\s*(\d+)\s+vCores?\s*</strong>\s*CPU`)
	memoryRe := regexp.MustCompile(`(?s)<strong>\s*(\d+(?:\.\d+)?)\s*GB\s*</strong>\s*RAM`)
	diskRe := regexp.MustCompile(`(?s)<strong>\s*(\d+(?:\.\d+)?)\s*GB\s*</strong>\s*NVMe`)
	priceRe := regexp.MustCompile(`(?s)<span class="currency-symbol">\s*\$\s*</span>\s*<span class="price_value">\s*(\d+(?:\.\d+)?)\s*</span>`)

	expected := []string{"VPS S+", "VPS M+", "VPS L+", "VPS XL+"}
	headings := headingRe.FindAllStringSubmatchIndex(htmlContent, -1)
	if len(headings) != len(expected) {
		return nil, fmt.Errorf("expected %d VPS+ plan cards, found %d", len(expected), len(headings))
	}

	plans := make([]model.Plan, 0, len(expected))
	seen := make(map[string]bool)
	for i, heading := range headings {
		name := strings.TrimSpace(htmlpkg.UnescapeString(htmlContent[heading[2]:heading[3]]))
		if name != expected[i] || seen[name] {
			return nil, fmt.Errorf("unexpected IONOS plan card %q", name)
		}

		end := len(htmlContent)
		if i+1 < len(headings) {
			end = headings[i+1][0]
		}
		block := htmlContent[heading[0]:end]

		cpuMatch := cpuRe.FindStringSubmatch(block)
		memoryMatch := memoryRe.FindStringSubmatch(block)
		diskMatch := diskRe.FindStringSubmatch(block)
		priceMatches := priceRe.FindAllStringSubmatch(block, -1)
		if len(cpuMatch) != 2 || len(memoryMatch) != 2 || len(diskMatch) != 2 {
			return nil, fmt.Errorf("incomplete IONOS specifications for %s", name)
		}
		if len(priceMatches) != 1 {
			return nil, fmt.Errorf("expected one monthly price for %s, found %d", name, len(priceMatches))
		}

		price, err := strconv.ParseFloat(priceMatches[0][1], 64)
		if err != nil || price <= 0 {
			return nil, fmt.Errorf("invalid monthly price for %s", name)
		}

		seen[name] = true
		plans = append(plans, model.Plan{
			Provider:      "IONOS",
			Memory:        memoryMatch[1],
			CPU:           cpuMatch[1],
			Disk:          diskMatch[1],
			Price:         fmt.Sprintf("%.2f", price),
			Currency:      "usd",
			PlanID:        name,
			OriginalPrice: price,
			USDPrice:      price,
			Region:        "US list price",
			SourceURL:     sourceURL,
		})
	}

	return plans, nil
}
