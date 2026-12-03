// Copyright 2026 KAITEN INC
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/kaitencloud/sdk-go/internal/gen"
)

func featureRows(count int) []map[string]any {
	rows := make([]map[string]any, 0, count)
	for i := range count {
		rows = append(rows, map[string]any{"slug": fmt.Sprintf("feature-%d", i), "name": "n", "stage": "GA"})
	}

	return rows
}

func featureHistoryRows(count int) []map[string]any {
	rows := make([]map[string]any, 0, count)
	for i := range count {
		rows = append(rows, map[string]any{
			"id":         fmt.Sprintf("entry-%d", i),
			"kind":       "STAGE",
			"occurredAt": "2026-11-30T12:00:00Z",
			"by":         map[string]any{"id": "user-1", "name": "Hana"},
			"stage":      map[string]any{"from": "BETA", "to": "GA"},
		})
	}

	return rows
}

// List promises every Feature: it walks the cursor at the largest page the API takes,
// and keeps the caller's filters on every page. Both filters repeat their parameter,
// once per value, which is how the API reads several stages or several tags.
func TestFeaturesListWalksEveryPage(t *testing.T) {
	t.Parallel()

	client, rec := givenClient(t, pagedRows(featureRows(450)))
	cursor := "ignored"

	features, err := client.Features.List(t.Context(), &ListFeaturesParams{
		Stage:  &[]FeatureStage{FeatureStageBeta, FeatureStageGA},
		Tag:    &[]string{"reservations", "mobile"},
		Cursor: &cursor,
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(features) != 450 {
		t.Fatalf("List() = %d features, want 450", len(features))
	}
	if rec.count() != 3 {
		t.Fatalf("requests = %d, want 3 pages of 200", rec.count())
	}

	first, last := rec.at(t, 0), rec.at(t, 2)
	if first.method != http.MethodGet || first.path != "/api/features" || first.query.Get("limit") != "200" || first.query.Has("cursor") {
		t.Fatalf("first page = %s %s?%s", first.method, first.path, first.query.Encode())
	}
	if last.query.Get("cursor") != "row-400" {
		t.Errorf("last page cursor = %q, want row-400", last.query.Get("cursor"))
	}
	if got := last.query["stage"]; !slices.Equal(got, []string{"BETA", "GA"}) {
		t.Errorf("last page stage = %v, want [BETA GA]", got)
	}
	if got := last.query["tag"]; !slices.Equal(got, []string{"reservations", "mobile"}) {
		t.Errorf("last page tag = %v, want [reservations mobile]", got)
	}
	if features[449].Stage == nil || *features[449].Stage != FeatureStageGA {
		t.Errorf("last Feature's stage = %v, want GA", features[449].Stage)
	}
}

// A server handing back the cursor it was given would loop the walk forever.
func TestFeaturesListRefusesARepeatedCursor(t *testing.T) {
	t.Parallel()

	client, rec := givenClient(t, respondJSON(http.StatusOK, `{"items":[{"slug":"a","name":"a"}],"hasMore":true,"nextCursor":"same"}`))

	if _, err := client.Features.List(t.Context(), nil); err == nil {
		t.Fatal("List() error = nil, want the repeated cursor reported")
	}
	if rec.count() != 2 {
		t.Fatalf("requests = %d, want 2", rec.count())
	}
}

// More rows and no way to reach them is a broken page, and returning what was read
// would hand the caller a short catalogue as if it were whole.
func TestFeaturesListRefusesMoreRowsWithoutACursor(t *testing.T) {
	t.Parallel()

	client, _ := givenClient(t, respondJSON(http.StatusOK, `{"items":[{"slug":"a","name":"a"}],"hasMore":true}`))

	if features, err := client.Features.List(t.Context(), nil); err == nil {
		t.Fatalf("List() = %d features and no error, want the missing cursor reported", len(features))
	}
}

// An empty catalogue or history is an empty list, which a caller that serializes it
// prints as [] rather than null.
func TestFeaturesListsReturnAnEmptySliceNotNil(t *testing.T) {
	t.Parallel()

	client, _ := givenClient(t, pagedRows(nil))

	features, err := client.Features.List(t.Context(), nil)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if features == nil {
		t.Error("List() = nil, want an empty slice")
	}

	history, err := client.Features.ListHistory(t.Context(), "omakase-booking", nil)
	if err != nil {
		t.Fatalf("ListHistory() error = %v", err)
	}
	if history == nil {
		t.Error("ListHistory() = nil, want an empty slice")
	}
}

// ListHistory walks the Feature's own history, and its entries read in the same
// FeatureStage the rest of the catalogue uses: the overlay points every inline stage
// enum of the contract at one type, which is what lets the comparison below compile.
func TestFeaturesListHistoryWalksEveryPage(t *testing.T) {
	t.Parallel()

	client, rec := givenClient(t, pagedRows(featureHistoryRows(250)))
	limit := int32(100)

	history, err := client.Features.ListHistory(t.Context(), "omakase-booking", &ListFeatureHistoryParams{Limit: &limit})
	if err != nil {
		t.Fatalf("ListHistory() error = %v", err)
	}
	if len(history) != 250 {
		t.Fatalf("ListHistory() = %d entries, want 250", len(history))
	}
	if rec.count() != 3 {
		t.Fatalf("requests = %d, want 3 pages of the 100 asked for", rec.count())
	}

	first := rec.at(t, 0)
	if first.method != http.MethodGet || first.path != "/api/features/omakase-booking/history" || first.query.Get("limit") != "100" {
		t.Fatalf("first page = %s %s?%s", first.method, first.path, first.query.Encode())
	}

	entry := history[0]
	if entry.Kind != FeatureHistoryKindStage || entry.Stage == nil {
		t.Fatalf("entry = %+v, want a STAGE entry with its move", entry)
	}
	if entry.Stage.From == nil || *entry.Stage.From != FeatureStageBeta || entry.Stage.To != FeatureStageGA {
		t.Errorf("move = %v -> %s, want BETA -> GA", entry.Stage.From, entry.Stage.To)
	}
}

// ChangeStage is a POST on the Feature's own change-stage operation that answers 200,
// not the 201 of a create, with the Feature as the move left it and the warnings the
// move raised.
func TestFeaturesChangeStagePostsTheChangeAndReadsTheWarnings(t *testing.T) {
	t.Parallel()

	client, sent := givenClient(t, respondJSON(http.StatusOK,
		`{"feature":{"slug":"omakase-booking","name":"Omakase booking","stage":"GA"},`+
			`"warnings":[{"code":"GA_WITHOUT_CARRIER","message":"Nothing records where this Feature is carried."}]}`))

	release, note := "v2-4-0", "Opened to every customer after the beta."
	result, err := client.Features.ChangeStage(t.Context(), "omakase-booking", FeatureStageChangeInput{
		Stage:       FeatureStageGA,
		ReleaseSlug: &release,
		Note:        &note,
	})
	if err != nil {
		t.Fatalf("ChangeStage() error = %v", err)
	}

	request := sent.only(t)
	if request.method != http.MethodPost || request.path != "/api/features/omakase-booking/change-stage" {
		t.Errorf("request = %s %s, want POST /api/features/omakase-booking/change-stage", request.method, request.path)
	}
	body := request.decodeBody(t)
	if body["stage"] != "GA" || body["releaseSlug"] != release || body["note"] != note {
		t.Errorf("request body = %s, want the stage, the release and the note", request.body)
	}

	if result.Feature.Stage == nil || *result.Feature.Stage != FeatureStageGA {
		t.Errorf("Feature.Stage = %v, want GA", result.Feature.Stage)
	}
	if len(result.Warnings) != 1 || result.Warnings[0].Code != FeatureWarningGAWithoutCarrier {
		t.Errorf("Warnings = %+v, want one %s", result.Warnings, FeatureWarningGAWithoutCarrier)
	}
}

// The stage is the one key a change of stage requires; the Release and the note render
// only when set, since neither is nullable.
func TestFeaturesChangeStageSendsOnlyTheStageWhenNothingElseIsSet(t *testing.T) {
	t.Parallel()

	client, sent := givenClient(t, respondJSON(http.StatusOK, `{"feature":{"slug":"omakase-booking","name":"n"},"warnings":[]}`))

	result, err := client.Features.ChangeStage(t.Context(), "omakase-booking", FeatureStageChangeInput{Stage: FeatureStageArchived})
	if err != nil {
		t.Fatalf("ChangeStage() error = %v", err)
	}

	if got := sent.only(t).bodyKeys(t); !slices.Equal(got, []string{"stage"}) {
		t.Errorf("request body keys = %v, want [stage]", got)
	}
	if result.Warnings == nil {
		t.Error("Warnings = nil, want the empty list the API answered")
	}
}

// TestWritesReachEveryWritableKey for the change of stage, which it cannot hold: the
// shared responder answers a POST with 201, and ChangeStage reads a 200. A key the
// contract adds to FeatureStageChange fails here until the input sends it.
func TestFeaturesChangeStageReachesEveryWritableKey(t *testing.T) {
	t.Parallel()

	client, sent := givenClient(t, respondJSON(http.StatusOK, `{"feature":{"slug":"omakase-booking","name":"n"},"warnings":[]}`))

	release, note := "v2-4-0", "why"
	if _, err := client.Features.ChangeStage(t.Context(), "omakase-booking", FeatureStageChangeInput{Stage: FeatureStageGA, ReleaseSlug: &release, Note: &note}); err != nil {
		t.Fatalf("ChangeStage() error = %v", err)
	}

	writable := jsonKeys(t, reflect.TypeOf(gen.ChangeFeatureStageJSONRequestBody{}))
	if got := sent.only(t).bodyKeys(t); !slices.Equal(got, writable) {
		t.Errorf("request body keys = %v, want every key of FeatureStageChange: %v", got, writable)
	}
}

// tags is not nullable, so a Feature written with no tags sends an empty list rather
// than a null the API would refuse; and the stage and the target reach the wire as the
// contract spells them.
func TestFeatureWritesRenderTagsAsAList(t *testing.T) {
	t.Parallel()

	beta := FeatureStageBeta
	inputs := map[string]FeatureInput{
		"no tags":        {Slug: "omakase-booking", Name: "Omakase booking"},
		"stage, target":  {Slug: "omakase-booking", Name: "Omakase booking", Stage: &beta, Target: &FeatureTarget{Stage: FeatureStageGA, Period: "2027-Q1"}},
		"tags":           {Slug: "omakase-booking", Name: "Omakase booking", Tags: []string{"reservations"}},
		"an empty slice": {Slug: "omakase-booking", Name: "Omakase booking", Tags: []string{}},
	}

	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client, sent := givenClient(t, respondToWrite)

			if _, err := client.Features.Create(t.Context(), input); err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			if _, err := client.Features.Update(t.Context(), "omakase-booking", input); err != nil {
				t.Fatalf("Update() error = %v", err)
			}

			for i := range sent.count() {
				request := sent.at(t, i)
				body := request.decodeBody(t)

				tags, ok := body["tags"].([]any)
				if !ok || len(tags) != len(input.Tags) {
					t.Errorf("%s tags = %v, want the list %v", request.method, body["tags"], input.Tags)
				}
				if input.Stage != nil && body["stage"] != string(*input.Stage) {
					t.Errorf("%s stage = %v, want %s", request.method, body["stage"], *input.Stage)
				}
				if input.Target != nil && !reflect.DeepEqual(body["target"], map[string]any{"stage": "GA", "period": "2027-Q1"}) {
					t.Errorf("%s target = %v, want the stage and the period", request.method, body["target"])
				}
			}
		})
	}
}

// Delete is a bodiless DELETE on the Feature itself, and its 204 is success.
func TestFeaturesDeleteSendsABodilessDelete(t *testing.T) {
	t.Parallel()

	client, rec := givenClient(t, respondNoContent(), WithBearerToken("ksh_secret"))

	if err := client.Features.Delete(t.Context(), "omakase-booking"); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	request := rec.only(t)
	if request.method != http.MethodDelete || request.path != "/api/features/omakase-booking" {
		t.Errorf("request = %s %s, want DELETE /api/features/omakase-booking", request.method, request.path)
	}
	if len(request.body) != 0 {
		t.Errorf("request body = %s, want none", request.body)
	}
	if got := request.header.Get("Authorization"); got != "Bearer ksh_secret" {
		t.Errorf("Authorization = %q, want %q", got, "Bearer ksh_secret")
	}
}

// A Feature that left PLANNED is history, and Delete is refused with the code that
// tells a caller to archive it instead.
func TestFeaturesDeleteReportsAFeatureThatLeftPlanned(t *testing.T) {
	t.Parallel()

	client, _ := givenClient(t, respondJSON(http.StatusConflict, problem(http.StatusConflict, "DeleteFeature.LeftPlanned")))

	err := client.Features.Delete(t.Context(), "omakase-booking")

	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want an *Error", err)
	}
	if apiErr.StatusCode != http.StatusConflict || apiErr.Code != "DeleteFeature.LeftPlanned" || apiErr.Problem == nil {
		t.Errorf("StatusCode = %d, Code = %q, Problem = %v, want %d, %q", apiErr.StatusCode, apiErr.Code, apiErr.Problem, http.StatusConflict, "DeleteFeature.LeftPlanned")
	}
}

// Get and Update address the Feature by its slug, and Update is a PUT that reads the
// Feature back.
func TestFeaturesGetAndUpdateAddressTheFeature(t *testing.T) {
	t.Parallel()

	client, rec := givenClient(t, respondJSON(http.StatusOK, `{"slug":"omakase-booking","name":"Omakase booking","stage":"BETA","tags":["reservations"]}`))

	feature, err := client.Features.Get(t.Context(), "omakase-booking")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	// The read-modify-write a replacing PUT asks for: the target and tags go back as
	// they were read, with the types FeatureInput takes.
	updated, err := client.Features.Update(t.Context(), feature.Slug, FeatureInput{
		Name:   "Omakase counter booking",
		Stage:  feature.Stage,
		Target: feature.Target,
		Tags:   *feature.Tags,
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	get, put := rec.at(t, 0), rec.at(t, 1)
	if get.method != http.MethodGet || get.path != "/api/features/omakase-booking" {
		t.Errorf("get = %s %s, want GET /api/features/omakase-booking", get.method, get.path)
	}
	if put.method != http.MethodPut || put.path != "/api/features/omakase-booking" {
		t.Errorf("update = %s %s, want PUT /api/features/omakase-booking", put.method, put.path)
	}
	if got := put.bodyKeys(t); !slices.Equal(got, []string{"name", "slug", "stage", "tags"}) {
		t.Errorf("update body keys = %v, want [name slug stage tags]", got)
	}
	if updated.Slug != "omakase-booking" {
		t.Errorf("Update() slug = %q, want the Feature read back", updated.Slug)
	}
}
