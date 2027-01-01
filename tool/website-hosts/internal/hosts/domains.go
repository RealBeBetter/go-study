// Package hosts resolves domain names to IP addresses via DNS-over-HTTPS
// (bypassing polluted local DNS) and renders/updates hosts files.
package hosts

// DefaultDomains are the GitHub-related domains resolved when the user does
// not specify any.
var DefaultDomains = []string{
	"github.com",
	"api.github.com",
	"gist.github.com",
	"assets-cdn.github.com",
	"raw.githubusercontent.com",
	"gist.githubusercontent.com",
	"cloud.githubusercontent.com",
	"camo.githubusercontent.com",
	"avatars.githubusercontent.com",
	"avatars0.githubusercontent.com",
	"avatars1.githubusercontent.com",
	"avatars2.githubusercontent.com",
	"avatars3.githubusercontent.com",
	"avatars4.githubusercontent.com",
	"avatars5.githubusercontent.com",
	"avatars6.githubusercontent.com",
	"avatars7.githubusercontent.com",
	"avatars8.githubusercontent.com",
	"github.githubassets.com",
	"objects.githubusercontent.com",
	"media.githubusercontent.com",
}
