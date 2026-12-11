package clientip

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	cases := []struct {
		name    string
		trusted string
		remote  string
		headers map[string]string
		want    string
	}{
		{"direct, no proxy", "", "203.0.113.7:5000", nil, "203.0.113.7"},
		{"untrusted peer can't spoof", "", "203.0.113.7:5000",
			map[string]string{"X-Forwarded-For": "1.2.3.4", "CF-Connecting-IP": "1.2.3.4"}, "203.0.113.7"},
		{"tunnel on the LAN", "", "172.18.0.5:5000",
			map[string]string{"X-Forwarded-For": "198.51.100.9"}, "198.51.100.9"},
		{"client-supplied entries are ignored", "", "172.18.0.5:5000",
			map[string]string{"X-Forwarded-For": "6.6.6.6, 198.51.100.9, 10.0.0.2"}, "198.51.100.9"},
		{"LAN client through a LAN proxy", "", "172.18.0.5:5000",
			map[string]string{"X-Forwarded-For": "192.168.1.20"}, "192.168.1.20"},
		{"LAN client, no proxy", "", "192.168.1.20:5000", nil, "192.168.1.20"},
		{"only CF-Connecting-IP", "", "10.0.0.3:5000",
			map[string]string{"CF-Connecting-IP": "198.51.100.9"}, "198.51.100.9"},
		{"garbage in the chain", "", "10.0.0.3:5000",
			map[string]string{"X-Forwarded-For": "198.51.100.9, nonsense, 10.0.0.2"}, "10.0.0.2"},
		{"cloudflare edge to a forwarded port", "cloudflare", "104.16.1.1:443",
			map[string]string{"X-Forwarded-For": "198.51.100.9"}, "198.51.100.9"},
		{"private not trusted when not listed", "cloudflare", "10.0.0.3:5000",
			map[string]string{"X-Forwarded-For": "198.51.100.9"}, "10.0.0.3"},
		{"none trusts nobody", "none", "127.0.0.1:5000",
			map[string]string{"X-Forwarded-For": "198.51.100.9"}, "127.0.0.1"},
		{"explicit address", "203.0.113.50", "203.0.113.50:80",
			map[string]string{"X-Forwarded-For": "198.51.100.9"}, "198.51.100.9"},
		{"ipv6 client", "", "[::1]:5000",
			map[string]string{"X-Forwarded-For": "2001:db8::1"}, "2001:db8::1"},
		{"ipv4-mapped peer", "", "[::ffff:10.0.0.3]:5000",
			map[string]string{"X-Forwarded-For": "198.51.100.9"}, "198.51.100.9"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Parse(tc.trusted)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "/", nil)
			req.RemoteAddr = tc.remote
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			if got := r.ClientIP(req); got != tc.want {
				t.Errorf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	for _, ok := range []string{"", "private", "cloudflare,private", "none", "10.1.2.3", "10.0.0.0/8, 2001:db8::/32"} {
		if _, err := Parse(ok); err != nil {
			t.Errorf("Parse(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"everyone", "10.0.0.0/99", "300.1.1.1"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) should fail", bad)
		}
	}
}
