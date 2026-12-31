package logwatch

import (
	"regexp"
	"slices"
)

// known is an error the homelab can name. Each one solved for someone is added here, with a line of the real log in
// logwatch_test.go: that is how the next one is quicker.
type known struct {
	id    string
	re    *regexp.Regexp
	title string // a few words: what happened, not what the log called it
	fix   *Fix
	// tell: an alert, and a number on Home, when it keeps coming back. The rest show on the app's page only.
	tell bool
}

// settles are the known ones that put themselves right: a site that asked for a pause is asked again later, and Best
// versions sends another copy. Nobody has anything to do, so they stand on the app's own page and mark nothing else (the
// owner, Dec 28, 2026). When no search site answers at all, or a request stays stuck, Home says so by itself.
var settles = []string{"torbox-refused", "search-rest", "too-many"}

// list is looked through in order: the cause comes before what it led to.
var list = []known{
	{"cloudflare-token", regexp.MustCompile(`(?i)\b9109\b.*invalid access token|cloudflare.*(?:\b10000\b|authentication error|invalid api token|invalid access token)`), "Cloudflare refused the token", &Fix{"Open Settings", "setting:CLOUDFLARE_API_TOKEN"}, true},
	{"certificate-renewal", regexp.MustCompile(`(?i)certbot renew|failed to renew certificate|renewing .*certificate.*failed`), "Certificate not renewed", &Fix{"Renew", "renew"}, true},
	{"vpn-login", regexp.MustCompile(`AUTH_FAILED|(?i)wireguard private key is not valid|private key is not set`), "The VPN refused the key", &Fix{"Open Settings", "setting:PROTONVPN_WIREGUARD_PRIVATE_KEY"}, true},
	{"disk-full", regexp.MustCompile(`(?i)no space left on device|\bENOSPC\b|database or disk is full`), "The disk is full", &Fix{"Open Storage", "page:Storage"}, true},
	{"database-password", regexp.MustCompile(`(?i)password authentication failed for user|access denied for user '`), "Its database refused the password", nil, true},
	{"database-away", regexp.MustCompile(`(?i)(?:ECONNREFUSED|connection refused|could not connect).*(?:5432|3306|6379|postgres|mariadb|mysql|redis|valkey)|(?:5432|3306|6379|postgres|mariadb|mysql|redis|valkey).*(?:ECONNREFUSED|connection refused)`), "Can't reach its database", &Fix{"Restart", "restart"}, true},
	{"database-broken", regexp.MustCompile(`(?i)database disk image is malformed|SQLITE_CORRUPT|file is not a database`), "Its database is damaged", &Fix{"Open Backups", "backups"}, true},
	{"database-busy", regexp.MustCompile(`(?i)database (?:table )?is locked|SQLITE_BUSY`), "Its database is busy", &Fix{"Restart", "restart"}, false},
	{"memory", regexp.MustCompile(`(?i)heap out of memory|out of memory|cannot allocate memory|\bOOMKilled\b`), "Ran out of memory", &Fix{"Restart", "restart"}, true},
	{"permission", regexp.MustCompile(`\bEACCES\b|(?i)permission denied|UnauthorizedAccessException`), "Not allowed to open a file", nil, false},
	{"names", regexp.MustCompile(`\bEAI_AGAIN\b|\bENOTFOUND\b|(?i)temporary failure in name resolution|name or service not known|no such host`), "Can't look up an address", &Fix{"Open AdGuard Home", "app:adguard-home"}, false},
	{"app-key", regexp.MustCompile(`(?i)invalid api ?key|api ?key (?:is )?(?:invalid|incorrect|wrong)|HTTP request failed: \[?401`), "Another app refused its key", &Fix{"Connect apps", "connect"}, true},
	// Immich tries these again every night, so each comes back until its file is put right (the owner's Mac, Dec 24, 2026).
	{"photo-missing", regexp.MustCompile(`Input file is missing: `), "A photo or video is missing", nil, false},
	{"photo-damaged", regexp.MustCompile(`(?i)VipsJpeg: |premature end of JPEG`), "A photo is damaged", nil, false},
	{"video-thumbnail", regexp.MustCompile(`\(AssetGenerateThumbnails\): .*\bffmpeg exited`), "A video has no thumbnail", nil, false},
	// Both put themselves right (Best versions, internal/wiring/best.go; the owner's Mac, Dec 26, 2026).
	{"torbox-refused", regexp.MustCompile(`(?i)failed to submit torrent to debrid|Couldn't add release .* to download queue`), "A copy wasn't taken; another is tried", nil, false},
	{"search-rest", regexp.MustCompile(`(?i)API Request Limit reached for `), "A search site needs a rest", nil, false},
	{"too-many", regexp.MustCompile(`(?i)too ?many ?requests|\bstatus(?: code)?:? 429\b|\bHTTP/?[\d.]* 429\b|rate limit (?:exceeded|reached)`), "A site asked it to slow down", nil, false},
}

func find(line string) *known {
	for i := range list {
		if list[i].re.MatchString(line) {
			return &list[i]
		}
	}
	return nil
}

// harmless are errors that mean nothing is wrong and that nothing here can stop: no problem is made of them. Each says why,
// and names as little as it can, so the same words about something real still count.
var harmless = []*regexp.Regexp{
	// The first line ffmpeg writes whatever comes next, which Immich logs as an error. What went wrong has a line of its own.
	regexp.MustCompile(`\bffmpeg version \S+ Copyright\b`),
	// Decypharr looks through every app's queue for stuck downloads as Sonarr's and Radarr's (/api/v3); Lidarr's is /api/v1,
	// so it answers 404 every 10 seconds, and Decypharr has no setting to leave it out. The albums still arrive.
	regexp.MustCompile(`Failed to clean up arr queue.*\b404\b.*\barr="?(?i:music|lidarr)\b`),
	// It looks through them while Sonarr and Radarr rest too, and nobody is there to answer. It changes nothing by it, and
	// asks again. One that is up and says no is still a problem (the owner's Mac, Dec 2026).
	regexp.MustCompile(`(?:Failed to clean up arr queue|Arr index reconciliation failed).*(?:no such host|connection refused|server misbehaving)`),
}

func isHarmless(line string) bool {
	return slices.ContainsFunc(harmless, func(re *regexp.Regexp) bool { return re.MatchString(line) })
}

// Tell reports whether a known problem that keeps coming back is worth an alert.
func Tell(id string) bool {
	for _, k := range list {
		if k.id == id {
			return k.tell
		}
	}
	return false
}
