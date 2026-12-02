package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestM16BookingCalendarSlotsDoubleBookingAutoRequestAndICS(t *testing.T) {
	e := setup(t)

	// Mandanten-Slug aus /v1/me holen.
	st, me := e.do("GET", "/v1/me", userA, tenantA, "")
	if st != http.StatusOK {
		t.Fatalf("GET /v1/me: %d %+v", st, me)
	}
	tenantSlug := me["tenantSlug"].(string)

	// 1. Terminart anlegen (30 Min, 15 Min Puffer danach, automatische Anfrage).
	st, ev := e.do("POST", "/v1/booking/event-types", userA, tenantA, `{
		"slug": "erstgespraech",
		"title": "Kostenloses Erstgespräch",
		"description": "Kennenlernen & Projektbesprechung per Video.",
		"durationMinutes": 30,
		"bufferAfterMinutes": 15,
		"minNoticeMinutes": 60,
		"slotIntervalMinutes": 30,
		"locationType": "video",
		"locationValue": "https://meet.manduo.app/erstgespraech",
		"createRequest": true
	}`)
	if st != http.StatusCreated || ev["slug"] != "erstgespraech" {
		t.Fatalf("create event type: %d %+v", st, ev)
	}

	// 2. Wochenverfügbarkeit für jeden Tag (Mo–So 09:00–12:00) setzen, damit der Test an jedem Wochentag deterministisch Slots findet.
	st, avail := e.do("PUT", "/v1/booking/availability", userA, tenantA, `{
		"items": [
			{"weekday":0,"startMinute":540,"endMinute":720},
			{"weekday":1,"startMinute":540,"endMinute":720},
			{"weekday":2,"startMinute":540,"endMinute":720},
			{"weekday":3,"startMinute":540,"endMinute":720},
			{"weekday":4,"startMinute":540,"endMinute":720},
			{"weekday":5,"startMinute":540,"endMinute":720},
			{"weekday":6,"startMinute":540,"endMinute":720}
		]
	}`)
	if st != http.StatusOK || len(avail["items"].([]any)) != 7 {
		t.Fatalf("set availability: %d %+v", st, avail)
	}

	// Sperrtag für übermorgen setzen -> dort dürfen keine Slots angeboten werden.
	tomorrow := time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly)
	blockedDay := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
	if st, ov := e.do("POST", "/v1/booking/overrides", userA, tenantA, `{"date":"`+blockedDay+`","isUnavailable":true,"note":"Feiertag"}`); st != http.StatusCreated {
		t.Fatalf("create override: %d %+v", st, ov)
	}

	// 3. Öffentliches Buchungsprofil & freie Slots abrufen (ohne Auth!).
	profRec := e.raw("GET", "/v1/public/booking/"+tenantSlug, "", "", "", "", nil)
	if profRec.Code != http.StatusOK || !strings.Contains(profRec.Body.String(), "Kostenloses Erstgespräch") {
		t.Fatalf("public profile: %d %s", profRec.Code, profRec.Body.String())
	}

	slotsRec := e.raw("GET", "/v1/public/booking/"+tenantSlug+"/erstgespraech/slots?from="+tomorrow+"&to="+blockedDay, "", "", "", "", nil)
	if slotsRec.Code != http.StatusOK {
		t.Fatalf("public slots: %d %s", slotsRec.Code, slotsRec.Body.String())
	}
	var slotsResp struct {
		Slots []struct {
			StartsAt string `json:"startsAt"`
			Date     string `json:"date"`
		} `json:"slots"`
	}
	if err := json.Unmarshal(slotsRec.Body.Bytes(), &slotsResp); err != nil {
		t.Fatal(err)
	}
	if len(slotsResp.Slots) == 0 {
		t.Fatalf("expected available slots on %s, got none", tomorrow)
	}
	for _, s := range slotsResp.Slots {
		if s.Date == blockedDay {
			t.Fatalf("blocked override date %s must not return slots", blockedDay)
		}
	}
	chosenSlot := slotsResp.Slots[0].StartsAt

	// 4. Termin öffentlich buchen -> erzeugt automatisch Lead-Kunde, Manduo-Anfrage & bestätigten Termin!
	bookRec := e.raw("POST", "/v1/public/booking/"+tenantSlug+"/erstgespraech/book", "", "", "", "", []byte(`{
		"startsAt": "`+chosenSlot+`",
		"timezone": "Europe/Berlin",
		"guestName": "Anna Interessentin",
		"guestEmail": "anna@neukunde.de",
		"guestCompany": "Neukunde GmbH",
		"guestPhone": "+49 30 5551234",
		"notes": "Wir planen einen Relaunch unserer Website."
	}`))
	if bookRec.Code != http.StatusCreated {
		t.Fatalf("public book: %d %s", bookRec.Code, bookRec.Body.String())
	}
	var receipt map[string]any
	if err := json.Unmarshal(bookRec.Body.Bytes(), &receipt); err != nil {
		t.Fatal(err)
	}
	manageToken := receipt["manageToken"].(string)
	if receipt["status"] != "confirmed" || receipt["customerId"] == nil || receipt["requestId"] == nil {
		t.Fatalf("expected confirmed booking with auto customer & request, got %+v", receipt)
	}

	// 5. Doppelbuchung desselben Slots wird transaktional mit 409 abgewiesen!
	dupBook := e.raw("POST", "/v1/public/booking/"+tenantSlug+"/erstgespraech/book", "", "", "", "", []byte(`{
		"startsAt": "`+chosenSlot+`",
		"guestName": "Zweiter Gast",
		"guestEmail": "zweiter@example.de"
	}`))
	if dupBook.Code != http.StatusConflict {
		t.Fatalf("expected 409 slot_unavailable on double booking, got %d %s", dupBook.Code, dupBook.Body.String())
	}

	// 6. RFC-5545 .ics Kalenderdatei für Gast & Verwaltung abrufbar.
	icsRec := e.raw("GET", "/v1/public/booking/manage/"+manageToken+"/ics", "", "", "", "", nil)
	if icsRec.Code != http.StatusOK || !strings.Contains(icsRec.Body.String(), "BEGIN:VCALENDAR") || !strings.Contains(icsRec.Body.String(), "BEGIN:VEVENT") {
		t.Fatalf("public ics failed: %d %s", icsRec.Code, icsRec.Body.String())
	}

	// Verwaltung sieht die Buchung; Mandant B sieht sie nicht (RLS).
	st, listA := e.do("GET", "/v1/bookings", userA, tenantA, "")
	if st != http.StatusOK || len(listA["items"].([]any)) != 1 {
		t.Fatalf("staff bookings A: %d %+v", st, listA)
	}
	for _, check := range []struct {
		search string
		want   int
	}{
		{"ANNA%40NEUKUNDE.DE", 1},
		{"erstgespraech", 1},
		{"kein-treffer", 0},
	} {
		st, matches := e.do("GET", "/v1/bookings?status=confirmed&search="+check.search, userA, tenantA, "")
		e.expect(http.StatusOK, st, matches)
		if len(matches["items"].([]any)) != check.want {
			t.Fatalf("staff bookings search %s: %+v", check.search, matches)
		}
	}

	st, listB := e.do("GET", "/v1/bookings", userB, tenantB, "")
	if st != http.StatusOK || len(listB["items"].([]any)) != 0 {
		t.Fatalf("tenant isolation violated on bookings: %d %+v", st, listB)
	}

	// 7. Gast storniert per Token -> Slot wird wieder frei & Audit-Chain bleibt gültig!
	cancelRec := e.raw("POST", "/v1/public/booking/manage/"+manageToken+"/cancel", "", "", "", "", []byte(`{"reason":"Termin verschoben"}`))
	if cancelRec.Code != http.StatusOK || !strings.Contains(cancelRec.Body.String(), `"status":"cancelled"`) {
		t.Fatalf("public cancel: %d %s", cancelRec.Code, cancelRec.Body.String())
	}
	// Nach Stornierung ist derselbe Slot wieder buchbar.
	rebook := e.raw("POST", "/v1/public/booking/"+tenantSlug+"/erstgespraech/book", "", "", "", "", []byte(`{
		"startsAt": "`+chosenSlot+`",
		"guestName": "Anna Interessentin",
		"guestEmail": "anna@neukunde.de"
	}`))
	if rebook.Code != http.StatusCreated {
		t.Fatalf("rebook after cancel should succeed, got %d %s", rebook.Code, rebook.Body.String())
	}

	st, verify := e.do("GET", "/v1/audit/verify", userA, tenantA, "")
	if st != http.StatusOK || verify["valid"] != true {
		t.Fatalf("audit chain invalid after bookings: %d %+v", st, verify)
	}
}

func TestEditBookingEventType(t *testing.T) {
	e := setup(t)
	st, me := e.do("GET", "/v1/me", userA, tenantA, "")
	e.expect(http.StatusOK, st, me)
	st, created := e.do("POST", "/v1/booking/event-types", userA, tenantA,
		`{"slug":"beratung","title":"Beratung","questions":[{"key":"thema","label":"Thema","type":"text"}]}`)
	e.expect(http.StatusCreated, st, created)
	path := "/v1/booking/event-types/" + created["id"].(string)
	version := `"` + created["updatedAt"].(string) + `"`
	change := `{"slug":"beratung","title":"Projektberatung","durationMinutes":45,"bufferBeforeMinutes":10,
		"bufferAfterMinutes":0,"minNoticeMinutes":0,"slotIntervalMinutes":30,"maxAdvanceDays":14,
		"locationType":"phone","locationValue":"+49 123 456","timezone":"Europe/Vienna","color":"#0052CC",
		"requiresConfirmation":true,"createRequest":false,"active":false,
		"questions":[{"key":"thema","label":"Thema","type":"text"}]}`
	st, updated := e.do("PUT", path, userA, tenantA, change, "If-Match", version)
	e.expect(http.StatusOK, st, updated)
	if updated["id"] != created["id"] || updated["durationMinutes"] != float64(45) ||
		updated["bufferAfterMinutes"] != float64(0) || updated["active"] != false ||
		updated["createRequest"] != false || len(updated["questions"].([]any)) != 1 {
		t.Fatalf("unexpected saved event type: %v", updated)
	}

	st, stale := e.do("PUT", path, userA, tenantA, `{"slug":"beratung","title":"Alt"}`, "If-Match", version)
	e.expect(http.StatusPreconditionFailed, st, stale)
	st, other := e.do("PUT", path, userB, tenantB, change, "If-Match", version)
	e.expect(http.StatusNotFound, st, other)

	public := e.raw("GET", "/v1/public/booking/"+me["tenantSlug"].(string), "", "", "", "", nil)
	if public.Code != http.StatusOK || strings.Contains(public.Body.String(), "Projektberatung") {
		t.Fatalf("inactive event type visible on the public profile: %d %s", public.Code, public.Body.String())
	}
}

func TestBookingTimezoneDisplay(t *testing.T) {
	e := setup(t)
	status, me := e.do("GET", "/v1/me", userA, tenantA, "")
	e.expect(http.StatusOK, status, me)
	profilePath := "/v1/public/booking/" + me["tenantSlug"].(string)
	status, out := e.do("POST", "/v1/booking/event-types", userA, tenantA,
		`{"slug":"zeit-fest","title":"Fest","timezone":"Europe/Berlin","createRequest":false}`)
	e.expect(http.StatusCreated, status, out)
	if out["timezoneMode"] != "fixed" {
		t.Fatalf("existing default changed: %v", out)
	}
	status, out = e.do("POST", "/v1/booking/event-types", userA, tenantA,
		`{"slug":"zeit-lokal","title":"Besucher","timezone":"Europe/Berlin","timezoneMode":"visitor","createRequest":false}`)
	e.expect(http.StatusCreated, status, out)
	if out["timezoneMode"] != "visitor" {
		t.Fatalf("visitor mode not saved: %v", out)
	}
	status, out = e.do("POST", "/v1/booking/event-types", userA, tenantA,
		`{"slug":"zeit-falsch","title":"Ungültig","timezoneMode":"other"}`)
	e.expect(http.StatusUnprocessableEntity, status, out)

	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	honolulu, err := time.LoadLocation("Pacific/Honolulu")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Now().In(berlin).AddDate(0, 0, 4)
	hostLocal := time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, berlin)
	hostDay, visitorDay := hostLocal.Format(time.DateOnly), hostLocal.In(honolulu).Format(time.DateOnly)
	status, out = e.do("POST", "/v1/booking/overrides", userA, tenantA,
		`{"date":"`+hostDay+`","startMinute":540,"endMinute":600}`)
	e.expect(http.StatusCreated, status, out)

	getSlots := func(slug, date, zone string) []map[string]any {
		t.Helper()
		rec := e.raw("GET", profilePath+"/"+slug+"/slots?from="+date+"&to="+date+"&tz="+zone, "", "", "", "", nil)
		var data struct{ Slots []map[string]any }
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &data) != nil || len(data.Slots) == 0 {
			t.Fatalf("could not load slots: %d %s", rec.Code, rec.Body.String())
		}
		return data.Slots
	}
	fixed := getSlots("zeit-fest", hostDay, "Pacific%2FHonolulu")
	visitor := getSlots("zeit-lokal", visitorDay, "Pacific%2FHonolulu")
	contains := func(slots []map[string]any, date, label string) bool {
		for _, slot := range slots {
			if slot["startsAt"] == hostLocal.UTC().Format(time.RFC3339) && slot["date"] == date && slot["label"] == label {
				return true
			}
		}
		return false
	}
	if !contains(fixed, hostDay, "09:00") || !contains(visitor, visitorDay, hostLocal.In(honolulu).Format("15:04")) {
		t.Fatalf("time or date misaligned: fixed=%v, visitor=%v", fixed, visitor)
	}
	rec := e.raw("POST", profilePath+"/zeit-lokal/book", "", "", "", "", []byte(
		`{"startsAt":"`+hostLocal.UTC().Format(time.RFC3339)+`","timezone":"Pacific/Honolulu","guestName":"Test Besucher","guestEmail":"test@example.com"}`))
	var receipt map[string]any
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &receipt) != nil ||
		receipt["timezone"] != "Pacific/Honolulu" {
		t.Fatalf("visitor timezone not saved in receipt: %d %s", rec.Code, rec.Body.String())
	}
}

func TestBookingEventFavorite(t *testing.T) {
	e := setup(t)
	st, me := e.do("GET", "/v1/me", userA, tenantA, "")
	e.expect(http.StatusOK, st, me)
	const endpoint = "/v1/booking/event-types"
	st, first := e.do("POST", endpoint, userA, tenantA, `{"slug":"kurz","title":"Kurz","durationMinutes":15}`)
	e.expect(http.StatusCreated, st, first)
	st, second := e.do("POST", endpoint, userA, tenantA, `{"slug":"lang","title":"Lang","durationMinutes":60}`)
	e.expect(http.StatusCreated, st, second)
	firstPath := endpoint + "/" + first["id"].(string) + "/favorite"
	secondPath := endpoint + "/" + second["id"].(string) + "/favorite"
	st, body := e.do("PUT", secondPath, userB, tenantB, `{"favorite":true}`)
	e.expect(http.StatusNotFound, st, body)
	st, body = e.do("PUT", secondPath, userA, tenantA, `{}`)
	e.expect(http.StatusUnprocessableEntity, st, body)

	statusCodes := make(chan int, 2)
	for _, path := range []string{firstPath, secondPath} {
		go func() {
			rec := e.raw("PUT", path, userA, tenantA, "", "", []byte(`{"favorite":true}`))
			statusCodes <- rec.Code
		}()
	}
	for range 2 {
		if code := <-statusCodes; code != http.StatusOK {
			t.Fatalf("concurrent favorite update: HTTP %d", code)
		}
	}
	if count := e.count("SELECT count(*) FROM booking_event_types WHERE favorite"); count != 1 {
		t.Fatalf("expected one favorite, got %d", count)
	}

	profilePath := "/v1/public/booking/" + me["tenantSlug"].(string)
	publicEvents := func() []map[string]any {
		t.Helper()
		rec := e.raw("GET", profilePath, "", "", "", "", nil)
		var body struct {
			EventTypes []map[string]any
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || len(body.EventTypes) != 2 {
			t.Fatalf("public events: %d %s", rec.Code, rec.Body.String())
		}
		return body.EventTypes
	}
	st, body = e.do("PUT", secondPath, userA, tenantA, `{"favorite":true}`)
	e.expect(http.StatusOK, st, body)
	events := publicEvents()
	if events[0]["slug"] != "lang" || events[0]["favorite"] != true || events[1]["favorite"] != false {
		t.Fatalf("favorite not first or previous favorite retained: %v", events)
	}
	st, body = e.do("PUT", secondPath, userA, tenantA, `{"favorite":false}`)
	e.expect(http.StatusOK, st, body)
	events = publicEvents()
	if events[0]["slug"] != "kurz" || events[0]["favorite"] != false || events[1]["favorite"] != false {
		t.Fatalf("favorite not removed: %v", events)
	}
}

func TestBookingHostsRoundRobin(t *testing.T) {
	e := setup(t)
	const adminID, salesID = "00000000-0000-7000-8000-000000000011", "00000000-0000-7000-8000-000000000012"
	if _, err := e.owner.Exec(context.Background(), `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'sales')`, tenantA, salesID); err != nil {
		t.Fatal(err)
	}
	_, me := e.do("GET", "/v1/me", userA, tenantA, "")
	base := "/v1/public/booking/" + me["tenantSlug"].(string) + "/team"

	// Fremde Nutzer lassen sich nicht zuordnen.
	st, body := e.do("POST", "/v1/booking/event-types", userA, tenantA, `{"slug":"team","title":"Team","durationMinutes":60,"slotIntervalMinutes":60,
		"locationType":"video","hostUserIds":["00000000-0000-7000-8000-000000000099"]}`)
	if st != http.StatusUnprocessableEntity {
		t.Fatalf("unknown host: %d %+v", st, body)
	}
	st, ev := e.do("POST", "/v1/booking/event-types", userA, tenantA, `{"slug":"team","title":"Team","durationMinutes":60,"slotIntervalMinutes":60,
		"locationType":"video","hostUserIds":["`+adminID+`","`+salesID+`"]}`)
	if st != http.StatusCreated || len(ev["hostUserIds"].([]any)) != 2 {
		t.Fatalf("create: %d %+v", st, ev)
	}
	if st, body := e.do("PUT", "/v1/booking/availability", userA, tenantA, `{"items":[
		{"weekday":0,"startMinute":540,"endMinute":720},{"weekday":1,"startMinute":540,"endMinute":720},
		{"weekday":2,"startMinute":540,"endMinute":720},{"weekday":3,"startMinute":540,"endMinute":720},
		{"weekday":4,"startMinute":540,"endMinute":720},{"weekday":5,"startMinute":540,"endMinute":720},
		{"weekday":6,"startMinute":540,"endMinute":720}]}`); st != http.StatusOK {
		t.Fatalf("availability: %d %+v", st, body)
	}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	day := time.Now().In(berlin).AddDate(0, 0, 4)
	at := func(h int) string {
		return time.Date(day.Year(), day.Month(), day.Day(), h, 0, 0, 0, berlin).Format(time.RFC3339)
	}
	slots := func() string {
		t.Helper()
		key := day.Format(time.DateOnly)
		rec := e.raw("GET", base+"/slots?from="+key+"&to="+key, "", "", "", "", nil)
		var out struct {
			Slots []struct {
				Label string `json:"label"`
			} `json:"slots"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("slots: %d %s", rec.Code, rec.Body.String())
		}
		labels := []string{}
		for _, s := range out.Slots {
			labels = append(labels, s.Label)
		}
		return strings.Join(labels, ",")
	}
	book := func(start, guest string) int {
		rec := e.raw("POST", base+"/book", "", "", "", "", []byte(`{"startsAt":"`+start+`","guestName":"`+guest+`","guestEmail":"`+strings.ToLower(guest)+`@example.com"}`))
		return rec.Code
	}
	hostOf := func(guest string) string {
		t.Helper()
		_, list := e.do("GET", "/v1/bookings", userA, tenantA, "")
		for _, b := range list["items"].([]any) {
			if b := b.(map[string]any); b["guestName"] == guest {
				id, _ := b["hostUserId"].(string)
				return id
			}
		}
		t.Fatalf("booking %s missing", guest)
		return ""
	}

	// Zwei Mitarbeiter: derselbe Slot ist zweimal buchbar, jeweils mit einem anderen Mitarbeiter.
	if st := book(at(9), "Erster"); st != http.StatusCreated {
		t.Fatalf("first: %d", st)
	}
	if got := slots(); got != "09:00,10:00,11:00" {
		t.Fatalf("9 Uhr bleibt frei, solange ein Mitarbeiter frei ist: %s", got)
	}
	if st := book(at(9), "Zweiter"); st != http.StatusCreated {
		t.Fatalf("second: %d", st)
	}
	if hostOf("Erster") == hostOf("Zweiter") {
		t.Fatal("beide Buchungen beim selben Mitarbeiter")
	}
	if got := slots(); got != "10:00,11:00" {
		t.Fatalf("9 Uhr ist voll: %s", got)
	}
	if st := book(at(9), "Dritter"); st != http.StatusConflict {
		t.Fatalf("third: %d", st)
	}
	// Round Robin: Der Nächste geht an den, der am längsten nicht gebucht wurde.
	if st := book(at(10), "Vierter"); st != http.StatusCreated {
		t.Fatalf("fourth: %d", st)
	}
	if hostOf("Vierter") != hostOf("Erster") {
		t.Fatalf("round robin: %s, erwartet %s", hostOf("Vierter"), hostOf("Erster"))
	}
	if st := book(at(11), "Fünfter"); st != http.StatusCreated {
		t.Fatalf("fifth: %d", st)
	}
	if hostOf("Fünfter") != hostOf("Zweiter") {
		t.Fatalf("round robin: %s, erwartet %s", hostOf("Fünfter"), hostOf("Zweiter"))
	}
}

func TestBookingListRange(t *testing.T) {
	e := setup(t)
	_, me := e.do("GET", "/v1/me", userA, tenantA, "")
	slug := me["tenantSlug"].(string)
	if st, body := e.do("POST", "/v1/booking/event-types", userA, tenantA, `{"slug":"kurz","title":"Kurz","durationMinutes":30,"slotIntervalMinutes":30,"minNoticeMinutes":0,"locationType":"phone"}`); st != http.StatusCreated {
		t.Fatalf("event type: %d %v", st, body)
	}
	if st, body := e.do("PUT", "/v1/booking/availability", userA, tenantA, `{"items":[
		{"weekday":0,"startMinute":540,"endMinute":720},{"weekday":1,"startMinute":540,"endMinute":720},
		{"weekday":2,"startMinute":540,"endMinute":720},{"weekday":3,"startMinute":540,"endMinute":720},
		{"weekday":4,"startMinute":540,"endMinute":720},{"weekday":5,"startMinute":540,"endMinute":720},
		{"weekday":6,"startMinute":540,"endMinute":720}]}`); st != http.StatusOK {
		t.Fatalf("availability: %d %v", st, body)
	}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	day := func(offset int) time.Time {
		d := time.Now().In(berlin).AddDate(0, 0, offset)
		return time.Date(d.Year(), d.Month(), d.Day(), 10, 0, 0, 0, berlin)
	}
	for i, offset := range []int{2, 10} {
		rec := e.raw("POST", "/v1/public/booking/"+slug+"/kurz/book", "", "", "", "", []byte(
			`{"startsAt":"`+day(offset).Format(time.RFC3339)+`","guestName":"Gast `+strconv.Itoa(i)+`","guestEmail":"gast`+strconv.Itoa(i)+`@example.com"}`))
		if rec.Code != http.StatusCreated {
			t.Fatalf("book: %d %s", rec.Code, rec.Body.String())
		}
	}
	q := func(from, to time.Time) string {
		return "/v1/bookings?from=" + url.QueryEscape(from.Format(time.RFC3339)) + "&to=" + url.QueryEscape(to.Format(time.RFC3339))
	}
	st, body := e.do("GET", q(day(0), day(7)), userA, tenantA, "")
	if items := body["items"].([]any); st != http.StatusOK || len(items) != 1 || items[0].(map[string]any)["guestName"] != "Gast 0" {
		t.Fatalf("range: %d %v", st, body)
	}
	if st, _ := e.do("GET", q(day(0), day(100)), userA, tenantA, ""); st != http.StatusUnprocessableEntity {
		t.Fatalf("too long range: %d", st)
	}
	if st, body := e.do("GET", "/v1/bookings", userA, tenantA, ""); st != http.StatusOK || len(body["items"].([]any)) != 2 {
		t.Fatalf("all: %d %v", st, body)
	}
}
