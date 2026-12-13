package auth

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/CINR-IO/cinr/internal/web"
)

var pairCode = regexp.MustCompile(`^[A-Za-z0-9]{4}-?[A-Za-z0-9]{4}$`)

// afterLogin is where signing in leads. Only a TV's pairing code can change it,
// so the form cannot be used to send someone to another site.
func afterLogin(code string) string {
	if pairCode.MatchString(code) {
		return "/link?code=" + code
	}
	return "/"
}

// writeLogin renders the sign-in page. It is served before anyone is known, so
// it loads nothing else: no scripts, fonts or images, and no library artwork.
func writeLogin(w http.ResponseWriter, status int, problem, code string) {
	form := signInForm
	if pairCode.MatchString(code) {
		form = strings.Replace(form, "<!--code-->", `<input type="hidden" name="code" value="`+code+`">`, 1)
	}
	writePage(w, status, "Sign in", "Your films, series and live TV, on your own server.", problem, form)
}

// writeCreate renders the first-visit page that makes the admin account.
func writeCreate(w http.ResponseWriter, status int, problem string) {
	writePage(w, status, "Create your account", "This is a new install. The account you make here runs it.", problem, createForm)
}

// writePage fills the shared page. Every argument is fixed text from this file
// or a checked pairing code, never anything a visitor typed.
func writePage(w http.ResponseWriter, status int, heading, lead, problem, form string) {
	banner := ""
	if problem != "" {
		banner = `<p class="problem" role="alert">` + problem + `</p>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write([]byte(strings.NewReplacer("<!--heading-->", heading, "<!--lead-->", lead, "<!--problem-->", banner, "<!--form-->", form).Replace(loginPage)))
}

// loginFailed shows the form again with what went wrong, keeping the status.
func loginFailed(w http.ResponseWriter, err error, code string) {
	var failure *web.Error
	if !errors.As(err, &failure) {
		web.Fail(w, err)
		return
	}
	switch failure.Status {
	case http.StatusUnauthorized:
		writeLogin(w, failure.Status, "That username or password is wrong.", code)
	case http.StatusTooManyRequests:
		writeLogin(w, failure.Status, "Too many attempts. Wait a moment, then try again.", code)
	default:
		web.Fail(w, err)
	}
}

const loginPage = `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="theme-color" content="#000000"><title><!--heading--> | CINR</title>
<style>
*{box-sizing:border-box}
html{color-scheme:dark;-webkit-text-size-adjust:100%;-webkit-tap-highlight-color:transparent}
body{margin:0;min-height:100vh;min-height:100dvh;display:grid;grid-template-columns:minmax(0,1.15fr) minmax(360px,.85fr);
background:#000;color:#f3f4f7;font:15px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif;overflow-x:hidden}
.stage{display:grid;place-items:center;overflow:hidden;background:radial-gradient(90% 70% at 50% 45%,#14205a 0%,#05081a 55%,#000 100%)}
.fan{position:relative;width:min(240px,28vw);aspect-ratio:2/3;transform:rotate(-4deg)}
.fan i{position:absolute;inset:0;border-radius:22px;box-shadow:0 24px 60px rgba(0,0,0,.55);transform-origin:50% 120%}
.fan i:nth-child(1){transform:rotate(-24deg);background:linear-gradient(155deg,#35c5f4,#0a2a3a)}
.fan i:nth-child(2){transform:rotate(24deg);background:linear-gradient(155deg,#ffc230,#3b2500)}
.fan i:nth-child(3){transform:rotate(-12deg);background:linear-gradient(155deg,#5cd6a2,#07291d)}
.fan i:nth-child(4){transform:rotate(12deg);background:linear-gradient(155deg,#9294e8,#1b1c48)}
.fan i:nth-child(5){background:linear-gradient(155deg,#315cfd,#0b123c);display:grid;place-items:center;
font:800 52px/1 system-ui,sans-serif;font-style:normal;letter-spacing:-.06em}
main{display:flex;flex-direction:column;justify-content:center;width:100%;max-width:420px;margin:0 auto;
padding:40px 32px calc(40px + env(safe-area-inset-bottom,0px))}
.wordmark{font-weight:800;font-size:30px;letter-spacing:-.06em;margin:0 0 28px}
.wordmark b{color:#315cfd}
h1{font-size:36px;line-height:1.1;letter-spacing:-.025em;margin:0 0 6px}
.lead{color:#9aa1b0;margin:0 0 26px}
small{display:block;margin-top:6px;color:#9aa1b0;font-weight:400}
label{display:block;font-weight:600;font-size:14px;margin:0 0 16px}
input{display:block;width:100%;margin-top:6px;min-height:52px;padding:10px 16px;font:inherit;font-size:16px;color:inherit;
background:#14161d;border:1px solid #2a2e3a;border-radius:14px}
input:focus-visible{outline:2px solid #8ea6ff;outline-offset:1px}
button{width:100%;min-height:52px;margin-top:8px;border:0;border-radius:999px;background:#315cfd;color:#fff;
font:700 16px system-ui,sans-serif;cursor:pointer;touch-action:manipulation}
button:active{transform:scale(.98)}
button:focus-visible{outline:2px solid #8ea6ff;outline-offset:3px}
.problem{margin:0 0 18px;padding:12px 16px;border-radius:14px;background:#2a1113;color:#ff8a82}
@media(max-width:820px){
body{display:flex;flex-direction:column}
.stage{height:38vh;min-height:230px;flex:none}
.fan{width:118px}
.fan i{border-radius:14px}
.fan i:nth-child(5){font-size:30px}
main{justify-content:flex-start;padding:22px 24px calc(32px + env(safe-area-inset-bottom,0px))}
.wordmark{display:none}
h1{font-size:30px}
}
</style></head><body>
<div class="stage" aria-hidden="true"><div class="fan"><i></i><i></i><i></i><i></i><i>cinr.</i></div></div>
<main>
<p class="wordmark">cinr<b>.</b></p>
<h1><!--heading--></h1>
<p class="lead"><!--lead--></p>
<!--problem-->
<!--form-->
</main>
</body></html>`

const signInForm = `<form method="post" action="/login">
<!--code-->
<label>Username<input name="username" value="admin" autocomplete="username" autocapitalize="none" autocorrect="off" spellcheck="false" required></label>
<label>Password<input type="password" name="password" autocomplete="current-password" enterkeyhint="go" required></label>
<button>Sign in</button>
</form>`

const createForm = `<form method="post" action="/welcome">
<label>Username<input name="username" value="admin" autocomplete="username" readonly></label>
<label>Password<input type="password" name="password" autocomplete="new-password" minlength="16" maxlength="72" required>
<small>16 characters or more. A few words together works well.</small></label>
<label>Password again<input type="password" name="confirm" autocomplete="new-password" enterkeyhint="go" minlength="16" maxlength="72" required></label>
<button>Create account</button>
</form>`
