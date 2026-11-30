package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	dockerNetwork "github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	"github.com/overyanosh/homelab-guard/backend/internal/adguard"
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

	defaultRealIPConfig = `set_real_ip_from 172.16.0.0/12;
set_real_ip_from 127.0.0.1;
real_ip_header X-Forwarded-For;
real_ip_recursive on;`
)

var serviceNameRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

type integrationConfig struct {
	AccountID       string `json:"account_id"`
	ZoneID          string `json:"zone_id"`
	ZoneName        string `json:"zone_name"`
	TunnelID        string `json:"tunnel_id"`
	NPMURL          string `json:"npm_url"`
	NPMIdentity     string `json:"npm_identity"`
	NPMService      string `json:"npm_service"`
	AdGuardDNS      string `json:"adguard_dns"`
	AdGuardURL      string `json:"adguard_url"`
	AdGuardUsername string `json:"adguard_username"`
	AdGuardAnswer   string `json:"adguard_answer"`
}

func (c *integrationConfig) applyDefaults() {
	if c.NPMService == "" {
		c.NPMService = defaultNPMService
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
	if cfg.AdGuardURL == "" {
		cfg.AdGuardURL = os.Getenv("ADGUARD_URL")
	}
	if cfg.AdGuardUsername == "" {
		cfg.AdGuardUsername = os.Getenv("ADGUARD_USERNAME")
	}
	if cfg.AdGuardAnswer == "" {
		cfg.AdGuardAnswer = os.Getenv("ADGUARD_ANSWER")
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
	HasAPIToken        bool   `json:"has_api_token"`
	HasNPMSecret       bool   `json:"has_npm_secret"`
	HasAdGuardPassword bool   `json:"has_adguard_password"`
	Source             string `json:"source"`
}

func loadAdGuardPassword(db *store.Store) string {
	if value, err := db.GetEncryptedSetting("adguard_password"); err == nil && value != "" {
		return value
	}
	return os.Getenv("ADGUARD_PASSWORD")
}

func saveAdGuardPassword(db *store.Store, password string) error {
	if strings.TrimSpace(password) == "" {
		return nil
	}
	return db.SaveEncryptedSetting("adguard_password", password)
}

func adguardClient(cfg integrationConfig, password string) *adguard.Client {
	return adguard.New(adguard.Config{
		URL:      cfg.AdGuardURL,
		Username: cfg.AdGuardUsername,
		Password: password,
	})
}

func adguardConfigured(cfg integrationConfig, password string) bool {
	return strings.TrimSpace(cfg.AdGuardURL) != "" && strings.TrimSpace(cfg.AdGuardUsername) != "" && strings.TrimSpace(password) != ""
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
			integrationConfig:  cfg,
			HasAPIToken:        token != "",
			HasNPMSecret:       secret != "",
			HasAdGuardPassword: loadAdGuardPassword(db) != "",
			Source:             source,
		})
	})

	mux.HandleFunc("PUT /api/cloudflare/config", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			integrationConfig
			APIToken        string `json:"api_token"`
			NPMSecret       string `json:"npm_secret"`
			AdGuardPassword string `json:"adguard_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		if err := saveIntegration(db, req.integrationConfig, req.APIToken, req.NPMSecret); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := saveAdGuardPassword(db, req.AdGuardPassword); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		cfg, token, secret, source := loadIntegration(db)
		writeJSON(w, http.StatusOK, cloudflareConfigResponse{
			integrationConfig:  cfg,
			HasAPIToken:        token != "",
			HasNPMSecret:       secret != "",
			HasAdGuardPassword: loadAdGuardPassword(db) != "",
			Source:             source,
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
		adguardPassword := loadAdGuardPassword(db)
		if !adguardConfigured(cfg, adguardPassword) {
			out["adguard"] = "not configured"
		} else if count, err := adguardClient(cfg, adguardPassword).Test(ctx); err != nil {
			out["adguard"] = "error: " + err.Error()
		} else {
			out["adguard"] = fmt.Sprintf("%d rewrites", count)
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
			HostID      int    `json:"host_id"`
			Domain      string `json:"domain"`
			InternalDNS *bool  `json:"internal_dns"`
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
		internalDNS := true
		if req.InternalDNS != nil {
			internalDNS = *req.InternalDNS
		}
		internalStatus, internalWarning := "unconfigured", ""
		if internalDNS {
			password := loadAdGuardPassword(db)
			if adguardConfigured(cfg, password) {
				internalStatus, internalWarning = applyAdGuardRewrite(ctx, cfg, password, domain, cfg.AdGuardAnswer, true, false, true)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"domain": domain, "dns": dnsStatus, "tunnel_updated": changed, "target": target,
			"internal_dns": internalStatus, "internal_dns_warning": internalWarning,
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
		includeList := []cloudflare.SplitTunnelEntry(nil)
		excludeList := []cloudflare.SplitTunnelEntry(nil)
		if req.Include != nil {
			includeList = *req.Include
		}
		if req.Exclude != nil {
			excludeList = *req.Exclude
		}
		if len(includeList) > 0 && len(excludeList) > 0 {
			http.Error(w, "include and exclude cannot both be set", http.StatusBadRequest)
			return
		}
		// Switching between include and exclude must clear the other list first:
		// Cloudflare rejects a profile that still carries the previous mode.
		if req.Include != nil && req.Exclude != nil && len(includeList) > 0 && len(excludeList) == 0 {
			if err := cf.UpdateSplitTunnel(ctx, *profile, "exclude", []cloudflare.SplitTunnelEntry{}); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			if err := cf.UpdateSplitTunnel(ctx, *profile, "include", includeList); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		} else if req.Include != nil && req.Exclude != nil && len(excludeList) > 0 && len(includeList) == 0 {
			if err := cf.UpdateSplitTunnel(ctx, *profile, "include", []cloudflare.SplitTunnelEntry{}); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			if err := cf.UpdateSplitTunnel(ctx, *profile, "exclude", excludeList); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		} else {
			if req.Include != nil {
				if err := cf.UpdateSplitTunnel(ctx, *profile, "include", includeList); err != nil {
					http.Error(w, err.Error(), http.StatusBadGateway)
					return
				}
			}
			if req.Exclude != nil {
				if err := cf.UpdateSplitTunnel(ctx, *profile, "exclude", excludeList); err != nil {
					http.Error(w, err.Error(), http.StatusBadGateway)
					return
				}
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

	mux.HandleFunc("GET /api/adguard/rewrites", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, _, _, _ := loadIntegration(db)
		password := loadAdGuardPassword(db)
		if !adguardConfigured(cfg, password) {
			http.Error(w, "AdGuard API is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		rewrites, err := adguardClient(cfg, password).ListRewrites(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"answer": cfg.AdGuardAnswer, "rewrites": rewrites})
	})

	mux.HandleFunc("POST /api/adguard/rewrites", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Domain  string `json:"domain"`
			Answer  string `json:"answer"`
			Enabled *bool  `json:"enabled"`
			Force   bool   `json:"force"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Domain) == "" {
			http.Error(w, "domain is required", http.StatusBadRequest)
			return
		}
		cfg, _, _, _ := loadIntegration(db)
		password := loadAdGuardPassword(db)
		if !adguardConfigured(cfg, password) {
			http.Error(w, "AdGuard API is not configured", http.StatusBadRequest)
			return
		}
		answer := strings.TrimSpace(req.Answer)
		if answer == "" {
			answer = cfg.AdGuardAnswer
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		status, message := applyAdGuardRewrite(ctx, cfg, password, req.Domain, answer, enabled, req.Force, false)
		if status == "conflict" {
			http.Error(w, message, http.StatusConflict)
			return
		}
		if status == "error" {
			http.Error(w, message, http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": status, "domain": req.Domain, "answer": answer, "enabled": enabled})
	})

	mux.HandleFunc("DELETE /api/adguard/rewrites", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Domain string `json:"domain"`
			Answer string `json:"answer"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Domain) == "" {
			http.Error(w, "domain is required", http.StatusBadRequest)
			return
		}
		cfg, _, _, _ := loadIntegration(db)
		password := loadAdGuardPassword(db)
		if !adguardConfigured(cfg, password) {
			http.Error(w, "AdGuard API is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		deleted, err := deleteAdGuardRewrite(ctx, cfg, password, req.Domain, req.Answer)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted, "domain": req.Domain})
	})

	mux.HandleFunc("POST /api/adguard/test", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		cfg, _, _, _ := loadIntegration(db)
		password := loadAdGuardPassword(db)
		if !adguardConfigured(cfg, password) {
			http.Error(w, "AdGuard API is not configured", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		count, err := adguardClient(cfg, password).Test(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "rewrites": count, "answer": cfg.AdGuardAnswer})
	})

	mux.HandleFunc("POST /api/cloudflare/npm/hosts", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		var req struct {
			Name                  string `json:"name"`
			Domain                string `json:"domain"`
			ForwardScheme         string `json:"forward_scheme"`
			ForwardHost           string `json:"forward_host"`
			ForwardPort           int    `json:"forward_port"`
			AccessMode            string `json:"access_mode"`
			AllowWebsocketUpgrade bool   `json:"allow_websocket_upgrade"`
			Publish               bool   `json:"publish"`
			InternalDNS           *bool  `json:"internal_dns"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		cfg, token, secret, _ := loadIntegration(db)
		domain := strings.ToLower(strings.TrimSpace(req.Domain))
		if domain == "" {
			name := strings.ToLower(strings.TrimSpace(req.Name))
			if !serviceNameRE.MatchString(name) {
				http.Error(w, "service name must be a single DNS label (a-z, 0-9, -)", http.StatusBadRequest)
				return
			}
			domain = name + "." + strings.ToLower(cfg.ZoneName)
		}
		if !validZoneHost(domain, cfg.ZoneName) {
			http.Error(w, "domain must be a single subdomain of "+cfg.ZoneName, http.StatusBadRequest)
			return
		}
		if req.ForwardScheme == "" {
			req.ForwardScheme = "http"
		}
		if req.ForwardScheme != "http" && req.ForwardScheme != "https" {
			http.Error(w, "forward_scheme must be http or https", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(req.ForwardHost) == "" || req.ForwardPort <= 0 || req.ForwardPort > 65535 {
			http.Error(w, "forward_host and a valid forward_port are required", http.StatusBadRequest)
			return
		}
		if req.AccessMode == "" {
			req.AccessMode = "public"
		}
		if req.AccessMode != "public" && req.AccessMode != "local" {
			http.Error(w, "access_mode must be public or local", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		n := npmClient(cfg, secret)
		hosts, err := n.ListProxyHosts(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		for _, host := range hosts {
			for _, existing := range host.DomainNames {
				if strings.EqualFold(existing, domain) {
					http.Error(w, "an NPM proxy host already uses "+domain, http.StatusConflict)
					return
				}
			}
		}
		accessListID := 0
		if req.AccessMode == "local" {
			local, err := findLocalAccessList(ctx, n)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			accessListID = local.ID
			if err := ensureAccessListWarp(ctx, n, local, requiredWarpNetworks(ctx, dockerCli)); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		certID, err := pickCertificate(ctx, n, cfg.ZoneName)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		created, err := n.CreateProxyHost(ctx, npm.ProxyHostDetail{
			DomainNames:           []string{domain},
			ForwardScheme:         req.ForwardScheme,
			ForwardHost:           strings.TrimSpace(req.ForwardHost),
			ForwardPort:           req.ForwardPort,
			AccessListID:          accessListID,
			CertificateID:         certID,
			SSLForced:             true,
			BlockExploits:         true,
			AllowWebsocketUpgrade: req.AllowWebsocketUpgrade,
			AdvancedConfig:        defaultRealIPConfig,
			Enabled:               true,
			Locations:             []any{},
			Meta:                  map[string]any{},
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		published := false
		warning := ""
		if req.AccessMode == "public" && req.Publish {
			cf := cfClient(cfg, token)
			target := cfg.TunnelID + ".cfargotunnel.com"
			if _, err := cf.UpsertCNAME(ctx, domain, target); err != nil {
				warning = "NPM host created but DNS failed: " + err.Error()
			} else if _, err := publishIngress(ctx, cf, cfg, domain); err != nil {
				warning = "NPM host created and DNS set but tunnel ingress failed: " + err.Error()
			} else {
				published = true
			}
		}
		internalDNS := true
		if req.InternalDNS != nil {
			internalDNS = *req.InternalDNS
		}
		internalStatus, internalWarning := "unconfigured", ""
		if internalDNS {
			password := loadAdGuardPassword(db)
			if adguardConfigured(cfg, password) {
				internalStatus, internalWarning = applyAdGuardRewrite(ctx, cfg, password, domain, cfg.AdGuardAnswer, true, false, true)
				if internalWarning != "" {
					if warning != "" {
						warning += "; "
					}
					warning += "internal DNS: " + internalWarning
				}
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"host_id": created.ID, "domain": domain, "access_mode": req.AccessMode,
			"published": published, "warning": warning, "internal_dns": internalStatus,
		})
	})

	mux.HandleFunc("PUT /api/cloudflare/npm/hosts/{id}/access", func(w http.ResponseWriter, r *http.Request) {
		if !admin(w, r) {
			return
		}
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil || id <= 0 {
			http.Error(w, "invalid proxy host id", http.StatusBadRequest)
			return
		}
		var req struct {
			Mode string `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || (req.Mode != "public" && req.Mode != "local") {
			http.Error(w, "mode must be public or local", http.StatusBadRequest)
			return
		}
		cfg, token, secret, _ := loadIntegration(db)
		ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
		defer cancel()
		n := npmClient(cfg, secret)
		hosts, err := n.ListProxyHosts(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		var host *npm.ProxyHost
		for i := range hosts {
			if hosts[i].ID == id {
				host = &hosts[i]
				break
			}
		}
		if host == nil {
			http.Error(w, "NPM proxy host not found", http.StatusNotFound)
			return
		}
		if req.Mode == "public" {
			if err := n.UpdateProxyHostAccessList(ctx, id, 0); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"mode": "public", "access_list_id": 0})
			return
		}
		local, err := findLocalAccessList(ctx, n)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if err := ensureAccessListWarp(ctx, n, local, requiredWarpNetworks(ctx, dockerCli)); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if err := n.UpdateProxyHostAccessList(ctx, id, local.ID); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		cf := cfClient(cfg, token)
		unpublished := []string{}
		internalDNS := map[string]string{}
		internalWarnings := []string{}
		password := loadAdGuardPassword(db)
		for _, domain := range host.DomainNames {
			if changed, err := unpublishIngress(ctx, cf, domain); err == nil && changed {
				unpublished = append(unpublished, domain)
			}
			if _, err := cf.DeleteCNAME(ctx, domain, cfg.TunnelID+".cfargotunnel.com"); err != nil {
				// The access list is already local; report the DNS issue without reverting.
				writeJSON(w, http.StatusOK, map[string]any{
					"mode": "local", "access_list_id": local.ID,
					"unpublished": unpublished, "warning": err.Error(),
				})
				return
			}
			if adguardConfigured(cfg, password) {
				status, message := applyAdGuardRewrite(ctx, cfg, password, domain, cfg.AdGuardAnswer, true, false, true)
				internalDNS[domain] = status
				if message != "" {
					internalWarnings = append(internalWarnings, domain+": "+message)
				}
			}
		}
		response := map[string]any{
			"mode": "local", "access_list_id": local.ID, "unpublished": unpublished,
			"internal_dns": internalDNS,
		}
		if len(internalWarnings) > 0 {
			response["warning"] = strings.Join(internalWarnings, "; ")
		}
		writeJSON(w, http.StatusOK, response)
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
		if err := ensureAccessListWarp(ctx, n, list, networks); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		updated, _ := n.GetAccessList(ctx, id)
		writeJSON(w, http.StatusOK, map[string]any{"access_list": updated, "required_networks": networks})
	})
}

func applyAdGuardRewrite(ctx context.Context, cfg integrationConfig, password, domain, answer string, enabled, force, createOnly bool) (string, string) {
	if strings.TrimSpace(domain) == "" || strings.TrimSpace(answer) == "" {
		return "error", "AdGuard rewrite domain and answer must be configured"
	}
	client := adguardClient(cfg, password)
	rewrites, err := client.ListRewrites(ctx)
	if err != nil {
		return "error", err.Error()
	}
	var existing *adguard.Rewrite
	for i := range rewrites {
		if strings.EqualFold(rewrites[i].Domain, domain) {
			existing = &rewrites[i]
			break
		}
	}
	if existing == nil {
		if err := client.AddRewrite(ctx, domain, answer, enabled); err != nil {
			return "error", err.Error()
		}
		if enabled {
			return "created", ""
		}
		return "created-disabled", ""
	}
	if !strings.EqualFold(existing.Answer, answer) {
		if !force || createOnly {
			return "conflict", fmt.Sprintf("AdGuard rewrite already points %s to %s", domain, existing.Answer)
		}
		if err := client.DeleteRewrite(ctx, existing.Domain, existing.Answer); err != nil {
			return "error", err.Error()
		}
		if err := client.AddRewrite(ctx, domain, answer, enabled); err != nil {
			return "error", err.Error()
		}
		return "replaced", ""
	}
	if existing.Enabled == enabled {
		return "unchanged", ""
	}
	if createOnly {
		if !existing.Enabled {
			return "disabled", "AdGuard rewrite exists but is disabled"
		}
		return "unchanged", ""
	}
	if err := client.DeleteRewrite(ctx, existing.Domain, existing.Answer); err != nil {
		return "error", err.Error()
	}
	if err := client.AddRewrite(ctx, domain, answer, enabled); err != nil {
		return "error", err.Error()
	}
	if enabled {
		return "enabled", ""
	}
	return "disabled", ""
}

func deleteAdGuardRewrite(ctx context.Context, cfg integrationConfig, password, domain, answer string) (bool, error) {
	client := adguardClient(cfg, password)
	rewrites, err := client.ListRewrites(ctx)
	if err != nil {
		return false, err
	}
	for _, rewrite := range rewrites {
		if !strings.EqualFold(rewrite.Domain, domain) {
			continue
		}
		if strings.TrimSpace(answer) != "" && !strings.EqualFold(rewrite.Answer, answer) {
			continue
		}
		if err := client.DeleteRewrite(ctx, rewrite.Domain, rewrite.Answer); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}

func findLocalAccessList(ctx context.Context, n *npm.Client) (*npm.AccessList, error) {
	lists, err := n.ListAccessLists(ctx)
	if err != nil {
		return nil, err
	}
	for _, list := range lists {
		if strings.EqualFold(list.Name, "Local Only") {
			return n.GetAccessList(ctx, list.ID)
		}
	}
	return nil, fmt.Errorf("NPM access list 'Local Only' not found")
}

func ensureAccessListWarp(ctx context.Context, n *npm.Client, list *npm.AccessList, networks []string) error {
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
	return n.UpdateAccessList(ctx, list)
}

func pickCertificate(ctx context.Context, n *npm.Client, zone string) (int, error) {
	certs, err := n.ListCertificates(ctx)
	if err != nil {
		return 0, err
	}
	wildcard := "*." + strings.ToLower(zone)
	for _, cert := range certs {
		for _, domain := range cert.DomainNames {
			if strings.EqualFold(domain, wildcard) || strings.EqualFold(domain, strings.ToLower(zone)) {
				return cert.ID, nil
			}
		}
	}
	return 0, fmt.Errorf("no wildcard certificate found for %s", zone)
}

func validZoneHost(domain, zone string) bool {
	domain = strings.ToLower(strings.TrimSpace(domain))
	zone = strings.ToLower(strings.TrimSpace(zone))
	if domain == "" || zone == "" {
		return false
	}
	suffix := "." + zone
	if !strings.HasSuffix(domain, suffix) {
		return false
	}
	label := strings.TrimSuffix(domain, suffix)
	return !strings.Contains(label, ".") && serviceNameRE.MatchString(label)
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
	// Docker is unavailable or the expected networks do not exist: do not
	// invent subnets. The access list must be configured from the real
	// Docker network inspection instead.
	return nil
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
	adguardPassword := loadAdGuardPassword(db)
	adguardOK := adguardConfigured(cfg, adguardPassword)
	adguardError := ""
	rewritesByDomain := map[string]adguard.Rewrite{}
	if adguardOK {
		if rewrites, err := adguardClient(cfg, adguardPassword).ListRewrites(ctx); err != nil {
			adguardError = err.Error()
		} else {
			for _, rewrite := range rewrites {
				rewritesByDomain[strings.ToLower(rewrite.Domain)] = rewrite
			}
		}
	}

	dnsByName := map[string]cloudflare.DNSRecord{}
	for _, record := range records {
		key := strings.ToLower(record.Name)
		if _, ok := dnsByName[key]; !ok || strings.EqualFold(record.Type, "CNAME") {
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
			internalDNS := "unconfigured"
			if adguardOK {
				switch rewrite, ok := rewritesByDomain[strings.ToLower(domain)]; {
				case adguardError != "":
					internalDNS = "error"
				case !ok:
					internalDNS = "missing"
				case !strings.EqualFold(rewrite.Answer, cfg.AdGuardAnswer):
					internalDNS = "different"
				case !rewrite.Enabled:
					internalDNS = "disabled"
				default:
					internalDNS = "ok"
				}
			}
			domainRows = append(domainRows, map[string]any{
				"domain": domain, "dns": dnsStatus, "tunnel": tunnelStatus, "service": service,
				"internal_dns": internalDNS,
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
		"adguard_dns": cfg.AdGuardDNS, "adguard_answer": cfg.AdGuardAnswer,
		"adguard_configured": adguardOK, "adguard_error": adguardError,
		"zone_name": cfg.ZoneName, "target": target,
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
	state := map[string]any{
		"profiles": profiles, "overlaps": overlaps,
		"required_networks": requiredWarpNetworks(ctx, dockerCli),
		"adguard_dns":       adguardDNS,
	}
	sso, ssoErr := cf.GetWARPSSO(ctx)
	if ssoErr != nil {
		state["sso_error"] = ssoErr.Error()
	} else {
		state["sso"] = sso
	}
	return state, nil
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
