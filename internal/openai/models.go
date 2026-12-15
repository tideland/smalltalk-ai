package openai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

// ListModels lists model IDs visible to the connection's credential.
//
// Implements: J-12@1/AC-03, J-12@1/AC-08.
func ListModels(ctx context.Context, key string) ([]string, error) {
	return listModels(ctx, completionClient(), key)
}

// listModels fetches and validates the bounded catalog through the provided client.
//
// Implements: J-12@1/AC-03, J-12@1/AC-08.
func listModels(ctx context.Context, client *http.Client, key string) ([]string, error) {
	return modelsAt(ctx, client, DefaultBase, key)
}

// ModelsAt discovers models from a validated host connection.
//
// Implements: J-16@6/AC-24.
func ModelsAt(ctx context.Context, base, key string) ([]string, error) {
	return modelsAt(ctx, completionClient(), base, key)
}

// modelsAt limits credential use to one catalog request without redirects.
//
// Implements: J-16@6/AC-24.
func modelsAt(ctx context.Context, client *http.Client, base, key string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, errors.New("could not construct model catalog request")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return nil, requestError(ctx, err, "could not reach the OpenAI model catalog")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, rateLimitError(ctx, resp.Body)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("OpenAI rejected model discovery; check the session credential and permissions")
	}
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, requestError(ctx, err, "could not read the OpenAI model catalog")
	}
	var catalog struct {
		Data []struct{ ID string } `json:"data"`
	}
	if len(data) > limit || !utf8.Valid(data) || json.Unmarshal(data, &catalog) != nil || catalog.Data == nil {
		return nil, errors.New("OpenAI returned an invalid model catalog")
	}
	models := make([]string, 0, len(catalog.Data))
	for _, item := range catalog.Data {
		if item.ID != "" && item.ID != key && (len(key) < 8 || !strings.Contains(item.ID, key)) {
			models = append(models, item.ID)
		}
	}
	slices.Sort(models)
	return slices.Compact(models), nil
}
