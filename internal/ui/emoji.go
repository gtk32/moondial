package ui

import (
	"strings"
	"unicode"

	"charm.land/huh/v2"
)

type emojiEntry struct {
	emoji    string
	label    string
	keywords []string
}

// emojiCatalog provides a curated, English-only set of everyday calendar emojis
// searchable via huh/v2's built-in "/" filter and Quick-Add :shortcodes:.
var emojiCatalog = []emojiEntry{
	{emoji: "☕", label: "Coffee / Break", keywords: []string{"coffee", "cafe", "espresso", "latte", "tea", "break"}},
	{emoji: "🍽️", label: "Dinner / Meal", keywords: []string{"dinner", "lunch", "breakfast", "brunch", "restaurant", "meal", "food"}},
	{emoji: "🍕", label: "Pizza", keywords: []string{"pizza"}},
	{emoji: "🍺", label: "Drinks / Pub", keywords: []string{"drinks", "beer", "pub", "bar", "happyhour"}},
	{emoji: "🏋️", label: "Gym / Workout / Sport", keywords: []string{"gym", "workout", "sport", "sports", "fitness", "exercise", "training", "lift"}},
	{emoji: "🏃", label: "Run / Jog", keywords: []string{"run", "running", "jog", "marathon"}},
	{emoji: "🚴", label: "Cycling / Bike", keywords: []string{"cycle", "cycling", "bike", "biking"}},
	{emoji: "🏊", label: "Swimming", keywords: []string{"swim", "swimming", "pool"}},
	{emoji: "🧘", label: "Yoga / Wellness", keywords: []string{"yoga", "meditation", "wellness", "stretch"}},
	{emoji: "🩺", label: "Doctor / Medical", keywords: []string{"doctor", "medical", "clinic", "hospital", "checkup", "health", "physio"}},
	{emoji: "🦷", label: "Dentist", keywords: []string{"dentist", "dental", "orthodontist"}},
	{emoji: "💊", label: "Pharmacy / Medicine", keywords: []string{"pharmacy", "medicine", "prescription", "vaccine"}},
	{emoji: "💼", label: "Work / Meeting", keywords: []string{"meeting", "work", "office", "standup", "review", "interview", "client", "sync"}},
	{emoji: "💻", label: "Coding / Dev", keywords: []string{"code", "coding", "dev", "deploy", "release", "sprint", "demo", "hackathon", "focus"}},
	{emoji: "📞", label: "Call / Video", keywords: []string{"call", "phone", "zoom", "teams", "jitsi", "video"}},
	{emoji: "✈️", label: "Flight / Airport", keywords: []string{"flight", "airport", "fly", "flying", "plane"}},
	{emoji: "🚆", label: "Train / Commute", keywords: []string{"train", "rail", "commute"}},
	{emoji: "🚗", label: "Car / Drive", keywords: []string{"car", "drive", "driving", "garage", "mechanic", "roadtrip"}},
	{emoji: "🏨", label: "Hotel / Travel", keywords: []string{"hotel", "trip", "travel", "stay"}},
	{emoji: "🏖️", label: "Vacation / Holiday", keywords: []string{"vacation", "holiday", "beach", "pto", "leave"}},
	{emoji: "🎂", label: "Birthday", keywords: []string{"birthday", "bday", "cake"}},
	{emoji: "🎉", label: "Party / Celebration", keywords: []string{"party", "celebration", "anniversary", "wedding"}},
	{emoji: "🎵", label: "Concert / Music", keywords: []string{"concert", "music", "gig", "festival", "band", "rehearsal"}},
	{emoji: "🎬", label: "Movie / Cinema", keywords: []string{"movie", "cinema", "film", "theater", "theatre", "show"}},
	{emoji: "🎮", label: "Gaming", keywords: []string{"game", "gaming"}},
	{emoji: "📚", label: "Study / Reading", keywords: []string{"study", "class", "lecture", "exam", "course", "workshop", "book", "read", "library"}},
	{emoji: "🛒", label: "Shopping / Groceries", keywords: []string{"shopping", "groceries", "grocery", "market", "errands", "store"}},
	{emoji: "🏠", label: "Home / Maintenance", keywords: []string{"home", "house", "chores", "cleaning", "maintenance", "plumber", "repair"}},
	{emoji: "👨‍👩‍👧", label: "Family", keywords: []string{"family", "parents", "kids", "mom", "dad"}},
	{emoji: "❤️", label: "Date", keywords: []string{"date", "valentine"}},
	{emoji: "🐾", label: "Pet / Vet", keywords: []string{"vet", "dog", "cat", "pet"}},
	{emoji: "💇", label: "Haircut / Salon", keywords: []string{"haircut", "barber", "salon"}},
	{emoji: "💰", label: "Finance / Bills", keywords: []string{"bill", "bills", "rent", "tax", "taxes", "bank", "invoice", "budget"}},
	{emoji: "📦", label: "Package / Delivery", keywords: []string{"package", "parcel", "delivery", "pickup", "shipping"}},
	{emoji: "⏰", label: "Deadline / Reminder", keywords: []string{"deadline", "due", "reminder", "urgent"}},
	{emoji: "🚀", label: "Launch / Kickoff", keywords: []string{"launch", "kickoff", "milestone"}},
	{emoji: "🎄", label: "Christmas / Festive", keywords: []string{"christmas", "xmas", "festive"}},
	{emoji: "⭐", label: "Important / Star", keywords: []string{"important", "star", "highlight", "special"}},
}

var emojiByKeyword = buildEmojiKeywordIndex()

func buildEmojiKeywordIndex() map[string]emojiEntry {
	idx := make(map[string]emojiEntry, len(emojiCatalog)*4)
	for _, entry := range emojiCatalog {
		for _, kw := range entry.keywords {
			if _, exists := idx[kw]; !exists {
				idx[kw] = entry
			}
		}
	}
	return idx
}

// SuggestEmoji returns the first catalog emoji matching a whole word in title.
func SuggestEmoji(title string) (emojiEntry, bool) {
	for _, word := range splitWordsLower(title) {
		if entry, ok := emojiByKeyword[word]; ok {
			return entry, true
		}
	}
	return emojiEntry{}, false
}

// LookupEmojiShortcode resolves a single English keyword (without colons) to its emoji.
func LookupEmojiShortcode(code string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(code))
	if entry, ok := emojiByKeyword[key]; ok {
		return entry.emoji, true
	}
	return "", false
}

// ExpandEmojiShortcodes replaces known :keyword: tokens (e.g. ":coffee:")
// in text with their corresponding emoji, leaving unknown tokens untouched.
func ExpandEmojiShortcodes(text string) string {
	tokens := strings.Fields(text)
	if len(tokens) == 0 {
		return text
	}

	changed := false
	for i, tok := range tokens {
		if len(tok) < 3 || !strings.HasPrefix(tok, ":") || !strings.HasSuffix(tok, ":") {
			continue
		}
		if emoji, ok := LookupEmojiShortcode(tok[1 : len(tok)-1]); ok {
			tokens[i] = emoji
			changed = true
		}
	}
	if !changed {
		return text
	}
	return strings.Join(tokens, " ")
}

// StripLeadingEmoji splits a leading known catalog emoji from title so editing
// an event never produces duplicate emojis.
func StripLeadingEmoji(title string) (string, string) {
	trimmed := strings.TrimSpace(title)
	for _, entry := range emojiCatalog {
		if strings.HasPrefix(trimmed, entry.emoji) {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, entry.emoji))
			if rest != "" {
				return entry.emoji, rest
			}
		}
	}
	return "", trimmed
}

// ApplyEmoji prefixes title with emoji cleanly, avoiding duplicate prefixes.
func ApplyEmoji(emoji, title string) string {
	clean := strings.TrimSpace(title)
	e := strings.TrimSpace(emoji)
	if e == "" {
		return clean
	}
	if strings.HasPrefix(clean, e) {
		return clean
	}
	return e + " " + clean
}

// BuildEmojiSelectOptions builds the huh/v2 Select options list for the event
// form, placing "None" first and any title-based suggestion right underneath.
func BuildEmojiSelectOptions(title string) []huh.Option[string] {
	opts := make([]huh.Option[string], 0, len(emojiCatalog)+2)
	opts = append(opts, huh.NewOption("None", ""))

	suggested, hasSuggestion := SuggestEmoji(title)
	if hasSuggestion {
		opts = append(opts, huh.NewOption("Suggested: "+suggested.emoji+" "+suggested.label, suggested.emoji))
	}

	for _, entry := range emojiCatalog {
		if hasSuggestion && entry.emoji == suggested.emoji {
			continue
		}
		opts = append(opts, huh.NewOption(entry.emoji+" "+entry.label, entry.emoji))
	}
	return opts
}

func splitWordsLower(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
