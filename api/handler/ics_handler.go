package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxCalendarICSSize = 10 << 20 // 10 MiB

// GetCalendarICS retrieves a remote ICS feed for browser clients. The browser
// calls this same-origin endpoint, so the calendar provider's CORS policy does
// not prevent the plugin from reading the feed.
func GetCalendarICS(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		URL string `json:"url"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	if err := decoder.Decode(&payload); err != nil {
		http.Error(w, "Ungültige Kalender-Anfrage", http.StatusBadRequest)
		return
	}

	calendarURL, err := validateCalendarURL(payload.URL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	client := newCalendarHTTPClient()
	defer client.CloseIdleConnections()
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, calendarURL.String(), nil)
	if err != nil {
		http.Error(w, "Kalender-URL konnte nicht angefragt werden", http.StatusBadRequest)
		return
	}
	request.Header.Set("Accept", "text/calendar, text/plain;q=0.9, */*;q=0.1")
	request.Header.Set("User-Agent", "smartMirror-calendar/1.0")

	response, err := client.Do(request)
	if err != nil {
		http.Error(w, "Kalender konnte beim Anbieter nicht geladen werden", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		http.Error(w, fmt.Sprintf("Kalenderanbieter antwortete mit HTTP %d", response.StatusCode), http.StatusBadGateway)
		return
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxCalendarICSSize+1))
	if err != nil {
		http.Error(w, "Kalenderantwort konnte nicht gelesen werden", http.StatusBadGateway)
		return
	}
	if len(body) > maxCalendarICSSize {
		http.Error(w, "Kalenderdatei ist zu groß", http.StatusBadGateway)
		return
	}

	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func validateCalendarURL(rawURL string) (*url.URL, error) {
	calendarURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || calendarURL.Scheme != "https" || calendarURL.Hostname() == "" {
		return nil, fmt.Errorf("Kalender-URL muss eine gültige HTTPS-Adresse sein")
	}
	if calendarURL.User != nil {
		return nil, fmt.Errorf("Benutzername und Passwort in der Kalender-URL sind nicht erlaubt")
	}
	if port := calendarURL.Port(); port != "" && port != "443" {
		return nil, fmt.Errorf("Kalender-URLs dürfen nur HTTPS auf Port 443 verwenden")
	}
	calendarURL.Fragment = ""
	return calendarURL, nil
}

func newCalendarHTTPClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = dialPublicHTTPS

	return &http.Client{
		Transport: transport,
		Timeout:   20 * time.Second,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("zu viele Weiterleitungen")
			}
			if request.URL.Scheme != "https" || request.URL.Hostname() == "" || request.URL.User != nil {
				return fmt.Errorf("unsichere Weiterleitung abgelehnt")
			}
			if port := request.URL.Port(); port != "" && port != "443" {
				return fmt.Errorf("Weiterleitung auf einen nicht erlaubten Port abgelehnt")
			}
			return nil
		},
	}
}

// dialPublicHTTPS resolves and validates the destination on each connection,
// including redirects, to keep the endpoint from reaching private host services.
func dialPublicHTTPS(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if port != strconv.Itoa(443) {
		return nil, fmt.Errorf("only HTTPS port 443 is allowed")
	}

	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("host has no IP addresses")
	}

	for _, candidate := range ips {
		if !isPublicIP(candidate.IP) {
			return nil, fmt.Errorf("calendar host resolved to a non-public IP address")
		}
	}

	dialer := net.Dialer{Timeout: 10 * time.Second}
	var lastErr error
	for _, candidate := range ips {
		connection, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(candidate.IP.String(), port))
		if dialErr == nil {
			return connection, nil
		}
		lastErr = dialErr
	}
	return nil, lastErr
}

func isPublicIP(ip net.IP) bool {
	return ip != nil &&
		ip.IsGlobalUnicast() &&
		!ip.IsPrivate() &&
		!ip.IsLoopback() &&
		!ip.IsLinkLocalUnicast() &&
		!ip.IsLinkLocalMulticast() &&
		!ip.IsMulticast() &&
		!ip.IsUnspecified()
}
