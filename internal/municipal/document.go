package municipal

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type Rule struct {
	AreaKey              string     `json:"area_key"`
	AreaLabel            string     `json:"area_label"`
	ScopeNote            string     `json:"scope_note"`
	CategoryID           string     `json:"category_id"`
	CategoryLabel        string     `json:"category_label"`
	Family               string     `json:"family"`
	Schedule             Recurrence `json:"schedule"`
	Locator              string     `json:"locator"`
	OriginalText         string     `json:"original_text"`
	RequiresConfirmation bool       `json:"requires_confirmation"`
}
type Document struct {
	MunicipalityCode string   `json:"municipality_code"`
	SourceID         string   `json:"source_id"`
	SourceURL        string   `json:"source_url"`
	ParserVersion    string   `json:"parser_version"`
	License          string   `json:"license"`
	LicenseURL       string   `json:"license_url"`
	ValidFrom        string   `json:"valid_from"`
	ValidUntil       string   `json:"valid_until_exclusive"`
	CoverageNote     string   `json:"coverage_note"`
	PeriodStatus     string   `json:"period_status,omitempty"`
	Issues           []string `json:"issues,omitempty"`
	SourceRows       int      `json:"source_rows,omitempty"`
	StructureHash    string   `json:"structure_hash,omitempty"`
	Rules            []Rule   `json:"rules"`
}

func (d Document) Validate() error {
	m, ok := LookupSource(d.SourceID)
	if !ok || d.MunicipalityCode != m.Code {
		return fmt.Errorf("自治体・取込元が不正です")
	}
	if d.SourceURL == "" || d.ParserVersion == "" || len(d.ParserVersion) > 100 || d.CoverageNote == "" {
		return fmt.Errorf("出典・変換版・網羅状況を記録してください")
	}
	if d.PeriodStatus == "not_stated" {
		if d.ValidFrom != "" || d.ValidUntil != "" {
			return fmt.Errorf("対象期間不明の資料に期間を補わないでください")
		}
	} else {
		a, e := ParseDate(d.ValidFrom)
		if e != nil {
			return e
		}
		b, e := ParseDate(d.ValidUntil)
		if e != nil || !a.Before(b) {
			return fmt.Errorf("資料の対象期間が不正です")
		}
	}
	if len(d.Rules) == 0 {
		return fmt.Errorf("収集ルールがありません")
	}
	seen := map[string]bool{}
	labels := map[string]string{}
	for _, r := range d.Rules {
		if r.AreaKey == "" || len(r.AreaKey) > 200 || r.AreaLabel == "" || r.CategoryID == "" || len(r.CategoryID) > 32 || r.CategoryLabel == "" || len([]rune(r.CategoryLabel)) > 100 || r.Locator == "" || r.OriginalText == "" {
			return fmt.Errorf("地域・収集区分・原文の位置が不足しています")
		}
		if strings.ContainsAny(r.AreaKey+r.CategoryID, "\x00\n\r") {
			return fmt.Errorf("識別子が不正です")
		}
		key := r.AreaKey + "\x00" + r.CategoryID
		if seen[key] {
			return fmt.Errorf("地域・収集区分が重複しています")
		}
		seen[key] = true
		if label, ok := labels[r.CategoryID]; ok && label != r.CategoryLabel {
			return fmt.Errorf("区分名が一致しません")
		}
		labels[r.CategoryID] = r.CategoryLabel
		if e := r.Schedule.Validate(); e != nil {
			return fmt.Errorf("%s/%s: %w", r.AreaLabel, r.CategoryLabel, e)
		}
	}
	return nil
}
func (d Document) SemanticHash() string {
	d.Rules = append([]Rule(nil), d.Rules...)
	for i := range d.Rules {
		d.Rules[i].Schedule = d.Rules[i].Schedule.Canonical()
		// Source positions and whitespace are provenance, not collection semantics.
		d.Rules[i].Locator = ""
		d.Rules[i].OriginalText = ""
	}
	sort.Slice(d.Rules, func(i, j int) bool {
		return d.Rules[i].AreaKey+d.Rules[i].CategoryID < d.Rules[j].AreaKey+d.Rules[j].CategoryID
	})
	d.ParserVersion = ""
	raw, _ := json.Marshal(d)
	return Digest(raw)
}
func Digest(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
func (d Document) Find(area, category string) (Rule, bool) {
	for _, r := range d.Rules {
		if r.AreaKey == area && r.CategoryID == category {
			return r, true
		}
	}
	return Rule{}, false
}
