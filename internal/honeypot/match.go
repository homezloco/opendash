package honeypot

import (
	"net/url"
	"regexp"
	"strings"
)

// Trap-path allowlist. Only paths matched here are claimed by the trap —
// there is deliberately no wildcard fallback, so a real route added later
// (or the SPA's own pages) can never be swallowed. Bare "/" and "/admin"
// are NOT trap paths; only named probe paths below are claimed.

var (
	reEnv         = regexp.MustCompile(`^/\.env(\.|~|$)`)
	reWPConfigSrc = regexp.MustCompile(`^/wp-config\.(txt|php\.(bak|old|save|orig|swp)|php~|zip|tar|gz)`)
	reBackupSQL   = regexp.MustCompile(`^/(backup|dump|db|database)[-_\w]*\.sql(\.gz)?$`)
	reSecrets403  = regexp.MustCompile(`^/(backup|dump|db_backup|database|credentials|secrets|server-status|server-info|info|shell|console_jmx|\.ds_store|id_rsa|\.ssh|\.aws|\.docker|\.well-known|_ignition|_debugbar|telescope|horizon|vendor/)`)
	reXMLRPCSub   = regexp.MustCompile(`^/[\w-]+/xmlrpc\.php$`)
	reWPSubdir    = regexp.MustCompile(`^/(blog|site|web|new|old|test|wp|cms|demo|shop)/(wp-(login|admin|content|includes|json)|xmlrpc\.php|wp-[a-z-]+\.php|readme\.html|license\.txt)`)
	reWPMiscPHP   = regexp.MustCompile(`^/wp-[a-z-]+\.php`)
	reInstallPHP  = regexp.MustCompile(`/(install|setup)\.php$`)
)

func safeDecode(p string) string {
	if d, err := url.PathUnescape(p); err == nil {
		return d
	}
	return p
}

// MatchPath maps a request path to a trap surface, or returns nil to let the
// request fall through to the real handlers. It checks the raw path AND its
// percent-decoded forms — scanners request /%2eenv and /%252eenv style
// encodings specifically to bypass naive blocklists. (net/http has already
// decoded once into r.URL.Path, so callers may pass that directly.)
func MatchPath(rawPath string) *Match {
	candidates := []string{rawPath}
	cur := rawPath
	for i := 0; i < 2; i++ {
		next := safeDecode(cur)
		if next == cur {
			break
		}
		candidates = append(candidates, next)
		cur = next
	}
	for _, path := range candidates {
		if m := matchDecoded(path); m != nil {
			return m
		}
	}
	return nil
}

func matchDecoded(path string) *Match {
	// Collapse leading slashes — /%2f%2eenv decodes to //.env.
	p := path
	for strings.HasPrefix(p, "//") {
		p = p[1:]
	}
	p = strings.ToLower(p)

	m := func(surface Surface, kind SurfaceKind) *Match { return &Match{Surface: surface, Kind: kind} }

	// --- secrets / files (bait content, no login flow) ---
	switch {
	case reEnv.MatchString(p), p == "/.env", p == "/env", p == "/_environment":
		return m(SurfaceSecrets, KindEnv)
	case p == "/.git/config", p == "/.git/head":
		return m(SurfaceSecrets, KindGit)
	case strings.Contains(p, "phpinfo"), strings.HasPrefix(p, "/_profiler"):
		return m(SurfaceSecrets, KindPHPInfo)
	case p == "/error_log", p == "/error.log", strings.HasSuffix(p, "/error_log"):
		return m(SurfaceSecrets, KindErrorLog)
	case reWPConfigSrc.MatchString(p), p == "/wp-config-sample.php":
		// wp-config.php itself "executes" (handled by the wp-*.php rule
		// below); only leaked backup/source variants serve source.
		return m(SurfaceSecrets, KindWPConfigSrc)
	case p == "/actuator" || strings.HasPrefix(p, "/actuator/"):
		return m(SurfaceSecrets, KindActuator)
	case strings.HasPrefix(p, "/_cat/"):
		return m(SurfaceSecrets, KindESCat)
	case strings.HasPrefix(p, "/solr/"):
		return m(SurfaceSecrets, KindSolr)
	case p == "/.npmrc":
		return m(SurfaceSecrets, KindNpmrc)
	case p == "/pip.conf", p == "/.pypirc":
		return m(SurfaceSecrets, KindPipConf)
	case reBackupSQL.MatchString(p):
		return m(SurfaceSecrets, KindBackupSQL)
	case reSecrets403.MatchString(p):
		return m(SurfaceSecrets, KindSecrets403)
	}

	// --- wordpress ---
	switch {
	case p == "/xmlrpc.php" || reXMLRPCSub.MatchString(p):
		return m(SurfaceWordpress, "")
	case reWPSubdir.MatchString(p):
		// Subdirectory WP installs — scanners probe /blog/, /site/, /new/…
		return m(SurfaceWordpress, "")
	case p == "/wp-login.php" || p == "/wp-login" || strings.HasPrefix(p, "/wordpress/wp-login"):
		return m(SurfaceWordpress, "")
	case p == "/wp-admin" || strings.HasPrefix(p, "/wp-admin/") || strings.HasPrefix(p, "/wordpress/wp-admin"):
		return m(SurfaceWordpress, "")
	case strings.HasPrefix(p, "/wp-json") || strings.HasPrefix(p, "/wordpress/wp-json"):
		return m(SurfaceWordpress, "")
	case strings.HasPrefix(p, "/wp-content") || strings.HasPrefix(p, "/wp-includes") ||
		reWPMiscPHP.MatchString(p) || p == "/readme.html" || p == "/license.txt" ||
		strings.HasPrefix(p, "/wordpress/"):
		return m(SurfaceWordpress, "")
	}

	// --- phpMyAdmin → folded into generic admin login theatre ---
	if p == "/phpmyadmin" || strings.HasPrefix(p, "/phpmyadmin/") ||
		strings.HasPrefix(p, "/pma") || strings.HasPrefix(p, "/myadmin") ||
		strings.HasPrefix(p, "/adminer") || strings.HasPrefix(p, "/dbadmin") ||
		strings.HasPrefix(p, "/sqladmin") || strings.HasPrefix(p, "/websql") {
		return m(SurfaceAdmin, "")
	}

	// --- generic admin console ---
	// NOTE: "/admin" itself is deliberately not claimed — only named probe
	// paths below, never the bare path or a prefix wildcard.
	if p == "/administrator" || strings.HasPrefix(p, "/administrator/") ||
		p == "/admin/config" || p == "/admin/setup" || p == "/admin/login" ||
		p == "/debug" || p == "/uploads" || strings.HasPrefix(p, "/uploads/") ||
		strings.HasPrefix(p, "/manager/") || strings.HasPrefix(p, "/boaform") ||
		strings.HasPrefix(p, "/cgi-bin/") || strings.HasPrefix(p, "/vendor/phpunit") ||
		p == "/jmx-console" || strings.HasPrefix(p, "/jmx-console/") ||
		p == "/hudson" || strings.HasPrefix(p, "/hudson/") ||
		p == "/console" || strings.HasPrefix(p, "/dana-") ||
		p == "/hnap1" || p == "/login.cgi" ||
		strings.HasPrefix(p, "/owa/") || strings.HasPrefix(p, "/ecp/") ||
		strings.HasPrefix(p, "/remote/") || strings.HasPrefix(p, "/global-protect/") ||
		strings.HasPrefix(p, "/vpn") || strings.HasPrefix(p, "/sslvpn") ||
		strings.HasPrefix(p, "/grafana") || strings.HasPrefix(p, "/prometheus") ||
		strings.HasPrefix(p, "/kibana") || strings.HasPrefix(p, "/zabbix") ||
		strings.HasPrefix(p, "/nagios") || strings.HasPrefix(p, "/jenkins") ||
		p == "/script" || strings.HasPrefix(p, "/docker/") ||
		strings.HasPrefix(p, "/portainer") || reInstallPHP.MatchString(p) {
		return m(SurfaceAdmin, "")
	}

	return nil
}

// WPPathClass classifies a matched WordPress path for handler dispatch —
// subdirectory installs (/blog/wp-login.php) resolve the same as root-level
// paths.
type WPPathClass string

const (
	WPClassXMLRPC  WPPathClass = "xmlrpc"
	WPClassWPJSON  WPPathClass = "wp-json"
	WPClassLogin   WPPathClass = "wp-login"
	WPClassAdmin   WPPathClass = "wp-admin"
	WPClassGeneric WPPathClass = "generic"
)

var (
	reXMLRPCEnd  = regexp.MustCompile(`(^|/)xmlrpc\.php$`)
	reWPJSONPath = regexp.MustCompile(`(^|/)wp-json(/|$)`)
	reLoginEnd   = regexp.MustCompile(`(^|/)wp-login(\.php)?$`)
	reAdminPath  = regexp.MustCompile(`(^|/)wp-admin(/|$)`)
)

func ClassifyWPPath(path string) WPPathClass {
	switch {
	case reXMLRPCEnd.MatchString(path):
		return WPClassXMLRPC
	case reWPJSONPath.MatchString(path):
		return WPClassWPJSON
	case reLoginEnd.MatchString(path):
		return WPClassLogin
	case reAdminPath.MatchString(path):
		return WPClassAdmin
	}
	return WPClassGeneric
}
