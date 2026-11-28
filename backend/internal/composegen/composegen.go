// Package composegen generates a docker-compose service definition from a
// container inspection. Shared by the server and the remote agent.
package composegen

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	dockertypes "github.com/docker/docker/api/types"
)

// FromInspect builds a best-effort docker-compose service definition.
func FromInspect(c dockertypes.ContainerJSON) string { return composeFromInspect(c) }

// ProjectFiles reads the ORIGINAL compose file and .env of a container managed by
// "docker compose", using its project labels. hostRoot maps host paths inside the
// container (e.g. "/host" when the host filesystem is mounted read-only).
func ProjectFiles(c dockertypes.ContainerJSON, hostRoot string) (yamlDoc, env string, ok bool) {
	if c.Config == nil || c.Config.Labels == nil {
		return "", "", false
	}
	mapPath := func(p string) string {
		p = strings.TrimSpace(p)
		if hostRoot != "" && strings.HasPrefix(p, "/") {
			return filepath.Join(hostRoot, p)
		}
		return p
	}

	var files []string
	if cf := c.Config.Labels["com.docker.compose.project.config_files"]; cf != "" {
		for _, f := range strings.Split(cf, ",") {
			if f = strings.TrimSpace(f); f != "" {
				files = append(files, f)
			}
		}
	}
	if len(files) == 0 {
		if wd := c.Config.Labels["com.docker.compose.project.working_dir"]; wd != "" {
			for _, name := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
				files = append(files, filepath.Join(wd, name))
			}
		}
	}
	for _, f := range files {
		if b, err := os.ReadFile(mapPath(f)); err == nil {
			yamlDoc = string(b)
			break
		}
	}
	if strings.TrimSpace(yamlDoc) == "" {
		return "", "", false
	}
	if wd := c.Config.Labels["com.docker.compose.project.working_dir"]; wd != "" {
		if b, err := os.ReadFile(filepath.Join(mapPath(wd), ".env")); err == nil {
			env = string(b)
		}
	}
	return yamlDoc, env, true
}

// DetectEnvFile reads the .env sitting next to a compose project's config file.
func DetectEnvFile(c dockertypes.ContainerJSON) string { return detectComposeEnv(c) }

// isNoisyLabel filters labels added by build tools and base images, which are
// not part of the service definition the user wrote.
func isNoisyLabel(key string) bool {
	switch {
	case key == "io.buildah.version",
		strings.HasPrefix(key, "com.docker.compose."),
		key == "io.container.manager",
		strings.HasPrefix(key, "org.opencontainers.image."),
		strings.HasPrefix(key, "org.systemd.property."),
		strings.HasPrefix(key, "io.buildkit."):
		return true
	}
	return false
}

// isSensitiveEnv reports whether an environment variable name is likely to hold
// a secret, so its value is masked when generating a compose preview.
func isSensitiveEnv(name string) bool {
	u := strings.ToUpper(name)
	for _, s := range []string{"KEY", "SECRET", "TOKEN", "PASSWORD", "PASSWD", "PWD"} {
		if strings.Contains(u, s) {
			return true
		}
	}
	return false
}

// detectComposeEnv tries to read a .env file sitting next to a compose project's
// config file, based on the container's compose labels. Returns "" when not found.
func detectComposeEnv(c dockertypes.ContainerJSON) string {
	if c.Config == nil || c.Config.Labels == nil {
		return ""
	}
	dir := c.Config.Labels["com.docker.compose.project.working_dir"]
	if dir == "" {
		if cf := c.Config.Labels["com.docker.compose.project.config_files"]; cf != "" {
			first := strings.Split(cf, ",")[0]
			dir = filepath.Dir(first)
		}
	}
	if dir == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		return ""
	}
	return string(b)
}

// composeFromInspect builds a best-effort docker-compose service definition from
// a container inspection (image, restart policy, ports, env, mounts).
func containerName(c dockertypes.ContainerJSON) string {
	name := strings.TrimPrefix(c.Name, "/")
	if name == "" {
		name = c.ID
		if len(name) > 12 {
			name = name[:12]
		}
	}
	return name
}

func composeFromInspect(c dockertypes.ContainerJSON) string {
	var b strings.Builder
	b.WriteString("services:\n")
	b.WriteString("  " + containerName(c) + ":\n")
	b.WriteString(serviceBody(c))
	return b.String()
}

// FromStack rebuilds a multi-service compose document from the containers of a
// stack. Used when the stack was deployed by another instance (no stored
// definition locally). serviceOf maps a container to its compose service name.
func FromStack(containers []dockertypes.ContainerJSON, serviceOf func(dockertypes.ContainerJSON) string) string {
	var b strings.Builder
	b.WriteString("services:\n")
	for _, c := range containers {
		name := serviceOf(c)
		if strings.TrimSpace(name) == "" {
			name = containerName(c)
		}
		b.WriteString("  " + name + ":\n")
		b.WriteString(serviceBody(c))
	}
	return b.String()
}

// serviceBody renders the fields of one service (indented for a compose file).
func serviceBody(c dockertypes.ContainerJSON) string {
	service := containerName(c)
	var b strings.Builder
	if c.Config != nil && c.Config.Image != "" {
		b.WriteString("    image: " + c.Config.Image + "\n")
	}
	b.WriteString("    container_name: " + service + "\n")
	if c.HostConfig != nil && c.HostConfig.RestartPolicy.Name != "" {
		b.WriteString("    restart: " + string(c.HostConfig.RestartPolicy.Name) + "\n")
	}

	if c.NetworkSettings != nil && len(c.NetworkSettings.Ports) > 0 {
		var lines []string
		seen := map[string]bool{}
		addLine := func(spec string) {
			if spec == "" || seen[spec] {
				return
			}
			seen[spec] = true
			lines = append(lines, "      - \""+spec+"\"")
		}
		for port, bindings := range c.NetworkSettings.Ports {
			if len(bindings) == 0 {
				addLine(port.Port())
				continue
			}
			for _, bnd := range bindings {
				host := ""
				if bnd.HostIP != "" && bnd.HostIP != "0.0.0.0" && bnd.HostIP != "::" {
					host = bnd.HostIP + ":"
				}
				if bnd.HostPort != "" {
					addLine(host + bnd.HostPort + ":" + port.Port())
				} else {
					addLine(port.Port())
				}
			}
		}
		if len(lines) > 0 {
			sort.Strings(lines)
			b.WriteString("    ports:\n")
			b.WriteString(strings.Join(lines, "\n") + "\n")
		}
	}

	if c.Config != nil && len(c.Config.Env) > 0 {
		var envs []string
		for _, e := range c.Config.Env {
			name := e
			val := ""
			if i := strings.IndexByte(e, '='); i >= 0 {
				name = e[:i]
				val = e[i+1:]
			}
			switch name {
			case "PATH", "HOSTNAME", "HOME", "TERM":
				continue
			}
			if isSensitiveEnv(name) && val != "" {
				val = "***"
			}
			envs = append(envs, "      - \""+name+"="+val+"\"")
		}
		if len(envs) > 0 {
			b.WriteString("    environment:\n")
			b.WriteString(strings.Join(envs, "\n") + "\n")
		}
	}

	// Labels (guard.*, compose metadata, user labels) are part of the container
	// definition and must survive a regenerate/apply cycle. Tooling noise from
	// the base image is skipped to keep the file readable.
	if c.Config != nil && len(c.Config.Labels) > 0 {
		keys := make([]string, 0, len(c.Config.Labels))
		for k := range c.Config.Labels {
			if isNoisyLabel(k) {
				continue
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if len(keys) > 0 {
			b.WriteString("    labels:\n")
			for _, k := range keys {
				b.WriteString("      - \"" + k + "=" + c.Config.Labels[k] + "\"\n")
			}
		}
	}

	// Command / entrypoint, when explicitly set on the container.
	if c.Config != nil && len(c.Config.Cmd) > 0 {
		b.WriteString("    command: [")
		for i, arg := range c.Config.Cmd {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(strconv.Quote(arg))
		}
		b.WriteString("]\n")
	}
	if c.Config != nil && len(c.Config.Entrypoint) > 0 {
		b.WriteString("    entrypoint: [")
		for i, arg := range c.Config.Entrypoint {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(strconv.Quote(arg))
		}
		b.WriteString("]\n")
	}

	if len(c.Mounts) > 0 {
		var vols []string
		for _, m := range c.Mounts {
			switch m.Type {
			case "bind":
				vols = append(vols, "      - \""+m.Source+":"+m.Destination+"\"")
			case "volume":
				vols = append(vols, "      - \""+m.Name+":"+m.Destination+"\"")
			}
		}
		if len(vols) > 0 {
			b.WriteString("    volumes:\n")
			b.WriteString(strings.Join(vols, "\n") + "\n")
		}
	}

	return b.String()
}
