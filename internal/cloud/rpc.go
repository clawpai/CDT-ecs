package cloud

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
)

// RPCClient implements Alibaba Cloud's common RPC signing protocol. Keeping it
// here avoids coupling the controller to a large SDK and makes requests easy
// to fake in tests.
type RPCClient struct {
	HTTPClient        *http.Client
	Endpoint          string
	Version           string
	Product           string
	AccessKey         string
	Secret            string
	defaultEndpoint   string
	defaultPrefix     string
	defaultHTTPClient *http.Client
	initErr           error
}

func (c *RPCClient) hasCustomEndpoint() bool {
	return c != nil && c.Endpoint != "" && c.Endpoint != c.defaultEndpoint
}

func (c *RPCClient) resolveEndpoint(params map[string]string) (string, error) {
	if c == nil || c.AccessKey == "" || c.Secret == "" {
		return "", fmt.Errorf("cloud client is not configured")
	}
	if !c.hasCustomEndpoint() {
		if c.initErr != nil {
			return "", c.initErr
		}
		if region, ok := params["RegionId"]; ok {
			if !app.ValidRegionID(region) {
				return "", fmt.Errorf("无效的阿里云地域标识: %q", region)
			}
			if c.defaultPrefix != "" {
				return "https://" + c.defaultPrefix + "." + strings.TrimSpace(region) + ".aliyuncs.com/", nil
			}
		}
	}
	if c.Endpoint == "" {
		return "", fmt.Errorf("cloud client is not configured")
	}
	return c.Endpoint, nil
}

func (c *RPCClient) Call(ctx context.Context, action string, params map[string]string) (map[string]any, error) {
	if _, err := c.resolveEndpoint(params); err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		result, err := c.callOnce(ctx, action, params)
		if err == nil {
			return result, nil
		}
		lastErr = err
		// Only retry actions whose repeated execution is read-only.
		if !rpcActionRetryable(action) || !retryableRPCError(err) || attempt == 2 {
			break
		}
		delay := time.Duration(1<<attempt) * time.Second
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return nil, lastErr
}

func rpcActionRetryable(action string) bool {
	action = strings.ToLower(strings.TrimSpace(action))
	for _, prefix := range []string{"describe", "list", "query", "get", "check"} {
		if strings.HasPrefix(action, prefix) {
			return true
		}
	}
	return false
}

func (c *RPCClient) callOnce(ctx context.Context, action string, params map[string]string) (map[string]any, error) {
	endpoint, err := c.resolveEndpoint(params)
	if err != nil {
		return nil, err
	}
	values := url.Values{}
	values.Set("AccessKeyId", c.AccessKey)
	values.Set("Action", action)
	values.Set("Format", "JSON")
	values.Set("SignatureMethod", "HMAC-SHA1")
	values.Set("SignatureNonce", nonce())
	values.Set("SignatureVersion", "1.0")
	values.Set("Timestamp", time.Now().UTC().Format("2006-01-02T15:04:05Z"))
	values.Set("Version", c.Version)
	usePost := false
	for k, v := range params {
		if v != "" {
			values.Set(k, v)
			if strings.EqualFold(k, "Password") || strings.EqualFold(k, "CommandContent") || strings.EqualFold(k, "UserData") || strings.EqualFold(k, "PublicKeyBody") {
				usePost = true
			}
		}
	}

	canonical := canonicalQuery(values)
	// Send requests containing sensitive payloads, Cloud Assistant scripts, or
	// large canonical query strings via POST form body so they never hit URL
	// length limits or appear in transport error logs.
	method := http.MethodGet
	if usePost || len(canonical) > 2048 {
		method = http.MethodPost
	}

	stringToSign := method + "&%2F&" + percentEncode(canonical)
	h := hmac.New(sha1.New, []byte(c.Secret+"&"))
	_, _ = h.Write([]byte(stringToSign))
	values.Set("Signature", base64.StdEncoding.EncodeToString(h.Sum(nil)))

	var req *http.Request
	if method == http.MethodPost {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(values.Encode()))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+values.Encode(), nil)
	}
	if err != nil {
		var requestErr *url.Error
		if errors.As(err, &requestErr) && requestErr.Err != nil {
			return nil, fmt.Errorf("%s: %w", action, requestErr.Err)
		}
		return nil, fmt.Errorf("%s: invalid request", action)
	}
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		// Transport errors include the entire signed query in url.Error.URL.
		// Preserve the cause for timeout checks without leaking the request.
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			return nil, fmt.Errorf("%s: %w", action, requestErr.Err)
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("%s: unexpected redirect response (HTTP %d)", action, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var result map[string]any
	// Decode numbers once from the original text. Order numbers and account
	// identifiers cannot round-trip through IEEE 754 above 2^53.
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&result); err != nil {
		return nil, fmt.Errorf("%s: invalid cloud response (HTTP %d): %w", action, resp.StatusCode, err)
	}
	if result == nil || dec.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("%s: invalid cloud response", action)
	}
	code := stringValue(result["Code"])
	successFlag, hasSuccess := result["Success"].(bool)
	if resp.StatusCode >= 400 || !rpcSuccessCode(code) || (hasSuccess && !successFlag) {
		errCode := code
		if errCode == "" && hasSuccess && !successFlag {
			errCode = "UnsuccessfulResponse"
		}
		// Retain only the action. AccessDeniedDetail can include identity and resource IDs.
		detail, _ := result["AccessDeniedDetail"].(map[string]any)
		denied, _ := detail["AuthAction"].(string)
		if !authActionPattern.MatchString(denied) {
			denied = ""
		}
		return result, &APIError{Code: errCode, Message: stringValue(result["Message"]), HTTPStatus: resp.StatusCode, AuthAction: denied}
	}
	return result, nil
}

func rpcSuccessCode(code string) bool {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "", "200", "success", "ok":
		return true
	default:
		return false
	}
}

func retryableRPCError(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		code := strings.ToLower(apiErr.Code)
		return apiErr.HTTPStatus >= 500 ||
			apiErr.HTTPStatus == http.StatusTooManyRequests ||
			strings.Contains(code, "throttl") ||
			strings.Contains(code, "too_many_requests") ||
			strings.Contains(code, "toomanyrequests") ||
			strings.Contains(code, "flowcontrol") ||
			strings.Contains(code, "limitexceeded") ||
			strings.Contains(code, "serviceunavailable") ||
			strings.Contains(code, "internalerror")
	}
	return true
}

var authActionPattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]{0,39}:[a-zA-Z][a-zA-Z0-9]{0,99}$`)

type APIError struct {
	AuthAction string
	Code       string
	Message    string
	HTTPStatus int
}

func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr != nil && !IsCredentialError(err) && !IsPermissionError(err) && (strings.Contains(strings.ToLower(apiErr.Code), "notfound") || strings.Contains(strings.ToLower(apiErr.Code), "not_found"))
}

func IsCredentialError(err error) bool {
	return hasAPIErrorCode(err, "invalidaccesskeyid", "invalidaccesskeysecret", "signaturedoesnotmatch", "invalidsignature", "signatureexpired", "invalidsecuritytoken", "securitytokenexpired", "missingsecuritytoken")
}

func IsPermissionError(err error) bool {
	return hasAPIErrorCode(err, "forbidden", "unauthorized", "unauthorizedoperation", "nopermission", "notauthorized", "accessdenied")
}

func IsSiteMismatchError(err error) bool {
	return hasAPIErrorCode(err, "authsitefail", "notapplicable")
}

func hasAPIErrorCode(err error, families ...string) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr == nil {
		return false
	}
	code := strings.ToLower(strings.TrimSpace(apiErr.Code))
	for _, family := range families {
		if code == family || strings.HasPrefix(code, family+".") {
			return true
		}
	}
	return false
}

func (e *APIError) Error() string {
	if e.AuthAction != "" {
		return fmt.Sprintf("aliyun %s (%s): %s", e.Code, e.AuthAction, e.Message)
	}
	return fmt.Sprintf("aliyun %s: %s", e.Code, e.Message)
}

func nonce() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func canonicalQuery(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		if key != "Signature" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		vals := append([]string(nil), values[key]...)
		sort.Strings(vals)
		for _, value := range vals {
			parts = append(parts, percentEncode(key)+"="+percentEncode(value))
		}
	}
	return strings.Join(parts, "&")
}

func percentEncode(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(url.QueryEscape(value), "+", "%20"), "%7E", "~")
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case float64:
		return fmt.Sprintf("%g", v)
	default:
		return fmt.Sprint(v)
	}
}
