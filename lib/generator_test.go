package lib

import (
	"encoding/json"
	"net"
	"strings"
	"testing"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

func testPeerAndServer(t *testing.T) (Peer, Server) {
	t.Helper()
	privKey, err := wgtypes.GeneratePrivateKey()
	if err != nil {
		t.Fatalf("failed to generate private key: %v", err)
	}
	peerPrivKey, err := wgtypes.GeneratePrivateKey()
	if err != nil {
		t.Fatalf("failed to generate peer private key: %v", err)
	}
	psk, err := wgtypes.GenerateKey()
	if err != nil {
		t.Fatalf("failed to generate preshared key: %v", err)
	}

	server := Server{
		ExternalHostname: "vpn.example.com",
		ListenPort:       51820,
		Domain:           "dsnet",
		InterfaceName:    "dsnet",
		Network: JSONIPNet{
			IPNet: net.IPNet{
				IP:   net.IP{10, 0, 0, 0},
				Mask: net.IPMask{255, 255, 252, 0},
			},
		},
		Network6: JSONIPNet{
			IPNet: net.IPNet{
				IP:   net.IP{0xfd, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
				Mask: net.IPMask{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0, 0, 0, 0, 0},
			},
		},
		IP:                  net.IP{10, 0, 0, 1},
		IP6:                 net.IP{0xfd, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1},
		DNS:                 net.IP{10, 0, 0, 1},
		PrivateKey:          JSONKey{Key: privKey},
		Networks:            []JSONIPNet{},
		PersistentKeepalive: 25,
	}

	peer := Peer{
		Hostname:            "test-peer",
		Owner:               "alice",
		Description:         "Test peer",
		IP:                  net.IP{10, 0, 0, 2},
		IP6:                 net.IP{0xfd, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2},
		PublicKey:           JSONKey{Key: peerPrivKey.PublicKey()},
		PrivateKey:          JSONKey{Key: peerPrivKey},
		PresharedKey:        JSONKey{Key: psk},
		Networks:            []JSONIPNet{},
		PersistentKeepalive: 25,
	}

	return peer, server
}

func TestGetWGPeerTemplateWGQuick(t *testing.T) {
	peer, server := testPeerAndServer(t)

	buf, err := GetWGPeerTemplate(peer, WGQuick, server)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()

	if !strings.Contains(output, "[Interface]") {
		t.Fatal("wg-quick config should contain [Interface]")
	}
	if !strings.Contains(output, "[Peer]") {
		t.Fatal("wg-quick config should contain [Peer]")
	}
	if !strings.Contains(output, peer.PrivateKey.Key.String()) {
		t.Fatal("config should contain peer private key")
	}
	if !strings.Contains(output, server.PrivateKey.Key.PublicKey().String()) {
		t.Fatal("config should contain server public key")
	}
	if !strings.Contains(output, peer.PresharedKey.Key.String()) {
		t.Fatal("config should contain preshared key")
	}
	if !strings.Contains(output, "vpn.example.com:51820") {
		t.Fatal("config should contain endpoint")
	}
	if !strings.Contains(output, "DNS=10.0.0.1") {
		t.Fatal("config should contain DNS")
	}
	if !strings.Contains(output, "Address=10.0.0.2/") {
		t.Fatal("config should contain peer IPv4 address")
	}
}

func TestGetWGPeerTemplateVyatta(t *testing.T) {
	peer, server := testPeerAndServer(t)

	buf, err := GetWGPeerTemplate(peer, Vyatta, server)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()

	if !strings.Contains(output, "configure") {
		t.Fatal("vyatta config should start with 'configure'")
	}
	if !strings.Contains(output, "set interfaces wireguard") {
		t.Fatal("vyatta config should contain wireguard interface setup")
	}
	if !strings.Contains(output, "commit; save") {
		t.Fatal("vyatta config should end with 'commit; save'")
	}
}

func TestGetWGPeerTemplateNixOS(t *testing.T) {
	peer, server := testPeerAndServer(t)

	buf, err := GetWGPeerTemplate(peer, NixOS, server)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()

	if !strings.Contains(output, "networking.wireguard.interfaces") {
		t.Fatal("NixOS config should contain networking.wireguard.interfaces")
	}
	if !strings.Contains(output, "privateKey") {
		t.Fatal("NixOS config should contain privateKey")
	}
	if !strings.Contains(output, "publicKey") {
		t.Fatal("NixOS config should contain publicKey")
	}

	// refresh must be set on the interface, not the peer: the per-peer
	// options fail evaluation when networking.wireguard.useNetworkd is on
	peersAt := strings.Index(output, "peers = [")
	refreshAt := strings.Index(output, "dynamicEndpointRefreshSeconds = 300;")
	if refreshAt == -1 || refreshAt > peersAt {
		t.Fatal("NixOS config should set dynamicEndpointRefreshSeconds at interface level")
	}
	if strings.Contains(output[peersAt:], "dynamicEndpointRefresh") {
		t.Fatal("NixOS config should not set dynamicEndpointRefresh options per peer")
	}
}

func TestGetWGPeerTemplateRouterOS(t *testing.T) {
	peer, server := testPeerAndServer(t)

	buf, err := GetWGPeerTemplate(peer, RouterOS, server)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()

	if !strings.Contains(output, "/interface wireguard") {
		t.Fatal("RouterOS config should contain /interface wireguard")
	}
	if !strings.Contains(output, "private-key=") {
		t.Fatal("RouterOS config should contain private-key")
	}
}

func TestGetWGPeerTemplateInvalidType(t *testing.T) {
	peer, server := testPeerAndServer(t)

	_, err := GetWGPeerTemplate(peer, PeerType(99), server)
	if err == nil {
		t.Fatal("expected error for invalid peer type")
	}
}

func TestAsciiPeerConfig(t *testing.T) {
	tests := []struct {
		name     string
		peerType string
		contains string
	}{
		{"wg-quick", "wg-quick", "[Interface]"},
		{"vyatta", "vyatta", "configure"},
		{"nixos", "nixos", "networking.wireguard"},
		{"routeros", "routeros", "/interface wireguard"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			peer, server := testPeerAndServer(t)
			buf, err := AsciiPeerConfig(peer, tt.peerType, server)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !strings.Contains(buf.String(), tt.contains) {
				t.Fatalf("%s output should contain %q", tt.name, tt.contains)
			}
		})
	}
}

func TestAsciiPeerConfigInvalid(t *testing.T) {
	peer, server := testPeerAndServer(t)

	_, err := AsciiPeerConfig(peer, "invalid", server)
	if err == nil {
		t.Fatal("expected error for invalid output type")
	}
}

func TestGetWGPeerTemplateEndpointPrecedence(t *testing.T) {
	t.Run("hostname", func(t *testing.T) {
		peer, server := testPeerAndServer(t)
		buf, err := GetWGPeerTemplate(peer, WGQuick, server)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(buf.String(), "vpn.example.com:51820") {
			t.Fatal("should use ExternalHostname when set")
		}
	})

	t.Run("ipv4_fallback", func(t *testing.T) {
		peer, server := testPeerAndServer(t)
		server.ExternalHostname = ""
		server.ExternalIP = net.IP{1, 2, 3, 4}
		buf, err := GetWGPeerTemplate(peer, WGQuick, server)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(buf.String(), "1.2.3.4:51820") {
			t.Fatal("should use ExternalIP when hostname is empty")
		}
	})

	t.Run("ipv6_fallback", func(t *testing.T) {
		peer, server := testPeerAndServer(t)
		server.ExternalHostname = ""
		server.ExternalIP = nil
		server.ExternalIP6 = net.ParseIP("2001:db8::1")
		buf, err := GetWGPeerTemplate(peer, WGQuick, server)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// NOTE: IPv6 endpoint is not bracket-wrapped in the source — to be fixed in modernization pass
		if !strings.Contains(buf.String(), "2001:db8::1:51820") {
			t.Fatal("should use ExternalIP6 as last resort")
		}
	})
}

func TestGetWGPeerTemplateNoEndpoint(t *testing.T) {
	peer, server := testPeerAndServer(t)
	server.ExternalHostname = ""
	server.ExternalIP = nil
	server.ExternalIP6 = nil

	_, err := GetWGPeerTemplate(peer, WGQuick, server)
	if err == nil {
		t.Fatal("expected error when no endpoint is available")
	}
}

func TestGetWGPeerTemplateIPv4Only(t *testing.T) {
	peer, server := testPeerAndServer(t)
	peer.IP6 = nil
	server.Network6 = JSONIPNet{}

	buf, err := GetWGPeerTemplate(peer, WGQuick, server)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "Address=10.0.0.2/") {
		t.Fatal("should contain IPv4 address")
	}
}

func TestGetWGPeerTemplateWithServerNetworks(t *testing.T) {
	peer, server := testPeerAndServer(t)
	_, extraNet, _ := net.ParseCIDR("192.168.1.0/24")
	server.Networks = []JSONIPNet{{IPNet: *extraNet}}

	buf, err := GetWGPeerTemplate(peer, WGQuick, server)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "192.168.1.0/24") {
		t.Fatal("should contain extra server network in AllowedIPs")
	}
}

func TestGetWGPeerTemplateNoDNS(t *testing.T) {
	peer, server := testPeerAndServer(t)
	server.DNS = nil

	buf, err := GetWGPeerTemplate(peer, WGQuick, server)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	output := buf.String()
	if strings.Contains(output, "DNS=") {
		t.Fatal("should not contain DNS line when DNS is nil")
	}
}

func TestClientMTU(t *testing.T) {
	tests := []struct {
		peerType string
		line     string
	}{
		{"wg-quick", "\nMTU=1280\n"},
		{"vyatta", "\nset interfaces wireguard wg0 mtu 1280\n"},
		{"nixos", "\n    mtu = 1280;\n"},
		{"routeros", "add name=wg0 mtu=1280 private-key="},
	}
	for _, tt := range tests {
		t.Run(tt.peerType, func(t *testing.T) {
			peer, server := testPeerAndServer(t)

			// unset by default: peers keep their own MTU
			buf, err := AsciiPeerConfig(peer, tt.peerType, server)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if strings.Contains(strings.ToLower(buf.String()), "mtu") {
				t.Fatalf("MTU should be omitted when ClientMTU is 0:\n%s", buf.String())
			}

			server.ClientMTU = 1280
			buf, err = AsciiPeerConfig(peer, tt.peerType, server)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !strings.Contains(buf.String(), tt.line) {
				t.Fatalf("expected %q in:\n%s", tt.line, buf.String())
			}
		})
	}
}

func TestAsciiPeerConfigJSON(t *testing.T) {
	peer, server := testPeerAndServer(t)
	buf, err := AsciiPeerConfig(peer, "json", server)
	if err != nil {
		t.Fatal(err)
	}
	var configs map[string]string
	if err := json.Unmarshal(buf.Bytes(), &configs); err != nil {
		t.Fatal(err)
	}
	if len(configs) != 4 {
		t.Errorf("got %d configs, want 4", len(configs))
	}
	// each the same as when asked for alone, so all with the same keys
	for _, peerType := range []string{"wg-quick", "vyatta", "nixos", "routeros"} {
		want, err := AsciiPeerConfig(peer, peerType, server)
		if err != nil {
			t.Fatal(err)
		}
		if configs[peerType] != want.String() {
			t.Errorf("%s: got %q, want %q", peerType, configs[peerType], want)
		}
	}
}

// a range over Networks changes what . is
func TestAsciiPeerConfigServerNetworks(t *testing.T) {
	peer, server := testPeerAndServer(t)
	for _, cidr := range []string{"192.168.10.0/24", "192.168.20.0/24"} {
		_, ipNet, err := net.ParseCIDR(cidr)
		if err != nil {
			t.Fatal(err)
		}
		server.Networks = append(server.Networks, JSONIPNet{IPNet: *ipNet})
	}
	for _, peerType := range []string{"wg-quick", "vyatta", "nixos", "routeros"} {
		buf, err := AsciiPeerConfig(peer, peerType, server)
		if err != nil {
			t.Errorf("%s: %v", peerType, err)
			continue
		}
		for _, n := range server.Networks {
			if !strings.Contains(buf.String(), n.String()) {
				t.Errorf("%s: lacks %s", peerType, n.String())
			}
		}
	}
}
