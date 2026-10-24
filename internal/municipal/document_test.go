package municipal

import "testing"

func TestSemanticHashPreservesMeaning(t *testing.T) {
	d := Document{ParserVersion: "v1", Rules: []Rule{{AreaKey: "a", CategoryID: "burnable", ScopeNote: "1〜3番地、団地を除く", CategoryLabel: "可燃", Schedule: Recurrence{Kind: "weekly", Weekdays: []int{4, 1}}, Locator: "row 2", OriginalText: "original"}}}
	original := d.SemanticHash()
	d.ParserVersion = "v2"
	d.Rules[0].Locator = "row 3"
	d.Rules[0].OriginalText = "new layout"
	d.Rules[0].Schedule.Weekdays = []int{1, 4}
	if d.SemanticHash() != original {
		t.Fatal("provenance or order changed meaning")
	}
	d.Rules[0].ScopeNote = "全域"
	if d.SemanticHash() == original {
		t.Fatal("lost address exception")
	}
}
