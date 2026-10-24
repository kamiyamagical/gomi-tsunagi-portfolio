package municipal

import (
	"encoding/json"
	"fmt"
)

func Prepare(source Municipality, raw []byte) (Document, error) {
	var c Conversion
	var e error
	var signature string
	switch source.Adapter {
	case "csv", "chuo_csv":
		c, e = ConvertCSV(source.Code, raw, nil)
		signature = "strict-csv-" + source.Code
	case "html":
		c, e = ConvertHTML(source.Code, raw)
		tables, te := HTMLTables(raw)
		if te != nil {
			return Document{}, te
		}
		var headers [][]string
		for _, t := range tables {
			if len(t) > 0 {
				headers = append(headers, t[0])
			}
		}
		b, _ := json.Marshal(headers)
		signature = Digest(b)
	default:
		return Document{}, fmt.Errorf("自動変換対象外。原本・利用条件・期間の個別確認が必要です")
	}
	if e != nil {
		return Document{}, e
	}
	license := ""
	if source.LicenseStatus == "CC-BY-4.0" {
		license = "CC BY 4.0"
	}
	if source.LicenseStatus == "CC-BY-2.1-JP" {
		license = "CC BY 2.1 JP"
	}
	d := Document{MunicipalityCode: source.Code, SourceID: source.SourceID, SourceURL: source.FetchURL, ParserVersion: source.Adapter + "-v2", License: license, LicenseURL: source.LicenseURL, ValidFrom: source.ValidFrom, ValidUntil: source.ValidUntil, PeriodStatus: source.PeriodStatus, CoverageNote: fmt.Sprintf("原本の%d行から%d件の地域・区分ルールを変換。建物・集積所は個別確認が必要。年末年始等の別途告知は未統合。", c.SourceRows, len(c.Rules)), Rules: c.Rules, Issues: c.Issues, SourceRows: c.SourceRows, StructureHash: signature}
	if d.ValidFrom == "" && d.ValidUntil == "" {
		d.PeriodStatus = "not_stated"
	}
	return d, d.Validate()
}
