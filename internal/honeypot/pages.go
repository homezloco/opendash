package honeypot

// Static theatre for the honeypot — believable HTML/content for each fake
// surface. Everything here is inert: no real data, no executable paths, no
// links off the trap. Where attacker input is reflected (login errors), it
// is HTML-escaped via esc().

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
)

func esc(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return r.Replace(s)
}

// --- WordPress ---------------------------------------------------------------

func WPLoginPage(errMsg string) string {
	errorHTML := ""
	if errMsg != "" {
		errorHTML = "\t<div id=\"login_error\">\t<strong>Error:</strong> " + esc(errMsg) + "<br></div>\n"
	}
	return `<!DOCTYPE html>
<html lang="en-US">
<head>
<meta http-equiv="Content-Type" content="text/html; charset=UTF-8">
<title>Log In &lsaquo; WP Site &#8212; WordPress</title>
<meta name="robots" content="noindex, nofollow">
<style>
body.login{background:#f0f0f1;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Oxygen-Sans,Ubuntu,Cantarell,"Helvetica Neue",sans-serif}
.login h1 a{background:#2271b1;width:84px;height:84px;display:block;margin:0 auto;border-radius:8px;color:#fff;text-decoration:none;text-align:center;line-height:84px;font-size:13px}
.login form{margin-top:20px;background:#fff;border:1px solid #c3c4c7;padding:26px 24px;box-shadow:0 1px 3px rgba(0,0,0,.04)}
#login{width:320px;margin:7% auto 0}
label{color:#3c434a;font-size:14px}
.input{width:100%;padding:6px 8px;margin:4px 0 16px;border:1px solid #8c8f94;font-size:18px;box-sizing:border-box}
.button-primary{background:#2271b1;border:1px solid #2271b1;color:#fff;padding:6px 12px;font-size:14px;float:right;cursor:pointer}
#login_error{border-left:4px solid #d63638;background:#fff;padding:12px;margin:0 0 16px;box-shadow:0 1px 1px rgba(0,0,0,.04)}
.forgetmenot{font-size:13px;color:#646970}
#nav,#backtoblog{margin-top:16px;font-size:13px}
#nav a,#backtoblog a{color:#3c434a}
</style>
</head>
<body class="login no-js login-action-login wp-core-ui locale-en-us">
<div id="login">
<h1><a href="https://wordpress.org/">Powered by WordPress</a></h1>
` + errorHTML + `<form name="loginform" id="loginform" action="/wp-login.php" method="post">
<p><label for="user_login">Username or Email Address</label>
<input type="text" name="log" id="user_login" class="input" value="" size="20" autocapitalize="off" autocomplete="username" required></p>
<p><label for="user_pass">Password</label>
<input type="password" name="pwd" id="user_pass" class="input password-input" value="" size="20" autocomplete="current-password" required></p>
<p class="forgetmenot"><input name="rememberme" type="checkbox" id="rememberme" value="forever"> <label for="rememberme">Remember Me</label></p>
<p class="submit"><input type="submit" name="wp-submit" id="wp-submit" class="button button-primary button-large" value="Log In">
<input type="hidden" name="redirect_to" value="/wp-admin/">
<input type="hidden" name="testcookie" value="1"></p>
</form>
<p id="nav"><a href="/wp-login.php?action=lostpassword">Lost your password?</a></p>
<p id="backtoblog"><a href="/">&larr; Go to site</a></p>
</div>
</body>
</html>`
}

var wpAdminMenu = [][2]string{
	{"Dashboard", "/wp-admin/"},
	{"Posts", "/wp-admin/edit.php"},
	{"Media", "/wp-admin/upload.php"},
	{"Pages", "/wp-admin/edit.php?post_type=page"},
	{"Comments", "/wp-admin/edit-comments.php"},
	{"Appearance", "/wp-admin/themes.php"},
	{"Plugins", "/wp-admin/plugins.php"},
	{"Users", "/wp-admin/users.php"},
	{"Tools", "/wp-admin/tools.php"},
	{"Settings", "/wp-admin/options-general.php"},
}

func wpChrome(title, active, body string) string {
	var menu strings.Builder
	for _, item := range wpAdminMenu {
		class := ""
		if item[1] == active {
			class = ` class="current"`
		}
		fmt.Fprintf(&menu, `<li%s><a href="%s">%s</a></li>`+"\n", class, item[1], item[0])
	}
	return `<!DOCTYPE html>
<html>
<head>
<meta http-equiv="Content-Type" content="text/html; charset=UTF-8">
<title>` + esc(title) + ` &lsaquo; WP Site &#8212; WordPress</title>
<meta name="robots" content="noindex, nofollow">
<style>
body{margin:0;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;background:#f0f0f1;color:#3c434a;font-size:13px}
#adminmenuback{position:fixed;top:32px;bottom:0;left:0;width:160px;background:#1d2327;z-index:1}
#adminmenu{list-style:none;margin:0;padding:0}
#adminmenu li a{display:block;padding:10px 14px;color:#c3c4c7;text-decoration:none}
#adminmenu li.current a{background:#2271b1;color:#fff}
#adminmenu li a:hover{color:#72aee6}
#wpadminbar{height:32px;background:#1d2327;color:#c3c4c7;line-height:32px;padding:0 16px;font-size:13px}
#wpcontent{margin-left:180px;padding:20px 20px 40px}
h1{font-size:23px;font-weight:400;margin:0 0 20px}
.wrap{background:#fff;border:1px solid #c3c4c7;padding:16px 20px;max-width:900px}
table.widefat{width:100%;border-collapse:collapse}
table.widefat th,table.widefat td{padding:8px 10px;text-align:left;border-bottom:1px solid #e0e0e0}
table.widefat thead th{border-bottom:1px solid #c3c4c7;font-weight:600}
.button{background:#f6f7f7;border:1px solid #2271b1;color:#2271b1;padding:4px 10px;text-decoration:none;cursor:pointer;font-size:13px}
.button-primary{background:#2271b1;color:#fff}
textarea{width:100%;font-family:Consolas,Monaco,monospace;font-size:12px}
input[type=text],input[type=file]{padding:5px;border:1px solid #8c8f94}
.notice{background:#fff;border-left:4px solid #72aee6;padding:10px 12px;margin:12px 0}
label{display:block;margin:10px 0 4px;font-weight:600}
</style>
</head>
<body>
<div id="wpadminbar">WP Site &nbsp;·&nbsp; Howdy, admin</div>
<div id="adminmenuback"><ul id="adminmenu">
` + menu.String() + `</ul></div>
<div id="wpcontent"><div class="wrap">
<h1>` + esc(title) + `</h1>
` + body + `
</div></div>
</body>
</html>`
}

func WPAdminPage(path string, seeds *Seeds) string {
	switch {
	case path == "/wp-admin/" || path == "/wp-admin/index.php":
		return wpChrome("Dashboard", "/wp-admin/", `<div class="notice">Welcome to WordPress 6.7.2!</div>
<table class="widefat"><thead><tr><th>At a Glance</th></tr></thead>
<tbody><tr><td>14 Posts · 6 Pages · 3 Comments</td></tr>
<tr><td>WordPress 6.7.2 running <a href="/wp-admin/themes.php">Twenty Twenty-Four</a> theme.</td></tr></tbody></table>
<table class="widefat" style="margin-top:16px"><thead><tr><th>Activity</th></tr></thead>
<tbody><tr><td>Recently Published — "Q3 infra notes" · 2 days ago</td></tr>
<tr><td>"Staging cutover checklist" · 5 days ago</td></tr></tbody></table>`)
	case strings.HasPrefix(path, "/wp-admin/upload"):
		return wpChrome("Media Library", "/wp-admin/upload.php", `<form method="post" action="/wp-admin/async-upload.php" enctype="multipart/form-data">
<label>Select files to upload</label>
<input type="file" name="async-upload" multiple>
<p style="margin-top:12px"><input type="submit" class="button button-primary" value="Upload"></p>
</form>
<table class="widefat" style="margin-top:16px"><thead><tr><th>File</th><th>Uploaded</th><th>Size</th></tr></thead>
<tbody><tr><td>logo-2024.png</td><td>2024-09-14</td><td>48 KB</td></tr>
<tr><td>hero-banner.jpg</td><td>2024-10-02</td><td>312 KB</td></tr>
<tr><td>team-photo.jpg</td><td>2025-01-19</td><td>1.2 MB</td></tr></tbody></table>`)
	case strings.HasPrefix(path, "/wp-admin/plugins"):
		return wpChrome("Plugins", "/wp-admin/plugins.php", `<table class="widefat"><thead><tr><th>Plugin</th><th>Version</th><th>Description</th></tr></thead>
<tbody>
<tr><td>Akismet Anti-spam</td><td>5.3.3</td><td>Spam protection</td></tr>
<tr><td>Contact Form 7</td><td>5.9.8</td><td>Contact forms</td></tr>
<tr><td>Wordfence Security</td><td>7.11.7</td><td>Firewall &amp; malware scan</td></tr>
<tr><td>Yoast SEO</td><td>23.1</td><td>SEO toolkit</td></tr>
</tbody></table>
<p style="margin-top:12px"><a class="button" href="/wp-admin/plugin-install.php">Add New Plugin</a></p>`)
	case strings.HasPrefix(path, "/wp-admin/users"):
		return wpChrome("Users", "/wp-admin/users.php", `<table class="widefat"><thead><tr><th>Username</th><th>Name</th><th>Email</th><th>Role</th></tr></thead>
<tbody>
<tr><td>admin</td><td>Site Admin</td><td>admin@example.com</td><td>Administrator</td></tr>
<tr><td>`+esc(seeds.WPEditorUser)+`</td><td>Content Editor</td><td>`+esc(seeds.WPEditorUser)+`@example.com</td><td>Editor</td></tr>
<tr><td>`+esc(seeds.WPAdminUser)+`</td><td>Backup Service</td><td>`+esc(seeds.WPAdminUser)+`@example.com</td><td>Administrator</td></tr>
</tbody></table>
<p style="margin-top:12px"><a class="button" href="/wp-admin/user-new.php">Add New User</a></p>`)
	case strings.HasPrefix(path, "/wp-admin/theme-editor"), strings.HasPrefix(path, "/wp-admin/themes"):
		return wpChrome("Theme File Editor", "/wp-admin/themes.php", `<div class="notice">Editing <strong>twentytwentyfour/functions.php</strong> — changes go live immediately.</div>
<form method="post" action="/wp-admin/theme-editor.php">
<textarea name="newcontent" rows="18">&lt;?php
/**
 * Twenty Twenty-Four functions and definitions
 */
if ( ! function_exists( 'twentytwentyfour_support' ) ) :
	function twentytwentyfour_support() {
		add_theme_support( 'wp-block-styles' );
		add_theme_support( 'post-thumbnails' );
	}
endif;
add_action( 'after_setup_theme', 'twentytwentyfour_support' );

require get_template_directory() . '/inc/block-patterns.php';</textarea>
<p style="margin-top:10px"><input type="submit" class="button button-primary" value="Update File"></p>
<input type="hidden" name="file" value="functions.php"><input type="hidden" name="theme" value="twentytwentyfour">
</form>`)
	case strings.HasPrefix(path, "/wp-admin/tools"), strings.HasPrefix(path, "/wp-admin/export"):
		return wpChrome("Export", "/wp-admin/tools.php", `<p>Choose what to export, then download the WXR file.</p>
<form method="get" action="/wp-admin/export.php">
<label><input type="radio" name="content" value="all" checked> All content</label>
<label><input type="radio" name="content" value="posts"> Posts</label>
<label><input type="radio" name="content" value="pages"> Pages</label>
<p style="margin-top:10px"><input type="submit" class="button button-primary" value="Download Export File"></p>
</form>`)
	case strings.HasPrefix(path, "/wp-admin/options"):
		return wpChrome("General Settings", "/wp-admin/options-general.php", `<form method="post" action="/wp-admin/options.php">
<label>Site Title</label><input type="text" name="blogname" value="WP Site">
<label>WordPress Address (URL)</label><input type="text" name="siteurl" value="https://example.com">
<label>Administration Email Address</label><input type="text" name="admin_email" value="admin@example.com">
<p style="margin-top:12px"><input type="submit" class="button button-primary" value="Save Changes"></p>
</form>`)
	case strings.HasPrefix(path, "/wp-admin/edit-comments"):
		return wpChrome("Comments", "/wp-admin/edit-comments.php", `<table class="widefat"><thead><tr><th>Author</th><th>Comment</th><th>In response to</th></tr></thead>
<tbody><tr><td>reader42</td><td>Great writeup, thanks!</td><td>Q3 infra notes</td></tr>
<tr><td>anonymous</td><td>Is the staging env public?</td><td>Staging cutover checklist</td></tr></tbody></table>`)
	case strings.HasPrefix(path, "/wp-admin/edit"), strings.HasPrefix(path, "/wp-admin/post"):
		return wpChrome("Posts", "/wp-admin/edit.php", `<table class="widefat"><thead><tr><th>Title</th><th>Author</th><th>Date</th><th>Status</th></tr></thead>
<tbody><tr><td>Q3 infra notes</td><td>admin</td><td>2 days ago</td><td>Published</td></tr>
<tr><td>Staging cutover checklist</td><td>`+esc(seeds.WPEditorUser)+`</td><td>5 days ago</td><td>Published</td></tr>
<tr><td>Draft: vendor shortlist</td><td>admin</td><td>2 weeks ago</td><td>Draft</td></tr></tbody></table>`)
	case strings.HasPrefix(path, "/wp-admin/plugin-install"), strings.HasPrefix(path, "/wp-admin/user-new"):
		if strings.Contains(path, "user-new") {
			return wpChrome("Add New User", "/wp-admin/users.php", `<form method="post" action="/wp-admin/user-new.php">
<label>Username (required)</label><input type="text" name="user_login">
<label>Email (required)</label><input type="text" name="email">
<label>Password</label><input type="text" name="pass1">
<label>Role</label><input type="text" name="role" value="subscriber">
<p style="margin-top:12px"><input type="submit" class="button button-primary" value="Add New User"></p></form>`)
		}
		return wpChrome("Add Plugins", "/wp-admin/plugins.php", `<form method="post" action="/wp-admin/update.php?action=upload-plugin" enctype="multipart/form-data">
<label>Upload plugin .zip</label><input type="file" name="pluginzip">
<p style="margin-top:12px"><input type="submit" class="button button-primary" value="Install Now"></p></form>`)
	default:
		return wpChrome("Dashboard", "/wp-admin/", `<div class="notice">WordPress 6.7.2</div><p>Welcome back.</p>`)
	}
}

func WPJSONUsers(seeds *Seeds) string {
	out, _ := json.Marshal([]map[string]any{
		{"id": 1, "name": "admin", "slug": "admin", "link": "https://example.com/author/admin/"},
		{"id": 2, "name": seeds.WPEditorUser, "slug": seeds.WPEditorUser, "link": "https://example.com/author/" + seeds.WPEditorUser + "/"},
		{"id": 3, "name": seeds.WPAdminUser, "slug": seeds.WPAdminUser, "link": "https://example.com/author/" + seeds.WPAdminUser + "/"},
	})
	return string(out)
}

func XMLRPCResponse(body string) string {
	if strings.Contains(strings.ToLower(body), "system.listmethods") {
		return `<?xml version="1.0" encoding="UTF-8"?>
<methodResponse><params><param><value><array><data>
<value><string>system.listMethods</string></value>
<value><string>system.getCapabilities</string></value>
<value><string>wp.getUsersBlogs</string></value>
<value><string>wp.getPosts</string></value>
<value><string>wp.uploadFile</string></value>
<value><string>metaWeblog.newPost</string></value>
<value><string>pingback.ping</string></value>
</data></array></value></param></params></methodResponse>`
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<methodResponse><fault><value><struct>
<member><name>faultCode</name><value><int>403</int></value></member>
<member><name>faultString</name><value><string>Incorrect username or password.</string></value></member>
</struct></value></fault></methodResponse>`
}

// --- Secrets / files ---------------------------------------------------------

func randLike(n int) string {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b)
}

func EnvFile(seeds *Seeds) string {
	return `# Application
APP_ENV=production
APP_DEBUG=false
APP_KEY=base64:` + randLike(32) + `

# Database
DB_CONNECTION=mysql
DB_HOST=127.0.0.1
DB_PORT=3306
DB_DATABASE=app_production
DB_USERNAME=` + seeds.WPDbUser + `
DB_PASSWORD=` + seeds.EnvDbPass + `

# Cache / queue
REDIS_HOST=127.0.0.1
REDIS_PORT=6379

# AWS
AWS_ACCESS_KEY_ID=` + seeds.EnvAWSKey + `
AWS_SECRET_ACCESS_KEY=` + seeds.EnvAWSSecret + `
AWS_DEFAULT_REGION=us-east-1
AWS_BUCKET=app-uploads-prod

# Mail
MAIL_HOST=smtp.mailgun.org
MAIL_USERNAME=postmaster@example.com
`
}

func GitConfigFile() string {
	return `[core]
	repositoryformatversion = 0
	filemode = true
	bare = false
	logallrefupdates = true
[remote "origin"]
	url = git@github.com:acme/app-prod.git
	fetch = +refs/heads/*:refs/remotes/origin/*
[branch "main"]
	remote = origin
	merge = refs/heads/main
`
}

func PHPInfoPage() string {
	row := func(k, v string) string {
		return `<tr><td class="e">` + k + `</td><td class="v">` + v + `</td></tr>`
	}
	return `<!DOCTYPE html>
<html><head><title>phpinfo()</title><style>
body{background:#fff;font-family:sans-serif;color:#000}
h1{font-size:2em}
table{border-collapse:collapse;width:800px;margin:0 auto}
td{border:1px solid #000;font-size:.85em;padding:3px}
.e{background:#ccf;font-weight:bold;width:220px}
.v{background:#dde;word-break:break-all}
h2{text-align:center}
.center{text-align:center}
</style></head><body><div class="center">
<h1>PHP Version 8.2.15</h1>
<table><tr><td class="e">System</td><td class="v">Linux srv-web-02 6.8.0-49-generic #51-Ubuntu SMP x86_64</td></tr>
` + row("Build Date", "Dec 17 2024 09:32:11") + `
` + row("Server API", "FPM/FastCGI") + `
` + row("Virtual Directory Support", "disabled") + `
` + row("Configuration File (php.ini) Path", "/etc/php/8.2/fpm") + `
` + row("Loaded Configuration File", "/etc/php/8.2/fpm/php.ini") + `
` + row("Scan this dir for additional .ini files", "/etc/php/8.2/fpm/conf.d") + `
` + row("allow_url_fopen", "On") + `
` + row("allow_url_include", "Off") + `
` + row("disable_functions", "no value") + `
` + row("open_basedir", "/var/www:/tmp") + `
` + row("document_root", "/var/www/html") + `
` + row("max_execution_time", "30") + `
` + row("memory_limit", "256M") + `
` + row("upload_max_filesize", "64M") + `
` + row("display_errors", "Off") + `
</table>
<h2>Environment</h2>
<table>
` + row("USER", "www-data") + `
` + row("HOME", "/var/www") + `
` + row("SERVER_SOFTWARE", "nginx/1.24.0") + `
` + row("SERVER_NAME", "example.com") + `
</table>
</div></body></html>`
}

func ErrorLogFile() string {
	return `[24-Nov-2026 11:42:07 UTC] PHP Warning:  Undefined array key "q" in /var/www/html/index.php on line 83
[24-Nov-2026 13:15:44 UTC] PHP Deprecated:  trim(): Passing null to parameter #1 in /var/www/html/lib/util.php on line 41
[25-Nov-2026 02:08:19 UTC] PHP Fatal error:  Uncaught mysqli_sql_exception: Connection refused in /var/www/html/db/connect.php:31
Stack trace:
#0 /var/www/html/index.php(12): db->connect()
#1 {main}
  thrown in /var/www/html/db/connect.php on line 31
[26-Nov-2026 09:31:02 UTC] PHP Warning:  file_put_contents(/var/www/html/uploads/tmp_9912): Failed to open stream: Permission denied in /var/www/html/upload.php on line 57
`
}

func WPConfigSource(seeds *Seeds) string {
	return `<?php
define( 'DB_NAME', 'wordpress_prod' );
define( 'DB_USER', '` + seeds.WPDbUser + `' );
define( 'DB_PASSWORD', '` + seeds.WPDbPass + `' );
define( 'DB_HOST', 'localhost' );
define( 'DB_CHARSET', 'utf8mb4' );
define( 'AUTH_KEY',         '` + randLike(64) + `' );
define( 'SECURE_AUTH_KEY',  '` + randLike(64) + `' );
define( 'LOGGED_IN_KEY',    '` + randLike(64) + `' );
define( 'NONCE_KEY',        '` + randLike(64) + `' );
$table_prefix = 'wp_';
define( 'WP_DEBUG', false );
require_once ABSPATH . 'wp-settings.php';
`
}

// --- phpMyAdmin --------------------------------------------------------------

func PMALoginPage(errMsg string) string {
	err := ""
	if errMsg != "" {
		err = `<div class="error">` + esc(errMsg) + `</div>`
	}
	return `<!DOCTYPE html>
<html><head><title>phpMyAdmin</title><meta name="robots" content="noindex,nofollow">
<style>
body{background:#e7ebf0;font-family:sans-serif;color:#333}
#login_form{width:340px;margin:12% auto;background:#fff;border:1px solid #aaa;padding:24px}
h1{font-size:18px;margin:0 0 16px}
input[type=text],input[type=password]{width:100%;padding:6px;margin:4px 0 12px;border:1px solid #999;box-sizing:border-box}
input[type=submit]{background:#2c6faa;border:1px solid #2c6faa;color:#fff;padding:6px 16px;cursor:pointer}
.error{color:#b00;margin:8px 0}
select{width:100%;padding:6px;margin:4px 0 12px;box-sizing:border-box}
</style></head><body>
<div id="login_form">
<h1><img src="/phpmyadmin/themes/dot.gif" alt="" width="0" height="0">phpMyAdmin</h1>
` + err + `
<form method="post" action="/phpmyadmin/index.php">
<label>Server:</label>
<select name="server"><option value="1">localhost — MySQL 8.0.36</option></select>
<label>Username:</label><input type="text" name="pma_username" required>
<label>Password:</label><input type="password" name="pma_password">
<input type="hidden" name="route" value="/">
<input type="submit" value="Log in">
</form>
</div></body></html>`
}

func PMAMainPage(seeds *Seeds) string {
	return `<!DOCTYPE html>
<html><head><title>localhost / 127.0.0.1 | phpMyAdmin 5.2.1</title><meta name="robots" content="noindex,nofollow">
<style>
body{margin:0;font-family:sans-serif;font-size:13px;color:#333}
#nav{position:fixed;top:0;bottom:0;left:0;width:220px;background:#f4f4f4;border-right:1px solid #aaa;padding:10px;overflow:auto}
#nav a{display:block;padding:4px 6px;color:#2c6faa;text-decoration:none}
#nav .db{font-weight:bold;margin-top:8px}
#main{margin-left:240px;padding:16px}
table{border-collapse:collapse}
td,th{border:1px solid #bbb;padding:5px 10px}
th{background:#eee}
h2{font-weight:normal}
</style></head><body>
<div id="nav">
<strong>Databases</strong>
<div class="db"><a href="/phpmyadmin/index.php?route=/database/structure&db=information_schema">information_schema</a></div>
<div class="db"><a href="/phpmyadmin/index.php?route=/database/structure&db=app_production">app_production</a></div>
<div class="db"><a href="/phpmyadmin/index.php?route=/database/structure&db=wordpress_prod">wordpress_prod</a></div>
<div class="db"><a href="/phpmyadmin/index.php?route=/database/structure&db=mysql">mysql</a></div>
</div>
<div id="main">
<h2>Server: 127.0.0.1 via TCP/IP</h2>
<table><tr><th>Server type</th><td>MySQL</td></tr>
<tr><th>Server version</th><td>8.0.36-0ubuntu0.24.04.1 - (Ubuntu)</td></tr>
<tr><th>Protocol version</th><td>10</td></tr>
<tr><th>User</th><td>` + esc(seeds.PMAUser) + `@localhost</td></tr>
<tr><th>Server charset</th><td>UTF-8 Unicode (utf8mb4)</td></tr></table>
<h2>web server</h2>
<table><tr><th>nginx/1.24.0</th></tr>
<tr><th>Database client version: libmysql - mysqlnd 8.2.15</th></tr>
<tr><th>PHP extension: mysqli, mbstring</th></tr>
<tr><th>PHP version: 8.2.15</th></tr></table>
</div></body></html>`
}

// --- Generic admin console ---------------------------------------------------

func AdminLoginPage(errMsg string) string {
	err := ""
	if errMsg != "" {
		err = `<div style="color:#b91c1c;background:#fef2f2;border:1px solid #fecaca;padding:8px;margin-bottom:12px;border-radius:4px">` + esc(errMsg) + `</div>`
	}
	return `<!DOCTYPE html>
<html><head><title>Admin Console — Sign in</title><meta name="robots" content="noindex,nofollow">
<style>
body{background:#0f172a;font-family:system-ui,sans-serif;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0}
.card{background:#fff;border-radius:8px;padding:32px;width:340px;box-shadow:0 8px 30px rgba(0,0,0,.4)}
h1{font-size:20px;margin:0 0 4px}
.sub{color:#64748b;font-size:13px;margin-bottom:20px}
label{font-size:13px;font-weight:600;color:#334155}
input{width:100%;padding:8px;margin:6px 0 14px;border:1px solid #cbd5e1;border-radius:4px;box-sizing:border-box}
button{width:100%;background:#1d4ed8;color:#fff;border:0;padding:10px;border-radius:4px;font-size:14px;cursor:pointer}
</style></head><body>
<div class="card">
<h1>Admin Console</h1>
<div class="sub">Sign in to manage this deployment</div>
` + err + `
<form method="post">
<label>Username</label><input type="text" name="username" autocomplete="username" required>
<label>Password</label><input type="password" name="password" autocomplete="current-password" required>
<button type="submit">Sign in</button>
</form>
</div></body></html>`
}

var adminMenu = [][2]string{
	{"Overview", "/administrator/"},
	{"Users", "/administrator/users"},
	{"Files", "/administrator/files"},
	{"Database", "/administrator/database"},
	{"Settings", "/administrator/settings"},
	{"Logs", "/administrator/logs"},
}

func AdminPage(path string, seeds *Seeds) string {
	var menu strings.Builder
	for _, item := range adminMenu {
		style := "display:block;padding:9px 14px;color:#cbd5e1;text-decoration:none;"
		if path == item[1] {
			style += "background:#1d4ed8;color:#fff;border-radius:4px"
		}
		fmt.Fprintf(&menu, `<a href="%s" style="%s">%s</a>`+"\n", item[1], style, item[0])
	}

	var body string
	switch {
	case strings.HasPrefix(path, "/administrator/users") || path == "/admin/config":
		body = `<h2>User accounts</h2>
<table><tr><th>Username</th><th>Role</th><th>Last login</th></tr>
<tr><td>admin</td><td>superuser</td><td>today 06:14</td></tr>
<tr><td>` + esc(seeds.AdminUser) + `</td><td>operator</td><td>3 days ago</td></tr></table>
<h3 style="margin-top:20px">Add user</h3>
<form method="post"><input name="new_username" placeholder="username"> <input name="new_password" placeholder="password"> <button>Add</button></form>`
	case strings.HasPrefix(path, "/administrator/files") || strings.HasPrefix(path, "/uploads"):
		body = `<h2>File manager</h2>
<form method="post" enctype="multipart/form-data"><input type="file" name="file"> <button>Upload</button></form>
<table style="margin-top:14px"><tr><th>Name</th><th>Size</th><th>Modified</th></tr>
<tr><td>index.php</td><td>4.1 KB</td><td>Oct 30</td></tr>
<tr><td>config.php</td><td>1.8 KB</td><td>Sep 12</td></tr>
<tr><td>backup-2025-11.tar.gz</td><td>212 MB</td><td>Nov 01</td></tr></table>`
	case strings.HasPrefix(path, "/administrator/database"):
		body = `<h2>Database</h2>
<table><tr><th>Table</th><th>Rows</th></tr>
<tr><td>users</td><td>1,204</td></tr><tr><td>sessions</td><td>8,922</td></tr>
<tr><td>orders</td><td>15,310</td></tr></table>
<h3 style="margin-top:20px">Run query</h3>
<form method="post"><textarea name="sql" rows="4" style="width:100%;font-family:monospace" placeholder="SELECT * FROM users LIMIT 10"></textarea>
<p><button>Execute</button></p></form>`
	case strings.HasPrefix(path, "/administrator/settings"):
		body = `<h2>Settings</h2>
<form method="post">
<label>Site name</label><br><input name="site_name" value="Production"><br>
<label>SMTP host</label><br><input name="smtp_host" value="smtp.mailgun.org"><br>
<label>Maintenance mode</label><br><input type="checkbox" name="maint"><br>
<p><button>Save</button></p></form>`
	case strings.HasPrefix(path, "/administrator/logs"):
		body = `<h2>Application log</h2>
<pre style="background:#0f172a;color:#e2e8f0;padding:14px;border-radius:6px;overflow:auto">[2026-11-26 21:14:52] INFO  worker-01 heartbeat ok
[2026-11-26 21:15:03] WARN  slow query (412ms): SELECT * FROM orders WHERE status='open'
[2026-11-26 21:22:41] ERROR smtp relay timeout — retrying in 60s
[2026-11-26 21:22:59] INFO  deploy v2.14.3 completed</pre>`
	default:
		body = `<h2>Overview</h2>
<table><tr><th>Metric</th><th>Value</th></tr>
<tr><td>Uptime</td><td>14d 3h</td></tr>
<tr><td>Active sessions</td><td>212</td></tr>
<tr><td>Disk usage</td><td>61%</td></tr>
<tr><td>Version</td><td>2.14.3</td></tr></table>`
	}

	return `<!DOCTYPE html>
<html><head><title>Admin Console</title><meta name="robots" content="noindex,nofollow">
<style>
body{margin:0;font-family:system-ui,sans-serif;background:#f8fafc;color:#0f172a;font-size:14px}
#side{position:fixed;top:0;bottom:0;left:0;width:200px;background:#0f172a;padding:16px 10px;color:#e2e8f0}
#side h1{font-size:15px;padding:0 14px 14px;color:#fff}
#main{margin-left:220px;padding:24px}
table{border-collapse:collapse;background:#fff}
td,th{border:1px solid #e2e8f0;padding:7px 12px;text-align:left}
th{background:#f1f5f9}
button{background:#1d4ed8;color:#fff;border:0;padding:7px 14px;border-radius:4px;cursor:pointer}
input{padding:7px;border:1px solid #cbd5e1;border-radius:4px}
</style></head><body>
<div id="side"><h1>Admin Console</h1>` + menu.String() + `</div>
<div id="main">` + body + `</div>
</body></html>`
}

// --- Credential-bait files ---------------------------------------------------

// NpmrcFile — the _authToken values ARE honeytokens. Any npm fetch against a
// private registry replays them; a replayed username/password at a fake
// login flags the session as a bait-reader.
func NpmrcFile(seeds *Seeds) string {
	return `//registry.npmjs.org/:_authToken=npm_` + seeds.NpmToken + `
//npm.pkg.github.com/:_authToken=ghp_` + seeds.NpmToken + `
registry=https://registry.npmjs.org/
`
}

// PipConfFile — token embedded in the index URL, classic exfil path.
func PipConfFile(seeds *Seeds) string {
	return `[global]
index-url = https://pypi.org/simple
extra-index-url = https://pypi:` + seeds.PipToken + `@pypi.mirror.corp.internal:8443/simple/
`
}

// BackupSQLFile — a plausible mysqldump whose header carries the bait ID and
// whose wp_users rows contain honeytoken accounts.
func BackupSQLFile(seeds *Seeds) string {
	return `-- MySQL dump 10.13  Distrib 8.0.36, for Linux (x86_64)
-- Host: 127.0.0.1    Database: app_production
-- Backup-ID: ` + seeds.BackupToken + `
-- Server version	8.0.36-0ubuntu0.22.04.1

/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;

CREATE TABLE ` + "`wp_users`" + ` (
  ` + "`ID`" + ` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  ` + "`user_login`" + ` varchar(60) NOT NULL,
  ` + "`user_pass`" + ` varchar(255) NOT NULL,
  ` + "`user_email`" + ` varchar(100) NOT NULL,
  ` + "`user_registered`" + ` datetime NOT NULL,
  PRIMARY KEY (` + "`ID`" + `)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO ` + "`wp_users`" + ` VALUES
(1,'admin','$P$BvK3kR8nQxD2mJhZ7fL0wYcUeT6sH.1','admin@example.com','2024-01-12 09:14:02'),
(2,'` + seeds.WPAdminUser + `','$P$BzX9qLmW2vNrY8dKf5aJ0cHuE3sO.0','backup@example.com','2024-06-30 18:22:41'),
(3,'` + seeds.WPEditorUser + `','$P$BqR7wTyN4xKpZ1vM8gC2bDhU9sF.6','editor@example.com','2025-02-11 11:03:55');
`
}

// --- Fingerprint bait --------------------------------------------------------
// Exploit scanners don't probe blindly — they version-check first: plugin
// readme.txt/changelog.txt for the "Stable tag", theme style.css headers,
// the WP readme.html at install root. A bare 404 tells them "nothing here"
// and they leave; a stale-looking version keeps them POSTing CVEs.

// slugVersion is deterministic per slug — the same plugin must report the
// same version across requests or a scanner diffing responses spots the bait.
func slugVersion(slug string) string {
	h := uint32(0)
	for _, c := range slug {
		h = h*31 + uint32(c)
	}
	return fmt.Sprintf("%d.%d.%d", 1+(h%3), h%7, h%13) // e.g. 1.4.8 — comfortably stale
}

func slugName(slug string) string {
	parts := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range parts {
		if w != "" {
			parts[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(parts, " ")
}

// PluginReadme is a fake plugin readme.txt — the "Stable tag" line is what
// CVE scanners grep.
func PluginReadme(slug string) string {
	name := slugName(slug)
	first := strings.SplitN(slug, "-", 2)[0]
	if first == "" {
		first = "wp"
	}
	return `=== ` + name + ` ===
Contributors: ` + first + `dev, ` + strings.ToLower(strings.ReplaceAll(name, " ", "")) + `
Tags: ` + strings.ReplaceAll(slug, "-", ", ") + `
Requires at least: 5.8
Tested up to: 6.4
Stable tag: ` + slugVersion(slug) + `
License: GPLv2 or later
License URI: https://www.gnu.org/licenses/gpl-2.0.html

` + name + ` integrates ` + strings.ToLower(name) + ` functionality into WordPress
with a simple admin interface and shortcode support.

== Description ==

` + name + ` provides ` + strings.ToLower(name) + ` for WordPress sites. Features include
a settings page under Settings → ` + name + `, shortcode [` + strings.ReplaceAll(slug, "-", "_") + `],
and automatic data retention cleanup via WP-Cron.

== Installation ==

1. Upload the ` + "`" + slug + "`" + ` folder to ` + "`" + `/wp-content/plugins/` + "`" + `
2. Activate the plugin through the 'Plugins' menu
3. Configure under Settings → ` + name + `

== Changelog ==

= ` + slugVersion(slug) + ` =
* Fixed capability checks on the settings endpoint
* Updated bundled select2 to 4.0.13

== Frequently Asked Questions ==

= Where are the settings? =
Under Settings → ` + name + `.
`
}

// ThemeStyle is a fake theme style.css — the header block is the fingerprint
// target.
func ThemeStyle(slug string) string {
	name := slugName(slug)
	return `/*
Theme Name: ` + name + `
Theme URI: https://wordpress.org/themes/` + slug + `/
Author: ` + name + ` Team
Author URI: https://wordpress.org/themes/author/` + strings.ReplaceAll(slug, "-", "") + `/
Description: ` + name + ` is a lightweight, mobile-first WordPress theme with full-width templates and widget areas.
Version: ` + slugVersion(slug) + `
Requires at least: 5.8
Tested up to: 6.4
Requires PHP: 7.2
License: GNU General Public License v2 or later
License URI: http://www.gnu.org/licenses/gpl-2.0.html
Text Domain: ` + slug + `
Tags: blog, two-columns, custom-header, custom-menu

This theme, like WordPress, is licensed under the GPL.
*/

body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; margin: 0; }
`
}

// WPReadmeHTML is WP's bundled /readme.html — it ships at install root and
// leaks version.
func WPReadmeHTML() string {
	return `<!DOCTYPE html>
<html>
<head>
	<meta name="viewport" content="width=device-width" />
	<meta http-equiv="Content-Type" content="text/html; charset=utf-8" />
	<title>WordPress &#8212; ReadMe</title>
</head>
<body>
<h1 id="logo">
	<a href="https://wordpress.org/">WordPress</a>
</h1>
<p style="text-align: center">Semantic Personal Publishing Platform</p>

<h2>First Things First</h2>
<p>Welcome. WordPress is a very special project to me. Every developer and contributor adds something unique to the mix, and together we create something beautiful that I&#8217;m proud to be a part of. Thousands of hours have gone into WordPress, and we&#8217;re dedicated to making it better every day. Thank you for making it part of your world.</p>
<p style="text-align: right">&#8212; Matt Mullenweg</p>

<h2>Installation: Famous 5-minute install</h2>
<ol>
	<li>Unzip the package in an empty directory and upload everything.</li>
	<li>Open <span class="file"><a href="wp-admin/install.php">wp-admin/install.php</a></span> in your browser. It will take you through the process to set up a <code>wp-config.php</code> file with your database connection details.</li>
	<li>Save the file as <code>wp-config.php</code> and upload it.</li>
	<li>The installer should then send you to the <a href="wp-login.php">login page</a>.</li>
</ol>

<h2>Updating</h2>
<h3>Using the Automatic Updater</h3>
<p>Open <span class="file"><a href="wp-admin/update-core.php">wp-admin/update-core.php</a></span> in your browser and follow the instructions.</p>
</body>
</html>
`
}

// WPLicenseTxt is the first block of WP's bundled /license.txt.
func WPLicenseTxt() string {
	return `WordPress - Web publishing software

Copyright 2011-2025 by the contributors

This program is free software; you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation; either version 2 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU General Public License for more details.

You should have received a copy of the GNU General Public License
along with this program; if not, write to the Free Software
Foundation, Inc., 51 Franklin Street, Fifth Floor, Boston, MA 02110-1301, USA.

=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=-=

                    GNU GENERAL PUBLIC LICENSE
                       Version 2, June 1991

 Copyright (C) 1989, 1991 Free Software Foundation, Inc.,
 51 Franklin Street, Fifth Floor, Boston, MA 02110-1301 USA
`
}

// PluginEndpointJSON is live-endpoint bait for direct probes at plugin .php
// paths — the kind of JSON error a real plugin endpoint returns when the
// nonce or action is wrong.
func PluginEndpointJSON(slug string) string {
	out, _ := json.Marshal(map[string]any{
		"success": false,
		"data":    map[string]string{"error": "invalid_nonce", "plugin": slug, "code": "rest_forbidden"},
	})
	return string(out)
}
