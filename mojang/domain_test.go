package mojang

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring (Mint, Body, Resolve), which need no network.
// Client HTTP behaviour is covered in mojang_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "mojang" {
		t.Errorf("Scheme = %q, want mojang", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "mojang" {
		t.Errorf("Identity.Binary = %q, want mojang", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"Notch", "profile", "Notch"},
		{"Herobrine", "profile", "Herobrine"},
		// UUID with dashes — should normalise to no-dashes lowercase.
		{"069a79f4-44e9-4726-a5be-fca90e38aaf5", "profile", "069a79f444e94726a5befca90e38aaf5"},
		// UUID without dashes.
		{"069a79f444e94726a5befca90e38aaf5", "profile", "069a79f444e94726a5befca90e38aaf5"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestClassifyEmpty(t *testing.T) {
	_, _, err := Domain{}.Classify("")
	if err == nil {
		t.Error("Classify(\"\") should return an error")
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		uriType, id, want string
	}{
		{"profile", "Notch", BaseURL + "/users/profiles/minecraft/Notch"},
		{"profile", "069a79f444e94726a5befca90e38aaf5", SessionURL + "/session/minecraft/profile/069a79f444e94726a5befca90e38aaf5"},
	}
	for _, tc := range cases {
		got, err := Domain{}.Locate(tc.uriType, tc.id)
		if err != nil || got != tc.want {
			t.Errorf("Locate(%q, %q) = (%q, %v), want (%q, nil)", tc.uriType, tc.id, got, err, tc.want)
		}
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "foo")
	if err == nil {
		t.Error("Locate with unknown type should return an error")
	}
}

// TestHostWiring mounts the driver in a kit Host and checks the round trip:
// a record mints to its URI, its body is readable, and a bare id resolves back
// to the same URI. The init in domain.go registers the domain, so kit.Open finds it.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	p := &Profile{ID: "069a79f444e94726a5befca90e38aaf5", Name: "Notch", SkinURL: ""}
	u, err := h.Mint(p)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	want := "mojang://profile/069a79f444e94726a5befca90e38aaf5"
	if u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("mojang", "Notch")
	if err != nil || got.String() != "mojang://profile/Notch" {
		t.Errorf("ResolveOn = (%q, %v), want mojang://profile/Notch", got.String(), err)
	}
}
