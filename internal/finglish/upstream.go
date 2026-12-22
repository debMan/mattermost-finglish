package finglish

import (
	_ "embed"
	"strings"
)

// Source and license: upstream/NOTICE.md and upstream/LICENSE.txt.
//
//go:embed upstream/f2p-dict.txt
var upstreamDictionaryText string

var upstreamWords = parseUpstreamDictionary(upstreamDictionaryText)

func parseUpstreamDictionary(text string) map[string]string {
	dict := make(map[string]string)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		key, value, found := strings.Cut(line, " ")
		if found && key != "" && strings.TrimSpace(value) != "" {
			dict[strings.ToLower(key)] = strings.TrimSpace(value)
		}
	}
	return dict
}

// Leave common English words alone unless the local dictionary deliberately
// opts in to the spelling. The imported data itself remains unmodified.
var upstreamEnglish = map[string]bool{
	"check": true, "good": true, "hi": true, "like": true, "new": true,
	"on": true, "open": true, "send": true, "up": true, "you": true,
}

func lookupWord(key string) (string, bool) {
	if word, ok := words[key]; ok {
		return word, true
	}
	if upstreamEnglish[key] {
		return "", false
	}
	word, ok := upstreamWords[key]
	return word, ok
}
