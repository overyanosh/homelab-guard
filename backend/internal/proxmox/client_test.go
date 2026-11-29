package proxmox

import "testing"

func TestValidateEndpoint(t *testing.T) {
	valid := []string{
		"https://pve.example.com:8006",
		"http://192.0.2.10:8006",
		"https://pve.example.com/",
	}
	for _, endpoint := range valid {
		if _, err := ValidateEndpoint(endpoint); err != nil {
			t.Fatalf("ValidateEndpoint(%q) returned error: %v", endpoint, err)
		}
	}

	invalid := []string{
		"",
		"ftp://pve.example.com:8006",
		"pve.example.com:8006",
		"https://user:pass@pve.example.com:8006",
		"https://pve.example.com:8006/?foo=bar",
		"https://pve.example.com:8006/#fragment",
	}
	for _, endpoint := range invalid {
		if _, err := ValidateEndpoint(endpoint); err == nil {
			t.Fatalf("ValidateEndpoint(%q) should have failed", endpoint)
		}
	}
}

func TestValidateEndpointNormalisesTrailingSlash(t *testing.T) {
	got, err := ValidateEndpoint("https://pve.example.com:8006/")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://pve.example.com:8006" {
		t.Fatalf("unexpected normalisation: %q", got)
	}
}
