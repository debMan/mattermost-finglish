package finglish

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const MaxMessageRunes = 1500

// Protected spans come first: links, email, IDs/versions and Mattermost tags
// should not be split into individually convertible words.
var token = regexp.MustCompile("(?i)(?:[a-z][a-z0-9+.-]*://|mailto:|www\\.)[^\\s<>]+|[\\pL\\pN_.+%-]+@[\\pL\\pN.-]+\\.[a-z]{2,}|(?:[a-z0-9-]+\\.)+[a-z]{2,}(?:[/:?#][^\\s<>]*)?|[@#~][\\pL\\pN_.-]+|[\\pL\\pN_]+(?:[-'][\\pL\\pN_]+)*")

func cleanInput(message string) (string, bool) {
	body := strings.TrimSpace(message)
	if len(body) >= 3 && strings.EqualFold(body[:3], "fa:") {
		body = strings.TrimSpace(body[3:])
	}
	if body == "" || utf8.RuneCountInString(body) > MaxMessageRunes || strings.ContainsAny(body, "`[]") {
		return "", false
	}
	return body, true
}

// Convert converts recognized Finglish while preserving unrecognized text.
func Convert(message string) (string, bool) {
	body, ok := cleanInput(message)
	if !ok {
		return "", false
	}

	matched := 0
	out := token.ReplaceAllStringFunc(body, func(word string) string {
		if !isLatinWord(word) {
			return word
		}
		key := strings.ToLower(word)
		if translated, ok := lookupWord(key); ok {
			matched++
			return translated
		}
		return word
	})
	if matched == 0 {
		return "", false
	}
	return out, true
}

func isLatinWord(word string) bool {
	for _, c := range word {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return word != ""
}

// QuietMentions leaves links and email addresses intact but prevents a bot
// reply from pinging the original @mentions a second time.
func QuietMentions(text string) string {
	return token.ReplaceAllStringFunc(text, func(s string) string {
		if strings.HasPrefix(s, "@") && len(s) > 1 {
			return "@\u200b" + s[1:]
		}
		return s
	})
}
