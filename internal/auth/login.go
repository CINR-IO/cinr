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
<link rel="icon" href="/favicon.ico" sizes="48x48"><link rel="icon" href="/favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/apple-touch-icon.png"><link rel="manifest" href="/manifest.webmanifest">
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
.fan i:nth-child(5){background:linear-gradient(155deg,#315cfd,#0b123c);display:flex;flex-direction:column;align-items:center;justify-content:center;
gap:14%;color:#fff}
.play{width:34%}
.name{width:46%}
main{display:flex;flex-direction:column;justify-content:center;width:100%;max-width:420px;margin:0 auto;
padding:40px 32px calc(40px + env(safe-area-inset-bottom,0px))}
.wordmark{margin:0 0 28px}
.wordmark svg{display:block;height:36px;width:auto}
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
main{justify-content:flex-start;padding:22px 24px calc(32px + env(safe-area-inset-bottom,0px))}
.wordmark{display:none}
h1{font-size:30px}
}
</style></head><body>
<div class="stage" aria-hidden="true"><div class="fan"><i></i><i></i><i></i><i></i><i><svg class="play" viewBox="0 0 30 30" aria-hidden="true"><path fill="#fff" stroke="#fff" stroke-width="5" stroke-linejoin="round" d="M5 3 L26 15 L5 27 Z"/></svg><svg class="name" viewBox="32 -754 1815 768" aria-hidden="true"><path fill="currentColor" d="M311 14Q243 14 191.0 -5.0Q139 -24 104.0 -59.5Q69 -95 50.5 -145.0Q32 -195 32 -257Q32 -321 50.5 -373.0Q69 -425 104.0 -463.0Q139 -501 190.0 -521.5Q241 -542 307 -542Q373 -542 421.0 -521.0Q469 -500 499.5 -462.0Q530 -424 541 -374L392 -324Q389 -357 376.0 -378.0Q363 -399 342.5 -408.5Q322 -418 298 -418Q273 -418 254.0 -408.0Q235 -398 222.0 -378.0Q209 -358 202.0 -329.5Q195 -301 195 -264Q195 -211 208.5 -175.5Q222 -140 248.5 -122.0Q275 -104 313 -104Q352 -104 374.0 -120.0Q396 -136 406.0 -159.5Q416 -183 418 -206L558 -175Q554 -138 538.5 -103.5Q523 -69 493.0 -42.5Q463 -16 418.5 -1.0Q374 14 311 14Z"/><path fill="currentColor" d="M605 0V-528H766V0ZM686 -602Q640 -602 615.5 -621.5Q591 -641 591 -677Q591 -715 615.5 -734.5Q640 -754 686 -754Q733 -754 757.5 -734.5Q782 -715 782 -678Q782 -641 757.5 -621.5Q733 -602 686 -602Z"/><path fill="currentColor" d="M863 0V-318V-528H993L995 -373H1015Q1028 -429 1052.0 -467.0Q1076 -505 1113.0 -523.5Q1150 -542 1200 -542Q1293 -542 1341.5 -477.0Q1390 -412 1390 -270V0H1228V-252Q1228 -334 1204.5 -371.5Q1181 -409 1135 -409Q1097 -409 1072.5 -386.0Q1048 -363 1036.0 -325.0Q1024 -287 1024 -240V0Z"/><path fill="currentColor" d="M1478 0V-245V-528H1610L1613 -349H1633Q1640 -419 1659.5 -460.5Q1679 -502 1715.5 -521.0Q1752 -540 1806 -540Q1814 -540 1824.0 -539.5Q1834 -539 1847 -537L1841 -365Q1825 -373 1806.5 -375.5Q1788 -378 1774 -378Q1735 -378 1706.5 -363.0Q1678 -348 1661.5 -317.0Q1645 -286 1640 -239V0Z"/></svg></i></div></div>
<main>
<p class="wordmark"><svg viewBox="0 0 799.28 300.00" role="img" aria-label="CINR"><g transform="scale(4.1379) translate(-17.75 -13.75)"><path fill="#1F3488" d="M74.41 74.11L75.33 73.86L76.21 73.50L76.62 73.28L77.41 72.75L77.78 72.45L78.45 71.78L79.03 71.03L79.50 70.21L79.86 69.33L80.00 68.88L80.19 67.95L80.25 66.97L80.25 33.03L80.19 32.05L80.00 31.12L79.86 30.67L79.50 29.79L79.28 29.38L79.03 28.97L78.45 28.22L77.78 27.55L77.41 27.25L77.03 26.97L76.21 26.50L75.33 26.14L74.88 26.00L74.41 25.89L73.68 25.79L73.75 27.00L73.75 73.00L73.68 74.21Z"/><path fill="#2A48BF" d="M61.67 19.75L61.75 21.00L61.75 79.00L61.67 80.25L62.97 80.25L63.95 80.19L64.41 80.11L65.33 79.86L66.21 79.50L66.62 79.28L67.41 78.75L67.78 78.45L68.45 77.78L68.75 77.41L69.03 77.03L69.50 76.21L69.86 75.33L70.00 74.88L70.19 73.95L70.25 72.97L70.25 27.03L70.23 26.53L70.11 25.59L70.00 25.12L69.70 24.23L69.50 23.79L69.03 22.97L68.45 22.22L67.78 21.55L67.03 20.97L66.21 20.50L65.33 20.14L64.88 20.00L63.95 19.81L63.47 19.77Z"/><path fill="#315CFD" d="M50.97 13.75L25.03 13.75L24.05 13.81L23.12 14.00L22.23 14.30L21.38 14.72L20.59 15.25L19.87 15.87L19.25 16.59L18.72 17.38L18.30 18.23L18.00 19.12L17.89 19.59L17.77 20.53L17.75 21.03L17.77 79.47L17.89 80.41L18.00 80.88L18.30 81.77L18.72 82.62L19.25 83.41L19.87 84.13L20.59 84.75L21.38 85.28L22.23 85.70L23.12 86.00L23.59 86.11L24.53 86.23L25.03 86.25L50.97 86.25L51.95 86.19L52.88 86.00L53.77 85.70L54.62 85.28L55.41 84.75L56.13 84.13L56.75 83.41L57.28 82.62L57.70 81.77L57.86 81.33L58.11 80.41L58.23 79.47L58.25 78.97L58.25 21.03L58.19 20.05L58.00 19.12L57.86 18.67L57.50 17.79L57.03 16.97L56.75 16.59L56.45 16.22L55.78 15.55L55.41 15.25L54.62 14.72L54.21 14.50L53.33 14.14L52.88 14.00L51.95 13.81Z"/><path fill="#FFFFFF" d="M28.51 37.76L28.51 62.24L28.60 62.71L28.78 63.15L28.90 63.36L29.20 63.74L29.38 63.90L29.77 64.18L29.98 64.28L30.44 64.44L30.91 64.50L31.15 64.50L31.39 64.47L31.85 64.35L32.29 64.14L52.29 52.14L52.68 51.85L52.85 51.68L53.01 51.49L53.26 51.07L53.35 50.84L53.47 50.37L53.50 49.88L53.43 49.39L53.35 49.16L53.14 48.72L52.85 48.32L52.49 47.99L32.07 35.74L31.62 35.58L31.39 35.53L31.15 35.50L30.67 35.52L30.21 35.63L29.77 35.82L29.57 35.95L29.20 36.26L29.04 36.44L28.78 36.85L28.60 37.29Z"/></g><g fill="currentColor" transform="translate(326.62 50.00) scale(0.26042) translate(-32 754)"><path d="M311 14Q243 14 191.0 -5.0Q139 -24 104.0 -59.5Q69 -95 50.5 -145.0Q32 -195 32 -257Q32 -321 50.5 -373.0Q69 -425 104.0 -463.0Q139 -501 190.0 -521.5Q241 -542 307 -542Q373 -542 421.0 -521.0Q469 -500 499.5 -462.0Q530 -424 541 -374L392 -324Q389 -357 376.0 -378.0Q363 -399 342.5 -408.5Q322 -418 298 -418Q273 -418 254.0 -408.0Q235 -398 222.0 -378.0Q209 -358 202.0 -329.5Q195 -301 195 -264Q195 -211 208.5 -175.5Q222 -140 248.5 -122.0Q275 -104 313 -104Q352 -104 374.0 -120.0Q396 -136 406.0 -159.5Q416 -183 418 -206L558 -175Q554 -138 538.5 -103.5Q523 -69 493.0 -42.5Q463 -16 418.5 -1.0Q374 14 311 14Z"/><path d="M605 0V-528H766V0ZM686 -602Q640 -602 615.5 -621.5Q591 -641 591 -677Q591 -715 615.5 -734.5Q640 -754 686 -754Q733 -754 757.5 -734.5Q782 -715 782 -678Q782 -641 757.5 -621.5Q733 -602 686 -602Z"/><path d="M863 0V-318V-528H993L995 -373H1015Q1028 -429 1052.0 -467.0Q1076 -505 1113.0 -523.5Q1150 -542 1200 -542Q1293 -542 1341.5 -477.0Q1390 -412 1390 -270V0H1228V-252Q1228 -334 1204.5 -371.5Q1181 -409 1135 -409Q1097 -409 1072.5 -386.0Q1048 -363 1036.0 -325.0Q1024 -287 1024 -240V0Z"/><path d="M1478 0V-245V-528H1610L1613 -349H1633Q1640 -419 1659.5 -460.5Q1679 -502 1715.5 -521.0Q1752 -540 1806 -540Q1814 -540 1824.0 -539.5Q1834 -539 1847 -537L1841 -365Q1825 -373 1806.5 -375.5Q1788 -378 1774 -378Q1735 -378 1706.5 -363.0Q1678 -348 1661.5 -317.0Q1645 -286 1640 -239V0Z"/></g></svg></p>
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
