package notify

import (
	"fmt"
	"strings"
	"time"

	"github.com/ahevko/polsl-aei-io-katowice/backend/internal/domain"
)

// AppName - nazwa aplikacji w wiadomościach.
const AppName = "SubMonitor"

// texts - szablony wiadomości w jednym języku. Żeby dodać język, wystarczy
// dopisać kolejny wpis w mapie templates (i w domain.Languages).
type texts struct {
	reminderTitle func(name string, days int) string
	reminderBody  func(name, date, amount string, days int) string
	resetSubject  string
	resetBody     func(code string, minutes int) string
	replyTitle    func(subject string) string
	replyBody     func(subject, reply string) string
	pwChanged     [2]string
	dateLayout    string
	decimalComma  bool
}

var templates = map[string]texts{
	"pl": {
		reminderTitle: func(name string, days int) string {
			return fmt.Sprintf("%s - płatność %s", name, plWhen(days))
		},
		reminderBody: func(name, date, amount string, days int) string {
			return fmt.Sprintf("Dnia %s (%s) zostanie pobrana opłata %s za subskrypcję \"%s\".\n\n"+
				"Jeśli nie chcesz jej przedłużać, to dobry moment, żeby ją anulować u dostawcy.\n\n"+
				"Ustawienia przypomnień zmienisz w aplikacji %s: Ustawienia -> Powiadomienia.", date, plWhen(days), amount, name, AppName)
		},
		resetSubject: "Kod do zmiany hasła - " + AppName,
		resetBody: func(code string, minutes int) string {
			return fmt.Sprintf("Twój kod do ustawienia nowego hasła: %s\n\nKod jest ważny %d minut i można go użyć tylko raz.\n"+
				"Jeśli to nie Ty prosiłeś o zmianę hasła, zignoruj tę wiadomość - Twoje hasło się nie zmieni.", code, minutes)
		},
		replyTitle: func(subject string) string { return "Odpowiedź na zgłoszenie: " + subject },
		replyBody: func(subject, reply string) string {
			return fmt.Sprintf("Administrator odpowiedział na Twoje zgłoszenie \"%s\":\n\n%s", subject, reply)
		},
		pwChanged:    [2]string{"Hasło zostało zmienione - " + AppName, "Hasło do Twojego konta zostało właśnie zmienione. Jeśli to nie Ty, od razu zresetuj hasło na stronie logowania."},
		dateLayout:   "02.01.2006",
		decimalComma: true,
	},
	"en": {
		reminderTitle: func(name string, days int) string {
			return fmt.Sprintf("%s - payment %s", name, enWhen(days))
		},
		reminderBody: func(name, date, amount string, days int) string {
			return fmt.Sprintf("On %s (%s) you will be charged %s for \"%s\".\n\n"+
				"If you don't want to renew it, now is a good moment to cancel it with the provider.\n\n"+
				"You can change reminder settings in %s: Settings -> Notifications.", date, enWhen(days), amount, name, AppName)
		},
		resetSubject: "Your password reset code - " + AppName,
		resetBody: func(code string, minutes int) string {
			return fmt.Sprintf("Your code to set a new password: %s\n\nThe code is valid for %d minutes and can be used once.\n"+
				"If you didn't ask to change your password, ignore this message - your password stays the same.", code, minutes)
		},
		replyTitle: func(subject string) string { return "Reply to your request: " + subject },
		replyBody: func(subject, reply string) string {
			return fmt.Sprintf("An administrator replied to your request \"%s\":\n\n%s", subject, reply)
		},
		pwChanged:  [2]string{"Your password was changed - " + AppName, "The password for your account has just been changed. If this wasn't you, reset your password on the sign-in page right away."},
		dateLayout: "Jan 2, 2006",
	},
}

func plWhen(days int) string {
	if days == 1 {
		return "jutro"
	}
	return fmt.Sprintf("za %d dni", days)
}

func enWhen(days int) string {
	if days == 1 {
		return "tomorrow"
	}
	return fmt.Sprintf("in %d days", days)
}

func lang(l string) texts {
	if t, ok := templates[l]; ok {
		return t
	}
	return templates[domain.DefaultLanguage]
}

// FormatMoney zapisuje kwotę zgodnie z językiem (49,99 PLN / 49.99 PLN).
func FormatMoney(l string, m domain.Money) string {
	s := fmt.Sprintf("%.2f %s", m.Amount(), m.Currency)
	if lang(l).decimalComma {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// Reminder - przypomnienie o płatności (tytuł i treść).
func Reminder(l, name string, days int, date time.Time, amount domain.Money) (string, string) {
	t := lang(l)
	return t.reminderTitle(name, days), t.reminderBody(name, date.Format(t.dateLayout), FormatMoney(l, amount), days)
}

// ResetCode - wiadomość z kodem resetu hasła.
func ResetCode(l, code string, minutes int) (string, string) {
	t := lang(l)
	return t.resetSubject, t.resetBody(code, minutes)
}

// SupportReply - powiadomienie o odpowiedzi administratora.
func SupportReply(l, subject, reply string) (string, string) {
	t := lang(l)
	return t.replyTitle(subject), t.replyBody(subject, reply)
}

// PasswordChanged - ostrzeżenie o zmianie hasła.
func PasswordChanged(l string) (string, string) {
	t := lang(l)
	return t.pwChanged[0], t.pwChanged[1]
}
