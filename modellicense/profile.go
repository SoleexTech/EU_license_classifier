// Copyright 2026 Soleex BV
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package modellicense

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Profile holds the facts about a company that no file shows: where it is,
// how large it is, what it does with models. Every field may be unknown
// (nil); a condition that needs an unknown fact needs review. Numbers count
// the company and its affiliates, as most licenses do.
type Profile struct {
	// PrincipalPlaceOfBusiness is a country code ("NL") or "EU".
	PrincipalPlaceOfBusiness *string `json:"principal_place_of_business,omitempty"`
	// PlacesOfUse are the countries or regions where the models are used
	// or offered ("EU", "US"). An empty list is unknown, not "nowhere". A
	// list with places in it is taken as complete.
	PlacesOfUse []string `json:"places_of_use,omitempty"`
	// MonthlyActiveUsers and AnnualRevenueUSD are today's figures.
	// AnnualRevenueUSD covers the last 12 months.
	MonthlyActiveUsers *float64 `json:"monthly_active_users,omitempty"`
	AnnualRevenueUSD   *float64 `json:"annual_revenue_usd,omitempty"`
	// CommercialUse: the models are used for a commercial purpose.
	CommercialUse *bool `json:"commercial_use,omitempty"`
	// RedistributesModels: the company gives the models, or models derived
	// from them, to others.
	RedistributesModels *bool `json:"redistributes_models,omitempty"`
	// OffersModelAccess: third parties use the models through the company,
	// for example by an API, a hosted service or a product.
	OffersModelAccess *bool `json:"offers_model_access_to_third_parties,omitempty"`
	// UsesOutputsToTrainModels: outputs of the models train or improve
	// other models.
	UsesOutputsToTrainModels *bool `json:"uses_outputs_to_train_models,omitempty"`
}

// ParseProfile reads a profile. A field may be left out, null or
// "unknown": all three mean the fact is not known, and a condition that
// depends on it needs review. An empty list of places of use means the
// same. A field name that is not one of the profile's is an error, so that
// a misspelt field is not read as unknown. So is anything after the JSON
// object: a second object would be dropped without a word.
func ParseProfile(b []byte) (*Profile, error) {
	var fields map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(&fields); err != nil {
		return nil, fmt.Errorf("profile: %v", err)
	}
	if fields == nil {
		return nil, fmt.Errorf("profile: not a JSON object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("profile: data after the JSON object")
	}
	p := &Profile{}
	targets := map[string]any{
		"principal_place_of_business":          &p.PrincipalPlaceOfBusiness,
		"places_of_use":                        &p.PlacesOfUse,
		"monthly_active_users":                 &p.MonthlyActiveUsers,
		"annual_revenue_usd":                   &p.AnnualRevenueUSD,
		"commercial_use":                       &p.CommercialUse,
		"redistributes_models":                 &p.RedistributesModels,
		"offers_model_access_to_third_parties": &p.OffersModelAccess,
		"uses_outputs_to_train_models":         &p.UsesOutputsToTrainModels,
	}
	var names []string
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		raw := bytes.TrimSpace(fields[name])
		target, ok := targets[name]
		if !ok {
			return nil, fmt.Errorf("profile: unknown field %q", name)
		}
		if string(raw) == "null" || string(raw) == `"unknown"` {
			continue
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return nil, fmt.Errorf("profile: %s: %v", name, err)
		}
	}
	if s := p.PrincipalPlaceOfBusiness; s != nil {
		*s = strings.ToUpper(strings.TrimSpace(*s))
		if !regionRE.MatchString(*s) {
			return nil, fmt.Errorf("profile: principal_place_of_business: %q is not a two-letter country code or EU", *s)
		}
	}
	for i, s := range p.PlacesOfUse {
		s = strings.ToUpper(strings.TrimSpace(s))
		if !regionRE.MatchString(s) {
			return nil, fmt.Errorf("profile: places_of_use: %q is not a two-letter country code or EU", s)
		}
		p.PlacesOfUse[i] = s
	}
	if n := p.MonthlyActiveUsers; n != nil && *n < 0 {
		return nil, fmt.Errorf("profile: monthly_active_users is negative")
	}
	if n := p.AnnualRevenueUSD; n != nil && *n < 0 {
		return nil, fmt.Errorf("profile: annual_revenue_usd is negative")
	}
	return p, nil
}
