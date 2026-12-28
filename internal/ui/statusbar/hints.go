package statusbar

// ContentHints are shown while a content viewer is open.
func ContentHints() []Hint {
	return []Hint{
		{Key: "esc/h/←", Action: "back to list"},
		{Key: "j/k", Action: "scroll"},
		{Key: "y", Action: "copy all"},
		{Key: "q", Action: "quit"},
	}
}

// ListHints are shown in list mode; extra hints follow "info".
func ListHints(extra ...Hint) []Hint {
	hints := []Hint{{Key: "tab", Action: "switch tab"}, {Key: "i", Action: "info"}}
	hints = append(hints, extra...)
	return append(hints,
		Hint{Key: "n", Action: "create"},
		Hint{Key: "c", Action: "consumers"},
		Hint{Key: "d", Action: "delete"},
		Hint{Key: "r", Action: "refresh"},
		Hint{Key: "s", Action: "server"},
		Hint{Key: "q", Action: "quit"},
	)
}

// SubjectHints are shown in list mode; extra hints follow "info".
func SubjectHints(extra ...Hint) []Hint {
	hints := []Hint{{Key: "tab", Action: "switch tab"}}
	hints = append(hints, extra...)
	return append(hints,
		Hint{Key: "n", Action: "create"},
		Hint{Key: "d", Action: "delete"},
		Hint{Key: "r", Action: "refresh"},
		Hint{Key: "s", Action: "server"},
		Hint{Key: "q", Action: "quit"},
	)
}
