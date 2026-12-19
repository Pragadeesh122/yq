package yqlib

type CsvPreferences struct {
	Separator    rune
	AutoParse    bool
	StrictQuotes bool
}

func NewDefaultCsvPreferences() CsvPreferences {
	return CsvPreferences{
		Separator: ',',
		AutoParse: true,
		// lenient by default: bare quotes in non-quoted fields are accepted
		StrictQuotes: false,
	}
}

func NewDefaultTsvPreferences() CsvPreferences {
	return CsvPreferences{
		Separator: '\t',
		AutoParse: true,
		// lenient by default: bare quotes in non-quoted fields are accepted
		StrictQuotes: false,
	}
}

var ConfiguredCsvPreferences = NewDefaultCsvPreferences()
var ConfiguredTsvPreferences = NewDefaultTsvPreferences()
