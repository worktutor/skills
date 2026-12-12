package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// The account is only used for explicit online task commands.
type connection struct {
	Origin string `json:"origin"`
	Token  string `json:"token"`
}

func website() (string, error) {
	origin := os.Getenv("WT_URL")
	if origin == "" {
		origin = "https://worktutor.ai"
	}
	if err := checkOrigin(origin); err != nil {
		return "", err
	}
	return strings.TrimSuffix(origin, "/"), nil
}
func siteClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func connectionFile() (string, error) {
	dir, err := wtHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "connection.json"), nil
}

func readConnection() (connection, error) {
	var c connection
	path, err := connectionFile()
	if err != nil {
		return c, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, errors.New("connect your online list with worktutor login first")
		}
		return c, err
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return c, errors.New("check the privacy of the WorkTutor connection file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if json.Unmarshal(data, &c) != nil || checkOrigin(c.Origin) != nil || !tokenFormat.MatchString(c.Token) {
		return c, errors.New("invalid WorkTutor connection")
	}
	return c, nil
}
func connectedServer() (*remote, error) {
	if token := os.Getenv("WT_TOKEN"); token != "" {
		return newRemote(os.Getenv("WT_URL"), token)
	}
	c, err := readConnection()
	if err != nil {
		return nil, err
	}
	if raw := os.Getenv("WT_URL"); raw != "" && strings.TrimSuffix(raw, "/") != c.Origin {
		return nil, errors.New("this connection belongs to a different website")
	}
	return newRemote(c.Origin, c.Token)
}

func storeConnection(c connection) error {
	path, err := connectionFile()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(c)
	err = errors.Join(err, f.Close())
	if err != nil {
		os.Remove(path)
	}
	return err
}

func postConnection(origin, action string, data params, token string) (string, error) {
	b, _ := json.Marshal(data)
	req, err := http.NewRequest("POST", origin+"/api/v1/connection/"+action, bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := siteClient().Do(req)
	if err != nil {
		return "", errors.New("cannot reach WorkTutor. Check your connection and try again")
	}
	defer resp.Body.Close()
	if action == "revoke" && resp.StatusCode == 204 {
		return "", nil
	}
	var result struct{ Token string }
	if action != "exchange" || resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&result) != nil || !tokenFormat.MatchString(result.Token) {
		return "", errors.New("the website did not confirm the connection. Try again")
	}
	return result.Token, nil
}

var tokenFormat = regexp.MustCompile("^wt1_[A-Za-z0-9_-]{43}$")
var codeFormat = regexp.MustCompile("^[A-Za-z0-9_-]{43}$")

func nonce() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func login(args []string) error {
	if len(args) > 0 {
		return errors.New("use worktutor login to connect one online list. Sync is a separate choice")
	}
	origin, err := website()
	if err != nil {
		return err
	}
	path, err := connectionFile()
	if err != nil {
		return err
	}
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		return errors.New("a connection already exists. Use worktutor logout before connecting again")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer l.Close()
	host := l.Addr().String()
	verifier, state := nonce(), nonce()
	digest := sha256.Sum256([]byte(verifier))
	q := url.Values{"challenge": {base64.RawURLEncoding.EncodeToString(digest[:])}, "port": {fmt.Sprint(l.Addr().(*net.TCPAddr).Port)}, "state": {state}}
	result := make(chan error, 1)
	once := make(chan struct{}, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		code := r.URL.Query().Get("code")
		denied := r.URL.Query().Get("error") == "denied"
		if r.Method != "GET" || r.Host != host || r.URL.Path != "/connected" || r.URL.Query().Get("state") != state || (!denied && !codeFormat.MatchString(code)) {
			http.NotFound(w, r)
			return
		}
		select {
		case once <- struct{}{}:
		default:
			http.Error(w, "Already used", 409)
			return
		}
		if denied {
			fmt.Fprintln(w, "No connection made.")
			result <- errors.New("connection cancelled")
			return
		}
		secret, e := postConnection(origin, "exchange", params{"code": code, "verifier": verifier, "port": q.Get("port"), "state": state}, "")
		if e == nil {
			e = storeConnection(connection{origin, secret})
			if e != nil {
				_, _ = postConnection(origin, "revoke", params{}, secret)
			}
		}
		if e != nil {
			http.Error(w, "Could not connect. Return to your terminal.", 400)
		} else {
			fmt.Fprintln(w, "Connected. You can close this tab and return to WorkTutor.")
		}
		result <- e
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 35 * time.Second, MaxHeaderBytes: 8192}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(l) }()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		server.Shutdown(ctx)
	}()
	fmt.Println("Open this address on this computer within five minutes. Approve only your own request.")
	fmt.Println(origin + "/connect?" + q.Encode())
	select {
	case err = <-failed:
		return err
	case <-time.After(5 * time.Minute):
		return errors.New("connection expired. Run worktutor login again")
	case err = <-result:
		if err != nil {
			return err
		}
	}
	fmt.Println("Connected. Use worktutor online list for your online work. Your local list has not moved.")
	fmt.Println("My work:", origin+"/my-work")
	return nil
}
func logout(args []string) error {
	if len(args) != 0 {
		return errors.New("usage: worktutor logout")
	}
	c, err := readConnection()
	if err != nil {
		return err
	}
	if on, _ := syncEnabled(); on {
		if err = setSync(false); err != nil {
			return err
		}
	}
	if _, err = postConnection(c.Origin, "revoke", params{}, c.Token); err != nil {
		return err
	}
	file, err := connectionFile()
	if err != nil {
		return err
	}
	if err = os.Remove(file); err != nil {
		return err
	}
	fmt.Println("Disconnected. Your local tasks are unchanged.")
	return nil
}
