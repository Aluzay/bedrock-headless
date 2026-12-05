package main

import "testing"

func TestAnswerForNarratedButtons(t *testing.T) {
	for line, want := range map[string]string{
		"Continue : Button :  2 of 3 : ":                              "Continue",
		"Trust and Join : Button :  1 of 2 : ":                        "Trust and Join",
		"Don't Trust : Button :  2 of 2 : ":                           "Trust and Join",
		"Proceed : Button :  1 of 2 : ":                               "Proceed",
		"Download Everything And Join - 19.5MB : Button :  3 of 4 : ": "Download Everything",
		"Cancel : Button :  1 of 1 : ":                                "",
		"Leave : Button :  4 of 4 : ":                                 "",
		"Trust this server?":                                          "",
	} {
		if got := answerFor(buttonLabel(line)); got != want {
			t.Errorf("%q: got %q, want %q", line, got, want)
		}
	}
}
