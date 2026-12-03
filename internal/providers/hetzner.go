package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/lesichkovm/vps-prices/internal/model"
)

type HetznerProvider struct {
	client     *HTTPClient
	regularURL string
	costURL    string
	dataURL    string
}

func NewHetznerProvider(client *HTTPClient, customURL string, extraURLs ...string) *HetznerProvider {
	regularURL := "https://www.hetzner.com/cloud/regular-performance/"
	costURL := "https://www.hetzner.com/cloud/cost-optimized/"
	dataURL := "https://www.hetzner.com/_resources/app/data/bench/cloud_data.json"
	if customURL != "" {
		regularURL = customURL
	}
	if len(extraURLs) > 0 && extraURLs[0] != "" {
		costURL = extraURLs[0]
	}
	if len(extraURLs) > 1 && extraURLs[1] != "" {
		dataURL = extraURLs[1]
	}
	return &HetznerProvider{client: client, regularURL: regularURL, costURL: costURL, dataURL: dataURL}
}

func (p *HetznerProvider) Name() string {
	return "Hetzner"
}

func (p *HetznerProvider) Fetch(ctx context.Context) ([]model.Plan, error) {
	regularBody, err := p.client.Get(ctx, p.regularURL, nil)
	if err != nil {
		return nil, fmt.Errorf("Hetzner regular-performance fetch failed: %w", err)
	}
	costBody, err := p.client.Get(ctx, p.costURL, nil)
	if err != nil {
		return nil, fmt.Errorf("Hetzner cost-optimized fetch failed: %w", err)
	}
	dataBody, err := p.client.Get(ctx, p.dataURL, nil)
	if err != nil {
		return nil, fmt.Errorf("Hetzner public pricing data fetch failed: %w", err)
	}

	ipv4Price, cpxServerPrices, err := parseHetznerCloudPricingData(dataBody)
	if err != nil {
		return nil, fmt.Errorf("Hetzner public pricing data parse failed: %w", err)
	}
	costPlans, err := parseHetznerCostOptimizedPlans(string(costBody), p.costURL, ipv4Price)
	if err != nil {
		return nil, fmt.Errorf("Hetzner cost-optimized parse failed: %w", err)
	}
	regularPlans, err := parseHetznerRegularPerformancePlans(string(regularBody), p.regularURL, ipv4Price, cpxServerPrices)
	if err != nil {
		return nil, fmt.Errorf("Hetzner regular-performance parse failed: %w", err)
	}

	return append(costPlans, regularPlans...), nil
}

type hetznerFlexibleFloat float64

func (f *hetznerFlexibleFloat) UnmarshalJSON(data []byte) error {
	var number float64
	if err := json.Unmarshal(data, &number); err == nil {
		*f = hetznerFlexibleFloat(number)
		return nil
	}
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}
	parsed, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return err
	}
	*f = hetznerFlexibleFloat(parsed)
	return nil
}

type hetznerCloudPricingData struct {
	Matrix map[string]map[string]struct {
		Locations map[string]map[string]struct {
			Price hetznerFlexibleFloat `json:"price"`
		} `json:"locations"`
	} `json:"Matrix"`
	IP map[string]struct {
		Price hetznerFlexibleFloat `json:"price"`
	} `json:"IP"`
}

func parseHetznerCloudPricingData(body []byte) (float64, map[string]float64, error) {
	var data hetznerCloudPricingData
	if err := json.Unmarshal(body, &data); err != nil {
		return 0, nil, err
	}

	ipEntry, ok := data.IP["EUR"]
	if !ok || ipEntry.Price <= 0 {
		return 0, nil, fmt.Errorf("EUR Primary IPv4 price missing")
	}
	ipv4Price := float64(ipEntry.Price)

	regularMatrix, ok := data.Matrix["Shared - Regular Performance"]
	if !ok {
		return 0, nil, fmt.Errorf("Regular Performance pricing matrix missing")
	}
	prices := make(map[string]float64)
	for _, name := range hetznerCPXPlanNames() {
		product, ok := regularMatrix[name]
		if !ok {
			return 0, nil, fmt.Errorf("%s missing from pricing matrix", name)
		}
		location, ok := product.Locations["NBG1"]
		if !ok {
			return 0, nil, fmt.Errorf("%s NBG1 pricing missing", name)
		}
		eur, ok := location["EUR"]
		if !ok || eur.Price <= 0 {
			return 0, nil, fmt.Errorf("%s NBG1 EUR pricing missing", name)
		}
		prices[name] = float64(eur.Price)
	}

	return ipv4Price, prices, nil
}

func hetznerCXPlanNames() []string {
	return []string{"CX23", "CX33", "CX43", "CX53"}
}

func hetznerCPXPlanNames() []string {
	return []string{"CPX02", "CPX12", "CPX22", "CPX32", "CPX42", "CPX52", "CPX62"}
}

type hetznerHTMLPlan struct {
	name      string
	cpu       string
	memory    string
	disk      string
	cardPrice float64
}

func parseHetznerHTMLPlans(htmlContent string) (map[string]hetznerHTMLPlan, error) {
	if !strings.Contains(htmlContent, "Price incl. IPv4") {
		return nil, fmt.Errorf("IPv4-inclusion statement not found")
	}

	rowStartRe := regexp.MustCompile(`(?is)<div\b[^>]*class\s*=\s*["'][^"']*cloud-matrix-product[^"']*["']`)
	nameRe := regexp.MustCompile(`(?s)cell name-cell.*?<div class="no-wrap[^>]*>\s*([^<]+)`)
	cpuRe := regexp.MustCompile(`(?s)cell cpu-cell.*?</svg>\s*(\d+)`)
	memoryRe := regexp.MustCompile(`(?s)cell ram-cell.*?</svg>\s*(\d+(?:\.\d+)?)\s*GB`)
	diskRe := regexp.MustCompile(`(?s)cell drive-cell.*?</svg>\s*(\d+(?:\.\d+)?)\s*GB`)

	rowStarts := rowStartRe.FindAllStringIndex(htmlContent, -1)
	if len(rowStarts) == 0 {
		return nil, fmt.Errorf("no cloud product rows found")
	}

	plans := make(map[string]hetznerHTMLPlan)
	for i, rowStart := range rowStarts {
		end := len(htmlContent)
		if i+1 < len(rowStarts) {
			end = rowStarts[i+1][0]
		}
		row := htmlContent[rowStart[0]:end]

		nameMatch := nameRe.FindStringSubmatch(row)
		if len(nameMatch) != 2 {
			return nil, fmt.Errorf("cloud product row missing plan name")
		}
		name := strings.TrimSpace(nameMatch[1])
		if _, exists := plans[name]; exists {
			return nil, fmt.Errorf("duplicate cloud product row for %s", name)
		}

		cpuMatch := cpuRe.FindStringSubmatch(row)
		memoryMatch := memoryRe.FindStringSubmatch(row)
		diskMatch := diskRe.FindStringSubmatch(row)
		if len(cpuMatch) != 2 || len(memoryMatch) != 2 || len(diskMatch) != 2 {
			return nil, fmt.Errorf("incomplete Hetzner specifications for %s", name)
		}

		cardPrice, err := hetznerNBG1CardPrice(row)
		if err != nil {
			continue
		}

		plans[name] = hetznerHTMLPlan{
			name:      name,
			cpu:       cpuMatch[1],
			memory:    memoryMatch[1],
			disk:      diskMatch[1],
			cardPrice: cardPrice,
		}
	}

	return plans, nil
}

func hetznerNBG1CardPrice(row string) (float64, error) {
	locationStartRe := regexp.MustCompile(`(?s)<div class="location-box`)
	nbg1Re := regexp.MustCompile(`(?s)flag-text[^>]*>\s*NBG1\s*<`)
	priceRe := regexp.MustCompile(`(?s)detail-price.*?visually-hidden[^>]*>€\s*(\d+(?:\.\d+)?)\s+per month,\s*excl\. VAT`)

	starts := locationStartRe.FindAllStringIndex(row, -1)
	if len(starts) == 0 {
		return 0, fmt.Errorf("location pricing details not found")
	}

	var found float64
	matches := 0
	for i, start := range starts {
		end := len(row)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		segment := row[start[0]:end]
		if !nbg1Re.MatchString(segment) {
			continue
		}
		priceMatch := priceRe.FindStringSubmatch(segment)
		if len(priceMatch) != 2 {
			return 0, fmt.Errorf("NBG1 monthly net price not found")
		}
		price, err := strconv.ParseFloat(priceMatch[1], 64)
		if err != nil || price <= 0 {
			return 0, fmt.Errorf("invalid NBG1 monthly price")
		}
		found = price
		matches++
	}

	if matches != 1 {
		return 0, fmt.Errorf("expected one NBG1 price, found %d", matches)
	}
	return found, nil
}

func parseHetznerCostOptimizedPlans(htmlContent, sourceURL string, ipv4Price float64) ([]model.Plan, error) {
	htmlPlans, err := parseHetznerHTMLPlans(htmlContent)
	if err != nil {
		return nil, err
	}

	plans := make([]model.Plan, 0, len(hetznerCXPlanNames()))
	for _, name := range hetznerCXPlanNames() {
		htmlPlan, ok := htmlPlans[name]
		if !ok {
			return nil, fmt.Errorf("expected Cost-Optimized plan %s not found", name)
		}
		serverPrice := roundPrice(htmlPlan.cardPrice - ipv4Price)
		plans = append(plans, hetznerModelPlan(htmlPlan, serverPrice, sourceURL))
	}
	return plans, nil
}

func parseHetznerRegularPerformancePlans(htmlContent, sourceURL string, ipv4Price float64, cpxServerPrices map[string]float64) ([]model.Plan, error) {
	htmlPlans, err := parseHetznerHTMLPlans(htmlContent)
	if err != nil {
		return nil, err
	}

	plans := make([]model.Plan, 0, len(hetznerCPXPlanNames()))
	for _, name := range hetznerCPXPlanNames() {
		htmlPlan, ok := htmlPlans[name]
		if !ok {
			return nil, fmt.Errorf("expected Regular Performance plan %s not found", name)
		}
		serverPrice, ok := cpxServerPrices[name]
		if !ok || serverPrice <= 0 {
			return nil, fmt.Errorf("server-only NBG1 price missing for %s", name)
		}
		derivedServerPrice := roundPrice(htmlPlan.cardPrice - ipv4Price)
		if math.Abs(derivedServerPrice-serverPrice) > 0.011 {
			return nil, fmt.Errorf("NBG1 card price %.2f does not reconcile with server-only price %.2f for %s", htmlPlan.cardPrice, serverPrice, name)
		}
		plans = append(plans, hetznerModelPlan(htmlPlan, serverPrice, sourceURL))
	}
	return plans, nil
}

func hetznerModelPlan(htmlPlan hetznerHTMLPlan, serverPrice float64, sourceURL string) model.Plan {
	return model.Plan{
		Provider:      "Hetzner",
		Memory:        htmlPlan.memory,
		CPU:           htmlPlan.cpu,
		Disk:          htmlPlan.disk,
		Price:         fmt.Sprintf("%.2f", serverPrice),
		Currency:      "eur",
		PlanID:        htmlPlan.name,
		OriginalPrice: serverPrice,
		Region:        "Nuremberg (NBG1), excl. IPv4",
		SourceURL:     sourceURL,
	}
}

func roundPrice(value float64) float64 {
	return math.Round(value*100) / 100
}
