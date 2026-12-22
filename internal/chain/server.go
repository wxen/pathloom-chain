package chain

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/acme/autocert"
)

func issueLocalCert(dir, bundle string, hosts []string) error {
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 125))
	if e != nil {
		return e
	}
	now := time.Now()
	t := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: hosts[0]},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(180 * 24 * time.Hour),
		BasicConstraintsValid: true, IsCA: false, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			t.IPAddresses = append(t.IPAddresses, ip)
		} else {
			t.DNSNames = append(t.DNSNames, h)
		}
	}
	raw, e := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if e != nil {
		return e
	}
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})
	rawKey, e := x509.MarshalPKCS8PrivateKey(key)
	if e != nil {
		return e
	}
	encoded := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: rawKey})
	if e = atomicFile(filepath.Join(bundle, "local.pem"), certificate); e != nil {
		return e
	}
	return atomicFile(filepath.Join(dir, "tls.pem"), append(certificate, encoded...))
}

func listener(addr string, handler http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 25 * time.Second,
		IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16 * 1024, ErrorLog: log.New(io.Discard, "", 0)}
}
func redirectTo(host string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method != "GET" && r.Method != "HEAD") || (!strings.EqualFold(r.Host, host) && !strings.EqualFold(r.Host, host+":80")) {
			http.Error(w, "HTTPS required", 400)
			return
		}
		// Never copy user-supplied Host, path, credentials or query into a redirect.
		w.Header().Set("Location", "https://"+host+"/")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusPermanentRedirect)
	})
}
func (a *App) Serve(ctx context.Context, dir string) error {
	server := listener(a.cfg.Listen, a)
	var plain, local, worker *http.Server
	var httpListener, siteListener, workerListener net.Listener
	var err error
	if a.cfg.ACME {
		host := a.cfg.Hosts[0]
		cache := filepath.Join(dir, "acme")
		if err = privateDir(cache); err != nil {
			return err
		}
		manager := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(host), Cache: autocert.DirCache(cache)}
		server.TLSConfig = manager.TLSConfig()
		plain = listener(":80", manager.HTTPHandler(redirectTo(host)))
		httpListener, err = net.Listen("tcp", plain.Addr)
		if err != nil {
			return err
		}
		defer httpListener.Close()
	} else {
		key, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.pem"), filepath.Join(dir, "tls.pem"))
		if err != nil {
			return err
		}
		for _, h := range a.cfg.Hosts {
			if key.Leaf == nil || key.Leaf.VerifyHostname(h) != nil || time.Now().Before(key.Leaf.NotBefore) || !time.Now().Before(key.Leaf.NotAfter) {
				return errors.New("invalid local certificate, renew before serving")
			}
		}
		server.TLSConfig = &tls.Config{Certificates: []tls.Certificate{key}}
	}
	server.TLSConfig.MinVersion = tls.VersionTLS13
	if a.cfg.Web != nil {
		// CONNECT uses HTTP/1.1 hijacking. Keep ACME validation protocols intact.
		server.Protocols = new(http.Protocols)
		server.Protocols.SetHTTP1(true)
		if a.cfg.ACME {
			server.TLSConfig.NextProtos = []string{"http/1.1", "acme-tls/1"}
		} else {
			server.TLSConfig.NextProtos = []string{"http/1.1"}
		}
	}
	tcp, err := net.Listen("tcp", a.cfg.Listen)
	if err != nil {
		return err
	}
	defer tcp.Close()
	if a.cfg.Role == Site {
		// The state lock is held before removing an old socket. Never unlink non-sockets.
		sock := filepath.Join(dir, "fetch.sock")
		if st, e := os.Lstat(sock); e == nil {
			if st.Mode()&os.ModeSocket == 0 {
				return errors.New("refusing to replace non-socket")
			}
			if e = os.Remove(sock); e != nil {
				return e
			}
		}
		siteListener, err = net.Listen("unix", sock)
		if err != nil {
			return err
		}
		defer siteListener.Close()
		if err = os.Chmod(sock, 0600); err != nil {
			return err
		}
		local = listener("", http.HandlerFunc(a.localFetch))
		if a.cfg.Web != nil && a.cfg.Web.WorkloadSocket {
			path := filepath.Join(dir, "workload.sock")
			if info, e := os.Lstat(path); e == nil {
				if info.Mode()&os.ModeSocket == 0 {
					return errors.New("refusing to replace non-socket")
				}
				if err = os.Remove(path); err != nil {
					return err
				}
			}
			workerListener, err = net.Listen("unix", path)
			if err != nil {
				return err
			}
			defer workerListener.Close()
			if e := os.Chmod(path, 0600); e != nil {
				return e
			}
			worker = listener("", http.HandlerFunc(a.workloadHandler))
		}
	}
	// Stop accepting work on all listeners before the state lock is released.
	var gate sync.RWMutex
	work, stop := context.WithCancel(ctx)
	defer stop()
	for _, srv := range []*http.Server{server, plain, local, worker} {
		if srv == nil {
			continue
		}
		next := srv.Handler
		srv.BaseContext = func(net.Listener) context.Context { return work }
		srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gate.RLock()
			defer gate.RUnlock()
			if work.Err() != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	go a.expireTransientState(work)
	failed := make(chan error, 5)
	if a.nodes != nil {
		deviceAddr, _, _ := net.SplitHostPort(a.cfg.Listen)
		devices, listenErr := net.Listen("tcp", net.JoinHostPort(deviceAddr, fmt.Sprint(a.nodes.port)))
		if listenErr != nil {
			return listenErr
		}
		defer devices.Close()
		front := server.TLSConfig.Clone()
		front.NextProtos = nil
		go func() { failed <- a.serveDevices(work, devices, front) }()
		go a.nodes.maintain(work)
	}
	if worker != nil {
		go func() { failed <- worker.Serve(workerListener) }()
	}
	go func() { failed <- server.ServeTLS(tcp, "", "") }()
	if plain != nil {
		go func() { failed <- plain.Serve(httpListener) }()
	}
	if local != nil {
		go func() { failed <- local.Serve(siteListener) }()
	}
	select {
	case <-ctx.Done():
	case err = <-failed:
	}
	stop()
	closing, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	var drains sync.WaitGroup
	for _, s := range []*http.Server{server, plain, local, worker} {
		if s != nil {
			drains.Go(func() {
				if e := s.Shutdown(closing); e != nil {
					_ = s.Close()
				}
			})
		}
	}
	drains.Wait()
	gate.Lock()
	gate.Unlock()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
func (a *App) localFetch(w http.ResponseWriter, r *http.Request) {
	safeHeaders(w.Header())
	if r.Host != "pathloom.localhost" || r.URL.Path != "/fetch" || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" {
		fail(w, 403, errDenied)
		return
	}
	var in readInput
	if parse(r, &in) != nil {
		reject(w, errInvalid)
		return
	}
	out, e := a.read(r.Context(), in)
	if e != nil {
		reject(w, e)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("Pathloom-Action", out.Match.Action)
	w.WriteHeader(200)
	_, _ = w.Write(out.Body)
}

// Fetch uses a user-only Unix socket. The browser administration credential is
// not required by managed programs on this host and is never returned here.
func Fetch(ctx context.Context, dir, site string, port int, domain string, out io.Writer) error {
	if !filepath.IsAbs(dir) {
		return errInvalid
	}
	raw, e := json.Marshal(readInput{Target{site, port}, domain})
	if e != nil {
		return e
	}
	socket := filepath.Join(dir, "fetch.sock")
	t := &http.Transport{Proxy: nil, DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", socket)
		}}
	client := &http.Client{Transport: t, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := http.NewRequestWithContext(ctx, "POST", "http://pathloom.localhost/fetch", bytes.NewReader(raw))
	if e != nil {
		return e
	}
	r.Header.Set("Content-Type", "application/json")
	res, e := client.Do(r)
	if e != nil {
		return errors.New("cannot reach the local controller")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("controller refused the request (HTTP %d)", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, MaxBody+1))
	if e != nil || len(b) > MaxBody {
		return errOffline
	}
	_, e = out.Write(b)
	return e
}

func RenewLocal(c Config, dir, bundle string) error {
	if e := c.validate(); e != nil {
		return e
	}
	if c.ACME {
		return errors.New("ACME renews automatically")
	}
	if e := privateDir(dir); e != nil {
		return e
	}
	if e := checkBundle(dir, bundle); e != nil {
		return e
	}
	v, e := openVault(dir, c)
	if e != nil {
		return e
	}
	defer v.lock.Close()
	if e = os.Mkdir(bundle, 0700); e != nil {
		return e
	}
	return issueLocalCert(dir, bundle, c.Hosts)
}

func (a *App) expireTransientState(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := a.now()
			a.measurements.view(now)
			a.transfers.expire(now.Unix(), "")
			a.auth.mu.Lock()
			for id, b := range a.auth.rates {
				if now.Sub(b.Start) >= 15*time.Minute {
					delete(a.auth.rates, id)
				}
			}
			for id, s := range a.auth.sessions {
				if expired(s, now) {
					delete(a.auth.sessions, id)
				}
			}
			a.auth.mu.Unlock()
		}
	}
}
