package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	dockerNetwork "github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/cloudflare"
	"github.com/overyanosh/homelab-guard/backend/internal/npm"
	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
	"github.com/overyanosh/homelab-guard/backend/internal/store"
)

const (
	cfConfigSetting  = "cloudflare_config"
	cfTokenSetting   = "cloudflare_api_token"
	npmSecretSetting = "npm_secret"

	defaultNPMService = "https://nginx-proxy-manager"
	defaultAdGuardDNS = "192.168.0.224"
)

type integrationConfig struct {
	AccountID   string `json:"account_id"`
	ZoneID      string `json:"zone_id"`
	ZoneName    string `json:"zone_name"`
	TunnelID    string `json:"tunnel_id"`
	NPMURL      string `json:"npm_url"`
	NPMIdentity string `json:"npm_identity"`
	NPMService  string `json:"npm_service"`
	AdGuardDNS  string `json:"adguard_dns"`
}

func (c *integrationConfig) applyDefaults() {
	if c.NPMService == "" {
		c.NPMService = defaultNPMService
	}
	if c.AdGuardDNS == "" {
		c.AdGuardDNS = defaultAdGuardDNS
	}
}

func loadIntegration(db *store.Store) (integrationConfig, string, string, string) {
	var cfg integrationConfig
	source := "env"
	if raw, err := db.GetSetting(cfConfigSetting); err == nil && strings.TrimSpace(raw) != "" {
		if json.Unmarshal([]byte(raw), &cfg) == nil {
			source = "db"
		}
	}
	if cfg.AccountID == "" {
		cfg.AccountID = os.Getenv("CLOUDFLARE_ACCOUNT_ID")
	}
	if cfg.ZoneID == "" {
		cfg.ZoneID = os.Getenv("CLOUDFLARE_ZONE_ID")
	}
	if cfg.ZoneName == "" {
		cfg.ZoneName = os.Getenv("CLOUDFLARE_ZONE_NAME")
	}
	if cfg.TunnelID == "" {
		cfg.TunnelID = os.Getenv("CLOUDFLARE_TUNNEL_ID")
	}
	if cfg.NPMURL == "" {
		cfg.NPMURL = os.Getenv("NPM_URL")
	}
	if cfg.NPMIdentity == "" {
		cfg.NPMIdentity = os.Getenv("NPM_IDENTITY")
	}
	cfg.applyDefaults()

	apiToken, err := db.GetEncryptedSetting(cfTokenSetting)
	if err != nil || apiToken == "" {
		apiToken = os.Getenv("CLOUDFLARE_API_TOKEN")
	}
	npmSecret, err := db.GetEncryptedSetting(npmSecretSetting)
	if err != nil || npmSecret == "" {
		npmSecret = os.Getenv("NPM_SECRET")
	}
	return cfg, apiToken, npmSecret, source
}

func saveIntegration(db *store.Store, cfg integrationConfig, apiToken, npmSecret string) error {
	cfg.applyDefaults()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := db.SaveSetting(cfConfigSetting, string(raw)); err != nil {
		return err
	}
	if strings.TrimSpace(apiToken) != "" {
		if err := db.SaveEncryptedSetting(cfTokenSetting, apiToken); err != nil {
			return err
		}
	}
	if strings.TrimSpace(npmSecret) != "" {
		if err := db.SaveEncryptedSetting(npmSecretSetting, npmSecret); err != nil {
			return err
		}
	}
	return nil
}

type cloudflareConfigResponse struct {
	integrationConfig
	HasAPIToken  bool   `json:"has_api_token"`
	HasNPMSecret bool   `json:"has_npm_secret"`
	Source       string `json:"source"`
}

func cfClient(cfg integrationConfig, token string) *cloudflare.Client {
	return cloudflare.New(cloudflare.Config{
		AccountID: cfg.AccountID,
		APIToken:  token,
		ZoneID:    cfg.ZoneID,
		ZoneName:  cfg.ZoneName,
		TunnelID:  cfg.TunnelID,
	})
}

func npmClient(cfg integrationConfig, secret string) *npm.Client {
	return npm.New(npm.Config{URL: cfg.NPMURL, Identity: cfg.NPMIdentity, Secret: secret})
}

func registerCloudflareRoutes(mux *http.ServeMux, db *store.Store, dockerCli *client.Client, provider *oidc.Provider) {
	admin := func(w http.ResponseWriter, r *http.Request) bool {
		if !canManageSettings(provider, r) {
			http.Error(w, "administrator access required", http.StatusForbidden)
			return false
		}
		return true
	}

	mux.HandleFunc("GET /api/cloudflare/config", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, token, secret, source := loadIntegration(db)
		writeJSON(w, http.StatusOK, cloudflareConfigResponse{
			integrationConfig: cfg,
			HasAPIToken:       token != "",
			HasNPMSecret:      secret != "",
			Source:            source,
		})
	})

	mux.HandleFunc("PUT /api/cloudflare/config", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			integrationConfig
			APIToken  string `json:"api_token"`
			NPMSecret string `json:"npm_secret"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if err := saveIntegration(db, req.integrationConfig, req.APIToken, req.NPMSecret); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		cfg, token, secret, source := loadIntegration(db)
		writeJSON(w, http.StatusOK, cloudflareConfigResponse{
			integrationConfig: cfg,
			HasAPIToken:       token != "",
			HasNPMSecret:      secret != "",
			Source:            source,
		})
	})

	mux.HandleFunc("POST /api/cloudflare/test", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, token, secret, _ := loadIntegration(db)
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out := map[string]any{}
		cf := cfClient(cfg, token)
		if status, err := cf.Verify(ctx); err != nil {
			out["cloudflare"] = "error: " + err.Error()
		} else {
			out["cloudflare"] = status
		}
		if tunnel, err := cf.GetTunnel(ctx); err != nil {
			out["tunnel"] = "error: " + err.Error()
		} else {
			out["tunnel"] = tunnel.Name + " (" + tunnel.Status + ")"
		}
		if err := cf.ResolveZone(ctx); err != nil {
			out["zone"] = "error: " + err.Error()
		} else {
			out["zone"] = cf.Config().ZoneID
		}
		hosts, err := npmClient(cfg, secret).ListProxyHosts(ctx)
		if err != nil {
			out["npm"] = "error: " + err.Error()
		} else {
			out["npm"] = fmt.Sprintf("%d proxy hosts", len(hosts))
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("GET /api/cloudflare/publications", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, token, secret, _ := loadIntegration(db)
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		state, err := buildPublicationState(ctx, db, dockerCli, cfg, token, secret)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, state)
	})

	mux.HandleFunc("POST /api/cloudflare/publish", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			HostID int    `json:"host_id"`
			Domain string `json:"domain"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.HostID <= 0 || strings.TrimSpace(req.Domain) == "" {
			http.Error(w, "host_id and domain are required", http.StatusBadRequest)
			return
		}
		cfg, token, secret, _ := loadIntegration(db)
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		cf := cfClient(cfg, token)
		hosts, err := npmClient(cfg, secret).ListProxyHosts(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		var host *npm.ProxyHost
		for i := range hosts {
			if hosts[i].ID == req.HostID {
				host = &hosts[i]
				break
			}
		}
		if host == nil {
			http.Error(w, "NPM proxy host not found", http.StatusNotFound)
			return
		}
		if !host.Enabled {
			http.Error(w, "NPM proxy host is disabled", http.StatusConflict)
			return
		}
		if host.AccessListID > 0 {
			http.Error(w, "NPM proxy host is protected by an access list; publish it only after removing the access list", http.StatusConflict)
			return
		}
		domain := ""
		for _, d := range host.DomainNames {
			if strings.EqualFold(d, req.Domain) {
				domain = d
				break
			}
		}
		if domain == "" {
			http.Error(w, "domain does not belong to this NPM proxy host", http.StatusBadRequest)
			return
		}
		target := cfg.TunnelID + ".cfargotunnel.com"
		dnsStatus, err := cf.UpsertCNAME(ctx, domain, target)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		changed, err := publishIngress(ctx, cf, cfg, domain)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"domain": domain, "dns": dnsStatus, "tunnel_updated": changed, "target": target,
		})
	})

	mux.HandleFunc("POST /api/cloudflare/unpublish", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Domain string `json:"domain"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Domain) == "" {
			http.Error(w, "domain is required", http.StatusBadRequest)
			return
		}
		cfg, token, _, _ := loadIntegration(db)
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		cf := cfClient(cfg, token)
		changed, err := unpublishIngress(ctx, cf, req.Domain)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		deleted, err := cf.DeleteCNAME(ctx, req.Domain, cfg.TunnelID+".cfargotunnel.com")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"domain": req.Domain, "tunnel_updated": changed, "dns_deleted": deleted})
	})

	mux.HandleFunc("GET /api/cloudflare/warp", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, token, _, _ := loadIntegration(db)
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		state, err := buildWARPState(ctx, cfClient(cfg, token), dockerCli, cfg.AdGuardDNS)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, state)
	})

	mux.HandleFunc("PUT /api/cloudflare/warp/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Enabled         *bool                          `json:"enabled"`
			Include         *[]cloudflare.SplitTunnelEntry `json:"include"`
			Exclude         *[]cloudflare.SplitTunnelEntry `json:"exclude"`
			FallbackDomains *[]cloudflare.FallbackDomain   `json:"fallback_domains"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg, token, _, _ := loadIntegration(db)
		cf := cfClient(cfg, token)
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		profiles, err := cf.ListDeviceProfiles(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		var profile *cloudflare.DeviceProfile
		for i := range profiles {
			if profiles[i].PolicyID == r.PathValue("id") {
				profile = &profiles[i]
				break
			}
		}
		if profile == nil {
			http.Error(w, "device profile not found", http.StatusNotFound)
			return
		}
		if req.Enabled != nil {
			if err := cf.UpdateDeviceProfileEnabled(ctx, *profile, *req.Enabled); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		if req.Include != nil {
			if err := cf.UpdateSplitTunnel(ctx, *profile, "include", *req.Include); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		if req.Exclude != nil {
			if err := cf.UpdateSplitTunnel(ctx, *profile, "exclude", *req.Exclude); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		if req.FallbackDomains != nil {
			if err := cf.UpdateFallbackDomains(ctx, *profile, *req.FallbackDomains); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		state, err := buildWARPState(ctx, cf, dockerCli, cfg.AdGuardDNS)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, state)
	})

	mux.HandleFunc("POST /api/cloudflare/npm/access-lists/{id}/warp", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil || id <= 0 {
			http.Error(w, "invalid access list id", http.StatusBadRequest)
			return
		}
		cfg, _, secret, _ := loadIntegration(db)
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		networks := requiredWarpNetworks(ctx, dockerCli)
		n := npmClient(cfg, secret)
		list, err := n.GetAccessList(ctx, id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		for _, required := range networks {
			covered := false
			for _, client := range list.Clients {
				if client.Directive == "allow" && cidrCovers(client.Address, required) {
					covered = true
					break
				}
			}
			if !covered {
				list.Clients = append(list.Clients, npm.AccessListClient{Address: required, Directive: "allow"})
			}
		}
		if err := n.UpdateAccessList(ctx, list); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		updated, _ := n.GetAccessList(ctx, id)
		writeJSON(w, http.StatusOK, map[string]any{"access_list": updated, "required_networks": networks})
	})
}

func requiredWarpNetworks(ctx context.Context, dockerCli *client.Client) []string {
	if dockerCli != nil {
		var out []string
		for _, name := range []string{"cloudflared", "proxy"} {
			info, err := dockerCli.NetworkInspect(ctx, name, dockerNetwork.InspectOptions{})
			if err != nil {
				continue
			}
			for _, cfg := range info.IPAM.Config {
				if cfg.Subnet != "" {
					out = append(out, cfg.Subnet)
				}
			}
		}
		if len(out) > 0 {
			return uniqueStrings(out)
		}
	}
	return []string{"172.20.0.0/16", "172.19.0.0/16"}
}

func cidrCovers(container, subnet string) bool {
	_, cnet, err := net.ParseCIDR(strings.TrimSpace(container))
	if err != nil {
		return false
	}
	_, snet, err := net.ParseCIDR(strings.TrimSpace(subnet))
	if err != nil {
		return false
	}
	if !cnet.Contains(snet.IP) {
		return false
	}
	cOnes, _ := cnet.Mask.Size()
	sOnes, _ := snet.Mask.Size()
	return cOnes <= sOnes
}

func ingressRules(config map[string]any) []any {
	raw, _ := config["ingress"].([]any)
	return raw
}

func ingressRuleMap(rule any) map[string]any {
	m, _ := rule.(map[string]any)
	return m
}

func ingressRuleString(rule any, key string) string {
	if m := ingressRuleMap(rule); m != nil {
		if value, ok := m[key].(string); ok {
			return value
		}
	}
	return ""
}

func ensureCatchAll(rules []any) []any {
	if len(rules) == 0 {
		return []any{map[string]any{"service": "http_status:404"}}
	}
	last := rules[len(rules)-1]
	if ingressRuleString(last, "hostname") == "" && strings.HasPrefix(ingressRuleString(last, "service"), "http_status:") {
		return rules
	}
	return append(rules, map[string]any{"service": "http_status:404"})
}

func publishIngress(ctx context.Context, cf *cloudflare.Client, cfg integrationConfig, domain string) (bool, error) {
	config, err := cf.GetTunnelConfig(ctx)
	if err != nil {
		return false, err
	}
	rules := ingressRules(config)
	var existing any
	for _, rule := range rules {
		if strings.EqualFold(ingressRuleString(rule, "hostname"), domain) {
			existing = rule
			break
		}
	}
	newRule := desiredIngressRule(existing, domain, cfg.NPMService)
	if existing != nil && reflect.DeepEqual(existing, newRule) {
		return false, nil
	}
	out := make([]any, 0, len(rules)+1)
	inserted := false
	for _, rule := range rules {
		host := ingressRuleString(rule, "hostname")
		if strings.EqualFold(host, domain) {
			continue
		}
		if !inserted && host == "" {
			out = append(out, newRule)
			inserted = true
		}
		out = append(out, rule)
	}
	if !inserted {
		out = append(out, newRule)
	}
	out = ensureCatchAll(out)
	if reflect.DeepEqual(rules, out) {
		return false, nil
	}
	config["ingress"] = out
	if err := cf.UpdateTunnelConfig(ctx, config); err != nil {
		return false, err
	}
	return true, nil
}

func desiredIngressRule(existing any, domain, service string) map[string]any {
	rule := map[string]any{}
	origin := map[string]any{}
	if m := ingressRuleMap(existing); m != nil {
		for key, value := range m {
			rule[key] = value
		}
		if current, ok := m["originRequest"].(map[string]any); ok {
			for key, value := range current {
				origin[key] = value
			}
		}
	}
	rule["hostname"] = domain
	rule["service"] = service
	origin["noTLSVerify"] = true
	origin["originServerName"] = domain
	rule["originRequest"] = origin
	return rule
}

func unpublishIngress(ctx context.Context, cf *cloudflare.Client, domain string) (bool, error) {
	config, err := cf.GetTunnelConfig(ctx)
	if err != nil {
		return false, err
	}
	rules := ingressRules(config)
	out := make([]any, 0, len(rules))
	for _, rule := range rules {
		if strings.EqualFold(ingressRuleString(rule, "hostname"), domain) {
			continue
		}
		out = append(out, rule)
	}
	out = ensureCatchAll(out)
	if reflect.DeepEqual(rules, out) {
		return false, nil
	}
	config["ingress"] = out
	if err := cf.UpdateTunnelConfig(ctx, config); err != nil {
		return false, err
	}
	return true, nil
}

func buildPublicationState(ctx context.Context, db *store.Store, dockerCli *client.Client, cfg integrationConfig, token, secret string) (map[string]any, error) {
	cf := cfClient(cfg, token)
	n := npmClient(cfg, secret)
	tunnel, err := cf.GetTunnel(ctx)
	if err != nil {
		return nil, err
	}
	records, err := cf.ListDNSRecords(ctx)
	if err != nil {
		return nil, err
	}
	config, err := cf.GetTunnelConfig(ctx)
	if err != nil {
		return nil, err
	}
	hosts, err := n.ListProxyHosts(ctx)
	if err != nil {
		return nil, err
	}
	networks := requiredWarpNetworks(ctx, dockerCli)

	dnsByName := map[string]cloudflare.DNSRecord{}
	for _, record := range records {
		key := strings.ToLower(record.Name)
		if existing, ok := dnsByName[key]; !ok || strings.EqualFold(record.Type, "CNAME") {
			dnsByName[key] = existing
			dnsByName[key] = record
		}
	}
	ingressByHost := map[string]any{}
	for _, rule := range ingressRules(config) {
		if host := ingressRuleString(rule, "hostname"); host != "" {
			ingressByHost[strings.ToLower(host)] = rule
		}
	}

	accessIDs := map[int]bool{}
	for _, host := range hosts {
		if host.AccessListID > 0 {
			accessIDs[host.AccessListID] = true
		}
	}
	accessLists := make([]map[string]any, 0, len(accessIDs))
	for id := range accessIDs {
		list, err := n.GetAccessList(ctx, id)
		if err != nil {
			continue
		}
		ok := true
		for _, required := range networks {
			covered := false
			for _, client := range list.Clients {
				if client.Directive == "allow" && cidrCovers(client.Address, required) {
					covered = true
					break
				}
			}
			if !covered {
				ok = false
				break
			}
		}
		accessLists = append(accessLists, map[string]any{
			"id": list.ID, "name": list.Name, "clients": list.Clients, "warp_networks_ok": ok,
		})
	}

	target := cfg.TunnelID + ".cfargotunnel.com"
	hostRows := make([]map[string]any, 0, len(hosts))
	for _, host := range hosts {
		accessName := ""
		warpOK := true
		for _, al := range accessLists {
			if int(al["id"].(int)) == host.AccessListID {
				accessName, _ = al["name"].(string)
				warpOK, _ = al["warp_networks_ok"].(bool)
				break
			}
		}
		blocked := ""
		if !host.Enabled {
			blocked = "NPM proxy host disabled"
		} else if host.AccessListID > 0 {
			blocked = "protected by NPM access list " + accessName
		}
		domainRows := make([]map[string]any, 0, len(host.DomainNames))
		for _, domain := range host.DomainNames {
			dnsStatus := "missing"
			if record, ok := dnsByName[strings.ToLower(domain)]; ok {
				switch {
				case !strings.EqualFold(record.Type, "CNAME"):
					dnsStatus = "conflict"
				case !strings.EqualFold(record.Content, target):
					dnsStatus = "different"
				case !record.Proxied:
					dnsStatus = "different"
				default:
					dnsStatus = "ok"
				}
			}
			tunnelStatus := "missing"
			service := ""
			if rule, ok := ingressByHost[strings.ToLower(domain)]; ok {
				service = ingressRuleString(rule, "service")
				if service == cfg.NPMService {
					tunnelStatus = "ok"
				} else {
					tunnelStatus = "different"
				}
			}
			domainRows = append(domainRows, map[string]any{
				"domain": domain, "dns": dnsStatus, "tunnel": tunnelStatus, "service": service,
			})
		}
		hostRows = append(hostRows, map[string]any{
			"id": host.ID, "domains": host.DomainNames,
			"forward": fmt.Sprintf("%s://%s:%d", host.ForwardScheme, host.ForwardHost, host.ForwardPort),
			"enabled": host.Enabled, "access_list_id": host.AccessListID,
			"access_list_name": accessName, "warp_networks_ok": warpOK,
			"publishable": blocked == "", "blocked_reason": blocked,
			"domain_status": domainRows,
		})
	}

	return map[string]any{
		"tunnel": tunnel, "hosts": hostRows, "access_lists": accessLists,
		"required_networks": networks, "npm_service": cfg.NPMService,
		"adguard_dns": cfg.AdGuardDNS, "target": target,
	}, nil
}

func buildWARPState(ctx context.Context, cf *cloudflare.Client, dockerCli *client.Client, adguardDNS string) (map[string]any, error) {
	profiles, err := cf.ListDeviceProfiles(ctx)
	if err != nil {
		return nil, err
	}
	matches := map[string][]string{}
	for _, profile := range profiles {
		if profile.Enabled && !profile.Default && profile.Match != "" {
			matches[profile.Match] = append(matches[profile.Match], profile.PolicyID)
		}
	}
	overlaps := make([]map[string]any, 0)
	for match, ids := range matches {
		if len(ids) > 1 {
			overlaps = append(overlaps, map[string]any{"match": match, "profiles": ids})
		}
	}
	return map[string]any{
		"profiles": profiles, "overlaps": overlaps,
		"required_networks": requiredWarpNetworks(ctx, dockerCli),
		"adguard_dns":       adguardDNS,
	}, nil
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, value := range in {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
