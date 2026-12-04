package network

import (
	"net"
	"net/http"
	"net/url"
	"path"
	"reflect"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http/httpproxy"
)

const systemProxyTTL = 3 * time.Second

var (
	readSystemProxy      = systemProxy
	defaultSystemProxyPC = reflect.ValueOf(systemProxy).Pointer()
	defaultTransportOnce = sync.OnceValue(Transport)
)

var sysProxyCache struct {
	mu      sync.RWMutex
	server  string
	bypass  string
	expires time.Time
}

type envProxyKey struct {
	httpProxy  string
	httpsProxy string
	noProxy    string
	cgi        bool
}

var envProxyCache struct {
	mu  sync.RWMutex
	key envProxyKey
	fn  func(*url.URL) (*url.URL, error)
}

type sysProxyResolvedKey struct {
	noProxy string
	server  string
	bypass  string
	cgi     bool
}

type compiledSystemProxy struct {
	httpFunc    func(*url.URL) (*url.URL, error)
	httpsFunc   func(*url.URL) (*url.URL, error)
	bypassRules []string
}

var resolvedProxyCache struct {
	mu       sync.RWMutex
	key      sysProxyResolvedKey
	compiled *compiledSystemProxy
}

// DefaultTransport returns a process-wide shared HTTP transport configured with
// desktop proxy awareness and higher per-host idle connection reuse.
func DefaultTransport() *http.Transport {
	return defaultTransportOnce()
}

// Transport keeps Go's HTTP implementation while honoring the desktop user's
// configured proxy. Explicit environment proxy settings retain precedence.
func Transport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = 128
	t.MaxIdleConnsPerHost = 16
	t.Proxy = requestProxy
	return t
}

func cachedSystemProxy() (string, string) {
	if reflect.ValueOf(readSystemProxy).Pointer() != defaultSystemProxyPC {
		return readSystemProxy()
	}
	now := time.Now()
	sysProxyCache.mu.RLock()
	if now.Before(sysProxyCache.expires) {
		server, bypass := sysProxyCache.server, sysProxyCache.bypass
		sysProxyCache.mu.RUnlock()
		return server, bypass
	}
	sysProxyCache.mu.RUnlock()

	server, bypass := readSystemProxy()
	sysProxyCache.mu.Lock()
	sysProxyCache.server, sysProxyCache.bypass = server, bypass
	sysProxyCache.expires = time.Now().Add(systemProxyTTL)
	sysProxyCache.mu.Unlock()
	return server, bypass
}

func compileProxyFunc(selected string, env *httpproxy.Config) func(*url.URL) (*url.URL, error) {
	if selected == "" {
		return nil
	}
	// A Windows HTTPS mapping is normally an HTTP CONNECT proxy, not an
	// HTTPS connection to the proxy itself. Preserve an explicitly given scheme.
	if !strings.Contains(selected, "://") {
		selected = "http://" + selected
	}
	config := httpproxy.Config{HTTPProxy: selected, HTTPSProxy: selected, NoProxy: env.NoProxy, CGI: env.CGI}
	return config.ProxyFunc()
}

func parseBypassRules(bypass string) []string {
	if bypass == "" {
		return nil
	}
	var rules []string
	for _, entry := range strings.Split(bypass, ";") {
		pattern := strings.ToLower(strings.TrimSpace(entry))
		if pattern != "" {
			rules = append(rules, pattern)
		}
	}
	return rules
}

func envProxyFuncFor(env *httpproxy.Config) func(*url.URL) (*url.URL, error) {
	key := envProxyKey{
		httpProxy:  env.HTTPProxy,
		httpsProxy: env.HTTPSProxy,
		noProxy:    env.NoProxy,
		cgi:        env.CGI,
	}
	envProxyCache.mu.RLock()
	if envProxyCache.fn != nil && envProxyCache.key == key {
		fn := envProxyCache.fn
		envProxyCache.mu.RUnlock()
		return fn
	}
	envProxyCache.mu.RUnlock()

	fn := env.ProxyFunc()
	envProxyCache.mu.Lock()
	envProxyCache.key = key
	envProxyCache.fn = fn
	envProxyCache.mu.Unlock()
	return fn
}

func compiledSystemProxyFor(env *httpproxy.Config, server, bypass string) *compiledSystemProxy {
	key := sysProxyResolvedKey{
		noProxy: env.NoProxy,
		server:  server,
		bypass:  bypass,
		cgi:     env.CGI,
	}
	resolvedProxyCache.mu.RLock()
	if resolvedProxyCache.compiled != nil && resolvedProxyCache.key == key {
		c := resolvedProxyCache.compiled
		resolvedProxyCache.mu.RUnlock()
		return c
	}
	resolvedProxyCache.mu.RUnlock()

	c := &compiledSystemProxy{
		bypassRules: parseBypassRules(bypass),
	}
	if server != "" {
		httpSel := proxyServer(server, "http")
		httpsSel := proxyServer(server, "https")
		c.httpFunc = compileProxyFunc(httpSel, env)
		if httpsSel == httpSel {
			c.httpsFunc = c.httpFunc
		} else {
			c.httpsFunc = compileProxyFunc(httpsSel, env)
		}
	}
	resolvedProxyCache.mu.Lock()
	resolvedProxyCache.key = key
	resolvedProxyCache.compiled = c
	resolvedProxyCache.mu.Unlock()
	return c
}

func (c *compiledSystemProxy) resolve(target *url.URL) (*url.URL, error) {
	var fn func(*url.URL) (*url.URL, error)
	switch target.Scheme {
	case "https":
		fn = c.httpsFunc
	case "http":
		fn = c.httpFunc
	default:
		return nil, nil
	}
	if fn == nil || matchBypassRules(target, c.bypassRules) {
		return nil, nil
	}
	return fn(target)
}

func requestProxy(req *http.Request) (*url.URL, error) {
	env := httpproxy.FromEnvironment()
	if hasEnvironmentProxy(req.URL.Scheme, env) {
		return envProxyFuncFor(env)(req.URL)
	}
	server, bypass := cachedSystemProxy()
	return compiledSystemProxyFor(env, server, bypass).resolve(req.URL)
}

func hasEnvironmentProxy(scheme string, env *httpproxy.Config) bool {
	return scheme == "https" && env.HTTPSProxy != "" || scheme == "http" && env.HTTPProxy != ""
}

func proxyFor(target *url.URL, server, bypass string, env *httpproxy.Config) (*url.URL, error) {
	if hasEnvironmentProxy(target.Scheme, env) {
		return env.ProxyFunc()(target)
	}
	if bypassSystemProxy(target, bypass) {
		return nil, nil
	}
	fn := compileProxyFunc(proxyServer(server, target.Scheme), env)
	if fn == nil {
		return nil, nil
	}
	return fn(target)
}

func proxyServer(servers, scheme string) string {
	var fallback string
	for _, entry := range strings.FieldsFunc(servers, func(r rune) bool { return r == ';' || r == ' ' || r == '\t' }) {
		key, value, mapped := strings.Cut(entry, "=")
		if mapped {
			if strings.EqualFold(key, scheme) {
				return value
			}
		} else if fallback == "" {
			fallback = entry
		}
	}
	return fallback
}

func bypassSystemProxy(target *url.URL, bypass string) bool {
	return matchBypassRules(target, parseBypassRules(bypass))
}

func matchBypassRules(target *url.URL, rules []string) bool {
	if len(rules) == 0 {
		return false
	}
	host := strings.ToLower(target.Hostname())
	hostPort := strings.ToLower(target.Host)
	for _, pattern := range rules {
		if pattern == "<local>" {
			if net.ParseIP(host) == nil && !strings.Contains(host, ".") && !strings.Contains(host, ":") {
				return true
			}
			continue
		}
		if matched, _ := path.Match(pattern, host); matched {
			return true
		}
		if matched, _ := path.Match(pattern, hostPort); matched {
			return true
		}
	}
	return false
}
