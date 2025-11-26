package router

import (
	"net"
	"testing"
)

func TestLookupReturnsPointerToStoredRoute(t *testing.T) {
	_, n1, _ := net.ParseCIDR("10.0.0.0/24")
	_, n2, _ := net.ParseCIDR("192.168.0.0/24")
	r := Router{routes: []RouteEntry{{Network: n1, OutInterface: "eth0"}, {Network: n2, OutInterface: "eth1"}}}

	match := r.lookup(net.IPv4(10, 0, 0, 5))
	if match == nil {
		t.Fatalf("expected route match")
	}

	match.OutInterface = "modified"
	if r.routes[0].OutInterface != "modified" {
		t.Fatalf("lookup should return pointer to stored route entry")
	}
}

func TestLookupNoMatch(t *testing.T) {
	_, n1, _ := net.ParseCIDR("10.0.0.0/24")
	r := Router{routes: []RouteEntry{{Network: n1, OutInterface: "eth0"}}}

	if r.lookup(net.IPv4(172, 16, 0, 1)) != nil {
		t.Fatalf("expected nil for unmatched route")
	}
}
