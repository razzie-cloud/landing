package locale

import (
	_ "embed"
	"encoding/json"

	"golang.org/x/text/language"
)

// Language's zero value uses the English source copy.
type Language string

const (
	English   Language = ""
	Hungarian Language = "hu"
)

var matcher = language.NewMatcher([]language.Tag{language.English, language.Hungarian})

//go:embed hu.json
var hungarianJSON []byte

var hungarian = func() map[string]string {
	var catalog map[string]string
	if err := json.Unmarshal(hungarianJSON, &catalog); err != nil {
		panic(err)
	}
	return catalog
}()

func Select(accept string) Language {
	if _, index := language.MatchStrings(matcher, accept); index == 1 {
		return Hungarian
	}
	return English
}

func (l Language) Tag() string {
	if l == Hungarian {
		return "hu"
	}
	return "en"
}

func (l Language) T(source string) string {
	if l == Hungarian {
		if translation := hungarian[source]; translation != "" {
			return translation
		}
	}
	return source
}
