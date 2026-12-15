package notify

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// SharingEvent - zdarzenie dotyczące subskrypcji współdzielonej.
type SharingEvent string

const (
	ShareInvited  SharingEvent = "invited"  // do uczestnika: zaproszenie
	ShareReaccept SharingEvent = "reaccept" // do uczestnika: zmieniły się koszty, zaakceptuj ponownie
	ShareAccepted SharingEvent = "accepted" // do właściciela: uczestnik zaakceptował
	ShareRejected SharingEvent = "rejected" // do właściciela: uczestnik odrzucił / zrezygnował
	ShareRemoved  SharingEvent = "removed"  // do uczestnika: usunięto go z subskrypcji
	ShareDeleted  SharingEvent = "deleted"  // do uczestnika: właściciel usunął subskrypcję
	ShareChanged  SharingEvent = "changed"  // do uczestnika: zmiana bez wpływu na koszty
)

// SharingData - dane do treści wiadomości.
type SharingData struct {
	Subscription string // nazwa subskrypcji
	Who          string // adres e-mail osoby, która wykonała akcję
	SharePercent float64
	Amount       string // kwota udziału, np. "24,50 PLN / miesiąc"
}

var sharingTexts = map[string]map[SharingEvent][2]string{
	"pl": {
		ShareInvited:  {"Zaproszenie do subskrypcji \"%[1]s\"", "%[2]s zaprasza Cię do współdzielenia subskrypcji \"%[1]s\". Twój udział: %[3]s%% (%[4]s).\n\nZaakceptuj albo odrzuć zaproszenie w aplikacji: Subskrypcje -> Zaproszenia. Po akceptacji subskrypcja pojawi się na Twoich wykresach."},
		ShareReaccept: {"\"%[1]s\": zmieniły się koszty - zaakceptuj ponownie", "%[2]s zmienił(a) koszty subskrypcji \"%[1]s\". Twój udział: %[3]s%% (%[4]s).\n\nDo czasu ponownej akceptacji subskrypcja nie jest liczona na Twoich wykresach."},
		ShareAccepted: {"%[2]s akceptuje subskrypcję \"%[1]s\"", "%[2]s zaakceptował(a) udział %[3]s%% w subskrypcji \"%[1]s\"."},
		ShareRejected: {"%[2]s odrzuca subskrypcję \"%[1]s\"", "%[2]s odrzucił(a) udział %[3]s%% w subskrypcji \"%[1]s\". Osoba zostaje na liście uczestników - możesz zmienić podział kosztów albo zaprosić ją ponownie."},
		ShareRemoved:  {"Usunięto Cię z subskrypcji \"%[1]s\"", "%[2]s usunął(ęła) Cię z uczestników subskrypcji \"%[1]s\". Nie będzie już widoczna w Twoich statystykach."},
		ShareDeleted:  {"Subskrypcja \"%[1]s\" została usunięta", "%[2]s usunął(ęła) subskrypcję \"%[1]s\", którą z Tobą współdzielił(a). Zniknęła z Twojej listy i historii płatności."},
		ShareChanged:  {"\"%[1]s\" została zmieniona", "%[2]s zmienił(a) dane subskrypcji \"%[1]s\" (bez zmiany kosztów)."},
	},
	"en": {
		ShareInvited:  {"Invitation to \"%[1]s\"", "%[2]s invites you to share the subscription \"%[1]s\". Your share: %[3]s%% (%[4]s).\n\nAccept or decline the invitation in the app: Subscriptions -> Invitations. Once accepted, the subscription shows up in your charts."},
		ShareReaccept: {"\"%[1]s\": costs changed - accept again", "%[2]s changed the costs of \"%[1]s\". Your share: %[3]s%% (%[4]s).\n\nUntil you accept again, the subscription isn't counted in your charts."},
		ShareAccepted: {"%[2]s accepted \"%[1]s\"", "%[2]s accepted a %[3]s%% share of \"%[1]s\"."},
		ShareRejected: {"%[2]s declined \"%[1]s\"", "%[2]s declined a %[3]s%% share of \"%[1]s\". They stay on the list of participants - you can change the split or invite them again."},
		ShareRemoved:  {"You were removed from \"%[1]s\"", "%[2]s removed you from the participants of \"%[1]s\". It no longer appears in your statistics."},
		ShareDeleted:  {"\"%[1]s\" was deleted", "%[2]s deleted the subscription \"%[1]s\" you shared. It is gone from your list and payment history."},
		ShareChanged:  {"\"%[1]s\" was updated", "%[2]s updated \"%[1]s\" (costs did not change)."},
	},
}

// Sharing - tytuł i treść powiadomienia o subskrypcji współdzielonej.
func Sharing(l string, ev SharingEvent, d SharingData) (string, string) {
	t, ok := sharingTexts[l]
	if !ok {
		t = sharingTexts["pl"]
	}
	pct := strconv.FormatFloat(math.Round(d.SharePercent*100)/100, 'f', -1, 64)
	if lang(l).decimalComma {
		pct = strings.Replace(pct, ".", ",", 1)
	}
	tpl := t[ev]
	return fmt.Sprintf(tpl[0], d.Subscription, d.Who, pct, d.Amount), fmt.Sprintf(tpl[1], d.Subscription, d.Who, pct, d.Amount)
}
