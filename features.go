// Copyright 2026 KAITEN INC
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"context"
	"fmt"
)

// ListPage returns one page of what List returns: pass the page's NextCursor as
// params.Cursor for the next one. A cursor the list did not issue is a 400,
// ListFeatures.InvalidCursor.
func (s *Features) ListPage(ctx context.Context, params *ListFeaturesParams) (PageFeature, error) {
	resp, err := s.client.raw.ListFeaturesWithResponse(ctx, params)
	if err != nil {
		var zero PageFeature
		return zero, fmt.Errorf("list features: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
}

// List returns the organization's Features that params selects, newest first: every
// one, ARCHIVED included, when params is nil. It walks every page; params.Cursor is
// ignored, and params.Limit is the page size (the largest the API takes when nil). An
// empty catalogue is an empty slice, not nil.
func (s *Features) List(ctx context.Context, params *ListFeaturesParams) ([]Feature, error) {
	var query ListFeaturesParams
	if params != nil {
		query = *params
	}
	query.Cursor = nil
	if query.Limit == nil {
		limit := int32(maxPageLimit)
		query.Limit = &limit
	}
	items := []Feature{}
	for {
		page, err := s.ListPage(ctx, &query)
		if err != nil {
			return nil, err
		}
		items = append(items, page.Items...)
		if !page.HasMore {
			return items, nil
		}
		if page.NextCursor == nil || *page.NextCursor == "" {
			return nil, fmt.Errorf("list features: the API reported more rows but returned no cursor")
		}
		if query.Cursor != nil && *query.Cursor == *page.NextCursor {
			return nil, fmt.Errorf("list features: the API returned the same cursor twice")
		}
		next := *page.NextCursor
		query.Cursor = &next
	}
}

// Get returns the Feature identified by featureSlug. An unknown slug is a 404,
// GetFeature.NotFound.
func (s *Features) Get(ctx context.Context, featureSlug string) (Feature, error) {
	resp, err := s.client.raw.GetFeatureWithResponse(ctx, featureSlug)
	if err != nil {
		var zero Feature
		return zero, fmt.Errorf("get feature: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
}

// Create declares a Feature, at FeatureStagePlanned unless input.Stage names another
// stage, and returns it. Its history opens with a STAGE entry from no stage to that one
// and, when input.Target is set, a TARGET entry. A slug the organization already holds
// is a 409, CreateFeature.SlugConflict.
func (s *Features) Create(ctx context.Context, input FeatureInput) (Feature, error) {
	body, err := jsonBody(input.createPayload())
	if err != nil {
		var zero Feature
		return zero, fmt.Errorf("encode feature request: %w", err)
	}

	resp, err := s.client.raw.CreateFeatureWithBodyWithResponse(ctx, contentTypeJSON, body)
	if err != nil {
		var zero Feature
		return zero, fmt.Errorf("create feature: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON409, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON201)
}

// Update replaces the name, description, tags and target of the Feature identified by
// featureSlug with input's, and returns the Feature. It replaces rather than patches:
// FeatureInput says what that removes. It never moves the stage, which ChangeStage does,
// and never renames the Feature (422 UpdateFeature.ImmutableSlug). A change of target is
// recorded in the Feature's history as a TARGET entry, and an input that changes nothing
// writes nothing. An unknown slug is a 404, UpdateFeature.NotFound.
func (s *Features) Update(ctx context.Context, featureSlug string, input FeatureInput) (Feature, error) {
	body, err := jsonBody(input.updatePayload(featureSlug))
	if err != nil {
		var zero Feature
		return zero, fmt.Errorf("encode feature request: %w", err)
	}

	resp, err := s.client.raw.UpdateFeatureWithBodyWithResponse(ctx, featureSlug, contentTypeJSON, body)
	if err != nil {
		var zero Feature
		return zero, fmt.Errorf("update feature: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
}

// Delete deletes the Feature identified by featureSlug, with its history, and frees its
// slug. Only a Feature that never left PLANNED can be deleted, which its Deletable says:
// one that has is history, and Delete is refused with a 409,
// DeleteFeature.LeftPlanned. Retire it with ChangeStage to FeatureStageArchived
// instead. An unknown slug is a 404, DeleteFeature.NotFound.
func (s *Features) Delete(ctx context.Context, featureSlug string) error {
	resp, err := s.client.raw.DeleteFeatureWithResponse(ctx, featureSlug)
	if err != nil {
		return fmt.Errorf("delete feature: %w", err)
	}

	return expectNoContent(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON409, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500))
}

// ChangeStage moves the Feature identified by featureSlug to input.Stage, ARCHIVED
// included, and returns the Feature as the move left it with the warnings the move
// raised. The move is recorded in the Feature's history as a STAGE entry, with the
// Release and the note when given, and StageSince takes its date; the target is left as
// it is.
//
// No move is refused for a business reason: what Kaiten notices it answers as warnings,
// an open set of codes (FeatureWarningGAWithoutCarrier today). The refusals are a move
// to the stage the Feature is at, a 409, ChangeFeatureStage.AlreadyInStage; an unknown
// Release, a 404, ChangeFeatureStage.ReleaseNotFound; and an unknown Feature, a 404,
// ChangeFeatureStage.NotFound.
func (s *Features) ChangeStage(ctx context.Context, featureSlug string, input FeatureStageChangeInput) (FeatureStageChangeResult, error) {
	body, err := jsonBody(input.payload())
	if err != nil {
		var zero FeatureStageChangeResult
		return zero, fmt.Errorf("encode feature stage change request: %w", err)
	}

	resp, err := s.client.raw.ChangeFeatureStageWithBodyWithResponse(ctx, featureSlug, contentTypeJSON, body)
	if err != nil {
		var zero FeatureStageChangeResult
		return zero, fmt.Errorf("change feature stage: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON409, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
}

// ListHistoryPage returns one page of what ListHistory returns: pass the page's
// NextCursor as params.Cursor for the next one. A cursor the history did not issue is a
// 400, ListFeatureHistory.InvalidCursor.
func (s *Features) ListHistoryPage(ctx context.Context, featureSlug string, params *ListFeatureHistoryParams) (PageFeatureHistoryEntry, error) {
	resp, err := s.client.raw.ListFeatureHistoryWithResponse(ctx, featureSlug, params)
	if err != nil {
		var zero PageFeatureHistoryEntry
		return zero, fmt.Errorf("list feature history: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
}

// ListHistory returns the history of the Feature identified by featureSlug, newest first
// in the order it was recorded: every change of stage and of target, down to the
// entries that opened it at its creation. It walks every page; params.Cursor is
// ignored, and params.Limit is the page size (the largest the API takes when nil). An
// unknown slug is a 404, ListFeatureHistory.NotFound.
func (s *Features) ListHistory(ctx context.Context, featureSlug string, params *ListFeatureHistoryParams) ([]FeatureHistoryEntry, error) {
	var query ListFeatureHistoryParams
	if params != nil {
		query = *params
	}
	query.Cursor = nil
	if query.Limit == nil {
		limit := int32(maxPageLimit)
		query.Limit = &limit
	}
	items := []FeatureHistoryEntry{}
	for {
		page, err := s.ListHistoryPage(ctx, featureSlug, &query)
		if err != nil {
			return nil, err
		}
		items = append(items, page.Items...)
		if !page.HasMore {
			return items, nil
		}
		if page.NextCursor == nil || *page.NextCursor == "" {
			return nil, fmt.Errorf("list feature history: the API reported more rows but returned no cursor")
		}
		if query.Cursor != nil && *query.Cursor == *page.NextCursor {
			return nil, fmt.Errorf("list feature history: the API returned the same cursor twice")
		}
		next := *page.NextCursor
		query.Cursor = &next
	}
}
