package app

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultUSDRate  = 6.7088
	DefaultFXDate   = "2026-12-11"
	DefaultFXSource = "参考中间价"

	FXSourceCFETS           = "中国外汇交易中心 (CFETS)"
	FXSourceECB             = "欧洲央行 (ECB)"
	FXSourceFrankfurter     = "Frankfurter (ECB)"
	FXSourceExchangeRateAPI = "ExchangeRate-API"

	defaultCFETSEndpoint           = "https://www.chinamoney.com.cn/r/cms/www/chinamoney/data/fx/ccpr.json"
	defaultECBEndpoint             = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"
	defaultFrankfurterEndpoint     = "https://api.frankfurter.dev/v1/latest?base=USD&symbols=CNY"
	defaultExchangeRateAPIEndpoint = "https://open.er-api.com/v6/latest/USD"

	fxHTTPTimeout      = 5 * time.Second
	maxFXResponseBytes = 256 << 10
	fxUserAgent        = "Mozilla/5.0 (compatible; ecs-controller)"
)

// FXQuote holds a validated live USD/CNY exchange rate quote.
type FXQuote struct {
	Rate   float64
	Date   string
	Source string
}

// FXEndpoints configures the ordered official exchange-rate sources.
type FXEndpoints struct {
	CFETS           string
	ECB             string
	Frankfurter     string
	ExchangeRateAPI string
}

// DefaultFXEndpoints returns the 4 official live USD/CNY endpoints in priority order.
func DefaultFXEndpoints() FXEndpoints {
	return FXEndpoints{
		CFETS:           defaultCFETSEndpoint,
		ECB:             defaultECBEndpoint,
		Frankfurter:     defaultFrankfurterEndpoint,
		ExchangeRateAPI: defaultExchangeRateAPIEndpoint,
	}
}

// FetchLiveUSDToCNY fetches the latest official USD/CNY rate across 4 fallback tiers.
func FetchLiveUSDToCNY(ctx context.Context, now time.Time) (FXQuote, error) {
	return FetchLiveUSDToCNYWithClient(ctx, now, nil, DefaultFXEndpoints())
}

// ValidUSDRate reports whether rate is a finite USD/CNY exchange rate within (1, 20).
func ValidUSDRate(rate float64) bool {
	return !math.IsNaN(rate) && !math.IsInf(rate, 0) && rate > 1 && rate < 20
}

// AutoRateEffective determines whether automatic live USD/CNY exchange rate
// refresh is effectively enabled. Explicit manual lock (fx_manual == "1") wins
// even when auto_rate is unset/empty, while untouched legacy databases with
// auto_rate == "0" and default FX metadata upgrade seamlessly to enabled.
func AutoRateEffective(get func(key, fallback string) string) bool {
	if get == nil {
		return false
	}
	if strings.TrimSpace(get("fx_manual", "0")) == "1" {
		return false
	}
	v := strings.TrimSpace(get("auto_rate", ""))
	if v == "1" || v == "" {
		return true
	}
	if v != "0" {
		return false
	}
	src := strings.TrimSpace(get("fx_source", ""))
	if src != "" && src != DefaultFXSource {
		return false
	}
	date := strings.TrimSpace(get("fx_date", ""))
	if date != "" && date != DefaultFXDate {
		return false
	}
	rate := strings.TrimSpace(get("usd_rate", ""))
	if rate != "" && rate != fmt.Sprintf("%.4f", DefaultUSDRate) {
		return false
	}
	return true
}

// FetchLiveUSDToCNYWithClient fetches the latest official USD/CNY rate using the
// provided HTTP client and endpoints. When client is nil, NewSafeHTTPClient(5s, false)
// is used and its idle connections are closed on return. When endpoints is completely
// zero, DefaultFXEndpoints() is used; otherwise empty endpoint fields are skipped.
func FetchLiveUSDToCNYWithClient(ctx context.Context, now time.Time, client *http.Client, endpoints FXEndpoints) (FXQuote, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if now.IsZero() {
		now = time.Now()
	}
	if client == nil {
		client = NewSafeHTTPClient(fxHTTPTimeout, false)
		defer client.CloseIdleConnections()
	}
	if endpoints == (FXEndpoints{}) {
		endpoints = DefaultFXEndpoints()
	}

	type fxTier struct {
		name   string
		url    string
		accept string
		parse  func([]byte) (FXQuote, error)
	}

	tiers := []fxTier{
		{
			name:   FXSourceCFETS,
			url:    strings.TrimSpace(endpoints.CFETS),
			accept: "application/json",
			parse:  parseCFETSQuote,
		},
		{
			name:   FXSourceECB,
			url:    strings.TrimSpace(endpoints.ECB),
			accept: "application/xml, text/xml",
			parse:  parseECBQuote,
		},
		{
			name:   FXSourceFrankfurter,
			url:    strings.TrimSpace(endpoints.Frankfurter),
			accept: "application/json",
			parse:  parseFrankfurterQuote,
		},
		{
			name:   FXSourceExchangeRateAPI,
			url:    strings.TrimSpace(endpoints.ExchangeRateAPI),
			accept: "application/json",
			parse:  parseExchangeRateAPIQuote,
		},
	}

	var errs []string
	for _, tier := range tiers {
		if tier.url == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return FXQuote{}, err
		}
		body, err := fetchFXBody(ctx, client, tier.url, tier.accept)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", tier.name, err))
			continue
		}
		quote, err := tier.parse(body)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", tier.name, err))
			continue
		}
		quote, err = validateFXQuote(quote, now)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", tier.name, err))
			continue
		}
		return quote, nil
	}

	if len(errs) == 0 {
		return FXQuote{}, fmt.Errorf("未配置官方汇率源")
	}
	return FXQuote{}, fmt.Errorf("全部官方汇率源均不可用: %s", strings.Join(errs, "; "))
}

func fetchFXBody(ctx context.Context, client *http.Client, rawURL, accept string) ([]byte, error) {
	tierCtx, cancel := context.WithTimeout(ctx, fxHTTPTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(tierCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fxUserAgent)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFXResponseBytes))
	if err != nil {
		return nil, err
	}
	return body, nil
}

func validateFXQuote(q FXQuote, now time.Time) (FXQuote, error) {
	if !ValidUSDRate(q.Rate) {
		return FXQuote{}, fmt.Errorf("汇率超出合理范围: %v", q.Rate)
	}
	q.Date = strings.TrimSpace(q.Date)
	if len(q.Date) != 10 {
		return FXQuote{}, fmt.Errorf("汇率日期格式无效: %q", q.Date)
	}
	at, err := time.ParseInLocation("2006-01-02", q.Date, BeijingLocation)
	if err != nil || at.Format("2006-01-02") != q.Date {
		return FXQuote{}, fmt.Errorf("汇率日期无效: %q", q.Date)
	}
	if now.IsZero() {
		now = time.Now()
	}
	bjNow := BillingNow(now)
	if at.Sub(bjNow) > 24*time.Hour {
		return FXQuote{}, fmt.Errorf("汇率日期超前: %s", q.Date)
	}
	bjToday := time.Date(bjNow.Year(), bjNow.Month(), bjNow.Day(), 0, 0, 0, 0, BeijingLocation)
	if bjToday.Sub(at) > 14*24*time.Hour {
		return FXQuote{}, fmt.Errorf("汇率日期过期: %s", q.Date)
	}
	q.Source = strings.TrimSpace(q.Source)
	return q, nil
}

func parseCFETSQuote(body []byte) (FXQuote, error) {
	var payload struct {
		Data struct {
			LastDate   string `json:"lastDate"`
			LastDateEn string `json:"lastDateEn"`
		} `json:"data"`
		Records []struct {
			VrtEName     string          `json:"vrtEName"`
			ForeignCName string          `json:"foreignCName"`
			Price        json.RawMessage `json:"price"`
		} `json:"records"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return FXQuote{}, fmt.Errorf("JSON 解析失败: %w", err)
	}
	date, err := parseCFETSDate(payload.Data.LastDate, payload.Data.LastDateEn)
	if err != nil {
		return FXQuote{}, err
	}

	var matched json.RawMessage
	for _, rec := range payload.Records {
		if strings.EqualFold(strings.TrimSpace(rec.VrtEName), "USD/CNY") {
			matched = rec.Price
			break
		}
	}
	if len(matched) == 0 {
		for _, rec := range payload.Records {
			if strings.EqualFold(strings.TrimSpace(rec.ForeignCName), "USD") {
				matched = rec.Price
				break
			}
		}
	}
	if len(matched) == 0 {
		return FXQuote{}, fmt.Errorf("未找到 USD/CNY 中间价记录")
	}
	rate, err := parseJSONFloat(matched)
	if err != nil {
		return FXQuote{}, fmt.Errorf("中间价数值无效: %w", err)
	}
	return FXQuote{
		Rate:   rate,
		Date:   date,
		Source: FXSourceCFETS,
	}, nil
}

func parseCFETSDate(lastDate, lastDateEn string) (string, error) {
	if raw := firstDateToken(lastDate); raw != "" {
		for _, layout := range []string{"2006-01-02", "2006-1-2", "2006/01/02", "2006/1/2"} {
			if t, err := time.ParseInLocation(layout, raw, BeijingLocation); err == nil {
				return t.Format("2006-01-02"), nil
			}
		}
	}
	if raw := firstDateToken(lastDateEn); raw != "" {
		for _, layout := range []string{"02/01/2006", "2/1/2006", "2006-01-02"} {
			if t, err := time.ParseInLocation(layout, raw, BeijingLocation); err == nil {
				return t.Format("2006-01-02"), nil
			}
		}
	}
	return "", fmt.Errorf("无法解析 CFETS 汇率日期")
}

func firstDateToken(raw string) string {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return ""
	}
	tok := fields[0]
	if idx := strings.IndexAny(tok, "Tt"); idx > 0 {
		tok = tok[:idx]
	}
	return tok
}

func parseJSONFloat(raw json.RawMessage) (float64, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, fmt.Errorf("空数值")
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var str string
		if err := json.Unmarshal(raw, &str); err != nil {
			return 0, err
		}
		s = strings.TrimSpace(str)
	}
	return strconv.ParseFloat(s, 64)
}

func parseECBQuote(body []byte) (FXQuote, error) {
	var env struct {
		Cube struct {
			Days []struct {
				Time  string `xml:"time,attr"`
				Rates []struct {
					Currency string `xml:"currency,attr"`
					Rate     string `xml:"rate,attr"`
				} `xml:"Cube"`
			} `xml:"Cube"`
		} `xml:"Cube"`
	}
	if err := xml.Unmarshal(body, &env); err != nil {
		return FXQuote{}, fmt.Errorf("XML 解析失败: %w", err)
	}
	for _, day := range env.Cube.Days {
		date := strings.TrimSpace(day.Time)
		if date == "" {
			continue
		}
		var usdPerEUR, cnyPerEUR float64
		var hasUSD, hasCNY bool
		for _, item := range day.Rates {
			cur := strings.ToUpper(strings.TrimSpace(item.Currency))
			switch cur {
			case "USD":
				v, err := strconv.ParseFloat(strings.TrimSpace(item.Rate), 64)
				if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
					return FXQuote{}, fmt.Errorf("ECB USD 汇率无效")
				}
				usdPerEUR = v
				hasUSD = true
			case "CNY":
				v, err := strconv.ParseFloat(strings.TrimSpace(item.Rate), 64)
				if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
					return FXQuote{}, fmt.Errorf("ECB CNY 汇率无效")
				}
				cnyPerEUR = v
				hasCNY = true
			}
		}
		if !hasUSD || !hasCNY {
			return FXQuote{}, fmt.Errorf("ECB 缺少 USD 或 CNY 汇率")
		}
		rate := math.Round((cnyPerEUR/usdPerEUR)*1e6) / 1e6
		return FXQuote{
			Rate:   rate,
			Date:   date,
			Source: FXSourceECB,
		}, nil
	}
	return FXQuote{}, fmt.Errorf("ECB 响应缺少日期汇率块")
}

func parseFrankfurterQuote(body []byte) (FXQuote, error) {
	var payload struct {
		Date  string             `json:"date"`
		Base  string             `json:"base"`
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return FXQuote{}, fmt.Errorf("JSON 解析失败: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(payload.Base), "USD") {
		return FXQuote{}, fmt.Errorf("Frankfurter 基准币种异常: %q", payload.Base)
	}
	cny, ok := payload.Rates["CNY"]
	if !ok {
		return FXQuote{}, fmt.Errorf("Frankfurter 缺少 CNY 汇率")
	}
	return FXQuote{
		Rate:   cny,
		Date:   strings.TrimSpace(payload.Date),
		Source: FXSourceFrankfurter,
	}, nil
}

func parseExchangeRateAPIQuote(body []byte) (FXQuote, error) {
	var payload struct {
		Result            string             `json:"result"`
		BaseCode          string             `json:"base_code"`
		TimeLastUpdateUTC string             `json:"time_last_update_utc"`
		Rates             map[string]float64 `json:"rates"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return FXQuote{}, fmt.Errorf("JSON 解析失败: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(payload.Result), "success") {
		return FXQuote{}, fmt.Errorf("ExchangeRate-API 状态异常: %q", payload.Result)
	}
	if base := strings.TrimSpace(payload.BaseCode); base != "" && !strings.EqualFold(base, "USD") {
		return FXQuote{}, fmt.Errorf("ExchangeRate-API 基准币种异常: %q", base)
	}
	rawUTC := strings.TrimSpace(payload.TimeLastUpdateUTC)
	if rawUTC == "" {
		return FXQuote{}, fmt.Errorf("ExchangeRate-API 缺少更新时间")
	}
	ts, err := time.Parse(time.RFC1123Z, rawUTC)
	if err != nil {
		ts, err = time.Parse(time.RFC1123, rawUTC)
	}
	if err != nil {
		return FXQuote{}, fmt.Errorf("ExchangeRate-API 时间格式无效: %w", err)
	}
	cny, ok := payload.Rates["CNY"]
	if !ok {
		return FXQuote{}, fmt.Errorf("ExchangeRate-API 缺少 CNY 汇率")
	}
	return FXQuote{
		Rate:   cny,
		Date:   BillingNow(ts).Format("2006-01-02"),
		Source: FXSourceExchangeRateAPI,
	}, nil
}
