package derive

import (
	"regexp"
	"strings"
)

// Reminder is the reminder text of a keyword: the text in parentheses that
// explains the keyword after it, "Elusive. (The first time this creature is
// attacked each turn, no damage is dealt.)". Reprints add or drop reminder
// text, so a change check ignores it. Other text in parentheses is rules
// text, and the check keeps it.
type Reminder struct {
	// Name names the keyword for people.
	Name string
	// Keyword matches the keyword sentence before the parentheses. A group
	// in it is the keyword's number. Without a group the number is 1.
	Keyword string
	// Text matches the text in the parentheses. N stands for the number,
	// which must be the keyword's number.
	Text string
	// NoNumber is true for reminder text without a number to check.
	NoNumber bool
}

// Reminders are the reminder texts that the printed cards have. They come
// from the parentheses that differ between the printings of one card, and
// from the parentheses after a keyword in the card texts.
var Reminders = []Reminder{
	// "Elusive." and "gains elusive."
	{
		Name:     "elusive",
		Keyword:  `elusive\.`,
		Text:     `The first time this creature is attacked each turn, no damage is dealt\.`,
		NoNumber: true,
	},
	// Some printings name the keyword in the reminder: "a creature with skirmish".
	{
		Name:     "skirmish",
		Keyword:  `skirmish\.`,
		Text:     `When you use (?:this creature|a creature with skirmish) to fight, it is dealt no damage in return\.`,
		NoNumber: true,
	},
	{
		Name:     "taunt",
		Keyword:  `taunt\.`,
		Text:     `This creature’s neighbors cannot be attacked unless they have taunt\.`,
		NoNumber: true,
	},
	{
		Name:     "deploy",
		Keyword:  `deploy\.`,
		Text:     `This creature can enter play anywhere in your battleline\.`,
		NoNumber: true,
	},
	{
		Name:     "alpha",
		Keyword:  `alpha\.`,
		Text:     `You can only play this card before doing anything else this step\.`,
		NoNumber: true,
	},
	{
		Name:     "omega",
		Keyword:  `omega\.`,
		Text:     `After you play this card, end this step\.`,
		NoNumber: true,
	},
	// Master Vault has the straight and the curly apostrophe.
	{
		Name:     "treachery",
		Keyword:  `treachery\.`,
		Text:     `This card enters play under your opponent['’]s control\.`,
		NoNumber: true,
	},
	{
		Name:     "poison",
		Keyword:  `poison\.`,
		Text:     `Any damage dealt by this creature’s power during a fight destroys the damaged creature\.`,
		NoNumber: true,
	},
	{
		Name:     "versatile",
		Keyword:  `versatile\.`,
		Text:     `This card may be used as if it belonged to the active house\.`,
		NoNumber: true,
	},
	{
		Name:     "invulnerable",
		Keyword:  `invulnerable\.`,
		Text:     `It cannot be destroyed or dealt damage\.`,
		NoNumber: true,
	},
	// "Graft an action card … onto Infomancer."
	{
		Name:     "graft",
		Keyword:  `graft [^.(]*\.`,
		Text:     `Place it faceup under this card\.`,
		NoNumber: true,
	},
	{
		Name:    "assault",
		Keyword: `assault (\d+)\.`,
		Text:    `Before this creature attacks, deal N damage to the attacked enemy\.`,
	},
	{
		Name:    "hazardous",
		Keyword: `hazardous (\d+)\.`,
		Text:    `Before this creature is attacked, deal N damage to the attacking enemy\.`,
	},
	// One printing has no period at the end of the reminder.
	{
		Name:    "splash-attack",
		Keyword: `splash-attack (\d+)\.`,
		Text:    `When this creature attacks, also deal N damage to each of the attacked creature’s neighbors\.?`,
	},
	// "Capture 2 Æmber." and "A friendly creature captures 1 Æmber for each
	// friendly Shard." The reminder names the creature that captures.
	{
		Name:    "capture",
		Keyword: `captures? (\d+) Æmber[^.(]*\.`,
		Text:    `Move N Æmber from your opponent’s pool to (?:this|that|a friendly|any friendly|and friendly) creature\.?`,
	},
	{
		Name:     "capture all",
		Keyword:  `capture all of it\.`,
		Text:     `Move all Æmber from your opponent’s pool to this creature\.`,
		NoNumber: true,
	},
	{
		Name:     "capture all but",
		Keyword:  `capture all but \d+ of it\.`,
		Text:     `Move each Æmber from your opponent’s pool to this creature\.`,
		NoNumber: true,
	},
	{
		Name:    "steal",
		Keyword: `steal (\d+) Æmber[^.(]*\.`,
		Text:    `Move N Æmber from your opponent’s pool to your pool\.`,
	},
	// "Exalt Eruption 3 times." A creature that is exalted once has no
	// number: the reminder is "Place 1 Æmber …".
	{
		Name:    "exalt",
		Keyword: `exalt [^.(]*?(?:(\d+) times)?\.`,
		Text:    `Place N Æmber from the common supply on (?:this|that) creature\.`,
	},
}

// reminderRes are the compiled Reminders: the keyword sentence, white
// space, and the reminder in parentheses. The groups are the keyword
// sentence, the keyword's number, and the reminder's number.
var reminderRes = compileReminders(Reminders)

func compileReminders(rs []Reminder) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(rs))
	for i, r := range rs {
		kw := r.Keyword
		if r.NoNumber {
			kw = `(?:` + kw + `)()`
		}
		text := strings.Replace(r.Text, "N", `(\d+)`, 1)
		if r.NoNumber {
			text += `()`
		}
		out[i] = regexp.MustCompile(`(?i)(\b` + kw + `)\s*\(` + text + `\)`)
	}
	return out
}

// StripReminders returns the text without the keyword reminder texts of
// Reminders. A reminder with a number is removed only if its number is the
// keyword's number. Other text in parentheses stays.
func StripReminders(text string) string {
	for _, re := range reminderRes {
		text = re.ReplaceAllStringFunc(text, func(m string) string {
			g := re.FindStringSubmatch(m)
			kwN, remN := g[2], g[3]
			if kwN == "" {
				kwN = "1"
			}
			if remN != "" && remN != kwN {
				return m
			}
			return g[1]
		})
	}
	return text
}
