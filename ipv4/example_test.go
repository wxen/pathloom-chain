package ipv4_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/netip"
	"time"

	"github.com/wxen/pathloom-chain/ipv4"
)

func ExampleRegistry() {
	// These ephemeral public keys are solely for this disconnected example.
	// Real operators collect public keys from the corresponding WireGuard apps.
	newPublic := func() string {
		key, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}
		return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
	}
	reg, err := ipv4.New(ipv4.Config{
		Schema: ipv4.Schema, Environment: "example", PublicKey: newPublic(),
		Endpoint: netip.MustParseAddrPort("192.0.2.10:51820"),
		Subnet:   netip.MustParsePrefix("10.71.0.0/24"), Capacity: 4,
		WAN: "eth0", SharedIPv4: netip.MustParseAddr("192.0.2.10"),
	})
	if err != nil {
		panic(err)
	}
	if err = reg.Issue("phone", newPublic(), ipv4.Shared, netip.Addr{}); err != nil {
		panic(err)
	}
	status := reg.Status(time.Now())
	fmt.Println(status.Devices[0].Tunnel, status.Capacity.Available, status.Gateway)
	// Output: 10.71.0.2 3 not-checked
}
