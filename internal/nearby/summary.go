package nearby

import (
	"encoding/json"
	"fmt"

	"github.com/oboo/moho/internal/backup"
	"github.com/oboo/moho/internal/i18n"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/ruleset"
	"github.com/oboo/moho/internal/settings"
)

// Summary is what an offer holds, as the receiver is told before answering.
type Summary struct {
	// Providers are the subscriptions' and files' names; New, how many of
	// them the receiver lacks, which is what merging adds.
	Providers []string `json:"providers"`
	New       int      `json:"new"`
	// Gone is how many of the receiver's own an overwrite drops.
	Gone     int `json:"gone"`
	Rules    int `json:"rules"`
	RuleSets int `json:"ruleSets"`
}

// Summarize reads b against the providers here, by id.
func Summarize(b backup.Bundle, local []provider.Provider) (Summary, error) {
	var sum Summary
	bad := func(err error) (Summary, error) {
		return sum, fmt.Errorf(i18n.T("配置读不了：%v", "The configuration can't be read: %v"), err)
	}
	s, err := settings.Decode(b.Settings)
	if err != nil {
		return bad(err)
	}
	var provs []provider.Provider
	if len(b.Providers) > 0 {
		if err := json.Unmarshal(b.Providers, &provs); err != nil {
			return bad(err)
		}
	}
	var sets map[string]ruleset.Meta
	if len(b.RuleSets) > 0 {
		if err := json.Unmarshal(b.RuleSets, &sets); err != nil {
			return bad(err)
		}
	}
	here, there := map[string]bool{}, map[string]bool{}
	for _, p := range local {
		here[p.ID] = true
	}
	for _, p := range provs {
		there[p.ID] = true
		sum.Providers = append(sum.Providers, p.Name)
		if !here[p.ID] {
			sum.New++
		}
	}
	for id := range here {
		if !there[id] {
			sum.Gone++
		}
	}
	sum.Rules, sum.RuleSets = len(s.Rules), len(sets)
	return sum, nil
}
