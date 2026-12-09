// Copyright 2026 KAITEN INC
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"time"

	"github.com/kaitencloud/sdk-go/internal/gen"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Problem codes a usage report can answer with, which ReportEntitlementUsage maps
// to sentinels.
const (
	codeThresholdExceeded   = "ReportEntitlementUsageMetric.ThresholdExceeded"
	codeTransactionIDReused = "ReportEntitlementUsageMetric.TransactionIdReused"
)

// maxUsageReportAttempts is how many times a keyed report is sent before its
// failure is returned: the first attempt and two retries.
const maxUsageReportAttempts = 3

// usageReportRetryDelay is the wait before the first retry; each later one waits
// twice as long. A variable so tests can shorten it.
var usageReportRetryDelay = 200 * time.Millisecond

// transactionIDPattern is the format Kaiten accepts for a TransactionID.
var transactionIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// UsageReportResult is what an accepted usage report answers.
type UsageReportResult struct {
	// Usage is the entitlement's usage after the report.
	Usage EntitlementUsage
	// TransactionID is the key Kaiten recorded the report under, empty for a
	// report sent without one -- and for any report to a Kaiten that predates
	// keys, which ignores the header and may count a resent report twice.
	TransactionID string
	// Replayed is true when the report carried a TransactionID Kaiten had already
	// accepted: Usage is that earlier report's answer and nothing was counted
	// again. A replay can describe a usage window that has since closed, so do
	// not read it as the current gauge.
	Replayed bool
	// MetadataDropped is true when the report's Metadata was above 4 KiB and was
	// not stored. The report itself was counted.
	MetadataDropped bool
}

// ReportEntitlementUsage reports usage of the entitlement identified by
// entitlementSlug for the instance identified by instanceSlug, and returns the
// resulting usage with what Kaiten said about the report.
//
// With input.ResourceKey set, the report counts on that resource's counter of an
// entitlement whose limit applies per resource, with the same body, key,
// retries and errors, and the result's usage is the resource's.
//
// input.TransactionID travels in the Idempotency-Key header. Kaiten applies a
// keyed report at most once, so a keyed report whose outcome is unknown -- a
// transport error, or a 500, 502, 503 or 504 -- is sent again, three attempts in
// all, every one under the same key, with exponential backoff. The client does
// so only once a Kaiten has shown it honours keys, by answering a report with
// its transactionId: an older Kaiten ignores the header, and a report resent to
// it could count twice. Until then, and for a report without a key, an unknown
// outcome is returned to the caller. A report is never resent without its key,
// and the client never makes one up.
//
// A conflict wraps ErrThresholdExceeded (the limit refused the report) or
// ErrTransactionIDReused (the key was already used for a different report),
// neither ever retried, as well as the *Error. A malformed TransactionID is
// refused before any request, with ErrInvalidTransactionID, and a malformed
// ResourceKey with ErrInvalidResourceKey. errors.Is also tells the 422s of
// this release apart: ErrEntitlementIsCombined, ErrResourceKeyRequired,
// ErrResourceKeyNotAllowed and ErrResourceLimitReached.
func (s *Instances) ReportEntitlementUsage(ctx context.Context, instanceSlug, entitlementSlug string, input UsageReportInput) (UsageReportResult, error) {
	var result UsageReportResult

	usageValue, err := NumberUsageValue(input.Value)
	if err != nil {
		return result, fmt.Errorf("encode usage value: %w", err)
	}
	behavior := input.Behavior
	if behavior == "" {
		behavior = Append
	}

	key := input.TransactionID
	if key != "" && !transactionIDPattern.MatchString(key) {
		return result, fmt.Errorf("%w: %q is not 1 to 128 characters of letters, digits, '.', '_', ':' and '-'", ErrInvalidTransactionID, key)
	}
	if input.ResourceKey != "" {
		if err := checkResourceKey(input.ResourceKey); err != nil {
			return result, err
		}
	}
	var idempotencyKey *string
	if key != "" {
		idempotencyKey = &key
	}

	for attempt := 1; ; attempt++ {
		// Read per attempt: a concurrent report may confirm keys meanwhile.
		retryable := key != "" && s.client.keysHonoured.Load() && attempt < maxUsageReportAttempts

		body, err := jsonBody(usageReportPayload{
			Behavior: &behavior,
			Metadata: cloneMapPtr(input.Metadata),
			Value:    usageValue,
		})
		if err != nil {
			return result, fmt.Errorf("encode usage report request: %w", err)
		}

		var answer usageReportAnswer
		if input.ResourceKey == "" {
			answer, err = s.postUsageReport(ctx, instanceSlug, entitlementSlug, idempotencyKey, body)
		} else {
			answer, err = s.postResourceUsageReport(ctx, instanceSlug, entitlementSlug, input.ResourceKey, idempotencyKey, body)
		}
		if err != nil {
			if retryable && ctx.Err() == nil {
				if waitErr := waitBeforeRetry(ctx, attempt); waitErr == nil {
					continue
				}
			}
			return result, fmt.Errorf("report entitlement usage: %w", err)
		}

		if answer.accepted != nil {
			// EntitlementUsage is a subset of the answer: decode the body again
			// rather than copy field by field.
			if err := json.Unmarshal(answer.api.Body, &result.Usage); err != nil {
				return result, fmt.Errorf("decode usage report response: %w", err)
			}
			if id := answer.accepted.TransactionId; id != nil {
				result.TransactionID = *id
				s.client.keysHonoured.Store(true)
			}
			result.Replayed = answer.replayed
			result.MetadataDropped = answer.metadataDropped
			return result, nil
		}

		if retryable && retryableStatus(answer.api.StatusCode) {
			if waitErr := waitBeforeRetry(ctx, attempt); waitErr == nil {
				continue
			}
		}

		return result, usageReportError(answer.api)
	}
}

// usageReportAnswer is what one attempt of a report was answered, read the same
// way whichever of the two routes it was sent to.
type usageReportAnswer struct {
	api apiResponse
	// accepted is the 200's answer, nil for any other status.
	accepted        *gen.ReportedEntitlementUsage
	replayed        bool
	metadataDropped bool
}

// postUsageReport sends one attempt of a report on the entitlement's own counter.
func (s *Instances) postUsageReport(ctx context.Context, instanceSlug, entitlementSlug string, key *string, body io.Reader) (usageReportAnswer, error) {
	params := &gen.ReportEntitlementUsageMetricParams{IdempotencyKey: key}
	resp, err := s.client.raw.ReportEntitlementUsageMetricWithBodyWithResponse(ctx, instanceSlug, entitlementSlug, params, contentTypeJSON, body)
	if err != nil {
		return usageReportAnswer{}, err
	}

	api := newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON409, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500, resp.ApplicationproblemJSON503)
	return newUsageReportAnswer(api, resp.JSON200, resp.Headers200), nil
}

// postResourceUsageReport sends one attempt of a report on one resource's counter.
func (s *Instances) postResourceUsageReport(ctx context.Context, instanceSlug, entitlementSlug, resourceKey string, key *string, body io.Reader) (usageReportAnswer, error) {
	params := &gen.ReportEntitlementResourceUsageMetricParams{IdempotencyKey: key}
	resp, err := s.client.raw.ReportEntitlementResourceUsageMetricWithBodyWithResponse(ctx, instanceSlug, entitlementSlug, resourceKey, params, contentTypeJSON, body)
	if err != nil {
		return usageReportAnswer{}, err
	}

	api := newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON409, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500, resp.ApplicationproblemJSON503)
	// The two routes declare the same 200 headers under two type names.
	return newUsageReportAnswer(api, resp.JSON200, (*gen.ReportEntitlementUsageMetricResponse200Headers)(resp.Headers200)), nil
}

// newUsageReportAnswer reads one attempt's answer, whichever route it came from.
// The problem statuses stay with each wrapper above, where the declared-problem
// coverage test drives every status the route declares.
func newUsageReportAnswer(api apiResponse, accepted *gen.ReportedEntitlementUsage, headers *gen.ReportEntitlementUsageMetricResponse200Headers) usageReportAnswer {
	answer := usageReportAnswer{api: api, accepted: accepted}
	if headers != nil {
		answer.replayed = stringValue(headers.IdempotentReplayed) == "true"
		answer.metadataDropped = stringValue(headers.KaitenMetadataDropped) != ""
	}
	return answer
}

// checkResourceKey refuses, before any request, a resource key Kaiten would
// refuse. "." and ".." match the pattern but never reach the API as a key: the
// request URL is resolved, and a dot segment would land the request on another
// path -- a report for ".." on the entitlement's own counter. The generated
// client refuses them in any path parameter with ErrDotSegment; they are
// refused here first so that every malformed key is ErrInvalidResourceKey.
func checkResourceKey(resourceKey string) error {
	if !transactionIDPattern.MatchString(resourceKey) || resourceKey == "." || resourceKey == ".." {
		return fmt.Errorf("%w: %q is not 1 to 128 characters of letters, digits, '.', '_', ':' and '-', or is '.' or '..'", ErrInvalidResourceKey, resourceKey)
	}
	return nil
}

// usageReportPayload is the report body. The key is not in it: it travels in
// the Idempotency-Key header, and the body is closed.
type usageReportPayload struct {
	Behavior *EntitlementUsageBehavior `json:"behavior,omitempty"`
	Metadata *map[string]any           `json:"metadata,omitempty"`
	Value    EntitlementUsageValue     `json:"value"`
}

// usageReportError is the *Error of a refused report, with the sentinel its
// problem code stands for.
func usageReportError(resp apiResponse) error {
	err := responseError(resp)
	switch {
	case resp.StatusCode == http.StatusConflict && resp.Code == codeTransactionIDReused:
		return fmt.Errorf("report usage failed: %w: %w", ErrTransactionIDReused, err)
	case resp.StatusCode == http.StatusConflict && resp.Code == codeThresholdExceeded:
		return fmt.Errorf("report usage failed: %w: %w", ErrThresholdExceeded, err)
	default:
		return err
	}
}

func retryableStatus(status int) bool {
	switch status {
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// waitBeforeRetry waits before retry number attempt: usageReportRetryDelay,
// doubled for every retry before it. It returns early with the context's error.
func waitBeforeRetry(ctx context.Context, attempt int) error {
	timer := time.NewTimer(usageReportRetryDelay << (attempt - 1))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// UsageReport is one accepted usage report in an instance's usage history: the
// counter before and after it and the limit it was gated on. Decimals are
// strings, exact to the digit Kaiten stores.
type UsageReport = gen.UsageReport

// UsageReportBehavior is a recorded report's behavior: append or set.
type UsageReportBehavior = gen.UsageReportBehavior

// UsageReportsOptions narrows ListUsageReports.
type UsageReportsOptions struct {
	// From and To bound the reports' acceptance time, From inclusive and To
	// exclusive. To defaults to now and From to 30 days before To. A From earlier
	// than the start of the organization's usage history is refused with a 422
	// whose Code is ListUsageReports.OutsideRetention.
	From, To *time.Time
	// TransactionID selects the report sent with this key.
	TransactionID string
	// ResourceKey selects the reports of one resource, on an entitlement that
	// counts per resource. A key that names no resource of the pair matches
	// nothing. Each UsageReport says which resource it counted on.
	ResourceKey string
	// Limit caps how many reports are fetched; nil fetches every report in the
	// range.
	Limit *int32
}

// maxUsageReportsPage is the largest page the usage history endpoint accepts.
const maxUsageReportsPage = 500

// ListUsageReports returns the usage history of the entitlement identified by
// entitlementSlug for the instance identified by instanceSlug: every report in
// the range, in the order they were accepted, up to options.Limit. It follows
// the API's pages itself. A combined entitlement has no history of its own and
// is refused with ErrEntitlementIsCombined: read its sources'.
func (s *Instances) ListUsageReports(ctx context.Context, instanceSlug, entitlementSlug string, options *UsageReportsOptions) ([]UsageReport, error) {
	params := gen.ListUsageReportsParams{}
	var ceiling int
	if options != nil {
		params.From, params.To = options.From, options.To
		if options.TransactionID != "" {
			params.TransactionId = &options.TransactionID
		}
		if options.ResourceKey != "" {
			params.ResourceKey = &options.ResourceKey
		}
		if options.Limit != nil {
			ceiling = int(*options.Limit)
		}
	}

	reports := []UsageReport{}
	for {
		size := int32(maxUsageReportsPage)
		if ceiling > 0 && ceiling-len(reports) < maxUsageReportsPage {
			size = int32(ceiling - len(reports)) //nolint:gosec // bounded by maxUsageReportsPage
		}
		params.Limit = &size

		resp, err := s.client.raw.ListUsageReportsWithResponse(ctx, instanceSlug, entitlementSlug, &params)
		if err != nil {
			return nil, fmt.Errorf("list usage reports: %w", err)
		}
		page, err := expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
		if err != nil {
			return nil, err
		}

		reports = append(reports, page.Items...)
		if page.NextAfterSeq == nil || (ceiling > 0 && len(reports) >= ceiling) {
			return reports, nil
		}
		params.AfterSeq = page.NextAfterSeq
	}
}

// UsageExportFormat is an export's encoding.
type UsageExportFormat string

const (
	// UsageExportCSV is RFC 4180 CSV with a header row.
	UsageExportCSV UsageExportFormat = "csv"
	// UsageExportJSON is NDJSON: one UsageReport per line.
	UsageExportJSON UsageExportFormat = "json"
)

// UsageExportOptions narrows ExportUsageReports.
type UsageExportOptions struct {
	// From and To bound the export as in UsageReportsOptions; at most 366 days
	// apart.
	From, To *time.Time
	// Format defaults to UsageExportCSV.
	Format UsageExportFormat
	// ResourceKey exports the reports of one resource only, as in
	// UsageReportsOptions.
	ResourceKey string
}

// OrganizationUsageExportOptions narrows ExportOrganizationUsageReports.
type OrganizationUsageExportOptions struct {
	// From and To bound the export as in UsageReportsOptions; at most 31 days
	// apart.
	From, To *time.Time
	// Format defaults to UsageExportCSV.
	Format UsageExportFormat
	// InstanceSlug and EntitlementSlug select one live instance or entitlement.
	InstanceSlug, EntitlementSlug string
	// InstanceID and EntitlementID select one instance or entitlement by ID,
	// deleted ones included: their reports are kept after they are gone.
	InstanceID, EntitlementID string
}

// UsageExport is a usage export as it streams in. Read Body to its end and
// close it.
//
// The client's HTTP timeout covers reading Body, and DefaultTimeout is 30
// seconds: give a large export a client of its own through WithHTTPClient.
type UsageExport struct {
	// Filename is the attachment's name, which names the range.
	Filename string
	// ContentType is text/csv or application/x-ndjson.
	ContentType string
	Body        io.ReadCloser
}

// ExportUsageReports streams the usage history of the entitlement identified by
// entitlementSlug for the instance identified by instanceSlug, as CSV or NDJSON.
// A combined entitlement is refused with ErrEntitlementIsCombined.
func (s *Instances) ExportUsageReports(ctx context.Context, instanceSlug, entitlementSlug string, options *UsageExportOptions) (*UsageExport, error) {
	params := gen.ExportUsageReportsParams{}
	if options != nil {
		params.From, params.To = options.From, options.To
		if options.Format != "" {
			format := string(options.Format)
			params.Format = &format
		}
		if options.ResourceKey != "" {
			params.ResourceKey = &options.ResourceKey
		}
	}

	resp, err := s.client.raw.ExportUsageReports(ctx, instanceSlug, entitlementSlug, &params)
	if err != nil {
		return nil, fmt.Errorf("export usage reports: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, exportUsageReportsError(resp)
	}
	return newUsageExport(resp), nil
}

// ExportOrganizationUsageReports streams the usage history of the whole
// organization, across instances and entitlements, as CSV or NDJSON.
func (s *Instances) ExportOrganizationUsageReports(ctx context.Context, options *OrganizationUsageExportOptions) (*UsageExport, error) {
	params := gen.ExportOrganizationUsageReportsParams{}
	if options != nil {
		params.From, params.To = options.From, options.To
		if options.Format != "" {
			format := string(options.Format)
			params.Format = &format
		}
		if options.InstanceSlug != "" {
			params.InstanceSlug = &options.InstanceSlug
		}
		if options.EntitlementSlug != "" {
			params.EntitlementSlug = &options.EntitlementSlug
		}
		var err error
		if params.InstanceId, err = parseUUIDOption("InstanceID", options.InstanceID); err != nil {
			return nil, err
		}
		if params.EntitlementId, err = parseUUIDOption("EntitlementID", options.EntitlementID); err != nil {
			return nil, err
		}
	}

	resp, err := s.client.raw.ExportOrganizationUsageReports(ctx, &params)
	if err != nil {
		return nil, fmt.Errorf("export organization usage reports: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, exportOrganizationUsageReportsError(resp)
	}
	return newUsageExport(resp), nil
}

func newUsageExport(resp *http.Response) *UsageExport {
	export := &UsageExport{ContentType: resp.Header.Get("Content-Type"), Body: resp.Body}
	if _, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil {
		export.Filename = params["filename"]
	}
	return export
}

// exportUsageReportsError reads a refused export's problem, as every other
// wrapper reports it. The exports send their request through the raw client
// so that a successful body streams instead of being read into memory; only a
// refusal is parsed.
func exportUsageReportsError(resp *http.Response) error {
	parsed, err := gen.ParseExportUsageReportsResponse(resp)
	if err != nil {
		return fmt.Errorf("export usage reports: read the error response: %w", err)
	}
	return responseError(newAPIResponse(parsed, parsed.Body, parsed.ApplicationproblemJSON400, parsed.ApplicationproblemJSON401, parsed.ApplicationproblemJSON403, parsed.ApplicationproblemJSON404, parsed.ApplicationproblemJSON422, parsed.ApplicationproblemJSON500))
}

func exportOrganizationUsageReportsError(resp *http.Response) error {
	parsed, err := gen.ParseExportOrganizationUsageReportsResponse(resp)
	if err != nil {
		return fmt.Errorf("export organization usage reports: read the error response: %w", err)
	}
	return responseError(newAPIResponse(parsed, parsed.Body, parsed.ApplicationproblemJSON400, parsed.ApplicationproblemJSON401, parsed.ApplicationproblemJSON403, parsed.ApplicationproblemJSON404, parsed.ApplicationproblemJSON422, parsed.ApplicationproblemJSON500))
}

func parseUUIDOption(name, value string) (*openapi_types.UUID, error) {
	if value == "" {
		return nil, nil
	}
	var id openapi_types.UUID
	if err := id.UnmarshalText([]byte(value)); err != nil {
		return nil, fmt.Errorf("%s %q is not a UUID: %w", name, value, err)
	}
	return &id, nil
}
