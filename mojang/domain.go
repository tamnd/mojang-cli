package mojang

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes mojang as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/mojang-cli/mojang"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// mojang:// URIs by routing to the operations Register installs. The same
// Domain also builds the standalone mojang binary (see cli.NewApp), so the
// binary and a host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the mojang driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "mojang",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "mojang",
			Short:  "A command line for Mojang API — look up Minecraft player profiles.",
			Long: `A command line for Mojang API — look up Minecraft player profiles.

mojang reads public Mojang API data over plain HTTPS, shapes it into
clean records, and prints output that pipes into the rest of your tools. No API
key, nothing to run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/mojang-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// profile: full player profile (UUID + skin URL), two API calls.
	kit.Handle(app, kit.OpMeta{Name: "profile", Group: "read", Single: true,
		Summary: "Fetch a player's full profile (UUID and skin URL)", URIType: "profile", Resolver: true,
		Args: []kit.Arg{{Name: "username", Help: "Minecraft username (e.g. Notch)"}}}, getProfile)

	// uuid: player UUID only, single API call.
	kit.Handle(app, kit.OpMeta{Name: "uuid", Group: "read", Single: true,
		Summary: "Get the UUID for a Minecraft username (single API call)", URIType: "profile",
		Args: []kit.Arg{{Name: "username", Help: "Minecraft username (e.g. Notch)"}}}, getUUID)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type profileIn struct {
	Username string  `kit:"arg" help:"Minecraft username (e.g. Notch)"`
	Client   *Client `kit:"inject"`
}

// --- handlers ---

func getProfile(ctx context.Context, in profileIn, emit func(*Profile) error) error {
	p, err := in.Client.GetProfile(ctx, in.Username)
	if err != nil {
		return mapErr(err)
	}
	return emit(p)
}

func getUUID(ctx context.Context, in profileIn, emit func(*Profile) error) error {
	p, err := in.Client.GetUUID(ctx, in.Username)
	if err != nil {
		return mapErr(err)
	}
	return emit(p)
}

// --- Resolver: URI string functions, pure and network-free ---

// Classify turns any accepted input (a Minecraft username or UUID) into the
// canonical (type, id) pair, so `ant resolve` and `ant url` touch no network.
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", "", errs.Usage("empty mojang reference")
	}
	// A UUID goes straight through; anything else is treated as a username.
	if isUUID(input) {
		// Normalise: strip dashes, lowercase.
		id = strings.ToLower(strings.ReplaceAll(input, "-", ""))
	} else {
		id = input
	}
	return "profile", id, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "profile" {
		return "", errs.Usage("mojang has no resource type %q", uriType)
	}
	if isUUID(id) {
		return SessionURL + "/session/minecraft/profile/" + id, nil
	}
	return BaseURL + "/users/profiles/minecraft/" + id, nil
}

// mapErr converts a library error into the kit error kind that carries the
// right exit code.
func mapErr(err error) error {
	return err
}
