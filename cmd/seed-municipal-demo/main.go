// This command is exclusively for the isolated gomi_support_municipal_demo database.
package main

import (
	"context"
	"flag"
	"fmt"
	"gomi-support/internal/access"
	"gomi-support/internal/auth"
	"gomi-support/internal/config"
	"gomi-support/internal/database"
	"gomi-support/internal/municipal"
	"gomi-support/internal/schedule"
	"gomi-support/internal/workflow"
	"log"
	"os"
	"path/filepath"
	"time"
)

func main() {
	flag.Parse()
	if e := config.Load(); e != nil {
		log.Fatal(e)
	}
	if config.Value("MYSQL_DATABASE", "") != "gomi_support_municipal_demo" {
		log.Fatal("このコマンドは専用のgomi_support_municipal_demo DBでのみ実行できます")
	}
	db, e := database.Open(config.DSN())
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	if e = database.Migrate(ctx, db); e != nil {
		log.Fatal(e)
	}
	if e = (municipal.Store{DB: db}).Init(ctx); e != nil {
		log.Fatal(e)
	}
	if e = os.MkdirAll("output", 0700); e != nil {
		log.Fatal(e)
	}
	path := filepath.Join("output", "municipal-demo-credentials.txt")
	f, e := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	if e = f.Chmod(0600); e != nil {
		log.Fatal(e)
	}
	exec := func(q string, args ...any) {
		if _, e := db.ExecContext(ctx, q, args...); e != nil {
			log.Fatal(e)
		}
	}
	for i, role := range []string{"desk", "field", "supporter", "desk"} {
		id := 230001 + i
		name := []string{"metro-desk", "metro-field", "metro-supporter", "chuo-desk"}[i]
		var count int
		if e = db.QueryRow("SELECT COUNT(*) FROM accounts WHERE id=? OR login_name=?", id, name).Scan(&count); e != nil {
			log.Fatal(e)
		}
		if count == 0 {
			password := auth.Token()[:24]
			hashed, e := auth.Hash(password)
			if e != nil {
				log.Fatal(e)
			}
			exec("INSERT INTO accounts(id,login_name,display_name,role,active,password_hash) VALUES(?,?,?,?,TRUE,?)", id, name, "23区実証・"+name, role, hashed)
			if _, e = fmt.Fprintf(f, "%s %s\n", name, password); e != nil {
				log.Fatal(e)
			}
			if e = f.Sync(); e != nil {
				log.Fatal(e)
			}
		}
	}
	for _, m := range municipal.Registry() {
		for _, id := range []int{230001, 230002} {
			exec("INSERT IGNORE INTO account_municipalities(account_id,municipality_code) VALUES(?,?)", id, m.Code)
		}
	}
	exec("INSERT IGNORE INTO account_municipalities(account_id,municipality_code) VALUES(230004,'13102')")
	exec("UPDATE support_plans p JOIN households h ON h.id=p.household_id SET p.category_label=REPLACE(p.category_label,'（架空合意）',''),p.agreement_note='本人と確認した個別の支援日程。',p.area_evidence='窓口で地域と置き場所を確認。' WHERE p.area_key='synthetic-demo' AND (h.label LIKE '%・支援世帯%' OR h.label LIKE '架空・%・実証世帯%')")
	s := workflow.Store{DB: db}
	desk := access.With(ctx, 230001, "desk")
	now := time.Now()
	date := now.In(municipal.Tokyo)
	count := 0
	for _, m := range municipal.Registry() {
		for n := 1; n <= 2; n++ {
			label := fmt.Sprintf("%s・支援世帯%02d", m.Name, n)
			oldLabel := fmt.Sprintf("架空・%s・実証世帯%02d", m.Name, n)
			exec("UPDATE households SET label=?, district='支援地域', building_address='さくら住宅', collection_point='合意した玄関前', private_contact='窓口の連絡先台帳を参照', version=version+1 WHERE municipality_code=? AND label=?", label, m.Code, oldLabel)
			var existing int
			if e = db.QueryRow("SELECT COUNT(*) FROM households WHERE municipality_code=? AND label=?", m.Code, label).Scan(&existing); e != nil {
				log.Fatal(e)
			}
			if existing > 0 {
				continue
			}
			in := workflow.HouseholdInput{MunicipalityCode: m.Code, Label: label, District: "支援地域", BuildingAddress: "さくら住宅", CollectionPoint: "合意した玄関前", WorkNotes: "実証用。公式収集日程を示すものではありません。", ContactMethod: "phone", PrivateContact: "窓口の連絡先台帳を参照", NoWasteAction: "report_only", EligibilityConfirmed: true}
			h, e := s.SaveHousehold(desk, 230001, 0, fmt.Sprintf("demo-household-%s-%d", m.Code, n), in, now)
			if e != nil {
				log.Fatal(e)
			}
			if m.Code == "13102" && n == 1 {
				exec("INSERT IGNORE INTO household_access_grants(account_id,household_id,active,approved_at) VALUES(230003,?,TRUE,?)", h.ID, now.UTC())
			}
			category, labelCategory := "burnable", "可燃ごみ"
			if n == 2 {
				category, labelCategory = "resources", "資源"
			}
			pi := workflow.PlanInput{HouseholdID: h.ID, WasteType: category, CategoryLabel: labelCategory, AreaKey: "synthetic-demo", Recurrence: municipal.Recurrence{Kind: "weekly", Weekdays: []int{1, 4}}, ValidFrom: date.AddDate(0, 0, 1).Format(time.DateOnly), ValidUntil: date.AddDate(1, 0, 0).Format(time.DateOnly), AssignedTo: 230002, AgreementNote: "本人と確認した個別の支援日程。", AreaEvidence: "窓口で地域と置き場所を確認。", AreaCheckedOn: date.Format(time.DateOnly)}
			preview, e := s.PreviewPlan(desk, 230001, 0, pi, now)
			if e != nil {
				log.Fatal(e)
			}
			pi.PreviewToken = preview.Token
			if _, e = s.SavePlan(desk, 230001, 0, fmt.Sprintf("demo-plan-%s-%d", m.Code, n), pi, now); e != nil {
				log.Fatal(e)
			}
			count++
		}
	}
	if _, e = (schedule.Store{DB: db}).RestrictDemoFamilyAccess(ctx, now); e != nil {
		log.Fatal(e)
	}
	fmt.Printf("追加した世帯: %d。資格情報は %s（0600）。公式日程データは別途確認・承認してください。\n", count, path)
}
