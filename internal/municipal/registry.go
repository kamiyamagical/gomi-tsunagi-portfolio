// Package municipal owns public collection information. It contains no household data.
package municipal

import (
	"embed"
	"encoding/json"
)

//go:embed sources.json catalog.json
var registryFS embed.FS

type Municipality struct {
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	Slug          string   `json:"slug"`
	SourceID      string   `json:"source_id"`
	SourceURL     string   `json:"source_url"`
	FetchURL      string   `json:"fetch_url"`
	Adapter       string   `json:"adapter"`
	Kind          string   `json:"kind"`
	ReviewStatus  string   `json:"review_status"`
	LicenseStatus string   `json:"license_status"`
	Unknowns      []string `json:"unknowns"`
	LicenseURL    string   `json:"license_url,omitempty"`
	Title         string   `json:"title,omitempty"`
	ParentURL     string   `json:"parent_url,omitempty"`
	ValidFrom     string   `json:"valid_from,omitempty"`
	ValidUntil    string   `json:"valid_until_exclusive,omitempty"`
	PeriodStatus  string   `json:"period_status,omitempty"`
}

func Registry() []Municipality {
	raw, _ := registryFS.ReadFile("sources.json")
	var out []Municipality
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}
func Lookup(code string) (Municipality, bool) {
	for _, m := range Registry() {
		if m.Code == code {
			return m, true
		}
	}
	return Municipality{}, false
}

// Sources includes independently monitored attachments and guidance documents.
func Sources() []Municipality {
	out := Registry()
	raw, _ := registryFS.ReadFile("catalog.json")
	var more []Municipality
	if e := json.Unmarshal(raw, &more); e != nil {
		panic(e)
	}
	return append(out, more...)
}
func LookupSource(id string) (Municipality, bool) {
	for _, s := range Sources() {
		if s.SourceID == id {
			return s, true
		}
	}
	return Municipality{}, false
}
