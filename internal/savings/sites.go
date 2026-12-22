package savings

import "strings"

// sites is each paid service's website, by the service as docs/Savings.md
// names it (its plan and any note in brackets left off), for its logo on
// Subscriptions: only this name goes to the logo service, never anything of
// the household's.
var sites = map[string]string{
	"ChatGPT Plus": "openai.com",
	"Nintendo Switch Online + Expansion Pack": "nintendo.com",
	"Notion Plus":                  "notion.so",
	"Obsidian Sync":                "obsidian.md",
	"Rocket Money Premium":         "rocketmoney.com",
	"1Password Families":           "1password.com",
	"Adobe Acrobat Pro":            "adobe.com",
	"AnyList Complete":             "anylist.com",
	"Apple TV":                     "apple.com",
	"Audible Premium Plus":         "audible.com",
	"Backblaze Personal Backup":    "backblaze.com",
	"Cloudflare Pro":               "cloudflare.com",
	"DC Universe Infinite":         "dcuniverseinfinite.com",
	"Disney+ Premium":              "disneyplus.com",
	"Dropbox Plus":                 "dropbox.com",
	"Evernote Advanced":            "evernote.com",
	"Feedly Pro":                   "feedly.com",
	"Ghostfolio Premium":           "ghostfol.io",
	"Google Home Premium Standard": "home.google.com",
	"HBO Max Standard":             "hbomax.com",
	"Homey Premium":                "homey.app",
	"Hulu":                         "hulu.com",
	"Kindle Unlimited":             "amazon.com",
	"Marvel Unlimited":             "marvel.com",
	"Monarch Money Core":           "monarchmoney.com",
	"Netflix Standard":             "netflix.com",
	"NextDNS Pro":                  "nextdns.io",
	"Papertrail":                   "papertrail.com",
	"Paramount+ Premium":           "paramountplus.com",
	"Peacock Premium Plus":         "peacocktv.com",
	"Plan to Eat":                  "plantoeat.com",
	"Plex Pass":                    "plex.tv",
	"Pocket Casts Plus":            "pocketcasts.com",
	"Pushbullet Pro":               "pushbullet.com",
	"Raindrop.io Pro":              "raindrop.io",
	"Spotify Premium Family":       "spotify.com",
	"Todoist Pro":                  "todoist.com",
	"Trakt VIP":                    "trakt.tv",
	"UptimeRobot Solo":             "uptimerobot.com",
	"WeTransfer Starter":           "wetransfer.com",
	"YNAB":                         "ynab.com",
	"changedetection.io":           "changedetection.io",
	"iCloud+ 2 TB":                 "icloud.com",
	"ngrok Hobbyist":               "ngrok.com",
}

// Service is a row's service without its note in brackets: "Hulu (No Ads)" is Hulu.
func Service(replaces string) string {
	if i := strings.Index(replaces, " ("); i > 0 && strings.HasSuffix(replaces, ")") {
		return replaces[:i]
	}
	return replaces
}

// Site is the website of the service a row replaces ("Hulu (No Ads)": hulu.com), "" for one not known.
func Site(replaces string) string { return sites[Service(replaces)] }
