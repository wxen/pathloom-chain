package chain

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/wxen/pathloom-chain/internal/upstream"
)

// Oxylabs is an editor preset for the supplier's fixed self-service ports.
// Store the same verified HTTPS transport as v0.6.1 so older installations
// can keep reading the encrypted state. Saving never contacts a supplier.
func assignedProvider(provider, transport, endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	recognized := false
	if err == nil && u != nil {
		switch strings.ToLower(strings.TrimSuffix(u.Hostname(), ".")) {
		case "disp.oxylabs.io", "isp.oxylabs.io":
			recognized = true
		}
	}
	if provider != "oxylabs" && !(provider == upstream.Generic && recognized) {
		return provider, nil
	}
	if !recognized || transport != "tls" {
		return "", errNodeInput
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port < 8001 {
		return "", errNodeInput
	}
	canonical := "https://" + strings.ToLower(strings.TrimSuffix(u.Hostname(), ".")) + ":" + strconv.FormatUint(port, 10)
	if endpoint != canonical {
		return "", errNodeInput
	}
	return upstream.Generic, nil
}
