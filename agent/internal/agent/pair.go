package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"
)

// PairOptions are the inputs to Pair.
type PairOptions struct {
	Server string // e.g. http://192.168.1.10:4267
	Code   string // pairing code from the Hamstr web UI
	Name   string // optional; defaults to the hostname
}

type pairRequest struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Hostname string `json:"hostname"`
}

type pairResponse struct {
	Device struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"device"`
	Credentials struct {
		Username           string `json:"username"`
		Token              string `json:"token"`
		RepositoryPassword string `json:"repository_password"`
		RepositoryPath     string `json:"repository_path"`
	} `json:"credentials"`
	InstanceID string `json:"instance_id"`
}

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// NormalizeServer checks and cleans the server address.
func NormalizeServer(s string) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%q is not a server address; use the full address, like http://192.168.1.10:4267", s)
	}
	if u.Path != "" || u.RawQuery != "" {
		return "", fmt.Errorf("use only the server address, without a path: %s://%s", u.Scheme, u.Host)
	}
	return s, nil
}

// Platform is the platform name the server expects.
func Platform() string {
	switch runtime.GOOS {
	case "darwin":
		return "macos"
	case "windows", "linux":
		return runtime.GOOS
	default:
		return "other"
	}
}

// Hostname returns a tidy hostname ("Adas-MacBook-Air", not "...local").
func Hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(h, ".local")
}

// Pair exchanges a pairing code for device credentials and returns a new
// config. The caller saves it.
func Pair(ctx context.Context, opt PairOptions) (*Config, error) {
	server, err := NormalizeServer(opt.Server)
	if err != nil {
		return nil, err
	}
	host := Hostname()
	name := strings.TrimSpace(opt.Name)
	if name == "" {
		name = host
	}
	if name == "" {
		name = "My computer"
	}

	body, _ := json.Marshal(pairRequest{Code: opt.Code, Name: name, Platform: Platform(), Hostname: host})
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute) // the server creates the repository
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server+"/api/v1/devices/pair", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't reach Hamstr at %s: %w", server, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != http.StatusCreated {
		var e apiError
		if json.Unmarshal(raw, &e) == nil && e.Error.Message != "" {
			return nil, errors.New(e.Error.Message)
		}
		return nil, fmt.Errorf("pairing failed: the server answered %s; is %s a Hamstr server?", resp.Status, server)
	}

	var pr pairResponse
	if err := json.Unmarshal(raw, &pr); err != nil {
		return nil, fmt.Errorf("unexpected answer from the server: %w", err)
	}
	c := pr.Credentials
	if pr.Device.ID == "" || c.Token == "" || c.RepositoryPassword == "" || !strings.HasPrefix(c.RepositoryPath, "/") {
		return nil, errors.New("the server's answer is missing device credentials")
	}

	return &Config{
		Server:             server,
		InstanceID:         pr.InstanceID,
		DeviceID:           pr.Device.ID,
		DeviceName:         pr.Device.Name,
		Hostname:           host,
		Username:           currentUser(),
		Token:              c.Token,
		RepositoryPassword: c.RepositoryPassword,
		RepositoryPath:     c.RepositoryPath,
		PairedAt:           time.Now().UTC().Truncate(time.Second),
	}, nil
}
